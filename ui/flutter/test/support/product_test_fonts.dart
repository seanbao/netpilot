import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart' show precacheImage;
import 'package:flutter_test/flutter_test.dart' show WidgetTester;
import 'package:netpilot/design/relief_background.dart';

/// Decode outside the fake clock before mounting the first frame for capture.
/// pumpAndSettle alone can finish before the engine returns the decoded WebP.
Future<void> precacheReliefBackground(WidgetTester tester) async {
  await tester.runAsync(() => precacheImage(
        ReliefBackground.asset,
        tester.binding.rootElement!,
        onError: (error, _) => throw error,
      ));
}

/// Deterministic real Latin/CJK glyphs for product layout and image review.
/// The alias matches Material's Android text family; this is a test font only.
Future<void> loadProductTestFonts() async {
  final bytes =
      await File('test/fonts/NetPilotTestSans-Regular.otf').readAsBytes();
  final text = FontLoader('Roboto')
    ..addFont(Future.value(ByteData.sublistView(bytes)));
  final mono = FontLoader('monospace')
    ..addFont(Future.value(ByteData.sublistView(bytes)));
  await Future.wait([text.load(), mono.load()]);
  final icons = FontLoader('MaterialIcons')
    ..addFont(rootBundle.load('fonts/MaterialIcons-Regular.otf'));
  await icons.load();
}
