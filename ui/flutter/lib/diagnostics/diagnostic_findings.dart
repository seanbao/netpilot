import '../app_strings.dart';
import '../bridge/models.dart';
import 'connection_readiness.dart';
import 'path_probe_coverage.dart';
import 'runtime_session_scope.dart';
import 'start_network_guidance.dart';
import 'status_classifier.dart';
import 'system_diagnostics.dart';

const diagnosticFlutterFrozenFrameThresholdMs = 700;
const diagnosticDetachedStoppingThresholdSeconds = 120;

enum DiagnosticSeverity { error, warning, ok, info }

enum DiagnosticIntent {
  refresh,
  exportLog,
  reviewErrors,
  openSettings,
  inspectProbe
}

class DiagnosticFinding {
  const DiagnosticFinding({
    required this.key,
    required this.severity,
    required this.title,
    required this.detail,
    this.action = '',
    this.intent,
  });

  final String key;
  final DiagnosticSeverity severity;
  final String title;
  final String detail;
  final String action;
  final DiagnosticIntent? intent;
}

String diagnosticState(
  TunnelStatusView status,
  PathProbeResultView? pathProbeResult, {
  RuntimeConfigView? runtimeConfig,
  RuntimeSessionScope? evidenceScope,
  bool desktopHost = false,
}) {
  final lifecycle = status.lifecycle;
  final runtime = status.runtime;
  final message = lifecycle.message;
  switch (lifecycle.state) {
    case TunnelLifecycleStateView.stopped:
      return 'stopped';
    case TunnelLifecycleStateView.awaitingAuthorization:
      return 'waiting_system_vpn_confirmation';
    case TunnelLifecycleStateView.starting:
      return 'starting';
    case TunnelLifecycleStateView.running:
      final engineActive = runtime.proxyEngineActive(desktopHost: desktopHost);
      if (runtime.ingressActive == false) {
        return 'running_without_tun';
      }
      if (engineActive == false) {
        return 'running_without_core';
      }
      if (!runtimeReadinessEvidenceComplete(
        hostRuntimeActive: runtime.hostRuntimeActive,
        tunIngressReady: runtime.ingressActive,
        coreControlReady: engineActive,
        monitorRunning: runtime.monitor?.connectionState ==
            RuntimeMonitorConnectionStateView.connected,
      )) {
        return 'running_data_plane_unverified';
      }
      final pathProbeResults =
          pathProbeResult?.results ?? const <PathProbeItemView>[];
      if (pathProbeResults.isNotEmpty) {
        final coverage = PathProbeCoverage.fromResult(pathProbeResult!);
        final ok = coverage.okCount;
        if (ok == 0) {
          return 'path_probe_all_failed';
        }
        if (coverage.incomplete) {
          return 'path_probe_partial_failure';
        }
        if (ok == pathProbeResults.length) {
          // A candidate probe alone does not cross the full App -> VPN -> TUN
          // path. Only an exact-owner bidirectional connection can upgrade the
          // data-plane status.
          return _hasCurrentTunnelBidirectionalTraffic(
            status,
            runtimeConfig,
            evidenceScope,
          )
              ? 'ready'
              : 'running_data_plane_unverified';
        }
        return 'path_probe_partial_failure';
      }
      return _hasCurrentTunnelBidirectionalTraffic(
              status, runtimeConfig, evidenceScope)
          ? 'ready'
          : 'running_data_plane_unverified';
    case TunnelLifecycleStateView.stopping:
      return 'stopping';
    case TunnelLifecycleStateView.failed:
      if (message.startsWith(
        'Android did not deliver VpnService start within',
      )) {
        return 'start_request_not_delivered';
      }
      if (message.startsWith('VPN startup did not finish within')) {
        return 'vpn_core_start_timeout';
      }
      if (message == 'vpn permission denied') {
        return 'vpn_permission_denied';
      }
      return 'error';
  }
}

bool _hasCurrentTunnelBidirectionalTraffic(
  TunnelStatusView status,
  RuntimeConfigView? runtimeConfig,
  RuntimeSessionScope? evidenceScope,
) {
  if (runtimeConfig == null) return false;
  final scoped = evidenceScope ??
      scopeRuntimeEvidenceToCurrentTunnelSession(
        config: runtimeConfig,
        tunnelStatus: status,
      );
  return scoped.config.observations.any(
    (observation) =>
        observation.uploadBytes > 0 && observation.downloadBytes > 0,
  );
}

