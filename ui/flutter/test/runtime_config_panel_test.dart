import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/runtime_config_panel.dart';
import 'package:netpilot/home/home_dialogs.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  testWidgets('RuntimeConfigPanel exposes tunnel and cache actions',
      (tester) async {
    _useLargeViewport(tester);
    var started = false;
    var cleared = false;

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) => HomeDialogs(
            tester.element(find.byType(RuntimeConfigPanel)),
          ).createRuleOverlay(
            draft,
            _runtimeConfig().availablePaths,
            isCurrent: () => true,
          ),
          onAddRule: (_) {},
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
          onClearCache: () => cleared = true,
          onClearCacheEntry: (_) {},
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () => started = true,
          onStopTunnel: () {},
          onOpenDiagnostics: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.text('NetPilot 规则'), findsWidgets);
    expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, '清除学习记录'), findsOneWidget);

    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.tap(find.widgetWithText(OutlinedButton, '清除学习记录'));
    await tester.pump();

    expect(started, isTrue);
    expect(cleared, isTrue);
  });

  testWidgets('RuntimeConfigPanel opens diagnostics when VPN is running',
      (tester) async {
    _useLargeViewport(tester);
    var openedDiagnostics = false;

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(
            TunnelLifecycleStateView.running,
            tunActive: true,
            commandServerActive: true,
          ),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) => HomeDialogs(
            tester.element(find.byType(RuntimeConfigPanel)),
          ).createRuleOverlay(
            draft,
            _runtimeConfig().availablePaths,
            isCurrent: () => true,
          ),
          onAddRule: (_) {},
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
          onClearCache: () {},
          onClearCacheEntry: (_) {},
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onOpenDiagnostics: () => openedDiagnostics = true,
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    await tester.tap(find.widgetWithText(FilledButton, '路径诊断'));
    await tester.pump();

    expect(openedDiagnostics, isTrue);
  });

  testWidgets('rules section reveals the editor only for a new-rule task',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) => HomeDialogs(
            tester.element(find.byType(RuntimeConfigPanel)),
          ).createRuleOverlay(
            draft,
            _runtimeConfig().availablePaths,
            isCurrent: () => true,
          ),
          onAddRule: (_) {},
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
          onClearCache: () {},
          onClearCacheEntry: (_) {},
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onOpenDiagnostics: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
          section: RuntimeConfigSection.rules,
        ),
      ),
    );

    expect(find.text(const AppStrings(AppLanguage.zh).noNetpilotRulesBody),
        findsOneWidget);
    expect(find.text('新建规则'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '清除学习记录'), findsNothing);
    expect(find.text('1. 固定路径规则 · 未生成'), findsNothing);

    await tester.tap(find.text('新建规则'));
    await tester.pumpAndSettle();

    expect(find.byType(TextField), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '添加规则'), findsOneWidget);
  });

  testWidgets('RuntimeConfigPanel exposes failed tunnel status recheck',
      (tester) async {
    _useLargeViewport(tester);
    var resolved = false;

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(),
          smartRouting: true,
          busy: true,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.failed),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) => HomeDialogs(
            tester.element(find.byType(RuntimeConfigPanel)),
          ).createRuleOverlay(
            draft,
            _runtimeConfig().availablePaths,
            isCurrent: () => true,
          ),
          onAddRule: (_) {},
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
          onClearCache: () {},
          onClearCacheEntry: (_) {},
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () => resolved = true,
          onOpenDiagnostics: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    final recheck = find.widgetWithText(OutlinedButton, '重新检查状态');
    expect(recheck, findsOneWidget);
    expect(tester.widget<OutlinedButton>(recheck).onPressed, isNotNull);

    await tester.tap(recheck);
    await tester.pump();

    expect(resolved, isTrue);
  });

  testWidgets('RuntimeConfigPanel builds candidate overlay rules',
      (tester) async {
    _useLargeViewport(tester);
    RuleOverlayDraft? added;

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) async {
            final result = await HomeDialogs(
              tester.element(find.byType(RuntimeConfigPanel)),
            ).createRuleOverlay(
              draft,
              _runtimeConfig().availablePaths,
              isCurrent: () => true,
            );
            if (result != null) added = result;
          },
          onAddRule: (draft) => added = draft,
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
          onClearCache: () {},
          onClearCacheEntry: (_) {},
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onOpenDiagnostics: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    await tester.tap(find.text('新建规则'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).last, 'example.com');
    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pump();

    expect(added, isNotNull);
    expect(added!.kind, 'DOMAIN-SUFFIX');
    expect(added!.value, 'example.com');
    expect(added!.strategy, 'balanced');
    expect(added!.cacheTtlSeconds, 604800);
    expect(added!.fixedPath, isNull);
    expect(added!.candidatePaths.map((path) => path.label), [
      'DIRECT',
      'Proxy',
      'Auto',
    ]);
  });

  testWidgets('RuntimeConfigPanel validates missing rule value',
      (tester) async {
    _useLargeViewport(tester);
    RuleOverlayDraft? added;

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) async {
            final result = await HomeDialogs(
              tester.element(find.byType(RuntimeConfigPanel)),
            ).createRuleOverlay(
              draft,
              _runtimeConfig().availablePaths,
              isCurrent: () => true,
            );
            if (result != null) added = result;
          },
          onAddRule: (draft) => added = draft,
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
          onClearCache: () {},
          onClearCacheEntry: (_) {},
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onOpenDiagnostics: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    await tester.tap(find.text('新建规则'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pump();

    expect(added, isNull);
    expect(find.text('请填写这条规则的匹配内容。'), findsOneWidget);
  });

  testWidgets('RuntimeConfigPanel builds fixed path rules', (tester) async {
    _useLargeViewport(tester);
    RuleOverlayDraft? added;

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) async {
            final result = await HomeDialogs(
              tester.element(find.byType(RuntimeConfigPanel)),
            ).createRuleOverlay(
              draft,
              _runtimeConfig().availablePaths,
              isCurrent: () => true,
            );
            if (result != null) added = result;
          },
          onAddRule: (draft) => added = draft,
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
          onClearCache: () {},
          onClearCacheEntry: (_) {},
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onOpenDiagnostics: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    await tester.tap(find.text('新建规则'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('固定线路').first);
    await tester.pump();
    await tester.enterText(find.byType(TextField).last, 'example.org');
    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pump();

    expect(added, isNotNull);
    expect(added!.value, 'example.org');
    expect(added!.candidatePaths, isEmpty);
    expect(added!.fixedPath!.label, 'DIRECT');
  });

  testWidgets('RuntimeConfigPanel renders overlays and decision cache',
      (tester) async {
    _useLargeViewport(tester);
    RuleOverlayView? deleted;
    DecisionCacheView? cleared;

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(
            ruleOverlays: [_ruleOverlay()],
            decisionCache: [_decisionCache()],
          ),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) => HomeDialogs(
            tester.element(find.byType(RuntimeConfigPanel)),
          ).createRuleOverlay(
            draft,
            _runtimeConfig().availablePaths,
            isCurrent: () => true,
          ),
          onAddRule: (_) {},
          onEditRule: (_) {},
          onReviewRule: (_) {},
          onDeleteRule: (rule) => deleted = rule,
          onClearCache: () {},
          onClearCacheEntry: (cache) => cleared = cache,
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onOpenDiagnostics: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.text('域名后缀 example.com'), findsOneWidget);
    expect(find.textContaining('启用 · 均衡'), findsOneWidget);
    expect(find.text('路径学习记录'), findsWidgets);
    expect(find.text('精确域名 api.example.com'), findsOneWidget);
    expect(find.text('Proxy'), findsWidgets);
    expect(find.text('123 ms'), findsOneWidget);

    await tester.tap(find.byTooltip('删除规则'));
    await tester.tap(find.byTooltip('清除此学习记录'));
    await tester.pump();

    expect(deleted?.id, 'rule-1');
    expect(cleared?.matchValue, 'api.example.com');
  });

  testWidgets('RuntimeConfigPanel renders runtime change history',
      (tester) async {
    _useLargeViewport(tester);
    RuleOverlayDraft? edited;
    DecisionCacheView? cleared;

    await tester.pumpWidget(
      _wrap(
        RuntimeConfigPanel(
          profile: _profile(),
          config: _runtimeConfig(
            ruleOverlays: [_ruleOverlay()],
            decisionCache: [_decisionCache()],
            changeHistory: [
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
                createdAt: 1780000000,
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
                createdAt: 1780000010,
              ),
            ],
          ),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (draft) => HomeDialogs(
            tester.element(find.byType(RuntimeConfigPanel)),
          ).createRuleOverlay(
            draft,
            _runtimeConfig().availablePaths,
            isCurrent: () => true,
          ),
          onAddRule: (_) {},
          onEditRule: (draft) => edited = draft,
          onReviewRule: (_) {},
          onDeleteRule: (_) {},
          onClearCache: () {},
          onClearCacheEntry: (cache) => cleared = cache,
          onRestoreDecisionCache: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onOpenDiagnostics: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.text('最近变更'), findsOneWidget);
    expect(find.text('更新 · NetPilot 规则'), findsOneWidget);
    expect(find.text('学习 · 路径学习'), findsOneWidget);

    final editButton = find.byTooltip('编辑规则').last;
    await tester.ensureVisible(editButton);
    await tester.pumpAndSettle();
    await tester.tap(editButton);
    final clearButton = find.byTooltip('清除此学习记录').last;
    await tester.ensureVisible(clearButton);
    await tester.pumpAndSettle();
    await tester.tap(clearButton);
    await tester.pump();

    expect(edited?.id, 'rule-1');
    expect(cleared?.id, 'cache-1');
  });
}

