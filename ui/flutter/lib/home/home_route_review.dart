import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import 'home_network_scene.dart';
import 'home_route_outcome.dart';

/// Rebuilt from the visible search results, never from the current grant or
/// a total accumulated across sessions. A trial is a cost, not a win.
class HomeRouteReviewStats {
  HomeRouteReviewStats(Iterable<HomeNetworkConnection> lines) {
    final seen = <String>{};
    for (final line in lines) {
      final row = line.observation;
      if (line.id.isEmpty || !seen.add(line.id)) continue;
      visible++;
      if (row.routeSource == RuntimeRouteSource.unknown) {
        unrecorded++;
        continue;
      }
      final decision = row.routeDecision;
      final review = decision?.review;
      final result = HomeRouteOutcome.of(row);
      final received = row.downloadBytes > 0;
      if (review?.detail case final detail?) {
        reasons[detail] = (reasons[detail] ?? 0) + 1;
      }
      if (review?.tlsRaceSkip != null) skipped++;
      if (review?.basis == RuntimeSelectionBasis.tlsRace &&
          !review!.directRaced) {
        relayRaces++;
      }
      if (result == HomeRouteOutcome.unrecorded) unrecorded++;
      if (result == HomeRouteOutcome.originalRule) byRule++;
      if (result == HomeRouteOutcome.single) single++;
      if (review?.detail?.deferredTrial == true) {
        if (review?.detail == RuntimeSelectionDetail.costGuard) {
          guarded++;
        } else {
          paced++;
        }
        if (received) deferredReplies++;
      }
      if (review?.detail?.heldHistory == true) historyHeld++;
      if (review?.detail == RuntimeSelectionDetail.segments) segments++;
      if (review?.detail == RuntimeSelectionDetail.interactive) interactive++;
      if (review?.detail == RuntimeSelectionDetail.shortPair) firstPairs++;
      if (result == HomeRouteOutcome.fallback) {
        fallbacks++;
        if (received) fallbackReplies++;
      } else if (result == HomeRouteOutcome.trial ||
          review?.basis == RuntimeSelectionBasis.exploration) {
        trials++;
        if (received) trialReplies++;
      } else if (review?.basis == RuntimeSelectionBasis.tlsRace &&
          review!.directRaced &&
          line.hops.isNotEmpty) {
        if (line.direct) {
          direct++;
        } else {
          proxy++;
        }
        if (review.serverHelloUs > 0) _handshakes.add(review.serverHelloUs);
      } else if (review?.detail?.hasDeliveryComparison == true) {
        histories++;
        if (review!.priorDeliveryGapMs > 0) {
          _gaps.add(review.priorDeliveryGapMs);
        }
      } else if (review?.detail == RuntimeSelectionDetail.quicComparison) {
        quic++;
      } else if (review?.basis == RuntimeSelectionBasis.transfer ||
          review?.basis == RuntimeSelectionBasis.transferRetained) {
        transfers++;
      }
    }
  }

  int visible = 0, unrecorded = 0, byRule = 0, single = 0;
  int skipped = 0, relayRaces = 0;
  final reasons = <RuntimeSelectionDetail, int>{};
  int count(RuntimeSelectionDetail detail) => reasons[detail] ?? 0;

  // Describe only the current result set. A missing receipt cannot prove a
  // missing permission or an unavailable alternative.
  String? contextNote(bool zh) {
    if (visible == 0) return null;
    if (unrecorded == visible) {
      return zh
          ? '这些连接缺少选路记录，无法判断是否比较过线路。'
          : 'These connections have no record of a route comparison.';
    }
    if (single == visible) {
      return zh
          ? '这些连接只有一条可选线路，或已固定出口。'
          : 'These connections had one eligible route or a fixed exit.';
    }
    if (byRule == visible) {
      return zh
          ? '按配置连接，未记录其他候选线路。'
          : 'Configured routes used. No alternatives were recorded.';
    }
    final cold = count(RuntimeSelectionDetail.cold) +
        count(RuntimeSelectionDetail.learning);
    final wait = count(RuntimeSelectionDetail.waiting);
    final limit = count(RuntimeSelectionDetail.budget) +
        count(RuntimeSelectionDetail.window);
    if (wait > 0) {
      return zh
          ? '$wait 条连接在等上一轮试路结果。'
          : '$wait awaiting an earlier trial result.';
    }
    if (limit > 0) {
      return zh
          ? '$limit 条连接已到本轮试路上限或时间不足。'
          : '$limit reached the trial or time limit.';
    }
    if (skipped > 0) {
      return zh
          ? '$skipped 条连接未进行 TLS 竞速，点开记录查看原因。'
          : 'TLS race skipped on $skipped. Open a connection for details.';
    }
    if (cold > 0) {
      return zh
          ? '$cold 条连接先按原路收发，等待更多样本。'
          : '$cold using the original route while collecting samples.';
    }
    if (relayRaces > 0) {
      return zh
          ? '代理之间比较了 $relayRaces 次握手，直连未参与这些比较。'
          : '$relayRaces TLS races between proxies only.';
    }
    return null;
  }

