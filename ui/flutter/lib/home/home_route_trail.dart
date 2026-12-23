import 'package:flutter/material.dart';

import '../design/route_colors.dart';
import '../app_strings.dart';
import '../bridge/live_connection_telemetry.dart';
import '../bridge/models/runtime_models.dart';
import 'home_network_scene.dart';
import 'home_route_outcome.dart';

/// A history of connection starts within the filtered list. Never infer a
/// retry, migration, improvement, or a convergence duration from the order.
class HomeRouteTrail extends StatelessWidget {
  const HomeRouteTrail({
    super.key,
    required this.selected,
    required this.matches,
    this.telemetry,
  });

  final HomeNetworkConnection selected;
  final List<HomeNetworkConnection> matches;
  final LiveConnectionTelemetrySnapshot? telemetry;

  List<HomeNetworkConnection> get entries {
    final flow = selected.observation;
    final p = flow.provenance;
    if (p == null || flow.routeDecision?.review == null) return const [];
    final app = telemetry?.ownerFor(flow);
    final seen = <String>{};
    final rows = <HomeNetworkConnection>[];
    for (final line in matches) {
      if (line.target != selected.target || line.hops.isEmpty) continue;
      final row = line.observation;
      // A retained YAML route deliberately has no grant hash. Keep its
      // own row alongside reroutes without attributing their grants to it.
      final q = row.provenance;
      if (q == null ||
          q.owner != p.owner ||
          q.producerOpaqueId != p.producerOpaqueId ||
          q.producerGeneration != p.producerGeneration ||
          row.routeSource == RuntimeRouteSource.unknown ||
          row.routeDecision?.review == null ||
          row.rule != flow.rule ||
          row.routeDecision?.originalAdapter !=
              flow.routeDecision?.originalAdapter ||
          row.createdAt <= 0 ||
          row.createdAt > 8640000000000 ||
          row.createdAt > line.evidenceAt ||
          !seen.add(line.id)) {
        continue;
      }
      final owner = telemetry?.ownerFor(row);
      if (owner?.uid != app?.uid || owner?.packageName != app?.packageName) {
        continue;
      }
      rows.add(line);
    }
    if (rows.length < 2 || !rows.any((line) => line.id == selected.id)) {
      return const [];
    }
    rows.sort((a, b) {
      final recency =
          b.observation.createdAt.compareTo(a.observation.createdAt);
      return recency != 0 ? recency : a.id.compareTo(b.id);
    });
    return rows;
  }

  @override
  Widget build(BuildContext context) {
    final rows = entries;
    if (rows.isEmpty) return const SizedBox.shrink();
    final zh = context.t.isZh;
    String text(String cn, String en) => zh ? cn : en;
    final theme = Theme.of(context);
    final muted = theme.colorScheme.onSurfaceVariant;
    final accent = theme.colorScheme.routeSelection;
    final selectedIndex = rows.indexWhere((line) => line.id == selected.id);
    final start =
        (selectedIndex - 2).clamp(0, (rows.length - 5).clamp(0, rows.length));
    final window = rows.skip(start).take(5).toList();
    final sameSecond =
        window.map((row) => row.observation.createdAt).toSet().length <
            window.length;

    Widget point(HomeNetworkConnection line) {
      final row = line.observation;
      final at = TimeOfDay.fromDateTime(
          DateTime.fromMillisecondsSinceEpoch(row.createdAt * 1000));
      String pad(int x) => x.toString().padLeft(2, '0');
      final time =
          '${pad(at.hour)}:${pad(at.minute)}:${pad(row.createdAt % 60)}';
      final current = line.id == selected.id;
      final review = row.routeDecision!.review!;
      final reason = switch (review.detail) {
        RuntimeSelectionDetail.confirmation => text('复测备选', 'Trial recheck'),
        RuntimeSelectionDetail.recheck => text('重新比较', 'Recheck'),
        RuntimeSelectionDetail.tcpConnectRace => text('并行建连', 'TCP race'),
        RuntimeSelectionDetail.shortPair ||
        RuntimeSelectionDetail.recent ||
        RuntimeSelectionDetail.history =>
          text('参考历史', 'Past delivery'),
        RuntimeSelectionDetail.cold => text('暂无可用记录', 'No usable history'),
        RuntimeSelectionDetail.quicRecovery => text('QUIC 备用重试', 'QUIC retry'),
        RuntimeSelectionDetail.interactive =>
          text('最近交互表现', 'Recent interactions'),
        RuntimeSelectionDetail.segments => text('分段到达时间', 'Chunk timings'),
        _ when review.basis == RuntimeSelectionBasis.tlsRace =>
          text('TLS 竞速', 'TLS race'),
        _ => HomeRouteOutcome.of(row).label(zh),
      };
      final exit = line.direct ? text('直连', 'Direct') : line.hops.last;
      final ink = line.direct
          ? theme.colorScheme.routeDirect
          : theme.colorScheme.routeProxy;
      return Container(
          key: ValueKey(('route-trail', line.id)),
          padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 7),
          decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(10),
              color: current ? accent.withValues(alpha: .09) : null),
          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Icon(Icons.circle, size: 7, color: ink)),
            const SizedBox(width: 7),
            Expanded(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                  Wrap(spacing: 8, children: [
                    Text(time,
                        style: theme.textTheme.labelMedium
                            ?.copyWith(color: muted)),
                    if (current)
                      Text(text('所选连接', 'Selected'),
                          style: theme.textTheme.labelMedium
                              ?.copyWith(color: accent)),
                  ]),
                  Wrap(spacing: 8, children: [
                    Text(exit,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelLarge?.copyWith(
                            color: ink, fontWeight: FontWeight.w700)),
                    Text(reason, style: theme.textTheme.bodySmall),
                  ]),
                ])),
          ]));
    }

    return Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: Material(
            color: accent.withValues(alpha: .045),
            borderRadius: BorderRadius.circular(16),
            clipBehavior: Clip.antiAlias,
            child: ExpansionTile(
                key: const Key('route-trail'),
                shape: const Border(),
                collapsedShape: const Border(),
                tilePadding: const EdgeInsets.symmetric(horizontal: 13),
                childrenPadding: const EdgeInsets.fromLTRB(8, 0, 8, 9),
                leading: Icon(Icons.history_rounded, size: 20, color: accent),
                title: Text(text('同一目标的线路记录', 'Routes for this destination'),
                    style: theme.textTheme.titleSmall),
                subtitle: Text(
                    text('选中连接附近的 ${window.length} 条 · 按建立时间',
                        '${window.length} nearby connections by start time'),
                    style: theme.textTheme.bodySmall?.copyWith(color: muted)),
                children: [
                  for (final line in window) point(line),
                  if (sameSecond)
                    Text(
                        text('同一秒内的连接无法区分先后。',
                            'Starts within the same second are unordered.'),
                        style:
                            theme.textTheme.bodySmall?.copyWith(color: muted)),
                ])));
  }
}
