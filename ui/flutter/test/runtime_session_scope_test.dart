import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_session_scope.dart';

const _profileId = 'profile-1';
const _sessionId =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _artifactHash =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

void main() {
  test('keeps only evidence whose typed provenance equals the current owner',
      () {
    final session = _session();
    final artifact = _artifact();
    final exact = _provenance(session: session, artifact: artifact);
    final routingPolicy = _routingPolicy();
    final config = _config(
      routingPolicy: routingPolicy,
      observations: [
        _observation('exact.example', provenance: exact, observedAt: 1),
        _observation(
          'missing.example',
          provenance: null,
          observedAt: 9999999999,
        ),
        _observation(
          'wrong-profile.example',
          provenance: _provenance(
            profileId: 'profile-2',
            session: session,
            artifact: artifact,
          ),
          observedAt: 9999999999,
        ),
        _observation(
          'wrong-session-revision.example',
          provenance: _provenance(
            session: _session(revision: session.revision + 1),
            artifact: artifact,
          ),
          observedAt: 9999999999,
        ),
        _observation(
          'wrong-session-clock.example',
          provenance: _provenance(
            session: _session(updatedAt: session.updatedAt + 1),
            artifact: artifact,
          ),
          observedAt: 9999999999,
        ),
        _observation(
          'wrong-artifact.example',
          provenance: _provenance(
            session: session,
            artifact: _artifact(
              hash:
                  'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
            ),
          ),
          observedAt: 9999999999,
        ),
      ],
      metricSamples: [
        _metric('exact.example', provenance: exact, recordedAt: 1),
        _metric('missing.example', provenance: null, recordedAt: 9999999999),
      ],
    );

    final scope = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: config,
      tunnelStatus: _status(session: session, artifact: artifact),
    );

    expect(scope.scope, 'exact_current_tunnel_owner');
    expect(scope.scopeReason, 'exact_profile_session_cursor_artifact');
    expect(scope.hasCurrentTunnelOwner, isTrue);
    expect(scope.hasExactSessionReference, isTrue);
    expect(scope.canConcludeHealthy, isFalse);
    expect(
      scope.healthConclusionReason,
      'insufficient_observation_paging_incomplete',
    );
    expect(
      scope.config.observations.map((value) => value.host),
      ['exact.example'],
    );
    expect(
      scope.config.metricSamples.map((value) => value.matchValue),
      ['exact.example'],
    );
    expect(scope.config.observationTotal, 6);
    expect(scope.config.metricSampleTotal, 2);
    expect(scope.config.routingPolicy, same(routingPolicy));
    expect(scope.excludedObservationCount, 5);
    expect(scope.excludedMetricSampleCount, 1);
    expect(scope.hasUnscopedRecords, isTrue);
    expect(config.observations, hasLength(6));
    expect(config.metricSamples, hasLength(2));
  });

  test('never treats profile plus a recent timestamp as current evidence', () {
    final session = _session();
    final artifact = _artifact();
    final config = _config(
      observations: [
        _observation(
          'recent-without-provenance.example',
          provenance: null,
          observedAt: 2000000000,
        ),
      ],
      metricSamples: [
        _metric(
          'recent-without-provenance.example',
          provenance: null,
          recordedAt: 2000000000,
        ),
      ],
    );

    final scope = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: config,
      tunnelStatus: _status(
        session: session,
        artifact: artifact,
        activeSince: 1,
      ),
    );

    expect(scope.scope, 'exact_current_tunnel_owner');
    expect(scope.hasCurrentTunnelOwner, isTrue);
    expect(scope.hasExactSessionReference, isFalse);
    expect(scope.canConcludeHealthy, isFalse);
    expect(scope.config.observations, isEmpty);
    expect(scope.config.metricSamples, isEmpty);
    expect(scope.excludedObservationCount, 1);
    expect(scope.excludedMetricSampleCount, 1);
  });

  test('preserves source coverage when an exact-session projection is partial',
      () {
    final session = _session();
    final artifact = _artifact();
    final exact = _provenance(session: session, artifact: artifact);
    final scope = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: _config(
        observations: [
          _observation('exact.example', provenance: exact),
          _observation('history.example', provenance: null),
        ],
        observationTotal: 75,
        metricSamples: [
          _metric('exact.example', provenance: exact),
        ],
        metricSampleTotal: 12,
      ),
      tunnelStatus: _status(session: session, artifact: artifact),
    );

    expect(scope.sourceObservationReturnedCount, 2);
    expect(scope.sourceObservationTotalCount, 75);
    expect(scope.sourceObservationsTruncated, isTrue);
    expect(scope.scopedObservationTotalKnown, isFalse);
    expect(scope.sourceMetricSampleReturnedCount, 1);
    expect(scope.sourceMetricSampleTotalCount, 12);
    expect(scope.sourceMetricSamplesTruncated, isTrue);
    expect(scope.scopedMetricSampleTotalKnown, isFalse);
    expect(scope.config.observations, hasLength(1));
    expect(scope.config.metricSamples, hasLength(1));
    expect(scope.excludedObservationCount, 1);
  });

  test('stopped or incomplete owner state keeps every record unscoped', () {
    final session = _session();
    final artifact = _artifact();
    final config = _config(
      observations: [
        _observation(
          'historical.example',
          provenance: _provenance(session: session, artifact: artifact),
          observedAt: 1,
        ),
      ],
    );

    final stopped = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: config,
      tunnelStatus: _status(
        session: session,
        artifact: artifact,
        state: TunnelLifecycleStateView.stopped,
      ),
    );
    final withoutArtifact = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: config,
      tunnelStatus: _status(
        session: session,
        artifact: null,
      ),
    );

    expect(stopped.scope, 'profile_history_unscoped');
    expect(stopped.scopeReason, 'unavailable_non_active_lifecycle');
    expect(stopped.hasCurrentTunnelOwner, isFalse);
    expect(stopped.config.observations, isEmpty);
    expect(stopped.excludedObservationCount, 1);
    expect(withoutArtifact.scope, 'profile_history_unscoped');
    expect(
      withoutArtifact.scopeReason,
      'unavailable_current_applied_artifact',
    );
    expect(withoutArtifact.config.observations, isEmpty);
  });

  test(
      'stopping retains the exact owner but a config profile mismatch does not',
      () {
    final session = _session();
    final artifact = _artifact();
    final provenance = _provenance(session: session, artifact: artifact);
    final stopping = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: _config(
        observations: [
          _observation('stopping.example', provenance: provenance),
        ],
      ),
      tunnelStatus: _status(
        session: session,
        artifact: artifact,
        state: TunnelLifecycleStateView.stopping,
      ),
    );
    final wrongConfig = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: _config(
        profileId: 'profile-2',
        observations: [
          _observation('wrong-config.example', provenance: provenance),
        ],
      ),
      tunnelStatus: _status(session: session, artifact: artifact),
    );

    expect(stopping.config.observations, hasLength(1));
    expect(stopping.hasExactSessionReference, isTrue);
    expect(wrongConfig.scope, 'profile_history_unscoped');
    expect(
      wrongConfig.scopeReason,
      'unavailable_runtime_config_profile_mismatch',
    );
    expect(wrongConfig.config.observations, isEmpty);
  });

  test('exact drained unsaturated owner snapshot can support health', () {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: _profileId,
      session: session,
      artifact: artifact,
    );
    final exact = _provenance(session: session, artifact: artifact);
    final observations = [
      _observation('exact.example', provenance: exact),
    ];
    final scope = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: _config(
        observations: observations,
        observationTotal: 4,
        observationCoverage: RuntimeObservationCoverageView.exactOwnerSnapshot(
          owner: owner,
          returnedCount: 1,
          sourceTotal: 4,
          matchedRetainedTotal: 1,
          drainComplete: true,
          retentionSaturated: false,
          snapshotStateVersion: _version(),
          snapshotId: 'ros1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
          snapshotAt: 1000,
          pageCount: 1,
        ),
        metricSampleCoverage:
            RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
          owner: owner,
          returnedCount: 0,
          sourceTotal: 0,
          matchedRetainedTotal: 0,
          drainComplete: true,
          retentionSaturated: false,
          snapshotStateVersion: _version(),
          snapshotId: 'rms1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
          snapshotAt: 1000,
          pageCount: 1,
        ),
      ),
      tunnelStatus: _status(session: session, artifact: artifact),
    );

    expect(scope.canConcludeHealthy, isTrue);
    expect(scope.healthConclusionReason, 'supported');
    expect(scope.sourceObservationRetentionSaturationKnown, isTrue);
    expect(scope.sourceObservationRetentionSaturated, isFalse);
    expect(scope.scopedObservationRetainedTotal, 1);
    expect(scope.excludedObservationCount, 3);
  });

  test('non-canonical active Host owner is unavailable instead of throwing',
      () {
    final session = TunnelSessionCursorView(
      opaqueId: 'legacy-session-ref',
      generation: 2,
      revision: 3,
      updatedAt: 1000,
    );
    final artifact = _artifact();

    final scope = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: _config(),
      tunnelStatus: _status(session: session, artifact: artifact),
    );

    expect(scope.hasCurrentTunnelOwner, isFalse);
    expect(
      scope.scopeReason,
      'unavailable_non_canonical_current_owner',
    );
    expect(scope.canConcludeHealthy, isFalse);
  });

  test('complete independent owner streams remain visible without joint health',
      () {
    final session = _session();
    final artifact = _artifact();
    final owner = RuntimeEvidenceOwner(
      profileId: _profileId,
      session: session,
      artifact: artifact,
    );
    final exact = _provenance(session: session, artifact: artifact);
    for (final metricGeneration in [8, 9]) {
      final observations = RuntimeObservationCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 1,
        sourceTotal: 1,
        matchedRetainedTotal: 1,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: CoreStateVersionView(
          lineage: _version().lineage,
          generation: 8,
        ),
        snapshotId: 'ros1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1000,
        pageCount: 1,
      );
      final metrics = RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 0,
        sourceTotal: 0,
        matchedRetainedTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: CoreStateVersionView(
          lineage: _version().lineage,
          generation: metricGeneration,
        ),
        snapshotId: 'rms1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1001,
        pageCount: 1,
      );
      final scope = scopeRuntimeEvidenceToCurrentTunnelSession(
        config: _config(
          observations: [_observation('visible.example', provenance: exact)],
          observationCoverage: observations,
          metricSampleCoverage: metrics,
        ),
        tunnelStatus: _status(session: session, artifact: artifact),
      );
      expect(scope.config.observations.single.host, 'visible.example');
      expect(scope.observationCoverage, same(observations));
      expect(scope.metricSampleCoverage, same(metrics));
      expect(scope.scopedObservationRetainedTotalKnown, isTrue);
      expect(scope.hasIndependentCoreSnapshots, isTrue);
      expect(scope.hasCoherentCoreEvidenceSnapshot, isFalse);
      expect(scope.canConcludeHealthy, isFalse);
      expect(scope.healthConclusionReason,
          'insufficient_independent_core_snapshots');
    }
  });
}

