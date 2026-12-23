import '../bridge/gen/netpilot/v1/common.pbenum.dart' as common;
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
  bool desktopHost = false,
  required bool hasProfile,
  required TunnelStatusView tunnelStatus,
}) {
  final state = tunnelStatus.lifecycle.state;
  if (state == TunnelLifecycleStateView.running) {
    final engineReady =
        tunnelStatus.runtime.proxyEngineActive(desktopHost: desktopHost);
    return VpnReadiness(
      tunnelStatus.runtime.ingressActive == true && engineReady == true
          ? VpnReadinessState.runningHealthy
          : VpnReadinessState.runningUnhealthy,
    );
  }
  if (tunnelStatus.preparingStart != null || isTransientTunnelState(state)) {
    return const VpnReadiness(VpnReadinessState.pending);
  }
  if (state == TunnelLifecycleStateView.failed) {
    return const VpnReadiness(VpnReadinessState.error);
  }
  return VpnReadiness(
    hasProfile ? VpnReadinessState.ready : VpnReadinessState.profileRequired,
  );
}

/// Durable Stop history proves an unresolved outcome. Showing live progress
/// requires a local request or a timestamped transition from the runtime read.
bool tunnelStopAwaitingReconciliation(
  TunnelStatusView status, {
  bool stopInProgress = false,
}) {
  if (stopInProgress ||
      status.lifecycle.state != TunnelLifecycleStateView.stopping) {
    return false;
  }
  final transition = status.runtime.transition;
  final startedAt = transition.startedAt;
  final observedAt = status.runtime.observedAt;
  final liveStopObserved =
      transition.phase == TunnelTransitionPhaseView.stoppingRuntime &&
          startedAt != null &&
          startedAt > 0 &&
          observedAt != null &&
          observedAt >= startedAt;
  return !liveStopObserved;
}

enum StartNetworkIssue {
  unavailable,
  unvalidated,
  dns,
  blocked,
  monitoring,
  providers
}

extension TunnelStartObservation on TunnelStatusView {
  // A completed start failure can leave a fully stopped tunnel. It is
  // safe to offer the normal Start action but this is not a current
  // verdict about connectivity, the profile or any candidate path.
  StartNetworkIssue? get lastStartNetworkIssue {
    // Android can keep its service alive for cleanup after the VPN stops.
    // Only present the failure once traffic ingress is confirmed inactive.
    final apply = lifecycle.artifactApply;
    if (lifecycle.state != TunnelLifecycleStateView.stopped ||
        preparingStart != null ||
        apply.state != TunnelArtifactApplyStateView.failed ||
        apply.recoveryRequired ||
        runtime.ingressActive != false) {
      return null;
    }
    final failure = lifecycle.failure;
    if (failure == null ||
        failure.origin != common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST.value ||
        failure.code != common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION.value ||
        failure.retryable ||
        apply.failure != failure) {
      return null;
    }
    if (failure.metadata.containsKey('vpn_start_config')) {
      return !applyPredatesCatalog &&
              failure.metadata['vpn_start_config'] == 'PROVIDERS_UNAVAILABLE' &&
              !failure.metadata.containsKey('vpn_start_network')
          ? StartNetworkIssue.providers
          : null;
    }
    return switch (failure.metadata['vpn_start_network']) {
      'UNVALIDATED' || 'NO_INTERNET' => StartNetworkIssue.unvalidated,
      'DNS_MISSING' => StartNetworkIssue.dns,
      'BLOCKED' || 'SUSPENDED' => StartNetworkIssue.blocked,
      'CALLBACK_UNAVAILABLE' ||
      'REGISTRATION_FAILED' =>
        StartNetworkIssue.monitoring,
      'AWAITING_NETWORK' ||
      'AWAITING_CAPABILITIES' ||
      'AWAITING_LINK_PROPERTIES' ||
      'REPLACED_AWAITING_METADATA' ||
      'LOST' ||
      'LINK_ADDRESSES_MISSING' ||
      'VPN_TRANSPORT' =>
        StartNetworkIssue.unavailable,
      _ => null,
    };
  }

