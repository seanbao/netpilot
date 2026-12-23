import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../diagnostics/start_network_guidance.dart';
import '../widgets/tunnel_presentation.dart';

enum HomeStatusPrimaryAction {
  importProfile,
  openProfileDraft,
  startTunnel,
  openDiagnostics,
  recheckStatus,
}

/// Describes the VPN session. Reachability remains a separate health conclusion.
String homeConnectionLabel(AppStrings t, TunnelLifecycleStateView state) =>
    tunnelOutcomeLabel(t, state);

final class HomeStatusExplanation {
  const HomeStatusExplanation({
    required this.conclusion,
    required this.evidence,
    required this.routingScope,
    required this.effectTiming,
    required this.nextStep,
    required this.primaryAction,
    required this.primaryActionLabel,
  });

  final String conclusion;
  final String evidence;
  final String routingScope;
  final String effectTiming;
  final String nextStep;
  final HomeStatusPrimaryAction? primaryAction;
  final String primaryActionLabel;
}

String homeHealthConclusion(
  AppStrings t,
  VpnReadinessState state, {
  TunnelLifecycleStateView? lifecycle,
}) =>
    switch (state) {
      VpnReadinessState.profileRequired => t.simpleHealthProfileRequired,
      VpnReadinessState.ready => t.simpleHealthReady,
      VpnReadinessState.pending =>
        lifecycle == TunnelLifecycleStateView.stopping
            ? t.simpleHealthStopping
            : t.simpleHealthPending,
      VpnReadinessState.runningHealthy => t.simpleHealthRunning,
      VpnReadinessState.runningUnhealthy => t.simpleHealthRunningUnhealthy,
      VpnReadinessState.error => t.simpleHealthError,
    };

HomeStatusExplanation homeStatusExplanation({
  required AppStrings t,
  required ProfileView? profile,
  required bool profileAuthorityUnavailable,
  required RuntimeConfigView? runtimeConfig,
  required TunnelStatusView tunnelStatus,
  required bool smartRouting,
  bool hasProfileDraft = false,
  bool busy = false,
  bool startInProgress = false,
  bool stopInProgress = false,
  bool statusReadUnconfirmed = false,
}) {
  final hasProfile = profile != null;
  final tunnelAction = TunnelActionState(
    status: tunnelStatus,
    hasProfile: hasProfile,
    busy: busy,
    startInProgress: startInProgress,
    stopInProgress: stopInProgress,
  );
  final readiness = vpnReadiness(
    desktopHost: t.isDesktop,
    hasProfile: hasProfile,
    tunnelStatus: tunnelStatus,
  );
  final stopAwaitingConfirmation = tunnelAction.stopAwaitingConfirmation;
  final outcome = tunnelAction.isPreparingStart
      ? t.preparingConnection
      : switch (tunnelStatus.lifecycle.state) {
          TunnelLifecycleStateView.stopped ||
          TunnelLifecycleStateView.stopping =>
            connectionStatusLabel(
              t,
              tunnelStatus,
              stopInProgress: stopInProgress,
            ),
          final state => homeConnectionLabel(t, state),
        };
  final conclusion = profileAuthorityUnavailable
      ? '$outcome · ${t.statusProfileAuthoritySyncing}'
      : switch (readiness.state) {
          VpnReadinessState.runningUnhealthy =>
            '$outcome · ${t.isZh ? '需要检查' : 'Needs attention'}',
          VpnReadinessState.error => t.simpleHealthError,
          _ => outcome,
        };
  final stage = _currentStartStage(t, tunnelStatus);
  final networkIssue = t.isDesktop ||
          tunnelAction.isPreparingStart ||
          stopInProgress ||
          profileAuthorityUnavailable ||
          !hasProfile
      ? null
      : tunnelStatus.lastStartNetworkIssue;
  final evidence = networkIssue?.reason(t) ??
      stage ??
      (tunnelAction.isPreparingStart
          ? t.statusEvidencePreparing
          : stopAwaitingConfirmation
              ? t.connectionStopAwaitingConfirmationBody
              : _statusEvidence(
                  t,
                  readiness.state,
                  profileAuthorityUnavailable: profileAuthorityUnavailable,
                  observedAt: tunnelStatus.runtime.observedAt,
                ));
  final routingScope = _routingScope(
    t,
    runtimeConfig: runtimeConfig,
    smartRouting: smartRouting,
    profileAuthorityUnavailable: profileAuthorityUnavailable,
  );
  final effectTiming = runtimeConfig == null
      ? t.statusEffectUnknown
      : t.routingInterventionEffectBody(smartRouting);
  var action = _primaryAction(
    readiness.state,
    profileAuthorityUnavailable: profileAuthorityUnavailable,
    hasProfileDraft: hasProfileDraft,
  );
  final preparingProfile = action == HomeStatusPrimaryAction.importProfile ||
      action == HomeStatusPrimaryAction.openProfileDraft;
  if ((action == HomeStatusPrimaryAction.startTunnel &&
          (!tunnelAction.canStart || runtimeConfig == null)) ||
      (preparingProfile && busy)) {
    action = null;
  }
  if (statusReadUnconfirmed || stopAwaitingConfirmation) {
    action = HomeStatusPrimaryAction.recheckStatus;
  }
  return HomeStatusExplanation(
    conclusion:
        statusReadUnconfirmed ? t.connectionStatusUnconfirmed : conclusion,
    evidence: statusReadUnconfirmed ? t.tunnelStatusReadWarning : evidence,
    routingScope: routingScope,
    effectTiming: effectTiming,
    nextStep: statusReadUnconfirmed || stopAwaitingConfirmation
        ? t.recheckStatus
        : tunnelAction.isPreparingStart
            ? t.statusNextPending
            : networkIssue?.nextStep(t) ??
                _nextStep(
                  t,
                  readiness.state,
                  profileAuthorityUnavailable: profileAuthorityUnavailable,
                  hasProfileDraft: hasProfileDraft,
                ),
    primaryAction: action,
    primaryActionLabel:
        networkIssue != null && action == HomeStatusPrimaryAction.startTunnel
            ? t.retry
            : _primaryActionLabel(t, action, readiness.state),
  );
}

