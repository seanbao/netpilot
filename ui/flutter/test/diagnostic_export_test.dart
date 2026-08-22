import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_export.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';
import 'package:netpilot/diagnostics/startup_self_test_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

import 'support/runtime_evidence_fixtures.dart';

void main() {
  test('diagnosticExportFileName uses stable timestamp padding', () {
    expect(
      diagnosticExportFileName(DateTime(2026, 7, 3, 4, 5, 6)),
      'netpilot-diagnostics-20260703-040506.txt',
    );
  });

  test('buildDiagnosticExportText appends timing and redacted error markers',
      () {
    final text = buildDiagnosticExportText(
      report: 'NetPilot diagnostics',
      capture: _capture(
        hostDiagnosticsRefreshError: 'host\nfailed',
        evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      ),
      runtimeRefreshMs: 12,
      runtimeRefreshError: 'first\nsecond\t third',
      textGenerationMs: 3,
    );

    expect(text, contains('NetPilot diagnostics'));
    expect(text, contains('diagnostics_runtime_refresh_ms=12'));
    expect(
      text,
      contains('diagnostics_runtime_refresh_error=<redacted-free-text>'),
    );
    expect(
      text,
      contains(
        'diagnostics_export_request_evidence_level='
        'full_connection_evidence',
      ),
    );
    expect(
      text,
      contains(
        'diagnostics_capture_model=multi_authority_version_vector_v1',
      ),
    );
    expect(text, contains('diagnostics_global_atomic=false'));
    expect(text, contains('diagnostics_host_authority_bracketed=true'));
    expect(
      text,
      contains('diagnostics_host_refresh_error=<redacted-free-text>'),
    );
    expect(
      text,
      contains('diagnostics_host_internal_snapshot_atomicity=false'),
    );
    expect(text, contains('diagnostics_host_exact_session_ref_bound=false'));
    expect(text, contains('diagnostics_text_generation_ms=3'));
  });

  test('summary export suppresses raw refresh errors', () {
    const sentinel = 'private.example.test/profile-source.yaml';
    final text = buildDiagnosticExportText(
      report: 'NetPilot diagnostics',
      capture: _capture(
        hostDiagnosticsRefreshError: 'host failed for $sentinel',
      ),
      runtimeRefreshMs: 12,
      runtimeRefreshError: 'runtime failed for $sentinel',
      textGenerationMs: 3,
    );

    expect(text, contains('diagnostics_host_refresh_error_present=true'));
    expect(text, contains('diagnostics_runtime_refresh_error_present=true'));
    expect(text, isNot(contains('diagnostics_host_refresh_error=')));
    expect(text, isNot(contains('diagnostics_runtime_refresh_error=')));
    expect(text, isNot(contains(sentinel)));
  });

  test('full export never copies free-form refresh errors', () {
    final opaqueToken = List.filled(64, 'a').join();
    final text = buildDiagnosticExportText(
      report: 'NetPilot diagnostics',
      capture: _capture(
        hostDiagnosticsRefreshError:
            'host https://user:pass@example.test/path?token=query#fragment',
        evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      ),
      runtimeRefreshMs: 12,
      runtimeRefreshError: 'runtime session=$opaqueToken token=private',
      textGenerationMs: 3,
    );

    expect(
      text,
      contains(
        'diagnostics_host_refresh_error=<redacted-free-text>',
      ),
    );
    expect(
      text,
      contains(
        'diagnostics_runtime_refresh_error=<redacted-free-text>',
      ),
    );
    for (final secret in const [
      'user',
      'pass',
      'token=query',
      'fragment',
      'private',
    ]) {
      expect(text, isNot(contains(secret)));
    }
    expect(text, isNot(contains(opaqueToken)));
  });

  test('policy, limits, locale, and clock share one capture-owned context', () {
    final requestContext = DiagnosticExportRequestContextV1(
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      maxObservations: 23,
      maxMetricSamples: 29,
    );
    final capture = _capture(
      hostDiagnosticsRefreshError: 'host failed',
      requestContext: requestContext,
    );

    expect(capture.requestContext, same(requestContext));
    expect(
      capture.reportRenderContext.evidenceLevel,
      DiagnosticExportEvidenceLevel.fullConnectionEvidence,
    );
    expect(capture.reportRenderContext.runtimeObservationExportLimit, 23);
    expect(capture.reportRenderContext.runtimeMetricSampleExportLimit, 29);
    expect(capture.reportRenderContext.languageTag, capture.reportLanguageTag);
    expect(
      capture.reportRenderContext.generatedAtUnixMs,
      capture.captureVector.captureCompletedUnixMs,
    );

    final text = buildDiagnosticExportText(
      report: 'NetPilot diagnostics',
      capture: capture,
      runtimeRefreshMs: 12,
      runtimeRefreshError: 'runtime failed',
      textGenerationMs: 3,
    );
    expect(
      text,
      contains('diagnostics_host_refresh_error=<redacted-free-text>'),
    );
    expect(
      text,
      contains('diagnostics_runtime_refresh_error=<redacted-free-text>'),
    );
    expect(
      text,
      contains(
        'diagnostics_export_request_evidence_level='
        'full_connection_evidence',
      ),
    );
    expect(
      text,
      contains('diagnostics_export_request_observation_limit=23'),
    );
    expect(
      text,
      contains('diagnostics_export_request_metric_sample_limit=29'),
    );
  });

  test('diagnostic export request context rejects negative limits', () {
    expect(
      () => DiagnosticExportRequestContextV1(
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        maxObservations: -1,
        maxMetricSamples: 1,
      ),
      throwsFormatException,
    );
    expect(
      () => DiagnosticExportRequestContextV1(
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        maxObservations: 1,
        maxMetricSamples: -1,
      ),
      throwsFormatException,
    );
  });

  test('stable Host BCP 47 tag matches the rendered report language', () async {
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      loadUiPreferences: () async => _preferences(
        generation: 1,
        smartRouting: true,
        language: 'en-US',
      ),
      buildReport: (capture) {
        final context = capture.reportRenderContext;
        return 'body_language=${context.strings.language.code}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(bundle.capture.reportLanguageTag, 'en');
    expect(bundle.capture.reportRenderContext.languageTag, 'en');
    expect(bundle.text, contains('body_language=en'));
    expect(bundle.text, contains('diagnostics_report_language_tag=en'));
  });

  test('stable local captures never become one global atomic cut', () async {
    final observedTimes = [
      DateTime.fromMillisecondsSinceEpoch(1000),
      DateTime.fromMillisecondsSinceEpoch(1010),
    ];
    var clockReads = 0;
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      buildReport: (_) => 'stable local capture',
      maxObservations: 200,
      maxMetricSamples: 100,
      captureClock: () => observedTimes[clockReads++],
    );

    final vector = bundle.capture.captureVector;
    expect(vector.captureStartedUnixMs, 1000);
    expect(vector.captureCompletedUnixMs, 1010);
    expect(
      bundle.capture.requestContext.evidenceLevel,
      DiagnosticExportEvidenceLevel.summary,
    );
    expect(bundle.capture.requestContext.maxObservations, 200);
    expect(bundle.capture.requestContext.maxMetricSamples, 100);
    expect(
      bundle.capture.reportRenderContext.generatedAtUnixMs,
      vector.captureCompletedUnixMs,
    );
    expect(bundle.capture.reportRenderContext.languageTag, 'en');
    expect(
      vector.captureStartedUnixMs,
      lessThanOrEqualTo(vector.captureCompletedUnixMs),
    );
    expect(vector.host.durableStable, isTrue);
    expect(vector.op218.dataPlaneLocalAtomic, isTrue);
    expect(vector.op218.exactSessionBound, isTrue);
    expect(vector.op218.partial, isFalse);
    expect(
        vector.core.op110.status, DiagnosticCoreOperationStatusV1.notRequested);
    expect(vector.captureComplete, isTrue);
    expect(vector.globalAtomic, isFalse);
    expect(
      bundle.text,
      contains(
          'diagnostics_capture_time_semantics=observational_interval_only'),
    );
    expect(bundle.text, contains('diagnostics_capture_complete=true'));
    expect(
      bundle.text,
      contains('diagnostics_flutter_context_scope=cached_unversioned'),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_context_member_of_atomic_cut=false'),
    );
    expect(
      bundle.text,
      contains('diagnostics_core_op110_status=not_requested'),
    );
    expect(
      bundle.text,
      isNot(contains('immutable_authority_bracket_v1')),
    );
  });

  test('capture completeness is derived from every requested partition', () {
    final status = _status();
    final host = DiagnosticHostAuthorityVectorV1(
      beforeStateVersion: status.lifecycle.hostStateVersion!,
      afterStateVersion: status.lifecycle.hostStateVersion!,
      durableStable: true,
    );
    const unavailableOp218 = DiagnosticOp218CaptureVectorV1(
      available: false,
      partial: false,
      collectionIssueCount: 0,
      collectionCompletedUnixMs: null,
      dataPlaneAvailable: false,
      dataPlaneLocalAtomic: false,
      exactSessionBound: false,
    );
    const completeOp218 = DiagnosticOp218CaptureVectorV1(
      available: true,
      partial: false,
      collectionIssueCount: 0,
      collectionCompletedUnixMs: 1000,
      dataPlaneAvailable: false,
      dataPlaneLocalAtomic: false,
      exactSessionBound: false,
    );
    const notRequested = DiagnosticCoreOperationCaptureV1.notRequested();

    final unavailableHostPartition = DiagnosticCaptureVectorV1(
      captureStartedUnixMs: 1000,
      captureCompletedUnixMs: 1001,
      host: host,
      op218: unavailableOp218,
      core: const DiagnosticCoreCaptureVectorV1(
        op110: notRequested,
        op130: notRequested,
        op127: notRequested,
        op128: notRequested,
        op129: notRequested,
      ),
      flutterContext: const DiagnosticFlutterContextCaptureV1(),
      degradedReasons: const [],
    );
    final unavailableCorePartition = DiagnosticCaptureVectorV1(
      captureStartedUnixMs: 1000,
      captureCompletedUnixMs: 1001,
      host: host,
      op218: completeOp218,
      core: const DiagnosticCoreCaptureVectorV1(
        op110: DiagnosticCoreOperationCaptureV1.unavailable(),
        op130: notRequested,
        op127: notRequested,
        op128: notRequested,
        op129: notRequested,
      ),
      flutterContext: const DiagnosticFlutterContextCaptureV1(),
      degradedReasons: const [],
    );
    final unavailableFlutterPartition = DiagnosticCaptureVectorV1(
      captureStartedUnixMs: 1000,
      captureCompletedUnixMs: 1001,
      host: host,
      op218: completeOp218,
      core: const DiagnosticCoreCaptureVectorV1(
        op110: notRequested,
        op130: notRequested,
        op127: notRequested,
        op128: notRequested,
        op129: notRequested,
      ),
      flutterContext: const DiagnosticFlutterContextCaptureV1(
        profileBinding:
            DiagnosticFlutterProfileBindingV1.hostProfileWithoutSelection,
      ),
      degradedReasons: const [],
    );

    expect(unavailableHostPartition.captureComplete, isFalse);
    expect(unavailableCorePartition.captureComplete, isFalse);
    expect(unavailableFlutterPartition.captureComplete, isFalse);
  });

  test(
      'capture completeness requires one Core version across available streams',
      () {
    final status = _status();
    final detail = DiagnosticProfileDetailSnapshotV1.fromDetail(
      ProfileDetailView(
        profile: _profileView('profile-a'),
        updatedAt: 7,
        stateVersion: _version(7),
      ),
    );
    final host = DiagnosticHostAuthorityVectorV1(
      beforeStateVersion: status.lifecycle.hostStateVersion!,
      afterStateVersion: status.lifecycle.hostStateVersion!,
      durableStable: true,
    );
    const op218 = DiagnosticOp218CaptureVectorV1(
      available: true,
      partial: false,
      collectionIssueCount: 0,
      collectionCompletedUnixMs: 1000,
      dataPlaneAvailable: false,
      dataPlaneLocalAtomic: false,
      exactSessionBound: false,
    );
    const notRequested = DiagnosticCoreOperationCaptureV1.notRequested();

    DiagnosticCaptureVectorV1 capture(
      CoreStateVersionView op130Version, {
      CoreStateVersionView? observationVersion,
    }) =>
        DiagnosticCaptureVectorV1(
          captureStartedUnixMs: 1000,
          captureCompletedUnixMs: 1001,
          host: host,
          op218: op218,
          core: DiagnosticCoreCaptureVectorV1(
            op110: DiagnosticCoreOperationCaptureV1.available(
              stateVersion: _version(7),
              coverage: DiagnosticCoreCoverageV1.boundedProfileWindow,
              complete: true,
              drainComplete: false,
              retentionSaturationKnown: false,
              retentionSaturated: false,
            ),
            op130: DiagnosticCoreOperationCaptureV1.available(
              stateVersion: op130Version,
              coverage: DiagnosticCoreCoverageV1.exactProfileDetail,
              complete: true,
              drainComplete: false,
              retentionSaturationKnown: false,
              retentionSaturated: false,
            ),
            op127: observationVersion == null
                ? notRequested
                : DiagnosticCoreOperationCaptureV1.available(
                    stateVersion: observationVersion,
                    coverage: DiagnosticCoreCoverageV1.exactOwnerSnapshot,
                    complete: true,
                    drainComplete: true,
                    retentionSaturationKnown: true,
                    retentionSaturated: false,
                  ),
            op128: notRequested,
            op129: notRequested,
          ),
          flutterContext: DiagnosticFlutterContextCaptureV1(
            profileBinding:
                DiagnosticFlutterProfileBindingV1.selectedProfileWithoutHost,
            profileDetailBinding:
                DiagnosticFlutterProfileDetailBindingV1.exactCoreState,
            profileDetail: detail,
          ),
          degradedReasons: const [],
        );

    expect(capture(_version(7)).captureComplete, isTrue);
    expect(capture(_version(8)).captureComplete, isFalse);
    final independent = capture(_version(7), observationVersion: _version(8));
    expect(independent.core.hasIndependentSnapshotVersions, isTrue);
    expect(independent.degradedReasons, isEmpty);
    expect(independent.captureComplete, isFalse);
    expect(independent.globalAtomic, isFalse);
  });

  test('active Host profile without Flutter selection is explicitly incomplete',
      () async {
    final session = _session();
    final status = _status(
      session: session,
      profileId: 'profile-a',
      artifact: _artifact(),
    );
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => _hostDiagnostics(
        bindingSession: session,
      ),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      buildReport: (_) => 'missing Flutter profile',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(
      vector.flutterContext.profileBinding,
      DiagnosticFlutterProfileBindingV1.hostProfileWithoutSelection,
    );
    expect(vector.flutterContext.complete, isFalse);
    expect(vector.captureComplete, isFalse);
    expect(
      vector.degradedReasons,
      contains('flutter_profile_context_unavailable'),
    );
    expect(
      bundle.text,
      contains(
        'diagnostics_flutter_profile_binding='
        'host_profile_without_selection',
      ),
    );
  });

  test('rejects a cached Flutter profile from another durable Host profile',
      () async {
    final session = _session();
    final status = _status(
      session: session,
      profileId: 'profile-a',
      artifact: _artifact(),
    );
    var runtimeRead = false;

    await expectLater(
      buildDiagnosticExportBundle(
        profile: _profile('profile-b'),
        loadTunnelStatus: () async => status,
        loadHostDiagnostics: () async => _hostDiagnostics(
          bindingSession: session,
        ),
        loadRuntimeConfig: (
          profileId, {
          required maxObservations,
          required maxMetricSamples,
        }) async {
          runtimeRead = true;
          return _runtimeConfig('wrong-profile', profileId: profileId);
        },
        buildReport: (_) => 'must not build',
        maxObservations: 200,
        maxMetricSamples: 100,
      ),
      throwsA(
        isA<DiagnosticExportSnapshotException>().having(
          (error) => error.message,
          'message',
          contains('Flutter profile does not match durable Host profile'),
        ),
      ),
    );
    expect(runtimeRead, isFalse);
  });

  test('report consumes only fresh OP130 detail at the exact OP110 Core state',
      () async {
    const contentSha256 =
        'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
    final profile = _profile(
      'profile-a',
      contentSha256: contentSha256,
    );
    String? requestedProfileId;
    String? requestedContentSha256;
    CoreStateVersionView? requestedMinimum;
    ProfileView? reportProfile;

    final bundle = await buildDiagnosticExportBundle(
      profile: profile,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig(
        'balanced',
        profileId: profileId,
        generation: 7,
      ),
      loadProfileDetail: (
        profileId, {
        required expectedContentSha256,
        required minimumStateVersion,
      }) async {
        requestedProfileId = profileId;
        requestedContentSha256 = expectedContentSha256;
        requestedMinimum = minimumStateVersion;
        return ProfileDetailView(
          profile: ProfileView(
            id: profileId,
            sourceName: 'fresh-profile.yaml',
            configHash: 'fresh-config-hash',
            engine: 'mihomo',
            nodes: [
              NodeView(
                displayName: 'fresh-node',
                type: 'direct',
                endpointHash: 'fresh-endpoint',
              ),
            ],
            proxyGroups: const [],
            rules: const [],
            warnings: const ['fresh warning'],
            contentSizeBytes: 128,
            contentSha256: expectedContentSha256,
          ),
          updatedAt: 7,
          stateVersion: minimumStateVersion,
        );
      },
      buildReport: (capture) {
        reportProfile = capture.profileSnapshot;
        return 'profile_source=${capture.profileSnapshot?.sourceName ?? 'none'}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(requestedProfileId, 'profile-a');
    expect(requestedContentSha256, contentSha256);
    expect(requestedMinimum, _version(7));
    expect(reportProfile?.sourceName, 'fresh-profile.yaml');
    expect(reportProfile?.nodes.single.displayName, 'fresh-node');
    expect(
      bundle.capture.captureVector.flutterContext.profileDetailBinding,
      DiagnosticFlutterProfileDetailBindingV1.exactCoreState,
    );
    final op130 = bundle.capture.captureVector.core.op130;
    expect(op130.status, DiagnosticCoreOperationStatusV1.available);
    expect(op130.stateVersion, _version(7));
    expect(op130.coverage, DiagnosticCoreCoverageV1.exactProfileDetail);
    expect(op130.complete, isTrue);
    expect(op130.drainComplete, isFalse);
    expect(op130.retentionSaturationKnown, isFalse);
    expect(bundle.capture.profileSnapshot, isNotNull);
    expect(
      bundle.text,
      contains('diagnostics_flutter_profile_detail_binding=exact_core_state'),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_profile_detail_included=true'),
    );
    expect(bundle.text, contains('diagnostics_core_op130_status=available'));
    expect(
      bundle.text,
      contains('diagnostics_core_op130_coverage=exact_profile_detail'),
    );
    expect(
        bundle.text, contains('diagnostics_core_op130_drain_complete=false'));
  });

  test('Core version drift strips profile detail instead of using UI cache',
      () async {
    const contentSha256 =
        'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
    ProfileView? reportProfile;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(
        'profile-a',
        contentSha256: contentSha256,
      ),
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig(
        'balanced',
        profileId: profileId,
        generation: 7,
      ),
      loadProfileDetail: (
        profileId, {
        required expectedContentSha256,
        required minimumStateVersion,
      }) async =>
          ProfileDetailView(
        profile: _profileView(
          profileId,
          contentSha256: expectedContentSha256,
        ),
        updatedAt: 8,
        stateVersion: _version(8),
      ),
      buildReport: (capture) {
        reportProfile = capture.profileSnapshot;
        return 'profile=${capture.profileSnapshot?.sourceName ?? 'none'}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(reportProfile, isNull);
    expect(bundle.capture.profileSnapshot, isNull);
    expect(
      bundle.capture.captureVector.flutterContext.profileDetailBinding,
      DiagnosticFlutterProfileDetailBindingV1.coreStateMismatch,
    );
    expect(
      bundle.capture.captureVector.degradedReasons,
      contains('flutter_profile_detail_context_unavailable'),
    );
    expect(
      bundle.capture.captureVector.degradedReasons,
      contains('core_op130_unavailable'),
    );
    expect(
      bundle.capture.captureVector.core.op130.status,
      DiagnosticCoreOperationStatusV1.unavailable,
    );
    expect(bundle.capture.captureVector.captureComplete, isFalse);
    expect(bundle.text, contains('profile=none'));
    expect(bundle.text, isNot(contains('profile-a.yaml')));
    expect(
      bundle.text,
      contains(
        'diagnostics_flutter_profile_detail_binding=core_state_mismatch',
      ),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_profile_detail_included=false'),
    );
  });

  test('failed OP130 read strips profile detail without a cached fallback',
      () async {
    final bundle = await buildDiagnosticExportBundle(
      profile: _profile('profile-a'),
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      loadProfileDetail: (
        profileId, {
        required expectedContentSha256,
        required minimumStateVersion,
      }) async {
        throw StateError('profile detail unavailable');
      },
      buildReport: (capture) =>
          'profile=${capture.profileSnapshot?.sourceName ?? 'none'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(bundle.capture.profileSnapshot, isNull);
    expect(
      bundle.capture.captureVector.flutterContext.profileDetailBinding,
      DiagnosticFlutterProfileDetailBindingV1.unavailable,
    );
    expect(bundle.text, contains('profile=none'));
    expect(bundle.text, isNot(contains('profile-a.yaml')));
    expect(
      bundle.capture.captureVector.degradedReasons,
      contains('flutter_profile_detail_context_unavailable'),
    );
    expect(
      bundle.capture.captureVector.degradedReasons,
      contains('core_op130_unavailable'),
    );
    expect(
      bundle.capture.captureVector.core.op130.status,
      DiagnosticCoreOperationStatusV1.unavailable,
    );
  });

  test('includes a cached path probe only for the exact runtime owner',
      () async {
    final owner = runtimeEvidenceOwnerFixture();
    final status = runningTunnelStatusFixtureForOwner(owner);
    final pathProbe = pathProbeResultFixtureForOwner(owner);
    PathProbeResultView? reportPathProbe;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(owner.profileId),
      pathProbe: DiagnosticFlutterPathProbeCandidateV1.fromResult(pathProbe),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => _hostDiagnostics(
        bindingSession: owner.session,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      loadRuntimeObservationSnapshot: (
        value, {
        required minimumStateVersion,
      }) async =>
          _observationSnapshot(
        owner,
        minimumStateVersion,
        observations: const [],
        sourceTotal: 0,
      ),
      loadRuntimeMetricSampleSnapshot: _emptyMetricSnapshot,
      buildReport: (capture) {
        reportPathProbe = capture.pathProbeResultSnapshot;
        return 'path_probe_url=${capture.pathProbeResultSnapshot?.url}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final flutterContext = bundle.capture.captureVector.flutterContext;
    expect(
      flutterContext.pathProbeBinding,
      DiagnosticFlutterPathProbeBindingV1.exactRuntimeOwner,
    );
    expect(reportPathProbe, same(pathProbe));
    expect(
      flutterContext.pathProbeResult,
      same(pathProbe),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_path_probe_binding=exact_runtime_owner'),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_path_probe_included=true'),
    );
    expect(
      bundle.capture.captureVector.degradedReasons,
      isNot(contains('flutter_path_probe_context_unavailable')),
    );
  });

  test('discards a cached path probe from another runtime owner', () async {
    final currentOwner = runtimeEvidenceOwnerFixture();
    final staleOwner = runtimeEvidenceOwnerFixture(
      artifactSha256:
          'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
    );
    final status = runningTunnelStatusFixtureForOwner(currentOwner);
    const sentinel = 'stale-probe.example';

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(currentOwner.profileId),
      pathProbe: DiagnosticFlutterPathProbeCandidateV1.fromResult(
        pathProbeResultFixtureForOwner(
          staleOwner,
          url: 'https://$sentinel/check',
        ),
      ),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => _hostDiagnostics(
        bindingSession: currentOwner.session,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      buildReport: (capture) =>
          'path_probe_url=${capture.pathProbeResultSnapshot?.url ?? 'none'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(
      vector.flutterContext.pathProbeBinding,
      DiagnosticFlutterPathProbeBindingV1.ownerMismatch,
    );
    expect(bundle.capture.pathProbeResultSnapshot, isNull);
    expect(vector.flutterContext.complete, isFalse);
    expect(vector.captureComplete, isFalse);
    expect(
      vector.degradedReasons,
      contains('flutter_path_probe_context_unavailable'),
    );
    expect(
      vector.degradedReasons,
      isNot(contains('flutter_profile_context_unavailable')),
    );
    expect(bundle.text, contains('path_probe_url=none'));
    expect(bundle.text, isNot(contains(sentinel)));
    expect(
      bundle.text,
      contains('diagnostics_flutter_path_probe_binding=owner_mismatch'),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_path_probe_included=false'),
    );
  });

  test('includes startup self-test only for the exact bracketed runtime owner',
      () async {
    final runtimeOwner = runtimeEvidenceOwnerFixture();
    final status = runningTunnelStatusFixtureForOwner(runtimeOwner);
    DiagnosticStartupSelfTestSnapshotV1? reportStartupSelfTest;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(runtimeOwner.profileId),
      startupSelfTest: _startupSelfTestCandidate(
        runtimeOwner,
        outcome: StartupSelfTestOutcome.succeeded,
      ),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => _hostDiagnostics(
        bindingSession: runtimeOwner.session,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      buildReport: (capture) {
        reportStartupSelfTest = capture.startupSelfTestSnapshot;
        return 'startup_self_test='
            '${capture.startupSelfTestSnapshot?.outcome.name ?? 'none'}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final flutterContext = bundle.capture.captureVector.flutterContext;
    expect(
      flutterContext.startupSelfTestBinding,
      DiagnosticFlutterStartupSelfTestBindingV1.exactRuntimeOwner,
    );
    expect(reportStartupSelfTest?.outcome, StartupSelfTestOutcome.succeeded);
    expect(reportStartupSelfTest?.owner.runtimeOwner, runtimeOwner);
    expect(bundle.capture.startupSelfTestSnapshot, same(reportStartupSelfTest));
    expect(
      bundle.text,
      contains(
        'diagnostics_flutter_startup_self_test_binding=exact_runtime_owner',
      ),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_startup_self_test_included=true'),
    );
    expect(
      bundle.capture.captureVector.degradedReasons,
      isNot(contains('flutter_startup_self_test_context_unavailable')),
    );
  });

  test('treats not-run startup state as complete without exporting an outcome',
      () async {
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      startupSelfTest: const DiagnosticFlutterStartupSelfTestCandidateV1(
        outcome: StartupSelfTestOutcome.notRun,
        error: '',
        attemptCount: 0,
        owner: null,
      ),
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      buildReport: (capture) =>
          'startup_self_test=${capture.startupSelfTestSnapshot?.outcome.name ?? 'none'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(
      vector.flutterContext.startupSelfTestBinding,
      DiagnosticFlutterStartupSelfTestBindingV1.notRun,
    );
    expect(bundle.capture.startupSelfTestSnapshot, isNull);
    expect(vector.flutterContext.startupSelfTestComplete, isTrue);
    expect(vector.captureComplete, isTrue);
    expect(
      vector.degradedReasons,
      isNot(contains('flutter_startup_self_test_context_unavailable')),
    );
    expect(bundle.text, contains('startup_self_test=none'));
    expect(
      bundle.text,
      contains('diagnostics_flutter_startup_self_test_binding=not_run'),
    );
  });

  test('strips startup self-test from a replaced runtime owner', () async {
    final currentOwner = runtimeEvidenceOwnerFixture(
      sessionRevision: 2,
      sessionUpdatedAt: 200,
    );
    final staleOwner = runtimeEvidenceOwnerFixture(
      sessionRevision: 1,
      sessionUpdatedAt: 100,
    );
    final status = runningTunnelStatusFixtureForOwner(currentOwner);
    const sentinel = 'stale startup self-test failure';

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(currentOwner.profileId),
      startupSelfTest: _startupSelfTestCandidate(
        staleOwner,
        outcome: StartupSelfTestOutcome.failed,
        error: sentinel,
      ),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => _hostDiagnostics(
        bindingSession: currentOwner.session,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      buildReport: (capture) =>
          'startup_self_test=${capture.startupSelfTestSnapshot?.outcome.name ?? 'none'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(
      vector.flutterContext.startupSelfTestBinding,
      DiagnosticFlutterStartupSelfTestBindingV1.ownerMismatch,
    );
    expect(bundle.capture.startupSelfTestSnapshot, isNull);
    expect(
      vector.degradedReasons,
      contains('flutter_startup_self_test_context_unavailable'),
    );
    expect(bundle.text, contains('startup_self_test=none'));
    expect(bundle.text, isNot(contains(sentinel)));
    expect(
      bundle.text,
      contains(
        'diagnostics_flutter_startup_self_test_binding=owner_mismatch',
      ),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_startup_self_test_included=false'),
    );
  });

  test('strips startup self-test when the command port changes in the bracket',
      () async {
    final runtimeOwner = runtimeEvidenceOwnerFixture();
    final statuses = [
      runningTunnelStatusFixtureForOwner(runtimeOwner, controlPort: 39100),
      runningTunnelStatusFixtureForOwner(runtimeOwner, controlPort: 39101),
    ];
    var statusReads = 0;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(runtimeOwner.profileId),
      startupSelfTest: _startupSelfTestCandidate(
        runtimeOwner,
        outcome: StartupSelfTestOutcome.succeeded,
      ),
      loadTunnelStatus: () async => statuses[statusReads++],
      loadHostDiagnostics: () async => _hostDiagnostics(
        bindingSession: runtimeOwner.session,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      buildReport: (capture) =>
          'startup_self_test=${capture.startupSelfTestSnapshot?.outcome.name ?? 'none'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(statusReads, 2);
    expect(
      bundle.capture.captureVector.flutterContext.startupSelfTestBinding,
      DiagnosticFlutterStartupSelfTestBindingV1.ownerMismatch,
    );
    expect(bundle.capture.startupSelfTestSnapshot, isNull);
    expect(
      bundle.capture.captureVector.degradedReasons,
      contains('flutter_startup_self_test_context_unavailable'),
    );
  });

  test('strips a non-empty startup outcome without owner provenance', () async {
    final runtimeOwner = runtimeEvidenceOwnerFixture();
    final status = runningTunnelStatusFixtureForOwner(runtimeOwner);
    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(runtimeOwner.profileId),
      startupSelfTest: const DiagnosticFlutterStartupSelfTestCandidateV1(
        outcome: StartupSelfTestOutcome.failed,
        error: 'missing owner',
        attemptCount: 1,
        owner: null,
      ),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => _hostDiagnostics(
        bindingSession: runtimeOwner.session,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      buildReport: (capture) =>
          'startup_self_test=${capture.startupSelfTestSnapshot?.outcome.name ?? 'none'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(
      bundle.capture.captureVector.flutterContext.startupSelfTestBinding,
      DiagnosticFlutterStartupSelfTestBindingV1.provenanceUnavailable,
    );
    expect(bundle.capture.startupSelfTestSnapshot, isNull);
    expect(
      bundle.capture.captureVector.degradedReasons,
      contains('flutter_startup_self_test_context_unavailable'),
    );
  });

  test(
      'includes compiled preview only for its exact bound draft and Core state',
      () async {
    final candidate = _compiledPreviewCandidate();
    DiagnosticCompiledPreviewSnapshotV1? reportPreview;
    final observedTimes = [
      DateTime.fromMillisecondsSinceEpoch(1000),
      DateTime.fromMillisecondsSinceEpoch(1500),
    ];
    var clockReads = 0;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(
        'profile-a',
        contentSha256: _compiledPreviewBaseContentSha256,
      ),
      compiledPreview: candidate,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      buildReport: (capture) {
        reportPreview = capture.compiledPreviewSnapshot;
        return 'compile_config_hash='
            '${capture.compiledPreviewSnapshot?.configHash ?? 'none'}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
      captureClock: () => observedTimes[clockReads++],
    );

    final flutterContext = bundle.capture.captureVector.flutterContext;
    expect(
      flutterContext.compiledPreviewBinding,
      DiagnosticFlutterCompiledPreviewBindingV1.exactBoundDraft,
    );
    expect(reportPreview?.configHash, _compiledPreviewConfigHash);
    expect(reportPreview?.warnings, ['compiled warning']);
    expect(bundle.capture.compiledPreviewSnapshot, same(reportPreview));
    expect(
      bundle.text,
      contains(
        'diagnostics_flutter_compiled_preview_binding=exact_bound_draft',
      ),
    );
    expect(
      bundle.text,
      contains('diagnostics_flutter_compiled_preview_included=true'),
    );
    expect(
      bundle.capture.captureVector.degradedReasons,
      isNot(contains('flutter_compiled_preview_context_unavailable')),
    );
  });

  test('strips compiled preview when its draft is detached', () async {
    final candidate = _compiledPreviewCandidate(
      baseProfileId: null,
      baseProfileContentSha256: null,
      editorProfileId: null,
      editorBaseContentSha256: null,
    );

    final bundle = await _compiledPreviewBundle(candidate);

    expect(
      bundle.capture.captureVector.flutterContext.compiledPreviewBinding,
      DiagnosticFlutterCompiledPreviewBindingV1.detachedDraft,
    );
    _expectCompiledPreviewStripped(bundle);
  });

  test('strips compiled preview after its exact Core state advances', () async {
    final bundle = await _compiledPreviewBundle(
      _compiledPreviewCandidate(),
      runtimeGeneration: 2,
    );

    expect(
      bundle.capture.captureVector.flutterContext.compiledPreviewBinding,
      DiagnosticFlutterCompiledPreviewBindingV1.coreStateMismatch,
    );
    _expectCompiledPreviewStripped(bundle);
  });

  test('strips compiled preview when the fresh Core snapshot is unavailable',
      () async {
    final bundle = await _compiledPreviewBundle(
      _compiledPreviewCandidate(),
      runtimeUnavailable: true,
    );

    expect(
      bundle.capture.captureVector.flutterContext.compiledPreviewBinding,
      DiagnosticFlutterCompiledPreviewBindingV1.coreStateUnavailable,
    );
    _expectCompiledPreviewStripped(bundle);
  });

  test('strips compiled preview after its saved profile base changes',
      () async {
    final bundle = await _compiledPreviewBundle(
      _compiledPreviewCandidate(),
      selectedBaseContentSha256:
          'sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
    );

    expect(
      bundle.capture.captureVector.flutterContext.compiledPreviewBinding,
      DiagnosticFlutterCompiledPreviewBindingV1.profileOwnerMismatch,
    );
    _expectCompiledPreviewStripped(bundle);
  });

  test('strips compiled preview after its decision-cache deadline', () async {
    final bundle = await _compiledPreviewBundle(
      _compiledPreviewCandidate(validUntilUnixSeconds: 1),
      captureStartedUnixMs: 1500,
      captureCompletedUnixMs: 2000,
    );

    expect(
      bundle.capture.captureVector.flutterContext.compiledPreviewBinding,
      DiagnosticFlutterCompiledPreviewBindingV1.expired,
    );
    _expectCompiledPreviewStripped(bundle);
  });

  test('strips compiled preview after the editor draft identity changes',
      () async {
    final bundle = await _compiledPreviewBundle(
      _compiledPreviewCandidate(
        editorContentSha256:
            'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
      ),
    );

    expect(
      bundle.capture.captureVector.flutterContext.compiledPreviewBinding,
      DiagnosticFlutterCompiledPreviewBindingV1.draftOwnerMismatch,
    );
    _expectCompiledPreviewStripped(bundle);
  });

  test(
      'admits only stable Host preferences and a fresh notification point read',
      () async {
    var preferenceReads = 0;
    DiagnosticHostPreferencesSnapshotV1? reportPreferences;
    DiagnosticNotificationPermissionSnapshotV1? reportPermission;

    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      loadUiPreferences: () async {
        preferenceReads += 1;
        return _preferences(generation: 7, smartRouting: false);
      },
      loadNotificationPermission: () async => NotificationPermissionView(
        granted: false,
        required: true,
        requested: true,
      ),
      buildReport: (capture) {
        reportPreferences = capture.hostPreferencesSnapshot;
        reportPermission = capture.notificationPermissionSnapshot;
        return 'smart_routing=${reportPreferences?.smartRouting}\n'
            'notification_granted=${reportPermission?.granted}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(preferenceReads, 2);
    expect(
      vector.host.preferencesBinding,
      DiagnosticHostPreferencesBindingV1.stableWithinHostBracket,
    );
    expect(
      vector.platformContext.notificationPermissionBinding,
      DiagnosticNotificationPermissionBindingV1.freshPointRead,
    );
    expect(reportPreferences?.generation, 7);
    expect(reportPreferences?.smartRouting, isFalse);
    expect(reportPermission?.granted, isFalse);
    expect(reportPermission?.required, isTrue);
    expect(
      bundle.capture.reportLanguageBinding,
      DiagnosticReportLanguageBindingV1.stableHostPreferences,
    );
    expect(bundle.capture.reportLanguageTag, 'en');
    expect(
      bundle.capture.reportGeneratedAtUnixMs,
      vector.captureCompletedUnixMs,
    );
    expect(
      DateTime.parse(bundle.capture.reportGeneratedAtIso)
          .millisecondsSinceEpoch,
      vector.captureCompletedUnixMs,
    );
    expect(
      bundle.capture.reportNowSeconds,
      vector.captureCompletedUnixMs ~/ 1000,
    );
    expect(vector.captureComplete, isTrue);
    expect(
      bundle.text,
      contains(
        'diagnostics_host_preferences_binding=stable_within_host_bracket',
      ),
    );
    expect(
      bundle.text,
      contains(
        'diagnostics_notification_permission_binding=fresh_point_read',
      ),
    );
    expect(
      bundle.text,
      contains(
        'diagnostics_report_language_binding=stable_host_preferences',
      ),
    );
    expect(bundle.text, contains('diagnostics_report_language_tag=en'));
    expect(
      bundle.text,
      contains(
        'diagnostics_report_clock_source=capture_completed_unix_ms',
      ),
    );
  });

  test('strips Host preferences that change inside the authority bracket',
      () async {
    var reads = 0;
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      loadUiPreferences: () async {
        reads += 1;
        return _preferences(
          generation: reads,
          smartRouting: reads == 1,
        );
      },
      buildReport: (capture) =>
          'smart_routing=${capture.hostPreferencesSnapshot?.smartRouting ?? 'unavailable'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(
      vector.host.preferencesBinding,
      DiagnosticHostPreferencesBindingV1.changedDuringCapture,
    );
    expect(bundle.capture.hostPreferencesSnapshot, isNull);
    expect(vector.captureComplete, isFalse);
    expect(
      vector.degradedReasons,
      contains('host_preferences_context_unavailable'),
    );
    expect(
      bundle.capture.reportLanguageBinding,
      DiagnosticReportLanguageBindingV1.deterministicFallback,
    );
    expect(bundle.capture.reportLanguageTag, 'en');
    expect(bundle.text, contains('smart_routing=unavailable'));
    expect(
      bundle.text,
      contains('diagnostics_host_preferences_included=false'),
    );
    expect(
      bundle.text,
      contains(
        'diagnostics_report_language_binding=deterministic_fallback',
      ),
    );
  });

  test('marks a failed Host preferences bracket read unavailable', () async {
    var reads = 0;
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      loadUiPreferences: () async {
        reads += 1;
        if (reads == 2) {
          throw StateError('preferences read failed');
        }
        return _preferences(generation: 5, smartRouting: true);
      },
      buildReport: (capture) =>
          'smart_routing=${capture.hostPreferencesSnapshot == null ? 'unavailable' : 'present'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(reads, 2);
    expect(
      vector.host.preferencesBinding,
      DiagnosticHostPreferencesBindingV1.unavailable,
    );
    expect(bundle.capture.hostPreferencesSnapshot, isNull);
    expect(vector.captureComplete, isFalse);
    expect(
      vector.degradedReasons,
      contains('host_preferences_context_unavailable'),
    );
    expect(bundle.text, contains('smart_routing=unavailable'));
  });

  test('marks a failed notification permission point read unavailable',
      () async {
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      loadNotificationPermission: () async =>
          throw StateError('permission read failed'),
      buildReport: (capture) =>
          'notification=${capture.notificationPermissionSnapshot == null ? 'unavailable' : 'present'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(
      vector.platformContext.notificationPermissionBinding,
      DiagnosticNotificationPermissionBindingV1.unavailable,
    );
    expect(bundle.capture.notificationPermissionSnapshot, isNull);
    expect(vector.captureComplete, isFalse);
    expect(
      vector.degradedReasons,
      contains('notification_permission_context_unavailable'),
    );
    expect(bundle.text, contains('notification=unavailable'));
  });

  test('strips compiled preview when fresh Host smart routing differs',
      () async {
    final bundle = await buildDiagnosticExportBundle(
      profile: _profile(
        'profile-a',
        contentSha256: _compiledPreviewBaseContentSha256,
      ),
      compiledPreview: _compiledPreviewCandidate(),
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced', profileId: profileId),
      loadUiPreferences: () async =>
          _preferences(generation: 3, smartRouting: false),
      buildReport: (capture) =>
          'compile_config_hash=${capture.compiledPreviewSnapshot?.configHash ?? 'none'}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(
      bundle.capture.captureVector.flutterContext.compiledPreviewBinding,
      DiagnosticFlutterCompiledPreviewBindingV1.preferenceOwnerMismatch,
    );
    _expectCompiledPreviewStripped(bundle);
  });

  test('failed OP218 read is unavailable and makes capture incomplete',
      () async {
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => throw StateError('OP218 unavailable'),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      buildReport: (_) => 'host unavailable',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(vector.op218.available, isFalse);
    expect(vector.op218.partial, isFalse);
    expect(vector.captureComplete, isFalse);
    expect(vector.degradedReasons, ['op218_unavailable']);
    expect(bundle.text, contains('diagnostics_op218_available=false'));
    expect(bundle.text, contains('diagnostics_capture_complete=false'));
  });

  test('OP218 typed section issue is partial with stable reason codes',
      () async {
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(
        collectionIssues: const [
          HostDiagnosticCollectionIssueView(
            section: HostDiagnosticSectionView.ui,
            code: 1,
            message: 'volatile detail is not a reason code',
            retryable: true,
          ),
        ],
      ),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      buildReport: (_) => 'partial host capture',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(vector.op218.available, isTrue);
    expect(vector.op218.partial, isTrue);
    expect(vector.op218.collectionIssueCount, 1);
    expect(vector.captureComplete, isFalse);
    expect(
      vector.degradedReasons,
      ['op218_partial', 'op218_ui_collection_issue'],
    );
    expect(
      bundle.text,
      isNot(contains('volatile detail is not a reason code')),
    );
  });

  test('non-atomic OP218 data plane alone is not a partial collection',
      () async {
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(
        dataPlaneAtomic: false,
      ),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      buildReport: (_) => 'non-atomic local section',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    final vector = bundle.capture.captureVector;
    expect(vector.op218.dataPlaneLocalAtomic, isFalse);
    expect(vector.op218.partial, isFalse);
    expect(vector.captureComplete, isTrue);
    expect(vector.globalAtomic, isFalse);
  });

  test('buildDiagnosticExportBundle refreshes runtime snapshot for the report',
      () async {
    var requestedProfileId = '';
    var requestedObservations = 0;
    var requestedSamples = 0;

    final bundle = await buildDiagnosticExportBundle(
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      profile: _profile('profile-a'),
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => HostDiagnosticsView(
        observedAt: 123,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        requestedProfileId = profileId;
        requestedObservations = maxObservations;
        requestedSamples = maxMetricSamples;
        return _runtimeConfig('latency_first');
      },
      buildReport: (capture) {
        return 'strategy=${capture.runtimeConfigSnapshot?.runtimePolicy.strategy}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(requestedProfileId, 'profile-a');
    expect(requestedObservations, 200);
    expect(requestedSamples, 100);
    expect(
        bundle.runtimeConfigSnapshot?.runtimePolicy.strategy, 'latency_first');
    expect(bundle.text, contains('strategy=latency_first'));
    expect(bundle.text, contains('diagnostics_runtime_refresh_ms='));
    expect(bundle.text, contains('diagnostics_text_generation_ms='));
    expect(bundle.runtimeRefreshError, isEmpty);
  });

  test('active export replaces OP110 with the frozen exact-owner snapshot',
      () async {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile-a',
      session: session,
      artifact: artifact,
    );
    final status = _status(
      session: session,
      profileId: 'profile-a',
      artifact: artifact,
    );
    final observation = _observation(owner);
    RuntimeEvidenceOwner? requestedOwner;
    CoreStateVersionView? requestedMinimum;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile('profile-a'),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => HostDiagnosticsView(observedAt: 123),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          _runtimeConfig('balanced'),
      loadRuntimeObservationSnapshot: (
        value, {
        required minimumStateVersion,
      }) async {
        requestedOwner = value;
        requestedMinimum = minimumStateVersion;
        return _observationSnapshot(
          owner,
          minimumStateVersion,
          observations: [observation],
          sourceTotal: 8,
        );
      },
      loadRuntimeMetricSampleSnapshot: _emptyMetricSnapshot,
      buildReport: (capture) =>
          'coverage=${capture.runtimeConfigSnapshot?.observationCoverage.scope.name}',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(requestedOwner, owner);
    expect(requestedMinimum, _runtimeConfig('x').stateVersion);
    expect(
      bundle.runtimeConfigSnapshot?.observationCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(bundle.runtimeConfigSnapshot?.observationTotal, 8);
    expect(
      bundle.runtimeConfigSnapshot?.observations.single.host,
      'exact.example',
    );
    expect(bundle.runtimeRefreshError, isEmpty);
    final vector = bundle.capture.captureVector;
    expect(vector.core.op110.stateVersion, requestedMinimum);
    expect(
      vector.core.op110.coverage,
      DiagnosticCoreCoverageV1.boundedProfileWindow,
    );
    expect(vector.core.op110.complete, isTrue);
    expect(vector.core.op127.stateVersion, requestedMinimum);
    expect(
      vector.core.op127.coverage,
      DiagnosticCoreCoverageV1.exactOwnerSnapshot,
    );
    expect(vector.core.op127.complete, isTrue);
    expect(vector.core.op128.stateVersion, requestedMinimum);
    expect(vector.core.op128.complete, isTrue);
    expect(
      vector.core.op129.status,
      DiagnosticCoreOperationStatusV1.notRequested,
    );
    expect(
      bundle.text,
      isNot(contains('ros1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA')),
    );
    expect(
      bundle.text,
      isNot(contains('rms1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA')),
    );
    expect(bundle.text, isNot(contains(session.opaqueId)));
    expect(bundle.text, isNot(contains('continuation_token')));
  });

  test('active export retries one incoherent group and captures only V2',
      () async {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile-a',
      session: session,
      artifact: artifact,
    );
    final status = _status(
      session: session,
      profileId: 'profile-a',
      artifact: artifact,
    );
    var baselineReads = 0;
    var observationReads = 0;
    var metricReads = 0;
    var changeReads = 0;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile('profile-a'),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => HostDiagnosticsView(observedAt: 123),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        baselineReads += 1;
        return _runtimeConfig('V$baselineReads', generation: baselineReads);
      },
      loadRuntimeObservationSnapshot: (
        value, {
        required minimumStateVersion,
      }) async {
        observationReads += 1;
        return _observationSnapshot(
          owner,
          observationReads == 1 ? _version(2) : minimumStateVersion,
          observations: const [],
          sourceTotal: 0,
        );
      },
      loadRuntimeMetricSampleSnapshot: (
        value, {
        required minimumStateVersion,
      }) async {
        metricReads += 1;
        return _metricSnapshotAt(owner, minimumStateVersion);
      },
      loadRuntimeChangeSnapshot: (
        profileId, {
        required minimumStateVersion,
      }) async {
        changeReads += 1;
        return _changeSnapshotAt(profileId, minimumStateVersion);
      },
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(baselineReads, 2);
    expect(observationReads, 2);
    expect(metricReads, 2);
    expect(changeReads, 2);
    expect(bundle.runtimeConfigSnapshot?.stateVersion, _version(2));
    expect(bundle.runtimeConfigSnapshot?.runtimePolicy.strategy, 'V2');
    expect(
      bundle.runtimeConfigSnapshot?.observationCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      bundle.runtimeConfigSnapshot?.metricSampleCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      bundle
          .runtimeConfigSnapshot?.changeHistoryCoverage.isExactProfileSnapshot,
      isTrue,
    );
    expect(bundle.runtimeRefreshError, isEmpty);
  });

  test('active export retains individually versioned evidence after one retry',
      () async {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile-a',
      session: session,
      artifact: artifact,
    );
    final status = _status(
      session: session,
      profileId: 'profile-a',
      artifact: artifact,
    );
    var baselineReads = 0;
    var observationReads = 0;
    var metricReads = 0;
    var changeReads = 0;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile('profile-a'),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => HostDiagnosticsView(observedAt: 123),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        baselineReads += 1;
        return _runtimeConfig('V1', generation: 1);
      },
      loadRuntimeObservationSnapshot: (
        value, {
        required minimumStateVersion,
      }) async {
        observationReads += 1;
        return _observationSnapshot(
          owner,
          _version(2),
          observations: [_observation(owner)],
          sourceTotal: 1,
        );
      },
      loadRuntimeMetricSampleSnapshot: (
        value, {
        required minimumStateVersion,
      }) async {
        metricReads += 1;
        return _metricSnapshotAt(owner, _version(3));
      },
      loadRuntimeChangeSnapshot: (
        profileId, {
        required minimumStateVersion,
      }) async {
        changeReads += 1;
        return _changeSnapshotAt(profileId, _version(4));
      },
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(baselineReads, 2);
    expect(observationReads, 2);
    expect(metricReads, 2);
    expect(changeReads, 2);
    expect(
      bundle.runtimeConfigSnapshot?.observationCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      bundle.runtimeConfigSnapshot?.metricSampleCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      bundle
          .runtimeConfigSnapshot?.changeHistoryCoverage.isExactProfileSnapshot,
      isTrue,
    );
    expect(bundle.runtimeRefreshError, isEmpty);
    expect(bundle.runtimeConfigSnapshot?.stateVersion, _version(1));
    expect(bundle.runtimeConfigSnapshot?.observations.single.host,
        'exact.example');
    expect(
        bundle.runtimeConfigSnapshot?.observationCoverage.snapshotStateVersion,
        _version(2));
    expect(
        bundle.runtimeConfigSnapshot?.metricSampleCoverage.snapshotStateVersion,
        _version(3));
    expect(
        bundle
            .runtimeConfigSnapshot?.changeHistoryCoverage.snapshotStateVersion,
        _version(4));
    final vector = bundle.capture.captureVector;
    expect(
      vector.core.op127.coverage,
      DiagnosticCoreCoverageV1.exactOwnerSnapshot,
    );
    expect(
      vector.core.op128.coverage,
      DiagnosticCoreCoverageV1.exactOwnerSnapshot,
    );
    expect(
      vector.core.op129.coverage,
      DiagnosticCoreCoverageV1.exactProfileSnapshot,
    );
    expect(vector.captureComplete, isFalse);
    expect(vector.globalAtomic, isFalse);
    expect(vector.core.hasIndependentSnapshotVersions, isTrue);
    expect(
        vector.degradedReasons, contains('core_independent_snapshot_versions'));
    expect(vector.degradedReasons, isNot(contains('core_op127_fallback')));
    expect(vector.degradedReasons, isNot(contains('core_op128_fallback')));
    expect(vector.degradedReasons, isNot(contains('core_op129_fallback')));
    expect(
        vector.degradedReasons, isNot(contains('core_runtime_refresh_error')));
    expect(
        bundle.text,
        contains(
            'diagnostics_core_combined_conclusion=unknown_independent_snapshots'));
  });

  test('active export retains independently captured OP129 history', () async {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile-a',
      session: session,
      artifact: artifact,
    );
    final status = _status(
      session: session,
      profileId: 'profile-a',
      artifact: artifact,
    );
    var baselineReads = 0;
    var changeReads = 0;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile('profile-a'),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => HostDiagnosticsView(observedAt: 123),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        baselineReads += 1;
        return _runtimeConfig('V1', generation: 1);
      },
      loadRuntimeObservationSnapshot: (
        value, {
        required minimumStateVersion,
      }) async =>
          _observationSnapshot(
        owner,
        minimumStateVersion,
        observations: const [],
        sourceTotal: 0,
      ),
      loadRuntimeMetricSampleSnapshot: (
        value, {
        required minimumStateVersion,
      }) async =>
          _metricSnapshotAt(owner, minimumStateVersion),
      loadRuntimeChangeSnapshot: (
        profileId, {
        required minimumStateVersion,
      }) async {
        changeReads += 1;
        return _changeSnapshotAt(profileId, _version(2));
      },
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(baselineReads, 2);
    expect(changeReads, 2);
    expect(
      bundle.runtimeConfigSnapshot?.observationCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      bundle.runtimeConfigSnapshot?.metricSampleCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      bundle
          .runtimeConfigSnapshot?.changeHistoryCoverage.isExactProfileSnapshot,
      isTrue,
    );
    expect(bundle.runtimeRefreshError, isEmpty);
    expect(
        bundle
            .runtimeConfigSnapshot?.changeHistoryCoverage.snapshotStateVersion,
        _version(2));
    expect(bundle.capture.captureVector.degradedReasons,
        contains('core_independent_snapshot_versions'));
    expect(bundle.runtimeRefreshError, isNot(contains('OP127=')));
    expect(bundle.runtimeRefreshError, isNot(contains('OP128=')));
    expect(
      bundle.capture.captureVector.core.op127.coverage,
      DiagnosticCoreCoverageV1.exactOwnerSnapshot,
    );
    expect(
      bundle.capture.captureVector.core.op128.coverage,
      DiagnosticCoreCoverageV1.exactOwnerSnapshot,
    );
    expect(
      bundle.capture.captureVector.core.op129.coverage,
      DiagnosticCoreCoverageV1.exactProfileSnapshot,
    );
  });

  test(
      'telemetry across both export attempts preserves the actual version vector',
      () async {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile-a',
      session: session,
      artifact: artifact,
    );
    final status = _status(
      session: session,
      profileId: 'profile-a',
      artifact: artifact,
    );
    var generation = 99;
    final reads = <String>[];
    RuntimeConfigView? baseline;
    RuntimeObservationSnapshotView? observations;
    RuntimeMetricSampleSnapshotView? metrics;
    RuntimeChangeSnapshotView? changes;

    final bundle = await buildDiagnosticExportBundle(
      profile: _profile('profile-a'),
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => HostDiagnosticsView(observedAt: 123),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        reads.add('OP110:${++generation}');
        final value = _runtimeConfig('balanced', generation: generation);
        baseline = value;
        return value;
      },
      loadRuntimeObservationSnapshot: (
        value, {
        required minimumStateVersion,
      }) async {
        expect(value, owner);
        final version = _version(++generation);
        expect(version.covers(minimumStateVersion), isTrue);
        reads.add('OP127:$generation');
        final snapshot = _observationSnapshot(
          value,
          version,
          observations: [_observation(value)],
          sourceTotal: 1,
          snapshotId: 'ros1_${generation.toString().padLeft(32, 'A')}',
          snapshotAt: generation * 1000,
        );
        observations = snapshot;
        return snapshot;
      },
      loadRuntimeMetricSampleSnapshot: (
        value, {
        required minimumStateVersion,
      }) async {
        expect(value, owner);
        final version = _version(++generation);
        expect(version.covers(minimumStateVersion), isTrue);
        reads.add('OP128:$generation');
        final snapshot = _metricSnapshotAt(
          value,
          version,
          snapshotId: 'rms1_${generation.toString().padLeft(32, 'A')}',
          snapshotAt: generation * 1000,
        );
        metrics = snapshot;
        return snapshot;
      },
      loadRuntimeChangeSnapshot: (
        profileId, {
        required minimumStateVersion,
      }) async {
        final version = _version(++generation);
        expect(version.covers(minimumStateVersion), isTrue);
        reads.add('OP129:$generation');
        final snapshot = _changeSnapshotAt(
          profileId,
          version,
          snapshotId: 'rcs1_${generation.toString().padLeft(32, 'A')}',
          snapshotAt: generation * 1000,
        );
        changes = snapshot;
        return snapshot;
      },
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(reads, [
      'OP110:100',
      'OP127:101',
      'OP128:102',
      'OP129:103',
      'OP110:104',
      'OP127:105',
      'OP128:106',
      'OP129:107',
    ]);
    final shown = bundle.runtimeConfigSnapshot!;
    expect(shown.stateVersion, _version(104));
    expect(shown.runtimePolicy, same(baseline!.runtimePolicy));
    expect(shown.observations.single, same(observations!.observations.single));
    expect(shown.observationCoverage, same(observations!.coverage));
    expect(shown.metricSampleCoverage, same(metrics!.coverage));
    expect(shown.changeHistoryCoverage, same(changes!.coverage));
    expect(shown.observationCoverage.snapshotAt, 105000);
    expect(shown.metricSampleCoverage.snapshotAt, 106000);
    expect(shown.changeHistoryCoverage.snapshotAt, 107000);
    expect(bundle.runtimeRefreshError, isEmpty);
    final vector = bundle.capture.captureVector;
    expect(vector.core.op110.stateVersion, _version(104));
    expect(vector.core.op127.stateVersion, _version(105));
    expect(vector.core.op128.stateVersion, _version(106));
    expect(vector.core.op129.stateVersion, _version(107));
    expect(vector.core.op127.complete, isTrue);
    expect(vector.core.op128.complete, isTrue);
    expect(vector.core.op129.complete, isTrue);
    expect(vector.globalAtomic, isFalse);
    expect(vector.captureComplete, isFalse);
    expect(
        vector.degradedReasons, contains('core_independent_snapshot_versions'));
    expect(
        vector.degradedReasons, isNot(contains('core_runtime_refresh_error')));
    expect(bundle.text,
        contains('diagnostics_core_independent_snapshot_versions=true'));
    expect(
        bundle.text,
        contains(
            'diagnostics_core_combined_conclusion=unknown_independent_snapshots'));
  });

  for (final invalid in ['old_version', 'wrong_lineage', 'wrong_owner']) {
    test('independent export rejects $invalid observation snapshots', () async {
      final session = _session();
      final artifact = _artifact();
      final owner = RuntimeEvidenceOwner(
        profileId: 'profile-a',
        session: session,
        artifact: artifact,
      );
      final wrongOwner = RuntimeEvidenceOwner(
        profileId: 'foreign-profile',
        session: session,
        artifact: artifact,
      );
      final status = _status(
        session: session,
        profileId: 'profile-a',
        artifact: artifact,
      );
      var reads = 0;
      final bundle = await buildDiagnosticExportBundle(
        profile: _profile('profile-a'),
        loadTunnelStatus: () async => status,
        loadHostDiagnostics: () async => HostDiagnosticsView(observedAt: 123),
        loadRuntimeConfig: (
          profileId, {
          required maxObservations,
          required maxMetricSamples,
        }) async {
          reads += 1;
          return _runtimeConfig('balanced', generation: 7);
        },
        loadRuntimeObservationSnapshot: (
          value, {
          required minimumStateVersion,
        }) async {
          final snapshotOwner = invalid == 'wrong_owner' ? wrongOwner : owner;
          final version = invalid == 'old_version'
              ? _version(6)
              : invalid == 'wrong_lineage'
                  ? CoreStateVersionView(
                      lineage: 's1:22222222222222222222222222222222',
                      generation: 8,
                    )
                  : minimumStateVersion;
          return _observationSnapshot(
            snapshotOwner,
            version,
            observations: [_observation(snapshotOwner)],
            sourceTotal: 1,
          );
        },
        loadRuntimeMetricSampleSnapshot: _emptyMetricSnapshot,
        buildReport: (_) => 'report',
        maxObservations: 200,
        maxMetricSamples: 100,
      );

      expect(reads, invalid == 'wrong_owner' ? 1 : 2);
      expect(bundle.runtimeRefreshError, isNotEmpty);
      expect(bundle.runtimeConfigSnapshot!.observations, isEmpty);
      expect(
          bundle
              .runtimeConfigSnapshot!.observationCoverage.isExactOwnerSnapshot,
          isFalse);
      expect(bundle.capture.captureVector.core.op127.coverage,
          DiagnosticCoreCoverageV1.boundedProfileWindowFallback);
      expect(bundle.capture.captureVector.captureComplete, isFalse);
    });
  }

  test(
      'failed OP127 drain keeps fresh bounded OP110 and never reuses exact data',
      () async {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile-a',
      session: session,
      artifact: artifact,
    );
    final status = _status(
      session: session,
      profileId: 'profile-a',
      artifact: artifact,
    );
    var snapshotCalls = 0;

    Future<DiagnosticExportBundle> capture() => buildDiagnosticExportBundle(
          profile: _profile('profile-a'),
          loadTunnelStatus: () async => status,
          loadHostDiagnostics: () async => HostDiagnosticsView(observedAt: 123),
          loadRuntimeConfig: (
            profileId, {
            required maxObservations,
            required maxMetricSamples,
          }) async =>
              _runtimeConfig('balanced'),
          loadRuntimeObservationSnapshot: (
            value, {
            required minimumStateVersion,
          }) async {
            snapshotCalls++;
            if (snapshotCalls > 1) {
              throw StateError('OP127 expired');
            }
            return _observationSnapshot(
              owner,
              minimumStateVersion,
              observations: [_observation(owner)],
              sourceTotal: 1,
            );
          },
          loadRuntimeMetricSampleSnapshot: _emptyMetricSnapshot,
          buildReport: (_) => 'report',
          maxObservations: 200,
          maxMetricSamples: 100,
        );

    final first = await capture();
    final second = await capture();

    expect(
      first.runtimeConfigSnapshot?.observationCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      second.runtimeConfigSnapshot?.observationCoverage.isExactOwnerSnapshot,
      isFalse,
    );
    expect(second.runtimeConfigSnapshot?.observations, isEmpty);
    expect(second.runtimeRefreshError, contains('OP127 expired'));
  });

  test('buildDiagnosticExportBundle omits runtime when refresh fails',
      () async {
    var profileDetailRead = false;
    final bundle = await buildDiagnosticExportBundle(
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      profile: _profile('profile-a'),
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => HostDiagnosticsView(
        observedAt: 123,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        throw StateError('refresh\nfailed');
      },
      loadProfileDetail: (
        profileId, {
        required expectedContentSha256,
        required minimumStateVersion,
      }) async {
        profileDetailRead = true;
        throw StateError('must not read profile detail without Core state');
      },
      buildReport: (capture) {
        return 'runtime=${capture.runtimeConfigSnapshot == null ? 'none' : 'present'}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(bundle.runtimeConfigSnapshot, isNull);
    expect(profileDetailRead, isFalse);
    expect(bundle.capture.profileSnapshot, isNull);
    expect(
      bundle.capture.captureVector.flutterContext.profileDetailBinding,
      DiagnosticFlutterProfileDetailBindingV1.coreStateUnavailable,
    );
    expect(
      bundle.capture.captureVector.core.op130.status,
      DiagnosticCoreOperationStatusV1.unavailable,
    );
    expect(
      bundle.capture.captureVector.degradedReasons,
      contains('core_op130_unavailable'),
    );
    expect(bundle.runtimeRefreshError, contains('refresh'));
    expect(bundle.text, contains('runtime=none'));
    expect(
      bundle.text,
      contains('diagnostics_runtime_refresh_error=<redacted-free-text>'),
    );
  });

  test('buildDiagnosticExportBundle skips refresh when no profile is active',
      () async {
    var refreshCalled = false;
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => _status(),
      loadHostDiagnostics: () async => HostDiagnosticsView(
        observedAt: 123,
      ),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        refreshCalled = true;
        return _runtimeConfig('unused');
      },
      buildReport: (capture) {
        return 'runtime=${capture.runtimeConfigSnapshot == null ? 'none' : 'present'}';
      },
      maxObservations: 200,
      maxMetricSamples: 100,
    );

    expect(refreshCalled, isFalse);
    expect(bundle.runtimeConfigSnapshot, isNull);
    expect(bundle.runtimeRefreshMs, 0);
    expect(bundle.text, contains('runtime=none'));
  });

  test('rejects a refreshed runtime snapshot for another profile', () async {
    await expectLater(
      buildDiagnosticExportBundle(
        profile: _profile('profile-a'),
        loadTunnelStatus: () async => _status(),
        loadHostDiagnostics: () async => HostDiagnosticsView(
          observedAt: 123,
        ),
        loadRuntimeConfig: (
          profileId, {
          required maxObservations,
          required maxMetricSamples,
        }) async {
          return _runtimeConfig('wrong', profileId: 'profile-b');
        },
        buildReport: (_) => 'must not build',
        maxObservations: 200,
        maxMetricSamples: 100,
      ),
      throwsA(
        isA<DiagnosticExportSnapshotException>().having(
          (error) => error.message,
          'message',
          contains('does not match selected profile'),
        ),
      ),
    );
  });

  test('accepts one atomic OP218 bundle bound to the exact OP214 session',
      () async {
    final session = _session();
    final status = _status(session: session);

    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => _hostDiagnostics(
        bindingSession: session,
      ),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      buildReport: (_) => 'atomic host capture',
      maxObservations: 200,
      maxMetricSamples: 200,
    );

    expect(bundle.capture.hostInternalSnapshotAtomicity, isTrue);
    expect(bundle.capture.hostExactSessionRefBound, isTrue);
    expect(
      bundle.text,
      contains('diagnostics_host_internal_snapshot_atomicity=true'),
    );
    expect(
      bundle.text,
      contains('diagnostics_host_exact_session_ref_bound=true'),
    );
  });

  test('rejects an OP218 cursor from another exact session', () async {
    final session = _session();
    final otherSession = _session(
      opaqueId:
          'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    );

    await expectLater(
      buildDiagnosticExportBundle(
        profile: null,
        loadTunnelStatus: () async => _status(session: session),
        loadHostDiagnostics: () async => _hostDiagnostics(
          bindingSession: otherSession,
        ),
        loadRuntimeConfig: _unexpectedRuntimeLoad,
        buildReport: (_) => 'must not build',
        maxObservations: 200,
        maxMetricSamples: 200,
      ),
      throwsA(
        isA<DiagnosticExportSnapshotException>().having(
          (error) => error.message,
          'message',
          contains('does not match OP214'),
        ),
      ),
    );
  });

  test('rejects a physical route from another Service generation', () async {
    final session = _session();

    await expectLater(
      buildDiagnosticExportBundle(
        profile: null,
        loadTunnelStatus: () async => _status(session: session),
        loadHostDiagnostics: () async => _hostDiagnostics(
          bindingSession: session,
          routeServiceGeneration: 5,
        ),
        loadRuntimeConfig: _unexpectedRuntimeLoad,
        buildReport: (_) => 'must not build',
        maxObservations: 200,
        maxMetricSamples: 200,
      ),
      throwsA(
        isA<DiagnosticExportSnapshotException>().having(
          (error) => error.message,
          'message',
          contains('physical route generations differ'),
        ),
      ),
    );
  });

  test('rejects an atomic OP218 claim without capture metadata', () async {
    final session = _session();

    await expectLater(
      buildDiagnosticExportBundle(
        profile: null,
        loadTunnelStatus: () async => _status(session: session),
        loadHostDiagnostics: () async => _hostDiagnostics(
          bindingSession: session,
          capturedAt: null,
        ),
        loadRuntimeConfig: _unexpectedRuntimeLoad,
        buildReport: (_) => 'must not build',
        maxObservations: 200,
        maxMetricSamples: 200,
      ),
      throwsA(
        isA<DiagnosticExportSnapshotException>().having(
          (error) => error.message,
          'message',
          contains('capture timestamp'),
        ),
      ),
    );
  });

  test('treats atomically observed no-Service and no-session as exact absence',
      () async {
    final status = _status();
    final bundle = await buildDiagnosticExportBundle(
      profile: null,
      loadTunnelStatus: () async => status,
      loadHostDiagnostics: () async => HostDiagnosticsView(
        platform: AndroidHostDiagnosticsView(
          vpnDataPlane: AndroidVpnDataPlaneDiagnosticsView(
            serviceBinding: const AndroidVpnServiceDiagnosticsBindingView(
              servicePresent: false,
              resourceRouteAtomic: true,
              capturedAt: 1000,
            ),
          ),
        ),
      ),
      loadRuntimeConfig: _unexpectedRuntimeLoad,
      buildReport: (_) => 'no Service',
      maxObservations: 200,
      maxMetricSamples: 200,
    );

    expect(bundle.capture.hostInternalSnapshotAtomicity, isTrue);
    expect(bundle.capture.hostExactSessionRefBound, isTrue);
  });
}

