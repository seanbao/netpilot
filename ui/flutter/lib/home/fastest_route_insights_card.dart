import 'dart:async';

import 'package:flutter/material.dart';

import '../activity/target_evidence_presentation.dart';
import '../app_strings.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/target_evidence_models.dart';
import '../design/experience_components.dart';
import '../design/netpilot_haptics.dart';
import '../diagnostics/value_formatters.dart';

enum FastestRouteObservationKind { tlsHello, learned }

typedef FastestRouteObservation = ({
  TargetIdentityView target,
  FastestRouteObservationKind kind,
  bool? direct,
  String? exit,
  int? tlsElapsedUs,
  bool? backupWon,
  int? downloadBytesPerSec,
});

bool currentFastestRoutePermission(pb.EnhancementGrantSlot slot,
        pb.ReadEnhancementGrantsResponse desired, int now) =>
    slot.desiredState == 'active' &&
    slot.record.origin == 'explicit_review_confirm' &&
    slot.record.source.profileId == desired.profileId &&
    slot.record.source.configurationRevision == desired.configurationRevision &&
    (slot.record.expiresAtUnixMs.toInt() == 0 ||
        slot.record.expiresAtUnixMs.toInt() > now);

/// Surface at most one recent win of each kind from the current cache scope.
/// A comparison without a matching native selection is only a prediction.
List<({FastestRouteObservation observation, int until})>
    latestFastestRouteInsights(
  EnhancementTargetCachePage page,
  pb.ReadEnhancementGrantsResponse desired, {
  required String owner,
  required String artifact,
  required int now,
  String? network,
}) {
  if (owner.isEmpty ||
      artifact.isEmpty ||
      !page.freshAt(now) ||
      page.facts.profileId != desired.profileId ||
      page.facts.sourceStateVersion.lineage !=
          desired.sourceStateVersion.lineage) {
    return const [];
  }
  final granted = {
    for (final slot in desired.slots)
      if (currentFastestRoutePermission(slot, desired, now))
        slot.record.identitySha256: slot,
  };
  ({FastestRouteObservation observation, int at, int until})? raceWin,
      learnedWin;
  for (final entry in page.facts.entries) {
    final source = entry.source;
    final slot = granted[source.recordSha256];
    final entryUntil = entry.validUntilUnixMs.toInt();
    if (slot == null ||
        entryUntil <= now ||
        source.scopeSha256 != slot.scopeSha256 ||
        source.configurationRevision != desired.configurationRevision ||
        source.publication.ownerEpoch != owner ||
        source.publication.artifactSha256 != artifact ||
        (network != null && source.networkContextId != network)) {
      continue;
    }
    final until = [
      entryUntil,
      page.readUnixMs + enhancementCacheSnapshotTtlMs,
      if (slot.record.expiresAtUnixMs.toInt() > 0)
        slot.record.expiresAtUnixMs.toInt(),
    ].reduce((a, b) => a < b ? a : b);
    final race = entry.lastTlsHelloRace;
    final raceAt = race.observedAtUnixMs.toInt();
    final tlsUs = race.clientHelloToServerHelloUs.toInt();
    final winner = race.winnerCandidateIdentity;
    if (entry.hasLastTlsHelloRace() &&
        entry.target.protocol == 'tcp' &&
        winner.isNotEmpty &&
        (winner == race.primaryCandidateIdentity ||
            winner == race.secondaryCandidateIdentity) &&
        tlsUs > 0 &&
        raceAt <= page.readUnixMs &&
        raceAt > (raceWin?.at ?? 0)) {
      // Each path can have a separate record at several evidence levels.
      final types = {
        for (final record in entry.paths)
          if (record.candidateIdentity == winner) record.path.type,
      };
      final adopted = entry.transfer.adoptions
          .where((adoption) =>
              adoption.attemptId == race.winnerAttemptId &&
              adoption.candidateIdentity == winner &&
              adoption.stage != 'adapter_error')
          .firstOrNull;
      final path = entry.transfer.paths
          .where((path) => path.candidateIdentity == winner)
          .singleOrNull;
      final direct = switch (types.singleOrNull) {
        'direct' => true,
        'node' => false,
        _ => switch (path?.direction) {
            'direct' => true,
            'proxy' => false,
            _ => null,
          },
      };
      raceWin = (
        at: raceAt,
        until: until,
        observation: (
          kind: FastestRouteObservationKind.tlsHello,
          target: enhancementCacheTargetView(entry.target),
          direct: direct,
          exit: adopted?.adapterChain.firstOrNull ??
              (path?.consistentIdentity == true
                  ? path?.adapterChain.firstOrNull
                  : null),
          tlsElapsedUs: tlsUs,
          backupWon: winner == race.secondaryCandidateIdentity,
          downloadBytesPerSec: null,
        )
      );
    }

    final transfer = entry.transfer;
    final transferUntil = transfer.validUntilUnixMs.toInt();
    if (!entry.hasTransfer() ||
        transfer.state != 'comparison_ready' ||
        transfer.comparisonIdentitySha256.isEmpty ||
        !transfer.current.sourceCurrent ||
        !transfer.current.permissionCurrent ||
        !transfer.current.receiptCustodyCurrent ||
        transferUntil <= now) {
      continue;
    }
    for (final adoption in transfer.adoptions) {
      final selection = adoption.selection;
      final at = adoption.observedAtUnixMs.toInt();
      if (at <= (learnedWin?.at ?? 0) ||
          at > page.readUnixMs ||
          at < transfer.createdAtUnixMs.toInt() ||
          selection.rankBasis != 'target_transfer_preferred' ||
          selection.actualAttemptLane != 'rank_selected' ||
          selection.comparisonIdentitySha256 !=
              transfer.comparisonIdentitySha256 ||
          selection.selectedCandidateIdentity != adoption.candidateIdentity ||
          !const {
            'adapter_return',
            'transport_opened',
            'transport_progress',
            'transport_closed'
          }.contains(adoption.stage)) {
        continue;
      }
      final path = transfer.paths
          .where((path) => path.candidateIdentity == adoption.candidateIdentity)
          .singleOrNull;
      if (path == null || !const {'direct', 'proxy'}.contains(path.direction)) {
        continue;
      }
      final lower = path.lowerBytesPerSecond.toInt();
      learnedWin = (
        at: at,
        until: transferUntil < until ? transferUntil : until,
        observation: (
          kind: FastestRouteObservationKind.learned,
          target: enhancementCacheTargetView(entry.target),
          direct: path.direction == 'direct',
          exit: adoption.adapterChain.firstOrNull,
          tlsElapsedUs: null,
          backupWon: null,
          downloadBytesPerSec: lower > 0 ? lower : null,
        )
      );
    }
  }
  return [
    if (raceWin != null)
      (observation: raceWin.observation, until: raceWin.until),
    if (learnedWin != null)
      (observation: learnedWin.observation, until: learnedWin.until),
  ];
}

