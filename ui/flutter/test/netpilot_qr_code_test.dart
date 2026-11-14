import 'dart:ui' as ui;

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/design/netpilot_qr_code.dart';

void main() {
  test('subscription QR fits the Android version 20 symbol byte for byte', () {
    final url = 'https://example.com/feed?key='.padRight(666, 'x');
    final qr = NetPilotQrMatrix.tryEncode(url, maxVersion: 20)!;
    expect(qr.version, 20);
    final modules = [
      for (var y = 0; y < qr.size; y++)
        for (var x = 0; x < qr.size; x++) qr.isDark(x, y) ? 1 : 0,
    ];
    // AndroidQrDecoderTest decodes this exact module vector in both polarities.
    expect(sha256.convert(modules).toString(),
        'c337a12722f6c4e61ac02af973e09875abfed0ab1be15310577855080297d56c');
    expect(NetPilotQrMatrix.tryEncode('${url}x', maxVersion: 20), isNull);
    expect(NetPilotQrMatrix.tryEncode('é${'x' * 663}', maxVersion: 20)?.version,
        20);
    expect(NetPilotQrMatrix.tryEncode('é${'x' * 664}', maxVersion: 20), isNull);
  });

  test('finders, separators, timing, alignment and fixed dark module', () {
    final qr = NetPilotQrMatrix.encode('http://192.168.1.20:7890');
    expect(qr.size, 25);
    const finder = [
      '1111111',
      '1000001',
      '1011101',
      '1011101',
      '1011101',
      '1000001',
      '1111111',
    ];
    for (final (left, top) in [(0, 0), (qr.size - 7, 0), (0, qr.size - 7)]) {
      for (var y = 0; y < 7; y++) {
        final row =
            List.generate(7, (x) => qr.isDark(left + x, top + y) ? 1 : 0);
        expect(row.join(), finder[y], reason: 'finder at ($left, $top)');
      }
    }
    for (var i = 0; i <= 7; i++) {
      expect(qr.isDark(7, i), isFalse);
      expect(qr.isDark(i, 7), isFalse);
    }
    for (var i = 8; i < qr.size - 8; i++) {
      expect(qr.isDark(i, 6), i.isEven, reason: 'horizontal timing');
      expect(qr.isDark(6, i), i.isEven, reason: 'vertical timing');
    }
    expect(qr.isDark(8, qr.size - 8), isTrue, reason: 'fixed dark module');
    expect(qr.isDark(qr.size - 7, qr.size - 7), isTrue);
    expect(qr.isDark(qr.size - 8, qr.size - 8), isFalse);
    expect(qr.isDark(qr.size - 9, qr.size - 9), isTrue);
  });

  test('both format copies carry the same valid level-M mask', () {
    final qr = NetPilotQrMatrix.encode('http://192.168.255.255:65535');
    const mWords = [
      0x5412,
      0x5125,
      0x5e7c,
      0x5b4b,
      0x45f9,
      0x40ce,
      0x4f97,
      0x4aa0
    ];
    final first = _formatWord(qr, [
      for (var i = 0; i <= 5; i++) (8, i),
      (8, 7),
      (8, 8),
      (7, 8),
      for (var x = 5; x >= 0; x--) (x, 8),
    ]);
    final second = _formatWord(qr, [
      for (var i = 1; i <= 8; i++) (qr.size - i, 8),
      for (var i = 7; i >= 1; i--) (8, qr.size - i),
    ]);
    expect(first, isIn(mWords));
    expect(second, first);
  });

  test('byte capacity selects the smallest version through version 6', () {
    const maxBytes = [14, 26, 42, 62, 84, 106];
    for (var i = 0; i < maxBytes.length; i++) {
      expect(NetPilotQrMatrix.encode('a' * maxBytes[i]).version, i + 1);
      if (i == 0) continue;
      expect(
          NetPilotQrMatrix.encode('a' * (maxBytes[i - 1] + 1)).version, i + 1);
    }
    expect(NetPilotQrMatrix.encode('a' * 107).version, 7);
    expect(NetPilotQrMatrix.encode('a' * 2331).version, 40);
    expect(NetPilotQrMatrix.tryEncode('a' * 2332), isNull);
  });

  test('UTF-8 ECI 26 preserves byte counts and capacity at every version', () {
    const maxBytes = [13, 25, 41, 61, 83, 105];
    for (final (index, capacity) in maxBytes.indexed) {
      final text = 'é${'a' * (capacity - 2)}';
      expect(NetPilotQrMatrix.encode(text).version, index + 1);
      expect(NetPilotQrMatrix.encode('${text}a').version, index + 2);
    }
    expect(NetPilotQrMatrix.tryEncode('é${'a' * 2329}'), isNull);
  });

  test(
      'short and long payloads agree module-for-module with independent byte-M vectors',
      () {
    final payloads = [
      'a' * 14,
      'http://192.168.1.20:7890',
      'http://192.168.255.255:65535',
      'a' * 62,
      'a' * 84,
      'a' * 106,
      'http://a.co/é',
      'é☕',
      '你好🌐',
      for (final bytes in [122, 152, 213, 360, 1538, 2331]) 'a' * bytes,
      'é${'a' * 210}',
      'é${'a' * 2328}',
    ];
    final actual = payloads.map((payload) {
      final qr = NetPilotQrMatrix.encode(payload);
      return sha256.convert([
        for (var y = 0; y < qr.size; y++)
          for (var x = 0; x < qr.size; x++) qr.isDark(x, y) ? 1 : 0,
      ]).toString();
    }).toList();
    expect(actual, _referenceMatrices);
  });

  testWidgets('QR painter supplies contrast and a four-module quiet zone',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetDevicePixelRatio);
    final matrix = NetPilotQrMatrix.encode('http://192.168.1.20:7890');
    await tester.pumpWidget(MaterialApp(
      home: Center(
        child: NetPilotQrCode(
            matrix: matrix, semanticLabel: 'Sharing proxy QR code'),
      ),
    ));
    expect(find.bySemanticsLabel('Sharing proxy QR code'), findsOneWidget);
    final boundary = tester.renderObject<RenderRepaintBoundary>(
      find.descendant(
        of: find.byType(NetPilotQrCode),
        matching: find.byType(RepaintBoundary),
      ),
    );
    final painter = tester
        .widget<CustomPaint>(find.descendant(
            of: find.byType(NetPilotQrCode),
            matching: find.byType(CustomPaint)))
        .painter!;
    await tester.runAsync(() async {
      // The sheet and QR may share a canvas on the Android compositor. The
      // QR's white background must leave the already-painted header intact.
      final recorder = ui.PictureRecorder();
      final canvas = Canvas(recorder)
        ..drawColor(Colors.blue, BlendMode.src)
        ..translate(0, 48);
      painter.paint(canvas, boundary.size);
      final picture = recorder.endRecording();
      final sheet = await picture.toImage(200, 240);
      final data = (await sheet.toByteData())!;
      expect(data.getUint32(0), 0x2196f3ff);
      sheet.dispose();
      picture.dispose();
      final image = await boundary.toImage();
      try {
        final rgba = (await image.toByteData())!.buffer.asUint8List();
        final step = image.width ~/ (matrix.size + 8);
        final origin = (image.width - matrix.size * step) ~/ 2;
        int redAt(int x, int y) => rgba[(image.width * y + x) * 4];
        expect(origin, greaterThanOrEqualTo(step * 4));
        for (var i = 0; i < image.width; i++) {
          expect(redAt(origin - 1, i), 255);
          expect(redAt(i, origin - 1), 255);
          expect(redAt(image.width - origin, i), 255);
          expect(redAt(i, image.height - origin), 255);
        }
        expect(redAt(origin, origin), lessThan(32));
      } finally {
        image.dispose();
      }
    });
  });
}

