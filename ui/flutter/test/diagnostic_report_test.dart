import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_report.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';
import 'package:netpilot/diagnostics/diagnostic_report_parser.dart';
import 'package:netpilot/diagnostics/startup_self_test_state.dart';

import 'support/tunnel_status_fixtures.dart' show networkStartFailureFixture;

const _tunnelSessionOpaqueId =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _tunnelArtifactSha256 =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _hostStateLineage = 'h1:22222222222222222222222222222222';

void main() {
  const strings = AppStrings(AppLanguage.zh);

  test('both export levels withhold unrestricted source and probe values', () {
    const privateInputs = [
      'https://sub-user:private-pass@subscriptions.example/uuid?token=secret',
      'b7974d42-8024-46b7-b528-8d9edf681c7c',
      'proxies:\n  - password: private-yaml-password',
      'core_speed_prior:1122334455667788 private-cname.example 192.0.2.129',
      'ClientHello=160301001c ServerHello=160303002c sni=private-tls.example',
      'UDP private-association-sample 8a0b6c',
      'Authorization preview private candidate and bearer token',
    ];
    for (final level in DiagnosticExportEvidenceLevel.values) {
      for (final input in privateInputs) {
        final report = _privacyReport(level,
            profileSource: input,
            routeName: input,
            expected: input,
            probeUrl: 'vmess://aGVsbG9zZWNyZXQ');
        expect(report, isNot(contains(diagnosticValue(input))));
        expect(report, isNot(contains('aGVsbG9zZWNyZXQ')));
        final fields = _reportFields(report);
        expect(fields['runtime_probe_expected'], '<redacted-free-text>');
        if (level.includesConnectionEvidence) {
          expect(fields['profile_source_present'], 'true');
          expect(fields['path_probe_expected'], '<redacted-free-text>');
          expect(fields['path_probe_1_path'],
              fields['runtime_connection_1_chain']);
          expect(fields['path_probe_1_tag'], fields['path_probe_1_path']);
          expect(fields['path_probe_1_expected'], '<redacted-free-text>');
          expect(fields['path_probe_url'], '<redacted-invalid-url>');
        }
      }
    }
  });

  test('report render context rejects split locale, limits, and clock', () {
    expect(
      () => DiagnosticReportRenderContextV1(
        strings: strings,
        languageTag: 'en',
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        runtimeObservationExportLimit: 1,
        runtimeMetricSampleExportLimit: 1,
        generatedAtUnixMs: 1,
      ),
      throwsFormatException,
    );
    expect(
      () => DiagnosticReportRenderContextV1(
        strings: strings,
        languageTag: 'zh',
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        runtimeObservationExportLimit: -1,
        runtimeMetricSampleExportLimit: 1,
        generatedAtUnixMs: 1,
      ),
      throwsFormatException,
    );
    expect(
      () => DiagnosticReportRenderContextV1(
        strings: strings,
        languageTag: 'zh',
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        runtimeObservationExportLimit: 1,
        runtimeMetricSampleExportLimit: 1,
        generatedAtUnixMs: 0,
      ),
      throwsFormatException,
    );
  });

  test(
      'history attribution changes findings while retaining raw watchdog evidence',
      () {
    final report = buildDiagnosticReport(DiagnosticReportInput(
      renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.summary,
          generatedAt: DateTime(2026, 10, 14)),
      status: status(),
      hostDiagnostics: HostDiagnosticsView(
        platform: AndroidHostDiagnosticsView(
            mainLooper: const AndroidMainLooperDiagnosticsView(
          sessionStartedAt: 20000,
          lastAckAt: 24001,
          lastLagMs: 1,
          stallCount: 26,
          lastStallAt: 10000,
          lastStallLagMs: 5036,
        )),
        ui: const UiHostDiagnosticsView(
          currentSession: UiSessionDiagnosticsView(
              sessionId: 'old-session',
              startedAt: 1000,
              lastHeartbeatAt: 10000,
              heartbeatCount: 2,
              maxForegroundGapMs: 357488,
              maxEventLoopLagMs: 403223),
          watchdog: UiWatchdogDiagnosticsView(
              stallCount: 44,
              lastStallAt: 9000,
              lastStallAgeMs: 354212,
              lastStallSessionId: 'old-session'),
        ),
      ),
      profile: profile(),
      runtimeConfig: runtimeConfig(),
      pathProbeResult: null,
      smartRouting: true,
      compiledWarnings: const [],
      compiledRuntimeRules: const [],
      notificationPermission: null,
    ));
    for (final field in [
      'android_main_watchdog_stall_count=26',
      'android_main_watchdog_last_stall_at=10000',
      'android_main_watchdog_last_stall_lag_ms=5036',
      'android_main_watchdog_session_started_at=20000',
      'android_main_watchdog_last_lag_ms=1',
      'flutter_heartbeat_watchdog_stall_count=44',
      'flutter_heartbeat_watchdog_last_stall_at=9000',
      'flutter_heartbeat_watchdog_last_stall_age_ms=354212',
      'flutter_heartbeat_max_foreground_gap_ms=357488',
      'flutter_heartbeat_max_lag_ms=403223',
    ]) {
      expect(report, contains(field));
    }
    expect(report, contains('_key=android_main_thread_stall_history'));
    expect(report, contains('_key=flutter_ui_heartbeat_history'));
    expect(report, contains('_key=flutter_heartbeat_watchdog_history'));
    expect(report, isNot(contains('_key=flutter_ui_heartbeat_ok')));
    expect(report, isNot(contains('_key=android_main_thread_stalled')));
    expect(report, isNot(contains('old-session')));
  });

  test('normalizes diagnostic values for single-line export fields', () {
    expect(diagnosticValue('  first\nsecond\t third  '), 'first second third');
    expect(
      diagnosticMatchKey(' domain-suffix ', ' example.com '),
      'DOMAIN-SUFFIX example.com',
    );
    expect(
      diagnosticUrlValue('not-an-absolute-url?token=private'),
      '<redacted-invalid-url>',
    );
    final opaqueToken = List.filled(64, 'a').join();
    for (final freeText in [
      'ordinary troubleshooting detail',
      'failed https://user:pass@example.test/private/path?token=query#fragment',
      'session_${opaqueToken}_suffix',
      'password="secret, still; hidden" after',
      "access_token='secret, still; hidden' after",
      'json {"password":"json secret","api_key":"api secret"}',
      'Authorization: Basic c2VjcmV0 more',
      'Cookie: session=alpha; csrf=beta; refresh=gamma',
      'X-API-Key: x-api-secret',
      'accessKey=private',
      'https:\\/\\/example.test\\/private?signature=private#fragment',
    ]) {
      expect(diagnosticFreeTextValue(freeText), '<redacted-free-text>');
    }
    expect(diagnosticFreeTextValue('  \n\t '), isEmpty);
    expect(
      diagnosticUrlValue(
        'https://user:pass@example.test/private/path?token=query#fragment',
      ),
      'https://example.test',
    );
    expect(
      diagnosticUrlValue(
        'https://user%3Apass%40example.test/private/path?token=query#fragment',
      ),
      'https://example.test',
    );
    expect(
      diagnosticUrlValue(
        'https://user%253Apass%2540example.test/private/path',
      ),
      'https://example.test',
    );
    for (final path in [
      '/token/private-value',
      '/%2574%256f%256b%2565%256e/private-value',
      '/private%253Fsignature=private-value',
      '/api-key/private-value',
      '/private-key/private-value',
      '/signature/private-value',
    ]) {
      expect(
        diagnosticUrlValue(
          'https://example.test$path?query=private#fragment',
        ),
        'https://example.test',
      );
    }
    expect(
      diagnosticUrlValue('https://example.test:8443/private'),
      'https://example.test:8443',
    );
    expect(
      diagnosticUrlValue('https://[2001:db8::1]:8443/private'),
      'https://[2001:db8::1]:8443',
    );
    for (final invalidUrl in [
      'https://[fe80::1%25eth0]:8443/private',
      'https://example.test%ZZ/private',
      'https://example.test%00evil/private',
      'https://example.test:-1/private',
      'https://example.test:0/private',
      'https://example.test:65536/private',
      'https://example.test:999999999999999999999/private',
      'https://例子.测试/private',
    ]) {
      expect(diagnosticUrlValue(invalidUrl), '<redacted-invalid-url>');
    }
    var deeplyEncodedAuthority = 'user:pass@example.test';
    for (var pass = 0; pass < 9; pass++) {
      deeplyEncodedAuthority = Uri.encodeComponent(deeplyEncodedAuthority);
    }
    expect(
      diagnosticUrlValue('https://$deeplyEncodedAuthority/private'),
      '<redacted-invalid-url>',
    );
    expect(
      diagnosticUrlValue('https:\\/\\/example.test\\/private'),
      '<redacted-invalid-url>',
    );
  });

  test('exports a safe timeout category separately from the stopped state', () {
    for (final level in DiagnosticExportEvidenceLevel.values) {
      final report = buildDiagnosticReport(
        DiagnosticReportInput(
          renderContext: _reportRenderContext(
            strings: strings,
            evidenceLevel: level,
            generatedAt: DateTime(2026, 7, 23),
          ),
          status: networkStartFailureFixture(),
          hostDiagnostics: null,
          profile: profile(),
          runtimeConfig: runtimeConfig(),
          pathProbeResult: null,
          smartRouting: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          notificationPermission: null,
        ),
      );

      expect(report, contains('diagnostic_state=stopped'));
      expect(report, contains('_key=runtime_start_network_timeout'));
      expect(report, isNot(contains('_key=runtime_apply_failed')));
      expect(report, isNot(contains('private host detail')));
      expect(report, isNot(contains('UNVALIDATED')));
    }
  });

  test('omits preference-derived semantics when Host preferences are absent',
      () {
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.summary,
          generatedAt: DateTime(2026, 7, 23),
        ),
        status: status(),
        hostDiagnostics: null,
        profile: profile(),
        runtimeConfig: runtimeConfig(),
        pathProbeResult: null,
        smartRouting: null,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
      ),
    );

    expect(report, contains('smart_routing_available=false'));
    expect(report, isNot(contains('\nsmart_routing=')));
    expect(report, contains('effective_rule_stack_available=false'));
    expect(report, isNot(contains('effective_rule_layers=')));
    expect(report, isNot(contains('dynamic_rules_disabled')));
  });

  test('omits startup self-test details when its exact owner is unavailable',
      () {
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.summary,
          generatedAt: DateTime(2026, 7, 23),
        ),
        status: status(),
        hostDiagnostics: null,
        profile: profile(),
        runtimeConfig: runtimeConfig(),
        pathProbeResult: null,
        smartRouting: true,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
        startupSelfTestOutcome: null,
        startupSelfTestError: 'stale startup failure',
        startupSelfTestAttemptCount: 3,
      ),
    );

    expect(report, contains('startup_self_test_available=false'));
    expect(report, isNot(contains('startup_self_test_outcome=')));
    expect(report, isNot(contains('startup_self_test_attempt_count=')));
    expect(report, isNot(contains('startup_self_test_error')));
  });

  test('exports an unverified state without real Android data-plane proof', () {
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
          generatedAt: DateTime(2026, 7, 17),
        ),
        status: status(),
        hostDiagnostics: null,
        profile: profile(),
        runtimeConfig: runtimeConfig(),
        pathProbeResult: null,
        smartRouting: true,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
        startupSelfTestOutcome: StartupSelfTestOutcome.failed,
        startupSelfTestError: 'startup_self_test_failed: timeout',
        startupSelfTestAttemptCount: 3,
      ),
    );

    expect(report, contains('diagnostic_state=running_data_plane_unverified'));
    expect(
      report,
      contains('diagnostic_finding_5_key=runtime_evidence_incomplete'),
    );
    expect(
      report,
      contains('diagnostic_finding_5_detail=<redacted-free-text>'),
    );
    expect(report, isNot(contains('diagnostic_state=ready')));
    expect(report, contains('startup_self_test_outcome=failed'));
    expect(report, contains('startup_self_test_attempt_count=3'));
    expect(
      report,
      contains('startup_self_test_error=<redacted-free-text>'),
    );
  });

  test('exports only exact runtime evidence from the current tunnel owner', () {
    final session = TunnelSessionCursorView(
      opaqueId: _tunnelSessionOpaqueId,
      generation: 10,
      revision: 3,
      updatedAt: 1784265419000,
    );
    final artifact = _artifact(12);
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
          generatedAt: DateTime(2026, 7, 17, 13, 17, 32),
        ),
        status: status(
          tunnelSession: session,
          artifactApply: TunnelArtifactApplyView.checked(
            state: TunnelArtifactApplyStateView.applied,
            targetCoreStateVersion: _version(12),
            appliedCoreStateVersion: _version(12),
            desiredArtifact: artifact,
            appliedArtifact: artifact,
          ),
        ),
        hostDiagnostics: null,
        profile: profile(),
        runtimeConfig: runtimeConfig(
          observations: [
            observation(
              host: 'previous-session.example',
              suspect: true,
              reason: 'closed without downstream traffic',
              observedAt: 1784265426,
              provenance: _runtimeProvenance(
                session: TunnelSessionCursorView(
                  opaqueId: _tunnelSessionOpaqueId,
                  generation: 9,
                  revision: 3,
                  updatedAt: 1784265419000,
                ),
                artifact: artifact,
              ),
            ),
            observation(
              host: 'recent-without-provenance.example',
              observedAt: 1784265427,
            ),
            observation(
              host: 'current-session.example',
              observedAt: 1,
              provenance: _runtimeProvenance(
                session: session,
                artifact: artifact,
              ),
            ),
          ],
        ),
        pathProbeResult: null,
        smartRouting: false,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
      ),
    );

    expect(
      report,
      contains('runtime_evidence_scope=exact_current_tunnel_owner'),
    );
    expect(
      report,
      contains(
        'runtime_evidence_scope_reason='
        'exact_profile_session_cursor_artifact',
      ),
    );
    expect(
      report,
      contains('runtime_observations_excluded_outside_session=2'),
    );
    expect(report, contains('runtime_suspect_observations=0'));
    expect(
      report,
      contains('runtime_observations_source_returned_upload_only=1'),
    );
    expect(
      report,
      contains('runtime_observations_source_returned_closed_upload_only=1'),
    );
    expect(
      report,
      contains('runtime_observations_scoped_returned_upload_only=0'),
    );
    expect(report, contains('runtime_connection_export_count=1'));
    expect(
      report,
      contains(
        'runtime_evidence_health_conclusion='
        'insufficient_observation_paging_incomplete',
      ),
    );
    expect(
      report,
      contains('runtime_observations_coverage_scope=bounded_profile_window'),
    );
    expect(
      report,
      contains(
        'runtime_observations_source_retention_saturation_known=false',
      ),
    );
    expect(
      report,
      contains('runtime_observations_source_retention_saturated=false'),
    );
    expect(
        report, contains('runtime_connection_1_host=current-session.example'));
    expect(report, isNot(contains('previous-session.example')));
    expect(report, isNot(contains('recent-without-provenance.example')));
    expect(
        report, isNot(contains('diagnostic_finding_10_key=runtime_suspect')));
  });

  test('reports source truncation without inventing an exact-session total',
      () {
    final session = TunnelSessionCursorView(
      opaqueId: _tunnelSessionOpaqueId,
      generation: 10,
      revision: 3,
      updatedAt: 1784265419000,
    );
    final artifact = _artifact(12);
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
        ),
        status: status(
          tunnelSession: session,
          artifactApply: TunnelArtifactApplyView.checked(
            state: TunnelArtifactApplyStateView.applied,
            targetCoreStateVersion: _version(12),
            appliedCoreStateVersion: _version(12),
            desiredArtifact: artifact,
            appliedArtifact: artifact,
          ),
        ),
        hostDiagnostics: null,
        profile: profile(),
        runtimeConfig: runtimeConfig(
          observations: [
            observation(
              host: 'current-session.example',
              provenance: _runtimeProvenance(
                session: session,
                artifact: artifact,
              ),
            ),
            observation(host: 'historical.example'),
          ],
          observationTotal: 75,
          metricSampleTotal: 12,
        ),
        pathProbeResult: null,
        smartRouting: false,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
      ),
    );

    expect(report, contains('runtime_observations_source_returned=2'));
    expect(report, contains('runtime_observations_source_total=75'));
    expect(report, contains('runtime_observations_source_truncated=true'));
    expect(report, contains('runtime_observations_scoped_returned=1'));
    expect(report, contains('runtime_observations_scoped_total_known=false'));
    expect(report, isNot(contains('runtime_observations_scoped_total=1')));
    expect(report, contains('runtime_observations_total=75'));
    expect(report, contains('runtime_observations_truncated=true'));
    expect(report, contains('runtime_metric_samples_source_total=12'));
    expect(report, contains('runtime_metric_samples_source_truncated=true'));
    expect(report, contains('runtime_metric_samples_scoped_total_known=false'));
    expect(report, contains('runtime_metric_samples_total=12'));
    expect(report, contains('runtime_metric_samples_truncated=true'));
  });

  test('activeSince never admits a record without exact provenance', () {
    final session = TunnelSessionCursorView(
      opaqueId: _tunnelSessionOpaqueId,
      generation: 11,
      revision: 2,
      updatedAt: 1784265500000,
    );
    final artifact = _artifact(12);
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
        ),
        status: status(
          tunnelSession: session,
          artifactApply: TunnelArtifactApplyView.checked(
            state: TunnelArtifactApplyStateView.applied,
            targetCoreStateVersion: _version(12),
            appliedCoreStateVersion: _version(12),
            desiredArtifact: artifact,
            appliedArtifact: artifact,
          ),
          activeSince: 1784265419000,
        ),
        hostDiagnostics: null,
        profile: profile(),
        runtimeConfig: runtimeConfig(
          observations: [
            observation(
              host: 'current-session.example',
              observedAt: 1784265425,
            ),
          ],
        ),
        pathProbeResult: null,
        smartRouting: false,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
      ),
    );

    expect(
      report,
      contains('runtime_evidence_scope=exact_current_tunnel_owner'),
    );
    expect(
      report,
      contains('runtime_evidence_scope_exact_session_ref=false'),
    );
    expect(
      report,
      contains('runtime_observations_excluded_outside_session=1'),
    );
    expect(report, contains('runtime_connection_export_count=0'));
    expect(report, isNot(contains('current-session.example')));
  });

  test('stopped session history remains unscoped and is never exported', () {
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
          generatedAt: DateTime(2026, 7, 17, 15, 32, 16),
        ),
        status: status(
          lifecycleState: TunnelLifecycleStateView.stopped,
          profileId: null,
          tunnelSession: TunnelSessionCursorView(
            opaqueId: _tunnelSessionOpaqueId,
            generation: 2,
            revision: 1,
            updatedAt: 1784273501824,
          ),
        ),
        hostDiagnostics: null,
        profile: profile(),
        runtimeConfig: runtimeConfig(
          observations: [
            observation(
              host: 'www.baidu.com',
              state: 'active',
              uploadBytes: 128,
              downloadBytes: 0,
              observedAt: 1784273400,
            ),
            observation(
              host: 'www.google.com',
              suspect: true,
              uploadBytes: 256,
              downloadBytes: 0,
              observedAt: 1784273450,
            ),
          ],
        ),
        pathProbeResult: null,
        smartRouting: false,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
      ),
    );

    expect(report, contains('status=stopped'));
    expect(report, contains('profile_id=profile'));
    expect(report, isNot(contains('tunnel_profile_id=')));
    expect(report, contains('tunnel_session_identity_state=cursor_present'));
    expect(report, contains('tunnel_session_phase=cursor_present'));
    expect(
      report,
      contains('runtime_evidence_scope=profile_history_unscoped'),
    );
    expect(
      report,
      contains(
        'runtime_evidence_scope_reason=unavailable_non_active_lifecycle',
      ),
    );
    expect(report, contains('runtime_observations_source_returned=2'));
    expect(
      report,
      contains('runtime_observations_source_returned_traffic_classified=2'),
    );
    expect(
      report,
      contains('runtime_observations_source_returned_upload_only=2'),
    );
    expect(
      report,
      contains('runtime_observations_source_returned_active_upload_only=1'),
    );
    expect(
      report,
      contains('runtime_observations_source_returned_closed_upload_only=1'),
    );
    expect(
      report,
      contains('runtime_observations_scoped_returned_upload_only=0'),
    );
    expect(
      report,
      contains('runtime_observations_excluded_outside_session=2'),
    );
    expect(report, contains('runtime_observations_returned=0'));
    expect(report, contains('runtime_connection_export_count=0'));
    expect(report, isNot(contains('www.baidu.com')));
    expect(report, isNot(contains('www.google.com')));
    expect(report, contains('_key=runtime_evidence_incomplete'));
    expect(report, isNot(contains('_key=runtime_ok')));
  });

  test('builds report with stable diagnostic fields and path probes', () {
    final session = TunnelSessionCursorView(
      opaqueId: _tunnelSessionOpaqueId,
      generation: 9,
      revision: 2,
      updatedAt: 1783323347000,
    );
    final artifact = _artifact(12);
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
          generatedAt: DateTime(2026, 7, 6, 15, 37, 5),
        ),
        status: status(
          artifactApply: TunnelArtifactApplyView.checked(
            state: TunnelArtifactApplyStateView.applied,
            targetCoreStateVersion: _version(12),
            appliedCoreStateVersion: _version(12),
            desiredArtifact: artifact,
            appliedArtifact: artifact,
          ),
          hostStateVersion: HostStateVersionView(
            lineage: _hostStateLineage,
            generation: 17,
          ),
          tunnelSession: session,
        ),
        hostDiagnostics: hostDiagnostics(
          nativeInput: const PointerInputDiagnosticsView(
            pointerDownCount: 2,
            pointerUpCount: 1,
            lastPointerAt: 1783323349000,
            lastPointerKind: UiPointerEventKindView.up,
            lastPointerAgeMs: 30000,
          ),
          previousNativeInput: const PointerInputDiagnosticsView(
            pointerDownCount: 4,
            pointerUpCount: 3,
            lastPointerAt: 1783323348000,
            lastPointerKind: UiPointerEventKindView.down,
            lastPointerAgeMs: 26391,
          ),
          mainLooper: const AndroidMainLooperDiagnosticsView(
            sessionStartedAt: 1000,
            lastStallAt: 2000,
            stallCount: 4,
            lastStallLagMs: 5000,
            lastStallStack:
                'io.flutter.embedding.engine.FlutterJNI.nativeSurfaceDestroyed | android.view.SurfaceView.notifySurfaceDestroyed',
          ),
          applicationExits: const [
            AndroidApplicationExitInfoView(
              reason: 'other',
              reasonCode: 13,
              timestamp: 1783323376010,
              importance: 125,
              status: 0,
              pssKb: 0,
              rssKb: 815604,
              description: '[UNKNOWN] o-kill(40)',
            ),
          ],
          vpnDataPlane: AndroidVpnDataPlaneDiagnosticsView(
            resourceRevision: 20,
            tunOpen: true,
            networkMonitorRunning: true,
            networkReady: true,
            establishedVpnUnderlayApplied: true,
            systemDnsPublished: true,
            lastAcceptedNetworkRevision: 6,
            publishedSystemDnsServers: ['223.5.5.5', '1.1.1.1'],
            socketProtectorAttached: true,
            socketProtectorGeneration: 4,
            protectAttemptCount: 9,
            protectSuccessCount: 9,
            protectFailureCount: 0,
            protectWithoutOwnerCount: 0,
            owningAppRoutedInsideVpn: true,
            exactPhysicalRoute: AndroidVpnExactRouteDiagnosticsView(
              serviceGeneration: 7,
              tunGeneration: 11,
              monitorGeneration: 13,
              transactionStateRevision: 17,
              networkRevision: 19,
              commitRevision: 23,
              routeGateGeneration: 29,
              networkHandle: 101,
              dnsServers: ['223.5.5.5', '1.1.1.1'],
              running: true,
              ready: false,
              cleanupPending: true,
              coordinatorPhase: 'cleanup_pending',
              failureStage: 'clear',
              failureKind: 'IllegalStateException',
              failureDetail: 'route cleanup\npending',
              sessionGeneration: 31,
              sessionRevision: 37,
              exactOwnerConsistent: true,
              exactTunGenerationConsistent: true,
              readyInvariantsSatisfied: false,
              routeAttemptCount: 13,
              routeSuccessCount: 8,
              protectRejectedCount: 1,
              bindFailureCount: 1,
              staleLeaseRejectedCount: 2,
              invalidFdRejectedCount: 1,
            ),
          ),
        ),
        profile: profile(),
        runtimeConfig: runtimeConfig(
          decisionCache: [
            DecisionCacheView(
              id: 'cache-rule-1',
              matchKind: 'DOMAIN',
              matchValue: 'developers.google.cn',
              selectedPath: path(type: 'selector', name: 'Proxy'),
              strategy: 'latency_first',
              reason: 'lowest measured latency',
              source: 'runtime',
              sampleCount: 4,
              lastSampleAt: 2000,
              confidence: 0.9,
              latencyMs: 120,
              throughputBps: 4096,
              successRate: 1,
              expiresAt: 604800,
            ),
          ],
          observations: [
            observation(
              host: 'developers.google.cn',
              destination: '114.250.66.34:80',
              outbound: '香港 VPS',
              suspect: true,
              reason: 'closed without downstream traffic',
              observedAt: 1783323351,
              provenance: _runtimeProvenance(
                session: session,
                artifact: artifact,
              ),
            ),
          ],
          metricSamples: [
            MetricSampleView(
              profileId: 'profile',
              matchKind: 'DOMAIN',
              matchValue: 'developers.google.cn',
              path: path(type: 'selector', name: 'Proxy'),
              success: false,
              latencyMs: 0,
              throughputBps: 0,
              transferBytes: 392,
              failureReason: 'closed without downstream traffic',
              recordedAt: 1783323351,
              provenance:
                  _runtimeProvenance(session: session, artifact: artifact),
            ),
          ],
          changeHistory: [
            RuntimeChangeView(
              id: 'change-rule-1',
              kind: 'rule_overlay',
              action: 'update',
              targetId: 'rule-1',
              matchKind: 'DOMAIN',
              matchValue: 'developers.google.cn',
              selectedPath: 'Proxy',
              summary: 'enabled=true strategy=latency_first',
              rollbackAction: 'restore_rule',
              previousRuntimePolicy: RuntimePolicyView(
                enabled: true,
                candidatePaths: [path(type: 'direct', name: '')],
                strategy: 'manual_order',
                logLevel: 'error',
                cacheTtlSeconds: 604800,
                suspectThreshold: 2,
                probeTimeoutMs: 5000,
                probeExpected: 'auto',
                bandwidthBytes: 512 * 1024,
              ),
              previousRuleOverlay: RuleOverlayView(
                id: 'rule-previous',
                enabled: true,
                kind: 'DOMAIN',
                value: 'developers.google.cn',
                strategy: 'manual_order',
                cacheTtlSeconds: 604800,
                candidatePaths: [path(type: 'direct', name: '')],
                fixedPath: null,
              ),
              previousDecisionCache: DecisionCacheView(
                id: 'cache-rule-1',
                matchKind: 'DOMAIN',
                matchValue: 'developers.google.cn',
                selectedPath: path(type: 'selector', name: 'Proxy'),
                strategy: 'latency_first',
                reason: 'lowest measured latency',
                source: 'runtime',
                sampleCount: 4,
                lastSampleAt: 2000,
                confidence: 0.9,
                latencyMs: 120,
                throughputBps: 4096,
                successRate: 1,
                expiresAt: 604800,
              ),
              previousMetricSamples: [
                MetricSampleView(
                  matchKind: 'DOMAIN',
                  matchValue: 'developers.google.cn',
                  path: path(type: 'selector', name: 'Proxy'),
                  success: true,
                  latencyMs: 120,
                  throughputBps: 4096,
                  transferBytes: 1024,
                  failureReason: '',
                  recordedAt: 2000,
                ),
              ],
              createdAt: 1999,
            ),
          ],
        ),
        pathProbeResult: pathProbeResult(),
        smartRouting: true,
        smartRoutingAuthority: 'core_routing_policy',
        compiledWarnings: const [],
        compiledRuntimeRules: [
          CompiledRuntimeRuleView(
            source: 'decision_cache',
            sourceId: 'cache-rule-1',
            matchKind: 'DOMAIN',
            matchValue: 'developers.google.cn',
            path: path(type: 'selector', name: 'Proxy'),
            reason: 'lowest measured latency',
          ),
        ],
        notificationPermission: null,
      ),
    );

    expect(report, contains('generated_at=2026-07-06T15:37:05.000'));
    expect(compiledRuntimeRuleSourceConsistencyIssues(report), isEmpty);
    expect(report, contains('diagnostic_state=path_probe_partial_failure'));
    expect(report, contains('diagnostic_finding_'));
    expect(report, contains('android_main_thread_teardown_stall'));
    expect(report, contains('diagnostic_finding_3_severity=info'));
    expect(
      report,
      contains('diagnostic_finding_3_detail=<redacted-free-text>'),
    );
    expect(report, contains('android_input_pointer_down_count=2'));
    expect(report, contains('tunnel_session_generation=9'));
    expect(report, contains('tunnel_session_revision=2'));
    expect(
      report,
      contains('tunnel_session_opaque_id=<redacted>'),
    );
    expect(report, isNot(contains(_tunnelSessionOpaqueId)));
    expect(report, contains('tunnel_session_updated_at=1783323347000'));
    expect(report, contains('host_state_version=$_hostStateLineage@17'));
    expect(report, contains('smart_routing_authority=core_routing_policy'));
    expect(
      report,
      contains('desired_artifact_config_sha256=$_tunnelArtifactSha256'),
    );
    expect(report, contains('desired_artifact_smart_routing=true'));
    expect(
      report,
      contains('applied_artifact_config_sha256=$_tunnelArtifactSha256'),
    );
    expect(report, contains('runtime_apply_state=applied'));
    expect(report, contains('runtime_apply_recovery_required=false'));
    expect(
      report,
      contains('runtime_evidence_scope=exact_current_tunnel_owner'),
    );
    expect(
      report,
      contains(
        'runtime_apply_target_core_state_version='
        's1:11111111111111111111111111111111@12',
      ),
    );
    expect(
      report,
      contains(
        'runtime_apply_applied_core_state_version='
        's1:11111111111111111111111111111111@12',
      ),
    );
    expect(report, contains('android_input_last_pointer_kind=up'));
    expect(report, contains('android_vpn_data_plane_available=true'));
    expect(report, contains('android_vpn_tun_open=true'));
    expect(
      report,
      contains('android_vpn_owning_app_routed_inside_vpn=true'),
    );
    expect(report, contains('android_vpn_network_ready=true'));
    expect(report, contains('android_vpn_underlay_applied=true'));
    expect(report, contains('android_vpn_system_dns_published=true'));
    expect(report, contains('android_vpn_system_dns_server_1=223.5.5.5'));
    expect(report, contains('android_vpn_socket_protector_attached=true'));
    expect(report, contains('android_vpn_protect_attempt_count=9'));
    expect(report, contains('android_vpn_protect_success_count=9'));
    expect(report, contains('android_vpn_protect_failure_count=0'));
    for (final line in const [
      'android_vpn_exact_route_available=true',
      'android_vpn_exact_route_service_generation=7',
      'android_vpn_exact_route_tun_generation=11',
      'android_vpn_exact_route_monitor_generation=13',
      'android_vpn_exact_route_transaction_state_revision=17',
      'android_vpn_exact_route_network_revision=19',
      'android_vpn_exact_route_commit_revision=23',
      'android_vpn_exact_route_route_gate_generation=29',
      'android_vpn_exact_route_network_handle=101',
      'android_vpn_exact_route_dns_server_count=2',
      'android_vpn_exact_route_dns_server_1=223.5.5.5',
      'android_vpn_exact_route_dns_server_2=1.1.1.1',
      'android_vpn_exact_route_running=true',
      'android_vpn_exact_route_ready=false',
      'android_vpn_exact_route_cleanup_pending=true',
      'android_vpn_exact_route_coordinator_phase=cleanup_pending',
      'android_vpn_exact_route_failure_stage=clear',
      'android_vpn_exact_route_failure_kind=IllegalStateException',
      'android_vpn_exact_route_failure_detail=<redacted-free-text>',
      'android_vpn_exact_route_session_generation=31',
      'android_vpn_exact_route_session_revision=37',
      'android_vpn_exact_route_exact_owner_consistent=true',
      'android_vpn_exact_route_exact_tun_generation_consistent=true',
      'android_vpn_exact_route_ready_invariants_satisfied=false',
      'android_vpn_exact_route_route_attempt_count=13',
      'android_vpn_exact_route_route_success_count=8',
      'android_vpn_exact_route_protect_rejected_count=1',
      'android_vpn_exact_route_bind_failure_count=1',
      'android_vpn_exact_route_stale_lease_rejected_count=2',
      'android_vpn_exact_route_invalid_fd_rejected_count=1',
    ]) {
      expect(report, contains(line));
    }
    expect(report, isNot(contains('android_vpn_exact_route_session_token')));
    expect(report,
        contains('android_previous_session_input_pointer_down_count=4'));
    expect(
      report,
      contains('android_previous_session_input_last_pointer_age_ms=26391'),
    );
    expect(report, contains('android_process_exit_other'));
    expect(
      report,
      contains('android_process_exit_1_classification=vendor_or_manual_stop'),
    );
    expect(
      report,
      contains(
        'android_process_exit_1_interpretation=process_end_evidence_not_root_cause',
      ),
    );
    expect(report, contains('<redacted-free-text>'));
    expect(report, isNot(contains('不能单独证明卡死根因')));
    expect(report, isNot(contains('compile_target=')));
    expect(
      report,
      contains('compile_runtime_rule_1_match=DOMAIN developers.google.cn'),
    );
    expect(report, contains('compile_runtime_rule_1_source=decision_cache'));
    expect(report, contains('compile_runtime_rule_1_source_id=cache-rule-1'));
    expect(report, contains('compile_runtime_rule_1_source_resolved=true'));
    expect(report, contains('compile_runtime_rule_1_source_stale=false'));
    expect(
      report,
      contains('compile_runtime_rule_1_source_action_available=true'),
    );
    expect(report,
        contains('compile_runtime_rule_1_source_record=decision_cache'));
    expect(report, contains('compile_runtime_rule_1_source_label=路径学习'));
    expect(report, contains('compile_runtime_rule_1_layer=decision_cache'));
    expect(report, contains('compile_runtime_rule_1_rollback=clear_cache'));
    expect(report, contains('compile_runtime_rule_1_rollback_label=清除此学习记录'));
    expect(report, contains('path_probe_url=https://www.google.com'));
    expect(report, contains('path_probe_ok=1'));
    expect(report, contains('runtime_latest_event_age_seconds=74'));
    expect(report, contains('runtime_change_history=1'));
    expect(report, contains('runtime_change_export_count=1'));
    expect(report, contains('runtime_change_1_id=change-rule-1'));
    expect(report, contains('runtime_change_1_kind=rule_overlay'));
    expect(report, contains('runtime_change_1_action=update'));
    expect(
        report, contains('runtime_change_1_match=DOMAIN developers.google.cn'));
    expect(report, contains('runtime_change_1_rollback=restore_rule'));
    expect(report, contains('runtime_change_1_has_previous_policy=true'));
    expect(report, contains('runtime_change_1_previous_policy_enabled=true'));
    expect(
      report,
      contains('runtime_change_1_previous_policy_strategy=manual_order'),
    );
    expect(
      report,
      contains('runtime_change_1_previous_policy_candidates=DIRECT'),
    );
    expect(report, contains('runtime_change_1_has_previous_rule=true'));
    expect(
      report,
      contains(
          'runtime_change_1_previous_rule_match=DOMAIN developers.google.cn'),
    );
    expect(report, contains('runtime_change_1_previous_rule_enabled=true'));
    expect(
      report,
      contains('runtime_change_1_previous_rule_strategy=manual_order'),
    );
    expect(report, contains('runtime_change_1_has_previous_cache=true'));
    expect(report, contains('runtime_change_1_previous_cache_id=cache-rule-1'));
    expect(
      report,
      contains(
          'runtime_change_1_previous_cache_match=DOMAIN developers.google.cn'),
    );
    expect(report,
        matches(RegExp(r'runtime_change_1_previous_cache_path=route-\d+')));
    expect(report, contains('runtime_change_1_previous_cache_source=runtime'));
    expect(report, contains('runtime_change_1_previous_metric_samples=1'));
    expect(report, contains('effective_rule_layers=5'));
    expect(report, contains('effective_rule_layer_1_key=fixed_rule_overlays'));
    expect(report, contains('effective_rule_layer_1_status=empty'));
    expect(
      report,
      contains('effective_rule_layer_2_key=candidate_rule_overlays'),
    );
    expect(
        report, contains('effective_rule_layer_3_key=imported_static_rules'));
    expect(report, contains('effective_rule_layer_4_key=runtime_route_plan'));
    expect(report, contains('effective_rule_layer_4_status=enabled'));
    expect(report, contains('effective_rule_layer_5_key=engine_defaults'));
    expect(
        report, isNot(contains('effective_rule_layer_2_key=decision_cache')));
    expect(report, contains('runtime_host_summary_count=1'));
    expect(
        report, contains('runtime_host_summary_1_host=developers.google.cn'));
    expect(report, contains('runtime_host_summary_1_suspect=0'));
    expect(report, contains('runtime_connection_1_suspect=true'));
    expect(report, contains('runtime_connection_1_actionable_failure=false'));
    expect(report, contains('runtime_metric_sample_failure_count=0'));
    expect(report, contains('runtime_metric_sample_inconclusive_count=1'));
    expect(report, contains('runtime_metric_sample_1_success=false'));
    expect(report, contains('runtime_metric_sample_1_inconclusive=true'));
    expect(report, contains('runtime_connection_export_count=1'));
    expect(report, contains('runtime_connection_1_host=developers.google.cn'));
    expect(
      report,
      contains('runtime_connection_1_reason=<redacted-free-text>'),
    );
  });

  test('compiled runtime rule export marks stale source ids', () {
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
        ),
        status: status(),
        hostDiagnostics: null,
        profile: profile(),
        runtimeConfig: runtimeConfig(),
        pathProbeResult: null,
        smartRouting: true,
        compiledWarnings: const [],
        compiledRuntimeRules: [
          CompiledRuntimeRuleView(
            source: 'fixed_overlay',
            sourceId: 'missing-rule',
            matchKind: 'DOMAIN',
            matchValue: 'stale.example.com',
            path: path(type: 'selector', name: 'Proxy'),
            reason: 'manually fixed path',
          ),
        ],
        notificationPermission: null,
      ),
    );

    expect(report, contains('compile_runtime_rule_1_source_id=missing-rule'));
    expect(compiledRuntimeRuleSourceConsistencyIssues(report), isEmpty);
    expect(report, contains('compile_runtime_rule_1_source_resolved=false'));
    expect(report, contains('compile_runtime_rule_1_source_stale=true'));
    expect(
      report,
      contains('compile_runtime_rule_1_source_action_available=false'),
    );
    expect(report, isNot(contains('compile_runtime_rule_1_source_record=')));
  });

  test('runtime host summaries aggregate observations and metric samples', () {
    final summaries = runtimeHostSummaries(
      runtimeConfig(
        observations: [
          observation(
            host: '',
            destination: 'blocked.example.com:443',
            outbound: 'Proxy',
            suspect: true,
            reason: 'closed without downstream traffic',
            observedAt: 300,
          ),
          observation(
            host: 'active.example.com',
            destination: '203.0.113.1:443',
            state: 'active',
            outbound: 'DIRECT',
            observedAt: 400,
          ),
        ],
        metricSamples: [
          MetricSampleView(
            matchKind: 'DOMAIN-SUFFIX',
            matchValue: 'blocked.example.com',
            path: path(type: 'selector', name: 'Proxy'),
            success: false,
            latencyMs: 0,
            throughputBps: 0,
            transferBytes: 0,
            failureReason: 'timeout',
            recordedAt: 500,
          ),
          MetricSampleView(
            matchKind: 'DOMAIN',
            matchValue: 'ok.example.com',
            path: path(type: 'direct', name: ''),
            success: true,
            latencyMs: 20,
            throughputBps: 2048,
            transferBytes: 4096,
            failureReason: '',
            recordedAt: 600,
          ),
        ],
      ),
    );

    expect(summaries.map((summary) => summary.host),
        contains('blocked.example.com'));
    final blocked = summaries
        .firstWhere((summary) => summary.host == 'blocked.example.com');
    expect(blocked.connectionCount, 1);
    expect(blocked.suspectCount, 0);
    expect(blocked.failedSampleCount, 1);
    expect(blocked.latestPath, 'Proxy');
    expect(blocked.latestReason, 'timeout');

    final active =
        summaries.firstWhere((summary) => summary.host == 'active.example.com');
    expect(active.needsAttention, isFalse);
    expect(active.activeCount, 1);

    final ok =
        summaries.firstWhere((summary) => summary.host == 'ok.example.com');
    expect(ok.needsAttention, isFalse);
    expect(ok.successSampleCount, 1);

    expect(summaries.first.host, 'blocked.example.com');
  });

  test('exports Android runtime diagnostics collector failures', () {
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
          generatedAt: DateTime(2026, 7, 7, 12),
        ),
        status: status(),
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
        profile: profile(),
        runtimeConfig: runtimeConfig(),
        pathProbeResult: null,
        smartRouting: true,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
      ),
    );

    expect(report, contains('android_runtime_diagnostics_error_count=2'));
    expect(
      report,
      contains(
        'android_runtime_diagnostics_last_error=<redacted-free-text>',
      ),
    );
    expect(report, contains('android_runtime_diagnostics_partial'));
    expect(
      report,
      contains('diagnostic_finding_3_detail=<redacted-free-text>'),
    );
  });

  test('exports typed UI telemetry owner health without dynamic map keys', () {
    final report = buildDiagnosticReport(
      DiagnosticReportInput(
        renderContext: _reportRenderContext(
          strings: strings,
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
          generatedAt: DateTime(2026, 7, 7, 12),
        ),
        status: status(),
        hostDiagnostics: hostDiagnostics(
          telemetryOwner: const UiTelemetryOwnerDiagnosticsView(
            state: UiTelemetryOwnerStateView.poisoned,
            ownerGeneration: 12,
            activeClaimId: 44,
            lastTerminal: UiTelemetryTerminalKindView
                .runningDeadlineExceededOutcomeUnknown,
            acceptedCount: 21,
            rejectedCount: 4,
            startTimeoutCount: 2,
            runningTimeoutCount: 3,
            lateCompletionCount: 1,
            laneRotationCount: 2,
            laneExhaustionCount: 1,
            terminalCallbackErrorCount: 1,
          ),
        ),
        profile: profile(),
        runtimeConfig: runtimeConfig(),
        pathProbeResult: null,
        smartRouting: true,
        compiledWarnings: const [],
        compiledRuntimeRules: const [],
        notificationPermission: null,
      ),
    );

    expect(report, contains('ui_telemetry_owner_state=poisoned'));
    expect(report, contains('ui_telemetry_owner_generation=12'));
    expect(report, contains('ui_telemetry_active_claim=44'));
    expect(
      report,
      contains(
        'ui_telemetry_last_terminal=running_deadline_exceeded_outcome_unknown',
      ),
    );
    expect(report, contains('ui_telemetry_running_timeout_count=3'));
    expect(report, contains('ui_telemetry_lane_exhaustion_count=1'));
    expect(report, contains('ui_telemetry_terminal_callback_error_count=1'));
  });

  test('race skip diagnostics are bounded and restricted to full evidence', () {
    final full = _privacyReport(
        DiagnosticExportEvidenceLevel.fullConnectionEvidence,
        raceSkip: 'incomplete');
    expect(full, contains('runtime_connection_1_tls_race_skip=incomplete'));
    expect(full, isNot(contains('runtime_connection_1_server_hello_us')));
    expect(
        _privacyReport(DiagnosticExportEvidenceLevel.summary,
            raceSkip: 'incomplete'),
        isNot(contains('tls_race_skip')));
    final unknown = _privacyReport(
        DiagnosticExportEvidenceLevel.fullConnectionEvidence,
        raceSkip: 'untrusted.invalid');
    expect(unknown, isNot(contains('tls_race_skip')));
    expect(unknown, isNot(contains('untrusted.invalid')));
  });

  test(
      'summary suppresses connection evidence while preserving facts and coverage',
      () {
    final summary = _privacyReport(DiagnosticExportEvidenceLevel.summary);
    final full = _privacyReport(
      DiagnosticExportEvidenceLevel.fullConnectionEvidence,
    );
    final summaryFields = _reportFields(summary);
    final fullFields = _reportFields(full);

    expect(summaryFields['diagnostics_export_evidence_level'], 'summary');
    expect(
      fullFields['diagnostics_export_evidence_level'],
      'full_connection_evidence',
    );

    for (final key in const [
      'diagnostic_state',
      'diagnostic_findings',
      'status',
      'runtime_event_count',
      'android_vpn_data_plane_available',
      'android_vpn_system_dns_server_count',
      'path_probe_source',
      'path_probe_results',
      'path_probe_results_total',
      'path_probe_max_paths',
      'path_probe_truncated',
      'path_probe_ok',
      'path_probe_record_samples',
      'path_probe_samples_recorded',
      'path_probe_sample_count',
      'profile_config_hash',
      'profile_engine',
      'profile_nodes',
      'profile_groups',
      'profile_rules',
      'runtime_candidate_path_count',
      'available_paths',
      'rule_overlays',
      'decision_cache',
      'runtime_evidence_scope',
      'runtime_evidence_scope_exact_session_ref',
      'runtime_evidence_health_conclusion',
      'runtime_evidence_scope_reason',
      'runtime_observations_source_returned',
      'runtime_observations_source_total',
      'runtime_observations_source_truncated',
      'runtime_observations_source_returned_traffic_classified',
      'runtime_observations_source_returned_upload_only',
      'runtime_observations_source_returned_active_upload_only',
      'runtime_observations_source_returned_closed_upload_only',
      'runtime_observations_source_returned_download_only',
      'runtime_observations_source_returned_bidirectional',
      'runtime_observations_source_returned_no_traffic',
      'runtime_observations_coverage_scope',
      'runtime_observations_drain_complete',
      'runtime_observations_returned',
      'runtime_observations_total',
      'runtime_observations_truncated',
      'runtime_suspect_observations',
      'runtime_actionable_observations',
      'runtime_observations_scoped_returned_upload_only',
      'runtime_observations_scoped_returned_active_upload_only',
      'runtime_observations_scoped_returned_closed_upload_only',
      'runtime_metric_samples_source_returned',
      'runtime_metric_samples_source_total',
      'runtime_metric_samples_source_truncated',
      'runtime_metric_samples_coverage_scope',
      'runtime_metric_samples_drain_complete',
      'runtime_metric_samples_returned',
      'runtime_metric_samples_total',
      'runtime_metric_samples_truncated',
      'runtime_changes_source_returned',
      'runtime_changes_source_total',
      'runtime_changes_source_truncated',
      'runtime_changes_coverage_scope',
      'runtime_changes_drain_complete',
      'runtime_change_history',
      'runtime_host_summary_count',
      'runtime_metric_sample_success_count',
      'runtime_metric_sample_failure_count',
      'runtime_metric_sample_inconclusive_count',
      'compile_runtime_rules',
      'runtime_data_stale',
    ]) {
      expect(
        summaryFields[key],
        fullFields[key],
        reason: '$key must describe the same fact at both privacy levels',
      );
      expect(summaryFields, contains(key), reason: '$key must be retained');
    }

    expect(summaryFields['path_probe_detail_export_count'], '0');
    expect(summaryFields['compile_runtime_rule_export_count'], '0');
    expect(summaryFields['runtime_change_export_count'], '0');
    expect(summaryFields['runtime_host_summary_export_count'], '0');
    expect(summaryFields['decision_cache_export_count'], '0');
    expect(summaryFields['runtime_connection_export_count'], '0');
    expect(summaryFields['runtime_suspect_export_count'], '0');
    expect(summaryFields['runtime_metric_sample_export_count'], '0');
    expect(summaryFields['control_endpoint_host_present'], 'true');
    expect(summaryFields['control_endpoint_host_loopback'], 'false');
    expect(summaryFields['flutter_session_id'], '<redacted>');
    expect(summaryFields['flutter_previous_session_id'], '<redacted>');
    expect(
      summaryFields['flutter_heartbeat_watchdog_last_stall_session_id'],
      '<redacted>',
    );

    for (final key in const [
      'tunnel_profile_id',
      'profile_id',
      'profile_source',
      'path_probe_profile_id',
      'path_probe_url',
      'path_probe_expected',
      'runtime_candidate_paths',
      'android_vpn_system_dns_server_1',
      'control_endpoint_host',
    ]) {
      expect(summaryFields, isNot(contains(key)));
    }
    for (final prefix in const [
      'path_probe_1_',
      'compile_runtime_rule_1_',
      'runtime_change_1_',
      'runtime_host_summary_1_',
      'runtime_host_summary_2_',
      'decision_cache_1_',
      'runtime_connection_1_',
      'runtime_suspect_1_',
      'runtime_metric_sample_1_',
    ]) {
      expect(
        summaryFields.keys.where((key) => key.startsWith(prefix)),
        isEmpty,
        reason: '$prefix records must be omitted from summary exports',
      );
    }
    for (final sentinel in const [
      'privacy-profile-source.yaml',
      'privacy.example.test',
      '198.51.100.42:443',
      '203.0.113.53',
      'Sensitive Route',
      'rm1:feedfacefeedfacefeedfacefeedface',
      'privacy-rule-source-id',
      '1711111100',
      '1711111111',
      '1711111122',
      'probe.example.test',
      'probe-user',
      'probe-pass',
      'private-query',
      'private-fragment',
      'control.privacy.example.test',
      'privacy-current-ui-session',
      'privacy-previous-ui-session',
      'privacy-watchdog-ui-session',
    ]) {
      expect(
        summary,
        isNot(contains(sentinel)),
        reason: 'summary leaked sentinel $sentinel',
      );
    }

    for (final line in const [
      'tunnel_profile_id=profile',
      'profile_id=profile',
      'profile_source_present=true',
      'android_vpn_system_dns_server_1=203.0.113.53',
      'control_endpoint_host=control.privacy.example.test',
      'flutter_session_id=privacy-current-ui-session',
      'flutter_previous_session_id=privacy-previous-ui-session',
      'flutter_heartbeat_watchdog_last_stall_session_id=privacy-watchdog-ui-session',
      'path_probe_profile_id=profile',
      'path_probe_url=https://probe.example.test:8443',
      'path_probe_1_path=route-1',
      'path_probe_1_delay_ms=321',
      'path_probe_evidence_producer=rm1:feedfacefeedfacefeedfacefeedface',
      'compile_runtime_rule_1_source_id=privacy-rule-source-id',
      'compile_runtime_rule_1_match=DOMAIN-SUFFIX compiled.privacy.example.test',
      'compile_runtime_rule_1_path=route-1',
      'runtime_change_1_match=DOMAIN change.privacy.example.test',
      'runtime_change_1_selected_path=route-1',
      'runtime_change_1_created_at=1711111133',
      'decision_cache_1_match=DOMAIN cache.privacy.example.test',
      'decision_cache_1_path=route-1',
      'runtime_connection_1_host=privacy.example.test',
      'runtime_connection_1_destination=198.51.100.42:443',
      'runtime_connection_1_rule=DOMAIN-SUFFIX,privacy.example.test',
      'runtime_connection_1_outbound=route-1',
      'runtime_connection_1_route_source=yaml',
      'runtime_connection_1_original_adapter=route-1',
      'runtime_connection_1_selection_basis=tls_race',
      'runtime_connection_1_candidate_count=5',
      'runtime_connection_1_direct_candidate=true',
      'runtime_connection_1_direct_raced=true',
      'runtime_connection_1_server_hello_us=9214',
      'runtime_connection_1_created_at=1711111100',
      'runtime_connection_1_observed_at=1711111111',
      'runtime_connection_1_closed_at=1711111111',
      'runtime_connection_1_evidence_producer=rm1:feedfacefeedfacefeedfacefeedface',
      'runtime_metric_sample_1_match=DOMAIN-SUFFIX metric.privacy.example.test',
      'runtime_metric_sample_1_path=route-1',
      'runtime_metric_sample_1_recorded_at=1711111122',
      'runtime_metric_sample_1_evidence_producer=rm1:feedfacefeedfacefeedfacefeedface',
    ]) {
      expect(full, contains(line), reason: 'full export omitted $line');
    }
    for (final secret in const [
      'probe-user',
      'probe-pass',
      'sensitive/path',
      'token=private-query',
      'private-fragment',
    ]) {
      expect(full, isNot(contains(secret)), reason: 'URL leaked $secret');
    }
  });

  for (final level in DiagnosticExportEvidenceLevel.values) {
    test('monitor failures export only a fixed last-failure kind at $level',
        () {
      const secret = 'private-route.example?access_token=private-credential';
      const catalog =
          'runtime catalog: trusted native source is unavailable or changed';
      for (final (error, kind) in <(String, String)>[
        ('', 'missing'),
        ('<redacted-free-text>', 'unknown'),
        (secret, 'unknown'),
        ('event: terminal=ActionFailedPrivate; $catalog', 'unknown'),
        ('event: terminal=Injected claim=4; $catalog', 'unknown'),
        (
          'event: terminal=ActionFailed claim=7 key=$secret elapsed_ms=22; $catalog',
          'catalog_source_unavailable'
        ),
        (
          'event: terminal=ActionFailed claim=7; $secret',
          'event_action_failed'
        ),
        (
          'probe: terminal=ActionFailed claim=7; $secret',
          'probe_action_failed'
        ),
        (
          'metric: terminal=ActionFailed claim=7; $secret',
          'metric_action_failed'
        ),
        (
          'event: terminal=StartDeadlineExceeded claim=5; $secret',
          'start_deadline_exceeded'
        ),
        (
          'event: terminal=RunningDeadlineExceededOutcomeUnknown claim=5; $catalog',
          'running_deadline_exceeded'
        ),
        (
          'event: RoutePlanSnapshot scheduling failed: $secret',
          'route_plan_scheduling'
        ),
        ('event: event admission rejected: $secret', 'admission_rejected'),
        ('metric_sample_report_failed: $secret', 'metric_action_failed'),
        ('connection_observation_report_failed', 'observation_report_failed'),
        ('shutdown observation report failed', 'shutdown_report_failed'),
        (
          'event: RoutePlanSnapshot retry budget or deadline capacity exhausted',
          'route_plan_retry_exhausted'
        ),
        (
          'event: runtime planning snapshot did not cover the reported Core state',
          'planning_snapshot_mismatch'
        ),
        (
          'probe: terminal=ActionFailed claim=7; $secret\nruntime_monitor_last_failure_kind=spoofed',
          'unknown'
        ),
        ('target_observation_report_failed', 'target_report_failed'),
      ]) {
        final report = _privacyReport(level,
            runtimeMonitor: RuntimeMonitorStatusView(
                connectionState: RuntimeMonitorConnectionStateView.connected,
                reportFailures: 4,
                lastError: error));
        final fields = _reportFields(report);
        expect(fields['runtime_monitor_report_failures'], '4');
        expect(fields['runtime_monitor_last_failure_kind'], kind);
        expect(
            fields['runtime_monitor_last_error'],
            level.includesConnectionEvidence && error.isNotEmpty
                ? '<redacted-free-text>'
                : null);
        expect(
            fields['runtime_monitor_last_error_present'],
            !level.includesConnectionEvidence && error.isNotEmpty
                ? 'true'
                : null);
        for (final forbidden in [
          secret,
          ' claim=',
          ' elapsed_ms=',
          'spoofed',
          ': terminal=',
          catalog
        ]) {
          expect(report, isNot(contains(forbidden)));
        }
      }
      final noFailure = _privacyReport(level,
          runtimeMonitor: const RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              lastError: 'target_observation_report_failed'));
      expect(
          _reportFields(noFailure)
              .containsKey('runtime_monitor_last_failure_kind'),
          isFalse);
    });
  }

  test('adaptive RoutePlan diagnostics preserve state and redact path labels',
      () {
    final monitor = RuntimeMonitorStatusView(
      connectionState: RuntimeMonitorConnectionStateView.connected,
      adaptiveRoutePlanRefreshState: AdaptiveRoutePlanRefreshStateView.ready,
      adaptiveRoutePlan: AdaptiveRoutePlanStatusView(
        installed: true,
        profileId: 'profile',
        profileContentSha256:
            'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        canonicalPolicySha256:
            'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
        networkContextId: 'network:opaque',
        generation: 23,
        planCount: 1,
        droppedPlanCount: 0,
        primary: const AdaptiveRoutePathView(
          type: 'proxy_group',
          name: 'Sensitive Route',
        ),
        secondary: const AdaptiveRoutePathView(type: 'direct', name: ''),
        confidenceBps: 8000,
        validUntilUnixMs: 1711119999,
        hedgeDelayMs: 350,
        eligibleCandidateCount: 2,
        constraintClass: AdaptiveRouteConstraintClassView.fallback,
        constraintSource: AdaptiveRouteConstraintSourceView.profileFallback,
        enforcementMode: AdaptiveRouteEnforcementModeView.enforce,
        reason: AdaptiveRoutePlanReasonView.highestWeightedScore,
      ),
      adaptiveRoutePlanOutcome: AdaptiveRoutePlanOutcomeView(
        generation: 23,
        recommendedAdapter: 'Sensitive Route',
        winnerAdapter: 'DIRECT',
        failedCandidateCount: 1,
        hedged: true,
        observedUnixMs: 1711111000,
      ),
    );
    final summary = _privacyReport(
      DiagnosticExportEvidenceLevel.summary,
      runtimeMonitor: monitor,
    );
    final full = _privacyReport(
      DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      runtimeMonitor: monitor,
    );

    expect(summary, contains('adaptive_route_plan_generation=23'));
    expect(summary, contains('adaptive_route_plan_primary_name_present=true'));
    expect(summary, isNot(contains('Sensitive Route')));
    expect(full, contains('adaptive_route_plan_primary_name=route-1'));
    expect(full, contains('adaptive_route_plan_outcome_winner=DIRECT'));
  });
}

