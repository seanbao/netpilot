import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/path_probe_coordinator.dart';
import 'package:netpilot/diagnostics/startup_self_test_coordinator.dart';
import 'package:netpilot/diagnostics/startup_self_test_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

import 'support/runtime_evidence_fixtures.dart';

void main() {
  test('maybeStart skips when there is no active profile', () {
    final calls = <String>[];
    final coordinator = _actionCoordinator(calls: calls);

    coordinator.maybeStart(
      status: _runningStatus(),
      currentProfile: () => null,
      currentState: () => const StartupSelfTestSnapshot(
        inProgress: false,
        key: '',
      ),
      applyState: (update, {required notify}) => calls.add('state'),
      runSelfTest: (profile, key, owner) => calls.add('run'),
    );

    expect(calls, isEmpty);
  });

  test('maybeStart applies state and starts a new self-test', () {
    final calls = <String>[];
    var snapshot = const StartupSelfTestSnapshot(inProgress: false, key: '');
    final coordinator = _actionCoordinator(calls: calls);

    coordinator.maybeStart(
      status: _runningStatus(startedAt: 123),
      currentProfile: () => _profile('profile-a'),
      currentState: () => snapshot,
      applyState: (update, {required notify}) {
        snapshot = StartupSelfTestSnapshot.fromUpdate(update);
        calls.add('state:$notify:${update.key}:${update.inProgress}');
      },
      runSelfTest: (profile, key, owner) => calls.add('run:${profile.id}:$key'),
    );

    expect(calls, [
      'state:true:profile-a:123:39100:true',
      'run:profile-a:profile-a:123:39100',
    ]);
    expect(snapshot.inProgress, isTrue);
    expect(snapshot.key, 'profile-a:123:39100');
  });

  test('maybeStart suppresses duplicate startup self-test keys', () {
    final calls = <String>[];
    final coordinator = _actionCoordinator(calls: calls);
    final owner = _startupOwner();

    coordinator.maybeStart(
      status: _runningStatus(startedAt: 123),
      currentProfile: () => _profile('profile-a'),
      currentState: () => StartupSelfTestSnapshot(
        inProgress: false,
        key: 'profile-a:123:39100',
        owner: owner,
        outcome: StartupSelfTestOutcome.succeeded,
        attemptCount: 1,
      ),
      applyState: (update, {required notify}) => calls.add('state'),
      runSelfTest: (profile, key, owner) => calls.add('run'),
    );

    expect(calls, isEmpty);
  });

  test('run applies matching self-test result and clears in-progress state',
      () async {
    final calls = <String>[];
    final owner = _startupOwner();
    var snapshot = StartupSelfTestSnapshot(
      inProgress: true,
      key: 'profile-a:123:39100',
      owner: owner,
    );
    ProfileWorkspaceSnapshot? appliedWorkspace;
    final coordinator = _actionCoordinator(calls: calls);

    await coordinator.run(
      profile: _profile('profile-a'),
      key: 'profile-a:123:39100',
      owner: owner,
      currentRuntimeConfig: () => _runtimeConfig(strategy: 'balanced'),
      probeUrl: () => ' https://probe.example ',
      maxPaths: 4,
      isActive: () => true,
      currentState: () => snapshot,
      applyWorkspace: (workspace) {
        appliedWorkspace = workspace;
        calls.add('workspace:${workspace.pathProbeResult?.url}');
      },
      applyState: (update, {required notify}) {
        snapshot = StartupSelfTestSnapshot.fromUpdate(update);
        calls.add('state:$notify:${update.key}:${update.inProgress}');
      },
    );

    expect(calls, [
      'probe:https://probe.example:false:4',
      'runtime:true',
      'workspace:https://probe.example',
      'state:true:profile-a:123:39100:false',
    ]);
    expect(appliedWorkspace?.runtimeConfig?.runtimePolicy.strategy, 'latest');
    expect(snapshot.inProgress, isFalse);
    expect(snapshot.outcome, StartupSelfTestOutcome.succeeded);
    expect(snapshot.error, isEmpty);
    expect(snapshot.attemptCount, 1);
  });

  test('run ignores stale self-test results but keeps current state', () async {
    final calls = <String>[];
    final owner = _startupOwner();
    var snapshot = StartupSelfTestSnapshot(
      inProgress: true,
      key: 'profile-a:new:39100',
      owner: owner,
    );
    var workspaceApplied = false;
    final coordinator = _actionCoordinator(calls: calls);

    await coordinator.run(
      profile: _profile('profile-a'),
      key: 'profile-a:old:39100',
      owner: owner,
      currentRuntimeConfig: () => _runtimeConfig(strategy: 'balanced'),
      probeUrl: () => 'https://probe.example',
      maxPaths: 4,
      isActive: () => true,
      currentState: () => snapshot,
      applyWorkspace: (_) {
        workspaceApplied = true;
      },
      applyState: (update, {required notify}) {
        snapshot = StartupSelfTestSnapshot.fromUpdate(update);
        calls.add('state:$notify:${update.key}:${update.inProgress}');
      },
    );

    expect(workspaceApplied, isFalse);
    expect(calls, [
      'probe:https://probe.example:false:4',
      'runtime:true',
      'state:true:profile-a:new:39100:true',
    ]);
    expect(snapshot.inProgress, isTrue);
    expect(snapshot.key, 'profile-a:new:39100');
  });

  test('run records probe failures as retryable matching state', () async {
    final calls = <String>[];
    final owner = _startupOwner();
    var snapshot = StartupSelfTestSnapshot(
      inProgress: true,
      key: 'profile-a:123:39100',
      owner: owner,
    );
    final coordinator = _actionCoordinator(
      calls: calls,
      probeError: StateError('probe failed'),
    );

    await coordinator.run(
      profile: _profile('profile-a'),
      key: 'profile-a:123:39100',
      owner: owner,
      currentRuntimeConfig: () => _runtimeConfig(strategy: 'balanced'),
      probeUrl: () => 'https://probe.example',
      maxPaths: 4,
      isActive: () => true,
      currentState: () => snapshot,
      applyWorkspace: (_) => calls.add('workspace'),
      applyState: (update, {required notify}) {
        snapshot = StartupSelfTestSnapshot.fromUpdate(update);
        calls.add('state:$notify:${update.key}:${update.inProgress}');
      },
    );

    expect(calls, [
      'probe:https://probe.example:false:4',
      'state:true:profile-a:123:39100:false',
    ]);
    expect(snapshot.inProgress, isFalse);
    expect(snapshot.outcome, StartupSelfTestOutcome.failed);
    expect(snapshot.error, contains('probe failed'));

    coordinator.maybeStart(
      status: _runningStatus(startedAt: 123),
      currentProfile: () => _profile('profile-a'),
      currentState: () => snapshot,
      applyState: (update, {required notify}) {
        snapshot = StartupSelfTestSnapshot.fromUpdate(update);
      },
      runSelfTest: (profile, key, owner) => calls.add('retry:$key'),
    );

    expect(snapshot.inProgress, isTrue);
    expect(snapshot.outcome, StartupSelfTestOutcome.running);
    expect(snapshot.attemptCount, 2);
    expect(calls.last, 'retry:profile-a:123:39100');
  });

  test('run records discarded path-probe updates and leaves them retryable',
      () async {
    final calls = <String>[];
    final owner = _startupOwner();
    var snapshot = StartupSelfTestSnapshot(
      inProgress: true,
      key: 'profile-a:123:39100',
      owner: owner,
      outcome: StartupSelfTestOutcome.running,
      attemptCount: 1,
    );
    final coordinator = _actionCoordinator(
      calls: calls,
      workspace: _workspace(
        strategy: 'current',
        profileId: 'profile-b',
      ),
    );

    await coordinator.run(
      profile: _profile('profile-a'),
      key: 'profile-a:123:39100',
      owner: owner,
      currentRuntimeConfig: () => _runtimeConfig(strategy: 'balanced'),
      probeUrl: () => 'https://probe.example',
      maxPaths: 4,
      isActive: () => true,
      currentState: () => snapshot,
      applyWorkspace: (_) => calls.add('workspace'),
      applyState: (update, {required notify}) {
        snapshot = StartupSelfTestSnapshot.fromUpdate(update);
        calls.add('state:$notify:${update.key}:${update.inProgress}');
      },
    );

    expect(calls, ['state:true:profile-a:123:39100:false']);
    expect(snapshot.inProgress, isFalse);
    expect(snapshot.outcome, StartupSelfTestOutcome.discarded);
    expect(snapshot.error, 'path_probe_update_discarded');
    expect(snapshot.attemptCount, 1);

    coordinator.maybeStart(
      status: _runningStatus(startedAt: 123),
      currentProfile: () => _profile('profile-a'),
      currentState: () => snapshot,
      applyState: (update, {required notify}) {
        snapshot = StartupSelfTestSnapshot.fromUpdate(update);
      },
      runSelfTest: (profile, key, owner) => calls.add('retry:$key'),
    );

    expect(snapshot.inProgress, isTrue);
    expect(snapshot.outcome, StartupSelfTestOutcome.running);
    expect(snapshot.attemptCount, 2);
    expect(calls.last, 'retry:profile-a:123:39100');
  });

  test('run applies finish state without notification when inactive', () async {
    final calls = <String>[];
    final owner = _startupOwner();
    var snapshot = StartupSelfTestSnapshot(
      inProgress: true,
      key: 'profile-a:123:39100',
      owner: owner,
    );
    final coordinator = _actionCoordinator(calls: calls);

    await coordinator.run(
      profile: _profile('profile-a'),
      key: 'profile-a:123:39100',
      owner: owner,
      currentRuntimeConfig: () => _runtimeConfig(strategy: 'balanced'),
      probeUrl: () => 'https://probe.example',
      maxPaths: 4,
      isActive: () => false,
      currentState: () => snapshot,
      applyWorkspace: (_) => calls.add('workspace'),
      applyState: (update, {required notify}) {
        snapshot = StartupSelfTestSnapshot.fromUpdate(update);
        calls.add('state:$notify:${update.key}:${update.inProgress}');
      },
    );

    expect(calls, [
      'probe:https://probe.example:false:4',
      'runtime:true',
      'state:false:profile-a:123:39100:false',
    ]);
    expect(snapshot.inProgress, isFalse);
    expect(snapshot.outcome, StartupSelfTestOutcome.discarded);
    expect(snapshot.error, 'startup_self_test_inactive');
  });
}