int _formatWord(NetPilotQrMatrix qr, List<(int, int)> coordinates) {
  var word = 0;
  for (var i = 0; i < coordinates.length; i++) {
    final (x, y) = coordinates[i];
    if (qr.isDark(x, y)) word |= 1 << i;
  }
  return word;
}

// SHA-256 of row-major bytes (1 dark, 0 light) from independent M-level symbols.
const _referenceMatrices = [
  '0e2eac164d0d3442310b651a6dbfee244c2c610d23f4961a4176acc82e832b9b',
  '5c646a62506ef59b81746f296f86e762ae22295b2515e3db69b5fadbadc3ad5a',
  'bee708320e7358ab3c5efeb8ed01aafb1654c38fc8869b1814684f6cc307c257',
  '3ae69550f96ad682b26a4d0f755e01d545ede4760645454dee5e5b61128b37e8',
  '3374783ed9fae4252ab377c01bbcdf064d56ce2a8be910ae65c35f06a3b6e08c',
  '5f0249cabf320fa17aa518a30958fe6172e2076a824f3592db5b59026aa36278',
  // libqrencode byte-mode vectors with ECI 26, normalized to the emitted mask.
  'f11fd626bd3c86ce1a1978e3ef584b938443e73be34022962692cd109af8b70c',
  '7d57eeb8e09c418a6775cc6bde834ae3d830236de569d9beee76a5ca55e81ce3',
  '82a56a42b7834fee2cbb5be5a3ef0910aa049b9a68080bb0fce6a0e49beacc50',
  // Longer subscription payloads cover mixed block sizes, version bits,
  // 16-bit byte counts, and the special alignment spacing of version 32.
  'ff238b99270cdf407447ef40e96034ea3adb798a82087853bdb59ca428765098',
  'c31dd29aaa269e297428b204be38772647f351f9a6304f7e8723be49db27fd96',
  '468f60ed6bdfcb471de5b8f34a516ccd0c26e917944ebd05aa2af8bfd9d18abe',
  '54324bd58952729868127c07aae1c8e87d17235ff7a77838a5011b082031ad76',
  'b368b5dd41f4bd1a00e374b5b39ee7b05a1f4134b75762a1703fda1018e0aefe',
  '4e5ed25872e62d04f38fcf43b93fe9266d287c1b5d69f9b6c42c610e4bf10a6e',
  '7f3df6709b8a4e4c4ce17b64904062626fba5a597cef27b432e8365753c6d637',
  '104cc8c1719bb9dd52e8685da6dcc030fd3da25feea1a32abb6b167680e3dab5',
];
