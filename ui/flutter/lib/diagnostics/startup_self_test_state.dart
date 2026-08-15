import '../bridge/models.dart';
import 'runtime_session_scope.dart';
import 'tunnel_lifecycle.dart';

const defaultStartupSelfTestMaxAttempts = 3;

enum StartupSelfTestOutcome {
  notRun,
  running,
  succeeded,
  discarded,
  failed,
}

/// Exact runtime and command-plane owner of one automatic startup self-test.
///
/// The runtime owner contains the selected profile, complete tunnel session
/// cursor, and immutable applied artifact. The control port is included
/// separately because it is runtime state rather than durable artifact
/// identity.
final class StartupSelfTestOwnerV1 {
  const StartupSelfTestOwnerV1({
    required this.runtimeOwner,
    required this.controlPort,
  }) : assert(controlPort > 0 && controlPort <= 65535);

  final RuntimeEvidenceOwner runtimeOwner;
  final int controlPort;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is StartupSelfTestOwnerV1 &&
          runtimeOwner == other.runtimeOwner &&
          controlPort == other.controlPort;

  @override
  int get hashCode => Object.hash(runtimeOwner, controlPort);
}

/// Returns the exact owner visible in [status], independently of whether a new
/// self-test may currently start.
StartupSelfTestOwnerV1? startupSelfTestOwnerForStatus({
  required String profileId,
  required TunnelStatusView status,
}) {
  final controlPort = status.runtime.controlEndpoint?.port;
  if (controlPort == null || controlPort <= 0 || controlPort > 65535) {
    return null;
  }
  final runtimeOwner = currentRuntimeEvidenceOwner(
    profileId: profileId,
    tunnelStatus: status,
  );
  if (runtimeOwner == null) {
    return null;
  }
  return StartupSelfTestOwnerV1(
    runtimeOwner: runtimeOwner,
    controlPort: controlPort,
  );
}

bool startupSelfTestOwnerMatchesStatus({
  required StartupSelfTestOwnerV1 owner,
  required TunnelStatusView status,
}) =>
    startupSelfTestOwnerForStatus(
      profileId: owner.runtimeOwner.profileId,
      status: status,
    ) ==
    owner;

class StartupSelfTestStateUpdate {
  const StartupSelfTestStateUpdate({
    required this.shouldStart,
    required this.inProgress,
    required this.key,
    required this.owner,
    this.outcome = StartupSelfTestOutcome.notRun,
    this.error = '',
    this.attemptCount = 0,
  });

  final bool shouldStart;
  final bool inProgress;
  final String key;
  final StartupSelfTestOwnerV1? owner;
  final StartupSelfTestOutcome outcome;
  final String error;
  final int attemptCount;
}

StartupSelfTestStateUpdate startupSelfTestResetUpdate({
  String key = '',
}) =>
    StartupSelfTestStateUpdate(
      shouldStart: false,
      inProgress: false,
      key: key,
      owner: null,
    );

StartupSelfTestStateUpdate startupSelfTestStartUpdate({
  required String profileId,
  required TunnelStatusView status,
  required bool currentInProgress,
  required String currentKey,
  required StartupSelfTestOwnerV1? currentOwner,
  StartupSelfTestOutcome currentOutcome = StartupSelfTestOutcome.notRun,
  String currentError = '',
  int currentAttemptCount = 0,
  int maxAttempts = defaultStartupSelfTestMaxAttempts,
}) {
  assert(currentAttemptCount >= 0);
  assert(maxAttempts > 0);
  if (!shouldRunStartupSelfTest(
    state: status.lifecycle.state,
    controlPort: status.runtime.controlEndpoint?.port,
    controlEndpointActive: status.runtime.controlEndpointActive,
  )) {
    return StartupSelfTestStateUpdate(
      shouldStart: false,
      inProgress: currentInProgress,
      key: currentKey,
      owner: currentOwner,
      outcome: currentOutcome,
      error: currentError,
      attemptCount: currentAttemptCount,
    );
  }

  final nextOwner = startupSelfTestOwnerForStatus(
    profileId: profileId,
    status: status,
  );
  if (nextOwner == null) {
    return startupSelfTestResetUpdate();
  }
  final nextKey = startupSelfTestRunKey(
    profileId: profileId,
    startedAt: status.runtime.activeSince ?? 0,
    clashPort: status.runtime.controlEndpoint?.port ?? 0,
  );
  final sameRun = currentOwner == nextOwner;
  final retryable = sameRun &&
      currentOutcome != StartupSelfTestOutcome.succeeded &&
      currentAttemptCount < maxAttempts;
  if (sameRun && (currentInProgress || !retryable)) {
    return StartupSelfTestStateUpdate(
      shouldStart: false,
      inProgress: currentInProgress,
      key: currentKey,
      owner: currentOwner,
      outcome: currentOutcome,
      error: currentError,
      attemptCount: currentAttemptCount,
    );
  }

  return StartupSelfTestStateUpdate(
    shouldStart: true,
    inProgress: true,
    key: nextKey,
    owner: nextOwner,
    outcome: StartupSelfTestOutcome.running,
    error: '',
    attemptCount: sameRun ? currentAttemptCount + 1 : 1,
  );
}

bool shouldApplyStartupSelfTestResult({
  required String currentKey,
  required StartupSelfTestOwnerV1? currentOwner,
  required String resultKey,
  required StartupSelfTestOwnerV1 resultOwner,
}) {
  return currentKey == resultKey && currentOwner == resultOwner;
}

StartupSelfTestStateUpdate startupSelfTestFinishedUpdate({
  required bool currentInProgress,
  required String currentKey,
  required StartupSelfTestOwnerV1? currentOwner,
  StartupSelfTestOutcome currentOutcome = StartupSelfTestOutcome.notRun,
  String currentError = '',
  int currentAttemptCount = 0,
  required String resultKey,
  required StartupSelfTestOwnerV1 resultOwner,
  StartupSelfTestOutcome resultOutcome = StartupSelfTestOutcome.succeeded,
  String resultError = '',
}) {
  if (!shouldApplyStartupSelfTestResult(
    currentKey: currentKey,
    currentOwner: currentOwner,
    resultKey: resultKey,
    resultOwner: resultOwner,
  )) {
    return StartupSelfTestStateUpdate(
      shouldStart: false,
      inProgress: currentInProgress,
      key: currentKey,
      owner: currentOwner,
      outcome: currentOutcome,
      error: currentError,
      attemptCount: currentAttemptCount,
    );
  }
  return StartupSelfTestStateUpdate(
    shouldStart: false,
    inProgress: false,
    key: currentKey,
    owner: currentOwner,
    outcome: resultOutcome,
    error: resultOutcome == StartupSelfTestOutcome.succeeded ? '' : resultError,
    attemptCount: currentAttemptCount > 0 ? currentAttemptCount : 1,
  );
}
