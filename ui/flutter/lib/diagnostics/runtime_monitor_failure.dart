/// Closed set for the most recent monitor failure. Never export the host's
/// message, claim, key, exception name or a value derived from those strings.
enum RuntimeMonitorFailureKind {
  missing,
  unknown,
  catalogSourceUnavailable,
  catalogStateChanged,
  catalogCapacity,
  planningSnapshotMismatch,
  routePlanSourceUnavailable,
  routePlanScheduling,
  routePlanRetryExhausted,
  admissionRejected,
  startDeadlineExceeded,
  runningDeadlineExceeded,
  deadlineUnavailable,
  eventActionFailed,
  probeActionFailed,
  metricActionFailed,
  observationReportFailed,
  targetReportFailed,
  dnsReportFailed,
  monitorDisconnected,
  shutdownReportFailed,
}

final _terminalHeader =
    RegExp(r'^(event|metric|probe): terminal=([A-Za-z]+)(?:[ ;]|$)');

/// Android wraps failures in a single event/probe terminal. Only inspect its
/// controlled header and known cause. Arbitrary nested messages are opaque.
RuntimeMonitorFailureKind runtimeMonitorFailureKind(String error) {
  final value = error.trim();
  if (value.isEmpty) return RuntimeMonitorFailureKind.missing;
  if (value.length > 8192 || value.contains(RegExp(r'[\r\n]'))) {
    return RuntimeMonitorFailureKind.unknown;
  }
  final terminal = _terminalHeader.firstMatch(value);
  if (terminal == null) {
    final detail = value.replaceFirst(RegExp(r'^(event|metric|probe): '), '');
    return _cause(detail) ?? RuntimeMonitorFailureKind.unknown;
  }
  switch (terminal[2]) {
    case 'ActionFailed':
      final separator = value.indexOf(';');
      if (separator >= 0) {
        final cause = _cause(value.substring(separator + 1).trim());
        if (cause != null) return cause;
      }
      return switch (terminal[1]) {
        'probe' => RuntimeMonitorFailureKind.probeActionFailed,
        'metric' => RuntimeMonitorFailureKind.metricActionFailed,
        _ => RuntimeMonitorFailureKind.eventActionFailed,
      };
    case 'StartDeadlineExceeded':
      return RuntimeMonitorFailureKind.startDeadlineExceeded;
    case 'RunningDeadlineExceededOutcomeUnknown':
      return RuntimeMonitorFailureKind.runningDeadlineExceeded;
    case 'RunningDeadlineUnavailableBeforeAction':
      return RuntimeMonitorFailureKind.deadlineUnavailable;
    case 'RejectedSynchronousExecution':
    case 'RejectedCapacity':
      return RuntimeMonitorFailureKind.admissionRejected;
    default:
      return RuntimeMonitorFailureKind.unknown;
  }
}

RuntimeMonitorFailureKind? _cause(String value) {
  if (value.startsWith('metric_sample_report_failed: ')) {
    return RuntimeMonitorFailureKind.metricActionFailed;
  }
  if (value.startsWith('RoutePlanSnapshot startup scheduling failed: ') ||
      value.startsWith('RoutePlanSnapshot scheduling failed: ') ||
      value.startsWith('RoutePlanSnapshot install admission rejected: ') ||
      value == 'RoutePlanSnapshot expiry deadline unavailable') {
    return RuntimeMonitorFailureKind.routePlanScheduling;
  }
  if (value.startsWith('event admission rejected: ') ||
      value.startsWith('probe admission rejected: ') ||
      value.startsWith('telemetry attachment rejected: ')) {
    return RuntimeMonitorFailureKind.admissionRejected;
  }
  return switch (value) {
    'runtime catalog: trusted native source is unavailable or changed' ||
    'runtime catalog: original read slot is unavailable' =>
      RuntimeMonitorFailureKind.catalogSourceUnavailable,
    'runtime catalog: committed state or issued authority differs' =>
      RuntimeMonitorFailureKind.catalogStateChanged,
    'runtime catalog: bounded capacity exceeded' =>
      RuntimeMonitorFailureKind.catalogCapacity,
    'runtime planning snapshot did not cover the reported Core state' ||
    'runtime planning context differs from local snapshot' ||
    'runtime plan source StateVersion differs' ||
    'runtime plan omitted source StateVersion' =>
      RuntimeMonitorFailureKind.planningSnapshotMismatch,
    'committed RoutePlanSnapshot source is unavailable or stale' ||
    'RoutePlanSnapshot startup source is unavailable' =>
      RuntimeMonitorFailureKind.routePlanSourceUnavailable,
    'RoutePlanSnapshot retry budget or deadline capacity exhausted' =>
      RuntimeMonitorFailureKind.routePlanRetryExhausted,
    'connection_observation_report_failed' =>
      RuntimeMonitorFailureKind.observationReportFailed,
    'target_observation_report_failed' =>
      RuntimeMonitorFailureKind.targetReportFailed,
    'dns_observation_report_failed' =>
      RuntimeMonitorFailureKind.dnsReportFailed,
    'command client disconnected' =>
      RuntimeMonitorFailureKind.monitorDisconnected,
    'shutdown observation report timed out' ||
    'shutdown observation reporter busy' ||
    'shutdown observation wait interrupted' ||
    'shutdown observation report failed' =>
      RuntimeMonitorFailureKind.shutdownReportFailed,
    _ => null,
  };
}
