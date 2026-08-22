import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_page_presenter.dart';

import 'support/control_v1_test_support.dart';

void main() {
  for (final outcome in ['switch profile', 'save', 'cancel']) {
    testWidgets('new rule journey: $outcome', (tester) async {
      MockBridge.reset();
      tester.view.physicalSize = const Size(1000, 1600);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final bridge = testNetPilotBridge();
      final first = await bridge.saveProfile(sampleConfig, sourceName: 'First');
      final second = await bridge.saveProfile(
        sampleConfig.replaceFirst('7890', '7891'),
        sourceName: 'Second',
      );
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      await controller.start();
      await controller.selectProfile(controller.state.profiles
          .singleWhere((p) => p.id == first.profileId));
      controller.selectRoute(HomeRoute.advancedRules);
      await tester.pumpWidget(
        AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            home: Scaffold(
              body: Builder(
                builder: (context) => ListenableBuilder(
                  listenable: controller,
                  builder: (context, _) => HomePagePresenter(
                    controller: controller,
                    dialogs: HomeDialogs(context),
                  ).build(context),
                ),
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('新建规则'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).last, 'example.com');

      if (outcome == 'switch profile') {
        await controller.selectProfile(
          controller.state.profiles
              .singleWhere((p) => p.id == second.profileId),
        );
        await tester.pumpAndSettle();
        expect(controller.state.profile?.id, second.profileId);
      }
      if (outcome == 'cancel') {
        await tester.tap(find.widgetWithText(TextButton, '取消'));
      } else {
        await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
      }
      await tester.pumpAndSettle();

      if (outcome == 'save') {
        expect(controller.state.runtimeConfig!.ruleOverlays.single.value,
            'example.com');
      } else {
        expect(controller.state.runtimeConfig!.ruleOverlays, isEmpty);
        await controller.selectProfile(
          controller.state.profiles.singleWhere((p) => p.id == first.profileId),
        );
        expect(controller.state.runtimeConfig!.ruleOverlays, isEmpty);
      }
      await tester.pumpWidget(const SizedBox.shrink());
      controller.dispose();
      await tester.pump();
    });
  }
}
