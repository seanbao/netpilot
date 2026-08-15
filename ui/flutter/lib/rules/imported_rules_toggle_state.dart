import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'runtime_mutation_state.dart';

class ImportedRulesToggleUiUpdate {
  const ImportedRulesToggleUiUpdate({
    required this.smartRouting,
    required this.operation,
    this.runtimeMutation,
  });

  final bool smartRouting;
  final UiOperationState operation;
  final RuntimeMutationUiUpdate? runtimeMutation;

  bool get shouldDismissNotice => runtimeMutation?.shouldDismissNotice ?? false;
}

ImportedRulesToggleUiUpdate importedRulesTogglePreserveOperationUpdate({
  required ImportedRulesToggleUiUpdate result,
  required UiOperationState current,
}) {
  final runtimeMutation = result.runtimeMutation;
  return ImportedRulesToggleUiUpdate(
    smartRouting: result.smartRouting,
    operation: current,
    runtimeMutation: runtimeMutation == null
        ? null
        : RuntimeMutationUiUpdate(
            reloadAttempted: runtimeMutation.reloadAttempted,
            notice: null,
            tunnelAction: runtimeMutation.tunnelAction,
          ),
  );
}

ImportedRulesToggleUiUpdate importedRulesToggleStartUpdate({
  required bool requestedValue,
  required UiOperationState current,
}) {
  return ImportedRulesToggleUiUpdate(
    smartRouting: requestedValue,
    operation: current.begin(busyPhase: 'smart_routing'),
  );
}

ImportedRulesToggleUiUpdate importedRulesToggleSuccessUpdate({
  required RuntimeReloadView result,
  required UiOperationState current,
  TunnelStatusView? tunnelStatus,
}) {
  return ImportedRulesToggleUiUpdate(
    smartRouting: result.smartRouting,
    operation: current,
    runtimeMutation: RuntimeMutationUiUpdate.fromRuntimeReload(
      reload: result,
      tunnelStatus: tunnelStatus,
    ),
  );
}

ImportedRulesToggleUiUpdate importedRulesToggleFailureUpdate({
  required bool previousValue,
  required UiOperationState current,
  required Object error,
}) {
  return ImportedRulesToggleUiUpdate(
    smartRouting: previousValue,
    operation: current.showBridgeError(error),
  );
}

ImportedRulesToggleUiUpdate importedRulesToggleUncertainUpdate({
  required bool requestedValue,
  required UiOperationState current,
  required Object error,
}) {
  return ImportedRulesToggleUiUpdate(
    smartRouting: requestedValue,
    operation: current.showBridgeError(error),
  );
}

ImportedRulesToggleUiUpdate importedRulesToggleFinishedUpdate({
  required bool currentValue,
  required UiOperationState current,
}) {
  return ImportedRulesToggleUiUpdate(
    smartRouting: currentValue,
    operation: current.complete(),
  );
}
