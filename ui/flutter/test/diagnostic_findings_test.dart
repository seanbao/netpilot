import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_findings.dart';

void main() {
  const strings = AppStrings(AppLanguage.zh);

  test('keeps a delivered host-runtime request in the starting state', () {
    const status = TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: TunnelLifecycleStateView.starting,
        session: TunnelSessionIdentityView.absent(),
        artifactApply: TunnelArtifactApplyView.notRequired(),
      ),
      runtime: TunnelRuntimeView(
        transition: TunnelTransitionView(
          phase: TunnelTransitionPhaseView.requestingHostRuntime,
        ),
        hostRuntimeActive: false,
      ),
    );

    expect(diagnosticState(status, null), 'starting');
  });

  test('reports the dynamic-rule and automatic-learning switches separately',
      () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(
        policyEnabled: false,
        policyCandidatePaths: const [],
      ),
      smartRouting: false,
      compileWarningCount: 0,
      tunnelStatus: stoppedStatus(),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
    );

    final dynamicRules = finding(findings, 'dynamic_rules_disabled');
    final learning = finding(findings, 'automatic_learning_disabled');
    expect(dynamicRules.title, '应用 NetPilot 动态规则');
    expect(dynamicRules.detail, contains('NetPilot 规则总开关已关闭'));
    expect(learning.title, '自动学习与动态选路');
    expect(learning.detail, contains('新样本不会用于重新排序'));
    expect(
      findings.where((item) => item.key == 'candidate_paths_missing'),
      isEmpty,
    );
  });

  test('does not require global candidates while learning is disabled', () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(
        policyEnabled: false,
        policyCandidatePaths: const [],
      ),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: stoppedStatus(),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
    );

    expect(
      findings.where((item) => item.key == 'dynamic_rules_disabled'),
      isEmpty,
    );
    expect(
      finding(findings, 'automatic_learning_disabled').severity,
      DiagnosticSeverity.info,
    );
    expect(
      findings.where((item) => item.key == 'candidate_paths_missing'),
      isEmpty,
    );
  });

  test('reports pending and failed runtime apply outcomes', () {
    final pending = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(
        artifactApply: TunnelArtifactApplyView.checked(
          state: TunnelArtifactApplyStateView.pending,
          targetCoreStateVersion: _version(12),
          appliedCoreStateVersion: _version(11),
          failure: const TunnelFailureView.remote(
            code: 1,
            origin: 1,
            message: 'retrying compile',
            retryable: true,
          ),
        ),
      ),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
    );
    final failed = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(
        artifactApply: TunnelArtifactApplyView.checked(
          state: TunnelArtifactApplyStateView.failed,
          targetCoreStateVersion: _version(12),
          appliedCoreStateVersion: _version(11),
          failure: const TunnelFailureView.remote(
            code: 1,
            origin: 1,
            message: 'compile rejected',
            retryable: false,
          ),
        ),
      ),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
    );

    expect(
      finding(pending, 'runtime_apply_pending').severity,
      DiagnosticSeverity.warning,
    );
    expect(
      finding(pending, 'runtime_apply_pending').detail,
      contains('retrying compile'),
    );
    expect(
      finding(failed, 'runtime_apply_failed').severity,
      DiagnosticSeverity.error,
    );
  });

  test('classifies manual vendor stop plus unclean session as informational',
      () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: hostDiagnostics(
        applicationExits: const [
          AndroidApplicationExitInfoView(
            reason: 'other',
            reasonCode: 13,
            timestamp: 3000,
            importance: 100,
            status: 0,
            pssKb: 0,
            rssKb: 0,
            description: '[UNKNOWN] o-kill(40)',
          ),
        ],
        heartbeatCount: 2,
        previousSessionId: 'previous',
        previousTunnelState: TunnelLifecycleStateView.running,
        previousCleanShutdown: false,
      ),
      notificationPermission: null,
      pathProbeResult: null,
    );

    expect(finding(findings, 'android_process_exit_other').severity,
        DiagnosticSeverity.info);
    expect(finding(findings, 'flutter_previous_session_interrupted').severity,
        DiagnosticSeverity.info);
  });

  test('keeps interrupted previous UI session as warning with stall signals',
      () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: hostDiagnostics(
        applicationExits: const [
          AndroidApplicationExitInfoView(
            reason: 'other',
            reasonCode: 13,
            timestamp: 3000,
            importance: 100,
            status: 0,
            pssKb: 0,
            rssKb: 0,
            description: '[UNKNOWN] o-kill(40)',
          ),
        ],
        heartbeatCount: 2,
        previousSessionId: 'previous',
        previousTunnelState: TunnelLifecycleStateView.running,
        previousCleanShutdown: false,
        previousFrameFrozenCount: 1,
        previousFrameMaxTotalMs: 900,
      ),
      notificationPermission: null,
      pathProbeResult: null,
    );

    expect(finding(findings, 'flutter_previous_session_interrupted').severity,
        DiagnosticSeverity.warning);
    expect(finding(findings, 'flutter_previous_session_long_frames').severity,
        DiagnosticSeverity.warning);
  });

  test('keeps manual vendor stop as warning after silent foreground heartbeat',
      () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: hostDiagnostics(
        applicationExits: const [
          AndroidApplicationExitInfoView(
            reason: 'other',
            reasonCode: 13,
            timestamp: 3000,
            importance: 100,
            status: 0,
            pssKb: 0,
            rssKb: 0,
            description: '[UNKNOWN] o-kill(40)',
          ),
        ],
        heartbeatCount: 2,
        previousSessionId: 'previous',
        previousTunnelState: TunnelLifecycleStateView.running,
        previousCleanShutdown: false,
        previousSinceLastForegroundMs: 26000,
      ),
      notificationPermission: null,
      pathProbeResult: null,
    );

    expect(finding(findings, 'android_process_exit_other').severity,
        DiagnosticSeverity.info);
    expect(finding(findings, 'flutter_previous_session_interrupted').severity,
        DiagnosticSeverity.warning);
  });

  test('ordinary delayed reopen does not become a UI warning', () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: stoppedStatus(),
      hostDiagnostics: hostDiagnostics(
        heartbeatCount: 2,
        previousSessionId: 'previous',
        previousTunnelState: TunnelLifecycleStateView.stopped,
        previousCleanShutdown: true,
        previousRestartGapMs: 1660500,
        previousMaxForegroundGapMs: 2200,
        previousMaxEventLoopLagMs: 211,
      ),
      notificationPermission: null,
      pathProbeResult: null,
    );

    expect(
      findings.map((item) => item.key),
      isNot(contains('flutter_previous_session_stalled')),
    );
    expect(finding(findings, 'flutter_ui_heartbeat_ok').title, '页面响应');
  });

  test('real previous-session stall stays distinct from current UI health', () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: stoppedStatus(),
      hostDiagnostics: hostDiagnostics(
        heartbeatCount: 2,
        previousSessionId: 'previous',
        previousTunnelState: TunnelLifecycleStateView.stopped,
        previousCleanShutdown: true,
        previousRestartGapMs: 1660500,
        previousMaxForegroundGapMs: 10000,
        previousMaxEventLoopLagMs: 211,
      ),
      notificationPermission: null,
      pathProbeResult: null,
    );

    expect(
      finding(findings, 'flutter_previous_session_stalled').title,
      '上次页面会话',
    );
    expect(finding(findings, 'flutter_ui_heartbeat_ok').title, '页面响应');
  });

  test('reports native Android input for interrupted previous sessions', () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: hostDiagnostics(
        heartbeatCount: 2,
        previousSessionId: 'previous',
        previousTunnelState: TunnelLifecycleStateView.running,
        previousCleanShutdown: false,
        previousNativeInput: const PointerInputDiagnosticsView(
          pointerDownCount: 3,
          pointerUpCount: 2,
          lastPointerAgeMs: 8000,
          lastPointerKind: UiPointerEventKindView.up,
        ),
      ),
      notificationPermission: null,
      pathProbeResult: null,
    );

    final nativeInput =
        finding(findings, 'android_previous_session_input_events');
    expect(nativeInput.severity, DiagnosticSeverity.info);
    expect(nativeInput.detail, contains('Android 原生窗口记录到触摸输入'));
  });

  test('reports partial Android runtime diagnostics collection', () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: hostDiagnostics(
        collectionIssues: const [
          HostDiagnosticCollectionIssueView(
            section: HostDiagnosticSectionView.platform,
            code: 1,
            message: 'process_exits:exit query failed',
            retryable: true,
          ),
          HostDiagnosticCollectionIssueView(
            section: HostDiagnosticSectionView.platform,
            code: 2,
            message: 'main_looper:watchdog unavailable',
            retryable: true,
          ),
        ],
      ),
      notificationPermission: null,
      pathProbeResult: null,
    );

    final partial = finding(findings, 'android_runtime_diagnostics_partial');
    expect(partial.severity, DiagnosticSeverity.warning);
    expect(partial.detail, contains('Android 运行诊断采集有 2 个模块失败'));
    expect(partial.detail, contains('process_exits:exit query failed'));
  });

  test('classifies all failed path probes as an error finding', () {
    final probe = PathProbeResultView(
      url: 'https://www.google.com',
      expected: '200-599',
      pathSource: 'available_paths',
      recordSamples: true,
      samplesRecorded: true,
      sampleCount: 2,
      sampleError: '',
      cacheUpdated: false,
      reloadRequested: false,
      pathCountTotal: 2,
      maxPaths: 0,
      pathsTruncated: false,
      results: [
        PathProbeItemView(
          path: path(type: 'direct', name: ''),
          tag: 'direct',
          ok: false,
          delayMs: -1,
          statusCode: 0,
          expected: '200-599',
          error: 'timeout',
        ),
        PathProbeItemView(
          path: path(type: 'selector', name: 'Proxy'),
          tag: 'Proxy',
          ok: false,
          delayMs: -1,
          statusCode: 503,
          expected: '200-599',
          error: 'An error occurred in the delay test',
        ),
      ],
    );

    expect(diagnosticState(runningStatus(), probe), 'path_probe_all_failed');
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: probe,
    );

    expect(finding(findings, 'path_probe_all_failed').severity,
        DiagnosticSeverity.error);
  });

  test('passing controller probe never claims Android data plane is ready', () {
    final probe = passingProbe();

    expect(
      diagnosticState(runningStatus(), probe),
      'running_data_plane_unverified',
    );
    expect(
      diagnosticState(
        runningStatus(hostRuntimeActive: null),
        probe,
      ),
      'running_data_plane_unverified',
    );
    expect(
      diagnosticState(
        runningStatus(monitor: null),
        probe,
      ),
      'running_data_plane_unverified',
    );
  });

  test('reports truncated passing probes as incomplete instead of ok', () {
    final probe = passingProbe(
      pathCountTotal: 2,
      maxPaths: 1,
      pathsTruncated: true,
    );

    expect(
      diagnosticState(runningStatus(), probe),
      'path_probe_partial_failure',
    );
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: probe,
    );

    final truncated = finding(findings, 'path_probe_truncated');
    expect(truncated.severity, DiagnosticSeverity.warning);
    expect(truncated.detail, contains('已探测 1/2'));
    expect(truncated.detail, contains('其中 1 条通过'));
    expect(findings.map((item) => item.key), isNot(contains('path_probe_ok')));
  });

  test('reports both returned failures and truncated coverage', () {
    final probe = passingProbe(
      okCount: 1,
      failedCount: 1,
      pathCountTotal: 3,
      maxPaths: 2,
      pathsTruncated: true,
    );

    expect(
      diagnosticState(runningStatus(), probe),
      'path_probe_partial_failure',
    );
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: probe,
    );

    expect(finding(findings, 'path_probe_partial_failure').severity,
        DiagnosticSeverity.warning);
    expect(finding(findings, 'path_probe_truncated').severity,
        DiagnosticSeverity.warning);
    expect(findings.map((item) => item.key), isNot(contains('path_probe_ok')));
  });

  test('keeps truncated all-failed probes as errors with coverage warning', () {
    final probe = passingProbe(
      okCount: 0,
      failedCount: 1,
      pathCountTotal: 2,
      maxPaths: 1,
      pathsTruncated: true,
    );

    expect(diagnosticState(runningStatus(), probe), 'path_probe_all_failed');
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: probe,
    );

    expect(finding(findings, 'path_probe_all_failed').severity,
        DiagnosticSeverity.error);
    expect(finding(findings, 'path_probe_truncated').severity,
        DiagnosticSeverity.warning);
    expect(findings.map((item) => item.key), isNot(contains('path_probe_ok')));
  });

  test('infers truncated coverage from returned paths below total', () {
    final probe = passingProbe(
      pathCountTotal: 2,
      maxPaths: 2,
      pathsTruncated: false,
    );

    expect(
      diagnosticState(runningStatus(), probe),
      'path_probe_partial_failure',
    );
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: probe,
    );

    expect(finding(findings, 'path_probe_truncated').severity,
        DiagnosticSeverity.warning);
    expect(findings.map((item) => item.key), isNot(contains('path_probe_ok')));
  });

  test('detects stale runtime data using an explicit clock', () {
    final session = _session();
    final artifact = _artifact();
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(
        metricSamples: [
          MetricSampleView(
            matchKind: 'DOMAIN-SUFFIX',
            matchValue: 'example.com',
            path: path(type: 'selector', name: 'Proxy'),
            success: true,
            latencyMs: 120,
            throughputBps: 4096,
            transferBytes: 1024,
            failureReason: '',
            recordedAt: 100,
            provenance: _runtimeProvenance(
              session: session,
              artifact: artifact,
            ),
          ),
        ],
      ),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(
        tunnelSession: session,
        artifactApply: _appliedArtifact(artifact),
      ),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
      nowSeconds: 4001,
    );

    expect(finding(findings, 'runtime_data_stale').severity,
        DiagnosticSeverity.warning);
  });

  test('does not use a start-time fallback for records without exact refs', () {
    final session = _session();
    final artifact = _artifact();
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(
        observations: [
          observation(
            host: 'previous-session.example',
            suspect: true,
            observedAt: 1784260000,
          ),
          observation(
            host: 'current-session.example',
            observedAt: 1784265420,
          ),
        ],
      ),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(
        tunnelSession: session,
        artifactApply: _appliedArtifact(artifact),
      ),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
      nowSeconds: 1784265430,
    );

    expect(
      findings.where((finding) => finding.key == 'runtime_suspect'),
      isEmpty,
    );
    expect(
      findings.where((finding) => finding.key == 'runtime_ok'),
      isEmpty,
    );
    expect(
      finding(findings, 'runtime_evidence_incomplete').severity,
      DiagnosticSeverity.warning,
    );
    expect(
      finding(findings, 'runtime_evidence_incomplete').detail,
      contains('精确 owner 快照分页'),
    );
  });

  test('runtime findings use only the exact current owner predicate', () {
    final session = _session();
    final artifact = _artifact();
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(
        observations: [
          observation(
            host: 'wrong-owner.example',
            suspect: true,
            observedAt: 200,
            provenance: _runtimeProvenance(
              session: TunnelSessionCursorView(
                opaqueId: session.opaqueId,
                generation: session.generation,
                revision: session.revision + 1,
                updatedAt: session.updatedAt,
              ),
              artifact: artifact,
            ),
          ),
          observation(
            host: 'exact-owner.example',
            observedAt: 100,
            provenance: _runtimeProvenance(
              session: session,
              artifact: artifact,
            ),
          ),
        ],
      ),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: runningStatus(
        tunnelSession: session,
        artifactApply: _appliedArtifact(artifact),
      ),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
      nowSeconds: 201,
    );

    expect(
      findings.where((item) => item.key == 'runtime_suspect'),
      isEmpty,
    );
    expect(
      findings.where((item) => item.key == 'runtime_ok'),
      isEmpty,
    );
    expect(
      finding(findings, 'runtime_evidence_incomplete').severity,
      DiagnosticSeverity.warning,
    );
  });

  test('never reports runtime healthy when a stopped export has no records',
      () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: stoppedStatus(
        tunnelSession: TunnelSessionCursorView(
          opaqueId:
              'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
          generation: 2,
          revision: 1,
          updatedAt: 1784273501824,
        ),
      ),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
      nowSeconds: 1784273536,
    );

    expect(
      findings.where((finding) => finding.key == 'runtime_ok'),
      isEmpty,
    );
    expect(
      finding(findings, 'runtime_evidence_incomplete').severity,
      DiagnosticSeverity.warning,
    );
    expect(
      finding(findings, 'runtime_evidence_incomplete').detail,
      contains('不能据此判定本次 VPN 数据面正常'),
    );
  });
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

