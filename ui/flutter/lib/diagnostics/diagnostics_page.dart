import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../control/control_widgets.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_widgets.dart';
import '../widgets/presentation.dart';
import '../widgets/tunnel_presentation.dart';
import 'diagnostic_findings.dart';
import 'path_diagnostics_panel.dart';
import 'runtime_observations_panel.dart';
import 'runtime_session_scope.dart';

const diagnosticsExportSemanticsIdentifier =
    'netpilot.diagnostics.export_diagnostics';
const diagnosticsOverviewSemanticsIdentifier = 'netpilot.diagnostics.overview';
const diagnosticsOverviewDetailsSemanticsIdentifier =
    'netpilot.diagnostics.overview.details';
const diagnosticsCurrentConnectionSemanticsIdentifier =
    'netpilot.diagnostics.current_connection';
const diagnosticsPageScrollSemanticsIdentifier = 'netpilot.diagnostics.scroll';
const diagnosticsPageScrollKey =
    ValueKey<String>('netpilot.diagnostics.scroll.view');

final class DiagnosticsOverviewPresentation {
  DiagnosticsOverviewPresentation({
    required Iterable<DiagnosticFinding> primary,
    required Iterable<DiagnosticFinding> details,
  })  : primary = List<DiagnosticFinding>.unmodifiable(primary),
        details = List<DiagnosticFinding>.unmodifiable(details);

  final List<DiagnosticFinding> primary;
  final List<DiagnosticFinding> details;
}

DiagnosticsOverviewPresentation diagnosticsOverviewPresentation(
  List<DiagnosticFinding> findings, {
  int primaryLimit = 2,
}) {
  if (primaryLimit <= 0) {
    throw ArgumentError.value(
      primaryLimit,
      'primaryLimit',
      'must be positive',
    );
  }
  final errors = findings
      .where((item) => item.severity == DiagnosticSeverity.error)
      .toList(growable: false);
  final warnings = findings
      .where((item) => item.severity == DiagnosticSeverity.warning)
      .toList(growable: false);
  final attention = [...errors, ...warnings];
  final other = findings
      .where(
        (item) =>
            item.severity != DiagnosticSeverity.error &&
            item.severity != DiagnosticSeverity.warning,
      )
      .toList(growable: false);
  if (attention.isEmpty) {
    return DiagnosticsOverviewPresentation(
      primary: findings.take(primaryLimit),
      details: findings.skip(primaryLimit),
    );
  }
  return DiagnosticsOverviewPresentation(
    primary: attention.take(primaryLimit),
    details: [
      ...attention.skip(primaryLimit),
      ...other,
    ],
  );
}

class DiagnosticsPage extends StatelessWidget {
  const DiagnosticsPage({
    required this.profile,
    required this.runtimeConfig,
    this.profileHydration,
    this.hasSavedProfiles = false,
    required this.busy,
    this.tunnelStopInProgress = false,
    this.tunnelFailureResolutionInProgress = false,
    required this.smartRouting,
    required this.compileWarningCount,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.notificationPermission,
    required this.probeUrlController,
    required this.result,
    required this.runtimeRefreshedAt,
    required this.runtimeRefreshInProgress,
    required this.exportDiagnosticsInProgress,
    required this.onPickFile,
    required this.onOpenConfig,
    required this.onProbe,
    required this.onRefreshRuntimeData,
    required this.onClearRuntimeDiagnostics,
    required this.onReviewAndAddRule,
    required this.onReviewAndEditRule,
    required this.onClearCacheEntry,
    required this.onStartTunnel,
    required this.onStopTunnel,
    required this.onExportDiagnostics,
    required this.onOpenAppSettings,
    required this.onOpenBatterySettings,
    this.onRetryProfileHydration,
    this.showReadiness = true,
    this.showTunnelActions = true,
    super.key,
  });

  final ProfileView? profile;
  final RuntimeConfigView? runtimeConfig;
  final ProfileHydrationState? profileHydration;
  final bool hasSavedProfiles;
  final bool busy;
  final bool tunnelStopInProgress;
  final bool tunnelFailureResolutionInProgress;
  final bool smartRouting;
  final int compileWarningCount;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final NotificationPermissionView? notificationPermission;
  final TextEditingController probeUrlController;
  final PathProbeResultView? result;
  final DateTime? runtimeRefreshedAt;
  final bool runtimeRefreshInProgress;
  final bool exportDiagnosticsInProgress;
  final VoidCallback onPickFile;
  final VoidCallback onOpenConfig;
  final VoidCallback onProbe;
  final VoidCallback onRefreshRuntimeData;
  final VoidCallback onClearRuntimeDiagnostics;
  final ValueChanged<RuleOverlayDraft> onReviewAndAddRule;
  final ValueChanged<RuleOverlayView> onReviewAndEditRule;
  final ValueChanged<DecisionCacheView> onClearCacheEntry;
  final VoidCallback onStartTunnel;
  final VoidCallback onStopTunnel;
  final VoidCallback onExportDiagnostics;
  final VoidCallback onOpenAppSettings;
  final VoidCallback onOpenBatterySettings;
  final VoidCallback? onRetryProfileHydration;
  final bool showReadiness;
  final bool showTunnelActions;

