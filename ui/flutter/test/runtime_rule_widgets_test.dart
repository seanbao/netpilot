import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/runtime_rule_widgets.dart';

void main() {
  testWidgets('RuleOverlayExplanationTile explains fixed path rules',
      (tester) async {
    RuleOverlayDraft? edited;
    RuleOverlayView? reviewed;
    RuleOverlayView? deleted;

    await tester.pumpWidget(
      _wrap(
        RuleOverlayExplanationTile(
          rule: _ruleOverlay(
            fixedPath: _path(type: 'proxy_group', name: 'Proxy'),
          ),
          busy: false,
          onEditRule: (draft) => edited = draft,
          onReviewRule: (rule) => reviewed = rule,
          onDeleteRule: (rule) => deleted = rule,
        ),
      ),
    );

    expect(find.text('域名后缀 example.com'), findsOneWidget);
    expect(find.text('固定路径规则'), findsOneWidget);
    expect(find.text('选择路径'), findsOneWidget);
    expect(find.text('Proxy'), findsWidgets);

    await tester.tap(find.byType(Switch));
    await tester.tap(find.byTooltip('编辑规则'));
    await tester.tap(find.byTooltip('删除规则'));
    await tester.pump();

    expect(edited, isNotNull);
    expect(edited!.enabled, isFalse);
    expect(reviewed?.id, 'rule-1');
    expect(deleted?.id, 'rule-1');
  });

  testWidgets('RuleOverlayExplanationTile explains candidate order',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        RuleOverlayExplanationTile(
          rule: _ruleOverlay(candidatePaths: _paths()),
          busy: false,
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
        ),
      ),
    );

    expect(find.text('NetPilot 规则'), findsOneWidget);
    expect(find.text('候选路径'), findsOneWidget);
    expect(find.text('DIRECT -> Proxy'), findsOneWidget);
    expect(find.text('规则策略'), findsOneWidget);
    expect(find.text('均衡'), findsWidgets);
  });

  testWidgets('DecisionCacheExplanation explains cache and clears entry',
      (tester) async {
    var cleared = false;

    await tester.pumpWidget(
      _wrap(
        DecisionCacheExplanation(
          cache: _decisionCache(),
          busy: false,
          onClear: () => cleared = true,
        ),
      ),
    );

    expect(find.text('精确域名 api.example.com'), findsOneWidget);
    expect(find.text('路径学习记录'), findsOneWidget);
    expect(find.text('选择路径'), findsOneWidget);
    expect(find.text('Proxy'), findsOneWidget);
    expect(find.text('123 ms'), findsOneWidget);

    await tester.tap(find.byTooltip('清除此学习记录'));
    await tester.pump();

    expect(cleared, isTrue);
  });

  testWidgets('RuntimeChangeHistoryPanel exposes current source actions',
      (tester) async {
    RuleOverlayDraft? edited;
    DecisionCacheView? cleared;

    await tester.pumpWidget(
      _wrap(
        RuntimeChangeHistoryPanel(
          changes: [
            RuntimeChangeView(
              id: 'change-rule',
              kind: 'rule_overlay',
              action: 'update',
              targetId: 'rule-1',
              matchKind: 'DOMAIN-SUFFIX',
              matchValue: 'example.com',
              selectedPath: '',
              summary: 'enabled=true',
              rollbackAction: 'edit_rule',
              createdAt: 1700000000,
            ),
            RuntimeChangeView(
              id: 'change-cache',
              kind: 'decision_cache',
              action: 'learn',
              targetId: 'cache-1',
              matchKind: 'DOMAIN',
              matchValue: 'api.example.com',
              selectedPath: 'Proxy',
              summary: 'selected_path=Proxy',
              rollbackAction: 'clear_cache',
              createdAt: 1700000010,
            ),
            RuntimeChangeView(
              id: 'change-old',
              kind: 'rule_overlay',
              action: 'delete',
              targetId: 'missing-rule',
              matchKind: 'DOMAIN',
              matchValue: 'old.example.com',
              selectedPath: '',
              summary: 'removed',
              rollbackAction: 'recreate_rule',
              createdAt: 1700000020,
            ),
          ],
          ruleOverlays: [_ruleOverlay()],
          decisionCache: [_decisionCache()],
          busy: false,
          onPolicyChanged: (_) {},
          onAddRule: (_) {},
          onEditRule: (draft) => edited = draft,
          onDeleteRule: (_) {},
          onClearCache: () {},
          onClearCacheEntry: (cache) => cleared = cache,
          onRestoreDecisionCache: (_) {},
        ),
      ),
    );

    expect(find.text('最近变更'), findsOneWidget);
    expect(find.text('更新 · NetPilot 规则'), findsOneWidget);
    expect(find.text('学习 · 路径学习'), findsOneWidget);
    expect(find.text('当前无可直接执行的操作'), findsOneWidget);

    await tester.tap(find.byTooltip('编辑规则'));
    await tester.tap(find.byTooltip('清除此学习记录'));
    await tester.pump();

    expect(edited?.id, 'rule-1');
    expect(cleared?.id, 'cache-1');
  });

  testWidgets('RuntimeChangeHistoryPanel restores previous snapshots',
      (tester) async {
    RuntimePolicyView? restoredPolicy;
    RuleOverlayDraft? restoredRule;
    RuleOverlayView? deletedRule;
    RuntimeChangeView? restoredCache;

    await tester.pumpWidget(
      _wrap(
        SingleChildScrollView(
          child: RuntimeChangeHistoryPanel(
            changes: [
              RuntimeChangeView(
                id: 'change-policy',
                kind: 'runtime_policy',
                action: 'update',
                targetId: '',
                matchKind: '',
                matchValue: '',
                selectedPath: '',
                summary: 'strategy=balanced',
                rollbackAction: 'restore_policy',
                previousRuntimePolicy: _runtimePolicy(strategy: 'manual_order'),
                createdAt: 1700000000,
              ),
              RuntimeChangeView(
                id: 'change-delete',
                kind: 'rule_overlay',
                action: 'delete',
                targetId: 'deleted-rule',
                matchKind: 'DOMAIN',
                matchValue: 'deleted.example.com',
                selectedPath: '',
                summary: 'removed',
                rollbackAction: 'restore_rule',
                previousRuleOverlay: _ruleOverlay(
                  id: 'deleted-rule',
                  value: 'deleted.example.com',
                ),
                createdAt: 1700000010,
              ),
              RuntimeChangeView(
                id: 'change-create',
                kind: 'rule_overlay',
                action: 'create',
                targetId: 'rule-1',
                matchKind: 'DOMAIN-SUFFIX',
                matchValue: 'example.com',
                selectedPath: '',
                summary: 'created',
                rollbackAction: 'delete_rule',
                createdAt: 1700000020,
              ),
              RuntimeChangeView(
                id: 'change-cache',
                kind: 'decision_cache',
                action: 'clear_match',
                targetId: 'cache-1',
                matchKind: 'DOMAIN',
                matchValue: 'api.example.com',
                selectedPath: 'Proxy',
                summary: 'removed_caches=1',
                rollbackAction: 'restore_cache',
                previousDecisionCache: _decisionCache(),
                createdAt: 1700000030,
              ),
            ],
            ruleOverlays: [_ruleOverlay()],
            decisionCache: const [],
            busy: false,
            onPolicyChanged: (policy) => restoredPolicy = policy,
            onAddRule: (draft) => restoredRule = draft,
            onEditRule: (draft) => restoredRule = draft,
            onDeleteRule: (rule) => deletedRule = rule,
            onClearCache: () {},
            onClearCacheEntry: (_) {},
            onRestoreDecisionCache: (change) => restoredCache = change,
          ),
        ),
      ),
    );

    for (final tooltip in ['恢复旧策略', '恢复旧规则', '删除新规则', '恢复旧学习记录']) {
      final action = find.byTooltip(tooltip);
      await tester.ensureVisible(action);
      await tester.pumpAndSettle();
      await tester.tap(action);
    }
    await tester.pump();

    expect(restoredPolicy?.strategy, 'manual_order');
    expect(restoredRule?.id, 'deleted-rule');
    expect(restoredRule?.value, 'deleted.example.com');
    expect(deletedRule?.id, 'rule-1');
    expect(restoredCache?.previousDecisionCache?.id, 'cache-1');
  });
}

