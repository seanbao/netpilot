import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/status_classifier.dart';

void main() {
  RuntimeStatusSignals signals({
    String status = 'running',
    String message = '',
    bool hostRuntimeActive = true,
    bool tunActive = true,
    bool commandServerActive = true,
    bool monitorRunning = true,
    int pathProbeTotal = 0,
    int pathProbeOk = 0,
  }) {
    return RuntimeStatusSignals(
      status: status,
      message: message,
      hostRuntimeActive: hostRuntimeActive,
      tunActive: tunActive,
      commandServerActive: commandServerActive,
      monitorRunning: monitorRunning,
      pathProbeTotal: pathProbeTotal,
      pathProbeOk: pathProbeOk,
    );
  }

  test('classifies startup and permission states', () {
    expect(
      classifyRuntimeStatus(signals(
        status: 'starting',
        message: 'requesting VPN start',
      )),
      'starting',
    );
    expect(
      classifyRuntimeStatus(signals(status: 'waiting_permission')),
      'waiting_system_vpn_confirmation',
    );
  });

  test('classifies known error messages', () {
    expect(
      classifyRuntimeStatus(signals(
        status: 'error',
        message: 'Android did not deliver VpnService start within 15000ms',
      )),
      'start_request_not_delivered',
    );
    expect(
      classifyRuntimeStatus(signals(
        status: 'error',
        message: 'VPN startup did not finish within 60000ms',
      )),
      'vpn_core_start_timeout',
    );
    expect(
      classifyRuntimeStatus(signals(
        status: 'error',
        message: 'vpn permission denied',
      )),
      'vpn_permission_denied',
    );
  });

  test('classifies degraded running states before path probe state', () {
    expect(
      classifyRuntimeStatus(signals(tunActive: false, pathProbeTotal: 2)),
      'running_without_tun',
    );
    expect(
      classifyRuntimeStatus(signals(commandServerActive: false)),
      'running_without_core',
    );
    expect(
      classifyRuntimeStatus(signals(
        hostRuntimeActive: false,
        pathProbeTotal: 2,
        pathProbeOk: 2,
      )),
      'running_data_plane_unverified',
    );
    expect(
      classifyRuntimeStatus(signals(
        monitorRunning: false,
        pathProbeTotal: 2,
        pathProbeOk: 2,
      )),
      'running_data_plane_unverified',
    );
  });

  test('requires every runtime readiness signal before ready', () {
    expect(
      runtimeReadinessEvidenceComplete(
        hostRuntimeActive: true,
        tunIngressReady: true,
        coreControlReady: true,
        monitorRunning: true,
      ),
      isTrue,
    );
    expect(
      runtimeReadinessEvidenceComplete(
        hostRuntimeActive: null,
        tunIngressReady: true,
        coreControlReady: true,
        monitorRunning: true,
      ),
      isFalse,
    );
    expect(
      runtimeReadinessEvidenceComplete(
        hostRuntimeActive: true,
        tunIngressReady: true,
        coreControlReady: true,
        monitorRunning: null,
      ),
      isFalse,
    );
  });

  test('classifies path probe health', () {
    expect(
      classifyRuntimeStatus(signals()),
      'running_data_plane_unverified',
    );
    expect(
      classifyRuntimeStatus(signals(pathProbeTotal: 3, pathProbeOk: 0)),
      'path_probe_all_failed',
    );
    expect(
      classifyRuntimeStatus(signals(pathProbeTotal: 3, pathProbeOk: 2)),
      'path_probe_partial_failure',
    );
    expect(
      classifyRuntimeStatus(signals(pathProbeTotal: 3, pathProbeOk: 3)),
      'running_data_plane_unverified',
    );
    expect(
      classifyRuntimeStatus(signals(pathProbeTotal: 3, pathProbeOk: 4)),
      'path_probe_partial_failure',
    );
  });

  test('separates verification attention from severe runtime failures', () {
    expect(runtimeStatusNeedsAttention('running_without_tun'), isTrue);
    expect(runtimeStatusNeedsAttention('running_without_core'), isTrue);
    expect(runtimeStatusNeedsAttention('path_probe_all_failed'), isTrue);
    expect(runtimeStatusNeedsAttention('path_probe_partial_failure'), isFalse);
    expect(
        runtimeStatusNeedsAttention('running_data_plane_unverified'), isTrue);
    expect(runtimeStatusNeedsAttention('ready'), isFalse);

    expect(runtimeStatusIsSevere('running_without_tun'), isTrue);
    expect(runtimeStatusIsSevere('running_without_core'), isTrue);
    expect(runtimeStatusIsSevere('path_probe_all_failed'), isTrue);
    expect(runtimeStatusIsSevere('running_data_plane_unverified'), isFalse);
    expect(runtimeStatusIsSevere('path_probe_partial_failure'), isFalse);
    expect(runtimeStatusIsSevere('ready'), isFalse);
  });
}
