import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';

/// The ordinary read keeps its own frozen snapshot and failure state.
class ActivityOrdinaryObservationSource {
  const ActivityOrdinaryObservationSource({this.page, this.error});

  final TargetEvidencePageView? page;
  final Object? error;
  String? get snapshotId => page?.snapshotId;
  CoreStateVersionView? get sourceStateVersion => page?.sourceStateVersion;
  int? get snapshotUnixMs => page?.snapshotUnixMs;
  String? get nextPageToken => page?.nextPageToken;
  bool get complete => page?.complete ?? false;
}

/// Scoped history is a separate read, never a replacement ordinary snapshot.
class ActivityScopedObservationSource {
  const ActivityScopedObservationSource({this.page, this.error});

  final EnhancementTargetCachePage? page;
  final Object? error;
  String? get snapshotId => page?.facts.snapshotId;
  CoreStateVersionView? get sourceStateVersion {
    final value = page?.facts.sourceStateVersion;
    return value == null
        ? null
        : CoreStateVersionView(
            lineage: value.lineage, generation: value.generation.toInt());
  }

  int? get snapshotUnixMs => page?.readUnixMs;
  String? get nextPageToken => page?.facts.nextPageToken;
  bool get complete => page?.complete ?? false;
}

/// A discoverable address with its original, independently typed sources.
/// Scoped records do not create an ordinary summary, a verified application
/// result, or an execution/permission handle.
class ActivityObservationTarget {
  ActivityObservationTarget._(
      this.identity,
      Iterable<TargetEvidenceItemView> ordinaryItems,
      Iterable<pb.RuntimeEnhancementTargetCacheEntry> scopedEntries)
      : ordinaryItems = List.unmodifiable(ordinaryItems),
        scopedEntries = List.unmodifiable(scopedEntries);

  final TargetIdentityView identity;
  final List<TargetEvidenceItemView> ordinaryItems;
  final List<pb.RuntimeEnhancementTargetCacheEntry> scopedEntries;
  TargetSummaryView? get ordinarySummary =>
      ordinaryItems.isEmpty ? null : ordinaryItems.first.target;
  bool get hasOrdinary => ordinaryItems.isNotEmpty;
  bool get hasScoped => scopedEntries.isNotEmpty;
  bool get scopedOnly => hasScoped && !hasOrdinary;
}

/// Pure grouping of already validated read results. There is deliberately no
/// combined snapshot/version/cursor, clock, client, mutation, or authority.
class ActivityObservationProjection {
  ActivityObservationProjection._(
      this.ordinary, this.scoped, Iterable<ActivityObservationTarget> targets)
      : targets = List.unmodifiable(targets);

  factory ActivityObservationProjection.fromLoaded({
    TargetEvidencePageView? ordinaryPage,
    Iterable<TargetEvidenceItemView>? ordinaryItems,
    EnhancementTargetCachePage? scopedPage,
    Iterable<pb.RuntimeEnhancementTargetCacheEntry>? scopedEntries,
    Object? ordinaryError,
    Object? scopedError,
  }) {
    final ordinaryRows = (ordinaryItems ??
            ordinaryPage?.items ??
            const <TargetEvidenceItemView>[])
        .toList();
    final scopedRows = (scopedEntries ??
            scopedPage?.facts.entries ??
            const <pb.RuntimeEnhancementTargetCacheEntry>[])
        .toList();
    if (ordinaryRows.isNotEmpty && ordinaryPage == null ||
        scopedRows.isNotEmpty && scopedPage == null) {
      throw const FormatException(
          'Observation rows require their own snapshot');
    }
    if (ordinaryPage != null &&
        scopedPage != null &&
        ordinaryPage.profileId != scopedPage.facts.profileId) {
      throw const FormatException('Observation source profiles differ');
    }
    final ordinaryTarget = ordinaryPage?.selectedTarget;
    final scopedTarget = scopedPage?.target;
    if (ordinaryTarget != null &&
        scopedTarget != null &&
        ordinaryTarget != scopedTarget) {
      throw const FormatException('Observation selected targets differ');
    }

    // The insertion-ordered set keeps loaded rows in their source order;
    // source order; different grants remain distinct scoped entries.
    final identities = <TargetIdentityView>{};
    final ordinaryByTarget =
        <TargetIdentityView, List<TargetEvidenceItemView>>{};
    final scopedByTarget =
        <TargetIdentityView, List<pb.RuntimeEnhancementTargetCacheEntry>>{};
    for (final item in ordinaryRows) {
      final identity = item.target.target;
      if (ordinaryTarget != null && identity != ordinaryTarget) {
        throw const FormatException(
            'Ordinary row target differs from snapshot');
      }
      identities.add(identity);
      ordinaryByTarget.putIfAbsent(identity, () => []).add(item);
    }
    final entriesById = <String, pb.RuntimeEnhancementTargetCacheEntry>{};
    for (final entry in scopedRows) {
      final identity = enhancementCacheTargetView(entry.target);
      if (entry.id.isEmpty ||
          scopedTarget != null && identity != scopedTarget) {
        throw const FormatException(
            'Scoped row identity differs from snapshot');
      }
      final previous = entriesById[entry.id];
      if (previous != null) {
        if (!_sameBytes(previous.writeToBuffer(), entry.writeToBuffer())) {
          throw const FormatException('Conflicting scoped history entry');
        }
        continue;
      }
      final retained = entry.isFrozen ? entry : (entry.deepCopy()..freeze());
      entriesById[entry.id] = retained;
      identities.add(identity);
      scopedByTarget.putIfAbsent(identity, () => []).add(retained);
    }
    return ActivityObservationProjection._(
        ActivityOrdinaryObservationSource(
            page: ordinaryPage, error: ordinaryError),
        ActivityScopedObservationSource(page: scopedPage, error: scopedError),
        identities.map((identity) => ActivityObservationTarget._(
            identity,
            ordinaryByTarget[identity] ?? const [],
            scopedByTarget[identity] ?? const [])));
  }

  final ActivityOrdinaryObservationSource ordinary;
  final ActivityScopedObservationSource scoped;
  final List<ActivityObservationTarget> targets;
}

bool _sameBytes(List<int> left, List<int> right) {
  if (left.length != right.length) return false;
  for (var index = 0; index < left.length; index++) {
    if (left[index] != right[index]) return false;
  }
  return true;
}
