import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../design/route_colors.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import 'home_network_scene.dart';
import 'home_network_inspector.dart' show homeTlsRaceSkipLabel;
import 'home_route_outcome.dart';
import 'home_route_evidence.dart';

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
      // Count only the recorded exit. A measured candidate, a handoff
      // and a one-off trial do not prove that a route was adopted.
      final adopted = result == HomeRouteOutcome.changed &&
          row.routeSource == RuntimeRouteSource.netpilot &&
          line.hops.isNotEmpty;
      if (adopted) {
        if (received) adoptedReplies++;
        final basis = RouteEvidenceKind.of(row);
        adoptionEvidence[basis] = (adoptionEvidence[basis] ?? 0) + 1;
        if (line.direct) {
          adoptedDirect++;
        } else {
          adoptedProxy++;
        }
        if (review?.detail?.hasDeliveryComparison == true &&
            review!.priorDeliveryGapMs > 0) {
          _adoptedGaps.add(review.priorDeliveryGapMs);
        }
      }
      if (review?.detail case final detail?) {
        reasons[detail] = (reasons[detail] ?? 0) + 1;
      }
      if (review?.tlsRaceSkip case final reason?) {
        skips[reason] = (skips[reason] ?? 0) + 1;
      }
      if (review != null &&
          row.network == 'tcp' &&
          review.directCandidate &&
          review.count >= 2 &&
          review.basis != RuntimeSelectionBasis.fixed &&
          review.basis != RuntimeSelectionBasis.onlyEligible) {
        directEligible++;
        if (review.directRaced) directParticipation++;
      }
      if (review?.basis == RuntimeSelectionBasis.tlsRace) {
        // A race and its actual exit are distinct facts. Missing hops cannot
        // turn into a proxy win or make a recorded race disappear.
        if (!review!.directRaced && !line.direct) {
          relayRaces++;
        } else if (review.directRaced &&
            line.hops.isNotEmpty &&
            result != HomeRouteOutcome.fallback &&
            result != HomeRouteOutcome.trial) {
          if (line.direct) {
            direct++;
          } else {
            proxy++;
          }
          if (review.serverHelloUs > 0) _handshakes.add(review.serverHelloUs);
        }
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
      } else if (review?.detail == RuntimeSelectionDetail.tcpConnectRace) {
        tcpRaces++;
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

  final adoptionEvidence = <RouteEvidenceKind, int>{};
  int adoptedDirect = 0, adoptedProxy = 0, adoptedReplies = 0;
  int tcpRaces = 0;
  int get adopted => adoptedDirect + adoptedProxy;
  final _adoptedGaps = <int>[];
  int get adoptedSamples => _adoptedGaps.length;
  double? get adoptedGapMs => _median(_adoptedGaps, 1);

  int visible = 0, unrecorded = 0, byRule = 0, single = 0;
  int relayRaces = 0, directEligible = 0, directParticipation = 0;
  final skips = <RuntimeTlsRaceSkip, int>{};
  int get skipped => skips.values.fold(0, (sum, n) => sum + n);
  int get cold => count(RuntimeSelectionDetail.cold);
  int get checkingAgain =>
      count(RuntimeSelectionDetail.confirmation) +
      count(RuntimeSelectionDetail.recheck);
  int get delivery => histories + interactive + segments + quic + transfers;
  int get gated =>
      count(RuntimeSelectionDetail.waiting) +
      count(RuntimeSelectionDetail.window) +
      count(RuntimeSelectionDetail.budget) +
      count(RuntimeSelectionDetail.cooldown);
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
    final learning = cold + count(RuntimeSelectionDetail.learning);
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
    if (learning > 0) {
      return zh
          ? '$learning 条连接先按原路收发，等待更多样本。'
          : '$learning using the original route while collecting samples.';
    }
    if (relayRaces > 0) {
      return zh
          ? '代理之间比较了 $relayRaces 次握手，直连未参与这些比较。'
          : '$relayRaces TLS races between proxies only.';
    }
    if (count(RuntimeSelectionDetail.cooldown) > 0) {
      return zh ? '备选线路仍在等待下次重试。' : 'The next retry is on hold.';
    }
    if (count(RuntimeSelectionDetail.datagram) > 0) {
      return zh
          ? 'UDP 沿用原路，未记录 QUIC 比较。'
          : 'Original UDP route. No QUIC comparison recorded.';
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
  int get total =>
      races + tcpRaces + histories + trials + fallbacks + quic + transfers;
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
    final blue = theme.colorScheme.routeProxy;
    final green = theme.colorScheme.routeDirect;
    final purple = theme.colorScheme.routeSelection;
    final label =
        theme.textTheme.labelMedium?.copyWith(color: muted, height: 1.32);
    final strong = theme.textTheme.labelLarge
        ?.copyWith(color: ink, height: 1.32, fontWeight: FontWeight.w700);

    String text(String cn, String en) => zh ? cn : en;
    final coverage = text(
        'TCP 可选直连 ${s.directEligible} 条，实际参与握手竞速 ${s.directParticipation} 条',
        'Direct eligible on ${s.directEligible} TCP connections, raced on ${s.directParticipation}');
    final reasons = [
      for (final reason in RuntimeTlsRaceSkip.values)
        if (s.skips[reason] case final n?)
          (homeTlsRaceSkipLabel(context, reason)!, n),
    ]..sort((a, b) => b.$2.compareTo(a.$2));
    final justContext =
        s.total + s.adopted + s.extra + s.relayRaces + s.directParticipation ==
            0;
    if (justContext &&
        s.directEligible == 0 &&
        reasons.isEmpty &&
        s.gated + s.cold <= 1) {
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
    String ms(double n) => n > 0 && n < .1
        ? '<0.1 ms'
        : '${n.toStringAsFixed(n < 10 || n % 1 != 0 ? 1 : 0)} ms';
    Widget stat(String name, Object value, Color color) => Padding(
          padding: const EdgeInsets.only(top: 6),
          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Expanded(child: Text(name, style: label)),
            const SizedBox(width: 8),
            ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 104),
                child: Text('$value',
                    textAlign: TextAlign.end,
                    style: strong?.copyWith(color: color))),
          ]),
        );
    Widget section(IconData icon, String name, Color accent, List<Widget> rows,
            {Key? key}) =>
        Padding(
          key: key,
          padding: const EdgeInsets.only(top: 10),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Divider(height: 1, color: muted.withValues(alpha: .15)),
            const SizedBox(height: 9),
            Row(children: [
              Icon(icon, color: accent, size: 17),
              const SizedBox(width: 6),
              Expanded(child: Text(name, style: strong)),
            ]),
            ...rows,
          ]),
        );
    final gap = s.gapMs;
    final adoptedGap = s.adoptedGapMs;
    final topResults = [
      if (s.tcpRaces > 0)
        text('TCP 并行建连 ${s.tcpRaces}', 'TCP setup races ${s.tcpRaces}'),
      if (s.guarded > 0)
        text(
            '收益不明确，暂缓 ${s.guarded} 条', 'Uncertain benefit · ${s.guarded} held'),
      if (gap != null && adoptedGap == null)
        text('历史耗时差中位数 ${ms(gap)}', 'Median past gap ${ms(gap)}')
      else if (s.delivery > 0 && s.adopted == 0)
        text('参考传输记录 ${s.delivery}', 'Delivery evidence ${s.delivery}'),
      if (s.checkingAgain > 0)
        text('复测 ${s.checkingAgain}', 'Rechecked ${s.checkingAgain}'),
      if (s.fallbacks > 0)
        text('备用接手 ${s.fallbackReplies}/${s.fallbacks} 有回包',
            'Fallback replies ${s.fallbackReplies}/${s.fallbacks}'),
      if (s.paced > 0) text('分批试路 ${s.paced}', 'Paced ${s.paced}'),
      if (s.historyHeld > 0)
        text('重新评估 ${s.historyHeld}', 'Reassessing ${s.historyHeld}'),
      if (s.trials > 0 && s.checkingAgain == 0)
        text('试路 ${s.trials}', 'Trials ${s.trials}'),
      if (s.cold > 0) text('暂无可用记录 ${s.cold}', 'No usable history ${s.cold}'),
      if (reasons.isNotEmpty) '${reasons.first.$1} ${reasons.first.$2}',
      if (s.relayRaces > 0)
        text('代理间竞速 ${s.relayRaces}', 'Proxy races ${s.relayRaces}'),
    ];
    final onlyRaces = s.races > 0 && s.adopted == 0 && s.tcpRaces == 0;
    final title = onlyRaces
        ? text('直连与代理 · TLS', 'Direct vs proxy · TLS')
        : text('选路概览', 'Route activity');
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
            purple.withValues(alpha: .045)
          ])),
          child: Semantics(
              button: true,
              expanded: _expanded,
              child: InkWell(
                key: Key(justContext
                    ? 'route-review-context'
                    : 'route-review-summary'),
                onTap: () => setState(() => _expanded = !_expanded),
                child: Padding(
                    padding: const EdgeInsets.symmetric(
                        horizontal: 13, vertical: 11),
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          Row(children: [
                            Icon(Icons.insights_rounded,
                                size: 19, color: purple),
                            const SizedBox(width: 7),
                            Expanded(child: Text(title, style: strong)),
                            Text(
                                onlyRaces
                                    ? text('${s.races} 次', '${s.races}')
                                    : text('${s.visible} 条', '${s.visible}'),
                                style: strong),
                            const SizedBox(width: 5),
                            Icon(
                                _expanded
                                    ? Icons.keyboard_arrow_up
                                    : Icons.keyboard_arrow_down,
                                color: muted,
                                size: 19),
                          ]),
                          if (s.adopted > 0) ...[
                            const SizedBox(height: 7),
                            Wrap(
                                key: const Key('route-adopted'),
                                spacing: 12,
                                runSpacing: 4,
                                children: [
                                  Text(
                                      text('智能改选 ${s.adopted}',
                                          'Rerouted ${s.adopted}'),
                                      style: strong?.copyWith(color: purple)),
                                  if (s.adoptedDirect > 0)
                                    Text(
                                        text('改走直连 ${s.adoptedDirect}',
                                            'To direct ${s.adoptedDirect}'),
                                        style: label?.copyWith(color: green)),
                                  if (s.adoptedProxy > 0)
                                    Text(
                                        text('改走代理 ${s.adoptedProxy}',
                                            'To proxy ${s.adoptedProxy}'),
                                        style: label?.copyWith(color: blue)),
                                ]),
                            if (adoptedGap != null)
                              Padding(
                                  padding: const EdgeInsets.only(top: 4),
                                  child: Text(
                                      text(
                                          s.adoptedSamples == 1
                                              ? '改选依据 · 历史耗时差 ${ms(adoptedGap)}'
                                              : '改选依据 · ${s.adoptedSamples} 条历史耗时差中位数 ${ms(adoptedGap)}',
                                          s.adoptedSamples == 1
                                              ? 'Past gap · ${ms(adoptedGap)}'
                                              : 'Median past gap · ${ms(adoptedGap)} (${s.adoptedSamples})'),
                                      key: const Key('route-adopted-evidence'),
                                      style: label)),
                          ],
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
                                          if (s.direct > 0)
                                            Expanded(
                                                flex: s.direct,
                                                child: const ColoredBox(
                                                    color: NetPilotTheme
                                                        .healthyBright)),
                                          if (s.direct > 0 && s.proxy > 0)
                                            const SizedBox(width: 3),
                                          if (s.proxy > 0)
                                            Expanded(
                                                flex: s.proxy,
                                                child: const ColoredBox(
                                                    color: NetPilotTheme
                                                        .navigation)),
                                        ]))),
                            const SizedBox(height: 6),
                            Wrap(
                                alignment: WrapAlignment.spaceBetween,
                                spacing: 8,
                                runSpacing: 4,
                                children: [
                                  Text(
                                      text('直连先响应 ${s.direct}',
                                          'Direct first ${s.direct}'),
                                      style: label?.copyWith(
                                          color: green,
                                          fontWeight: FontWeight.w700)),
                                  Text(
                                      text('代理先响应 ${s.proxy}',
                                          'Proxy first ${s.proxy}'),
                                      style: label?.copyWith(
                                          color: blue,
                                          fontWeight: FontWeight.w700)),
                                ]),
                          ],
                          if (s.directEligible > 0 &&
                              (_expanded ||
                                  s.directParticipation !=
                                      s.directEligible)) ...[
                            const SizedBox(height: 6),
                            Text(coverage,
                                key: const Key('route-review-coverage'),
                                style: label)
                          ],
                          if (!_expanded && topResults.isNotEmpty) ...[
                            const SizedBox(height: 6),
                            Wrap(spacing: 12, runSpacing: 4, children: [
                              for (final caption in topResults.take(2))
                                Text(caption,
                                    style: label?.copyWith(
                                        color: purple,
                                        fontWeight: FontWeight.w600)),
                            ]),
                          ],
                          if (_expanded) ...[
                            if (s.adopted > 0)
                              section(
                                  Icons.auto_awesome_rounded,
                                  text('改选依据', 'Why routes changed'),
                                  purple,
                                  [
                                    for (final kind in RouteEvidenceKind.values)
                                      if (s.adoptionEvidence[kind]
                                          case final n?)
                                        stat(
                                            kind == RouteEvidenceKind.unknown
                                                ? text('未记录速度对照',
                                                    'No speed comparison')
                                                : kind.label(zh),
                                            n,
                                            purple),
                                    const SizedBox(height: 4),
                                    Text(
                                        text(
                                            '改选后有 ${s.adoptedReplies}/${s.adopted} 条收到数据。访问结果以应用为准。',
                                            '${s.adoptedReplies}/${s.adopted} received data after rerouting. Check the app for the result.'),
                                        key: const Key(
                                            'route-adoption-coverage'),
                                        style: label),
                                  ],
                                  key: const Key('route-adoption-evidence')),
                            if (s.tcpRaces > 0)
                              section(Icons.alt_route_rounded,
                                  text('TCP 并行建连', 'TCP setup races'), blue, [
                                stat(
                                    text('采用先就绪的线路',
                                        'Used the first ready route'),
                                    s.tcpRaces,
                                    blue),
                                const SizedBox(height: 4),
                                Text(RouteEvidenceKind.tcp.limit(zh),
                                    style: label),
                              ]),
                            if (s.directParticipation + s.relayRaces > 0)
                              section(Icons.bolt_rounded,
                                  text('TLS 握手表现', 'TLS handshakes'), blue, [
                                if (s.handshakeMs case final n?)
                                  stat(
                                      text('胜出耗时中位数（${s.handshakeSamples} 次）',
                                          'Median winning time (${s.handshakeSamples})'),
                                      ms(n),
                                      blue),
                                if (s.relayRaces > 0)
                                  stat(text('仅代理间竞速', 'Between proxies'),
                                      s.relayRaces, blue),
                                const SizedBox(height: 4),
                                Text(
                                    text('握手耗时不含后续内容的加载时间。',
                                        'TLS timing excludes content delivery.'),
                                    style: label),
                              ]),
                            if (s.delivery > 0)
                              section(
                                  Icons.insights_rounded,
                                  text('选路参考的传输记录', 'Past delivery used'),
                                  purple, [
                                if (s.histories > 0)
                                  stat(
                                      text('参考近期线路表现',
                                          'Recent route performance'),
                                      s.histories,
                                      purple),
                                if (s.firstPairs > 0)
                                  stat(
                                      text(
                                          '其中有目标对照', 'Destination comparisons'),
                                      s.firstPairs,
                                      purple),
                                if (gap != null) ...[
                                  stat(
                                      text(
                                          s.gapSamples == 1
                                              ? '历史耗时差（1 条）'
                                              : '历史耗时差中位数（${s.gapSamples} 条）',
                                          s.gapSamples == 1
                                              ? 'Past gap (1)'
                                              : 'Median past gap (${s.gapSamples})'),
                                      ms(gap),
                                      purple),
                                  const SizedBox(height: 4),
                                  Text(
                                      text('历史对照无法推算本次节省时间。',
                                          'Past differences, not savings on this connection.'),
                                      style: label),
                                ],
                                if (s.interactive > 0)
                                  stat(text('最近交互表现', 'Recent interactions'),
                                      s.interactive, blue),
                                if (s.segments > 0)
                                  stat(
                                      text('前 512 KiB 到达时间', 'Time to 512 KiB'),
                                      s.segments,
                                      blue),
                                if (s.quic > 0)
                                  stat(text('QUIC 收发耗时', 'QUIC timings'),
                                      s.quic, blue),
                                if (s.transfers > 0)
                                  stat(text('下载表现', 'Download comparisons'),
                                      s.transfers, blue),
                              ]),
                            if (s.trials + s.fallbacks > 0)
                              section(Icons.alt_route_rounded,
                                  text('试路与回退', 'Trials and fallback'), green, [
                                if (s.trials > 0)
                                  stat(text('试路后收到数据', 'Trials with replies'),
                                      '${s.trialReplies} / ${s.trials}', green),
                                if (s.checkingAgain > 0)
                                  stat(text('其中复测线路', 'Including rechecks'),
                                      s.checkingAgain, blue),
                                if (s.fallbacks > 0)
                                  stat(
                                      text('备用接手后收到数据',
                                          'Fallbacks with replies'),
                                      '${s.fallbackReplies} / ${s.fallbacks}',
                                      green),
                                const SizedBox(height: 4),
                                Text(
                                    text('收到网络数据后，访问结果仍需在应用中确认。',
                                        'A network reply alone cannot confirm that the app worked.'),
                                    style: label),
                              ]),
                            if (s.deferred + s.gated > 0)
                              section(
                                  Icons.schedule_rounded,
                                  text('暂缓试路', 'Trials deferred'),
                                  purple,
                                  [
                                    if (s.paced > 0)
                                      stat(
                                          text('同批试路已达上限',
                                              'Trial limit for this batch'),
                                          s.paced,
                                          purple),
                                    if (s.guarded > 0)
                                      stat(
                                          text('暂未看到试路收益',
                                              'No clear benefit yet'),
                                          s.guarded,
                                          purple),
                                    if (s.deferred > 0)
                                      stat(
                                          text('暂缓后当前线路收到数据',
                                              'Replies after deferral'),
                                          '${s.deferredReplies} / ${s.deferred}',
                                          green),
                                    for (final (detail, name) in [
                                      (
                                        RuntimeSelectionDetail.waiting,
                                        text('等待试路结果', 'Trial result pending')
                                      ),
                                      (
                                        RuntimeSelectionDetail.window,
                                        text('试路时间不足', 'Too little time')
                                      ),
                                      (
                                        RuntimeSelectionDetail.budget,
                                        text('本轮次数已用完', 'Trial budget spent')
                                      ),
                                      (
                                        RuntimeSelectionDetail.cooldown,
                                        text('等待下次重试', 'Waiting to retry')
                                      ),
                                    ])
                                      if (s.count(detail) > 0)
                                        stat(name, s.count(detail), muted)
                                  ],
                                  key: const Key('route-deferred')),
                            if (s.historyHeld +
                                    s.cold +
                                    s.count(RuntimeSelectionDetail.learning) >
                                0)
                              section(Icons.history_rounded,
                                  text('未沿用历史', 'History set aside'), muted, [
                                for (final (detail, name) in [
                                  (
                                    RuntimeSelectionDetail.cold,
                                    text('暂无可用记录', 'No usable history')
                                  ),
                                  (
                                    RuntimeSelectionDetail.learning,
                                    text('继续观察原路', 'Collecting samples')
                                  ),
                                  (
                                    RuntimeSelectionDetail.historyPaused,
                                    text('近期响应变慢', 'Slower replies')
                                  ),
                                  (
                                    RuntimeSelectionDetail.historyContext,
                                    text('条件变化', 'Changed context')
                                  ),
                                  (
                                    RuntimeSelectionDetail.historyExpired,
                                    text('已过期', 'Expired')
                                  ),
                                ])
                                  if (s.count(detail) > 0)
                                    stat(name, s.count(detail), muted)
                              ]),
                            if (reasons.isNotEmpty)
                              section(
                                  Icons.pause_circle_outline,
                                  text('跳过 TLS 竞速', 'TLS races skipped'),
                                  muted, [
                                for (final (name, n) in reasons)
                                  stat(name, n, muted)
                              ]),
                            if (s.single +
                                    s.byRule +
                                    s.unrecorded +
                                    s.count(RuntimeSelectionDetail.datagram) >
                                0) ...[
                              const SizedBox(height: 8),
                              Text(
                                  [
                                    if (s.single > 0)
                                      text('固定或单路 ${s.single}',
                                          'Fixed or single ${s.single}'),
                                    if (s.byRule > 0)
                                      text('按配置 ${s.byRule}',
                                          'Configured ${s.byRule}'),
                                    if (s.unrecorded > 0)
                                      text('依据未记录 ${s.unrecorded}',
                                          'No evidence ${s.unrecorded}'),
                                    if (s.count(
                                            RuntimeSelectionDetail.datagram) >
                                        0)
                                      text(
                                          'UDP 沿用原路 ${s.count(RuntimeSelectionDetail.datagram)}',
                                          'UDP kept original ${s.count(RuntimeSelectionDetail.datagram)}'),
                                  ].join(' · '),
                                  style: label),
                            ],
                          ]
                        ])),
              )),
        ),
      ),
    );
  }
}