DiagnosticReportRenderContextV1 _reportRenderContext({
  required AppStrings strings,
  required DiagnosticExportEvidenceLevel evidenceLevel,
  DateTime? generatedAt,
  int runtimeObservationExportLimit = 200,
  int runtimeMetricSampleExportLimit = 200,
}) =>
    DiagnosticReportRenderContextV1(
      strings: strings,
      languageTag: strings.language.code,
      evidenceLevel: evidenceLevel,
      runtimeObservationExportLimit: runtimeObservationExportLimit,
      runtimeMetricSampleExportLimit: runtimeMetricSampleExportLimit,
      generatedAtUnixMs:
          (generatedAt ?? DateTime(2026, 7, 23)).millisecondsSinceEpoch,
    );

String _privacyReport(
  DiagnosticExportEvidenceLevel level, {
  RuntimeMonitorStatusView? runtimeMonitor,
  String profileSource = 'privacy-profile-source.yaml',
  String? expected,
  String? probeUrl,
  String routeName = 'Sensitive Route',
  String? raceSkip,
}) {
  final session = TunnelSessionCursorView(
    opaqueId: _tunnelSessionOpaqueId,
    generation: 19,
    revision: 4,
    updatedAt: 1711111099,
  );
  final artifact = _artifact(23);
  final provenance = RuntimeEvidenceProvenanceView(
    profileId: 'profile',
    tunnelSession: session,
    tunnelArtifact: artifact,
    producerOpaqueId: 'rm1:feedfacefeedfacefeedfacefeedface',
    producerGeneration: 7,
    producerKind: 'connection_monitor',
  );
  final sensitivePath = path(type: 'selector', name: routeName);

  return buildDiagnosticReport(
    DiagnosticReportInput(
      renderContext: _reportRenderContext(
        strings: const AppStrings(AppLanguage.zh),
        evidenceLevel: level,
        generatedAt: DateTime(2024, 3, 22, 20, 40),
      ),
      status: status(
        artifactApply: TunnelArtifactApplyView.checked(
          state: TunnelArtifactApplyStateView.applied,
          targetCoreStateVersion: _version(23),
          appliedCoreStateVersion: _version(23),
          desiredArtifact: artifact,
          appliedArtifact: artifact,
        ),
        tunnelSession: session,
        controlEndpointHost: 'control.privacy.example.test',
        runtimeMonitor: runtimeMonitor,
      ),
      hostDiagnostics: hostDiagnostics(
        ui: const UiHostDiagnosticsView(
          currentSession: UiSessionDiagnosticsView(
            sessionId: 'privacy-current-ui-session',
            heartbeatCount: 3,
          ),
          previousSession: UiSessionDiagnosticsView(
            sessionId: 'privacy-previous-ui-session',
            heartbeatCount: 2,
          ),
          watchdog: UiWatchdogDiagnosticsView(
            lastStallSessionId: 'privacy-watchdog-ui-session',
          ),
        ),
        vpnDataPlane: AndroidVpnDataPlaneDiagnosticsView(
          resourceRevision: 8,
          tunOpen: true,
          networkMonitorRunning: true,
          networkReady: true,
          systemDnsPublished: true,
          publishedSystemDnsServers: ['203.0.113.53'],
        ),
      ),
      profile: ProfileView(
        id: 'profile',
        sourceName: profileSource,
        configHash: 'privacy-safe-config-hash',
        engine: 'mihomo',
        nodes: const [],
        proxyGroups: const [],
        rules: const [],
        warnings: const [],
      ),
      runtimeConfig: runtimeConfig(
        probeExpected: expected ?? 'auto',
        decisionCache: [
          DecisionCacheView(
            id: 'privacy-cache-id',
            matchKind: 'DOMAIN',
            matchValue: 'cache.privacy.example.test',
            selectedPath: sensitivePath,
            strategy: 'latency_first',
            reason: 'privacy cache reason',
            source: 'runtime',
            sampleCount: 3,
            lastSampleAt: 1711111120,
            confidence: 0.8,
            latencyMs: 44,
            throughputBps: 4096,
            successRate: 1,
            expiresAt: 1711111900,
          ),
        ],
        observations: [
          RuntimeObservationView(
            profileId: 'profile',
            state: 'closed',
            host: 'privacy.example.test',
            network: 'tcp',
            routeSource: RuntimeRouteSource.yaml,
            routeDecision: RuntimeRouteDecisionView(
              originalAdapter: routeName,
              review: RuntimeRouteReview.read(
                  network: 'tcp',
                  basis: raceSkip == null ? 'tls_race' : 'original',
                  count: 5,
                  directCandidate: true,
                  directRaced: raceSkip == null,
                  tlsRaceSkip: raceSkip ?? '',
                  serverHelloUs: raceSkip == null ? 9214 : 0),
            ),
            destination: '198.51.100.42:443',
            rule: 'DOMAIN-SUFFIX,privacy.example.test',
            outbound: routeName,
            outboundType: 'selector',
            chain: [routeName],
            uploadBytes: 123,
            downloadBytes: 456,
            createdAt: 1711111100,
            observedAt: 1711111111,
            closedAt: 1711111111,
            suspect: true,
            reason: 'privacy observation reason',
            provenance: provenance,
          ),
        ],
        observationTotal: 3,
        metricSamples: [
          MetricSampleView(
            profileId: 'profile',
            matchKind: 'DOMAIN-SUFFIX',
            matchValue: 'metric.privacy.example.test',
            path: sensitivePath,
            success: true,
            latencyMs: 88,
            throughputBps: 8192,
            transferBytes: 16384,
            failureReason: '',
            recordedAt: 1711111122,
            provenance: provenance,
          ),
        ],
        metricSampleTotal: 2,
        changeHistory: [
          RuntimeChangeView(
            id: 'privacy-change-id',
            profileId: 'profile',
            kind: 'rule_overlay',
            action: 'update',
            targetId: 'privacy-target-id',
            matchKind: 'DOMAIN',
            matchValue: 'change.privacy.example.test',
            selectedPath: routeName,
            summary: 'privacy change summary',
            rollbackAction: 'restore_rule',
            createdAt: 1711111133,
          ),
        ],
      ),
      pathProbeResult: PathProbeResultView(
        profileId: 'profile',
        url: probeUrl ??
            'https://probe-user:probe-pass@probe.example.test:8443/sensitive/path?token=private-query#private-fragment',
        expected: expected ?? '200-299',
        pathSource: 'available_paths',
        recordSamples: true,
        samplesRecorded: true,
        sampleCount: 1,
        sampleError: '',
        cacheUpdated: false,
        reloadRequested: false,
        pathCountTotal: 2,
        maxPaths: 2,
        pathsTruncated: true,
        results: [
          PathProbeItemView(
            path: sensitivePath,
            tag: routeName,
            ok: true,
            delayMs: 321,
            statusCode: 204,
            expected: expected ?? '200-299',
            error: '',
          ),
        ],
        provenance: provenance,
      ),
      smartRouting: true,
      compiledWarnings: const [],
      compiledRuntimeRules: [
        CompiledRuntimeRuleView(
          source: 'fixed_overlay',
          sourceId: 'privacy-rule-source-id',
          matchKind: 'DOMAIN-SUFFIX',
          matchValue: 'compiled.privacy.example.test',
          path: sensitivePath,
          reason: 'privacy compiled rule reason',
        ),
      ],
      notificationPermission: null,
    ),
  );
}

