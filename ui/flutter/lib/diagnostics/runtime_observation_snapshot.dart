import '../bridge/models.dart';

/// Identifies an exact runtime partition that was captured from a different
/// Core snapshot than its OP110 baseline.
///
/// A newer generation is not interchangeable with the baseline: OP110 owns
/// the non-paged fields in [RuntimeConfigView], so accepting `covers` here
/// would manufacture a view that never existed in Core.
final class RuntimeSnapshotStateVersionMismatch implements Exception {
  const RuntimeSnapshotStateVersionMismatch({
    required this.partition,
    required this.baseline,
    required this.snapshot,
  });

  final String partition;
  final CoreStateVersionView baseline;
  final CoreStateVersionView? snapshot;

  @override
  String toString() {
    return 'Runtime snapshot state version mismatch: '
        '$partition=${snapshot ?? '<missing>'}, OP110=$baseline';
  }
}

/// Replaces the bounded OP110 observation window with one fully drained OP127
/// snapshot while preserving the rest of the OP110 runtime projection.
///
/// OP127 must belong to the exact same Core snapshot as OP110 and to the frozen
/// tunnel owner. A merely newer snapshot cannot be merged with fields captured
/// by the older baseline.
RuntimeConfigView mergeExactRuntimeObservationSnapshot({
  required RuntimeConfigView config,
  required RuntimeEvidenceOwner owner,
  required RuntimeObservationSnapshotView snapshot,
}) {
  final snapshotStateVersion = snapshot.coverage.snapshotStateVersion;
  if (config.profileId != owner.profileId || snapshot.owner != owner) {
    throw const FormatException(
      'exact runtime observation snapshot does not match its runtime owner',
    );
  }
  _requireExactRuntimeStateVersion(
    partition: 'OP127',
    baseline: config.stateVersion,
    snapshot: snapshotStateVersion,
  );
  return config.copyWith(
    observations: snapshot.observations,
    observationTotal: snapshot.coverage.sourceTotal,
    observationCoverage: snapshot.coverage,
  );
}

/// Replaces both owner-scoped evidence windows as one logical unit. Callers
/// must not publish the intermediate OP110 projection or only one successful
/// exact-owner drain.
RuntimeConfigView mergeExactRuntimeEvidenceSnapshots({
  required RuntimeConfigView config,
  required RuntimeEvidenceOwner owner,
  required RuntimeObservationSnapshotView observationSnapshot,
  required RuntimeMetricSampleSnapshotView metricSampleSnapshot,
}) {
  final observationStateVersion =
      observationSnapshot.coverage.snapshotStateVersion;
  final metricStateVersion = metricSampleSnapshot.coverage.snapshotStateVersion;
  if (config.profileId != owner.profileId ||
      observationSnapshot.owner != owner ||
      metricSampleSnapshot.owner != owner) {
    throw const FormatException(
      'exact runtime evidence does not match its runtime owner',
    );
  }
  _requireExactRuntimeStateVersion(
    partition: 'OP127',
    baseline: config.stateVersion,
    snapshot: observationStateVersion,
  );
  _requireExactRuntimeStateVersion(
    partition: 'OP128',
    baseline: config.stateVersion,
    snapshot: metricStateVersion,
  );
  return config.copyWith(
    observations: observationSnapshot.observations,
    observationTotal: observationSnapshot.coverage.sourceTotal,
    metricSamples: metricSampleSnapshot.samples,
    metricSampleTotal: metricSampleSnapshot.coverage.sourceTotal,
    observationCoverage: observationSnapshot.coverage,
    metricSampleCoverage: metricSampleSnapshot.coverage,
  );
}

RuntimeConfigView mergeExactRuntimeChangeSnapshot({
  required RuntimeConfigView config,
  required RuntimeChangeSnapshotView snapshot,
}) {
  final snapshotStateVersion = snapshot.coverage.snapshotStateVersion;
  if (config.profileId != snapshot.profileId) {
    throw const FormatException(
      'exact runtime changes do not match their runtime profile',
    );
  }
  _requireExactRuntimeStateVersion(
    partition: 'OP129',
    baseline: config.stateVersion,
    snapshot: snapshotStateVersion,
  );
  return config.copyWith(
    changeHistory: snapshot.changes,
    changeHistoryTotal: snapshot.coverage.sourceTotal,
    changeHistoryCoverage: snapshot.coverage,
  );
}

RuntimeConfigView mergeExactRuntimeSnapshots({
  required RuntimeConfigView config,
  required RuntimeEvidenceOwner owner,
  required RuntimeObservationSnapshotView observationSnapshot,
  required RuntimeMetricSampleSnapshotView metricSampleSnapshot,
  required RuntimeChangeSnapshotView changeSnapshot,
}) =>
    mergeExactRuntimeChangeSnapshot(
      config: mergeExactRuntimeEvidenceSnapshots(
        config: config,
        owner: owner,
        observationSnapshot: observationSnapshot,
        metricSampleSnapshot: metricSampleSnapshot,
      ),
      snapshot: changeSnapshot,
    );

void _requireExactRuntimeStateVersion({
  required String partition,
  required CoreStateVersionView baseline,
  required CoreStateVersionView? snapshot,
}) {
  if (snapshot != baseline) {
    throw RuntimeSnapshotStateVersionMismatch(
      partition: partition,
      baseline: baseline,
      snapshot: snapshot,
    );
  }
}