DiagnosticFinding finding(List<DiagnosticFinding> findings, String key) {
  return findings.firstWhere((finding) => finding.key == key);
}

ProfileView profile() {
  return ProfileView(
    id: 'profile',
    sourceName: 'profile.yaml',
    configHash: 'hash',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
  );
}

RuntimeConfigView runtimeConfig({
  bool policyEnabled = true,
  List<PathRefView>? policyCandidatePaths,
  List<RuntimeObservationView> observations = const [],
  List<MetricSampleView> metricSamples = const [],
}) {
  final paths = [
    path(type: 'direct', name: ''),
    path(type: 'selector', name: 'Proxy')
  ];
  return RuntimeConfigView(
    profileId: 'profile',
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: policyEnabled,
      candidatePaths: policyCandidatePaths ?? paths,
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: paths,
    ruleOverlays: const [],
    decisionCache: const [],
    observations: observations,
    observationTotal: observations.length,
    metricSamples: metricSamples,
    metricSampleTotal: metricSamples.length,
  );
}

RuntimeObservationView observation({
  required String host,
  bool suspect = false,
  required int observedAt,
  RuntimeEvidenceProvenanceView? provenance,
}) {
  return RuntimeObservationView(
    state: 'closed',
    host: host,
    destination: '$host:443',
    rule: '',
    outbound: 'DIRECT',
    outboundType: 'direct',
    chain: const ['DIRECT'],
    uploadBytes: suspect ? 90 : 1024,
    downloadBytes: suspect ? 0 : 2048,
    createdAt: observedAt - 1,
    observedAt: observedAt,
    closedAt: observedAt,
    suspect: suspect,
    reason: suspect ? 'closed without downstream traffic' : '',
    provenance: provenance,
  );
}

