import '../app_operation_state.dart';

class DiagnosticExportUiUpdate {
  const DiagnosticExportUiUpdate({
    required this.exportInProgress,
    required this.operation,
    this.dismissNotice = false,
  });

  final bool exportInProgress;
  final UiOperationState operation;
  final bool dismissNotice;
}

DiagnosticExportUiUpdate diagnosticExportStartUpdate(
  UiOperationState current,
) {
  return DiagnosticExportUiUpdate(
    exportInProgress: true,
    operation: current.clearMessages(),
  );
}

DiagnosticExportUiUpdate diagnosticExportResultUpdate({
  required UiOperationState current,
  required bool exported,
}) {
  return DiagnosticExportUiUpdate(
    exportInProgress: true,
    operation: current.showNotice(
      UiMessage(
        exported
            ? UiMessageKind.diagnosticsExported
            : UiMessageKind.diagnosticsExportCancelled,
      ),
    ),
    dismissNotice: true,
  );
}

DiagnosticExportUiUpdate diagnosticExportFailureUpdate({
  required UiOperationState current,
  required Object error,
}) {
  return DiagnosticExportUiUpdate(
    exportInProgress: true,
    operation: current.showBridgeError(error),
  );
}

DiagnosticExportUiUpdate diagnosticExportFinishedUpdate(
  UiOperationState current,
) {
  return DiagnosticExportUiUpdate(
    exportInProgress: false,
    operation: current,
  );
}
