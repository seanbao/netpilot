import 'dart:io';
import 'dart:ui' show Tristate;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter/services.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/app/netpilot_app.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/design/experience_navigation.dart';

import 'support/control_v1_test_support.dart';

void main() {
  test('single brand theme freezes semantic product tokens', () {
    final theme = NetPilotTheme.data();

    expect(theme.brightness, Brightness.light);
    expect(theme.colorScheme.primary, NetPilotTheme.brand);
    expect(theme.colorScheme.primaryContainer, const Color(0xffeff4ff));
    expect(theme.scaffoldBackgroundColor, NetPilotTheme.canvas);
    expect(theme.appBarTheme.toolbarHeight, 54);
    expect(theme.appBarTheme.shape,
        const Border(bottom: BorderSide(color: NetPilotTheme.hairline)));
    expect(theme.appBarTheme.titleTextStyle?.fontSize, 16.5);
    expect(theme.inputDecorationTheme.fillColor, NetPilotTheme.fieldSurface);
    expect(theme.cardTheme.elevation, 0);
    expect(theme.cardTheme.surfaceTintColor, Colors.transparent);
    expect(
      (theme.cardTheme.shape as RoundedRectangleBorder).borderRadius,
      BorderRadius.circular(NetPilotRadii.card),
    );
    expect(
      theme.filledButtonTheme.style?.minimumSize?.resolve({}),
      const Size(64, 48),
    );
    expect(
      theme.navigationBarTheme.labelBehavior,
      NavigationDestinationLabelBehavior.alwaysShow,
    );
    expect(NetPilotLayout.minimumTouchTarget, 48);
  });

  test('shared controls and state colors retain readable contrast', () {
    final theme = NetPilotTheme.data();
    final colors = theme.colorScheme;
    final pairs = [
      (colors.primary, colors.onPrimary),
      (colors.primaryContainer, colors.onPrimaryContainer),
      (colors.primaryContainer, colors.primary),
      (colors.secondaryContainer, colors.onSecondaryContainer),
      (theme.appBarTheme.backgroundColor!, theme.appBarTheme.foregroundColor!),
      (colors.surface, colors.onSurface),
      (colors.surface, colors.onSurfaceVariant),
      (colors.surfaceContainerHighest, colors.onSurfaceVariant),
      (NetPilotTheme.graphDeep, NetPilotTheme.graphInk),
      (NetPilotTheme.graphBlue, NetPilotTheme.graphMuted),
      (const Color(0xffeef2f7), NetPilotTheme.graphMuted),
      (Colors.white, NetPilotTheme.brand),
      (NetPilotTheme.graphBlue, NetPilotTheme.engineNavy),
      (NetPilotTheme.fieldSurface, NetPilotTheme.graphMuted),
      (NetPilotTheme.obsidian, Colors.white),
      (colors.surfaceContainerHighest, NetPilotTheme.healthy),
      (colors.surfaceContainerHighest, NetPilotTheme.caution),
      (colors.surfaceContainerHighest, NetPilotTheme.problem),
      (colors.tertiaryContainer, NetPilotTheme.healthy),
      (NetPilotTheme.cautionSurface, NetPilotTheme.caution),
      (colors.errorContainer, colors.error),
    ];
    for (final (background, foreground) in pairs) {
      expect(
        _contrast(background, foreground),
        greaterThanOrEqualTo(4.5),
        reason: '$foreground on $background',
      );
    }
  });

  testWidgets(
      'segmented control exposes selection and follows keyboard focus in both directions',
      (tester) async {
    var selected = 0;
    await tester.pumpWidget(MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: StatefulBuilder(
              builder: (context, setState) => ExperienceSegmentedControl<int>(
                    selected: selected,
                    onChanged: (value) => setState(() => selected = value),
                    segments: const [
                      ButtonSegment(value: 0, label: Text('List')),
                      ButtonSegment(value: 1, label: Text('Map'))
                    ],
                  )),
        )));
    await tester.sendKeyEvent(LogicalKeyboardKey.tab);
    await tester.pumpAndSettle();
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowRight);
    await tester.pumpAndSettle();
    expect(selected, 1);
    final button = find.widgetWithText(TextButton, 'Map');
    expect(tester.widget<TextButton>(button).focusNode!.hasFocus, isTrue);
    expect(
        tester
            .getSemantics(button)
            .getSemanticsData()
            .flagsCollection
            .isSelected,
        Tristate.isTrue);
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowLeft);
    await tester.pumpAndSettle();
    expect(selected, 0);
  });

  testWidgets('NetPilotApp exposes no alternate day or night theme', (
    tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: testNetPilotBridge()));

    final app = tester.widget<MaterialApp>(find.byType(MaterialApp));
    expect(app.themeMode, ThemeMode.light);
    expect(app.darkTheme, isNull);
    expect(app.theme?.brightness, Brightness.light);
    expect(app.theme?.colorScheme.primary, NetPilotTheme.brand);
  });

  testWidgets('primary destinations use the same workspace palette',
      (tester) async {
    tester.view.physicalSize = const Size(400, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    MockBridge.reset();
    await tester.pumpWidget(NetPilotApp(bridge: testNetPilotBridge()));
    await tester.pumpAndSettle();
    for (final destination in [
      activityDestinationIdentifier,
      profilesDestinationIdentifier,
      connectionDestinationIdentifier,
    ]) {
      await tester.tap(find.bySemanticsIdentifier(destination));
      await tester.pumpAndSettle();
      final theme = Theme.of(tester.element(find.byType(AppBar)));
      expect(theme.colorScheme.primary, NetPilotTheme.brand);
      expect(theme.scaffoldBackgroundColor, NetPilotTheme.canvas);
      expect(theme.appBarTheme.backgroundColor, Colors.white);
      expect(tester.takeException(), isNull);
    }
  });

  test('Android splash uses the startup palette and launcher drawable', () {
    final launcher = File(
      'android/app/src/main/res/drawable/ic_launcher.xml',
    ).readAsStringSync();
    final launchBackground = File(
      'android/app/src/main/res/drawable/launch_background.xml',
    ).readAsStringSync();
    final androidColors = File(
      'android/app/src/main/res/values/colors.xml',
    ).readAsStringSync();

    expect(
      File('android/app/src/main/res/values-night/styles.xml').existsSync(),
      isFalse,
    );
    expect(launcher, isNot(contains('@color/netpilot_accent')));
    expect(launchBackground, contains('@color/netpilot_canvas'));
    expect(launchBackground, contains('@drawable/ic_launcher'));
    for (final (name, expected) in [
      ('netpilot_canvas', NetPilotTheme.canvas),
      ('netpilot_brand_deep', NetPilotTheme.brandDeep),
    ]) {
      final match = RegExp('<color name="$name">#([0-9A-Fa-f]{8})</color>')
          .firstMatch(androidColors);
      expect(match, isNotNull);
      expect(Color(int.parse(match!.group(1)!, radix: 16)), expected);
    }
  });

  test('Android system bar icons contrast with the startup canvas', () {
    expect(_contrast(NetPilotTheme.canvas, Colors.black),
        greaterThanOrEqualTo(4.5));
    expect(_contrast(NetPilotTheme.brandDeep, Colors.white),
        greaterThanOrEqualTo(4.5));
  });
}

double _contrast(Color first, Color second) {
  final firstLuminance = first.computeLuminance();
  final secondLuminance = second.computeLuminance();
  final lighter =
      firstLuminance > secondLuminance ? firstLuminance : secondLuminance;
  final darker =
      firstLuminance > secondLuminance ? secondLuminance : firstLuminance;
  return (lighter + 0.05) / (darker + 0.05);
}
