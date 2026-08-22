import 'dart:async';

import '../app_operation_state.dart';
import '../bridge/models.dart';
import '../profile/profile_workspace_state.dart';
import 'runtime_observation_snapshot.dart';
import 'runtime_refresh_coordinator.dart';
import 'runtime_refresh_state.dart';

const runtimePreviewRefreshTimeout = Duration(seconds: 15);
const runtimeFullRefreshTimeout = Duration(seconds: 60);

typedef RuntimeRefreshConfigLoader = Future<RuntimeConfigView> Function(
  String profileId, {
  required bool preview,
});

typedef RuntimeRefreshProfileProvider = ProfileView? Function();
typedef RuntimeRefreshStringProvider = String Function();
typedef RuntimeRefreshTunnelStateProvider = TunnelLifecycleStateView Function();
typedef RuntimeRefreshIntProvider = int Function();
typedef RuntimeRefreshActiveChecker = bool Function();
typedef RuntimeRefreshWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef RuntimeRefreshOperationProvider = UiOperationState Function();
typedef RuntimeRefreshWorkspaceApplier = void Function(
  ProfileWorkspaceSnapshot workspace,
  DateTime refreshedAt,
);
typedef RuntimeRefreshOperationApplier = void Function(
  UiOperationState operation,
);
typedef RuntimeRefreshUiNotifier = void Function();
typedef RuntimeRefreshEvidenceOwnerProvider = RuntimeEvidenceOwner? Function();
typedef RuntimeRefreshObservationSnapshotLoader
    = Future<RuntimeObservationSnapshotView> Function(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
});
typedef RuntimeRefreshMetricSampleSnapshotLoader
    = Future<RuntimeMetricSampleSnapshotView> Function(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
});
typedef RuntimeRefreshChangeSnapshotLoader = Future<RuntimeChangeSnapshotView>
    Function(
  String profileId, {
  required CoreStateVersionView minimumStateVersion,
});

class RuntimeRefreshActionCoordinator {
  RuntimeRefreshActionCoordinator({
    required RuntimeRefreshCoordinator refresh,
    required RuntimeRefreshConfigLoader loadRuntimeConfig,
    RuntimeRefreshObservationSnapshotLoader? loadRuntimeObservationSnapshot,
    RuntimeRefreshMetricSampleSnapshotLoader? loadRuntimeMetricSampleSnapshot,
    RuntimeRefreshChangeSnapshotLoader? loadRuntimeChangeSnapshot,
    RuntimeRefreshEvidenceOwnerProvider? currentEvidenceOwner,
    Duration previewRefreshTimeout = runtimePreviewRefreshTimeout,
    Duration fullRefreshTimeout = runtimeFullRefreshTimeout,
    DateTime Function()? now,
  })  : assert(previewRefreshTimeout.inMicroseconds > 0),
        assert(fullRefreshTimeout.inMicroseconds > 0),
        _refresh = refresh,
        _loadRuntimeConfig = loadRuntimeConfig,
        _loadRuntimeObservationSnapshot =
            loadRuntimeObservationSnapshot ?? _missingObservationSnapshot,
        _loadRuntimeMetricSampleSnapshot =
            loadRuntimeMetricSampleSnapshot ?? _missingMetricSampleSnapshot,
        _loadRuntimeChangeSnapshot =
            loadRuntimeChangeSnapshot ?? _missingChangeSnapshot,
        _currentEvidenceOwner = currentEvidenceOwner ?? _noEvidenceOwner,
        _previewRefreshTimeout = previewRefreshTimeout,
        _fullRefreshTimeout = fullRefreshTimeout,
        _now = now ?? DateTime.now;

  final RuntimeRefreshCoordinator _refresh;
  final RuntimeRefreshConfigLoader _loadRuntimeConfig;
  final RuntimeRefreshObservationSnapshotLoader _loadRuntimeObservationSnapshot;
  final RuntimeRefreshMetricSampleSnapshotLoader
      _loadRuntimeMetricSampleSnapshot;
  final RuntimeRefreshChangeSnapshotLoader _loadRuntimeChangeSnapshot;
  final RuntimeRefreshEvidenceOwnerProvider _currentEvidenceOwner;
  final Duration _previewRefreshTimeout;
  final Duration _fullRefreshTimeout;
  final DateTime Function() _now;