typedef ClearTargetMemory = Future<bool> Function(TargetIdentityView target);

class FastestRouteInsightsCard extends StatefulWidget {
  const FastestRouteInsightsCard(
      {super.key,
      required this.observations,
      this.onInspectTarget,
      this.onClearTargetMemory});

  final List<FastestRouteObservation> observations;
  final ValueChanged<TargetIdentityView>? onInspectTarget;
  final ClearTargetMemory? onClearTargetMemory;

  @override
  State<FastestRouteInsightsCard> createState() =>
      _FastestRouteInsightsCardState();
}

class _FastestRouteInsightsCardState extends State<FastestRouteInsightsCard> {
  TargetIdentityView? _pending;
  final _cleared = <TargetIdentityView>{};

  @override
  void didUpdateWidget(FastestRouteInsightsCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    _cleared.retainAll(widget.observations.map((item) => item.target));
  }

  Future<void> _reset(
      TargetIdentityView target, ClearTargetMemory clear) async {
    if (_pending != null || _cleared.contains(target)) return;
    final messenger = ScaffoldMessenger.maybeOf(context);
    final zh = context.t.isZh;
    setState(() => _pending = target);
    unawaited(const NetPilotHaptics().selection());
    var cleared = false;
    try {
      cleared = await clear(target);
    } catch (_) {
      // The durable target operation retains any unconfirmed receipt.
    }
    if (mounted) {
      setState(() {
        _pending = null;
        if (cleared) _cleared.add(target);
      });
    }
    if (messenger?.mounted != true) return;
    final message = cleared
        ? (zh ? '测速记忆已重置' : 'Route memory reset')
        : (zh ? '未能确认测速记忆已重置' : 'Could not confirm the memory reset');
    messenger!
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(message)));
  }

  @override
  Widget build(BuildContext context) {
    final visible = widget.observations
        .where((win) =>
            win.kind != FastestRouteObservationKind.tlsHello ||
            (win.tlsElapsedUs ?? 0) > 0)
        .toList(growable: false);
    if (visible.isEmpty) return const SizedBox.shrink();
    final t = context.t;
    String text(String zh, String en) => t.isZh ? zh : en;
    final theme = Theme.of(context);
    final inspect = widget.onInspectTarget;
    final clear = widget.onClearTargetMemory;

    return ExperienceSection(
      tone: ExperienceTone.action,
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Semantics(
              header: true,
              child: Text(text('极速选路洞察', 'Fastest-route insights'),
                  style: theme.textTheme.titleSmall)),
          for (final (index, win) in visible.indexed) ...[
            if (index > 0) const Divider(height: 10),
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 2,
                  children: [
                    Text(targetEndpoint(win.target),
                        style: theme.textTheme.labelLarge),
                    Text(_summary(win, text), style: theme.textTheme.bodySmall),
                    Wrap(spacing: 4, children: [
                      if (inspect != null)
                        TextButton.icon(
                          onPressed: () => inspect(win.target),
                          icon:
                              const Icon(Icons.arrow_forward_rounded, size: 16),
                          label: Text(text('查看目标详情', 'Inspect destination')),
                          style: TextButton.styleFrom(
                            minimumSize: const Size(48, 48),
                            visualDensity: VisualDensity.standard,
                          ),
                        ),
                      if (clear != null &&
                          win.kind == FastestRouteObservationKind.learned &&
                          win.target.value.isNotEmpty &&
                          win.target.port > 0 &&
                          !_cleared.contains(win.target))
                        TextButton.icon(
                          onPressed: _pending != null
                              ? null
                              : () => _reset(win.target, clear),
                          icon: const Icon(Icons.restart_alt_rounded, size: 18),
                          label: Text(text('重置测速', 'Reset memory')),
                          style: TextButton.styleFrom(
                            minimumSize: const Size(48, 48),
                            visualDensity: VisualDensity.standard,
                          ),
                        ),
                    ]),
                  ]),
            ),
          ],
        ],
      ),
    );
  }

  String _summary(
      FastestRouteObservation win, String Function(String, String) text) {
    final exit = win.exit;
    final route = switch ((win.direct, exit, win.backupWon)) {
      (true, _, _) => text('直连', 'Direct'),
      (false, final exit?, _) when exit.isNotEmpty =>
        text('$exit (代理)', '$exit (Proxy)'),
      (false, _, true) => text('备用代理', 'The backup proxy'),
      (false, _, false) => text('首选代理', 'The primary proxy'),
      (false, _, null) => text('代理线路', 'a proxy route'),
      (null, final exit?, _) when exit.isNotEmpty => exit,
      (null, _, true) => text('备用线路', 'The backup route'),
      _ => text('首选线路', 'The primary route'),
    };
    final tlsElapsedUs = win.tlsElapsedUs;
    if (win.kind == FastestRouteObservationKind.tlsHello &&
        tlsElapsedUs != null) {
      final elapsed = (tlsElapsedUs / 1000).toStringAsFixed(2);
      return text('TLS ClientHello 竞速由 $route 胜出，$elapsed ms 收到 ServerHello。',
          '$route won the TLS ClientHello race. ServerHello arrived in $elapsed ms.');
    }
    final bytes = win.downloadBytesPerSec;
    final reason =
        text('根据下载记录选用 $route。', 'Download measurements favored $route.');
    if (bytes == null) return reason;
    final rate = formatThroughputBps(bytes * 8);
    return '$reason ${text('实测速率 $rate。', 'Measured $rate.')}';
  }
}
