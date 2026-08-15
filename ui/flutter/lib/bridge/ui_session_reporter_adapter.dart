import '../diagnostics/ui_session_diagnostics.dart';
import '../diagnostics/ui_session_reporter.dart';
import 'netpilot_bridge.dart';

UiSessionReporter createBridgeUiSessionReporter({
  required UiSessionDiagnostics diagnostics,
  required NetPilotBridge bridge,
  DateTime Function()? now,
}) {
  return UiSessionReporter(
    diagnostics: diagnostics,
    now: now,
    sendHeartbeat: (heartbeat) => bridge.reportUiHeartbeat(
      clientTimeMs: heartbeat.clientTimeMs,
      sessionId: heartbeat.sessionId,
      tabIndex: heartbeat.tabIndex,
      busy: heartbeat.busy,
      busyPhase: heartbeat.busyPhase,
      runtimeRefreshInProgress: heartbeat.runtimeRefreshInProgress,
      startupSelfTestInProgress: heartbeat.startupSelfTestInProgress,
      exportDiagnosticsInProgress: heartbeat.exportDiagnosticsInProgress,
      lifecycle: heartbeat.lifecycle,
      tunnelStatus: heartbeat.tunnelStatus,
      eventLoopLagMs: heartbeat.eventLoopLagMs,
      maxEventLoopLagMs: heartbeat.maxEventLoopLagMs,
      count: heartbeat.count,
      skippedCount: heartbeat.skippedCount,
      frameCount: heartbeat.frameCount,
      frameSlowCount: heartbeat.frameSlowCount,
      frameFrozenCount: heartbeat.frameFrozenCount,
      frameMaxBuildMs: heartbeat.frameMaxBuildMs,
      frameMaxRasterMs: heartbeat.frameMaxRasterMs,
      frameMaxTotalMs: heartbeat.frameMaxTotalMs,
      frameLastSlowAt: heartbeat.frameLastSlowAt,
      inputPointerDownCount: heartbeat.inputPointerDownCount,
      inputPointerUpCount: heartbeat.inputPointerUpCount,
      inputPointerCancelCount: heartbeat.inputPointerCancelCount,
      inputLastPointerDownAt: heartbeat.inputLastPointerDownAt,
      inputLastPointerUpAt: heartbeat.inputLastPointerUpAt,
      inputLastPointerCancelAt: heartbeat.inputLastPointerCancelAt,
      inputLastPointerAt: heartbeat.inputLastPointerAt,
      inputLastPointerKind: heartbeat.inputLastPointerKind,
      reason: heartbeat.reason,
    ),
    sendSessionEnd: (end) => bridge.reportUiSessionEnd(
      clientTimeMs: end.clientTimeMs,
      sessionId: end.sessionId,
      sequence: end.sequence,
      lifecycle: end.lifecycle,
      tunnelStatus: end.tunnelStatus,
      reason: end.reason,
    ),
  );
}