  @override
  Widget build(BuildContext context) {
    final sourceConfig = runtimeConfig;
    final evidenceScope = sourceConfig == null
        ? null
        : scopeRuntimeEvidenceToCurrentTunnelSession(
            config: sourceConfig,
            tunnelStatus: tunnelStatus,
          );
    final config = evidenceScope?.config;
    return Semantics(
      identifier: diagnosticsPageScrollSemanticsIdentifier,
      child: ListView(
        key: diagnosticsPageScrollKey,
        restorationId: diagnosticsPageScrollSemanticsIdentifier,
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        children: [
          if (config == null) ...[
            if (!hasSavedProfiles &&
                (profileHydration == null ||
                    profileHydration!.status ==
                        ProfileHydrationStatus.noActiveProfile))
              SetupCard(
                busy: busy,
                onPickFile: onPickFile,
                onOpenConfig: onOpenConfig,
              )
            else if (profileHydration != null)
              ProfileHydrationCard(
                state: profileHydration!,
                hasSavedProfiles: hasSavedProfiles,
                onRetry: onRetryProfileHydration,
              ),
            const SizedBox(height: 12),
            Align(
              alignment: Alignment.centerLeft,
              child: Semantics(
                identifier: diagnosticsExportSemanticsIdentifier,
                child: OutlinedButton.icon(
                  onPressed:
                      exportDiagnosticsInProgress ? null : onExportDiagnostics,
                  icon: exportDiagnosticsInProgress
                      ? const SizedBox.square(
                          dimension: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.ios_share_outlined),
                  label: Text(context.t.exportDiagnostics),
                ),
              ),
            ),
          ] else ...[
            DiagnosticsOverviewCard(
              profile: profile,
              runtimeConfig: config,
              smartRouting: smartRouting,
              compileWarningCount: compileWarningCount,
              tunnelStatus: tunnelStatus,
              hostDiagnostics: hostDiagnostics,
              notificationPermission: notificationPermission,
              pathProbeResult: result,
              exportingDiagnostics: exportDiagnosticsInProgress,
              onExportDiagnostics: onExportDiagnostics,
            ),
            if (showReadiness) ...[
              const SizedBox(height: 12),
              ReadinessCard(
                profile: profile,
                runtimeConfig: config,
                tunnelStatus: tunnelStatus,
                notificationPermission: notificationPermission,
                onOpenAppSettings: onOpenAppSettings,
              ),
            ],
            const SizedBox(height: 12),
            _CurrentConnectionCard(
              profile: profile,
              runtimeConfig: config,
              tunnelStatus: tunnelStatus,
              hostDiagnostics: hostDiagnostics,
              pathProbeResult: result,
            ),
            const SizedBox(height: 12),
            RuntimeObservationsPanel(
              config: config,
              evidenceScope: evidenceScope,
              smartRouting: smartRouting,
              pathProbeResult: result,
              refreshedAt: runtimeRefreshedAt,
              refreshInProgress: runtimeRefreshInProgress,
              onRefresh: onRefreshRuntimeData,
              onClear: onClearRuntimeDiagnostics,
              onReviewAndAddRule: onReviewAndAddRule,
              onReviewAndEditRule: onReviewAndEditRule,
              onClearCacheEntry: onClearCacheEntry,
            ),
            const SizedBox(height: 12),
            PathDiagnosticsPanel(
              profile: profile,
              runtimeConfig: config,
              busy: busy,
              stopInProgress: tunnelStopInProgress,
              failureResolutionInProgress: tunnelFailureResolutionInProgress,
              tunnelStatus: tunnelStatus,
              hostDiagnostics: hostDiagnostics,
              probeUrlController: probeUrlController,
              result: result,
              onProbe: onProbe,
              onStartTunnel: onStartTunnel,
              onStopTunnel: onStopTunnel,
              exportingDiagnostics: exportDiagnosticsInProgress,
              onExportDiagnostics: onExportDiagnostics,
              onOpenAppSettings: onOpenAppSettings,
              onOpenBatterySettings: onOpenBatterySettings,
              showTunnelActions: showTunnelActions,
              showExportAction: false,
            ),
          ],
        ],
      ),
    );
  }
}

class _CurrentConnectionCard extends StatelessWidget {
  const _CurrentConnectionCard({
    required this.profile,
    required this.runtimeConfig,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.pathProbeResult,
  });

