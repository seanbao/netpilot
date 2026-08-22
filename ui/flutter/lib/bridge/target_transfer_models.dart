/// A named path, not necessarily the actual leaf node in its sample chain.
class TargetTransferPathView {
  const TargetTransferPathView(this.type, this.name, this.graphGeneration);
  final String type, name, graphGeneration;
  @override
  bool operator ==(Object other) =>
      other is TargetTransferPathView &&
      type == other.type &&
      name == other.name &&
      graphGeneration == other.graphGeneration;
  @override
  int get hashCode => Object.hash(type, name, graphGeneration);
}

class TargetTransferPathSummaryView {
  TargetTransferPathSummaryView(
      {required this.path,
      required this.sampleCount,
      required this.trialSampleCount,
      required this.lowerBytesPerSecond,
      required this.upperBytesPerSecond,
      required this.firstObservedUnixMs,
      required this.lastObservedUnixMs,
      required this.minSampleDurationMs,
      required this.maxSampleDurationMs,
      required this.consistentIdentity,
      required Iterable<String> adapterChain,
      required this.requestedAddress,
      required this.destinationIsFakeIp})
      : adapterChain = List.unmodifiable(adapterChain);
  final TargetTransferPathView path;
  final int sampleCount,
      trialSampleCount,
      lowerBytesPerSecond,
      upperBytesPerSecond,
      firstObservedUnixMs,
      lastObservedUnixMs,
      minSampleDurationMs,
      maxSampleDurationMs;
  final bool consistentIdentity, destinationIsFakeIp;
  final List<String> adapterChain;
  final String requestedAddress;
}

class TargetTransferTrialView {
  const TargetTransferTrialView(
      {required this.baseline,
      required this.candidate,
      required this.identitySha256,
      required this.issuedAtUnixMs,
      required this.validUntilUnixMs,
      required this.maxNewConnections});
  final TargetTransferPathView baseline, candidate;
  final String identitySha256;
  final int issuedAtUnixMs, validUntilUnixMs, maxNewConnections;
}

/// Frozen transport facts; readiness does not prove installation or completion.
class TargetTransferEvidenceView {
  TargetTransferEvidenceView(
      {required this.ruleFingerprint,
      required this.ruleSpace,
      required this.ruleIndex,
      required this.originalPath,
      required this.createdAtUnixMs,
      required this.validUntilUnixMs,
      required this.state,
      required this.requestedDestinationRelation,
      required Iterable<TargetTransferPathSummaryView> paths,
      Iterable<TargetTransferPathSummaryView> reviewPaths = const [],
      this.reviewContinuation,
      this.trial})
      : paths = List.unmodifiable(paths),
        reviewPaths = List.unmodifiable(reviewPaths);
  final String ruleFingerprint, ruleSpace, state, requestedDestinationRelation;
  final int ruleIndex, createdAtUnixMs, validUntilUnixMs;
  final TargetTransferPathView originalPath;
  final TargetTransferTrialView? trial;
  final List<TargetTransferPathSummaryView> paths, reviewPaths;
  final TargetTransferContinuationView? reviewContinuation;
}

class TargetTransferContinuationCohortView {
  const TargetTransferContinuationCohortView(
      this.source, this.sealedGeneration, this.path);
  final String source;
  final int sealedGeneration;
  final TargetTransferPathSummaryView path;
}

class TargetTransferContinuationView {
  TargetTransferContinuationView({
    required this.generation,
    required this.phase,
    required this.currentComparisonIdentitySha256,
    required this.requestedDestinationRelation,
    required this.firstRetiredAtUnixMs,
    required this.validUntilUnixMs,
    required this.comparisonValidUntilUnixMs,
    required Iterable<TargetTransferContinuationCohortView> latest,
    required Iterable<TargetTransferPathSummaryView> pending,
    required this.lastWithdrawalIdentitySha256,
    required this.lastWithdrawalGeneration,
    required this.lastWithdrawalAtUnixMs,
  })  : latest = List.unmodifiable(latest),
        pending = List.unmodifiable(pending);
  final int generation,
      firstRetiredAtUnixMs,
      validUntilUnixMs,
      comparisonValidUntilUnixMs,
      lastWithdrawalGeneration,
      lastWithdrawalAtUnixMs;
  final String phase,
      currentComparisonIdentitySha256,
      requestedDestinationRelation,
      lastWithdrawalIdentitySha256;
  final List<TargetTransferContinuationCohortView> latest;
  final List<TargetTransferPathSummaryView> pending;
}
