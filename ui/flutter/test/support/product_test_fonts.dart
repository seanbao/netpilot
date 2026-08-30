import 'dart:io';

import 'package:flutter/services.dart';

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
