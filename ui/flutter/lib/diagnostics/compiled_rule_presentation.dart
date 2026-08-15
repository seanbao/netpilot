import '../bridge/models.dart';
import 'rule_explanation.dart';

class CompiledRuntimeRulePresentation {
  const CompiledRuntimeRulePresentation({
    required this.rule,
    required this.layer,
    required this.rollback,
    this.sourceOverlay,
    this.sourceCache,
    this.sourceIsStale = false,
  });

  final CompiledRuntimeRuleView rule;
  final RuleExplanationLayer layer;
  final RuleExplanationRollback rollback;
  final RuleOverlayView? sourceOverlay;
  final DecisionCacheView? sourceCache;
  final bool sourceIsStale;

  bool get hasSourceAction => sourceOverlay != null || sourceCache != null;
}

CompiledRuntimeRulePresentation compiledRuntimeRulePresentation({
  required CompiledRuntimeRuleView rule,
  RuntimeConfigView? runtimeConfig,
}) {
  final layer = compiledRuntimeRuleLayer(rule);
  final rollback = compiledRuntimeRuleRollback(rule);
  final sourceOverlay = _sourceOverlay(runtimeConfig, rule, layer);
  final sourceCache = _sourceCache(runtimeConfig, rule, layer);
  return CompiledRuntimeRulePresentation(
    rule: rule,
    layer: layer,
    rollback: rollback,
    sourceOverlay: sourceOverlay,
    sourceCache: sourceCache,
    sourceIsStale: _sourceIsStale(
      runtimeConfig: runtimeConfig,
      rule: rule,
      rollback: rollback,
      sourceOverlay: sourceOverlay,
      sourceCache: sourceCache,
    ),
  );
}

RuleOverlayView? _sourceOverlay(
  RuntimeConfigView? config,
  CompiledRuntimeRuleView rule,
  RuleExplanationLayer layer,
) {
  if (config == null || rule.sourceId.isEmpty) {
    return null;
  }
  if (layer != RuleExplanationLayer.fixedOverlay &&
      layer != RuleExplanationLayer.ruleOverlay) {
    return null;
  }
  for (final overlay in config.ruleOverlays) {
    if (overlay.id == rule.sourceId) {
      return overlay;
    }
  }
  return null;
}

DecisionCacheView? _sourceCache(
  RuntimeConfigView? config,
  CompiledRuntimeRuleView rule,
  RuleExplanationLayer layer,
) {
  if (config == null || rule.sourceId.isEmpty) {
    return null;
  }
  if (layer != RuleExplanationLayer.decisionCache) {
    return null;
  }
  for (final cache in config.decisionCache) {
    if (cache.id == rule.sourceId) {
      return cache;
    }
  }
  return null;
}

bool _sourceIsStale({
  required RuntimeConfigView? runtimeConfig,
  required CompiledRuntimeRuleView rule,
  required RuleExplanationRollback rollback,
  required RuleOverlayView? sourceOverlay,
  required DecisionCacheView? sourceCache,
}) {
  if (runtimeConfig == null || rule.sourceId.isEmpty) {
    return false;
  }
  if (sourceOverlay != null || sourceCache != null) {
    return false;
  }
  return rollback == RuleExplanationRollback.editRule ||
      rollback == RuleExplanationRollback.clearCache;
}
