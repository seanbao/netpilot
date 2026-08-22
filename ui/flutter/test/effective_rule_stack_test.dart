import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/effective_rule_stack.dart';
import 'package:netpilot/diagnostics/rule_explanation.dart';

void main() {
  test('builds executable rule order without path-learning records', () {
    final stack = effectiveRuleStack(
      config: runtimeConfig(
        ruleOverlays: [
          fixedOverlay(),
          candidateOverlay(),
          disabledOverlay(),
        ],
        decisionCache: [decisionCache()],
      ),
      smartRouting: true,
    );

    expect(stack.layers.map((layer) => layer.order), [1, 2, 3, 4, 5]);
    expect(stack.layers.map((layer) => layer.key), [
      EffectiveLayerKey.fixedRuleOverlays,
      EffectiveLayerKey.candidateRuleOverlays,
      EffectiveLayerKey.importedStaticRules,
      EffectiveLayerKey.runtimeRoutePlan,
      EffectiveLayerKey.engineDefaults,
    ]);
    expect(stack.layers.map((layer) => layer.status), [
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
    ]);
    expect(stack.layers.map((layer) => layer.recordCount), [1, 1, 0, 1, 0]);
    expect(stack.layers.map((layer) => layer.rollback), [
      RuleExplanationRollback.editRule,
      RuleExplanationRollback.editRule,
      RuleExplanationRollback.addRule,
      RuleExplanationRollback.none,
      RuleExplanationRollback.none,
    ]);
  });

  test('learning state never changes the executable rule stack', () {
    final byOuterToggle = effectiveRuleStack(
      config: runtimeConfig(
        ruleOverlays: [fixedOverlay(), candidateOverlay()],
        decisionCache: [decisionCache()],
      ),
      smartRouting: false,
    );
    final byPolicy = effectiveRuleStack(
      config: runtimeConfig(
        policyEnabled: false,
        ruleOverlays: [fixedOverlay(), candidateOverlay()],
        decisionCache: [decisionCache()],
      ),
      smartRouting: true,
    );

    expect(byOuterToggle.layers.take(2).map((layer) => layer.status), [
      EffectiveLayerStatus.disabled,
      EffectiveLayerStatus.disabled,
    ]);
    expect(byPolicy.layers.take(2).map((layer) => layer.status), [
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.enabled,
    ]);
    expect(byOuterToggle.layers.skip(2).map((layer) => layer.status), [
      EffectiveLayerStatus.enabled,
      EffectiveLayerStatus.disabled,
      EffectiveLayerStatus.enabled,
    ]);
  });

  test('exports stable keys for reports', () {
    expect(effectiveLayerKey(EffectiveLayerKey.fixedRuleOverlays),
        'fixed_rule_overlays');
    expect(effectiveLayerKey(EffectiveLayerKey.candidateRuleOverlays),
        'candidate_rule_overlays');
    expect(effectiveLayerKey(EffectiveLayerKey.runtimeRoutePlan),
        'runtime_route_plan');
    expect(effectiveLayerStatusKey(EffectiveLayerStatus.empty), 'empty');
  });
}

RuntimeConfigView runtimeConfig({
  bool policyEnabled = true,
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
      candidatePaths: [PathRefView(type: 'proxy_group', name: 'Proxy')],
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: [PathRefView(type: 'proxy_group', name: 'Proxy')],
    ruleOverlays: ruleOverlays,
    decisionCache: decisionCache,
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}

RuleOverlayView fixedOverlay() {
  return RuleOverlayView(
    id: 'fixed',
    enabled: true,
    kind: 'DOMAIN',
    value: 'example.com',
    strategy: 'manual_order',
    cacheTtlSeconds: 604800,
    candidatePaths: const [],
    fixedPath: PathRefView(type: 'direct', name: ''),
  );
}

RuleOverlayView candidateOverlay() {
  return RuleOverlayView(
    id: 'candidate',
    enabled: true,
    kind: 'DOMAIN-SUFFIX',
    value: 'example.org',
    strategy: 'balanced',
    cacheTtlSeconds: 604800,
    candidatePaths: [PathRefView(type: 'proxy_group', name: 'Proxy')],
    fixedPath: null,
  );
}

RuleOverlayView disabledOverlay() {
  return RuleOverlayView(
    id: 'disabled',
    enabled: false,
    kind: 'DOMAIN',
    value: 'disabled.example',
    strategy: 'balanced',
    cacheTtlSeconds: 604800,
    candidatePaths: [PathRefView(type: 'proxy_group', name: 'Proxy')],
    fixedPath: null,
  );
}

DecisionCacheView decisionCache() {
  return DecisionCacheView(
    matchKind: 'DOMAIN',
    matchValue: 'example.com',
    selectedPath: PathRefView(type: 'proxy_group', name: 'Proxy'),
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
