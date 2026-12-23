import '../app_strings.dart';
import '../bridge/models.dart';
import 'compiled_rule_presentation.dart';
import 'diagnostic_findings.dart';
import 'diagnostic_export_policy.dart';
import 'domain_filter.dart';
import 'effective_rule_stack.dart';
import 'rule_explanation.dart';
import 'runtime_monitor_failure.dart';
import 'runtime_session_scope.dart';
import 'runtime_traffic_summary.dart';
import 'startup_self_test_state.dart';
import 'system_diagnostics.dart';

final class DiagnosticReportRenderContextV1 {
  DiagnosticReportRenderContextV1({
    required this.strings,
    required this.languageTag,
    required this.evidenceLevel,
    required this.runtimeObservationExportLimit,
    required this.runtimeMetricSampleExportLimit,
    required this.generatedAtUnixMs,
  }) {
    if (languageTag != strings.language.code) {
      throw const FormatException(
        'diagnostic report language tag does not match its strings',
      );
    }
    if (runtimeObservationExportLimit < 0 ||
        runtimeMetricSampleExportLimit < 0) {
      throw const FormatException(
        'diagnostic report export limits must be non-negative',
      );
    }
    if (generatedAtUnixMs <= 0) {
      throw const FormatException(
        'diagnostic report generation time must be positive',
      );
    }
  }

  final AppStrings strings;
  final String languageTag;
  final DiagnosticExportEvidenceLevel evidenceLevel;
  final int runtimeObservationExportLimit;
  final int runtimeMetricSampleExportLimit;
  final int generatedAtUnixMs;

  DateTime get generatedAt =>
      DateTime.fromMillisecondsSinceEpoch(generatedAtUnixMs);
  String get generatedAtIso => generatedAt.toIso8601String();
  int get nowSeconds => generatedAtUnixMs ~/ 1000;
}

class DiagnosticReportInput {
  const DiagnosticReportInput({
    required this.renderContext,
    required this.status,
    required this.hostDiagnostics,
    required this.profile,
    required this.runtimeConfig,
    required this.pathProbeResult,
    required this.smartRouting,
    this.smartRoutingAuthority = '',
    required this.compiledWarnings,
    required this.compiledRuntimeRules,
    this.compiledConfigHash = '',
    required this.notificationPermission,
    this.startupSelfTestOutcome,
    this.startupSelfTestError = '',
    this.startupSelfTestAttemptCount = 0,
  });

  final DiagnosticReportRenderContextV1 renderContext;
  final TunnelStatusView status;
  final HostDiagnosticsView? hostDiagnostics;
  final ProfileView? profile;
  final RuntimeConfigView? runtimeConfig;
  final PathProbeResultView? pathProbeResult;
  final bool? smartRouting;
  final String smartRoutingAuthority;
  final List<String> compiledWarnings;
  final List<CompiledRuntimeRuleView> compiledRuntimeRules;
  final String compiledConfigHash;
  final NotificationPermissionView? notificationPermission;
  final StartupSelfTestOutcome? startupSelfTestOutcome;
  final String startupSelfTestError;
  final int startupSelfTestAttemptCount;

  AppStrings get t => renderContext.strings;
  DiagnosticExportEvidenceLevel get exportEvidenceLevel =>
      renderContext.evidenceLevel;
  int get runtimeObservationExportLimit =>
      renderContext.runtimeObservationExportLimit;
  int get runtimeMetricSampleExportLimit =>
      renderContext.runtimeMetricSampleExportLimit;
  String get generatedAtIso => renderContext.generatedAtIso;
  int get nowSeconds => renderContext.nowSeconds;
}

typedef _RouteLabel = String Function(String);

String buildDiagnosticReport(DiagnosticReportInput input) {
  // A subscription can put arbitrary text in an adapter name. Local aliases
  // preserve path and chain relationships without persisting an identifier.
  final aliases = <String, String>{};
  String routeLabel(String name) {
    if (const {'', 'DIRECT', 'REJECT', 'REJECT-DROP', 'PASS'}.contains(name)) {
      return name;
    }
    return aliases.putIfAbsent(name, () => 'route-${aliases.length + 1}');
  }

  final t = input.t;
  final status = input.status;
  final lifecycle = status.lifecycle;
  final runtime = status.runtime;
  final transition = runtime.transition;
  final monitor = runtime.monitor;
  final hostDiagnostics = input.hostDiagnostics;
  final profile = input.profile;
  final runtimeConfig = input.runtimeConfig;
  final pathProbeResult = input.pathProbeResult;
  final state = diagnosticState(
    status,
    pathProbeResult,
    runtimeConfig: runtimeConfig,
    desktopHost: t.isDesktop,
  );
  final diagnosticAction = t.diagnosticNextAction(
    state,
    message: lifecycle.message,
  );
  final findings = diagnosticFindings(
    t: t,
    profile: profile,
    runtimeConfig: runtimeConfig,
    smartRouting: input.smartRouting,
    compileWarningCount: input.compiledWarnings.length,
    tunnelStatus: status,
    hostDiagnostics: hostDiagnostics,
    notificationPermission: input.notificationPermission,
    pathProbeResult: pathProbeResult,
    nowSeconds: input.nowSeconds,
  );
  final generatedAt = input.generatedAtIso;
  final lines = <String>[
    'NetPilot diagnostics',
    'generated_at=$generatedAt',
    ...diagnosticExportPolicyLines(input.exportEvidenceLevel,
        desktop: t.isDesktop),
    if (t.isDesktop) ...[
      'desktop_platform=${t.desktopPlatform!.name}',
      if (runtime.ingressActive case final active?)
        'desktop_ingress_active=$active',
      if (runtime.nativeOwnerConfirmed case final confirmed?)
        'desktop_native_owner_confirmed=$confirmed',
    ],
    'diagnostic_state=${diagnosticValue(state)}',
    if (diagnosticAction.isNotEmpty)
      'diagnostic_next_action=${diagnosticFreeTextValue(diagnosticAction)}',
    ..._hostDiagnosticEnvelopeLines(
      hostDiagnostics,
      input.exportEvidenceLevel,
    ),
    'diagnostic_findings=${findings.length}',
    for (var index = 0; index < findings.length; index++) ...[
      'diagnostic_finding_${index + 1}_key=${diagnosticValue(findings[index].key)}',
      'diagnostic_finding_${index + 1}_severity=${diagnosticValue(findings[index].severity.name)}',
      'diagnostic_finding_${index + 1}_title=${diagnosticFreeTextValue(findings[index].title)}',
      'diagnostic_finding_${index + 1}_detail=${diagnosticFreeTextValue(_diagnosticFindingDetail(input, findings[index]))}',
      if (findings[index].action.isNotEmpty)
        'diagnostic_finding_${index + 1}_action=${diagnosticFreeTextValue(findings[index].action)}',
    ],
    'status=${lifecycle.state.wireName}',
    if (input.exportEvidenceLevel.includesConnectionEvidence &&
        lifecycle.message.isNotEmpty)
      'message=${diagnosticFreeTextValue(lifecycle.message)}',
    if (!input.exportEvidenceLevel.includesConnectionEvidence &&
        lifecycle.message.isNotEmpty)
      'message_present=true',
    'smart_routing_available=${input.smartRouting != null}',
    if (input.smartRouting case final smartRouting?)
      'smart_routing=$smartRouting',
    if (input.smartRouting != null && input.smartRoutingAuthority.isNotEmpty)
      'smart_routing_authority=${diagnosticValue(input.smartRoutingAuthority)}',
    if (input.exportEvidenceLevel.includesConnectionEvidence)
      if (lifecycle.profileId case final profileId?)
        'tunnel_profile_id=${diagnosticValue(profileId)}',
    if (runtime.controlEndpoint?.port case final port?) 'clash_port=$port',
    if (runtime.activeElapsedMs case final elapsedMs?) 'elapsed_ms=$elapsedMs',
    'tunnel_transition_phase=${_diagnosticEnumName(transition.phase)}',
    if (transition.startedAt case final startedAt?)
      'tunnel_transition_started_at=$startedAt',
    if (transition.elapsedMs case final elapsedMs?)
      'start_request_elapsed_ms=$elapsedMs',
    if (transition.timeoutMs case final timeoutMs?)
      'start_request_timeout_ms=$timeoutMs',
    if (runtime.hostRuntimeActive case final active?) 'service_active=$active',
    if (!t.isDesktop)
      if (runtime.ingressActive case final active?) 'tun_active=$active',
    if (runtime.controlEndpointActive case final active?)
      'command_server_active=$active',
    if (runtime.nativeOwnerConfirmed case final confirmed?)
      'native_owner_confirmed=$confirmed',
    if (runtime.controlEndpoint?.host case final host?) ...[
      if (input.exportEvidenceLevel.includesConnectionEvidence)
        'control_endpoint_host=${diagnosticValue(host)}',
      if (!input.exportEvidenceLevel.includesConnectionEvidence)
        'control_endpoint_host_present=${host.trim().isNotEmpty}',
      if (!input.exportEvidenceLevel.includesConnectionEvidence)
        'control_endpoint_host_loopback=${_isLoopbackDiagnosticHost(host)}',
    ],
    if (runtime.observedAt case final observedAt?)
      'tunnel_runtime_observed_at=$observedAt',
    if (runtime.activeSince case final activeSince?)
      'tunnel_runtime_active_since=$activeSince',
    'startup_self_test_available=${input.startupSelfTestOutcome != null}',
    if (input.startupSelfTestOutcome case final outcome?)
      'startup_self_test_outcome=${outcome.name}',
    if (input.startupSelfTestOutcome != null)
      'startup_self_test_attempt_count=${input.startupSelfTestAttemptCount}',
    if (input.startupSelfTestOutcome != null &&
        input.exportEvidenceLevel.includesConnectionEvidence &&
        input.startupSelfTestError.isNotEmpty)
      'startup_self_test_error=${diagnosticFreeTextValue(input.startupSelfTestError)}',
    if (input.startupSelfTestOutcome != null &&
        !input.exportEvidenceLevel.includesConnectionEvidence &&
        input.startupSelfTestError.isNotEmpty)
      'startup_self_test_error_present=true',
    if (monitor != null)
      ..._runtimeMonitorLines(routeLabel, monitor, input.exportEvidenceLevel),
    'runtime_apply_state=${_runtimeApplyStateValue(lifecycle.artifactApply.state)}',
    if (lifecycle.artifactApply.targetCoreStateVersion case final target?)
      'runtime_apply_target_core_state_version=$target',
    if (lifecycle.artifactApply.appliedCoreStateVersion case final applied?)
      'runtime_apply_applied_core_state_version=$applied',
    if (input.exportEvidenceLevel.includesConnectionEvidence)
      if (lifecycle.artifactApply.failure?.message case final error?)
        'runtime_apply_error=${diagnosticFreeTextValue(error)}',
    if (!input.exportEvidenceLevel.includesConnectionEvidence &&
        lifecycle.artifactApply.failure?.message != null)
      'runtime_apply_error_present=true',
    'runtime_apply_recovery_required=${lifecycle.artifactApply.recoveryRequired}',
    'tunnel_session_identity_state=${_sessionIdentityState(lifecycle.session)}',
    // Keep the old key for parsers that already consume it, but use an identity
    // value rather than claiming that a persisted cursor means an active VPN.
    'tunnel_session_phase=${_sessionIdentityState(lifecycle.session)}',
    if (lifecycle.hostStateVersion case final version?)
      'host_state_version=$version',
    if (lifecycle.sessionCursor case final session?) ...[
      // The opaque ID is an equality capability, not diagnostic payload. Keep the
      // stable key for downstream parsers while preventing cross-export correlation.
      'tunnel_session_opaque_id=<redacted>',
      'tunnel_session_generation=${session.generation}',
      'tunnel_session_revision=${session.revision}',
      'tunnel_session_updated_at=${session.updatedAt}',
    ],
    if (lifecycle.artifactApply.desiredArtifact case final artifact?) ...[
      'desired_artifact_config_sha256=${artifact.configSha256}',
      'desired_artifact_source_state_version=${artifact.sourceStateVersion}',
      if (artifact.smartRouting case final smartRouting?)
        'desired_artifact_smart_routing=$smartRouting',
    ],
    if (lifecycle.artifactApply.appliedArtifact case final artifact?) ...[
      'applied_artifact_config_sha256=${artifact.configSha256}',
      'applied_artifact_source_state_version=${artifact.sourceStateVersion}',
      if (artifact.smartRouting case final smartRouting?)
        'applied_artifact_smart_routing=$smartRouting',
    ],
    if (lifecycle.corruptSnapshot case final snapshot?) ...[
      'corrupt_snapshot_sha256=${snapshot.sha256}',
      'corrupt_snapshot_size_bytes=${snapshot.sizeBytes}',
    ],
    ..._uiDiagnosticLines(
      hostDiagnostics?.ui,
      input.exportEvidenceLevel,
    ),
    ..._androidLines(
      hostDiagnostics?.android,
      input.exportEvidenceLevel,
    ),
    if (input.exportEvidenceLevel.includesConnectionEvidence)
      if (lifecycle.failure?.message case final error?)
        'last_error=${diagnosticFreeTextValue(error)}',
    if (!input.exportEvidenceLevel.includesConnectionEvidence &&
        lifecycle.failure?.message != null)
      'last_error_present=true',
    'runtime_event_count=${runtime.events.length}',
    for (var index = 0; index < runtime.events.length; index++)
      ..._runtimeEventLines(
        runtime.events[index],
        index,
        input.exportEvidenceLevel,
      ),
    ..._compileLines(routeLabel, input),
  ];
  if (pathProbeResult != null) {
    lines.addAll(_pathProbeLines(
        routeLabel, pathProbeResult, input.exportEvidenceLevel));
  }
  final notificationPermission = input.notificationPermission;
  if (notificationPermission != null) {
    lines.addAll([
      'notification_required=${notificationPermission.required}',
      'notification_granted=${notificationPermission.granted}',
    ]);
  }
  if (profile != null) {
    lines.addAll(_profileLines(profile, input.exportEvidenceLevel));
  }
  if (runtimeConfig != null) {
    lines.addAll(_runtimeConfigLines(routeLabel, input, runtimeConfig));
  }
  return lines.join('\n');
}