DiagnosticFlutterProfileCandidateV1 _profile(
  String id, {
  String contentSha256 = _profileContentSha256,
}) =>
    DiagnosticFlutterProfileCandidateV1.fromProfile(
      _profileView(id, contentSha256: contentSha256),
    );

ProfileView _profileView(
  String id, {
  String contentSha256 = _profileContentSha256,
}) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': 'hash-$id',
    if (contentSha256.isNotEmpty) ...{
      'content_sha256': contentSha256,
      'content_size_bytes': 128,
    },
  });
}

const _profileContentSha256 =
    'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd';
const _compiledPreviewContentSha256 =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _compiledPreviewBaseContentSha256 =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _compiledPreviewConfigHash =
    'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';

DiagnosticFlutterCompiledPreviewCandidateV1 _compiledPreviewCandidate({
  String? baseProfileId = 'profile-a',
  String? baseProfileContentSha256 = _compiledPreviewBaseContentSha256,
  String? editorProfileId = 'profile-a',
  String? editorBaseContentSha256 = _compiledPreviewBaseContentSha256,
  String editorContentSha256 = _compiledPreviewContentSha256,
  int validUntilUnixSeconds = 0,
}) {
  return DiagnosticFlutterCompiledPreviewCandidateV1(
    preview: CompiledProfilePreview(
      hash: _compiledPreviewConfigHash,
      config: 'mode: rule\n',
      warnings: const ['compiled warning'],
      runtimeRules: const [],
      contentSha256: _compiledPreviewContentSha256,
      sourceName: 'profile-a.yaml',
      baseProfileId: baseProfileId,
      baseProfileContentSha256: baseProfileContentSha256,
      sourceStateVersion: _version(1),
      smartRouting: true,
      validUntilUnixSeconds: validUntilUnixSeconds,
    ),
    editorCanPreview: true,
    editorContentSha256: editorContentSha256,
    editorSourceName: 'profile-a.yaml',
    editorProfileId: editorProfileId,
    editorBaseContentSha256: editorBaseContentSha256,
    smartRouting: true,
  );
}