PathRefView path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}

TunnelStatusView runningStatus({
  TunnelArtifactApplyView artifactApply =
      const TunnelArtifactApplyView.notRequired(),
  bool? hostRuntimeActive = true,
  bool? ingressActive = true,
  bool? controlEndpointActive = true,
  RuntimeMonitorStatusView? monitor = const RuntimeMonitorStatusView(
    connectionState: RuntimeMonitorConnectionStateView.connected,
  ),
  TunnelSessionCursorView? tunnelSession,
}) {
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: TunnelLifecycleStateView.running,
      session: tunnelSession == null
          ? const TunnelSessionIdentityView.absent()
          : TunnelSessionIdentityView.session(tunnelSession),
      artifactApply: artifactApply,
      profileId: 'profile',
    ),
    runtime: TunnelRuntimeView(
      transition: const TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
      hostRuntimeActive: hostRuntimeActive,
      ingressActive: ingressActive,
      controlEndpointActive: controlEndpointActive,
      monitor: monitor,
    ),
  );
}

TunnelSessionCursorView _session() => TunnelSessionCursorView(
      opaqueId:
          'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      generation: 2,
      revision: 3,
      updatedAt: 1784265419000,
    );

TunnelArtifactIdentityView _artifact() => TunnelArtifactIdentityView(
      configSha256:
          'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
      sourceStateVersion: _version(12),
      smartRouting: true,
    );