  final ProfileView? profile;
  final RuntimeConfigView runtimeConfig;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final PathProbeResultView? pathProbeResult;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      identifier: diagnosticsCurrentConnectionSemanticsIdentifier,
      container: true,
      child: Card(
        margin: EdgeInsets.zero,
        child: Padding(
          padding: const EdgeInsets.all(NetPilotSpacing.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                context.t.connection,
                style: Theme.of(context).textTheme.titleMedium,
              ),
              const SizedBox(height: 8),
              TunnelStatusPanel(
                status: tunnelStatus,
                healthState: diagnosticState(
                  tunnelStatus,
                  pathProbeResult,
                  runtimeConfig: runtimeConfig,
                ),
              ),
              if (tunnelStatus.runtime.hasEvidence ||
                  hostDiagnostics?.hasDiagnostics == true) ...[
                const SizedBox(height: 8),
                TunnelDiagnosticsMetrics(
                  status: tunnelStatus,
                  hostDiagnostics: hostDiagnostics,
                  profileName: profile?.sourceName ?? '',
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class DiagnosticsOverviewCard extends StatelessWidget {
  const DiagnosticsOverviewCard({
    required this.profile,
    required this.runtimeConfig,
    required this.smartRouting,
    required this.compileWarningCount,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.notificationPermission,
    required this.pathProbeResult,
    required this.exportingDiagnostics,
    required this.onExportDiagnostics,
    super.key,
  });

  final ProfileView? profile;
  final RuntimeConfigView runtimeConfig;
  final bool smartRouting;
  final int compileWarningCount;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final NotificationPermissionView? notificationPermission;
  final PathProbeResultView? pathProbeResult;
  final bool exportingDiagnostics;
  final VoidCallback onExportDiagnostics;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final findings = diagnosticFindings(
      t: t,
      profile: profile,
      runtimeConfig: runtimeConfig,
      smartRouting: smartRouting,
      compileWarningCount: compileWarningCount,
      tunnelStatus: tunnelStatus,
      hostDiagnostics: hostDiagnostics,
      notificationPermission: notificationPermission,
      pathProbeResult: pathProbeResult,
    );
    final errors =
        findings.where((item) => item.severity == DiagnosticSeverity.error);
    final warnings =
        findings.where((item) => item.severity == DiagnosticSeverity.warning);
    final ok = findings.where((item) => item.severity == DiagnosticSeverity.ok);
    final presentation = diagnosticsOverviewPresentation(findings);
    return Semantics(
      identifier: diagnosticsOverviewSemanticsIdentifier,
      container: true,
      child: Card(
        margin: EdgeInsets.zero,
        child: Padding(
          padding: const EdgeInsets.all(NetPilotSpacing.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(
                    errors.isNotEmpty
                        ? Icons.error_outline
                        : warnings.isNotEmpty
                            ? Icons.notifications_none_outlined
                            : Icons.health_and_safety_outlined,
                    color: errors.isNotEmpty
                        ? colors.error
                        : warnings.isNotEmpty
                            ? colors.secondary
                            : colors.primary,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      t.diagnosticOverview,
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                  ),
                  Semantics(
                    identifier: diagnosticsExportSemanticsIdentifier,
                    child: OutlinedButton.icon(
                      onPressed:
                          exportingDiagnostics ? null : onExportDiagnostics,
                      icon: exportingDiagnostics
                          ? const SizedBox.square(
                              dimension: 18,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.ios_share_outlined),
                      label: Text(t.exportDiagnostics),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  Metric(label: t.diagnosticErrors, value: '${errors.length}'),
                  Metric(
                    label: t.diagnosticWarnings,
                    value: '${warnings.length}',
                  ),
                  Metric(label: t.diagnosticOk, value: '${ok.length}'),
                ],
              ),
              const SizedBox(height: 8),
              for (final finding in presentation.primary)
                DiagnosticFindingTile(finding: finding),
              if (presentation.details.isNotEmpty)
                Semantics(
                  identifier: diagnosticsOverviewDetailsSemanticsIdentifier,
                  child: ExpansionTile(
                    tilePadding: EdgeInsets.zero,
                    childrenPadding: EdgeInsets.zero,
                    shape: const Border(),
                    collapsedShape: const Border(),
                    title: Text(
                      t.diagnosticMoreChecks(presentation.details.length),
                    ),
                    children: [
                      for (final finding in presentation.details)
                        DiagnosticFindingTile(finding: finding),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class DiagnosticFindingTile extends StatelessWidget {
  const DiagnosticFindingTile({required this.finding, super.key});

  final DiagnosticFinding finding;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final color = switch (finding.severity) {
      DiagnosticSeverity.error => colors.error,
      DiagnosticSeverity.warning => colors.tertiary,
      DiagnosticSeverity.ok => colors.primary,
      DiagnosticSeverity.info => colors.outline,
    };
    final icon = switch (finding.severity) {
      DiagnosticSeverity.error => Icons.error_outline,
      DiagnosticSeverity.warning => Icons.warning_amber_outlined,
      DiagnosticSeverity.ok => Icons.check_circle_outline,
      DiagnosticSeverity.info => Icons.info_outline,
    };
    return ListTile(
      dense: true,
      contentPadding: EdgeInsets.zero,
      leading: Icon(icon, color: color),
      title: Text(finding.title),
      subtitle: Text(
        [
          finding.detail,
          if (finding.action.isNotEmpty) finding.action,
        ].join(' · '),
      ),
    );
  }
}