DiagnosticFlutterStartupSelfTestCandidateV1 _startupSelfTestCandidate(
  RuntimeEvidenceOwner runtimeOwner, {
  required StartupSelfTestOutcome outcome,
  String error = '',
  int controlPort = 39100,
}) =>
    DiagnosticFlutterStartupSelfTestCandidateV1(
      outcome: outcome,
      error: error,
      attemptCount: 1,
      owner: StartupSelfTestOwnerV1(
        runtimeOwner: runtimeOwner,
        controlPort: controlPort,
      ),
    );

Future<DiagnosticExportBundle> _compiledPreviewBundle(
  DiagnosticFlutterCompiledPreviewCandidateV1 candidate, {
  int runtimeGeneration = 1,
  bool runtimeUnavailable = false,
  String selectedBaseContentSha256 = _compiledPreviewBaseContentSha256,
  int captureStartedUnixMs = 1000,
  int captureCompletedUnixMs = 1500,
}) {
  final observedTimes = [
    DateTime.fromMillisecondsSinceEpoch(captureStartedUnixMs),
    DateTime.fromMillisecondsSinceEpoch(captureCompletedUnixMs),
  ];
  var clockReads = 0;
  return buildDiagnosticExportBundle(
    profile: _profile(
      'profile-a',
      contentSha256: selectedBaseContentSha256,
    ),
    compiledPreview: candidate,
    loadTunnelStatus: () async => _status(),
    loadHostDiagnostics: () async => _completeStoppedHostDiagnostics(),
    loadRuntimeConfig: (
      profileId, {
      required maxObservations,
      required maxMetricSamples,
    }) async {
      if (runtimeUnavailable) {
        throw StateError('runtime unavailable');
      }
      return _runtimeConfig(
        'balanced',
        profileId: profileId,
        generation: runtimeGeneration,
      );
    },
    loadProfileDetail: (
      profileId, {
      required expectedContentSha256,
      required minimumStateVersion,
    }) async =>
        ProfileDetailView(
      profile: _profileView(
        profileId,
        contentSha256: expectedContentSha256,
      ),
      updatedAt: 1,
      stateVersion: minimumStateVersion,
    ),
    buildReport: (capture) => 'compile_config_hash='
        '${capture.compiledPreviewSnapshot?.configHash ?? 'none'}',
    maxObservations: 200,
    maxMetricSamples: 100,
    captureClock: () => observedTimes[clockReads++],
  );
}

