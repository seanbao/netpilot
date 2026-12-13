import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../control/control_widgets.dart';
import '../design/atlas_sections.dart';
import '../design/experience_components.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_widgets.dart';
import '../widgets/tunnel_presentation.dart';
import 'diagnostic_findings.dart';
import 'path_diagnostics_panel.dart';
import 'runtime_observations_panel.dart';
import 'runtime_session_scope.dart';
import 'runtime_traffic_summary.dart';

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
    this.onRefreshOverview,
    this.showReadiness = true,
    this.showTunnelActions = true,
    super.key,
  });

  final VoidCallback? onOpenDnsDiagnostics;
  final VoidCallback? onRefreshOverview;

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
    final sourceConfig = runtimeConfig;
    final evidenceScope = sourceConfig == null
        ? null
        : scopeRuntimeEvidenceToCurrentTunnelSession(
            config: sourceConfig,
            tunnelStatus: tunnelStatus,
          );
    final config = evidenceScope?.config;
    return _DiagnosticsSections(builder: (context, sections, layout) {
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
              padding: layout.padding.copyWith(top: layout.gap),
              children: [
                // Both jump targets must be laid out, even when several screens of
                // records separate the shortcut from the probe form.
                Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      SizedBox(key: sections.summary),
                      if (config == null) ...[
                        _DiagnosticsSummary(
                            layout: layout,
                            primary: !hasSavedProfiles &&
                                    (profileHydration == null ||
                                        profileHydration!.status ==
                                            ProfileHydrationStatus
                                                .noActiveProfile)
                                ? SetupCard(
                                    busy: busy,
                                    onPickFile: onPickFile,
                                    onOpenConfig: onOpenConfig,
                                  )
                                : profileHydration != null
                                    ? ProfileHydrationCard(
                                        state: profileHydration!,
                                        hasSavedProfiles: hasSavedProfiles,
                                        onRetry: onRetryProfileHydration,
                                      )
                                    : const SizedBox.shrink(),
                            secondary: [
                              AtlasNote(context.t.diagnosticExportPrivacyTitle,
                                  context.t.diagnosticExportPrivacyBody),
                              Align(
                                alignment: Alignment.centerLeft,
                                child: Semantics(
                                  identifier:
                                      diagnosticsExportSemanticsIdentifier,
                                  child: OutlinedButton.icon(
                                    onPressed: exportDiagnosticsInProgress
                                        ? null
                                        : onExportDiagnostics,
                                    icon: exportDiagnosticsInProgress
                                        ? const SizedBox.square(
                                            dimension: 18,
                                            child: CircularProgressIndicator(
                                                strokeWidth: 2),
                                          )
                                        : const Icon(Icons.ios_share_outlined,
                                            size: 17),
                                    label: Text(context.t.exportDiagnostics),
                                  ),
                                ),
                              ),
                            ]),
                      ] else ...[
                        _DiagnosticsSummary(
                            layout: layout,
                            primary: DiagnosticsOverviewCard(
                              onRefresh:
                                  onRefreshOverview ?? onRefreshRuntimeData,
                              refreshing: runtimeRefreshInProgress,
                              onInspectConnections: sections.showFailures,
                              onInspectProbe: onProbe == null
                                  ? null
                                  : () => sections.jump(sections.probe),
                              notificationActionInReadiness: showReadiness,
                              onOpenSettings: busy ? null : onOpenAppSettings,
                              shortcuts: _DiagnosticsShortcuts(
                                onConnections: () =>
                                    sections.jump(sections.connections),
                                onProbe: onProbe == null
                                    ? null
                                    : () => sections.jump(sections.probe),
                                onDns: onOpenDnsDiagnostics,
                                busy: busy,
                              ),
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
                            secondary: [
                              if (showReadiness)
                                ReadinessCard(
                                  compactLabels: true,
                                  profile: profile,
                                  runtimeConfig: config,
                                  tunnelStatus: tunnelStatus,
                                  notificationPermission:
                                      notificationPermission,
                                  onOpenAppSettings: onOpenAppSettings,
                                ),
                              _CurrentConnectionCard(
                                showReadiness: showReadiness,
                                profile: profile,
                                evidenceScope: evidenceScope!,
                                tunnelStatus: tunnelStatus,
                                hostDiagnostics: hostDiagnostics,
                                pathProbeResult: result,
                              ),
                            ]),
                        SizedBox(key: sections.connections, height: layout.gap),
                        RuntimeObservationsPanel(
                          reviewFailures: sections.reviewFailures,
                          onBackToOverview: () =>
                              sections.jump(sections.summary),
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
                          SizedBox(key: sections.probe, height: layout.gap),
                          PathDiagnosticsPanel(
                            onBackToOverview: () =>
                                sections.jump(sections.summary),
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
                    ]),
              ],
            ),
          ),
        ),
      );
    });
  }
}

