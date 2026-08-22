import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_overview.dart';

void main() {
  test('summarizes runtime policy and counts', () {
    final overview = runtimeOverview(
      config: runtimeConfig(
        policyEnabled: true,
        strategy: 'latency_first',
        cacheTtlSeconds: 3600,
        candidatePaths: [
          PathRefView(type: 'direct', name: ''),
          PathRefView(type: 'selector', name: 'Proxy'),
        ],
        ruleOverlays: [ruleOverlay()],
        decisionCache: [decisionCache()],
      ),
      smartRouting: true,
    );

    expect(overview.strategy, 'latency_first');
    expect(overview.importedStaticRulesEnabled, isTrue);
    expect(overview.dynamicRulesEnabled, isTrue);
    expect(overview.learningEnabled, isTrue);
    expect(overview.effectiveLearningEnabled, isTrue);
    expect(overview.netpilotOverrideEnabled, isTrue);
    expect(overview.ruleOverlayCount, 1);
    expect(overview.decisionCacheCount, 1);
    expect(overview.cacheTtlSeconds, 3600);
    expect(overview.candidatePathCount, 2);
  });

  test('keeps path-learning records out of executable layers', () {
    final overview = runtimeOverview(
      config: runtimeConfig(
        policyEnabled: true,
        decisionCache: [decisionCache()],
      ),
      smartRouting: true,
    );

    expect(overview.layers.map((layer) => layer.order), [1, 2, 3, 4, 5]);
    expect(overview.layers.map((layer) => layer.key), [
      EffectiveLayerKey.fixedRuleOverlays,
      EffectiveLayerKey.candidateRuleOverlays,
      EffectiveLayerKey.importedStaticRules,
      EffectiveLayerKey.runtimeRoutePlan,
      EffectiveLayerKey.engineDefaults,
    ]);
    expect(overview.layers.map((layer) => layer.status), [
      EffectiveLayerStatus.empty,
      EffectiveLayerStatus.empty,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
    ]);
  });

  test('marks runtime layers empty while override is enabled', () {
    final overview = runtimeOverview(
      config: runtimeConfig(policyEnabled: true),
      smartRouting: true,
    );

    expect(overview.layers.map((layer) => layer.status), [
      EffectiveLayerStatus.empty,
      EffectiveLayerStatus.empty,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
    ]);
  });

  test('keeps manual rules active when automatic learning is disabled', () {
    final overview = runtimeOverview(
      config: runtimeConfig(
        policyEnabled: false,
        ruleOverlays: [ruleOverlay()],
        decisionCache: [decisionCache()],
      ),
      smartRouting: true,
    );

    expect(overview.dynamicRulesEnabled, isTrue);
    expect(overview.learningEnabled, isFalse);
    expect(overview.effectiveLearningEnabled, isFalse);
    expect(overview.netpilotOverrideEnabled, isFalse);
    expect(overview.decisionCacheCount, 1);
    expect(overview.layers.map((layer) => layer.status), [
      EffectiveLayerStatus.empty,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
    ]);
  });

  test('disables runtime layers when outer override is disabled', () {
    final overview = runtimeOverview(
      config: runtimeConfig(
        policyEnabled: true,
        decisionCache: [decisionCache()],
      ),
      smartRouting: false,
    );

    expect(overview.importedStaticRulesEnabled, isTrue);
    expect(overview.dynamicRulesEnabled, isFalse);
    expect(overview.learningEnabled, isTrue);
    expect(overview.effectiveLearningEnabled, isFalse);
    expect(overview.netpilotOverrideEnabled, isFalse);
    expect(overview.layers.map((layer) => layer.status), [
      EffectiveLayerStatus.disabled,
      EffectiveLayerStatus.disabled,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.disabled,
      EffectiveLayerStatus.enabled,
    ]);
  });
}

RuntimeConfigView runtimeConfig({
  bool policyEnabled = true,
  String strategy = 'balanced',
  int cacheTtlSeconds = 604800,
  List<PathRefView> candidatePaths = const [],
  List<RuleOverlayView> ruleOverlays = const [],
  List<DecisionCacheView> decisionCache = const [],
}) {
  return RuntimeConfigView(
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: policyEnabled,
      candidatePaths: candidatePaths,
      strategy: strategy,
      logLevel: 'error',
      cacheTtlSeconds: cacheTtlSeconds,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: candidatePaths,
    ruleOverlays: ruleOverlays,
    decisionCache: decisionCache,
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}

RuleOverlayView ruleOverlay() {
  return RuleOverlayView(
    id: 'rule-1',
    enabled: true,
    kind: 'DOMAIN',
    value: 'example.com',
    strategy: 'manual_order',
    cacheTtlSeconds: 604800,
    candidatePaths: [PathRefView(type: 'selector', name: 'Proxy')],
    fixedPath: null,
  );
}

DecisionCacheView decisionCache() {
  return DecisionCacheView(
    matchKind: 'DOMAIN',
    matchValue: 'example.com',
    selectedPath: PathRefView(type: 'selector', name: 'Proxy'),
    strategy: 'manual_order',
    reason: 'sample_success',
    source: 'runtime',
    sampleCount: 2,
    lastSampleAt: 1000,
    confidence: 0.9,
    latencyMs: 120,
    throughputBps: 1024,
    successRate: 1,
    expiresAt: 2000,
  );
}
