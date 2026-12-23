import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../design/route_colors.dart';
import '../app_strings.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/scoped_target_transfer_models.dart';
import '../diagnostics/value_formatters.dart';
import 'target_evidence_presentation.dart';
import 'target_route_labels.dart';

typedef _Attempt = pb.RuntimeEnhancementTargetTransferAdoption;

enum ObservedSelection { backup, comparison, sample }

/// A single record can contain several sockets. A newer failure, a tied
/// timestamp, or an older TLS observation must not lend its exit or bytes to
/// another visit. The full history stays available in the disclosures.
class RouteRecordOverview extends StatelessWidget {
  const RouteRecordOverview({
    super.key,
    required this.record,
    required this.datagrams,
    required this.expired,
    required this.now,
    required this.stateLabel,
    this.confirmedAttempt,
    this.selection,
  });

  final ScopedTargetTransferRecordView record;
  final List<ScopedDatagramAttemptView> datagrams;
  final bool expired;
  final int now;
  final String stateLabel;
  final String? confirmedAttempt;
  final ObservedSelection? selection;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final entry = record.facts;
    final transfer = record.transfer;
    final winner = scopedTlsWinnerRoute(entry);
    final race = winner == null ? null : entry.lastTlsHelloRace;
    final attempts = transfer?.adoptions ?? const <_Attempt>[];
    final times = <String, int>{};
    void observe(String id, Int64 stamp) {
      if (stamp.toInt() > (times[id] ?? 0)) times[id] = stamp.toInt();
    }

