import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/ui_session_diagnostics.dart';

void main() {
  test('heartbeats compute lag, max lag, count, and skipped sends', () {
    final diagnostics = UiSessionDiagnostics(
      sessionId: 'session-1',
      startedAt: atMs(1000),
    );

    final first = diagnostics.beginHeartbeat(
      now: atMs(2500),
      tabIndex: 2,
      busy: true,
      busyPhase: 'start_tunnel',
      runtimeRefreshInProgress: true,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: false,
      lifecycle: 'resumed',
      tunnelStatus: 'running',
      reason: 'timer',
    );

    expect(first, isNotNull);
    expect(first!.clientTimeMs, 2500);
    expect(first.sessionId, 'session-1');
    expect(first.tabIndex, 2);
    expect(first.busy, isTrue);
    expect(first.busyPhase, 'start_tunnel');
    expect(first.runtimeRefreshInProgress, isTrue);
    expect(first.lifecycle, 'resumed');
    expect(first.tunnelStatus, 'running');
    expect(first.eventLoopLagMs, 0);
    expect(first.maxEventLoopLagMs, 0);
    expect(first.count, 1);
    expect(first.skippedCount, 0);

    expect(
      diagnostics.beginHeartbeat(
        now: atMs(2600),
        tabIndex: 2,
        busy: false,
        busyPhase: '',
        runtimeRefreshInProgress: false,
        startupSelfTestInProgress: false,
        exportDiagnosticsInProgress: false,
        lifecycle: 'resumed',
        tunnelStatus: 'running',
        reason: 'timer',
      ),
      isNull,
    );

    diagnostics.completeHeartbeat();
    final second = diagnostics.beginHeartbeat(
      now: atMs(6000),
      tabIndex: 0,
      busy: false,
      busyPhase: '',
      runtimeRefreshInProgress: false,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: true,
      lifecycle: 'paused',
      tunnelStatus: 'stopped',
      reason: 'export_end',
    );

    expect(second, isNotNull);
    expect(second!.eventLoopLagMs, 0);
    expect(second.maxEventLoopLagMs, 0);
    expect(second.count, 2);
    expect(second.skippedCount, 1);
    expect(second.exportDiagnosticsInProgress, isTrue);
    expect(second.reason, 'export_end');

    diagnostics.completeHeartbeat();
    final resumed = diagnostics.beginHeartbeat(
      now: atMs(8500),
      tabIndex: 0,
      busy: false,
      busyPhase: '',
      runtimeRefreshInProgress: false,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: false,
      lifecycle: 'resumed',
      tunnelStatus: 'stopped',
      reason: 'lifecycle',
    );
    expect(resumed!.eventLoopLagMs, 500);
    expect(resumed.maxEventLoopLagMs, 500);
  });

  test('frame timings update slow and frozen counters with ceil milliseconds',
      () {
    final diagnostics = UiSessionDiagnostics(
      sessionId: 'session-1',
      startedAt: atMs(1000),
    );

    diagnostics.recordFrameDurations(
      buildDuration: const Duration(microseconds: 119001),
      rasterDuration: const Duration(milliseconds: 10),
      totalSpan: const Duration(milliseconds: 130),
      nowMs: 3000,
    );
    diagnostics.recordFrameDurations(
      buildDuration: const Duration(milliseconds: 10),
      rasterDuration: const Duration(milliseconds: 701),
      totalSpan: const Duration(milliseconds: 710),
      nowMs: 4000,
    );

    final heartbeat = diagnostics.beginHeartbeat(
      now: atMs(4500),
      tabIndex: 0,
      busy: false,
      busyPhase: '',
      runtimeRefreshInProgress: false,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: false,
      lifecycle: 'resumed',
      tunnelStatus: 'running',
      reason: 'timer',
    )!;

    expect(heartbeat.frameCount, 2);
    expect(heartbeat.frameSlowCount, 2);
    expect(heartbeat.frameFrozenCount, 1);
    expect(heartbeat.frameMaxBuildMs, 120);
    expect(heartbeat.frameMaxRasterMs, 701);
    expect(heartbeat.frameMaxTotalMs, 710);
    expect(heartbeat.frameLastSlowAt, 4000);
  });

  test('input events are counted while input heartbeats are throttled', () {
    final diagnostics = UiSessionDiagnostics(
      sessionId: 'session-1',
      startedAt: atMs(1000),
    );

    expect(diagnostics.recordPointerDown(5000), isTrue);
    expect(diagnostics.recordPointerUp(5200), isFalse);
    expect(diagnostics.recordPointerCancel(6100), isTrue);

    final heartbeat = diagnostics.beginHeartbeat(
      now: atMs(7000),
      tabIndex: 0,
      busy: false,
      busyPhase: '',
      runtimeRefreshInProgress: false,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: false,
      lifecycle: 'resumed',
      tunnelStatus: 'running',
      reason: 'input',
    )!;

    expect(heartbeat.inputPointerDownCount, 1);
    expect(heartbeat.inputPointerUpCount, 1);
    expect(heartbeat.inputPointerCancelCount, 1);
    expect(heartbeat.inputLastPointerDownAt, 5000);
    expect(heartbeat.inputLastPointerUpAt, 5200);
    expect(heartbeat.inputLastPointerCancelAt, 6100);
    expect(heartbeat.inputLastPointerAt, 6100);
    expect(heartbeat.inputLastPointerKind, 'cancel');
  });

  test('session end uses the same session id and final runtime context', () {
    final diagnostics = UiSessionDiagnostics(
      sessionId: 'session-1',
      startedAt: atMs(1000),
    );

    final end = diagnostics.sessionEnd(
      clientTimeMs: 8000,
      lifecycle: 'detached',
      tunnelStatus: 'running',
      reason: 'dispose',
    );

    expect(end.clientTimeMs, 8000);
    expect(end.sessionId, 'session-1');
    expect(end.sequence, 1);
    expect(end.lifecycle, 'detached');
    expect(end.tunnelStatus, 'running');
    expect(end.reason, 'dispose');
  });

  test('session end freezes the next sequence after accepted heartbeats', () {
    final diagnostics = UiSessionDiagnostics(
      sessionId: 'session-1',
      startedAt: atMs(1000),
    );
    final heartbeat = diagnostics.beginHeartbeat(
      now: atMs(3000),
      tabIndex: 0,
      busy: false,
      busyPhase: '',
      runtimeRefreshInProgress: false,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: false,
      lifecycle: 'resumed',
      tunnelStatus: 'running',
      reason: 'timer',
    );
    expect(heartbeat!.count, 1);
    diagnostics.completeHeartbeat();

    final firstEnd = diagnostics.sessionEnd(
      clientTimeMs: 4000,
      lifecycle: 'detached',
      tunnelStatus: 'stopped',
      reason: 'dispose',
    );
    final retryEnd = diagnostics.sessionEnd(
      clientTimeMs: 4100,
      lifecycle: 'detached',
      tunnelStatus: 'stopped',
      reason: 'retry',
    );

    expect(firstEnd.sequence, 2);
    expect(retryEnd.sequence, 2);
    expect(
      diagnostics.beginHeartbeat(
        now: atMs(5000),
        tabIndex: 0,
        busy: false,
        busyPhase: '',
        runtimeRefreshInProgress: false,
        startupSelfTestInProgress: false,
        exportDiagnosticsInProgress: false,
        lifecycle: 'detached',
        tunnelStatus: 'stopped',
        reason: 'late',
      ),
      isNull,
    );
  });

  test('durationToCeilMs rounds any partial millisecond upward', () {
    expect(durationToCeilMs(Duration.zero), 0);
    expect(durationToCeilMs(const Duration(microseconds: 1)), 1);
    expect(durationToCeilMs(const Duration(microseconds: 1000)), 1);
    expect(durationToCeilMs(const Duration(microseconds: 1001)), 2);
  });
}

DateTime atMs(int milliseconds) =>
    DateTime.fromMillisecondsSinceEpoch(milliseconds);
