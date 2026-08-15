import '../app_operation_state.dart';
import 'platform_settings_state.dart';

typedef PlatformSettingsOpener = Future<void> Function();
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
    try {
      await openSettings();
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
    );
    applyUpdate(update);
    if (update.dismissNotice) {
      scheduleNoticeDismiss();
    }
  }
}
