import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/startup_self_test_state.dart';

import 'support/runtime_evidence_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';

void main() {
  test('start update ignores missing command plane or non-running status', () {
    final stopped = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: tunnelStatusFixture(
        state: TunnelLifecycleStateView.stopped,
        message: 'stopped',
        controlPort: 39100,
        controlEndpointActive: true,
      ),
      currentInProgress: false,
      currentKey: 'old',
      currentOwner: null,
    );
    final noCommand = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        message: 'running',
        controlPort: 39100,
        controlEndpointActive: false,
      ),
      currentInProgress: false,
      currentKey: 'old',
      currentOwner: null,
    );

    expect(stopped.shouldStart, isFalse);
    expect(stopped.inProgress, isFalse);
    expect(stopped.key, 'old');
    expect(noCommand.shouldStart, isFalse);
    expect(noCommand.key, 'old');
  });

  test('start update produces stable key and marks self-test in progress', () {
    final owner = _startupOwner();
    final update = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: runningTunnelStatusFixtureForOwner(
        owner.runtimeOwner,
        activeSince: 123,
        controlPort: 39100,
      ),
      currentInProgress: false,
      currentKey: '',
      currentOwner: null,
      currentOutcome: StartupSelfTestOutcome.notRun,
      currentError: '',
      currentAttemptCount: 0,
    );

    expect(update.shouldStart, isTrue);
    expect(update.inProgress, isTrue);
    expect(update.key, 'profile-a:123:39100');
    expect(update.owner, owner);
    expect(update.outcome, StartupSelfTestOutcome.running);
    expect(update.error, isEmpty);
    expect(update.attemptCount, 1);
  });

  test('start update retries failed duplicate keys up to the attempt limit',
      () {
    final owner = _startupOwner();
    final retry = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: runningTunnelStatusFixtureForOwner(
        owner.runtimeOwner,
        activeSince: 123,
        controlPort: 39100,
      ),
      currentInProgress: false,
      currentKey: 'profile-a:123:39100',
      currentOwner: owner,
      currentOutcome: StartupSelfTestOutcome.failed,
      currentError: 'probe failed',
      currentAttemptCount: 1,
    );
    final exhausted = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: runningTunnelStatusFixtureForOwner(
        owner.runtimeOwner,
        activeSince: 123,
        controlPort: 39100,
      ),
      currentInProgress: false,
      currentKey: 'profile-a:123:39100',
      currentOwner: owner,
      currentOutcome: StartupSelfTestOutcome.failed,
      currentError: 'probe failed again',
      currentAttemptCount: defaultStartupSelfTestMaxAttempts,
    );
    final active = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: runningTunnelStatusFixtureForOwner(
        owner.runtimeOwner,
        activeSince: 456,
        controlPort: 39100,
      ),
      currentInProgress: true,
      currentKey: 'profile-a:123:39100',
      currentOwner: owner,
      currentOutcome: StartupSelfTestOutcome.running,
      currentError: '',
      currentAttemptCount: 1,
    );

    expect(retry.shouldStart, isTrue);
    expect(retry.inProgress, isTrue);
    expect(retry.key, 'profile-a:123:39100');
    expect(retry.outcome, StartupSelfTestOutcome.running);
    expect(retry.error, isEmpty);
    expect(retry.attemptCount, 2);
    expect(exhausted.shouldStart, isFalse);
    expect(exhausted.outcome, StartupSelfTestOutcome.failed);
    expect(exhausted.error, 'probe failed again');
    expect(
      exhausted.attemptCount,
      defaultStartupSelfTestMaxAttempts,
    );
    expect(active.shouldStart, isFalse);
    expect(active.inProgress, isTrue);
    expect(active.key, 'profile-a:123:39100');
  });

  test('start update suppresses a successfully handled duplicate key', () {
    final owner = _startupOwner();
    final duplicate = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: runningTunnelStatusFixtureForOwner(
        owner.runtimeOwner,
        activeSince: 123,
        controlPort: 39100,
      ),
      currentInProgress: false,
      currentKey: 'profile-a:123:39100',
      currentOwner: owner,
      currentOutcome: StartupSelfTestOutcome.succeeded,
      currentError: '',
      currentAttemptCount: 1,
    );

    expect(duplicate.shouldStart, isFalse);
    expect(duplicate.outcome, StartupSelfTestOutcome.succeeded);
    expect(duplicate.attemptCount, 1);
  });

  test('result and finished helpers keep stale result handling explicit', () {
    final owner = _startupOwner();
    expect(
      shouldApplyStartupSelfTestResult(
        currentKey: 'profile-a:123:39100',
        currentOwner: owner,
        resultKey: 'profile-a:123:39100',
        resultOwner: owner,
      ),
      isTrue,
    );
    expect(
      shouldApplyStartupSelfTestResult(
        currentKey: 'profile-a:123:39100',
        currentOwner: owner,
        resultKey: 'profile-a:456:39100',
        resultOwner: owner,
      ),
      isFalse,
    );

    final finished = startupSelfTestFinishedUpdate(
      currentInProgress: true,
      currentKey: 'profile-a:123:39100',
      currentOwner: owner,
      currentOutcome: StartupSelfTestOutcome.running,
      currentError: '',
      currentAttemptCount: 1,
      resultKey: 'profile-a:123:39100',
      resultOwner: owner,
      resultOutcome: StartupSelfTestOutcome.failed,
      resultError: 'probe failed',
    );
    expect(finished.shouldStart, isFalse);
    expect(finished.inProgress, isFalse);
    expect(finished.key, 'profile-a:123:39100');
    expect(finished.outcome, StartupSelfTestOutcome.failed);
    expect(finished.error, 'probe failed');
    expect(finished.attemptCount, 1);

    final staleFinished = startupSelfTestFinishedUpdate(
      currentInProgress: true,
      currentKey: 'profile-a:456:39100',
      currentOwner: owner,
      currentOutcome: StartupSelfTestOutcome.running,
      currentError: '',
      currentAttemptCount: 2,
      resultKey: 'profile-a:123:39100',
      resultOwner: owner,
      resultOutcome: StartupSelfTestOutcome.failed,
      resultError: 'stale failure',
    );
    expect(staleFinished.shouldStart, isFalse);
    expect(staleFinished.inProgress, isTrue);
    expect(staleFinished.key, 'profile-a:456:39100');
    expect(staleFinished.outcome, StartupSelfTestOutcome.running);
    expect(staleFinished.error, isEmpty);
    expect(staleFinished.attemptCount, 2);
  });

  test(
      'replacement runtime owner starts despite a legacy key collision and rejects the old result',
      () {
    final firstRuntimeOwner = runtimeEvidenceOwnerFixture(
      sessionRevision: 1,
      sessionUpdatedAt: 100,
    );
    final replacementRuntimeOwner = runtimeEvidenceOwnerFixture(
      sessionRevision: 2,
      sessionUpdatedAt: 200,
    );
    final firstOwner = StartupSelfTestOwnerV1(
      runtimeOwner: firstRuntimeOwner,
      controlPort: 39100,
    );

    final replacement = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: runningTunnelStatusFixtureForOwner(
        replacementRuntimeOwner,
        activeSince: 123,
        controlPort: 39100,
      ),
      currentInProgress: true,
      currentKey: 'profile-a:123:39100',
      currentOwner: firstOwner,
      currentOutcome: StartupSelfTestOutcome.running,
      currentAttemptCount: 1,
    );

    expect(replacement.shouldStart, isTrue);
    expect(replacement.key, 'profile-a:123:39100');
    expect(replacement.owner?.runtimeOwner, replacementRuntimeOwner);
    expect(replacement.owner?.controlPort, 39100);
    expect(replacement.attemptCount, 1);
    expect(
      shouldApplyStartupSelfTestResult(
        currentKey: replacement.key,
        currentOwner: replacement.owner,
        resultKey: replacement.key,
        resultOwner: firstOwner,
      ),
      isFalse,
    );
  });

  test('owner status matching includes cursor artifact and control port', () {
    final runtimeOwner = runtimeEvidenceOwnerFixture();
    final owner = StartupSelfTestOwnerV1(
      runtimeOwner: runtimeOwner,
      controlPort: 39100,
    );

    expect(
      startupSelfTestOwnerMatchesStatus(
        owner: owner,
        status: runningTunnelStatusFixtureForOwner(runtimeOwner),
      ),
      isTrue,
    );
    expect(
      startupSelfTestOwnerMatchesStatus(
        owner: owner,
        status: runningTunnelStatusFixtureForOwner(
          runtimeEvidenceOwnerFixture(
            sessionRevision: 2,
            sessionUpdatedAt: 200,
          ),
        ),
      ),
      isFalse,
    );
    expect(
      startupSelfTestOwnerMatchesStatus(
        owner: owner,
        status: runningTunnelStatusFixtureForOwner(
          runtimeEvidenceOwnerFixture(
            artifactSha256:
                'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
          ),
        ),
      ),
      isFalse,
    );
    expect(
      startupSelfTestOwnerMatchesStatus(
        owner: owner,
        status: runningTunnelStatusFixtureForOwner(
          runtimeOwner,
          controlPort: 39101,
        ),
      ),
      isFalse,
    );
  });

  test('start update fails closed without an exact session and artifact owner',
      () {
    final update = startupSelfTestStartUpdate(
      profileId: 'profile-a',
      status: tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        message: 'running',
        activeSince: 123,
        controlPort: 39100,
        controlEndpointActive: true,
      ),
      currentInProgress: false,
      currentKey: '',
      currentOwner: null,
    );

    expect(update.shouldStart, isFalse);
    expect(update.owner, isNull);
    expect(update.outcome, StartupSelfTestOutcome.notRun);
  });
}

StartupSelfTestOwnerV1 _startupOwner() => StartupSelfTestOwnerV1(
      runtimeOwner: runtimeEvidenceOwnerFixture(),
      controlPort: 39100,
    );
