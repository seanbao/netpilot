import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models/runtime_models.dart';
import '../design/route_colors.dart';
import 'home_network_scene.dart';
import 'home_route_outcome.dart';

/// What can be asserted from this receipt alone. A numeric gap describes
/// an earlier comparison, never a probability or a time saved on this flow.
enum RouteEvidenceKind {
  tls,
  tcp,
  paired,
  reference,
  trial,
  fallback,
  held,
  constrained,
  unknown;

  static RouteEvidenceKind of(RuntimeObservationView flow) {
    final review = flow.routeDecision?.review;
    switch (HomeRouteOutcome.of(flow)) {
      case HomeRouteOutcome.unrecorded:
      case HomeRouteOutcome.originalRule:
        return unknown;
      case HomeRouteOutcome.single:
        return constrained;
      case HomeRouteOutcome.trial:
        return trial;
      case HomeRouteOutcome.fallback:
        return fallback;
      case HomeRouteOutcome.deferred:
        return held;
      default:
        break;
    }
    if (review == null) return unknown;
    if (review.basis == RuntimeSelectionBasis.tlsRace) return tls;
    final detail = review.detail;
    if (detail == RuntimeSelectionDetail.tcpConnectRace) return tcp;
    if (detail == RuntimeSelectionDetail.shortPair ||
        review.priorDeliveryGapMs > 0) {
      return paired;
    }
    if (detail?.heldHistory == true || detail?.deferredTrial == true) {
      return held;
    }
    if (review.basis == RuntimeSelectionBasis.transfer ||
        review.basis == RuntimeSelectionBasis.transferRetained) {
      return reference;
    }
    return switch (detail) {
      RuntimeSelectionDetail.interactive ||
      RuntimeSelectionDetail.segments ||
      RuntimeSelectionDetail.recent ||
      RuntimeSelectionDetail.history ||
      RuntimeSelectionDetail.quicComparison =>
        reference,
      RuntimeSelectionDetail.cooldown ||
      RuntimeSelectionDetail.budget ||
      RuntimeSelectionDetail.window ||
      RuntimeSelectionDetail.waiting =>
        held,
      _ => unknown,
    };
  }

  String label(bool zh) => switch (this) {
        tls => zh ? '本次握手实测' : 'TLS race',
        tcp => zh ? '本次建连实测' : 'TCP setup race',
        paired => zh ? '有历史对照' : 'Past comparison',
        reference => zh ? '历史参考' : 'Past performance',
        trial => zh ? '试路待验证' : 'Trial · unconfirmed',
        fallback => zh ? '备用线路接手' : 'Fallback',
        held => zh ? '暂缓比较' : 'Comparison on hold',
        constrained => zh ? '配置限定' : 'Route constraint',
        unknown => zh ? '选路说明' : 'Route details',
      };

  String limit(bool zh) => switch (this) {
        tls => zh
            ? '比较的是 TLS 握手，内容加载速度还要看后续传输。'
            : 'This race ends at the TLS response. Content delivery can still take longer.',
        tcp => zh
            ? '请求只交给先就绪的线路。建连快，收到内容未必快。'
            : 'Only the first ready route carried the request. Response time can still vary.',
        paired => zh
            ? '依据该目标以往的收发，无法推算本次节省时间。'
            : 'Based on earlier transfers to this destination. Time saved on this visit is unknown.',
        reference => zh
            ? '参考过往表现选路，本条记录没有两条线路的耗时差。'
            : 'The choice used past performance. No timing gap was recorded here.',
        trial => zh
            ? '用本次收发了解备选表现。收到数据也不能确定哪条更快。'
            : 'This trial samples one route. A reply alone cannot show which route is faster.',
        fallback => zh
            ? '优先恢复连接。备用线路接手不代表它通常更快。'
            : 'Fallback prioritizes connectivity. It does not establish a speed advantage.',
        held => zh
            ? '这次没有新的比较结果。下次建连会重新判断。'
            : 'No new comparison here. A new connection can be evaluated again.',
        constrained => zh
            ? '本次缺少可比较的其他线路，无法判断速度优势。'
            : 'No alternative was available for a speed comparison here.',
        unknown => zh
            ? '没有可用的速度对照。候选线路不一定都尝试过。'
            : 'No speed comparison was recorded. Some candidates may never have been tried.',
      };

