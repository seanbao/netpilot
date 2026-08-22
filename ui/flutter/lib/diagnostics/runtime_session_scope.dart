import '../bridge/models.dart';
import 'runtime_traffic_summary.dart';

/// Runtime evidence selected by exact equality with the currently applied
/// tunnel owner.
///
/// Profile IDs and timestamps are useful display metadata, but neither can
/// substitute for the typed session cursor plus immutable artifact identity.
/// Source records that do not carry matching provenance remain in the source
/// [RuntimeConfigView]; this scoped projection excludes them from live
/// connections, findings, and exports.
final class RuntimeSessionScope {
  const RuntimeSessionScope({
    required this.config,
    required this.scope,
    required this.scopeReason,
    required this.hasCurrentTunnelOwner,
    required this.hasExactSessionReference,
    required this.sourceObservationReturnedCount,
    required this.sourceObservationTotalCount,
    required this.sourceMetricSampleReturnedCount,
    required this.sourceMetricSampleTotalCount,
    required this.excludedObservationCount,
    required this.excludedMetricSampleCount,
    required this.sourceTrafficSummary,
  });

  final RuntimeConfigView config;

  /// Stable diagnostic value: `exact_current_tunnel_owner` or
  /// `profile_history_unscoped`.
  final String scope;
  final String scopeReason;
  final bool hasCurrentTunnelOwner;

  /// True only when at least one returned record matched the exact owner.
  final bool hasExactSessionReference;
  final int sourceObservationReturnedCount;
  final int sourceObservationTotalCount;
  final int sourceMetricSampleReturnedCount;
  final int sourceMetricSampleTotalCount;
  final int excludedObservationCount;
  final int excludedMetricSampleCount;
  final RuntimeTrafficSummary sourceTrafficSummary;

  bool get isScoped => hasCurrentTunnelOwner;

  RuntimeObservationCoverageView get observationCoverage =>
      config.observationCoverage;

  bool get sourceObservationsTruncated =>
      observationCoverage.isExactOwnerSnapshot
          ? !observationCoverage.exactOwnerRetainedWindowComplete
          : sourceObservationTotalCount > sourceObservationReturnedCount;

  bool get sourceObservationRetentionSaturationKnown =>
      observationCoverage.retentionSaturationKnown;

  bool get sourceObservationRetentionSaturated =>
      observationCoverage.retentionSaturationKnown &&
      observationCoverage.retentionSaturated;

  bool get sourceMetricSamplesTruncated =>
      metricSampleCoverage.isExactOwnerSnapshot
          ? !metricSampleCoverage.exactOwnerRetainedWindowComplete
          : sourceMetricSampleTotalCount > sourceMetricSampleReturnedCount;

  RuntimeMetricSampleCoverageView get metricSampleCoverage =>
      config.metricSampleCoverage;

  bool get sourceMetricSampleRetentionSaturationKnown =>
      metricSampleCoverage.retentionSaturationKnown;

  bool get sourceMetricSampleRetentionSaturated =>
      metricSampleCoverage.retentionSaturationKnown &&
      metricSampleCoverage.retentionSaturated;

  /// The exact-session total is knowable only when the source query itself was
  /// complete. Otherwise records outside the returned window may also match.
  bool get scopedObservationTotalKnown =>
      observationCoverage.exactOwnerRetainedWindowComplete &&
      observationCoverage.retentionSaturationKnown &&
      !observationCoverage.retentionSaturated;

  bool get scopedObservationRetainedTotalKnown =>
      observationCoverage.exactOwnerRetainedWindowComplete;

  int? get scopedObservationRetainedTotal => scopedObservationRetainedTotalKnown
      ? observationCoverage.matchedRetainedTotal
      : null;

  bool get scopedMetricSampleTotalKnown =>
      metricSampleCoverage.exactOwnerRetainedWindowComplete &&
      metricSampleCoverage.retentionSaturationKnown &&
      !metricSampleCoverage.retentionSaturated;

  bool get scopedMetricSampleRetainedTotalKnown =>
      metricSampleCoverage.exactOwnerRetainedWindowComplete;

  int? get scopedMetricSampleRetainedTotal =>
      scopedMetricSampleRetainedTotalKnown
          ? metricSampleCoverage.matchedRetainedTotal
          : null;

  bool get hasUnscopedRecords =>
      excludedObservationCount > 0 || excludedMetricSampleCount > 0;