Map<String, String> _reportFields(String report) {
  return {
    for (final line in report.split('\n'))
      if (line.contains('='))
        line.substring(0, line.indexOf('=')):
            line.substring(line.indexOf('=') + 1),
  };
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

ProfileView profile() {
  return ProfileView(
    id: 'profile',
    sourceName: 'clash-meta-android.yaml',
    configHash: 'hash',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
  );
}

RuntimeConfigView runtimeConfig({
  String probeExpected = 'auto',
  List<RuleOverlayView> ruleOverlays = const [],
  List<DecisionCacheView> decisionCache = const [],
  List<RuntimeObservationView> observations = const [],
  int? observationTotal,
  List<MetricSampleView> metricSamples = const [],
  int? metricSampleTotal,
  List<RuntimeChangeView> changeHistory = const [],
}) {
  final paths = [
    path(type: 'direct', name: ''),
    path(type: 'selector', name: 'Proxy'),
  ];
  return RuntimeConfigView(
    profileId: 'profile',
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: true,
      candidatePaths: paths,
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: probeExpected,
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: paths,
    ruleOverlays: ruleOverlays,
    decisionCache: decisionCache,
    observations: observations,
    observationTotal: observationTotal ?? observations.length,
    metricSamples: metricSamples,
    metricSampleTotal: metricSampleTotal ?? metricSamples.length,
    changeHistory: changeHistory,
  );
}

RuntimeObservationView observation({
  String state = 'closed',
  String host = 'example.com',
  String destination = '93.184.216.34:443',
  String outbound = 'DIRECT',
  bool suspect = false,
  String reason = '',
  int observedAt = 0,
  int? uploadBytes,
  int? downloadBytes,
  RuntimeEvidenceProvenanceView? provenance,
}) {
  return RuntimeObservationView(
    state: state,
    host: host,
    destination: destination,
    rule: '',
    outbound: outbound,
    outboundType: outbound == 'DIRECT' ? 'direct' : 'selector',
    chain: [outbound],
    uploadBytes: uploadBytes ?? (suspect ? 179 : 1024),
    downloadBytes: downloadBytes ?? (suspect ? 0 : 2048),
    createdAt: observedAt > 0 ? observedAt - 4 : 0,
    observedAt: observedAt,
    closedAt: state == 'closed' ? observedAt : 0,
    suspect: suspect,
    reason: reason,
    provenance: provenance,
  );
}

TunnelArtifactIdentityView _artifact(int generation) =>
    TunnelArtifactIdentityView(
      configSha256: _tunnelArtifactSha256,
      sourceStateVersion: _version(generation),
      smartRouting: true,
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

PathProbeResultView pathProbeResult() {
  return PathProbeResultView(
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
        ok: true,
        delayMs: 260,
        statusCode: 200,
        expected: '200-599',
        error: '',
      ),
    ],
  );
}

