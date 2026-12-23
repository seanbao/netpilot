part of 'target_details_page.dart';

/// Show only one attributable visit. A group name and the selected member can
/// differ even without a NetPilot decision, so the arrow compares the two
/// observations without implying that a switch or a speed-up occurred.
class _VisitRoute extends StatelessWidget {
  const _VisitRoute(
      {required this.visit, required this.ownedVisit, this.ruleLine});

  final _TargetVisit visit;
  final bool ownedVisit;
  final Widget? ruleLine;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context).textTheme;
    final decision = ownedVisit ? visit.decision : null;
    final event = visit.event;
    final original = event?.originalAdapter ??
        (ownedVisit ? visit.entry?.source.originalAdapter : null);
    final path = _visitPath(context, visit, ownedVisit: ownedVisit);
    final configured = original == null || original.isEmpty
        ? null
        : targetRouteName(context, original);
    final sharedExit = ownedVisit ? visit.sharedExit : null;
    final direct = sharedExit != null
        ? sharedExit.first == 'DIRECT'
        : decision != null
            ? decision.chain.isNotEmpty
                ? decision.chain.first == 'DIRECT'
                : decision.direct == true
            : event?.actualAdapter == 'DIRECT';
    final handshake = decision?.stage == 'tls_hello_race';
    final mode = decision != null &&
            decision.attempt.isNotEmpty &&
            decision.stage != 'adapter_error' &&
            (path != null || handshake)
        ? switch (decision.lane) {
            'ordered_prebusiness_fallback' => text('备用接管', 'Backup path'),
            'trial_candidate' => text('授权试用', 'Approved trial'),
            'tls_hello_race' when handshake =>
              text('TLS 握手竞速', 'TLS handshake race'),
            'quic_initial_fallback' => text('QUIC 备用接管', 'QUIC fallback'),
            'original_rule_preferred' =>
              text('原规则优先', 'Original rule preferred'),
            'short_connection_exploration' => context.t.connectionSampling,
            'interaction_history_preferred' =>
              text('近期响应更快', 'Faster recent responses'),
            'post_hello_reply_preferred' =>
              text('握手后回包优先', 'Post-handshake response'),
            'transfer_consistency_preferred' =>
              text('稳定性优选', 'Consistent downloads'),
            'target_transfer_preferred' =>
              text('传输优选', 'Transfer-based selection'),
            _ => null,
          }
        : null;
    final hello = handshake ? visit.entry?.lastTlsHelloRace : null;
    final elapsedUs = hello?.clientHelloToServerHelloUs.toInt() ?? 0;
    final failed = decision?.stage == 'adapter_error' ||
        event?.dialOutcome == 'failed' ||
        event?.dialOutcome == 'deadline';
    final unknown = visit.ambiguous
        ? text('多次访问时间相同，出口待确认', 'Concurrent visits · exit unconfirmed')
        : failed
            ? text('连接未建立', 'Connection failed')
            : text('未确认', 'Unconfirmed');
    final showPair = configured != null && configured != path;
    final originalRule = decision?.lane == 'original_rule_preferred';
    final assisted = mode != null &&
        !originalRule &&
        (handshake || decision?.confirmed == true);
    final color =
        assisted ? NetPilotTheme.selectedRoute : NetPilotTheme.graphMuted;
    final faded = visit.entry != null && !ownedVisit;
    final stamp = targetTimestamp(context, visit.at);
    final label = sharedExit != null
        ? text('同一时刻的连接', 'Concurrent connections')
        : mode != null
            ? 'NetPilot · $mode'
            : faded
                ? text('历史记录', 'Past record')
                : event?.ordinaryObservation != null
                    ? path != null
                        ? text('按原配置连接', 'Configured route')
                        : text('原配置观察', 'Route observation')
                    : text('连接路径', 'Connection path');
    final route = _RouteEnd(
      key: const ValueKey('target-evidence-hop-4'),
      label: sharedExit != null
          ? text('共同出口', 'Shared exit')
          : handshake && decision?.confirmed != true
              ? text('握手胜出', 'Handshake winner')
              : decision != null && !decision.confirmed && path != null
                  ? text('尝试线路', 'Attempted path')
                  : text('实际出口', 'Actual exit'),
      name: path ?? unknown,
      icon: path == null
          ? failed
              ? Icons.error_outline_rounded
              : Icons.help_outline_rounded
          : direct
              ? Icons.public_rounded
              : Icons.dns_outlined,
      accent: path == null
          ? failed
              ? NetPilotTheme.problem
              : NetPilotTheme.graphMuted
          : assisted
              ? NetPilotTheme.selectedRoute
              : direct
                  ? NetPilotTheme.healthy
                  : NetPilotTheme.brand,
    );
    final origin = !showPair
        ? null
        : _RouteEnd(
            label: text('原配置', 'Configured'),
            name: configured,
            icon: original == 'DIRECT'
                ? Icons.public_rounded
                : Icons.hub_outlined,
            accent: NetPilotTheme.graphMuted,
          );
    return ExperienceSection(
      key: const Key('target-visit-route'),
      radius: NetPilotRadii.hero,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 10),
            child: Wrap(
              key: const ValueKey('target-evidence-hop-3'),
              runSpacing: 5,
              spacing: 8,
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                DecoratedBox(
                  decoration: ShapeDecoration(
                    color: assisted
                        ? NetPilotTheme.selectedRouteSurface
                        : NetPilotTheme.fieldSurface,
                    shape: const StadiumBorder(),
                  ),
                  child: Padding(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Icon(
                            assisted
                                ? Icons.auto_awesome_rounded
                                : faded
                                    ? Icons.history_rounded
                                    : Icons.route_outlined,
                            size: 15,
                            color: color),
                        const SizedBox(width: 5),
                        Flexible(
                            child: Text(label,
                                style: theme.labelMedium?.copyWith(
                                    color: color,
                                    fontWeight: FontWeight.w800))),
                      ],
                    ),
                  ),
                ),
                Text(stamp,
                    style: theme.labelSmall
                        ?.copyWith(color: NetPilotTheme.graphMuted)),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: DecoratedBox(
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(17),
                gradient: LinearGradient(
                  colors: [
                    NetPilotTheme.graphBlue,
                    Color.lerp(Colors.white, route.accent, .08)!,
                  ],
                ),
              ),
              child: Padding(
                padding:
                    const EdgeInsets.symmetric(horizontal: 11, vertical: 14),
                child: origin == null
                    ? route
                    : LayoutBuilder(builder: (context, constraints) {
                        final length = origin.name.length + route.name.length;
                        final tall = constraints.maxWidth <
                            (length > 34 ? 430 : 275) *
                                MediaQuery.textScalerOf(context).scale(1);
                        final connector = _RouteConnector(
                            vertical: tall, accent: color, assisted: assisted);
                        return tall
                            ? Column(
                                crossAxisAlignment: CrossAxisAlignment.stretch,
                                children: [
                                    origin,
                                    Align(
                                      alignment:
                                          AlignmentDirectional.centerStart,
                                      child: connector,
                                    ),
                                    route,
                                  ])
                            : Row(children: [
                                Expanded(child: origin),
                                connector,
                                Expanded(child: route),
                              ]);
                      }),
              ),
            ),
          ),
          if (elapsedUs > 0 ||
              mode != null &&
                  (decision?.lane == 'short_connection_exploration' ||
                      decision?.lane == 'interaction_history_preferred' ||
                      decision?.lane == 'post_hello_reply_preferred'))
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 10, 16, 0),
              child: Row(
                children: [
                  Icon(
                      elapsedUs > 0
                          ? Icons.timer_outlined
                          : Icons.query_stats_outlined,
                      size: 16,
                      color: color),
                  const SizedBox(width: 6),
                  Flexible(
                    child: Text(
                      elapsedUs > 0
                          ? text(
                              '握手响应 ${(elapsedUs / 1000).toStringAsFixed(1)} ms',
                              'TLS response ${(elapsedUs / 1000).toStringAsFixed(1)} ms')
                          : context.t.cacheReason(decision!.lane),
                      style: theme.labelMedium
                          ?.copyWith(color: NetPilotTheme.graphMuted),
                    ),
                  ),
                ],
              ),
            ),
          if (ruleLine != null) ...[
            const Padding(
              padding: EdgeInsets.fromLTRB(14, 10, 14, 0),
              child: Divider(height: 1, color: NetPilotTheme.hairline),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(14, 3, 10, 4),
              child: KeyedSubtree(
                key: const ValueKey('target-evidence-hop-2'),
                child: ruleLine!,
              ),
            ),
          ] else
            const SizedBox(height: 12),
        ],
      ),
    );
  }
}

