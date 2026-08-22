import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_status_refresh_coordinator.dart';
import 'package:netpilot/help/netpilot_help_center.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/home_shell.dart';

void main() {
  testWidgets('HomeShell renders one page and a two-destination authority',
      (tester) async {
    var language = AppLanguage.zh;
    var primaryIndex = -1;
    var pointerDown = 0;
    var pointerUp = 0;
    var pointerCancel = 0;

    Widget buildShell(HomeRoute route) => _wrap(
          language: language,
          onLanguageChanged: (next) => language = next,
          child: HomeShell(
            route: route,
            page: Text('page-${route.name}'),
            operation: const UiOperationState.idle(),
            onPrimaryDestinationSelected: (index) => primaryIndex = index,
            onPointerDown: () => pointerDown += 1,
            onPointerUp: () => pointerUp += 1,
            onPointerCancel: () => pointerCancel += 1,
          ),
        );

    await tester.pumpWidget(buildShell(HomeRoute.home));

    expect(find.text('NetPilot'), findsOneWidget);
    expect(find.text('预览版'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(homePreviewBadgeSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.byIcon(Icons.settings_outlined), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(homeHelpSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('首页'), findsOneWidget);
    expect(find.text('高级'), findsOneWidget);
    expect(find.text('控制'), findsNothing);
    expect(find.text('规则'), findsNothing);
    expect(find.text('诊断'), findsNothing);
    expect(find.text('配置'), findsNothing);
    expect(find.text('page-home'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(homePrimaryHomeSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(homePrimaryAdvancedSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.byIcon(Icons.arrow_back), findsNothing);

    await tester.tap(find.bySemanticsIdentifier(homeHelpSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(
      find.bySemanticsIdentifier(netPilotHelpCenterSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('使用帮助'), findsOneWidget);
    expect(find.textContaining('选择本地 Clash/mihomo YAML'), findsOneWidget);
    expect(find.textContaining('选路方案只会在候选规则'), findsNothing);
    await tester.tap(find.text('YAML 与 NetPilot 选路'));
    await tester.pumpAndSettle();
    expect(find.textContaining('选路方案只会在候选规则'), findsOneWidget);
    await tester.tap(
      find.bySemanticsIdentifier(netPilotHelpCenterCloseSemanticsIdentifier),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.settings_outlined));
    await tester.pumpAndSettle();
    expect(find.text('设置'), findsOneWidget);
    expect(find.text('数据与隐私'), findsOneWidget);
    expect(find.text('了解本地存储、远程访问与导出边界'), findsOneWidget);
    expect(
      find.textContaining('配置、规则和运行记录默认写入 App 私有存储'),
      findsNothing,
    );
    await tester.tap(find.text('数据与隐私'));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('配置、规则和运行记录默认写入 App 私有存储'),
      findsOneWidget,
    );
    expect(find.text('关于 NetPilot'), findsOneWidget);
    await tester.ensureVisible(find.text('关于 NetPilot'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('关于 NetPilot'));
    await tester.pumpAndSettle();
    expect(find.textContaining('NetPilot 不提供节点、订阅市场或代理服务'), findsOneWidget);
    expect(find.textContaining('测试覆盖仍不全面'), findsOneWidget);
    expect(find.textContaining('保留原配置的静态规则'), findsOneWidget);
    expect(find.text('开源许可证'), findsOneWidget);
    expect(find.textContaining('GPL-3.0-only'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(appSettingsLicensesSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('版本信息暂不可用'), findsOneWidget);
    final closeSettings =
        find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier);
    await tester.ensureVisible(closeSettings);
    await tester.pumpAndSettle();
    await tester.tap(closeSettings);
    await tester.pumpAndSettle();
    await tester.tap(find.text('高级'));
    expect(primaryIndex, 1);
    expect(pointerDown, greaterThan(0));
    expect(pointerUp, greaterThan(0));

    await tester.pumpWidget(buildShell(HomeRoute.advancedPolicy));
    expect(find.text('page-advancedPolicy'), findsOneWidget);
    expect(find.byIcon(Icons.arrow_back), findsNothing);

    await tester.tap(find.byIcon(Icons.settings_outlined));
    await tester.pumpAndSettle();
    await tester.tap(find.text('English'));
    expect(language, AppLanguage.en);
    await tester.tap(find.byTooltip('关闭设置'));
    await tester.pumpAndSettle();
    await tester.pumpWidget(buildShell(HomeRoute.advancedPolicy));
    expect(find.text('Preview'), findsOneWidget);
    expect(find.text('Home'), findsOneWidget);
    expect(find.text('Advanced'), findsOneWidget);

    final gesture = await tester.startGesture(const Offset(20, 20));
    await gesture.cancel();
    await tester.pump();
    expect(pointerCancel, greaterThan(0));
  });

  testWidgets('HomeShell renders localized operation banners and progress',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: HomeShell(
          route: HomeRoute.home,
          page: const SizedBox(),
          operation: const UiOperationState.idle()
              .begin(busyPhase: 'probe')
              .showNotice(const UiMessage(UiMessageKind.routingReloaded)),
          onPrimaryDestinationSelected: (_) {},
          onPointerDown: () {},
          onPointerUp: () {},
          onPointerCancel: () {},
        ),
      ),
    );

    expect(find.text('运行配置已更新，将用于后续新连接'), findsOneWidget);
    expect(find.byType(LinearProgressIndicator), findsOneWidget);
  });

  testWidgets('HomeShell settings show the authoritative app version',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: HomeShell(
          route: HomeRoute.home,
          page: const SizedBox(),
          operation: const UiOperationState.idle(),
          appDiagnostics: const HostApplicationDiagnosticsView(
            versionName: '0.1.1',
            versionCode: 2,
          ),
          onPrimaryDestinationSelected: (_) {},
          onPointerDown: () {},
          onPointerUp: () {},
          onPointerCancel: () {},
        ),
      ),
    );

    await tester.tap(find.byIcon(Icons.settings_outlined));
    await tester.pumpAndSettle();

    expect(find.text('版本信息：0.1.1 (2)'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier('netpilot.settings.privacy'),
      findsOneWidget,
    );
  });

  testWidgets('Settings stays scrollable at compact width and 2x text', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: const MediaQuery(
          data: MediaQueryData(textScaler: TextScaler.linear(2)),
          child: AppSettingsSheet(
            appDiagnostics: HostApplicationDiagnosticsView(
              versionName: '0.1.1',
              versionCode: 2002,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('设置'), findsOneWidget);
    expect(tester.takeException(), isNull);
    final about = find.text('关于 NetPilot');
    await tester.scrollUntilVisible(
      about,
      180,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
    expect(about, findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Home help and settings remain usable at compact 2x text', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.zh,
        child: MediaQuery(
          data: const MediaQueryData(textScaler: TextScaler.linear(2)),
          child: HomeShell(
            route: HomeRoute.home,
            page: const SizedBox(),
            operation: const UiOperationState.idle(),
            onPrimaryDestinationSelected: (_) {},
            onPointerDown: () {},
            onPointerUp: () {},
            onPointerCancel: () {},
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(
      find.bySemanticsIdentifier(homeHelpSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier),
      findsOneWidget,
    );
    expect(tester.takeException(), isNull);

    await tester.tap(find.bySemanticsIdentifier(homeHelpSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(find.text('使用帮助'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('HomeShell gives error banner precedence over notice',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        language: AppLanguage.en,
        child: HomeShell(
          route: HomeRoute.home,
          page: const SizedBox(),
          operation: const UiOperationState.idle().showError(
            const UiMessage(UiMessageKind.profileTextRequired),
          ),
          onPrimaryDestinationSelected: (_) {},
          onPointerDown: () {},
          onPointerUp: () {},
          onPointerCancel: () {},
        ),
      ),
    );

    expect(find.textContaining('Choose a YAML file'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(homeOperationErrorSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.byType(LinearProgressIndicator), findsNothing);
  });

  testWidgets('HomeShell exposes unknown and failed tunnel authority',
      (tester) async {
    var retries = 0;
    Future<void> pump(TunnelAuthoritySyncState authorityState) {
      return tester.pumpWidget(
        _wrap(
          language: AppLanguage.zh,
          child: HomeShell(
            route: HomeRoute.home,
            page: const SizedBox(),
            operation: const UiOperationState.idle(),
            tunnelAuthorityState: authorityState,
            onRetryTunnelAuthority: () => retries += 1,
            onPrimaryDestinationSelected: (_) {},
            onPointerDown: () {},
            onPointerUp: () {},
            onPointerCancel: () {},
          ),
        ),
      );
    }

    await pump(TunnelAuthoritySyncState.unknown);
    expect(find.textContaining('正在向 Android 确认 VPN 当前状态'), findsOneWidget);

    await pump(TunnelAuthoritySyncState.failed);
    expect(find.textContaining('无法确认 VPN 当前状态'), findsOneWidget);
    expect(find.text('重试'), findsOneWidget);
    await tester.tap(find.text('重试'));
    expect(retries, 1);
  });
}

Widget _wrap({
  required AppLanguage language,
  ValueChanged<AppLanguage>? onLanguageChanged,
  required Widget child,
}) {
  return AppStringsScope(
    language: language,
    onLanguageChanged: onLanguageChanged ?? (_) {},
    child: MaterialApp(
      theme: NetPilotTheme.data(),
      themeMode: ThemeMode.light,
      home: child,
    ),
  );
}
