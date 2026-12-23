import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/help/netpilot_help_center.dart';
import 'package:netpilot/rules/routing_intervention_panel.dart';
import 'package:netpilot/rules/runtime_policy_panel.dart';

import 'support/product_test_fonts.dart';

void main() {
  setUpAll(loadProductTestFonts);

  for (final language in AppLanguage.values) {
    for (final enabled in [true, false]) {
      testWidgets(
          'policy permission boundary is not inferred from switches or candidate lists ${language.name} $enabled',
          (tester) async {
        tester.view.physicalSize = const Size(393, 873);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final t = AppStrings(language);
        var changed = 0;
        await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: Scaffold(
                body: SingleChildScrollView(
                    child: RuntimePolicyPanel(
                  config: _runtimeConfig(
                      policy: _runtimeConfig()
                          .runtimePolicy
                          .copyWith(enabled: enabled)),
                  smartRouting: true,
                  busy: false,
                  onPolicyChanged: (_) => changed++,
                  onSmartRoutingChanged: (_) => changed++,
                )),
              )),
        ));
        await tester.pumpAndSettle();
        final switches = tester
            .widgetList<SwitchListTile>(find.byType(SwitchListTile))
            .toList();
        expect(switches.first.value, isTrue);
        expect(switches.last.value, enabled);
        expect((switches.first.subtitle! as Text).data,
            contains(t.isZh ? '仅已明确授权' : 'only explicitly authorized scopes'));
        expect(
            (switches.last.subtitle! as Text).data,
            contains(t.isZh
                ? '仅在已明确授权'
                : 'only within explicitly authorized scopes'));
        if (!enabled) {
          expect(
              (switches.last.subtitle! as Text).data,
              contains(t.isZh
                  ? '候选名单不是授权'
                  : 'a candidate list is not authorization'));
        }
        final scope = find
            .bySemanticsIdentifier(runtimePolicySwitchScopeSemanticsIdentifier);
        await tester.ensureVisible(scope);
        await tester.tap(scope);
        await tester.pumpAndSettle();
        expect(find.textContaining(_routingBoundary(t)), findsOneWidget);
        expect(find.textContaining(_sortingBoundary(t)), findsOneWidget);
        expect(find.text(t.smartRoutingBody), findsOneWidget);
        expect(find.text(t.netpilotOverrideBody), findsOneWidget);
        expect(changed, 0);
        expect(tester.takeException(), isNull);
      });
    }
  }

  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 2.0]) {
      testWidgets(
          'policy controls show scope on demand ${language.name} $scale',
          (tester) async {
        tester.view.physicalSize = const Size(393, 873);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        var policyChanges = 0;
        var routingChanges = 0;
        final t = AppStrings(language);
        await tester.pumpWidget(
          AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: MediaQuery(
                data: MediaQueryData(textScaler: TextScaler.linear(scale)),
                child: Scaffold(
                  body: RepaintBoundary(
                    key: const ValueKey('policy-preview'),
                    child: Material(
                      color: NetPilotTheme.canvas,
                      child: Padding(
                        padding: const EdgeInsets.all(16),
                        child: SingleChildScrollView(
                          child: RuntimePolicyPanel(
                            config: _runtimeConfig(),
                            smartRouting: true,
                            busy: false,
                            onPolicyChanged: (_) => policyChanges++,
                            onSmartRoutingChanged: (_) => routingChanges++,
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();

        // Both decisions are readable before any explanatory expansion.
        final switches = find.byType(SwitchListTile);
        expect(switches, findsNWidgets(2));
        expect(switches.first.hitTestable(), findsOneWidget);
        expect(switches.last.hitTestable(), findsOneWidget);
        expect(tester.getBottomRight(switches.last).dy, lessThan(873));
        expect(find.textContaining(_routingBoundary(t)), findsNothing);
        expect(find.textContaining(_sortingBoundary(t)), findsNothing);
        await _previewPolicy(tester, '${language.name}-$scale');

        final scope = find.bySemanticsIdentifier(
          runtimePolicySwitchScopeSemanticsIdentifier,
        );
        await tester.ensureVisible(scope);
        await tester.pumpAndSettle();
        await tester.tap(scope);
        await tester.pumpAndSettle();
        expect(find.textContaining(_routingBoundary(t)), findsOneWidget);
        expect(find.textContaining(_sortingBoundary(t)), findsOneWidget);
        expect(policyChanges, 0);
        expect(routingChanges, 0);

        await tester.ensureVisible(switches.last);
        await tester.pumpAndSettle();
        await tester.tap(switches.last);
        await tester.pump();
        expect(policyChanges, 1);
        expect(routingChanges, 0);
        await tester.ensureVisible(switches.first);
        await tester.pumpAndSettle();
        await tester.tap(switches.first);
        await tester.pump();
        expect(policyChanges, 1);
        expect(routingChanges, 1);
        expect(tester.takeException(), isNull);
      });
    }
  }

  testWidgets('inactive routing keeps sorting preference visible and editable',
      (tester) async {
    _useLargeViewport(tester);
    RuntimePolicyView? changedPolicy;
    await tester.pumpWidget(_wrap(RuntimePolicyPanel(
      config: _runtimeConfig(),
      smartRouting: false,
      busy: false,
      onPolicyChanged: (value) => changedPolicy = value,
      onSmartRoutingChanged: (_) {},
    )));
    expect(find.text('仅使用导入配置的规则。'), findsOneWidget);
    expect(find.text('偏好已保存；开启选路后也仅在已明确授权的范围内生效。'), findsOneWidget);
    expect(
        tester.widget<SwitchListTile>(find.byType(SwitchListTile).last).value,
        isTrue);
    await tester.tap(find.byType(SwitchListTile).last);
    await tester.pump();
    expect(changedPolicy?.enabled, isFalse);
    expect(changedPolicy?.candidatePaths.map((path) => path.label),
        ['DIRECT', 'Proxy', 'Auto']);
  });

  testWidgets('busy policy controls remain disabled while scope stays readable',
      (tester) async {
    _useLargeViewport(tester);
    await tester.pumpWidget(_wrap(RuntimePolicyPanel(
      config: _runtimeConfig(),
      smartRouting: true,
      busy: true,
      onPolicyChanged: (_) => fail('busy policy must not be changed'),
      onSmartRoutingChanged: (_) => fail('busy routing must not be changed'),
    )));
    for (final tile in tester.widgetList<SwitchListTile>(
      find.byType(SwitchListTile),
    )) {
      expect(tile.onChanged, isNull);
    }
    await tester.tap(find.bySemanticsIdentifier(
      runtimePolicySwitchScopeSemanticsIdentifier,
    ));
    await tester.pumpAndSettle();
    expect(
        find.textContaining(_routingBoundary(const AppStrings(AppLanguage.zh))),
        findsOneWidget);
  });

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
    expect(find.textContaining('未授权流量保持原配置的实际出口和组算法'), findsOneWidget);
    expect(find.textContaining('只有明确授权的规则、目标或组'), findsOneWidget);
    expect(find.textContaining('跨组与直连/代理互切需独立授权'), findsOneWidget);
    expect(find.textContaining('所有普通规则的新连接都可参与选路'), findsNothing);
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
    final helpCenter =
        find.bySemanticsIdentifier(netPilotHelpCenterSemanticsIdentifier);
    for (final meaning in [
      '原配置默认决定出口',
      '只有明确授权的规则、目标或策略组',
      '跨组与直连/代理互切需独立授权',
      '拒绝、固定路径和本地访问边界始终有效',
    ]) {
      expect(
          find.descendant(
              of: helpCenter, matching: find.textContaining(meaning)),
          findsOneWidget);
    }
    expect(
        find.descendant(
            of: helpCenter, matching: find.textContaining('所有普通规则的新连接都可参与选路')),
        findsNothing);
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

String _routingBoundary(AppStrings t) =>
    t.isZh ? '开启选路不等于授权' : 'Turning routing on does not grant authorization';
String _sortingBoundary(AppStrings t) =>
    t.isZh ? '此设置不会扩大换线范围' : 'This setting does not expand routing permissions';

Future<void> _previewPolicy(WidgetTester tester, String name) async {
  final path = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  if (path == null) return;
  final boundary = tester.renderObject<RenderRepaintBoundary>(
    find.byKey(const ValueKey('policy-preview')),
  );
  await tester.runAsync(() async {
    final image = await boundary.toImage(pixelRatio: 1);
    final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
    image.dispose();
    await Directory(path).create(recursive: true);
    await File('$path/policy-$name.png')
        .writeAsBytes(bytes!.buffer.asUint8List());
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