List<DiagnosticFinding> diagnosticFindings({
  required AppStrings t,
  required ProfileView? profile,
  required RuntimeConfigView? runtimeConfig,
  required bool? smartRouting,
  required int compileWarningCount,
  required TunnelStatusView tunnelStatus,
  required HostDiagnosticsView? hostDiagnostics,
  required NotificationPermissionView? notificationPermission,
  required PathProbeResultView? pathProbeResult,
  RuntimeSessionScope? evidenceScope,
  int nowSeconds = 0,
}) {
  final findings = <DiagnosticFinding>[];
  final lifecycle = tunnelStatus.lifecycle;
  final runtime = tunnelStatus.runtime;
  final sessionScope = evidenceScope ??
      (runtimeConfig == null
          ? null
          : scopeRuntimeEvidenceToCurrentTunnelSession(
              config: runtimeConfig, tunnelStatus: tunnelStatus));
  final state = diagnosticState(
    tunnelStatus,
    pathProbeResult,
    runtimeConfig: runtimeConfig,
    desktopHost: t.isDesktop,
    evidenceScope: sessionScope,
  );
  final networkIssue = t.isDesktop ? null : tunnelStatus.lastStartNetworkIssue;
  final action = t.diagnosticNextAction(
    state,
    message: lifecycle.message,
  );

  if (profile == null) {
    findings.add(DiagnosticFinding(
      key: 'profile_missing',
      severity: DiagnosticSeverity.error,
      title: t.diagnosticConfigCheck,
      detail: t.profileRequired,
      action: t.importConfigFirst,
    ));
  } else if ((runtimeConfig?.availablePaths.length ?? 0) == 0) {
    findings.add(DiagnosticFinding(
      key: 'paths_missing',
      severity: DiagnosticSeverity.error,
      title: t.diagnosticConfigCheck,
      detail: t.diagnosticConfigNoPaths,
      action: t.importConfigFirst,
    ));
  } else if (compileWarningCount > 0) {
    findings.add(DiagnosticFinding(
      key: 'compile_warnings',
      severity: DiagnosticSeverity.warning,
      title: t.diagnosticConfigCheck,
      detail: t.diagnosticConfigWarnings(compileWarningCount),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  } else {
    findings.add(DiagnosticFinding(
      key: 'config_ok',
      severity: DiagnosticSeverity.ok,
      title: t.diagnosticConfigCheck,
      detail: t.diagnosticConfigOk,
    ));
  }

  final notificationDenied = notificationPermission != null &&
      notificationPermission.required &&
      !notificationPermission.granted;
  if (notificationDenied) {
    findings.add(DiagnosticFinding(
      key: 'notification_denied',
      severity: DiagnosticSeverity.warning,
      title: t.notificationPermissionTitle,
      detail: t.diagnosticNotificationDenied,
      action: t.openSystemSettings,
      intent: DiagnosticIntent.openSettings,
    ));
  }

  final monitorConnected = runtime.monitor?.connectionState ==
      RuntimeMonitorConnectionStateView.connected;
  final sessionUpdatedAt = lifecycle.sessionCursor?.updatedAt ?? 0;
  final detachedStoppingAgeSeconds = nowSeconds > 0 && sessionUpdatedAt > 0
      ? ((nowSeconds * 1000 - sessionUpdatedAt).clamp(0, 1 << 62) ~/ 1000)
      : 0;
  final stoppingOwnerDetached = lifecycle.state ==
          TunnelLifecycleStateView.stopping &&
      runtime.hostRuntimeActive == false &&
      runtime.ingressActive == false &&
      runtime.controlEndpointActive == false &&
      runtime.nativeOwnerConfirmed == false &&
      detachedStoppingAgeSeconds >= diagnosticDetachedStoppingThresholdSeconds;
  if (lifecycle.state == TunnelLifecycleStateView.running &&
      runtime.hostRuntimeActive == true &&
      runtime.ingressActive == true &&
      runtime.proxyEngineActive(desktopHost: t.isDesktop) == true &&
      monitorConnected) {
    findings.add(DiagnosticFinding(
      key: 'runtime_running',
      severity: DiagnosticSeverity.ok,
      title: t.diagnosticStatusCheck,
      detail: t.diagnosticStatusRunningOk,
    ));
  } else if (stoppingOwnerDetached) {
    findings.add(DiagnosticFinding(
      key: 'runtime_stopping_owner_detached',
      severity: DiagnosticSeverity.error,
      title: t.diagnosticStatusCheck,
      detail: t.diagnosticStoppingOwnerDetached(detachedStoppingAgeSeconds),
      action: t.diagnosticStoppingOwnerDetachedAction,
    ));
  } else {
    final severity = switch (lifecycle.state) {
      TunnelLifecycleStateView.stopped ||
      TunnelLifecycleStateView.stopping =>
        DiagnosticSeverity.info,
      TunnelLifecycleStateView.awaitingAuthorization ||
      TunnelLifecycleStateView.starting =>
        DiagnosticSeverity.warning,
      TunnelLifecycleStateView.running
          when runtime.hostRuntimeActive != false &&
              runtime.ingressActive != false &&
              runtime.proxyEngineActive(desktopHost: t.isDesktop) != false =>
        DiagnosticSeverity.warning,
      TunnelLifecycleStateView.running ||
      TunnelLifecycleStateView.failed =>
        DiagnosticSeverity.error,
    };
    final monitorUnconfirmed =
        lifecycle.state == TunnelLifecycleStateView.running &&
            severity == DiagnosticSeverity.warning;
    findings.add(DiagnosticFinding(
      key: 'runtime_$state',
      severity: severity,
      title: t.diagnosticStatusCheck,
      detail: monitorUnconfirmed
          ? (t.isZh
              ? '连接监测状态尚未确认。'
              : 'Connection monitoring has not been confirmed yet.')
          : t.diagnosticStatusProblem(
              tunnelStopAwaitingReconciliation(tunnelStatus)
                  ? t.connectionStopAwaitingConfirmation
                  : t.statusLabel(_statusLabelKey(lifecycle.state)),
            ),
      // The specific start failure below has its own recovery guidance.
      action: networkIssue != null
          ? ''
          : monitorUnconfirmed
              ? t.refreshRuntimeData
              : action,
      intent: monitorUnconfirmed ? DiagnosticIntent.refresh : null,
    ));
  }

  final artifactApply = lifecycle.artifactApply;
  switch (artifactApply.state) {
    case TunnelArtifactApplyStateView.pending:
      findings.add(DiagnosticFinding(
        key: 'runtime_apply_pending',
        severity: DiagnosticSeverity.warning,
        title: t.runtimeApplyStatusTitle,
        detail: t.runtimeApplyPendingDetail(
          artifactApply.failure?.message ?? '',
        ),
        action: t.diagnosticExportAction,
        intent: DiagnosticIntent.exportLog,
      ));
      break;
    case TunnelArtifactApplyStateView.failed:
      if (networkIssue != null) {
        findings.add(DiagnosticFinding(
          key: networkIssue == StartNetworkIssue.providers
              ? 'runtime_start_providers_unavailable'
              : 'runtime_start_network_timeout',
          severity: DiagnosticSeverity.error,
          title: networkIssue.title(t),
          detail: networkIssue.reason(t),
          action: networkIssue.diagnosticStep(t),
        ));
        break;
      }
      findings.add(DiagnosticFinding(
        key: 'runtime_apply_failed',
        severity: DiagnosticSeverity.error,
        title: t.runtimeApplyStatusTitle,
        detail: t.runtimeApplyFailed(artifactApply.failure?.message ?? ''),
        action: t.diagnosticExportAction,
        intent: DiagnosticIntent.exportLog,
      ));
      break;
    case TunnelArtifactApplyStateView.notRequired:
    case TunnelArtifactApplyStateView.applied:
      break;
  }

  final android = hostDiagnostics?.android;
  final mainLooper = android?.mainLooper;
  final stallCount = mainLooper?.stallCount ?? 0;
  final lastStallLagMs = mainLooper?.lastStallLagMs ?? 0;
  if (mainLooper != null && (stallCount > 0 || lastStallLagMs >= 5000)) {
    final effectiveStallCount = stallCount <= 0 ? 1 : stallCount;
    final stallLag =
        lastStallLagMs > 0 ? lastStallLagMs : mainLooper.maxLagMs ?? 0;
    final sessionStartedAt = mainLooper.sessionStartedAt ?? 0;
    final lastStallAt = mainLooper.lastStallAt ?? 0;
    final attributed = sessionStartedAt > 0 && lastStallAt > 0;
    final historical = attributed && lastStallAt < sessionStartedAt;
    final teardownStall = watchdogStackLooksLikeWindowTeardown(
      mainLooper.lastStallStack ?? '',
    );
    findings.add(DiagnosticFinding(
      key: historical
          ? 'android_main_thread_stall_history'
          : !attributed
              ? 'android_main_thread_stall_unattributed'
              : teardownStall
                  ? 'android_main_thread_teardown_stall'
                  : 'android_main_thread_stalled',
      severity: historical || !attributed || teardownStall
          ? DiagnosticSeverity.info
          : DiagnosticSeverity.warning,
      title: t.androidRuntime,
      detail: historical || !attributed
          ? t.diagnosticAndroidMainThreadStallHistory(
              effectiveStallCount, stallLag, historical)
          : teardownStall
              ? t.diagnosticAndroidMainThreadTeardownStall(
                  effectiveStallCount, stallLag)
              : t.diagnosticAndroidMainThreadStalled(
                  effectiveStallCount, stallLag),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }
  // A retained historical stall cannot hide a new, still-unacknowledged ping.
  if ((mainLooper?.pendingLagMs ?? 0) >= 5000) {
    findings.add(DiagnosticFinding(
      key: 'android_main_thread_pending',
      severity: DiagnosticSeverity.warning,
      title: t.androidRuntime,
      detail: t.diagnosticAndroidMainThreadPending(mainLooper!.pendingLagMs!),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }

  final platformCollectionIssues = hostDiagnostics?.collectionIssues
          .where((issue) => issue.section == HostDiagnosticSectionView.platform)
          .toList(growable: false) ??
      const <HostDiagnosticCollectionIssueView>[];
  if (platformCollectionIssues.isNotEmpty) {
    findings.add(DiagnosticFinding(
      key: 'android_runtime_diagnostics_partial',
      severity: DiagnosticSeverity.warning,
      title: t.androidRuntime,
      detail: t.diagnosticAndroidRuntimeDiagnosticsPartial(
        platformCollectionIssues.length,
        platformCollectionIssues.map((issue) => issue.message).join('; '),
      ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }

  final processExit = mostRelevantAndroidProcessExit(
    android?.recentApplicationExits ?? const [],
  );
  final processExitIsVendorStop = processExit != null &&
      processExitLooksLikeVendorStop(
        reason: processExit.reason,
        description: processExit.description,
      );
  if (processExit != null) {
    findings.add(DiagnosticFinding(
      key: 'android_process_exit_${processExit.reason}',
      severity: androidProcessExitSeverity(
        reason: processExit.reason,
        description: processExit.description,
      ),
      title: t.androidRuntime,
      detail: t.diagnosticAndroidProcessExit(
        processExit.reason,
        processExit.description,
      ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }

  _addUiDiagnosticFindings(
    findings: findings,
    t: t,
    ui: hostDiagnostics?.ui,
    android: android,
    processExitIsVendorStop: processExitIsVendorStop,
  );

  final monitor = runtime.monitor;
  if ((monitor?.reportFailures ?? 0) > 0) {
    findings.add(DiagnosticFinding(
      key: 'runtime_monitor_report_failures',
      severity: DiagnosticSeverity.warning,
      title: t.diagnosticRuntimeCheck,
      detail: t.diagnosticRuntimeMonitorReportFailures(
        monitor!.reportFailures,
        monitor.lastError,
      ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }
  if ((monitor?.droppedEventBatches ?? 0) > 0) {
    findings.add(DiagnosticFinding(
      key: 'runtime_monitor_dropped_event_batches',
      severity: DiagnosticSeverity.warning,
      title: t.diagnosticRuntimeCheck,
      detail: t.diagnosticRuntimeMonitorDroppedEvents(
        monitor!.droppedEventBatches,
      ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }
  final config = runtimeConfig;
  if (config != null) {
    if (smartRouting == false) {
      findings.add(DiagnosticFinding(
        key: 'dynamic_rules_disabled',
        severity: DiagnosticSeverity.info,
        title: t.smartRouting,
        detail: t.diagnosticOverrideDisabled,
      ));
    }
    if (!config.runtimePolicy.enabled) {
      findings.add(DiagnosticFinding(
        key: 'automatic_learning_disabled',
        severity: DiagnosticSeverity.info,
        title: t.netpilotOverride,
        detail: t.diagnosticLearningDisabled,
      ));
    }
    if (smartRouting == true &&
        config.runtimePolicy.enabled &&
        config.runtimePolicy.candidatePaths.isEmpty) {
      findings.add(DiagnosticFinding(
        key: 'candidate_paths_missing',
        severity: DiagnosticSeverity.warning,
        title: t.pathList,
        detail: t.diagnosticConfigCandidateMissing,
      ));
    }
  }

  final probe = pathProbeResult;
  if (probe == null || probe.results.isEmpty) {
    final running = lifecycle.state == TunnelLifecycleStateView.running;
    findings.add(DiagnosticFinding(
      key: 'path_probe_not_run',
      // A probe is optional. Not running one is not a failure or warning.
      severity: DiagnosticSeverity.info,
      title: t.diagnosticPathCheck,
      detail: t.diagnosticPathNotRun,
      action: running ? t.probePaths : t.connect,
      intent: running ? DiagnosticIntent.inspectProbe : null,
    ));
  } else {
    final coverage = PathProbeCoverage.fromResult(probe);
    final okCount = coverage.okCount;
    final coverageIncomplete = coverage.incomplete;
    if (okCount == 0) {
      findings.add(DiagnosticFinding(
        key: 'path_probe_all_failed',
        severity: DiagnosticSeverity.error,
        title: t.diagnosticPathCheck,
        detail: t.diagnosticPathAllFailed(probe.results.length),
        action: t.diagnosticExportAction,
        intent: DiagnosticIntent.exportLog,
      ));
    } else if (okCount < probe.results.length) {
      findings.add(DiagnosticFinding(
        key: 'path_probe_partial_failure',
        severity: DiagnosticSeverity.warning,
        title: t.diagnosticPathCheck,
        detail: t.diagnosticPathPartial(okCount, probe.results.length),
      ));
    } else if (!coverageIncomplete) {
      findings.add(DiagnosticFinding(
        key: 'path_probe_ok',
        severity: DiagnosticSeverity.ok,
        title: t.diagnosticPathCheck,
        detail: t.diagnosticPathOk(okCount, probe.results.length),
      ));
    }
    if (coverageIncomplete) {
      findings.add(DiagnosticFinding(
        key: 'path_probe_truncated',
        severity: DiagnosticSeverity.warning,
        title: t.diagnosticPathCheck,
        detail: t.diagnosticPathTruncated(
          okCount,
          coverage.returnedCount,
          coverage.totalCount,
        ),
      ));
    }
  }

  if (sessionScope != null) {
    final currentSessionConfig = sessionScope.config;
    final latestRuntimeAt = latestRuntimeDataAtSeconds(currentSessionConfig);
    final currentSeconds = nowSeconds > 0
        ? nowSeconds
        : DateTime.now().millisecondsSinceEpoch ~/ 1000;
    if (latestRuntimeAt > 0) {
      final latestRuntimeAgeSeconds = currentSeconds - latestRuntimeAt;
      if (latestRuntimeAgeSeconds > 3600) {
        findings.add(DiagnosticFinding(
          key: 'runtime_data_stale',
          severity: DiagnosticSeverity.warning,
          title: t.diagnosticRuntimeCheck,
          detail: t.diagnosticRuntimeDataStale(latestRuntimeAgeSeconds),
          action: t.refreshRuntimeData,
          intent: DiagnosticIntent.refresh,
        ));
      }
    }
    final suspectObservations =
        currentSessionConfig.observations.where((row) => row.actionableFailure);
    final suspectCount = suspectObservations.length;
    final suspectTargets = suspectObservations
        .map((observation) => observation.host.isNotEmpty
            ? observation.host.toLowerCase()
            : observation.destination.toLowerCase())
        .where((target) => target.isNotEmpty)
        .toSet();
    final suspectTargetCount =
        suspectTargets.isEmpty ? suspectCount : suspectTargets.length;
    final uncertain = currentSessionConfig.observations.any((row) =>
            row.downloadBytes == 0 && (row.uploadBytes > 0 || row.suspect)) ||
        currentSessionConfig.metricSamples.any((sample) => sample.inconclusive);
    final activeCount = currentSessionConfig.activeObservations.length;
    final failedSamples = currentSessionConfig.metricSamples
        .where((sample) => sample.actionableFailure)
        .length;
    if (suspectCount > 0) {
      findings.add(DiagnosticFinding(
        key: 'runtime_suspect',
        severity: DiagnosticSeverity.warning,
        title: t.diagnosticRuntimeCheck,
        detail: t.diagnosticRuntimeSuspect(suspectCount, suspectTargetCount),
        action: t.diagnosticFilterSuspectAction,
        intent: DiagnosticIntent.reviewErrors,
      ));
    } else if (failedSamples > 0) {
      findings.add(DiagnosticFinding(
        key: 'runtime_failed_samples',
        severity: DiagnosticSeverity.warning,
        title: t.diagnosticRuntimeCheck,
        detail: t.diagnosticRuntimeFailedSamples(failedSamples),
      ));
    } else if (activeCount > 0) {
      findings.add(DiagnosticFinding(
        key: 'runtime_active',
        severity: DiagnosticSeverity.info,
        title: t.diagnosticRuntimeCheck,
        detail: t.diagnosticRuntimeActive(activeCount),
      ));
    } else if (uncertain) {
      findings.add(DiagnosticFinding(
        key: 'runtime_inconclusive',
        severity: DiagnosticSeverity.info,
        title: t.diagnosticRuntimeCheck,
        detail: t.diagnosticRuntimeInconclusive,
      ));
    }
    if (!sessionScope.canConcludeHealthy) {
      findings.add(DiagnosticFinding(
        key: 'runtime_evidence_incomplete',
        severity: DiagnosticSeverity.warning,
        title: t.diagnosticRuntimeCheck,
        detail: _runtimeEvidenceInsufficientDetail(
          t,
          hasCurrentTunnelOwner: sessionScope.hasCurrentTunnelOwner,
          hasUnscopedRecords: sessionScope.hasUnscopedRecords,
          hasIndependentCoreSnapshots: sessionScope.hasIndependentCoreSnapshots,
          observationCoverage: sessionScope.observationCoverage,
          metricSampleCoverage: sessionScope.metricSampleCoverage,
        ),
      ));
    } else if (!uncertain &&
        suspectCount == 0 &&
        failedSamples == 0 &&
        activeCount == 0) {
      findings.add(DiagnosticFinding(
        key: 'runtime_ok',
        severity: DiagnosticSeverity.ok,
        title: t.diagnosticRuntimeCheck,
        detail: t.diagnosticRuntimeOk,
      ));
    }
  }

  return findings;
}

String _runtimeEvidenceInsufficientDetail(
  AppStrings t, {
  required bool hasCurrentTunnelOwner,
  required bool hasUnscopedRecords,
  required bool hasIndependentCoreSnapshots,
  required RuntimeObservationCoverageView observationCoverage,
  required RuntimeMetricSampleCoverageView metricSampleCoverage,
}) {
  if (t.isDesktop) {
    if (!hasCurrentTunnelOwner) {
      return t.isZh
          ? '尚未确认当前代理会话，暂不显示历史连接。'
          : 'No confirmed proxy session. Previous connections are hidden.';
    }
    if (hasIndependentCoreSnapshots) {
      return t.isZh
          ? '配置和连接记录的读取时间不同，请刷新后核对。'
          : 'The profile and records were read separately. Refresh to compare.';
    }
    if (hasUnscopedRecords) {
      return t.isZh
          ? '已排除无法确认属于本次连接的记录。'
          : 'Records outside this proxy session are excluded.';
    }
    return t.isZh
        ? '当前记录不足以确认网络状态，请通过代理访问后刷新。'
        : 'Not enough current data. Send a request through the proxy and refresh.';
  }
  if (t.isZh) {
    if (!hasCurrentTunnelOwner) {
      return '当前没有可确认的 VPN 会话标识，因此无法证明现有记录属于这次连接，也不能据此判定网络正常。';
    }
    if (hasIndependentCoreSnapshots) {
      return '连接记录和测试样本已分别读取，但与配置不是同一快照；综合网络状态暂时未知。';
    }
    if (!observationCoverage.isExactOwnerSnapshot ||
        !observationCoverage.exactOwnerRetainedWindowComplete) {
      return '本次 VPN 的连接记录尚未全部读取；当前只看到一部分数据，不能据此判定网络正常。';
    }
    if (!observationCoverage.retentionSaturationKnown) {
      return '无法确认连接记录是否完整保留；当前结果可能缺少较早记录，不能据此判定网络正常。';
    }
    if (observationCoverage.retentionSaturated) {
      return '连接记录空间已满，较早记录可能已被移除；当前数据不能代表整个 VPN 会话。';
    }
    if (!metricSampleCoverage.isExactOwnerSnapshot ||
        !metricSampleCoverage.exactOwnerRetainedWindowComplete) {
      return '本次 VPN 的测试样本尚未全部读取；当前只看到一部分数据，不能据此判定网络正常。';
    }
    if (!metricSampleCoverage.retentionSaturationKnown) {
      return '无法确认测试样本是否完整保留；当前结果可能缺少较早样本，不能据此判定网络正常。';
    }
    if (metricSampleCoverage.retentionSaturated) {
      return '测试样本空间已满，较早样本可能已被移除；当前数据不能代表整个 VPN 会话。';
    }
    if (hasUnscopedRecords) {
      return '部分运行记录来自另一次或无法确认的 VPN 会话，已排除；剩余证据不足以判定本次网络正常。';
    }
    return '没有找到能确认属于本次 VPN 会话的运行记录，因此暂不能判定网络正常。';
  }
  if (!hasCurrentTunnelOwner) {
    return 'No current VPN session identity can be confirmed, so existing records cannot be proven to belong to this connection or show that network access is healthy.';
  }
  if (hasIndependentCoreSnapshots) {
    return 'Connections and test samples were read independently from the configuration. Combined network health is currently unknown.';
  }
  if (!observationCoverage.isExactOwnerSnapshot ||
      !observationCoverage.exactOwnerRetainedWindowComplete) {
    return 'Connection records for this VPN have not been fully loaded. The partial data cannot prove healthy network access.';
  }
  if (!observationCoverage.retentionSaturationKnown) {
    return 'Connection-record retention is unknown. Earlier records may be missing, so the current result cannot prove healthy network access.';
  }
  if (observationCoverage.retentionSaturated) {
    return 'Connection-record storage is full and older records may have been removed. Current data does not represent the whole VPN session.';
  }
  if (!metricSampleCoverage.isExactOwnerSnapshot ||
      !metricSampleCoverage.exactOwnerRetainedWindowComplete) {
    return 'Test samples for this VPN have not been fully loaded. The partial data cannot prove healthy network access.';
  }
  if (!metricSampleCoverage.retentionSaturationKnown) {
    return 'Test-sample retention is unknown. Earlier samples may be missing, so the current result cannot prove healthy network access.';
  }
  if (metricSampleCoverage.retentionSaturated) {
    return 'Test-sample storage is full and older samples may have been removed. Current data does not represent the whole VPN session.';
  }
  if (hasUnscopedRecords) {
    return 'Some records belong to another or unconfirmed VPN session and were excluded. The remaining evidence is insufficient to classify this connection as healthy.';
  }
  return 'No runtime records can be confirmed as belonging to this VPN session, so network access cannot yet be classified as healthy.';
}

void _addUiDiagnosticFindings({
  required List<DiagnosticFinding> findings,
  required AppStrings t,
  required UiHostDiagnosticsView? ui,
  required AndroidHostDiagnosticsView? android,
  required bool processExitIsVendorStop,
}) {
  final currentSession = ui?.currentSession;
  final androidSessionStartedAt = android?.mainLooper?.sessionStartedAt ?? 0;
  final uiSessionStartedAt = currentSession?.startedAt ?? 0;
  final currentSessionId = currentSession?.sessionId ?? '';
  final hasSamples = (currentSession?.heartbeatCount ?? 0) > 0;
  final historicalSession = hasSamples &&
      androidSessionStartedAt > 0 &&
      uiSessionStartedAt > 0 &&
      uiSessionStartedAt < androidSessionStartedAt;
  final currentSessionAttributed = hasSamples &&
      currentSessionId.isNotEmpty &&
      androidSessionStartedAt > 0 &&
      uiSessionStartedAt >= androidSessionStartedAt &&
      (currentSession?.lastHeartbeatAt ?? 0) >= uiSessionStartedAt;
  final previousSession = ui?.previousSession;
  final previousFrames = ui?.previousFrames;
  final previousInput = ui?.previousInput;
  final previousNativeInput = android?.previousNativeInput;
  final previousSessionInterrupted =
      (previousSession?.sessionId?.isNotEmpty ?? false) &&
          previousSession?.cleanShutdown == false &&
          previousSession?.tunnelState == TunnelLifecycleStateView.running;
  if (previousSessionInterrupted) {
    final previousSessionHasUiStallSignal =
        (previousSession?.maxForegroundGapMs ?? 0) >= 10000 ||
            (previousSession?.maxEventLoopLagMs ?? 0) >= 5000 ||
            (previousFrames?.frozenFrameCount ?? 0) > 0 ||
            (previousFrames?.maxTotalMs ?? 0) >=
                diagnosticFlutterFrozenFrameThresholdMs;
    final previousSessionHasSilentForegroundGap =
        (previousSession?.sinceLastForegroundMs ?? 0) >= 10000;
    findings.add(DiagnosticFinding(
      key: 'flutter_previous_session_interrupted',
      severity: processExitIsVendorStop &&
              !previousSessionHasUiStallSignal &&
              !previousSessionHasSilentForegroundGap
          ? DiagnosticSeverity.info
          : DiagnosticSeverity.warning,
      title: t.diagnosticPreviousUiSession,
      detail: t.diagnosticUiPreviousSessionUnclean(
        previousSession?.restartGapMs ?? 0,
        previousSession?.sinceLastForegroundMs ?? 0,
        previousSession?.tunnelState?.wireName ?? '',
      ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
    if ((previousInput?.pointerDownCount ?? 0) > 0 ||
        (previousInput?.pointerUpCount ?? 0) > 0) {
      findings.add(DiagnosticFinding(
        key: 'flutter_previous_session_input_events',
        severity: DiagnosticSeverity.info,
        title: t.diagnosticPreviousUiSession,
        detail: t.diagnosticUiPreviousInputEvents(
          previousInput?.pointerDownCount ?? 0,
          previousInput?.pointerUpCount ?? 0,
          previousInput?.lastPointerAgeMs ?? 0,
          previousInput?.lastPointerKind?.name ?? '',
        ),
        action: t.diagnosticExportAction,
        intent: DiagnosticIntent.exportLog,
      ));
    }
    if ((previousNativeInput?.pointerDownCount ?? 0) > 0 ||
        (previousNativeInput?.pointerUpCount ?? 0) > 0) {
      findings.add(DiagnosticFinding(
        key: 'android_previous_session_input_events',
        severity: DiagnosticSeverity.info,
        title: t.diagnosticPreviousUiSession,
        detail: t.diagnosticAndroidPreviousInputEvents(
          previousNativeInput?.pointerDownCount ?? 0,
          previousNativeInput?.pointerUpCount ?? 0,
          previousNativeInput?.lastPointerAgeMs ?? 0,
          previousNativeInput?.lastPointerKind?.name ?? '',
        ),
        action: t.diagnosticExportAction,
        intent: DiagnosticIntent.exportLog,
      ));
    }
  } else if ((previousSession?.maxForegroundGapMs ?? 0) >= 10000 ||
      (previousSession?.maxEventLoopLagMs ?? 0) >= 5000) {
    findings.add(DiagnosticFinding(
      key: 'flutter_previous_session_stalled',
      severity: DiagnosticSeverity.warning,
      title: t.diagnosticPreviousUiSession,
      detail: t.diagnosticUiPreviousSessionInterrupted(
        previousSession?.restartGapMs ?? 0,
        previousSession?.maxForegroundGapMs ?? 0,
        previousSession?.maxEventLoopLagMs ?? 0,
      ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }
  if ((previousFrames?.frozenFrameCount ?? 0) > 0 ||
      (previousFrames?.maxTotalMs ?? 0) >=
          diagnosticFlutterFrozenFrameThresholdMs) {
    findings.add(DiagnosticFinding(
      key: 'flutter_previous_session_long_frames',
      severity: DiagnosticSeverity.warning,
      title: t.diagnosticPreviousUiSession,
      detail: t.diagnosticUiPreviousFrameJank(
        previousFrames?.slowFrameCount ?? 0,
        previousFrames?.frozenFrameCount ?? 0,
        previousFrames?.maxTotalMs ?? 0,
      ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }
  final uiGap = currentSession?.maxForegroundGapMs ?? 0;
  final uiLag = currentSession?.maxEventLoopLagMs ?? 0;
  if (historicalSession) {
    findings.add(DiagnosticFinding(
      key: 'flutter_ui_heartbeat_history',
      severity: DiagnosticSeverity.info,
      title: t.diagnosticUiCheck,
      detail: t.diagnosticUiHeartbeatHistory(uiGap, uiLag),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  } else if (!currentSessionAttributed) {
    findings.add(DiagnosticFinding(
      key: 'flutter_ui_heartbeat_unavailable',
      severity: DiagnosticSeverity.info,
      title: t.diagnosticUiCheck,
      detail: t.diagnosticUiHeartbeatUnavailable,
    ));
  } else if (uiGap >= 10000 || uiLag >= 5000) {
    findings.add(DiagnosticFinding(
      key: 'flutter_ui_heartbeat_stalled',
      severity: DiagnosticSeverity.warning,
      title: t.diagnosticUiCheck,
      detail: t.diagnosticUiHeartbeatStalled(uiGap, uiLag),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  } else {
    findings.add(DiagnosticFinding(
      key: 'flutter_ui_heartbeat_ok',
      severity: DiagnosticSeverity.ok,
      title: t.diagnosticUiCheck,
      detail: t.diagnosticUiHeartbeatOk,
    ));
  }
  final watchdog = ui?.watchdog;
  if ((watchdog?.stallCount ?? 0) > 0 ||
      (watchdog?.lastStallAgeMs ?? 0) >= 8000) {
    final stallSessionId = watchdog?.lastStallSessionId ?? '';
    final lastStallAt = watchdog?.lastStallAt ?? 0;
    final beforeAndroidSession = androidSessionStartedAt > 0 &&
        lastStallAt > 0 &&
        lastStallAt < androidSessionStartedAt;
    final beforeUiSession = uiSessionStartedAt > 0 &&
        lastStallAt > 0 &&
        lastStallAt < uiSessionStartedAt;
    // A different ID alone cannot establish that a retained observation is
    // older. Missing or conflicting ownership remains unattributed.
    final historical = beforeAndroidSession || beforeUiSession;
    final current = currentSessionAttributed &&
        stallSessionId == currentSessionId &&
        lastStallAt >= uiSessionStartedAt;
    findings.add(DiagnosticFinding(
      key: historical
          ? 'flutter_heartbeat_watchdog_history'
          : current
              ? 'flutter_heartbeat_watchdog_stalled'
              : 'flutter_heartbeat_watchdog_unattributed',
      severity: !historical && current
          ? DiagnosticSeverity.warning
          : DiagnosticSeverity.info,
      title: t.diagnosticUiCheck,
      detail: historical || !current
          ? t.diagnosticUiHeartbeatWatchdogHistory(
              watchdog?.stallCount ?? 0,
              watchdog?.lastStallAgeMs ?? 0,
              historical,
            )
          : t.diagnosticUiHeartbeatWatchdogStalled(
              watchdog?.stallCount ?? 0,
              watchdog?.lastStallAgeMs ?? 0,
              watchdog?.lastStallTunnelState?.wireName ?? '',
            ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }
  final frames = ui?.currentFrames;
  if ((frames?.frozenFrameCount ?? 0) > 0 ||
      (frames?.maxTotalMs ?? 0) >= diagnosticFlutterFrozenFrameThresholdMs) {
    findings.add(DiagnosticFinding(
      key: currentSessionAttributed
          ? 'flutter_ui_long_frames'
          : 'flutter_ui_long_frames_retained',
      severity: currentSessionAttributed
          ? DiagnosticSeverity.warning
          : DiagnosticSeverity.info,
      title: t.diagnosticUiCheck,
      detail: currentSessionAttributed
          ? t.diagnosticUiFrameJank(
              frames?.slowFrameCount ?? 0,
              frames?.frozenFrameCount ?? 0,
              frames?.maxTotalMs ?? 0,
            )
          : t.diagnosticUiRetainedFrameJank(
              frames?.slowFrameCount ?? 0,
              frames?.frozenFrameCount ?? 0,
              frames?.maxTotalMs ?? 0,
            ),
      action: t.diagnosticExportAction,
      intent: DiagnosticIntent.exportLog,
    ));
  }
}

String _statusLabelKey(TunnelLifecycleStateView state) => switch (state) {
      TunnelLifecycleStateView.awaitingAuthorization => 'waiting_permission',
      TunnelLifecycleStateView.failed => 'error',
      _ => state.wireName,
    };

AndroidApplicationExitInfoView? mostRelevantAndroidProcessExit(
  List<AndroidApplicationExitInfoView> exits,
) {
  for (final exit in exits) {
    if (processExitLooksRelevant(
      reason: exit.reason,
      description: exit.description,
    )) {
      return exit;
    }
  }
  return null;
}

DiagnosticSeverity androidProcessExitSeverity({
  required String reason,
  required String description,
}) {
  if (processExitLooksLikeFailure(reason)) {
    return DiagnosticSeverity.error;
  }
  if (processExitLooksLikeVendorStop(
    reason: reason,
    description: description,
  )) {
    return DiagnosticSeverity.info;
  }
  return DiagnosticSeverity.warning;
}

int latestRuntimeDataAtSeconds(RuntimeConfigView config) {
  var latest = 0;
  for (final observation in config.observations) {
    if (observation.lastEventAt > latest) {
      latest = observation.lastEventAt;
    }
  }
  for (final sample in config.metricSamples) {
    if (sample.recordedAt > latest) {
      latest = sample.recordedAt;
    }
  }
  return latest;
}
