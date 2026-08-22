import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'tunnel_action_state.dart';

typedef TunnelNotificationPermissionRequester
    = Future<NotificationPermissionView> Function();
typedef TunnelStarter = Future<TunnelStatusView> Function({
  required String profileId,
  required bool smartRouting,
  String? expectedRoutingPolicySha256,
});
typedef TunnelStopper = Future<TunnelStatusView> Function();

class TunnelCommandCoordinator {
  const TunnelCommandCoordinator({
    required TunnelNotificationPermissionRequester
        requestNotificationPermission,
    required TunnelStarter startTunnel,
    required TunnelStopper stopTunnel,
  })  : _requestNotificationPermission = requestNotificationPermission,
        _startTunnel = startTunnel,
        _stopTunnel = stopTunnel;

  final TunnelNotificationPermissionRequester _requestNotificationPermission;
  final TunnelStarter _startTunnel;
  final TunnelStopper _stopTunnel;

  Future<TunnelNotificationPermissionUpdate> requestNotificationPermission({
    required UiOperationState current,
  }) async {
    final permission = await _requestNotificationPermission();
    return tunnelNotificationPermissionUpdate(
      permission: permission,
      current: current,
    );
  }

  Future<TunnelActionStateUpdate> startSavedProfile({
    required ProfileView profile,
    required bool smartRouting,
    required int tabIndexAfterStart,
    String? expectedRoutingPolicySha256,
  }) async {
    final status = await _startTunnel(
      profileId: profile.id,
      smartRouting: smartRouting,
      expectedRoutingPolicySha256: expectedRoutingPolicySha256,
    );
    return tunnelStartActionUpdate(
      status: status,
      tabIndexAfterStart: tabIndexAfterStart,
    );
  }

  Future<TunnelActionStateUpdate> stop() async {
    final status = await _stopTunnel();
    return tunnelStopActionUpdate(status);
  }
}
