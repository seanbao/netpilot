import '../bridge/models.dart';
import 'rule_explanation.dart';

enum EffectiveLayerKey {
  fixedRuleOverlays,
  candidateRuleOverlays,
  importedStaticRules,
  runtimeRoutePlan,
  engineDefaults,
}

enum EffectiveLayerStatus { enabled, disabled, empty }

class EffectiveLayer {
  const EffectiveLayer({
    required this.order,
    required this.key,
    required this.status,
    required this.recordCount,
    required this.rollback,
  });

  final int order;
  final EffectiveLayerKey key;
  final EffectiveLayerStatus status;
  final int recordCount;
  final RuleExplanationRollback rollback;
}

class EffectiveRuleStack {
  const EffectiveRuleStack({required this.layers});

  final List<EffectiveLayer> layers;
}

EffectiveRuleStack effectiveRuleStack({
  required RuntimeConfigView config,
  required bool smartRouting,
}) {
  final dynamicRulesEnabled = smartRouting;
  final fixedOverlayCount = config.ruleOverlays.where(_isFixedOverlay).length;
  final candidateOverlayCount =
      config.ruleOverlays.where(_isCandidateOverlay).length;
  return EffectiveRuleStack(
    layers: [
      EffectiveLayer(
        order: 1,
        key: EffectiveLayerKey.fixedRuleOverlays,
        status: _runtimeLayerStatus(
          dynamicRulesEnabled,
          fixedOverlayCount,
        ),
        recordCount: fixedOverlayCount,
        rollback: RuleExplanationRollback.editRule,
      ),
      EffectiveLayer(
        order: 2,
        key: EffectiveLayerKey.candidateRuleOverlays,
        status: _runtimeLayerStatus(
          dynamicRulesEnabled,
          candidateOverlayCount,
        ),
        recordCount: candidateOverlayCount,
        rollback: RuleExplanationRollback.editRule,
      ),
      const EffectiveLayer(
        order: 3,
        key: EffectiveLayerKey.importedStaticRules,
        status: EffectiveLayerStatus.enabled,
        recordCount: 0,
        rollback: RuleExplanationRollback.addRule,
      ),
      EffectiveLayer(
        order: 4,
        key: EffectiveLayerKey.runtimeRoutePlan,
        status: dynamicRulesEnabled
            ? EffectiveLayerStatus.enabled
            : EffectiveLayerStatus.disabled,
        recordCount: dynamicRulesEnabled ? 1 : 0,
        rollback: RuleExplanationRollback.none,
      ),
      const EffectiveLayer(
        order: 5,
        key: EffectiveLayerKey.engineDefaults,
        status: EffectiveLayerStatus.enabled,
        recordCount: 0,
        rollback: RuleExplanationRollback.none,
      ),
    ],
  );
}

String effectiveLayerKey(EffectiveLayerKey key) {
  return switch (key) {
    EffectiveLayerKey.fixedRuleOverlays => 'fixed_rule_overlays',
    EffectiveLayerKey.candidateRuleOverlays => 'candidate_rule_overlays',
    EffectiveLayerKey.importedStaticRules => 'imported_static_rules',
    EffectiveLayerKey.runtimeRoutePlan => 'runtime_route_plan',
    EffectiveLayerKey.engineDefaults => 'engine_defaults',
  };
}

String effectiveLayerStatusKey(EffectiveLayerStatus status) {
  return switch (status) {
    EffectiveLayerStatus.enabled => 'enabled',
    EffectiveLayerStatus.disabled => 'disabled',
    EffectiveLayerStatus.empty => 'empty',
  };
}

EffectiveLayerStatus _runtimeLayerStatus(bool enabled, int recordCount) {
  if (!enabled) {
    return EffectiveLayerStatus.disabled;
  }
  return recordCount == 0
      ? EffectiveLayerStatus.empty
      : EffectiveLayerStatus.enabled;
}

bool _isFixedOverlay(RuleOverlayView overlay) {
  return overlay.enabled && overlay.fixedPath != null;
}

bool _isCandidateOverlay(RuleOverlayView overlay) {
  return overlay.enabled &&
      overlay.fixedPath == null &&
      overlay.candidatePaths.isNotEmpty;
}
