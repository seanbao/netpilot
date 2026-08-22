import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;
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

  test('fresh inactive status finishes a stopped settings commit', () {
    final tracker = RuntimeApplyTracker()..committed(_version(8));
    final owner = tracker.commitOwner;
    final outcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.notRequired,
    );

    expect(owner, isNotNull);
    final presentation = tracker.observe(
      outcome,
      status: _inactiveStatus(outcome),
      readCommitOwner: owner,
    );

    expect(presentation.state, RuntimeApplyPresentationState.notRequired);
    expect(presentation.isTerminal, isTrue);
    expect(presentation.shouldPoll, isFalse);
    expect(presentation.targetCoreStateVersion, isNull);
    expect(presentation.appliedCoreStateVersion, isNull);
    expect(presentation.error, isEmpty);
    expect(tracker.committedVersion, isNull);
    expect(tracker.commitOwner, isNull);
    expect(
      tracker.observe(outcome).state,
      RuntimeApplyPresentationState.idle,
    );
  });

  test('ordinary not-required observation still waits for a committed receipt',
      () {
    final tracker = RuntimeApplyTracker()..committed(_version(8));
    final owner = tracker.commitOwner;
    const outcome = TunnelArtifactApplyView.notRequired();

    final presentation = tracker.observe(outcome);

    expect(presentation.state, RuntimeApplyPresentationState.committed);
    expect(presentation.shouldPoll, isTrue);
    expect(tracker.committedVersion, _version(8));
    expect(identical(tracker.commitOwner, owner), isTrue);
  });

  test('decoded Android absent session settles with omitted native owner', () {
    final wire = pb.TunnelStatusResponse.fromBuffer(
        _androidAbsentStoppedStatus().writeToBuffer());
    expect(wire.lifecycle.session.absent, isTrue);
    expect(wire.runtime.hasNativeOwnerConfirmed(), isFalse);
    expect(wire.runtime.hasHostRuntimeActive(), isTrue);
    expect(wire.runtime.hasIngressActive(), isTrue);
    expect(wire.runtime.hasControlEndpointActive(), isTrue);
    final status = controlV1TunnelStatusView(wire);
    expect(status.lifecycle.session, isA<AbsentTunnelSessionIdentityView>());
    expect(status.runtime.hostRuntimeActive, isFalse);
    expect(status.runtime.ingressActive, isFalse);
    expect(status.runtime.controlEndpointActive, isFalse);
    expect(status.runtime.nativeOwnerConfirmed, isNull);
    final tracker = RuntimeApplyTracker()..committed(_version(8));
    final owner = tracker.commitOwner;
    for (final unboundOwner in <Object?>[null, Object()]) {
      final pending = tracker.observe(
        status.lifecycle.artifactApply,
        status: status,
        readCommitOwner: unboundOwner,
      );
      expect(pending.state, RuntimeApplyPresentationState.committed);
      expect(pending.shouldPoll, isTrue);
      expect(identical(tracker.commitOwner, owner), isTrue);
    }
    final settled = tracker.observe(
      status.lifecycle.artifactApply,
      status: status,
      readCommitOwner: owner,
    );
    expect(settled.state, RuntimeApplyPresentationState.notRequired);
    expect(settled.shouldPoll, isFalse);
    expect(settled.appliedCoreStateVersion, isNull);
    expect(tracker.committedVersion, isNull);
    expect(tracker.commitOwner, isNull);
  });

  test(
      'decoded stopped cursor settles without discarding its historical target',
      () {
    final wire = pb.TunnelStatusResponse.fromBuffer(
        _androidRetainedStoppedStatus().writeToBuffer());
    final originalWire = wire.writeToBuffer();
    expect(wire.lifecycle.session.whichCurrent(),
        pb.TunnelSessionExpectation_Current.session);
    expect(wire.runtime.hasNativeOwnerConfirmed(), isTrue);
    expect(wire.runtime.nativeOwnerConfirmed, isFalse);
    final status = controlV1TunnelStatusView(wire);
    final outcome = status.lifecycle.artifactApply;
    final target = outcome.targetCoreStateVersion;
    expect(status.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(status.lifecycle.session, isA<ActiveTunnelSessionIdentityView>());
    expect(status.lifecycle.sessionCursor!.generation, 8);
    expect(status.lifecycle.sessionCursor!.revision, 1);
    expect(status.lifecycle.hostStateVersion!.generation, 33);
    expect(status.runtime.transition.phase, TunnelTransitionPhaseView.idle);
    expect(status.runtime.hostRuntimeActive, isFalse);
    expect(status.runtime.ingressActive, isFalse);
    expect(status.runtime.controlEndpointActive, isFalse);
    expect(status.runtime.controlEndpoint, isNull);
    expect(status.runtime.monitor, isNull);
    expect(outcome.state, TunnelArtifactApplyStateView.notRequired);
    expect(target, _version(158));
    expect(outcome.appliedCoreStateVersion, isNull);
    final tracker = RuntimeApplyTracker()..committed(_version(323));

    final settled = tracker.observe(
      outcome,
      status: status,
      readCommitOwner: tracker.commitOwner,
    );

    expect(settled.state, RuntimeApplyPresentationState.notRequired);
    expect(settled.shouldPoll, isFalse);
    expect(settled.targetCoreStateVersion, same(target));
    expect(settled.appliedCoreStateVersion, outcome.appliedCoreStateVersion);
    expect(settled.appliedCoreStateVersion, isNull);
    expect(tracker.committedVersion, isNull);
    expect(tracker.commitOwner, isNull);
    expect(status.lifecycle.artifactApply, same(outcome));
    expect(outcome.targetCoreStateVersion, _version(158));
    expect(wire.writeToBuffer(), originalWire);
  });

  for (final readKind in ['unbound', 'earlier commit', 'foreign']) {
    test('decoded historical target waits for a $readKind read owner', () {
      final status = controlV1TunnelStatusView(
        pb.TunnelStatusResponse.fromBuffer(
            _androidRetainedStoppedStatus().writeToBuffer()),
      );
      final tracker = RuntimeApplyTracker()..committed(_version(322));
      final earlierOwner = tracker.commitOwner;
      tracker.committed(_version(323));
      final currentOwner = tracker.commitOwner;
      final readOwner = switch (readKind) {
        'unbound' => null,
        'earlier commit' => earlierOwner,
        _ => Object(),
      };

      final pending = tracker.observe(
        status.lifecycle.artifactApply,
        status: status,
        readCommitOwner: readOwner,
      );

      expect(pending.state, RuntimeApplyPresentationState.committed);
      expect(pending.shouldPoll, isTrue);
      expect(pending.targetCoreStateVersion, _version(158));
      expect(tracker.committedVersion, _version(323));
      expect(identical(tracker.commitOwner, currentOwner), isTrue);
    });
  }

  test('decoded stopped target from another Core lineage stays unresolved', () {
    final status = controlV1TunnelStatusView(
      pb.TunnelStatusResponse.fromBuffer(_androidRetainedStoppedStatus(
        targetLineage: 's1:22222222222222222222222222222222',
      ).writeToBuffer()),
    );
    final tracker = RuntimeApplyTracker()..committed(_version(323));
    final owner = tracker.commitOwner;

    final pending = tracker.observe(
      status.lifecycle.artifactApply,
      status: status,
      readCommitOwner: owner,
    );

    expect(pending.state, RuntimeApplyPresentationState.committed);
    expect(pending.shouldPoll, isTrue);
    expect(pending.targetCoreStateVersion,
        _version(158, lineage: 's1:22222222222222222222222222222222'));
    expect(tracker.committedVersion, _version(323));
    expect(identical(tracker.commitOwner, owner), isTrue);
  });

  for (final unknown in ['native owner', 'ingress']) {
    test('decoded historical target waits with unknown $unknown', () {
      final source = _androidRetainedStoppedStatus();
      if (unknown == 'native owner') {
        source.runtime.clearNativeOwnerConfirmed();
      } else {
        source.runtime.clearIngressActive();
      }
      final status = controlV1TunnelStatusView(
          pb.TunnelStatusResponse.fromBuffer(source.writeToBuffer()));
      expect(status.lifecycle.session, isA<ActiveTunnelSessionIdentityView>());
      if (unknown == 'native owner') {
        expect(status.runtime.nativeOwnerConfirmed, isNull);
      } else {
        expect(status.runtime.ingressActive, isNull);
      }
      final tracker = RuntimeApplyTracker()..committed(_version(323));
      final owner = tracker.commitOwner;

      final pending = tracker.observe(
        status.lifecycle.artifactApply,
        status: status,
        readCommitOwner: owner,
      );

      expect(pending.state, RuntimeApplyPresentationState.committed);
      expect(pending.shouldPoll, isTrue);
      expect(pending.targetCoreStateVersion, _version(158));
      expect(tracker.committedVersion, _version(323));
      expect(identical(tracker.commitOwner, owner), isTrue);
    });
  }

  for (final retainedSession in [false, true]) {
    test(
        retainedSession
            ? 'decoded retained session keeps waiting with omitted native owner'
            : 'decoded absent session keeps waiting with a confirmed native owner',
        () {
      final source = _androidAbsentStoppedStatus();
      if (retainedSession) {
        source.lifecycle.session = pb.TunnelSessionExpectation(
          session: pb.TunnelSessionCursor(
            ref: pb.TunnelSessionRef(
              opaqueId:
                  '1111111111111111111111111111111111111111111111111111111111111111',
              generation: Int64(1),
            ),
            revision: Int64(1),
            updatedUnixMs: Int64(1735689600000),
          ),
        );
      } else {
        source.runtime.nativeOwnerConfirmed = true;
      }
      final wire = pb.TunnelStatusResponse.fromBuffer(source.writeToBuffer());
      expect(wire.runtime.hasNativeOwnerConfirmed(), !retainedSession);
      final status = controlV1TunnelStatusView(wire);
      final tracker = RuntimeApplyTracker()..committed(_version(8));
      final owner = tracker.commitOwner;
      final pending = tracker.observe(
        status.lifecycle.artifactApply,
        status: status,
        readCommitOwner: owner,
      );
      expect(pending.state, RuntimeApplyPresentationState.committed);
      expect(pending.shouldPoll, isTrue);
      expect(tracker.committedVersion, _version(8));
      expect(identical(tracker.commitOwner, owner), isTrue);
    });
  }

  test('decoded unknown session cannot be treated as absent', () {
    final source = _androidAbsentStoppedStatus()
      ..lifecycle.session = pb.TunnelSessionExpectation();
    final wire = pb.TunnelStatusResponse.fromBuffer(source.writeToBuffer());
    expect(wire.runtime.hasNativeOwnerConfirmed(), isFalse);
    expect(() => controlV1TunnelStatusView(wire), throwsFormatException);
  });

  for (final resource in ['host runtime', 'ingress', 'control endpoint']) {
    test('decoded absent session keeps waiting with omitted $resource', () {
      final source = _androidAbsentStoppedStatus();
      switch (resource) {
        case 'host runtime':
          source.runtime.clearHostRuntimeActive();
        case 'ingress':
          source.runtime.clearIngressActive();
        case 'control endpoint':
          source.runtime.clearControlEndpointActive();
      }
      final wire = pb.TunnelStatusResponse.fromBuffer(source.writeToBuffer());
      final status = controlV1TunnelStatusView(wire);
      final tracker = RuntimeApplyTracker()..committed(_version(8));
      final pending = tracker.observe(
        status.lifecycle.artifactApply,
        status: status,
        readCommitOwner: tracker.commitOwner,
      );
      expect(pending.state, RuntimeApplyPresentationState.committed);
      expect(pending.shouldPoll, isTrue);
      expect(tracker.committedVersion, _version(8));
    });
  }

  test('inactive status alone cannot finish an unbound or foreign status read',
      () {
    for (final readOwner in <Object?>[null, Object()]) {
      final tracker = RuntimeApplyTracker()..committed(_version(8));
      final owner = tracker.commitOwner;
      const outcome = TunnelArtifactApplyView.notRequired();

      final presentation = tracker.observe(
        outcome,
        status: _inactiveStatus(outcome),
        readCommitOwner: readOwner,
      );

      expect(presentation.state, RuntimeApplyPresentationState.committed);
      expect(presentation.shouldPoll, isTrue);
      expect(tracker.committedVersion, _version(8));
      expect(identical(tracker.commitOwner, owner), isTrue);
    }
  });

  test('a status read started before a newer commit cannot finish that commit',
      () {
    final tracker = RuntimeApplyTracker()..committed(_version(8));
    final readOwner = tracker.commitOwner;
    const outcome = TunnelArtifactApplyView.notRequired();
    final status = _inactiveStatus(outcome);
    tracker.committed(_version(9));
    final latestOwner = tracker.commitOwner;

    expect(identical(readOwner, latestOwner), isFalse);
    final stale = tracker.observe(
      outcome,
      status: status,
      readCommitOwner: readOwner,
    );

    expect(stale.state, RuntimeApplyPresentationState.committed);
    expect(stale.shouldPoll, isTrue);
    expect(tracker.committedVersion, _version(9));
    expect(identical(tracker.commitOwner, latestOwner), isTrue);

    final fresh = tracker.observe(
      outcome,
      status: _inactiveStatus(outcome),
      readCommitOwner: latestOwner,
    );
    expect(fresh.state, RuntimeApplyPresentationState.notRequired);
    expect(fresh.shouldPoll, isFalse);
    expect(tracker.commitOwner, isNull);
  });

  test('duplicate and older receipts invalidate an already-started status read',
      () {
    for (final generation in [10, 9]) {
      final tracker = RuntimeApplyTracker()..committed(_version(10));
      final readOwner = tracker.commitOwner;
      const outcome = TunnelArtifactApplyView.notRequired();
      tracker.committed(_version(generation));

      expect(tracker.committedVersion, _version(10));
      expect(identical(readOwner, tracker.commitOwner), isFalse);
      final presentation = tracker.observe(
        outcome,
        status: _inactiveStatus(outcome),
        readCommitOwner: readOwner,
      );
      expect(presentation.state, RuntimeApplyPresentationState.committed);
      expect(presentation.shouldPoll, isTrue);
      expect(tracker.committedVersion, _version(10));
    }
  });

  test('inactive status must carry the exact observed artifact outcome', () {
    final tracker = RuntimeApplyTracker()..committed(_version(8));
    final outcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.notRequired,
    );
    final otherOutcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.notRequired,
    );
    expect(outcome, otherOutcome);
    expect(identical(outcome, otherOutcome), isFalse);

    final presentation = tracker.observe(
      outcome,
      status: _inactiveStatus(otherOutcome),
      readCommitOwner: tracker.commitOwner,
    );

    expect(presentation.state, RuntimeApplyPresentationState.committed);
    expect(presentation.shouldPoll, isTrue);
    expect(tracker.committedVersion, _version(8));
  });

  test('commit owner without a full status cannot finish a stopped commit', () {
    final tracker = RuntimeApplyTracker()..committed(_version(8));

    final presentation = tracker.observe(
      const TunnelArtifactApplyView.notRequired(),
      readCommitOwner: tracker.commitOwner,
    );

    expect(presentation.state, RuntimeApplyPresentationState.committed);
    expect(presentation.shouldPoll, isTrue);
    expect(tracker.committedVersion, _version(8));
  });

  for (final state in TunnelLifecycleStateView.values
      .where((state) => state != TunnelLifecycleStateView.stopped)) {
    test(
        'inactive flags cannot finish a commit while lifecycle is ${state.name}',
        () {
      _expectCommitStillWaiting(
        (outcome) => _inactiveStatus(outcome, state: state),
      );
    });
  }

  for (final phase in TunnelTransitionPhaseView.values
      .where((phase) => phase != TunnelTransitionPhaseView.idle)) {
    test('stopped commit keeps waiting during ${phase.name}', () {
      _expectCommitStillWaiting(
        (outcome) => _inactiveStatus(outcome, transitionPhase: phase),
      );
    });
  }

  for (final resource in [
    'host runtime',
    'ingress',
    'control endpoint',
  ]) {
    for (final active in <bool?>[null, true]) {
      test('stopped commit keeps waiting with $resource=$active', () {
        _expectCommitStillWaiting(
          (outcome) => _inactiveStatus(
            outcome,
            hostRuntimeActive: resource == 'host runtime' ? active : false,
            ingressActive: resource == 'ingress' ? active : false,
            controlEndpointActive:
                resource == 'control endpoint' ? active : false,
            nativeOwnerConfirmed: false,
          ),
        );
      });
    }
  }

  test('stopped commit keeps waiting without a known host state version', () {
    _expectCommitStillWaiting(
      (outcome) => _inactiveStatus(outcome, hostVersionKnown: false),
    );
  });

  for (final nativeOwner in <bool?>[null, false]) {
    test(
        'corrupt persisted session keeps waiting with native owner=$nativeOwner',
        () {
      _expectCommitStillWaiting(
        (outcome) => _inactiveStatus(
          outcome,
          nativeOwnerConfirmed: nativeOwner,
          corruptSnapshot: CorruptTunnelSnapshotView(
            sha256: List.filled(64, 'a').join(),
            sizeBytes: 17,
          ),
        ),
      );
    });
  }

  test('stopped commit keeps waiting while a lifecycle failure remains', () {
    _expectCommitStillWaiting(
      (outcome) => _inactiveStatus(
        outcome,
        failure: const TunnelFailureView.local(
          message: 'owner cleanup remains unresolved',
          retryable: true,
        ),
      ),
    );
  });

  test('inactive flags cannot hide a retained control endpoint', () {
    _expectCommitStillWaiting(
      (outcome) => _inactiveStatus(
        outcome,
        controlHost: '127.0.0.1',
        controlPort: 39100,
      ),
    );
  });

  for (final monitorState in RuntimeMonitorConnectionStateView.values) {
    test('stopped commit keeps waiting with monitor ${monitorState.name}', () {
      _expectCommitStillWaiting(
        (outcome) => _inactiveStatus(
          outcome,
          monitor: RuntimeMonitorStatusView(connectionState: monitorState),
        ),
      );
    });
  }

  test('historical target without a current read owner still waits for commit',
      () {
    final tracker = RuntimeApplyTracker()..committed(_version(8));
    final outcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.notRequired,
      targetCoreStateVersion: _version(7),
    );

    final presentation = tracker.observe(
      outcome,
      status: _inactiveStatus(outcome),
      readCommitOwner: null,
    );

    expect(presentation.state, RuntimeApplyPresentationState.committed);
    expect(presentation.shouldPoll, isTrue);
    expect(presentation.targetCoreStateVersion, _version(7));
    expect(tracker.committedVersion, _version(8));
  });

  test('stopped status does not hide a pending native apply', () {
    final tracker = RuntimeApplyTracker()..committed(_version(8));
    final outcome = TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.pending,
      targetCoreStateVersion: _version(8),
    );

    final presentation = tracker.observe(
      outcome,
      status: _inactiveStatus(outcome),
      readCommitOwner: tracker.commitOwner,
    );

    expect(presentation.state, RuntimeApplyPresentationState.pending);
    expect(presentation.shouldPoll, isTrue);
    expect(tracker.committedVersion, _version(8));
    expect(tracker.commitOwner, isNotNull);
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

// Matches Android's no-session projection: the three resource observations are
// explicit false, while the owner-specific native confirmation is omitted.
pb.TunnelStatusResponse _androidAbsentStoppedStatus() =>
    pb.TunnelStatusResponse(
      lifecycle: pb.TunnelLifecycleSnapshot(
        state: pb.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
        session: pb.TunnelSessionExpectation(absent: true),
        hostStateVersion: pb.HostStateVersion(
          lineage: 'h1:22222222222222222222222222222222',
          generation: Int64(1),
        ),
        artifactApply: pb.TunnelArtifactApplySnapshot(
          state: pb.TunnelArtifactApplyState
              .TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED,
          recoveryRequired: false,
        ),
      ),
      runtime: pb.TunnelRuntimeSnapshot(
        hostRuntimeActive: false,
        ingressActive: false,
        controlEndpointActive: false,
        observedUnixMs: Int64(1735689600008),
        transition: pb.TunnelTransitionSnapshot(
          phase: pb.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_IDLE,
        ),
      ),
    );

// Matches the observed Stop tombstone shape; identities are synthetic.
pb.TunnelStatusResponse _androidRetainedStoppedStatus({
  String targetLineage = 's1:11111111111111111111111111111111',
}) {
  final source = _androidAbsentStoppedStatus();
  source.lifecycle.hostStateVersion.generation = Int64(33);
  source.lifecycle.session = pb.TunnelSessionExpectation(
    session: pb.TunnelSessionCursor(
      ref: pb.TunnelSessionRef(
        opaqueId:
            '3333333333333333333333333333333333333333333333333333333333333333',
        generation: Int64(8),
      ),
      revision: Int64(1),
      updatedUnixMs: Int64(1735689600000),
    ),
  );
  source.lifecycle.artifactApply.targetCoreStateVersion = common.StateVersion(
    lineage: targetLineage,
    generation: Int64(158),
  );
  source.runtime.nativeOwnerConfirmed = false;
  return source;
}

TunnelStatusView _inactiveStatus(
  TunnelArtifactApplyView outcome, {
  TunnelLifecycleStateView state = TunnelLifecycleStateView.stopped,
  bool hostVersionKnown = true,
  TunnelTransitionPhaseView transitionPhase = TunnelTransitionPhaseView.idle,
  bool? hostRuntimeActive = false,
  bool? ingressActive = false,
  bool? controlEndpointActive = false,
  bool? nativeOwnerConfirmed = false,
  String? controlHost,
  int? controlPort,
  RuntimeMonitorStatusView? monitor,
  CorruptTunnelSnapshotView? corruptSnapshot,
  TunnelFailureView? failure,
}) =>
    tunnelStatusFixture(
      state: state,
      hostStateVersion: hostVersionKnown
          ? HostStateVersionView(
              lineage: 'h1:22222222222222222222222222222222',
              generation: 1,
            )
          : null,
      artifactApply: outcome,
      transitionPhase: transitionPhase,
      hostRuntimeActive: hostRuntimeActive,
      ingressActive: ingressActive,
      controlEndpointActive: controlEndpointActive,
      nativeOwnerConfirmed: nativeOwnerConfirmed,
      controlHost: controlHost,
      controlPort: controlPort,
      monitor: monitor,
      corruptSnapshot: corruptSnapshot,
      failure: failure,
    );

void _expectCommitStillWaiting(
  TunnelStatusView Function(TunnelArtifactApplyView outcome) status,
) {
  final tracker = RuntimeApplyTracker()..committed(_version(8));
  final owner = tracker.commitOwner;
  const outcome = TunnelArtifactApplyView.notRequired();

  final presentation = tracker.observe(
    outcome,
    status: status(outcome),
    readCommitOwner: owner,
  );

  expect(presentation.state, RuntimeApplyPresentationState.committed);
  expect(presentation.shouldPoll, isTrue);
  expect(tracker.committedVersion, _version(8));
  expect(identical(tracker.commitOwner, owner), isTrue);
}

CoreStateVersionView _version(
  int generation, {
  String lineage = 's1:11111111111111111111111111111111',
}) =>
    CoreStateVersionView(lineage: lineage, generation: generation);
