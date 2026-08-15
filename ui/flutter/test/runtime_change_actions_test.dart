import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/runtime_change_actions.dart';

void main() {
  test('restores previous runtime policy before current source actions', () {
    final plan = planRuntimeChangeAction(
      change: _change(
        kind: 'runtime_policy',
        action: 'update',
        rollbackAction: 'restore_policy',
        previousRuntimePolicy: _policy(),
      ),
      currentRule: _rule(),
      currentCache: _cache(),
      canClearAllDecisionCache: true,
    );

    expect(plan.type, RuntimeChangeActionType.restorePolicy);
    expect(plan.rollbackAction, 'restore_policy');
    expect(plan.hasDirectAction, isTrue);
  });

  test('restores deleted rule snapshot and recreates missing current rule', () {
    final plan = planRuntimeChangeAction(
      change: _change(
        kind: 'rule_overlay',
        action: 'delete',
        rollbackAction: 'restore_rule',
        previousRuleOverlay: _rule(id: 'deleted-rule'),
      ),
      currentRule: null,
      currentCache: null,
      canClearAllDecisionCache: false,
    );

    expect(plan.type, RuntimeChangeActionType.restoreRule);
  });

  test('deletes a created rule when the current rule still exists', () {
    final plan = planRuntimeChangeAction(
      change: _change(
        kind: 'rule_overlay',
        action: 'create',
        rollbackAction: 'delete_rule',
      ),
      currentRule: _rule(),
      currentCache: null,
      canClearAllDecisionCache: false,
    );

    expect(plan.type, RuntimeChangeActionType.deleteCreatedRule);
  });

  test('restores decision cache snapshot before clearing current cache', () {
    final plan = planRuntimeChangeAction(
      change: _change(
        kind: 'decision_cache',
        action: 'clear_match',
        rollbackAction: 'restore_cache',
        previousDecisionCache: _cache(),
      ),
      currentRule: null,
      currentCache: _cache(id: 'new-cache'),
      canClearAllDecisionCache: true,
    );

    expect(plan.type, RuntimeChangeActionType.restoreDecisionCache);
  });

  test('clears the current matching decision cache when no snapshot exists',
      () {
    final plan = planRuntimeChangeAction(
      change: _change(
        kind: 'decision_cache',
        action: 'learn',
        rollbackAction: 'clear_cache',
      ),
      currentRule: null,
      currentCache: _cache(),
      canClearAllDecisionCache: false,
    );

    expect(plan.type, RuntimeChangeActionType.clearCacheEntry);
  });

  test('clears all decision cache only for clear-all changes', () {
    final plan = planRuntimeChangeAction(
      change: _change(
        kind: 'decision_cache',
        action: 'clear_all',
        rollbackAction: 'clear_all_cache',
      ),
      currentRule: null,
      currentCache: null,
      canClearAllDecisionCache: true,
    );

    expect(plan.type, RuntimeChangeActionType.clearAllDecisionCache);
  });

  test('edits current rule as the fallback source action', () {
    final plan = planRuntimeChangeAction(
      change: _change(
        kind: 'rule_overlay',
        action: 'update',
        rollbackAction: 'edit_rule',
      ),
      currentRule: _rule(),
      currentCache: null,
      canClearAllDecisionCache: false,
    );

    expect(plan.type, RuntimeChangeActionType.editRule);
  });

  test('returns no action when neither snapshot nor current source exists', () {
    final plan = planRuntimeChangeAction(
      change: _change(
        kind: 'rule_overlay',
        action: 'delete',
        rollbackAction: 'restore_rule',
      ),
      currentRule: null,
      currentCache: null,
      canClearAllDecisionCache: false,
    );

    expect(plan.type, RuntimeChangeActionType.none);
    expect(plan.hasDirectAction, isFalse);
  });
}

RuntimeChangeView _change({
  required String kind,
  required String action,
  required String rollbackAction,
  RuntimePolicyView? previousRuntimePolicy,
  RuleOverlayView? previousRuleOverlay,
  DecisionCacheView? previousDecisionCache,
}) {
  return RuntimeChangeView(
    id: 'change-1',
    kind: kind,
    action: action,
    targetId: 'target-1',
    matchKind: 'DOMAIN',
    matchValue: 'api.example.com',
    selectedPath: 'Proxy',
    summary: 'changed',
    rollbackAction: rollbackAction,
    previousRuntimePolicy: previousRuntimePolicy,
    previousRuleOverlay: previousRuleOverlay,
    previousDecisionCache: previousDecisionCache,
    createdAt: 1700000000,
  );
}

RuntimePolicyView _policy() {
  return RuntimePolicyView(
    enabled: true,
    candidatePaths: [_path(type: 'direct', name: '')],
    strategy: 'manual_order',
    logLevel: 'error',
    cacheTtlSeconds: 604800,
    suspectThreshold: 2,
    probeTimeoutMs: 5000,
    probeExpected: 'auto',
    bandwidthBytes: 512 * 1024,
  );
}

RuleOverlayView _rule({String id = 'rule-1'}) {
  return RuleOverlayView.fromJson({
    'id': id,
    'enabled': true,
    'kind': 'DOMAIN',
    'value': 'api.example.com',
    'strategy': 'balanced',
    'candidate_paths': [_path(type: 'proxy_group', name: 'Proxy').toJson()],
  });
}

DecisionCacheView _cache({String id = 'cache-1'}) {
  return DecisionCacheView.fromJson({
    'id': id,
    'match_kind': 'DOMAIN',
    'match_value': 'api.example.com',
    'selected_path': {'type': 'proxy_group', 'name': 'Proxy'},
    'strategy': 'latency_first',
    'reason': 'lowest latency',
    'source': 'runtime',
    'sample_count': 3,
    'last_sample_at': 1700000000,
    'confidence': 0.75,
    'latency_ms': 123,
    'success_rate': 0.8,
  });
}

PathRefView _path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}
