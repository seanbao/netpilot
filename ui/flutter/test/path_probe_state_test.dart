import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/path_probe_state.dart';
import 'package:netpilot/diagnostics/tunnel_lifecycle.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

import 'support/runtime_evidence_fixtures.dart';

void main() {
  test('manual path probe request uses runtime policy and records samples', () {
    final plan = manualPathProbeRequestPlan(
      runtimeConfig: _runtimeConfig(
        timeoutMs: 12000,
        expected: '200-599',
      ),
      probeUrl: ' https://example.com/check ',
      startedAtMicros: 123456,
    );

    expect(plan.url, 'https://example.com/check');
    expect(plan.timeoutMs, 12000);
    expect(plan.expected, '200-599');
    expect(plan.recordSamples, isTrue);
    expect(plan.maxPaths, isNull);
    expect(plan.runKey, 'manual:123456');
  });

  test('manual path probe request falls back without runtime config', () {
    final plan = manualPathProbeRequestPlan(
      runtimeConfig: null,
      probeUrl: '',
      startedAtMicros: 7,
    );

    expect(plan.url, '');
    expect(plan.timeoutMs, defaultProbeTimeoutMs);
    expect(plan.expected, 'auto');
    expect(plan.recordSamples, isTrue);
    expect(plan.runKey, 'manual:7');
  });

  test('startup self-test request clamps timeout and limits paths', () {
    final plan = startupSelfTestProbeRequestPlan(
      runtimeConfig: _runtimeConfig(
        timeoutMs: 30000,
        expected: '204',
      ),
      probeUrl: ' https://cp.cloudflare.com/generate_204 ',
      maxPaths: 3,
    );

    expect(plan.url, 'https://cp.cloudflare.com/generate_204');
    expect(plan.timeoutMs, defaultStartupSelfTestTimeoutMs);
    expect(plan.expected, '204');
    expect(plan.recordSamples, isFalse);
    expect(plan.maxPaths, 3);
    expect(plan.runKey, isNull);
  });

  test('path probe apply update preserves workspace context', () {
    final owner = runtimeEvidenceOwnerFixture();
    final current = ProfileWorkspaceSnapshot(
      profile: _profile('profile-a'),
      catalog: null,
      runtimeConfig: _runtimeConfig(timeoutMs: 5000, expected: 'auto'),
      compiledPreview: CompiledProfilePreview(
        hash: 'preview-a',
        config: '{}',
        warnings: [],
        runtimeRules: [],
      ),
      pathProbeResult: pathProbeResultFixtureForOwner(
        owner,
        url: 'https://old.example',
      ),
    );
    final result = pathProbeResultFixtureForOwner(
      owner,
      url: 'https://new.example',
    );
    final runtimeConfig = _runtimeConfig(timeoutMs: 7000, expected: '200-599');

    final update = pathProbeApplyUpdate(
      profileId: 'profile-a',
      startStateVersion: current.runtimeConfig!.stateVersion,
      result: result,
      runtimeConfig: runtimeConfig,
      expectedOwner: owner,
    );
    final workspace = update.applyTo(current, currentOwner: owner);

    expect(workspace.profile, same(current.profile));
    expect(workspace.runtimeConfig, same(runtimeConfig));
    expect(workspace.compiledPreview, same(current.compiledPreview));
    expect(workspace.pathProbeResult, same(result));
  });

  test('path probe apply discards a response for another owner', () {
    final owner = runtimeEvidenceOwnerFixture();
    final current = ProfileWorkspaceSnapshot(
      profile: _profile('profile-a'),
      catalog: null,
      runtimeConfig: _runtimeConfig(timeoutMs: 5000, expected: 'auto'),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );

    final update = pathProbeApplyUpdate(
      profileId: 'profile-a',
      startStateVersion: current.runtimeConfig!.stateVersion,
      result: pathProbeResultFixtureForOwner(
        runtimeEvidenceOwnerFixture(profileId: 'profile-b'),
        url: 'https://probe.example',
      ),
      runtimeConfig: _runtimeConfig(
        timeoutMs: 5000,
        expected: 'auto',
      ),
      expectedOwner: owner,
    );
    final workspace = update.applyTo(current, currentOwner: owner);

    expect(workspace.pathProbeResult, isNull);
  });

  test('an in-flight probe cannot restore results across a selector revision',
      () {
    final owner = runtimeEvidenceOwnerFixture();
    final original = _runtimeConfig(timeoutMs: 5000, expected: 'auto')
        .copyWith(configurationRevision: 'sha256:unchanged');
    final current = ProfileWorkspaceSnapshot(
      profile: _profile('profile-a'),
      catalog: null,
      runtimeConfig: original.copyWith(
        selectorOverrides: SelectorGroupOverridesView(
            controlRevision: BigInt.one,
            selections: const {'Gateway': 'Edge West'}),
      ),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );
    final update = pathProbeApplyUpdate(
        profileId: 'profile-a',
        startStateVersion: original.stateVersion,
        runtimeConfig: original,
        result: pathProbeResultFixtureForOwner(owner),
        expectedOwner: owner);
    expect(update.applyTo(current, currentOwner: owner), same(current));
  });
}

RuntimeConfigView _runtimeConfig({
  required int timeoutMs,
  required String expected,
}) {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'runtime_policy': {
      'enabled': true,
      'probe_timeout_ms': timeoutMs,
      'probe_expected': expected,
    },
  });
}

ProfileView _profile(String id) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': 'hash-$id',
  });
}
