import '../bridge/models.dart';
import 'status_classifier.dart';

enum RuntimeAttentionTone { normal, severe }

enum RuntimeAttentionIconKind { warning, error }

enum RuntimeAttentionActionKind {
  none,
  startRequestNotDelivered,
  waitingSystemVpnConfirmation,
  vpnCoreStartTimeout,
  vpnPermissionDenied,
  runningWithoutTun,
  runningWithoutCore,
  runningDataPlaneUnverified,
  pathProbeAllFailed,
  pathProbePartialFailure,
  ready,
  stopped,
  error,
  statusMessage,
}

class RuntimeAttentionAction {
  const RuntimeAttentionAction({
    required this.kind,
    this.message = '',
  });

  final RuntimeAttentionActionKind kind;
  final String message;

  bool get hasText => kind != RuntimeAttentionActionKind.none;
}

class RuntimeAttentionModel {
  const RuntimeAttentionModel({
    required this.state,
    required this.tone,
    required this.icon,
    required this.action,
    required this.showExportAction,
    required this.showBatterySettingsAction,
  });

  final String state;
  final RuntimeAttentionTone tone;
  final RuntimeAttentionIconKind icon;
  final RuntimeAttentionAction action;
  final bool showExportAction;
  final bool showBatterySettingsAction;

  bool get isSevere => tone == RuntimeAttentionTone.severe;
}

RuntimeAttentionModel runtimeAttentionModel({
  required String state,
  required TunnelStatusView status,
  required HostDiagnosticsView? hostDiagnostics,
  bool exportDiagnosticsAvailable = false,
  bool batterySettingsAvailable = false,
}) {
  final severe = runtimeStatusIsSevere(state);
  final batteryOptimization = hostDiagnostics?.android?.batteryOptimization;
  return RuntimeAttentionModel(
    state: state,
    tone: severe ? RuntimeAttentionTone.severe : RuntimeAttentionTone.normal,
    icon: severe
        ? RuntimeAttentionIconKind.error
        : RuntimeAttentionIconKind.warning,
    action: runtimeAttentionAction(
      state,
      message: status.lifecycle.message,
    ),
    showExportAction: exportDiagnosticsAvailable,
    showBatterySettingsAction: severe &&
        batterySettingsAvailable &&
        batteryOptimization == AndroidBatteryOptimizationStateView.notExempt,
  );
}

RuntimeAttentionAction runtimeAttentionAction(
  String state, {
  String message = '',
}) {
  final kind = switch (state) {
    'start_request_not_delivered' =>
      RuntimeAttentionActionKind.startRequestNotDelivered,
    'waiting_system_vpn_confirmation' =>
      RuntimeAttentionActionKind.waitingSystemVpnConfirmation,
    'vpn_core_start_timeout' => RuntimeAttentionActionKind.vpnCoreStartTimeout,
    'vpn_permission_denied' => RuntimeAttentionActionKind.vpnPermissionDenied,
    'running_without_tun' => RuntimeAttentionActionKind.runningWithoutTun,
    'running_without_core' => RuntimeAttentionActionKind.runningWithoutCore,
    'running_data_plane_unverified' =>
      RuntimeAttentionActionKind.runningDataPlaneUnverified,
    'path_probe_all_failed' => RuntimeAttentionActionKind.pathProbeAllFailed,
    'path_probe_partial_failure' =>
      RuntimeAttentionActionKind.pathProbePartialFailure,
    'ready' => RuntimeAttentionActionKind.ready,
    'stopped' => RuntimeAttentionActionKind.stopped,
    'error' => RuntimeAttentionActionKind.error,
    _ => message.isNotEmpty
        ? RuntimeAttentionActionKind.statusMessage
        : RuntimeAttentionActionKind.none,
  };
  return RuntimeAttentionAction(kind: kind, message: message);
}
