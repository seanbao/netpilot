import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/rule_explanation.dart';

void main() {
  test('fixed overlay takes priority over matching decision cache', () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        ruleOverlays: [
          {
            'id': 'overlay',
            'kind': 'DOMAIN-SUFFIX',
            'value': 'example.com',
            'fixed_path': {'type': 'proxy_group', 'name': 'Proxy'},
          },
        ],
        decisionCache: [
          {
            'match_kind': 'DOMAIN-SUFFIX',
            'match_value': 'example.com',
            'selected_path': {'type': 'direct'},
            'strategy': 'latency_first',
            'reason': 'lowest measured latency',
            'source': 'runtime',
            'last_sample_at': 30,
          },
        ],
      ),
      smartRouting: true,
      query: 'www.example.com',
    );

    expect(explanation.layer, RuleExplanationLayer.fixedOverlay);
    expect(explanation.selectedPath?.label, 'Proxy');
    expect(explanation.reason, 'manually fixed path');
    expect(explanation.rollback, RuleExplanationRollback.editRule);
    expect(explanation.ruleOverlay?.id, 'overlay');
    expect(explanation.decisionCache, isNull);
  });

  test('path learning never overrides the candidate RuleConstraint', () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        ruleOverlays: [
          {
            'id': 'candidate',
            'kind': 'DOMAIN-SUFFIX',
            'value': 'example.com',
            'candidate_paths': [
              {'type': 'proxy_group', 'name': 'Proxy'},
            ],
          },
        ],
        decisionCache: [
          {
            'match_kind': 'DOMAIN-SUFFIX',
            'match_value': 'example.com',
            'selected_path': {'type': 'direct'},
            'strategy': 'latency_first',
            'reason': 'lowest measured latency',
            'source': 'runtime',
            'last_sample_at': 30,
          },
        ],
      ),
      smartRouting: true,
      query: 'www.example.com',
    );

    expect(explanation.layer, RuleExplanationLayer.ruleOverlay);
    expect(explanation.selectedPath, isNull);
    expect(explanation.candidatePaths.single.label, 'Proxy');
    expect(explanation.rollback, RuleExplanationRollback.editRule);
    expect(explanation.decisionCache, isNull);
    expect(explanation.ruleOverlay?.id, 'candidate');
  });

  test('fixed overlay stays active when automatic learning is disabled', () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        runtimePolicy: const {
          'enabled': false,
          'candidate_paths': [
            {'type': 'direct'},
          ],
        },
        ruleOverlays: const [
          {
            'id': 'fixed',
            'kind': 'DOMAIN',
            'value': 'api.example.com',
            'fixed_path': {'type': 'proxy_group', 'name': 'Proxy'},
          },
        ],
        decisionCache: const [
          {
            'match_kind': 'DOMAIN',
            'match_value': 'api.example.com',
            'selected_path': {'type': 'direct'},
          },
        ],
      ),
      smartRouting: true,
      query: 'api.example.com',
    );

    expect(explanation.layer, RuleExplanationLayer.fixedOverlay);
    expect(explanation.selectedPath?.label, 'Proxy');
    expect(explanation.decisionCache, isNull);
  });

  test('candidate overlay stays active while disabled learning ignores cache',
      () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        runtimePolicy: const {
          'enabled': false,
          'candidate_paths': [
            {'type': 'direct'},
          ],
        },
        ruleOverlays: const [
          {
            'id': 'candidate',
            'kind': 'DOMAIN-SUFFIX',
            'value': 'example.com',
            'candidate_paths': [
              {'type': 'proxy_group', 'name': 'Proxy'},
            ],
          },
        ],
        decisionCache: const [
          {
            'match_kind': 'DOMAIN-SUFFIX',
            'match_value': 'example.com',
            'selected_path': {'type': 'direct'},
          },
        ],
      ),
      smartRouting: true,
      query: 'www.example.com',
    );

    expect(explanation.layer, RuleExplanationLayer.ruleOverlay);
    expect(explanation.selectedPath, isNull);
    expect(explanation.decisionCache, isNull);
  });

  test('disabled learning skips the global runtime policy', () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        runtimePolicy: const {
          'enabled': false,
          'candidate_paths': [
            {'type': 'proxy_group', 'name': 'Auto'},
          ],
        },
      ),
      smartRouting: true,
      query: 'unknown.example.com',
    );

    expect(explanation.layer, RuleExplanationLayer.availablePaths);
    expect(explanation.selectedPath?.label, 'DIRECT');
    expect(explanation.source, 'available_paths');
  });

  test('fixed overlay explains manually selected path', () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        ruleOverlays: [
          {
            'id': 'fixed',
            'kind': 'DOMAIN',
            'value': 'api.example.com',
            'strategy': 'balanced',
            'fixed_path': {'type': 'proxy_group', 'name': 'Proxy'},
          },
        ],
      ),
      smartRouting: true,
      query: 'https://api.example.com/v1',
    );

    expect(explanation.layer, RuleExplanationLayer.fixedOverlay);
    expect(explanation.matchKind, 'DOMAIN');
    expect(explanation.selectedPath?.label, 'Proxy');
    expect(explanation.source, 'rule_overlay_fixed');
    expect(explanation.rollback, RuleExplanationRollback.editRule);
    expect(explanation.ruleOverlay?.id, 'fixed');
    expect(explanation.decisionCache, isNull);
  });

  test('candidate overlay exposes scope without inventing a current primary',
      () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        ruleOverlays: [
          {
            'id': 'candidate',
            'kind': 'DOMAIN-KEYWORD',
            'value': 'google',
            'strategy': 'manual_order',
            'candidate_paths': [
              {'type': 'proxy_group', 'name': 'Proxy'},
              {'type': 'direct'},
            ],
          },
        ],
      ),
      smartRouting: true,
      query: 'play.google.com',
    );

    expect(explanation.layer, RuleExplanationLayer.ruleOverlay);
    expect(explanation.selectedPath, isNull);
    expect(explanation.candidatePaths.map((path) => path.label), [
      'Proxy',
      'DIRECT',
    ]);
    expect(explanation.strategy, 'manual_order');
  });

  test(
      'static observation explains imported YAML when no runtime override wins',
      () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        runtimePolicy: {
          'enabled': true,
          'candidate_paths': const [],
        },
      ),
      smartRouting: true,
      query: 'qq.com',
      observations: [
        _observation(
          host: 'szextshort.weixin.qq.com',
          rule: 'DOMAIN-SUFFIX qq.com',
          outbound: 'DIRECT',
          outboundType: 'direct',
        ),
      ],
    );

    expect(explanation.layer, RuleExplanationLayer.importedStaticRule);
    expect(explanation.matchKind, 'DOMAIN-SUFFIX');
    expect(explanation.matchValue, 'qq.com');
    expect(explanation.selectedPath?.label, 'DIRECT');
    expect(explanation.rollback, RuleExplanationRollback.addRule);
  });

  test('disabled override keeps explanation on imported static routing', () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        decisionCache: [
          {
            'match_kind': 'DOMAIN-SUFFIX',
            'match_value': 'example.com',
            'selected_path': {'type': 'proxy_group', 'name': 'Proxy'},
          },
        ],
      ),
      smartRouting: false,
      query: 'example.com',
    );

    expect(explanation.layer, RuleExplanationLayer.disabled);
    expect(explanation.selectedPath, isNull);
    expect(explanation.reason, 'dynamic rules disabled');
    expect(explanation.rollback, RuleExplanationRollback.addRule);
  });

  for (final enabled in [true, false]) {
    test(
        'configured exit stays separate from a changed route (enabled=$enabled)',
        () {
      RuleExplanation explain(String? original, String actual) =>
          explainRoutingForQuery(
              config: _runtimeConfig(),
              smartRouting: enabled,
              query: 'example.org',
              observations: [
                RuntimeObservationView.fromJson({
                  'host': 'example.org',
                  'rule': 'DomainSuffix,example.org',
                  'outbound': actual,
                  'outbound_type': actual == 'DIRECT' ? 'direct' : 'proxy',
                  'chain': [actual],
                  'route_source': 'netpilot',
                  'route_change_reason': 'fallback',
                  if (original != null) 'route_original_adapter': original,
                  'route_original_leaf': 'old-node',
                }),
              ]);
      final changed = explain('Review', 'DIRECT');
      expect(changed.selectedPath?.label, 'Review');
      expect(changed.matchKind, 'DOMAIN-SUFFIX');
      expect(changed.matchValue, 'example.org');
      expect(explain('DIRECT', 'Review').selectedPath?.type, 'direct');
      expect(explain(null, 'DIRECT').selectedPath, isNull);
    });
  }

  test('native rule payload retains embedded spaces and delimiters', () {
    for (final (raw, kind, value) in [
      ('RuleSet,My Rules,  Group B', 'RULE-SET', 'My Rules,  Group B'),
      ('DOMAIN-KEYWORD  foo  bar', 'DOMAIN-KEYWORD', 'foo  bar'),
      ('IPCIDR,2001:db8::/32', 'IP-CIDR6', '2001:db8::/32'),
      ('IPCIDR,192.0.2.0/24', 'IP-CIDR', '192.0.2.0/24'),
      ('Match', 'MATCH', ''),
    ]) {
      final result = explainRoutingForQuery(
        config: _runtimeConfig(),
        smartRouting: true,
        query: 'example.org',
        observations: [
          _observation(
              host: 'example.org',
              rule: raw,
              outbound: 'Review',
              outboundType: 'proxy'),
        ],
      );
      expect((result.matchKind, result.matchValue), (kind, value));
      expect(result.selectedPath?.label, 'Review');
    }
  });

  test('runtime policy is the fallback when no cache, overlay, or static rule',
      () {
    final explanation = explainRoutingForQuery(
      config: _runtimeConfig(
        runtimePolicy: {
          'enabled': true,
          'strategy': 'manual_order',
          'candidate_paths': [
            {'type': 'direct'},
            {'type': 'proxy_group', 'name': 'Proxy'},
          ],
        },
      ),
      smartRouting: true,
      query: 'unknown.example.com',
    );

    expect(explanation.layer, RuleExplanationLayer.runtimePolicy);
    expect(explanation.selectedPath, isNull);
    expect(explanation.candidatePaths.map((path) => path.label), [
      'DIRECT',
      'Proxy',
    ]);
    expect(explanation.rollback, RuleExplanationRollback.none);
  });

  test('ip cidr overlay matches IPv4 and IPv6 targets conservatively', () {
    final ipv4 = explainRoutingForQuery(
      config: _runtimeConfig(
        ruleOverlays: [
          {
            'id': 'ipv4',
            'kind': 'IP-CIDR',
            'value': '203.0.113.0/24',
            'fixed_path': {'type': 'direct'},
          },
        ],
      ),
      smartRouting: true,
      query: '203.0.113.42',
    );
    final ipv6 = explainRoutingForQuery(
      config: _runtimeConfig(
        ruleOverlays: [
          {
            'id': 'ipv6',
            'kind': 'IP-CIDR6',
            'value': '2001:db8::/32',
            'fixed_path': {'type': 'proxy_group', 'name': 'Proxy'},
          },
        ],
      ),
      smartRouting: true,
      query: '[2001:db8::8]',
    );

    expect(ipv4.layer, RuleExplanationLayer.fixedOverlay);
    expect(ipv4.selectedPath?.label, 'DIRECT');
    expect(ipv6.layer, RuleExplanationLayer.fixedOverlay);
    expect(ipv6.selectedPath?.label, 'Proxy');
  });

  test('compiled runtime rules expose explanation metadata', () {
    final fixed = CompiledRuntimeRuleView(
      source: 'fixed_overlay',
      sourceId: 'fixed-overlay-1',
      matchKind: 'DOMAIN',
      matchValue: 'fixed.example.com',
      path: PathRefView(type: 'proxy_group', name: 'Proxy'),
      reason: 'manually fixed path',
    );
    final cache = CompiledRuntimeRuleView(
      source: 'decision_cache',
      sourceId: 'cache-1',
      matchKind: 'DOMAIN-SUFFIX',
      matchValue: 'example.com',
      path: PathRefView(type: 'direct', name: ''),
      reason: 'lowest measured latency',
    );
    final primary = CompiledRuntimeRuleView(
      source: 'overlay_primary',
      sourceId: 'overlay-1',
      matchKind: 'MATCH',
      matchValue: '',
      path: PathRefView(type: 'proxy_group', name: 'Auto'),
      reason: 'first candidate before runtime metrics',
    );

    expect(compiledRuntimeRuleLayer(fixed), RuleExplanationLayer.fixedOverlay);
    expect(
        compiledRuntimeRuleRollback(fixed), RuleExplanationRollback.editRule);
    expect(ruleExplanationLayerKey(compiledRuntimeRuleLayer(cache)),
        'decision_cache');
    expect(
      ruleExplanationRollbackKey(compiledRuntimeRuleRollback(cache)),
      'clear_cache',
    );
    expect(compiledRuntimeRuleLayer(primary), RuleExplanationLayer.ruleOverlay);
    expect(
      compiledRuntimeRuleRollback(primary),
      RuleExplanationRollback.editRule,
    );
  });
}

RuntimeConfigView _runtimeConfig({
  List<Map<String, dynamic>> ruleOverlays = const [],
  List<Map<String, dynamic>> decisionCache = const [],
  Map<String, dynamic> runtimePolicy = const {
    'enabled': true,
    'strategy': 'balanced',
    'candidate_paths': [
      {'type': 'proxy_group', 'name': 'Auto'},
    ],
  },
}) {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'runtime_policy': runtimePolicy,
    'available_paths': const [
      {'type': 'direct'},
      {'type': 'proxy_group', 'name': 'Proxy'},
      {'type': 'proxy_group', 'name': 'Auto'},
    ],
    'rule_overlays': ruleOverlays,
    'decision_cache': decisionCache,
  });
}

RuntimeObservationView _observation({
  required String host,
  required String rule,
  required String outbound,
  required String outboundType,
}) {
  return RuntimeObservationView.fromJson({
    'state': 'closed',
    'host': host,
    'destination': '$host:443',
    'rule': rule,
    'outbound': outbound,
    'outbound_type': outboundType,
    'chain': [outbound],
    'observed_at': 10,
  });
}