class _DiagnosticsSections extends StatefulWidget {
  const _DiagnosticsSections({required this.builder});
  final Widget Function(
      BuildContext, _DiagnosticsSectionsState, AtlasPageLayout) builder;

  @override
  State<_DiagnosticsSections> createState() => _DiagnosticsSectionsState();
}

class _DiagnosticsSectionsState extends State<_DiagnosticsSections> {
  final summary = GlobalKey();
  final connections = GlobalKey();
  final probe = GlobalKey();
  final reviewFailures = ValueNotifier(0);

  void showFailures() => reviewFailures.value++;

  @override
  void dispose() {
    reviewFailures.dispose();
    super.dispose();
  }

  void jump(GlobalKey anchor) {
    final target = anchor.currentContext;
    if (target == null) return;
    FocusManager.instance.primaryFocus?.unfocus();
    Scrollable.ensureVisible(target,
        duration: MediaQuery.disableAnimationsOf(target)
            ? Duration.zero
            : const Duration(milliseconds: 260),
        curve: Curves.easeOutCubic);
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(
        builder: (context, bounds) {
          return widget.builder(
              context, this, AtlasPageLayout(bounds.maxWidth));
        },
      );
}

class _DiagnosticsShortcuts extends StatelessWidget {
  const _DiagnosticsShortcuts(
      {required this.onConnections,
      required this.onProbe,
      required this.onDns,
      required this.busy});
  final VoidCallback onConnections;
  final VoidCallback? onProbe;
  final VoidCallback? onDns;
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    Widget shortcut(
            String id, String label, IconData icon, VoidCallback? onTap) =>
        TextButton.icon(
          key: ValueKey(id),
          style: TextButton.styleFrom(
            backgroundColor: colors.primaryContainer,
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
            minimumSize: const Size(48, 48),
            shape:
                RoundedRectangleBorder(borderRadius: BorderRadius.circular(15)),
            textStyle: Theme.of(context)
                .textTheme
                .labelMedium
                ?.copyWith(fontWeight: FontWeight.w700),
          ),
          onPressed: onTap,
          icon: Icon(icon, size: 17),
          label: Text(label),
        );
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      children: [
        shortcut('diagnostics-connections', t.isZh ? '查连接' : 'Connections',
            Icons.manage_search_rounded, onConnections),
        if (onProbe != null)
          shortcut('diagnostics-probe', t.isZh ? '测线路' : 'Path test',
              Icons.speed_rounded, onProbe),
        if (onDns != null)
          Semantics(
              identifier: 'netpilot.diagnostics.dns_records',
              child: shortcut(
                  'diagnostics-dns-records',
                  t.isZh ? 'DNS 解析' : 'DNS lookups',
                  Icons.dns_outlined,
                  busy ? null : onDns)),
      ],
    );
  }
}

/// Keep the overview and controls mounted when folding or rotating.
class _DiagnosticsSummary extends StatelessWidget {
  const _DiagnosticsSummary(
      {required this.layout, required this.primary, required this.secondary});

  final AtlasPageLayout layout;
  final Widget primary;
  final List<Widget> secondary;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
        builder: (context, bounds) {
          final split = layout.split &&
              bounds.maxWidth >= 650 &&
              MediaQuery.textScalerOf(context).scale(1) <= 1.5;
          final columnWidth =
              split ? (bounds.maxWidth - layout.gap) / 2 : bounds.maxWidth;
          return Wrap(
            spacing: layout.gap,
            runSpacing: layout.gap,
            children: [
              SizedBox(width: columnWidth, child: primary),
              SizedBox(
                  width: columnWidth,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: layout.gap,
                    children: secondary,
                  )),
            ],
          );
        },
      );
}

class _CurrentConnectionCard extends StatelessWidget {
  const _CurrentConnectionCard({
    required this.showReadiness,
    required this.profile,
    required this.evidenceScope,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.pathProbeResult,
  });

  final bool showReadiness;
  final ProfileView? profile;
  final RuntimeSessionScope evidenceScope;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final PathProbeResultView? pathProbeResult;