  Future<void>? _activeRefresh;
  Future<void> Function(bool force)? _queuedFullRefresh;
  Completer<void>? _queuedFullCompletion;
  bool _queuedFullForce = false;

  Future<void> refresh({
    bool force = false,
    bool full = false,
    required RuntimeRefreshProfileProvider currentProfile,
    required RuntimeRefreshStringProvider lifecycleState,
    required RuntimeRefreshIntProvider tabIndex,
    required RuntimeRefreshTunnelStateProvider tunnelState,
    required RuntimeRefreshActiveChecker isActive,
    required RuntimeRefreshWorkspaceProvider currentWorkspace,
    required RuntimeRefreshOperationProvider currentOperation,
    required RuntimeRefreshWorkspaceApplier applyWorkspace,
    required RuntimeRefreshOperationApplier applyOperation,
    required RuntimeRefreshUiNotifier notifyUi,
  }) {
    final profile = currentProfile();
    final startUpdate = _refresh.begin(
      hasProfile: profile != null,
      force: force,
      full: full,
      lifecycleState: lifecycleState(),
      tabIndex: tabIndex(),
      tunnelState: tunnelState(),
    );
    if (!startUpdate.shouldStart) {
      if (profile != null && full && _refresh.fullUpgradePending) {
        return _queueFullRefresh(
          force: force,
          refresh: (queuedForce) => refresh(
            force: queuedForce,
            full: true,
            currentProfile: currentProfile,
            lifecycleState: lifecycleState,
            tabIndex: tabIndex,
            tunnelState: tunnelState,
            isActive: isActive,
            currentWorkspace: currentWorkspace,
            currentOperation: currentOperation,
            applyWorkspace: applyWorkspace,
            applyOperation: applyOperation,
            notifyUi: notifyUi,
          ),
        );
      }
      if (full && _refresh.activeFull && _activeRefresh != null) {
        return _activeRefresh!;
      }
      return Future<void>.value();
    }
    if (profile == null) {
      return Future<void>.value();
    }

    late final Future<void> tracked;
    tracked = _run(
      force: force,
      full: full,
      notifyStart: startUpdate.notifyUi,
      profile: profile,
      currentProfile: currentProfile,
      isActive: isActive,
      currentWorkspace: currentWorkspace,
      currentOperation: currentOperation,
      applyWorkspace: applyWorkspace,
      applyOperation: applyOperation,
      notifyUi: notifyUi,
    ).whenComplete(() {
      if (!identical(_activeRefresh, tracked)) {
        return;
      }
      _activeRefresh = null;
      final queued = _queuedFullRefresh;
      final completion = _queuedFullCompletion;
      final queuedForce = _queuedFullForce;
      _queuedFullRefresh = null;
      _queuedFullCompletion = null;
      _queuedFullForce = false;
      if (queued != null && completion != null) {
        Future<void>.sync(() => queued(queuedForce)).then<void>(
          (_) => completion.complete(),
          onError: completion.completeError,
        );
      }
    });
    _activeRefresh = tracked;
    return tracked;
  }

  Future<void> _queueFullRefresh({
    required bool force,
    required Future<void> Function(bool force) refresh,
  }) {
    final existing = _queuedFullCompletion;
    if (existing != null) {
      _queuedFullForce = _queuedFullForce || force;
      return existing.future;
    }
    final completion = Completer<void>();
    _queuedFullRefresh = refresh;
    _queuedFullCompletion = completion;
    _queuedFullForce = force;
    return completion.future;
  }

