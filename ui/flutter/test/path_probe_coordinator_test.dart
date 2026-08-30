import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/path_probe_coordinator.dart';
import 'package:netpilot/diagnostics/path_probe_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

import 'support/runtime_evidence_fixtures.dart';

void main() {
  test('manualRequestPlan delegates to runtime policy defaults', () {
    final coordinator = _coordinator();

    final plan = coordinator.manualRequestPlan(
      runtimeConfig: _runtimeConfig(
        strategy: 'balanced',
        timeoutMs: 3456,
        expected: '200-399',
      ),
      probeUrl: ' https://example.com/generate_204 ',
      startedAtMicros: 123,
    );

    expect(plan.url, 'https://example.com/generate_204');
    expect(plan.timeoutMs, 3456);
    expect(plan.expected, '200-399');
    expect(plan.recordSamples, isTrue);
    expect(plan.maxPaths, isNull);
    expect(plan.runKey, 'manual:123');
  });

  test('startupSelfTestRequestPlan disables samples and limits paths', () {
    final coordinator = _coordinator();

    final plan = coordinator.startupSelfTestRequestPlan(
      runtimeConfig: _runtimeConfig(
        strategy: 'balanced',
        timeoutMs: 9000,
        expected: '200-599',
      ),
      probeUrl: ' https://cp.cloudflare.com/generate_204 ',
      maxPaths: 4,
    );

    expect(plan.url, 'https://cp.cloudflare.com/generate_204');
    expect(plan.timeoutMs, 3000);
    expect(plan.expected, '200-599');
    expect(plan.recordSamples, isFalse);
    expect(plan.maxPaths, 4);
    expect(plan.runKey, isNull);
  });

  test('run probes paths then refreshes runtime config using latest workspace',
      () async {
    final calls = <String>[];
    var requestedProfileId = '';
    var requestedUrl = '';
    var requestedTimeout = 0;
    var requestedExpected = '';
    var requestedRecordSamples = false;
    var requestedMaxPaths = -1;
    var current = _workspace('profile-a', strategy: 'old');
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        calls.add('probe');
        requestedProfileId = profileId;
        requestedUrl = url;
        requestedTimeout = timeoutMs;
        requestedExpected = expected;
        requestedRecordSamples = recordSamples;
        requestedMaxPaths = maxPaths;
        current = _workspace('profile-a', strategy: 'latest');
        return _probeResult('https://example.com/generate_204');
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        calls.add('runtime:$preview');
        return _runtimeConfig(strategy: 'manual_order');
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://example.com/generate_204',
        timeoutMs: 2345,
        expected: '200-599',
        recordSamples: true,
        maxPaths: 3,
      ),
    );
    final applied = coordinator.apply(update);

    expect(calls, const ['probe', 'runtime:true']);
    expect(requestedProfileId, 'profile-a');
    expect(requestedUrl, 'https://example.com/generate_204');
    expect(requestedTimeout, 2345);
    expect(requestedExpected, '200-599');
    expect(requestedRecordSamples, isTrue);
    expect(requestedMaxPaths, 3);
    expect(applied.runtimeConfig?.runtimePolicy.strategy, 'manual_order');
    expect(applied.profile?.id, 'profile-a');
    expect(applied.pathProbeResult?.url, 'https://example.com/generate_204');
  });

  test('run discards a result when the exact Host owner changes in flight',
      () async {
    final startOwner = runtimeEvidenceOwnerFixture(sessionRevision: 1);
    final successorOwner = runtimeEvidenceOwnerFixture(
      sessionRevision: 2,
      sessionUpdatedAt: 2000,
    );
    var status = runningTunnelStatusFixtureForOwner(startOwner);
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      pathProbeResult: pathProbeResultFixtureForOwner(
        startOwner,
        url: 'https://old.example',
      ),
    );
    final coordinator = _coordinator(
      current: () => current,
      currentTunnelStatus: () => status,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        status = runningTunnelStatusFixtureForOwner(successorOwner);
        return pathProbeResultFixtureForOwner(startOwner, url: url);
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );

    current = coordinator.apply(update);
    expect(current.pathProbeResult, isNull);
  });

  test('apply rechecks the exact Host owner after probe completion', () async {
    final startOwner = runtimeEvidenceOwnerFixture(sessionRevision: 1);
    final successorOwner = runtimeEvidenceOwnerFixture(
      artifactSha256:
          'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
    );
    var status = runningTunnelStatusFixtureForOwner(startOwner);
    var current = _workspace('profile-a', strategy: 'start');
    final coordinator = _coordinator(
      current: () => current,
      currentTunnelStatus: () => status,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async =>
          pathProbeResultFixtureForOwner(startOwner, url: url),
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );
    status = runningTunnelStatusFixtureForOwner(successorOwner);

    current = coordinator.apply(update);
    expect(current.pathProbeResult, isNull);
  });

  test('run propagates probe failure and skips runtime refresh', () async {
    var runtimeCalled = false;
    var requestedMaxPaths = -1;
    final coordinator = _coordinator(
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        requestedMaxPaths = maxPaths;
        throw StateError('probe failed');
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        runtimeCalled = true;
        return _runtimeConfig(strategy: 'unused');
      },
    );

    await expectLater(
      coordinator.run(
        profile: _profile('profile-a'),
        plan: const PathProbeRequestPlan(
          url: 'https://example.com',
          timeoutMs: 1000,
          expected: 'auto',
          recordSamples: true,
        ),
      ),
      throwsA(isA<StateError>()),
    );
    expect(requestedMaxPaths, 16);
    expect(runtimeCalled, isFalse);
  });

  test('manual recorded samples accept exactly one Core generation', () async {
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 7,
      pathProbeResult: _probeResult('https://old.example'),
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        return _probeResult(
          url,
          profileId: profileId,
          samplesRecorded: true,
        );
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'sampled',
          generation: 8,
          profileId: profileId,
        );
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );

    current = coordinator.apply(update);
    expect(current.runtimeConfig?.stateVersion.generation, 8);
    expect(current.pathProbeResult?.url, 'https://probe.example');
  });

  test('probe accepts a workspace already refreshed to the loaded version',
      () async {
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 7,
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        current = _workspace(
          profileId,
          strategy: 'already-refreshed',
          generation: 8,
        );
        return _probeResult(
          url,
          profileId: profileId,
          samplesRecorded: true,
        );
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'loaded',
          generation: 8,
          profileId: profileId,
        );
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );

    current = coordinator.apply(update);
    expect(current.runtimeConfig?.runtimePolicy.strategy, 'loaded');
    expect(current.pathProbeResult?.url, 'https://probe.example');
  });

  test('manual probe discards evidence after a concurrent Core mutation',
      () async {
    final oldProbe = _probeResult('https://old.example');
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 7,
      pathProbeResult: oldProbe,
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        return _probeResult(
          url,
          profileId: profileId,
          samplesRecorded: true,
        );
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'concurrently-mutated',
          generation: 9,
          profileId: profileId,
        );
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );

    current = coordinator.apply(update);
    expect(current.runtimeConfig?.stateVersion.generation, 7);
    expect(current.pathProbeResult, isNull);
  });

  test('manual probe rejects a sample commit from another Core lineage',
      () async {
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 7,
      pathProbeResult: _probeResult('https://old.example'),
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        return _probeResult(
          url,
          profileId: profileId,
          samplesRecorded: true,
        );
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'restored',
          generation: 8,
          lineage: 's1:22222222222222222222222222222222',
          profileId: profileId,
        );
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );

    current = coordinator.apply(update);
    expect(current.runtimeConfig?.stateVersion.generation, 7);
    expect(current.pathProbeResult, isNull);
  });

  test(
      'manual probe survives concurrent observations on the same configuration',
      () async {
    const revision = 'sha256:unchanged';
    var current = _workspace(
      'profile-a',
      strategy: 'balanced',
      configurationRevision: revision,
      generation: 7,
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async =>
          _probeResult(url, profileId: profileId, samplesRecorded: true),
      loadRuntimeConfig: (profileId, {bool preview = false}) async =>
          _runtimeConfig(
        strategy: 'balanced',
        configurationRevision: revision,
        generation: 10,
        profileId: profileId,
      ),
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://example.com',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );
    current = _workspace(
      'profile-a',
      strategy: 'balanced',
      configurationRevision: revision,
      generation: 12,
    );

    final applied = coordinator.apply(update);
    expect(applied.runtimeConfig, same(current.runtimeConfig));
    expect(applied.pathProbeResult?.url, 'https://example.com');

    current = _workspace(
      'profile-a',
      strategy: 'balanced',
      configurationRevision: 'sha256:edited',
      generation: 13,
    );
    expect(coordinator.apply(update).pathProbeResult, isNull);
  });

  test('startup probe discards evidence when Core changes during the probe',
      () async {
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 11,
      pathProbeResult: _probeResult('https://old.example'),
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        return _probeResult(
          url,
          profileId: profileId,
          recordSamples: false,
        );
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'changed',
          generation: 12,
          profileId: profileId,
        );
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: false,
      ),
    );

    current = coordinator.apply(update);
    expect(current.runtimeConfig?.stateVersion.generation, 11);
    expect(current.pathProbeResult, isNull);
  });

  test('probe discards evidence after a concurrent workspace reload', () async {
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 20,
      pathProbeResult: _probeResult('https://old.example'),
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        return _probeResult(
          url,
          profileId: profileId,
          samplesRecorded: true,
        );
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        current = _workspace(
          profileId,
          strategy: 'newer-reload',
          generation: 22,
          pathProbeResult: _probeResult('https://newer.example'),
        );
        return _runtimeConfig(
          strategy: 'probe-load',
          generation: 21,
          profileId: profileId,
        );
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );

    current = coordinator.apply(update);
    expect(current.runtimeConfig?.stateVersion.generation, 22);
    expect(current.pathProbeResult, isNull);
  });

  test('apply rechecks a workspace reload after probe completion', () async {
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 40,
      pathProbeResult: _probeResult('https://old.example'),
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        return _probeResult(
          url,
          profileId: profileId,
          samplesRecorded: true,
        );
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'probe-load',
          generation: 41,
          profileId: profileId,
        );
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );
    current = _workspace(
      'profile-a',
      strategy: 'late-reload',
      generation: 42,
      pathProbeResult: _probeResult('https://newer.example'),
    );

    current = coordinator.apply(update);

    expect(current.runtimeConfig?.stateVersion.generation, 42);
    expect(current.pathProbeResult, isNull);
  });

  test('probe discards evidence when the active profile changes', () async {
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      generation: 30,
      pathProbeResult: _probeResult('https://old.example'),
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        current = _workspace(
          'profile-b',
          strategy: 'switched',
          generation: 30,
          pathProbeResult: _probeResult('https://profile-b.example'),
        );
        return _probeResult(url, profileId: profileId);
      },
      loadRuntimeConfig: (profileId, {bool preview = false}) async {
        return _runtimeConfig(
          strategy: 'profile-a',
          generation: 30,
          profileId: profileId,
        );
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );

    current = coordinator.apply(update);
    expect(current.profile?.id, 'profile-b');
    expect(current.pathProbeResult, isNull);
  });

  test('probe discards a response correlated to another profile', () async {
    var current = _workspace(
      'profile-a',
      strategy: 'start',
      pathProbeResult: _probeResult('https://old.example'),
    );
    final coordinator = _coordinator(
      current: () => current,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) async {
        return _probeResult(url, profileId: 'profile-b');
      },
    );

    final update = await coordinator.run(
      profile: _profile('profile-a'),
      plan: const PathProbeRequestPlan(
        url: 'https://probe.example',
        timeoutMs: 1000,
        expected: 'auto',
        recordSamples: true,
      ),
    );

    current = coordinator.apply(update);
    expect(current.pathProbeResult, isNull);
  });
}

