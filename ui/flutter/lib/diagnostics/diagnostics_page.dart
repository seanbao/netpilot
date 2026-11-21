import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../control/control_widgets.dart';
import '../design/experience_components.dart';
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
    this.onOpenDnsDiagnostics,
    this.showReadiness = true,
    this.showTunnelActions = true,
    super.key,
  });

  final VoidCallback? onOpenDnsDiagnostics;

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
  final VoidCallback? onProbe;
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
    String text(String zh, String en) => context.t.isZh ? zh : en;
    final sourceConfig = runtimeConfig;
    final evidenceScope = sourceConfig == null
        ? null
        : scopeRuntimeEvidenceToCurrentTunnelSession(
            config: sourceConfig,
            tunnelStatus: tunnelStatus,
          );
    final config = evidenceScope?.config;
    return Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: const BoxConstraints(
          maxWidth: NetPilotLayout.maximumContentWidth,
        ),
        child: Semantics(
          identifier: diagnosticsPageScrollSemanticsIdentifier,
          child: ListView(
            key: diagnosticsPageScrollKey,
            keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
            restorationId: diagnosticsPageScrollSemanticsIdentifier,
            padding: NetPilotLayout.pagePadding,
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
                const SizedBox(height: 10),
                Align(
                  alignment: Alignment.centerLeft,
                  child: Semantics(
                    identifier: diagnosticsExportSemanticsIdentifier,
                    child: OutlinedButton.icon(
                      onPressed: exportDiagnosticsInProgress
                          ? null
                          : onExportDiagnostics,
                      icon: exportDiagnosticsInProgress
                          ? const SizedBox.square(
                              dimension: 18,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.ios_share_outlined, size: 17),
                      label: Text(context.t.exportDiagnostics),
                    ),
                  ),
                ),
              ] else ...[
                DiagnosticsOverviewCard(
                  evidenceScope: evidenceScope,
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
                  const SizedBox(height: 10),
                  ReadinessCard(
                    profile: profile,
                    runtimeConfig: config,
                    tunnelStatus: tunnelStatus,
                    notificationPermission: notificationPermission,
                    onOpenAppSettings: onOpenAppSettings,
                  ),
                ],
                const SizedBox(height: 10),
                _CurrentConnectionCard(
                  profile: profile,
                  evidenceScope: evidenceScope!,
                  tunnelStatus: tunnelStatus,
                  hostDiagnostics: hostDiagnostics,
                  pathProbeResult: result,
                ),
                const SizedBox(height: 10),
                if (onOpenDnsDiagnostics != null) ...[
                  Semantics(
                    identifier: 'netpilot.diagnostics.dns_records',
                    child: ExperienceSection(
                      child: ListTile(
                        key: const ValueKey('diagnostics-dns-records'),
                        leading: const ExperienceIconTile(
                          Icons.dns_outlined,
                          tone: ExperienceTone.action,
                          size: 32,
                        ),
                        title: Text(text('DNS 解析记录', 'DNS records')),
                        subtitle: Text(text('查看近期解析与失败，按当前配置有限重查',
                            'Review recent lookups and failures; retry within the current configuration')),
                        trailing:
                            const Icon(Icons.chevron_right_rounded, size: 19),
                        onTap: busy ? null : onOpenDnsDiagnostics,
                      ),
                    ),
                  ),
                  const SizedBox(height: 10),
                ],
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
                if (onProbe != null) ...[
                  const SizedBox(height: 10),
                  PathDiagnosticsPanel(
                    evidenceScope: evidenceScope,
                    profile: profile,
                    runtimeConfig: config,
                    busy: busy,
                    stopInProgress: tunnelStopInProgress,
                    failureResolutionInProgress:
                        tunnelFailureResolutionInProgress,
                    tunnelStatus: tunnelStatus,
                    hostDiagnostics: hostDiagnostics,
                    probeUrlController: probeUrlController,
                    result: result,
                    onProbe: onProbe!,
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
            ],
          ),
        ),
      ),
    );
  }
}

class _CurrentConnectionCard extends StatelessWidget {
  const _CurrentConnectionCard({
    required this.profile,
    required this.evidenceScope,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.pathProbeResult,
  });

