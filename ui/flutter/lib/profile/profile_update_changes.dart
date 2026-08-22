import '../bridge/models.dart';

enum ProfileMetadataChangeKind { added, removed, changed }

/// Display rows deliberately exclude endpoint fingerprints and raw rule text.
final class ProfileMetadataChange {
  const ProfileMetadataChange({
    required this.kind,
    required this.before,
    required this.after,
    this.position,
    this.endpointChanged = false,
    this.otherRuleFieldsChanged = false,
  });

  final ProfileMetadataChangeKind kind;
  final String? before;
  final String? after;
  final int? position;
  final bool endpointChanged;
  final bool otherRuleFieldsChanged;
}

final class ProfileMetadataChanges {
  ProfileMetadataChanges({
    required this.beforeCount,
    required this.afterCount,
    required this.addedCount,
    required this.removedCount,
    required this.changedCount,
    required this.rowCount,
    required List<ProfileMetadataChange> rows,
  }) : rows = List.unmodifiable(rows);

  final int? beforeCount;
  final int afterCount;
  final int addedCount;
  final int removedCount;
  final int changedCount;
  final int rowCount;
  final List<ProfileMetadataChange> rows;
  int get hiddenCount => rowCount - rows.length;
}

final class ProfileUpdateChanges {
  const ProfileUpdateChanges({
    required this.comparesExisting,
    required this.contentChanged,
    required this.nodes,
    required this.groups,
    required this.rules,
  });

  final bool comparesExisting;
  // Null means content identity was not available in the projected profile.
  final bool? contentChanged;
  final ProfileMetadataChanges nodes;
  final ProfileMetadataChanges groups;
  final ProfileMetadataChanges rules;
  bool get hasProjectedChanges =>
      nodes.rowCount + groups.rowCount + rules.rowCount > 0;
}

/// Compare immutable Host projections, never YAML. Named metadata is compared
/// as a multiset, retaining duplicates. Rule rows compare exact ordered slots;
/// their add/remove counts separately compare the full rule metadata multiset.
/// This is linear in profile size and retains only bounded display rows.
ProfileUpdateChanges profileUpdateChanges({
  required ProfileView? before,
  required ProfileView after,
  int maxRowsPerSection = 3,
}) {
  final limit = maxRowsPerSection.clamp(0, 12);
  return ProfileUpdateChanges(
    comparesExisting: before != null,
    contentChanged: before == null ||
            before.contentSha256.isEmpty ||
            after.contentSha256.isEmpty
        ? null
        : before.contentSha256 != after.contentSha256,
    nodes: _namedChanges(
      before?.nodes,
      after.nodes,
      name: (v) => v.displayName,
      key: (v) => (v.type, v.endpointHash),
      label: (v) => '${_display(v.displayName)} (${_display(v.type)})',
      endpointChanged: (a, b) => a.endpointHash != b.endpointHash,
      limit: limit,
    ),
    groups: _namedChanges(
      before?.proxyGroups,
      after.proxyGroups,
      name: (v) => v.name,
      key: (v) => v.type,
      label: (v) => '${_display(v.name)} (${_display(v.type)})',
      endpointChanged: (_, __) => false,
      limit: limit,
    ),
    rules: _ruleChanges(before?.rules, after.rules, limit),
  );
}

