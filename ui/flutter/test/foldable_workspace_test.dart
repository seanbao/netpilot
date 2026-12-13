import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_app.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/design/experience_navigation.dart';
import 'package:netpilot/design/foldable_workspace.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/profile/profile_widgets.dart';

import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';

const workKey = ValueKey('fold-workspace');
const companionKey = ValueKey('fold-companion');

ui.DisplayFeature feature(Rect bounds, ui.DisplayFeatureType type,
        ui.DisplayFeatureState state) =>
    ui.DisplayFeature(bounds: bounds, type: type, state: state);

void main() {
  setUpAll(loadProductTestFonts);

  testWidgets(
      'cover, large inner and wide inner keep one workspace and one action',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
    tester.view.physicalSize = const Size(320, 760);
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    final homeState = tester.state(find.byType(HomeScreen));
    for (final (size, inToolbar) in [
      (const Size(320, 760), false),
      (const Size(480, 720), false),
      (const Size(600, 840), true),
      (const Size(660, 840), true),
      (const Size(780, 828), true),
      (const Size(960, 660), true),
      (const Size(1200, 800), true),
    ]) {
      tester.view.physicalSize = size;
      await tester.pumpAndSettle();
      final navigation = tester.getRect(find.byType(ExperienceNavigation));
      final body =
          tester.getRect(find.byKey(const ValueKey('home-workspace-body')));
      expect(body.width, size.width);
      if (inToolbar) {
        expect(navigation.bottom, lessThanOrEqualTo(body.top));
        expect(navigation.center.dx, closeTo(body.center.dx, .1));
        expect(navigation.height, greaterThanOrEqualTo(48));
      } else {
        expect(navigation.top, greaterThanOrEqualTo(body.bottom));
      }
      final ribbon =
          tester.getRect(find.byKey(const ValueKey('home-connection-ribbon')));
      final details =
          tester.getRect(find.byKey(const ValueKey('simple-home-page')));
      expect(ribbon.bottom, lessThanOrEqualTo(details.top));
      expect(
          find.byKey(const ValueKey('home-connection-summary')), findsNothing);
      final start =
          find.bySemanticsIdentifier('netpilot.start_tunnel').hitTestable();
      expect(start, findsOneWidget);
      expect(ribbon.contains(tester.getCenter(start)), isTrue);
      expect(tester.state(find.byType(HomeScreen)), same(homeState));
      expect(tester.takeException(), isNull);
    }
    tester.view.physicalSize = const Size(860, 720);
    tester.view.displayFeatures = [
      feature(const Rect.fromLTWH(420, 0, 20, 720), ui.DisplayFeatureType.hinge,
          ui.DisplayFeatureState.unknown)
    ];
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: find.byKey(companionKey), matching: find.text('Daily')),
        findsOneWidget);
    expect(find.text('NetPilot'), findsOneWidget,
        reason: 'The paired task header identifies the workspace.');
    expect(find.bySemanticsIdentifier('netpilot.start_tunnel').hitTestable(),
        findsOneWidget);
    // Change workspace on the inner screen, open a production modal, then fold.
    await tester.tap(find.bySemanticsIdentifier(profilesDestinationIdentifier));
    await tester.pumpAndSettle();
    await tester
        .tap(find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(tester.getRect(find.byType(BottomSheet)).left,
        greaterThanOrEqualTo(440));
    tester.view.physicalSize = const Size(320, 760);
    tester.view.displayFeatures = [];
    await tester.pumpAndSettle();
    expect(find.byType(BottomSheet), findsOneWidget);
    final ctx = tester.element(find.byType(BottomSheet));
    Navigator.of(ctx).pop();
    await tester.pumpAndSettle();
    expect(tester.widget<HomeShell>(find.byType(HomeShell)).route,
        HomeRoute.advancedProfiles);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'real rename dialog retains text, selection and route across book and tabletop with keyboard',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(360, 768);
    addTearDown(tester.view.reset);
    final returns = <String?>[];
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            builder: (context, child) => FoldableWorkspace(
                companion: const SizedBox.expand(), child: child!),
            home: Builder(
                builder: (ctx) => Scaffold(
                    body: Center(
                        child: TextButton(
                            onPressed: () async {
                              returns.add(await showDialog<String>(
                                  context: ctx,
                                  builder: (_) => const RenameProfileDialog(
                                      initialName: 'Daily')));
                            },
                            child: const Text('edit'))))))));
    await tester.tap(find.text('edit'));
    await tester.pumpAndSettle();
    final editor = tester.state<EditableTextState>(find.byType(EditableText));
    await tester.enterText(find.byType(TextField), 'Home routes');
    editor.widget.controller.selection =
        const TextSelection(baseOffset: 1, extentOffset: 4);
    Future<void> check(
        Size size, List<ui.DisplayFeature> features, Rect expected,
        {double keyboard = 0}) async {
      tester.view.physicalSize = size;
      tester.view.displayFeatures = features;
      tester.view.viewInsets = FakeViewPadding(bottom: keyboard);
      await tester.pumpAndSettle();
      expect(tester.getRect(find.byKey(workKey)), expected);
      final ctx = tester.element(find.byType(AlertDialog));
      expect(MediaQuery.sizeOf(ctx), expected.size);
      final field = tester.getRect(find.byType(TextField));
      expect(expected.contains(field.center), isTrue);
      expect(field.bottom, lessThanOrEqualTo(size.height - keyboard));
      expect(tester.state(find.byType(EditableText)), same(editor));
      expect(editor.widget.controller.text, 'Home routes');
      expect(editor.widget.controller.selection,
          const TextSelection(baseOffset: 1, extentOffset: 4));
      expect(editor.widget.focusNode.hasFocus, isTrue);
      expect(returns, isEmpty);
      expect(tester.takeException(), isNull);
    }

    final book = feature(const Rect.fromLTWH(420, 0, 20, 720),
        ui.DisplayFeatureType.hinge, ui.DisplayFeatureState.unknown);
    await check(
        const Size(860, 720), [book], const Rect.fromLTWH(440, 0, 420, 720));
    final table = feature(const Rect.fromLTWH(0, 360, 860, 0),
        ui.DisplayFeatureType.fold, ui.DisplayFeatureState.postureHalfOpened);
    await check(
        const Size(860, 720), [table], const Rect.fromLTWH(0, 360, 860, 360));
    await check(
        const Size(860, 720), [table], const Rect.fromLTWH(0, 0, 860, 360),
        keyboard: 340);
    final flat = feature(const Rect.fromLTWH(430, 0, 0, 720),
        ui.DisplayFeatureType.fold, ui.DisplayFeatureState.postureFlat);
    await check(
        const Size(860, 720), [flat], const Rect.fromLTWH(0, 0, 860, 720));
    expect(find.byKey(companionKey), findsNothing);
    await tester.tap(find.widgetWithText(FilledButton, '重命名配置'));
    await tester.pumpAndSettle();
    expect(returns, ['Home routes']);
  });
}
