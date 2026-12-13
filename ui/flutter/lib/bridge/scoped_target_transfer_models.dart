import 'dart:convert';
import 'package:fixnum/fixnum.dart';
import 'control_v1_errors.dart';
import 'gen/netpilot/v1/control.pb.dart' as pb;

bool _hash(String value) => RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(value);
bool _text(String value, [int limit = 256]) =>
    value.isNotEmpty &&
    value == value.trim() &&
    utf8.encode(value).length <= limit &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(value);
bool _time(Int64 value, {bool positive = false}) =>
    value >= (positive ? Int64.ONE : Int64.ZERO) &&
    value <= Int64(8640000000000000);
void _require(bool value) {
  if (!value) {
    throw const NetPilotControlV1Exception(
        'scoped transfer source or result is incomplete or miscorrelated');
  }
}

/// Only a known exit with two-way traffic counts as a used transfer path.
/// A setup result or an upload alone stays visible in the detailed history.
bool hasObservedRoute(pb.RuntimeEnhancementTargetTransferAdoption attempt) =>
    (attempt.stage == 'transport_progress' ||
        attempt.stage == 'transport_closed') &&
    attempt.uploadBytes > Int64.ZERO &&
    attempt.downloadBytes > Int64.ZERO &&
    attempt.adapterChain.isNotEmpty &&
    (attempt.adapterChain.length == 1 ||
        !attempt.adapterChain.contains('DIRECT'));

/// Resolve the handshake within one target, grant and publication. An absent
/// receipt still permits a handshake result. A conflicting receipt invalidates
/// the association, even when the same candidate has older path observations.
({
  List<String> chain,
  bool? direct,
  pb.RuntimeEnhancementTargetTransferAdoption? transfer,
})? scopedTlsWinnerRoute(pb.RuntimeEnhancementTargetCacheEntry entry) {
  if (!entry.hasLastTlsHelloRace()) return null;
  final race = entry.lastTlsHelloRace;
  final winner = race.winnerCandidateIdentity;
  final matches = entry.transfer.adoptions
      .where((a) => a.attemptId == race.winnerAttemptId);
  final adopted = matches.singleOrNull;
  if (matches.isNotEmpty &&
      (adopted == null ||
          adopted.candidateIdentity != winner ||
          adopted.selection.actualAttemptLane != 'tls_hello_race' ||
          adopted.stage == 'adapter_error')) {
    return null;
  }
  final path = entry.transfer.paths
      .where((p) => p.candidateIdentity == winner)
      .singleOrNull;
  final types = {
    for (final record in entry.paths)
      if (record.candidateIdentity == winner) record.path.type
  };
  final direct = switch (types.singleOrNull) {
    'direct' => true,
    'node' => false,
    _ => switch (path?.direction) {
        'direct' => true,
        'proxy' => false,
        _ => null
      },
  };
  final chain = adopted != null && adopted.adapterChain.isNotEmpty
      ? adopted.adapterChain
      : path?.consistentIdentity == true
          ? path!.adapterChain
          : const <String>[];
  final usable =
      chain.isNotEmpty && (chain.length == 1 || !chain.contains('DIRECT'));
  return (
    chain: usable ? chain : const <String>[],
    direct: usable ? chain.singleOrNull == 'DIRECT' : direct,
    transfer: adopted,
  );
}

void validateScopedCacheSource(pb.RuntimeEnhancementTargetCacheSource value) {
  _require([
        value.configurationRevision,
        value.catalogIdentitySha256,
        value.recordSha256,
        value.scopeSha256,
        value.ruleFingerprint
      ].every(_hash) &&
      _text(value.ruleSpace) &&
      _text(value.originalAdapter) &&
      _text(value.networkContextId) &&
      _text(value.dnsContextId) &&
      value.hasPublication());
  final p = value.publication;
  _require(_text(p.ownerEpoch, 128) &&
      _hash(p.artifactSha256) &&
      p.nativeEpoch != Int64.ZERO &&
      _text(p.ruleRevision, 256) &&
      _text(p.proxyRevision, 256));
}

// A short, clean TCP close requires at least 8 MiB in Core. The summary
// truncates milliseconds, so use the next millisecond for the rate floor.
bool _validDuration(pb.RuntimeEnhancementTargetTransferPathSummary value) {
  final ms = value.minSampleDurationMs;
  return ms >= Int64(3000) ||
      ms >= Int64(2000) &&
          value.upperBytesPerSecond >=
              Int64((8 << 20) * 1000 ~/ (ms.toInt() + 1));
}

