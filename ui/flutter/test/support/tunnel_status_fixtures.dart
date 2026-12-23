import 'package:netpilot/bridge/models.dart';

const _testSessionId =
    '1111111111111111111111111111111111111111111111111111111111111111';

TunnelStatusView tunnelStatusFixture({
  TunnelLifecycleStateView state = TunnelLifecycleStateView.stopped,
  String message = '',
  HostStateVersionView? hostStateVersion,
  String? profileId,
  TunnelSessionCursorView? session,
  TunnelSessionIdentityView? sessionIdentity,
  CorruptTunnelSnapshotView? corruptSnapshot,
  TunnelArtifactApplyView artifactApply =
      const TunnelArtifactApplyView.notRequired(),
  bool? hostRuntimeActive,
  bool? ingressActive,
  bool? controlEndpointActive,
  bool? nativeOwnerConfirmed,
  String? controlHost,
  int? controlPort,
  RuntimeMonitorStatusView? monitor,
  List<TunnelRuntimeEventView> events = const [],
  int? observedAt,
  int? activeSince,
  int? activeElapsedMs,
  TunnelTransitionPhaseView transitionPhase = TunnelTransitionPhaseView.idle,
  int? transitionStartedAt,
  int? transitionElapsedMs,
  int? transitionTimeoutMs,
  TunnelFailureView? failure,
}) {
  final activeState = switch (state) {
    TunnelLifecycleStateView.awaitingAuthorization ||
    TunnelLifecycleStateView.starting ||
    TunnelLifecycleStateView.running ||
    TunnelLifecycleStateView.stopping =>
      true,
    TunnelLifecycleStateView.stopped ||
    TunnelLifecycleStateView.failed =>
      false,
  };
  final identity = corruptSnapshot != null
      ? TunnelSessionIdentityView.corrupt(corruptSnapshot)
      : session != null || activeState
          ? TunnelSessionIdentityView.session(
              session ??
                  TunnelSessionCursorView(
                    opaqueId: _testSessionId,
                    generation: 1,
                    revision: 1,
                    updatedAt: observedAt ?? 1,
                  ),
            )
          : const TunnelSessionIdentityView.absent();
  final effectiveFailure = failure ??
      (state == TunnelLifecycleStateView.failed
          ? TunnelFailureView.local(
              message: message.isEmpty ? 'test failure' : message,
              retryable: false,
            )
          : null);
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: state,
      session: sessionIdentity ?? identity,
      hostStateVersion: hostStateVersion,
      artifactApply: artifactApply,
      profileId: profileId,
      failure: effectiveFailure,
    ),
    runtime: TunnelRuntimeView.withEvents(
      transition: TunnelTransitionView(
        phase: transitionPhase,
        startedAt: transitionStartedAt,
        elapsedMs: transitionElapsedMs,
        timeoutMs: transitionTimeoutMs,
      ),
      hostRuntimeActive: hostRuntimeActive,
      ingressActive: ingressActive,
      controlEndpointActive: controlEndpointActive,
      nativeOwnerConfirmed: nativeOwnerConfirmed,
      controlEndpoint: controlHost != null || controlPort != null
          ? TunnelControlEndpointView(host: controlHost, port: controlPort)
          : null,
      monitor: monitor,
      events: events,
      observedAt: observedAt,
      activeSince: activeSince,
      activeElapsedMs: activeElapsedMs,
    ),
  );
}

TunnelArtifactApplyView artifactApplyFixture({
  required TunnelArtifactApplyStateView state,
  CoreStateVersionView? target,
  CoreStateVersionView? applied,
  TunnelFailureView? failure,
  bool recoveryRequired = false,
}) {
  if (state == TunnelArtifactApplyStateView.notRequired) {
    return TunnelArtifactApplyView.checked(
      state: state,
      targetCoreStateVersion: target,
    );
  }
  final effectiveTarget = target ??
      CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 1,
      );
  final artifact = TunnelArtifactIdentityView(
    configSha256: List.filled(64, 'a').join(),
    sourceStateVersion: effectiveTarget,
    smartRouting: true,
  );
  return TunnelArtifactApplyView.checked(
    state: state,
    targetCoreStateVersion: effectiveTarget,
    appliedCoreStateVersion: applied,
    desiredArtifact:
        state == TunnelArtifactApplyStateView.applied ? artifact : null,
    appliedArtifact:
        state == TunnelArtifactApplyStateView.applied ? artifact : null,
    failure: state == TunnelArtifactApplyStateView.failed
        ? failure ??
            const TunnelFailureView.local(
              message: 'test apply failure',
              retryable: false,
            )
        : failure,
    recoveryRequired: recoveryRequired,
  );
}

TunnelStatusView networkStartFailureFixture({
  String reason = 'UNVALIDATED',
  Map<String, String>? metadata,
  int origin = 3,
  int code = 4,
  bool recovery = false,
  bool ingress = false,
  bool hostActive = true,
  bool retryable = false,
  bool mismatched = false,
  TunnelLifecycleStateView state = TunnelLifecycleStateView.stopped,
}) {
  final failure = TunnelFailureView.remoteWithDetails(
    code: code,
    origin: origin,
    message: 'private host detail',
    retryable: retryable,
    metadata: metadata ?? {'vpn_start_network': reason},
  );
  return tunnelStatusFixture(
    state: state,
    failure: failure,
    ingressActive: ingress,
    hostRuntimeActive: hostActive,
    session: TunnelSessionCursorView(
      opaqueId: _testSessionId,
      generation: 2,
      revision: 1,
      updatedAt: 1000,
    ),
    artifactApply: artifactApplyFixture(
      state: TunnelArtifactApplyStateView.failed,
      failure: mismatched ? null : failure,
      recoveryRequired: recovery,
    ),
  );
}
