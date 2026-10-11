import '../app_operation_state.dart';
import '../bridge/control_v1_client.dart'
    show ControlV1PlatformSettingsDestination;

enum PlatformSettingsAction {
  appSettings(ControlV1PlatformSettingsDestination.applicationDetails),
  batteryOptimization(ControlV1PlatformSettingsDestination.batteryOptimization);

  const PlatformSettingsAction(this.destination);
  final ControlV1PlatformSettingsDestination destination;
}

class PlatformSettingsUiUpdate {
  const PlatformSettingsUiUpdate({
    required this.operation,
    this.dismissNotice = false,
  });

  final UiOperationState operation;
  final bool dismissNotice;
}

PlatformSettingsUiUpdate platformSettingsOpenedUpdate({
  required UiOperationState current,
  required PlatformSettingsAction action,
  required ControlV1PlatformSettingsDestination destination,
}) {
  return PlatformSettingsUiUpdate(
    operation: current.showNotice(
      UiMessage(switch (destination) {
        ControlV1PlatformSettingsDestination.batteryOptimization =>
          UiMessageKind.batterySettingsOpened,
        ControlV1PlatformSettingsDestination.applicationDetails =>
          action == PlatformSettingsAction.batteryOptimization
              ? UiMessageKind.appDetailsBatterySettingsOpened
              : UiMessageKind.appDetailsSettingsOpened,
        ControlV1PlatformSettingsDestination.general =>
          action == PlatformSettingsAction.batteryOptimization
              ? UiMessageKind.systemBatterySettingsOpened
              : UiMessageKind.systemSettingsOpened,
      }),
    ),
    dismissNotice: true,
  );
}

PlatformSettingsUiUpdate platformSettingsFailedUpdate({
  required UiOperationState current,
  required Object error,
}) {
  return PlatformSettingsUiUpdate(
    operation: current.showBridgeError(error),
  );
}