RuntimeConfigView _config({
  String profileId = _profileId,
  RoutingPolicyBundleView? routingPolicy,
  List<RuntimeObservationView> observations = const [],
  int? observationTotal,
  List<MetricSampleView> metricSamples = const [],
  int? metricSampleTotal,
  RuntimeObservationCoverageView? observationCoverage,
  RuntimeMetricSampleCoverageView? metricSampleCoverage,
}) =>
    RuntimeConfigView(
      profileId: profileId,
      stateVersion: _version(),
      runtimePolicy: RuntimePolicyView(
        enabled: true,
        candidatePaths: const [],
        strategy: 'balanced',
        logLevel: 'error',
        cacheTtlSeconds: 604800,
        suspectThreshold: 2,
        probeTimeoutMs: 5000,
        probeExpected: 'auto',
        bandwidthBytes: 512 * 1024,
      ),
      routingPolicy: routingPolicy,
      availablePaths: const [],
      ruleOverlays: const [],
      decisionCache: const [],
      observations: observations,
      observationTotal: observationTotal ?? observations.length,
      metricSamples: metricSamples,
      metricSampleTotal: metricSampleTotal ?? metricSamples.length,
      observationCoverage: observationCoverage,
      metricSampleCoverage: metricSampleCoverage,
    );

