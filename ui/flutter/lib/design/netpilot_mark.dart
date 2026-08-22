import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';

/// The continuous route and its endpoints form the NetPilot monogram.
class NetPilotMark extends StatelessWidget {
  const NetPilotMark({super.key, this.size = 32});

  final double size;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
        child: SizedBox.square(
          dimension: size,
          child: const CustomPaint(painter: _RouteMarkPainter()),
        ),
      );
}

class _RouteMarkPainter extends CustomPainter {
  const _RouteMarkPainter();

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 108, size.height / 108);
    canvas.drawRRect(
      RRect.fromRectAndRadius(
          const Rect.fromLTWH(0, 0, 108, 108), const Radius.circular(29)),
      Paint()..color = NetPilotTheme.brandDeep,
    );
    // The launcher, splash and quick settings vectors share these coordinates.
    canvas.drawPath(
      Path()
        ..moveTo(26, 76)
        ..lineTo(26, 40)
        ..cubicTo(26, 31, 36, 28, 42, 35)
        ..lineTo(66, 68)
        ..cubicTo(72, 76, 82, 73, 82, 64)
        ..lineTo(82, 32),
      Paint()
        ..color = Colors.white
        ..style = PaintingStyle.stroke
        ..strokeWidth = 10
        ..strokeCap = StrokeCap.round
        ..strokeJoin = StrokeJoin.round,
    );
    canvas.drawPath(_endpoint(26, 76, 7.5), Paint()..color = Colors.white);
    canvas.drawPath(
        _endpoint(82, 32, 8.5), Paint()..color = NetPilotTheme.brandHighlight);
  }

  Path _endpoint(double x, double y, double radius) {
    final top = Offset(x, y - radius);
    final bottom = Offset(x, y + radius);
    final arc = Radius.circular(radius);
    return Path()
      ..moveTo(top.dx, top.dy)
      ..arcToPoint(bottom, radius: arc, largeArc: true)
      ..arcToPoint(top, radius: arc, largeArc: true)
      ..close();
  }

  @override
  bool shouldRepaint(_RouteMarkPainter oldDelegate) => false;
}
