import 'package:netpilot/bridge/control_v1_client.dart'
    show ControlV1PlatformSettingsDestination;
import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/diagnostics/platform_settings_coordinator.dart';
import 'package:netpilot/diagnostics/platform_settings_state.dart';

void main() {
  test('opens platform settings and schedules dismissible notice', () async {
    final calls = <String>[];
    var operation = const UiOperationState.idle();
    final coordinator = PlatformSettingsActionCoordinator();

    await coordinator.open(
      action: PlatformSettingsAction.appSettings,
      openSettings: () async {
        calls.add('open');
        return ControlV1PlatformSettingsDestination.general;
      },
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) {
        operation = update.operation;
        calls.add('update:${update.operation.notice?.kind.name}');
      },
      scheduleNoticeDismiss: () => calls.add('dismiss'),
    );

    expect(calls, ['open', 'update:systemSettingsOpened', 'dismiss']);
    expect(operation.notice?.kind, UiMessageKind.systemSettingsOpened);
    expect(operation.error, isNull);
  });

  test('maps platform settings failure to bridge error update', () async {
    final calls = <String>[];
    var operation = const UiOperationState.idle();
    final coordinator = PlatformSettingsActionCoordinator();

    await coordinator.open(
      action: PlatformSettingsAction.batteryOptimization,
      openSettings: () async {
        calls.add('open');
        throw StateError('activity missing');
      },
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) {
        operation = update.operation;
        calls.add('update:${update.operation.error?.kind.name}');
      },
      scheduleNoticeDismiss: () => calls.add('dismiss'),
    );

    expect(calls, ['open', 'update:bridgeError']);
    expect(operation.error?.detail, contains('activity missing'));
    expect(operation.notice, isNull);
  });

  test('success update failure is not rewritten as settings launch failure',
      () async {
    final coordinator = PlatformSettingsActionCoordinator();
    final publicationError = StateError('settings update failed');
    var updateCalls = 0;
    var dismissals = 0;

    await expectLater(
      coordinator.open(
        action: PlatformSettingsAction.appSettings,
        openSettings: () async =>
            ControlV1PlatformSettingsDestination.applicationDetails,
        currentOperation: () => const UiOperationState.idle(),
        isActive: () => true,
        applyUpdate: (_) {
          updateCalls += 1;
          throw publicationError;
        },
        scheduleNoticeDismiss: () => dismissals += 1,
      ),
      throwsA(same(publicationError)),
    );

    expect(updateCalls, 1);
    expect(dismissals, 0);
  });

  test('notice scheduling failure remains a local publication failure',
      () async {
    final coordinator = PlatformSettingsActionCoordinator();
    final publicationError = StateError('notice scheduling failed');
    var updateCalls = 0;

    await expectLater(
      coordinator.open(
        action: PlatformSettingsAction.appSettings,
        openSettings: () async =>
            ControlV1PlatformSettingsDestination.applicationDetails,
        currentOperation: () => const UiOperationState.idle(),
        isActive: () => true,
        applyUpdate: (_) => updateCalls += 1,
        scheduleNoticeDismiss: () => throw publicationError,
      ),
      throwsA(same(publicationError)),
    );

    expect(updateCalls, 1);
  });

  test('does not apply success update after inactive callback', () async {
    final calls = <String>[];
    final coordinator = PlatformSettingsActionCoordinator();

    await coordinator.open(
      action: PlatformSettingsAction.appSettings,
      openSettings: () async {
        calls.add('open');
        return ControlV1PlatformSettingsDestination.general;
      },
      currentOperation: () => const UiOperationState.idle(),
      isActive: () => false,
      applyUpdate: (_) => calls.add('update'),
      scheduleNoticeDismiss: () => calls.add('dismiss'),
    );

    expect(calls, ['open']);
  });

  test('does not apply failure update after inactive callback', () async {
    final calls = <String>[];
    final coordinator = PlatformSettingsActionCoordinator();

    await coordinator.open(
      action: PlatformSettingsAction.appSettings,
      openSettings: () async {
        calls.add('open');
        throw StateError('activity missing');
      },
      currentOperation: () => const UiOperationState.idle(),
      isActive: () => false,
      applyUpdate: (_) => calls.add('update'),
      scheduleNoticeDismiss: () => calls.add('dismiss'),
    );

    expect(calls, ['open']);
  });

  test('newer settings action owns the visible result', () async {
    final appSettings = Completer<ControlV1PlatformSettingsDestination>();
    final batterySettings = Completer<ControlV1PlatformSettingsDestination>();
    var operation = const UiOperationState.idle();
    final coordinator = PlatformSettingsActionCoordinator();

    final older = coordinator.open(
      action: PlatformSettingsAction.appSettings,
      openSettings: () => appSettings.future,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) => operation = update.operation,
      scheduleNoticeDismiss: () {},
    );
    final newer = coordinator.open(
      action: PlatformSettingsAction.batteryOptimization,
      openSettings: () => batterySettings.future,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) => operation = update.operation,
      scheduleNoticeDismiss: () {},
    );

    batterySettings
        .complete(ControlV1PlatformSettingsDestination.batteryOptimization);
    await newer;
    expect(operation.notice?.kind, UiMessageKind.batterySettingsOpened);

    appSettings
        .complete(ControlV1PlatformSettingsDestination.applicationDetails);
    await older;
    expect(operation.notice?.kind, UiMessageKind.batterySettingsOpened);
  });

  test('older settings failure cannot replace newer success', () async {
    final appSettings = Completer<ControlV1PlatformSettingsDestination>();
    final batterySettings = Completer<ControlV1PlatformSettingsDestination>();
    var operation = const UiOperationState.idle();
    final coordinator = PlatformSettingsActionCoordinator();

    final older = coordinator.open(
      action: PlatformSettingsAction.appSettings,
      openSettings: () => appSettings.future,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) => operation = update.operation,
      scheduleNoticeDismiss: () {},
    );
    final newer = coordinator.open(
      action: PlatformSettingsAction.batteryOptimization,
      openSettings: () => batterySettings.future,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) => operation = update.operation,
      scheduleNoticeDismiss: () {},
    );

    batterySettings
        .complete(ControlV1PlatformSettingsDestination.batteryOptimization);
    await newer;
    appSettings.completeError(StateError('stale activity failure'));
    await older;

    expect(operation.notice?.kind, UiMessageKind.batterySettingsOpened);
    expect(operation.error, isNull);
  });

  test('late settings success cannot overwrite a newer operation', () async {
    final settings = Completer<ControlV1PlatformSettingsDestination>();
    var operation = const UiOperationState.idle();
    var updates = 0;
    var dismissals = 0;
    final coordinator = PlatformSettingsActionCoordinator();

    final pending = coordinator.open(
      action: PlatformSettingsAction.appSettings,
      openSettings: () => settings.future,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) {
        operation = update.operation;
        updates += 1;
      },
      scheduleNoticeDismiss: () => dismissals += 1,
    );

    operation = operation.showNotice(UiMessage.text('newer operation'));
    settings.complete(ControlV1PlatformSettingsDestination.general);
    await pending;

    expect(operation.notice?.kind, UiMessageKind.rawText);
    expect(operation.notice?.detail, 'newer operation');
    expect(operation.error, isNull);
    expect(updates, 0);
    expect(dismissals, 0);
  });

  test('late settings failure cannot overwrite a newer operation', () async {
    final settings = Completer<ControlV1PlatformSettingsDestination>();
    var operation = const UiOperationState.idle();
    var updates = 0;
    final coordinator = PlatformSettingsActionCoordinator();

    final pending = coordinator.open(
      action: PlatformSettingsAction.appSettings,
      openSettings: () => settings.future,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) {
        operation = update.operation;
        updates += 1;
      },
      scheduleNoticeDismiss: () {},
    );

    operation = operation.showNotice(UiMessage.text('newer operation'));
    settings.completeError(StateError('stale settings failure'));
    await pending;

    expect(operation.notice?.kind, UiMessageKind.rawText);
    expect(operation.notice?.detail, 'newer operation');
    expect(operation.error, isNull);
    expect(updates, 0);
  });
}
