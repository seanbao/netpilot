import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/host_control_coordinator.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/imported_rules_toggle_coordinator.dart';
import 'package:netpilot/rules/imported_rules_toggle_state.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('applies imported rules without status refresh when no reload attempted',
      () async {
    final calls = <String>[];
    final coordinator = _coordinator(
      calls: calls,
      reload: _reload(
        smartRouting: true,
        reloadAttempted: false,
        reloadApplied: false,
      ),
    );

    final update = await coordinator.apply(
      requestedValue: true,
      previousValue: false,
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
    );

    expect(calls, ['applyImportedRules:true']);
    expect(update.smartRouting, isTrue);
    expect(update.operation.busy, isTrue);
    expect(update.runtimeMutation?.notice, isNull);
    expect(update.runtimeMutation?.tunnelAction, isNull);
  });

  test('refreshes tunnel status when imported rules reload was attempted',
      () async {
    final calls = <String>[];
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      message: 'VPN running',
    );
    final coordinator = _coordinator(
      calls: calls,
      reload: _reload(
        smartRouting: false,
        reloadAttempted: true,
        reloadApplied: true,
      ),
      tunnelStatus: status,
    );

    final update = await coordinator.apply(
      requestedValue: false,
      previousValue: true,
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
    );

    expect(calls, ['applyImportedRules:false', 'tunnelStatus']);
    expect(update.smartRouting, isFalse);
    expect(update.runtimeMutation?.notice?.kind, UiMessageKind.routingReloaded);
    expect(update.runtimeMutation?.tunnelAction?.status, same(status));
    expect(update.shouldDismissNotice, isTrue);
  });

  test('uses committed tunnel authority without a secondary status read',
      () async {
    final calls = <String>[];
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      message: 'VPN running',
    );
    final coordinator = _coordinator(
      calls: calls,
      reload: _reload(
        smartRouting: false,
        reloadAttempted: true,
        reloadApplied: true,
        tunnelStatus: status,
      ),
      tunnelStatusError: StateError('must not refresh'),
    );

    final update = await coordinator.apply(
      requestedValue: false,
      previousValue: true,
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
    );

    expect(calls, ['applyImportedRules:false']);
    expect(update.smartRouting, isFalse);
    expect(update.runtimeMutation?.notice?.kind, UiMessageKind.routingReloaded);
    expect(update.runtimeMutation?.tunnelAction?.status, same(status));
  });

  test('maps imported rules apply failure to rollback update', () async {
    final calls = <String>[];
    final error = StateError('apply failed');
    final coordinator = _coordinator(
      calls: calls,
      applyError: error,
    );

    final update = await coordinator.apply(
      requestedValue: false,
      previousValue: true,
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
    );

    expect(calls, ['applyImportedRules:false']);
    expect(update.smartRouting, isTrue);
    expect(update.operation.error?.kind, UiMessageKind.bridgeError);
    expect(update.operation.error?.detail, contains('apply failed'));
    expect(update.runtimeMutation, isNull);
  });

  test('does not roll back a committed update when status refresh fails',
      () async {
    final calls = <String>[];
    final error = StateError('status failed');
    final coordinator = _coordinator(
      calls: calls,
      reload: _reload(
        smartRouting: false,
        reloadAttempted: true,
        reloadApplied: true,
      ),
      tunnelStatusError: error,
    );

    final update = await coordinator.apply(
      requestedValue: false,
      previousValue: true,
      current: const UiOperationState.idle().begin(busyPhase: 'smart_routing'),
    );

    expect(calls, ['applyImportedRules:false', 'tunnelStatus']);
    expect(update.smartRouting, isFalse);
    expect(update.operation.error, isNull);
    expect(update.runtimeMutation?.notice?.kind, UiMessageKind.routingReloaded);
    expect(update.runtimeMutation?.tunnelAction, isNull);
  });

  test('preserves an uncertain value and retries the exact pending outcome',
      () async {
    final calls = <String>[];
    var attempt = 0;
    final handle = _tunnelPreferencesHandle();
    final coordinator = ImportedRulesToggleCoordinator(
      applyImportedRules: (smartRouting) async {
        calls.add('applyImportedRules:$smartRouting');
        if (attempt++ == 0) {
          throw HostControlCommandTimeoutException(
            handle: handle,
            message: 'outcome uncertain',
          );
        }
        return _reload(
          smartRouting: smartRouting,
          reloadAttempted: true,
          reloadApplied: true,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
            message: 'VPN running',
          ),
        );
      },
      loadTunnelStatus: () async {
        calls.add('tunnelStatus');
        return TunnelStatusView.stopped();
      },
    );
    final current =
        const UiOperationState.idle().begin(busyPhase: 'smart_routing');

    final uncertain = await coordinator.apply(
      requestedValue: false,
      previousValue: true,
      current: current,
    );

    expect(uncertain.smartRouting, isFalse);
    expect(uncertain.operation.error?.detail, contains('outcome uncertain'));
    expect(coordinator.hasPendingOutcome, isTrue);

    final recovered = await coordinator.apply(
      requestedValue: false,
      previousValue: false,
      current: uncertain.operation,
    );

    expect(calls, [
      'applyImportedRules:false',
      'applyImportedRules:false',
    ]);
    expect(recovered.smartRouting, isFalse);
    expect(
        recovered.runtimeMutation?.notice?.kind, UiMessageKind.routingReloaded);
    expect(coordinator.hasPendingOutcome, isFalse);
  });

  test('action coordinator skips unchanged smart routing value', () async {
    final calls = <String>[];
    final snapshots = <String>[];
    var smartRouting = true;
    var operation = const UiOperationState.idle();
    final action = ImportedRulesToggleActionCoordinator(
      toggle: _coordinator(calls: calls),
    );

    await action.setSmartRouting(
      requestedValue: true,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) {
        smartRouting = update.smartRouting;
        operation = update.operation;
        snapshots.add('unexpected');
      },
      scheduleNoticeDismiss: () => snapshots.add('dismiss'),
    );

    expect(calls, isEmpty);
    expect(snapshots, isEmpty);
    expect(smartRouting, isTrue);
  });

  test('action coordinator runs optimistic update, apply, notice, and finish',
      () async {
    final calls = <String>[];
    final snapshots = <String>[];
    var smartRouting = true;
    var operation = const UiOperationState.idle();
    final action = ImportedRulesToggleActionCoordinator(
      toggle: _coordinator(
        calls: calls,
        reload: _reload(
          smartRouting: false,
          reloadAttempted: true,
          reloadApplied: true,
        ),
        tunnelStatus: tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          message: 'VPN running',
        ),
      ),
    );

    await action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) {
        smartRouting = update.smartRouting;
        operation = update.operation;
        final runtimeMutation = update.runtimeMutation;
        if (runtimeMutation?.notice != null) {
          operation = operation.showNotice(runtimeMutation!.notice!);
        }
        snapshots.add(
          '${update.smartRouting}:${operation.busy}:'
          '${update.runtimeMutation != null}:${operation.notice?.kind.name}',
        );
      },
      scheduleNoticeDismiss: () => snapshots.add('dismiss'),
    );

    expect(calls, ['applyImportedRules:false', 'tunnelStatus']);
    expect(smartRouting, isFalse);
    expect(operation.busy, isFalse);
    expect(snapshots, [
      'false:true:false:null',
      'false:true:true:routingReloaded',
      'dismiss',
      'false:false:false:routingReloaded',
    ]);
  });

  test('overlapping action intents settle to the latest requested value',
      () async {
    final calls = <String>[];
    final disabled = Completer<RuntimeReloadView>();
    final enabled = Completer<RuntimeReloadView>();
    var smartRouting = true;
    var operation = const UiOperationState.idle();
    final action = ImportedRulesToggleActionCoordinator(
      toggle: ImportedRulesToggleCoordinator(
        applyImportedRules: (value) {
          calls.add('applyImportedRules:$value');
          return value ? enabled.future : disabled.future;
        },
        loadTunnelStatus: () async => TunnelStatusView.stopped(),
      ),
    );

    void applyUpdate(ImportedRulesToggleUiUpdate update) {
      smartRouting = update.smartRouting;
      operation = update.operation;
    }

    final disable = action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: applyUpdate,
      scheduleNoticeDismiss: () {},
    );
    final enable = action.setSmartRouting(
      requestedValue: true,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: applyUpdate,
      scheduleNoticeDismiss: () {},
    );

    enabled.complete(
      _reload(
        smartRouting: true,
        reloadAttempted: false,
        reloadApplied: false,
      ),
    );
    await pumpEventQueue();
    disabled.complete(
      _reload(
        smartRouting: false,
        reloadAttempted: false,
        reloadApplied: false,
      ),
    );
    await Future.wait([disable, enable]);

    expect(calls, [
      'applyImportedRules:false',
      'applyImportedRules:true',
    ]);
    expect(smartRouting, isTrue);
    expect(operation.busy, isFalse);
  });

  test('late success preserves a newer operation while applying Host state',
      () async {
    final completion = Completer<RuntimeReloadView>();
    final tunnelStatus = TunnelStatusView.stopped();
    var smartRouting = true;
    var operation = const UiOperationState.idle();
    TunnelStatusView? appliedStatus;
    var dismissals = 0;
    final action = ImportedRulesToggleActionCoordinator(
      toggle: ImportedRulesToggleCoordinator(
        applyImportedRules: (_) => completion.future,
        loadTunnelStatus: () async => fail('committed status is authoritative'),
      ),
    );

    void applyUpdate(ImportedRulesToggleUiUpdate update) {
      smartRouting = update.smartRouting;
      operation = update.operation;
      final runtimeMutation = update.runtimeMutation;
      appliedStatus = runtimeMutation?.tunnelAction?.status ?? appliedStatus;
      final notice = runtimeMutation?.notice;
      if (notice != null) {
        operation = operation.showNotice(notice);
      }
    }

    final pending = action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: applyUpdate,
      scheduleNoticeDismiss: () => dismissals += 1,
    );
    await pumpEventQueue();
    expect(operation.busyPhase, 'smart_routing');

    final newerOperation = operation
        .begin(busyPhase: 'newer_operation')
        .showNotice(UiMessage.text('newer operation'));
    operation = newerOperation;
    completion.complete(
      _reload(
        smartRouting: false,
        reloadAttempted: true,
        reloadApplied: true,
        tunnelStatus: tunnelStatus,
      ),
    );
    await pending;

    expect(smartRouting, isFalse);
    expect(appliedStatus, same(tunnelStatus));
    expect(operation, same(newerOperation));
    expect(operation.busy, isTrue);
    expect(operation.busyPhase, 'newer_operation');
    expect(operation.notice?.detail, 'newer operation');
    expect(dismissals, 0);
  });

  test('late failure rolls back value without replacing a newer operation',
      () async {
    final completion = Completer<RuntimeReloadView>();
    var smartRouting = true;
    var operation = const UiOperationState.idle();
    final action = ImportedRulesToggleActionCoordinator(
      toggle: ImportedRulesToggleCoordinator(
        applyImportedRules: (_) => completion.future,
        loadTunnelStatus: () async => TunnelStatusView.stopped(),
      ),
    );

    void applyUpdate(ImportedRulesToggleUiUpdate update) {
      smartRouting = update.smartRouting;
      operation = update.operation;
    }

    final pending = action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: applyUpdate,
      scheduleNoticeDismiss: () {},
    );
    await pumpEventQueue();
    expect(smartRouting, isFalse);

    final newerOperation = operation
        .begin(busyPhase: 'newer_operation')
        .showNotice(UiMessage.text('newer operation'));
    operation = newerOperation;
    completion.completeError(StateError('stale toggle failure'));
    await pending;

    expect(smartRouting, isTrue);
    expect(operation, same(newerOperation));
    expect(operation.busy, isTrue);
    expect(operation.busyPhase, 'newer_operation');
    expect(operation.notice?.detail, 'newer operation');
    expect(operation.error, isNull);
  });

  test('duplicate pending-outcome recovery calls submit only one retry',
      () async {
    final recoveryGate = Completer<void>();
    var attempts = 0;
    var smartRouting = true;
    var operation = const UiOperationState.idle();
    final action = ImportedRulesToggleActionCoordinator(
      toggle: ImportedRulesToggleCoordinator(
        applyImportedRules: (value) async {
          attempts += 1;
          if (attempts == 1) {
            throw HostControlCommandTimeoutException(
              handle: _tunnelPreferencesHandle(),
              message: 'outcome uncertain',
            );
          }
          await recoveryGate.future;
          return _reload(
            smartRouting: value,
            reloadAttempted: false,
            reloadApplied: false,
          );
        },
        loadTunnelStatus: () async => TunnelStatusView.stopped(),
      ),
    );

    void applyUpdate(ImportedRulesToggleUiUpdate update) {
      smartRouting = update.smartRouting;
      operation = update.operation;
    }

    await action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: applyUpdate,
      scheduleNoticeDismiss: () {},
    );
    expect(action.hasPendingOutcome, isTrue);

    final firstRecovery = action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: applyUpdate,
      scheduleNoticeDismiss: () {},
    );
    final duplicateRecovery = action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: applyUpdate,
      scheduleNoticeDismiss: () {},
    );
    await pumpEventQueue();

    expect(attempts, 2);

    recoveryGate.complete();
    await Future.wait([firstRecovery, duplicateRecovery]);

    expect(attempts, 2);
    expect(action.hasPendingOutcome, isFalse);
    expect(smartRouting, isFalse);
    expect(operation.busy, isFalse);
  });

  test('action coordinator rolls back smart routing on apply failure',
      () async {
    final calls = <String>[];
    final snapshots = <String>[];
    var smartRouting = true;
    var operation = const UiOperationState.idle();
    final action = ImportedRulesToggleActionCoordinator(
      toggle: _coordinator(
        calls: calls,
        applyError: StateError('apply failed'),
      ),
    );

    await action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => true,
      applyUpdate: (update) {
        smartRouting = update.smartRouting;
        operation = update.operation;
        snapshots.add(
          '${update.smartRouting}:${operation.busy}:'
          '${operation.error?.kind.name}:${operation.error?.detail}',
        );
      },
      scheduleNoticeDismiss: () => snapshots.add('dismiss'),
    );

    expect(calls, ['applyImportedRules:false']);
    expect(smartRouting, isTrue);
    expect(operation.busy, isFalse);
    expect(operation.error?.detail, contains('apply failed'));
    expect(snapshots, [
      'false:true:null:null',
      'true:true:bridgeError:Bad state: apply failed',
      'true:false:bridgeError:Bad state: apply failed',
    ]);
  });

  test('action coordinator stops applying updates after inactive callback',
      () async {
    final calls = <String>[];
    final snapshots = <String>[];
    var active = true;
    var smartRouting = true;
    var operation = const UiOperationState.idle();
    final action = ImportedRulesToggleActionCoordinator(
      toggle: _coordinator(
        calls: calls,
        reload: _reload(
          smartRouting: false,
          reloadAttempted: false,
          reloadApplied: false,
        ),
      ),
    );

    await action.setSmartRouting(
      requestedValue: false,
      currentValue: () => smartRouting,
      currentOperation: () => operation,
      isActive: () => active,
      applyUpdate: (update) {
        smartRouting = update.smartRouting;
        operation = update.operation;
        snapshots.add('${update.smartRouting}:${operation.busy}');
        active = false;
      },
      scheduleNoticeDismiss: () => snapshots.add('dismiss'),
    );

    expect(calls, ['applyImportedRules:false']);
    expect(snapshots, ['false:true']);
  });
}

