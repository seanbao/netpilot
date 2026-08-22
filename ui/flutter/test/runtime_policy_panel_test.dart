import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/help/netpilot_help_center.dart';
import 'package:netpilot/rules/routing_intervention_panel.dart';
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
    expect(find.text('NetPilot 如何介入 YAML'), findsOneWidget);
    expect(find.text('导入 YAML 是基础'), findsNothing);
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
    expect(find.text('4. 规则匹配后的选路方案 · 启用'), findsOneWidget);

    await tester.tap(find.text('NetPilot 如何介入 YAML'));
    await tester.pumpAndSettle();
    expect(find.text('导入 YAML 是基础'), findsOneWidget);
    expect(find.text('显式 NetPilot 规则'), findsOneWidget);
    expect(find.text('运行中的自动选路方案'), findsOneWidget);
    expect(find.text('何时生效'), findsOneWidget);
    expect(find.textContaining('0 条固定、0 条候选规则'), findsOneWidget);
    expect(
      find.text('根据探测和真实连接结果，只在候选规则、最后 MATCH 兜底或未匹配流量允许的路径中，为后续新连接排序。'),
      findsOneWidget,
    );
    expect(find.textContaining('路径健康和顺序变化通常不会中断 VPN'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(
        runtimePolicyInterventionHelpSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    await tester.tap(
      find.bySemanticsIdentifier(
        runtimePolicyInterventionHelpSemanticsIdentifier,
      ),
    );
    await tester.pumpAndSettle();
    expect(
      find.bySemanticsIdentifier(netPilotHelpCenterSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.textContaining('选路方案只会在候选规则'), findsOneWidget);
    await tester.tap(
      find.bySemanticsIdentifier(netPilotHelpCenterCloseSemanticsIdentifier),
    );
    await tester.pumpAndSettle();

    await tester.tap(
      find.widgetWithText(SwitchListTile, '根据网络质量自动排序'),
    );
    await tester.pump();

    expect(changedPolicy, isNotNull);
    expect(changedPolicy!.enabled, isFalse);

    changedPolicy = null;
    await tester.tap(
      find.widgetWithText(OutlinedButton, '代理优先 · TCP 建连失败尝试直连'),
    );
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

    final directActions = find.byTooltip('DIRECT 的路径操作');
    await tester.ensureVisible(directActions);
    await tester.tap(directActions);
    await tester.pumpAndSettle();
    await tester.tap(find.text('移除路径'));
    await tester.pumpAndSettle();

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
    expect(find.textContaining('错误：仅记录失败或待核对连接'), findsOneWidget);
    expect(find.text('2 次'), findsOneWidget);
    expect(find.text('5 秒'), findsOneWidget);
    expect(find.text('自动'), findsOneWidget);
    expect(find.text('512 KB'), findsOneWidget);
    await tester.tap(find.text('生效层级'));
    await tester.pumpAndSettle();
    expect(find.text('1. 固定路径规则 · 关闭'), findsOneWidget);
    expect(find.text('2. 候选路径规则 · 关闭'), findsOneWidget);
    expect(find.text('3. 静态规则 · 启用'), findsOneWidget);
    expect(find.text('4. 规则匹配后的选路方案 · 关闭'), findsOneWidget);
    expect(find.textContaining('路径学习记录 ·'), findsNothing);
    expect(
      find.textContaining('当前仅执行导入 YAML'),
      findsOneWidget,
    );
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
    expect(find.text('路径降级所需失败次数'), findsOneWidget);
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
