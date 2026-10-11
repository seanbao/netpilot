import 'package:netpilot/bridge/control_v1_client.dart'
    show ControlV1PlatformSettingsDestination;
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/diagnostics/platform_settings_state.dart';

void main() {
  test('opened update maps app settings and battery settings notices', () {
    final appSettings = platformSettingsOpenedUpdate(
      current: const UiOperationState.idle(),
      action: PlatformSettingsAction.appSettings,
      destination: ControlV1PlatformSettingsDestination.general,
    );
    final battery = platformSettingsOpenedUpdate(
      current: const UiOperationState.idle(),
      action: PlatformSettingsAction.batteryOptimization,
      destination: ControlV1PlatformSettingsDestination.batteryOptimization,
    );

    expect(
        appSettings.operation.notice?.kind, UiMessageKind.systemSettingsOpened);
    expect(appSettings.dismissNotice, isTrue);
    expect(battery.operation.notice?.kind, UiMessageKind.batterySettingsOpened);
    expect(battery.dismissNotice, isTrue);
  });

  test('failed update preserves platform errors as bridge errors', () {
    final update = platformSettingsFailedUpdate(
      current: const UiOperationState.idle(),
      error: StateError('activity missing'),
    );

    expect(update.operation.error?.kind, UiMessageKind.bridgeError);
    expect(update.operation.error?.detail, contains('activity missing'));
    expect(update.operation.notice, isNull);
    expect(update.dismissNotice, isFalse);
  });
}
