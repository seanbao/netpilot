import '../app_operation_state.dart';
import '../bridge/control_v1_client.dart'
    show ControlV1PlatformSettingsDestination;
import 'platform_settings_state.dart';

typedef PlatformSettingsOpener = Future<ControlV1PlatformSettingsDestination>
    Function();
typedef PlatformSettingsOperationProvider = UiOperationState Function();
typedef PlatformSettingsActiveProvider = bool Function();
typedef PlatformSettingsUpdateApplier = void Function(
  PlatformSettingsUiUpdate update,
);

class PlatformSettingsActionCoordinator {
  int _resultGeneration = 0;

  Future<void> open({
    required PlatformSettingsAction action,
    required PlatformSettingsOpener openSettings,
    required PlatformSettingsOperationProvider currentOperation,
    required PlatformSettingsActiveProvider isActive,
    required PlatformSettingsUpdateApplier applyUpdate,
    required void Function() scheduleNoticeDismiss,
  }) async {
    final resultGeneration = ++_resultGeneration;
    final operationOwner = currentOperation();
    final ControlV1PlatformSettingsDestination destination;
    try {
      destination = await openSettings();
    } catch (error) {
      if (!isActive() ||
          resultGeneration != _resultGeneration ||
          !identical(currentOperation(), operationOwner)) {
        return;
      }
      applyUpdate(
        platformSettingsFailedUpdate(
          current: operationOwner,
          error: error,
        ),
      );
      return;
    }
    if (!isActive() ||
        resultGeneration != _resultGeneration ||
        !identical(currentOperation(), operationOwner)) {
      return;
    }
    final update = platformSettingsOpenedUpdate(
      current: operationOwner,
      action: action,
      destination: destination,
    );
    applyUpdate(update);
    if (update.dismissNotice) {
      scheduleNoticeDismiss();
    }
  }
}