TunnelArtifactApplyView _appliedArtifact(
  TunnelArtifactIdentityView artifact,
) =>
    TunnelArtifactApplyView.checked(
      state: TunnelArtifactApplyStateView.applied,
      targetCoreStateVersion: artifact.sourceStateVersion,
      appliedCoreStateVersion: artifact.sourceStateVersion,
      desiredArtifact: artifact,
      appliedArtifact: artifact,
    );

RuntimeEvidenceProvenanceView _runtimeProvenance({
  required TunnelSessionCursorView session,
  required TunnelArtifactIdentityView artifact,
}) =>
    RuntimeEvidenceProvenanceView(
      profileId: 'profile',
      tunnelSession: session,
      tunnelArtifact: artifact,
      producerOpaqueId: 'rm1:11111111111111111111111111111111',
      producerGeneration: 1,
      producerKind: 'connection_monitor',
    );

TunnelStatusView stoppedStatus({
  TunnelSessionCursorView? tunnelSession,
}) {
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: TunnelLifecycleStateView.stopped,
      session: tunnelSession == null
          ? const TunnelSessionIdentityView.absent()
          : TunnelSessionIdentityView.session(tunnelSession),
      artifactApply: const TunnelArtifactApplyView.notRequired(),
    ),
    runtime: const TunnelRuntimeView(
      transition: TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
      hostRuntimeActive: false,
      ingressActive: false,
      controlEndpointActive: false,
    ),
  );
}

