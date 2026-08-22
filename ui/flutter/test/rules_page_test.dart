import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/rules_page.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  testWidgets('RulesPage renders setup actions without runtime config',
      (tester) async {
    _useLargeViewport(tester);
    var picked = false;
    var openedConfig = false;

    await tester.pumpWidget(
      _wrap(
        RulesPage(
          profile: null,
          runtimeConfig: null,
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          notificationPermission: null,
          onPickFile: () => picked = true,
          onOpenConfig: () => openedConfig = true,
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (_) {},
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
        ),
      ),
    );

    expect(find.text('先导入一个配置'), findsOneWidget);
    expect(find.textContaining('在“配置”中导入 YAML、HTTPS 订阅或备份'), findsOneWidget);

    await tester.tap(find.widgetWithText(FilledButton, '选择 YAML 文件'));
    await tester.tap(find.widgetWithText(OutlinedButton, '打开配置'));
    await tester.pump();

    expect(picked, isTrue);
    expect(openedConfig, isTrue);
  });

  testWidgets('RulesPage does not mislabel a saved catalog as first-time setup',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        RulesPage(
          profile: null,
          runtimeConfig: null,
          profileHydration:
              const ProfileHydrationState.noActiveProfile(attempt: 1),
          hasSavedProfiles: true,
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          notificationPermission: null,
          onPickFile: () {},
          onOpenConfig: () {},
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (_) {},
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
        ),
      ),
    );

    expect(find.text('先导入一个配置'), findsNothing);
    expect(find.text('请选择一个已保存配置'), findsOneWidget);
  });

  testWidgets('RulesPage wires readiness and runtime config actions',
      (tester) async {
    _useLargeViewport(tester);
    RuntimePolicyView? policy;
    RuleOverlayDraft? addedRule;
    var started = false;
    var cleared = false;

    await tester.pumpWidget(
      _wrap(
        RulesPage(
          profile: _profile(),
          runtimeConfig: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          notificationPermission: NotificationPermissionView(
            granted: true,
            required: true,
            requested: true,
          ),
          onPickFile: () {},
          onOpenConfig: () {},
          onPolicyChanged: (next) => policy = next,
          onReviewAndAddRule: (draft) => addedRule = draft,
          onAddRule: (_) => fail("new rules must request an owned review"),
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

    expect(find.text('运行准备'), findsOneWidget);
    expect(find.text('配置已导入'), findsOneWidget);
    expect(find.text('NetPilot 规则'), findsWidgets);

    await tester.tap(
      find.widgetWithText(SwitchListTile, '根据网络质量自动排序'),
    );
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.tap(find.widgetWithText(OutlinedButton, '清除学习记录'));
    await tester.tap(find.text('新建规则'));
    await tester.pumpAndSettle();
    expect(find.byType(TextField), findsNothing);

    expect(policy, isNotNull);
    expect(policy!.enabled, isFalse);
    expect(started, isTrue);
    expect(cleared, isTrue);
    expect(addedRule, isNotNull);
    expect(addedRule!.kind, 'DOMAIN-SUFFIX');
    expect(addedRule!.value, isEmpty);
  });

  testWidgets('RulesPage opens diagnostics when VPN is running',
      (tester) async {
    _useLargeViewport(tester);
    var openedDiagnostics = false;

    await tester.pumpWidget(
      _wrap(
        RulesPage(
          profile: _profile(),
          runtimeConfig: _runtimeConfig(),
          smartRouting: true,
          busy: false,
          tunnelStatus: _tunnelStatus(
            TunnelLifecycleStateView.running,
            tunActive: true,
            commandServerActive: true,
          ),
          hostDiagnostics: null,
          notificationPermission: NotificationPermissionView(
            granted: true,
            required: true,
            requested: true,
          ),
          onPickFile: () {},
          onOpenConfig: () {},
          onPolicyChanged: (_) {},
          onReviewAndAddRule: (_) {},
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
          child: child,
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

RuntimeConfigView _runtimeConfig() {
  final paths = [
    PathRefView(type: 'direct', name: ''),
    PathRefView(type: 'selector', name: 'Proxy'),
    PathRefView(type: 'selector', name: 'Auto'),
  ];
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
    ruleOverlays: const [],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}
