import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/design/netpilot_mark.dart';

import 'support/product_test_fonts.dart';

const _launcherDensities = [
  ('mdpi', 48),
  ('hdpi', 72),
  ('xhdpi', 96),
  ('xxhdpi', 144),
  ('xxxhdpi', 192),
];

void main() {
  setUpAll(loadProductTestFonts);

  test('Android launcher, splash and tile share the route geometry', () {
    final launcher = _vector('ic_launcher');
    final tile = _vector('ic_quick_settings_netpilot');
    final foreground = _vector('netpilot_launcher_foreground');
    final background = _vector('netpilot_launcher_background');
    final monochrome = _vector('netpilot_launcher_monochrome');
    final launcherPaths = _shapes(launcher);
    final tilePaths = _shapes(tile);
    expect(launcherPaths, hasLength(2));
    expect(tilePaths, hasLength(2));
    expect(launcher, contains('#FF0A193A'));
    expect(launcher, contains('#FF1141B8'));
    expect(launcher, contains('#FF1662FF'));
    expect(background, contains('#FF0A193A'));
    expect(background, contains('#FF1141B8'));
    expect(background, contains('#FF1662FF'));
    expect(_shapes(foreground), launcherPaths);
    expect(tilePaths, [
      for (final shape in launcherPaths)
        shape.replaceAll('#FF5CE1FF', '#99FFFFFF'),
    ]);
    expect(_attribute(launcherPaths.first, 'fillColor'), '#FFFFFFFF');
    expect(_attribute(launcherPaths.last, 'fillColor'), '#FF5CE1FF');
    expect(_attribute(foreground, 'pivotX'), '54');
    expect(_attribute(foreground, 'pivotY'), '54');
    expect(_attribute(foreground, 'scaleX'), '0.74');
    expect(_attribute(foreground, 'scaleY'), '0.74');
    expect(_attribute(monochrome, 'inset'), '13%');
    expect(_attribute(monochrome, 'drawable'),
        '@drawable/ic_quick_settings_netpilot');
    for (final source in [launcher, tile, foreground, background]) {
      expect(_attribute(source, 'viewportWidth'), '108');
      expect(_attribute(source, 'viewportHeight'), '108');
    }
    expect(
        File('android/app/src/main/res/drawable/launch_background.xml')
            .readAsStringSync(),
        contains('android:drawable="@drawable/ic_launcher"'));
    final manifest =
        File('android/app/src/main/AndroidManifest.xml').readAsStringSync();
    expect(manifest, contains('android:icon="@mipmap/ic_launcher"'));
    expect(manifest, contains('android:roundIcon="@mipmap/ic_launcher"'));
    for (final api in [26, 33]) {
      final adaptive =
          File('android/app/src/main/res/mipmap-anydpi-v$api/ic_launcher.xml')
              .readAsStringSync();
      expect(
          adaptive,
          contains(
              '<background android:drawable="@drawable/netpilot_launcher_background"'));
      expect(
          adaptive,
          contains(
              '<foreground android:drawable="@drawable/netpilot_launcher_foreground"'));
      if (api == 33) {
        expect(
            adaptive,
            contains(
                '<monochrome android:drawable="@drawable/netpilot_launcher_monochrome"'));
      }
    }
    expect(manifest,
        contains('android:icon="@drawable/ic_quick_settings_netpilot"'));
  });

  testWidgets('decorative path mark stays compact at actual icon sizes',
      (tester) async {
    for (final size in [24.0, 28.0, 32.0, 48.0, 72.0, 108.0]) {
      await tester.pumpWidget(MaterialApp(
        home: Center(child: NetPilotMark(size: size)),
      ));
      expect(tester.getSize(find.byType(NetPilotMark)), Size.square(size));
      expect(find.byType(ExcludeSemantics), findsWidgets);
      expect(tester.takeException(), isNull);
    }
  });

  testWidgets('Flutter mark matches actual Android path geometry and colors',
      (tester) async {
    const key = Key('route-mark');
    await tester.pumpWidget(const MaterialApp(
      home: Center(
        child: RepaintBoundary(key: key, child: NetPilotMark(size: 108)),
      ),
    ));
    await tester.pump();
    final boundary =
        tester.renderObject<RenderRepaintBoundary>(find.byKey(key));
    await tester.runAsync(() async {
      final rendered = await boundary.toImage(pixelRatio: 1);
      final actual =
          await rendered.toByteData(format: ui.ImageByteFormat.rawRgba);
      final recorder = ui.PictureRecorder();
      final canvas = Canvas(recorder);
      final launcherXml = _vector('ic_launcher');
      final gradientColors = RegExp(r'android:color="(#[0-9A-Fa-f]{8})"')
          .allMatches(launcherXml)
          .map((m) => Color(int.parse(m.group(1)!.substring(1), radix: 16)))
          .toList();
      final gradientStops = RegExp(r'android:offset="([0-9.]+)"')
          .allMatches(launcherXml)
          .map((m) => double.parse(m.group(1)!))
          .toList();
      canvas.drawRect(
        const Rect.fromLTWH(0, 0, 108, 108),
        Paint()
          ..shader = LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors: gradientColors,
            stops: gradientStops,
          ).createShader(const Rect.fromLTWH(0, 0, 108, 108)),
      );
      for (final shape in _shapes(launcherXml)) {
        final stroke = _optionalAttribute(shape, 'strokeColor');
        final color = stroke ?? _attribute(shape, 'fillColor');
        final paint = Paint()
          ..color = Color(int.parse(color.substring(1), radix: 16));
        if (stroke != null) {
          paint
            ..style = PaintingStyle.stroke
            ..strokeWidth = double.parse(_attribute(shape, 'strokeWidth'))
            ..strokeCap = StrokeCap.round
            ..strokeJoin = StrokeJoin.round;
        }
        canvas.drawPath(_androidMarkPath(_attribute(shape, 'pathData')), paint);
      }
      final picture = recorder.endRecording();
      final expectedImage = await picture.toImage(108, 108);
      final expected =
          await expectedImage.toByteData(format: ui.ImageByteFormat.rawRgba);
      // Background corner curves use Android's native vector representation.
      // Compare every foreground pixel, including the endpoints and antialiasing.
      for (var y = 16; y < 92; y++) {
        for (var x = 16; x < 92; x++) {
          final offset = (y * 108 + x) * 4;
          expect(actual!.getUint32(offset), expected!.getUint32(offset),
              reason: 'Android/Flutter path differs at ($x,$y)');
        }
      }
      rendered.dispose();
      expectedImage.dispose();
      picture.dispose();
    });
  });

  testWidgets('launcher PNG fallbacks match the same Flutter painter',
      (tester) async {
    final update =
        Platform.environment['NETPILOT_UPDATE_LAUNCHER_ICONS'] == '1';
    for (final (density, dimension) in _launcherDensities) {
      final key = ValueKey('launcher-$density');
      await tester.pumpWidget(MaterialApp(
        home: Center(
          child: RepaintBoundary(
            key: key,
            child: NetPilotMark(size: dimension.toDouble()),
          ),
        ),
      ));
      await tester.pump();
      final boundary =
          tester.renderObject<RenderRepaintBoundary>(find.byKey(key));
      await tester.runAsync(() async {
        final rendered = await boundary.toImage(pixelRatio: 1);
        final file =
            File('android/app/src/main/res/mipmap-$density/ic_launcher.png');
        if (update) {
          final png = await rendered.toByteData(format: ui.ImageByteFormat.png);
          await file.writeAsBytes(png!.buffer.asUint8List());
        }
        final codec = await ui.instantiateImageCodec(await file.readAsBytes());
        final saved = (await codec.getNextFrame()).image;
        expect(saved.width, dimension);
        expect(saved.height, dimension);
        final expected =
            await rendered.toByteData(format: ui.ImageByteFormat.rawRgba);
        final actual =
            await saved.toByteData(format: ui.ImageByteFormat.rawRgba);
        expect(actual!.buffer.asUint8List(), expected!.buffer.asUint8List(),
            reason: '$density launcher differs from the current brand painter. '
                'Regenerate explicitly with NETPILOT_UPDATE_LAUNCHER_ICONS=1.');
        saved.dispose();
        rendered.dispose();
        codec.dispose();
      });
    }
  });

  testWidgets('render current brand for visual review', (tester) async {
    const key = Key('mark-preview');
    await tester.pumpWidget(MaterialApp(
      theme: NetPilotTheme.data(),
      home: const Center(
        child: RepaintBoundary(
          key: key,
          child: Material(
            color: NetPilotTheme.canvas,
            child: SizedBox(
              width: 360,
              height: 320,
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  NetPilotMark(size: 108),
                  SizedBox(height: 28),
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      NetPilotMark(size: 24),
                      SizedBox(width: 10),
                      Text('NetPilot',
                          style: TextStyle(
                              fontSize: 20, fontWeight: FontWeight.w700)),
                    ],
                  ),
                  SizedBox(height: 24),
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.center,
                    children: [
                      NetPilotMark(size: 24),
                      SizedBox(width: 24),
                      NetPilotMark(size: 32),
                      SizedBox(width: 24),
                      NetPilotMark(size: 48),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    ));
    await tester.pump();
    expect(tester.takeException(), isNull);
    final directory = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
    if (directory != null) {
      final boundary =
          tester.renderObject<RenderRepaintBoundary>(find.byKey(key));
      await tester.runAsync(() async {
        final image = await boundary.toImage(pixelRatio: 2);
        final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
        await Directory(directory).create(recursive: true);
        await File('$directory/netpilot-brand-mark.png')
            .writeAsBytes(bytes!.buffer.asUint8List());
        image.dispose();
      });
    }
  });
}

String _vector(String name) =>
    File('android/app/src/main/res/drawable/$name.xml').readAsStringSync();

List<String> _shapes(String xml) => RegExp(r'<path\b[^>]*/>')
    .allMatches(xml)
    .map((match) => match.group(0)!.replaceAll(RegExp(r'\s+'), ' '))
    .toList();

String _attribute(String xml, String name) => _optionalAttribute(xml, name)!;

String? _optionalAttribute(String xml, String name) =>
    RegExp('android:$name="([^"]+)"').firstMatch(xml)?.group(1);

// Parse the current Android vector's path commands independently of Flutter.
// Reject unexpected commands rather than treating a changed shape as equivalent.
Path _androidMarkPath(String data) {
  final tokens = RegExp(r'[A-Za-z]|-?\d+(?:\.\d+)?')
      .allMatches(data)
      .map((match) => match.group(0)!)
      .toList();
  final path = Path();
  var index = 0;
  double number() => double.parse(tokens[index++]);
  while (index < tokens.length) {
    switch (tokens[index++]) {
      case 'M':
        final x = number();
        final y = number();
        path.moveTo(x, y);
      case 'C':
        final x1 = number(), y1 = number(), x2 = number(), y2 = number();
        final x = number();
        final y = number();
        path.cubicTo(x1, y1, x2, y2, x, y);
      case 'L':
        final x = number();
        final y = number();
        path.lineTo(x, y);
      case 'A':
        final radius = Radius.elliptical(number(), number());
        final rotation = number();
        final largeArc = number() == 1;
        final clockwise = number() == 1;
        final x = number();
        final y = number();
        path.arcToPoint(Offset(x, y),
            radius: radius,
            rotation: rotation,
            largeArc: largeArc,
            clockwise: clockwise);
      case 'Z':
        path.close();
      default:
        throw const FormatException('unsupported mark path command');
    }
  }
  return path;
}