void _path(pb.RuntimeEnhancementTargetTransferPathSummary value) {
  _require(value.identityKind == 'scoped_branch' &&
      _text(value.candidateIdentity, 512) &&
      {'direct', 'proxy'}.contains(value.direction) &&
      value.sampleCount > 0 &&
      value.sampleCount <= 24 &&
      value.trialSampleCount <= value.sampleCount &&
      value.adapterChain.length <= 8 &&
      value.adapterChain.every((v) => _text(v)) &&
      utf8.encode(value.requestedAddress).length <= 64 &&
      _time(value.firstObservedUnixMs) &&
      _time(value.lastObservedUnixMs) &&
      value.firstObservedUnixMs <= value.lastObservedUnixMs &&
      _validDuration(value) &&
      value.maxSampleDurationMs >= value.minSampleDurationMs &&
      value.lowerBytesPerSecond > Int64.ZERO &&
      value.upperBytesPerSecond >= value.lowerBytesPerSecond &&
      value.upperBytesPerSecond <= Int64(1 << 50) &&
      (!value.consistentIdentity || value.adapterChain.isNotEmpty) &&
      (value.consistentIdentity ||
          value.adapterChain.isEmpty &&
              value.requestedAddress.isEmpty &&
              !value.destinationIsFakeIp));
}

bool _sameTransferIdentity(pb.RuntimeEnhancementTargetTransferPathSummary a,
        pb.RuntimeEnhancementTargetTransferPathSummary b) =>
    a.candidateIdentity == b.candidateIdentity &&
    a.consistentIdentity &&
    b.consistentIdentity &&
    a.direction == b.direction &&
    a.adapterChain.length == b.adapterChain.length &&
    List.generate(a.adapterChain.length,
        (i) => a.adapterChain[i] == b.adapterChain[i]).every((v) => v) &&
    a.requestedAddress == b.requestedAddress &&
    a.destinationIsFakeIp == b.destinationIsFakeIp;

String _requestedRelation(
    List<pb.RuntimeEnhancementTargetTransferPathSummary> paths) {
  if (paths.any((p) => p.requestedAddress.isEmpty || p.destinationIsFakeIp)) {
    return 'unobserved';
  }
  return paths[0].requestedAddress == paths[1].requestedAddress
      ? 'same'
      : 'changed';
}

