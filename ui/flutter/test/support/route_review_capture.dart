import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';

const routeReviewBoundary = Key('review-viewport');
Future<void> captureRouteReview(WidgetTester t, String name) async {
  final dir = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  if (dir == null) return;
  final target =
      t.renderObject<RenderRepaintBoundary>(find.byKey(routeReviewBoundary));
  await t.runAsync(() async {
    final image = await target.toImage();
    try {
      final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
      await Directory(dir).create(recursive: true);
      await File('$dir/$name.png').writeAsBytes(bytes!.buffer.asUint8List());
    } finally {
      image.dispose();
    }
  });
}
