import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/control/control_widgets.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';
import 'package:netpilot/profile/profile_widgets.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  testWidgets('SetupCard renders setup actions', (tester) async {
    _useLargeViewport(tester);
    var picked = false;
    var openedConfig = false;

    await tester.pumpWidget(
      _wrap(
        SetupCard(
          busy: false,
          onPickFile: () => picked = true,
          onOpenConfig: () => openedConfig = true,
        ),
      ),
    );

    expect(find.text('先导入一个配置'), findsOneWidget);
    expect(find.textContaining('在“配置”中导入 YAML、HTTPS 订阅或备份'), findsOneWidget);
    expect(find.textContaining('原配置决定默认选路'), findsOneWidget);
    expect(find.textContaining('访问记录帮助检查具体目标'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(
        connectionPickProfileFileSemanticsIdentifier,
      ),
      findsOneWidget,
    );

    await tester.tap(find.widgetWithText(FilledButton, '选择 YAML 文件'));
    await tester.tap(find.widgetWithText(OutlinedButton, '打开配置'));
    await tester.pump();

    expect(picked, isTrue);
    expect(openedConfig, isTrue);
  });

  testWidgets('SetupCard disables import but keeps config escape while busy',
      (tester) async {
    _useLargeViewport(tester);
    var picked = false;
    var openedConfig = false;
    await tester.pumpWidget(
      _wrap(
        SetupCard(
          busy: true,
          onPickFile: () => picked = true,
          onOpenConfig: () => openedConfig = true,
        ),
      ),
    );

    final pick = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, '选择 YAML 文件'),
    );
    expect(pick.onPressed, isNull);
    await tester.tap(find.widgetWithText(OutlinedButton, '打开配置'));
    await tester.pump();
    expect(picked, isFalse);
    expect(openedConfig, isTrue);
  });

  testWidgets('ReadinessCard renders missing prerequisites and settings action',
      (tester) async {
    _useLargeViewport(tester);
    var openedSettings = false;

    await tester.pumpWidget(
      _wrap(
        ReadinessCard(
          profile: null,
          runtimeConfig: null,
          tunnelStatus: tunnelStatusFixture(),
          notificationPermission: NotificationPermissionView(
            granted: false,
            required: true,
            requested: true,
          ),
          onOpenAppSettings: () => openedSettings = true,
        ),
      ),
    );

    expect(find.text('运行准备'), findsOneWidget);
    expect(find.text('未导入配置'), findsOneWidget);
    expect(find.text('候选路径未生成'), findsOneWidget);
    expect(find.text('通知权限未授予'), findsOneWidget);
    expect(find.text('导入配置后可连接'), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, '打开系统设置'));
    await tester.pump();
    expect(openedSettings, isTrue);
  });

  testWidgets('ProfileHydrationCard shows failed phase and retry action',
      (tester) async {
    _useLargeViewport(tester);
    var retried = false;

    await tester.pumpWidget(
      _wrap(
        ProfileHydrationCard(
          state: _failedHydrationState(),
          hasSavedProfiles: true,
          onRetry: () => retried = true,
        ),
      ),
    );

    expect(find.text('当前配置恢复失败'), findsOneWidget);
    expect(find.text('状态: YAML 正文'), findsOneWidget);
    await tester.tap(find.widgetWithText(OutlinedButton, '重试恢复'));
    await tester.pump();
    expect(retried, isTrue);
  });
}

void _useLargeViewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(1100, 1800);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

Widget _wrap(Widget child) => AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        home: Scaffold(
          body: SizedBox(width: 1100, height: 1800, child: child),
        ),
      ),
    );

ProfileHydrationState _failedHydrationState() {
  final target = ProfileHydrationTarget(
    profileId: 'profile-a',
    sourceName: 'home.yaml',
    engine: 'mihomo',
    configHash: '0123456789abcdef',
    importedAt: 1,
    updatedAt: 1,
    expectedContentSha256:
        'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    expectedContentSizeBytes: 9,
    nodeCount: 1,
    proxyGroupCount: 1,
    ruleCount: 1,
    warningCount: 0,
    catalogStateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
  );
  final ticket = ProfileHydrationRetryTicket(target: target, attempt: 1);
  return ProfileHydrationState.failed(
    attempt: 1,
    ticket: ticket,
    failure: ProfileHydrationFailure(
      phase: ProfileHydrationPhase.content,
      cause: StateError('content unavailable'),
      stackTrace: StackTrace.current,
      target: target,
    ),
  );
}
