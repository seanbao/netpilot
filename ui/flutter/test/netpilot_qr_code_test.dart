import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/design/netpilot_qr_code.dart';

void main() {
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
    expect(() => NetPilotQrMatrix.encode('a' * 107), throwsArgumentError);
  });

  test('all versions agree module-for-module with independent byte-M vectors',
      () {
    final payloads = [
      'a' * 14,
      'http://192.168.1.20:7890',
      'http://192.168.255.255:65535',
      'a' * 62,
      'a' * 84,
      'a' * 106,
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
    await tester.runAsync(() async {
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
];
