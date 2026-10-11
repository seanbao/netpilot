import 'package:netpilot/bridge/control_v1_client.dart'
    show ControlV1PlatformSettingsDestination;
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/home_controller.dart';

import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);

  for (final language in AppLanguage.values) {
    for (final scale in [1.2, 1.3]) {
      testWidgets(
          'Android battery settings and live status at $language $scale',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(320, 640);
        addTearDown(tester.view.reset);
        final bridge = _BatterySettingsBridge();
        final controller = HomeController(bridge: bridge);
        try {
          await controller.syncHostDiagnostics();
          await tester.pumpWidget(_settingsSurface(
            language: language,
            scale: scale,
            platform: TargetPlatform.android,
            child: Builder(
              builder: (context) => TextButton(
                onPressed: () =>
                    showNetPilotSettingsSheet(context, controller: controller),
                child: const Text('Settings entry'),
              ),
            ),
          ));
          await tester.tap(find.text('Settings entry'));
          await tester.pumpAndSettle();

          final t = AppStrings(language);
          expect(find.text(t.backgroundReliability), findsOneWidget);
          expect(find.text(t.backgroundBatteryOptimized), findsOneWidget);
          final button =
              find.widgetWithText(TextButton, t.openBackgroundBatterySettings);
          await tester.ensureVisible(button);
          await tester.pumpAndSettle();
          expect(tester.getSize(button).height, greaterThanOrEqualTo(48));
          expect(tester.getSize(button).width, greaterThanOrEqualTo(48));
          await tester.tap(button);
          await tester.pumpAndSettle();
          expect(bridge.launchCount, 1);
          expect(find.text(t.appDetailsBatterySettingsOpened), findsOneWidget);
          bridge.destination = ControlV1PlatformSettingsDestination.general;
          await tester.ensureVisible(button);
          await tester.tap(button);
          await tester.pumpAndSettle();
          expect(find.text(t.systemBatterySettingsOpened), findsOneWidget);

          for (final (state, label) in [
            (
              AndroidBatteryOptimizationStateView.exempt,
              t.backgroundBatteryExempt
            ),
            (
              AndroidBatteryOptimizationStateView.notApplicable,
              t.backgroundBatteryNotApplicable
            ),
            (null, t.backgroundBatteryUnavailable),
          ]) {
            bridge.batteryOptimization = state;
            await controller.syncHostDiagnostics();
            await tester.pumpAndSettle();
            expect(find.text(label), findsOneWidget);
            expect(find.text(t.backgroundBatteryOptimized), findsNothing);
          }
          expect(tester.takeException(), isNull);
          await tester.pumpWidget(const SizedBox.shrink());
        } finally {
          controller.dispose();
        }
      });
    }
  }

  for (final platform in [TargetPlatform.linux, TargetPlatform.windows]) {
    testWidgets('background reliability is Android-only on $platform',
        (tester) async {
      await tester.pumpWidget(_settingsSurface(
        language: AppLanguage.en,
        platform: platform,
        scale: 1.3,
        child: AppSettingsSheet(
          batteryOptimization: AndroidBatteryOptimizationStateView.exempt,
          onOpenBatterySettings: () {},
        ),
      ));
      await tester.pumpAndSettle();
      const t = AppStrings(AppLanguage.en);
      expect(find.text(t.backgroundReliability), findsNothing);
      expect(find.text(t.openBackgroundBatterySettings), findsNothing);
    });
  }
}

Widget _settingsSurface({
  required AppLanguage language,
  required double scale,
  required TargetPlatform platform,
  required Widget child,
}) =>
    AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      desktopPlatform: platform == TargetPlatform.android ? null : platform,
      child: MaterialApp(
        theme: NetPilotTheme.data().copyWith(platform: platform),
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(context)
              .copyWith(textScaler: TextScaler.linear(scale)),
          child: child!,
        ),
        home: Scaffold(body: child),
      ),
    );

class _BatterySettingsBridge extends NetPilotBridge {
  _BatterySettingsBridge()
      : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'battery-settings-test',
        );

  AndroidBatteryOptimizationStateView? batteryOptimization =
      AndroidBatteryOptimizationStateView.notExempt;
  int launchCount = 0;
  var destination = ControlV1PlatformSettingsDestination.applicationDetails;

  @override
  Future<HostDiagnosticsView> hostDiagnostics() async => HostDiagnosticsView(
        platform: AndroidHostDiagnosticsView(
          batteryOptimization: batteryOptimization,
        ),
      );

  @override
  Future<ControlV1PlatformSettingsDestination> openPlatformSettings(
      ControlV1PlatformSettingsDestination requested) async {
    expect(requested, ControlV1PlatformSettingsDestination.batteryOptimization);
    launchCount++;
    return destination;
  }
}