String _diagnosticFindingDetail(
  DiagnosticReportInput input,
  DiagnosticFinding finding,
) {
  if (!input.exportEvidenceLevel.includesConnectionEvidence &&
      finding.key == 'runtime_data_stale') {
    return input.t.diagnosticRuntimeDataStaleSummary;
  }
  if (!input.exportEvidenceLevel.includesConnectionEvidence) {
    switch (finding.key) {
      case 'runtime_apply_pending':
        return input.t.runtimeApplyPendingDetail('');
      case 'runtime_apply_failed':
        return input.t.runtimeApplyFailed('');
      case 'android_runtime_diagnostics_partial':
        final count = input.hostDiagnostics?.collectionIssues
                .where(
                  (issue) =>
                      issue.section == HostDiagnosticSectionView.platform,
                )
                .length ??
            0;
        return input.t.diagnosticAndroidRuntimeDiagnosticsPartial(count, '');
      case 'runtime_monitor_report_failures':
        return input.t.diagnosticRuntimeMonitorReportFailures(
          input.status.runtime.monitor?.reportFailures ?? 0,
          '',
        );
      default:
        if (finding.key.startsWith('android_process_exit_')) {
          return input.t.diagnosticAndroidProcessExit(
            finding.key.substring('android_process_exit_'.length),
            '',
          );
        }
    }
  }
  return finding.detail;
}

String _runtimeApplyStateValue(TunnelArtifactApplyStateView state) {
  return switch (state) {
    TunnelArtifactApplyStateView.notRequired => 'not_required',
    TunnelArtifactApplyStateView.pending => 'pending',
    TunnelArtifactApplyStateView.applied => 'applied',
    TunnelArtifactApplyStateView.failed => 'failed',
  };
}

String diagnosticValue(String value) {
  return value.replaceAll(RegExp(r'\s+'), ' ').trim();
}

/// Free-form producer text has no complete, typed privacy grammar. Export a
/// stable presence marker instead of relying on a best-effort secret regex.
String diagnosticFreeTextValue(String value) {
  return diagnosticValue(value).isEmpty ? '' : '<redacted-free-text>';
}

String _diagnosticProbeExpected(String value) =>
    isStandardProbeExpectation(value) ? value : diagnosticFreeTextValue(value);

String diagnosticUrlValue(String value) {
  final normalized = diagnosticValue(value);
  final schemeSeparator = normalized.indexOf('://');
  if (schemeSeparator <= 0) {
    return '<redacted-invalid-url>';
  }
  final scheme = normalized.substring(0, schemeSeparator);
  if (!const {'http', 'https'}.contains(scheme.toLowerCase())) {
    return '<redacted-invalid-url>';
  }
  try {
    final authorityStart = schemeSeparator + 3;
    var authorityEnd = normalized.length;
    for (final delimiter in const ['/', '?', '#']) {
      final offset = normalized.indexOf(delimiter, authorityStart);
      if (offset >= 0 && offset < authorityEnd) {
        authorityEnd = offset;
      }
    }
    final rawAuthority = normalized.substring(authorityStart, authorityEnd);
    var decodedAuthority = rawAuthority;
    for (var pass = 0; pass < 8; pass++) {
      final next = Uri.decodeComponent(decodedAuthority);
      if (next == decodedAuthority) {
        break;
      }
      decodedAuthority = next;
    }
    // Do not let arbitrarily nested percent-encoding hide userinfo from the
    // authority parser. Eight decoding passes cover ordinary nested input; any
    // remaining escape is rejected instead of exported ambiguously.
    if (decodedAuthority.contains('%')) {
      return '<redacted-invalid-url>';
    }
    final safeAuthority = decodedAuthority.contains('@')
        ? decodedAuthority.substring(decodedAuthority.lastIndexOf('@') + 1)
        : decodedAuthority;
    if (safeAuthority.isEmpty ||
        !RegExp(r'^[\x21-\x7e]+$').hasMatch(safeAuthority) ||
        RegExp(r'[/\\?#]').hasMatch(safeAuthority)) {
      return '<redacted-invalid-url>';
    }
    final candidate = '$scheme://$safeAuthority';
    final parsed = Uri.tryParse(candidate);
    if (parsed == null ||
        !parsed.hasScheme ||
        parsed.host.isEmpty ||
        parsed.userInfo.isNotEmpty) {
      return '<redacted-invalid-url>';
    }
    final port = parsed.hasPort ? parsed.port : null;
    if (port != null && (port < 1 || port > 65535)) {
      return '<redacted-invalid-url>';
    }
    // A URL path has no typed privacy grammar and can embed API keys, signed
    // routes, or arbitrarily encoded credentials. Keep only origin evidence.
    return Uri(
      scheme: parsed.scheme,
      host: parsed.host,
      port: port,
    ).toString();
  } on FormatException {
    return '<redacted-invalid-url>';
  } on ArgumentError {
    return '<redacted-invalid-url>';
  }
}

bool _isLoopbackDiagnosticHost(String value) {
  final normalized = value.trim().toLowerCase();
  return normalized == 'localhost' ||
      normalized == '127.0.0.1' ||
      normalized == '::1' ||
      normalized == '[::1]';
}

String diagnosticMatchKey(String kind, String value) {
  final normalizedKind = kind.trim().toUpperCase();
  final normalizedValue = value.trim();
  return normalizedValue.isEmpty
      ? normalizedKind
      : '$normalizedKind $normalizedValue';
}

List<String> _hostDiagnosticEnvelopeLines(
  HostDiagnosticsView? diagnostics,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  if (diagnostics == null) {
    return const ['host_diagnostics_available=false'];
  }
  final app = diagnostics.app;
  final platformIssues = diagnostics.collectionIssues
      .where((issue) => issue.section == HostDiagnosticSectionView.platform)
      .toList(growable: false);
  return [
    'host_diagnostics_available=true',
    if (diagnostics.observedAt case final value?)
      'host_diagnostics_observed_at=$value',
    if (app?.applicationId case final value?)
      if (value.isNotEmpty) 'application_id=${diagnosticValue(value)}',
    if (app?.versionName case final value?)
      if (value.isNotEmpty)
        'application_version_name=${diagnosticValue(value)}',
    if (app?.versionCode case final value?) 'application_version_code=$value',
    'host_diagnostic_collection_issue_count=${diagnostics.collectionIssues.length}',
    for (var index = 0; index < diagnostics.collectionIssues.length; index++)
      ..._collectionIssueLines(
        diagnostics.collectionIssues[index],
        index,
        evidenceLevel,
      ),
    if (platformIssues.isNotEmpty) ...[
      'android_runtime_diagnostics_error_count=${platformIssues.length}',
      if (evidenceLevel.includesConnectionEvidence)
        'android_runtime_diagnostics_last_error=${diagnosticFreeTextValue(platformIssues.map((issue) => issue.message).join('; '))}',
    ],
  ];
}

List<String> _collectionIssueLines(
  HostDiagnosticCollectionIssueView issue,
  int index,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  final prefix = 'host_diagnostic_collection_issue_${index + 1}';
  return [
    '${prefix}_section=${_diagnosticEnumName(issue.section)}',
    '${prefix}_code=${issue.code}',
    if (evidenceLevel.includesConnectionEvidence)
      '${prefix}_message=${diagnosticFreeTextValue(issue.message)}',
    if (!evidenceLevel.includesConnectionEvidence && issue.message.isNotEmpty)
      '${prefix}_message_present=true',
    '${prefix}_retryable=${issue.retryable}',
  ];
}

List<String> _uiDiagnosticLines(
  UiHostDiagnosticsView? ui,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  if (ui == null) {
    return const [];
  }
  return [
    ..._uiSessionLines(
      ui.currentSession,
      evidenceLevel: evidenceLevel,
      previous: false,
    ),
    ..._uiFrameLines(ui.currentFrames, previous: false),
    ..._pointerInputLines(
      ui.currentInput,
      prefix: 'flutter_input',
    ),
    ..._uiSessionLines(
      ui.previousSession,
      evidenceLevel: evidenceLevel,
      previous: true,
    ),
    ..._uiFrameLines(ui.previousFrames, previous: true),
    ..._pointerInputLines(
      ui.previousInput,
      prefix: 'flutter_previous_session_input',
    ),
    ..._uiWatchdogLines(ui.watchdog, evidenceLevel),
    ..._uiTelemetryOwnerLines(ui.telemetryOwner),
  ];
}

