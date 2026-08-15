import '../bridge/models.dart';
import 'effective_rule_stack.dart';

export 'effective_rule_stack.dart';

class RuntimeOverview {
  const RuntimeOverview({
    required this.strategy,
    required this.importedStaticRulesEnabled,
    required this.dynamicRulesEnabled,
    required this.learningEnabled,
    required this.effectiveLearningEnabled,
    required this.ruleOverlayCount,
    required this.decisionCacheCount,
    required this.cacheTtlSeconds,
    required this.candidatePathCount,
    required this.layers,
  });

  final String strategy;
  final bool importedStaticRulesEnabled;
  final bool dynamicRulesEnabled;
  final bool learningEnabled;
  final bool effectiveLearningEnabled;
  final int ruleOverlayCount;
  final int decisionCacheCount;
  final int cacheTtlSeconds;
  final int candidatePathCount;
  final List<EffectiveLayer> layers;

  /// Compatibility view for presentation code that has not yet split the two
  /// switches. New consumers should use [dynamicRulesEnabled],
  /// [learningEnabled], and [effectiveLearningEnabled] explicitly.
  bool get netpilotOverrideEnabled => effectiveLearningEnabled;
}

RuntimeOverview runtimeOverview({
  required RuntimeConfigView config,
  required bool smartRouting,
}) {
  final policy = config.runtimePolicy;
  final stack = effectiveRuleStack(config: config, smartRouting: smartRouting);
  return RuntimeOverview(
    strategy: policy.strategy,
    importedStaticRulesEnabled: true,
    dynamicRulesEnabled: smartRouting,
    learningEnabled: policy.enabled,
    effectiveLearningEnabled: smartRouting && policy.enabled,
    ruleOverlayCount: config.ruleOverlays.length,
    decisionCacheCount: config.decisionCache.length,
    cacheTtlSeconds: policy.cacheTtlSeconds,
    candidatePathCount: policy.candidatePaths.length,
    layers: stack.layers,
  );
}
