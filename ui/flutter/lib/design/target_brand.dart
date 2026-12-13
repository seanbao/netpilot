import 'package:flutter/widgets.dart';

/// A local visual hint for an observed hostname, never a routing or trust signal.
/// The full destination remains the source of truth for labels and actions.
enum TargetBrand {
  github('GitHub'),
  youtube('YouTube'),
  google('Google'),
  figma('Figma'),
  bilibili('Bilibili', '哔哩哔哩'),
  wechat('WeChat', '微信'),
  spotify('Spotify'),
  telegram('Telegram'),
  drive('Google Drive', 'Google 云端硬盘'),
  apple('Apple'),
  cloud('iCloud'),
  notion('Notion');

  const TargetBrand(this._english, [this._chinese]);
  final String _english;
  final String? _chinese;

  String label(bool zh) => zh ? _chinese ?? _english : _english;

  /// Transparent artwork. The containing button owns its background and label.
  Widget icon(double size) => CustomPaint(
        size: Size.square(size),
        painter: _BrandPainter(this),
      );

  static const _hosts = {
    'github.com': github,
    'githubusercontent.com': github,
    'githubassets.com': github,
    'youtube.com': youtube,
    'youtu.be': youtube,
    'youtube-nocookie.com': youtube,
    'ytimg.com': youtube,
    'googlevideo.com': youtube,
    'google.com': google,
    'google.com.hk': google,
    'google.cn': google,
    'googleapis.com': google,
    'gstatic.com': google,
    'googleusercontent.com': google,
    'drive.google.com': drive,
    'drive.usercontent.google.com': drive,
    'drive.googleusercontent.com': drive,
    'figma.com': figma,
    'bilibili.com': bilibili,
    'b23.tv': bilibili,
    'bilivideo.com': bilibili,
    'hdslb.com': bilibili,
    'weixin.qq.com': wechat,
    'wx.qq.com': wechat,
    'wechat.com': wechat,
    'spotify.com': spotify,
    'scdn.co': spotify,
    'telegram.org': telegram,
    'telegram.me': telegram,
    't.me': telegram,
    'apple.com': apple,
    'apple.com.cn': apple,
    'mzstatic.com': apple,
    'icloud.com': cloud,
    'icloud.com.cn': cloud,
    'notion.so': notion,
    'notion.com': notion,
    'notion.site': notion,
  };

  static final _domain = RegExp(
    r'^(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,63}$',
  );

  /// Accept a bare host only. Try complete DNS labels, most specific first.
  static TargetBrand? lookup(String host) {
    var name = host.trim();
    if (name.endsWith('.')) name = name.substring(0, name.length - 1);
    if (name.length > 253 || !_domain.hasMatch(name)) return null;
    name = name.toLowerCase();
    while (true) {
      final match = _hosts[name];
      if (match != null) return match;
      final dot = name.indexOf('.');
      if (dot == -1) return null;
      name = name.substring(dot + 1);
    }
  }
}

class _BrandPainter extends CustomPainter {
  const _BrandPainter(this.brand);

  final TargetBrand brand;

  // Cache vector layers by enum only. No observed hostnames are retained.
  static final _marks = <TargetBrand, List<(Path, Paint)>>{};

  @override
  void paint(Canvas canvas, Size size) {
    canvas.save();
    canvas.scale(size.width / 24, size.height / 24);
    canvas.clipRect(const Rect.fromLTWH(0, 0, 24, 24));
    for (final (path, paint)
        in _marks.putIfAbsent(brand, () => _layers(brand))) {
      canvas.drawPath(path, paint);
    }
    canvas.restore();
  }

  @override
  bool shouldRepaint(_BrandPainter oldDelegate) => oldDelegate.brand != brand;
}