List<String> _uiTelemetryOwnerLines(
  UiTelemetryOwnerDiagnosticsView? owner,
) {
  if (owner == null) {
    return const [];
  }
  return [
    'ui_telemetry_owner_state=${_diagnosticEnumName(owner.state)}',
    'ui_telemetry_owner_generation=${owner.ownerGeneration}',
    if (owner.activeClaimId case final value?)
      'ui_telemetry_active_claim=$value',
    if (owner.lastTerminal case final value?)
      'ui_telemetry_last_terminal=${_diagnosticEnumName(value)}',
    'ui_telemetry_accepted_count=${owner.acceptedCount}',
    'ui_telemetry_rejected_count=${owner.rejectedCount}',
    'ui_telemetry_start_timeout_count=${owner.startTimeoutCount}',
    'ui_telemetry_running_timeout_count=${owner.runningTimeoutCount}',
    'ui_telemetry_late_completion_count=${owner.lateCompletionCount}',
    'ui_telemetry_lane_rotation_count=${owner.laneRotationCount}',
    'ui_telemetry_lane_exhaustion_count=${owner.laneExhaustionCount}',
    'ui_telemetry_terminal_callback_error_count=${owner.terminalCallbackErrorCount}',
  ];
}

List<String> _uiSessionLines(
  UiSessionDiagnosticsView? session, {
  required DiagnosticExportEvidenceLevel evidenceLevel,
  required bool previous,
}) {
  if (session == null) {
    return const [];
  }
  final prefix = previous ? 'flutter_previous_session' : 'flutter_heartbeat';
  final idKey = previous ? 'flutter_previous_session_id' : 'flutter_session_id';
  final startedAtKey = previous
      ? 'flutter_previous_session_started_at'
      : 'flutter_session_started_at';
  return [
    if (session.sessionId case final value?)
      if (value.isNotEmpty)
        '$idKey=${evidenceLevel.includesConnectionEvidence ? diagnosticValue(value) : '<redacted>'}',
    if (session.sequence case final value?) '${prefix}_sequence=$value',
    if (session.startedAt case final value?) '$startedAtKey=$value',
    if (session.lastHeartbeatAt case final value?) '${prefix}_last_at=$value',
    if (session.lastForegroundAt case final value?)
      '${prefix}_last_foreground_at=$value',
    if (session.heartbeatCount case final value?) '${prefix}_count=$value',
    if (session.lastHeartbeatGapMs case final value?)
      '${prefix}_last_gap_ms=$value',
    if (session.maxHeartbeatGapMs case final value?)
      '${prefix}_max_gap_ms=$value',
    if (session.lastEventLoopLagMs case final value?)
      '${prefix}_last_lag_ms=$value',
    if (session.maxEventLoopLagMs case final value?)
      '${prefix}_max_lag_ms=$value',
    if (session.maxForegroundGapMs case final value?)
      '${prefix}_max_foreground_gap_ms=$value',
    if (session.tabIndex case final value?) '${prefix}_tab_index=$value',
    if (session.busy case final value?) '${prefix}_busy=$value',
    if (session.busyPhase case final value?)
      if (value.isNotEmpty)
        '${prefix}_busy_phase=${diagnosticFreeTextValue(value)}',
    if (session.runtimeRefreshInProgress case final value?)
      '${prefix}_runtime_refresh_in_progress=$value',
    if (session.startupSelfTestInProgress case final value?)
      '${prefix}_startup_self_test_in_progress=$value',
    if (session.exportDiagnosticsInProgress case final value?)
      '${prefix}_export_diagnostics_in_progress=$value',
    if (session.lifecycle case final value?)
      '${prefix}_lifecycle=${_diagnosticEnumName(value)}',
    if (session.tunnelState case final value?)
      '${prefix}_tunnel_status=${value.wireName}',
    if (session.cleanShutdown case final value?)
      '${prefix}_clean_shutdown=$value',
    if (session.endedAt case final value?) '${prefix}_ended_at=$value',
    if (session.endReason case final value?)
      if (value.isNotEmpty)
        '${prefix}_end_reason=${diagnosticFreeTextValue(value)}',
    if (session.restartGapMs case final value?)
      '${prefix}_restart_gap_ms=$value',
    if (session.sinceLastForegroundMs case final value?)
      '${prefix}_since_last_foreground_ms=$value',
  ];
}

List<String> _uiFrameLines(
  UiFrameDiagnosticsView? frames, {
  required bool previous,
}) {
  if (frames == null) {
    return const [];
  }
  final prefix = previous ? 'flutter_previous_session_frame' : 'flutter_frame';
  return [
    if (frames.frameCount case final value?) '${prefix}_count=$value',
    if (frames.slowFrameCount case final value?) '${prefix}_slow_count=$value',
    if (frames.frozenFrameCount case final value?)
      '${prefix}_frozen_count=$value',
    if (frames.maxBuildMs case final value?) '${prefix}_max_build_ms=$value',
    if (frames.maxRasterMs case final value?) '${prefix}_max_raster_ms=$value',
    if (frames.maxTotalMs case final value?) '${prefix}_max_total_ms=$value',
    if (frames.lastSlowFrameAt case final value?)
      '${prefix}_last_slow_at=$value',
  ];
}

List<String> _uiWatchdogLines(
  UiWatchdogDiagnosticsView? watchdog,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  if (watchdog == null) {
    return const [];
  }
  const prefix = 'flutter_heartbeat_watchdog';
  return [
    if (watchdog.stallCount case final value?) '${prefix}_stall_count=$value',
    if (watchdog.lastStallAt case final value?)
      '${prefix}_last_stall_at=$value',
    if (watchdog.lastStallAgeMs case final value?)
      '${prefix}_last_stall_age_ms=$value',
    if (watchdog.maxStallAgeMs case final value?)
      '${prefix}_max_stall_age_ms=$value',
    if (watchdog.lastStallSessionId case final value?)
      if (value.isNotEmpty)
        '${prefix}_last_stall_session_id=${evidenceLevel.includesConnectionEvidence ? diagnosticValue(value) : '<redacted>'}',
    if (watchdog.lastStallLifecycle case final value?)
      '${prefix}_last_stall_lifecycle=${_diagnosticEnumName(value)}',
    if (watchdog.lastStallTunnelState case final value?)
      '${prefix}_last_stall_tunnel_status=${value.wireName}',
    if (watchdog.lastStallBusyPhase case final value?)
      if (value.isNotEmpty)
        '${prefix}_last_stall_busy_phase=${diagnosticFreeTextValue(value)}',
  ];
}

List<String> _androidLines(
  AndroidHostDiagnosticsView? android,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  if (android == null) {
    return const [];
  }
  final os = android.os;
  final device = android.device;
  final battery = android.batteryOptimization;
  return [
    if (os?.sdkInt case final value?) 'android_sdk=$value',
    if (os?.release case final value?)
      if (value.isNotEmpty) 'android_release=${diagnosticValue(value)}',
    if (device?.manufacturer case final value?)
      if (value.isNotEmpty) 'device_manufacturer=${diagnosticValue(value)}',
    if (device?.model case final value?)
      if (value.isNotEmpty) 'device_model=${diagnosticValue(value)}',
    if (device?.brand case final value?)
      if (value.isNotEmpty) 'device_brand=${diagnosticValue(value)}',
    if (device != null && device.supportedAbis.isNotEmpty)
      'device_abis=${diagnosticValue(device.supportedAbis.join(','))}',
    if (battery != null)
      'battery_optimization_state=${_diagnosticEnumName(battery)}',
    if (battery == AndroidBatteryOptimizationStateView.exempt ||
        battery == AndroidBatteryOptimizationStateView.notExempt)
      'battery_optimization_ignored=${battery == AndroidBatteryOptimizationStateView.exempt}',
    ..._pointerInputLines(android.nativeInput, prefix: 'android_input'),
    ..._pointerInputLines(
      android.previousNativeInput,
      prefix: 'android_previous_session_input',
    ),
    ..._androidMainLooperLines(android.mainLooper, evidenceLevel),
    ..._androidVpnDataPlaneLines(android.vpnDataPlane, evidenceLevel),
    if (android.vpnContinuity?.current case final sample?)
      ..._vpnContinuityLines('android_vpn_continuity_current', sample),
    if (android.vpnContinuity?.previous case final sample?)
      ..._vpnContinuityLines('android_vpn_continuity_previous', sample),
    'android_process_exit_count=${android.recentApplicationExits.length}',
    for (var index = 0; index < android.recentApplicationExits.length; index++)
      ..._androidProcessExitLines(
        android.recentApplicationExits[index],
        index,
        evidenceLevel,
      ),
  ];
}

// Both export levels use this explicit list. Never serialize a platform
// message into the report or infer a missing current sample from history.
List<String> _vpnContinuityLines(
  String prefix,
  AndroidVpnContinuitySampleView sample,
) =>
    [
      '${prefix}_sampled_unix_ms=${sample.sampledUnixMs}',
      '${prefix}_started_unix_ms=${sample.startedUnixMs}',
      '${prefix}_reader_supported=${sample.readerSupported}',
      '${prefix}_reader_exited=${sample.readerExited}',
      '${prefix}_tcp_accept_exited=${sample.tcpAcceptExited}',
      '${prefix}_read_failures=${sample.readFailures}',
      '${prefix}_tcp_accept_failures=${sample.tcpAcceptFailures}',
      '${prefix}_read_batches=${sample.readBatches}',
      '${prefix}_awaiting_underlay=${sample.awaitingUnderlay}',
      '${prefix}_awaiting_plan=${sample.awaitingPlan}',
      '${prefix}_underlay_changes=${sample.underlayChanges}',
      '${prefix}_handoff_expired=${sample.handoffExpired}',
      '${prefix}_handoff_resumed=${sample.handoffResumed}',
      '${prefix}_wake_refreshes=${sample.wakeRefreshes}',
      '${prefix}_dns_udp_received=${sample.dnsUdpReceived}',
      '${prefix}_dns_udp_written=${sample.dnsUdpWritten}',
      '${prefix}_dns_udp_deadlines=${sample.dnsUdpDeadlines}',
      '${prefix}_dns_udp_write_errors=${sample.dnsUdpWriteErrors}',
      '${prefix}_dns_udp_handoff_failed=${sample.dnsUdpHandoffFailed}',
      '${prefix}_dns_udp_server_failure=${sample.dnsUdpServerFailure}',
    ];

