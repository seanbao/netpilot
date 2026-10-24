import '../bridge/models.dart';

typedef HomeSelectorProbeResult = ({
  PathProbeResultView measurements,
  LiveSelectorGroupsView selectors,
});

enum HomeSelectorSelectionStatus { confirmed, busy, conflict, failed }

final class HomeSelectorSelectionResult {
  const HomeSelectorSelectionResult(
    this.status, {
    this.runtimeConfig,
    this.committed = false,
    this.committedOverrides,
    this.liveReadback,
  });

  const HomeSelectorSelectionResult.confirmed(RuntimeConfigView runtimeConfig)
      : this(HomeSelectorSelectionStatus.confirmed,
            runtimeConfig: runtimeConfig, committed: true);

  final HomeSelectorSelectionStatus status;
  final RuntimeConfigView? runtimeConfig;
  final bool committed;
  final SelectorGroupOverridesView? committedOverrides;
  final LiveSelectorGroupsView? liveReadback;

  factory HomeSelectorSelectionResult.committedWithoutReadback(
      SelectorGroupOverridesView previous,
      BigInt revision,
      SelectorGroupSelectionAction action) {
    final selections = Map.of(previous.selections);
    switch (action) {
      case SelectGroupMemberAction(:final groupName, :final memberName):
        selections[groupName] = memberName;
      case ResetGroupSelectionAction(:final groupName):
        selections.remove(groupName);
      case ResetAllGroupSelectionsAction():
        selections.clear();
    }
    return HomeSelectorSelectionResult(HomeSelectorSelectionStatus.failed,
        committed: true,
        committedOverrides: SelectorGroupOverridesView(
            controlRevision: revision, selections: selections));
  }
}

bool selectorReadbackMatches(
        LiveSelectorGroupView? group, SelectorGroupSelectionAction action) =>
    group != null &&
    group.now.isNotEmpty &&
    switch (action) {
      SelectGroupMemberAction(:final memberName) => group.now == memberName,
      ResetGroupSelectionAction() => group.now == group.defaultSelected ||
          group.now == group.effectiveDefault,
      _ => false,
    };

typedef HomeSelectorSelectionAction
    = Future<HomeSelectorSelectionResult> Function(
        SelectorGroupSelectionAction action,
        {required bool closeExistingConnections});