  int paced = 0, guarded = 0, historyHeld = 0, deferredReplies = 0;
  int interactive = 0, segments = 0, firstPairs = 0;
  int get deferred => paced + guarded;
  int get extra => deferred + historyHeld + interactive + segments;
  int direct = 0, proxy = 0;
  int histories = 0, trials = 0, trialReplies = 0;
  int fallbacks = 0, fallbackReplies = 0, quic = 0, transfers = 0;
  final _handshakes = <int>[];
  final _gaps = <int>[];
  int get races => direct + proxy;
  int get total => races + histories + trials + fallbacks + quic + transfers;
  int get gapSamples => _gaps.length;
  int get handshakeSamples => _handshakes.length;
  double? get handshakeMs => _median(_handshakes, 1000);
  double? get gapMs => _median(_gaps, 1);
  static double? _median(List<int> values, int units) {
    if (values.isEmpty) return null;
    values.sort();
    final i = values.length ~/ 2;
    return (values[i] + values[(values.length - 1) ~/ 2]) / (2 * units);
  }
}

/// The summary is a scrollable part of the inventory. It never displaces
/// the detail pane or covers the first connection in short landscape windows.
class HomeRouteReviewSummary extends StatefulWidget {
  const HomeRouteReviewSummary({super.key, required this.lines});
  final List<HomeNetworkConnection> lines;

  @override
  State<HomeRouteReviewSummary> createState() => _HomeRouteReviewSummaryState();
}