List<String> _androidVpnDataPlaneLines(
  AndroidVpnDataPlaneDiagnosticsView? dataPlane,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  if (dataPlane == null) {
    return const [
      'android_vpn_data_plane_available=false',
      'android_vpn_exact_route_available=false',
    ];
  }
  return [
    'android_vpn_data_plane_available=true',
    if (dataPlane.resourceRevision case final value?)
      'android_vpn_resource_revision=$value',
    if (dataPlane.tunOpen case final value?) 'android_vpn_tun_open=$value',
    if (dataPlane.owningAppRoutedInsideVpn case final value?)
      'android_vpn_owning_app_routed_inside_vpn=$value',
    if (dataPlane.networkMonitorRunning case final value?)
      'android_vpn_network_monitor_running=$value',
    if (dataPlane.networkReady case final value?)
      'android_vpn_network_ready=$value',
    if (dataPlane.establishedVpnUnderlayApplied case final value?)
      'android_vpn_underlay_applied=$value',
    if (dataPlane.systemDnsPublished case final value?)
      'android_vpn_system_dns_published=$value',
    if (dataPlane.lastAcceptedNetworkRevision case final value?)
      'android_vpn_network_revision=$value',
    'android_vpn_system_dns_server_count=${dataPlane.publishedSystemDnsServers.length}',
    if (evidenceLevel.includesConnectionEvidence)
      for (var index = 0;
          index < dataPlane.publishedSystemDnsServers.length;
          index++)
        'android_vpn_system_dns_server_${index + 1}=${diagnosticValue(dataPlane.publishedSystemDnsServers[index])}',
    if (dataPlane.socketProtectorAttached case final value?)
      'android_vpn_socket_protector_attached=$value',
    if (dataPlane.socketProtectorGeneration case final value?)
      'android_vpn_socket_protector_generation=$value',
    if (dataPlane.protectAttemptCount case final value?)
      'android_vpn_protect_attempt_count=$value',
    if (dataPlane.protectSuccessCount case final value?)
      'android_vpn_protect_success_count=$value',
    if (dataPlane.protectFailureCount case final value?)
      'android_vpn_protect_failure_count=$value',
    if (dataPlane.protectWithoutOwnerCount case final value?)
      'android_vpn_protect_without_owner_count=$value',
    ..._androidVpnServiceBindingLines(dataPlane.serviceBinding),
    ..._androidVpnExactRouteLines(
      dataPlane.exactPhysicalRoute,
      evidenceLevel,
    ),
  ];
}

List<String> _androidVpnServiceBindingLines(
  AndroidVpnServiceDiagnosticsBindingView? binding,
) {
  if (binding == null) {
    return const ['android_vpn_service_binding_available=false'];
  }
  return [
    'android_vpn_service_binding_available=true',
    'android_vpn_service_present=${binding.servicePresent}',
    'android_vpn_resource_route_atomic=${binding.resourceRouteAtomic}',
    if (binding.serviceGeneration case final value?)
      'android_vpn_service_generation=$value',
    if (binding.resourceRevision case final value?)
      'android_vpn_service_resource_revision=$value',
    if (binding.capturedAt case final value?)
      'android_vpn_service_capture_at=$value',
    if (binding.tunnelSession case final TunnelSessionCursorView session)
      'android_vpn_service_session_generation=${session.generation}',
    if (binding.tunnelSession case final TunnelSessionCursorView session)
      'android_vpn_service_session_revision=${session.revision}',
    if (binding.tunnelSession case final TunnelSessionCursorView session)
      'android_vpn_service_session_updated_at=${session.updatedAt}',
  ];
}

List<String> _androidVpnExactRouteLines(
  AndroidVpnExactRouteDiagnosticsView? exactRoute,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  if (exactRoute == null) {
    return const ['android_vpn_exact_route_available=false'];
  }
  return [
    'android_vpn_exact_route_available=true',
    if (exactRoute.serviceGeneration case final value?)
      'android_vpn_exact_route_service_generation=$value',
    if (exactRoute.tunGeneration case final value?)
      'android_vpn_exact_route_tun_generation=$value',
    if (exactRoute.monitorGeneration case final value?)
      'android_vpn_exact_route_monitor_generation=$value',
    if (exactRoute.transactionStateRevision case final value?)
      'android_vpn_exact_route_transaction_state_revision=$value',
    if (exactRoute.networkRevision case final value?)
      'android_vpn_exact_route_network_revision=$value',
    if (exactRoute.commitRevision case final value?)
      'android_vpn_exact_route_commit_revision=$value',
    if (exactRoute.routeGateGeneration case final value?)
      'android_vpn_exact_route_route_gate_generation=$value',
    if (exactRoute.networkHandle case final value?)
      'android_vpn_exact_route_network_handle=$value',
    'android_vpn_exact_route_dns_server_count=${exactRoute.dnsServers.length}',
    if (evidenceLevel.includesConnectionEvidence)
      for (var index = 0; index < exactRoute.dnsServers.length; index++)
        'android_vpn_exact_route_dns_server_${index + 1}=${diagnosticValue(exactRoute.dnsServers[index])}',
    if (exactRoute.running case final value?)
      'android_vpn_exact_route_running=$value',
    if (exactRoute.ready case final value?)
      'android_vpn_exact_route_ready=$value',
    if (exactRoute.cleanupPending case final value?)
      'android_vpn_exact_route_cleanup_pending=$value',
    if (exactRoute.coordinatorPhase case final value?)
      'android_vpn_exact_route_coordinator_phase=${diagnosticValue(value)}',
    if (exactRoute.failureStage case final value?)
      'android_vpn_exact_route_failure_stage=${diagnosticValue(value)}',
    if (exactRoute.failureKind case final value?)
      'android_vpn_exact_route_failure_kind=${diagnosticValue(value)}',
    if (evidenceLevel.includesConnectionEvidence)
      if (exactRoute.failureDetail case final value?)
        'android_vpn_exact_route_failure_detail=${diagnosticFreeTextValue(value)}',
    if (!evidenceLevel.includesConnectionEvidence &&
        exactRoute.failureDetail != null)
      'android_vpn_exact_route_failure_detail_present=true',
    if (exactRoute.sessionGeneration case final value?)
      'android_vpn_exact_route_session_generation=$value',
    if (exactRoute.sessionRevision case final value?)
      'android_vpn_exact_route_session_revision=$value',
    if (exactRoute.exactOwnerConsistent case final value?)
      'android_vpn_exact_route_exact_owner_consistent=$value',
    if (exactRoute.exactTunGenerationConsistent case final value?)
      'android_vpn_exact_route_exact_tun_generation_consistent=$value',
    if (exactRoute.readyInvariantsSatisfied case final value?)
      'android_vpn_exact_route_ready_invariants_satisfied=$value',
    if (exactRoute.routeAttemptCount case final value?)
      'android_vpn_exact_route_route_attempt_count=$value',
    if (exactRoute.routeSuccessCount case final value?)
      'android_vpn_exact_route_route_success_count=$value',
    if (exactRoute.protectRejectedCount case final value?)
      'android_vpn_exact_route_protect_rejected_count=$value',
    if (exactRoute.bindFailureCount case final value?)
      'android_vpn_exact_route_bind_failure_count=$value',
    if (exactRoute.staleLeaseRejectedCount case final value?)
      'android_vpn_exact_route_stale_lease_rejected_count=$value',
    if (exactRoute.invalidFdRejectedCount case final value?)
      'android_vpn_exact_route_invalid_fd_rejected_count=$value',
  ];
}

List<String> _pointerInputLines(
  PointerInputDiagnosticsView? input, {
  required String prefix,
}) {
  if (input == null) {
    return const [];
  }
  return [
    if (input.pointerDownCount case final value?)
      '${prefix}_pointer_down_count=$value',
    if (input.pointerUpCount case final value?)
      '${prefix}_pointer_up_count=$value',
    if (input.pointerCancelCount case final value?)
      '${prefix}_pointer_cancel_count=$value',
    if (input.lastPointerDownAt case final value?)
      '${prefix}_last_pointer_down_at=$value',
    if (input.lastPointerUpAt case final value?)
      '${prefix}_last_pointer_up_at=$value',
    if (input.lastPointerCancelAt case final value?)
      '${prefix}_last_pointer_cancel_at=$value',
    if (input.lastPointerAt case final value?)
      '${prefix}_last_pointer_at=$value',
    if (input.lastPointerKind case final value?)
      '${prefix}_last_pointer_kind=${_diagnosticEnumName(value)}',
    if (input.lastPointerAgeMs case final value?)
      '${prefix}_last_pointer_age_ms=$value',
  ];
}

List<String> _androidMainLooperLines(
  AndroidMainLooperDiagnosticsView? looper,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  if (looper == null) {
    return const [];
  }
  const prefix = 'android_main_watchdog';
  return [
    if (looper.sessionStartedAt case final value?)
      '${prefix}_session_started_at=$value',
    if (looper.lastPingAt case final value?) '${prefix}_last_ping_at=$value',
    if (looper.lastAckAt case final value?) '${prefix}_last_ack_at=$value',
    if (looper.pending case final value?) '${prefix}_pending=$value',
    if (looper.pendingLagMs case final value?)
      '${prefix}_pending_lag_ms=$value',
    if (looper.lastLagMs case final value?) '${prefix}_last_lag_ms=$value',
    if (looper.maxLagMs case final value?) '${prefix}_max_lag_ms=$value',
    if (looper.stallCount case final value?) '${prefix}_stall_count=$value',
    if (looper.lastStallAt case final value?) '${prefix}_last_stall_at=$value',
    if (looper.lastStallLagMs case final value?)
      '${prefix}_last_stall_lag_ms=$value',
    if (evidenceLevel.includesConnectionEvidence)
      if (looper.lastStallStack case final value?)
        if (value.isNotEmpty)
          '${prefix}_last_stall_stack=${diagnosticFreeTextValue(value)}',
    if (!evidenceLevel.includesConnectionEvidence &&
        looper.lastStallStack?.isNotEmpty == true)
      '${prefix}_last_stall_stack_present=true',
  ];
}

List<String> _androidProcessExitLines(
  AndroidApplicationExitInfoView exit,
  int index,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  final prefix = 'android_process_exit_${index + 1}';
  final vendorOrManualStop = processExitLooksLikeVendorStop(
    reason: exit.reason,
    description: exit.description,
  );
  final processFailure = processExitLooksLikeFailure(exit.reason);
  return [
    '${prefix}_reason=${diagnosticValue(exit.reason)}',
    '${prefix}_reason_code=${exit.reasonCode}',
    if (vendorOrManualStop) ...[
      '${prefix}_classification=vendor_or_manual_stop',
      '${prefix}_interpretation=process_end_evidence_not_root_cause',
    ] else if (processFailure) ...[
      '${prefix}_classification=app_or_system_failure',
      '${prefix}_interpretation=possible_runtime_failure',
    ] else ...[
      '${prefix}_classification=process_exit',
      '${prefix}_interpretation=context_required',
    ],
    if (exit.timestamp > 0) '${prefix}_timestamp=${exit.timestamp}',
    if (exit.importance > 0) '${prefix}_importance=${exit.importance}',
    if (exit.status != 0) '${prefix}_status=${exit.status}',
    if (exit.pssKb > 0) '${prefix}_pss_kb=${exit.pssKb}',
    if (exit.rssKb > 0) '${prefix}_rss_kb=${exit.rssKb}',
    if (evidenceLevel.includesConnectionEvidence && exit.description.isNotEmpty)
      '${prefix}_description=${diagnosticFreeTextValue(exit.description)}',
    if (!evidenceLevel.includesConnectionEvidence &&
        exit.description.isNotEmpty)
      '${prefix}_description_present=true',
  ];
}