StartupSelfTestActionCoordinator _actionCoordinator({
  required List<String> calls,
  Object? probeError,
  ProfileWorkspaceSnapshot? workspace,
}) {
  return StartupSelfTestActionCoordinator(
    pathProbe: PathProbeCoordinator(
      current: () => workspace ?? _workspace(strategy: 'current'),
      currentTunnelStatus: () => runningTunnelStatusFixtureForOwner(
        runtimeEvidenceOwnerFixture(),
      ),
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        calls.add('probe:$url:$recordSamples:$maxPaths');
        final error = probeError;
        if (error != null) {
          throw error;
        }
        return _probeResult(url);
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        calls.add('runtime:$preview');
        return _runtimeConfig(strategy: 'latest');
      },
    ),
  );
}

TunnelStatusView _runningStatus({int startedAt = 123}) {
  return runningTunnelStatusFixtureForOwner(
    runtimeEvidenceOwnerFixture(),
    activeSince: startedAt,
    controlPort: 39100,
  );
}

StartupSelfTestOwnerV1 _startupOwner() => StartupSelfTestOwnerV1(
      runtimeOwner: runtimeEvidenceOwnerFixture(),
      controlPort: 39100,
    );

ProfileWorkspaceSnapshot _workspace({
  required String strategy,
  String profileId = 'profile-a',
}) {
  return ProfileWorkspaceSnapshot(
    profile: _profile(profileId),
    catalog: null,
    runtimeConfig: _runtimeConfig(strategy: strategy),
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: null,
  );
}

ProfileView _profile(String id) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': 'hash-$id',
  });
}

RuntimeConfigView _runtimeConfig({required String strategy}) {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'runtime_policy': {
      'enabled': true,
      'strategy': strategy,
      'probe_timeout_ms': 5000,
      'probe_expected': '200-599',
    },
  });
}

PathProbeResultView _probeResult(String url) {
  return pathProbeResultFixtureForOwner(
    runtimeEvidenceOwnerFixture(),
    url: url,
    recordSamples: false,
  );
}
