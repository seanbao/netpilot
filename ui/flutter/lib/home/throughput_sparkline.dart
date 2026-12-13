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
  const ThroughputSparkline({
    super.key,
    required this.samples,
    this.atlas = false,
    this.chartHeight = 33,
  }) : assert(chartHeight > 0 && chartHeight < double.infinity);

  final List<LiveThroughputSample> samples;
  final bool atlas;
  final double chartHeight;

  @override
  Widget build(BuildContext context) {
    if (samples.length < 2) return const SizedBox.shrink();
    final zh = context.t.isZh;
    final current = samples.last;
    String speed(int bytes) =>
        atlas ? _byteRate(bytes) : formatThroughputBps(bytes * 8);
    final up = speed(current.upBytesPerSec);
    final down = speed(current.downBytesPerSec);
    final title = zh ? '实时速率' : 'Live throughput';
    final style = Theme.of(context).textTheme.titleMedium?.copyWith(
      fontFeatures: const [FontFeature.tabularFigures()],
      fontSize: 17,
      fontWeight: FontWeight.w700,
    );
    Widget reading(String label, String value, Color ink) => Expanded(
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(label, style: Theme.of(context).textTheme.bodySmall),
          ExperienceValueTransition(
              child: Text(value,
                  key: ValueKey(value), style: style?.copyWith(color: ink))),
        ]));
    return Semantics(
      container: true,
      excludeSemantics: true,
      label: title,
      value: zh ? '上传 $up，下载 $down' : 'Upload $up, download $down',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: atlas ? MainAxisSize.min : MainAxisSize.max,
        spacing: atlas ? 0 : 6,
        children: [
          if (atlas)
            _atlasReadings(context, zh: zh, down: down, up: up)
          else
            Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              reading(zh ? '下载' : 'Download', '↓ $down', NetPilotTheme.brand),
              const SizedBox(width: 16),
              reading(zh ? '上传' : 'Upload', '↑ $up', NetPilotTheme.healthy),
            ]),
          RepaintBoundary(
            child: CustomPaint(
              size: Size.fromHeight(atlas ? chartHeight : 24),
              painter: _ThroughputPainter(samples, atlas: atlas),
            ),
          ),
        ],
      ),
    );
  }

  // The map uses the same 1024-byte increments as the session totals.
  static String _byteRate(int bytes) {
    const units = ['B/s', 'KB/s', 'MB/s', 'GB/s', 'TB/s'];
    var magnitude = 0;
    var value = bytes.toDouble();
    while (value >= 1024 && magnitude < units.length - 1) {
      value /= 1024;
      magnitude++;
    }
    final rounded = value.toStringAsFixed(1);
    final number = rounded.endsWith('.0')
        ? rounded.substring(0, rounded.length - 2)
        : rounded;
    return '$number ${units[magnitude]}';
  }

  Widget _atlasReadings(
    BuildContext context, {
    required bool zh,
    required String down,
    required String up,
  }) {
    final theme = Theme.of(context);
    final window = MediaQuery.sizeOf(context);
    final width = window.width;
    final size = NetPilotLayout.compactControlsOf(window)
        ? 22.0
        : width < 380
            ? 23.0
            : width < 600
                ? 26.0
                : 28.0;
    final muted = theme.textTheme.bodySmall?.copyWith(
      fontSize: 12,
      height: 1.25,
      color: theme.colorScheme.onSurfaceVariant,
    );
    final digits = theme.textTheme.headlineSmall?.copyWith(
      color: theme.colorScheme.onSurface,
      fontSize: size,
      height: 1.17,
      letterSpacing: -1,
      fontFeatures: const [FontFeature.tabularFigures()],
    );
    Widget reading(String title, String rate, IconData arrow, Color color) {
      final split = rate.indexOf(' ');
      return Expanded(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          spacing: 2,
          children: [
            Row(children: [
              Icon(arrow, color: color, size: 15),
              const SizedBox(width: 4),
              Flexible(child: Text(title, style: muted)),
            ]),
            FittedBox(
              fit: BoxFit.scaleDown,
              child: ExperienceValueTransition(
                child: Text.rich(
                  TextSpan(text: rate.substring(0, split), children: [
                    TextSpan(
                      text: rate.substring(split),
                      style: muted?.copyWith(
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                        letterSpacing: -.1,
                      ),
                    ),
                  ]),
                  key: ValueKey(rate),
                  style: digits,
                ),
              ),
            ),
          ],
        ),
      );
    }

    return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
      reading(zh ? '下载' : 'Download', down, Icons.arrow_downward_rounded,
          NetPilotTheme.brand),
      Container(
        margin: const EdgeInsets.only(top: 4),
        width: _atlasGap,
        height: 44,
        child: const VerticalDivider(thickness: 1),
      ),
      reading(
          zh ? '上传' : 'Upload', up, Icons.arrow_upward_rounded, _atlasUpload),
    ]);
  }
}

const _atlasGap = 22.0;
const _atlasUpload = Color(0xff009e89);

final class _ThroughputPainter extends CustomPainter {
  const _ThroughputPainter(this.samples, {required this.atlas});

  final List<LiveThroughputSample> samples;
  final bool atlas;

  @override
  void paint(Canvas canvas, Size size) {
    final gap = atlas ? _atlasGap : 16.0;
    final width = (size.width - gap) / 2;
    if (width <= 4 || size.height <= 4) return;
    void trace(
        int Function(LiveThroughputSample) rate, Color color, double x0) {
      final plot = atlas
          ? Rect.fromLTWH(x0, size.height * .13, width, size.height * .87 - 1)
          : Rect.fromLTWH(x0, 0, width, size.height).deflate(2);
      final peak = samples.map(rate).fold(1, math.max);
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
      final fill = Path.from(path)
        ..lineTo(plot.right, plot.bottom)
        ..lineTo(plot.left, plot.bottom)
        ..close();
      canvas.drawPath(
          fill,
          Paint()
            ..shader = LinearGradient(
                begin: Alignment.topCenter,
                end: Alignment.bottomCenter,
                colors: [
                  color.withValues(alpha: atlas ? .26 : .24),
                  color.withValues(alpha: atlas ? .01 : .015)
                ]).createShader(plot));
      canvas.drawPath(
          path,
          Paint()
            ..color = color
            ..style = PaintingStyle.stroke
            ..strokeWidth = atlas ? 1.85 : 1.7
            ..strokeCap = StrokeCap.round
            ..strokeJoin = StrokeJoin.round);
      if (atlas) return;
      canvas.drawCircle(
          Offset(plot.right,
              plot.bottom - plot.height * rate(samples.last) / peak),
          2,
          Paint()..color = color);
    }

    // Each trace uses its own peak. Reading a low upload rate must not depend
    // on how large a concurrent download happens to be.
    trace((sample) => sample.downBytesPerSec, NetPilotTheme.brand, 0);
    trace((sample) => sample.upBytesPerSec,
        atlas ? _atlasUpload : NetPilotTheme.healthy, width + gap);
  }

  @override
  bool shouldRepaint(_ThroughputPainter oldDelegate) =>
      oldDelegate.atlas != atlas || !listEquals(oldDelegate.samples, samples);
}