String _diagnosticEnumName(Enum value) {
  return value.name
      .replaceAllMapped(
        RegExp(r'([a-z0-9])([A-Z])'),
        (match) => '${match.group(1)}_${match.group(2)}',
      )
      .toLowerCase();
}

String _sessionIdentityState(TunnelSessionIdentityView session) =>
    switch (session) {
      AbsentTunnelSessionIdentityView() => 'absent',
      ActiveTunnelSessionIdentityView() => 'cursor_present',
      CorruptTunnelSessionIdentityView() => 'corrupt_snapshot',
    };

List<String> _runtimeMonitorLines(
  _RouteLabel routeLabel,
  RuntimeMonitorStatusView monitor,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  return [
    'runtime_monitor_state=${_diagnosticEnumName(monitor.connectionState)}',
    'runtime_monitor_event_count=${monitor.eventCount}',
    'runtime_monitor_observation_reports=${monitor.observationReports}',
    'runtime_monitor_observations_reported=${monitor.observationsReported}',
    'runtime_monitor_metric_reports=${monitor.metricReports}',
    'runtime_monitor_metric_samples_reported=${monitor.metricSamplesReported}',
    'runtime_monitor_successful_metric_samples_skipped=${monitor.successfulMetricSamplesSkipped}',
    'runtime_monitor_skipped_event_count=${monitor.skippedEventCount}',
    'runtime_monitor_probe_queued=${monitor.probeQueued}',
    'runtime_monitor_probe_run=${monitor.probeRun}',
    'runtime_monitor_report_failures=${monitor.reportFailures}',
    if (monitor.reportFailures > 0)
      'runtime_monitor_last_failure_kind=${_diagnosticEnumName(runtimeMonitorFailureKind(monitor.lastError))}',
    if (evidenceLevel.includesConnectionEvidence &&
        monitor.lastError.isNotEmpty)
      'runtime_monitor_last_error=${diagnosticFreeTextValue(monitor.lastError)}',
    if (!evidenceLevel.includesConnectionEvidence &&
        monitor.lastError.isNotEmpty)
      'runtime_monitor_last_error_present=true',
    'runtime_monitor_pending_event_batches=${monitor.pendingEventBatches}',
    'runtime_monitor_dropped_event_batches=${monitor.droppedEventBatches}',
    'adaptive_route_plan_refresh_state=${_diagnosticEnumName(monitor.adaptiveRoutePlanRefreshState)}',
    if (monitor.adaptiveRoutePlan
        case final AdaptiveRoutePlanStatusView plan) ...[
      'adaptive_route_plan_observed=true',
      'adaptive_route_plan_installed=${plan.installed}',
      if (plan.installed) ...[
        'adaptive_route_plan_generation=${plan.generation}',
        'adaptive_route_plan_count=${plan.planCount}',
        'adaptive_route_plan_dropped_count=${plan.droppedPlanCount}',
        'adaptive_route_plan_confidence_bps=${plan.confidenceBps}',
        'adaptive_route_plan_valid_until_unix_ms=${plan.validUntilUnixMs}',
        'adaptive_route_plan_hedge_delay_ms=${plan.hedgeDelayMs}',
        'adaptive_route_plan_eligible_candidate_count=${plan.eligibleCandidateCount}',
        if (plan.constraintClass case final value?)
          'adaptive_route_plan_constraint_class=${_diagnosticEnumName(value)}',
        if (plan.constraintSource case final value?)
          'adaptive_route_plan_constraint_source=${_diagnosticEnumName(value)}',
        if (plan.enforcementMode case final value?)
          'adaptive_route_plan_enforcement=${_diagnosticEnumName(value)}',
        if (plan.reason case final value?)
          'adaptive_route_plan_reason=${_diagnosticEnumName(value)}',
        if (plan.networkContextId case final value?)
          'adaptive_route_plan_network_context=${diagnosticValue(value)}',
        if (plan.primary case final value?)
          'adaptive_route_plan_primary_type=${diagnosticValue(value.type)}',
        if (evidenceLevel.includesConnectionEvidence &&
            plan.primary?.name.isNotEmpty == true)
          'adaptive_route_plan_primary_name=${routeLabel(plan.primary!.name)}',
        if (!evidenceLevel.includesConnectionEvidence &&
            plan.primary?.name.isNotEmpty == true)
          'adaptive_route_plan_primary_name_present=true',
        if (plan.secondary case final value?)
          'adaptive_route_plan_secondary_type=${diagnosticValue(value.type)}',
        if (evidenceLevel.includesConnectionEvidence &&
            plan.secondary?.name.isNotEmpty == true)
          'adaptive_route_plan_secondary_name=${routeLabel(plan.secondary!.name)}',
        if (!evidenceLevel.includesConnectionEvidence &&
            plan.secondary?.name.isNotEmpty == true)
          'adaptive_route_plan_secondary_name_present=true',
      ],
    ] else
      'adaptive_route_plan_observed=false',
    if (monitor.adaptiveRoutePlanOutcome
        case final AdaptiveRoutePlanOutcomeView outcome) ...[
      'adaptive_route_plan_outcome_observed=true',
      'adaptive_route_plan_outcome_generation=${outcome.generation}',
      'adaptive_route_plan_outcome_failed_candidate_count=${outcome.failedCandidateCount}',
      'adaptive_route_plan_outcome_hedged=${outcome.hedged}',
      'adaptive_route_plan_outcome_observed_unix_ms=${outcome.observedUnixMs}',
      if (evidenceLevel.includesConnectionEvidence)
        'adaptive_route_plan_outcome_recommended=${routeLabel(outcome.recommendedAdapter)}',
      if (evidenceLevel.includesConnectionEvidence)
        'adaptive_route_plan_outcome_winner=${routeLabel(outcome.winnerAdapter)}',
    ] else
      'adaptive_route_plan_outcome_observed=false',
  ];
}

List<String> _runtimeEventLines(
  TunnelRuntimeEventView event,
  int index,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  final prefix = 'runtime_event_${index + 1}';
  return [
    '${prefix}_kind=${_diagnosticEnumName(event.kind)}',
    '${prefix}_observed_at=${event.observedAt}',
    if (event.lifecycleState case final state?)
      '${prefix}_lifecycle_state=${state.wireName}',
    if (evidenceLevel.includesConnectionEvidence && event.detail.isNotEmpty)
      '${prefix}_detail=${diagnosticFreeTextValue(event.detail)}',
    if (!evidenceLevel.includesConnectionEvidence && event.detail.isNotEmpty)
      '${prefix}_detail_present=true',
  ];
}

List<String> _compileLines(
    _RouteLabel routeLabel, DiagnosticReportInput input) {
  final exportCount = input.exportEvidenceLevel.includesConnectionEvidence
      ? (input.compiledRuntimeRules.length < 5
          ? input.compiledRuntimeRules.length
          : 5)
      : 0;
  return [
    if (input.compiledConfigHash.isNotEmpty)
      'compile_config_hash=${diagnosticValue(input.compiledConfigHash)}',
    if (input.compiledWarnings.isNotEmpty)
      'compile_warning_count=${input.compiledWarnings.length}',
    if (input.compiledWarnings.isNotEmpty)
      'compile_warnings=${input.compiledWarnings.length}',
    if (input.compiledRuntimeRules.isNotEmpty)
      'compile_runtime_rules=${input.compiledRuntimeRules.length}',
    'compile_runtime_rule_export_count=$exportCount',
    for (var index = 0; index < exportCount; index++)
      ..._compiledRuntimeRuleLines(
        routeLabel,
        input.t,
        input.runtimeConfig,
        input.compiledRuntimeRules[index],
        index,
      ),
  ];
}

List<String> _compiledRuntimeRuleLines(
  _RouteLabel routeLabel,
  AppStrings t,
  RuntimeConfigView? runtimeConfig,
  CompiledRuntimeRuleView rule,
  int index,
) {
  final prefix = 'compile_runtime_rule_${index + 1}';
  final presentation = compiledRuntimeRulePresentation(
    rule: rule,
    runtimeConfig: runtimeConfig,
  );
  final layer = presentation.layer;
  final rollback = presentation.rollback;
  return [
    '${prefix}_source=${diagnosticValue(rule.source)}',
    if (rule.sourceId.isNotEmpty)
      '${prefix}_source_id=${diagnosticValue(rule.sourceId)}',
    if (rule.sourceId.isNotEmpty && runtimeConfig != null) ...[
      '${prefix}_source_resolved=${presentation.hasSourceAction}',
      '${prefix}_source_stale=${presentation.sourceIsStale}',
      '${prefix}_source_action_available=${presentation.hasSourceAction}',
      if (presentation.sourceOverlay != null)
        '${prefix}_source_record=rule_overlay',
      if (presentation.sourceCache != null)
        '${prefix}_source_record=decision_cache',
    ],
    '${prefix}_source_label=${diagnosticValue(t.runtimeRuleSourceValue(rule.source))}',
    '${prefix}_layer=${diagnosticValue(ruleExplanationLayerKey(layer))}',
    '${prefix}_match=${diagnosticValue(diagnosticMatchKey(rule.matchKind, rule.matchValue))}',
    '${prefix}_path=${routeLabel(rule.path.label)}',
    '${prefix}_rollback=${diagnosticValue(ruleExplanationRollbackKey(rollback))}',
    if (rollback != RuleExplanationRollback.none)
      '${prefix}_rollback_label=${diagnosticValue(_rollbackLabel(t, rollback))}',
    if (rule.reason.isNotEmpty)
      '${prefix}_reason=${diagnosticFreeTextValue(rule.reason)}',
  ];
}

String _rollbackLabel(AppStrings t, RuleExplanationRollback rollback) {
  return switch (rollback) {
    RuleExplanationRollback.clearCache => t.clearCacheEntry,
    RuleExplanationRollback.editRule => t.editRule,
    RuleExplanationRollback.addRule => t.createRuleFromObservation,
    RuleExplanationRollback.none => '',
  };
}

List<String> _pathProbeLines(
  _RouteLabel routeLabel,
  PathProbeResultView result,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  final okCount = result.results.where((item) => item.ok).length;
  final detailExportCount =
      evidenceLevel.includesConnectionEvidence ? result.results.length : 0;
  return [
    if (evidenceLevel.includesConnectionEvidence && result.profileId.isNotEmpty)
      'path_probe_profile_id=${diagnosticValue(result.profileId)}',
    if (evidenceLevel.includesConnectionEvidence)
      'path_probe_url=${diagnosticUrlValue(result.url)}',
    if (evidenceLevel.includesConnectionEvidence)
      'path_probe_expected=${_diagnosticProbeExpected(result.expected)}',
    'path_probe_source=${diagnosticValue(result.pathSource)}',
    'path_probe_results=${result.results.length}',
    if (result.pathCountTotal > 0)
      'path_probe_results_total=${result.pathCountTotal}',
    if (result.maxPaths > 0) 'path_probe_max_paths=${result.maxPaths}',
    'path_probe_truncated=${result.pathsTruncated}',
    'path_probe_ok=$okCount',
    'path_probe_detail_export_count=$detailExportCount',
    'path_probe_record_samples=${result.recordSamples}',
    'path_probe_samples_recorded=${result.samplesRecorded}',
    'path_probe_sample_count=${result.sampleCount}',
    if (evidenceLevel.includesConnectionEvidence &&
        result.sampleError.isNotEmpty)
      'path_probe_sample_error=${diagnosticFreeTextValue(result.sampleError)}',
    'path_probe_cache_updated=${result.cacheUpdated}',
    'path_probe_reload_requested=${result.reloadRequested}',
    if (evidenceLevel.includesConnectionEvidence)
      if (result.provenance case final provenance?)
        ..._runtimeEvidenceProvenanceLines(provenance, 'path_probe'),
    for (var index = 0; index < detailExportCount; index++)
      ..._pathProbeItemLines(routeLabel, result.results[index], index),
  ];
}

