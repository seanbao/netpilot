import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/imported_rules_toggle_state.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('start update applies optimistic value and busy phase', () {
    final update = importedRulesToggleStartUpdate(
      requestedValue: false,
      current: const UiOperationState.idle(),
    );

    expect(update.smartRouting, isFalse);
    expect(update.operation.busy, isTrue);
    expect(update.operation.busyPhase, 'smart_routing');
    expect(update.runtimeMutation, isNull);
  });

  test('success update uses core value and runtime mutation state', () {
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      message: 'VPN running',
    );
    final update = importedRulesToggleSuccessUpdate(
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
      result: RuntimeReloadView(
        smartRouting: true,
        reloadAttempted: true,
        reloadApplied: true,
        reloadReason: 'reload applied',
      ),
      tunnelStatus: status,
    );

    expect(update.smartRouting, isTrue);
    expect(update.operation.busy, isTrue);
    expect(update.runtimeMutation?.notice?.kind, UiMessageKind.routingReloaded);
    expect(update.runtimeMutation?.tunnelAction?.status, same(status));
    expect(update.shouldDismissNotice, isTrue);
  });

  test('preserved operation strips stale messages but keeps Host authority',
      () {
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.stopped,
      message: 'VPN stopped',
    );
    final current = const UiOperationState.idle()
        .begin(busyPhase: 'newer_operation')
        .showNotice(UiMessage.text('newer operation'));
    final result = importedRulesToggleSuccessUpdate(
      current: const UiOperationState.idle().begin(
        busyPhase: 'smart_routing',
      ),
      result: RuntimeReloadView(
        smartRouting: false,
        reloadAttempted: true,
        reloadApplied: true,
        reloadReason: 'reload applied',
      ),
      tunnelStatus: status,
    );

    final update = importedRulesTogglePreserveOperationUpdate(
      result: result,
      current: current,
    );

    expect(update.smartRouting, isFalse);
    expect(update.operation, same(current));
    expect(update.runtimeMutation?.notice, isNull);
    expect(update.runtimeMutation?.tunnelAction?.status, same(status));
    expect(update.shouldDismissNotice, isFalse);
  });

  test('failure update restores previous value and exposes bridge error', () {
    final update = importedRulesToggleFailureUpdate(
      previousValue: true,
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
      error: StateError('reload failed'),
    );

    expect(update.smartRouting, isTrue);
    expect(update.operation.error?.kind, UiMessageKind.bridgeError);
    expect(update.operation.error?.detail, contains('reload failed'));
  });

  test('uncertain update keeps requested value for exact recovery', () {
    final update = importedRulesToggleUncertainUpdate(
      requestedValue: false,
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
      error: StateError('outcome uncertain'),
    );

    expect(update.smartRouting, isFalse);
    expect(update.operation.busy, isTrue);
    expect(update.operation.error?.kind, UiMessageKind.bridgeError);
    expect(update.operation.error?.detail, contains('outcome uncertain'));
  });

  test('finished update clears busy without changing current value', () {
    final update = importedRulesToggleFinishedUpdate(
      currentValue: false,
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
    );

    expect(update.smartRouting, isFalse);
    expect(update.operation.busy, isFalse);
    expect(update.operation.busyPhase, isEmpty);
  });
}
