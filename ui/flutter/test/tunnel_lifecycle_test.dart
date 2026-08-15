import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_lifecycle.dart';

void main() {
  test('classifies pending and transient tunnel statuses', () {
    expect(isPendingTunnelState(TunnelLifecycleStateView.starting), isTrue);
    expect(
      isPendingTunnelState(TunnelLifecycleStateView.awaitingAuthorization),
      isTrue,
    );
    expect(isPendingTunnelState(TunnelLifecycleStateView.stopping), isFalse);
    expect(isTransientTunnelState(TunnelLifecycleStateView.starting), isTrue);
    expect(
      isTransientTunnelState(TunnelLifecycleStateView.awaitingAuthorization),
      isTrue,
    );
    expect(isTransientTunnelState(TunnelLifecycleStateView.stopping), isTrue);
    expect(isTransientTunnelState(TunnelLifecycleStateView.running), isFalse);
    expect(isTransientTunnelState(TunnelLifecycleStateView.stopped), isFalse);
  });

  test('uses request delivery and settlement timeouts for starting states', () {
    expect(
      tunnelStartupTimeoutKinds(
        state: TunnelLifecycleStateView.starting,
        transitionPhase: TunnelTransitionPhaseView.requestingHostRuntime,
      ),
      {
        TunnelStartupTimeoutKind.startRequestDelivery,
        TunnelStartupTimeoutKind.startupSettlement,
      },
    );
    for (final phase in const [
      TunnelTransitionPhaseView.idle,
      TunnelTransitionPhaseView.startingRuntime,
      TunnelTransitionPhaseView.recovering,
    ]) {
      expect(
        tunnelStartupTimeoutKinds(
          state: TunnelLifecycleStateView.starting,
          transitionPhase: phase,
        ),
        {TunnelStartupTimeoutKind.startupSettlement},
      );
    }
    expect(
      tunnelStartupTimeoutKinds(
        state: TunnelLifecycleStateView.awaitingAuthorization,
        transitionPhase: TunnelTransitionPhaseView.awaitingAuthorization,
      ),
      isEmpty,
    );
    expect(
      tunnelStartupTimeoutKinds(
        state: TunnelLifecycleStateView.running,
        transitionPhase: TunnelTransitionPhaseView.startingRuntime,
      ),
      isEmpty,
    );
  });

  test('maps tunnel statuses to polling or settled effects', () {
    final start = tunnelStatusEffect(
      state: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.requestingHostRuntime,
      startupAttemptKey: 'attempt-1',
    );
    expect(start.kind, TunnelStatusEffectKind.poll);
    expect(start.shouldPoll, isTrue);
    expect(
      start.startupTimeoutKinds,
      {
        TunnelStartupTimeoutKind.startRequestDelivery,
        TunnelStartupTimeoutKind.startupSettlement,
      },
    );
    expect(start.startupAttemptKey, 'attempt-1');

    final restoredStart = tunnelStatusEffect(
      state: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.idle,
      startupAttemptKey: 'attempt-1',
    );
    expect(
      restoredStart.startupTimeoutKinds,
      {TunnelStartupTimeoutKind.startupSettlement},
    );

    final waiting = tunnelStatusEffect(
      state: TunnelLifecycleStateView.awaitingAuthorization,
      transitionPhase: TunnelTransitionPhaseView.awaitingAuthorization,
      startupAttemptKey: 'attempt-1',
    );
    expect(waiting.kind, TunnelStatusEffectKind.poll);
    expect(waiting.startupTimeoutKinds, isEmpty);

    final stopping = tunnelStatusEffect(
      state: TunnelLifecycleStateView.stopping,
      transitionPhase: TunnelTransitionPhaseView.stoppingRuntime,
      startupAttemptKey: 'attempt-1',
    );
    expect(stopping.kind, TunnelStatusEffectKind.poll);
    expect(stopping.startupTimeoutKinds, isEmpty);

    final running = tunnelStatusEffect(
      state: TunnelLifecycleStateView.running,
      transitionPhase: TunnelTransitionPhaseView.idle,
    );
    expect(running.kind, TunnelStatusEffectKind.settled);
    expect(running.shouldPoll, isFalse);
    expect(running.startupTimeoutKinds, isEmpty);

    final error = tunnelStatusEffect(
      state: TunnelLifecycleStateView.failed,
      transitionPhase: TunnelTransitionPhaseView.idle,
    );
    expect(error.kind, TunnelStatusEffectKind.settled);
  });

  test('poll effect snapshots its startup timeout policy', () {
    final source = <TunnelStartupTimeoutKind>{
      TunnelStartupTimeoutKind.startRequestDelivery,
    };
    final effect = TunnelStatusEffect.poll(
      startupTimeoutKinds: source,
      startupAttemptKey: 'attempt-1',
    );

    source
      ..clear()
      ..add(TunnelStartupTimeoutKind.startupSettlement);

    expect(
      effect.startupTimeoutKinds,
      {TunnelStartupTimeoutKind.startRequestDelivery},
    );
  });

  test('poll effect exposes an immutable startup timeout policy', () {
    final effect = TunnelStatusEffect.poll(
      startupTimeoutKinds: {
        TunnelStartupTimeoutKind.startRequestDelivery,
      },
      startupAttemptKey: 'attempt-1',
    );

    expect(
      () => effect.startupTimeoutKinds.clear(),
      throwsUnsupportedError,
    );
  });

  test('fires each startup timeout only for its foregrounded state', () {
    expect(
      shouldFireTunnelStartupTimeout(
        kind: TunnelStartupTimeoutKind.startRequestDelivery,
        lifecycleState: 'resumed',
        tunnelState: TunnelLifecycleStateView.starting,
        transitionPhase: TunnelTransitionPhaseView.requestingHostRuntime,
      ),
      isTrue,
    );
    expect(
      shouldFireTunnelStartupTimeout(
        kind: TunnelStartupTimeoutKind.startupSettlement,
        lifecycleState: 'resumed',
        tunnelState: TunnelLifecycleStateView.starting,
        transitionPhase: TunnelTransitionPhaseView.idle,
      ),
      isTrue,
    );
    expect(
      shouldFireTunnelStartupTimeout(
        kind: TunnelStartupTimeoutKind.startRequestDelivery,
        lifecycleState: 'paused',
        tunnelState: TunnelLifecycleStateView.starting,
        transitionPhase: TunnelTransitionPhaseView.requestingHostRuntime,
      ),
      isFalse,
    );
    expect(
      shouldFireTunnelStartupTimeout(
        kind: TunnelStartupTimeoutKind.startupSettlement,
        lifecycleState: 'resumed',
        tunnelState: TunnelLifecycleStateView.awaitingAuthorization,
        transitionPhase: TunnelTransitionPhaseView.awaitingAuthorization,
      ),
      isFalse,
    );
    expect(
      shouldFireTunnelStartupTimeout(
        kind: TunnelStartupTimeoutKind.startRequestDelivery,
        lifecycleState: 'resumed',
        tunnelState: TunnelLifecycleStateView.starting,
        transitionPhase: TunnelTransitionPhaseView.startingRuntime,
      ),
      isFalse,
    );
  });

  test('startup attempt key ignores cursor revision updates', () {
    final first = TunnelSessionCursorView(
      opaqueId: 'session-a',
      generation: 7,
      revision: 1,
      updatedAt: 10,
    );
    final refreshed = TunnelSessionCursorView(
      opaqueId: 'session-a',
      generation: 7,
      revision: 9,
      updatedAt: 20,
    );

    expect(tunnelStartupAttemptKey(first), tunnelStartupAttemptKey(refreshed));
    expect(tunnelStartupAttemptKey(null), isEmpty);
  });

  test('blocks profile mutation while tunnel is running or transient', () {
    expect(
      profileMutationBlockedByTunnel(TunnelLifecycleStateView.running),
      isTrue,
    );
    expect(
      profileMutationBlockedByTunnel(TunnelLifecycleStateView.starting),
      isTrue,
    );
    expect(
      profileMutationBlockedByTunnel(
        TunnelLifecycleStateView.awaitingAuthorization,
      ),
      isTrue,
    );
    expect(
      profileMutationBlockedByTunnel(TunnelLifecycleStateView.stopping),
      isTrue,
    );
    expect(
      profileMutationBlockedByTunnel(TunnelLifecycleStateView.stopped),
      isFalse,
    );
    expect(
      profileMutationBlockedByTunnel(TunnelLifecycleStateView.failed),
      isFalse,
    );
  });

  test('profile mutation remains blocked while Host retains session authority',
      () {
    final retained = TunnelSessionIdentityView.session(
      TunnelSessionCursorView(
        opaqueId: 'session-a',
        generation: 1,
        revision: 1,
        updatedAt: 1,
      ),
    );
    final corrupt = TunnelSessionIdentityView.corrupt(
      CorruptTunnelSnapshotView(
        sha256: 'a' * 64,
        sizeBytes: 1,
      ),
    );

    expect(
      profileMutationBlockedByTunnelAuthority(
        state: TunnelLifecycleStateView.failed,
        session: retained,
      ),
      isTrue,
    );
    expect(
      profileMutationBlockedByTunnelAuthority(
        state: TunnelLifecycleStateView.failed,
        session: corrupt,
      ),
      isTrue,
    );
    expect(
      profileMutationBlockedByTunnelAuthority(
        state: TunnelLifecycleStateView.failed,
        session: const TunnelSessionIdentityView.absent(),
      ),
      isFalse,
    );
    expect(
      profileMutationBlockedByTunnelAuthority(
        state: TunnelLifecycleStateView.stopped,
        session: retained,
      ),
      isFalse,
    );
  });

  test('blocks start only when failed authority retains an active session', () {
    final activeSession = TunnelSessionIdentityView.session(
      TunnelSessionCursorView(
        opaqueId: 'session-a',
        generation: 1,
        revision: 1,
        updatedAt: 1,
      ),
    );

    expect(
      tunnelStartMutationBlockedByAuthority(
        state: TunnelLifecycleStateView.failed,
        session: activeSession,
      ),
      isTrue,
    );
    expect(
      tunnelStartMutationBlockedByAuthority(
        state: TunnelLifecycleStateView.failed,
        session: const TunnelSessionIdentityView.absent(),
      ),
      isFalse,
    );
    expect(
      tunnelStartMutationBlockedByAuthority(
        state: TunnelLifecycleStateView.stopped,
        session: const TunnelSessionIdentityView.absent(),
      ),
      isFalse,
    );
  });

  test('runs startup self-test only when the core command plane is usable', () {
    expect(
      shouldRunStartupSelfTest(
        state: TunnelLifecycleStateView.running,
        controlPort: 39100,
        controlEndpointActive: true,
      ),
      isTrue,
    );
    expect(
      shouldRunStartupSelfTest(
        state: TunnelLifecycleStateView.running,
        controlPort: 0,
        controlEndpointActive: true,
      ),
      isFalse,
    );
    expect(
      shouldRunStartupSelfTest(
        state: TunnelLifecycleStateView.running,
        controlPort: 39100,
        controlEndpointActive: false,
      ),
      isFalse,
    );
    expect(
      shouldRunStartupSelfTest(
        state: TunnelLifecycleStateView.starting,
        controlPort: 39100,
        controlEndpointActive: true,
      ),
      isFalse,
    );
  });

  test('clamps startup self-test timeout to the startup budget', () {
    expect(startupSelfTestTimeoutMs(1000), 1000);
    expect(startupSelfTestTimeoutMs(5000), defaultStartupSelfTestTimeoutMs);
    expect(startupSelfTestTimeoutMs(0), defaultStartupSelfTestTimeoutMs);
    expect(
      startupSelfTestTimeoutMs(0, maxTimeoutMs: 8000, fallbackTimeoutMs: 5000),
      5000,
    );
  });

  test('builds stable startup self-test keys and suppresses duplicates', () {
    final key = startupSelfTestRunKey(
      profileId: 'profile-1',
      startedAt: 1000,
      clashPort: 39100,
    );
    expect(key, 'profile-1:1000:39100');
    expect(manualSelfTestRunKey(123456), 'manual:123456');

    expect(
      startupSelfTestAlreadyHandled(
        inProgress: true,
        currentKey: '',
        nextKey: key,
      ),
      isTrue,
    );
    expect(
      startupSelfTestAlreadyHandled(
        inProgress: false,
        currentKey: key,
        nextKey: key,
      ),
      isTrue,
    );
    expect(
      startupSelfTestAlreadyHandled(
        inProgress: false,
        currentKey: 'older',
        nextKey: key,
      ),
      isFalse,
    );
  });

  test('refreshes runtime data only for forced or visible running diagnostics',
      () {
    expect(
      shouldRefreshRuntimeData(
        force: true,
        lifecycleState: 'paused',
        tabIndex: 0,
        tunnelState: TunnelLifecycleStateView.stopped,
      ),
      isTrue,
    );
    expect(
      shouldRefreshRuntimeData(
        force: false,
        lifecycleState: 'resumed',
        tabIndex: HomeRoute.advancedDiagnostics.index,
        tunnelState: TunnelLifecycleStateView.running,
      ),
      isTrue,
    );
    expect(
      shouldRefreshRuntimeData(
        force: false,
        lifecycleState: 'paused',
        tabIndex: HomeRoute.advancedDiagnostics.index,
        tunnelState: TunnelLifecycleStateView.running,
      ),
      isFalse,
    );
    expect(
      shouldRefreshRuntimeData(
        force: false,
        lifecycleState: 'resumed',
        tabIndex: 1,
        tunnelState: TunnelLifecycleStateView.running,
      ),
      isFalse,
    );
    expect(
      shouldRefreshRuntimeData(
        force: false,
        lifecycleState: 'resumed',
        tabIndex: HomeRoute.advancedDiagnostics.index,
        tunnelState: TunnelLifecycleStateView.stopped,
      ),
      isFalse,
    );
  });
}
