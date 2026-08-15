import '../bridge/models.dart';

enum RuntimeChangeActionType {
  none,
  restorePolicy,
  restoreRule,
  deleteCreatedRule,
  restoreDecisionCache,
  clearCacheEntry,
  clearAllDecisionCache,
  editRule,
}

class RuntimeChangeActionPlan {
  const RuntimeChangeActionPlan({
    required this.type,
    required this.rollbackAction,
  });

  final RuntimeChangeActionType type;
  final String rollbackAction;

  bool get hasDirectAction => type != RuntimeChangeActionType.none;
}

RuntimeChangeActionPlan planRuntimeChangeAction({
  required RuntimeChangeView change,
  required RuleOverlayView? currentRule,
  required DecisionCacheView? currentCache,
  required bool canClearAllDecisionCache,
}) {
  final rollbackAction = change.rollbackAction;
  if (change.previousRuntimePolicy != null) {
    return RuntimeChangeActionPlan(
      type: RuntimeChangeActionType.restorePolicy,
      rollbackAction: rollbackAction,
    );
  }
  if (change.previousRuleOverlay != null) {
    return RuntimeChangeActionPlan(
      type: RuntimeChangeActionType.restoreRule,
      rollbackAction: rollbackAction,
    );
  }
  if (change.kind == 'rule_overlay' &&
      change.action == 'create' &&
      currentRule != null) {
    return RuntimeChangeActionPlan(
      type: RuntimeChangeActionType.deleteCreatedRule,
      rollbackAction: rollbackAction,
    );
  }
  if (change.previousDecisionCache != null) {
    return RuntimeChangeActionPlan(
      type: RuntimeChangeActionType.restoreDecisionCache,
      rollbackAction: rollbackAction,
    );
  }
  if (currentCache != null) {
    return RuntimeChangeActionPlan(
      type: RuntimeChangeActionType.clearCacheEntry,
      rollbackAction: rollbackAction,
    );
  }
  if (canClearAllDecisionCache &&
      change.kind == 'decision_cache' &&
      change.action == 'clear_all') {
    return RuntimeChangeActionPlan(
      type: RuntimeChangeActionType.clearAllDecisionCache,
      rollbackAction: rollbackAction,
    );
  }
  if (currentRule != null) {
    return RuntimeChangeActionPlan(
      type: RuntimeChangeActionType.editRule,
      rollbackAction: rollbackAction,
    );
  }
  return RuntimeChangeActionPlan(
    type: RuntimeChangeActionType.none,
    rollbackAction: rollbackAction,
  );
}