  Future<void> _run({
    required bool force,
    required bool full,
    required bool notifyStart,
    required ProfileView profile,
    required RuntimeRefreshProfileProvider currentProfile,
    required RuntimeRefreshActiveChecker isActive,
    required RuntimeRefreshWorkspaceProvider currentWorkspace,
    required RuntimeRefreshOperationProvider currentOperation,
    required RuntimeRefreshWorkspaceApplier applyWorkspace,
    required RuntimeRefreshOperationApplier applyOperation,
    required RuntimeRefreshUiNotifier notifyUi,
  }) async {
    var startNotificationCompleted = !notifyStart;
    try {
      if (!isActive()) {
        return;
      }
      if (notifyStart) {
        notifyUi();
        startNotificationCompleted = true;
      }
      final requestOperationOwner = currentOperation();
      final requestEvidenceOwner = _currentEvidenceOwner();
      final baseRuntimeStateVersion =
          currentWorkspace().runtimeConfig?.stateVersion;
      late final RuntimeConfigView config;
      try {
        final timeout = full ? _fullRefreshTimeout : _previewRefreshTimeout;
        final load = full
            ? _loadFullRuntimeConfig(
                profileId: profile.id,
                owner: requestEvidenceOwner,
              )
            : _loadRuntimeConfig(profile.id, preview: true);
        config = await load.timeout(
          timeout,
          onTimeout: () => throw TimeoutException(
            'runtime ${full ? 'full' : 'preview'} refresh timed out after '
            '${timeout.inMilliseconds} ms',
            timeout,
          ),
        );
      } catch (error) {
        if (!_refresh.shouldApplyResult(full: full) ||
            !isActive() ||
            !identical(currentOperation(), requestOperationOwner) ||
            !shouldApplyRuntimeRefreshFailure(
              currentProfileId: currentProfile()?.id,
              requestProfileId: profile.id,
              baseRuntimeStateVersion: baseRuntimeStateVersion,
              currentRuntimeStateVersion:
                  currentWorkspace().runtimeConfig?.stateVersion,
              requestEvidenceOwner: requestEvidenceOwner,
              currentEvidenceOwner: _currentEvidenceOwner(),
            )) {
          return;
        }
        final update = runtimeRefreshFailureUpdate(
          current: requestOperationOwner,
          error: error,
          force: force,
        );
        if (update.applyOperation) {
          applyOperation(update.operation);
        }
        return;
      }
      if (!_refresh.shouldApplyResult(full: full) ||
          !isActive() ||
          !shouldApplyRuntimeRefreshResult(
            currentProfileId: currentProfile()?.id,
            requestProfileId: profile.id,
            baseRuntimeStateVersion: baseRuntimeStateVersion,
            currentRuntimeStateVersion:
                currentWorkspace().runtimeConfig?.stateVersion,
            incomingRuntimeStateVersion: config.stateVersion,
            requestEvidenceOwner: requestEvidenceOwner,
            currentEvidenceOwner: _currentEvidenceOwner(),
          )) {
        return;
      }
      applyWorkspace(
        currentWorkspace().updateRuntimeConfig(config),
        _now(),
      );
    } finally {
      final update = _refresh.finish(force: force);
      if (update.notifyUi &&
          isActive() &&
          (!notifyStart || startNotificationCompleted)) {
        notifyUi();
      }
    }
  }