void _validateTransferReviews(
    pb.RuntimeEnhancementTargetTransferEvidence value) {
  if (value.state == 'comparison_ready') {
    _require(value.comparisonIdentitySha256.isNotEmpty &&
        value.reviewPaths.every((p) => p.sampleCount < 3) &&
        !value.hasReviewContinuation());
  }
  if (value.state == 'preference_retired') {
    _require(value.hasTrial() &&
        value.hasWithdrawal() &&
        value.reviewPaths.isNotEmpty);
    for (final review in value.reviewPaths) {
      final original = value.paths
          .where((p) => p.candidateIdentity == review.candidateIdentity);
      _require(review.sampleCount == 3 &&
          review.trialSampleCount == 0 &&
          original.length == 1 &&
          _sameTransferIdentity(review, original.single) &&
          review.firstObservedUnixMs > original.single.lastObservedUnixMs &&
          review.lastObservedUnixMs <= value.withdrawal.observedAtUnixMs);
      if (value.withdrawal.reasonCode == 'rate_advantage_lost') {
        final before = original.single;
        final trial = value.trial;
        final otherId = review.candidateIdentity == trial.baselineIdentity
            ? trial.candidateIdentity
            : review.candidateIdentity == trial.candidateIdentity
                ? trial.baselineIdentity
                : null;
        _require(before.sampleCount >= 3 &&
            value.paths.any((p) =>
                p.candidateIdentity == otherId &&
                p.sampleCount >= 3 &&
                p.consistentIdentity &&
                (before.lowerBytesPerSecond > p.upperBytesPerSecond &&
                        review.upperBytesPerSecond <= p.upperBytesPerSecond ||
                    before.upperBytesPerSecond < p.lowerBytesPerSecond &&
                        review.lowerBytesPerSecond >= p.lowerBytesPerSecond)));
      }
    }
  }
  if (!value.hasReviewContinuation()) return;
  final c = value.reviewContinuation;
  _require(value.state == 'preference_retired' &&
      value.hasTrial() &&
      c.validUntilUnixMs == value.validUntilUnixMs &&
      c.firstRetiredAtUnixMs > value.createdAtUnixMs &&
      c.firstRetiredAtUnixMs < c.validUntilUnixMs &&
      c.latest.length == 2 &&
      c.latest.map((g) => g.path.candidateIdentity).toSet().length == 2 &&
      c.latest.any((g) => g.sealedGeneration == c.generation));
  for (final g in c.latest) {
    _require(g.path.sampleCount == 3 &&
        g.sealedGeneration <= c.generation &&
        switch (g.source) {
          'initial_baseline' || 'initial_trial' => g.sealedGeneration == 0,
          'first_review' => g.sealedGeneration == 1,
          'ordinary_review' => g.sealedGeneration >= 2,
          _ => false,
        });
    final originals = value.paths
        .where((p) => p.candidateIdentity == g.path.candidateIdentity);
    _require(originals.length == 1 &&
        _sameTransferIdentity(g.path, originals.single));
    if (g.source == 'ordinary_review') {
      _require(g.path.trialSampleCount == 0 &&
          g.path.firstObservedUnixMs > c.firstRetiredAtUnixMs);
    } else if (g.source == 'first_review') {
      final first = value.reviewPaths
          .where((p) => p.candidateIdentity == g.path.candidateIdentity);
      _require(first.length == 1 && g.path == first.single);
    } else {
      _require(g.path == originals.single &&
          g.path.candidateIdentity ==
              (g.source == 'initial_baseline'
                  ? value.trial.baselineIdentity
                  : value.trial.candidateIdentity));
    }
  }
  for (final p in c.pending) {
    final previous =
        c.latest.where((g) => g.path.candidateIdentity == p.candidateIdentity);
    _require(p.sampleCount > 0 &&
        p.sampleCount < 3 &&
        p.trialSampleCount == 0 &&
        previous.length == 1 &&
        _sameTransferIdentity(p, previous.single.path) &&
        p.firstObservedUnixMs > previous.single.path.lastObservedUnixMs);
  }
  if (c.phase == 'comparison_ready') {
    _require(_hash(c.currentComparisonIdentitySha256) &&
        c.comparisonValidUntilUnixMs > c.firstRetiredAtUnixMs &&
        c.comparisonValidUntilUnixMs <= c.validUntilUnixMs &&
        c.requestedDestinationRelation ==
            _requestedRelation(c.latest.map((g) => g.path).toList()));
  }
  if (c.lastWithdrawalIdentitySha256.isNotEmpty ||
      c.lastWithdrawalGeneration != 0 ||
      c.lastWithdrawalAtUnixMs != Int64.ZERO) {
    _require(_hash(c.lastWithdrawalIdentitySha256) &&
        c.lastWithdrawalIdentitySha256 != c.currentComparisonIdentitySha256 &&
        c.lastWithdrawalGeneration > 0 &&
        c.lastWithdrawalGeneration < c.generation &&
        c.lastWithdrawalAtUnixMs >= c.firstRetiredAtUnixMs &&
        c.lastWithdrawalAtUnixMs < c.validUntilUnixMs);
  }
}

/// Detached diagnostic values. Keeping private pointers or booleans in history
/// cannot confer permission; optional current facets retain their absence.
class ScopedTargetTransferRecordView {
  ScopedTargetTransferRecordView(pb.RuntimeEnhancementTargetCacheEntry entry)
      : facts = entry.deepCopy()..freeze() {
    validateScopedCacheSource(facts.source);
    if (facts.hasTransfer()) {
      validateScopedTransfer(facts.transfer, protocol: facts.target.protocol);
    }
  }
  final pb.RuntimeEnhancementTargetCacheEntry facts;
  pb.RuntimeEnhancementTargetCacheSource get source => facts.source;
  pb.RuntimeEnhancementTargetTransferEvidence? get transfer =>
      facts.hasTransfer() ? facts.transfer : null;
  pb.RuntimeEnhancementTargetTransferCurrent? get current =>
      transfer?.hasCurrent() == true ? transfer!.current : null;
  bool? get sourceCurrent =>
      current?.hasSourceCurrent() == true ? current!.sourceCurrent : null;
  bool? get permissionCurrent => current?.hasPermissionCurrent() == true
      ? current!.permissionCurrent
      : null;
  bool? get receiptCurrent => current?.hasReceiptCustodyCurrent() == true
      ? current!.receiptCustodyCurrent
      : null;
  pb.RuntimeEnhancementTrialBudgetObservation? get budget =>
      current?.hasTrial() == true ? current!.trial : null;
  int? get remaining => budget?.hasRemainingConnections() == true
      ? budget!.remainingConnections
      : null;
  int? get used =>
      budget?.hasUsedConnections() == true ? budget!.usedConnections : null;
  int? get active =>
      budget?.hasActiveConnections() == true ? budget!.activeConnections : null;
  bool? get budgetRetired =>
      budget?.hasRetired() == true ? budget!.retired : null;
}