    for (final a in attempts) {
      observe(a.attemptId, a.observedAtUnixMs);
    }
    for (final a in datagrams) {
      observe(a.facts.attemptId, a.facts.observedAtUnixMs);
    }
    if (race != null) observe(race.winnerAttemptId, race.observedAtUnixMs);
    final at = times.isEmpty
        ? entry.observedAtUnixMs.toInt()
        : times.values.reduce((a, b) => a > b ? a : b);
    final id = times.keys.where((key) => times[key] == at).singleOrNull;
    final attempt = attempts.where((a) => a.attemptId == id).singleOrNull;
    final udp = datagrams.where((a) => a.facts.attemptId == id).singleOrNull;
    final kind = id != null && id == confirmedAttempt ? selection : null;
    final handshake = race != null && race.winnerAttemptId == id;
    final original = targetRouteName(context, record.source.originalAdapter);
    final failed =
        attempt?.stage == 'adapter_error' || udp?.setupFailed == true;
    final closed = attempt?.stage == 'transport_closed';
    final old = expired ||
        transfer?.state == 'expired' ||
        entry.validUntilUnixMs > Int64.ZERO &&
            now >= entry.validUntilUnixMs.toInt();
    final verified = attempt != null && hasObservedRoute(attempt);
    final measured =
        attempt != null && (attempt.stage == 'transport_progress' || closed);
    String? exit;
    if (kind != null && verified) {
      exit = targetRouteChain(context, attempt.adapterChain);
    } else if (handshake && winner != null) {
      final chain = winner.chain;
      if (chain.isNotEmpty) {
        exit = targetRouteChain(context, chain);
      } else if (winner.direct != null) {
        exit = winner.direct! ? text('直连', 'Direct') : text('代理', 'Proxy');
      }
    } else if (udp != null &&
        udp.matchedReply &&
        udp.facts.adapterChain.isNotEmpty) {
      exit = targetRouteChain(context, udp.facts.adapterChain);
    } else if (verified &&
        const {'rank_selected', 'tls_hello_race'}
            .contains(attempt.selection.actualAttemptLane) &&
        attempt.candidateIdentity ==
            attempt.selection.selectedCandidateIdentity &&
        !attempt.selection.rankBasis.startsWith('transfer_') &&
        attempt.selection.rankBasis != 'target_transfer_preferred') {
      exit = targetRouteChain(context, attempt.adapterChain);
    }
    final colors = Theme.of(context).colorScheme;
    final accent = old
        ? colors.onSurfaceVariant
        : failed || udp?.quicInitialTimedOut == true
            ? colors.routeWarning
            : kind != null || handshake
                ? colors.routeSelection
                : colors.routeProxy;
    final heading = old
        ? text('已过期的连接记录', 'Expired connection record')
        : failed
            ? text('未能建连', 'Could not connect')
            : handshake
                ? text('TLS 握手竞速', 'TLS handshake race')
                : switch (kind) {
                    ObservedSelection.backup =>
                      text('NetPilot · 备用接管', 'NetPilot · Backup path'),
                    ObservedSelection.sample =>
                      'NetPilot · ${context.t.connectionSampling}',
                    ObservedSelection.comparison => text(
                        '已按传输表现选路', 'Route selected using transfer evidence'),
                    null when udp?.quicInitialTimedOut == true =>
                      text('QUIC 初包超时', 'QUIC Initial timed out'),
                    null when udp?.matchedReply == true =>
                      text('UDP 双向收发', 'Two-way UDP'),
                    null when measured => closed
                        ? text('连接已结束', 'Connection ended')
                        : text('已记录流量', 'Traffic recorded'),
                    null when transfer == null =>
                      text('线路观察', 'Route observation'),
                    null => stateLabel,
                  };
    final numbers = <_Reading>[
      if (handshake)
        _Reading(
            Icons.bolt_rounded,
            'ServerHello',
            '${(race.clientHelloToServerHelloUs.toInt() / 1000).toStringAsFixed(1)} ms',
            colors.routeSelection,
            key: ValueKey('scoped-tls-hello-race:${entry.id}')),
      if (udp != null && udp.firstReplyElapsedMs > 0)
        _Reading(Icons.timer_outlined, text('首包回应', 'First reply'),
            '${udp.firstReplyElapsedMs} ms', colors.routeSelection),
      if (measured || udp != null && !udp.setupFailed) ...[
        _Reading(
            Icons.arrow_downward_rounded,
            text('接收', 'Received'),
            _bytes(measured ? attempt.downloadBytes : udp!.facts.receivedBytes),
            colors.routeProxy),
        _Reading(
            Icons.arrow_upward_rounded,
            text('发送', 'Sent'),
            _bytes(measured ? attempt.uploadBytes : udp!.facts.sentBytes),
            colors.routeDirect),
      ]
    ];
    final note = switch (kind) {
      ObservedSelection.sample => text('正在取样，暂不能判断哪条更快。',
          'Sampling a new route. It is too early to tell which is faster.'),
      ObservedSelection.backup => text('首选线路未能连接，这次用了获准的备用线路。',
          'The first path could not connect. This connection used an approved backup.'),
      ObservedSelection.comparison => text('按同一目标的传输表现选择。',
          'Based on transfer measurements for this destination.'),
      null when handshake && exit == null => text('已记录首次握手响应，未保留胜出出口。',
          'Handshake timed. The winning exit is unknown.'),
      null when failed || udp?.quicInitialTimedOut == true => null,
      null when times.length > 1 && id == null => text('同一时刻有多条记录，请分开查看。',
          'Several attempts share the latest time. See each separately.'),
      null when transfer != null && attempts.isEmpty && !handshake =>
        text('暂无对应的实际出口记录。', 'No correlated actual-use receipt.'),
      null when attempt != null && !measured && !handshake =>
        text('尚未观察到双向流量。', 'No two-way traffic recorded yet.'),
      null => null,
    };
    final timestamp = targetTimestamp(context, at);
    final today = targetTimestamp(context, now);
    final time = at > 0 &&
            now > 0 &&
            timestamp.substring(0, 10) == today.substring(0, 10)
        ? timestamp.substring(11)
        : timestamp;
    final status = [
      if (closed && (handshake || kind != null))
        text('连接已结束', 'Connection ended'),
      if (kind != null || handshake)
        text('访问结果待确认', 'Access result unconfirmed'),
      if (record.permissionCurrent == false)
        text('读取时授权失效', 'Permission no longer valid at read'),
      if (record.sourceCurrent == false) text('来源已变化', 'Source changed'),
    ].join(' · ');
    return Container(
      key: ValueKey('route-overview:${entry.id}'),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: accent.withValues(alpha: .12)),
        gradient: LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors: [
              Color.alphaBlend(accent.withValues(alpha: .065),
                  colors.surfaceContainerLowest),
              colors.routeWash,
              colors.surfaceContainerLowest,
            ]),
      ),
      padding: const EdgeInsets.fromLTRB(14, 13, 14, 12),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Wrap(
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: 8,
            runSpacing: 4,
            children: [
              Row(mainAxisSize: MainAxisSize.min, children: [
                Icon(
                    old
                        ? Icons.history_rounded
                        : failed
                            ? Icons.link_off_rounded
                            : kind != null || handshake
                                ? Icons.auto_awesome_rounded
                                : Icons.alt_route_rounded,
                    size: 17,
                    color: accent),
                const SizedBox(width: 6),
                Flexible(
                    child: Text(heading,
                        key: ValueKey('scoped-transfer-state:${entry.id}'),
                        style: TextStyle(
                            color: accent,
                            fontSize: 14,
                            height: 1.35,
                            fontWeight: FontWeight.w800))),
              ]),
              Text(time,
                  style: TextStyle(
                      color: colors.onSurfaceVariant,
                      fontSize: 12,
                      fontWeight: FontWeight.w600)),
            ]),
        const SizedBox(height: 14),
        LayoutBuilder(builder: (context, box) {
          final nodes = _RoutePair(
              original: original,
              exit: exit,
              exitLabel: handshake && !verified
                  ? text('握手胜出', 'Handshake winner')
                  : text('实际出口', 'Actual route'),
              accent: accent,
              race: handshake);
          if (numbers.isEmpty) return nodes;
          final metrics = _Readings(numbers);
          if (box.maxWidth >= MediaQuery.textScalerOf(context).scale(640)) {
            return Row(children: [
              Expanded(child: nodes),
              const SizedBox(width: 18),
              Expanded(child: metrics)
            ]);
          }
          return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [nodes, const SizedBox(height: 14), metrics]);
        }),
        if (note != null)
          Padding(
              padding: const EdgeInsets.only(top: 10),
              child: Text(note,
                  style: Theme.of(context)
                      .textTheme
                      .bodySmall
                      ?.copyWith(color: colors.onSurface, height: 1.5))),
        if (status.isNotEmpty)
          Padding(
              padding: const EdgeInsets.only(top: 9),
              child: Text(status,
                  style: Theme.of(context)
                      .textTheme
                      .bodySmall
                      ?.copyWith(color: colors.onSurfaceVariant))),
      ]),
    );
  }

  static String _bytes(Int64 value) => value.isNegative
      ? '${value.toStringUnsigned()} B'
      : formatByteCount(value.toInt());
}