void _expectCompiledPreviewStripped(DiagnosticExportBundle bundle) {
  expect(bundle.capture.compiledPreviewSnapshot, isNull);
  expect(bundle.text, contains('compile_config_hash=none'));
  expect(bundle.text, isNot(contains(_compiledPreviewConfigHash)));
  expect(
    bundle.text,
    contains('diagnostics_flutter_compiled_preview_included=false'),
  );
  expect(
    bundle.capture.captureVector.degradedReasons,
    contains('flutter_compiled_preview_context_unavailable'),
  );
  expect(bundle.capture.captureVector.flutterContext.complete, isFalse);
  expect(bundle.capture.captureVector.captureComplete, isFalse);
}

RuntimeConfigView _runtimeConfig(
  String strategy, {
  String profileId = 'profile-a',
  int generation = 1,
}) {
  return RuntimeConfigView.fromJson({
    'profile_id': profileId,
    'state_version': {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': generation,
    },
    'runtime_policy': {
      'enabled': true,
      'strategy': strategy,
    },
  });
}

UiPreferencesView _preferences({
  required int generation,
  required bool smartRouting,
  String language = 'en',
}) =>
    UiPreferencesView(
      language: language,
      smartRouting: smartRouting,
      generation: generation,
    );

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

TunnelStatusView _status({
  int hostGeneration = 1,
  TunnelSessionCursorView? session,
  String? profileId,
  TunnelArtifactIdentityView? artifact,
}) {
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: session == null
          ? TunnelLifecycleStateView.stopped
          : TunnelLifecycleStateView.running,
      session: session == null
          ? const TunnelSessionIdentityView.absent()
          : TunnelSessionIdentityView.session(session),
      profileId: profileId,
      hostStateVersion: HostStateVersionView(
        lineage: 'h1:11111111111111111111111111111111',
        generation: hostGeneration,
      ),
      artifactApply: artifact == null
          ? const TunnelArtifactApplyView.notRequired()
          : TunnelArtifactApplyView.checked(
              state: TunnelArtifactApplyStateView.applied,
              targetCoreStateVersion: artifact.sourceStateVersion,
              appliedCoreStateVersion: artifact.sourceStateVersion,
              desiredArtifact: artifact,
              appliedArtifact: artifact,
            ),
    ),
    runtime: const TunnelRuntimeView(
      transition: TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
    ),
  );
}

