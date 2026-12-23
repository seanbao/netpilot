import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/host_control_coordinator.dart';
import 'package:netpilot/bridge/models.dart';

void main() {
  test('terminal Host command timestamp and structured error are immutable',
      () {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 40,
    );
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final terminalError = HostCommandTerminalErrorView(
      code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      message: 'Stop was rejected',
      fieldViolations: {'tunnel': 'stale'},
    );
    final prior = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      phase: HostCommandPhaseView.settled,
      version: _version(11),
      target: target,
      updatedAt: 2501,
      terminalError: terminalError,
    );
    final exact = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      phase: HostCommandPhaseView.settled,
      version: _version(11),
      target: target,
      updatedAt: 2501,
      terminalError: HostCommandTerminalErrorView(
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message: 'Stop was rejected',
        fieldViolations: {'tunnel': 'stale'},
      ),
    );
    final rewrittenAt = HostCommandReceiptView(
      handle: exact.handle,
      state: exact.state,
      phase: exact.phase,
      replayed: exact.replayed,
      targetTunnel: exact.targetTunnel,
      updatedAt: exact.updatedAt,
      terminalAt: exact.terminalAt + 1,
      terminalError: exact.terminalError,
      hostStateVersion: exact.hostStateVersion,
    );
    final rewrittenError = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      phase: HostCommandPhaseView.settled,
      version: _version(11),
      target: target,
      updatedAt: 2501,
      terminalError: HostCommandTerminalErrorView(
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message: 'rewritten terminal error',
        fieldViolations: {'tunnel': 'stale'},
      ),
    );

    expect(hostCommandPreservesTerminalOutcome(exact, prior), isTrue);
    expect(hostCommandPreservesTerminalOutcome(rewrittenAt, prior), isFalse);
    expect(hostCommandPreservesTerminalOutcome(rewrittenError, prior), isFalse);
  });

  test('Start target advances once and same-version receipts stay stable', () {
    final handle = _handle(
      common.Operation.OPERATION_START_TUNNEL,
      nonce: 43,
    );
    final preparing = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.preparing,
      version: _version(10),
      target: null,
      updatedAt: 2500,
    );
    final successor = _cursor(generation: 1, revision: 1, updatedAt: 2501);
    final waiting = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.waitingExternal,
      version: _version(11),
      target: successor,
      updatedAt: 2501,
    );
    final sameVersionTransition = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.waitingExternal,
      version: _version(10),
      target: successor,
      updatedAt: 2501,
    );
    final malformedSuccessor = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.waitingExternal,
      version: _version(11),
      target: _cursor(generation: 1, revision: 2, updatedAt: 2501),
      updatedAt: 2501,
    );
    final phaseRewriteAtSameVersion = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: null,
      updatedAt: 2500,
    );
    final waitingOnBaseline = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.waitingExternal,
      version: _version(11),
      target: null,
      updatedAt: 2501,
    );
    final committedOnBaseline = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      phase: HostCommandPhaseView.settled,
      version: _version(11),
      target: null,
      updatedAt: 2501,
    );
    final rejectedOnBaseline = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      phase: HostCommandPhaseView.settled,
      version: _version(11),
      target: null,
      updatedAt: 2501,
    );
    final expiredAtSameVersion = HostCommandReceiptView(
      handle: handle,
      state: common.MutationState.MUTATION_STATE_EXPIRED,
      phase: HostCommandPhaseView.settled,
      replayed: false,
      targetTunnel: null,
      updatedAt: handle.expiresUnixMs,
      terminalAt: handle.expiresUnixMs,
      terminalError: null,
      hostStateVersion: preparing.hostStateVersion,
    );

    expect(hostCommandTargetProgresses(waiting, preparing), isTrue);
    expect(
      hostCommandTargetsStartAdmissionBaseline(waiting, null),
      isTrue,
    );
    expect(
      hostCommandTargetProgresses(sameVersionTransition, preparing),
      isFalse,
    );
    expect(
      hostCommandTargetProgresses(malformedSuccessor, preparing),
      isFalse,
    );
    expect(
      hostCommandTargetsStartAdmissionBaseline(waitingOnBaseline, null),
      isFalse,
    );
    expect(
      hostCommandTargetProgresses(waitingOnBaseline, preparing),
      isFalse,
    );
    expect(
      hostCommandTargetsStartAdmissionBaseline(committedOnBaseline, null),
      isFalse,
    );
    expect(
      hostCommandTargetProgresses(committedOnBaseline, preparing),
      isFalse,
    );
    expect(
      hostCommandTargetsStartAdmissionBaseline(rejectedOnBaseline, null),
      isTrue,
    );
    expect(
      hostCommandTargetProgresses(rejectedOnBaseline, preparing),
      isTrue,
    );
    expect(
      hostCommandPreservesSameVersionProjection(
        phaseRewriteAtSameVersion,
        preparing,
      ),
      isFalse,
    );
    expect(
      hostCommandPreservesSameVersionProjection(
        expiredAtSameVersion,
        preparing,
      ),
      isTrue,
    );
  });

  test('synthetic evicted observations drift only forward before expiry', () {
    final handle = _handle(
      common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      nonce: 44,
    );
    HostCommandReceiptView evicted(int observedAt) => HostCommandReceiptView(
          handle: handle,
          state: common.MutationState.MUTATION_STATE_OUTCOME_EVICTED,
          phase: HostCommandPhaseView.settled,
          replayed: false,
          targetTunnel: null,
          updatedAt: observedAt,
          terminalAt: observedAt,
          terminalError: null,
          hostStateVersion: _version(10),
        );
    final first = evicted(2000);
    final later = evicted(2100);
    final regressed = evicted(1900);
    final expired = HostCommandReceiptView(
      handle: handle,
      state: common.MutationState.MUTATION_STATE_EXPIRED,
      phase: HostCommandPhaseView.settled,
      replayed: false,
      targetTunnel: null,
      updatedAt: handle.expiresUnixMs,
      terminalAt: handle.expiresUnixMs,
      terminalError: null,
      hostStateVersion: _version(10),
    );

    expect(hostCommandPreservesTerminalOutcome(later, first), isTrue);
    expect(
      hostCommandPreservesSameVersionProjection(later, first),
      isTrue,
    );
    expect(hostCommandPreservesTerminalOutcome(regressed, first), isFalse);
    expect(
      hostCommandPreservesSameVersionProjection(regressed, first),
      isFalse,
    );
    expect(hostCommandPreservesTerminalOutcome(expired, later), isTrue);
    expect(
      hostCommandPreservesSameVersionProjection(expired, later),
      isTrue,
    );
  });

  test('synthetic terminal Stop may lose its retained target identity', () {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 45,
    );
    final pending = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: _cursor(generation: 3, revision: 2, updatedAt: 2400),
      updatedAt: 2500,
    );
    final expired = HostCommandReceiptView(
      handle: handle,
      state: common.MutationState.MUTATION_STATE_EXPIRED,
      phase: HostCommandPhaseView.settled,
      replayed: false,
      targetTunnel: null,
      updatedAt: handle.expiresUnixMs,
      terminalAt: handle.expiresUnixMs,
      terminalError: null,
      hostStateVersion: _version(11),
    );

    expect(hostCommandTargetProgresses(expired, pending), isTrue);
  });

  test('language mutation uses stable exact fences and queries terminal handle',
      () async {
    final host = _HostClientFake();
    final coordinator = HostControlCoordinator(client: host);

    final result = await coordinator.updateLanguage('en-US');

    expect(host.calls.first, 'snapshot');
    expect(host.calls.where((call) => call != 'snapshot'), isEmpty);
    expect(host.expectedPreferenceGeneration, 4);
    expect(host.expectedHostVersion, _version(10));
    expect(host.queryHandles, [result.command.handle.logicalId]);
    expect(result.command.state, common.MutationState.MUTATION_STATE_COMMITTED);
    expect(result.after.preferences.language, 'en-US');
    expect(result.after.hostStateVersion, _version(12));
  });

  test('guide checkpoint preserves other preferences and fences stale clears',
      () async {
    final host = _HostClientFake();
    final coordinator = HostControlCoordinator(client: host);
    final marker = 'a' * 64;
    final newer = 'b' * 64;
    await coordinator.setProfileIntroduction(marker);
    await coordinator.setLanguagePreference('en');
    await coordinator.acknowledgeQuickSettingsHint();
    final preferences =
        (await coordinator.setProfileIntroduction(newer)).preferences;
    expect(preferences.profileIntroductionSha256, newer);
    expect(preferences.language, 'en');
    expect(preferences.quickSettingsHintAcknowledged, isTrue);
    final before = host.mutationEffects;

    final stale =
        await coordinator.setProfileIntroduction('', expectedCurrent: marker);
    expect(stale.preferences.profileIntroductionSha256, newer);
    expect(host.mutationEffects, before);

    final current =
        await coordinator.setProfileIntroduction('', expectedCurrent: newer);
    expect(current.preferences.profileIntroductionSha256, isEmpty);
    expect(current.preferences.language, 'en');
    expect(current.preferences.quickSettingsHintAcknowledged, isTrue);
    expect(host.mutationEffects, before + 1);
  });

  test('startup checks are independent of the profile, language and routing',
      () async {
    final host = _HostClientFake();
    final control = HostControlCoordinator(client: host);
    final off = await control.setStartupSelfTestEnabled(false);
    expect(off.preferences.startupSelfTestDisabled, isTrue);
    expect(off.preferences.smartRouting, isTrue);
    final effects = host.mutationEffects;
    await control.setStartupSelfTestEnabled(false);
    expect(host.mutationEffects, effects);
    await control.setLanguagePreference('en-US');
    await control.setProfileIntroduction('a' * 64);
    final reread = await control.acknowledgeQuickSettingsHint();
    expect(reread.preferences.startupSelfTestDisabled, isTrue);
    final on = await control.setStartupSelfTestEnabled(true);
    expect(on.preferences.startupSelfTestDisabled, isFalse);
    expect(on.preferences.language, 'en-US');
    expect(on.preferences.profileIntroductionSha256, 'a' * 64);
    expect(on.preferences.quickSettingsHintAcknowledged, isTrue);
  });

  test('Quick Settings guide acknowledgement is durable and deduplicated',
      () async {
    final host = _HostClientFake();
    final coordinator = HostControlCoordinator(client: host);

    final first = await coordinator.acknowledgeQuickSettingsHint();

    expect(first.preferences.quickSettingsHintAcknowledged, isTrue);
    expect(first.preferences.language, 'zh-CN');
    expect(first.preferences.smartRouting, isTrue);
    expect(host.expectedPreferenceGeneration, 4);
    expect(host.expectedHostVersion, _version(10));
    expect(host.mutationEffects, 1);

    final replay = await coordinator.acknowledgeQuickSettingsHint();

    expect(replay.preferences.quickSettingsHintAcknowledged, isTrue);
    expect(host.mutationEffects, 1);
  });

  test('all lifecycle mutations derive exact session authority', () async {
    final host = _HostClientFake();
    final coordinator = HostControlCoordinator(client: host);

    final started = await coordinator.startTunnel(
      'profile-1',
      smartRouting: false,
    );
    expect(host.startExpectation, isA<AbsentTunnelSessionExpectationView>());
    expect(started.tunnel.lifecycle.sessionCursor, isNotNull);

    final applied = await coordinator.applyTunnelPreferences(true);
    final applyExpectation =
        host.applyExpectation as SessionTunnelSessionExpectationView;
    expect(
      applyExpectation.session,
      started.tunnel.lifecycle.sessionCursor,
    );
    expect(applied.after.preferences.smartRouting, isTrue);

    await coordinator.stopTunnel(reason: TunnelStopReasonView.startTimeout);
    expect(host.stopCursor, started.tunnel.lifecycle.sessionCursor);
    expect(host.stopReason, TunnelStopReasonView.startTimeout);
    final stopped = await coordinator.getTunnelStatus();
    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(stopped.lifecycle.sessionCursor, isNotNull);
    final stoppedCursor = stopped.lifecycle.sessionCursor!;
    final startedCursor = started.tunnel.lifecycle.sessionCursor!;
    expect(stoppedCursor.opaqueId, isNot(startedCursor.opaqueId));
    expect(stoppedCursor.generation, startedCursor.generation + 1);
    expect(stoppedCursor.revision, 1);
    expect(stoppedCursor.updatedAt, greaterThan(startedCursor.updatedAt));

    final restarted = await coordinator.startTunnel(
      'profile-1',
      smartRouting: false,
    );
    final restartExpectation =
        host.startExpectation as SessionTunnelSessionExpectationView;
    expect(restartExpectation.session, stoppedCursor);
    expect(
      restarted.tunnel.lifecycle.sessionCursor!.generation,
      stoppedCursor.generation + 1,
    );
    expect(
      restarted.tunnel.lifecycle.sessionCursor!.opaqueId,
      isNot(stoppedCursor.opaqueId),
    );
  });

  test('confirmed failed-session Stop retains its exact cursor at admission',
      () async {
    final confirmed = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final host = _HostClientFake(initialSession: confirmed)
      ..tunnelState = TunnelLifecycleStateView.failed;
    final coordinator = HostControlCoordinator(client: host);

    final result = await coordinator.stopTunnel(
      expectedSessionCursor: confirmed,
    );

    expect(host.stopCursor, confirmed);
    expect(host.mutationEffects, 1);
    expect(result.command.targetTunnel, confirmed);
    final resumed = await coordinator.stopTunnel(
      expectedSessionCursor: confirmed,
      resumeHandle: result.command.handle,
      resumeCommand: result.command,
    );
    expect(resumed.command.targetTunnel, confirmed);
    expect(host.mutationEffects, 1);
    expect(host.queryHandles, everyElement(result.command.handle.logicalId));
  });

  test('fresh authority cannot substitute a newer session for confirmed Stop',
      () async {
    final confirmed = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final fresh = _cursor(generation: 4, revision: 1, updatedAt: 2500);
    final gate = Completer<void>();
    final host = _HostClientFake(
      initialSession: confirmed,
      snapshotGate: gate.future,
    )..tunnelState = TunnelLifecycleStateView.failed;
    final coordinator = HostControlCoordinator(client: host);
    final rejected = expectLater(
      coordinator.stopTunnel(expectedSessionCursor: confirmed),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    await pumpEventQueue();
    host.initialSession = fresh;
    gate.complete();
    await rejected;

    expect(host.stopCursor, isNull);
    expect(host.mutationEffects, 0);
    expect(host.initialSession, fresh);
  });

  test('profile switch start cannot rebase onto a newer stopped authority',
      () async {
    final stopped = _cursor(generation: 4, revision: 1, updatedAt: 2500);
    final host = _HostClientFake(initialSession: stopped)
      ..tunnelState = TunnelLifecycleStateView.stopped;
    final coordinator = HostControlCoordinator(client: host);
    final witness = (await coordinator.getTunnelStatus()).lifecycle;
    host.hostGeneration += 1;
    await expectLater(
      coordinator.startTunnel('target',
          smartRouting: true,
          expectedSwitchStop: witness,
          canSubmitSwitch: () => true),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(host.mutationEffects, 0);
  });

  test('profile switch stops only its exact running authority', () async {
    final running = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final host = _HostClientFake(initialSession: running)
      ..tunnelState = TunnelLifecycleStateView.running;
    final coordinator = HostControlCoordinator(client: host);
    final witness = (await coordinator.getTunnelStatus()).lifecycle;
    await expectLater(
      coordinator.stopTunnel(
          expectedSessionCursor: running,
          expectedRunningVersion: witness.hostStateVersion,
          canSubmitSwitch: () => false),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(host.mutationEffects, 0);
    final admitted = await coordinator.stopTunnel(
      expectedSessionCursor: running,
      expectedRunningVersion: witness.hostStateVersion,
      canSubmitSwitch: () => true,
    );
    expect(admitted.command.targetTunnel, running);
    expect(host.mutationEffects, 1);
  });

  test('confirmed recovery cannot reuse a different retained Stop ticket',
      () async {
    final original = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final host = _HostClientFake(initialSession: original)
      ..tunnelState = TunnelLifecycleStateView.failed;
    final coordinator = HostControlCoordinator(client: host);
    final admitted = await coordinator.stopTunnel(
      expectedSessionCursor: original,
    );
    final queryCount = host.queryHandles.length;

    await expectLater(
      coordinator.stopTunnel(
        expectedSessionCursor:
            _cursor(generation: 5, revision: 1, updatedAt: 2600),
        resumeHandle: admitted.command.handle,
        resumeCommand: admitted.command,
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    expect(host.mutationEffects, 1);
    expect(host.queryHandles.length, queryCount);
  });

  test('durable pending start releases reads and stop before start terminal',
      () async {
    final startTerminalGate = Completer<void>();
    addTearDown(() {
      if (!startTerminalGate.isCompleted) {
        startTerminalGate.complete();
      }
    });
    final host = _HostClientFake(
      startState: TunnelLifecycleStateView.awaitingAuthorization,
      startQueryGate: startTerminalGate.future,
    );
    final coordinator = HostControlCoordinator(client: host);

    final started = await coordinator.startTunnel(
      'profile-1',
      smartRouting: false,
    );
    final refreshed = await coordinator.getTunnelStatus();
    final stopped = await coordinator.stopTunnel();

    expect(
      started.tunnel.lifecycle.state,
      TunnelLifecycleStateView.awaitingAuthorization,
    );
    expect(
      refreshed.lifecycle.state,
      TunnelLifecycleStateView.awaitingAuthorization,
    );
    expect(
        stopped.after.tunnel.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(host.startTerminalQueries, 0);
    expect(host.stopCursor, started.tunnel.lifecycle.sessionCursor);
  });

  test('start waits for its session witness after reservation-only response',
      () async {
    final host = _HostClientFake(
      startState: TunnelLifecycleStateView.awaitingAuthorization,
      startReservationOnlyResponse: true,
    );
    final coordinator = HostControlCoordinator(client: host);

    final started = await coordinator.startTunnel(
      'profile-1',
      smartRouting: false,
    );

    expect(host.startTerminalQueries, 0);
    expect(
      started.tunnel.lifecycle.state,
      TunnelLifecycleStateView.awaitingAuthorization,
    );
    expect(started.tunnel.lifecycle.profileId, 'profile-1');
    expect(started.tunnel.lifecycle.sessionCursor, isNotNull);

    final stopped = await coordinator.stopTunnel();

    expect(
      stopped.after.tunnel.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
    expect(host.stopCursor, started.tunnel.lifecycle.sessionCursor);
  });

  test('stop overtakes a start waiting for its session witness', () async {
    final witnessDelayStarted = Completer<void>();
    final releaseWitnessDelay = Completer<void>();
    addTearDown(() {
      if (!releaseWitnessDelay.isCompleted) {
        releaseWitnessDelay.complete();
      }
    });
    final host = _HostClientFake(
      startState: TunnelLifecycleStateView.awaitingAuthorization,
      startReservationOnlyResponse: true,
      autoPublishStartWitness: false,
    );
    final coordinator = HostControlCoordinator(
      client: host,
      maxPollAttempts: 2,
      delay: (_) {
        if (!witnessDelayStarted.isCompleted) {
          witnessDelayStarted.complete();
        }
        return releaseWitnessDelay.future;
      },
    );

    final start = coordinator.startTunnel(
      'profile-1',
      smartRouting: false,
    );
    final startFailure = expectLater(
      start,
      throwsA(isA<HostControlCommandTimeoutException>()),
    );
    await witnessDelayStarted.future;
    host.publishPendingStartWitness();

    final stopped = await coordinator.stopTunnel();

    expect(
      stopped.after.tunnel.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
    expect(host.stopCursor, isNotNull);
    releaseWitnessDelay.complete();
    await startFailure;
  });

  test('ambiguous start transport recovers the exact durable handle', () async {
    final host = _HostClientFake(
      throwPendingStart: true,
      startState: TunnelLifecycleStateView.awaitingAuthorization,
    );
    final coordinator = HostControlCoordinator(client: host);

    final started = await coordinator.startTunnel(
      'profile-1',
      smartRouting: false,
    );

    expect(host.startTerminalQueries, 1);
    expect(host.queryHandles, [host.lastHandle!.logicalId]);
    expect(started.command.handle.logicalId, host.lastHandle!.logicalId);
    expect(
      started.tunnel.lifecycle.state,
      TunnelLifecycleStateView.awaitingAuthorization,
    );
  });

  test('Start exact resume rejects prior receipt and UNKNOWN regressions',
      () async {
    for (final regression in ['phase-target', 'unknown-state']) {
      final handle = _handle(
        common.Operation.OPERATION_START_TUNNEL,
        nonce: regression == 'phase-target' ? 47 : 48,
      );
      final successor = _cursor(
        generation: 1,
        revision: 1,
        updatedAt: 2501,
      );
      final initial = _receipt(
        handle,
        state: regression == 'unknown-state'
            ? common.MutationState.MUTATION_STATE_UNKNOWN
            : common.MutationState.MUTATION_STATE_RUNNING,
        phase: regression == 'unknown-state'
            ? HostCommandPhaseView.dispatched
            : HostCommandPhaseView.waitingExternal,
        version: _version(11),
        target: successor,
        updatedAt: 2502,
      );
      final host = _HostClientFake(
        initialSession: successor,
        queryReceiptFactory: (running, queryCount) => _receipt(
          handle,
          state: common.MutationState.MUTATION_STATE_RUNNING,
          phase: regression == 'phase-target'
              ? HostCommandPhaseView.preparing
              : HostCommandPhaseView.dispatched,
          version: _version(12),
          target: regression == 'phase-target' ? null : successor,
          updatedAt: 2503,
        ),
      )
        ..hostGeneration = 12
        ..seedCommand(initial);
      final coordinator = HostControlCoordinator(client: host);

      await expectLater(
        coordinator.startTunnel(
          'profile-1',
          smartRouting: false,
          resumeHandle: handle,
          resumeCommand: initial,
        ),
        throwsA(isA<NetPilotControlV1Exception>()),
      );

      expect(host.queryHandles, [handle.logicalId]);
      expect(host.mutationEffects, 0);
    }
  });

  test('corrupt authority is recovered by exact snapshot only', () async {
    final corrupt = CorruptTunnelSnapshotView(
      sha256: 'a' * 64,
      sizeBytes: 81,
    );
    final host = _HostClientFake(corrupt: corrupt);
    final coordinator = HostControlCoordinator(client: host);

    final recovered = await coordinator.recoverTunnelSession(
      expectedCorruptSnapshot: corrupt,
    );

    expect(host.recoverSnapshot, corrupt);
    expect(
      recovered.after.tunnel.lifecycle.artifactApply.recoveryRequired,
      isFalse,
    );
    expect(recovered.after.tunnel.lifecycle.corruptSnapshot, isNull);
  });

  test('corrupt recovery rejects a different confirmed snapshot', () async {
    final current = CorruptTunnelSnapshotView(
      sha256: 'a' * 64,
      sizeBytes: 81,
    );
    final stale = CorruptTunnelSnapshotView(
      sha256: 'b' * 64,
      sizeBytes: 81,
    );
    final host = _HostClientFake(corrupt: current);
    final coordinator = HostControlCoordinator(client: host);

    await expectLater(
      coordinator.recoverTunnelSession(
        expectedCorruptSnapshot: stale,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        ),
      ),
    );

    expect(host.recoverSnapshot, isNull);
    expect(host.mutationEffects, 0);
  });

  test('pending transport outcome keeps the same ref and queries it', () async {
    final host = _HostClientFake(throwPending: true);
    final coordinator = HostControlCoordinator(client: host);

    final result = await coordinator.updateLanguage('en-US');

    expect(host.queryHandles, [host.lastHandle!.logicalId]);
    expect(result.command.handle.logicalId, host.lastHandle!.logicalId);
    expect(host.mutationEffects, 1);
  });

  test('explicit resume forwards the same ref without a fresh identity',
      () async {
    final host = _HostClientFake();
    final handle = _handle(
      common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      nonce: 7,
    );
    final coordinator = HostControlCoordinator(client: host);

    final result = await coordinator.updateLanguage(
      'en-US',
      resumeHandle: handle,
    );

    expect(host.receivedResumeHandle?.logicalId, handle.logicalId);
    expect(result.command.handle.logicalId, handle.logicalId);
    expect(host.queryHandles, [handle.logicalId]);
  });

  test('timeout performs an explicit final query and exposes resumable handle',
      () async {
    var now = 1000;
    final delays = <Duration>[];
    final host = _HostClientFake(neverTerminal: true);
    final coordinator = HostControlCoordinator(
      client: host,
      commandDeadline: const Duration(milliseconds: 20),
      pollBackoff: const [
        Duration(milliseconds: 2),
        Duration(milliseconds: 7),
      ],
      maxPollAttempts: 3,
      nowMs: () => now,
      delay: (duration) async {
        delays.add(duration);
        now += duration.inMilliseconds;
      },
    );

    HostControlCommandTimeoutException? timeout;
    try {
      await coordinator.updateLanguage('en-US');
      fail('the non-terminal Host command unexpectedly completed');
    } on HostControlCommandTimeoutException catch (error) {
      timeout = error;
    }
    expect(timeout.handle.logicalId, host.lastHandle!.logicalId);
    expect(host.queryHandles, hasLength(4));
    expect(host.queryHandles.toSet(), {host.lastHandle!.logicalId});
    expect(delays, const [
      Duration(milliseconds: 2),
      Duration(milliseconds: 7),
    ]);
  });

  test('concurrent commands are serialized onto refreshed evidence', () async {
    final firstQuery = Completer<void>();
    final host = _HostClientFake(firstQueryGate: firstQuery.future);
    final coordinator = HostControlCoordinator(client: host);

    final language = coordinator.updateLanguage('en-US');
    final routing = coordinator.applyTunnelPreferences(false);
    await Future<void>.delayed(Duration.zero);

    expect(host.mutationEffects, 1);
    firstQuery.complete();
    await Future.wait([language, routing]);

    expect(host.mutationEffects, 2);
    expect(host.applyExpectedHostVersion, _version(12));
    expect(host.applyExpectedPreferenceGeneration, 5);
  });

  test('authority is one OP219 snapshot with nonterminal command metadata',
      () async {
    final command = _receipt(
      _handle(
        common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
        nonce: 49,
      ),
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: null,
      updatedAt: 2500,
    );
    final host = _HostClientFake()..seedCommand(command);
    final coordinator = HostControlCoordinator(client: host);

    final authority = await coordinator.readAuthority();

    expect(host.calls, ['snapshot']);
    expect(host.snapshotReads, 1);
    expect(authority.nonterminalPublicCommands, [command]);
    expect(authority.dedupeFloorUnixMs, 1);
    expect(authority.capturedUnixMs, 3000);
  });

  test('concurrent authority reads share OP219 and a failed read is retryable',
      () async {
    final gate = Completer<void>();
    addTearDown(() {
      if (!gate.isCompleted) gate.complete();
    });
    final sharedHost = _HostClientFake(snapshotGate: gate.future);
    final shared = HostControlCoordinator(client: sharedHost);

    final first = shared.readAuthority();
    final second = shared.readAuthority();
    await Future<void>.delayed(Duration.zero);

    expect(sharedHost.snapshotReads, 1);
    gate.complete();
    final results = await Future.wait([first, second]);
    expect(results[0].hostStateVersion, results[1].hostStateVersion);
    expect(sharedHost.snapshotReads, 1);

    final retryHost = _HostClientFake(snapshotFailuresRemaining: 1);
    final retrying = HostControlCoordinator(client: retryHost);
    await expectLater(
      retrying.readAuthority(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect((await retrying.readAuthority()).hostStateVersion, _version(10));
    expect(retryHost.snapshotReads, 2);
  });

  test(
      'tunnel status starts a fresh read after an older coalesced authority read',
      () async {
    final capturedBeforeCommit = await _HostClientFake().getHostSnapshot();
    final originalReply = Completer<HostSnapshotView>();
    final host = _HostClientFake()
      ..queuedSnapshotReads.add(() => originalReply.future);
    final coordinator = HostControlCoordinator(client: host);
    final oldRead = coordinator.readAuthority();
    final coalescedOldRead = coordinator.readAuthority();
    await Future<void>.delayed(Duration.zero);
    expect(host.snapshotReads, 1);
    host.hostGeneration = 11;
    final afterCommitStatus = coordinator.getTunnelStatus();
    originalReply.complete(capturedBeforeCommit);
    expect((await oldRead).hostStateVersion, _version(10));
    expect((await coalescedOldRead).hostStateVersion, _version(10));
    expect((await afterCommitStatus).lifecycle.hostStateVersion, _version(11));
    expect(host.snapshotReads, 2);
  });

  test('a fresh tunnel read does not reuse a failed earlier authority future',
      () async {
    final originalReply = Completer<HostSnapshotView>();
    final host = _HostClientFake()
      ..queuedSnapshotReads.add(() => originalReply.future);
    final coordinator = HostControlCoordinator(client: host);
    final oldFailure = expectLater(coordinator.readAuthority(),
        throwsA(isA<NetPilotControlV1Exception>()));
    await Future<void>.delayed(Duration.zero);
    final fresh = coordinator.getTunnelStatus();
    originalReply.completeError(
        const NetPilotControlV1Exception('old read failed', retryable: true));
    await oldFailure;
    expect((await fresh).lifecycle.hostStateVersion, _version(10));
    expect(host.snapshotReads, 2);
  });

  test('covering authority retries a transient OP219 failure within its bound',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 53,
    );
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final successor = _cursor(generation: 4, revision: 1, updatedAt: 2401);
    final terminal = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      phase: HostCommandPhaseView.settled,
      version: _version(10),
      target: target,
      updatedAt: 2501,
    );
    final host = _HostClientFake(
      initialSession: successor,
      snapshotFailuresRemaining: 1,
    )
      ..tunnelState = TunnelLifecycleStateView.stopped
      ..seedCommand(terminal);
    final delays = <Duration>[];
    final coordinator = HostControlCoordinator(
      client: host,
      pollBackoff: const [Duration(milliseconds: 7)],
      maxAuthorityReadAttempts: 2,
      delay: (duration) async => delays.add(duration),
    );

    final result = await coordinator.stopTunnel(
      resumeHandle: handle,
      resumeCommand: terminal,
    );

    expect(result.command, terminal);
    expect(result.after.hostStateVersion, _version(10));
    expect(host.snapshotReads, 2);
    expect(host.queryHandles, isEmpty);
    expect(host.mutationEffects, 0);
    expect(delays, const [Duration(milliseconds: 7)]);
  });

  test('covering authority stops at its configured read-attempt bound',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 54,
    );
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final terminal = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      phase: HostCommandPhaseView.settled,
      version: _version(10),
      target: target,
      updatedAt: 2501,
    );
    final host = _HostClientFake(
      initialSession: _cursor(
        generation: 4,
        revision: 1,
        updatedAt: 2401,
      ),
      snapshotFailuresRemaining: 3,
    )
      ..tunnelState = TunnelLifecycleStateView.stopped
      ..seedCommand(terminal);
    final delays = <Duration>[];
    final coordinator = HostControlCoordinator(
      client: host,
      pollBackoff: const [Duration(milliseconds: 7)],
      maxAuthorityReadAttempts: 2,
      delay: (duration) async => delays.add(duration),
    );

    await expectLater(
      coordinator.stopTunnel(
        resumeHandle: handle,
        resumeCommand: terminal,
      ),
      throwsA(
        isA<HostControlCommandTimeoutException>()
            .having(
              (error) => error.handle.logicalId,
              'logicalId',
              handle.logicalId,
            )
            .having((error) => error.receipt, 'receipt', terminal),
      ),
    );

    expect(host.snapshotReads, 2);
    expect(host.queryHandles, isEmpty);
    expect(host.mutationEffects, 0);
    expect(delays, const [Duration(milliseconds: 7)]);
  });

  test('missing and split Host snapshot versions fail closed', () async {
    final missing = HostControlCoordinator(
      client: _HostClientFake(omitHostVersion: true),
    );
    await expectLater(
      missing.readAuthority(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    final split = HostControlCoordinator(
      client: _HostClientFake(splitSameVersionAuthority: true),
    );
    await expectLater(
      split.readAuthority(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('rejected authority cannot poison observation high-water marks',
      () async {
    final initialSession = _cursor();
    final host = _HostClientFake(initialSession: initialSession);
    final coordinator = HostControlCoordinator(client: host);

    expect((await coordinator.readAuthority()).hostStateVersion, _version(10));

    host
      ..overrideVersion = _version(99)
      ..initialSession = _cursor(
        generation: 2,
        updatedAt: initialSession.updatedAt + 1,
      )
      ..preferences = const UiPreferencesView(
        language: 'en-US',
        smartRouting: true,
        generation: 4,
      );
    await expectLater(
      coordinator.readAuthority(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    host
      ..overrideVersion = null
      ..initialSession = initialSession
      ..preferences = const UiPreferencesView(
        language: 'zh-CN',
        smartRouting: true,
        generation: 4,
      );
    final recovered = await coordinator.readAuthority();

    expect(recovered.hostStateVersion, _version(10));
    expect(recovered.tunnel.lifecycle.sessionCursor, initialSession);
    expect(recovered.preferences.language, 'zh-CN');
    expect(host.snapshotReads, 3);
  });

  test(
      'rejected mutation projection cannot poison observation high-water marks',
      () async {
    final host = _HostClientFake(invalidApplyPreferencesResponse: true);
    final coordinator = HostControlCoordinator(client: host);

    expect((await coordinator.readAuthority()).hostStateVersion, _version(10));
    await expectLater(
      coordinator.applyTunnelPreferences(false),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    host
      ..hostGeneration = 10
      ..preferences = const UiPreferencesView(
        language: 'zh-CN',
        smartRouting: true,
        generation: 4,
      )
      .._running = null;
    final recovered = await coordinator.readAuthority();

    expect(recovered.hostStateVersion, _version(10));
    expect(recovered.preferences.smartRouting, isTrue);
  });

  test('Host lineage, generation, and same-ref cursor regressions fail closed',
      () async {
    final host = _HostClientFake();
    final coordinator = HostControlCoordinator(client: host);
    await coordinator.readAuthority();

    host.overrideVersion = HostStateVersionView(
      lineage: 'h1:22222222222222222222222222222222',
      generation: 11,
    );
    await expectLater(
      coordinator.readAuthority(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    final cursorHost = _HostClientFake(initialSession: _cursor(revision: 3));
    final cursorCoordinator = HostControlCoordinator(client: cursorHost);
    await cursorCoordinator.readAuthority();
    cursorHost.initialSession = _cursor(revision: 2);
    await expectLater(
      cursorCoordinator.readAuthority(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('Stop rejects legacy same-ref and malformed successor tombstones',
      () async {
    TunnelSessionCursorView legacySameRef(TunnelSessionCursorView expected) =>
        TunnelSessionCursorView(
          opaqueId: expected.opaqueId,
          generation: expected.generation,
          revision: expected.revision + 1,
          updatedAt: expected.updatedAt + 1,
        );
    TunnelSessionCursorView reusedOpaqueId(TunnelSessionCursorView expected) =>
        TunnelSessionCursorView(
          opaqueId: expected.opaqueId,
          generation: expected.generation + 1,
          revision: 1,
          updatedAt: expected.updatedAt + 1,
        );
    TunnelSessionCursorView skippedGeneration(
      TunnelSessionCursorView expected,
    ) =>
        TunnelSessionCursorView(
          opaqueId: 'skipped-${expected.opaqueId}',
          generation: expected.generation + 2,
          revision: 1,
          updatedAt: expected.updatedAt + 1,
        );

    for (final witnessFactory in [
      legacySameRef,
      reusedOpaqueId,
      skippedGeneration,
    ]) {
      final host = _HostClientFake(stopWitnessFactory: witnessFactory);
      final coordinator = HostControlCoordinator(client: host);
      await coordinator.startTunnel('profile-1', smartRouting: false);
      final admitted = await coordinator.stopTunnel();

      await expectLater(
        coordinator.stopTunnel(
          resumeHandle: admitted.command.handle,
          resumeCommand: admitted.command,
        ),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
    }
  });

  test(
      'Stop accepts an exact idempotent witness only when authority was already stopped',
      () async {
    final stoppedCursor = _cursor(generation: 4, revision: 1, updatedAt: 2500);
    final host = _HostClientFake(
      initialSession: stoppedCursor,
      stopWitnessFactory: (expected) => expected,
    )..tunnelState = TunnelLifecycleStateView.stopped;
    final coordinator = HostControlCoordinator(client: host);

    final admitted = await coordinator.stopTunnel();
    final result = await coordinator.stopTunnel(
      resumeHandle: admitted.command.handle,
      resumeCommand: admitted.command,
    );

    expect(result.command.state, common.MutationState.MUTATION_STATE_COMMITTED);
    expect(
        result.after.tunnel.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(result.after.tunnel.lifecycle.sessionCursor, stoppedCursor);
    expect(host.stopCursor, stoppedCursor);
  });

  test('terminal rejection and unknown state are never treated as success',
      () async {
    for (final state in [
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      common.MutationState.MUTATION_STATE_UNKNOWN,
    ]) {
      final coordinator = HostControlCoordinator(
        client: _HostClientFake(queryState: state),
      );
      await expectLater(
        coordinator.updateLanguage('en-US'),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
    }
  });

  test(
      'payload-dependent cold recovery observes UNKNOWN to terminal without mutation',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      nonce: 52,
    );
    final unknown = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_UNKNOWN,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: null,
      updatedAt: 2500,
    );
    late final _HostClientFake host;
    host = _HostClientFake(
      queryReceiptFactory: (running, queryCount) {
        if (queryCount == 1) {
          return running;
        }
        host.hostGeneration = 11;
        return _receipt(
          handle,
          state: common.MutationState.MUTATION_STATE_COMMITTED,
          phase: HostCommandPhaseView.settled,
          version: _version(11),
          target: null,
          updatedAt: 2501,
        );
      },
    )..seedCommand(unknown);
    final coordinator = HostControlCoordinator(client: host);

    final before = await coordinator.readAuthority();
    final result = await coordinator.reconcilePayloadDependentCommand(unknown);

    expect(before.nonterminalPublicCommands, [unknown]);
    expect(result.before.hostStateVersion, _version(10));
    expect(result.command.state, common.MutationState.MUTATION_STATE_COMMITTED);
    expect(result.after.hostStateVersion, _version(11));
    expect(result.after.nonterminalPublicCommands, isEmpty);
    expect(host.queryHandles, [handle.logicalId, handle.logicalId]);
    expect(host.mutationEffects, 0);
  });

  test('payload-dependent cold recovery returns terminal rejection as evidence',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      nonce: 53,
    );
    final running = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: null,
      updatedAt: 2500,
    );
    late final _HostClientFake host;
    host = _HostClientFake(
      queryReceiptFactory: (command, queryCount) {
        host.hostGeneration = 11;
        return _receipt(
          handle,
          state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
          phase: HostCommandPhaseView.settled,
          version: _version(11),
          target: null,
          updatedAt: 2501,
          terminalError: HostCommandTerminalErrorView(
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message: 'Host rejected the retained payload',
            fieldViolations: {},
          ),
        );
      },
    )..seedCommand(running);
    final coordinator = HostControlCoordinator(client: host);
    await coordinator.readAuthority();

    final result = await coordinator.reconcilePayloadDependentCommand(running);

    expect(
      result.command.state,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    );
    expect(
        result.after.hostStateVersion.covers(result.command.hostStateVersion),
        isTrue);
    expect(host.queryHandles, [handle.logicalId]);
    expect(host.mutationEffects, 0);
  });

  test('payload-dependent observer rejects lifecycle commands', () async {
    final handle = _handle(
      common.Operation.OPERATION_START_TUNNEL,
      nonce: 54,
    );
    final running = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: null,
      updatedAt: 2500,
    );
    final host = _HostClientFake()..seedCommand(running);
    final coordinator = HostControlCoordinator(client: host);
    await coordinator.readAuthority();

    await expectLater(
      coordinator.reconcilePayloadDependentCommand(running),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(host.queryHandles, isEmpty);
    expect(host.mutationEffects, 0);
  });

  test('fresh rejected Stop reads covering authority before returning terminal',
      () async {
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final host = _HostClientFake(
      initialSession: target,
      queryState: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    );
    final coordinator = HostControlCoordinator(client: host);

    final admitted = await coordinator.stopTunnel();
    final result = await coordinator.stopTunnel(
      resumeHandle: admitted.command.handle,
      resumeCommand: admitted.command,
    );

    expect(
      result.command.state,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    );
    expect(result.command.targetTunnel, target);
    expect(
        result.after.hostStateVersion.covers(result.command.hostStateVersion),
        isTrue);
    expect(host.queryHandles, [result.command.handle.logicalId]);
    expect(host.mutationEffects, 1);
  });

  test('resumed Stop preserves its initial target and version fences',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 41,
    );
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final initial = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: target,
      updatedAt: 2500,
    );

    for (final regression in ['target', 'version']) {
      final host = _HostClientFake(
        queryReceiptFactory: (running, queryCount) => _receipt(
          handle,
          state: common.MutationState.MUTATION_STATE_COMMITTED,
          phase: HostCommandPhaseView.settled,
          version: regression == 'version' ? _version(9) : _version(11),
          target: regression == 'target'
              ? _cursor(generation: 4, revision: 1, updatedAt: 2501)
              : target,
          updatedAt: 2501,
        ),
      )..seedCommand(initial);
      final coordinator = HostControlCoordinator(client: host);

      await expectLater(
        coordinator.stopTunnel(
          resumeHandle: handle,
          resumeCommand: initial,
        ),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
      expect(host.queryHandles, [handle.logicalId]);
      expect(host.mutationEffects, 0);
    }
  });

  test('resumed Stop returns exact terminal rejection after fresh authority',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 42,
    );
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final initial = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: target,
      updatedAt: 2500,
    );
    final host = _HostClientFake(
      queryReceiptFactory: (running, queryCount) => _receipt(
        handle,
        state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
        phase: HostCommandPhaseView.settled,
        version: _version(11),
        target: target,
        updatedAt: 2501,
        terminalError: HostCommandTerminalErrorView(
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          message: 'Stop was rejected',
          fieldViolations: {},
        ),
      ),
    )
      ..hostGeneration = 11
      ..seedCommand(initial);
    final coordinator = HostControlCoordinator(client: host);

    final result = await coordinator.stopTunnel(
      resumeHandle: handle,
      resumeCommand: initial,
    );

    expect(
      result.command.state,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    );
    expect(result.command.targetTunnel, target);
    expect(
      result.after.tunnel.lifecycle.session,
      isA<AbsentTunnelSessionIdentityView>(),
    );
    expect(host.queryHandles, [handle.logicalId]);
    expect(host.mutationEffects, 0);
  });

  test('covering authority accepts an older exact terminal Stop receipt',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 50,
    );
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final successor = _cursor(generation: 4, revision: 1, updatedAt: 2401);
    final terminal = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      phase: HostCommandPhaseView.settled,
      version: _version(10),
      target: target,
      updatedAt: 2501,
    );
    final host = _HostClientFake(initialSession: successor)
      ..hostGeneration = 11
      ..tunnelState = TunnelLifecycleStateView.stopped
      ..seedCommand(terminal);
    final coordinator = HostControlCoordinator(client: host);

    expect((await coordinator.readAuthority()).hostStateVersion, _version(11));
    final result = await coordinator.stopTunnel(
      resumeHandle: handle,
      resumeCommand: terminal,
    );

    expect(result.command, terminal);
    expect(result.after.hostStateVersion, _version(11));
    expect(result.after.hostStateVersion.covers(terminal.hostStateVersion),
        isTrue);
    expect(host.snapshotReads, 2);
    expect(host.queryHandles, isEmpty);
    expect(host.mutationEffects, 0);

    host.hostGeneration = 10;
    await expectLater(
      coordinator.readAuthority(),
      throwsA(isA<NetPilotControlV1Exception>()),
      reason: 'the historical receipt must not lower the authority high-water',
    );
  });

  test('exact terminal receipt with another Host lineage fails closed',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 51,
    );
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final successor = _cursor(generation: 4, revision: 1, updatedAt: 2401);
    final terminal = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      phase: HostCommandPhaseView.settled,
      version: HostStateVersionView(
        lineage: 'h1:22222222222222222222222222222222',
        generation: 10,
      ),
      target: target,
      updatedAt: 2501,
    );
    final host = _HostClientFake(initialSession: successor)
      ..hostGeneration = 11
      ..tunnelState = TunnelLifecycleStateView.stopped
      ..seedCommand(terminal);
    final coordinator = HostControlCoordinator(client: host);
    await coordinator.readAuthority();

    await expectLater(
      coordinator.stopTunnel(
        resumeHandle: handle,
        resumeCommand: terminal,
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(host.snapshotReads, 1);
    expect(host.queryHandles, isEmpty);
    expect(host.mutationEffects, 0);
    expect((await coordinator.readAuthority()).hostStateVersion, _version(11));
  });

  test('resumed Stop accepts synthetic expiry without a retained target',
      () async {
    final handle = _handle(
      common.Operation.OPERATION_STOP_TUNNEL,
      nonce: 46,
    );
    final target = _cursor(generation: 3, revision: 2, updatedAt: 2400);
    final initial = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _version(10),
      target: target,
      updatedAt: 2500,
    );
    final host = _HostClientFake(
      initialSession: target,
      queryReceiptFactory: (running, queryCount) => HostCommandReceiptView(
        handle: handle,
        state: common.MutationState.MUTATION_STATE_EXPIRED,
        phase: HostCommandPhaseView.settled,
        replayed: false,
        targetTunnel: null,
        updatedAt: handle.expiresUnixMs,
        terminalAt: handle.expiresUnixMs,
        terminalError: null,
        hostStateVersion: _version(11),
      ),
    )
      ..hostGeneration = 11
      ..seedCommand(initial);
    final coordinator = HostControlCoordinator(client: host);

    final result = await coordinator.stopTunnel(
      resumeHandle: handle,
      resumeCommand: initial,
    );

    expect(result.command.state, common.MutationState.MUTATION_STATE_EXPIRED);
    expect(result.command.targetTunnel, isNull);
    expect(
      result.after.hostStateVersion.covers(result.command.hostStateVersion),
      isTrue,
    );
    expect(host.queryHandles, [handle.logicalId]);
    expect(host.mutationEffects, 0);
  });
}

final class _HostClientFake extends NetPilotControlV1ClientPortStub {
  _HostClientFake({
    this.throwPending = false,
    this.neverTerminal = false,
    this.omitHostVersion = false,
    this.splitSameVersionAuthority = false,
    this.snapshotGate,
    this.snapshotFailuresRemaining = 0,
    this.queryState,
    this.firstQueryGate,
    this.startQueryGate,
    this.startState = TunnelLifecycleStateView.running,
    this.throwPendingStart = false,
    this.startReservationOnlyResponse = false,
    this.invalidApplyPreferencesResponse = false,
    bool autoPublishStartWitness = true,
    this.stopWitnessFactory,
    this.queryReceiptFactory,
    this.corrupt,
    TunnelSessionCursorView? initialSession,
  })  : _publishStartWitness = autoPublishStartWitness,
        initialSession = initialSession,
        tunnelState = corrupt != null
            ? TunnelLifecycleStateView.failed
            : initialSession == null
                ? TunnelLifecycleStateView.stopped
                : TunnelLifecycleStateView.running;

  final bool throwPending;
  final bool neverTerminal;
  final bool omitHostVersion;
  final bool splitSameVersionAuthority;
  final Future<void>? snapshotGate;
  int snapshotFailuresRemaining;
  final common.MutationState? queryState;
  final Future<void>? firstQueryGate;
  final Future<void>? startQueryGate;
  final TunnelLifecycleStateView startState;
  final bool throwPendingStart;
  final bool startReservationOnlyResponse;
  final bool invalidApplyPreferencesResponse;
  final TunnelSessionCursorView Function(TunnelSessionCursorView)?
      stopWitnessFactory;
  final HostCommandReceiptView Function(
    HostCommandReceiptView running,
    int queryCount,
  )? queryReceiptFactory;
  final CorruptTunnelSnapshotView? corrupt;

  UiPreferencesView preferences = const UiPreferencesView(
    language: 'zh-CN',
    smartRouting: true,
    generation: 4,
  );
  int hostGeneration = 10;
  TunnelSessionCursorView? initialSession;
  TunnelLifecycleStateView tunnelState;
  HostStateVersionView? overrideVersion;
  String profileId = '';
  int mutationEffects = 0;
  int _nonce = 0;
  int snapshotReads = 0;
  final List<Future<HostSnapshotView> Function()> queuedSnapshotReads = [];
  final List<String> calls = [];
  final List<String> queryHandles = [];
  NetPilotMutationHandle? lastHandle;
  NetPilotMutationHandle? receivedResumeHandle;
  int? expectedPreferenceGeneration;
  HostStateVersionView? expectedHostVersion;
  TunnelSessionExpectationView? startExpectation;
  TunnelSessionExpectationView? applyExpectation;
  HostStateVersionView? applyExpectedHostVersion;
  int? applyExpectedPreferenceGeneration;
  TunnelSessionCursorView? stopCursor;
  TunnelStopReasonView? stopReason;
  CorruptTunnelSnapshotView? recoverSnapshot;
  HostCommandReceiptView? _running;
  var _queryCount = 0;
  var startTerminalQueries = 0;
  String? _pendingStartProfileId;
  TunnelSessionCursorView? _pendingStartSession;
  bool _publishStartWitness;

  void seedCommand(HostCommandReceiptView command) {
    _running = command;
    lastHandle = command.handle;
  }

  void publishPendingStartWitness() {
    _publishStartWitness = true;
  }

  HostStateVersionView get _currentVersion =>
      overrideVersion ?? _version(hostGeneration);

  @override
  Future<UiPreferencesView> loadUiPreferences() async {
    calls.add('preferences');
    return preferences;
  }

  @override
  Future<TunnelStatusView> getTunnelStatus() async {
    calls.add('status');
    return _currentTunnelStatus();
  }

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    calls.add('snapshot');
    snapshotReads += 1;
    if (queuedSnapshotReads.isNotEmpty) {
      return queuedSnapshotReads.removeAt(0)();
    }
    final gate = snapshotGate;
    if (gate != null) await gate;
    if (snapshotFailuresRemaining > 0) {
      snapshotFailuresRemaining -= 1;
      throw const NetPilotControlV1Exception(
        'Host snapshot is temporarily unavailable',
        retryable: true,
      );
    }
    final tunnel = _currentTunnelStatus();
    final lifecycleVersion = tunnel.lifecycle.hostStateVersion;
    final rootVersion = splitSameVersionAuthority && lifecycleVersion != null
        ? HostStateVersionView(
            lineage: lifecycleVersion.lineage,
            generation: lifecycleVersion.generation + 1,
          )
        : _currentVersion;
    final running = _running;
    final commands = running != null &&
            {
              common.MutationState.MUTATION_STATE_RESERVED,
              common.MutationState.MUTATION_STATE_RUNNING,
              common.MutationState.MUTATION_STATE_UNKNOWN,
            }.contains(running.state)
        ? [running]
        : const <HostCommandReceiptView>[];
    return HostSnapshotView(
      durable: HostDurableSnapshotView(
        hostStateVersion: rootVersion,
        preferences: preferences,
        tunnelLifecycle: tunnel.lifecycle,
        nonterminalPublicCommands: commands,
        dedupeFloorUnixMs: 1,
        capturedUnixMs: 3000,
      ),
      runtime: tunnel.runtime,
    );
  }

  TunnelStatusView _currentTunnelStatus() {
    final pendingStartSession = _pendingStartSession;
    if (pendingStartSession != null && _publishStartWitness) {
      initialSession = pendingStartSession;
      profileId = _pendingStartProfileId!;
      tunnelState = startState;
      _pendingStartSession = null;
      _pendingStartProfileId = null;
    }
    final corruptVisible = corrupt != null && mutationEffects == 0;
    final targetVersion = CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 2,
    );
    final artifactApply = corruptVisible
        ? TunnelArtifactApplyView.checked(
            state: TunnelArtifactApplyStateView.failed,
            targetCoreStateVersion: targetVersion,
            failure: const TunnelFailureView.local(
              message: 'corrupt snapshot',
              retryable: false,
            ),
            recoveryRequired: true,
          )
        : const TunnelArtifactApplyView.notRequired();
    final session = corruptVisible
        ? TunnelSessionIdentityView.corrupt(corrupt!)
        : initialSession == null
            ? const TunnelSessionIdentityView.absent()
            : TunnelSessionIdentityView.session(initialSession!);
    return TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: corruptVisible ? TunnelLifecycleStateView.failed : tunnelState,
        session: session,
        hostStateVersion: omitHostVersion ? null : _currentVersion,
        artifactApply: artifactApply,
        profileId: _optionalProfileId,
        failure: corruptVisible
            ? const TunnelFailureView.local(
                message: 'corrupt snapshot',
                retryable: false,
              )
            : null,
      ),
      runtime: const TunnelRuntimeView(
        transition: TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
      ),
    );
  }

  @override
  Future<NotificationPermissionView> getNotificationPermissionStatus() async {
    throw UnsupportedError('not used by Host coordinator tests');
  }

  @override
  Future<UpdateUiPreferencesCommit> updateUiPreferences({
    required String languageTag,
    required int expectedGeneration,
    required HostStateVersionView expectedHostStateVersion,
    bool? quickSettingsHintAcknowledged,
    bool? startupSelfTestDisabled,
    String? profileIntroductionSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    expectedPreferenceGeneration = expectedGeneration;
    expectedHostVersion = expectedHostStateVersion;
    receivedResumeHandle = resumeHandle;
    final command = _begin(
      common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      resumeHandle: resumeHandle,
    );
    preferences = UiPreferencesView(
      language: languageTag,
      smartRouting: preferences.smartRouting,
      generation: preferences.generation + 1,
      startupSelfTestDisabled:
          startupSelfTestDisabled ?? preferences.startupSelfTestDisabled,
      quickSettingsHintAcknowledged: quickSettingsHintAcknowledged ??
          preferences.quickSettingsHintAcknowledged,
      profileIntroductionSha256:
          profileIntroductionSha256 ?? preferences.profileIntroductionSha256,
    );
    if (throwPending) {
      throw NetPilotMutationPendingException(
        handle: command.handle,
        message: 'late response',
      );
    }
    return UpdateUiPreferencesCommit(
      preferences: preferences,
      command: command,
    );
  }

  @override
  Future<ApplyTunnelPreferencesCommit> applyTunnelPreferences({
    required bool smartRouting,
    required int expectedPreferencesGeneration,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    applyExpectation = expectedTunnel;
    applyExpectedHostVersion = expectedHostStateVersion;
    applyExpectedPreferenceGeneration = expectedPreferencesGeneration;
    final command = _begin(
      common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      target: initialSession,
      resumeHandle: resumeHandle,
    );
    final projectedPreferences = UiPreferencesView(
      language: preferences.language,
      smartRouting: smartRouting,
      generation:
          preferences.generation + (invalidApplyPreferencesResponse ? 0 : 1),
      quickSettingsHintAcknowledged: preferences.quickSettingsHintAcknowledged,
      startupSelfTestDisabled: preferences.startupSelfTestDisabled,
      profileIntroductionSha256: preferences.profileIntroductionSha256,
    );
    if (!invalidApplyPreferencesResponse) {
      preferences = projectedPreferences;
    }
    return ApplyTunnelPreferencesCommit(
      preferences: projectedPreferences,
      command: command,
      tunnel: _snapshot(),
    );
  }

  @override
  Future<HostTunnelCommandCommit> startTunnel(
    String requestedProfileId, {
    bool? smartRouting,
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    startExpectation = expectedTunnel;
    final previous = initialSession;
    final command = _begin(
      common.Operation.OPERATION_START_TUNNEL,
      target: previous,
      resumeHandle: resumeHandle,
    );
    if (startReservationOnlyResponse) {
      final reservation = _snapshot();
      _pendingStartProfileId = requestedProfileId;
      _pendingStartSession = _cursor(
        generation: (previous?.generation ?? 0) + 1,
        revision: 1,
        updatedAt: 2000 + hostGeneration,
      );
      return HostTunnelCommandCommit(command: command, tunnel: reservation);
    }
    profileId = requestedProfileId;
    initialSession = _cursor(
      generation: (previous?.generation ?? 0) + 1,
      revision: 1,
      updatedAt: 2000 + hostGeneration,
    );
    tunnelState = startState;
    if (throwPendingStart) {
      throw NetPilotMutationPendingException(
        handle: command.handle,
        message: 'start response was lost after durable admission',
      );
    }
    return HostTunnelCommandCommit(command: command, tunnel: _snapshot());
  }

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    stopCursor = expectedTunnel;
    stopReason = reason;
    final command = _begin(
      common.Operation.OPERATION_STOP_TUNNEL,
      target: expectedTunnel,
      resumeHandle: resumeHandle,
    );
    initialSession = stopWitnessFactory?.call(expectedTunnel) ??
        TunnelSessionCursorView(
          opaqueId: 'session-${expectedTunnel.generation + 1}',
          generation: expectedTunnel.generation + 1,
          revision: 1,
          updatedAt: expectedTunnel.updatedAt + 1,
        );
    tunnelState = TunnelLifecycleStateView.stopped;
    profileId = '';
    return HostTunnelCommandCommit(command: command, tunnel: _snapshot());
  }

  @override
  Future<RecoverTunnelSessionCommit> recoverTunnelSession({
    required CorruptTunnelSnapshotView expectedCorruptSnapshot,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    recoverSnapshot = expectedCorruptSnapshot;
    final command = _begin(
      common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
      resumeHandle: resumeHandle,
    );
    initialSession = null;
    tunnelState = TunnelLifecycleStateView.stopped;
    return RecoverTunnelSessionCommit(
      command: command,
      tunnel: _snapshot(),
      evidence: TunnelSessionRecoveryEvidenceView(
        id: 'evidence-1',
        snapshot: expectedCorruptSnapshot,
      ),
    );
  }

  @override
  Future<HostCommandReceiptView> queryHostCommand(
    NetPilotMutationHandle handle,
  ) async {
    queryHandles.add(handle.logicalId);
    _queryCount += 1;
    if (handle.operation == common.Operation.OPERATION_START_TUNNEL) {
      startTerminalQueries += 1;
      final gate = startQueryGate;
      if (gate != null) {
        await gate;
      }
    }
    if (_queryCount == 1 && firstQueryGate != null) {
      await firstQueryGate;
    }
    final running = _running!;
    final custom = queryReceiptFactory;
    if (custom != null) {
      final observed = custom(running, _queryCount);
      _running = observed;
      return observed;
    }
    if (neverTerminal) {
      return running;
    }
    final state = queryState ?? common.MutationState.MUTATION_STATE_COMMITTED;
    final phase = state == common.MutationState.MUTATION_STATE_UNKNOWN
        ? HostCommandPhaseView.dispatched
        : HostCommandPhaseView.settled;
    if (running.state == state && running.phase == phase) {
      return running;
    }
    // Every durable command transition is a Host Authority commit.
    hostGeneration += 1;
    final observed = _receipt(
      handle,
      state: state,
      phase: phase,
      version: _currentVersion,
      target: running.targetTunnel,
      updatedAt: running.updatedAt + 1,
      terminalError:
          state == common.MutationState.MUTATION_STATE_REJECTED_TERMINAL
              ? HostCommandTerminalErrorView(
                  code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                  origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                  message: 'rejected by host',
                  fieldViolations: {},
                )
              : null,
    );
    _running = observed;
    return observed;
  }

  HostCommandReceiptView _begin(
    common.Operation operation, {
    TunnelSessionCursorView? target,
    NetPilotMutationHandle? resumeHandle,
  }) {
    mutationEffects += 1;
    hostGeneration += 1;
    final handle = resumeHandle ?? _handle(operation, nonce: ++_nonce);
    lastHandle = handle;
    final updatedAt =
        target == null ? 1000 + hostGeneration : target.updatedAt + 1;
    final running = _receipt(
      handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      version: _currentVersion,
      target: target,
      updatedAt: updatedAt,
    );
    _running = running;
    return running;
  }

  String? get _optionalProfileId => profileId.isEmpty ? null : profileId;

  HostTunnelSnapshotView _snapshot() => TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: tunnelState,
          session: initialSession == null
              ? const TunnelSessionIdentityView.absent()
              : TunnelSessionIdentityView.session(initialSession!),
          hostStateVersion: _currentVersion,
          artifactApply: const TunnelArtifactApplyView.notRequired(),
          profileId: _optionalProfileId,
        ),
        runtime: const TunnelRuntimeView(
          transition: TunnelTransitionView(
            phase: TunnelTransitionPhaseView.idle,
          ),
        ),
      );
}

HostCommandReceiptView _receipt(
  NetPilotMutationHandle handle, {
  required common.MutationState state,
  required HostCommandPhaseView phase,
  required HostStateVersionView version,
  required TunnelSessionCursorView? target,
  required int updatedAt,
  HostCommandTerminalErrorView? terminalError,
}) =>
    HostCommandReceiptView(
      handle: handle,
      state: state,
      phase: phase,
      replayed: false,
      targetTunnel: target,
      updatedAt: updatedAt,
      terminalAt: state == common.MutationState.MUTATION_STATE_COMMITTED ||
              state == common.MutationState.MUTATION_STATE_REJECTED_TERMINAL
          ? updatedAt
          : 0,
      terminalError: terminalError,
      hostStateVersion: version,
    );

HostStateVersionView _version(int generation) => HostStateVersionView(
      lineage: 'h1:11111111111111111111111111111111',
      generation: generation,
    );

TunnelSessionCursorView _cursor({
  int generation = 1,
  int revision = 1,
  int updatedAt = 2000,
}) =>
    TunnelSessionCursorView(
      opaqueId: 'session-$generation',
      generation: generation,
      revision: revision,
      updatedAt: updatedAt,
    );

NetPilotMutationHandle _handle(
  common.Operation operation, {
  required int nonce,
}) =>
    NetPilotMutationHandle(
      common.MutationRef(
        logicalId:
            'm1:1000:2592001000:${nonce.toRadixString(16).padLeft(32, '0')}',
        operation: operation,
        payloadFingerprint:
            'sha256:${nonce.toRadixString(16).padLeft(64, '0')}',
        createdUnixMs: Int64(1000),
        expiresUnixMs: Int64(2592001000),
      ),
    );
