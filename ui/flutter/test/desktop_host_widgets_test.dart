import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/control/control_widgets.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_page_presenter.dart';
import 'package:netpilot/platform/desktop/desktop_file_dialog.dart';
import 'package:netpilot/platform/desktop/desktop_proxy_tile.dart';

import 'support/control_v1_test_support.dart';
import 'support/controller_owner.dart';
import 'support/tunnel_status_fixtures.dart';

// Give every platform the same port so the test exercises the UI's platform
// check. The app-scope tile only reads from the port after it is opened.
class _DailyUse extends Fake implements DailyUseClientPort {}

class _HostWithDailyUse extends MockNetPilotControlV1Client {
  _HostWithDailyUse() : super(hostBinding: testControlV1HostBinding());

  @override
  final DailyUseClientPort dailyUse = _DailyUse();
}

Widget _app(Widget home, TargetPlatform platform,
        {GlobalKey<NavigatorState>? key}) =>
    AppStringsScope(
        language: AppLanguage.en,
        desktopPlatform: platform,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            navigatorKey: key,
            theme: NetPilotTheme.data().copyWith(platform: platform),
            home: Scaffold(body: home)));

void main() {
  for (final platform in [
    TargetPlatform.android,
    TargetPlatform.linux,
    TargetPlatform.windows
  ]) {
    final desktop = platform != TargetPlatform.android;
    testWidgets('$platform settings expose the applicable connection controls',
        (tester) async {
      await tester.pumpWidget(
          _app(const AppSettingsSheet(openQuickSettingsGuide: true), platform));
      expect(
          find.bySemanticsIdentifier(
              appSettingsQuickSettingsSemanticsIdentifier),
          desktop ? findsNothing : findsOneWidget);
      expect(find.byType(DesktopProxyTile),
          desktop ? findsOneWidget : findsNothing);
      expect(find.bySemanticsIdentifier(appSettingsPrivacySemanticsIdentifier),
          findsOneWidget);
    });

    testWidgets(
        '$platform Home and routing policy use the correct host capabilities',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(1180, 780);
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      MockBridge.reset();
      final bridge = testNetPilotBridge(controlV1Client: _HostWithDailyUse());
      final saved =
          await bridge.saveProfile(sampleConfig, sourceName: 'desktop.yaml');
      await bridge.activateProfile(saved.profileId);
      final controller = HomeController(bridge: bridge);
      await controller.start();
      await tester.pumpWidget(TestControllerOwner(
          controller: controller,
          child: _app(
              ListenableBuilder(
                  listenable: controller,
                  builder: (context, _) => HomePagePresenter(
                          controller: controller, dialogs: HomeDialogs(context))
                      .build(context)),
              platform)));
      await tester.pump();
      expect(find.byType(DesktopProxyTile),
          desktop ? findsOneWidget : findsNothing);
      controller.selectRoute(HomeRoute.advancedPolicy);
      await tester.pump();
      expect(find.text('desktop.yaml'), findsWidgets);
      expect(find.byKey(const Key('routing-app-scope')),
          desktop ? findsNothing : findsOneWidget);
      expect(find.textContaining('app scope here'),
          desktop ? findsNothing : findsOneWidget);
      expect(find.textContaining('Manage proxy strategy here'),
          desktop ? findsOneWidget : findsNothing);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets('desktop readiness uses the proxy listener at both widths',
      (tester) async {
    final card = ReadinessCard(
      profile: null,
      runtimeConfig: null,
      tunnelStatus: tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          ingressActive: true,
          nativeOwnerConfirmed: true,
          controlEndpointActive: false),
      notificationPermission: NotificationPermissionView(
          required: true, requested: true, granted: false),
      onOpenAppSettings: () =>
          fail('Desktop has no Android notification settings'),
    );
    for (final width in [360.0, 700.0]) {
      await tester.pumpWidget(
          _app(SizedBox(width: width, child: card), TargetPlatform.linux));
      expect(find.byType(ReadinessRow), findsNWidgets(3));
      expect(find.text('Local proxy running'), findsOneWidget);
      expect(find.text('Notification permission missing'), findsNothing);
      expect(find.byType(OutlinedButton), findsNothing);
    }
  });

  testWidgets(
      'desktop file dialog opens a path, preserves pasted YAML and exports exact report bytes',
      (tester) async {
    final dir = Directory.systemTemp.createTempSync('np6b-files-');
    addTearDown(() => dir.deleteSync(recursive: true));
    final source = File('${dir.path}/rules.yaml')
      ..writeAsStringSync('mode: rule\n');
    final dest = File('${dir.path}/report.txt');
    final key = GlobalKey<NavigatorState>();
    final dialogs = DesktopFileDialogs(key);
    await tester.pumpWidget(
        _app(const SizedBox.shrink(), TargetPlatform.linux, key: key));
    Future<void> submit(String label) async {
      // File I/O and its completion run on the real event loop.
      final button =
          tester.widget<FilledButton>(find.widgetWithText(FilledButton, label));
      await tester.runAsync(button.onPressed! as Future<void> Function());
      await tester.pumpAndSettle();
    }

    final picked = dialogs.pick();
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), source.path);
    await submit('Preview');
    expect(await picked, (name: 'rules.yaml', content: 'mode: rule\n'));
    final pasted = dialogs.pick();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Paste YAML'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'rules: []\n');
    await submit('Preview');
    expect(await pasted, (name: 'desktop-inline', content: 'rules: []\n'));
    final saved = dialogs.save('report.txt', 'redacted report\n');
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), source.path);
    await submit('Save');
    expect(source.readAsStringSync(), 'mode: rule\n');
    expect(find.byType(DesktopFileDialog), findsOneWidget);
    await tester.enterText(find.byType(TextField), dest.path);
    await submit('Save');
    expect((await saved)?.path, dest.path);
    expect(dest.readAsStringSync(), 'redacted report\n');
    final cancelled = dialogs.pick();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(await cancelled, isNull);
  });
}
