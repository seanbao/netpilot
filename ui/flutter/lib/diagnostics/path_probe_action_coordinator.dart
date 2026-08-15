import '../bridge/models.dart';
import '../profile/profile_workspace_state.dart';
import 'path_probe_coordinator.dart';

typedef PathProbeOperationRunner = Future<void> Function(
  Future<void> Function() action,
);
typedef PathProbeProfileProvider = ProfileView? Function();
typedef PathProbeRuntimeConfigProvider = RuntimeConfigView? Function();
typedef PathProbeUrlProvider = String Function();
typedef PathProbeClockMicros = int Function();
typedef PathProbeActiveChecker = bool Function();
typedef PathProbeRunKeyApplier = void Function(String key);
typedef PathProbeWorkspaceApplier = void Function(
  ProfileWorkspaceSnapshot workspace,
);

class PathProbeActionCoordinator {
  PathProbeActionCoordinator({
    required PathProbeCoordinator pathProbe,
    required PathProbeOperationRunner runOperation,
    PathProbeClockMicros? nowMicros,
  })  : _pathProbe = pathProbe,
        _runOperation = runOperation,
        _nowMicros = nowMicros ?? (() => DateTime.now().microsecondsSinceEpoch);

  final PathProbeCoordinator _pathProbe;
  final PathProbeOperationRunner _runOperation;
  final PathProbeClockMicros _nowMicros;
  Future<void> _serialTail = Future<void>.value();

  Future<void> runManual({
    required PathProbeProfileProvider currentProfile,
    required PathProbeRuntimeConfigProvider currentRuntimeConfig,
    required PathProbeUrlProvider probeUrl,
    required PathProbeActiveChecker isActive,
    required PathProbeRunKeyApplier applyRunKey,
    required PathProbeWorkspaceApplier applyWorkspace,
  }) {
    final action = _serialTail.then(
      (_) => _runManualOnce(
        currentProfile: currentProfile,
        currentRuntimeConfig: currentRuntimeConfig,
        probeUrl: probeUrl,
        isActive: isActive,
        applyRunKey: applyRunKey,
        applyWorkspace: applyWorkspace,
      ),
    );
    _serialTail = action.then<void>(
      (_) {},
      onError: (Object _, StackTrace __) {},
    );
    return action;
  }

  Future<void> _runManualOnce({
    required PathProbeProfileProvider currentProfile,
    required PathProbeRuntimeConfigProvider currentRuntimeConfig,
    required PathProbeUrlProvider probeUrl,
    required PathProbeActiveChecker isActive,
    required PathProbeRunKeyApplier applyRunKey,
    required PathProbeWorkspaceApplier applyWorkspace,
  }) async {
    final profile = currentProfile();
    if (profile == null) {
      return;
    }

    await _runOperation(() async {
      final plan = _pathProbe.manualRequestPlan(
        runtimeConfig: currentRuntimeConfig(),
        probeUrl: probeUrl(),
        startedAtMicros: _nowMicros(),
      );
      if (!isActive()) {
        return;
      }
      applyRunKey(plan.runKey ?? '');

      final update = await _pathProbe.run(profile: profile, plan: plan);
      if (!isActive()) {
        return;
      }
      applyWorkspace(_pathProbe.apply(update));
    });
  }
}
