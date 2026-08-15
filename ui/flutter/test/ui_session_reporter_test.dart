import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/ui_session_diagnostics.dart';
import 'package:netpilot/diagnostics/ui_session_reporter.dart';

void main() {
  test('reportHeartbeat sends diagnostics snapshot with runtime context',
      () async {
    final sent = <UiHeartbeatSnapshot>[];
    final reporter = UiSessionReporter(
      diagnostics: UiSessionDiagnostics(
        sessionId: 'session-1',
        startedAt: atMs(1000),
      ),
      now: () => atMs(3000),
      sendHeartbeat: (snapshot) async => sent.add(snapshot),
      sendSessionEnd: (_) async {},
    );

    await reporter.reportHeartbeat(
      context: const UiSessionReportContext(
        tabIndex: 2,
        busy: true,
        busyPhase: 'export_diagnostics',
        runtimeRefreshInProgress: true,
        startupSelfTestInProgress: false,
        exportDiagnosticsInProgress: true,
        lifecycle: 'resumed',
        tunnelStatus: 'running',
      ),
      reason: 'timer',
    );

    expect(sent, hasLength(1));
    expect(sent.single.sessionId, 'session-1');
    expect(sent.single.tabIndex, 2);
    expect(sent.single.busyPhase, 'export_diagnostics');
    expect(sent.single.runtimeRefreshInProgress, isTrue);
    expect(sent.single.exportDiagnosticsInProgress, isTrue);
    expect(sent.single.lifecycle, 'resumed');
    expect(sent.single.tunnelStatus, 'running');
    expect(sent.single.reason, 'timer');
  });

  test('reportHeartbeat completes in-progress state after send failure',
      () async {
    var now = 3000;
    final sent = <UiHeartbeatSnapshot>[];
    final reporter = UiSessionReporter(
      diagnostics: UiSessionDiagnostics(
        sessionId: 'session-1',
        startedAt: atMs(1000),
      ),
      now: () => atMs(now),
      sendHeartbeat: (snapshot) async {
        if (sent.isEmpty) {
          sent.add(snapshot);
          throw StateError('bridge unavailable');
        }
        sent.add(snapshot);
      },
      sendSessionEnd: (_) async {},
    );

    await reporter.reportHeartbeat(context: baseContext);
    now = 6000;
    await reporter.reportHeartbeat(context: baseContext, reason: 'retry');

    expect(sent, hasLength(2));
    expect(sent.last.reason, 'retry');
    expect(sent.last.skippedCount, 0);
  });

  test('reportSessionEnd sends final lifecycle context', () async {
    final sent = <UiSessionEndSnapshot>[];
    final reporter = UiSessionReporter(
      diagnostics: UiSessionDiagnostics(
        sessionId: 'session-1',
        startedAt: atMs(1000),
      ),
      now: () => atMs(9000),
      sendHeartbeat: (_) async {},
      sendSessionEnd: (snapshot) async => sent.add(snapshot),
    );

    await reporter.reportSessionEnd(
      lifecycle: 'detached',
      tunnelStatus: 'running',
      reason: 'dispose',
    );

    expect(sent, hasLength(1));
    expect(sent.single.clientTimeMs, 9000);
    expect(sent.single.sessionId, 'session-1');
    expect(sent.single.lifecycle, 'detached');
    expect(sent.single.tunnelStatus, 'running');
    expect(sent.single.reason, 'dispose');
  });
}

const baseContext = UiSessionReportContext(
  tabIndex: 0,
  busy: false,
  busyPhase: '',
  runtimeRefreshInProgress: false,
  startupSelfTestInProgress: false,
  exportDiagnosticsInProgress: false,
  lifecycle: 'resumed',
  tunnelStatus: 'running',
);

DateTime atMs(int milliseconds) =>
    DateTime.fromMillisecondsSinceEpoch(milliseconds);