PathProbeResultView passingProbe({
  int okCount = 1,
  int failedCount = 0,
  int pathCountTotal = 1,
  int maxPaths = 1,
  bool pathsTruncated = false,
}) {
  final resultCount = okCount + failedCount;
  return PathProbeResultView(
    url: 'https://www.google.com',
    expected: '200-599',
    pathSource: 'available_paths',
    recordSamples: true,
    samplesRecorded: true,
    sampleCount: resultCount,
    sampleError: '',
    cacheUpdated: false,
    reloadRequested: false,
    pathCountTotal: pathCountTotal,
    maxPaths: maxPaths,
    pathsTruncated: pathsTruncated,
    results: [
      for (var index = 0; index < okCount; index++)
        PathProbeItemView(
          path: path(type: 'selector', name: 'Proxy-$index'),
          tag: 'Proxy-$index',
          ok: true,
          delayMs: 12,
          statusCode: 204,
          expected: '200-599',
          error: '',
        ),
      for (var index = 0; index < failedCount; index++)
        PathProbeItemView(
          path: path(type: 'selector', name: 'Failed-$index'),
          tag: 'Failed-$index',
          ok: false,
          delayMs: -1,
          statusCode: 0,
          expected: '200-599',
          error: 'timeout',
        ),
    ],
  );
}