Widget _wrap(Widget child) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(
        body: SizedBox(width: 900, child: child),
      ),
    ),
  );
}

RuleOverlayView _ruleOverlay({
  String id = 'rule-1',
  String value = 'example.com',
  PathRefView? fixedPath,
  List<PathRefView> candidatePaths = const [],
}) {
  return RuleOverlayView.fromJson({
    'id': id,
    'enabled': true,
    'kind': 'DOMAIN-SUFFIX',
    'value': value,
    'strategy': 'balanced',
    'cache_ttl_seconds': 604800,
    'candidate_paths': candidatePaths.map((path) => path.toJson()).toList(),
    if (fixedPath != null) 'fixed_path': fixedPath.toJson(),
  });
}

RuntimePolicyView _runtimePolicy({String strategy = 'balanced'}) {
  return RuntimePolicyView(
    enabled: true,
    candidatePaths: _paths(),
    strategy: strategy,
    logLevel: 'error',
    cacheTtlSeconds: 604800,
    suspectThreshold: 2,
    probeTimeoutMs: 5000,
    probeExpected: 'auto',
    bandwidthBytes: 512 * 1024,
  );
}

DecisionCacheView _decisionCache() {
  return DecisionCacheView.fromJson({
    'id': 'cache-1',
    'match_kind': 'DOMAIN',
    'match_value': 'api.example.com',
    'selected_path': {'type': 'proxy_group', 'name': 'Proxy'},
    'strategy': 'latency_first',
    'reason': 'lowest measured latency',
    'source': 'runtime',
    'sample_count': 3,
    'last_sample_at': 1700000000,
    'confidence': 0.75,
    'latency_ms': 123,
    'success_rate': 0.8,
  });
}

List<PathRefView> _paths() {
  return [
    _path(type: 'direct', name: ''),
    _path(type: 'proxy_group', name: 'Proxy'),
  ];
}

PathRefView _path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}