ProfileMetadataChanges _namedChanges<T>(
  List<T>? before,
  List<T> after, {
  required String Function(T) name,
  required Object Function(T) key,
  required String Function(T) label,
  required bool Function(T, T) endpointChanged,
  required int limit,
}) {
  final rows = <ProfileMetadataChange>[];
  var added = 0;
  var removed = 0;
  var changed = 0;
  void add(ProfileMetadataChange row) {
    if (rows.length < limit) rows.add(row);
  }

  final remaining = <String, Map<Object, List<T>>>{};
  for (final value in after) {
    ((remaining[name(value)] ??= {})[key(value)] ??= []).add(value);
  }
  final unmatchedBefore = <T>[];
  for (final value in before ?? <T>[]) {
    final exact = remaining[name(value)]?[key(value)];
    if (exact != null && exact.isNotEmpty) {
      exact.removeLast();
    } else {
      unmatchedBefore.add(value);
    }
  }
  // Exact matches are consumed first, so duplicate names do not turn a
  // reordered unchanged entry into a false modification.
  final byName = <String, List<T>>{};
  for (final entry in remaining.entries) {
    byName[entry.key] = entry.value.values.expand((v) => v).toList();
  }
  for (final value in unmatchedBefore) {
    final candidates = byName[name(value)];
    if (candidates != null && candidates.isNotEmpty) {
      final next = candidates.removeLast();
      changed++;
      add(ProfileMetadataChange(
          kind: ProfileMetadataChangeKind.changed,
          before: label(value),
          after: label(next),
          endpointChanged: endpointChanged(value, next)));
    } else {
      removed++;
      add(ProfileMetadataChange(
          kind: ProfileMetadataChangeKind.removed,
          before: label(value),
          after: null));
    }
  }
  for (final value in byName.values.expand((v) => v)) {
    added++;
    add(ProfileMetadataChange(
        kind: ProfileMetadataChangeKind.added,
        before: null,
        after: label(value)));
  }
  return ProfileMetadataChanges(
      beforeCount: before?.length,
      afterCount: after.length,
      addedCount: added,
      removedCount: removed,
      changedCount: changed,
      rowCount: added + removed + changed,
      rows: rows);
}

Object _ruleKey(RouteRuleView rule) =>
    (rule.raw, rule.kind, rule.target, rule.policy);

String _ruleLabel(RouteRuleView rule) {
  final target = _display(rule.target);
  final match =
      target.isEmpty ? _display(rule.kind) : '${_display(rule.kind)} · $target';
  return '$match → ${_display(rule.policy)}';
}

ProfileMetadataChanges _ruleChanges(
    List<RouteRuleView>? before, List<RouteRuleView> after, int limit) {
  final old = before ?? const <RouteRuleView>[];
  final counts = <Object, int>{};
  for (final rule in old) {
    counts.update(_ruleKey(rule), (count) => count + 1, ifAbsent: () => 1);
  }
  var added = 0;
  for (final rule in after) {
    final count = counts[_ruleKey(rule)] ?? 0;
    if (count == 0) {
      added++;
    } else {
      counts[_ruleKey(rule)] = count - 1;
    }
  }
  final removed = counts.values.fold(0, (sum, count) => sum + count);
  final rows = <ProfileMetadataChange>[];
  var changed = 0;
  var rowCount = 0;
  final length = old.length > after.length ? old.length : after.length;
  for (var index = 0; index < length; index++) {
    final previous = index < old.length ? old[index] : null;
    final next = index < after.length ? after[index] : null;
    if (previous != null &&
        next != null &&
        _ruleKey(previous) == _ruleKey(next)) {
      continue;
    }
    rowCount++;
    if (previous != null && next != null) changed++;
    if (rows.length >= limit) continue;
    rows.add(ProfileMetadataChange(
      kind: previous == null
          ? ProfileMetadataChangeKind.added
          : next == null
              ? ProfileMetadataChangeKind.removed
              : ProfileMetadataChangeKind.changed,
      before: previous == null ? null : _ruleLabel(previous),
      after: next == null ? null : _ruleLabel(next),
      position: index + 1,
      otherRuleFieldsChanged: previous != null &&
          next != null &&
          previous.raw != next.raw &&
          (previous.kind, previous.target, previous.policy) ==
              (next.kind, next.target, next.policy),
    ));
  }
  return ProfileMetadataChanges(
      beforeCount: before?.length,
      afterCount: after.length,
      addedCount: added,
      removedCount: removed,
      changedCount: changed,
      rowCount: rowCount,
      rows: rows);
}

// User-visible metadata is bounded, single-line, and excludes URL-shaped
// values. The source URL and opaque endpoint hashes are never display fields.
String _display(String value) {
  final text = value
      .replaceAll(RegExp(r'[\x00-\x20\x7f]+'), ' ')
      .replaceAll(RegExp(r'[A-Za-z][A-Za-z0-9+.-]*://\S+'), '…')
      .replaceAll(RegExp(r'(?:sha256:)?[A-Fa-f0-9]{64}'), '…')
      .trim();
  final characters = text.runes.take(81).toList();
  return characters.length <= 80
      ? text
      : '${String.fromCharCodes(characters.take(80))}…';
}
