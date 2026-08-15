import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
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

  test('finished update clears export progress without changing messages', () {
    final current = const UiOperationState.idle().showNotice(
      const UiMessage(UiMessageKind.diagnosticsExported),
    );
    final update = diagnosticExportFinishedUpdate(current);

    expect(update.exportInProgress, isFalse);
    expect(update.operation.notice?.kind, UiMessageKind.diagnosticsExported);
  });
}
