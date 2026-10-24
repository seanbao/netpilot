import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';

import 'control_v1_test_support.dart';

const selectorProfileYaml = '''
proxies:
  - {name: Edge West, type: ss, server: west.example.test, port: 443, cipher: aes-128-gcm, password: fixture}
  - {name: Edge Japan, type: ss, server: japan.example.test, port: 443, cipher: aes-128-gcm, password: fixture}
  - {name: Edge EU, type: ss, server: eu.example.test, port: 443, cipher: aes-128-gcm, password: fixture}
  - {name: Edge East, type: ss, server: east.example.test, port: 443, cipher: aes-128-gcm, password: fixture}
proxy-groups:
  - name: Gateway
    type: select
    proxies: [Edge West, Edge Japan, Edge EU, Edge East]
    default-selected: Edge Japan
rules:
  - MATCH,Gateway
''';

const providerSelectorProfileYaml = '''
proxy-providers:
  Subscription:
    type: inline
    payload:
      - {name: Provider One, type: socks5, server: one.example.test, port: 1080}
      - {name: Provider Two, type: socks5, server: two.example.test, port: 1080}
proxy-groups:
  - name: Gateway
    type: select
    use: [Subscription]
    default-selected: Provider One
rules:
  - MATCH,Gateway
''';

final selectorFixtureGroup = ProxyGroupView(
  name: 'Gateway',
  type: 'select',
  proxies: const ['Edge West', 'Edge Japan', 'Edge EU', 'Edge East'],
  defaultSelected: 'Edge Japan',
);

PathProbeResultView selectorProbeFixture({
  RuntimeEvidenceOwner? owner,
  List<PathProbeItemView>? measurements,
}) =>
    PathProbeResultView(
      profileId: owner?.profileId ?? 'p',
      url: 'https://example.test/probe',
      expected: '204',
      pathSource: 'available_paths',
      recordSamples: true,
      samplesRecorded: true,
      sampleCount: 4,
      sampleError: '',
      cacheUpdated: false,
      reloadRequested: false,
      pathCountTotal: 4,
      maxPaths: 4,
      pathsTruncated: false,
      provenance: owner == null
          ? null
          : RuntimeEvidenceProvenanceView(
              profileId: owner.profileId,
              tunnelSession: owner.session,
              tunnelArtifact: owner.artifact,
              producerOpaqueId: 'mp1:${'a' * 32}',
              producerGeneration: 1,
              producerKind: 'manual_probe',
            ),
      results: measurements ??
          [
            for (final (name, delay, error) in const [
              ('Edge West', 118, ''),
              ('Edge Japan', 34, ''),
              ('Edge EU', -1, 'timeout'),
              ('Edge East', -1, 'connection refused'),
            ])
              PathProbeItemView(
                path: PathRefView(type: 'node', name: name),
                tag: name,
                ok: error.isEmpty,
                delayMs: delay,
                statusCode: error.isEmpty ? 204 : 0,
                expected: '204',
                error: error,
              ),
          ],
    );

typedef SelectorCall = ({
  String profileId,
  String configurationRevision,
  BigInt controlRevision,
  SelectorGroupSelectionAction action,
  bool? closeExisting,
});

class RecordingSelectorClient extends MockNetPilotControlV1Client {
  RecordingSelectorClient({super.liveSelectorMembers})
      : super(hostBinding: testControlV1HostBinding());

  final calls = <SelectorCall>[];
  final operations = <String>[];
  final runtimeLimits = <(int, int, int)>[];
  Future<void>? beforeSelection;
  Future<LiveSelectorGroupsView> Function(LiveSelectorGroupsView)?
      afterLiveRead;
  Future<RuntimeConfigView> Function(RuntimeConfigView)? afterRuntimeRead;

  @override
  Future<LiveSelectorGroupsView> readLiveSelectorGroups(
      {String? profileId}) async {
    operations.add('OP167');
    final live = await super.readLiveSelectorGroups(profileId: profileId);
    return afterLiveRead?.call(live) ?? live;
  }

  @override
  Future<SelectorGroupSelectionCommit> setSelectorGroupSelection(
    String profileId, {
    required String expectedConfigurationRevision,
    required BigInt expectedControlRevision,
    required SelectorGroupSelectionAction action,
    bool? closeExistingConnections,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    operations.add('OP166');
    calls.add((
      profileId: profileId,
      configurationRevision: expectedConfigurationRevision,
      controlRevision: expectedControlRevision,
      action: action,
      closeExisting: closeExistingConnections,
    ));
    if (beforeSelection case final barrier?) await barrier;
    return super.setSelectorGroupSelection(
      profileId,
      expectedConfigurationRevision: expectedConfigurationRevision,
      expectedControlRevision: expectedControlRevision,
      action: action,
      closeExistingConnections: closeExistingConnections,
      resumeHandle: resumeHandle,
    );
  }

  @override
  Future<RuntimeConfigView> getRuntimeConfig(String profileId,
      {required int observationLimit,
      required int metricSampleLimit,
      required int changeHistoryLimit}) async {
    operations.add('OP110');
    runtimeLimits
        .add((observationLimit, metricSampleLimit, changeHistoryLimit));
    final runtime = await super.getRuntimeConfig(profileId,
        observationLimit: observationLimit,
        metricSampleLimit: metricSampleLimit,
        changeHistoryLimit: changeHistoryLimit);
    return afterRuntimeRead?.call(runtime) ?? runtime;
  }
}