  /// Equal Core versions are required for a joint configuration/evidence claim.
  /// This does not claim an atomic snapshot across Host or native authorities.
  bool get hasCoherentCoreEvidenceSnapshot =>
      hasCurrentTunnelOwner &&
      observationCoverage.isExactOwnerSnapshot &&
      metricSampleCoverage.isExactOwnerSnapshot &&
      observationCoverage.owner != null &&
      observationCoverage.owner == metricSampleCoverage.owner &&
      observationCoverage.snapshotStateVersion == config.stateVersion &&
      metricSampleCoverage.snapshotStateVersion == config.stateVersion;

  bool get hasIndependentCoreSnapshots =>
      hasCurrentTunnelOwner &&
      observationCoverage.exactOwnerRetainedWindowComplete &&
      metricSampleCoverage.exactOwnerRetainedWindowComplete &&
      observationCoverage.owner == metricSampleCoverage.owner &&
      !hasCoherentCoreEvidenceSnapshot;

  /// An empty exact projection is absence of evidence, not healthy evidence.
  bool get canConcludeHealthy =>
      hasExactSessionReference &&
      hasCoherentCoreEvidenceSnapshot &&
      observationCoverage.supportsHealthyConclusion &&
      metricSampleCoverage.supportsHealthyConclusion;

  String get healthConclusionReason {
    if (canConcludeHealthy) {
      return 'supported';
    }
    if (!hasCurrentTunnelOwner) {
      return 'insufficient_without_current_owner';
    }
    if (hasIndependentCoreSnapshots) {
      return 'insufficient_independent_core_snapshots';
    }
    if (!observationCoverage.isExactOwnerSnapshot ||
        !observationCoverage.exactOwnerRetainedWindowComplete) {
      return 'insufficient_observation_paging_incomplete';
    }
    if (!observationCoverage.retentionSaturationKnown) {
      return 'insufficient_observation_retention_unknown';
    }
    if (observationCoverage.retentionSaturated) {
      return 'insufficient_observation_retention_saturated';
    }
    if (!metricSampleCoverage.isExactOwnerSnapshot ||
        !metricSampleCoverage.exactOwnerRetainedWindowComplete) {
      return 'insufficient_metric_paging_incomplete';
    }
    if (!metricSampleCoverage.retentionSaturationKnown) {
      return 'insufficient_metric_retention_unknown';
    }
    if (metricSampleCoverage.retentionSaturated) {
      return 'insufficient_metric_retention_saturated';
    }
    return 'insufficient_without_exact_session_evidence';
  }
}

RuntimeSessionScope scopeRuntimeEvidenceToCurrentTunnelSession({
  required RuntimeConfigView config,
  required TunnelStatusView tunnelStatus,
}) {
  final ownerResult = _currentTunnelEvidenceOwner(
    profileId: config.profileId,
    status: tunnelStatus,
  );
  final owner = ownerResult.owner;
  final observations = owner == null
      ? const <RuntimeObservationView>[]
      : config.observations
          .where(
            (observation) => runtimeEvidenceProvenanceMatchesOwner(
              observation.provenance,
              owner,
            ),
          )
          .toList(growable: false);
  final metricSamples = owner == null
      ? const <MetricSampleView>[]
      : config.metricSamples
          .where(
            (sample) =>
                runtimeEvidenceProvenanceMatchesOwner(sample.provenance, owner),
          )
          .toList(growable: false);
  final hasExactEvidence = observations.isNotEmpty || metricSamples.isNotEmpty;
  final observationCoverage = config.observationCoverage;
  final hasMatchingExactCoverage = owner != null &&
      observationCoverage.isExactOwnerSnapshot &&
      observationCoverage.owner == owner;
  final observationReturnedCount = hasMatchingExactCoverage
      ? observationCoverage.returnedCount
      : config.observations.length;
  final observationTotalCount = hasMatchingExactCoverage
      ? observationCoverage.sourceTotal
      : config.observationTotal;
  final excludedObservationCount = hasMatchingExactCoverage
      ? observationCoverage.sourceTotal -
          observationCoverage.matchedRetainedTotal!
      : config.observations.length - observations.length;
  final metricCoverage = config.metricSampleCoverage;
  final hasMatchingExactMetricCoverage = owner != null &&
      metricCoverage.isExactOwnerSnapshot &&
      metricCoverage.owner == owner;
  final metricReturnedCount = hasMatchingExactMetricCoverage
      ? metricCoverage.returnedCount
      : config.metricSamples.length;
  final metricTotalCount = hasMatchingExactMetricCoverage
      ? metricCoverage.sourceTotal
      : config.metricSampleTotal;
  final excludedMetricSampleCount = hasMatchingExactMetricCoverage
      ? metricCoverage.sourceTotal - metricCoverage.matchedRetainedTotal!
      : config.metricSamples.length - metricSamples.length;

  return RuntimeSessionScope(
    config: config.copyWith(
      observations: observations,
      observationTotal: observationTotalCount,
      metricSamples: metricSamples,
      metricSampleTotal: metricTotalCount,
      observationCoverage: hasMatchingExactCoverage
          ? observationCoverage
          : RuntimeObservationCoverageView.boundedProfileWindow(
              returnedCount: observations.length,
              sourceTotal: observationTotalCount,
            ),
      metricSampleCoverage: hasMatchingExactMetricCoverage
          ? metricCoverage
          : RuntimeMetricSampleCoverageView.boundedProfileWindow(
              returnedCount: metricSamples.length,
              sourceTotal: metricTotalCount,
            ),
    ),
    scope: owner == null
        ? 'profile_history_unscoped'
        : 'exact_current_tunnel_owner',
    scopeReason: ownerResult.reason,
    hasCurrentTunnelOwner: owner != null,
    hasExactSessionReference: hasExactEvidence,
    sourceObservationReturnedCount: observationReturnedCount,
    sourceObservationTotalCount: observationTotalCount,
    sourceMetricSampleReturnedCount: metricReturnedCount,
    sourceMetricSampleTotalCount: metricTotalCount,
    excludedObservationCount: excludedObservationCount,
    excludedMetricSampleCount: excludedMetricSampleCount,
    sourceTrafficSummary: summarizeRuntimeTraffic(config.observations),
  );
}

