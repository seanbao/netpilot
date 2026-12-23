import 'package:flutter/foundation.dart' show TargetPlatform;
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_findings.dart';

import 'support/tunnel_status_fixtures.dart' show networkStartFailureFixture;

void main() {
  const strings = AppStrings(AppLanguage.zh);

  test('complete independent streams explain unknown instead of missing pages',
      () {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile',
      session: session,
      artifact: artifact,
    );
    final config = runtimeConfig(
      observations: [
        observation(
          host: 'visible.example',
          observedAt: 100,
          provenance: _runtimeProvenance(session: session, artifact: artifact),
        ),
      ],
    ).copyWith(
      stateVersion: _version(100),
      observationCoverage: RuntimeObservationCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 1,
        sourceTotal: 1,
        matchedRetainedTotal: 1,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: _version(101),
        snapshotId: 'ros1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1000,
        pageCount: 1,
      ),
      metricSampleCoverage: RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 0,
        sourceTotal: 0,
        matchedRetainedTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: _version(102),
        snapshotId: 'rms1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1001,
        pageCount: 1,
      ),
    );
    for (final language in AppLanguage.values) {
      final findings = diagnosticFindings(
        t: AppStrings(language),
        profile: profile(),
        runtimeConfig: config,
        smartRouting: true,
        compileWarningCount: 0,
        tunnelStatus: runningStatus(
          tunnelSession: session,
          artifactApply: _appliedArtifact(artifact),
        ),
        hostDiagnostics: null,
        notificationPermission: null,
        pathProbeResult: null,
        nowSeconds: 101,
      );
      expect(findings.where((v) => v.key == 'runtime_ok'), isEmpty);
      final detail = finding(findings, 'runtime_evidence_incomplete').detail;
      expect(
        detail,
        language == AppLanguage.zh
            ? '连接记录和测试样本已分别读取，但与配置不是同一快照；综合网络状态暂时未知。'
            : 'Connections and test samples were read independently from the configuration. Combined network health is currently unknown.',
      );
      expect(detail, isNot(contains('尚未全部读取')));
      expect(detail, isNot(contains('have not been fully loaded')));
    }
  });

  List<DiagnosticFinding> inspectDiagnostics(HostDiagnosticsView value,
          {AppLanguage language = AppLanguage.zh}) =>
      diagnosticFindings(
        t: AppStrings(language),
        profile: profile(),
        runtimeConfig: runtimeConfig(),
        smartRouting: true,
        compileWarningCount: 0,
        tunnelStatus: stoppedStatus(),
        hostDiagnostics: value,
        notificationPermission: null,
        pathProbeResult: null,
      );

  test(
      'historical Android stalls remain visible without claiming current stall',
      () {
    const looper = AndroidMainLooperDiagnosticsView(
      sessionStartedAt: 20000,
      lastAckAt: 24001,
      lastLagMs: 1,
      stallCount: 26,
      lastStallAt: 10000,
      lastStallLagMs: 5036,
    );
    final value = HostDiagnosticsView(
      platform: AndroidHostDiagnosticsView(mainLooper: looper),
    );
    for (final language in AppLanguage.values) {
      final results = inspectDiagnostics(value, language: language);
      final retained = finding(results, 'android_main_thread_stall_history');
      expect(retained.severity, DiagnosticSeverity.info);
      expect(retained.detail, contains('26'));
      expect(retained.detail,
          contains(language == AppLanguage.zh ? '早于本次' : 'predates'));
      expect(results.map((item) => item.key),
          isNot(contains('android_main_thread_stalled')));
      expect(results.map((item) => item.key),
          isNot(contains('flutter_ui_heartbeat_ok')));
    }
    expect(value.android?.mainLooper?.stallCount, 26);
    expect(value.android?.mainLooper?.lastStallAt, 10000);
    expect(value.android?.mainLooper?.lastLagMs, 1);
  });

  test('current pending ping is independent of retained Android history', () {
    final results = inspectDiagnostics(HostDiagnosticsView(
      platform: AndroidHostDiagnosticsView(
        mainLooper: const AndroidMainLooperDiagnosticsView(
          sessionStartedAt: 20000,
          stallCount: 26,
          lastStallAt: 10000,
          lastStallLagMs: 5036,
          pending: true,
          pendingLagMs: 6000,
        ),
      ),
    ));
    expect(finding(results, 'android_main_thread_stall_history').severity,
        DiagnosticSeverity.info);
    expect(finding(results, 'android_main_thread_pending').severity,
        DiagnosticSeverity.warning);
  });

  test(
      'current Android stall stays warning and missing attribution stays unknown',
      () {
    for (final attributed in [true, false]) {
      final results = inspectDiagnostics(HostDiagnosticsView(
        platform: AndroidHostDiagnosticsView(
          mainLooper: AndroidMainLooperDiagnosticsView(
            sessionStartedAt: 20000,
            stallCount: 2,
            lastStallAt: attributed ? 21000 : null,
            lastStallLagMs: 6000,
          ),
        ),
      ));
      expect(
          finding(
                  results,
                  attributed
                      ? 'android_main_thread_stalled'
                      : 'android_main_thread_stall_unattributed')
              .severity,
          attributed ? DiagnosticSeverity.warning : DiagnosticSeverity.info);
    }
  });

  test('retained UI samples and watchdog cannot become current health or stall',
      () {
    final value = HostDiagnosticsView(
      platform: AndroidHostDiagnosticsView(
        mainLooper:
            const AndroidMainLooperDiagnosticsView(sessionStartedAt: 20000),
      ),
      ui: const UiHostDiagnosticsView(
        currentSession: UiSessionDiagnosticsView(
          sessionId: 'retained-session',
          startedAt: 1000,
          lastHeartbeatAt: 10000,
          heartbeatCount: 2,
          maxForegroundGapMs: 357488,
          maxEventLoopLagMs: 403223,
        ),
        watchdog: UiWatchdogDiagnosticsView(
          stallCount: 44,
          lastStallAt: 9000,
          lastStallAgeMs: 354212,
          lastStallSessionId: 'retained-session',
        ),
        currentFrames:
            UiFrameDiagnosticsView(frozenFrameCount: 1, maxTotalMs: 900),
      ),
    );
    final results = inspectDiagnostics(value);
    expect(finding(results, 'flutter_ui_heartbeat_history').severity,
        DiagnosticSeverity.info);
    expect(finding(results, 'flutter_heartbeat_watchdog_history').severity,
        DiagnosticSeverity.info);
    expect(finding(results, 'flutter_ui_long_frames_retained').severity,
        DiagnosticSeverity.info);
    expect(results.map((item) => item.key),
        isNot(contains('flutter_ui_heartbeat_ok')));
    expect(results.map((item) => item.key),
        isNot(contains('flutter_ui_heartbeat_stalled')));
    expect(value.ui?.watchdog?.stallCount, 44);
    expect(value.ui?.currentSession?.maxEventLoopLagMs, 403223);
  });

  test(
      'watchdog session and time fences distinguish current history and unknown',
      () {
    for (final language in AppLanguage.values) {
      for (final kind in [
        'current',
        'different',
        'unknown',
        'old-time',
        'different-old'
      ]) {
        final results = inspectDiagnostics(
            HostDiagnosticsView(
              platform: AndroidHostDiagnosticsView(
                mainLooper: const AndroidMainLooperDiagnosticsView(
                    sessionStartedAt: 1000),
              ),
              ui: UiHostDiagnosticsView(
                currentSession: const UiSessionDiagnosticsView(
                  sessionId: 'current',
                  startedAt: 2000,
                  lastHeartbeatAt: 3000,
                  heartbeatCount: 3,
                  maxForegroundGapMs: 2000,
                  maxEventLoopLagMs: 0,
                ),
                watchdog: UiWatchdogDiagnosticsView(
                  stallCount: 2,
                  lastStallAt: kind == 'old-time'
                      ? 500
                      : kind == 'different-old'
                          ? 1500
                          : 2500,
                  lastStallAgeMs: 12000,
                  lastStallSessionId: kind == 'unknown'
                      ? null
                      : (kind == 'different' || kind == 'different-old')
                          ? 'earlier'
                          : 'current',
                ),
              ),
            ),
            language: language);
        final key = kind == 'current'
            ? 'flutter_heartbeat_watchdog_stalled'
            : (kind == 'unknown' || kind == 'different')
                ? 'flutter_heartbeat_watchdog_unattributed'
                : 'flutter_heartbeat_watchdog_history';
        final record = finding(results, key);
        expect(
            record.severity,
            kind == 'current'
                ? DiagnosticSeverity.warning
                : DiagnosticSeverity.info);
        expect(record.detail,
            contains(language == AppLanguage.zh ? '不能' : 'does not prove'));
        expect(record.detail, isNot(contains('这更像')));
        expect(record.detail, isNot(contains('This points to')));
      }
    }
  });

  test('attributed current foreground lag and frozen frames remain warnings',
      () {
    final results = inspectDiagnostics(HostDiagnosticsView(
      platform: AndroidHostDiagnosticsView(
        mainLooper:
            const AndroidMainLooperDiagnosticsView(sessionStartedAt: 1000),
      ),
      ui: const UiHostDiagnosticsView(
        currentSession: UiSessionDiagnosticsView(
            sessionId: 'current',
            startedAt: 2000,
            lastHeartbeatAt: 12000,
            heartbeatCount: 2,
            maxForegroundGapMs: 10000,
            maxEventLoopLagMs: 6000),
        currentFrames:
            UiFrameDiagnosticsView(frozenFrameCount: 1, maxTotalMs: 900),
      ),
    ));
    expect(finding(results, 'flutter_ui_heartbeat_stalled').severity,
        DiagnosticSeverity.warning);
    expect(finding(results, 'flutter_ui_long_frames').severity,
        DiagnosticSeverity.warning);
    expect(results.map((item) => item.key),
        isNot(contains('flutter_ui_heartbeat_ok')));
    expect(results.map((item) => item.key),
        isNot(contains('flutter_ui_heartbeat_unavailable')));
  });

  test('missing UI heartbeat and missing ownership cannot imply healthy UI',
      () {
    for (final session in [
      null,
      const UiSessionDiagnosticsView(heartbeatCount: 2)
    ]) {
      final results = inspectDiagnostics(HostDiagnosticsView(
          ui: UiHostDiagnosticsView(currentSession: session)));
      expect(finding(results, 'flutter_ui_heartbeat_unavailable').severity,
          DiagnosticSeverity.info);
      expect(results.map((item) => item.key),
          isNot(contains('flutter_ui_heartbeat_ok')));
    }
  });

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

  test('distinguishes a stale detached Stop owner from ordinary stopping', () {
    final findings = diagnosticFindings(
      t: strings,
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      smartRouting: true,
      compileWarningCount: 0,
      tunnelStatus: TunnelStatusView(
        lifecycle: TunnelLifecycleView(
          state: TunnelLifecycleStateView.stopping,
          session: TunnelSessionIdentityView.session(
            TunnelSessionCursorView(
              opaqueId:
                  'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
              generation: 21,
              revision: 1,
              updatedAt: 1000000,
            ),
          ),
          artifactApply: const TunnelArtifactApplyView.notRequired(),
        ),
        runtime: const TunnelRuntimeView(
          transition: TunnelTransitionView(
            phase: TunnelTransitionPhaseView.idle,
          ),
          hostRuntimeActive: false,
          ingressActive: false,
          controlEndpointActive: false,
          nativeOwnerConfirmed: false,
        ),
      ),
      hostDiagnostics: null,
      notificationPermission: null,
      pathProbeResult: null,
      nowSeconds: 1121,
    );

    final stale = finding(findings, 'runtime_stopping_owner_detached');
    expect(stale.severity, DiagnosticSeverity.error);
    expect(stale.detail, contains('没有系统 VPN 接口或本机代理内核'));
    expect(stale.detail, contains('2.0 分钟'));
    expect(
      findings.where((item) => item.key == 'runtime_stopping'),
      isEmpty,
    );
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
    expect(dynamicRules.title, '允许 NetPilot 参与选路');
    expect(dynamicRules.detail, contains('NetPilot 选路已关闭'));
    expect(learning.title, '根据网络质量自动排序');
    expect(learning.detail, contains('新样本不会改变顺序'));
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

  group('Android start network diagnostics', () {
    List<DiagnosticFinding> report(TunnelStatusView status,
            [AppStrings t = strings]) =>
        diagnosticFindings(
          t: t,
          profile: profile(),
          runtimeConfig: runtimeConfig(),
          smartRouting: true,
          compileWarningCount: 0,
          tunnelStatus: status,
          hostDiagnostics: null,
          notificationPermission: null,
          pathProbeResult: null,
        );

    test('gives one failure and no export or import detour', () {
      final rows = report(networkStartFailureFixture());
      final issue =
          rows.singleWhere((r) => r.severity == DiagnosticSeverity.error);
      expect(issue.key, 'runtime_start_network_timeout');
      expect(issue.title, '等待网络超时');
      expect(issue.detail, 'Android 当时未能确认网络可用。');
      expect(issue.action, contains('Wi-Fi'));
      expect(issue.intent, isNull);
      expect(rows.any((r) => r.key == 'runtime_apply_failed'), isFalse);
      expect(rows.any((r) => r.action.contains('导入配置')), isFalse);
      expect(
          rows.any((r) => r.detail.contains('private host detail')), isFalse);
      expect(diagnosticState(networkStartFailureFixture(), null), 'stopped');
    });

    test('uses the specific cause without sending users back here', () {
      final dns = finding(
          report(networkStartFailureFixture(reason: 'DNS_MISSING'),
              const AppStrings(AppLanguage.en)),
          'runtime_start_network_timeout');
      expect(dns.detail, contains('DNS'));
      expect(dns.action, contains('retry'));
      final unavailable = finding(
          report(networkStartFailureFixture(reason: 'CALLBACK_UNAVAILABLE')),
          'runtime_start_network_timeout');
      expect(unavailable.action, isNot(contains('查看系统诊断')));
      expect(unavailable.action, contains('重试'));
    });

    test('other failures and desktop keep the original diagnosis', () {
      for (final rows in [
        report(networkStartFailureFixture(mismatched: true)),
        report(networkStartFailureFixture(recovery: true)),
        report(networkStartFailureFixture(reason: 'ARBITRARY')),
        report(
            networkStartFailureFixture(),
            const AppStrings(AppLanguage.zh,
                desktopPlatform: TargetPlatform.windows)),
      ]) {
        expect(
            rows.any((r) => r.key == 'runtime_start_network_timeout'), isFalse);
        expect(finding(rows, 'runtime_apply_failed').intent,
            DiagnosticIntent.exportLog);
      }
    });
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
      contains('NetPilot 未将其视为成功'),
    );
    expect(
      finding(pending, 'runtime_apply_pending').detail,
      isNot(contains('retrying compile')),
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
    expect(nativeInput.detail, contains('Android 窗口记录到触摸输入'));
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
    expect(partial.detail, contains('Android 运行诊断有 2 项未采集完成'));
    expect(partial.detail, isNot(contains('process_exits:exit query failed')));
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

  test('exact current-session bidirectional traffic proves data-plane transfer',
      () {
    final session = _session();
    final artifact = _artifact();
    final status = runningStatus(
      tunnelSession: session,
      artifactApply: _appliedArtifact(artifact),
    );
    final exactConfig = runtimeConfig(
      observations: [
        observation(
          host: 'game.example',
          observedAt: 100,
          provenance: _runtimeProvenance(
            session: session,
            artifact: artifact,
          ),
        ),
      ],
    );

    expect(
      diagnosticState(status, null, runtimeConfig: exactConfig),
      'ready',
    );
    expect(
      diagnosticState(
        status,
        passingProbe(),
        runtimeConfig: exactConfig,
      ),
      'ready',
    );
  });

  test('traffic from another session cannot prove the current data plane', () {
    final session = _session();
    final artifact = _artifact();
    final status = runningStatus(
      tunnelSession: session,
      artifactApply: _appliedArtifact(artifact),
    );
    final otherSession = TunnelSessionCursorView(
      opaqueId:
          'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
      generation: session.generation,
      revision: session.revision,
      updatedAt: session.updatedAt,
    );

    expect(
      diagnosticState(
        status,
        null,
        runtimeConfig: runtimeConfig(
          observations: [
            observation(
              host: 'old.example',
              observedAt: 100,
              provenance: _runtimeProvenance(
                session: otherSession,
                artifact: artifact,
              ),
            ),
          ],
        ),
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

    final stale = finding(findings, 'runtime_data_stale');
    expect(stale.severity, DiagnosticSeverity.warning);
    expect(stale.action, strings.refreshRuntimeData);
    expect(stale.intent, DiagnosticIntent.refresh);
    expect(finding(findings, 'path_probe_not_run').intent,
        DiagnosticIntent.inspectProbe);
    expect(finding(findings, 'path_probe_not_run').severity,
        DiagnosticSeverity.info);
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
      contains('连接记录尚未全部读取'),
    );
  });

  for (final reason in ['closed without downstream traffic', 'timeout']) {
    test('runtime findings distinguish one-way traffic from errors ($reason)',
        () {
      final session = _session();
      final artifact = _artifact();
      final provenance = _runtimeProvenance(
        session: session,
        artifact: artifact,
      );
      final findings = diagnosticFindings(
        t: strings,
        profile: profile(),
        runtimeConfig: runtimeConfig(
          observations: [
            observation(
              host: 'same.example',
              suspect: true,
              reason: reason,
              observedAt: 101,
              provenance: provenance,
            ),
            observation(
              host: 'same.example',
              suspect: true,
              reason: reason,
              observedAt: 102,
              provenance: provenance,
            ),
            observation(
              host: 'other.example',
              suspect: true,
              reason: reason,
              observedAt: 103,
              provenance: provenance,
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
        nowSeconds: 104,
      );

      if (reason == 'timeout') {
        final suspect = finding(findings, 'runtime_suspect');
        expect(suspect.severity, DiagnosticSeverity.warning);
        expect(suspect.intent, DiagnosticIntent.reviewErrors);
        expect(suspect.detail, contains('2 个目标有 3 条连接报错'));
      } else {
        final uncertain = finding(findings, 'runtime_inconclusive');
        expect(uncertain.severity, DiagnosticSeverity.info);
        expect(uncertain.detail, contains('仅发送数据也可能是正常行为'));
        expect(findings.map((item) => item.key),
            isNot(contains('runtime_suspect')));
        expect(findings.map((item) => item.key), isNot(contains('runtime_ok')));
      }
    });
  }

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
      contains('不能据此判定网络正常'),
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
  String reason = 'closed without downstream traffic',
  required int observedAt,
  String network = 'tcp',
  RuntimeEvidenceProvenanceView? provenance,
}) {
  return RuntimeObservationView(
    state: 'closed',
    network: network,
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
    reason: suspect ? reason : '',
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
        sessionId: 'current',
        startedAt: 1000,
        lastHeartbeatAt: 2000,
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
      mainLooper:
          const AndroidMainLooperDiagnosticsView(sessionStartedAt: 1000),
      previousNativeInput: previousNativeInput,
      recentApplicationExits: applicationExits,
    ),
    collectionIssues: collectionIssues,
  );
}
