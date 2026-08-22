import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_app.dart';
import 'package:netpilot/app/netpilot_theme.dart';

import 'support/control_v1_test_support.dart';

void main() {
  test('single brand theme freezes semantic product tokens', () {
    final theme = NetPilotTheme.data();

    expect(theme.brightness, Brightness.light);
    expect(theme.colorScheme.primary, NetPilotTheme.brand);
    expect(theme.colorScheme.onPrimary, Colors.white);
    expect(theme.colorScheme.primaryContainer, const Color(0xffedf5d8));
    expect(theme.scaffoldBackgroundColor, NetPilotTheme.canvas);
    expect(theme.cardTheme.elevation, 0.5);
    expect(theme.cardTheme.surfaceTintColor, Colors.transparent);
    expect(
      (theme.cardTheme.shape as RoundedRectangleBorder).borderRadius,
      BorderRadius.circular(NetPilotRadii.card),
    );
    expect(
      theme.filledButtonTheme.style?.minimumSize?.resolve({}),
      const Size(64, 52),
    );
    expect(
      theme.navigationBarTheme.labelBehavior,
      NavigationDestinationLabelBehavior.alwaysShow,
    );
    expect(NetPilotLayout.minimumTouchTarget, 48);
  });

  test('olive-lime semantic pairs retain readable contrast', () {
    final colors = NetPilotTheme.data().colorScheme;

    expect(
        _contrast(colors.primary, colors.onPrimary), greaterThanOrEqualTo(4.5));
    expect(
      _contrast(colors.primaryContainer, colors.onPrimaryContainer),
      greaterThanOrEqualTo(4.5),
    );
    expect(
        _contrast(colors.surface, colors.onSurface), greaterThanOrEqualTo(4.5));
    expect(
      _contrast(colors.surface, colors.onSurfaceVariant),
      greaterThanOrEqualTo(4.5),
    );
  });

  testWidgets('NetPilotApp exposes no alternate day or night theme', (
    tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: testNetPilotBridge()));

    final app = tester.widget<MaterialApp>(find.byType(MaterialApp));
    expect(app.themeMode, ThemeMode.light);
    expect(app.darkTheme, isNull);
    expect(app.theme?.colorScheme.primary, NetPilotTheme.brand);
  });

  test('Android launch surface and launcher icon use the same brand system',
      () {
    final manifest =
        File('android/app/src/main/AndroidManifest.xml').readAsStringSync();
    final launcher = File(
      'android/app/src/main/res/drawable/ic_launcher.xml',
    ).readAsStringSync();
    final quickSettings = File(
      'android/app/src/main/res/drawable/ic_quick_settings_netpilot.xml',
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
    expect(manifest, contains('android:icon="@drawable/ic_launcher"'));
    expect(launcher, contains('#FFB8DD6D'));
    expect(launcher, contains('M34,25V83M34,49H46C62,49 73,42 73,27'));
    expect(launcher, contains('#FF52643E'));
    expect(quickSettings, contains('M7,5V19M7,10H10C14.5,10 17,7.5 17,4'));
    expect(launchBackground, contains('@color/netpilot_canvas'));
    expect(launchBackground, contains('@drawable/ic_launcher'));
    expect(androidColors, contains('#FFF7F8F1'));
  });

  test('Android API 24 navigation fallback matches the readable brand palette',
      () {
    final androidColors = File(
      'android/app/src/main/res/values/colors.xml',
    ).readAsStringSync();
    final color = RegExp(
      r'<color name="netpilot_brand_deep">#([0-9A-Fa-f]{8})</color>',
    ).firstMatch(androidColors);
    expect(color, isNotNull);
    final fallback = Color(int.parse(color!.group(1)!, radix: 16));
    expect(fallback, NetPilotTheme.brandDeep);
    expect(_contrast(fallback, Colors.white), greaterThanOrEqualTo(4.5));
    expect(_contrast(NetPilotTheme.canvas, Colors.black),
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