  Future<RuntimeConfigView> _loadFullRuntimeConfig({
    required String profileId,
    required RuntimeEvidenceOwner? owner,
  }) async {
    for (var attempt = 0; attempt < 2; attempt += 1) {
      final baseline = await _loadRuntimeConfig(profileId, preview: false);
      final minimumStateVersion = baseline.stateVersion;

      if (owner == null) {
        final change = await _capturePartition(
          () => _loadRuntimeChangeSnapshot(
            profileId,
            minimumStateVersion: minimumStateVersion,
          ),
        );
        if (change.error != null) {
          if (change.error is RuntimeSnapshotStateVersionMismatch &&
              attempt == 0) {
            continue;
          }
          // OP129 is independent profile history. A failed or incoherent exact
          // drain leaves the fresh bounded OP110 history in place.
          return baseline;
        }
        try {
          return mergeExactRuntimeChangeSnapshot(
            config: baseline,
            snapshot: change.value!,
          );
        } on RuntimeSnapshotStateVersionMismatch {
          if (attempt == 0) {
            continue;
          }
          return assembleIndependentRuntimeChangeSnapshot(
            config: baseline,
            snapshot: change.value!,
          );
        }
      }

      final partitions = await Future.wait<Object>([
        _capturePartition(
          () => _loadRuntimeObservationSnapshot(
            owner,
            minimumStateVersion: minimumStateVersion,
          ),
        ),
        _capturePartition(
          () => _loadRuntimeMetricSampleSnapshot(
            owner,
            minimumStateVersion: minimumStateVersion,
          ),
        ),
        _capturePartition(
          () => _loadRuntimeChangeSnapshot(
            profileId,
            minimumStateVersion: minimumStateVersion,
          ),
        ),
      ]);
      final observations =
          partitions[0] as _RuntimePartition<RuntimeObservationSnapshotView>;
      final metrics =
          partitions[1] as _RuntimePartition<RuntimeMetricSampleSnapshotView>;
      final changes =
          partitions[2] as _RuntimePartition<RuntimeChangeSnapshotView>;

      // Each drain must be valid for the frozen owner. A failed loader still
      // publishes nothing; valid independent versions can be displayed below.
      observations.rethrowIfFailed();
      metrics.rethrowIfFailed();

      late final RuntimeConfigView evidence;
      try {
        evidence = mergeExactRuntimeEvidenceSnapshots(
          config: baseline,
          owner: owner,
          observationSnapshot: observations.value!,
          metricSampleSnapshot: metrics.value!,
        );
      } on RuntimeSnapshotStateVersionMismatch {
        if (attempt == 0) {
          continue;
        }
        evidence = assembleIndependentRuntimeEvidenceSnapshots(
          config: baseline,
          owner: owner,
          observationSnapshot: observations.value!,
          metricSampleSnapshot: metrics.value!,
        );
      }

      if (changes.error != null) {
        if (changes.error is RuntimeSnapshotStateVersionMismatch &&
            attempt == 0) {
          continue;
        }
        // OP129 does not participate in the exact-session health claim.
        return evidence;
      }
      try {
        return mergeExactRuntimeChangeSnapshot(
          config: evidence,
          snapshot: changes.value!,
        );
      } on RuntimeSnapshotStateVersionMismatch {
        if (attempt == 0) {
          continue;
        }
        return assembleIndependentRuntimeChangeSnapshot(
          config: evidence,
          snapshot: changes.value!,
        );
      }
    }
    throw StateError('runtime snapshot coherence retry was exhausted');
  }
}

final class _RuntimePartition<T extends Object> {
  const _RuntimePartition.success(this.value)
      : error = null,
        stackTrace = null;

  const _RuntimePartition.failure(this.error, this.stackTrace) : value = null;

  final T? value;
  final Object? error;
  final StackTrace? stackTrace;

  void rethrowIfFailed() {
    final failure = error;
    if (failure != null) {
      Error.throwWithStackTrace(failure, stackTrace!);
    }
  }
}

Future<_RuntimePartition<T>> _capturePartition<T extends Object>(
  Future<T> Function() load,
) async {
  try {
    return _RuntimePartition.success(await load());
  } catch (error, stackTrace) {
    return _RuntimePartition.failure(error, stackTrace);
  }
}

RuntimeEvidenceOwner? _noEvidenceOwner() => null;

Future<RuntimeObservationSnapshotView> _missingObservationSnapshot(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
}) =>
    throw StateError(
      'exact runtime observation snapshot loader is unavailable',
    );

Future<RuntimeMetricSampleSnapshotView> _missingMetricSampleSnapshot(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
}) =>
    throw StateError(
      'exact runtime metric-sample snapshot loader is unavailable',
    );

Future<RuntimeChangeSnapshotView> _missingChangeSnapshot(
  String profileId, {
  required CoreStateVersionView minimumStateVersion,
}) =>
    throw StateError(
      'exact runtime-change snapshot loader is unavailable',
    );
