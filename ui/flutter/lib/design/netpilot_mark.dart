import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import 'experience_components.dart';

/// Sculpted dual-ribbon "N" monogram representing NetPilot's split-stream
/// adaptive routing engine.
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

/// Architectural double-bezel emblem used on onboarding surfaces.
class NetPilotHeroEmblem extends StatelessWidget {
  const NetPilotHeroEmblem({super.key, this.size = 52});

  final double size;

  @override
  Widget build(BuildContext context) {
    final motion = ExperienceMotion.inspection(context);
    final frameRadius = BorderRadius.circular(size * .30);
    final emblem = Container(
      padding: const EdgeInsets.all(6),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: frameRadius,
        border: Border.all(color: NetPilotTheme.graphBorder),
        boxShadow: [
          BoxShadow(
            color: NetPilotTheme.brand.withValues(alpha: .16),
            blurRadius: 16,
            offset: const Offset(0, 5),
          ),
        ],
      ),
      child: NetPilotMark(size: size),
    );
    if (motion == Duration.zero) return ExcludeSemantics(child: emblem);
    return ExcludeSemantics(
      child: TweenAnimationBuilder<double>(
        tween: Tween(begin: .94, end: 1.0),
        duration: const Duration(milliseconds: 240),
        curve: ExperienceMotion.curve,
        builder: (context, scale, child) => Transform.scale(
          scale: scale,
          child: child,
        ),
        child: emblem,
      ),
    );
  }
}

class _RouteMarkPainter extends CustomPainter {
  const _RouteMarkPainter();

  static const _backdropStart = Color(0xff0a193a);
  static const _backdropMid = Color(0xff1141b8);
  static const _backdropEnd = Color(0xff1662ff);
  static const _expressCyan = Color(0xff5ce1ff);

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 108, size.height / 108);
    const bounds = Rect.fromLTWH(0, 0, 108, 108);
    final backdropPaint = Paint()
      ..shader = const LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: [_backdropStart, _backdropMid, _backdropEnd],
        stops: [0.0, 0.52, 1.0],
      ).createShader(bounds);
    canvas.drawRRect(
      RRect.fromRectAndRadius(bounds, const Radius.circular(28)),
      backdropPaint,
    );

    // The Android launcher, splash, and Quick Settings vectors share these
    // exact 108x108 coordinates.
    // 1. Primary white ingress-and-core ribbon (left pillar + lower diagonal).
    canvas.drawPath(
      Path()
        ..moveTo(24, 30)
        ..cubicTo(24, 27.2, 26.5, 25, 29.5, 25)
        ..lineTo(35.2, 25)
        ..cubicTo(36.8, 25, 38.0, 25.9, 38.7, 27.4)
        ..lineTo(62.1, 79.4)
        ..cubicTo(62.9, 81.2, 61.6, 83, 59.6, 83)
        ..lineTo(52.8, 83)
        ..cubicTo(51.2, 83, 49.9, 82.1, 49.2, 80.6)
        ..lineTo(37, 53.6)
        ..lineTo(37, 78)
        ..cubicTo(37, 80.8, 34.8, 83, 32, 83)
        ..lineTo(29.5, 83)
        ..cubicTo(26.5, 83, 24, 80.8, 24, 78)
        ..close(),
      Paint()..color = Colors.white,
    );

    // 2. Luminous electric-cyan express wing (180-degree symmetric counterpart).
    canvas.drawPath(
      Path()
        ..moveTo(84, 78)
        ..cubicTo(84, 80.8, 81.5, 83, 78.5, 83)
        ..lineTo(72.8, 83)
        ..cubicTo(71.2, 83, 70.0, 82.1, 69.3, 80.6)
        ..lineTo(45.9, 28.6)
        ..cubicTo(45.1, 26.8, 46.4, 25, 48.4, 25)
        ..lineTo(55.2, 25)
        ..cubicTo(56.8, 25, 58.1, 25.9, 58.8, 27.4)
        ..lineTo(71, 54.4)
        ..lineTo(71, 30)
        ..cubicTo(71, 27.2, 73.2, 25, 76, 25)
        ..lineTo(78.5, 25)
        ..cubicTo(81.5, 25, 84, 27.2, 84, 30)
        ..close(),
      Paint()..color = _expressCyan,
    );
  }

  @override
  bool shouldRepaint(_RouteMarkPainter oldDelegate) => false;
}