  // Only an event published with this observation describes a live start.
  String? get currentStartStage {
    if (lifecycle.state != TunnelLifecycleStateView.starting) return null;
    final event = runtime.events.lastOrNull;
    if (event == null ||
        event.observedAt != runtime.observedAt ||
        event.kind != TunnelRuntimeEventKindView.lifecycleChanged ||
        event.lifecycleState != TunnelLifecycleStateView.starting) {
      return null;
    }
    return event.detail;
  }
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
  stopRecovery,
  cancelStart,
  stop,
}

class TunnelActionState {
  const TunnelActionState({
    required this.status,
    required this.hasProfile,
    required this.busy,
    this.startInProgress = false,
    this.canCancelLocalTunnelStart = false,
    this.stopInProgress = false,
    this.failureResolutionInProgress = false,
  });

  final TunnelStatusView status;
  TunnelLifecycleStateView get state => status.lifecycle.state;
  TunnelSessionIdentityView get session => status.lifecycle.session;
  bool get stopAwaitingConfirmation =>
      tunnelStopAwaitingReconciliation(status, stopInProgress: stopInProgress);
  final bool hasProfile;
  final bool busy;
  final bool startInProgress;
  final bool canCancelLocalTunnelStart;
  TunnelPreparingStartView? get preparingStart => status.preparingStart;
  final bool stopInProgress;
  final bool failureResolutionInProgress;

  bool get isRunning => state == TunnelLifecycleStateView.running;
  bool get isError => state == TunnelLifecycleStateView.failed;
  bool get isPending => isPendingTunnelState(state);
  bool get isStopping => state == TunnelLifecycleStateView.stopping;
  bool get hasCorruptSession => session is CorruptTunnelSessionIdentityView;
  // Host preparation carries a durable command receipt. The local permission
  // wait has a separate cancel capability owned by the current UI intent.
  bool get hasPreparingStart =>
      state == TunnelLifecycleStateView.stopped && preparingStart != null;

  bool get isPreparingStart =>
      hasPreparingStart ||
      canCancelLocalTunnelStart ||
      startInProgress &&
          hasProfile &&
          state == TunnelLifecycleStateView.stopped &&
          !stopInProgress &&
          !hasCorruptSession;
  // A failed lifecycle which still carries an exact session cursor is not a
  // retryable, owner-free Start failure. Android uses this shape for retained
  // cleanup ownership (artifactApply.recoveryRequired=true), so only the
  // explicitly confirmed Stop may run until Host settles a successor.
  bool get hasRetainedRecoveryOwner =>
      isError && session is ActiveTunnelSessionIdentityView;

  bool get canStart =>
      !busy &&
      !stopInProgress &&
      hasProfile &&
      !startInProgress &&
      !hasPreparingStart &&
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
    return hasPreparingStart ||
        canCancelLocalTunnelStart ||
        session is ActiveTunnelSessionIdentityView &&
            state != TunnelLifecycleStateView.stopped;
  }

  bool get canRunSecondaryAction =>
      !stopInProgress &&
      !failureResolutionInProgress &&
      !isStopping &&
      hasSecondaryAction &&
      (!busy || isRunning || hasCancelableStart || isError);

  bool get hasCancelableStart =>
      hasPreparingStart ||
      canCancelLocalTunnelStart ||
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
    if (isPending || isPreparingStart) {
      return TunnelStartButtonKind.pendingStatus;
    }
    if (isStopping) {
      return TunnelStartButtonKind.stopping;
    }
    return status.lastStartNetworkIssue == null
        ? TunnelStartButtonKind.startVpn
        : TunnelStartButtonKind.retry;
  }

  TunnelSecondaryButtonKind get secondaryButtonKind {
    if (canCancelLocalTunnelStart) {
      return TunnelSecondaryButtonKind.cancelStart;
    }
    if (isError) {
      if (hasCorruptSession) {
        return TunnelSecondaryButtonKind.recoverSession;
      }
      return hasRetainedRecoveryOwner
          ? TunnelSecondaryButtonKind.stopRecovery
          : TunnelSecondaryButtonKind.recheckStatus;
    }
    if (hasCancelableStart) {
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
  bool desktopHost = false,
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
    vpn: vpnReadiness(
        desktopHost: desktopHost,
        hasProfile: hasProfile,
        tunnelStatus: tunnelStatus),
    action: TunnelActionState(
      status: tunnelStatus,
      hasProfile: hasProfile,
      busy: busy,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
    ),
  );
}
