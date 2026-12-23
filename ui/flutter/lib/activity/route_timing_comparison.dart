import 'package:flutter/material.dart';

import '../design/route_colors.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'target_evidence_presentation.dart';

typedef _Timing = ({String name, bool direct, int ms, int samples});

/// Each row is a captured P50 from one scope. A response that starts at the
/// TLS handshake and a complete short exchange have different clocks. Never
/// subtract them, join different grants, or count a sample as a visit saved.
class RouteTimingComparison extends StatefulWidget {
  const RouteTimingComparison._(this._read, this._exchange);

  final List<_Timing> _read, _exchange;

  static Widget? fromValidated(pb.RuntimeEnhancementTargetCacheEntry entry,
      List<ScopedResponseStartPriorView> priors) {
    if (priors.length < 2) return null;
    final read = <_Timing>[], exchange = <_Timing>[];
    for (final prior in priors) {
      if (prior.eligibleForRank != true ||
          prior.facts.state != 'waiting_prior_current') {
        continue;
      }
      final facts = prior.facts;
      final path = entry.paths
          .where((row) =>
              row.candidateIdentity == facts.candidateIdentity &&
              row.identityKind == 'scoped_branch' &&
              row.level == 'bidirectional')
          .singleOrNull
          ?.path;
      if (path == null ||
          path.graphGeneration != entry.paths.first.path.graphGeneration) {
        return null;
      }
      final group =
          facts.measurementKind == 'short_exchange_waiting' ? exchange : read;
      group.add((
        name: path.name,
        direct: path.type == 'direct',
        ms: facts.waitingP50Ms,
        samples: facts.sampleCount
      ));
    }
    for (final group in [read, exchange]) {
      // Two nested members may share the same display name. Avoid an
      // ambiguous chart, leave the original per-identity technical data.
      if (group.length < 2 ||
          group
                  .map((item) => item.direct ? 'DIRECT' : item.name)
                  .toSet()
                  .length !=
              group.length) {
        group.clear();
      }
    }
    if (read.isEmpty && exchange.isEmpty) return null;
    return RouteTimingComparison._(read, exchange);
  }

  @override
  State<RouteTimingComparison> createState() => _RouteTimingComparisonState();
}

class _RouteTimingComparisonState extends State<RouteTimingComparison> {
  bool preferRead = false;
  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final read =
        widget._exchange.isEmpty || preferRead && widget._read.isNotEmpty;
    final both = widget._exchange.isNotEmpty && widget._read.isNotEmpty;
    final timings = read ? widget._read : widget._exchange;
    final theme = Theme.of(context);
    final muted = theme.colorScheme.onSurfaceVariant;
    final blue = theme.colorScheme.routeProxy;
    final green = theme.colorScheme.routeDirect;
    final peak = timings.map((v) => v.ms).reduce((a, b) => a > b ? a : b);
    final label = theme.textTheme.bodySmall?.copyWith(color: muted);
    String phase(bool first) =>
        first ? text('首次下行', 'First read') : text('短连接收发', 'Short exchange');
    Widget bar(_Timing t) {
      final color = t.direct ? green : blue;
      final name = t.direct ? text('直连', 'Direct') : t.name;
      return Padding(
          padding: const EdgeInsets.only(top: 10),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Wrap(
                alignment: WrapAlignment.spaceBetween,
                spacing: 9,
                runSpacing: 3,
                children: [
                  Text(name, style: theme.textTheme.labelLarge),
                  Text('${t.ms} ms · ${t.samples} ${text("次", "samples")}',
                      style: theme.textTheme.labelMedium?.copyWith(
                          color: color, fontWeight: FontWeight.w700)),
                ]),
            const SizedBox(height: 5),
            ClipRRect(
                borderRadius: BorderRadius.circular(4),
                child: ColoredBox(
                    color: muted.withValues(alpha: .09),
                    child: FractionallySizedBox(
                        alignment: Alignment.centerLeft,
                        widthFactor: t.ms / peak,
                        child: ColoredBox(
                            color: color, child: const SizedBox(height: 5))))),
          ]));
    }

    return Container(
      key: const Key('route-timing-comparison'),
      margin: const EdgeInsets.symmetric(vertical: 8),
      padding: const EdgeInsets.all(13),
      decoration: BoxDecoration(
          color: blue.withValues(alpha: .05),
          borderRadius: BorderRadius.circular(16)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Row(children: [
          Icon(Icons.query_stats_rounded, color: blue, size: 18),
          const SizedBox(width: 7),
          Expanded(
              child: Text(text('历史等待时间 · 中位数', 'Median historical wait'),
                  style: theme.textTheme.titleSmall)),
        ]),
        const SizedBox(height: 4),
        if (both)
          Wrap(spacing: 8, children: [
            for (final first in [false, true])
              ChoiceChip(
                  key: ValueKey('timing-stage-${first ? "read" : "exchange"}'),
                  selected: read == first,
                  showCheckmark: false,
                  label: Text(phase(first)),
                  onSelected: (_) => setState(() => preferRead = first)),
          ])
        else
          Text(phase(read),
              style: theme.textTheme.labelMedium?.copyWith(color: blue)),
        for (final t in timings) bar(t),
        const SizedBox(height: 9),
        Text(
            read
                ? text('从拨号到首次读取数据，可能只读到握手。',
                    'From dialing to the first read, which may be a handshake.')
                : text('含后续收发的等待时间，无法推算本次节省时间。',
                    'Includes waits after upload. Savings on this visit are unknown.'),
            style: label),
      ]),
    );
  }
}
