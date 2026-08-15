import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'tunnel_action_state.dart';

typedef TunnelStartTimeoutStopper = Future<TunnelStatusView> Function();
typedef TunnelStartTimeoutStatusLoader = Future<TunnelStatusView> Function();
typedef TunnelStartTimeoutStatusReader = TunnelStatusView Function();
typedef TunnelStartTimeoutOperationReader = UiOperationState Function();
typedef TunnelStartTimeoutOperationApplier = void Function(
  UiOperationState operation,
);
typedef TunnelStartTimeoutStatusApplier = void Function(
  TunnelActionStateUpdate update,
);

class TunnelStartTimeoutCoordinator {
  bool _inProgress = false;

  bool get inProgress => _inProgress;

  Future<void> handle({
    required bool Function() isActive,
    required void Function() stopPolling,
    required TunnelStartTimeoutStopper stopTunnel,
    required TunnelStartTimeoutStatusLoader loadStatus,
    required TunnelStartTimeoutStatusReader currentStatus,
    required void Function() resumePolling,
    required TunnelStartTimeoutOperationReader currentOperation,
    required TunnelStartTimeoutOperationApplier applyOperation,
    required TunnelStartTimeoutStatusApplier applyStatusUpdate,
    required UiMessage timeoutMessage,
  }) async {
    if (_inProgress) {
      return;
    }
    _inProgress = true;
    try {
      stopPolling();
      if (isActive()) {
        applyOperation(
          currentOperation().showError(
            timeoutMessage,
          ),
        );
      }
      late final TunnelStatusView stoppedStatus;
      try {
        stoppedStatus = await stopTunnel();
      } catch (_) {
        if (!isActive()) {
          return;
        }
        final statusOwner = currentStatus();
        late final TunnelStatusView recoveredStatus;
        try {
          recoveredStatus = await loadStatus();
        } catch (_) {
          if (isActive()) {
            resumePolling();
          }
          return;
        }
        if (!isActive()) {
          return;
        }
        if (!identical(currentStatus(), statusOwner)) {
          resumePolling();
          return;
        }
        applyStatusUpdate(tunnelStatusRefreshUpdate(recoveredStatus));
        return;
      }
      if (!isActive()) {
        return;
      }
      applyStatusUpdate(tunnelStatusRefreshUpdate(stoppedStatus));
    } finally {
      _inProgress = false;
    }
  }
}