RoutingPolicyBundleView _routingPolicy() {
  final policy = RuntimePolicyView(
    enabled: true,
    candidatePaths: const [],
    strategy: 'balanced',
    logLevel: 'error',
    cacheTtlSeconds: 604800,
    suspectThreshold: 2,
    probeTimeoutMs: 5000,
    probeExpected: 'auto',
    bandwidthBytes: 512 * 1024,
  );
  return RoutingPolicyBundleView(
    profileId: _profileId,
    mode: RoutingPolicyModeView.builtIn,
    builtIn: const BuiltInPolicyRefView(
      id: 'smart-balanced-v1',
      version: 1,
    ),
    runtimePolicy: policy,
    dynamicRulesEnabled: true,
    policySha256:
        'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    resolvedProfileContentSha256:
        'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    compatibility: RoutingPolicyCompatibilityView.applicable,
    issues: const [],
    migrationState: RoutingPolicyMigrationStateView.adopted,
  );
}

TunnelStatusView _status({
  required TunnelSessionCursorView session,
  required TunnelArtifactIdentityView? artifact,
  TunnelLifecycleStateView state = TunnelLifecycleStateView.running,
  int? activeSince,
}) =>
    TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: state,
        session: state == TunnelLifecycleStateView.stopped
            ? const TunnelSessionIdentityView.absent()
            : TunnelSessionIdentityView.session(session),
        profileId: _profileId,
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
      runtime: TunnelRuntimeView(
        transition: const TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
        activeSince: activeSince,
      ),
    );