  IconData get icon => switch (this) {
        tls || tcp => Icons.bolt_rounded,
        paired => Icons.compare_arrows_rounded,
        reference => Icons.history_rounded,
        trial => Icons.explore_outlined,
        fallback => Icons.alt_route_rounded,
        held => Icons.schedule_rounded,
        constrained => Icons.tune_rounded,
        unknown => Icons.info_outline_rounded,
      };
}

/// Keep a concise explanation in the scrollable connection details. Expanding
/// is local to this flow and does not initiate a check or change the route.
class HomeRouteEvidence extends StatefulWidget {
  const HomeRouteEvidence(
      {super.key, required this.line, required this.description});

  final HomeNetworkConnection line;
  final String description;

  @override
  State<HomeRouteEvidence> createState() => _HomeRouteEvidenceState();
}

class _HomeRouteEvidenceState extends State<HomeRouteEvidence> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final zh = context.t.isZh;
    final kind = RouteEvidenceKind.of(widget.line.observation);
    final tone = switch (kind) {
      RouteEvidenceKind.tls || RouteEvidenceKind.tcp => colors.routeProxy,
      RouteEvidenceKind.reference ||
      RouteEvidenceKind.paired =>
        colors.routeSelection,
      RouteEvidenceKind.fallback ||
      RouteEvidenceKind.trial =>
        colors.routeDirect,
      _ => colors.onSurfaceVariant,
    };
    final small = theme.textTheme.bodySmall
        ?.copyWith(color: colors.onSurfaceVariant, height: 1.42);
    final lines = widget.description.split('\n');
    final gap =
        widget.line.observation.routeDecision?.review?.priorDeliveryGapMs ?? 0;
    final hasGap = kind == RouteEvidenceKind.paired && gap > 0;
    final headline = hasGap
        ? (zh ? '两路历史耗时差 · $gap ms' : 'Past timing gap · $gap ms')
        : lines.first;
    return Material(
        color: tone.withValues(alpha: .065),
        borderRadius: BorderRadius.circular(14),
        clipBehavior: Clip.antiAlias,
        child: Semantics(
            expanded: _expanded,
            button: true,
            child: InkWell(
                key: const Key('route-evidence-toggle'),
                onTap: () => setState(() => _expanded = !_expanded),
                child: Padding(
                    padding: const EdgeInsets.symmetric(
                        horizontal: 12, vertical: 10),
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          Row(children: [
                            Icon(kind.icon, color: tone, size: 17),
                            const SizedBox(width: 5),
                            Expanded(
                                child: Text(kind.label(zh),
                                    style: theme.textTheme.labelLarge?.copyWith(
                                        color: tone,
                                        fontWeight: FontWeight.w700))),
                            Icon(
                                _expanded
                                    ? Icons.expand_less_rounded
                                    : Icons.expand_more_rounded,
                                size: 20,
                                color: tone),
                          ]),
                          const SizedBox(height: 4),
                          Text(headline,
                              key: const Key('target-route-evidence'),
                              maxLines: _expanded ? null : 2,
                              overflow:
                                  _expanded ? null : TextOverflow.ellipsis,
                              style: theme.textTheme.bodyMedium?.copyWith(
                                  height: 1.34,
                                  fontWeight: hasGap ? FontWeight.w600 : null)),
                          if (_expanded) ...[
                            if (lines.length > 1) ...[
                              const SizedBox(height: 4),
                              Text(lines.skip(1).join('\n'), style: small)
                            ],
                            Divider(
                                height: 16, color: tone.withValues(alpha: .17)),
                            Text(kind.limit(zh),
                                key: const Key('route-evidence-limit'),
                                style: small),
                          ],
                        ])))));
  }
}
