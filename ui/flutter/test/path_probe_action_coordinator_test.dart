import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/path_probe_action_coordinator.dart';
import 'package:netpilot/diagnostics/path_probe_coordinator.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

import 'support/runtime_evidence_fixtures.dart';

void main() {
  test('skips manual probe when no profile is active', () async {
    final events = <String>[];
    final coordinator = _actionCoordinator(events: events);

    await coordinator.runManual(
      currentProfile: () => null,
      currentRuntimeConfig: () => _runtimeConfig(
        strategy: 'balanced',
        timeoutMs: 2345,
        expected: '200-599',
      ),
      probeUrl: () => 'https://example.com',
      isActive: () => true,
      applyRunKey: (key) => events.add('key:$key'),
      applyWorkspace: (_) => events.add('apply'),
    );

    expect(events, isEmpty);
  });

  test('runs manual probe, applies run key, and updates workspace', () async {
    final events = <String>[];
    final coordinator = _actionCoordinator(events: events);

    await coordinator.runManual(
      currentProfile: () => _profile('profile-a'),
      currentRuntimeConfig: () => _runtimeConfig(
        strategy: 'balanced',
        timeoutMs: 2345,
        expected: '200-599',
      ),
      probeUrl: () => ' https://example.com/check ',
      isActive: () => true,
      applyRunKey: (key) => events.add('key:$key'),
      applyWorkspace: (workspace) {
        events.add(
          'apply:${workspace.runtimeConfig?.runtimePolicy.strategy}:${workspace.pathProbeResult?.url}',
        );
      },
    );

    expect(events, const [
      'run-start',
      'key:manual:123456',
      'probe:profile-a:https://example.com/check:2345:200-599:true:16',
      'runtime:profile-a:true',
      'apply:manual_order:https://example.com/check',
      'run-end',
    ]);
  });

  test('skips probe when page becomes inactive before applying run key',
      () async {
    final events = <String>[];
    final coordinator = _actionCoordinator(events: events);

    await coordinator.runManual(
      currentProfile: () => _profile('profile-a'),
      currentRuntimeConfig: () => _runtimeConfig(
        strategy: 'balanced',
        timeoutMs: 2345,
        expected: '200-599',
      ),
      probeUrl: () => 'https://example.com/check',
      isActive: () => false,
      applyRunKey: (key) => events.add('key:$key'),
      applyWorkspace: (_) => events.add('apply'),
    );

    expect(events, const ['run-start', 'run-end']);
  });

  test('skips stale workspace when page becomes inactive after probe',
      () async {
    final events = <String>[];
    var active = true;
    final coordinator = _actionCoordinator(
      events: events,
      onRuntimeLoaded: () => active = false,
    );

    await coordinator.runManual(
      currentProfile: () => _profile('profile-a'),
      currentRuntimeConfig: () => _runtimeConfig(
        strategy: 'balanced',
        timeoutMs: 2345,
        expected: '200-599',
      ),
      probeUrl: () => 'https://example.com/check',
      isActive: () => active,
      applyRunKey: (key) => events.add('key:$key'),
      applyWorkspace: (_) => events.add('apply'),
    );

    expect(events, const [
      'run-start',
      'key:manual:123456',
      'probe:profile-a:https://example.com/check:2345:200-599:true:16',
      'runtime:profile-a:true',
      'run-end',
    ]);
  });

  test('propagates probe failures through operation runner', () async {
    final events = <String>[];
    final error = StateError('probe failed');
    final coordinator = _actionCoordinator(
      events: events,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        events.add('probe-error');
        throw error;
      },
    );

    await expectLater(
      coordinator.runManual(
        currentProfile: () => _profile('profile-a'),
        currentRuntimeConfig: () => _runtimeConfig(
          strategy: 'balanced',
          timeoutMs: 2345,
          expected: '200-599',
        ),
        probeUrl: () => 'https://example.com/check',
        isActive: () => true,
        applyRunKey: (key) => events.add('key:$key'),
        applyWorkspace: (_) => events.add('apply'),
      ),
      throwsA(same(error)),
    );

    expect(events, const [
      'run-start',
      'key:manual:123456',
      'probe-error',
    ]);
  });

  test(
      'overlapping manual probes preserve submission order across Core versions',
      () async {
    final olderResult = Completer<PathProbeResultView>();
    final newerResult = Completer<PathProbeResultView>();
    final probeCalls = <String>[];
    final runtimeReads = <int>[];
    var committedGeneration = 7;
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: committedGeneration,
    );
    final pathProbe = PathProbeCoordinator(
      current: () => current,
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
      }) {
        probeCalls.add(url);
        final completion =
            url == 'https://older.example' ? olderResult : newerResult;
        return completion.future.then((result) {
          committedGeneration += 1;
          return result;
        });
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'sampled-$committedGeneration',
          timeoutMs: 5000,
          expected: 'auto',
          generation: committedGeneration,
          profileId: profileId,
        );
      },
    );
    var nowMicros = 100;
    final coordinator = PathProbeActionCoordinator(
      pathProbe: pathProbe,
      runOperation: (action) => action(),
      nowMicros: () => nowMicros++,
    );

    Future<void> run(String url) {
      return coordinator.runManual(
        currentProfile: () => current.profile,
        currentRuntimeConfig: () {
          runtimeReads.add(current.runtimeConfig!.stateVersion.generation);
          return current.runtimeConfig;
        },
        probeUrl: () => url,
        isActive: () => true,
        applyRunKey: (_) {},
        applyWorkspace: (workspace) => current = workspace,
      );
    }

    final older = run('https://older.example');
    final newer = run('https://newer.example');

    await Future<void>.delayed(Duration.zero);
    expect(probeCalls, const ['https://older.example']);

    olderResult.complete(
      _probeResult(
        'https://older.example',
        samplesRecorded: true,
      ),
    );
    await older;
    expect(current.runtimeConfig?.stateVersion.generation, 8);

    newerResult.complete(
      _probeResult(
        'https://newer.example',
        samplesRecorded: true,
      ),
    );
    await newer;

    expect(probeCalls, const [
      'https://older.example',
      'https://newer.example',
    ]);
    expect(runtimeReads, const [7, 8]);
    expect(current.runtimeConfig?.stateVersion.generation, 9);
    expect(current.pathProbeResult?.url, 'https://newer.example');
  });

  test('failed manual probe does not poison the serialized intent queue',
      () async {
    final error = StateError('probe unavailable');
    final probeCalls = <String>[];
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 7,
    );
    final pathProbe = PathProbeCoordinator(
      current: () => current,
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
        probeCalls.add(url);
        if (url == 'https://failed.example') {
          throw error;
        }
        return _probeResult(url);
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'recovered',
          timeoutMs: 5000,
          expected: 'auto',
          generation: 7,
          profileId: profileId,
        );
      },
    );
    final coordinator = PathProbeActionCoordinator(
      pathProbe: pathProbe,
      runOperation: (action) => action(),
      nowMicros: () => 123456,
    );

    Future<void> run(String url) {
      return coordinator.runManual(
        currentProfile: () => current.profile,
        currentRuntimeConfig: () => current.runtimeConfig,
        probeUrl: () => url,
        isActive: () => true,
        applyRunKey: (_) {},
        applyWorkspace: (workspace) => current = workspace,
      );
    }

    final failed = run('https://failed.example');
    final recovered = run('https://recovered.example');

    await expectLater(failed, throwsA(same(error)));
    await recovered;

    expect(probeCalls, const [
      'https://failed.example',
      'https://recovered.example',
    ]);
    expect(current.runtimeConfig?.stateVersion.generation, 7);
    expect(current.pathProbeResult?.url, 'https://recovered.example');
  });
}

