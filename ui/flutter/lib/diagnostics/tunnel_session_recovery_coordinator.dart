import '../bridge/models.dart';

typedef TunnelSessionRecoveryConfirmer = Future<bool> Function();
typedef TunnelSessionRecoverer = Future<void> Function(
  CorruptTunnelSnapshotView expectedCorruptSnapshot,
);
typedef TunnelSessionStatusLoader = Future<TunnelStatusView> Function();
typedef TunnelSessionStatusProvider = TunnelStatusView Function();
typedef TunnelSessionRecoveryActiveChecker = bool Function();
typedef TunnelSessionRecoveryStatusApplier = void Function(
  TunnelStatusView status,
);

/// Exact corrupt snapshot authorized by one asynchronous recovery confirmation.
final class TunnelSessionRecoveryOwner {
  const TunnelSessionRecoveryOwner._(this.snapshot);

  final CorruptTunnelSnapshotView snapshot;

  static TunnelSessionRecoveryOwner? capture(TunnelStatusView status) {
    final lifecycle = status.lifecycle;
    final session = lifecycle.session;
    if (lifecycle.state != TunnelLifecycleStateView.failed ||
        session is! CorruptTunnelSessionIdentityView) {
      return null;
    }
    return TunnelSessionRecoveryOwner._(session.snapshot);
  }

  bool matches(TunnelStatusView status) {
    final lifecycle = status.lifecycle;
    final session = lifecycle.session;
    return lifecycle.state == TunnelLifecycleStateView.failed &&
        session is CorruptTunnelSessionIdentityView &&
        session.snapshot == snapshot;
  }
}

class TunnelSessionRecoveryCoordinator {
  const TunnelSessionRecoveryCoordinator();

  Future<bool> recoverIfRequired({
    required TunnelStatusView current,
    required TunnelSessionStatusProvider currentStatus,
    required TunnelSessionRecoveryConfirmer confirm,
    required TunnelSessionRecoverer recover,
    required TunnelSessionStatusLoader loadStatus,
    required TunnelSessionRecoveryActiveChecker isActive,
    required TunnelSessionRecoveryStatusApplier applyStatus,
  }) async {
    if (current.lifecycle.session is! CorruptTunnelSessionIdentityView) {
      return true;
    }
    final owner = TunnelSessionRecoveryOwner.capture(current);
    if (owner == null) {
      throw StateError(
        'corrupt tunnel session recovery omitted its failed owner',
      );
    }
    if (!await confirm() || !isActive()) {
      return false;
    }
    final statusOwner = currentStatus();
    if (!owner.matches(statusOwner)) {
      return false;
    }
    await recover(owner.snapshot);
    if (!isActive() || !identical(currentStatus(), statusOwner)) {
      return false;
    }
    final status = await loadStatus();
    if (!isActive() || !identical(currentStatus(), statusOwner)) {
      return false;
    }
    if (status.lifecycle.state != TunnelLifecycleStateView.stopped ||
        status.lifecycle.session is! AbsentTunnelSessionIdentityView) {
      throw StateError(
        'tunnel session recovery did not settle in stopped state',
      );
    }
    applyStatus(status);
    return true;
  }
}
