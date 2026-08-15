import '../app_operation_state.dart';
import '../bridge/control_v1_errors.dart';
import '../profile/profile_workspace_state.dart';
import 'runtime_mutation_coordinator.dart';
import 'runtime_mutation_state.dart';

typedef RuntimeMutationOperationRunner = Future<void> Function(
  Future<void> Function() action,
);
typedef RuntimeConfigMutationAction = Future<RuntimeConfigMutationSaveUpdate?>
    Function(RuntimeMutationCommitObserver onCommitted);
typedef RuntimeMutationActiveChecker = bool Function();
typedef RuntimeMutationWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef RuntimeMutationOperationProvider = UiOperationState Function();
typedef RuntimeMutationUpdateApplier = void Function(
  RuntimeConfigMutationSaveUpdate update,
);
typedef RuntimeMutationCommitApplier = void Function(
  RuntimeMutationCommit commit, {
  required bool ownsOperation,
});
typedef RuntimeMutationNoticeDismissScheduler = void Function();

class RuntimeMutationActionCoordinator {
  const RuntimeMutationActionCoordinator({
    required RuntimeMutationOperationRunner runOperation,
  }) : _runOperation = runOperation;

  final RuntimeMutationOperationRunner _runOperation;

  Future<void> save({
    required RuntimeConfigMutationAction action,
    required RuntimeMutationActiveChecker isActive,
    required RuntimeMutationWorkspaceProvider currentWorkspace,
    required RuntimeMutationOperationProvider currentOperation,
    required RuntimeMutationCommitApplier applyCommit,
    required RuntimeMutationUpdateApplier applyUpdate,
    required RuntimeMutationNoticeDismissScheduler scheduleNoticeDismiss,
  }) async {
    await _runOperation(() async {
      final operationOwner = currentOperation();
      final update = await action((commit) {
        if (!isActive()) {
          return;
        }
        applyCommit(
          commit,
          ownsOperation: identical(currentOperation(), operationOwner),
        );
      });
      if (update == null || !isActive()) {
        return;
      }
      final rebased = update.rebaseOnto(currentWorkspace());
      if (rebased == null) {
        update.completeHydration();
        return;
      }
      final ownsOperation = identical(currentOperation(), operationOwner);
      applyUpdate(
        ownsOperation
            ? rebased
            : runtimeMutationPreserveOperationUpdate(result: rebased),
      );
      rebased.completeHydration();
      if (ownsOperation && rebased.shouldDismissNotice) {
        scheduleNoticeDismiss();
      }
    });
  }
}
