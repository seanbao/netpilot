import 'package:netpilot/bridge/models.dart';

RuntimeEvidenceOwner runtimeEvidenceOwnerFixture({
  String profileId = 'profile-a',
  String sessionOpaqueId =
      'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  int sessionGeneration = 1,
  int sessionRevision = 1,
  int sessionUpdatedAt = 1000,
  String artifactSha256 =
      'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
  String coreLineage = 's1:11111111111111111111111111111111',
  int coreGeneration = 1,
  bool smartRouting = true,
}) =>
    RuntimeEvidenceOwner(
      profileId: profileId,
      session: TunnelSessionCursorView(
        opaqueId: sessionOpaqueId,
        generation: sessionGeneration,
        revision: sessionRevision,
        updatedAt: sessionUpdatedAt,
      ),
      artifact: TunnelArtifactIdentityView(
        configSha256: artifactSha256,
        sourceStateVersion: CoreStateVersionView(
          lineage: coreLineage,
          generation: coreGeneration,
        ),
        smartRouting: smartRouting,
      ),
    );

RuntimeEvidenceProvenanceView runtimeEvidenceProvenanceFixture(
  RuntimeEvidenceOwner owner, {
  bool recordSamples = true,
  int producerGeneration = 1,
}) =>
    RuntimeEvidenceProvenanceView(
      profileId: owner.profileId,
      tunnelSession: owner.session,
      tunnelArtifact: owner.artifact,
      producerOpaqueId: recordSamples
          ? 'mp1:cccccccccccccccccccccccccccccccc'
          : 'sp1:dddddddddddddddddddddddddddddddd',
      producerGeneration: producerGeneration,
      producerKind: recordSamples ? 'manual_probe' : 'startup_self_test',
    );

TunnelStatusView runningTunnelStatusFixtureForOwner(
  RuntimeEvidenceOwner owner, {
  int hostGeneration = 1,
  int activeSince = 1000,
  int controlPort = 39100,
}) =>
    TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: TunnelLifecycleStateView.running,
        session: TunnelSessionIdentityView.session(owner.session),
        hostStateVersion: HostStateVersionView(
          lineage: 'h1:11111111111111111111111111111111',
          generation: hostGeneration,
        ),
        artifactApply: TunnelArtifactApplyView.checked(
          state: TunnelArtifactApplyStateView.applied,
          targetCoreStateVersion: owner.artifact.sourceStateVersion,
          appliedCoreStateVersion: owner.artifact.sourceStateVersion,
          desiredArtifact: owner.artifact,
          appliedArtifact: owner.artifact,
        ),
        profileId: owner.profileId,
      ),
      runtime: TunnelRuntimeView(
        transition: const TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
        controlEndpointActive: true,
        controlEndpoint: TunnelControlEndpointView(
          host: '127.0.0.1',
          port: controlPort,
        ),
        activeSince: activeSince,
      ),
    );

PathProbeResultView pathProbeResultFixtureForOwner(
  RuntimeEvidenceOwner owner, {
  String url = 'https://example.com/generate_204',
  bool recordSamples = true,
  bool samplesRecorded = false,
  int sampleCount = 0,
}) =>
    PathProbeResultView(
      profileId: owner.profileId,
      url: url,
      expected: '200-599',
      pathSource: 'available_paths',
      recordSamples: recordSamples,
      samplesRecorded: samplesRecorded,
      sampleCount: sampleCount,
      sampleError: '',
      cacheUpdated: samplesRecorded,
      reloadRequested: samplesRecorded,
      pathCountTotal: 1,
      maxPaths: 16,
      pathsTruncated: false,
      results: [
        PathProbeItemView(
          path: PathRefView(type: 'direct', name: 'DIRECT'),
          tag: 'direct',
          ok: true,
          delayMs: 20,
          statusCode: 204,
          expected: '200-599',
          error: '',
        ),
      ],
      provenance: runtimeEvidenceProvenanceFixture(
        owner,
        recordSamples: recordSamples,
      ),
    );
