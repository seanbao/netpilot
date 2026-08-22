import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_status_summary.dart';

void main() {
  test('summarizes typed tunnel lifecycle tone and icon', () {
    final running = tunnelStatusSummary(
      status(
        state: TunnelLifecycleStateView.running,
        message: 'VPN running',
      ),
      healthState: 'ready',
    );
    expect(running.tone, TunnelStatusTone.running);
    expect(running.icon, TunnelStatusIconKind.verified);
    expect(running.state, TunnelLifecycleStateView.running);
    expect(running.message, 'VPN running');

    final failed = tunnelStatusSummary(
      status(
        state: TunnelLifecycleStateView.failed,
        message: 'start failed',
      ),
      healthState: 'error',
    );
    expect(failed.tone, TunnelStatusTone.error);
    expect(failed.icon, TunnelStatusIconKind.info);

    final stopped = tunnelStatusSummary(
      TunnelStatusView.stopped(),
      healthState: 'stopped',
    );
    expect(stopped.tone, TunnelStatusTone.normal);
    expect(stopped.icon, TunnelStatusIconKind.info);
  });

  test('only marks a verified data plane as verified', () {
    final running = status(state: TunnelLifecycleStateView.running);

    final unverified = tunnelStatusSummary(
      running,
      healthState: 'running_data_plane_unverified',
    );
    final degraded = tunnelStatusSummary(
      running,
      healthState: 'running_without_tun',
    );

    expect(unverified.tone, TunnelStatusTone.normal);
    expect(unverified.icon, TunnelStatusIconKind.info);
    expect(degraded.tone, TunnelStatusTone.error);
    expect(degraded.icon, TunnelStatusIconKind.info);
  });

  test('builds ordered metrics from status and independent host diagnostics',
      () {
    final metrics = tunnelDiagnosticMetrics(
      profileName: '日常配置',
      status: status(
        state: TunnelLifecycleStateView.running,
        message: 'native_start_request_timeout',
        profileId: 'profile_1234567890abcdef',
        runtime: const TunnelRuntimeView(
          transition: TunnelTransitionView(
            phase: TunnelTransitionPhaseView.requestingHostRuntime,
            elapsedMs: 500,
            timeoutMs: 65000,
          ),
          controlEndpoint: TunnelControlEndpointView(port: 39100),
          activeElapsedMs: 1500,
          hostRuntimeActive: true,
          ingressActive: false,
          controlEndpointActive: true,
          monitor: RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.failed,
          ),
        ),
      ),
      hostDiagnostics: HostDiagnosticsView(
        platform: AndroidHostDiagnosticsView(
          os: const AndroidOsDiagnosticsView(sdkInt: 36, release: '16'),
          device: AndroidDeviceDiagnosticsView(
            manufacturer: 'OPPO',
            model: 'PLP120',
            supportedAbis: ['arm64-v8a'],
          ),
          batteryOptimization: AndroidBatteryOptimizationStateView.notExempt,
        ),
      ),
    );

    expect(metrics.map((metric) => metric.key), [
      TunnelDiagnosticMetricKey.profile,
      TunnelDiagnosticMetricKey.clashApi,
      TunnelDiagnosticMetricKey.elapsed,
      TunnelDiagnosticMetricKey.startRequest,
      TunnelDiagnosticMetricKey.startLimit,
      TunnelDiagnosticMetricKey.serviceActive,
      TunnelDiagnosticMetricKey.tunActive,
      TunnelDiagnosticMetricKey.commandServerActive,
      TunnelDiagnosticMetricKey.runtimeMonitorActive,
      TunnelDiagnosticMetricKey.androidRuntime,
      TunnelDiagnosticMetricKey.device,
      TunnelDiagnosticMetricKey.deviceAbis,
      TunnelDiagnosticMetricKey.batteryOptimization,
      TunnelDiagnosticMetricKey.lastError,
    ]);

    expect(valueFor(metrics, TunnelDiagnosticMetricKey.profile).text, '日常配置');
    expect(valueFor(metrics, TunnelDiagnosticMetricKey.clashApi).text, '39100');
    expect(valueFor(metrics, TunnelDiagnosticMetricKey.elapsed).text, '2s');
    expect(valueFor(metrics, TunnelDiagnosticMetricKey.startRequest).text,
        '500ms');
    expect(
        valueFor(metrics, TunnelDiagnosticMetricKey.startLimit).text, '1m 5s');
    expect(valueFor(metrics, TunnelDiagnosticMetricKey.androidRuntime).text,
        'Android 16 / SDK 36');
    expect(valueFor(metrics, TunnelDiagnosticMetricKey.device).text,
        'OPPO PLP120');

    final service = valueFor(metrics, TunnelDiagnosticMetricKey.serviceActive);
    expect(service.kind, TunnelDiagnosticMetricValueKind.activeState);
    expect(service.boolValue, isTrue);

    final tun = valueFor(metrics, TunnelDiagnosticMetricKey.tunActive);
    expect(tun.kind, TunnelDiagnosticMetricValueKind.activeState);
    expect(tun.boolValue, isFalse);

    final battery =
        valueFor(metrics, TunnelDiagnosticMetricKey.batteryOptimization);
    expect(battery.kind, TunnelDiagnosticMetricValueKind.batteryOptimization);
    expect(battery.boolValue, isFalse);

    final lastError = valueFor(metrics, TunnelDiagnosticMetricKey.lastError);
    expect(lastError.kind, TunnelDiagnosticMetricValueKind.statusMessage);
    expect(lastError.text, 'native_start_request_timeout');
  });

  test('omits uncollected runtime and host metrics', () {
    final metrics = tunnelDiagnosticMetrics(
      status: TunnelStatusView.stopped(),
      hostDiagnostics: null,
    );

    expect(metrics, isEmpty);
  });

  test('does not expose an internal profile id as a user-facing metric', () {
    final metrics = tunnelDiagnosticMetrics(
      status: status(
        state: TunnelLifecycleStateView.running,
        profileId: 'profile_1234567890abcdef',
      ),
      hostDiagnostics: null,
    );

    expect(
      metrics
          .where((metric) => metric.key == TunnelDiagnosticMetricKey.profile),
      isEmpty,
    );
  });
}

TunnelStatusView status({
  required TunnelLifecycleStateView state,
  String message = '',
  String? profileId,
  TunnelRuntimeView runtime = const TunnelRuntimeView(
    transition: TunnelTransitionView(phase: TunnelTransitionPhaseView.idle),
  ),
}) {
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: state,
      session: const TunnelSessionIdentityView.absent(),
      artifactApply: const TunnelArtifactApplyView.notRequired(),
      profileId: profileId,
      failure: message.isEmpty
          ? null
          : TunnelFailureView.local(
              message: message,
              retryable: false,
            ),
    ),
    runtime: runtime,
  );
}

TunnelDiagnosticMetricValue valueFor(
  List<TunnelDiagnosticMetric> metrics,
  TunnelDiagnosticMetricKey key,
) {
  return metrics.firstWhere((metric) => metric.key == key).value;
}