// The host appends one fixed stage to the current snapshot. Historical events and
// arbitrary native details never become connection-detail text.
String? _currentStartStage(AppStrings t, TunnelStatusView status) {
  return switch (status.currentStartStage) {
    'vpn_start_stage=waiting_for_underlay' =>
      t.isZh ? '正在等待 Wi-Fi 或移动网络就绪' : 'Waiting for Wi-Fi or mobile data',
    'vpn_start_stage=validating_config' => t.isZh
        ? '正在通过当前物理网络准备配置资源'
        : 'Preparing configuration resources on the physical network',
    'vpn_start_stage=establishing_tun' =>
      t.isZh ? '正在建立 VPN 接口' : 'Establishing the VPN interface',
    'vpn_start_stage=applying_config' =>
      t.isZh ? '正在应用已准备的配置' : 'Applying the prepared configuration',
    'vpn_start_stage=starting_tun' =>
      t.isZh ? '正在启动 VPN 流量处理' : 'Starting VPN traffic handling',
    'vpn_start_stage=awaiting_monitor' =>
      t.isZh ? '正在等待连接监控就绪' : 'Waiting for the connection monitor',
    _ => null,
  };
}

String _statusEvidence(
  AppStrings t,
  VpnReadinessState state, {
  required bool profileAuthorityUnavailable,
  required int? observedAt,
}) {
  if (profileAuthorityUnavailable) {
    return t.statusEvidenceProfileSync;
  }
  final evidence = switch (state) {
    VpnReadinessState.profileRequired => t.statusEvidenceProfileRequired,
    VpnReadinessState.ready => t.statusEvidenceReady,
    VpnReadinessState.pending => t.statusEvidencePending,
    VpnReadinessState.runningHealthy => t.statusEvidenceRunning,
    VpnReadinessState.runningUnhealthy => t.statusEvidenceRunningIncomplete,
    VpnReadinessState.error => t.statusEvidenceError,
  };
  if (observedAt == null || observedAt <= 0) return evidence;
  final observed = DateTime.fromMillisecondsSinceEpoch(observedAt).toLocal();
  String two(int value) => value.toString().padLeft(2, '0');
  final time = '${observed.year}-${two(observed.month)}-${two(observed.day)} '
      '${two(observed.hour)}:${two(observed.minute)}:${two(observed.second)}';
  return t.statusEvidenceWithTime(evidence, time);
}

String _routingScope(
  AppStrings t, {
  required RuntimeConfigView? runtimeConfig,
  required bool smartRouting,
  required bool profileAuthorityUnavailable,
}) {
  if (profileAuthorityUnavailable || runtimeConfig == null) {
    return t.statusRoutingUnknown;
  }
  final fixedCount = runtimeConfig.ruleOverlays
      .where((rule) => rule.enabled && rule.fixedPath != null)
      .length;
  final candidateCount = runtimeConfig.ruleOverlays
      .where(
        (rule) =>
            rule.enabled &&
            rule.fixedPath == null &&
            rule.candidatePaths.isNotEmpty,
      )
      .length;
  return t.routingInterventionHomeSummary(
    smartRouting,
    fixedCount,
    candidateCount,
  );
}

HomeStatusPrimaryAction? _primaryAction(
  VpnReadinessState state, {
  required bool profileAuthorityUnavailable,
  required bool hasProfileDraft,
}) {
  if (profileAuthorityUnavailable) return null;
  return switch (state) {
    VpnReadinessState.profileRequired => hasProfileDraft
        ? HomeStatusPrimaryAction.openProfileDraft
        : HomeStatusPrimaryAction.importProfile,
    VpnReadinessState.ready => HomeStatusPrimaryAction.startTunnel,
    VpnReadinessState.pending => null,
    VpnReadinessState.runningHealthy ||
    VpnReadinessState.runningUnhealthy ||
    VpnReadinessState.error =>
      HomeStatusPrimaryAction.openDiagnostics,
  };
}

String _primaryActionLabel(
  AppStrings t,
  HomeStatusPrimaryAction? action,
  VpnReadinessState state,
) =>
    switch (action) {
      HomeStatusPrimaryAction.importProfile => t.importProfile,
      HomeStatusPrimaryAction.openProfileDraft => t.resumeProfileDraft,
      HomeStatusPrimaryAction.startTunnel => t.connect,
      HomeStatusPrimaryAction.recheckStatus => t.recheckStatus,
      HomeStatusPrimaryAction.openDiagnostics =>
        state == VpnReadinessState.runningHealthy
            ? t.viewRuntimeEvidence
            : t.diagnostics,
      null => '',
    };

String _nextStep(
  AppStrings t,
  VpnReadinessState state, {
  required bool profileAuthorityUnavailable,
  required bool hasProfileDraft,
}) {
  if (profileAuthorityUnavailable) return t.statusNextWaitForProfile;
  return switch (state) {
    VpnReadinessState.profileRequired =>
      hasProfileDraft ? t.resumeProfileDraftBody : t.statusNextImportProfile,
    VpnReadinessState.ready => t.statusNextStart,
    VpnReadinessState.pending => t.statusNextPending,
    VpnReadinessState.runningHealthy => t.statusNextVerifyTraffic,
    VpnReadinessState.runningUnhealthy => t.statusNextOpenDiagnostics,
    VpnReadinessState.error => t.statusNextRecover,
  };
}