List<String> _pathProbeItemLines(
    _RouteLabel routeLabel, PathProbeItemView item, int index) {
  final prefix = 'path_probe_${index + 1}';
  return [
    '${prefix}_path=${routeLabel(item.path.label)}',
    '${prefix}_tag=${routeLabel(item.tag)}',
    '${prefix}_ok=${item.ok}',
    if (item.delayMs >= 0) '${prefix}_delay_ms=${item.delayMs}',
    if (item.statusCode > 0) '${prefix}_status_code=${item.statusCode}',
    if (item.expected.isNotEmpty)
      '${prefix}_expected=${_diagnosticProbeExpected(item.expected)}',
    if (item.error.isNotEmpty)
      '${prefix}_error=${diagnosticFreeTextValue(item.error)}',
  ];
}

List<String> _profileLines(
  ProfileView profile,
  DiagnosticExportEvidenceLevel evidenceLevel,
) {
  return [
    if (evidenceLevel.includesConnectionEvidence)
      'profile_id=${diagnosticValue(profile.id)}',
    if (evidenceLevel.includesConnectionEvidence)
      'profile_source_present=${profile.sourceName.isNotEmpty}',
    if (profile.configHash.isNotEmpty)
      'profile_config_hash=${diagnosticValue(profile.configHash)}',
    'profile_engine=${diagnosticValue(profile.engine)}',
    'profile_nodes=${profile.nodes.length}',
    'profile_groups=${profile.proxyGroups.length}',
    'profile_rules=${profile.rules.length}',
    if (profile.warnings.isNotEmpty)
      'profile_warnings=${profile.warnings.length}',
  ];
}

List<String> _runtimeConfigLines(
  _RouteLabel routeLabel,
  DiagnosticReportInput input,
  RuntimeConfigView sourceConfig,
) {
  final sessionScope = scopeRuntimeEvidenceToCurrentTunnelSession(
    config: sourceConfig,
    tunnelStatus: input.status,
  );
  final config = sessionScope.config;
  final sourceTraffic = sessionScope.sourceTrafficSummary;
  final scopedTraffic = summarizeRuntimeTraffic(config.observations);
  final includeConnectionEvidence =
      input.exportEvidenceLevel.includesConnectionEvidence;
  final observationCoverageScope =
      config.observationCoverage.isExactOwnerSnapshot
          ? 'exact_owner_snapshot'
          : 'bounded_profile_window';
  final metricSampleCoverageScope =
      config.metricSampleCoverage.isExactOwnerSnapshot
          ? 'exact_owner_snapshot'
          : 'bounded_profile_window';
  final changeHistoryCoverageScope =
      config.changeHistoryCoverage.isExactProfileSnapshot
          ? 'exact_profile_snapshot'
          : 'bounded_profile_window';
  final lines = <String>[
    'runtime_policy_enabled=${config.runtimePolicy.enabled}',
    'runtime_strategy=${diagnosticValue(config.runtimePolicy.strategy)}',
    'runtime_log_level=${diagnosticValue(config.runtimePolicy.logLevel)}',
    'runtime_cache_ttl_seconds=${config.runtimePolicy.cacheTtlSeconds}',
    'runtime_bandwidth_bytes=${config.runtimePolicy.bandwidthBytes}',
    'runtime_probe_expected=${_diagnosticProbeExpected(config.runtimePolicy.probeExpected)}',
    'runtime_candidate_path_count=${config.runtimePolicy.candidatePaths.length}',
    if (includeConnectionEvidence)
      'runtime_candidate_paths=${config.runtimePolicy.candidatePaths.map((path) => routeLabel(path.label)).join(',')}',
    'available_paths=${config.availablePaths.length}',
    'rule_overlays=${config.ruleOverlays.length}',
    'decision_cache=${config.decisionCache.length}',
    'runtime_evidence_scope=${sessionScope.scope}',
    'runtime_evidence_scope_exact_session_ref=${sessionScope.hasExactSessionReference}',
    'runtime_evidence_health_conclusion=${sessionScope.healthConclusionReason}',
    'runtime_evidence_scope_reason=${sessionScope.scopeReason}',
    'runtime_observations_source_returned=${sessionScope.sourceObservationReturnedCount}',
    'runtime_observations_source_total=${sessionScope.sourceObservationTotalCount}',
    'runtime_observations_source_truncated=${sessionScope.sourceObservationsTruncated}',
    'runtime_observations_source_returned_traffic_classified=${sourceTraffic.total}',
    'runtime_observations_source_returned_tcp=${sourceTraffic.tcp}',
    'runtime_observations_source_returned_udp=${sourceTraffic.udp}',
    'runtime_observations_source_returned_transport_unrecorded=${sourceTraffic.unknownTransport}',
    'runtime_observations_source_returned_upload_only=${sourceTraffic.uploadOnly}',
    'runtime_observations_source_returned_active_upload_only=${sourceTraffic.activeUploadOnly}',
    'runtime_observations_source_returned_closed_upload_only=${sourceTraffic.closedUploadOnly}',
    'runtime_observations_source_returned_download_only=${sourceTraffic.downloadOnly}',
    'runtime_observations_source_returned_bidirectional=${sourceTraffic.bidirectional}',
    'runtime_observations_source_returned_no_traffic=${sourceTraffic.noTraffic}',
    'runtime_observations_coverage_scope=$observationCoverageScope',
    'runtime_observations_drain_complete=${config.observationCoverage.drainComplete}',
    'runtime_observations_source_retention_saturation_known=${sessionScope.sourceObservationRetentionSaturationKnown}',
    'runtime_observations_source_retention_saturated=${sessionScope.sourceObservationRetentionSaturated}',
    'runtime_observations_matched_retained_total_known=${config.observationCoverage.matchedRetainedTotal != null}',
    if (config.observationCoverage.matchedRetainedTotal case final value?)
      'runtime_observations_matched_retained_total=$value',
    'runtime_observations_snapshot_page_count=${config.observationCoverage.pageCount}',
    if (config.observationCoverage.snapshotStateVersion case final value?)
      'runtime_observations_snapshot_state_version=$value',
    if (config.observationCoverage.snapshotAt case final value?)
      'runtime_observations_snapshot_unix_ms=$value',
    'runtime_observations_excluded_outside_session=${sessionScope.excludedObservationCount}',
    'runtime_observations=${config.observations.length}',
    'runtime_observations_returned=${config.observations.length}',
    'runtime_observations_scoped_returned=${config.observations.length}',
    'runtime_observations_scoped_total_known=${sessionScope.scopedObservationTotalKnown}',
    'runtime_observations_scoped_retained_total_known=${sessionScope.scopedObservationRetainedTotalKnown}',
    if (sessionScope.scopedObservationRetainedTotalKnown)
      'runtime_observations_scoped_retained_total=${sessionScope.scopedObservationRetainedTotal}',
    if (sessionScope.scopedObservationTotalKnown)
      'runtime_observations_scoped_total=${config.observations.length}',
    'runtime_observations_total=${sessionScope.sourceObservationTotalCount}',
    'runtime_observations_truncated=${sessionScope.sourceObservationsTruncated}',
    if (input.runtimeObservationExportLimit > 0)
      'runtime_observation_export_limit=${input.runtimeObservationExportLimit}',
    // Preserve the raw marker count separately from actionable errors.
    'runtime_suspect_observations=${config.suspectObservations.length}',
    'runtime_actionable_observations=${config.observations.where((item) => item.actionableFailure).length}',
    'runtime_observations_scoped_returned_tcp=${scopedTraffic.tcp}',
    'runtime_observations_scoped_returned_udp=${scopedTraffic.udp}',
    'runtime_observations_scoped_returned_transport_unrecorded=${scopedTraffic.unknownTransport}',
    'runtime_observations_scoped_returned_upload_only=${scopedTraffic.uploadOnly}',
    'runtime_observations_scoped_returned_active_upload_only=${scopedTraffic.activeUploadOnly}',
    'runtime_observations_scoped_returned_closed_upload_only=${scopedTraffic.closedUploadOnly}',
    'runtime_metric_samples_source_returned=${sessionScope.sourceMetricSampleReturnedCount}',
    'runtime_metric_samples_source_total=${sessionScope.sourceMetricSampleTotalCount}',
    'runtime_metric_samples_source_truncated=${sessionScope.sourceMetricSamplesTruncated}',
    'runtime_metric_samples_coverage_scope=$metricSampleCoverageScope',
    'runtime_metric_samples_drain_complete=${config.metricSampleCoverage.drainComplete}',
    'runtime_metric_samples_source_retention_saturation_known=${sessionScope.sourceMetricSampleRetentionSaturationKnown}',
    'runtime_metric_samples_source_retention_saturated=${sessionScope.sourceMetricSampleRetentionSaturated}',
    'runtime_metric_samples_matched_retained_total_known=${config.metricSampleCoverage.matchedRetainedTotal != null}',
    if (config.metricSampleCoverage.matchedRetainedTotal case final value?)
      'runtime_metric_samples_matched_retained_total=$value',
    'runtime_metric_samples_snapshot_page_count=${config.metricSampleCoverage.pageCount}',
    if (config.metricSampleCoverage.snapshotStateVersion case final value?)
      'runtime_metric_samples_snapshot_state_version=$value',
    if (config.metricSampleCoverage.snapshotAt case final value?)
      'runtime_metric_samples_snapshot_unix_ms=$value',
    'runtime_metric_samples_excluded_outside_session=${sessionScope.excludedMetricSampleCount}',
    'runtime_metric_samples=${config.metricSamples.length}',
    'runtime_metric_samples_returned=${config.metricSamples.length}',
    'runtime_metric_samples_scoped_returned=${config.metricSamples.length}',
    'runtime_metric_samples_scoped_total_known=${sessionScope.scopedMetricSampleTotalKnown}',
    'runtime_metric_samples_scoped_retained_total_known=${sessionScope.scopedMetricSampleRetainedTotalKnown}',
    if (sessionScope.scopedMetricSampleRetainedTotalKnown)
      'runtime_metric_samples_scoped_retained_total=${sessionScope.scopedMetricSampleRetainedTotal}',
    if (sessionScope.scopedMetricSampleTotalKnown)
      'runtime_metric_samples_scoped_total=${config.metricSamples.length}',
    'runtime_metric_samples_total=${sessionScope.sourceMetricSampleTotalCount}',
    'runtime_metric_samples_truncated=${sessionScope.sourceMetricSamplesTruncated}',
    if (input.runtimeMetricSampleExportLimit > 0)
      'runtime_metric_sample_export_limit=${input.runtimeMetricSampleExportLimit}',
    'runtime_change_history=${config.changeHistory.length}',
    'runtime_changes_source_returned=${config.changeHistory.length}',
    'runtime_changes_source_total=${config.changeHistoryTotal}',
    'runtime_changes_source_truncated=${!config.changeHistoryCoverage.exactRetainedWindowComplete && config.changeHistoryTotal > config.changeHistory.length}',
    'runtime_changes_coverage_scope=$changeHistoryCoverageScope',
    'runtime_changes_drain_complete=${config.changeHistoryCoverage.drainComplete}',
    'runtime_changes_source_retention_saturation_known=${config.changeHistoryCoverage.retentionSaturationKnown}',
    'runtime_changes_source_retention_saturated=${config.changeHistoryCoverage.retentionSaturationKnown && config.changeHistoryCoverage.retentionSaturated}',
    'runtime_changes_snapshot_page_count=${config.changeHistoryCoverage.pageCount}',
    if (config.changeHistoryCoverage.snapshotStateVersion case final value?)
      'runtime_changes_snapshot_state_version=$value',
    if (config.changeHistoryCoverage.snapshotAt case final value?)
      'runtime_changes_snapshot_unix_ms=$value',
  ];
  final latestRuntimeAt = latestRuntimeDataAtSeconds(config);
  if (latestRuntimeAt > 0) {
    final currentSeconds = input.nowSeconds;
    final latestRuntimeAgeSeconds = currentSeconds - latestRuntimeAt;
    if (includeConnectionEvidence) {
      lines.add('runtime_latest_event_at=$latestRuntimeAt');
      lines.add(
        'runtime_latest_event_age_seconds=${latestRuntimeAgeSeconds < 0 ? 0 : latestRuntimeAgeSeconds}',
      );
    }
    lines.add('runtime_data_stale=${latestRuntimeAgeSeconds > 3600}');
  }
  final hostSummaries = runtimeHostSummaries(config);
  final changes = [...config.changeHistory]
    ..sort((left, right) => right.createdAt.compareTo(left.createdAt));
  const runtimeChangeExportLimit = 20;
  final exportedChanges = includeConnectionEvidence
      ? changes.take(runtimeChangeExportLimit).toList(growable: false)
      : const <RuntimeChangeView>[];
  lines.add('runtime_change_export_count=${exportedChanges.length}');
  if (changes.length > runtimeChangeExportLimit) {
    lines.add('runtime_change_export_limit=$runtimeChangeExportLimit');
  }
  for (var index = 0; index < exportedChanges.length; index++) {
    lines
        .addAll(_runtimeChangeLines(routeLabel, exportedChanges[index], index));
  }
  final smartRouting = input.smartRouting;
  lines.add('effective_rule_stack_available=${smartRouting != null}');
  if (smartRouting != null) {
    lines.addAll(
      _effectiveRuleStackLines(config: config, smartRouting: smartRouting),
    );
  }
  lines.add('runtime_host_summary_count=${hostSummaries.length}');
  final hostSummaryExportCount =
      includeConnectionEvidence ? hostSummaries.length : 0;
  lines.add('runtime_host_summary_export_count=$hostSummaryExportCount');
  for (var index = 0; index < hostSummaryExportCount; index++) {
    lines.addAll(
        _runtimeHostSummaryLines(routeLabel, hostSummaries[index], index));
  }
  final decisionCacheExportCount = includeConnectionEvidence
      ? (config.decisionCache.length < 5 ? config.decisionCache.length : 5)
      : 0;
  lines.add('decision_cache_export_count=$decisionCacheExportCount');
  for (var index = 0; index < decisionCacheExportCount; index++) {
    lines.addAll(
        _decisionCacheLines(routeLabel, config.decisionCache[index], index));
  }
  final observations = [...config.observations]
    ..sort((left, right) => right.lastEventAt.compareTo(left.lastEventAt));
  final observationExportCount =
      includeConnectionEvidence ? observations.length : 0;
  lines.add('runtime_connection_export_count=$observationExportCount');
  for (var index = 0; index < observationExportCount; index++) {
    lines.addAll(
        _runtimeObservationLines(routeLabel, observations[index], index));
  }
  final suspects = config.suspectObservations;
  final suspectExportCount = includeConnectionEvidence
      ? (suspects.length < 20 ? suspects.length : 20)
      : 0;
  lines.add('runtime_suspect_export_count=$suspectExportCount');
  for (var index = 0; index < suspectExportCount; index++) {
    lines.addAll(_runtimeSuspectLines(routeLabel, suspects[index], index));
  }
  final samples = [...config.metricSamples]
    ..sort((left, right) => right.recordedAt.compareTo(left.recordedAt));
  final metricSampleExportCount =
      includeConnectionEvidence ? samples.length : 0;
  lines.add('runtime_metric_sample_export_count=$metricSampleExportCount');
  lines.add(
    'runtime_metric_sample_success_count=${samples.where((sample) => sample.confirmedSuccess).length}',
  );
  lines.add(
    'runtime_metric_sample_failure_count=${samples.where((sample) => sample.actionableFailure).length}',
  );
  lines.add(
      'runtime_metric_sample_inconclusive_count=${samples.where((sample) => sample.inconclusive).length}');
  for (var index = 0; index < metricSampleExportCount; index++) {
    lines.addAll(_metricSampleLines(routeLabel, samples[index], index));
  }
  return lines;
}