  final ProfileView? profile;
  final RuntimeSessionScope evidenceScope;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final PathProbeResultView? pathProbeResult;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      identifier: diagnosticsCurrentConnectionSemanticsIdentifier,
      container: true,
      child: ExperienceSection(
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  const ExperienceIconTile(Icons.sensors_rounded, size: 32),
                  const SizedBox(width: 8),
                  Expanded(
                    child: ExperienceSectionHeading(context.t.connection,
                        compact: true),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              TunnelStatusPanel(
                status: tunnelStatus,
                healthState: diagnosticState(
                  tunnelStatus,
                  pathProbeResult,
                  runtimeConfig: evidenceScope.config,
                  evidenceScope: evidenceScope,
                  desktopHost: context.t.isDesktop,
                ),
              ),
              if (tunnelStatus.runtime.hasEvidence ||
                  hostDiagnostics?.hasDiagnostics == true) ...[
                const SizedBox(height: 8),
                ExpansionTile(
                  tilePadding: EdgeInsets.zero,
                  title: Text(context.t.diagnosticRuntimeDetails),
                  children: [
                    TunnelDiagnosticsMetrics(
                      status: tunnelStatus,
                      hostDiagnostics: hostDiagnostics,
                      profileName: profile?.sourceName ?? '',
                    )
                  ],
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
    this.evidenceScope,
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
  final RuntimeSessionScope? evidenceScope;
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
    final scope = evidenceScope ??
        scopeRuntimeEvidenceToCurrentTunnelSession(
            config: runtimeConfig, tunnelStatus: tunnelStatus);
    final findings = diagnosticFindings(
      evidenceScope: scope,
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
    final nextAction = presentation.primary
        .where((finding) => finding.action.isNotEmpty)
        .firstOrNull
        ?.action;
    final currentObservations = scope.hasCurrentTunnelOwner
        ? scope.config.observations
        : const <RuntimeObservationView>[];
    final receiving = currentObservations
        .where((observation) => observation.downloadBytes > 0)
        .length;
    Widget overviewFact(String title, String value) => Container(
          width: double.infinity,
          padding: const EdgeInsets.all(8),
          decoration: BoxDecoration(
            color: colors.surfaceContainerLow,
            borderRadius: BorderRadius.circular(6),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(title, style: Theme.of(context).textTheme.labelLarge),
              Text(value, style: Theme.of(context).textTheme.bodySmall),
            ],
          ),
        );
    final observed = overviewFact(
      t.diagnosticKnown,
      currentObservations.isEmpty
          ? t.diagnosticNoCurrentEvidence
          : t.diagnosticCurrentEvidence(currentObservations.length, receiving),
    );
    final limits =
        overviewFact(t.diagnosticUnknown, t.diagnosticTrafficUnknown);
    return Semantics(
      identifier: diagnosticsOverviewSemanticsIdentifier,
      container: true,
      child: ExperienceSection(
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              OverflowBar(
                alignment: MainAxisAlignment.spaceBetween,
                overflowAlignment: OverflowBarAlignment.start,
                spacing: 8,
                overflowSpacing: 8,
                children: [
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      ExperienceIconTile(
                        errors.isNotEmpty
                            ? Icons.error_outline
                            : warnings.isNotEmpty
                                ? Icons.notifications_none_outlined
                                : Icons.health_and_safety_outlined,
                        size: 32,
                        tone: errors.isNotEmpty
                            ? ExperienceTone.error
                            : warnings.isNotEmpty
                                ? ExperienceTone.caution
                                : ExperienceTone.action,
                      ),
                      const SizedBox(width: 8),
                      Flexible(
                        child: ExperienceSectionHeading(t.diagnosticOverview,
                            compact: true),
                      ),
                    ],
                  ),
                  Semantics(
                    identifier: diagnosticsExportSemanticsIdentifier,
                    child: Tooltip(
                      message: t.diagnosticExportPrivacyTitle,
                      child: OutlinedButton.icon(
                        onPressed:
                            exportingDiagnostics ? null : onExportDiagnostics,
                        icon: exportingDiagnostics
                            ? const SizedBox.square(
                                dimension: 18,
                                child:
                                    CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Icon(Icons.ios_share_outlined),
                        label: Text(t.exportDiagnostics),
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Container(
                width: double.infinity,
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                decoration: BoxDecoration(
                    color: Color.alphaBlend(
                        colors.primary.withValues(alpha: .1),
                        colors.surfaceContainerLow),
                    border: Border.all(color: colors.outlineVariant),
                    borderRadius: BorderRadius.circular(NetPilotRadii.control)),
                child: Text.rich(TextSpan(children: [
                  TextSpan(
                      text: '${t.diagnosticNext} · ',
                      style: Theme.of(context)
                          .textTheme
                          .labelLarge
                          ?.copyWith(color: colors.primary)),
                  TextSpan(text: nextAction ?? t.diagnosticNextTraffic),
                ])),
              ),
              const SizedBox(height: 8),
              LayoutBuilder(builder: (context, bounds) {
                final split = bounds.maxWidth >= 480 &&
                    MediaQuery.textScalerOf(context).scale(1) <= 1.3;
                return split
                    ? Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Expanded(child: observed),
                          const SizedBox(width: 6),
                          Expanded(child: limits),
                        ],
                      )
                    : Column(children: [
                        observed,
                        const SizedBox(height: 6),
                        limits,
                      ]);
              }),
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
    final tone = switch (finding.severity) {
      DiagnosticSeverity.error => ExperienceTone.error,
      DiagnosticSeverity.warning => ExperienceTone.caution,
      DiagnosticSeverity.ok => ExperienceTone.positive,
      DiagnosticSeverity.info => ExperienceTone.neutral,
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
      leading: ExperienceIconTile(icon, tone: tone),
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