class _HomeRouteReviewSummaryState extends State<HomeRouteReviewSummary> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final s = HomeRouteReviewStats(widget.lines);
    final zh = context.t.isZh;
    final theme = Theme.of(context);
    final dark = theme.brightness == Brightness.dark;
    final ink = dark ? theme.colorScheme.onSurface : NetPilotTheme.ink;
    final muted =
        dark ? theme.colorScheme.onSurfaceVariant : NetPilotTheme.graphMuted;
    final blue = dark ? const Color(0xff96c5ff) : NetPilotTheme.navigation;
    final green = dark ? const Color(0xff5ce1c3) : NetPilotTheme.healthy;
    final purple = dark ? const Color(0xffcfb8ff) : NetPilotTheme.selectedRoute;
    final label =
        theme.textTheme.labelMedium?.copyWith(color: muted, height: 1.32);
    final strong = theme.textTheme.labelLarge
        ?.copyWith(color: ink, height: 1.32, fontWeight: FontWeight.w700);
    if (s.total + s.extra == 0) {
      final reason = s.contextNote(zh);
      if (reason == null) return const SizedBox.shrink();
      return Padding(
          key: const Key('route-review-context'),
          padding: const EdgeInsets.fromLTRB(2, 7, 2, 9),
          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Icon(Icons.info_outline_rounded, color: muted, size: 16),
            const SizedBox(width: 6),
            Expanded(child: Text(reason, style: label)),
          ]));
    }
    String ms(double n) =>
        '${n.toStringAsFixed(n < 10 || n % 1 != 0 ? 1 : 0)} ms';
    Widget stat(String name, String value, Color color) => Padding(
          padding: const EdgeInsets.only(top: 8),
          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Expanded(child: Text(name, style: label)),
            const SizedBox(width: 8),
            ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 108),
                child: Text(value,
                    textAlign: TextAlign.end,
                    style: strong?.copyWith(color: color))),
          ]),
        );
    final topResults = [
      if (s.deferred > 0)
        zh
            ? '暂缓后 ${s.deferredReplies}/${s.deferred} 有回包'
            : 'Deferred · ${s.deferredReplies}/${s.deferred} with replies',
      if (s.fallbacks > 0)
        zh
            ? '备用接手 ${s.fallbackReplies}/${s.fallbacks} 有回包'
            : 'Fallback · ${s.fallbackReplies}/${s.fallbacks} with replies',
      if (s.histories > 0)
        zh ? '复用记录 ${s.histories}' : 'History ${s.histories}',
      if (s.historyHeld > 0)
        zh ? '重新评估 ${s.historyHeld}' : 'Reassessing ${s.historyHeld}',
      if (s.segments + s.interactive > 0)
        zh
            ? '对比耗时 ${s.segments + s.interactive}'
            : 'Delivery ${s.segments + s.interactive}',
      if (s.quic + s.transfers > 0)
        zh
            ? '传输比较 ${s.quic + s.transfers}'
            : 'Transfers ${s.quic + s.transfers}',
      if (s.trials > 0) zh ? '试路 ${s.trials}' : 'Trials ${s.trials}',
    ];
    final title = s.races > 0
        ? (zh ? '直连与代理 · TLS' : 'Direct vs proxy · TLS')
        : (zh ? '选路概览' : 'Route activity');
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 7),
      child: Material(
        borderRadius: BorderRadius.circular(18),
        clipBehavior: Clip.antiAlias,
        color: dark
            ? theme.colorScheme.surfaceContainerHigh
            : const Color(0xfff1f6ff),
        child: Ink(
          decoration: BoxDecoration(
            gradient: LinearGradient(colors: [
              blue.withValues(alpha: .04),
              purple.withValues(alpha: .045),
            ]),
          ),
          child: Semantics(
            button: true,
            expanded: _expanded,
            child: InkWell(
              key: const Key('route-review-summary'),
              onTap: () => setState(() => _expanded = !_expanded),
              child: Padding(
                padding:
                    const EdgeInsets.symmetric(horizontal: 13, vertical: 11),
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Row(children: [
                        Icon(Icons.insights_rounded, size: 19, color: purple),
                        const SizedBox(width: 7),
                        Expanded(child: Text(title, style: strong)),
                        Text(
                            zh
                                ? '${s.races > 0 ? s.races : s.total + s.extra} 次'
                                : '${s.races > 0 ? s.races : s.total + s.extra}',
                            style: strong),
                        const SizedBox(width: 5),
                        Icon(
                            _expanded
                                ? Icons.keyboard_arrow_up
                                : Icons.keyboard_arrow_down,
                            color: muted,
                            size: 19),
                      ]),
                      if (s.races > 0) ...[
                        const SizedBox(height: 9),
                        ClipRRect(
                          borderRadius: BorderRadius.circular(3),
                          child: SizedBox(
                              height: 5,
                              child: Row(
                                  crossAxisAlignment:
                                      CrossAxisAlignment.stretch,
                                  children: [
                                    if (s.direct != 0)
                                      Expanded(
                                          flex: s.direct,
                                          child: const ColoredBox(
                                              color:
                                                  NetPilotTheme.healthyBright)),
                                    if (s.direct > 0 && s.proxy > 0)
                                      const SizedBox(width: 3),
                                    if (s.proxy != 0)
                                      Expanded(
                                          flex: s.proxy,
                                          child: const ColoredBox(
                                              color: NetPilotTheme.navigation)),
                                  ])),
                        ),
                        const SizedBox(height: 6),
                        Wrap(
                            alignment: WrapAlignment.spaceBetween,
                            spacing: 8,
                            runSpacing: 4,
                            children: [
                              Text(
                                  zh
                                      ? '直连先响应 ${s.direct}'
                                      : 'Direct first ${s.direct}',
                                  style: label?.copyWith(
                                      color: green,
                                      fontWeight: FontWeight.w700)),
                              Text(
                                  zh
                                      ? '代理先响应 ${s.proxy}'
                                      : 'Proxy first ${s.proxy}',
                                  style: label?.copyWith(
                                      color: blue,
                                      fontWeight: FontWeight.w700)),
                            ]),
                      ],
                      if (!_expanded && topResults.isNotEmpty) ...[
                        const SizedBox(height: 6),
                        Wrap(spacing: 12, runSpacing: 4, children: [
                          for (final caption in topResults.take(2))
                            Row(mainAxisSize: MainAxisSize.min, children: [
                              DecoratedBox(
                                  decoration: BoxDecoration(
                                      shape: BoxShape.circle, color: purple),
                                  child: const SizedBox.square(dimension: 5)),
                              const SizedBox(width: 5),
                              Flexible(child: Text(caption, style: label)),
                            ]),
                        ]),
                      ],
                      if (_expanded) ...[
                        const SizedBox(height: 7),
                        Divider(height: 1, color: muted.withValues(alpha: .16)),
                        if (s.deferred > 0) ...[
                          const SizedBox(height: 10),
                          Container(
                            key: const Key('route-deferred'),
                            decoration: BoxDecoration(
                                color: purple.withValues(alpha: .075),
                                borderRadius: BorderRadius.circular(12)),
                            padding: const EdgeInsets.symmetric(
                                vertical: 9, horizontal: 10),
                            child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Row(children: [
                                    Icon(Icons.schedule_rounded,
                                        size: 17, color: purple),
                                    const SizedBox(width: 6),
                                    Expanded(
                                        child: Text(
                                            zh ? '暂缓试路' : 'Trials deferred',
                                            style: strong)),
                                    Text('${s.deferred}',
                                        style: strong?.copyWith(color: purple)),
                                  ]),
                                  const SizedBox(height: 5),
                                  Text(
                                      [
                                        if (s.paced > 0)
                                          zh
                                              ? '同批试路已达上限 ${s.paced}'
                                              : 'Trial limit for this batch ${s.paced}',
                                        if (s.guarded > 0)
                                          zh
                                              ? '备选近期较慢 ${s.guarded}'
                                              : 'Recent slow replies ${s.guarded}',
                                      ].join('  ·  '),
                                      style: label),
                                  stat(
                                      zh
                                          ? '当前线路收到数据'
                                          : 'Replies on current route',
                                      '${s.deferredReplies} / ${s.deferred}',
                                      green),
                                ]),
                          )
                        ],
                        if (s.handshakeMs case final n?)
                          stat(
                              zh
                                  ? '胜出握手中位数（${s.handshakeSamples} 次）'
                                  : 'Median winning TLS time (${s.handshakeSamples})',
                              ms(n),
                              blue),
                        if (s.histories > 0)
                          stat(zh ? '参考历史收发' : 'Past transfers used',
                              '${s.histories}', purple),
                        if (s.firstPairs > 0)
                          stat(zh ? '其中沿用首轮结果' : 'Including recent leads',
                              '${s.firstPairs}', purple),
                        if (s.historyHeld > 0) ...[
                          stat(zh ? '未沿用历史' : 'History set aside',
                              '${s.historyHeld}', muted),
                          const SizedBox(height: 3),
                          Wrap(spacing: 10, runSpacing: 3, children: [
                            for (final (detail, name) in [
                              (
                                RuntimeSelectionDetail.historyPaused,
                                zh ? '响应变慢' : 'Slower replies'
                              ),
                              (
                                RuntimeSelectionDetail.historyContext,
                                zh ? '条件变化' : 'Changed context'
                              ),
                              (
                                RuntimeSelectionDetail.historyExpired,
                                zh ? '已过期' : 'Expired'
                              ),
                            ])
                              if (s.count(detail) > 0)
                                Text('$name ${s.count(detail)}', style: label),
                          ]),
                        ],
                        if (s.interactive > 0)
                          stat(zh ? '按短请求耗时比较' : 'Short request timings',
                              '${s.interactive}', blue),
                        if (s.segments > 0)
                          stat(zh ? '按分段到达时间比较' : 'Chunk delivery timings',
                              '${s.segments}', blue),
                        if (s.gapMs case final n?)
                          stat(
                              zh
                                  ? (s.gapSamples == 1
                                      ? '历史耗时差（1 条）'
                                      : '历史耗时差中位数（${s.gapSamples} 条）')
                                  : (s.gapSamples == 1
                                      ? 'Past gap (1)'
                                      : 'Median past gap (${s.gapSamples})'),
                              ms(n),
                              purple),
                        if (s.quic > 0)
                          stat(zh ? '参考 QUIC 收发' : 'QUIC timings used',
                              '${s.quic}', blue),
                        if (s.transfers > 0)
                          stat(zh ? '参考下载表现' : 'Download comparisons',
                              '${s.transfers}', blue),
                        if (s.trials > 0)
                          stat(zh ? '试路后收到数据' : 'Trials with replies',
                              '${s.trialReplies} / ${s.trials}', green),
                        if (s.fallbacks > 0)
                          stat(zh ? '备用接手后收到数据' : 'Fallbacks with replies',
                              '${s.fallbackReplies} / ${s.fallbacks}', green),
                        if (s.relayRaces > 0)
                          stat(zh ? '代理之间的握手竞速' : 'Proxy-only TLS races',
                              '${s.relayRaces}', blue),
                        if (s.skipped > 0)
                          stat(zh ? '跳过 TLS 竞速' : 'TLS races skipped',
                              '${s.skipped}', muted),
                        if (s.byRule + s.single + s.unrecorded > 0) ...[
                          const SizedBox(height: 9),
                          Text(
                              [
                                if (s.byRule > 0)
                                  zh
                                      ? '按配置 ${s.byRule}'
                                      : 'Configured ${s.byRule}',
                                if (s.single > 0)
                                  zh
                                      ? '固定或单路 ${s.single}'
                                      : 'Fixed or single ${s.single}',
                                if (s.unrecorded > 0)
                                  zh
                                      ? '依据未记录 ${s.unrecorded}'
                                      : 'No evidence ${s.unrecorded}',
                              ].join('  ·  '),
                              style: label)
                        ],
                        if (s.gapSamples > 0 ||
                            s.trials + s.fallbacks + s.deferred > 0) ...[
                          const SizedBox(height: 9),
                          Text(
                              s.gapSamples > 0
                                  ? (zh
                                      ? '耗时差来自历史样本，无法推算本次节省时间。'
                                      : 'Past gaps do not measure savings on this visit.')
                                  : (zh
                                      ? '回包只说明收到数据，访问结果以应用为准。'
                                      : 'Check the app to confirm success.'),
                              style: label)
                        ],
                      ]
                    ]),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