List<String> _runtimeChangeLines(
    _RouteLabel routeLabel, RuntimeChangeView change, int index) {
  final prefix = 'runtime_change_${index + 1}';
  return [
    if (change.id.isNotEmpty) '${prefix}_id=${diagnosticValue(change.id)}',
    '${prefix}_kind=${diagnosticValue(change.kind)}',
    '${prefix}_action=${diagnosticValue(change.action)}',
    if (change.targetId.isNotEmpty)
      '${prefix}_target_id=${diagnosticValue(change.targetId)}',
    if (change.matchKind.isNotEmpty)
      '${prefix}_match=${diagnosticValue(diagnosticMatchKey(change.matchKind, change.matchValue))}',
    if (change.selectedPath.isNotEmpty)
      '${prefix}_selected_path=${routeLabel(change.selectedPath)}',
    if (change.summary.isNotEmpty)
      '${prefix}_summary=${diagnosticFreeTextValue(change.summary)}',
    if (change.rollbackAction.isNotEmpty)
      '${prefix}_rollback=${diagnosticValue(change.rollbackAction)}',
    '${prefix}_has_previous_policy=${change.previousRuntimePolicy != null}',
    if (change.previousRuntimePolicy != null) ...[
      '${prefix}_previous_policy_enabled=${change.previousRuntimePolicy!.enabled}',
      '${prefix}_previous_policy_strategy=${diagnosticValue(change.previousRuntimePolicy!.strategy)}',
      '${prefix}_previous_policy_candidates=${change.previousRuntimePolicy!.candidatePaths.map((path) => routeLabel(path.label)).join(',')}',
    ],
    '${prefix}_has_previous_rule=${change.previousRuleOverlay != null}',
    if (change.previousRuleOverlay != null) ...[
      '${prefix}_previous_rule_match=${diagnosticValue(diagnosticMatchKey(change.previousRuleOverlay!.kind, change.previousRuleOverlay!.value))}',
      '${prefix}_previous_rule_enabled=${change.previousRuleOverlay!.enabled}',
      '${prefix}_previous_rule_strategy=${diagnosticValue(change.previousRuleOverlay!.strategy)}',
    ],
    '${prefix}_has_previous_cache=${change.previousDecisionCache != null}',
    if (change.previousDecisionCache != null) ...[
      '${prefix}_previous_cache_id=${diagnosticValue(change.previousDecisionCache!.id)}',
      '${prefix}_previous_cache_match=${diagnosticValue(diagnosticMatchKey(change.previousDecisionCache!.matchKind, change.previousDecisionCache!.matchValue))}',
      '${prefix}_previous_cache_path=${routeLabel(change.previousDecisionCache!.selectedPath.label)}',
      '${prefix}_previous_cache_source=${diagnosticValue(change.previousDecisionCache!.source)}',
      '${prefix}_previous_metric_samples=${change.previousMetricSamples.length}',
    ],
    if (change.createdAt > 0) '${prefix}_created_at=${change.createdAt}',
  ];
}

List<String> _effectiveRuleStackLines({
  required RuntimeConfigView config,
  required bool smartRouting,
}) {
  final stack = effectiveRuleStack(config: config, smartRouting: smartRouting);
  return [
    'effective_rule_layers=${stack.layers.length}',
    for (final layer in stack.layers) ...[
      'effective_rule_layer_${layer.order}_key=${diagnosticValue(effectiveLayerKey(layer.key))}',
      'effective_rule_layer_${layer.order}_status=${diagnosticValue(effectiveLayerStatusKey(layer.status))}',
      'effective_rule_layer_${layer.order}_records=${layer.recordCount}',
      'effective_rule_layer_${layer.order}_rollback=${diagnosticValue(ruleExplanationRollbackKey(layer.rollback))}',
    ],
  ];
}

List<String> _runtimeHostSummaryLines(
    _RouteLabel routeLabel, RuntimeHostSummary summary, int index) {
  final prefix = 'runtime_host_summary_${index + 1}';
  return [
    '${prefix}_host=${diagnosticValue(summary.host)}',
    '${prefix}_connections=${summary.connectionCount}',
    '${prefix}_active=${summary.activeCount}',
    '${prefix}_suspect=${summary.suspectCount}',
    '${prefix}_failed_samples=${summary.failedSampleCount}',
    '${prefix}_success_samples=${summary.successSampleCount}',
    if (summary.latestPath.isNotEmpty)
      '${prefix}_latest_path=${routeLabel(summary.latestPath)}',
    if (summary.latestReason.isNotEmpty)
      '${prefix}_latest_reason=${diagnosticFreeTextValue(summary.latestReason)}',
    if (summary.lastEventAt > 0)
      '${prefix}_last_event_at=${summary.lastEventAt}',
  ];
}

List<String> _decisionCacheLines(
    _RouteLabel routeLabel, DecisionCacheView cache, int index) {
  final prefix = 'decision_cache_${index + 1}';
  return [
    '${prefix}_match=${diagnosticValue(diagnosticMatchKey(cache.matchKind, cache.matchValue))}',
    '${prefix}_path=${routeLabel(cache.selectedPath.label)}',
    if (cache.strategy.isNotEmpty)
      '${prefix}_strategy=${diagnosticValue(cache.strategy)}',
    if (cache.reason.isNotEmpty)
      '${prefix}_reason=${diagnosticFreeTextValue(cache.reason)}',
    if (cache.source.isNotEmpty)
      '${prefix}_source=${diagnosticValue(cache.source)}',
    if (cache.sampleCount > 0) '${prefix}_samples=${cache.sampleCount}',
    if (cache.lastSampleAt > 0)
      '${prefix}_last_sample_at=${cache.lastSampleAt}',
    if (cache.successRate > 0) '${prefix}_success_rate=${cache.successRate}',
    if (cache.confidence > 0) '${prefix}_confidence=${cache.confidence}',
    if (cache.latencyMs > 0) '${prefix}_latency_ms=${cache.latencyMs}',
    if (cache.throughputBps > 0)
      '${prefix}_throughput_bps=${cache.throughputBps}',
    if (cache.expiresAt > 0) '${prefix}_expires_at=${cache.expiresAt}',
  ];
}

