import 'ui_session_diagnostics.dart';

typedef UiHeartbeatSender = Future<void> Function(UiHeartbeatSnapshot snapshot);
typedef UiSessionEndSender = Future<void> Function(
    UiSessionEndSnapshot snapshot);

class UiSessionReportContext {
  const UiSessionReportContext({
    required this.tabIndex,
    required this.busy,
    required this.busyPhase,
    required this.runtimeRefreshInProgress,
    required this.startupSelfTestInProgress,
    required this.exportDiagnosticsInProgress,
    required this.lifecycle,
    required this.tunnelStatus,
  });

  final int tabIndex;
  final bool busy;
  final String busyPhase;
  final bool runtimeRefreshInProgress;
  final bool startupSelfTestInProgress;
  final bool exportDiagnosticsInProgress;
  final String lifecycle;
  final String tunnelStatus;
}

class UiSessionReporter {
  UiSessionReporter({
    required this.diagnostics,
    required UiHeartbeatSender sendHeartbeat,
    required UiSessionEndSender sendSessionEnd,
    DateTime Function()? now,
  })  : _sendHeartbeat = sendHeartbeat,
        _sendSessionEnd = sendSessionEnd,
        _now = now ?? DateTime.now;

  final UiSessionDiagnostics diagnostics;
  final UiHeartbeatSender _sendHeartbeat;
  final UiSessionEndSender _sendSessionEnd;
  final DateTime Function() _now;

  Future<void> reportHeartbeat({
    required UiSessionReportContext context,
    String reason = 'timer',
  }) async {
    final heartbeat = diagnostics.beginHeartbeat(
      now: _now(),
      tabIndex: context.tabIndex,
      busy: context.busy,
      busyPhase: context.busyPhase,
      runtimeRefreshInProgress: context.runtimeRefreshInProgress,
      startupSelfTestInProgress: context.startupSelfTestInProgress,
      exportDiagnosticsInProgress: context.exportDiagnosticsInProgress,
      lifecycle: context.lifecycle,
      tunnelStatus: context.tunnelStatus,
      reason: reason,
    );
    if (heartbeat == null) {
      return;
    }
    try {
      await _sendHeartbeat(heartbeat);
    } catch (_) {
      // UI session reporting is diagnostic-only and must not affect the app.
    } finally {
      diagnostics.completeHeartbeat();
    }
  }

  Future<void> reportSessionEnd({
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  }) async {
    final end = diagnostics.sessionEnd(
      clientTimeMs: _now().millisecondsSinceEpoch,
      lifecycle: lifecycle,
      tunnelStatus: tunnelStatus,
      reason: reason,
    );
    try {
      await _sendSessionEnd(end);
    } catch (_) {
      // Session-end reporting may race platform teardown; keep it best-effort.
    }
  }
}