class _RouteEnd extends StatelessWidget {
  const _RouteEnd({
    super.key,
    required this.label,
    required this.name,
    required this.icon,
    required this.accent,
  });

  final String label, name;
  final IconData icon;
  final Color accent;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context).textTheme;
    return Row(children: [
      DecoratedBox(
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: Colors.white,
          border: Border.all(color: accent.withValues(alpha: .12)),
          boxShadow: [
            BoxShadow(
                color: accent.withValues(alpha: .10),
                offset: const Offset(0, 2),
                blurRadius: 6),
          ],
        ),
        child: SizedBox.square(
            dimension: 34, child: Icon(icon, color: accent, size: 19)),
      ),
      const SizedBox(width: 8),
      Expanded(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label,
                style: theme.labelSmall
                    ?.copyWith(color: NetPilotTheme.graphMuted)),
            const SizedBox(height: 2),
            Text(name,
                style: theme.titleSmall?.copyWith(
                    color: accent == NetPilotTheme.graphMuted
                        ? NetPilotTheme.ink
                        : accent,
                    fontWeight: FontWeight.w800)),
          ],
        ),
      ),
    ]);
  }
}

class _RouteConnector extends StatelessWidget {
  const _RouteConnector(
      {required this.vertical, required this.accent, required this.assisted});
  final bool vertical, assisted;
  final Color accent;

  @override
  Widget build(BuildContext context) => SizedBox(
        width: 36,
        height: 28,
        child: RotatedBox(
          quarterTurns: vertical ? 1 : 0,
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              if (assisted)
                Container(
                    width: 6,
                    height: 6,
                    decoration:
                        BoxDecoration(shape: BoxShape.circle, color: accent)),
              Icon(Icons.east_rounded, size: 20, color: accent),
            ],
          ),
        ),
      );
}
