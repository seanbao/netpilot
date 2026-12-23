import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;

typedef DailyRuleDraftSource = ({
  String profileId,
  String configurationRevision,
  String catalogIdentity,
});

typedef _RuleEdit = ({bool selected, pb.EnhancementGrantSlot? previousSlot});

/// Explicit edits within this page. The saved checkboxes come from the current
/// read, so an untouched authorization can expire without becoming a new edit.
class DailyRuleDraft {
  DailyRuleDraft(this.source, {this.backup})
      : _edits = const {},
        racingDefault = null;

  DailyRuleDraft._(this.source, this.backup, Map<int, _RuleEdit> edits,
      {this.racingDefault})
      : _edits = Map.unmodifiable(edits);

  final DailyRuleDraftSource source;
  final String? backup;
  final int? racingDefault;
  final Map<int, _RuleEdit> _edits;

  int get editCount => _edits.length;

  Set<int> selection(Set<int> saved) {
    final result = Set.of(saved);
    for (final entry in _edits.entries) {
      if (entry.value.selected) {
        result.add(entry.key);
      } else {
        result.remove(entry.key);
      }
    }
    return result;
  }

  DailyRuleDraft chooseRule(
    int ordinal, {
    required bool selected,
    required bool saved,
    required pb.EnhancementGrantSlot? slot,
  }) {
    final edits = Map.of(_edits);
    if (selected == saved) {
      edits.remove(ordinal);
    } else {
      edits[ordinal] = (selected: selected, previousSlot: slot?.deepCopy());
    }
    return DailyRuleDraft._(source, backup, edits,
        racingDefault: ordinal == racingDefault ? null : racingDefault);
  }

  // Changing the proxy group requires a fresh opt-in to TLS racing.
  DailyRuleDraft chooseBackup(String group, {int? racingDefault}) =>
      DailyRuleDraft._(source, group, _edits, racingDefault: racingDefault);

  /// Keeps unfinished edits whose exact slot is still current. An edit already
  /// reflected by the readback needs no further write.
  ({DailyRuleDraft draft, int conflicts}) reconcile({
    required DailyRuleDraftSource currentSource,
    required Map<int, pb.EnhancementGrantSlot> slots,
    required Set<int> saved,
    required Set<int> editable,
    required int? directDefault,
    required List<String> groups,
  }) {
    final onlyGroup = groups.singleOrNull;
    if (source != currentSource) {
      return (
        draft: DailyRuleDraft(currentSource, backup: onlyGroup),
        conflicts: editCount,
      );
    }
    final retained = <int, _RuleEdit>{};
    var conflicts = 0;
    for (final entry in _edits.entries) {
      final ordinal = entry.key;
      final edit = entry.value;
      final currentSlot = slots[ordinal];
      if (!editable.contains(ordinal)) {
        conflicts++;
      } else if (edit.selected == saved.contains(ordinal)) {
        if (edit.selected &&
            ordinal == directDefault &&
            (currentSlot?.record.permissions.otherGroups.singleOrNull?.name !=
                    backup ||
                currentSlot?.record.permissions.hedge !=
                    (ordinal == racingDefault))) {
          conflicts++;
        }
      } else if (ordinal == directDefault &&
          edit.selected &&
          backup != null &&
          !groups.contains(backup)) {
        // A newly sole proxy is not a substitute for the specific group
        // picked before refresh. Require a fresh choice for this scope.
        conflicts++;
      } else if (currentSlot == edit.previousSlot) {
        retained[ordinal] = edit;
      } else {
        conflicts++;
      }
    }
    return (
      draft: DailyRuleDraft._(
          source, groups.contains(backup) ? backup : onlyGroup, retained,
          racingDefault: retained[directDefault]?.selected == true &&
                  directDefault == racingDefault &&
                  groups.contains(backup)
              ? racingDefault
              : null),
      conflicts: conflicts,
    );
  }
}