PathRefView path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}

TunnelStatusView status({
  TunnelArtifactApplyView artifactApply =
      const TunnelArtifactApplyView.notRequired(),
  HostStateVersionView? hostStateVersion,
  TunnelSessionCursorView? tunnelSession,
  CorruptTunnelSnapshotView? corruptSnapshot,
  int? activeSince,
  TunnelLifecycleStateView lifecycleState = TunnelLifecycleStateView.running,
  String? profileId = 'profile',
  String controlEndpointHost = '127.0.0.1',
  RuntimeMonitorStatusView? runtimeMonitor,
}) {
  final runtimeActive = lifecycleState == TunnelLifecycleStateView.running;
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: lifecycleState,
      session: tunnelSession != null
          ? TunnelSessionIdentityView.session(tunnelSession)
          : corruptSnapshot != null
              ? TunnelSessionIdentityView.corrupt(corruptSnapshot)
              : const TunnelSessionIdentityView.absent(),
      hostStateVersion: hostStateVersion,
      artifactApply: artifactApply,
      profileId: profileId,
    ),
    runtime: TunnelRuntimeView(
      transition: const TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
      hostRuntimeActive: runtimeActive,
      ingressActive: runtimeActive,
      controlEndpointActive: runtimeActive,
      controlEndpoint: TunnelControlEndpointView(
        host: controlEndpointHost,
        port: 39100,
      ),
      monitor: runtimeMonitor ??
          const RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected,
          ),
      activeSince: activeSince,
    ),
  );
}

HostDiagnosticsView hostDiagnostics({
  PointerInputDiagnosticsView? nativeInput,
  PointerInputDiagnosticsView? previousNativeInput,
  AndroidMainLooperDiagnosticsView? mainLooper,
  List<AndroidApplicationExitInfoView> applicationExits = const [],
  List<HostDiagnosticCollectionIssueView> collectionIssues = const [],
  UiTelemetryOwnerDiagnosticsView? telemetryOwner,
  AndroidVpnDataPlaneDiagnosticsView? vpnDataPlane,
  UiHostDiagnosticsView? ui,
}) {
  return HostDiagnosticsView(
    observedAt: 1783323377000,
    ui: ui ??
        UiHostDiagnosticsView(
          currentSession: const UiSessionDiagnosticsView(
            heartbeatCount: 3,
            maxForegroundGapMs: 1000,
          ),
          telemetryOwner: telemetryOwner,
        ),
    platform: AndroidHostDiagnosticsView(
      nativeInput: nativeInput,
      previousNativeInput: previousNativeInput,
      mainLooper: mainLooper,
      recentApplicationExits: applicationExits,
      vpnDataPlane: vpnDataPlane,
    ),
    collectionIssues: collectionIssues,
  );
}