TunnelArtifactIdentityView _artifact() => TunnelArtifactIdentityView(
      configSha256:
          'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
      sourceStateVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 1,
      ),
      smartRouting: true,
    );

RuntimeObservationSnapshotView _observationSnapshot(
  RuntimeEvidenceOwner owner,
  CoreStateVersionView stateVersion, {
  required List<RuntimeObservationView> observations,
  required int sourceTotal,
  String snapshotId = 'ros1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
  int snapshotAt = 1000,
}) =>
    RuntimeObservationSnapshotView(
      owner: owner,
      observations: observations,
      coverage: RuntimeObservationCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: observations.length,
        sourceTotal: sourceTotal,
        matchedRetainedTotal: observations.length,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: stateVersion,
        snapshotId: snapshotId,
        snapshotAt: snapshotAt,
        pageCount: 1,
      ),
    );

Future<RuntimeMetricSampleSnapshotView> _emptyMetricSnapshot(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
}) async =>
    _metricSnapshotAt(owner, minimumStateVersion);

RuntimeMetricSampleSnapshotView _metricSnapshotAt(
  RuntimeEvidenceOwner owner,
  CoreStateVersionView stateVersion, {
  String snapshotId = 'rms1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
  int snapshotAt = 1000,
}) =>
    RuntimeMetricSampleSnapshotView(
      owner: owner,
      samples: const [],
      coverage: RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 0,
        sourceTotal: 0,
        matchedRetainedTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: stateVersion,
        snapshotId: snapshotId,
        snapshotAt: snapshotAt,
        pageCount: 1,
      ),
    );

