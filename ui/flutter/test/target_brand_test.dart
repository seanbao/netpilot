import 'dart:ui' as ui;

import 'package:flutter/rendering.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/design/target_brand.dart';

void main() {
  test('brand lookup matches whole DNS labels, most specific host first', () {
    const hosts = {
      'github.com': TargetBrand.github,
      'youtube.com': TargetBrand.youtube,
      'google.com': TargetBrand.google,
      'figma.com': TargetBrand.figma,
      'bilibili.com': TargetBrand.bilibili,
      'weixin.qq.com': TargetBrand.wechat,
      'spotify.com': TargetBrand.spotify,
      'telegram.org': TargetBrand.telegram,
      'drive.google.com': TargetBrand.drive,
      'apple.com': TargetBrand.apple,
      'icloud.com': TargetBrand.cloud,
      'notion.so': TargetBrand.notion,
    };
    expect(hosts.values, unorderedEquals(TargetBrand.values));
    for (final MapEntry(key: domain, value: brand) in hosts.entries) {
      expect(TargetBrand.lookup(domain), brand);
      expect(TargetBrand.lookup(' CDN-2.${domain.toUpperCase()}. '), brand);
      expect(TargetBrand.lookup('$domain.example'), isNull);
      expect(brand.label(true), isNotEmpty);
      expect(brand.label(false), isNotEmpty);
    }
    expect(TargetBrand.lookup('NOTDRIVE.GOOGLE.COM'), TargetBrand.google);
    expect(TargetBrand.lookup('t.me'), TargetBrand.telegram);
    expect(TargetBrand.lookup('raw.githubusercontent.com'), TargetBrand.github);
    expect(TargetBrand.wechat.label(true), '微信');
    expect(TargetBrand.wechat.label(false), 'WeChat');
  });

  test('unknown, malformed and lookalike destinations have no mark', () {
    for (final host in [
      '',
      '192.0.2.1',
      '::1',
      'qq.com',
      'notweixin.qq.com',
      'other.github.com.evil.example',
      'notgithub.com',
      'www..github.com',
      'github.com..',
      '.github.com',
      'https://github.com',
      'evil.example@github.com',
      'evil.example/path.github.com',
      'githu\u042c.com',
      '${'a' * 64}.github.com',
    ]) {
      expect(TargetBrand.lookup(host), isNull, reason: host);
    }
  });

  testWidgets('local marks preserve their colors on a transparent canvas',
      (tester) async {
    const palettes = {
      TargetBrand.github: [0x17191d],
      TargetBrand.youtube: [0xff0033, 0xffffff],
      TargetBrand.google: [0x4285f4, 0x34a853, 0xfbbc05, 0xea4335],
      TargetBrand.figma: [0xf24e1e, 0xff7262, 0xa259ff, 0x1abcfe, 0x0acf83],
      TargetBrand.bilibili: [0x00aeec],
      TargetBrand.wechat: [0x08bf62, 0x29cf72, 0xffffff],
      TargetBrand.spotify: [0x1ed760, 0x121714],
      TargetBrand.telegram: [0x26a5e4, 0xffffff],
      TargetBrand.drive: [
        0x0066da,
        0x00ac47,
        0x00832d,
        0xffba00,
        0xea4335,
        0x2684fc
      ],
      TargetBrand.apple: [0x15171b],
      TargetBrand.cloud: [0x2088ff, 0x55b7ff],
      TargetBrand.notion: [0x151515, 0xffffff],
    };
    const preview = Key('target-marks');
    await tester.pumpWidget(Center(
      child: RepaintBoundary(
        key: preview,
        child: Row(
          mainAxisSize: MainAxisSize.min,
          textDirection: TextDirection.ltr,
          children: [for (final brand in TargetBrand.values) brand.icon(24)],
        ),
      ),
    ));
    final strip =
        tester.renderObject<RenderRepaintBoundary>(find.byKey(preview));
    expect(strip.size, Size(24.0 * TargetBrand.values.length, 24));
    await tester.runAsync(() async {
      final image = await strip.toImage(pixelRatio: 3);
      try {
        final pixels =
            (await image.toByteData(format: ui.ImageByteFormat.rawRgba))!;
        for (final brand in TargetBrand.values) {
          final start = brand.index * image.height;
          expect(pixels.getUint32(start * 4), 0, reason: brand.name);
          final colors = <int>{};
          for (var y = 0; y < image.height; y++) {
            for (var x = start; x < start + image.height; x++) {
              final rgba = pixels.getUint32((y * image.width + x) * 4);
              if (rgba & 0xff == 0xff) colors.add(rgba >> 8);
            }
          }
          expect(colors, containsAll(palettes[brand]!), reason: brand.name);
        }
      } finally {
        image.dispose();
      }
    });
  });
}