class _RoutePair extends StatelessWidget {
  const _RoutePair(
      {required this.original,
      required this.exit,
      required this.exitLabel,
      required this.accent,
      required this.race});
  final String original, exitLabel;
  final String? exit;
  final Color accent;
  final bool race;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    Widget node(String label, String value, Color color) =>
        Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(label,
              style: TextStyle(
                  fontSize: 12, color: colors.onSurfaceVariant, height: 1.3)),
          const SizedBox(height: 4),
          Text(value,
              style: TextStyle(
                  fontSize: 16,
                  height: 1.3,
                  color: color,
                  fontWeight: FontWeight.w800)),
        ]);
    final start = node(targetText(context, '原配置出口', 'Original route'), original,
        colors.onSurface);
    if (exit == null) return start;
    final end = node(exitLabel, exit!, accent);
    return LayoutBuilder(builder: (context, box) {
      final scale = MediaQuery.textScalerOf(context);
      if (box.maxWidth < scale.scale(226) ||
          original.length + exit!.length > 30) {
        return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          start,
          Padding(
              padding: const EdgeInsets.symmetric(vertical: 4),
              child: Icon(Icons.south_rounded, size: 17, color: accent)),
          end
        ]);
      }
      return Row(children: [
        Expanded(child: start),
        Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10),
            child: CustomPaint(
                size: const Size(46, 32), painter: _LinkPainter(accent, race))),
        Expanded(child: end)
      ]);
    });
  }
}

