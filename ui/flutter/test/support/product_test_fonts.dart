import 'dart:io';

import 'package:flutter/services.dart';

/// Deterministic real Latin/CJK glyphs for product layout and image review.
/// The alias matches Material's Android text family; this is a test font only.
Future<void> loadProductTestFonts() async {
  final text = FontLoader('Roboto')
    ..addFont(File('test/fonts/NetPilotTestSans-Regular.otf')
        .readAsBytes()
        .then(ByteData.sublistView));
  await text.load();
  final icons = FontLoader('MaterialIcons')
    ..addFont(rootBundle.load('fonts/MaterialIcons-Regular.otf'));
  await icons.load();
}