PathProbeActionCoordinator _actionCoordinator({
  required List<String> events,
  PathProbeRunner? probePaths,
  void Function()? onRuntimeLoaded,
}) {
  final pathProbe = PathProbeCoordinator(
    current: () => _workspace('profile-a', strategy: 'latest'),
    currentTunnelStatus: () => runningTunnelStatusFixtureForOwner(
      runtimeEvidenceOwnerFixture(),
    ),
    probePaths: probePaths ??
        (
          profileId, {
          required url,
          required timeoutMs,
          required expected,
          required recordSamples,
          required maxPaths,
        }) async {
          events.add(
            'probe:$profileId:$url:$timeoutMs:$expected:$recordSamples:$maxPaths',
          );
          return _probeResult(url);
        },
    loadRuntimeConfig: (profileId, {bool preview = false}) async {
      events.add('runtime:$profileId:$preview');
      onRuntimeLoaded?.call();
      return _runtimeConfig(
        strategy: 'manual_order',
        timeoutMs: 5000,
        expected: 'auto',
      );
    },
  );
  return PathProbeActionCoordinator(
    pathProbe: pathProbe,
    runOperation: (action) async {
      events.add('run-start');
      await action();
      events.add('run-end');
    },
    nowMicros: () => 123456,
  );
}

ProfileWorkspaceSnapshot _workspace(
  String profileId, {
  required String strategy,
  int generation = 1,
}) {
  return ProfileWorkspaceSnapshot(
    profile: _profile(profileId),
    catalog: null,
    runtimeConfig: _runtimeConfig(
      strategy: strategy,
      timeoutMs: 5000,
      expected: 'auto',
      generation: generation,
      profileId: profileId,
    ),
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

RuntimeConfigView _runtimeConfig({
  required String strategy,
  required int timeoutMs,
  required String expected,
  int generation = 1,
  String profileId = '',
}) {
  return RuntimeConfigView.fromJson({
    'profile_id': profileId,
    'state_version': {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': generation,
    },
    'runtime_policy': {
      'enabled': true,
      'strategy': strategy,
      'probe_timeout_ms': timeoutMs,
      'probe_expected': expected,
    },
  });
}

PathProbeResultView _probeResult(
  String url, {
  bool samplesRecorded = false,
}) {
  return pathProbeResultFixtureForOwner(
    runtimeEvidenceOwnerFixture(),
    url: url,
    samplesRecorded: samplesRecorded,
  );
}
