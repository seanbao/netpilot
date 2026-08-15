import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_apply_status.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('projects local committed generation until typed status covers it', () {
    final committed = runtimeApplyPresentation(
      outcome: const TunnelArtifactApplyView.notRequired(),
      committedVersion: _version(8),
    );
    final stale = runtimeApplyPresentation(
      outcome: artifactApplyFixture(
        state: TunnelArtifactApplyStateView.applied,
        target: _version(7),
        applied: _version(7),
      ),
      committedVersion: _version(8),
    );

    expect(committed.state, RuntimeApplyPresentationState.committed);
    expect(committed.shouldPoll, isTrue);
    expect(stale.state, RuntimeApplyPresentationState.committed);
  });

  test('tracker coalesces receipts and clears only after a covering terminal',
      () {
    final tracker = RuntimeApplyTracker()
      ..committed(_version(8))
      ..committed(_version(10))
      ..committed(_version(9));

    final pending = tracker.observe(
      TunnelArtifactApplyView.checked(
        state: TunnelArtifactApplyStateView.pending,
        targetCoreStateVersion: _version(10),
        appliedCoreStateVersion: _version(8),
      ),
    );
    expect(pending.state, RuntimeApplyPresentationState.pending);
    expect(tracker.committedVersion, _version(10));

    final applied = tracker.observe(
      artifactApplyFixture(
        state: TunnelArtifactApplyStateView.applied,
        target: _version(10),
        applied: _version(10),
      ),
    );
    expect(applied.state, RuntimeApplyPresentationState.applied);
    expect(tracker.committedVersion, isNull);
  });

  test('not-required may retain target without claiming applied evidence', () {
    final outcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.notRequired,
      targetCoreStateVersion: _version(12),
    );
    final presentation = runtimeApplyPresentation(
      outcome: outcome,
      committedVersion: _version(11),
    );

    expect(outcome.appliedCoreStateVersion, isNull);
    expect(presentation.state, RuntimeApplyPresentationState.notRequired);
    expect(presentation.isTerminal, isTrue);
  });

  test('local failure carries no fabricated wire authority', () {
    const failure = TunnelFailureView.local(
      message: 'local timeout',
      retryable: true,
    );

    expect(failure.code, isNull);
    expect(failure.origin, isNull);
  });

  test('pending apply rejects a terminal non-retryable failure', () {
    expect(
      () => TunnelArtifactApplyView.checked(
        state: TunnelArtifactApplyStateView.pending,
        targetCoreStateVersion: _version(2),
        failure: const TunnelFailureView.local(
          message: 'terminal',
          retryable: false,
        ),
      ),
      throwsA(isA<FormatException>()),
    );
  });

  test('pending apply may retain the previously applied artifact', () {
    final target = _version(3);
    final applied = _version(2);
    final previousArtifact = TunnelArtifactIdentityView(
      configSha256: List.filled(64, 'b').join(),
      sourceStateVersion: applied,
      smartRouting: true,
    );
    final outcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.pending,
      targetCoreStateVersion: target,
      appliedCoreStateVersion: applied,
      appliedArtifact: previousArtifact,
    );

    expect(outcome.appliedCoreStateVersion, applied);
    expect(outcome.appliedArtifact, previousArtifact);
  });

  test('pending reload accepts different artifacts from one state version', () {
    final version = _version(3);
    final desiredArtifact = TunnelArtifactIdentityView(
      configSha256: List.filled(64, 'c').join(),
      sourceStateVersion: version,
      smartRouting: false,
    );
    final appliedArtifact = TunnelArtifactIdentityView(
      configSha256: List.filled(64, 'b').join(),
      sourceStateVersion: version,
      smartRouting: true,
    );

    final outcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.pending,
      targetCoreStateVersion: version,
      appliedCoreStateVersion: version,
      desiredArtifact: desiredArtifact,
      appliedArtifact: appliedArtifact,
    );

    expect(outcome.targetCoreStateVersion, version);
    expect(outcome.appliedCoreStateVersion, version);
    expect(outcome.desiredArtifact, desiredArtifact);
    expect(outcome.appliedArtifact, appliedArtifact);
  });

  test('pending reload rejects missing or unchanged same-version artifacts',
      () {
    final version = _version(3);
    final artifact = TunnelArtifactIdentityView(
      configSha256: List.filled(64, 'b').join(),
      sourceStateVersion: version,
      smartRouting: true,
    );

    expect(
      () => TunnelArtifactApplyView.checked(
        state: TunnelArtifactApplyStateView.pending,
        targetCoreStateVersion: version,
        appliedCoreStateVersion: version,
      ),
      throwsA(isA<FormatException>()),
    );
    expect(
      () => TunnelArtifactApplyView.checked(
        state: TunnelArtifactApplyStateView.pending,
        targetCoreStateVersion: version,
        appliedCoreStateVersion: version,
        desiredArtifact: artifact,
      ),
      throwsA(isA<FormatException>()),
    );
    expect(
      () => TunnelArtifactApplyView.checked(
        state: TunnelArtifactApplyStateView.pending,
        targetCoreStateVersion: version,
        appliedCoreStateVersion: version,
        appliedArtifact: artifact,
      ),
      throwsA(isA<FormatException>()),
    );
    expect(
      () => TunnelArtifactApplyView.checked(
        state: TunnelArtifactApplyStateView.pending,
        targetCoreStateVersion: version,
        appliedCoreStateVersion: version,
        desiredArtifact: artifact,
        appliedArtifact: artifact,
      ),
      throwsA(isA<FormatException>()),
    );
  });

  test('failed cleanup may require recovery after target became active', () {
    final target = _version(4);
    final outcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.failed,
      targetCoreStateVersion: target,
      appliedCoreStateVersion: target,
      failure: const TunnelFailureView.remote(
        code: 9,
        origin: 2,
        message: 'native cleanup failed',
        retryable: true,
      ),
      recoveryRequired: true,
    );

    expect(outcome.appliedCoreStateVersion, target);
    expect(outcome.recoveryRequired, isTrue);
    expect(
      runtimeApplyPresentation(outcome: outcome).state,
      RuntimeApplyPresentationState.failed,
    );
  });

  test('same numeric generation from another lineage never covers commit', () {
    final committed = _version(10);
    final other = _version(
      10,
      lineage: 's1:22222222222222222222222222222222',
    );

    final presentation = runtimeApplyPresentation(
      outcome: artifactApplyFixture(
        state: TunnelArtifactApplyStateView.applied,
        target: other,
        applied: other,
      ),
      committedVersion: committed,
    );

    expect(presentation.state, RuntimeApplyPresentationState.committed);
    expect(presentation.shouldPoll, isTrue);
  });

  test('artifact apply rejects target and applied from different lineages', () {
    expect(
      () => TunnelArtifactApplyView.checked(
        state: TunnelArtifactApplyStateView.pending,
        targetCoreStateVersion: _version(2),
        appliedCoreStateVersion: _version(
          1,
          lineage: 's1:22222222222222222222222222222222',
        ),
      ),
      throwsA(isA<FormatException>()),
    );
  });
}

CoreStateVersionView _version(
  int generation, {
  String lineage = 's1:11111111111111111111111111111111',
}) =>
    CoreStateVersionView(lineage: lineage, generation: generation);
