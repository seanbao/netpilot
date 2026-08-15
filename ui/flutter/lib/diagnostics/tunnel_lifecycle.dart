import '../app_route.dart';
import '../bridge/models.dart';

const defaultStartupSelfTestTimeoutMs = 3000;
const defaultProbeTimeoutMs = 5000;

enum TunnelStatusEffectKind {
  poll,
  settled,
}

enum TunnelStartupTimeoutKind {
  startRequestDelivery,
  startupSettlement,
}

class TunnelStatusEffect {
  const TunnelStatusEffect._({
    required this.kind,
    required this.startupTimeoutKinds,
    required this.startupAttemptKey,
  });

  TunnelStatusEffect.poll({
    required Set<TunnelStartupTimeoutKind> startupTimeoutKinds,
    required String startupAttemptKey,
  }) : this._(
          kind: TunnelStatusEffectKind.poll,
          startupTimeoutKinds:
              Set<TunnelStartupTimeoutKind>.unmodifiable(startupTimeoutKinds),
          startupAttemptKey: startupAttemptKey,
        );

  const TunnelStatusEffect.settled()
      : this._(
          kind: TunnelStatusEffectKind.settled,
          startupTimeoutKinds: const {},
          startupAttemptKey: '',
        );

  final TunnelStatusEffectKind kind;
  final Set<TunnelStartupTimeoutKind> startupTimeoutKinds;
  final String startupAttemptKey;

  bool get shouldPoll => kind == TunnelStatusEffectKind.poll;

  bool usesStartupTimeout(TunnelStartupTimeoutKind kind) =>
      startupTimeoutKinds.contains(kind);
}

bool isPendingTunnelState(TunnelLifecycleStateView state) =>
    state == TunnelLifecycleStateView.starting ||
    state == TunnelLifecycleStateView.awaitingAuthorization;

bool isTransientTunnelState(TunnelLifecycleStateView state) =>
    isPendingTunnelState(state) || state == TunnelLifecycleStateView.stopping;

bool profileMutationBlockedByTunnel(TunnelLifecycleStateView state) =>
    state == TunnelLifecycleStateView.running || isTransientTunnelState(state);

/// Whether the complete Host authority snapshot forbids profile mutations.
///
/// Running/transient state always blocks writes. Failed state also blocks while
/// Host retains an exact or corrupt session owner. A coherent stopped cursor is
/// different: it is the durable successor tombstone for an already released
/// runtime, so it is safe in the same way as a stopped absent session.
bool profileMutationBlockedByTunnelAuthority({
  required TunnelLifecycleStateView state,
  required TunnelSessionIdentityView session,
}) =>
    profileMutationBlockedByTunnel(state) ||
    session is CorruptTunnelSessionIdentityView ||
    (state == TunnelLifecycleStateView.failed &&
        session is ActiveTunnelSessionIdentityView);

/// Whether authoritative tunnel state forbids submitting a new Start command.
///
/// A failed lifecycle is normally owner-free and may be retried. A failed
/// lifecycle which still carries an exact session cursor is different: Host
/// retains that session as the cleanup/recovery owner, so another Start must
/// wait for a successor authority snapshot instead of competing with it.
bool tunnelStartMutationBlockedByAuthority({
  required TunnelLifecycleStateView state,
  required TunnelSessionIdentityView session,
}) =>
    profileMutationBlockedByTunnel(state) ||
    (state == TunnelLifecycleStateView.failed &&
        session is ActiveTunnelSessionIdentityView);

Set<TunnelStartupTimeoutKind> tunnelStartupTimeoutKinds({
  required TunnelLifecycleStateView state,
  required TunnelTransitionPhaseView transitionPhase,
}) {
  if (state != TunnelLifecycleStateView.starting) {
    return const {};
  }
  if (transitionPhase == TunnelTransitionPhaseView.requestingHostRuntime) {
    return const {
      TunnelStartupTimeoutKind.startRequestDelivery,
      TunnelStartupTimeoutKind.startupSettlement,
    };
  }
  return const {TunnelStartupTimeoutKind.startupSettlement};
}

TunnelStatusEffect tunnelStatusEffect({
  required TunnelLifecycleStateView state,
  required TunnelTransitionPhaseView transitionPhase,
  String startupAttemptKey = '',
}) {
  if (!isTransientTunnelState(state)) {
    return const TunnelStatusEffect.settled();
  }
  return TunnelStatusEffect.poll(
    startupTimeoutKinds: tunnelStartupTimeoutKinds(
      state: state,
      transitionPhase: transitionPhase,
    ),
    startupAttemptKey: startupAttemptKey,
  );
}

bool shouldFireTunnelStartupTimeout({
  required TunnelStartupTimeoutKind kind,
  required String lifecycleState,
  required TunnelLifecycleStateView tunnelState,
  required TunnelTransitionPhaseView transitionPhase,
}) {
  return lifecycleState == 'resumed' &&
      tunnelStartupTimeoutKinds(
        state: tunnelState,
        transitionPhase: transitionPhase,
      ).contains(kind);
}

String tunnelStartupAttemptKey(TunnelSessionCursorView? cursor) =>
    cursor == null ? '' : '${cursor.opaqueId}:${cursor.generation}';

bool shouldRunStartupSelfTest({
  required TunnelLifecycleStateView state,
  required int? controlPort,
  required bool? controlEndpointActive,
}) {
  return state == TunnelLifecycleStateView.running &&
      (controlPort ?? 0) > 0 &&
      controlEndpointActive == true;
}

String startupSelfTestRunKey({
  required String profileId,
  required int startedAt,
  required int clashPort,
}) {
  return '$profileId:$startedAt:$clashPort';
}

String manualSelfTestRunKey(int microsecondsSinceEpoch) {
  return 'manual:$microsecondsSinceEpoch';
}

bool startupSelfTestAlreadyHandled({
  required bool inProgress,
  required String currentKey,
  required String nextKey,
  bool retryable = false,
}) {
  return inProgress || (currentKey == nextKey && !retryable);
}

int startupSelfTestTimeoutMs(
  int configuredTimeoutMs, {
  int maxTimeoutMs = defaultStartupSelfTestTimeoutMs,
  int fallbackTimeoutMs = defaultProbeTimeoutMs,
}) {
  final timeoutMs =
      configuredTimeoutMs > 0 ? configuredTimeoutMs : fallbackTimeoutMs;
  return timeoutMs > maxTimeoutMs ? maxTimeoutMs : timeoutMs;
}

bool shouldRefreshRuntimeData({
  required bool force,
  required String lifecycleState,
  required int tabIndex,
  required TunnelLifecycleStateView tunnelState,
}) {
  if (force) {
    return true;
  }
  return lifecycleState == 'resumed' &&
      tabIndex == HomeRoute.advancedDiagnostics.index &&
      tunnelState == TunnelLifecycleStateView.running;
}
