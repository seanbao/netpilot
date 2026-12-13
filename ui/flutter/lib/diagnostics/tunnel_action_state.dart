import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'runtime_session_scope.dart';
import 'tunnel_lifecycle.dart';

class TunnelNotificationPermissionUpdate {
  const TunnelNotificationPermissionUpdate({
    required this.permission,
    required this.operation,
    this.dismissNotice = false,
  });

  final NotificationPermissionView permission;
  final UiOperationState operation;
  final bool dismissNotice;
}

class TunnelActionStateUpdate {
  const TunnelActionStateUpdate({
    required this.status,
    required this.effect,
    this.clearPathProbeResult = false,
    this.clearStartupSelfTestKey = false,
    this.nextTabIndex,
  });

  final TunnelStatusView status;
  final TunnelStatusEffect effect;
  final bool clearPathProbeResult;
  final bool clearStartupSelfTestKey;
  final int? nextTabIndex;
}

TunnelNotificationPermissionUpdate
    tunnelNotificationPermissionPreserveOperationUpdate({
  required TunnelNotificationPermissionUpdate result,
  required UiOperationState current,
}) {
  return TunnelNotificationPermissionUpdate(
    permission: result.permission,
    operation: current,
  );
}

TunnelNotificationPermissionUpdate tunnelNotificationPermissionUpdate({
  required NotificationPermissionView permission,
  required UiOperationState current,
}) {
  // Reconnecting reads the current OS state without asking again. Only an
  // actual prompt should interrupt other feedback with a denial notice.
  if (permission.granted || !permission.requested) {
    return TunnelNotificationPermissionUpdate(
      permission: permission,
      operation: current,
    );
  }
  return TunnelNotificationPermissionUpdate(
    permission: permission,
    operation: current.showNotice(
      const UiMessage(UiMessageKind.notificationPermissionDenied),
    ),
    dismissNotice: true,
  );
}

TunnelActionStateUpdate tunnelStartActionUpdate({
  required TunnelStatusView status,
  required int tabIndexAfterStart,
}) {
  return TunnelActionStateUpdate(
    status: status,
    effect: _effectFor(status),
    clearPathProbeResult: true,
    clearStartupSelfTestKey: true,
    nextTabIndex: tabIndexAfterStart,
  );
}

TunnelActionStateUpdate tunnelStartAuthorityOnlyUpdate({
  required TunnelActionStateUpdate result,
}) {
  return TunnelActionStateUpdate(
    status: result.status,
    effect: result.effect,
    clearPathProbeResult: result.clearPathProbeResult,
    clearStartupSelfTestKey: result.clearStartupSelfTestKey,
  );
}

TunnelActionStateUpdate tunnelStopActionUpdate(TunnelStatusView status) {
  return TunnelActionStateUpdate(
    status: status,
    effect: _effectFor(status),
    clearPathProbeResult: true,
    clearStartupSelfTestKey:
        shouldClearStartupSelfTestKey(status.lifecycle.state),
  );
}

TunnelActionStateUpdate tunnelStatusRefreshUpdate(TunnelStatusView status) {
  return TunnelActionStateUpdate(
    status: status,
    effect: _effectFor(status),
  );
}

bool shouldClearStartupSelfTestKey(TunnelLifecycleStateView state) =>
    state == TunnelLifecycleStateView.stopped;

bool tunnelStatusInvalidatesPathProbeResult({
  required TunnelStatusView next,
  required PathProbeResultView? result,
}) {
  if (result == null) {
    return false;
  }
  final profileId = result.profileId;
  if (profileId.isEmpty) {
    return true;
  }
  final owner = currentRuntimeEvidenceOwner(
    profileId: profileId,
    tunnelStatus: next,
  );
  return owner == null ||
      !runtimeEvidenceProvenanceMatchesOwner(result.provenance, owner);
}

TunnelStatusEffect _effectFor(TunnelStatusView status) {
  if (status.preparingStart != null) {
    return TunnelStatusEffect.poll(
      startupTimeoutKinds: const {},
      startupAttemptKey: status.preparingStart!.command.handle.logicalId,
    );
  }
  return tunnelStatusEffect(
    state: status.lifecycle.state,
    transitionPhase: status.runtime.transition.phase,
    startupAttemptKey: tunnelStartupAttemptKey(
      status.lifecycle.sessionCursor,
    ),
  );
}