class _LinkPainter extends CustomPainter {
  const _LinkPainter(this.accent, this.race);
  final Color accent;
  final bool race;
  @override
  void paint(Canvas canvas, Size size) {
    final mid = size.height / 2;
    final end = size.width - 5;
    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeWidth = 1.8;
    Path path(double bend) => Path()
      ..moveTo(3, mid)
      ..cubicTo(17, mid, 16, mid + bend, 24, mid + bend)
      ..cubicTo(31, mid + bend, 32, mid, end, mid);
    if (race) {
      canvas.drawPath(path(7), paint..color = NetPilotTheme.brandHighlight);
    }
    canvas.drawPath(path(race ? -7 : 0), paint..color = accent);
    paint.style = PaintingStyle.fill;
    canvas.drawCircle(Offset(3, mid), 3, paint..color = NetPilotTheme.brand);
    canvas.drawCircle(
        Offset(end, mid), 6, paint..color = accent.withValues(alpha: .14));
    canvas.drawCircle(Offset(end, mid), 3, paint..color = accent);
  }

  @override
  bool shouldRepaint(_LinkPainter oldDelegate) =>
      oldDelegate.accent != accent || oldDelegate.race != race;
}

class _Reading {
  const _Reading(this.icon, this.label, this.value, this.color, {this.key});
  final IconData icon;
  final String label, value;
  final Color color;
  final Key? key;
}

class _Readings extends StatelessWidget {
  const _Readings(this.values);
  final List<_Reading> values;
  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    Widget tile(_Reading r) => Column(
            key: r.key,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(mainAxisSize: MainAxisSize.min, children: [
                Icon(r.icon, color: r.color, size: 14),
                const SizedBox(width: 3),
                Flexible(
                    child: Text(r.label,
                        style: TextStyle(
                            color: colors.onSurfaceVariant,
                            fontSize: 11,
                            height: 1.4,
                            fontWeight: FontWeight.w600))),
              ]),
              const SizedBox(height: 4),
              Text(r.value,
                  style: TextStyle(
                      color: colors.onSurface,
                      fontSize: 15,
                      fontWeight: FontWeight.w800,
                      height: 1.25)),
            ]);
    return Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 10),
        decoration: BoxDecoration(
            color: colors.surfaceContainerLow,
            borderRadius: BorderRadius.circular(12)),
        child: LayoutBuilder(builder: (context, box) {
          final scale = MediaQuery.textScalerOf(context);
          if (box.maxWidth / values.length < scale.scale(77)) {
            return Column(spacing: 7, children: [
              for (final r in values)
                Row(key: r.key, children: [
                  Icon(r.icon, size: 15, color: r.color),
                  const SizedBox(width: 5),
                  Expanded(
                      child: Text(r.label,
                          style: TextStyle(
                              color: colors.onSurfaceVariant, fontSize: 12))),
                  const SizedBox(width: 6),
                  Flexible(
                      child: Text(r.value,
                          textAlign: TextAlign.end,
                          style: const TextStyle(
                              fontSize: 14, fontWeight: FontWeight.w800))),
                ])
            ]);
          }
          return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            for (final (i, r) in values.indexed) ...[
              if (i != 0)
                Container(
                    margin: const EdgeInsets.symmetric(horizontal: 6),
                    width: 1,
                    height: 38,
                    color: colors.outlineVariant),
              Expanded(
                  flex: i == 0 && values.length == 3 ? 12 : 10, child: tile(r))
            ]
          ]);
        }));
  }
}
