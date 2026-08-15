import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/ui_session_reporter_adapter.dart';
import 'package:netpilot/diagnostics/ui_session_diagnostics.dart';
import 'package:netpilot/diagnostics/ui_session_reporter.dart';

import 'support/control_v1_test_support.dart';

void main() {
  test('adapter sends heartbeat snapshots through typed control.v1', () async {
    final control = _RecordingUiTelemetryClient();
    final bridge = testNetPilotBridge(controlV1Client: control);
    final reporter = createBridgeUiSessionReporter(
      diagnostics: UiSessionDiagnostics(
        sessionId: 'session-1',
        startedAt: atMs(1000),
      ),
      bridge: bridge,
      now: () => atMs(3000),
    );

    await reporter.reportHeartbeat(
      context: const UiSessionReportContext(
        tabIndex: 2,
        busy: true,
        busyPhase: 'start_tunnel',
        runtimeRefreshInProgress: true,
        startupSelfTestInProgress: false,
        exportDiagnosticsInProgress: true,
        lifecycle: 'resumed',
        tunnelStatus: 'running',
      ),
      reason: 'input',
    );

    expect(control.heartbeat, isNotNull);
    expect(control.heartbeat!['clientTimeMs'], 3000);
    expect(control.heartbeat!['sessionId'], 'session-1');
    expect(control.heartbeat!['sequence'], 1);
    expect(control.heartbeat!['tabIndex'], 2);
    expect(control.heartbeat!['busy'], true);
    expect(control.heartbeat!['busyPhase'], 'start_tunnel');
    expect(control.heartbeat!['runtimeRefreshInProgress'], true);
    expect(control.heartbeat!['exportDiagnosticsInProgress'], true);
    expect(control.heartbeat!['lifecycle'], 'resumed');
    expect(control.heartbeat!['tunnelStatus'], 'running');
    expect(control.heartbeat!['reason'], 'input');
  });

  test('adapter sends an exact final session-end sequence', () async {
    final control = _RecordingUiTelemetryClient();
    final bridge = testNetPilotBridge(controlV1Client: control);
    final reporter = createBridgeUiSessionReporter(
      diagnostics: UiSessionDiagnostics(
        sessionId: 'session-1',
        startedAt: atMs(1000),
      ),
      bridge: bridge,
      now: () => atMs(9000),
    );

    await reporter.reportSessionEnd(
      lifecycle: 'detached',
      tunnelStatus: 'stopped',
      reason: 'dispose',
    );

    expect(control.sessionEnd, {
      'clientTimeMs': 9000,
      'sessionId': 'session-1',
      'sequence': 1,
      'lifecycle': 'detached',
      'tunnelStatus': 'stopped',
      'reason': 'dispose',
    });
  });
}

class _RecordingUiTelemetryClient extends NetPilotControlV1ClientPortStub {
  Map<String, Object?>? heartbeat;
  Map<String, Object?>? sessionEnd;

  @override
  Future<UiPreferencesView> loadUiPreferences() =>
      throw UnsupportedError('unused');

  @override
  Future<NotificationPermissionView> getNotificationPermissionStatus() =>
      throw UnsupportedError('unused');

  @override
  Future<TunnelStatusView> getTunnelStatus() =>
      throw UnsupportedError('unused');

  @override
  Future<UiTelemetryReceiptView> reportHeartbeat({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required int tabIndex,
    required bool busy,
    required String busyPhase,
    required bool runtimeRefreshInProgress,
    required bool startupSelfTestInProgress,
    required bool exportDiagnosticsInProgress,
    required String lifecycle,
    required String tunnelStatus,
    required int eventLoopLagMs,
    required int maxEventLoopLagMs,
    required int skippedCount,
    required int frameCount,
    required int frameSlowCount,
    required int frameFrozenCount,
    required int frameMaxBuildMs,
    required int frameMaxRasterMs,
    required int frameMaxTotalMs,
    required int frameLastSlowAt,
    required int inputPointerDownCount,
    required int inputPointerUpCount,
    required int inputPointerCancelCount,
    required int inputLastPointerDownAt,
    required int inputLastPointerUpAt,
    required int inputLastPointerCancelAt,
    required int inputLastPointerAt,
    required String inputLastPointerKind,
    required String reason,
  }) async {
    heartbeat = {
      'clientTimeMs': clientTimeMs,
      'sessionId': sessionId,
      'sequence': sequence,
      'tabIndex': tabIndex,
      'busy': busy,
      'busyPhase': busyPhase,
      'runtimeRefreshInProgress': runtimeRefreshInProgress,
      'exportDiagnosticsInProgress': exportDiagnosticsInProgress,
      'lifecycle': lifecycle,
      'tunnelStatus': tunnelStatus,
      'reason': reason,
    };
    return UiTelemetryReceiptView(
      sessionId: sessionId,
      acceptedSequence: sequence,
      disposition: UiTelemetryDispositionView.accepted,
      acceptedUnixMs: clientTimeMs,
    );
  }

  @override
  Future<UiTelemetryReceiptView> reportSessionEnd({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  }) async {
    sessionEnd = {
      'clientTimeMs': clientTimeMs,
      'sessionId': sessionId,
      'sequence': sequence,
      'lifecycle': lifecycle,
      'tunnelStatus': tunnelStatus,
      'reason': reason,
    };
    return UiTelemetryReceiptView(
      sessionId: sessionId,
      acceptedSequence: sequence,
      disposition: UiTelemetryDispositionView.ended,
      durableSequence: sequence,
      endedSequence: sequence,
      acceptedUnixMs: clientTimeMs,
    );
  }
}

DateTime atMs(int milliseconds) =>
    DateTime.fromMillisecondsSinceEpoch(milliseconds);
