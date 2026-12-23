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
    for (final (size, scale) in [
      (const Size(320, 640), 1.2),
      (const Size(320, 640), 1.3),
      (const Size(640, 450), 1.0),
    ]) {
      testWidgets('Android battery and app settings at $language $size $scale',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = size;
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
          expect(find.textContaining(t.isZh ? '后台运行权限' : 'background use'),
              findsOneWidget);
          final button =
              find.widgetWithText(TextButton, t.openBackgroundBatterySettings);
          final details =
              find.widgetWithText(TextButton, t.isZh ? '应用详情' : 'App info');
          await tester.ensureVisible(button);
          await tester.pumpAndSettle();
          expect(tester.getSize(button).height, greaterThanOrEqualTo(48));
          expect(tester.getSize(button).width, greaterThanOrEqualTo(48));
          await tester.tap(button);
          await tester.pumpAndSettle();
          expect(bridge.requests,
              [ControlV1PlatformSettingsDestination.batteryOptimization]);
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
            expect(details, findsOneWidget);
            if (state == AndroidBatteryOptimizationStateView.exempt) {
              // An Android battery exemption does not cover every background policy.
              expect(tester.getSize(details).height, greaterThanOrEqualTo(48));
              expect(tester.getSize(details).width, greaterThanOrEqualTo(48));
              for (final (destination, notice) in [
                (
                  ControlV1PlatformSettingsDestination.applicationDetails,
                  t.appDetailsSettingsOpened
                ),
                (
                  ControlV1PlatformSettingsDestination.general,
                  t.systemSettingsOpened
                ),
              ]) {
                bridge.destination = destination;
                await tester.ensureVisible(details);
                await tester.pumpAndSettle();
                await tester.tap(details);
                await tester.pumpAndSettle();
                expect(bridge.requests.last,
                    ControlV1PlatformSettingsDestination.applicationDetails);
                expect(find.text(notice), findsOneWidget);
              }
            }
          }
          expect(bridge.requests, [
            ControlV1PlatformSettingsDestination.batteryOptimization,
            ControlV1PlatformSettingsDestination.batteryOptimization,
            ControlV1PlatformSettingsDestination.applicationDetails,
            ControlV1PlatformSettingsDestination.applicationDetails,
          ]);
          expect(tester.takeException(), isNull);
          await tester.pumpWidget(const SizedBox.shrink());
        } finally {
          controller.dispose();
        }
      });
    }
  }

  for (final platform in [
    TargetPlatform.android,
    TargetPlatform.linux,
    TargetPlatform.windows
  ]) {
    for (final language in AppLanguage.values) {
      testWidgets(
          'startup checks follow host confirmation on $platform in $language',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = platform == TargetPlatform.android
            ? const Size(320, 640)
            : const Size(972, 582);
        addTearDown(tester.view.reset);
        final requested = <bool?>[];
        Future<void> show(bool? enabled, {bool pending = false}) async {
          await tester.pumpWidget(_settingsSurface(
              language: language,
              platform: platform,
              scale: 1.25,
              child: AppSettingsSheet(
                startupChecksEnabled: enabled,
                savingStartupChecks: pending,
                onChangeStartupChecks: (value) async {
                  requested.add(value);
                },
              )));
          await tester.pumpAndSettle();
        }

        final toggle = find.byKey(const Key('startup-checks'));
        await show(true);
        await tester.ensureVisible(toggle);
        expect(tester.widget<SwitchListTile>(toggle).value, isTrue);
        await tester.tap(toggle);
        await show(true, pending: true);
        expect(tester.widget<SwitchListTile>(toggle).onChanged, isNull);
        await show(null);
        final retry = find.byKey(const Key('startup-checks-retry'));
        await tester.ensureVisible(retry);
        await tester.tap(retry);
        await show(false);
        await tester.ensureVisible(toggle);
        expect(tester.widget<SwitchListTile>(toggle).value, isFalse);
        await tester.tap(toggle);
        expect(requested, [false, null, true]);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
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
          onOpenAppSettings: () {},
        ),
      ));
      await tester.pumpAndSettle();
      const t = AppStrings(AppLanguage.en);
      expect(find.text(t.backgroundReliability), findsNothing);
      expect(find.text(t.openBackgroundBatterySettings), findsNothing);
      expect(find.text('App info'), findsNothing);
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
  final requests = <ControlV1PlatformSettingsDestination>[];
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
    requests.add(requested);
    return destination;
  }
}