  @override
  Widget build(BuildContext context) {
    final runtime = tunnelStatus.runtime;
    final lifecycle = tunnelStatus.lifecycle;
    final settled = showReadiness &&
        lifecycle.state == TunnelLifecycleStateView.running &&
        lifecycle.message.isEmpty &&
        lifecycle.artifactApply.state == TunnelArtifactApplyStateView.applied &&
        !lifecycle.artifactApply.recoveryRequired &&
        runtime.transition.phase == TunnelTransitionPhaseView.idle &&
        runtime.hostRuntimeActive == true &&
        runtime.ingressActive == true &&
        runtime.proxyEngineActive(desktopHost: context.t.isDesktop) == true &&
        runtime.monitor?.connectionState ==
            RuntimeMonitorConnectionStateView.connected;
    return Semantics(
      identifier: diagnosticsCurrentConnectionSemanticsIdentifier,
      container: true,
      child: ExperienceSection(
        radius: 21,
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              if (settled)
                _SessionTraffic(scope: evidenceScope)
              else ...[
                Row(
                  children: [
                    const ExperienceIconTile(Icons.sensors_rounded,
                        size: 34, tone: ExperienceTone.action),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Semantics(
                          header: true,
                          child: Text(context.t.connection,
                              style: Theme.of(context).textTheme.titleLarge)),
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
              ],
              if (tunnelStatus.runtime.hasEvidence ||
                  hostDiagnostics?.hasDiagnostics == true) ...[
                const SizedBox(height: 8),
                ExpansionTile(
                  key: ValueKey((
                    'diagnostic-session-details',
                    profile?.id,
                    tunnelStatus.lifecycle.state
                  )),
                  initiallyExpanded: switch (tunnelStatus.lifecycle.state) {
                    TunnelLifecycleStateView.starting ||
                    TunnelLifecycleStateView.failed =>
                      true,
                    _ => false,
                  },
                  tilePadding: EdgeInsets.zero,
                  title: Text(context.t.diagnosticRuntimeDetails,
                      style: Theme.of(context).textTheme.labelLarge?.copyWith(
                          color: Theme.of(context).colorScheme.primary)),
                  collapsedShape: const Border(),
                  shape: const Border(),
                  children: [
                    if (settled)
                      TunnelStatusPanel(
                        status: tunnelStatus,
                        healthState: diagnosticState(
                            tunnelStatus, pathProbeResult,
                            runtimeConfig: evidenceScope.config,
                            evidenceScope: evidenceScope,
                            desktopHost: context.t.isDesktop),
                      ),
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

class _SessionTraffic extends StatelessWidget {
  const _SessionTraffic({required this.scope});
  final RuntimeSessionScope scope;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final summary = summarizeRuntimeTraffic(scope.config.observations);
    final segments = [
      if (summary.bidirectional > 0)
        (
          t.isZh ? '双向收发' : 'Two-way',
          summary.bidirectional,
          ExperienceColors.positive
        ),
      if (summary.uploadOnly > 0)
        (
          t.isZh ? '仅发送' : 'Sent only',
          summary.uploadOnly,
          theme.colorScheme.primary
        ),
      if (summary.downloadOnly > 0)
        (
          t.isZh ? '仅接收' : 'Received only',
          summary.downloadOnly,
          NetPilotTheme.ink
        ),
      if (summary.noTraffic > 0)
        (
          t.isZh ? '无流量' : 'No traffic',
          summary.noTraffic,
          theme.colorScheme.outline
        ),
    ];
    return Column(
      key: const ValueKey('diagnostics-current-traffic'),
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(children: [
          const ExperienceIconTile(Icons.swap_vert_rounded,
              size: 30, tone: ExperienceTone.action),
          const SizedBox(width: 8),
          Expanded(
              child: Text(t.isZh ? '本次连接 · 近期记录' : 'Recent session records',
                  style: theme.textTheme.titleMedium)),
          if (summary.total > 0)
            Text('${summary.total}', style: theme.textTheme.titleLarge),
        ]),
        const SizedBox(height: 12),
        if (summary.total == 0)
          Text(t.diagnosticNoCurrentEvidence, style: theme.textTheme.bodyMedium)
        else ...[
          ExcludeSemantics(
              child: ClipRRect(
            borderRadius: BorderRadius.circular(8),
            child: Row(children: [
              for (final part in segments)
                Expanded(
                    flex: part.$2, child: Container(height: 6, color: part.$3)),
            ]),
          )),
          const SizedBox(height: 10),
          Wrap(runSpacing: 6, spacing: 16, children: [
            for (final part in segments)
              Row(mainAxisSize: MainAxisSize.min, children: [
                Icon(Icons.circle, size: 7, color: part.$3),
                const SizedBox(width: 5),
                Flexible(
                    child: Text('${part.$1}  ${part.$2}',
                        style: theme.textTheme.labelMedium)),
              ]),
          ]),
        ]
      ],
    );
  }
}

class DiagnosticsOverviewCard extends StatelessWidget {
  const DiagnosticsOverviewCard({
    this.evidenceScope,
    this.onRefresh,
    this.refreshing = false,
    this.shortcuts,
    this.onInspectConnections,
    this.onInspectProbe,
    this.onOpenSettings,
    this.notificationActionInReadiness = false,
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
  final VoidCallback? onRefresh;
  final bool refreshing;
  final Widget? shortcuts;
  final VoidCallback? onInspectConnections;
  final VoidCallback? onInspectProbe;
  final VoidCallback? onOpenSettings;
  final bool notificationActionInReadiness;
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
    final active =
        tunnelStatus.lifecycle.state == TunnelLifecycleStateView.running;
    bool actionInReadiness(DiagnosticFinding item) =>
        notificationActionInReadiness &&
        item.intent == DiagnosticIntent.openSettings;
    final next = presentation.primary
        .where((item) => item.action.isNotEmpty && !actionInReadiness(item))
        .firstOrNull;
    final nextAction = next?.action ??
        (active
            ? t.diagnosticNextTraffic
            : (t.isZh
                ? '连接后访问一次目标，再查看记录。'
                : 'Connect, open the destination, then check its records.'));
    final nextTap = switch (next?.intent) {
      DiagnosticIntent.reviewErrors => onInspectConnections,
      DiagnosticIntent.openSettings => onOpenSettings,
      DiagnosticIntent.refresh => refreshing ? null : onRefresh,
      DiagnosticIntent.exportLog =>
        exportingDiagnostics ? null : onExportDiagnostics,
      DiagnosticIntent.inspectProbe => onInspectProbe,
      null => null,
    };
    final currentObservations = scope.hasCurrentTunnelOwner
        ? scope.config.observations
        : const <RuntimeObservationView>[];
    final receiving = currentObservations
        .where((observation) => observation.downloadBytes > 0)
        .length;
    final theme = Theme.of(context);
    final tone = errors.isNotEmpty
        ? ExperienceTone.error
        : warnings.isNotEmpty
            ? ExperienceTone.caution
            : ExperienceTone.action;
    final (fill, foreground) = tone.palette(colors);
    final details = [
      if (errors.isEmpty && warnings.isEmpty) ...presentation.primary,
      ...presentation.details,
    ];
    final showDetails = details.isNotEmpty;
    final evidence = currentObservations.isEmpty
        ? t.diagnosticNoCurrentEvidence
        : t.diagnosticCurrentEvidence(currentObservations.length, receiving);
    final nextLabel = Text.rich(
        TextSpan(children: [
          TextSpan(
              text: '${t.diagnosticNext} · ',
              style: theme.textTheme.labelLarge
                  ?.copyWith(color: foreground, fontWeight: FontWeight.w800)),
          TextSpan(text: nextAction),
        ]),
        style: theme.textTheme.bodyMedium?.copyWith(height: 1.35));
    Widget count(String label, int value, Color color) {
      final tint = value == 0 ? colors.onSurfaceVariant : color;
      return MergeSemantics(
          child: Row(mainAxisSize: MainAxisSize.min, children: [
        Icon(Icons.circle, size: 7, color: tint),
        const SizedBox(width: 5),
        Flexible(
            child: Text(label,
                style: theme.textTheme.labelMedium
                    ?.copyWith(color: colors.onSurfaceVariant))),
        const SizedBox(width: 4),
        Text('$value',
            style: theme.textTheme.titleSmall
                ?.copyWith(color: tint, fontWeight: FontWeight.w800)),
      ]));
    }

    return Semantics(
      identifier: diagnosticsOverviewSemanticsIdentifier,
      container: true,
      child: ExperienceSection(
        radius: 21,
        child: Padding(
          padding: const EdgeInsets.all(16),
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
                      ExperienceIconTile(Icons.monitor_heart_outlined,
                          size: 32, tone: tone),
                      const SizedBox(width: 8),
                      Flexible(
                          child: Semantics(
                              header: true,
                              child: Text(t.diagnosticOverview,
                                  style: theme.textTheme.titleLarge))),
                    ],
                  ),
                  Wrap(
                      crossAxisAlignment: WrapCrossAlignment.center,
                      spacing: 4,
                      children: [
                        if (onRefresh != null)
                          IconButton(
                            key: const ValueKey('diagnostics-refresh-overview'),
                            tooltip: t.isZh ? '刷新系统诊断' : 'Refresh diagnostics',
                            onPressed: refreshing ? null : onRefresh,
                            icon: refreshing
                                ? const SizedBox.square(
                                    dimension: 18,
                                    child: CircularProgressIndicator(
                                        strokeWidth: 2))
                                : const Icon(Icons.refresh_rounded, size: 20),
                          ),
                        Semantics(
                            identifier: diagnosticsExportSemanticsIdentifier,
                            child: Tooltip(
                              message: t.diagnosticExportPrivacyTitle,
                              child: OutlinedButton.icon(
                                style: OutlinedButton.styleFrom(
                                  foregroundColor: colors.onSurfaceVariant,
                                  side: BorderSide.none,
                                  padding: const EdgeInsets.symmetric(
                                      horizontal: 8, vertical: 6),
                                  minimumSize: const Size(48, 48),
                                ),
                                onPressed: exportingDiagnostics
                                    ? null
                                    : onExportDiagnostics,
                                icon: exportingDiagnostics
                                    ? const SizedBox.square(
                                        dimension: 18,
                                        child: CircularProgressIndicator(
                                            strokeWidth: 2))
                                    : const Icon(Icons.ios_share_outlined,
                                        size: 16),
                                label: Text(t.exportDiagnostics,
                                    style: theme.textTheme.labelMedium),
                              ),
                            )),
                      ]),
                ],
              ),
              const SizedBox(height: 6),
              Wrap(spacing: 18, runSpacing: 6, children: [
                count(t.diagnosticErrors, errors.length, colors.error),
                count(t.diagnosticWarnings, warnings.length,
                    NetPilotTheme.caution),
                count(t.diagnosticOk, ok.length, ExperienceColors.positive),
              ]),
              const SizedBox(height: 10),
              if (errors.isNotEmpty || warnings.isNotEmpty)
                for (final finding in presentation.primary)
                  DiagnosticFindingTile(
                      finding: finding,
                      showAction: finding.action != nextAction &&
                          !actionInReadiness(finding))
              else
                Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Text(evidence, style: theme.textTheme.bodyMedium),
                ),
              Material(
                color: fill,
                borderRadius: BorderRadius.circular(14),
                child: InkWell(
                  borderRadius: BorderRadius.circular(14),
                  key: const ValueKey('diagnostics-next-step'),
                  onTap: nextTap,
                  child: ConstrainedBox(
                    constraints:
                        BoxConstraints(minHeight: nextTap == null ? 0 : 48),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 12, vertical: 10),
                      child: Row(children: [
                        Expanded(child: nextLabel),
                        if (nextTap != null)
                          Icon(Icons.chevron_right_rounded,
                              color: foreground, size: 20),
                      ]),
                    ),
                  ),
                ),
              ),
              if (shortcuts != null) ...[
                const SizedBox(height: 12),
                shortcuts!,
              ],
              if (showDetails)
                Semantics(
                  identifier: diagnosticsOverviewDetailsSemanticsIdentifier,
                  child: ExpansionTile(
                    key: PageStorageKey(
                        ('diagnostic-checks', runtimeConfig.profileId)),
                    tilePadding: EdgeInsets.zero,
                    childrenPadding: EdgeInsets.zero,
                    shape: const Border(),
                    collapsedShape: const Border(),
                    title: Text(t.diagnosticMoreChecks(details.length),
                        style: theme.textTheme.labelLarge
                            ?.copyWith(color: colors.primary)),
                    expandedCrossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (errors.isNotEmpty || warnings.isNotEmpty)
                        Text(evidence, style: theme.textTheme.bodyMedium),
                      Text(t.diagnosticTrafficUnknown,
                          style: theme.textTheme.bodySmall
                              ?.copyWith(color: colors.onSurfaceVariant)),
                      for (final finding in details)
                        DiagnosticFindingTile(
                            finding: finding,
                            showAction: finding.action != nextAction &&
                                !actionInReadiness(finding)),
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
  const DiagnosticFindingTile(
      {required this.finding, this.showAction = true, super.key});

  final DiagnosticFinding finding;
  final bool showAction;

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
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(top: 4, bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ExperienceIconTile(icon, tone: tone, size: 28),
          const SizedBox(width: 10),
          Expanded(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                Text(finding.title, style: theme.textTheme.titleSmall),
                const SizedBox(height: 2),
                Text(finding.detail,
                    style: theme.textTheme.bodyMedium?.copyWith(
                        color: theme.colorScheme.onSurfaceVariant,
                        height: 1.38)),
                if (showAction && finding.action.isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(finding.action,
                      style: theme.textTheme.bodySmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant)),
                ],
              ])),
        ],
      ),
    );
  }
}
