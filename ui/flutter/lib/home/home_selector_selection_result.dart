import '../bridge/models.dart';

enum HomeSelectorSelectionStatus { confirmed, busy, conflict, failed }

final class HomeSelectorSelectionResult {
  const HomeSelectorSelectionResult(
    this.status, {
    this.runtimeConfig,
    this.committed = false,
    this.liveReadback,
  });

  const HomeSelectorSelectionResult.confirmed(RuntimeConfigView runtimeConfig)
      : this(HomeSelectorSelectionStatus.confirmed,
            runtimeConfig: runtimeConfig, committed: true);

  final HomeSelectorSelectionStatus status;
  final RuntimeConfigView? runtimeConfig;
  final bool committed;
  final LiveSelectorGroupsView? liveReadback;
}

typedef HomeSelectorSelectionAction
    = Future<HomeSelectorSelectionResult> Function(
        SelectorGroupSelectionAction action,
        {required bool closeExistingConnections});
