import '../bridge/models.dart';
import '../profile/profile_workspace_state.dart';
import 'path_probe_coordinator.dart';
import 'startup_self_test_state.dart';

typedef StartupSelfTestProfileProvider = ProfileView? Function();
typedef StartupSelfTestRuntimeConfigProvider = RuntimeConfigView? Function();
typedef StartupSelfTestProbeUrlProvider = String Function();
typedef StartupSelfTestActiveProvider = bool Function();
typedef StartupSelfTestStateProvider = StartupSelfTestSnapshot Function();
typedef StartupSelfTestStateApplier = void Function(
  StartupSelfTestStateUpdate update, {
  required bool notify,
});
typedef StartupSelfTestWorkspaceApplier = void Function(
  ProfileWorkspaceSnapshot workspace,
);
typedef StartupSelfTestRunner = void Function(
  ProfileView profile,
  String key,
  StartupSelfTestOwnerV1 owner,
);

class StartupSelfTestSnapshot {
  const StartupSelfTestSnapshot({
    required this.inProgress,
    required this.key,
    this.owner,
    this.outcome = StartupSelfTestOutcome.notRun,
    this.error = '',
    this.attemptCount = 0,
  });

  StartupSelfTestSnapshot.fromUpdate(StartupSelfTestStateUpdate update)
      : inProgress = update.inProgress,
        key = update.key,
        owner = update.owner,
        outcome = update.outcome,
        error = update.error,
        attemptCount = update.attemptCount;

  final bool inProgress;
  final String key;
  final StartupSelfTestOwnerV1? owner;
  final StartupSelfTestOutcome outcome;
  final String error;
  final int attemptCount;
}

class StartupSelfTestActionCoordinator {
  const StartupSelfTestActionCoordinator({
    required PathProbeCoordinator pathProbe,
  }) : _pathProbe = pathProbe;

  final PathProbeCoordinator _pathProbe;

  void maybeStart({
    required TunnelStatusView status,
    required StartupSelfTestProfileProvider currentProfile,
    required StartupSelfTestStateProvider currentState,
    required StartupSelfTestStateApplier applyState,
    required StartupSelfTestRunner runSelfTest,
  }) {
    final profile = currentProfile();
    if (profile == null) {
      return;
    }
    final state = currentState();
    final update = startupSelfTestStartUpdate(
      profileId: profile.id,
      status: status,
      currentInProgress: state.inProgress,
      currentKey: state.key,
      currentOwner: state.owner,
      currentOutcome: state.outcome,
      currentError: state.error,
      currentAttemptCount: state.attemptCount,
    );
    if (!update.shouldStart) {
      return;
    }
    applyState(update, notify: true);
    runSelfTest(profile, update.key, update.owner!);
  }

  Future<void> run({
    required ProfileView profile,
    required String key,
    required StartupSelfTestOwnerV1 owner,
    required StartupSelfTestRuntimeConfigProvider currentRuntimeConfig,
    required StartupSelfTestProbeUrlProvider probeUrl,
    required int maxPaths,
    required StartupSelfTestActiveProvider isActive,
    required StartupSelfTestStateProvider currentState,
    required StartupSelfTestWorkspaceApplier applyWorkspace,
    required StartupSelfTestStateApplier applyState,
  }) async {
    var resultOutcome = StartupSelfTestOutcome.failed;
    var resultError = 'startup_self_test_failed';
    try {
      final plan = _pathProbe.startupSelfTestRequestPlan(
        runtimeConfig: currentRuntimeConfig(),
        probeUrl: probeUrl(),
        maxPaths: maxPaths,
      );
      final update = await _pathProbe.run(profile: profile, plan: plan);
      if (!isActive()) {
        resultOutcome = StartupSelfTestOutcome.discarded;
        resultError = 'startup_self_test_inactive';
      } else {
        final state = currentState();
        if (shouldApplyStartupSelfTestResult(
          currentKey: state.key,
          currentOwner: state.owner,
          resultKey: key,
          resultOwner: owner,
        )) {
          if (!update.accepted) {
            resultOutcome = StartupSelfTestOutcome.discarded;
            resultError = 'path_probe_update_discarded';
          } else {
            applyWorkspace(_pathProbe.apply(update));
            resultOutcome = StartupSelfTestOutcome.succeeded;
            resultError = '';
          }
        }
      }
    } catch (error) {
      resultOutcome = StartupSelfTestOutcome.failed;
      resultError = 'startup_self_test_failed: $error';
    }
    final state = currentState();
    final update = startupSelfTestFinishedUpdate(
      currentInProgress: state.inProgress,
      currentKey: state.key,
      currentOwner: state.owner,
      currentOutcome: state.outcome,
      currentError: state.error,
      currentAttemptCount: state.attemptCount,
      resultKey: key,
      resultOwner: owner,
      resultOutcome: resultOutcome,
      resultError: resultError,
    );
    applyState(update, notify: isActive());
  }
}
