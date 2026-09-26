import '../bridge/models.dart';
import 'status_classifier.dart';
import 'value_formatters.dart';

enum TunnelStatusTone { normal, running, error }

enum TunnelStatusIconKind { info, verified }

class TunnelStatusSummary {
  const TunnelStatusSummary({
    required this.state,
    required this.message,
    required this.tone,
    required this.icon,
  });

  final TunnelLifecycleStateView state;
  final String message;
  final TunnelStatusTone tone;
  final TunnelStatusIconKind icon;
}

TunnelStatusSummary tunnelStatusSummary(
  TunnelStatusView status, {
  required String healthState,
}) {
  final state = status.lifecycle.state;
  final running = state == TunnelLifecycleStateView.running;
  final failed = state == TunnelLifecycleStateView.failed;
  final verified = running && healthState == 'ready';
  final degraded = running && runtimeStatusIsSevere(healthState);
  return TunnelStatusSummary(
    state: state,
    message: status.lifecycle.message,
    tone: failed || degraded
        ? TunnelStatusTone.error
        : verified
            ? TunnelStatusTone.running
            : TunnelStatusTone.normal,
    icon: verified ? TunnelStatusIconKind.verified : TunnelStatusIconKind.info,
  );
}

enum TunnelDiagnosticMetricKey {
  profile,
  clashApi,
  elapsed,
  startRequest,
  startLimit,
  serviceActive,
  tunActive,
  commandServerActive,
  runtimeMonitorActive,
  androidRuntime,
  device,
  deviceAbis,
  batteryOptimization,
  lastError,
}

enum TunnelDiagnosticMetricValueKind {
  text,
  activeState,
  batteryOptimization,
  statusMessage,
}

class TunnelDiagnosticMetricValue {
  const TunnelDiagnosticMetricValue.text(this.text)
      : kind = TunnelDiagnosticMetricValueKind.text,
        boolValue = null;

  const TunnelDiagnosticMetricValue.activeState(bool active)
      : kind = TunnelDiagnosticMetricValueKind.activeState,
        text = '',
        boolValue = active;

  const TunnelDiagnosticMetricValue.batteryOptimization(bool exempt)
      : kind = TunnelDiagnosticMetricValueKind.batteryOptimization,
        text = '',
        boolValue = exempt;

  const TunnelDiagnosticMetricValue.statusMessage(this.text)
      : kind = TunnelDiagnosticMetricValueKind.statusMessage,
        boolValue = null;

  final TunnelDiagnosticMetricValueKind kind;
  final String text;
  final bool? boolValue;
}

class TunnelDiagnosticMetric {
  const TunnelDiagnosticMetric({
    required this.key,
    required this.value,
  });

  final TunnelDiagnosticMetricKey key;
  final TunnelDiagnosticMetricValue value;
}

List<TunnelDiagnosticMetric> tunnelDiagnosticMetrics({
  required TunnelStatusView status,
  required HostDiagnosticsView? hostDiagnostics,
  String profileName = '',
  bool desktopHost = false,
}) {
  final lifecycle = status.lifecycle;
  final runtime = status.runtime;
  final transition = runtime.transition;
  final endpoint = runtime.controlEndpoint;
  final monitor = runtime.monitor;
  final android = hostDiagnostics?.android;
  final androidOs = android?.os;
  final androidDevice = android?.device;
  final batteryOptimization = android?.batteryOptimization;
  final lastError = lifecycle.failure?.message ??
      lifecycle.artifactApply.failure?.message ??
      monitor?.lastError ??
      '';
  return [
    if (profileName.trim().isNotEmpty)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.profile,
        value: TunnelDiagnosticMetricValue.text(profileName.trim()),
      ),
    if ((endpoint?.port ?? 0) > 0)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.clashApi,
        value: TunnelDiagnosticMetricValue.text('${endpoint!.port}'),
      ),
    if ((runtime.activeElapsedMs ?? 0) > 0)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.elapsed,
        value: TunnelDiagnosticMetricValue.text(
          formatDurationMs(runtime.activeElapsedMs!),
        ),
      ),
    if ((transition.elapsedMs ?? 0) > 0)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.startRequest,
        value: TunnelDiagnosticMetricValue.text(
          formatDurationMs(transition.elapsedMs!),
        ),
      ),
    if ((transition.elapsedMs ?? 0) > 0 && (transition.timeoutMs ?? 0) > 0)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.startLimit,
        value: TunnelDiagnosticMetricValue.text(
          formatDurationMs(transition.timeoutMs!),
        ),
      ),
    if (runtime.hostRuntimeActive case final active?)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.serviceActive,
        value: TunnelDiagnosticMetricValue.activeState(active),
      ),
    if (runtime.ingressActive case final active?)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.tunActive,
        value: TunnelDiagnosticMetricValue.activeState(active),
      ),
    if (runtime.proxyEngineActive(desktopHost: desktopHost) case final active?)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.commandServerActive,
        value: TunnelDiagnosticMetricValue.activeState(active),
      ),
    if (monitor != null)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.runtimeMonitorActive,
        value: TunnelDiagnosticMetricValue.activeState(
          monitor.connectionState ==
              RuntimeMonitorConnectionStateView.connected,
        ),
      ),
    if (androidOs != null && androidOs.label.isNotEmpty)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.androidRuntime,
        value: TunnelDiagnosticMetricValue.text(androidOs.label),
      ),
    if (androidDevice != null && androidDevice.label.isNotEmpty)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.device,
        value: TunnelDiagnosticMetricValue.text(androidDevice.label),
      ),
    if (androidDevice != null && androidDevice.supportedAbis.isNotEmpty)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.deviceAbis,
        value: TunnelDiagnosticMetricValue.text(
          androidDevice.supportedAbis.join(', '),
        ),
      ),
    if (batteryOptimization == AndroidBatteryOptimizationStateView.exempt ||
        batteryOptimization == AndroidBatteryOptimizationStateView.notExempt)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.batteryOptimization,
        value: TunnelDiagnosticMetricValue.batteryOptimization(
          batteryOptimization == AndroidBatteryOptimizationStateView.exempt,
        ),
      ),
    if (lastError.isNotEmpty)
      TunnelDiagnosticMetric(
        key: TunnelDiagnosticMetricKey.lastError,
        value: TunnelDiagnosticMetricValue.statusMessage(lastError),
      ),
  ];
}