RuntimeChangeSnapshotView _changeSnapshotAt(
  String profileId,
  CoreStateVersionView stateVersion, {
  String snapshotId = 'rcs1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
  int snapshotAt = 1000,
}) =>
    RuntimeChangeSnapshotView(
      profileId: profileId,
      changes: const [],
      coverage: RuntimeChangeCoverageView.exactProfileSnapshot(
        profileId: profileId,
        returnedCount: 0,
        sourceTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: stateVersion,
        snapshotId: snapshotId,
        snapshotAt: snapshotAt,
        pageCount: 1,
      ),
    );

RuntimeObservationView _observation(RuntimeEvidenceOwner owner) =>
    RuntimeObservationView(
      id: 'observation-1',
      profileId: owner.profileId,
      state: 'closed',
      host: 'exact.example',
      destination: 'exact.example:443',
      rule: 'MATCH',
      outbound: 'DIRECT',
      outboundType: 'direct',
      chain: const ['DIRECT'],
      uploadBytes: 1,
      downloadBytes: 2,
      createdAt: 1,
      observedAt: 2,
      closedAt: 3,
      suspect: false,
      reason: '',
      provenance: RuntimeEvidenceProvenanceView(
        profileId: owner.profileId,
        tunnelSession: owner.session,
        tunnelArtifact: owner.artifact,
        producerOpaqueId: 'rm1:dddddddddddddddddddddddddddddddd',
        producerGeneration: 1,
        producerKind: 'connection_monitor',
      ),
    );

