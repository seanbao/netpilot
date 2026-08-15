import '../app_operation_state.dart';

enum PlatformSettingsAction {
  appSettings,
  batteryOptimization,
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
}) {
  return PlatformSettingsUiUpdate(
    operation: current.showNotice(
      UiMessage(_platformSettingsOpenedMessage(action)),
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

UiMessageKind _platformSettingsOpenedMessage(PlatformSettingsAction action) {
  switch (action) {
    case PlatformSettingsAction.appSettings:
      return UiMessageKind.systemSettingsOpened;
    case PlatformSettingsAction.batteryOptimization:
      return UiMessageKind.batterySettingsOpened;
  }
}
