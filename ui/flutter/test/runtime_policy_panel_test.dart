import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/runtime_policy_panel.dart';

void main() {
  testWidgets('RuntimePolicyPanel updates override and fallback presets',
      (tester) async {
    _useLargeViewport(tester);
    RuntimePolicyView? changedPolicy;

    await tester.pumpWidget(
      _wrap(
        RuntimePolicyPanel(
          config: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          onPolicyChanged: (policy) => changedPolicy = policy,
        ),
      ),
    );

    expect(find.text('生效层级'), findsOneWidget);
    expect(find.text('1. 固定路径规则 · 未生成'), findsNothing);
    expect(find.text('2. 候选路径规则 · 未生成'), findsNothing);
    expect(find.text('3. 静态规则 · 启用'), findsNothing);
    expect(find.textContaining('路径学习记录 ·'), findsNothing);
    expect(find.text('专家参数'), findsOneWidget);
    expect(find.textContaining('错误：仅记录可疑或失败连接'), findsNothing);

    await tester.tap(find.text('生效层级'));
    await tester.pumpAndSettle();
    expect(find.text('1. 固定路径规则 · 未生成'), findsOneWidget);
    expect(find.text('2. 候选路径规则 · 未生成'), findsOneWidget);
    expect(find.text('3. 静态规则 · 启用'), findsOneWidget);

    await tester.tap(
      find.widgetWithText(SwitchListTile, '自动学习与动态选路'),
    );
    await tester.pump();

    expect(changedPolicy, isNotNull);
    expect(changedPolicy!.enabled, isFalse);

    changedPolicy = null;
    await tester.tap(find.widgetWithText(OutlinedButton, '代理优先 · 建连失败用直连'));
    await tester.pump();

    expect(changedPolicy, isNotNull);
    expect(changedPolicy!.strategy, 'manual_order');
    expect(changedPolicy!.candidatePaths.map((path) => path.label), [
      'Proxy',
      'DIRECT',
    ]);
  });

  testWidgets('RuntimePolicyPanel validates empty candidate paths',
      (tester) async {
    _useLargeViewport(tester);
    RuntimePolicyView? changedPolicy;
    final direct = PathRefView(type: 'direct', name: '');

    await tester.pumpWidget(
      _wrap(
        RuntimePolicyPanel(
          config: _runtimeConfig(
            availablePaths: [direct],
            candidatePaths: [direct],
          ),
          smartRouting: true,
          busy: false,
          onPolicyChanged: (policy) => changedPolicy = policy,
        ),
      ),
    );

    final directChip = find.widgetWithText(FilterChip, 'DIRECT');
    await tester.ensureVisible(directChip);
    await tester.tap(directChip);
    await tester.pump();

    expect(changedPolicy, isNull);
    expect(find.text('请至少保留一条全局候选路径。'), findsOneWidget);
  });

  testWidgets('RuntimePolicyPanel falls back from unknown option values',
      (tester) async {
    _useLargeViewport(tester);
    final paths = _paths();

    await tester.pumpWidget(
      _wrap(
        RuntimePolicyPanel(
          config: _runtimeConfig(
            policy: RuntimePolicyView(
              enabled: true,
              candidatePaths: paths,
              strategy: 'unknown',
              logLevel: 'verbose',
              cacheTtlSeconds: 42,
              suspectThreshold: 9,
              probeTimeoutMs: 999,
              probeExpected: '418',
              bandwidthBytes: 1,
            ),
            availablePaths: paths,
            candidatePaths: paths,
          ),
          smartRouting: false,
          busy: false,
          onPolicyChanged: (_) {},
        ),
      ),
    );

    expect(find.text('均衡'), findsOneWidget);
    expect(find.text('7 天'), findsOneWidget);
    expect(find.text('专家参数'), findsOneWidget);
    expect(find.textContaining('错误：仅记录可疑或失败连接'), findsNothing);
    await tester.tap(find.text('专家参数'));
    await tester.pumpAndSettle();
    expect(find.textContaining('错误：仅记录可疑或失败连接'), findsOneWidget);
    expect(find.text('2 次'), findsOneWidget);
    expect(find.text('5s'), findsOneWidget);
    expect(find.text('自动'), findsOneWidget);
    expect(find.text('512 KB'), findsOneWidget);
    await tester.tap(find.text('生效层级'));
    await tester.pumpAndSettle();
    expect(find.text('1. 固定路径规则 · 关闭'), findsOneWidget);
    expect(find.text('2. 候选路径规则 · 关闭'), findsOneWidget);
    expect(find.text('3. 静态规则 · 启用'), findsOneWidget);
    expect(find.textContaining('路径学习记录 ·'), findsNothing);
  });

  testWidgets('expert parameters remain usable at 2x text scale',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          home: MediaQuery(
            data: const MediaQueryData(textScaler: TextScaler.linear(2)),
            child: Scaffold(
              body: SingleChildScrollView(
                child: RuntimePolicyPanel(
                  config: _runtimeConfig(),
                  smartRouting: true,
                  busy: false,
                  onPolicyChanged: (_) {},
                ),
              ),
            ),
          ),
        ),
      ),
    );

    await tester.ensureVisible(find.text('专家参数'));
    await tester.tap(find.text('专家参数'));
    await tester.pumpAndSettle();

    expect(find.text('连接日志等级'), findsOneWidget);
    expect(find.text('失败确认次数'), findsOneWidget);
    expect(find.text('探测超时'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}

void _useLargeViewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(900, 1200);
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
          width: 900,
          height: 1200,
          child: SingleChildScrollView(child: child),
        ),
      ),
    ),
  );
}

RuntimeConfigView _runtimeConfig({
  RuntimePolicyView? policy,
  List<PathRefView>? availablePaths,
  List<PathRefView>? candidatePaths,
}) {
  final paths = availablePaths ?? _paths();
  return RuntimeConfigView(
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: policy ??
        RuntimePolicyView(
          enabled: true,
          candidatePaths: candidatePaths ?? paths,
          strategy: 'balanced',
          logLevel: 'error',
          cacheTtlSeconds: 604800,
          suspectThreshold: 2,
          probeTimeoutMs: 5000,
          probeExpected: 'auto',
          bandwidthBytes: 512 * 1024,
        ),
    availablePaths: paths,
    ruleOverlays: const [],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}

List<PathRefView> _paths() {
  return [
    PathRefView(type: 'direct', name: ''),
    PathRefView(type: 'selector', name: 'Proxy'),
    PathRefView(type: 'selector', name: 'Auto'),
  ];
}
