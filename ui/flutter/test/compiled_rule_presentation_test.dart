import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/compiled_rule_presentation.dart';
import 'package:netpilot/diagnostics/rule_explanation.dart';

void main() {
  test('resolves fixed overlay sources by stable id', () {
    final presentation = compiledRuntimeRulePresentation(
      rule: _compiledRule(sourceId: 'overlay-1'),
      runtimeConfig: _runtimeConfig(),
    );

    expect(presentation.layer, RuleExplanationLayer.fixedOverlay);
    expect(presentation.rollback, RuleExplanationRollback.editRule);
    expect(presentation.sourceOverlay?.id, 'overlay-1');
    expect(presentation.sourceCache, isNull);
    expect(presentation.sourceIsStale, isFalse);
    expect(presentation.hasSourceAction, isTrue);
  });

  test('resolves decision cache sources by stable id', () {
    final presentation = compiledRuntimeRulePresentation(
      rule: _compiledRule(
        source: 'decision_cache',
        sourceId: 'cache-1',
      ),
      runtimeConfig: _runtimeConfig(),
    );

    expect(presentation.layer, RuleExplanationLayer.decisionCache);
    expect(presentation.rollback, RuleExplanationRollback.clearCache);
    expect(presentation.sourceOverlay, isNull);
    expect(presentation.sourceCache?.id, 'cache-1');
    expect(presentation.sourceIsStale, isFalse);
    expect(presentation.hasSourceAction, isTrue);
  });

  test('marks actionable missing sources as stale', () {
    final staleOverlay = compiledRuntimeRulePresentation(
      rule: _compiledRule(sourceId: 'missing-overlay'),
      runtimeConfig: _runtimeConfig(),
    );
    final staleCache = compiledRuntimeRulePresentation(
      rule: _compiledRule(
        source: 'decision_cache',
        sourceId: 'missing-cache',
      ),
      runtimeConfig: _runtimeConfig(),
    );

    expect(staleOverlay.sourceIsStale, isTrue);
    expect(staleOverlay.hasSourceAction, isFalse);
    expect(staleCache.sourceIsStale, isTrue);
    expect(staleCache.hasSourceAction, isFalse);
  });

  test('does not mark unavailable source context as stale', () {
    final presentation = compiledRuntimeRulePresentation(
      rule: _compiledRule(sourceId: 'overlay-1'),
    );

    expect(presentation.sourceOverlay, isNull);
    expect(presentation.sourceCache, isNull);
    expect(presentation.sourceIsStale, isFalse);
    expect(presentation.hasSourceAction, isFalse);
  });

  test('ignores source ids for non-actionable compiled rules', () {
    final presentation = compiledRuntimeRulePresentation(
      rule: _compiledRule(
        source: 'runtime_policy',
        sourceId: 'policy-1',
      ),
      runtimeConfig: _runtimeConfig(),
    );

    expect(presentation.layer, RuleExplanationLayer.runtimePolicy);
    expect(presentation.rollback, RuleExplanationRollback.none);
    expect(presentation.sourceOverlay, isNull);
    expect(presentation.sourceCache, isNull);
    expect(presentation.sourceIsStale, isFalse);
    expect(presentation.hasSourceAction, isFalse);
  });
}

CompiledRuntimeRuleView _compiledRule({
  String source = 'fixed_overlay',
  String sourceId = 'overlay-1',
}) {
  return CompiledRuntimeRuleView(
    source: source,
    sourceId: sourceId,
    matchKind: 'DOMAIN',
    matchValue: 'example.com',
    path: PathRefView(type: 'proxy_group', name: 'Proxy'),
    reason: 'manually fixed path',
  );
}

RuntimeConfigView _runtimeConfig() {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'available_paths': [
      {'type': 'direct'},
      {'type': 'proxy_group', 'name': 'Proxy'},
    ],
    'rule_overlays': [
      {
        'id': 'overlay-1',
        'kind': 'DOMAIN',
        'value': 'example.com',
        'fixed_path': {'type': 'proxy_group', 'name': 'Proxy'},
      },
    ],
    'decision_cache': [
      {
        'id': 'cache-1',
        'match_kind': 'DOMAIN',
        'match_value': 'example.com',
        'selected_path': {'type': 'proxy_group', 'name': 'Proxy'},
      },
    ],
  });
}