ImportedRulesToggleCoordinator _coordinator({
  required List<String> calls,
  RuntimeReloadView? reload,
  Object? applyError,
  TunnelStatusView? tunnelStatus,
  Object? tunnelStatusError,
}) {
  return ImportedRulesToggleCoordinator(
    applyImportedRules: (smartRouting) async {
      calls.add('applyImportedRules:$smartRouting');
      if (applyError != null) {
        throw applyError;
      }
      return reload ??
          _reload(
            smartRouting: smartRouting,
            reloadAttempted: false,
            reloadApplied: false,
          );
    },
    loadTunnelStatus: () async {
      calls.add('tunnelStatus');
      if (tunnelStatusError != null) {
        throw tunnelStatusError;
      }
      return tunnelStatus ?? TunnelStatusView.stopped();
    },
  );
}

RuntimeReloadView _reload({
  required bool smartRouting,
  required bool reloadAttempted,
  required bool reloadApplied,
  TunnelStatusView? tunnelStatus,
}) {
  return RuntimeReloadView(
    smartRouting: smartRouting,
    reloadAttempted: reloadAttempted,
    reloadApplied: reloadApplied,
    reloadReason: '',
    tunnelStatus: tunnelStatus,
  );
}

NetPilotMutationHandle _tunnelPreferencesHandle() => NetPilotMutationHandle(
      common.MutationRef(
        logicalId: 'm1:1000:2592001000:11111111111111111111111111111111',
        operation: common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
        payloadFingerprint:
            'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        createdUnixMs: Int64(1000),
        expiresUnixMs: Int64(2592001000),
      ),
    );
