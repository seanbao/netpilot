import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../widgets/tunnel_presentation.dart';

enum HomeStatusPrimaryAction {
  importProfile,
  startTunnel,
  openDiagnostics,
}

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

String homeHealthConclusion(AppStrings t, VpnReadinessState state) =>
    switch (state) {
      VpnReadinessState.profileRequired => t.simpleHealthProfileRequired,
      VpnReadinessState.ready => t.simpleHealthReady,
      VpnReadinessState.pending => t.simpleHealthPending,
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
}) {
  final hasProfile = profile != null;
  final readiness = vpnReadiness(
    hasProfile: hasProfile,
    tunnelStatus: tunnelStatus,
  );
  final outcome = tunnelOutcomeLabel(
    t,
    tunnelStatus.lifecycle.state,
    hasProfile: hasProfile,
  );
  final conclusion = profileAuthorityUnavailable
      ? '$outcome · ${t.statusProfileAuthoritySyncing}'
      : '$outcome · ${homeHealthConclusion(t, readiness.state)}';
  final evidence = _statusEvidence(
    t,
    readiness.state,
    profileAuthorityUnavailable: profileAuthorityUnavailable,
    observedAt: tunnelStatus.runtime.observedAt,
  );
  final routingScope = _routingScope(
    t,
    runtimeConfig: runtimeConfig,
    smartRouting: smartRouting,
    profileAuthorityUnavailable: profileAuthorityUnavailable,
  );
  final effectTiming = runtimeConfig == null
      ? t.statusEffectUnknown
      : t.routingInterventionEffectBody(smartRouting);
  final action = _primaryAction(
    readiness.state,
    profileAuthorityUnavailable: profileAuthorityUnavailable,
  );
  return HomeStatusExplanation(
    conclusion: conclusion,
    evidence: evidence,
    routingScope: routingScope,
    effectTiming: effectTiming,
    nextStep: _nextStep(
      t,
      readiness.state,
      profileAuthorityUnavailable: profileAuthorityUnavailable,
    ),
    primaryAction: action,
    primaryActionLabel: _primaryActionLabel(t, action, readiness.state),
  );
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
}) {
  if (profileAuthorityUnavailable) return null;
  return switch (state) {
    VpnReadinessState.profileRequired => HomeStatusPrimaryAction.importProfile,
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
      HomeStatusPrimaryAction.importProfile => t.chooseProfileFile,
      HomeStatusPrimaryAction.startTunnel => t.connect,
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
}) {
  if (profileAuthorityUnavailable) return t.statusNextWaitForProfile;
  return switch (state) {
    VpnReadinessState.profileRequired => t.statusNextImportProfile,
    VpnReadinessState.ready => t.statusNextStart,
    VpnReadinessState.pending => t.statusNextPending,
    VpnReadinessState.runningHealthy => t.statusNextVerifyTraffic,
    VpnReadinessState.runningUnhealthy => t.statusNextOpenDiagnostics,
    VpnReadinessState.error => t.statusNextRecover,
  };
}