HostDiagnosticsView hostDiagnostics({
  int heartbeatCount = 0,
  String? previousSessionId,
  TunnelLifecycleStateView? previousTunnelState,
  bool? previousCleanShutdown,
  int? previousRestartGapMs,
  int? previousMaxForegroundGapMs,
  int? previousMaxEventLoopLagMs,
  int? previousSinceLastForegroundMs,
  int? previousFrameFrozenCount,
  int? previousFrameMaxTotalMs,
  PointerInputDiagnosticsView? previousNativeInput,
  List<AndroidApplicationExitInfoView> applicationExits = const [],
  List<HostDiagnosticCollectionIssueView> collectionIssues = const [],
}) {
  return HostDiagnosticsView(
    ui: UiHostDiagnosticsView(
      currentSession: UiSessionDiagnosticsView(
        heartbeatCount: heartbeatCount,
      ),
      previousSession: previousSessionId == null
          ? null
          : UiSessionDiagnosticsView(
              sessionId: previousSessionId,
              tunnelState: previousTunnelState,
              cleanShutdown: previousCleanShutdown,
              restartGapMs: previousRestartGapMs,
              maxForegroundGapMs: previousMaxForegroundGapMs,
              maxEventLoopLagMs: previousMaxEventLoopLagMs,
              sinceLastForegroundMs: previousSinceLastForegroundMs,
            ),
      previousFrames:
          previousFrameFrozenCount == null && previousFrameMaxTotalMs == null
              ? null
              : UiFrameDiagnosticsView(
                  frozenFrameCount: previousFrameFrozenCount,
                  maxTotalMs: previousFrameMaxTotalMs,
                ),
    ),
    platform: AndroidHostDiagnosticsView(
      previousNativeInput: previousNativeInput,
      recentApplicationExits: applicationExits,
    ),
    collectionIssues: collectionIssues,
  );
}