List<String> _runtimeObservationLines(
  _RouteLabel routeLabel,
  RuntimeObservationView observation,
  int index,
) {
  final prefix = 'runtime_connection_${index + 1}';
  return [
    '${prefix}_state=${diagnosticValue(observation.state)}',
    if (observation.routeSource != RuntimeRouteSource.unknown)
      '${prefix}_route_source=${observation.routeSource == RuntimeRouteSource.yaml ? 'yaml' : 'netpilot'}',
    if (observation.routeDecision case final decision?) ...[
      if (decision.originalAdapter.isNotEmpty)
        '${prefix}_original_adapter=${routeLabel(decision.originalAdapter)}',
      if (decision.originalLeaf.isNotEmpty)
        '${prefix}_original_leaf=${routeLabel(decision.originalLeaf)}',
      if (decision.reason != RuntimeRouteChangeReason.unknown)
        '${prefix}_route_change=${decision.reason.name}',
      if (decision.review case final review?) ...[
        '${prefix}_selection_basis=${review.basis.wire}',
        '${prefix}_candidate_count=${review.count}',
        '${prefix}_direct_candidate=${review.directCandidate}',
        if (review.directMissingIpVersion != 0)
          '${prefix}_direct_missing_ip_version=${review.directMissingIpVersion}',
        if (review.detail case final detail?)
          '${prefix}_selection_detail=${detail.wire}',
        if (review.priorDeliveryGapMs > 0)
          '${prefix}_prior_delivery_gap_ms=${review.priorDeliveryGapMs}',
        if (review.tlsRaceSkip case final skip?)
          '${prefix}_tls_race_skip=${skip.wire}',
        if (review.basis == RuntimeSelectionBasis.tlsRace) ...[
          '${prefix}_direct_raced=${review.directRaced}',
          if (review.serverHelloUs > 0)
            '${prefix}_server_hello_us=${review.serverHelloUs}',
        ],
      ],
    ],
    if (observation.network.isNotEmpty)
      '${prefix}_network=${diagnosticValue(observation.network)}',
    if (observation.host.isNotEmpty)
      '${prefix}_host=${diagnosticValue(observation.host)}',
    if (observation.destination.isNotEmpty)
      '${prefix}_destination=${diagnosticValue(observation.destination)}',
    if (observation.rule.isNotEmpty)
      '${prefix}_rule=${diagnosticValue(observation.rule)}',
    if (observation.outbound.isNotEmpty)
      '${prefix}_outbound=${routeLabel(observation.outbound)}',
    if (observation.outboundType.isNotEmpty)
      '${prefix}_outbound_type=${diagnosticValue(observation.outboundType)}',
    if (observation.chain.isNotEmpty)
      '${prefix}_chain=${observation.chain.map(routeLabel).join(',')}',
    '${prefix}_upload_bytes=${observation.uploadBytes}',
    '${prefix}_download_bytes=${observation.downloadBytes}',
    '${prefix}_suspect=${observation.suspect}',
    '${prefix}_actionable_failure=${observation.actionableFailure}',
    if (observation.reason.isNotEmpty)
      '${prefix}_reason=${diagnosticFreeTextValue(observation.reason)}',
    if (observation.createdAt > 0)
      '${prefix}_created_at=${observation.createdAt}',
    if (observation.observedAt > 0)
      '${prefix}_observed_at=${observation.observedAt}',
    if (observation.closedAt > 0) '${prefix}_closed_at=${observation.closedAt}',
    if (observation.provenance case final provenance?)
      ..._runtimeEvidenceProvenanceLines(provenance, prefix),
  ];
}

List<String> _runtimeSuspectLines(
  _RouteLabel routeLabel,
  RuntimeObservationView observation,
  int index,
) {
  final prefix = 'runtime_suspect_${index + 1}';
  return [
    if (observation.network.isNotEmpty)
      '${prefix}_network=${diagnosticValue(observation.network)}',
    if (observation.host.isNotEmpty)
      '${prefix}_host=${diagnosticValue(observation.host)}',
    if (observation.destination.isNotEmpty)
      '${prefix}_destination=${diagnosticValue(observation.destination)}',
    if (observation.outbound.isNotEmpty)
      '${prefix}_outbound=${routeLabel(observation.outbound)}',
    if (observation.outboundType.isNotEmpty)
      '${prefix}_outbound_type=${diagnosticValue(observation.outboundType)}',
    '${prefix}_upload_bytes=${observation.uploadBytes}',
    '${prefix}_download_bytes=${observation.downloadBytes}',
    if (observation.reason.isNotEmpty)
      '${prefix}_reason=${diagnosticFreeTextValue(observation.reason)}',
  ];
}

List<String> _metricSampleLines(
    _RouteLabel routeLabel, MetricSampleView sample, int index) {
  final prefix = 'runtime_metric_sample_${index + 1}';
  return [
    '${prefix}_match=${diagnosticValue(diagnosticMatchKey(sample.matchKind, sample.matchValue))}',
    '${prefix}_path=${routeLabel(sample.path.label)}',
    '${prefix}_success=${sample.success}',
    '${prefix}_inconclusive=${sample.inconclusive}',
    if (sample.latencyMs > 0) '${prefix}_latency_ms=${sample.latencyMs}',
    if (sample.throughputBps > 0)
      '${prefix}_throughput_bps=${sample.throughputBps}',
    if (sample.transferBytes > 0)
      '${prefix}_transfer_bytes=${sample.transferBytes}',
    if (sample.failureReason.isNotEmpty)
      '${prefix}_failure_reason=${diagnosticFreeTextValue(sample.failureReason)}',
    if (sample.recordedAt > 0) '${prefix}_recorded_at=${sample.recordedAt}',
    if (sample.provenance case final provenance?)
      ..._runtimeEvidenceProvenanceLines(provenance, prefix),
  ];
}

List<String> _runtimeEvidenceProvenanceLines(
  RuntimeEvidenceProvenanceView provenance,
  String prefix,
) =>
    [
      '${prefix}_evidence_profile_id=${diagnosticValue(provenance.profileId)}',
      '${prefix}_evidence_session=<redacted>',
      '${prefix}_evidence_session_generation=${provenance.tunnelSession.generation}',
      '${prefix}_evidence_session_revision=${provenance.tunnelSession.revision}',
      '${prefix}_evidence_artifact_sha256=${diagnosticValue(provenance.tunnelArtifact.configSha256)}',
      '${prefix}_evidence_source_state=${diagnosticValue(provenance.tunnelArtifact.sourceStateVersion.toString())}',
      '${prefix}_evidence_smart_routing=${provenance.tunnelArtifact.smartRouting}',
      '${prefix}_evidence_producer=${diagnosticValue(provenance.producerOpaqueId)}',
      '${prefix}_evidence_producer_generation=${provenance.producerGeneration}',
      '${prefix}_evidence_producer_kind=${diagnosticValue(provenance.producerKind)}',
    ];

class RuntimeHostSummary {
  const RuntimeHostSummary({
    required this.host,
    required this.connectionCount,
    required this.activeCount,
    required this.suspectCount,
    required this.failedSampleCount,
    required this.successSampleCount,
    required this.lastEventAt,
    required this.latestPath,
    required this.latestReason,
  });

  final String host;
  final int connectionCount;
  final int activeCount;
  final int suspectCount;
  final int failedSampleCount;
  final int successSampleCount;
  final int lastEventAt;
  final String latestPath;
  final String latestReason;

  bool get needsAttention => suspectCount > 0 || failedSampleCount > 0;

  int get issueScore => suspectCount * 100 + failedSampleCount * 20;
}

class _RuntimeHostSummaryBuilder {
  _RuntimeHostSummaryBuilder(this.host);

  final String host;
  int connectionCount = 0;
  int activeCount = 0;
  int suspectCount = 0;
  int failedSampleCount = 0;
  int successSampleCount = 0;
  int lastEventAt = 0;
  String latestPath = '';
  String latestReason = '';

  void addObservation(RuntimeObservationView observation) {
    connectionCount++;
    if (observation.active) {
      activeCount++;
    }
    if (observation.actionableFailure) {
      suspectCount++;
    }
    if (observation.lastEventAt >= lastEventAt) {
      lastEventAt = observation.lastEventAt;
      latestPath = observation.outbound;
      latestReason = observation.reason;
    }
  }

  void addSample(MetricSampleView sample) {
    if (sample.actionableFailure) {
      failedSampleCount++;
    } else if (sample.confirmedSuccess) {
      successSampleCount++;
    }
    if (sample.recordedAt >= lastEventAt) {
      lastEventAt = sample.recordedAt;
      latestPath = sample.path.label;
      latestReason = sample.failureReason;
    }
  }

  RuntimeHostSummary build() => RuntimeHostSummary(
        host: host,
        connectionCount: connectionCount,
        activeCount: activeCount,
        suspectCount: suspectCount,
        failedSampleCount: failedSampleCount,
        successSampleCount: successSampleCount,
        lastEventAt: lastEventAt,
        latestPath: latestPath,
        latestReason: latestReason,
      );
}

List<RuntimeHostSummary> runtimeHostSummaries(RuntimeConfigView config) {
  final builders = <String, _RuntimeHostSummaryBuilder>{};

  _RuntimeHostSummaryBuilder builderFor(String value) {
    final host = domainFilterHost(value);
    if (host.isEmpty) {
      return _RuntimeHostSummaryBuilder('');
    }
    return builders.putIfAbsent(host, () => _RuntimeHostSummaryBuilder(host));
  }

  for (final observation in config.observations) {
    final host = observation.host.isNotEmpty
        ? observation.host
        : _summaryObservationMatchValue(observation);
    final builder = builderFor(host);
    if (builder.host.isNotEmpty) {
      builder.addObservation(observation);
    }
  }
  for (final sample in config.metricSamples) {
    final kind = sample.matchKind.toUpperCase();
    if (!kind.startsWith('DOMAIN') && !kind.startsWith('IP')) {
      continue;
    }
    final builder = builderFor(sample.matchValue);
    if (builder.host.isNotEmpty) {
      builder.addSample(sample);
    }
  }

  final summaries = builders.values.map((builder) => builder.build()).toList()
    ..sort((left, right) {
      final issue = right.issueScore.compareTo(left.issueScore);
      if (issue != 0) {
        return issue;
      }
      return right.lastEventAt.compareTo(left.lastEventAt);
    });
  return summaries;
}

String _summaryObservationMatchValue(RuntimeObservationView observation) {
  final host = observation.host.trim();
  if (host.isNotEmpty) {
    return host;
  }
  final destination = observation.destination.trim();
  if (destination.isEmpty) {
    return '';
  }
  if (destination.startsWith('[')) {
    final end = destination.indexOf(']');
    if (end > 1) {
      return destination.substring(1, end);
    }
  }
  final portIndex = destination.lastIndexOf(':');
  if (portIndex > 0 && destination.indexOf(':') == portIndex) {
    return destination.substring(0, portIndex);
  }
  return destination;
}
