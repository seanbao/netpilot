import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'tunnel_lifecycle.dart';

class RuntimeRefreshStartUpdate {
  const RuntimeRefreshStartUpdate({
    required this.shouldStart,
    required this.inProgress,
    this.notifyUi = false,
  });

  final bool shouldStart;
  final bool inProgress;
  final bool notifyUi;
}

class RuntimeRefreshFailureUpdate {
  const RuntimeRefreshFailureUpdate({
    required this.operation,
    this.applyOperation = false,
  });

  final UiOperationState operation;
  final bool applyOperation;
}

class RuntimeRefreshFinishedUpdate {
  const RuntimeRefreshFinishedUpdate({
    required this.inProgress,
    this.notifyUi = false,
  });

  final bool inProgress;
  final bool notifyUi;
}

RuntimeRefreshStartUpdate runtimeRefreshStartUpdate({
  required bool hasProfile,
  required bool currentInProgress,
  required bool force,
  required String lifecycleState,
  required int tabIndex,
  required TunnelLifecycleStateView tunnelState,
}) {
  if (!hasProfile || currentInProgress) {
    return RuntimeRefreshStartUpdate(
      shouldStart: false,
      inProgress: currentInProgress,
    );
  }
  if (!shouldRefreshRuntimeData(
    force: force,
    lifecycleState: lifecycleState,
    tabIndex: tabIndex,
    tunnelState: tunnelState,
  )) {
    return const RuntimeRefreshStartUpdate(
      shouldStart: false,
      inProgress: false,
    );
  }
  return RuntimeRefreshStartUpdate(
    shouldStart: true,
    inProgress: true,
    notifyUi: force,
  );
}

bool shouldApplyRuntimeRefreshResult({
  required String? currentProfileId,
  required String requestProfileId,
  required CoreStateVersionView incomingRuntimeStateVersion,
  CoreStateVersionView? baseRuntimeStateVersion,
  CoreStateVersionView? currentRuntimeStateVersion,
  RuntimeEvidenceOwner? requestEvidenceOwner,
  RuntimeEvidenceOwner? currentEvidenceOwner,
}) =>
    currentProfileId == requestProfileId &&
    (currentRuntimeStateVersion == baseRuntimeStateVersion ||
        (currentRuntimeStateVersion != null &&
            incomingRuntimeStateVersion.covers(currentRuntimeStateVersion))) &&
    requestEvidenceOwner == currentEvidenceOwner;

bool shouldApplyRuntimeRefreshFailure({
  required String? currentProfileId,
  required String requestProfileId,
  CoreStateVersionView? baseRuntimeStateVersion,
  CoreStateVersionView? currentRuntimeStateVersion,
  RuntimeEvidenceOwner? requestEvidenceOwner,
  RuntimeEvidenceOwner? currentEvidenceOwner,
}) =>
    currentProfileId == requestProfileId &&
    currentRuntimeStateVersion == baseRuntimeStateVersion &&
    requestEvidenceOwner == currentEvidenceOwner;

RuntimeRefreshFailureUpdate runtimeRefreshFailureUpdate({
  required UiOperationState current,
  required Object error,
  required bool force,
}) {
  if (!force) {
    return RuntimeRefreshFailureUpdate(operation: current);
  }
  return RuntimeRefreshFailureUpdate(
    operation: current.showBridgeError(error),
    applyOperation: true,
  );
}

RuntimeRefreshFinishedUpdate runtimeRefreshFinishedUpdate({
  required bool force,
}) {
  return RuntimeRefreshFinishedUpdate(
    inProgress: false,
    notifyUi: force,
  );
}
