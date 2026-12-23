import 'dart:async';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/host_control_coordinator.dart';
import 'package:netpilot/bridge/models.dart';

import 'support/control_v1_test_support.dart';

const _profileContentSha256 =
    'sha256:00eb8a0ecfecb77c25d7e28890b0a2d479966fd1b88274af09fd5c70b7fc0f71';
const _profileContentLease = ProfileContentLeaseView(
  opaqueToken: 'typed-profile-lease',
  descriptor: ProfileContentDescriptorView(
    contentSizeBytes: 9,
    contentSha256: _profileContentSha256,
  ),
  createdUnixMs: 1700000000000,
  expiresUnixMs: 1700000060000,
);

void main() {
  test('in-flight Start coalesces only the original policy expectation',
      () async {
    final entered = Completer<void>();
    final release = Completer<void>();
    addTearDown(() {
      if (!release.isCompleted) release.complete();
    });
    final typed = _RecordingControlV1Client()
      ..hostSnapshotStarted = entered
      ..hostSnapshotGate = release;
    final bridge = testNetPilotBridge(controlV1Client: typed);
    final policy = 'sha256:${'a' * 64}';
    final first = bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
      expectedRoutingPolicySha256: policy,
    );
    final same = bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
      expectedRoutingPolicySha256: policy,
    );
    expect(identical(first, same), isTrue);
    await entered.future;
    for (final changed in <String?>[null, 'sha256:${'b' * 64}']) {
      await expectLater(
        bridge.startTunnel(
          profileId: 'profile-1',
          smartRouting: false,
          expectedRoutingPolicySha256: changed,
        ),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
    }
    release.complete();
    await first;
    expect(typed.hostMutationCount, 1);
    expect(typed.lastStartRoutingPolicySha256, policy);
  });

  test(
      'pending Start retains policy expectation and queries its original handle',
      () async {
    final typed = _RecordingControlV1Client()..deferStartWitness = true;
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator:
          HostControlCoordinator(client: typed, maxPollAttempts: 1),
    );
    final policy = 'sha256:${'a' * 64}';
    HostControlCommandTimeoutException? pending;
    try {
      await bridge.startTunnel(
        profileId: 'profile-1',
        smartRouting: false,
        expectedRoutingPolicySha256: policy,
      );
      fail('deferred Start unexpectedly completed');
    } on HostControlCommandTimeoutException catch (error) {
      pending = error;
    }
    expect(pending, isNotNull);
    for (final changed in <String?>[null, 'sha256:${'b' * 64}']) {
      await expectLater(
        bridge.startTunnel(
          profileId: 'profile-1',
          smartRouting: false,
          expectedRoutingPolicySha256: changed,
        ),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
    }
    expect(typed.hostMutationCount, 1);
    typed.publishDeferredStartWitness();
    await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
      expectedRoutingPolicySha256: policy,
    );
    expect(typed.hostMutationCount, 1);
    expect(typed.lastStartRoutingPolicySha256, policy);
    expect(typed.startResumeHandles, [isNull]);
    expect(typed.queriedHostCommandHandles, List.filled(3, pending.handle));
  });

  test('runtimeConfig caps typed request sizes', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    await bridge.runtimeConfig(
      'profile-1',
      maxObservations: 1000,
      maxMetricSamples: 1000,
      maxChangeHistory: 1000,
    );

    expect(typed.calls, ['getRuntimeConfig:profile-1:200:200:50']);
  });

  test('probePaths uses control v1 defaults', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final result = await bridge.probePaths(
      'profile-1',
      url: 'https://example.com/generate_204',
      timeoutMs: 5000,
      expected: 'auto',
    );

    expect(result.maxPaths, 16);
    expect(
      typed.calls,
      [
        'probePaths:profile-1:https://example.com/generate_204:5000:auto:true:16'
      ],
    );
  });

  test('updateUiLanguage commits through typed Host authority only', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final preferences = await bridge.updateUiLanguage('zh-CN');

    expect(preferences.language, 'zh-CN');
    expect(typed.lastLanguageTag, 'zh-CN');
    expect(typed.hostQueryCount, 1);
    expect(
      typed.calls.where((call) => call.contains('Profile')),
      isEmpty,
    );
  });

  test('updateUiLanguage is a Host-only no-op for the current language',
      () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final preferences = await bridge.updateUiLanguage('en');

    expect(preferences.language, 'en');
    expect(preferences.generation, 7);
    expect(typed.lastLanguageTag, isNull);
    expect(typed.hostMutationCount, 0);
    expect(typed.hostQueryCount, 0);
    expect(typed.calls, ['getHostSnapshot', 'getHostSnapshot']);
    expect(typed.calls, isNot(contains('listHostCommands:')));
  });

  test('startTunnel commits exact typed Host lifecycle command', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final status = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );

    expect(status.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.lastStartedProfileId, 'profile-1');
    expect(typed.lastStartSmartRouting, isFalse);
    expect(typed.hostQueryCount, 0);
    for (final profileId in <String>['', ' profile-1', 'profile-1 ']) {
      await expectLater(
        bridge.startTunnel(profileId: profileId, smartRouting: true),
        throwsA(isA<FormatException>()),
      );
    }
    expect(typed.hostMutationCount, 1);
  });

  test('startTunnel witness timeout resumes only its exact durable command',
      () async {
    final typed = _RecordingControlV1Client()..deferStartWitness = true;
    final hostControl = HostControlCoordinator(
      client: typed,
      maxPollAttempts: 1,
    );
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: hostControl,
    );

    HostControlCommandTimeoutException? timeout;
    try {
      await bridge.startTunnel(
        profileId: 'profile-1',
        smartRouting: false,
      );
      fail('StartTunnel unexpectedly acquired its deferred session witness');
    } on HostControlCommandTimeoutException catch (error) {
      timeout = error;
    }

    expect(timeout, isNotNull);
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);

    await expectLater(
      bridge.startTunnel(
        profileId: 'profile-2',
        smartRouting: false,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.retryable,
          'retryable',
          isTrue,
        ),
      ),
    );
    expect(typed.hostMutationCount, 1);

    typed.publishDeferredStartWitness();
    final recovered = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );

    expect(recovered.lifecycle.state, TunnelLifecycleStateView.running);
    expect(recovered.lifecycle.profileId, 'profile-1');
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);
    expect(typed.queriedHostCommandHandles, [timeout.handle, timeout.handle]);
  });

  for (final switchProfile in [true, false]) {
    test(
        'timed-out Start releases a different ${switchProfile ? 'profile' : 'policy'} only after its exact rejection',
        () async {
      final typed = _RecordingControlV1Client()
        ..deferStartWitness = true
        ..hostCommandsRemainPending = true;
      final bridge = testNetPilotBridge(
        controlV1Client: typed,
        hostControlCoordinator:
            HostControlCoordinator(client: typed, maxPollAttempts: 1),
      );
      await expectLater(
        bridge.startTunnel(profileId: 'old', smartRouting: false),
        throwsA(isA<HostControlCommandTimeoutException>()),
      );
      final prior = typed._pendingHostCommand!;
      Future<TunnelStatusView> fresh() => bridge.startTunnel(
            profileId: switchProfile ? 'new' : 'old',
            smartRouting: false,
            expectedRoutingPolicySha256:
                switchProfile ? null : 'sha256:${'b' * 64}',
          );
      await expectLater(fresh(), throwsA(isA<NetPilotControlV1Exception>()));
      expect(typed.hostMutationCount, 1);
      typed.hostCommandQueryFactory =
          (_, __) => throw const NetPilotControlV1Exception(
                'temporary Host query failure',
                retryable: true,
              );
      await expectLater(
        fresh(),
        throwsA(isA<HostControlCommandTimeoutException>()),
      );
      expect(typed.hostMutationCount, 1);
      typed
        ..deferStartWitness = false
        ..hostCommandQueryFactory = (pending, _) => HostCommandReceiptView(
              handle: pending.handle,
              state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
              phase: HostCommandPhaseView.settled,
              replayed: false,
              targetTunnel: pending.targetTunnel,
              updatedAt: pending.updatedAt + 1,
              terminalAt: pending.updatedAt + 1,
              terminalError: HostCommandTerminalErrorView(
                code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                message: 'original Start was rejected',
                fieldViolations: {},
              ),
              hostStateVersion: _hostVersion(typed._hostGeneration + 1),
            );
      final started = await fresh();
      expect(started.lifecycle.state, TunnelLifecycleStateView.running);
      expect(started.lifecycle.profileId, switchProfile ? 'new' : 'old');
      expect(typed.hostMutationCount, 2);
      expect(typed.startResumeHandles, [isNull, isNull]);
      expect(typed.queriedHostCommandHandles, List.filled(3, prior.handle));
    });
  }

  test('fresh UNKNOWN Start fails closed on every fresh Host snapshot',
      () async {
    final typed = _RecordingControlV1Client()..freshStartReturnsUnknown = true;
    final bridge = testNetPilotBridge(controlV1Client: typed);

    HostControlCommandTimeoutException? uncertain;
    try {
      await bridge.startTunnel(
        profileId: 'profile-1',
        smartRouting: false,
      );
      fail('UNKNOWN StartTunnel unexpectedly completed');
    } on HostControlCommandTimeoutException catch (error) {
      uncertain = error;
    }

    expect(uncertain, isNotNull);
    expect(uncertain.retryable, isTrue);
    expect(
      uncertain.receipt?.state,
      common.MutationState.MUTATION_STATE_UNKNOWN,
    );
    expect(uncertain.receipt?.handle.logicalId, uncertain.handle.logicalId);
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);

    await expectLater(
      bridge.startTunnel(
        profileId: 'profile-1',
        smartRouting: false,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>()
            .having(
              (error) => error.code,
              'code',
              common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            )
            .having((error) => error.retryable, 'retryable', isTrue),
      ),
    );

    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);
    expect(typed.queriedHostCommandHandles, isEmpty);
  });

  test('Stop wins over delayed Start and its late timeout cannot resurrect',
      () async {
    final witnessDelayStarted = Completer<void>();
    final releaseWitnessDelay = Completer<void>();
    final startMutationStarted = Completer<void>();
    addTearDown(() {
      if (!releaseWitnessDelay.isCompleted) {
        releaseWitnessDelay.complete();
      }
    });
    final typed = _RecordingControlV1Client()
      ..deferStartWitness = true
      ..deferStartWitnessWithCancellableCursor = true
      ..startMutationStarted = startMutationStarted;
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: HostControlCoordinator(
        client: typed,
        maxPollAttempts: 2,
        delay: (_) {
          if (!witnessDelayStarted.isCompleted) {
            witnessDelayStarted.complete();
          }
          return releaseWitnessDelay.future;
        },
      ),
    );

    final oldStart = bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    await startMutationStarted.future;
    await witnessDelayStarted.future;

    final stopped = await bridge.stopTunnel();

    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    releaseWitnessDelay.complete();
    await expectLater(
      oldStart,
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_CANCELLED,
        ),
      ),
    );

    typed
      ..deferStartWitness = false
      ..deferStartWitnessWithCancellableCursor = false
      ..startMutationStarted = null;
    final fresh = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );

    expect(fresh.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 3);
    expect(typed.startResumeHandles, [isNull, isNull]);
  });

  test('concurrent Start waits while exact Stop terminal polling settles',
      () async {
    final stopDelayStarted = Completer<void>();
    final releaseStopDelay = Completer<void>();
    addTearDown(() {
      if (!releaseStopDelay.isCompleted) {
        releaseStopDelay.complete();
      }
    });
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: HostControlCoordinator(
        client: typed,
        maxPollAttempts: 2,
        delay: (_) {
          if (!stopDelayStarted.isCompleted) {
            stopDelayStarted.complete();
          }
          return releaseStopDelay.future;
        },
      ),
    );
    await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    typed
      ..stopResponseProjectionPending = true
      ..pendingHostCommandQueriesBeforeTerminal = 2;

    final stopped = await bridge.stopTunnel();
    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    final freshStart = bridge.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );
    await stopDelayStarted.future;
    await Future<void>.delayed(Duration.zero);

    expect(typed.hostMutationCount, 2);
    expect(typed.startResumeHandles, [isNull]);
    final pendingStop = typed._pendingHostCommand!;
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      everyElement('queryHostCommand:${pendingStop.handle.logicalId}'),
    );
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')).length,
      2,
    );

    releaseStopDelay.complete();
    final restarted = await freshStart;

    expect(restarted.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 3);
    expect(typed.startResumeHandles, [isNull, isNull]);
    expect(
      typed.calls
          .where((call) => call.startsWith('queryHostCommand:'))
          .every((call) => call.endsWith(pendingStop.handle.logicalId)),
      isTrue,
    );
  });

  test('confirmed recovery cannot capture a new session after command recovery',
      () async {
    final confirmed = TunnelSessionCursorView(
      opaqueId: 'session-confirmed',
      generation: 3,
      revision: 2,
      updatedAt: 2400,
    );
    final fresh = TunnelSessionCursorView(
      opaqueId: 'session-fresh',
      generation: 4,
      revision: 1,
      updatedAt: 2500,
    );
    final started = Completer<void>();
    final gate = Completer<void>();
    final typed = _RecordingControlV1Client()
      .._tunnelSession = confirmed
      .._tunnelPhase = 'failed'
      ..hostSnapshotStarted = started
      ..hostSnapshotGate = gate;
    final bridge = testNetPilotBridge(controlV1Client: typed);
    final rejected = expectLater(
      bridge.stopTunnel(expectedSessionCursor: confirmed),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    await started.future;
    typed._tunnelSession = fresh;
    gate.complete();
    await rejected;

    expect(typed.hostMutationCount, 0);
    expect(typed.stopResumeHandles, isEmpty);
    expect(typed._tunnelSession, fresh);
  });

  test('in-flight confirmed Stop coalesces only its original exact target',
      () async {
    final confirmed = TunnelSessionCursorView(
      opaqueId: 'session-confirmed',
      generation: 3,
      revision: 2,
      updatedAt: 2400,
    );
    final started = Completer<void>();
    final gate = Completer<void>();
    final typed = _RecordingControlV1Client()
      .._tunnelSession = confirmed
      .._tunnelPhase = 'failed'
      ..hostSnapshotStarted = started
      ..hostSnapshotGate = gate;
    final bridge = testNetPilotBridge(controlV1Client: typed);
    final first = bridge.stopTunnel(expectedSessionCursor: confirmed);
    final duplicate = bridge.stopTunnel(expectedSessionCursor: confirmed);
    expect(identical(first, duplicate), isTrue);
    await started.future;
    await expectLater(
      bridge.stopTunnel(
          expectedSessionCursor: TunnelSessionCursorView(
        opaqueId: 'session-other',
        generation: 4,
        revision: 1,
        updatedAt: 2500,
      )),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    gate.complete();
    await first;
    await duplicate;

    expect(typed.hostMutationCount, 1);
    expect(typed.lastStoppedExpected, confirmed);
    expect(typed.stopResumeHandles, [isNull]);
  });

  test(
      'two coalesced Starts are both superseded by one synchronously owned Stop',
      () async {
    final listStarted = Completer<void>();
    final releaseList = Completer<void>();
    addTearDown(() {
      if (!releaseList.isCompleted) {
        releaseList.complete();
      }
    });
    final typed = _RecordingControlV1Client()
      ..hostSnapshotStarted = listStarted
      ..hostSnapshotGate = releaseList;
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final first = bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    final second = bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    expect(identical(first, second), isTrue);
    await listStarted.future;
    final stop = bridge.stopTunnel();
    final firstFailure = expectLater(
      first,
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_CANCELLED,
        ),
      ),
    );
    final stopFailure = expectLater(
      stop,
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    releaseList.complete();
    await Future.wait([firstFailure, stopFailure]);

    expect(typed.hostMutationCount, 0);
    expect(typed.startResumeHandles, isEmpty);
  });

  test('same Start after newer Stop becomes a distinct post-Stop intent',
      () async {
    final witnessDelayStarted = Completer<void>();
    final releaseWitnessDelay = Completer<void>();
    addTearDown(() {
      if (!releaseWitnessDelay.isCompleted) {
        releaseWitnessDelay.complete();
      }
    });
    final typed = _RecordingControlV1Client()
      ..deferStartWitness = true
      ..deferStartWitnessWithCancellableCursor = true;
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: HostControlCoordinator(
        client: typed,
        maxPollAttempts: 2,
        delay: (_) {
          if (!witnessDelayStarted.isCompleted) {
            witnessDelayStarted.complete();
          }
          return releaseWitnessDelay.future;
        },
      ),
    );

    final oldStart = bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    await witnessDelayStarted.future;
    final stop = bridge.stopTunnel();
    final newStart = bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );

    expect(identical(oldStart, newStart), isFalse);
    typed
      ..deferStartWitness = false
      ..deferStartWitnessWithCancellableCursor = false;
    final stopped = await stop;
    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);

    releaseWitnessDelay.complete();
    await expectLater(
      oldStart,
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_CANCELLED,
        ),
      ),
    );
    final restarted = await newStart;

    expect(restarted.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 3);
    expect(typed.startResumeHandles, [isNull, isNull]);
  });

  test('second Stop supersedes an intervening Start without a duplicate Stop',
      () async {
    final stopDelayStarted = Completer<void>();
    final releaseStopDelay = Completer<void>();
    addTearDown(() {
      if (!releaseStopDelay.isCompleted) {
        releaseStopDelay.complete();
      }
    });
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: HostControlCoordinator(
        client: typed,
        maxPollAttempts: 2,
        delay: (_) {
          if (!stopDelayStarted.isCompleted) {
            stopDelayStarted.complete();
          }
          return releaseStopDelay.future;
        },
      ),
    );
    await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    typed
      ..stopResponseProjectionPending = true
      ..pendingHostCommandQueriesBeforeTerminal = 2;

    final firstStopped = await bridge.stopTunnel();
    expect(firstStopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    final interveningStart = bridge.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );
    await stopDelayStarted.future;
    final secondStop = bridge.stopTunnel();

    expect(typed.hostMutationCount, 2);
    final startFailure = expectLater(
      interveningStart,
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_CANCELLED,
        ),
      ),
    );

    releaseStopDelay.complete();
    final stopped = await secondStop;
    await startFailure;

    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(typed.hostMutationCount, 2);
    expect(typed.startResumeHandles, [isNull]);
    expect(typed.stopResumeHandles, [isNull]);
  });

  test('stopTunnel projection uncertainty ignores a later reason and queries',
      () async {
    final typed = _RecordingControlV1Client();
    final hostControl = HostControlCoordinator(
      client: typed,
      maxPollAttempts: 1,
    );
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: hostControl,
    );
    final started = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    final startedCursor = started.lifecycle.sessionCursor!;
    typed
      ..stopResponseProjectionPending = true
      ..hostCommandsRemainPending = true;

    final admitted = await bridge.stopTunnel(reason: TunnelStopReasonView.user);
    expect(admitted.lifecycle.state, TunnelLifecycleStateView.stopped);
    final pendingHandle = typed._pendingHostCommand!.handle;
    expect(typed.hostMutationCount, 2);
    expect(typed.stopResumeHandles, [isNull]);

    final queryCountBeforeRecovery = typed.hostQueryCount;
    HostControlCommandTimeoutException? timeout;
    try {
      await bridge.stopTunnel(reason: TunnelStopReasonView.recovery);
    } on HostControlCommandTimeoutException catch (error) {
      timeout = error;
    }
    expect(timeout, isNotNull);
    expect(timeout!.handle, pendingHandle);
    expect(typed.hostMutationCount, 2);
    expect(typed.hostQueryCount, greaterThan(queryCountBeforeRecovery));

    typed.hostCommandsRemainPending = false;
    final recovered =
        await bridge.stopTunnel(reason: TunnelStopReasonView.user);

    expect(recovered.lifecycle.state, TunnelLifecycleStateView.stopped);
    final stoppedCursor = recovered.lifecycle.sessionCursor!;
    expect(stoppedCursor.opaqueId, isNot(startedCursor.opaqueId));
    expect(stoppedCursor.generation, startedCursor.generation + 1);
    expect(stoppedCursor.revision, 1);
    expect(typed.hostMutationCount, 2);
    expect(typed.stopResumeHandles, [isNull]);
    expect(
      typed.calls
          .where((call) => call.startsWith('queryHostCommand:'))
          .every((call) => call.endsWith(pendingHandle.logicalId)),
      isTrue,
    );

    final restarted = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    expect(
      restarted.lifecycle.sessionCursor!.generation,
      stoppedCursor.generation + 1,
    );
  });

  test('fresh UNKNOWN Stop fails closed on every fresh Host snapshot',
      () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);
    await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    typed
      ..freshStopReturnsUnknown = true
      ..hostCommandsRemainPending = true;

    HostControlCommandTimeoutException? uncertain;
    try {
      await bridge.stopTunnel();
      fail('UNKNOWN StopTunnel unexpectedly completed');
    } on HostControlCommandTimeoutException catch (error) {
      uncertain = error;
    }

    expect(uncertain, isNotNull);
    expect(uncertain.retryable, isTrue);
    expect(
      uncertain.receipt?.state,
      common.MutationState.MUTATION_STATE_UNKNOWN,
    );
    expect(uncertain.receipt?.handle.logicalId, uncertain.handle.logicalId);
    expect(typed.hostMutationCount, 2);
    expect(typed.stopResumeHandles, [isNull]);

    typed.hostCommandsRemainPending = false;
    await Future<void>.delayed(Duration.zero);
    await expectLater(
      bridge.stopTunnel(),
      throwsA(
        isA<NetPilotControlV1Exception>()
            .having(
              (error) => error.code,
              'code',
              common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            )
            .having((error) => error.retryable, 'retryable', isTrue),
      ),
    );

    expect(typed.hostMutationCount, 2);
    expect(typed.stopResumeHandles, [isNull]);
    expect(
      typed.queriedHostCommandHandles,
      isEmpty,
      reason: 'a fresh OP219 UNKNOWN snapshot blocks replay before exact query',
    );
  });

  test('fresh rejected Stop retains terminal receipt until authority recovers',
      () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);
    await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    typed
      ..stopResponseProjectionPending = true
      ..hostCommandQueryFactory = (pending, queryCount) {
        typed.hostAuthorityReadsFailRetryably = true;
        return HostCommandReceiptView(
          handle: pending.handle,
          state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
          phase: HostCommandPhaseView.settled,
          replayed: false,
          targetTunnel: pending.targetTunnel,
          updatedAt: pending.updatedAt + 1,
          terminalAt: pending.updatedAt + 1,
          terminalError: HostCommandTerminalErrorView(
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message: 'fresh Stop was rejected',
            fieldViolations: {},
          ),
          hostStateVersion: _hostVersion(typed._hostGeneration + 1),
        );
      };

    HostControlCommandTimeoutException? firstFailure;
    try {
      await bridge.stopTunnel();
      fail('fresh rejected Stop unexpectedly acquired covering authority');
    } on HostControlCommandTimeoutException catch (error) {
      firstFailure = error;
    }

    expect(firstFailure, isNotNull);
    final failure = firstFailure;
    expect(failure.receipt?.isTerminal, isTrue);
    expect(
      failure.receipt?.state,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    );
    expect(typed.hostMutationCount, 2);
    expect(typed.stopResumeHandles, [isNull]);

    typed.hostAuthorityReadsFailRetryably = false;
    await expectLater(
      bridge.stopTunnel(),
      throwsA(
        isA<NetPilotControlV1Exception>()
            .having((error) => error.message, 'message',
                contains('fresh Stop was rejected'))
            .having((error) => error.retryable, 'retryable', isFalse),
      ),
    );

    expect(typed.hostMutationCount, 2);
    expect(typed.stopResumeHandles, [isNull]);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${failure.handle.logicalId}'],
      reason: 'terminal receipt resumes directly at authority reconciliation',
    );
  });

  test('startTunnel reconciles an uncertain Stop before starting again',
      () async {
    final typed = _RecordingControlV1Client();
    final hostControl = HostControlCoordinator(
      client: typed,
      maxPollAttempts: 1,
    );
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: hostControl,
    );
    final started = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    final startedCursor = started.lifecycle.sessionCursor!;
    typed
      ..stopResponseProjectionPending = true
      ..hostCommandsRemainPending = true;

    await bridge.stopTunnel(reason: TunnelStopReasonView.startTimeout);
    final pendingStop = typed._pendingHostCommand!.handle;
    expect(typed.hostMutationCount, 2);
    typed.hostCommandsRemainPending = false;

    final restarted = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );

    expect(typed.hostMutationCount, 3);
    expect(typed.stopResumeHandles, [isNull]);
    expect(typed.startResumeHandles, [isNull, isNull]);
    expect(
      typed.calls
          .where((call) => call.startsWith('queryHostCommand:'))
          .every((call) => call.endsWith(pendingStop.logicalId)),
      isTrue,
    );
    expect(
      restarted.lifecycle.sessionCursor!.generation,
      startedCursor.generation + 2,
    );
  });

  test('committed Stop tombstone permits an immediate fresh Start', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final started = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    final startedCursor = started.lifecycle.sessionCursor!;
    final stopped = await bridge.stopTunnel();
    final stoppedCursor = stopped.lifecycle.sessionCursor!;
    final restarted = await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );

    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(stoppedCursor.opaqueId, isNot(startedCursor.opaqueId));
    expect(stoppedCursor.generation, startedCursor.generation + 1);
    expect(stoppedCursor.revision, 1);
    expect(
      restarted.lifecycle.sessionCursor!.generation,
      stoppedCursor.generation + 1,
    );
    expect(typed.hostMutationCount, 3);
    expect(typed.startResumeHandles, [isNull, isNull]);
  });

  test('rebuilt bridge stops a recovered waiting-external Start by Host cursor',
      () async {
    final typed = _RecordingControlV1Client();
    final waitingCursor = TunnelSessionCursorView(
      opaqueId: 'a' * 64,
      generation: 1,
      revision: 2,
      updatedAt: 2000,
    );
    typed
      .._tunnelSession = waitingCursor
      .._tunnelPhase = 'awaiting'
      .._tunnelProfileId = 'profile-1';
    final pendingStart = _recoverableHostCommand(
      nonce: 0x81,
      operation: common.Operation.OPERATION_START_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      phase: HostCommandPhaseView.waitingExternal,
    );
    typed
      .._pendingHostCommand = pendingStart
      ..recoverableHostCommands.add(pendingStart);

    final rebuilt = testNetPilotBridge(controlV1Client: typed);
    final stopped = await rebuilt.stopTunnel();

    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(typed.lastStoppedExpected, waitingCursor);
    expect(typed.stopResumeHandles, [isNull]);
    expect(
      typed.calls.where(
        (call) => call == 'queryHostCommand:${pendingStart.handle.logicalId}',
      ),
      isEmpty,
    );
  });

  test('rebuilt bridge coordinates the same pending Stop before a fresh Start',
      () async {
    final typed = _RecordingControlV1Client();
    final original = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: HostControlCoordinator(
        client: typed,
        maxPollAttempts: 1,
      ),
    );
    await original.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );
    typed
      ..stopResponseProjectionPending = true
      ..hostCommandsRemainPending = true;

    await original.stopTunnel(reason: TunnelStopReasonView.user);
    final pendingStop = typed._pendingHostCommand!;
    typed
      ..recoverableHostCommands.add(pendingStop)
      ..hostCommandsRemainPending = false;

    final rebuilt = testNetPilotBridge(controlV1Client: typed);
    final restarted = await rebuilt.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );

    expect(restarted.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 3);
    expect(typed.stopResumeHandles, [isNull]);
    expect(
      typed.calls.where(
        (call) => call == 'queryHostCommand:${pendingStop.handle.logicalId}',
      ),
      isNotEmpty,
    );
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')).every(
            (call) => call.endsWith(pendingStop.handle.logicalId),
          ),
      isTrue,
    );
  });

  test('recovered Stop takes precedence over one recovered Start', () async {
    final typed = _RecordingControlV1Client();
    final target = TunnelSessionCursorView(
      opaqueId: 'b' * 64,
      generation: 1,
      revision: 3,
      updatedAt: 2000,
    );
    typed
      .._tunnelSession = TunnelSessionCursorView(
        opaqueId: 'c' * 64,
        generation: 2,
        revision: 1,
        updatedAt: 2001,
      )
      .._tunnelPhase = 'stopped';
    final start = _recoverableHostCommand(
      nonce: 0x82,
      operation: common.Operation.OPERATION_START_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      createdAt: 1000,
    );
    final stop = _recoverableHostCommand(
      nonce: 0x83,
      operation: common.Operation.OPERATION_STOP_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      createdAt: 1000,
      targetTunnel: target,
    );
    typed
      .._pendingHostCommand = stop
      ..recoverableHostCommands.addAll([start, stop]);

    final rebuilt = testNetPilotBridge(controlV1Client: typed);
    await rebuilt.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );

    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${stop.handle.logicalId}'],
    );
    expect(typed.startResumeHandles, [isNull]);
  });

  test('recovered non-terminal Start is exact-query only and never replayed',
      () async {
    final typed = _RecordingControlV1Client();
    final cursor = TunnelSessionCursorView(
      opaqueId: 'd' * 64,
      generation: 1,
      revision: 1,
      updatedAt: 2000,
    );
    typed
      .._tunnelSession = cursor
      .._tunnelPhase = 'awaiting'
      .._tunnelProfileId = 'profile-1';
    final pendingStart = _recoverableHostCommand(
      nonce: 0x84,
      operation: common.Operation.OPERATION_START_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      phase: HostCommandPhaseView.waitingExternal,
    );
    typed
      .._pendingHostCommand = pendingStart
      ..hostCommandsRemainPending = true
      ..recoverableHostCommands.add(pendingStart);

    final rebuilt = testNetPilotBridge(controlV1Client: typed);
    await expectLater(
      rebuilt.startTunnel(
        profileId: 'profile-1',
        smartRouting: false,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>()
            .having(
              (error) => error.code,
              'code',
              common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            )
            .having(
              (error) => error.message,
              'message',
              contains('stop its authoritative Host session'),
            ),
      ),
    );

    expect(typed.hostMutationCount, 0);
    expect(typed.startResumeHandles, isEmpty);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${pendingStart.handle.logicalId}'],
    );
  });

  test('multiple same-type lifecycle Host recovery still fails closed',
      () async {
    final typed = _RecordingControlV1Client()
      ..recoverableHostCommands.addAll([
        _recoverableHostCommand(
          nonce: 0x91,
          operation: common.Operation.OPERATION_START_TUNNEL,
          hostStateVersion: _hostVersion(10),
        ),
        _recoverableHostCommand(
          nonce: 0x92,
          operation: common.Operation.OPERATION_START_TUNNEL,
          hostStateVersion: _hostVersion(10),
        ),
      ]);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await expectLater(
      rebuilt.startTunnel(
        profileId: 'profile-1',
        smartRouting: false,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        ),
      ),
    );
    expect(typed.hostMutationCount, 0);
    expect(typed.startResumeHandles, isEmpty);
  });

  test('payload-dependent Host recovery observes exact handles without replay',
      () async {
    for (final operation in [
      common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
    ]) {
      final command = _recoverableHostCommand(
        nonce: 0x93 + operation.value,
        operation: operation,
        hostStateVersion: _hostVersion(10),
      );
      final typed = _RecordingControlV1Client()
        ..recoverableHostCommands.add(command);
      final rebuilt = testNetPilotBridge(controlV1Client: typed);

      await rebuilt.recoverHostCommands();

      expect(typed.hostMutationCount, 0, reason: operation.name);
      expect(
        typed.queriedHostCommandHandles,
        [command.handle],
        reason: operation.name,
      );
      expect(
        typed.calls.where((call) => call == 'getHostSnapshot'),
        hasLength(2),
        reason: operation.name,
      );
      expect(
        typed.calls,
        isNot(contains('listHostCommands:')),
        reason: operation.name,
      );
    }
  });

  test(
      'UNKNOWN payload-dependent Host recovery reaches terminal by exact query',
      () async {
    final command = _recoverableHostCommand(
      nonce: 0xa0,
      operation: common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      hostStateVersion: _hostVersion(10),
      state: common.MutationState.MUTATION_STATE_UNKNOWN,
    );
    final typed = _RecordingControlV1Client()
      ..recoverableHostCommands.add(command);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await rebuilt.recoverHostCommands();

    expect(typed.hostMutationCount, 0);
    expect(typed.queriedHostCommandHandles, [command.handle]);
    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(2),
    );
  });

  test('committed cold RecoverTunnelSession is idempotent without replay',
      () async {
    final command = _recoverableHostCommand(
      nonce: 0xa4,
      operation: common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
      hostStateVersion: _hostVersion(10),
    );
    final typed = _RecordingControlV1Client()
      ..recoverableHostCommands.add(command);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await rebuilt.recoverTunnelSession(
      expectedCorruptSnapshot: CorruptTunnelSnapshotView(
        sha256: 'a' * 64,
        sizeBytes: 1,
      ),
    );

    expect(typed.hostMutationCount, 0);
    expect(typed.queriedHostCommandHandles, [command.handle]);
    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(2),
    );
  });

  test('RecoverTunnelSession rejects a successor corrupt snapshot', () async {
    final current = CorruptTunnelSnapshotView(
      sha256: 'a' * 64,
      sizeBytes: 81,
    );
    final stale = CorruptTunnelSnapshotView(
      sha256: 'b' * 64,
      sizeBytes: 81,
    );
    final typed = _RecordingControlV1Client()..corruptTunnelSnapshot = current;
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await expectLater(
      rebuilt.recoverTunnelSession(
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

    expect(typed.hostMutationCount, 0);
  });

  test('multiple payload-dependent commands settle oldest-first without replay',
      () async {
    final older = _recoverableHostCommand(
      nonce: 0xa5,
      operation: common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      hostStateVersion: _hostVersion(10),
      createdAt: 1000,
    );
    final newer = _recoverableHostCommand(
      nonce: 0xa6,
      operation: common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      hostStateVersion: _hostVersion(10),
      createdAt: 1001,
    );
    final typed = _RecordingControlV1Client()
      ..recoverableHostCommands.addAll([newer, older]);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await rebuilt.recoverHostCommands();

    expect(typed.hostMutationCount, 0);
    expect(
      typed.queriedHostCommandHandles
          .map((handle) => handle.logicalId)
          .toList(),
      [older.handle.logicalId, newer.handle.logicalId],
    );
    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(3),
    );
  });

  test('failed payload observation resets before a later exact retry',
      () async {
    final command = _recoverableHostCommand(
      nonce: 0xa7,
      operation: common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      hostStateVersion: _hostVersion(10),
    );
    final typed = _RecordingControlV1Client()
      ..recoverableHostCommands.add(command)
      ..hostCommandsRemainPending = true;
    final rebuilt = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: HostControlCoordinator(
        client: typed,
        maxPollAttempts: 1,
      ),
    );

    await expectLater(
      rebuilt.recoverHostCommands(),
      throwsA(
        isA<HostControlCommandTimeoutException>().having(
          (error) => error.handle.logicalId,
          'logicalId',
          command.handle.logicalId,
        ),
      ),
    );

    typed.hostCommandsRemainPending = false;
    await rebuilt.recoverHostCommands();

    expect(typed.hostMutationCount, 0);
    expect(
      typed.queriedHostCommandHandles
          .map((handle) => handle.logicalId)
          .toList(),
      [
        command.handle.logicalId,
        command.handle.logicalId,
        command.handle.logicalId,
      ],
    );
    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(3),
    );
  });

  test('Host recovery coalesces concurrent OP219 payload observation',
      () async {
    final typed = _RecordingControlV1Client();
    final unsupported = _recoverableHostCommand(
      nonce: 0xa1,
      operation: common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      hostStateVersion: _hostVersion(typed._hostGeneration),
    );
    typed.recoverableHostCommands.add(unsupported);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await Future.wait([
      rebuilt.recoverHostCommands(),
      rebuilt.recoverHostCommands(),
    ]);
    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(2),
    );
    expect(typed.queriedHostCommandHandles, [unsupported.handle]);
    expect(typed.hostMutationCount, 0);

    await rebuilt.recoverHostCommands();
    await rebuilt.recoverHostCommands();
    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(4),
    );
    expect(typed.calls, isNot(contains('listHostCommands:')));
  });

  for (final proof in ['confirmed', 'no native owner', 'overlapping times']) {
    test('a tile successor reconciles the previous app Stop with $proof',
        () async {
      final typed = _RecordingControlV1Client();
      final bridge = testNetPilotBridge(controlV1Client: typed);
      await bridge.startTunnel(profileId: 'profile-1', smartRouting: false);
      await bridge.stopTunnel();
      final prior = typed._pendingHostCommand!;
      final terminal = await typed.queryHostCommand(prior.handle);
      final old = prior.targetTunnel!;
      final successor = TunnelSessionCursorView(
        opaqueId: 'tile-session',
        generation: old.generation + 2,
        revision: 1,
        updatedAt: terminal.terminalAt + (proof == 'overlapping times' ? 0 : 1),
      );
      typed
        .._hostGeneration += 1
        .._tunnelSession = successor
        .._tunnelProfileId = 'profile-1'
        .._tunnelPhase = 'active'
        ..reportedNativeOwner = proof != 'no native owner';
      final mutations = typed.hostMutationCount;
      expect((await bridge.tunnelStatus()).lifecycle.sessionCursor, successor);
      expect(typed.hostMutationCount, mutations,
          reason: 'reattachment only reads');
      if (proof == 'confirmed') {
        await bridge.stopTunnel();
        expect(typed.lastStoppedExpected, successor);
        expect(typed.hostMutationCount, mutations + 1);
      } else {
        await expectLater(bridge.stopTunnel(),
            throwsA(isA<HostControlCommandTimeoutException>()));
        expect(typed.hostMutationCount, mutations);
      }
    });
  }

  test('a later fresh OP219 snapshot reveals a pending Stop', () async {
    final typed = _RecordingControlV1Client();
    final rebuilt = testNetPilotBridge(controlV1Client: typed);
    await rebuilt.recoverHostCommands();

    final pendingStop = _recoverableHostCommand(
      nonce: 0xa2,
      operation: common.Operation.OPERATION_STOP_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      targetTunnel: TunnelSessionCursorView(
        opaqueId: '9' * 64,
        generation: 1,
        revision: 1,
        updatedAt: 2000,
      ),
    );
    typed
      .._pendingHostCommand = pendingStop
      ..recoverableHostCommands.add(pendingStop);

    await rebuilt.recoverHostCommands();
    await expectLater(
      rebuilt.recoverTunnelSession(
        expectedCorruptSnapshot: CorruptTunnelSnapshotView(
          sha256: 'a' * 64,
          sizeBytes: 1,
        ),
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        ),
      ),
    );
    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(3),
    );
    expect(typed.calls, isNot(contains('listHostCommands:')));
  });

  test('UNKNOWN Host recovery fails closed and forces a complete rescan',
      () async {
    final typed = _RecordingControlV1Client();
    typed.recoverableHostCommands.add(
      _recoverableHostCommand(
        nonce: 0xa3,
        operation: common.Operation.OPERATION_START_TUNNEL,
        hostStateVersion: _hostVersion(typed._hostGeneration),
        state: common.MutationState.MUTATION_STATE_UNKNOWN,
      ),
    );
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    for (var attempt = 0; attempt < 2; attempt += 1) {
      await expectLater(
        rebuilt.loadUiPreferences(),
        throwsA(
          isA<NetPilotControlV1Exception>()
              .having(
                (error) => error.code,
                'code',
                common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
              )
              .having((error) => error.retryable, 'retryable', isTrue),
        ),
      );
    }

    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(2),
    );
    expect(typed.calls, isNot(contains('listHostCommands:')));
  });

  test('preference authority cannot start before Host recovery barrier',
      () async {
    final listStarted = Completer<void>();
    final releaseList = Completer<void>();
    addTearDown(() {
      if (!releaseList.isCompleted) {
        releaseList.complete();
      }
    });
    final typed = _RecordingControlV1Client()
      ..hostSnapshotStarted = listStarted
      ..hostSnapshotGate = releaseList;
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    final read = rebuilt.loadUiPreferences();
    await listStarted.future;

    expect(typed.calls, ['getHostSnapshot']);

    releaseList.complete();
    final preferences = await read;

    expect(preferences.language, 'en');
    expect(typed.calls, ['getHostSnapshot', 'getHostSnapshot']);
  });

  test('terminal rejected recovered Start permits one fresh stopped Start',
      () async {
    final typed = _RecordingControlV1Client();
    final pendingStart = _recoverableHostCommand(
      nonce: 0xa4,
      operation: common.Operation.OPERATION_START_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
    );
    typed
      .._pendingHostCommand = pendingStart
      ..hostCommandQueryFactory =
          (pending, queryCount) => HostCommandReceiptView(
                handle: pending.handle,
                state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
                phase: HostCommandPhaseView.settled,
                replayed: false,
                targetTunnel: pending.targetTunnel,
                updatedAt: pending.updatedAt + 1,
                terminalAt: pending.updatedAt + 1,
                terminalError: HostCommandTerminalErrorView(
                  code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                  origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                  message: 'original Start was rejected',
                  fieldViolations: {},
                ),
                hostStateVersion: _hostVersion(typed._hostGeneration + 1),
              );
    typed.recoverableHostCommands.add(pendingStart);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    final started = await rebuilt.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );

    expect(started.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${pendingStart.handle.logicalId}'],
    );
  });

  test('terminal denied recovered Start permits its stopped successor fence',
      () async {
    final typed = _RecordingControlV1Client();
    final deniedSession = TunnelSessionCursorView(
      opaqueId: '1' * 64,
      generation: 1,
      revision: 1,
      updatedAt: 2000,
    );
    final stoppedSuccessor = TunnelSessionCursorView(
      opaqueId: '2' * 64,
      generation: 2,
      revision: 1,
      updatedAt: 2001,
    );
    final pendingStart = _recoverableHostCommand(
      nonce: 0xad,
      operation: common.Operation.OPERATION_START_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      phase: HostCommandPhaseView.waitingExternal,
      targetTunnel: deniedSession,
    );
    typed
      .._tunnelSession = deniedSession
      .._tunnelProfileId = 'profile-1'
      .._tunnelPhase = 'awaiting'
      .._pendingHostCommand = pendingStart
      ..recoverableHostCommands.add(pendingStart);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await rebuilt.recoverHostCommands();

    typed
      ..recoverableHostCommands.clear()
      .._tunnelSession = stoppedSuccessor
      .._tunnelProfileId = ''
      .._tunnelPhase = 'stopped'
      ..hostCommandQueryFactory =
          (pending, queryCount) => HostCommandReceiptView(
                handle: pending.handle,
                state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
                phase: HostCommandPhaseView.settled,
                replayed: false,
                targetTunnel: pending.targetTunnel,
                updatedAt: pending.updatedAt + 1,
                terminalAt: pending.updatedAt + 1,
                terminalError: HostCommandTerminalErrorView(
                  code: common.ErrorCode.ERROR_CODE_PERMISSION_DENIED,
                  origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                  message: 'VPN permission denied',
                  fieldViolations: {},
                ),
                hostStateVersion: _hostVersion(typed._hostGeneration + 1),
              );

    final started = await rebuilt.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );

    expect(started.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);
    expect(
      typed.lastStartExpected,
      isA<SessionTunnelSessionExpectationView>().having(
        (expectation) => expectation.session,
        'session',
        stoppedSuccessor,
      ),
    );
    expect(started.lifecycle.sessionCursor?.generation, 3);
    expect(started.lifecycle.sessionCursor?.revision, 1);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${pendingStart.handle.logicalId}'],
    );
  });

  test('terminal recovered Start keeps every non-stopped owner fail closed',
      () async {
    final phases = ['awaiting', 'starting', 'active', 'stopping', 'failed'];
    for (var index = 0; index < phases.length; index += 1) {
      final phase = phases[index];
      final typed = _RecordingControlV1Client();
      final retainedSession = TunnelSessionCursorView(
        opaqueId: '${index + 3}' * 64,
        generation: 1,
        revision: 1,
        updatedAt: 2000,
      );
      final pendingStart = _recoverableHostCommand(
        nonce: 0xae + index,
        operation: common.Operation.OPERATION_START_TUNNEL,
        hostStateVersion: _hostVersion(typed._hostGeneration),
        phase: HostCommandPhaseView.waitingExternal,
        targetTunnel: retainedSession,
      );
      typed
        .._tunnelSession = retainedSession
        .._tunnelProfileId = 'profile-1'
        .._tunnelPhase = 'awaiting'
        .._pendingHostCommand = pendingStart
        ..recoverableHostCommands.add(pendingStart);
      final rebuilt = testNetPilotBridge(controlV1Client: typed);

      await rebuilt.recoverHostCommands();

      typed
        ..recoverableHostCommands.clear()
        .._tunnelPhase = phase
        ..hostCommandQueryFactory =
            (pending, queryCount) => HostCommandReceiptView(
                  handle: pending.handle,
                  state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
                  phase: HostCommandPhaseView.settled,
                  replayed: false,
                  targetTunnel: pending.targetTunnel,
                  updatedAt: pending.updatedAt + 1,
                  terminalAt: pending.updatedAt + 1,
                  terminalError: HostCommandTerminalErrorView(
                    code: common.ErrorCode.ERROR_CODE_PERMISSION_DENIED,
                    origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                    message: 'VPN permission denied',
                    fieldViolations: {},
                  ),
                  hostStateVersion: _hostVersion(typed._hostGeneration + 1),
                );

      await expectLater(
        rebuilt.startTunnel(
          profileId: 'profile-2',
          smartRouting: true,
        ),
        throwsA(
          isA<NetPilotControlV1Exception>()
              .having((error) => error.retryable, 'retryable', isTrue)
              .having(
                (error) => error.message,
                'message',
                contains('does not permit a new Start'),
              ),
        ),
        reason: phase,
      );
      expect(typed.hostMutationCount, 0, reason: phase);
      expect(typed.startResumeHandles, isEmpty, reason: phase);
    }
  });

  test('terminal recovered Start stays retained until Host authority covers it',
      () async {
    final typed = _RecordingControlV1Client()
      ..adoptHostCommandQueryVersion = false;
    final pendingStart = _recoverableHostCommand(
      nonce: 0xab,
      operation: common.Operation.OPERATION_START_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
    );
    typed
      .._pendingHostCommand = pendingStart
      ..hostCommandQueryFactory =
          (pending, queryCount) => HostCommandReceiptView(
                handle: pending.handle,
                state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
                phase: HostCommandPhaseView.settled,
                replayed: false,
                targetTunnel: pending.targetTunnel,
                updatedAt: pending.updatedAt + 1,
                terminalAt: pending.updatedAt + 1,
                terminalError: HostCommandTerminalErrorView(
                  code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                  origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                  message: 'original Start was rejected',
                  fieldViolations: {},
                ),
                hostStateVersion: _hostVersion(typed._hostGeneration + 1),
              );
    typed.recoverableHostCommands.add(pendingStart);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    for (var attempt = 0; attempt < 2; attempt += 1) {
      await expectLater(
        rebuilt.startTunnel(
          profileId: 'profile-2',
          smartRouting: true,
        ),
        throwsA(
          isA<HostControlCommandTimeoutException>()
              .having(
                (error) => error.handle.logicalId,
                'logicalId',
                pendingStart.handle.logicalId,
              )
              .having(
                (error) => error.receipt?.state,
                'receipt state',
                common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
              ),
        ),
      );
    }
    expect(typed.hostMutationCount, 0);
    expect(typed.startResumeHandles, isEmpty);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      [
        'queryHostCommand:${pendingStart.handle.logicalId}',
        'queryHostCommand:${pendingStart.handle.logicalId}',
      ],
    );

    typed._hostGeneration += 1;
    final started = await rebuilt.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );

    expect(started.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);
  });

  test('Stop supersedes a recovered Start while its exact query is pending',
      () async {
    final queryStarted = Completer<void>();
    final releaseQuery = Completer<void>();
    addTearDown(() {
      if (!releaseQuery.isCompleted) {
        releaseQuery.complete();
      }
    });
    final typed = _RecordingControlV1Client()
      ..hostCommandQueryStarted = queryStarted
      ..hostCommandQueryGate = releaseQuery;
    final pendingStart = _recoverableHostCommand(
      nonce: 0xaa,
      operation: common.Operation.OPERATION_START_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
    );
    typed
      .._pendingHostCommand = pendingStart
      ..hostCommandQueryFactory =
          (pending, queryCount) => HostCommandReceiptView(
                handle: pending.handle,
                state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
                phase: HostCommandPhaseView.settled,
                replayed: false,
                targetTunnel: pending.targetTunnel,
                updatedAt: pending.updatedAt + 1,
                terminalAt: pending.updatedAt + 1,
                terminalError: HostCommandTerminalErrorView(
                  code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                  origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                  message: 'original Start was rejected',
                  fieldViolations: {},
                ),
                hostStateVersion: _hostVersion(typed._hostGeneration + 1),
              );
    typed.recoverableHostCommands.add(pendingStart);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    final start = rebuilt.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );
    await queryStarted.future;
    final stopFailure = expectLater(
      rebuilt.stopTunnel(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    releaseQuery.complete();
    await expectLater(
      start,
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_CANCELLED,
        ),
      ),
    );
    await stopFailure;

    expect(typed.hostMutationCount, 0);
    expect(typed.startResumeHandles, isEmpty);
  });

  test('non-terminal recovered Start without a cursor stays retained',
      () async {
    final typed = _RecordingControlV1Client();
    final pendingStart = _recoverableHostCommand(
      nonce: 0xa5,
      operation: common.Operation.OPERATION_START_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
    );
    typed
      .._pendingHostCommand = pendingStart
      ..hostCommandsRemainPending = true
      ..recoverableHostCommands.add(pendingStart);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    for (var attempt = 0; attempt < 2; attempt += 1) {
      await expectLater(
        rebuilt.startTunnel(
          profileId: 'profile-2',
          smartRouting: true,
        ),
        throwsA(
          isA<NetPilotControlV1Exception>()
              .having((error) => error.retryable, 'retryable', isTrue)
              .having(
                (error) => error.message,
                'message',
                contains('without an authoritative session cursor'),
              ),
        ),
      );
    }

    expect(typed.hostMutationCount, 0);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      [
        'queryHostCommand:${pendingStart.handle.logicalId}',
        'queryHostCommand:${pendingStart.handle.logicalId}',
      ],
    );
  });

  test('recovered Stop regression continuously blocks every Start admission',
      () async {
    for (final regression in ['target', 'version']) {
      final typed = _RecordingControlV1Client();
      final target = TunnelSessionCursorView(
        opaqueId: 'e' * 64,
        generation: 4,
        revision: 2,
        updatedAt: 2400,
      );
      final pendingStop = _recoverableHostCommand(
        nonce: regression == 'target' ? 0xa6 : 0xa7,
        operation: common.Operation.OPERATION_STOP_TUNNEL,
        hostStateVersion: _hostVersion(typed._hostGeneration),
        targetTunnel: target,
      );
      typed
        .._pendingHostCommand = pendingStop
        ..hostCommandQueryFactory =
            (pending, queryCount) => HostCommandReceiptView(
                  handle: pending.handle,
                  state: common.MutationState.MUTATION_STATE_COMMITTED,
                  phase: HostCommandPhaseView.settled,
                  replayed: false,
                  targetTunnel: regression == 'target'
                      ? TunnelSessionCursorView(
                          opaqueId: 'f' * 64,
                          generation: target.generation + 1,
                          revision: 1,
                          updatedAt: target.updatedAt + 1,
                        )
                      : target,
                  updatedAt: pending.updatedAt + 1,
                  terminalAt: pending.updatedAt + 1,
                  terminalError: null,
                  hostStateVersion: regression == 'version'
                      ? _hostVersion(typed._hostGeneration - 1)
                      : _hostVersion(typed._hostGeneration + 1),
                );
      typed.recoverableHostCommands.add(pendingStop);
      final rebuilt = testNetPilotBridge(controlV1Client: typed);

      for (var attempt = 0; attempt < 2; attempt += 1) {
        await expectLater(
          rebuilt.startTunnel(
            profileId: 'profile-2',
            smartRouting: true,
          ),
          throwsA(isA<NetPilotControlV1Exception>()),
        );
      }

      expect(typed.hostMutationCount, 0);
      final exactQueries = typed.calls
          .where((call) => call.startsWith('queryHostCommand:'))
          .toList();
      expect(exactQueries.length, inInclusiveRange(1, 2));
      expect(
        exactQueries.every(
          (call) => call == 'queryHostCommand:${pendingStop.handle.logicalId}',
        ),
        isTrue,
        reason: 'the malformed terminal observation stays fail-closed without '
            'being mistaken for a fresh command',
      );
    }
  });

  test('rejected recovered Stop settles before a fresh Start admission',
      () async {
    final typed = _RecordingControlV1Client();
    final target = TunnelSessionCursorView(
      opaqueId: '1' * 64,
      generation: 4,
      revision: 2,
      updatedAt: 2400,
    );
    final pendingStop = _recoverableHostCommand(
      nonce: 0xa8,
      operation: common.Operation.OPERATION_STOP_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      targetTunnel: target,
    );
    typed
      .._pendingHostCommand = pendingStop
      ..hostCommandQueryFactory =
          (pending, queryCount) => HostCommandReceiptView(
                handle: pending.handle,
                state: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
                phase: HostCommandPhaseView.settled,
                replayed: false,
                targetTunnel: pending.targetTunnel,
                updatedAt: pending.updatedAt + 1,
                terminalAt: pending.updatedAt + 1,
                terminalError: HostCommandTerminalErrorView(
                  code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                  origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                  message: 'original Stop was rejected',
                  fieldViolations: {},
                ),
                hostStateVersion: _hostVersion(typed._hostGeneration + 1),
              );
    typed.recoverableHostCommands.add(pendingStop);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    final started = await rebuilt.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );

    expect(started.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${pendingStop.handle.logicalId}'],
    );
  });

  test('synthetic expired Stop clears exact recovery without a target',
      () async {
    final typed = _RecordingControlV1Client();
    final target = TunnelSessionCursorView(
      opaqueId: '4' * 64,
      generation: 4,
      revision: 2,
      updatedAt: 2400,
    );
    final pendingStop = _recoverableHostCommand(
      nonce: 0xac,
      operation: common.Operation.OPERATION_STOP_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      targetTunnel: target,
    );
    typed
      .._pendingHostCommand = pendingStop
      ..hostCommandQueryFactory =
          (pending, queryCount) => HostCommandReceiptView(
                handle: pending.handle,
                state: common.MutationState.MUTATION_STATE_EXPIRED,
                phase: HostCommandPhaseView.settled,
                replayed: false,
                targetTunnel: null,
                updatedAt: pending.handle.expiresUnixMs,
                terminalAt: pending.handle.expiresUnixMs,
                terminalError: null,
                hostStateVersion: _hostVersion(typed._hostGeneration + 1),
              );
    typed.recoverableHostCommands.add(pendingStop);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await expectLater(
      rebuilt.stopTunnel(),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          contains('expired'),
        ),
      ),
    );
    expect(typed.hostMutationCount, 0);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${pendingStop.handle.logicalId}'],
    );

    final started = await rebuilt.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );

    expect(started.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);
  });

  test(
      'terminal Stop receipt remains pending until fresh authority reconciliation',
      () async {
    final typed = _RecordingControlV1Client();
    final target = TunnelSessionCursorView(
      opaqueId: '2' * 64,
      generation: 4,
      revision: 2,
      updatedAt: 2400,
    );
    final successor = TunnelSessionCursorView(
      opaqueId: '3' * 64,
      generation: 5,
      revision: 1,
      updatedAt: 2401,
    );
    final pendingStop = _recoverableHostCommand(
      nonce: 0xa9,
      operation: common.Operation.OPERATION_STOP_TUNNEL,
      hostStateVersion: _hostVersion(typed._hostGeneration),
      targetTunnel: target,
    );
    typed
      .._tunnelSession = successor
      .._tunnelPhase = 'stopped'
      .._pendingHostCommand = pendingStop
      ..hostCommandQueryFactory = (pending, queryCount) {
        typed.hostAuthorityReadsFailRetryably = true;
        return HostCommandReceiptView(
          handle: pending.handle,
          state: common.MutationState.MUTATION_STATE_COMMITTED,
          phase: HostCommandPhaseView.settled,
          replayed: false,
          targetTunnel: pending.targetTunnel,
          updatedAt: pending.updatedAt + 1,
          terminalAt: pending.updatedAt + 1,
          terminalError: null,
          hostStateVersion: _hostVersion(typed._hostGeneration + 1),
        );
      }
      ..recoverableHostCommands.add(pendingStop);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await expectLater(
      rebuilt.startTunnel(
        profileId: 'profile-2',
        smartRouting: true,
      ),
      throwsA(
        isA<HostControlCommandTimeoutException>()
            .having((error) => error.receipt?.isTerminal, 'terminal', isTrue)
            .having(
              (error) => error.handle.logicalId,
              'logicalId',
              pendingStop.handle.logicalId,
            ),
      ),
    );
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${pendingStop.handle.logicalId}'],
    );

    typed.hostAuthorityReadsFailRetryably = false;
    final restarted = await rebuilt.startTunnel(
      profileId: 'profile-2',
      smartRouting: true,
    );

    expect(restarted.lifecycle.state, TunnelLifecycleStateView.running);
    expect(typed.hostMutationCount, 1);
    expect(typed.startResumeHandles, [isNull]);
    expect(
      typed.calls.where((call) => call.startsWith('queryHostCommand:')),
      ['queryHostCommand:${pendingStop.handle.logicalId}'],
      reason: 'the retained terminal receipt resumes at fresh authority',
    );
  });

  test(
      'payload command recovery still requires a terminal receipt and fresh authority',
      () async {
    final typed = _RecordingControlV1Client();
    final pending = _recoverableHostCommand(
      nonce: 0xa2,
      operation: common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      hostStateVersion: _hostVersion(typed._hostGeneration),
    );
    typed.recoverableHostCommands.add(pending);
    final rebuilt = testNetPilotBridge(controlV1Client: typed);

    await rebuilt.recoverHostCommands();
    final authority = await rebuilt.tunnelStatus();

    expect(authority.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(typed.hostMutationCount, 0);
    expect(typed.queriedHostCommandHandles, [pending.handle]);
    expect(
      typed.calls.where((call) => call == 'getTunnelStatus'),
      isEmpty,
    );
    expect(
      typed.calls.where((call) => call == 'getHostSnapshot'),
      hasLength(3),
    );
    expect(typed.calls, isNot(contains('listHostCommands:')));
  });

  test('applyImportedRules returns committed Host preferences and tunnel fact',
      () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);
    await bridge.startTunnel(
      profileId: 'profile-1',
      smartRouting: false,
    );

    final result = await bridge.applyImportedRules(true);

    expect(result.smartRouting, isTrue);
    expect(result.reloadAttempted, isTrue);
    expect(result.reloadApplied, isTrue);
    expect(
      result.tunnelStatus?.lifecycle.state,
      TunnelLifecycleStateView.running,
    );
    expect(typed.tunnelPreferencesResumeHandles, [isNull]);
  });

  test('applyImportedRules resumes only the exact uncertain Host command',
      () async {
    final typed = _RecordingControlV1Client()..hostCommandsRemainPending = true;
    final hostControl = HostControlCoordinator(
      client: typed,
      maxPollAttempts: 1,
    );
    final bridge = testNetPilotBridge(
      controlV1Client: typed,
      hostControlCoordinator: hostControl,
    );

    HostControlCommandTimeoutException? timeout;
    try {
      await bridge.applyImportedRules(true);
    } on HostControlCommandTimeoutException catch (error) {
      timeout = error;
    }

    expect(timeout, isNotNull);
    expect(typed.tunnelPreferencesResumeHandles, [isNull]);

    await expectLater(
      bridge.applyImportedRules(false),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.retryable,
          'retryable',
          isTrue,
        ),
      ),
    );
    expect(typed.tunnelPreferencesResumeHandles, [isNull]);

    typed.hostAuthorityReadsFailRetryably = true;
    await expectLater(
      bridge.applyImportedRules(true),
      throwsA(
        isA<HostControlCommandTimeoutException>().having(
          (error) => error.handle.logicalId,
          'logicalId',
          timeout!.handle.logicalId,
        ),
      ),
    );
    expect(typed.tunnelPreferencesResumeHandles, [isNull]);

    typed.hostAuthorityReadsFailRetryably = false;
    typed.hostCommandsRemainPending = false;
    final recovered = await bridge.applyImportedRules(true);

    expect(recovered.smartRouting, isTrue);
    expect(typed.tunnelPreferencesResumeHandles, hasLength(2));
    expect(
      typed.tunnelPreferencesResumeHandles.last?.logicalId,
      timeout.handle.logicalId,
    );
  });

  test(
      'open and resume reads show running authority while mutation recovery waits',
      () async {
    final host = _RecordingControlV1Client();
    await testNetPilotBridge(controlV1Client: host)
        .startTunnel(profileId: 'p', smartRouting: false);
    final pending = _recoverableHostCommand(
        nonce: 0xb1,
        operation: common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
        hostStateVersion: _hostVersion(host._hostGeneration));
    host
      ..recoverableHostCommands.add(pending)
      ..hostCommandQueryGate = Completer<void>()
      ..hostCommandQueryStarted = Completer<void>();
    final bridge = testNetPilotBridge(controlV1Client: host);
    final mutations = host.hostMutationCount;
    final write = bridge.updateUiLanguage('zh-CN');
    await host.hostCommandQueryStarted!.future;
    for (var i = 0; i < 2; i++) {
      final status = await bridge.tunnelStatus();
      expect(status.lifecycle.state, TunnelLifecycleStateView.running);
      expect(status.lifecycle.profileId, 'p');
      expect(host.hostMutationCount, mutations);
    }
    host.hostCommandQueryGate!.complete();
    expect((await write).language, 'zh-CN');
    expect(host.hostMutationCount, mutations + 1);
  });

  test('four reads use typed control v1', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final preferences = await bridge.loadUiPreferences();
    final permission = await bridge.notificationPermissionStatus();
    final tunnel = await bridge.tunnelStatus();
    final diagnostics = await bridge.hostDiagnostics();

    expect(preferences.language, 'en');
    expect(permission.granted, isTrue);
    expect(tunnel.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(diagnostics.app?.applicationId, 'netpilot.test');
    expect(typed.calls, [
      'getHostSnapshot',
      'getHostSnapshot',
      'getNotificationPermissionStatus',
      'getHostSnapshot',
      'getHostDiagnostics',
    ]);
  });

  test('profile workspace uses typed control v1', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    await bridge.importProfile('proxies: []', sourceName: 'import.yaml');
    final saved =
        await bridge.saveProfile('rules: []', sourceName: 'save.yaml');
    await bridge.listProfiles();
    final activated = await bridge.activateProfile('profile-1');
    final owner = _profileOwner();
    final renamed = await bridge.renameProfile(owner, 'renamed.yaml');
    final deleted = await bridge.deleteProfile(owner);

    expect(
      [saved, activated, renamed, deleted].map((commit) => commit.profileId),
      everyElement('profile-1'),
    );

    expect(typed.calls, [
      'importProfile:import.yaml:proxies: []',
      'listRecoverableMutations:',
      'saveProfile:save.yaml:rules: []',
      'listProfiles',
      'activateProfile:profile-1',
      'renameProfile:profile-1:renamed.yaml',
      'deleteProfile:profile-1',
    ]);
  });

  test('profile mutation resume handle is forwarded explicitly', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);
    final handle = _resumeHandle();

    final commit = await bridge.saveProfile(
      'rules: []',
      sourceName: 'resume.yaml',
      profileId: 'profile-1',
      resumeHandle: handle,
    );
    expect(commit.profileId, 'profile-1');
    expect(commit.handle.logicalId, handle.logicalId);

    expect(typed.lastSaveProfileId, 'profile-1');
    expect(typed.lastResumeHandle?.logicalId, handle.logicalId);
  });

  test('concurrent profile mutations share one lazy recovery barrier',
      () async {
    final recovery = Completer<NetPilotMutationRecoveryPage>();
    final typed = _RecordingControlV1Client(
      recoveryPageLoader: (_) => recovery.future,
    );
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final save = bridge.saveProfile('rules: []', sourceName: 'save.yaml');
    final rename = bridge.renameProfile(_profileOwner(), 'renamed.yaml');
    await Future<void>.delayed(Duration.zero);

    expect(typed.calls, ['listRecoverableMutations:']);
    recovery.complete(_emptyRecoveryPage());
    await Future.wait<Object>([save, rename]);

    expect(
      typed.calls.where((call) => call == 'listRecoverableMutations:'),
      hasLength(1),
    );
    expect(typed.calls, contains('saveProfile:save.yaml:rules: []'));
    expect(typed.calls, contains('renameProfile:profile-1:renamed.yaml'));
  });

  test('failed profile mutation recovery resets before a later safe retry',
      () async {
    final failure = StateError('journal unavailable');
    var recoveryAttempts = 0;
    final typed = _RecordingControlV1Client(
      recoveryPageLoader: (_) async {
        recoveryAttempts += 1;
        if (recoveryAttempts == 1) {
          throw failure;
        }
        return _emptyRecoveryPage();
      },
    );
    final bridge = testNetPilotBridge(controlV1Client: typed);

    await expectLater(
      bridge.recoverCoreMutations(),
      throwsA(same(failure)),
    );
    expect(
      (await bridge.saveProfile(
        'rules: []',
        sourceName: 'retried.yaml',
      ))
          .profileId,
      'profile-1',
    );
    expect(
      (await bridge.deleteProfile(_profileOwner())).profileId,
      'profile-1',
    );

    expect(recoveryAttempts, 2);
    expect(
      typed.calls,
      [
        'listRecoverableMutations:',
        'listRecoverableMutations:',
        'saveProfile:retried.yaml:rules: []',
        'deleteProfile:profile-1',
      ],
    );
  });

  test(
      'profile mutation recovery fails closed while a durable outcome is unknown',
      () async {
    final typed = _RecordingControlV1Client(
      recoveryState: common.MutationState.MUTATION_STATE_UNKNOWN,
    );
    final bridge = testNetPilotBridge(controlV1Client: typed);

    await expectLater(
      bridge.recoverCoreMutations(),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        ),
      ),
    );
    expect(typed.calls, [
      'listRecoverableMutations:',
      'queryMutation:m1:1000:2592001000:11111111111111111111111111111111',
    ]);
  });

  test('typed read failures fail closed', () async {
    final bridge = testNetPilotBridge(
      controlV1Client: _RecordingControlV1Client(failReads: true),
    );

    for (final read in <Future<Object?> Function()>[
      bridge.loadUiPreferences,
      bridge.notificationPermissionStatus,
      bridge.tunnelStatus,
    ]) {
      await expectLater(
        read(),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
    }
  });

  test('control v1 transport failure remains terminal', () async {
    final bridge = testNetPilotBridge(
      controlV1Client: testControlV1Client(
        exchange: (_, __) async => throw StateError('binary transport down'),
      ),
    );

    await expectLater(
      bridge.tunnelStatus(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('profile, Host preference, and Activity requests stay typed', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    final profiles = await bridge.listProfiles();
    final content = await bridge.getProfileContent(
      'profile-1',
      expectedContentSha256: _profileContentSha256,
    );
    await bridge.updateUiLanguage('zh-CN');
    await bridge.ensureNotificationPermission();
    await bridge.openAppSettings();
    await bridge.openBatteryOptimizationSettings();
    for (final destination in ControlV1PlatformSettingsDestination.values) {
      typed.launchedDestination = destination;
      expect(
          await bridge.openPlatformSettings(
              ControlV1PlatformSettingsDestination.batteryOptimization),
          destination);
    }
    final exported = await bridge.exportDiagnostics(
      'exact diagnostics bytes',
      fileName: 'netpilot-diagnostics.txt',
    );
    final picked = await bridge.pickProfileFile();

    expect(profiles.activeProfileId, 'profile-1');
    expect(profiles.activeSummary?.contentSha256, _profileContentSha256);
    expect(content.content, 'rules: []');
    expect(exported.exported, isTrue);
    expect(exported.uri, 'typed://netpilot-diagnostics.txt');
    expect(picked?.sourceName, 'typed-profile.yaml');
    expect(picked?.contentLease.opaqueToken, 'typed-profile-lease');
    expect(typed.calls, contains('ensureNotificationPermission'));
    expect(
      typed.calls,
      contains('openPlatformSettings:applicationDetails'),
    );
    expect(
      typed.calls,
      contains('openPlatformSettings:batteryOptimization'),
    );
    expect(
      typed.calls,
      contains(
        'exportDiagnostics:netpilot-diagnostics.txt:exact diagnostics bytes',
      ),
    );
    expect(typed.calls, contains('pickProfileFile'));
  });

  test('staged profile operations preserve lease and old-content fence',
      () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    await bridge.importStagedProfile(
      _profileContentLease,
      sourceName: 'picked.yaml',
    );
    await bridge.saveStagedProfile(
      _profileContentLease,
      sourceName: 'picked.yaml',
      profileId: 'profile-1',
      expectedProfileContentSha256: _profileContentSha256,
    );
    await bridge.releaseProfileContent(_profileContentLease);

    expect(
      typed.calls,
      contains('importStagedProfile:picked.yaml:typed-profile-lease'),
    );
    expect(
      typed.calls,
      contains(
        'saveStagedProfile:profile-1:$_profileContentSha256:'
        'typed-profile-lease',
      ),
    );
    expect(
      typed.calls,
      contains('releaseProfileContent:typed-profile-lease'),
    );
  });

  test('six runtime mutations use typed compact commands only', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);
    final policy = RuntimePolicyView(
      enabled: true,
      candidatePaths: [PathRefView(type: 'direct', name: '')],
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 524288,
    );
    final rule = RuleOverlayDraft(
      kind: 'DOMAIN',
      value: 'api.example.com',
      strategy: 'balanced',
      candidatePaths: [PathRefView(type: 'direct', name: '')],
    );

    await bridge.upsertRuntimePolicy('profile-1', policy);
    await bridge.upsertRuleOverlay('profile-1', rule);
    await bridge.deleteRuleOverlay('profile-1', 'rule-1');
    await bridge.clearDecisionCache(
      'profile-1',
      matchKind: 'DOMAIN',
      matchValue: 'api.example.com',
    );
    await bridge.restoreDecisionCache('profile-1', 'change-1');
    await bridge.clearRuntimeDiagnostics('profile-1');
    expect(typed.calls, [
      'listRecoverableMutations:',
      'upsertRuntimePolicy:profile-1',
      'upsertRuleOverlay:profile-1',
      'deleteRuleOverlay:profile-1:rule-1',
      'clearDecisionCache:profile-1:DOMAIN:api.example.com',
      'restoreDecisionCache:profile-1:change-1',
      'clearRuntimeDiagnostics:profile-1',
    ]);
  });

  test('typed Activity request failures stay terminal', () async {
    final bridge = testNetPilotBridge(
      controlV1Client: _RecordingControlV1Client(failReads: true),
    );
    final actions = <Future<void> Function()>[
      bridge.openAppSettings,
      bridge.openBatteryOptimizationSettings,
    ];

    for (final action in actions) {
      await expectLater(
        action(),
        throwsA(
          isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'message',
            contains('typed control.v1 failed'),
          ),
        ),
      );
    }
    await expectLater(
      bridge.ensureNotificationPermission(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    await expectLater(
      bridge.pickProfileFile(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('UI telemetry uses typed control.v1', () async {
    final typed = _RecordingControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: typed);

    await bridge.reportUiHeartbeat(
      clientTimeMs: 100,
      sessionId: 'session-1',
      tabIndex: 0,
      busy: false,
      busyPhase: '',
      runtimeRefreshInProgress: false,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: false,
      lifecycle: 'resumed',
      tunnelStatus: 'running',
      eventLoopLagMs: 0,
      maxEventLoopLagMs: 0,
      count: 1,
      skippedCount: 0,
      frameCount: 1,
      frameSlowCount: 0,
      frameFrozenCount: 0,
      frameMaxBuildMs: 1,
      frameMaxRasterMs: 1,
      frameMaxTotalMs: 2,
      frameLastSlowAt: 0,
      inputPointerDownCount: 0,
      inputPointerUpCount: 0,
      inputPointerCancelCount: 0,
      inputLastPointerDownAt: 0,
      inputLastPointerUpAt: 0,
      inputLastPointerCancelAt: 0,
      inputLastPointerAt: 0,
      inputLastPointerKind: '',
      reason: 'periodic',
    );
    await bridge.reportUiSessionEnd(
      clientTimeMs: 101,
      sessionId: 'session-1',
      sequence: 2,
      lifecycle: 'detached',
      tunnelStatus: 'stopped',
      reason: 'dispose',
    );
    expect(typed.calls, [
      'reportHeartbeat:session-1:1',
      'reportSessionEnd:session-1:2',
    ]);
  });
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

ProfileCatalogMutationOwnerView _profileOwner({
  int generation = 1,
  String sourceName = 'profile.yaml',
}) =>
    ProfileCatalogMutationOwnerView(
      catalogStateVersion: _version(generation),
      catalogActiveProfileId: 'profile-1',
      summary: ProfileSummaryView(
        id: 'profile-1',
        sourceName: sourceName,
        engine: 'mihomo',
        configHash: 'hash',
        importedAt: 1,
        updatedAt: 1,
        contentSizeBytes: 'rules: []'.length,
        contentSha256: _profileContentSha256,
        nodeCount: 0,
        proxyGroupCount: 0,
        ruleCount: 0,
        warningCount: 0,
        active: true,
      ),
    );

HostStateVersionView _hostVersion(int generation) => HostStateVersionView(
      lineage: 'h1:11111111111111111111111111111111',
      generation: generation,
    );

HostCommandReceiptView _recoverableHostCommand({
  required int nonce,
  required common.Operation operation,
  required HostStateVersionView hostStateVersion,
  int createdAt = 1000,
  common.MutationState state = common.MutationState.MUTATION_STATE_RUNNING,
  HostCommandPhaseView phase = HostCommandPhaseView.dispatched,
  TunnelSessionCursorView? targetTunnel,
  int? updatedAt,
  int terminalAt = 0,
  HostCommandTerminalErrorView? terminalError,
}) {
  return HostCommandReceiptView(
    handle: NetPilotMutationHandle(
      common.MutationRef(
        logicalId:
            'm1:$createdAt:2592001000:${nonce.toRadixString(16).padLeft(32, '0')}',
        operation: operation,
        payloadFingerprint:
            'sha256:${nonce.toRadixString(16).padLeft(64, '0')}',
        createdUnixMs: Int64(createdAt),
        expiresUnixMs: Int64(2592001000),
      ),
    ),
    state: state,
    phase: phase,
    replayed: false,
    targetTunnel: targetTunnel,
    updatedAt: updatedAt ??
        (targetTunnel != null && targetTunnel.updatedAt >= createdAt + 1
            ? targetTunnel.updatedAt + 1
            : createdAt + 1),
    terminalAt: terminalAt,
    terminalError: terminalError,
    hostStateVersion: hostStateVersion,
  );
}

class _RecordingControlV1Client extends NetPilotControlV1ClientPortStub {
  ControlV1PlatformSettingsDestination? launchedDestination;
  _RecordingControlV1Client({
    this.failReads = false,
    this.recoveryState,
    this.recoveryPageLoader,
  });

  final bool failReads;
  final common.MutationState? recoveryState;
  final Future<NetPilotMutationRecoveryPage> Function(String pageToken)?
      recoveryPageLoader;
  final List<String> calls = [];
  NetPilotMutationHandle? lastResumeHandle;
  String? lastSaveProfileId;
  UiPreferencesView _preferences = const UiPreferencesView(
    language: 'en',
    smartRouting: false,
    generation: 7,
  );
  int _hostGeneration = 10;
  int _hostNonce = 0;
  TunnelSessionCursorView? _tunnelSession;
  CorruptTunnelSnapshotView? corruptTunnelSnapshot;
  String _tunnelPhase = 'stopped';
  String _tunnelProfileId = '';
  HostCommandReceiptView? _pendingHostCommand;
  String? lastLanguageTag;
  String? lastStartedProfileId;
  bool? lastStartSmartRouting;
  String? lastStartRoutingPolicySha256;
  int hostMutationCount = 0;
  int hostQueryCount = 0;
  bool hostCommandsRemainPending = false;
  bool hostAuthorityReadsFailRetryably = false;
  bool deferStartWitness = false;
  bool deferStartWitnessWithCancellableCursor = false;
  bool freshStartReturnsUnknown = false;
  bool freshStopReturnsUnknown = false;
  bool? reportedNativeOwner;
  bool stopResponseProjectionPending = false;
  bool adoptHostCommandQueryVersion = true;
  int pendingHostCommandQueriesBeforeTerminal = 0;
  HostCommandReceiptView Function(
    HostCommandReceiptView pending,
    int queryCount,
  )? hostCommandQueryFactory;
  Completer<void>? hostSnapshotStarted;
  Completer<void>? hostSnapshotGate;
  Completer<void>? hostCommandQueryStarted;
  Completer<void>? hostCommandQueryGate;
  Completer<void>? startMutationStarted;
  final List<HostCommandReceiptView> recoverableHostCommands = [];
  TunnelSessionCursorView? lastStoppedExpected;
  TunnelSessionExpectationView? lastStartExpected;
  final List<NetPilotMutationHandle?> tunnelPreferencesResumeHandles = [];
  final List<NetPilotMutationHandle?> startResumeHandles = [];
  final List<NetPilotMutationHandle?> stopResumeHandles = [];
  final List<NetPilotMutationHandle> queriedHostCommandHandles = [];
  String? _deferredStartProfileId;
  TunnelSessionCursorView? _deferredStartSession;

  void publishDeferredStartWitness() {
    final profileId = _deferredStartProfileId;
    final session = _deferredStartSession;
    if (profileId == null || session == null) {
      throw StateError('no deferred StartTunnel witness is available');
    }
    _tunnelProfileId = profileId;
    _tunnelSession = session;
    _tunnelPhase = 'active';
    _deferredStartProfileId = null;
    _deferredStartSession = null;
  }

  @override
  Future<UiTelemetryReceiptView> reportHeartbeat({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required int tabIndex,
    required bool busy,
    required String busyPhase,
    required bool runtimeRefreshInProgress,
    required bool startupSelfTestInProgress,
    required bool exportDiagnosticsInProgress,
    required String lifecycle,
    required String tunnelStatus,
    required int eventLoopLagMs,
    required int maxEventLoopLagMs,
    required int skippedCount,
    required int frameCount,
    required int frameSlowCount,
    required int frameFrozenCount,
    required int frameMaxBuildMs,
    required int frameMaxRasterMs,
    required int frameMaxTotalMs,
    required int frameLastSlowAt,
    required int inputPointerDownCount,
    required int inputPointerUpCount,
    required int inputPointerCancelCount,
    required int inputLastPointerDownAt,
    required int inputLastPointerUpAt,
    required int inputLastPointerCancelAt,
    required int inputLastPointerAt,
    required String inputLastPointerKind,
    required String reason,
  }) async {
    calls.add('reportHeartbeat:$sessionId:$sequence');
    _failIfConfigured();
    return UiTelemetryReceiptView(
      sessionId: sessionId,
      acceptedSequence: sequence,
      disposition: UiTelemetryDispositionView.accepted,
      acceptedUnixMs: clientTimeMs,
    );
  }

  @override
  Future<UiTelemetryReceiptView> reportSessionEnd({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  }) async {
    calls.add('reportSessionEnd:$sessionId:$sequence');
    _failIfConfigured();
    return UiTelemetryReceiptView(
      sessionId: sessionId,
      acceptedSequence: sequence,
      disposition: UiTelemetryDispositionView.ended,
      durableSequence: sequence,
      endedSequence: sequence,
      acceptedUnixMs: clientTimeMs,
    );
  }

  @override
  Future<ProfileView> importProfile(
    String content, {
    required String sourceName,
  }) async {
    calls.add('importProfile:$sourceName:$content');
    _failIfConfigured();
    return _profile();
  }

  @override
  Future<ProfileView> importStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
  }) async {
    calls.add(
      'importStagedProfile:$sourceName:${contentLease.opaqueToken}',
    );
    _failIfConfigured();
    return _profile();
  }

  @override
  Future<ProfileMutationCommit> saveProfile(
    String content, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('saveProfile:$sourceName:$content');
    lastSaveProfileId = profileId;
    lastResumeHandle = resumeHandle;
    _failIfConfigured();
    return _profileCommit(
      'profile-1',
      common.Operation.OPERATION_SAVE_PROFILE,
      resumeHandle,
    );
  }

  @override
  Future<ProfileMutationCommit> saveStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add(
      'saveStagedProfile:$profileId:$expectedProfileContentSha256:'
      '${contentLease.opaqueToken}',
    );
    lastSaveProfileId = profileId;
    lastResumeHandle = resumeHandle;
    _failIfConfigured();
    return _profileCommit(
      profileId ?? 'profile-1',
      common.Operation.OPERATION_SAVE_PROFILE,
      resumeHandle,
    );
  }

  @override
  Future<ProfileContentLeaseView> putProfileContent(String content) async {
    calls.add('putProfileContent:$content');
    _failIfConfigured();
    return _profileContentLease;
  }

  @override
  Future<void> releaseProfileContent(
    ProfileContentLeaseView contentLease,
  ) async {
    calls.add('releaseProfileContent:${contentLease.opaqueToken}');
    _failIfConfigured();
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    calls.add('listProfiles');
    _failIfConfigured();
    return ProfileListView(
      stateVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 1,
      ),
      activeProfileId: 'profile-1',
      profiles: [_summary()],
    );
  }

  @override
  Future<ProfileContentView> getProfileContent(
    String profileId, {
    required String expectedContentSha256,
  }) async {
    calls.add('getProfileContent:$profileId:$expectedContentSha256');
    _failIfConfigured();
    return ProfileContentView(
      profileId: profileId,
      contentSha256: expectedContentSha256,
      contentSizeBytes: 'rules: []'.length,
      content: 'rules: []',
      stateVersion: _version(1),
    );
  }

  @override
  Future<ProfileMutationCommit> activateProfile(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('activateProfile:$profileId');
    _failIfConfigured();
    return _profileCommit(
      profileId,
      common.Operation.OPERATION_ACTIVATE_PROFILE,
      resumeHandle,
    );
  }

  @override
  Future<ProfileMutationCommit> renameProfile(
    ProfileCatalogMutationOwnerView owner,
    String sourceName, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final profileId = owner.summary.id;
    calls.add('renameProfile:$profileId:$sourceName');
    _failIfConfigured();
    return _profileCommit(
      profileId,
      common.Operation.OPERATION_RENAME_PROFILE,
      resumeHandle,
    );
  }

  @override
  Future<ProfileMutationCommit> deleteProfile(
    ProfileCatalogMutationOwnerView owner, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final profileId = owner.summary.id;
    calls.add('deleteProfile:$profileId');
    _failIfConfigured();
    return _profileCommit(
      profileId,
      common.Operation.OPERATION_DELETE_PROFILE,
      resumeHandle,
    );
  }

  @override
  Future<NetPilotMutationRecoveryPage> listRecoverableMutations({
    String pageToken = '',
  }) async {
    calls.add('listRecoverableMutations:$pageToken');
    final loader = recoveryPageLoader;
    if (loader != null) {
      return await loader(pageToken);
    }
    final state = recoveryState;
    return NetPilotMutationRecoveryPage(
      mutations: state == null ? const [] : [_mutationStatus(state)],
      nextPageToken: '',
      dedupeFloorUnixMs: 1,
      snapshotVersion: _version(7),
      snapshotUnixMs: 1000,
    );
  }

  @override
  Future<NetPilotMutationStatus> queryMutation(
    NetPilotMutationHandle handle,
  ) async {
    calls.add('queryMutation:${handle.logicalId}');
    return _mutationStatus(
      recoveryState ?? common.MutationState.MUTATION_STATE_COMMITTED,
    );
  }

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    calls.add('getHostSnapshot');
    final started = hostSnapshotStarted;
    if (started != null && !started.isCompleted) {
      started.complete();
    }
    final gate = hostSnapshotGate;
    if (gate != null) {
      await gate.future;
    }
    _failHostAuthorityReadIfConfigured();
    _failIfConfigured();

    for (var index = 0; index < recoverableHostCommands.length; index += 1) {
      final command = recoverableHostCommands[index];
      if (!command.isTerminal) {
        recoverableHostCommands[index] = _withHostVersion(
          command,
          _hostVersion(_hostGeneration),
        );
      }
    }
    final commandsByLogicalId = <String, HostCommandReceiptView>{
      for (final command in recoverableHostCommands)
        if (!command.isTerminal) command.handle.logicalId: command,
    };
    final pending = _pendingHostCommand;
    if (pending != null) {
      commandsByLogicalId.remove(pending.handle.logicalId);
      if (!pending.isTerminal) {
        commandsByLogicalId[pending.handle.logicalId] = pending;
      }
    }
    final commands = commandsByLogicalId.values
        .map(
          (command) => HostCommandReceiptView(
            handle: command.handle,
            state: command.state,
            phase: command.phase,
            replayed: command.replayed,
            targetTunnel: command.targetTunnel,
            updatedAt: command.updatedAt,
            terminalAt: command.terminalAt,
            terminalError: command.terminalError,
            hostStateVersion: _hostVersion(_hostGeneration),
          ),
        )
        .toList()
      ..sort((left, right) {
        final createdOrder =
            right.handle.createdUnixMs.compareTo(left.handle.createdUnixMs);
        if (createdOrder != 0) {
          return createdOrder;
        }
        return left.handle.logicalId.compareTo(right.handle.logicalId);
      });
    final tunnel = _hostSnapshot();
    return HostSnapshotView(
      durable: HostDurableSnapshotView(
        hostStateVersion: _hostVersion(_hostGeneration),
        preferences: _preferences,
        tunnelLifecycle: tunnel.lifecycle,
        nonterminalPublicCommands: commands,
        dedupeFloorUnixMs: 1,
        capturedUnixMs: 3000,
      ),
      runtime: tunnel.runtime,
    );
  }

  @override
  Future<UiPreferencesView> loadUiPreferences() async {
    calls.add('loadUiPreferences');
    _failHostAuthorityReadIfConfigured();
    _failIfConfigured();
    return _preferences;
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
    calls.add('updateUiPreferences:$languageTag');
    lastLanguageTag = languageTag;
    final command = _beginHostCommand(
      common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      resumeHandle: resumeHandle,
    );
    _preferences = UiPreferencesView(
      language: languageTag,
      smartRouting: _preferences.smartRouting,
      generation: _preferences.generation + 1,
      startupSelfTestDisabled:
          startupSelfTestDisabled ?? _preferences.startupSelfTestDisabled,
      quickSettingsHintAcknowledged: quickSettingsHintAcknowledged ??
          _preferences.quickSettingsHintAcknowledged,
      profileIntroductionSha256:
          profileIntroductionSha256 ?? _preferences.profileIntroductionSha256,
    );
    return UpdateUiPreferencesCommit(
      preferences: _preferences,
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
    calls.add('applyTunnelPreferences:$smartRouting');
    tunnelPreferencesResumeHandles.add(resumeHandle);
    final command = _beginHostCommand(
      common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      target: _tunnelSession,
      resumeHandle: resumeHandle,
    );
    _preferences = UiPreferencesView(
      language: _preferences.language,
      smartRouting: smartRouting,
      generation: _preferences.generation + 1,
      startupSelfTestDisabled: _preferences.startupSelfTestDisabled,
      profileIntroductionSha256: _preferences.profileIntroductionSha256,
    );
    return ApplyTunnelPreferencesCommit(
      preferences: _preferences,
      command: command,
      tunnel: _hostSnapshot(),
    );
  }

  @override
  Future<HostTunnelCommandCommit> startTunnel(
    String profileId, {
    bool? smartRouting,
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('startTunnel:$profileId:$smartRouting');
    startResumeHandles.add(resumeHandle);
    lastStartExpected = expectedTunnel;
    lastStartedProfileId = profileId;
    lastStartSmartRouting = smartRouting;
    lastStartRoutingPolicySha256 = expectedRoutingPolicySha256;
    final initialCommand = _beginHostCommand(
      common.Operation.OPERATION_START_TUNNEL,
      target: _tunnelSession,
      resumeHandle: resumeHandle,
    );
    final mutationStarted = startMutationStarted;
    if (mutationStarted != null && !mutationStarted.isCompleted) {
      mutationStarted.complete();
    }
    final previousSession = _tunnelSession;
    final nextGeneration = (previousSession?.generation ?? 0) + 1;
    final nextSession = TunnelSessionCursorView(
      opaqueId: 'session-$nextGeneration',
      generation: nextGeneration,
      revision: 1,
      updatedAt: (previousSession?.updatedAt ?? 1999) + 1,
    );
    final command = freshStartReturnsUnknown
        ? _unknownHostCommand(initialCommand, target: nextSession)
        : initialCommand;
    if (deferStartWitness) {
      _deferredStartProfileId = profileId;
      _deferredStartSession = nextSession;
      if (deferStartWitnessWithCancellableCursor) {
        _tunnelProfileId = '';
        _tunnelSession = nextSession;
        _tunnelPhase = 'awaiting';
      }
      return HostTunnelCommandCommit(
        command: command,
        tunnel: _hostSnapshot(),
      );
    }
    _tunnelProfileId = profileId;
    _tunnelSession = nextSession;
    _tunnelPhase = 'active';
    return HostTunnelCommandCommit(command: command, tunnel: _hostSnapshot());
  }

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('stopTunnel');
    stopResumeHandles.add(resumeHandle);
    lastStoppedExpected = expectedTunnel;
    final initialCommand = _beginHostCommand(
      common.Operation.OPERATION_STOP_TUNNEL,
      target: expectedTunnel,
      resumeHandle: resumeHandle,
    );
    final command = freshStopReturnsUnknown
        ? _unknownHostCommand(initialCommand)
        : initialCommand;
    _tunnelSession = TunnelSessionCursorView(
      opaqueId: 'session-${expectedTunnel.generation + 1}',
      generation: expectedTunnel.generation + 1,
      revision: 1,
      updatedAt: expectedTunnel.updatedAt + 1,
    );
    _tunnelPhase = 'stopped';
    _tunnelProfileId = '';
    if (stopResponseProjectionPending) {
      throw NetPilotMutationPendingException(
        handle: command.handle,
        message: 'durable StopTunnel snapshot projection failed',
      );
    }
    return HostTunnelCommandCommit(command: command, tunnel: _hostSnapshot());
  }

  @override
  Future<HostCommandReceiptView> queryHostCommand(
    NetPilotMutationHandle handle,
  ) async {
    calls.add('queryHostCommand:${handle.logicalId}');
    queriedHostCommandHandles.add(handle);
    hostQueryCount += 1;
    final started = hostCommandQueryStarted;
    if (started != null && !started.isCompleted) {
      started.complete();
    }
    final gate = hostCommandQueryGate;
    if (gate != null) {
      await gate.future;
    }
    final pending = _hostCommandForHandle(handle);
    if (pending == null) {
      throw const NetPilotControlV1Exception(
        'recording Host command query used a different exact handle',
      );
    }
    if (pending.isTerminal) {
      return pending;
    }
    final custom = hostCommandQueryFactory;
    if (custom != null) {
      final observed = custom(pending, hostQueryCount);
      if (!adoptHostCommandQueryVersion) {
        _pendingHostCommand = observed;
        return observed;
      }
      return _adoptHostCommandObservation(observed);
    }
    if (hostCommandsRemainPending) {
      return pending;
    }
    if (pendingHostCommandQueriesBeforeTerminal > 0) {
      pendingHostCommandQueriesBeforeTerminal -= 1;
      return pending;
    }
    _hostGeneration += 1;
    return _adoptHostCommandObservation(HostCommandReceiptView(
      handle: pending.handle,
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      phase: HostCommandPhaseView.settled,
      replayed: false,
      targetTunnel: pending.targetTunnel,
      updatedAt: pending.updatedAt + 1,
      terminalAt: pending.updatedAt + 1,
      terminalError: null,
      hostStateVersion: _hostVersion(_hostGeneration),
    ));
  }

  @override
  Future<HostCommandRecoveryPage> listHostCommands({
    List<common.MutationState> states = const [],
    int pageSize = 64,
    String pageToken = '',
  }) async {
    calls.add('listHostCommands:$pageToken');
    if (pageToken.isNotEmpty) {
      throw StateError('recording Host command list has one page');
    }
    return HostCommandRecoveryPage(
      commands: List.unmodifiable(recoverableHostCommands),
      nextPageToken: '',
      dedupeFloorUnixMs: 1,
      snapshotVersion: _hostVersion(_hostGeneration),
      snapshotUnixMs: 3000,
    );
  }

  @override
  Future<NotificationPermissionView> getNotificationPermissionStatus() async {
    calls.add('getNotificationPermissionStatus');
    _failIfConfigured();
    return NotificationPermissionView(
      granted: true,
      required: true,
      requested: false,
    );
  }

  @override
  Future<NotificationPermissionView> ensureNotificationPermission() async {
    calls.add('ensureNotificationPermission');
    _failIfConfigured();
    return NotificationPermissionView(
      granted: true,
      required: true,
      requested: false,
    );
  }

  @override
  Future<ControlV1PlatformSettingsEvidence> openPlatformSettings(
    ControlV1PlatformSettingsDestination destination,
  ) async {
    calls.add('openPlatformSettings:${destination.name}');
    _failIfConfigured();
    return ControlV1PlatformSettingsEvidence(
      requestedDestination: destination,
      launchedDestination: launchedDestination ?? destination,
      usedFallback:
          launchedDestination != null && launchedDestination != destination,
      launchFence: const ControlV1ActivityResumeFenceView(
        activityGeneration: 1,
        resumeSequence: 1,
      ),
      resumedFence: const ControlV1ActivityResumeFenceView(
        activityGeneration: 1,
        resumeSequence: 2,
      ),
    );
  }

  @override
  Future<ExportDiagnosticsResultView> exportDiagnostics(
    String text, {
    required String fileName,
  }) async {
    calls.add('exportDiagnostics:$fileName:$text');
    _failIfConfigured();
    return ExportDiagnosticsResultView(
      exported: true,
      fileName: fileName,
      uri: 'typed://$fileName',
    );
  }

  @override
  Future<PickedProfileView?> pickProfileFile() async {
    calls.add('pickProfileFile');
    _failIfConfigured();
    return const PickedProfileView(
      sourceName: 'typed-profile.yaml',
      contentLease: _profileContentLease,
    );
  }

  @override
  Future<TunnelStatusView> getTunnelStatus() async {
    calls.add('getTunnelStatus');
    _failHostAuthorityReadIfConfigured();
    _failIfConfigured();
    final active = _tunnelPhase == 'active';
    return TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: active
            ? TunnelLifecycleStateView.running
            : TunnelLifecycleStateView.stopped,
        session: _tunnelSession == null
            ? const TunnelSessionIdentityView.absent()
            : TunnelSessionIdentityView.session(_tunnelSession!),
        hostStateVersion: _hostVersion(_hostGeneration),
        profileId: _tunnelProfileId.isEmpty ? null : _tunnelProfileId,
        artifactApply: const TunnelArtifactApplyView.notRequired(),
      ),
      runtime: TunnelRuntimeView(
        transition: const TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
        hostRuntimeActive: active,
        ingressActive: active,
        controlEndpointActive: active,
        controlEndpoint:
            active ? const TunnelControlEndpointView(port: 7890) : null,
      ),
    );
  }

  @override
  Future<HostDiagnosticsView> getHostDiagnostics() async {
    calls.add('getHostDiagnostics');
    _failIfConfigured();
    return HostDiagnosticsView(
      app: const HostApplicationDiagnosticsView(applicationId: 'netpilot.test'),
    );
  }

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async {
    calls.add(
      'getRuntimeConfig:$profileId:$observationLimit:$metricSampleLimit:$changeHistoryLimit',
    );
    _failIfConfigured();
    return RuntimeConfigView.fromJson({
      'profile_id': profileId,
      'state_version': _version(8).toJson(),
      'runtime_policy': {'enabled': true, 'strategy': 'balanced'},
    });
  }

  @override
  Future<PathProbeResultView> probePaths(
    String profileId, {
    required String url,
    required int timeoutMs,
    required String expected,
    bool recordSamples = true,
    int maxPaths = 16,
  }) async {
    calls.add(
      'probePaths:$profileId:$url:$timeoutMs:$expected:$recordSamples:$maxPaths',
    );
    _failIfConfigured();
    return PathProbeResultView.fromJson({
      'url': url,
      'expected': expected == 'auto' ? '204' : expected,
      'path_source': 'runtime_policy',
      'record_samples': recordSamples,
      'samples_recorded': recordSamples,
      'sample_count': recordSamples ? 1 : 0,
      'sample_error': '',
      'cache_updated': false,
      'reload_requested': false,
      'path_count_total': 1,
      'max_paths': maxPaths,
      'paths_truncated': false,
      'results': [
        {
          'path': {'type': 'direct'},
          'tag': 'direct',
          'ok': true,
          'delay_ms': 12,
          'status_code': 200,
          'expected': expected == 'auto' ? '204' : expected,
        },
      ],
    });
  }

  @override
  Future<RuntimeMutationCommit> upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('upsertRuntimePolicy:$profileId');
    return _runtimeCommit(
      profileId,
      common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> upsertRuleOverlay(
    String profileId,
    RuleOverlayDraft draft, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('upsertRuleOverlay:$profileId');
    return _runtimeCommit(
      profileId,
      common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> deleteRuleOverlay(
    String profileId,
    String ruleId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('deleteRuleOverlay:$profileId:$ruleId');
    return _runtimeCommit(
      profileId,
      common.Operation.OPERATION_DELETE_RULE_OVERLAY,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> clearDecisionCache(
    String profileId, {
    String? matchKind,
    String? matchValue,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add(
      'clearDecisionCache:$profileId:${matchKind ?? ''}:${matchValue ?? ''}',
    );
    return _runtimeCommit(
      profileId,
      common.Operation.OPERATION_CLEAR_DECISION_CACHE,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> restoreDecisionCache(
    String profileId,
    String runtimeChangeId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('restoreDecisionCache:$profileId:$runtimeChangeId');
    return _runtimeCommit(
      profileId,
      common.Operation.OPERATION_RESTORE_DECISION_CACHE,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> clearRuntimeDiagnostics(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    calls.add('clearRuntimeDiagnostics:$profileId');
    return _runtimeCommit(
      profileId,
      common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
      resumeHandle,
    );
  }

  HostCommandReceiptView _beginHostCommand(
    common.Operation operation, {
    TunnelSessionCursorView? target,
    NetPilotMutationHandle? resumeHandle,
  }) {
    hostMutationCount += 1;
    _hostGeneration += 1;
    final nonce = ++_hostNonce;
    final handle = resumeHandle ??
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
    final commandUpdatedAt =
        target == null ? 1000 + _hostGeneration : target.updatedAt + 1;
    final command = HostCommandReceiptView(
      handle: handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: HostCommandPhaseView.dispatched,
      replayed: resumeHandle != null,
      targetTunnel: target,
      updatedAt: commandUpdatedAt,
      terminalAt: 0,
      terminalError: null,
      hostStateVersion: _hostVersion(_hostGeneration),
    );
    _pendingHostCommand = command;
    return command;
  }

  HostCommandReceiptView _adoptHostCommandObservation(
    HostCommandReceiptView command,
  ) {
    if (command.hostStateVersion.lineage ==
            _hostVersion(_hostGeneration).lineage &&
        command.hostStateVersion.generation > _hostGeneration) {
      _hostGeneration = command.hostStateVersion.generation;
    }
    _pendingHostCommand = command;
    final index = recoverableHostCommands.indexWhere(
      (candidate) => _sameHostCommandHandle(candidate.handle, command.handle),
    );
    if (index >= 0) {
      recoverableHostCommands[index] = command;
    }
    return command;
  }

  HostCommandReceiptView? _hostCommandForHandle(
    NetPilotMutationHandle handle,
  ) {
    final pending = _pendingHostCommand;
    if (pending != null && _sameHostCommandHandle(pending.handle, handle)) {
      return pending;
    }
    for (final command in recoverableHostCommands) {
      if (_sameHostCommandHandle(command.handle, handle)) {
        return command;
      }
    }
    return null;
  }

  bool _sameHostCommandHandle(
    NetPilotMutationHandle left,
    NetPilotMutationHandle right,
  ) =>
      left.logicalId == right.logicalId &&
      left.operation == right.operation &&
      left.payloadFingerprint == right.payloadFingerprint &&
      left.createdUnixMs == right.createdUnixMs &&
      left.expiresUnixMs == right.expiresUnixMs;

  HostCommandReceiptView _withHostVersion(
    HostCommandReceiptView command,
    HostStateVersionView hostStateVersion,
  ) =>
      HostCommandReceiptView(
        handle: command.handle,
        state: command.state,
        phase: command.phase,
        replayed: command.replayed,
        targetTunnel: command.targetTunnel,
        updatedAt: command.updatedAt,
        terminalAt: command.terminalAt,
        terminalError: command.terminalError,
        hostStateVersion: hostStateVersion,
      );

  HostCommandReceiptView _unknownHostCommand(
    HostCommandReceiptView command, {
    TunnelSessionCursorView? target,
  }) {
    _hostGeneration += 1;
    final targetTunnel = target ?? command.targetTunnel;
    final nextUpdatedAt = command.updatedAt + 1;
    final updatedAt =
        targetTunnel != null && targetTunnel.updatedAt >= nextUpdatedAt
            ? targetTunnel.updatedAt + 1
            : nextUpdatedAt;
    return _adoptHostCommandObservation(
      HostCommandReceiptView(
        handle: command.handle,
        state: common.MutationState.MUTATION_STATE_UNKNOWN,
        phase: HostCommandPhaseView.dispatched,
        replayed: command.replayed,
        targetTunnel: targetTunnel,
        updatedAt: updatedAt,
        terminalAt: 0,
        terminalError: null,
        hostStateVersion: _hostVersion(_hostGeneration),
      ),
    );
  }

  HostTunnelSnapshotView _hostSnapshot() {
    final corrupt = corruptTunnelSnapshot;
    final state = corrupt != null
        ? TunnelLifecycleStateView.failed
        : switch (_tunnelPhase) {
            'active' => TunnelLifecycleStateView.running,
            'awaiting' => TunnelLifecycleStateView.awaitingAuthorization,
            'starting' => TunnelLifecycleStateView.starting,
            'stopping' => TunnelLifecycleStateView.stopping,
            'failed' => TunnelLifecycleStateView.failed,
            _ => TunnelLifecycleStateView.stopped,
          };
    final active = state == TunnelLifecycleStateView.running;
    return TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: state,
        session: corrupt != null
            ? TunnelSessionIdentityView.corrupt(corrupt)
            : _tunnelSession == null
                ? const TunnelSessionIdentityView.absent()
                : TunnelSessionIdentityView.session(_tunnelSession!),
        hostStateVersion: _hostVersion(_hostGeneration),
        profileId: _tunnelProfileId.isEmpty ? null : _tunnelProfileId,
        artifactApply: const TunnelArtifactApplyView.notRequired(),
        failure: corrupt == null
            ? null
            : const TunnelFailureView.local(
                message: 'corrupt snapshot',
                retryable: false,
              ),
      ),
      runtime: TunnelRuntimeView(
        transition: const TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
        hostRuntimeActive: active,
        ingressActive: active,
        controlEndpointActive: active,
        controlEndpoint:
            active ? const TunnelControlEndpointView(port: 7890) : null,
        nativeOwnerConfirmed: reportedNativeOwner,
        observedAt: 1000 + _hostGeneration,
      ),
    );
  }

  RuntimeMutationCommit _runtimeCommit(
    String profileId,
    common.Operation operation,
    NetPilotMutationHandle? resumeHandle,
  ) {
    final handle = resumeHandle ??
        NetPilotMutationHandle(
          common.MutationRef(
            logicalId: 'm1:1000:2592001000:33333333333333333333333333333333',
            operation: operation,
            payloadFingerprint:
                'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
            createdUnixMs: Int64(1000),
            expiresUnixMs: Int64(2592001000),
          ),
        );
    return RuntimeMutationCommit(
      profileId: profileId,
      handle: handle,
      stateVersion: _version(7),
    );
  }

  ProfileMutationCommit _profileCommit(
    String profileId,
    common.Operation operation,
    NetPilotMutationHandle? resumeHandle,
  ) {
    final handle = resumeHandle ??
        NetPilotMutationHandle(
          common.MutationRef(
            logicalId: 'm1:1000:2592001000:44444444444444444444444444444444',
            operation: operation,
            payloadFingerprint:
                'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
            createdUnixMs: Int64(1000),
            expiresUnixMs: Int64(2592001000),
          ),
        );
    return ProfileMutationCommit(
      profileId: profileId,
      handle: handle,
      stateVersion: _version(7),
    );
  }

  void _failIfConfigured() {
    if (failReads) {
      throw const NetPilotControlV1Exception('typed control.v1 failed');
    }
  }

  void _failHostAuthorityReadIfConfigured() {
    if (hostAuthorityReadsFailRetryably) {
      throw const NetPilotControlV1Exception(
        'transient Host authority read failure',
        retryable: true,
      );
    }
  }

  ProfileView _profile() => ProfileView(
        id: 'profile-1',
        sourceName: 'profile.yaml',
        configHash: 'hash',
        engine: 'mihomo',
        nodes: const [],
        proxyGroups: const [],
        rules: const [],
        warnings: const [],
        contentSizeBytes: 'rules: []'.length,
        contentSha256: _profileContentSha256,
      );

  ProfileSummaryView _summary() => ProfileSummaryView(
        id: 'profile-1',
        sourceName: 'profile.yaml',
        engine: 'mihomo',
        configHash: 'hash',
        importedAt: 1,
        updatedAt: 1,
        contentSizeBytes: 'rules: []'.length,
        contentSha256: _profileContentSha256,
        nodeCount: 0,
        proxyGroupCount: 0,
        ruleCount: 0,
        warningCount: 0,
        active: true,
      );

  NetPilotMutationStatus _mutationStatus(common.MutationState state) {
    final terminal = state == common.MutationState.MUTATION_STATE_COMMITTED;
    return NetPilotMutationStatus(
      handle: NetPilotMutationHandle(
        common.MutationRef(
          logicalId: 'm1:1000:2592001000:11111111111111111111111111111111',
          operation: common.Operation.OPERATION_SAVE_PROFILE,
          payloadFingerprint:
              'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
          createdUnixMs: Int64(1000),
          expiresUnixMs: Int64(2592001000),
        ),
      ),
      state: state,
      stateVersion: _version(7),
      terminalUnixMs: terminal ? 1500 : 0,
    );
  }
}

NetPilotMutationRecoveryPage _emptyRecoveryPage() {
  return NetPilotMutationRecoveryPage(
    mutations: [],
    nextPageToken: '',
    dedupeFloorUnixMs: 1,
    snapshotVersion: _version(1),
    snapshotUnixMs: 1,
  );
}

NetPilotMutationHandle _resumeHandle() => NetPilotMutationHandle(
      common.MutationRef(
        logicalId: 'm1:1000:2592001000:22222222222222222222222222222222',
        operation: common.Operation.OPERATION_SAVE_PROFILE,
        payloadFingerprint:
            'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
        createdUnixMs: Int64(1000),
        expiresUnixMs: Int64(2592001000),
      ),
    );
