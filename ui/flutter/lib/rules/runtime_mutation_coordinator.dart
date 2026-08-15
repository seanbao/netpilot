import '../bridge/control_v1_errors.dart';
import '../bridge/models.dart';
import '../profile/profile_workspace_state.dart';
import 'runtime_mutation_state.dart';

typedef RuntimeMutationWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef RuntimeConfigHydrator = Future<RuntimeConfigView> Function(
  String profileId,
);
typedef RuntimeMutationCommand = Future<RuntimeMutationCommit> Function(
  NetPilotMutationHandle? resumeHandle,
);
typedef RuntimeMutationCommitObserver = void Function(
    RuntimeMutationCommit commit);

/// Runs one durable Core mutation and its independently retryable post-commit
/// stages. Once a compact receipt is committed, no hydration or UI failure can
/// cause the Core command to be sent again. Native apply status is observed by
/// an independent typed tunnel-status poller.
class RuntimeMutationCoordinator {
  const RuntimeMutationCoordinator({
    required RuntimeMutationWorkspaceProvider current,
    required RuntimeConfigHydrator hydrateRuntimeConfig,
    required RuntimeMutationRecoveryCoordinator recovery,
  })  : _current = current,
        _hydrateRuntimeConfig = hydrateRuntimeConfig,
        _recovery = recovery;

  final RuntimeMutationWorkspaceProvider _current;
  final RuntimeConfigHydrator _hydrateRuntimeConfig;
  final RuntimeMutationRecoveryCoordinator _recovery;

  RuntimeMutationRecoveryState? get pendingRecovery => _recovery.pending;

  Future<RuntimeConfigMutationSaveUpdate?> save({
    required RuntimeMutationIntent intent,
    required RuntimeMutationCommand mutation,
    RuntimeMutationCommitObserver? onCommitted,
  }) async {
    final claim = _recovery.claim(intent);
    late RuntimeMutationCommit commit;
    if (claim.requiresMutation) {
      try {
        commit = await mutation(claim.resumeHandle);
      } on NetPilotMutationPendingException catch (error) {
        _recovery.mutationNeedsResume(intent, error);
        rethrow;
      } catch (_) {
        _recovery.mutationFailed(intent);
        rethrow;
      }
      _recovery.mutationCommitted(intent, commit);
      onCommitted?.call(commit);
    } else {
      commit = claim.committed!.commit;
    }

    late RuntimeConfigView config;
    try {
      config = await _hydrateRuntimeConfig(commit.profileId);
      if (config.profileId != commit.profileId) {
        throw StateError(
          'runtime snapshot profile does not match the committed mutation',
        );
      }
      if (!config.stateVersion.sameLineage(commit.stateVersion)) {
        throw StateError(
          'runtime snapshot lineage does not match the committed mutation',
        );
      }
      if (!config.stateVersion.covers(commit.stateVersion)) {
        throw StateError(
          'runtime snapshot does not cover the committed mutation version',
        );
      }
    } catch (error, stackTrace) {
      _recovery.hydrationFailed(
        intent,
        stage: 'runtime_config',
        error: error,
        stackTrace: stackTrace,
      );
    }

    final current = _current();
    if (!runtimeMutationHydrationCoversWorkspace(
      current: current,
      config: config,
    )) {
      _recovery.complete(intent);
      return null;
    }
    return RuntimeConfigMutationSaveUpdate.fromHydratedConfig(
      current: current,
      config: config,
      committedVersion: commit.stateVersion,
      completeHydration: () => _recovery.complete(intent),
    );
  }
}