/// Returns true only when [provenance] names the complete current runtime
/// evidence owner. Profile IDs or session refs alone are not sufficient:
/// cursor revision and immutable artifact identity are part of the owner.
bool runtimeEvidenceProvenanceMatchesOwner(
  RuntimeEvidenceProvenanceView? provenance,
  RuntimeEvidenceOwner owner,
) =>
    provenance != null &&
    provenance.profileId == owner.profileId &&
    provenance.tunnelSession == owner.session &&
    provenance.tunnelArtifact == owner.artifact;

({
  RuntimeEvidenceOwner? owner,
  String reason,
}) _currentTunnelEvidenceOwner({
  required String profileId,
  required TunnelStatusView status,
}) {
  final lifecycle = status.lifecycle;
  if (lifecycle.state != TunnelLifecycleStateView.running &&
      lifecycle.state != TunnelLifecycleStateView.stopping) {
    return (
      owner: null,
      reason: 'unavailable_non_active_lifecycle',
    );
  }
  final currentProfileId = lifecycle.profileId;
  if (currentProfileId == null || currentProfileId.isEmpty) {
    return (
      owner: null,
      reason: 'unavailable_current_profile',
    );
  }
  if (profileId != currentProfileId) {
    return (
      owner: null,
      reason: 'unavailable_runtime_config_profile_mismatch',
    );
  }
  final session = lifecycle.sessionCursor;
  if (session == null) {
    return (
      owner: null,
      reason: 'unavailable_current_session_cursor',
    );
  }
  final artifactApply = lifecycle.artifactApply;
  final artifact = artifactApply.appliedArtifact;
  if (artifactApply.state != TunnelArtifactApplyStateView.applied ||
      artifact == null) {
    return (
      owner: null,
      reason: 'unavailable_current_applied_artifact',
    );
  }
  try {
    return (
      owner: RuntimeEvidenceOwner(
        profileId: currentProfileId,
        session: session,
        artifact: artifact,
      ),
      reason: 'exact_profile_session_cursor_artifact',
    );
  } on FormatException {
    // Legacy/malformed Host snapshots are unavailable evidence. They must not
    // turn a diagnostics render or export into an uncaught UI exception.
    return (
      owner: null,
      reason: 'unavailable_non_canonical_current_owner',
    );
  }
}

/// Returns the exact active runtime-evidence owner for [profileId], or `null`
/// while the tunnel does not expose a complete running/stopping owner.
RuntimeEvidenceOwner? currentRuntimeEvidenceOwner({
  required String profileId,
  required TunnelStatusView tunnelStatus,
}) =>
    _currentTunnelEvidenceOwner(
      profileId: profileId,
      status: tunnelStatus,
    ).owner;