// Original 24-unit SVG geometry from the NetPilot design's src/marks.js.
List<(Path, Paint)> _layers(TargetBrand brand) {
  final layers = <(Path, Paint)>[];
  void fill(int color, Path path) =>
      layers.add((path, Paint()..color = Color(color)));
  void stroke(int color, double width, Path path) {
    layers.add((
      path,
      Paint()
        ..color = Color(color)
        ..style = PaintingStyle.stroke
        ..strokeWidth = width
        ..strokeJoin = StrokeJoin.round
        ..strokeCap = StrokeCap.round
    ));
  }

  switch (brand) {
    case TargetBrand.github:
      fill(
          0xff17191d,
          Path()
            ..moveTo(12, 0.3)
            ..arcToPoint(const Offset(8.27, 23.29),
                radius: const Radius.circular(11.8), clockwise: false)
            ..cubicTo(8.84, 23.39, 9.06, 23.04, 9.06, 22.73)
            ..lineTo(9.06, 20.57)
            ..cubicTo(5.77, 21.29, 5.07, 19.18, 5.07, 19.18)
            ..cubicTo(4.53, 17.85, 3.74, 17.49, 3.74, 17.49)
            ..cubicTo(2.67, 16.76, 3.82, 16.77, 3.82, 16.77)
            ..cubicTo(5, 16.84, 5.62, 17.98, 5.62, 17.98)
            ..cubicTo(6.68, 19.79, 8.37, 19.27, 9.08, 18.96)
            ..cubicTo(9.18, 18.19, 9.49, 17.68, 9.84, 17.38)
            ..cubicTo(7.2, 17.08, 4.45, 16.06, 4.45, 11.54)
            ..cubicTo(4.45, 10.26, 4.91, 9.19, 5.67, 8.36)
            ..cubicTo(5.55, 8.06, 5.14, 6.86, 5.8, 5.24)
            ..cubicTo(5.8, 5.24, 6.79, 4.92, 9.05, 6.45)
            ..arcToPoint(const Offset(14.98, 6.45),
                radius: const Radius.circular(11))
            ..cubicTo(17.24, 4.92, 18.22, 5.24, 18.22, 5.24)
            ..cubicTo(18.89, 6.86, 18.48, 8.06, 18.35, 8.36)
            ..cubicTo(19.11, 9.19, 19.57, 10.26, 19.57, 11.54)
            ..cubicTo(19.57, 16.07, 16.81, 17.07, 14.18, 17.38)
            ..cubicTo(14.62, 17.74, 14.99, 18.46, 14.99, 19.57)
            ..lineTo(14.99, 22.73)
            ..cubicTo(14.99, 23.04, 15.2, 23.4, 15.79, 23.29)
            ..arcToPoint(const Offset(12, 0.3),
                radius: const Radius.circular(11.8), clockwise: false)
            ..close());
    case TargetBrand.youtube:
      fill(
          0xffff0033,
          Path()
            ..moveTo(12, 3.45)
            ..cubicTo(14.44, 3.45, 19.21, 3.52, 21.15, 4.03)
            ..cubicTo(22.39, 4.36, 23.18, 5.16, 23.51, 6.42)
            ..cubicTo(24.08, 8.62, 24.08, 15.39, 23.51, 17.58)
            ..cubicTo(23.18, 18.84, 22.39, 19.64, 21.15, 19.97)
            ..cubicTo(18.15, 20.74, 5.85, 20.74, 2.85, 19.97)
            ..cubicTo(1.61, 19.64, 0.82, 18.84, 0.49, 17.58)
            ..cubicTo(-0.08, 15.39, -0.08, 8.62, 0.49, 6.42)
            ..cubicTo(0.82, 5.16, 1.61, 4.36, 2.85, 4.03)
            ..cubicTo(4.79, 3.52, 9.56, 3.45, 12, 3.45)
            ..close());
      fill(
          0xffffffff,
          Path()
            ..moveTo(9.6, 8.35)
            ..lineTo(9.6, 15.65)
            ..lineTo(16, 12)
            ..close());
    case TargetBrand.google:
      fill(
          0xff4285f4,
          Path()
            ..moveTo(23.33, 12.26)
            ..quadraticBezierTo(23.33, 11.06, 23.11, 9.94)
            ..lineTo(12, 9.94)
            ..lineTo(12, 14.42)
            ..lineTo(18.36, 14.42)
            ..arcToPoint(const Offset(16, 17.98),
                radius: const Radius.circular(5.43))
            ..lineTo(19.81, 20.93)
            ..cubicTo(22.07, 18.84, 23.33, 15.78, 23.33, 12.26)
            ..close());
      fill(
          0xff34a853,
          Path()
            ..moveTo(19.81, 20.93)
            ..arcToPoint(const Offset(1.63, 17.2),
                radius: const Radius.circular(11.6))
            ..lineTo(5.55, 14.17)
            ..arcToPoint(const Offset(12, 18.89),
                radius: const Radius.circular(6.91), clockwise: false)
            ..cubicTo(13.61, 18.89, 14.95, 18.53, 16, 17.98)
            ..close());
      fill(
          0xfffbbc05,
          Path()
            ..moveTo(1.63, 17.2)
            ..arcToPoint(const Offset(1.63, 6.8),
                radius: const Radius.circular(11.62))
            ..lineTo(5.55, 9.83)
            ..arcToPoint(const Offset(5.55, 14.17),
                radius: const Radius.circular(7), clockwise: false)
            ..close());
      fill(
          0xffea4335,
          Path()
            ..moveTo(1.63, 6.8)
            ..arcToPoint(const Offset(12, 0.4),
                radius: const Radius.circular(11.59))
            ..cubicTo(15.12, 0.4, 17.76, 1.54, 19.79, 3.42)
            ..lineTo(16.47, 6.67)
            ..arcToPoint(const Offset(12, 5.05),
                radius: const Radius.circular(6.27), clockwise: false)
            ..arcToPoint(const Offset(5.55, 9.83),
                radius: const Radius.circular(6.9), clockwise: false)
            ..close());
    case TargetBrand.figma:
      fill(
          0xfff24e1e,
          Path()
            ..moveTo(12, 0)
            ..lineTo(8, 0)
            ..arcToPoint(const Offset(8, 8),
                radius: const Radius.circular(4), clockwise: false)
            ..lineTo(12, 8)
            ..close());
      fill(
          0xffff7262,
          Path()
            ..moveTo(12, 0)
            ..lineTo(16, 0)
            ..arcToPoint(const Offset(16, 8), radius: const Radius.circular(4))
            ..lineTo(12, 8)
            ..close());
      fill(
          0xffa259ff,
          Path()
            ..moveTo(12, 8)
            ..lineTo(8, 8)
            ..arcToPoint(const Offset(8, 16),
                radius: const Radius.circular(4), clockwise: false)
            ..lineTo(12, 16)
            ..close());
      fill(
          0xff1abcfe,
          Path()
            ..addOval(
                Rect.fromCircle(center: const Offset(16, 12), radius: 4)));
      fill(
          0xff0acf83,
          Path()
            ..moveTo(8, 16)
            ..lineTo(12, 16)
            ..lineTo(12, 20)
            ..arcToPoint(const Offset(8, 16),
                radius: const Radius.circular(4), largeArc: true)
            ..close());
    case TargetBrand.bilibili:
      stroke(
          0xff00aeec,
          2.3,
          Path()
            ..moveTo(6.2, 2.05)
            ..lineTo(9.6, 5.5)
            ..moveTo(17.8, 2.05)
            ..lineTo(14.4, 5.5));
      stroke(
          0xff00aeec,
          3.1,
          Path()
            ..addRRect(RRect.fromRectAndRadius(
                const Rect.fromLTWH(1.75, 5.9, 20.5, 15.8),
                const Radius.circular(4.35))));
      stroke(
          0xff00aeec,
          2.55,
          Path()
            ..moveTo(7.9, 12.35)
            ..lineTo(7.9, 15.2)
            ..moveTo(16.1, 12.35)
            ..lineTo(16.1, 15.2));
    case TargetBrand.wechat:
      fill(
          0xff08bf62,
          Path()
            ..moveTo(9.85, 1.94)
            ..cubicTo(4.4, 1.94, 0.15, 5.44, 0.15, 9.79)
            ..cubicTo(0.15, 12.19, 1.52, 14.29, 3.7, 15.82)
            ..lineTo(2.85, 18.82)
            ..lineTo(6.38, 17.09)
            ..arcToPoint(const Offset(9.85, 17.64),
                radius: const Radius.circular(11), clockwise: false)
            ..cubicTo(15.19, 17.64, 19.52, 14.14, 19.52, 9.79)
            ..cubicTo(19.52, 5.44, 15.19, 1.94, 9.85, 1.94)
            ..close());
      fill(
          0xffffffff,
          Path()
            ..addOval(Rect.fromCircle(
                center: const Offset(6.55, 7.35), radius: 1.2)));
      fill(
          0xffffffff,
          Path()
            ..addOval(Rect.fromCircle(
                center: const Offset(13.12, 7.35), radius: 1.2)));
      final bubble = Path()
        ..moveTo(24.15, 15.27)
        ..cubicTo(24.15, 11.62, 20.55, 8.64, 16.08, 8.64)
        ..cubicTo(11.6, 8.64, 7.95, 11.62, 7.95, 15.27)
        ..cubicTo(7.95, 18.92, 11.6, 21.95, 16.08, 21.95)
        ..quadraticBezierTo(17.57, 21.95, 18.97, 21.48)
        ..lineTo(21.99, 22.99)
        ..lineTo(21.27, 20.39)
        ..quadraticBezierTo(24.15, 18.37, 24.15, 15.27)
        ..close();
      fill(0xff29cf72, bubble);
      stroke(0xffffffff, .95, bubble);
      fill(
          0xffffffff,
          Path()
            ..addOval(Rect.fromCircle(
                center: const Offset(13.28, 13.55), radius: 1.04)));
      fill(
          0xffffffff,
          Path()
            ..addOval(Rect.fromCircle(
                center: const Offset(18.86, 13.55), radius: 1.04)));
    case TargetBrand.spotify:
      fill(
          0xff1ed760,
          Path()
            ..addOval(
                Rect.fromCircle(center: const Offset(12, 12), radius: 11.85)));
      stroke(
          0xff121714,
          2.25,
          Path()
            ..moveTo(5.03, 8.46)
            ..cubicTo(9.99, 6.98, 15.5, 7.36, 19.07, 9.41));
      stroke(
          0xff121714,
          1.9,
          Path()
            ..moveTo(5.93, 12.27)
            ..cubicTo(10.06, 11.08, 14.57, 11.44, 17.66, 13.25));
      stroke(
          0xff121714,
          1.6,
          Path()
            ..moveTo(6.66, 15.9)
            ..cubicTo(10.1, 15.02, 13.69, 15.28, 16.36, 16.81));
    case TargetBrand.telegram:
      fill(
          0xff26a5e4,
          Path()
            ..addOval(
                Rect.fromCircle(center: const Offset(12, 12), radius: 11.85)));
      fill(
          0xffffffff,
          Path()
            ..moveTo(4.55, 11.7)
            ..quadraticBezierTo(10.97, 8.89, 17.54, 6.28)
            ..cubicTo(18.44, 5.96, 18.9, 6.3, 18.83, 7.08)
            ..cubicTo(18.6, 9.61, 17.61, 15.46, 17.1, 17.73)
            ..cubicTo(16.93, 18.54, 16.32, 18.8, 15.48, 18.26)
            ..lineTo(11.16, 15.28)
            ..cubicTo(10.6, 14.87, 10.52, 14.5, 11.08, 13.96)
            ..lineTo(15.91, 9.25)
            ..cubicTo(16.23, 8.94, 16.02, 8.69, 15.66, 8.92)
            ..lineTo(9.22, 13.22)
            ..cubicTo(8.7, 13.56, 8.17, 13.69, 7.45, 13.49)
            ..lineTo(4.55, 12.56)
            ..quadraticBezierTo(3.45, 12.19, 4.55, 11.7)
            ..close());
    case TargetBrand.drive:
      fill(
          0xff0066da,
          Path()
            ..moveTo(0.3, 15.38)
            ..arcToPoint(const Offset(0.3, 17.62),
                radius: const Radius.circular(2.25), clockwise: false)
            ..lineTo(2.38, 21.21)
            ..arcToPoint(const Offset(4.29, 22.31),
                radius: const Radius.circular(2.2), clockwise: false)
            ..lineTo(4.63, 22.31)
            ..lineTo(8.58, 15.38)
            ..close());
      fill(
          0xff00ac47,
          Path()
            ..moveTo(0.3, 15.38)
            ..lineTo(7.62, 2.7)
            ..lineTo(12, 9.61)
            ..lineTo(8.65, 15.38)
            ..close());
      fill(
          0xff00832d,
          Path()
            ..moveTo(7.62, 2.7)
            ..arcToPoint(const Offset(9.53, 1.6),
                radius: const Radius.circular(2.2))
            ..lineTo(14.47, 1.6)
            ..arcToPoint(const Offset(16.38, 2.7),
                radius: const Radius.circular(2.2))
            ..lineTo(12, 9.61)
            ..close());
      fill(
          0xffffba00,
          Path()
            ..moveTo(16.38, 2.7)
            ..lineTo(23.7, 15.38)
            ..lineTo(15.35, 15.38)
            ..lineTo(12, 9.61)
            ..close());
      fill(
          0xffea4335,
          Path()
            ..moveTo(23.7, 15.38)
            ..arcToPoint(const Offset(23.7, 17.62),
                radius: const Radius.circular(2.25))
            ..lineTo(21.62, 21.21)
            ..arcToPoint(const Offset(19.71, 22.31),
                radius: const Radius.circular(2.2))
            ..lineTo(19.35, 22.31)
            ..lineTo(15.35, 15.38)
            ..close());
      fill(
          0xff2684fc,
          Path()
            ..moveTo(8.65, 15.38)
            ..lineTo(4.63, 22.31)
            ..lineTo(19.35, 22.31)
            ..lineTo(15.35, 15.38)
            ..close());
    case TargetBrand.apple:
      fill(
          0xff15171b,
          Path()
            ..moveTo(16.75, 0.05)
            ..cubicTo(16.93, 1.54, 16.27, 3.06, 15.42, 4.05)
            ..cubicTo(14.5, 5.16, 13.1, 5.91, 11.7, 5.8)
            ..cubicTo(11.56, 4.37, 12.22, 2.88, 13.07, 1.91)
            ..cubicTo(13.91, 0.96, 15.43, 0.13, 16.75, 0.05)
            ..close()
            ..moveTo(21.42, 8.12)
            ..cubicTo(17.5, 10.43, 17.81, 15.66, 22.05, 17.41)
            ..cubicTo(21.58, 18.83, 20.96, 20.06, 20.08, 21.32)
            ..cubicTo(19.01, 22.85, 18.05, 23.88, 16.56, 23.88)
            ..cubicTo(15.17, 23.88, 14.53, 22.97, 12.57, 22.97)
            ..cubicTo(10.61, 22.97, 9.83, 23.88, 8.5, 23.88)
            ..cubicTo(7, 23.88, 5.82, 22.56, 4.85, 21.14)
            ..cubicTo(1.02, 15.6, 0.87, 9.16, 5.42, 6.7)
            ..cubicTo(8.01, 5.29, 9.79, 6.22, 12.25, 7.06)
            ..cubicTo(14.34, 6.57, 18, 4.01, 21.42, 8.12)
            ..close());
    case TargetBrand.cloud:
      fill(
          0xff2088ff,
          Path()
            ..moveTo(6.36, 20.3)
            ..arcToPoint(const Offset(5.08, 8.08),
                radius: const Radius.circular(6.18))
            ..arcToPoint(const Offset(19.26, 9.69),
                radius: const Radius.circular(7.48))
            ..arcToPoint(const Offset(18.56, 20.3),
                radius: const Radius.circular(5.34))
            ..close());
      fill(
          0xff55b7ff,
          Path()
            ..moveTo(0.18, 14.09)
            ..arcToPoint(const Offset(10.75, 9.75),
                radius: const Radius.circular(6.18))
            ..lineTo(19.1, 18.1)
            ..arcToPoint(const Offset(22.65, 18.44),
                radius: const Radius.circular(3.7), clockwise: false)
            ..arcToPoint(const Offset(18.56, 20.3),
                radius: const Radius.circular(5.29))
            ..lineTo(6.36, 20.3)
            ..arcToPoint(const Offset(0.18, 14.09),
                radius: const Radius.circular(6.2))
            ..close());
    case TargetBrand.notion:
      final cover = Path()
        ..moveTo(1.4, 2.1)
        ..lineTo(16.93, 1.1)
        ..lineTo(22.55, 5)
        ..lineTo(22.56, 21.69)
        ..lineTo(5.84, 22.79)
        ..lineTo(1.4, 18.76)
        ..close();
      fill(0xffffffff, cover);
      stroke(0xff151515, 1.45, cover);
      final spine = Path()
        ..moveTo(1.4, 2.1)
        ..lineTo(5.84, 6.17)
        ..lineTo(5.84, 22.79)
        ..lineTo(1.4, 18.76)
        ..close();
      fill(0xff151515, spine);
      stroke(0xff151515, 1.45, spine);
      stroke(
          0xff151515,
          1.45,
          Path()
            ..moveTo(5.84, 6.17)
            ..lineTo(22.55, 5));
      fill(
          0xff151515,
          Path()
            ..moveTo(8.05, 9)
            ..lineTo(8.23, 8)
            ..lineTo(12.68, 7.69)
            ..lineTo(17.81, 15.42)
            ..lineTo(17.81, 8.64)
            ..lineTo(16.24, 8.56)
            ..lineTo(16.39, 7.46)
            ..lineTo(20.6, 7.18)
            ..lineTo(20.46, 8.2)
            ..lineTo(19.35, 8.6)
            ..lineTo(19.35, 18.91)
            ..lineTo(17.04, 19.4)
            ..lineTo(11.11, 10.45)
            ..lineTo(11.11, 18.39)
            ..lineTo(12.85, 18.51)
            ..lineTo(12.69, 19.53)
            ..lineTo(8.06, 19.86)
            ..lineTo(8.23, 18.85)
            ..lineTo(9.45, 18.46)
            ..lineTo(9.45, 9.12)
            ..close());
  }
  return layers;
}
