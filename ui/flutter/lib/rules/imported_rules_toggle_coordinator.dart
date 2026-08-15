import '../app_operation_state.dart';
import '../bridge/host_control_coordinator.dart';
import '../bridge/models.dart';
import 'imported_rules_toggle_state.dart';
import 'runtime_mutation_state.dart';

typedef ImportedRulesApplier = Future<RuntimeReloadView> Function(
  bool smartRouting,
);

typedef ImportedRulesTunnelStatusLoader = Future<TunnelStatusView> Function();

class ImportedRulesToggleCoordinator {
  ImportedRulesToggleCoordinator({
    required ImportedRulesApplier applyImportedRules,
    required ImportedRulesTunnelStatusLoader loadTunnelStatus,
  })  : _applyImportedRules = applyImportedRules,
        _loadTunnelStatus = loadTunnelStatus;

  final ImportedRulesApplier _applyImportedRules;
  final ImportedRulesTunnelStatusLoader _loadTunnelStatus;
  bool? _pendingValue;

  bool get hasPendingOutcome => _pendingValue != null;

  Future<ImportedRulesToggleUiUpdate> apply({
    required bool requestedValue,
    required bool previousValue,
    required UiOperationState current,
  }) async {
    final pendingValue = _pendingValue;
    if (pendingValue != null) {
      final recovered = await _applyOnce(
        requestedValue: pendingValue,
        previousValue: previousValue,
        current: current,
      );
      if (_pendingValue != null ||
          recovered.runtimeMutation == null ||
          pendingValue == requestedValue) {
        return recovered;
      }
      return _applyOnce(
        requestedValue: requestedValue,
        previousValue: recovered.smartRouting,
        current: recovered.operation,
      );
    }
    return _applyOnce(
      requestedValue: requestedValue,
      previousValue: previousValue,
      current: current,
    );
  }

  Future<ImportedRulesToggleUiUpdate> _applyOnce({
    required bool requestedValue,
    required bool previousValue,
    required UiOperationState current,
  }) async {
    late final RuntimeReloadView result;
    try {
      result = await _applyImportedRules(requestedValue);
      _pendingValue = null;
    } on HostControlCommandTimeoutException catch (error) {
      _pendingValue = requestedValue;
      return importedRulesToggleUncertainUpdate(
        requestedValue: requestedValue,
        current: current,
        error: error,
      );
    } catch (error) {
      _pendingValue = null;
      return importedRulesToggleFailureUpdate(
        previousValue: previousValue,
        current: current,
        error: error,
      );
    }

    var status = result.tunnelStatus;
    if (status == null &&
        shouldRefreshTunnelStatusAfterRuntimeMutation(
          reloadAttempted: result.reloadAttempted,
        )) {
      try {
        status = await _loadTunnelStatus();
      } catch (_) {
        // The Host mutation already committed. A secondary status read cannot
        // turn that durable success into a UI rollback.
      }
    }
    return importedRulesToggleSuccessUpdate(
      current: current,
      result: result,
      tunnelStatus: status,
    );
  }
}

typedef ImportedRulesToggleValueProvider = bool Function();
typedef ImportedRulesToggleOperationProvider = UiOperationState Function();
typedef ImportedRulesToggleActiveProvider = bool Function();
typedef ImportedRulesToggleUpdateApplier = void Function(
  ImportedRulesToggleUiUpdate update,
);

class ImportedRulesToggleActionCoordinator {
  ImportedRulesToggleActionCoordinator({
    required ImportedRulesToggleCoordinator toggle,
  }) : _toggle = toggle;

  final ImportedRulesToggleCoordinator _toggle;
  Future<void> _serialTail = Future<void>.value();

  bool get hasPendingOutcome => _toggle.hasPendingOutcome;

  Future<void> setSmartRouting({
    required bool requestedValue,
    required ImportedRulesToggleValueProvider currentValue,
    required ImportedRulesToggleOperationProvider currentOperation,
    required ImportedRulesToggleActiveProvider isActive,
    required ImportedRulesToggleUpdateApplier applyUpdate,
    required void Function() scheduleNoticeDismiss,
  }) {
    final action = _serialTail.then(
      (_) => _setSmartRoutingOnce(
        requestedValue: requestedValue,
        currentValue: currentValue,
        currentOperation: currentOperation,
        isActive: isActive,
        applyUpdate: applyUpdate,
        scheduleNoticeDismiss: scheduleNoticeDismiss,
      ),
    );
    // A failed UI callback is still returned to its caller, but cannot poison
    // the ordering fence for later intents.
    _serialTail = action.then<void>(
      (_) {},
      onError: (Object _, StackTrace __) {},
    );
    return action;
  }

  Future<void> _setSmartRoutingOnce({
    required bool requestedValue,
    required ImportedRulesToggleValueProvider currentValue,
    required ImportedRulesToggleOperationProvider currentOperation,
    required ImportedRulesToggleActiveProvider isActive,
    required ImportedRulesToggleUpdateApplier applyUpdate,
    required void Function() scheduleNoticeDismiss,
  }) async {
    if (!isActive()) {
      return;
    }
    final previousValue = currentValue();
    if (previousValue == requestedValue && !_toggle.hasPendingOutcome) {
      return;
    }
    applyUpdate(
      importedRulesToggleStartUpdate(
        requestedValue: requestedValue,
        current: currentOperation(),
      ),
    );
    final operationOwner = currentOperation();
    var finishOwner = operationOwner;
    var ownsOperation = true;
    try {
      final update = await _toggle.apply(
        requestedValue: requestedValue,
        previousValue: previousValue,
        current: operationOwner,
      );
      if (!isActive()) {
        return;
      }
      ownsOperation = identical(currentOperation(), operationOwner);
      applyUpdate(
        ownsOperation
            ? update
            : importedRulesTogglePreserveOperationUpdate(
                result: update,
                current: currentOperation(),
              ),
      );
      if (ownsOperation) {
        finishOwner = currentOperation();
      }
      if (ownsOperation && update.shouldDismissNotice) {
        scheduleNoticeDismiss();
      }
    } finally {
      if (isActive() &&
          ownsOperation &&
          identical(currentOperation(), finishOwner)) {
        applyUpdate(
          importedRulesToggleFinishedUpdate(
            currentValue: currentValue(),
            current: finishOwner,
          ),
        );
      }
    }
  }
}