void _useLargeViewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(1000, 2200);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

Widget _wrap(Widget child) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(
        body: SizedBox(
          width: 1000,
          height: 2200,
          child: SingleChildScrollView(child: child),
        ),
      ),
    ),
  );
}

ProfileView _profile() {
  return ProfileView(
    id: 'profile-1',
    sourceName: 'home.yaml',
    configHash: 'abc123',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
  );
}

TunnelStatusView _tunnelStatus(
  TunnelLifecycleStateView state, {
  bool tunActive = false,
  bool commandServerActive = false,
}) {
  return tunnelStatusFixture(
    state: state,
    ingressActive: tunActive,
    controlEndpointActive: commandServerActive,
  );
}

RuntimeConfigView _runtimeConfig({
  List<RuleOverlayView> ruleOverlays = const [],
  List<DecisionCacheView> decisionCache = const [],
  List<RuntimeChangeView> changeHistory = const [],
}) {
  final paths = _paths();
  return RuntimeConfigView(
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: true,
      candidatePaths: paths,
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: paths,
    ruleOverlays: ruleOverlays,
    decisionCache: decisionCache,
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
    changeHistory: changeHistory,
  );
}

List<PathRefView> _paths() {
  return [
    PathRefView(type: 'direct', name: ''),
    PathRefView(type: 'selector', name: 'Proxy'),
    PathRefView(type: 'selector', name: 'Auto'),
  ];
}

RuleOverlayView _ruleOverlay() {
  return RuleOverlayView(
    id: 'rule-1',
    enabled: true,
    kind: 'DOMAIN-SUFFIX',
    value: 'example.com',
    strategy: 'balanced',
    cacheTtlSeconds: 604800,
    candidatePaths: _paths(),
    fixedPath: null,
  );
}

DecisionCacheView _decisionCache() {
  return DecisionCacheView(
    id: 'cache-1',
    matchKind: 'DOMAIN',
    matchValue: 'api.example.com',
    selectedPath: _paths()[1],
    strategy: 'balanced',
    reason: 'highest balanced score',
    source: 'runtime',
    sampleCount: 4,
    lastSampleAt: 1780000000,
    confidence: 0.75,
    latencyMs: 123,
    throughputBps: 2048,
    successRate: 0.8,
    expiresAt: 1780003600,
  );
}
