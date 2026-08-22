import '../app_operation_state.dart';
import '../app_strings.dart';
import '../bridge/diagnostics_export_failure.dart';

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
    operation: current.showError(_DiagnosticExportFailureMessage(error)),
  );
}

/// Keep export-specific recovery guidance bilingual at render time, including
/// after a language change. Technical details remain in the existing error detail.
class _DiagnosticExportFailureMessage extends UiMessage {
  _DiagnosticExportFailureMessage(Object error)
      : reason = error is NetPilotDiagnosticsExportException
            ? error.reason
            : DiagnosticsExportFailureReason.outcomeUnknown,
        super(UiMessageKind.bridgeError, error.toString());

  final DiagnosticsExportFailureReason reason;

  @override
  String text(AppStrings t) => switch (reason) {
        DiagnosticsExportFailureReason.expired => t.isZh
            ? '本次导出已过期，未确认保存成功。系统文件选择器可能已创建文件；请检查目的文件内容，再主动发起一次新导出。'
            : 'This export expired and saving was not confirmed. The system picker may have created a file. Check its contents before explicitly starting a new export.',
        DiagnosticsExportFailureReason.statusUnavailable => t.isZh
            ? '无法读取本次导出的结果，未确认保存成功。请检查目的文件内容；文件存在不代表导出完成。NetPilot 不会自动重发本次导出。'
            : 'The result of this export is unavailable and saving was not confirmed. Check the destination file contents; its presence does not establish completion. NetPilot will not resend this export automatically.',
        DiagnosticsExportFailureReason.writeFailed => t.isZh
            ? '未能完成导出文件写入。目的文件可能为空或不完整；请检查文件内容、可用空间和写入权限，再主动发起一次新导出。'
            : 'The export file could not be fully written. It may be empty or incomplete. Check its contents, available space and write permission before explicitly starting a new export.',
        DiagnosticsExportFailureReason.outcomeUnknown => t.isZh
            ? '本次导出结果待确认，文件可能已经写入。请检查目的文件内容；NetPilot 不会自动重发，也不会将文件存在视为保存成功。'
            : 'The result of this export is unconfirmed; the file may already have been written. Check its contents. NetPilot will not resend it automatically or treat its presence as successful saving.',
      };
}

DiagnosticExportUiUpdate diagnosticExportFinishedUpdate(
  UiOperationState current,
) {
  return DiagnosticExportUiUpdate(
    exportInProgress: false,
    operation: current,
  );
}