RuntimeEvidenceProvenanceView _provenance({
  String profileId = _profileId,
  required TunnelSessionCursorView session,
  required TunnelArtifactIdentityView artifact,
}) =>
    RuntimeEvidenceProvenanceView(
      profileId: profileId,
      tunnelSession: session,
      tunnelArtifact: artifact,
      producerOpaqueId: 'rm1:dddddddddddddddddddddddddddddddd',
      producerGeneration: 1,
      producerKind: 'connection_monitor',
    );

RuntimeObservationView _observation(
  String host, {
  required RuntimeEvidenceProvenanceView? provenance,
  int observedAt = 1,
}) =>
    RuntimeObservationView(
      state: 'closed',
      host: host,
      destination: '$host:443',
      rule: 'MATCH',
      outbound: 'DIRECT',
      outboundType: 'direct',
      chain: const ['DIRECT'],
      uploadBytes: 1,
      downloadBytes: 1,
      createdAt: observedAt,
      observedAt: observedAt,
      closedAt: observedAt,
      suspect: false,
      reason: '',
      provenance: provenance,
    );

MetricSampleView _metric(
  String host, {
  required RuntimeEvidenceProvenanceView? provenance,
  int recordedAt = 1,
}) =>
    MetricSampleView(
      matchKind: 'DOMAIN',
      matchValue: host,
      path: PathRefView(type: 'direct', name: ''),
      success: true,
      latencyMs: 1,
      throughputBps: 1,
      transferBytes: 1,
      failureReason: '',
      recordedAt: recordedAt,
      provenance: provenance,
    );

TunnelSessionCursorView _session({
  int revision = 3,
  int updatedAt = 1000,
}) =>
    TunnelSessionCursorView(
      opaqueId: _sessionId,
      generation: 2,
      revision: revision,
      updatedAt: updatedAt,
    );

TunnelArtifactIdentityView _artifact({
  String hash = _artifactHash,
}) =>
    TunnelArtifactIdentityView(
      configSha256: hash,
      sourceStateVersion: _version(),
      smartRouting: true,
    );

CoreStateVersionView _version() => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 7,
    );
