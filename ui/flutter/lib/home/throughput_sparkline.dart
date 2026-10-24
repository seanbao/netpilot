import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/live_connection_telemetry.dart';
import '../diagnostics/value_formatters.dart';
import '../design/experience_components.dart';

/// Updated only by successful foreground reads of the current native session.
final class ThroughputHistory
    extends ValueNotifier<List<LiveThroughputSample>> {
  ThroughputHistory() : super(const []);
  static const capacity = 28;
  int get length => value.length;
  List<LiveThroughputSample> get samples => value;

  void add(LiveThroughputSample sample) {
    value = List.unmodifiable([
      ...value.skip(value.length == capacity ? 1 : 0),
      sample,
    ]);
  }

  void clear() {
    if (value.isNotEmpty) value = const [];
  }
}

class ThroughputSparkline extends StatelessWidget {
  const ThroughputSparkline({super.key, required this.samples});

  final List<LiveThroughputSample> samples;

  @override
  Widget build(BuildContext context) {
    if (samples.length < 2) return const SizedBox.shrink();
    final zh = context.t.isZh;
    final current = samples.last;
    final up = formatThroughputBps(current.upBytesPerSec * 8);
    final down = formatThroughputBps(current.downBytesPerSec * 8);
    final title = zh ? '实时速率' : 'Live throughput';
    final style = Theme.of(context).textTheme.labelSmall;
    return Semantics(
      container: true,
      excludeSemantics: true,
      label: title,
      value: zh ? '上传 $up，下载 $down' : 'Upload $up, download $down',
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: NetPilotTheme.graphDeep,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: NetPilotTheme.hairline),
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: 3,
            children: [
              Wrap(
                spacing: 10,
                runSpacing: 2,
                children: [
                  Text(title,
                      style: style?.copyWith(fontWeight: FontWeight.w700)),
                  ExperienceValueTransition(
                      child: Text('↑ $up',
                          key: ValueKey(up),
                          style: style?.copyWith(fontFeatures: const [
                            FontFeature.tabularFigures()
                          ], color: NetPilotTheme.healthy))),
                  ExperienceValueTransition(
                      child: Text('↓ $down',
                          key: ValueKey(down),
                          style: style?.copyWith(fontFeatures: const [
                            FontFeature.tabularFigures()
                          ], color: NetPilotTheme.brand))),
                ],
              ),
              RepaintBoundary(
                child: CustomPaint(
                  size: const Size.fromHeight(24),
                  painter: _ThroughputPainter(samples),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

final class _ThroughputPainter extends CustomPainter {
  const _ThroughputPainter(this.samples);

  final List<LiveThroughputSample> samples;

  @override
  void paint(Canvas canvas, Size size) {
    const inset = 2.0;
    final plot = (Offset.zero & size).deflate(inset);
    if (plot.isEmpty) return;
    var peak = 1;
    for (final sample in samples) {
      peak = math.max(
          peak, math.max(sample.upBytesPerSec, sample.downBytesPerSec));
    }
    final grid = Paint()..color = NetPilotTheme.hairline;
    for (final y in [plot.top, plot.center.dy, plot.bottom]) {
      canvas.drawLine(Offset(plot.left, y), Offset(plot.right, y), grid);
    }

    void trace(
        int Function(LiveThroughputSample) rate, Color color, double width) {
      final path = Path();
      for (final (index, sample) in samples.indexed) {
        final x = plot.left + plot.width * index / (samples.length - 1);
        final y = plot.bottom - plot.height * rate(sample) / peak;
        if (index == 0) {
          path.moveTo(x, y);
        } else {
          path.lineTo(x, y);
        }
      }
      canvas.drawPath(
          path,
          Paint()
            ..color = color
            ..style = PaintingStyle.stroke
            ..strokeWidth = width
            ..strokeCap = StrokeCap.round
            ..strokeJoin = StrokeJoin.round);
    }

    trace((sample) => sample.downBytesPerSec, NetPilotTheme.brand, 2.5);
    trace((sample) => sample.upBytesPerSec, NetPilotTheme.healthy, 1.25);
  }

  @override
  bool shouldRepaint(_ThroughputPainter oldDelegate) =>
      !listEquals(oldDelegate.samples, samples);
}