TunnelSessionCursorView _session({
  String opaqueId =
      'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
}) =>
    TunnelSessionCursorView(
      opaqueId: opaqueId,
      generation: 7,
      revision: 11,
      updatedAt: 1000,
    );

HostDiagnosticsView _hostDiagnostics({
  required TunnelSessionCursorView bindingSession,
  int routeServiceGeneration = 4,
  int? capturedAt = 1000,
}) =>
    HostDiagnosticsView(
      app: const HostApplicationDiagnosticsView(
        applicationId: 'app.netpilot',
        versionName: 'test',
        versionCode: 1,
      ),
      ui: const UiHostDiagnosticsView(),
      observedAt: 1005,
      platform: AndroidHostDiagnosticsView(
        vpnDataPlane: AndroidVpnDataPlaneDiagnosticsView(
          resourceRevision: 12,
          networkMonitorRunning: true,
          exactPhysicalRoute: AndroidVpnExactRouteDiagnosticsView(
            serviceGeneration: routeServiceGeneration,
            running: true,
            sessionGeneration: bindingSession.generation,
            sessionRevision: bindingSession.revision,
          ),
          serviceBinding: AndroidVpnServiceDiagnosticsBindingView(
            servicePresent: true,
            serviceGeneration: 4,
            tunnelSession: bindingSession,
            resourceRevision: 12,
            resourceRouteAtomic: true,
            capturedAt: capturedAt,
          ),
        ),
      ),
    );