PathProbeCoordinator _coordinator({
  PathProbeWorkspaceProvider? current,
  PathProbeTunnelStatusProvider? currentTunnelStatus,
  PathProbeRunner? probePaths,
  PathProbeRuntimeConfigLoader? loadRuntimeConfig,
}) {
  return PathProbeCoordinator(
    current: current ?? () => _workspace('profile-a', strategy: 'balanced'),
    currentTunnelStatus: currentTunnelStatus ??
        () => runningTunnelStatusFixtureForOwner(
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
          return _probeResult(url);
        },
    loadRuntimeConfig: loadRuntimeConfig ??
        (profileId, {bool preview = false}) async {
          return _runtimeConfig(strategy: 'balanced');
        },
  );
}

ProfileWorkspaceSnapshot _workspace(
  String profileId, {
  required String strategy,
  String configurationRevision = '',
  int generation = 1,
  PathProbeResultView? pathProbeResult,
}) {
  final profile = _profile(profileId);
  final summary = ProfileSummaryView.fromJson({
    'id': profileId,
    'source_name': '$profileId.yaml',
    'engine': 'mihomo',
    'config_hash': 'hash-$profileId',
    'content_size_bytes': 16,
    'content_sha256':
        '1111111111111111111111111111111111111111111111111111111111111111',
    'active': true,
  });
  final catalog = ProfileListView(
    activeProfileId: profileId,
    profiles: [summary],
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    ),
  );
  return ProfileWorkspaceSnapshot(
    profile: profile,
    catalog: catalog,
    runtimeConfig: _runtimeConfig(
      strategy: strategy,
      configurationRevision: configurationRevision,
      generation: generation,
      profileId: profileId,
    ),
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: pathProbeResult,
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
  String configurationRevision = '',
  int timeoutMs = 5000,
  String expected = 'auto',
  int generation = 1,
  String lineage = 's1:11111111111111111111111111111111',
  String profileId = '',
}) {
  return RuntimeConfigView.fromJson({
    'profile_id': profileId,
    'state_version': {
      'lineage': lineage,
      'generation': generation,
    },
    'runtime_policy': {
      'enabled': true,
      'strategy': strategy,
      'probe_timeout_ms': timeoutMs,
      'probe_expected': expected,
    },
  }).copyWith(configurationRevision: configurationRevision);
}

PathProbeResultView _probeResult(
  String url, {
  String profileId = '',
  bool recordSamples = true,
  bool samplesRecorded = false,
}) {
  return pathProbeResultFixtureForOwner(
    runtimeEvidenceOwnerFixture(
      profileId: profileId.isEmpty ? 'profile-a' : profileId,
    ),
    url: url,
    recordSamples: recordSamples,
    samplesRecorded: samplesRecorded,
    sampleCount: samplesRecorded ? 1 : 0,
  );
}
