import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/target_evidence_models.dart';

enum FastestRouteObservationKind { tlsHello, learned, fallback, authorized }

class FastestRouteObservation {
  const FastestRouteObservation({
    required this.target,
    required this.kind,
    required this.at,
    required this.attempt,
    this.original,
    this.direct,
    this.exit,
    this.tlsElapsedUs,
    this.backupWon,
    this.downloadBytesPerSec,
    this.peakDownloadBytesPerSec,
  });

  final TargetIdentityView target;
  final FastestRouteObservationKind kind;
  final int at;
  final String attempt;
  final String? original, exit;
  final bool? direct, backupWon;
  final int? tlsElapsedUs, downloadBytesPerSec, peakDownloadBytesPerSec;

  (TargetIdentityView, FastestRouteObservationKind, String) get identity =>
      (target, kind, attempt);
}

const fastestRouteObservationLimit = 8;

typedef VerifiedRouteInsight = ({
  FastestRouteObservation observation,
  int until,
  String grant,
});

int recentRoutingWinsFirst(
    FastestRouteObservation a, FastestRouteObservation b) {
  final time = b.at.compareTo(a.at);
  if (time != 0) return time;
  final kind = a.kind.index.compareTo(b.kind.index);
  if (kind != 0) return kind;
  final target = a.target.value.compareTo(b.target.value);
  return target != 0 ? target : a.attempt.compareTo(b.attempt);
}

bool currentFastestRoutePermission(pb.EnhancementGrantSlot slot,
        pb.ReadEnhancementGrantsResponse desired, int now) =>
    slot.desiredState == 'active' &&
    slot.record.origin == 'explicit_review_confirm' &&
    slot.record.source.profileId == desired.profileId &&
    slot.record.source.configurationRevision == desired.configurationRevision &&
    (slot.record.expiresAtUnixMs.toInt() == 0 ||
        slot.record.expiresAtUnixMs.toInt() > now);

/// A native attempt can appear at multiple transport stages or evidence levels.
/// A comparison without a matching native selection is only a prediction.
List<VerifiedRouteInsight> latestFastestRouteInsights(
  EnhancementTargetCachePage page,
  pb.ReadEnhancementGrantsResponse desired, {
  required String owner,
  required String artifact,
  required int now,
  String? network,
}) {
  return fastestRouteInsightsForPages([page], desired,
          owner: owner, artifact: artifact, network: network, now: now)
      .recent;
}

({List<VerifiedRouteInsight> recent, Map<String, int> peaksByGrant})
    fastestRouteInsightsForPages(
  List<EnhancementTargetCachePage> pages,
  pb.ReadEnhancementGrantsResponse desired, {
  required String owner,
  required String artifact,
  required int now,
  String? network,
}) {
  const empty =
      (recent: <VerifiedRouteInsight>[], peaksByGrant: <String, int>{});
  if (pages.isEmpty) return empty;
  final page = pages.first;
  if (owner.isEmpty ||
      artifact.isEmpty ||
      !page.freshAt(now) ||
      page.facts.profileId != desired.profileId ||
      page.facts.sourceStateVersion.lineage !=
          desired.sourceStateVersion.lineage) {
    return empty;
  }
  for (var i = 1; i < pages.length; i++) {
    if (!pages[i].continues(pages[i - 1])) return empty;
  }
  final granted = {
    for (final slot in desired.slots)
      if (currentFastestRoutePermission(slot, desired, now))
        slot.record.identitySha256: slot,
  };
  final distinct = <(TargetIdentityView, FastestRouteObservationKind, String),
      VerifiedRouteInsight>{};
  final peaks = <String, int>{};
  void retain(FastestRouteObservation win, int until, String grant) {
    final rate =
        (win.peakDownloadBytesPerSec ?? win.downloadBytesPerSec ?? 0) * 8;
    if (rate > (peaks[grant] ?? 0)) peaks[grant] = rate;
    final previous = distinct[win.identity];
    if (previous == null || win.at > previous.observation.at) {
      distinct[win.identity] = (observation: win, until: until, grant: grant);
    }
  }

  for (final entry in pages.expand((p) => p.facts.entries)) {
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
        race.primaryCandidateIdentity.isNotEmpty &&
        race.secondaryCandidateIdentity.isNotEmpty &&
        race.primaryCandidateIdentity != race.secondaryCandidateIdentity &&
        race.winnerAttemptId.isNotEmpty &&
        winner.isNotEmpty &&
        (winner == race.primaryCandidateIdentity ||
            winner == race.secondaryCandidateIdentity) &&
        tlsUs > 0 &&
        raceAt <= page.readUnixMs &&
        raceAt > 0) {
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
      retain(
          FastestRouteObservation(
            at: raceAt,
            attempt: race.winnerAttemptId,
            original: source.originalAdapter,
            kind: FastestRouteObservationKind.tlsHello,
            target: enhancementCacheTargetView(entry.target),
            direct: direct,
            exit: adopted?.adapterChain.firstOrNull ??
                (path?.consistentIdentity == true
                    ? path?.adapterChain.firstOrNull
                    : null),
            tlsElapsedUs: tlsUs,
            backupWon: winner == race.secondaryCandidateIdentity,
          ),
          until,
          source.recordSha256);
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
      if (adoption.attemptId.isEmpty ||
          adoption.candidateIdentity.isEmpty ||
          at <= 0 ||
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
      final upper = path.upperBytesPerSecond.toInt();
      retain(
          FastestRouteObservation(
            at: at,
            attempt: adoption.attemptId,
            original: source.originalAdapter,
            kind: FastestRouteObservationKind.learned,
            target: enhancementCacheTargetView(entry.target),
            direct: path.direction == 'direct',
            exit: adoption.adapterChain.firstOrNull ??
                (path.consistentIdentity
                    ? path.adapterChain.firstOrNull
                    : null),
            tlsElapsedUs: null,
            backupWon: null,
            downloadBytesPerSec: lower > 0 ? lower : null,
            peakDownloadBytesPerSec: upper > 0 ? upper : null,
          ),
          transferUntil < until ? transferUntil : until,
          source.recordSha256);
    }
  }
  final recent = distinct.values.toList()
    ..sort((a, b) => recentRoutingWinsFirst(a.observation, b.observation));
  return (
    recent: recent.take(fastestRouteObservationLimit).toList(growable: false),
    peaksByGrant: peaks
  );
}