HostDiagnosticsView _completeStoppedHostDiagnostics({
  bool dataPlaneAtomic = true,
  List<HostDiagnosticCollectionIssueView> collectionIssues = const [],
}) =>
    HostDiagnosticsView(
      app: const HostApplicationDiagnosticsView(
        applicationId: 'app.netpilot',
        versionName: 'test',
        versionCode: 1,
      ),
      ui: const UiHostDiagnosticsView(),
      observedAt: 1005,
      collectionIssues: collectionIssues,
      platform: AndroidHostDiagnosticsView(
        vpnDataPlane: AndroidVpnDataPlaneDiagnosticsView(
          serviceBinding: AndroidVpnServiceDiagnosticsBindingView(
            servicePresent: false,
            resourceRouteAtomic: dataPlaneAtomic,
            capturedAt: 1004,
          ),
        ),
      ),
    );

Future<RuntimeConfigView> _unexpectedRuntimeLoad(
  String profileId, {
  required int maxObservations,
  required int maxMetricSamples,
}) =>
    throw StateError('runtime loader must not be called without a profile');

DiagnosticExportCapture _capture({
  String hostDiagnosticsRefreshError = '',
  DiagnosticExportEvidenceLevel evidenceLevel =
      DiagnosticExportEvidenceLevel.summary,
  DiagnosticExportRequestContextV1? requestContext,
}) {
  final status = _status();
  final effectiveRequestContext = requestContext ??
      DiagnosticExportRequestContextV1(
        evidenceLevel: evidenceLevel,
        maxObservations: 200,
        maxMetricSamples: 200,
      );
  return DiagnosticExportCapture(
    tunnelStatus: status,
    hostDiagnostics: hostDiagnosticsRefreshError.isEmpty
        ? HostDiagnosticsView(observedAt: 123)
        : null,
    hostDiagnosticsRefreshMs: 5,
    hostDiagnosticsRefreshError: hostDiagnosticsRefreshError,
    hostStateVersion: status.lifecycle.hostStateVersion!,
    runtimeConfigSnapshot: _runtimeConfig('balanced'),
    hostInternalSnapshotAtomicity: false,
    hostExactSessionRefBound: false,
    requestContext: effectiveRequestContext,
    captureVector: DiagnosticCaptureVectorV1(
      captureStartedUnixMs: 100,
      captureCompletedUnixMs: 200,
      host: DiagnosticHostAuthorityVectorV1(
        beforeStateVersion: status.lifecycle.hostStateVersion!,
        afterStateVersion: status.lifecycle.hostStateVersion!,
        durableStable: true,
      ),
      op218: DiagnosticOp218CaptureVectorV1(
        available: hostDiagnosticsRefreshError.isEmpty,
        partial: hostDiagnosticsRefreshError.isEmpty,
        collectionIssueCount: 0,
        collectionCompletedUnixMs:
            hostDiagnosticsRefreshError.isEmpty ? 123 : null,
        dataPlaneAvailable: false,
        dataPlaneLocalAtomic: false,
        exactSessionBound: false,
      ),
      core: DiagnosticCoreCaptureVectorV1(
        op110: DiagnosticCoreOperationCaptureV1.available(
          stateVersion: _version(1),
          coverage: DiagnosticCoreCoverageV1.boundedProfileWindow,
          complete: true,
          drainComplete: false,
          retentionSaturationKnown: false,
          retentionSaturated: false,
        ),
        op130: const DiagnosticCoreOperationCaptureV1.notRequested(),
        op127: const DiagnosticCoreOperationCaptureV1.notRequested(),
        op128: const DiagnosticCoreOperationCaptureV1.notRequested(),
        op129: const DiagnosticCoreOperationCaptureV1.notRequested(),
      ),
      flutterContext: const DiagnosticFlutterContextCaptureV1(),
      degradedReasons: hostDiagnosticsRefreshError.isEmpty
          ? const ['op218_partial']
          : const ['op218_unavailable'],
    ),
  );
}
