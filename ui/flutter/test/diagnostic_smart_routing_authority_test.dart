import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_smart_routing_authority.dart';

void main() {
  test('adopted Core routing policy overrides retired Host preference', () {
    final runtime = _runtimeConfig(dynamicRulesEnabled: false);

    final authority = diagnosticSmartRoutingAuthority(
      runtimeConfig: runtime,
      hostPreference: true,
      frozenUiValue: true,
    );

    expect(authority.enabled, isFalse);
    expect(authority.source, 'core_routing_policy');
  });

  test('legacy capture falls back through Host preference then UI snapshot',
      () {
    final host = diagnosticSmartRoutingAuthority(
      runtimeConfig: null,
      hostPreference: false,
      frozenUiValue: true,
    );
    final ui = diagnosticSmartRoutingAuthority(
      runtimeConfig: null,
      hostPreference: null,
      frozenUiValue: true,
    );

    expect(host.enabled, isFalse);
    expect(host.source, 'host_preferences');
    expect(ui.enabled, isTrue);
    expect(ui.source, 'frozen_ui_snapshot');
  });
}

RuntimeConfigView _runtimeConfig({required bool dynamicRulesEnabled}) {
  final direct = PathRefView(type: 'direct', name: '');
  final policy = RuntimePolicyView(
    enabled: true,
    candidatePaths: [direct],
    strategy: 'balanced',
    logLevel: 'error',
    cacheTtlSeconds: 604800,
    suspectThreshold: 2,
    probeTimeoutMs: 5000,
    probeExpected: 'auto',
    bandwidthBytes: 512 * 1024,
  );
  return RuntimeConfigView(
    profileId: 'profile-a',
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: policy,
    routingPolicy: RoutingPolicyBundleView(
      profileId: 'profile-a',
      mode: RoutingPolicyModeView.custom,
      runtimePolicy: policy,
      dynamicRulesEnabled: dynamicRulesEnabled,
      policySha256:
          'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      resolvedProfileContentSha256:
          'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    ),
    availablePaths: [direct],
    ruleOverlays: const [],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}
