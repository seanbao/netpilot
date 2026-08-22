import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/diagnostics_export_failure.dart';
import 'package:netpilot/diagnostics/diagnostic_export_state.dart';

void main() {
  test('start update enters export progress and clears stale messages', () {
    final update = diagnosticExportStartUpdate(
      const UiOperationState.idle().showNotice(UiMessage.text('old')),
    );

    expect(update.exportInProgress, isTrue);
    expect(update.operation.error, isNull);
    expect(update.operation.notice, isNull);
    expect(update.dismissNotice, isFalse);
  });

  test('result update shows exported or cancelled notice', () {
    final exported = diagnosticExportResultUpdate(
      current: const UiOperationState.idle(),
      exported: true,
    );
    final cancelled = diagnosticExportResultUpdate(
      current: const UiOperationState.idle(),
      exported: false,
    );

    expect(exported.exportInProgress, isTrue);
    expect(exported.operation.notice?.kind, UiMessageKind.diagnosticsExported);
    expect(exported.dismissNotice, isTrue);
    expect(cancelled.operation.notice?.kind,
        UiMessageKind.diagnosticsExportCancelled);
    expect(cancelled.dismissNotice, isTrue);
  });

  test('failure update keeps export progress until finalizer clears it', () {
    final update = diagnosticExportFailureUpdate(
      current: const UiOperationState.idle(),
      error: StateError('write failed'),
    );

    expect(update.exportInProgress, isTrue);
    expect(update.operation.error?.kind, UiMessageKind.bridgeError);
    expect(update.operation.error?.detail, contains('write failed'));
    expect(update.operation.notice, isNull);
  });

  test(
      'typed export guidance renders in both languages without recursive export advice',
      () {
    for (final reason in DiagnosticsExportFailureReason.values) {
      final update = diagnosticExportFailureUpdate(
        current: const UiOperationState.idle(),
        error: NetPilotDiagnosticsExportException(
            reason: reason, message: 'private provider detail'),
      );
      final message = update.operation.error!;
      final zh = message.text(const AppStrings(AppLanguage.zh));
      final en = message.text(const AppStrings(AppLanguage.en));
      expect(zh, isNot(contains('请导出诊断日志')));
      expect(en, isNot(contains('export diagnostics')));
      expect(zh, isNot(contains('private provider detail')));
      expect(en, isNot(contains('private provider detail')));
      expect(zh, contains('文件'));
      expect(en, contains('file'));
      expect(zh, isNot(en));
      if (reason == DiagnosticsExportFailureReason.statusUnavailable ||
          reason == DiagnosticsExportFailureReason.outcomeUnknown) {
        expect(zh, contains('不会自动重发'));
        expect(en, contains('will not resend'));
      }
      if (reason == DiagnosticsExportFailureReason.expired) {
        expect(zh, contains('已过期'));
        expect(en, contains('expired'));
      }
      if (reason == DiagnosticsExportFailureReason.writeFailed) {
        expect(zh, contains('可能为空或不完整'));
        expect(en, contains('may be empty or incomplete'));
      }
    }
  });

  test('finished update clears export progress without changing messages', () {
    final current = const UiOperationState.idle().showNotice(
      const UiMessage(UiMessageKind.diagnosticsExported),
    );
    final update = diagnosticExportFinishedUpdate(current);

    expect(update.exportInProgress, isFalse);
    expect(update.operation.notice?.kind, UiMessageKind.diagnosticsExported);
  });
}
