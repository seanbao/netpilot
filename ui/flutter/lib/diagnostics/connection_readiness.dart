import '../bridge/models.dart';
import 'tunnel_lifecycle.dart';

enum NotificationReadinessState { unknown, notRequired, ready, missing }

class NotificationReadiness {
  const NotificationReadiness(this.state);

  final NotificationReadinessState state;

  bool get ok =>
      state == NotificationReadinessState.notRequired ||
      state == NotificationReadinessState.ready;
  bool get needsSystemSettings => state == NotificationReadinessState.missing;
}

NotificationReadiness notificationReadiness(
  NotificationPermissionView? permission,
) {
  if (permission == null) {
    return const NotificationReadiness(NotificationReadinessState.unknown);
  }
  if (!permission.required) {
    return const NotificationReadiness(NotificationReadinessState.notRequired);
  }
  if (permission.granted) {
    return const NotificationReadiness(NotificationReadinessState.ready);
  }
  return const NotificationReadiness(NotificationReadinessState.missing);
}

enum VpnReadinessState {
  profileRequired,
  ready,
  pending,
  runningHealthy,
  runningUnhealthy,
  error,
}

class VpnReadiness {
  const VpnReadiness(this.state);

  final VpnReadinessState state;

  bool get ok =>
      state == VpnReadinessState.ready ||
      state == VpnReadinessState.runningHealthy;
}

VpnReadiness vpnReadiness({
  required bool hasProfile,
  required TunnelStatusView tunnelStatus,
}) {
  final state = tunnelStatus.lifecycle.state;
  if (state == TunnelLifecycleStateView.running) {
    return VpnReadiness(
      tunnelStatus.runtime.ingressActive == true &&
              tunnelStatus.runtime.controlEndpointActive == true
          ? VpnReadinessState.runningHealthy
          : VpnReadinessState.runningUnhealthy,
    );
  }
  if (isTransientTunnelState(state)) {
    return const VpnReadiness(VpnReadinessState.pending);
  }
  if (state == TunnelLifecycleStateView.failed) {
    return const VpnReadiness(VpnReadinessState.error);
  }
  return VpnReadiness(
    hasProfile ? VpnReadinessState.ready : VpnReadinessState.profileRequired,
  );
}

enum TunnelStartButtonKind {
  profileRequired,
  retry,
  pendingStatus,
  stopping,
  startVpn,
}

enum TunnelSecondaryButtonKind {
  recheckStatus,
  recoverSession,
  cancelStart,
  stop,
}

class TunnelActionState {
  const TunnelActionState({
    required this.state,
    required this.session,
    required this.hasProfile,
    required this.busy,
    this.stopInProgress = false,
    this.failureResolutionInProgress = false,
  });

  final TunnelLifecycleStateView state;
  final TunnelSessionIdentityView session;
  final bool hasProfile;
  final bool busy;
  final bool stopInProgress;
  final bool failureResolutionInProgress;

  bool get isRunning => state == TunnelLifecycleStateView.running;
  bool get isError => state == TunnelLifecycleStateView.failed;
  bool get isPending => isPendingTunnelState(state);
  bool get isStopping => state == TunnelLifecycleStateView.stopping;
  bool get hasCorruptSession => session is CorruptTunnelSessionIdentityView;
  // A failed lifecycle which still carries an exact session cursor is not a
  // retryable, owner-free Start failure. Android uses this shape for retained
  // cleanup ownership (artifactApply.recoveryRequired=true), so only the
  // secondary recovery/recheck action may run until Host settles a successor.
  bool get hasRetainedRecoveryOwner =>
      isError && session is ActiveTunnelSessionIdentityView;

  bool get canStart =>
      !busy &&
      !stopInProgress &&
      hasProfile &&
      !isRunning &&
      !isPending &&
      !isStopping &&
      !hasRetainedRecoveryOwner;

  bool get hasSecondaryAction {
    if (isError) {
      // A failed lifecycle is settled and therefore normally has no active
      // session cursor. It still needs an explicit escape action: exact
      // corruption can be recovered, while an ordinary failed/absent state can
      // only be re-read from the authoritative Host before the user retries.
      return true;
    }
    return session is ActiveTunnelSessionIdentityView &&
        state != TunnelLifecycleStateView.stopped;
  }

  bool get canRunSecondaryAction =>
      !stopInProgress &&
      !failureResolutionInProgress &&
      !isStopping &&
      hasSecondaryAction &&
      (!busy || isRunning || hasCancelableStart || isError);

  bool get hasCancelableStart =>
      isPending && session is ActiveTunnelSessionIdentityView;

  // Stop and Cancel are escape actions. They remain available while unrelated
  // import, export, or refresh work owns the global presentation busy state,
  // but one in-flight Stop command closes the escape lane until it settles.
  bool get canCancelStart => !stopInProgress && hasCancelableStart;

  TunnelStartButtonKind get startButtonKind {
    if (!hasProfile) {
      return TunnelStartButtonKind.profileRequired;
    }
    if (isError) {
      return TunnelStartButtonKind.retry;
    }
    if (isPending) {
      return TunnelStartButtonKind.pendingStatus;
    }
    if (isStopping) {
      return TunnelStartButtonKind.stopping;
    }
    return TunnelStartButtonKind.startVpn;
  }

  TunnelSecondaryButtonKind get secondaryButtonKind {
    if (isError) {
      return hasCorruptSession
          ? TunnelSecondaryButtonKind.recoverSession
          : TunnelSecondaryButtonKind.recheckStatus;
    }
    if (isPending) {
      return TunnelSecondaryButtonKind.cancelStart;
    }
    return TunnelSecondaryButtonKind.stop;
  }
}

class ConnectionReadiness {
  const ConnectionReadiness({
    required this.hasProfile,
    required this.profileSourceName,
    required this.pathCount,
    required this.notification,
    required this.vpn,
    required this.action,
  });

  final bool hasProfile;
  final String profileSourceName;
  final int pathCount;
  final NotificationReadiness notification;
  final VpnReadiness vpn;
  final TunnelActionState action;

  bool get hasPaths => pathCount > 0;
}

ConnectionReadiness connectionReadiness({
  required ProfileView? profile,
  required RuntimeConfigView? runtimeConfig,
  required TunnelStatusView tunnelStatus,
  required NotificationPermissionView? notificationPermission,
  required bool busy,
  bool stopInProgress = false,
  bool failureResolutionInProgress = false,
}) {
  final hasProfile = profile != null;
  return ConnectionReadiness(
    hasProfile: hasProfile,
    profileSourceName: profile?.sourceName ?? '',
    pathCount: runtimeConfig?.availablePaths.length ?? 0,
    notification: notificationReadiness(notificationPermission),
    vpn: vpnReadiness(hasProfile: hasProfile, tunnelStatus: tunnelStatus),
    action: TunnelActionState(
      state: tunnelStatus.lifecycle.state,
      session: tunnelStatus.lifecycle.session,
      hasProfile: hasProfile,
      busy: busy,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
    ),
  );
}