void validateScopedTransfer(pb.RuntimeEnhancementTargetTransferEvidence value,
    {String protocol = 'tcp'}) {
  _require({'tcp', 'udp'}.contains(protocol));
  const udpReasons = {'udp_upload_dominant', 'quic_initial_timeout'};
  if (protocol == 'udp') {
    _require({'collecting', 'comparison_ready', 'preference_retired'}
            .contains(value.state) &&
        !value.hasTrial() &&
        !value.hasReviewContinuation() &&
        value.reviewPaths.isEmpty &&
        value.adoptions.isEmpty &&
        !value.current.hasTrial() &&
        value.paths.every((p) =>
            p.sampleCount >= 1 &&
            p.sampleCount <= 3 &&
            p.trialSampleCount == 0 &&
            p.minSampleDurationMs >= Int64(3000) &&
            p.minSampleDurationMs.toInt() % 1000 == 0 &&
            p.maxSampleDurationMs.toInt() % 1000 == 0 &&
            p.maxSampleDurationMs <= Int64(8000)) &&
        (value.state == 'preference_retired') == value.hasWithdrawal() &&
        (value.state == 'comparison_ready') ==
            value.comparisonIdentitySha256.isNotEmpty &&
        (value.state != 'collecting' || value.paths.isNotEmpty) &&
        (!value.hasWithdrawal() ||
            udpReasons.contains(value.withdrawal.reasonCode) &&
                _text(value.withdrawal.attemptId) &&
                value.withdrawal.observedAtUnixMs >= value.createdAtUnixMs &&
                value.withdrawal.observedAtUnixMs < value.validUntilUnixMs));
  } else {
    _require(!udpReasons.contains(value.withdrawal.reasonCode));
  }
  _require({
        'no_qualified_samples',
        'collecting',
        'trial_issued',
        'trial_expired',
        'trial_stopped',
        'incomparable',
        'comparison_ready',
        'preference_retired',
        'expired'
      }.contains(value.state) &&
      _time(value.createdAtUnixMs, positive: true) &&
      _time(value.validUntilUnixMs, positive: true) &&
      value.validUntilUnixMs > value.createdAtUnixMs &&
      value.historicalOnly &&
      value.paths.length <= 8 &&
      value.reviewPaths.length <= 2 &&
      value.adoptions.length <= 16 &&
      (value.comparisonIdentitySha256.isEmpty ||
          _hash(value.comparisonIdentitySha256)) &&
      {'', 'same', 'changed', 'unobserved'}
          .contains(value.requestedDestinationRelation));
  for (final p in [...value.paths, ...value.reviewPaths]) {
    _path(p);
  }
  if (value.state == 'collecting') _require(!value.hasTrial());
  if ((value.state == 'trial_issued' || value.state == 'trial_expired') &&
      value.paths.length == 1) {
    _require(value.hasTrial() &&
        value.paths.single.candidateIdentity == value.trial.baselineIdentity &&
        value.paths.single.trialSampleCount == 0);
  }
  _require(value.paths.map((p) => p.candidateIdentity).toSet().length ==
          value.paths.length &&
      value.reviewPaths.map((p) => p.candidateIdentity).toSet().length ==
          value.reviewPaths.length);
  if (value.hasTrial()) {
    final t = value.trial;
    _require(_hash(t.identitySha256) &&
        _hash(t.decisionTrialIdentitySha256) &&
        _text(t.baselineIdentity, 512) &&
        _text(t.candidateIdentity, 512) &&
        t.baselineIdentity != t.candidateIdentity &&
        _time(t.issuedAtUnixMs, positive: true) &&
        _time(t.validUntilUnixMs, positive: true) &&
        t.validUntilUnixMs > t.issuedAtUnixMs &&
        t.maxNewConnections > 0 &&
        t.maxNewConnections <= 8 &&
        t.maxConcurrentConnections > 0 &&
        t.maxConcurrentConnections <= 2 &&
        t.maxConcurrentConnections <= t.maxNewConnections &&
        t.dialTimeoutMs >= 100 &&
        t.dialTimeoutMs <= 5000);
  }
  if (value.hasWithdrawal()) {
    final w = value.withdrawal;
    _require(_text(w.reasonCode, 64) &&
        _time(w.observedAtUnixMs, positive: true) &&
        (w.attemptId.isEmpty || _text(w.attemptId)) &&
        (w.comparisonIdentitySha256.isEmpty ||
            _hash(w.comparisonIdentitySha256)));
  }
  if (value.state == 'trial_stopped') {
    _require(value.hasTrial() &&
        value.paths.any((p) =>
            p.candidateIdentity == value.trial.baselineIdentity &&
            p.sampleCount >= 3) &&
        value.reviewPaths.isEmpty &&
        !value.hasReviewContinuation() &&
        value.hasWithdrawal());
  }
  // Earlier completed rounds may survive a stopped exploration. A single
  // baseline still cannot establish a comparison through a caller's hash.
  if (value.comparisonIdentitySha256.isNotEmpty) {
    _require(value.requestedDestinationRelation.isNotEmpty &&
        value.paths.where((p) => p.sampleCount >= 3).length >= 2);
  }
  if (value.hasReviewContinuation()) {
    final c = value.reviewContinuation;
    _require(c.generation > 0 &&
        _text(c.phase, 64) &&
        c.latest.length <= 2 &&
        c.pending.length <= 8 &&
        _time(c.firstRetiredAtUnixMs) &&
        _time(c.validUntilUnixMs, positive: true) &&
        _time(c.comparisonValidUntilUnixMs) &&
        _time(c.lastWithdrawalAtUnixMs) &&
        (c.currentComparisonIdentitySha256.isEmpty ||
            _hash(c.currentComparisonIdentitySha256)) &&
        (c.lastWithdrawalIdentitySha256.isEmpty ||
            _hash(c.lastWithdrawalIdentitySha256)) &&
        {'', 'same', 'changed', 'unobserved'}
            .contains(c.requestedDestinationRelation));
    for (final p in c.pending) {
      _path(p);
    }
    for (final cohort in c.latest) {
      _require(_text(cohort.source, 64) &&
          cohort.hasPath() &&
          cohort.sealedGeneration <= c.generation);
      _path(cohort.path);
    }
  }
  if (protocol == 'tcp') _validateTransferReviews(value);
  _require(value.adoptions.map((a) => a.attemptId).toSet().length ==
      value.adoptions.length);
  for (final a in value.adoptions) {
    _require(_text(a.attemptId) &&
        {
          'adapter_error',
          'adapter_return',
          'transport_opened',
          'transport_progress',
          'transport_closed'
        }.contains(a.stage) &&
        _text(a.candidateIdentity, 512) &&
        _time(a.observedAtUnixMs, positive: true) &&
        a.hasSelection() &&
        a.adapterChain.length <= 8 &&
        a.adapterChain.every((name) => _text(name)));
    final s = a.selection;
    _require(_text(s.rankBasis, 64) &&
        {
          'rank_selected',
          'ordered_prebusiness_fallback',
          'trial_candidate',
          'trial_restore_baseline',
          'tls_hello_race'
        }.contains(s.actualAttemptLane) &&
        _text(s.selectedCandidateIdentity, 512) &&
        (s.actualAttemptLane != 'tls_hello_race' ||
            s.comparisonIdentitySha256.isEmpty &&
                s.trialIdentitySha256.isEmpty &&
                s.selectedCandidateIdentity == a.candidateIdentity) &&
        (s.actualAttemptLane != 'rank_selected' ||
            s.selectedCandidateIdentity == a.candidateIdentity) &&
        (s.comparisonIdentitySha256.isEmpty ||
            _hash(s.comparisonIdentitySha256) &&
                s.actualAttemptLane == 'rank_selected' &&
                s.selectedCandidateIdentity == a.candidateIdentity) &&
        (s.trialIdentitySha256.isEmpty || _hash(s.trialIdentitySha256)));
  }
  if (value.hasCurrent()) {
    final current = value.current;
    _require(_time(current.observedAtUnixMs) &&
        (!(current.hasSourceCurrent() ||
                current.hasPermissionCurrent() ||
                current.hasReceiptCustodyCurrent() ||
                current.hasTrial()) ||
            _time(current.observedAtUnixMs, positive: true)));
    if (current.hasTrial()) {
      final b = current.trial;
      _require(value.hasTrial() &&
          _hash(b.identitySha256) &&
          b.identitySha256 == value.trial.identitySha256 &&
          _time(b.observedAtUnixMs, positive: true) &&
          (!b.hasUsedConnections() ||
              b.usedConnections <= value.trial.maxNewConnections) &&
          (!b.hasRemainingConnections() ||
              b.remainingConnections <= value.trial.maxNewConnections) &&
          (!b.hasActiveConnections() ||
              b.activeConnections <= value.trial.maxConcurrentConnections) &&
          (!(b.hasUsedConnections() && b.hasRemainingConnections()) ||
              b.usedConnections + b.remainingConnections <=
                  value.trial.maxNewConnections) &&
          (!(b.hasActiveConnections() && b.hasUsedConnections()) ||
              b.activeConnections <= b.usedConnections));
    }
  }
}
