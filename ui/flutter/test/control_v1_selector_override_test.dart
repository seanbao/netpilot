import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/models.dart';

import 'support/control_v1_test_support.dart';

const _operation = common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION;
const _liveRead = common.Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS;

void main() {
  setUp(MockBridge.reset);

  for (final fixture in ['running', 'stopped']) {
    test('live selector binary read and Host capability for $fixture',
        () async {
      final input = pb.RequestEnvelope()
        ..mergeFromProto3Json(_fixture(fixture, 'request',
            operation: 'read_live_selector_groups'));
      final result = pb.ResponseEnvelope()
        ..mergeFromProto3Json(_fixture(fixture, 'response',
            operation: 'read_live_selector_groups'));
      final expected = input.execute.readLiveSelectorGroups;
      final client = NetPilotControlV1Client(
        nowMs: () => result.completedUnixMs.toInt(),
        hostBinding: ControlV1HostBinding(
          inlineProfileSourceName: 'test-inline',
          negotiationTimeout: const Duration(seconds: 5),
          platform: common.Platform.PLATFORM_ANDROID,
          requiredOperations: const [
            common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
            common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
          ],
          optionalOperations: const [_liveRead],
          exchange: (bytes, _) async {
            final request = pb.RequestEnvelope.fromBuffer(bytes);
            final response = pb.ResponseEnvelope(
              protocolVersion: netPilotProtocolVersion,
              schemaFingerprint: netPilotSchemaFingerprint,
              requestId: request.requestId,
              completedUnixMs: result.completedUnixMs,
            );
            if (request.hasNegotiate()) {
              response.negotiate = _negotiate(request.negotiate);
            } else {
              expect(request.hasMutationRef(), isFalse);
              expect(request.execute.readLiveSelectorGroups, expected);
              response.execute = result.execute;
            }
            return response.writeToBuffer();
          },
        ),
      );
      final snapshot = await client.readLiveSelectorGroups(
          profileId: expected.hasProfileId() ? expected.profileId : null);
      expect(snapshot.tunnelRunning, fixture == 'running');
      if (fixture == 'running') {
        expect(snapshot.proxyRevision, BigInt.from(29));
        expect(snapshot.groups.keys, ['Subscription']);
        expect(snapshot.groups.values.single.now, 'provider-two');
        expect(snapshot.groups.values.single.effectiveMembers,
            ['provider-one', 'provider-two']);
        expect(snapshot.groups.values.single.memberLatencyMs,
            {'provider-two': 31});
      } else {
        expect(snapshot.groups, isEmpty);
        expect(snapshot.ownerEpoch, isEmpty);
        expect(snapshot.proxyRevision, BigInt.zero);
      }
    });
  }

  test('selector actions preserve presence and unsigned fixture fingerprints',
      () async {
    final cases = {
      'select': const SelectorGroupSelectionAction.select(
          groupName: '自动 <&>', memberName: '香港-A'),
      'reset_group':
          const SelectorGroupSelectionAction.resetGroup(groupName: 'Auto'),
      'reset_all': const SelectorGroupSelectionAction.resetAll(),
    };
    for (final entry in cases.entries) {
      final input = pb.RequestEnvelope()
        ..mergeFromProto3Json(_fixture(entry.key, 'request'));
      final result = pb.ResponseEnvelope()
        ..mergeFromProto3Json(_fixture(entry.key, 'response'));
      final expected = input.execute.setSelectorGroupSelection;
      var sent = 0;
      final client = NetPilotControlV1Client(
        nowMs: () => input.mutationRef.createdUnixMs.toInt(),
        hostBinding: ControlV1HostBinding(
          inlineProfileSourceName: 'test-inline',
          negotiationTimeout: const Duration(seconds: 5),
          platform: common.Platform.PLATFORM_ANDROID,
          requiredOperations: const [
            common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
            common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
          ],
          optionalOperations: const [_operation],
          exchange: (bytes, _) async {
            final request = pb.RequestEnvelope.fromBuffer(bytes);
            final response = pb.ResponseEnvelope(
              protocolVersion: netPilotProtocolVersion,
              schemaFingerprint: netPilotSchemaFingerprint,
              requestId: request.requestId,
              completedUnixMs: result.completedUnixMs,
            );
            if (request.hasNegotiate()) {
              response.negotiate = _negotiate(request.negotiate);
            } else {
              sent++;
              expect(request.execute.setSelectorGroupSelection, expected);
              expect(request.mutationRef.operation, _operation);
              expect(request.mutationRef.payloadFingerprint,
                  input.mutationRef.payloadFingerprint);
              response.execute = result.execute.deepCopy()
                ..setSelectorGroupSelection.mutation.ref = request.mutationRef;
            }
            return response.writeToBuffer();
          },
        ),
      );
      final commit = await client.setSelectorGroupSelection(
        expected.profileId,
        expectedConfigurationRevision: expected.expectedConfigurationRevision,
        expectedControlRevision:
            BigInt.parse(expected.expectedControlRevision.toStringUnsigned()),
        action: entry.value,
        closeExistingConnections: expected.hasCloseExistingConnections()
            ? expected.closeExistingConnections
            : null,
      );
      expect(sent, 1);
      expect(
          commit.controlRevision.toString(),
          result.execute.setSelectorGroupSelection.controlRevision
              .toStringUnsigned());
      expect(
          commit.closeExistingConnections, expected.closeExistingConnections);
      expect(commit.appliesToNewConnections, isTrue);
    }
  });

  test('mock bridge commits, replays and clears immutable selector overrides',
      () async {
    const content = '''
proxy-groups:
  - name: Select
    type: select
    proxies: [DIRECT, REJECT]
    default-selected: DIRECT
rules:
  - MATCH,Select
''';
    final client = testMockControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved =
        await client.saveProfile(content, sourceName: 'selector.yaml');
    final id = saved.profileId;
    final profiles = await client.listProfiles();
    final detail = await client.getProfileDetail(id,
        expectedContentSha256: profiles.profiles.single.contentSha256);
    final group = detail.profile.proxyGroups.single;
    expect(group.proxies, ['DIRECT', 'REJECT']);
    expect(group.defaultSelected, 'DIRECT');
    expect(() => group.proxies.add('new'), throwsUnsupportedError);

    Future<RuntimeConfigView> read() => client.getRuntimeConfig(id,
        observationLimit: 1, metricSampleLimit: 1, changeHistoryLimit: 1);
    final before = await read();
    expect(before.selectorOverrides.controlRevision, BigInt.zero);

    Future<SelectorGroupSelectionCommit> select(
            {NetPilotMutationHandle? replay}) =>
        bridge.setSelectorGroupSelection(
          id,
          expectedConfigurationRevision: before.configurationRevision,
          expectedControlRevision: BigInt.zero,
          action: const SelectorGroupSelectionAction.select(
              groupName: 'Select', memberName: 'REJECT'),
          closeExistingConnections: false,
          resumeHandle: replay,
        );

    final commit = await select();
    final snapshot = await read();
    expect(snapshot.stateVersion, commit.stateVersion);
    expect(snapshot.configurationRevision, before.configurationRevision);
    expect(snapshot.selectorOverrides.selections, {'Select': 'REJECT'});
    expect(() => snapshot.selectorOverrides.selections.clear(),
        throwsUnsupportedError);
    expect(snapshot.copyWith().selectorOverrides,
        same(snapshot.selectorOverrides));
    final replay = await select(replay: commit.handle);
    expect(replay.controlRevision, commit.controlRevision);
    expect(replay.stateVersion, commit.stateVersion);
    expect((await client.queryMutation(commit.handle)).state,
        common.MutationState.MUTATION_STATE_COMMITTED);

    await bridge.setSelectorGroupSelection(
      id,
      expectedConfigurationRevision: before.configurationRevision,
      expectedControlRevision: commit.controlRevision,
      action: const SelectorGroupSelectionAction.resetAll(),
    );
    final reset = await read();
    expect(reset.selectorOverrides.controlRevision, BigInt.two);
    expect(reset.selectorOverrides.selections, isEmpty);
    await expectLater(
        select(),
        throwsA(isA<NetPilotControlV1Exception>().having((error) => error.code,
            'code', common.ErrorCode.ERROR_CODE_CONFLICT)));
    expect(
        (await client.getProfileContent(id,
                expectedContentSha256: detail.profile.contentSha256))
            .content,
        content);
  });
}

Map<String, dynamic> _fixture(String action, String envelope,
        {String operation = 'set_selector_group_selection'}) =>
    jsonDecode(File(
            '../../contracts/netpilot/v1/testdata/$operation/$action.$envelope.json')
        .readAsStringSync()) as Map<String, dynamic>;

common.NegotiateResponse _negotiate(common.NegotiateRequest request) =>
    common.NegotiateResponse(
      selectedProtocolVersion: netPilotProtocolVersion,
      schemaFingerprint: netPilotSchemaFingerprint,
      platform: request.platform,
      platformVersion: 'test',
      coreVersion: 'test',
      features: const ['binary_exchange'],
      limits: common.TransportLimits(
          maxRequestBytes: 65536,
          maxResponseBytes: 65536,
          maxInFlightRequests: 1,
          defaultDeadlineMs: 5000),
      operations: request.requestedOperations
          .map((operation) => common.OperationCapability(
                operation: operation,
                enabled: true,
                owner: operation == _liveRead
                    ? common.OperationOwner.OPERATION_OWNER_PLATFORM_HOST
                    : common.OperationOwner.OPERATION_OWNER_CORE,
                mutationRefRequired: operation == _operation,
                maxRequestBytes: 65536,
                maxResponseBytes: 65536,
                tunnelArtifactHostExecutionCapability: const {
                  common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
                  common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
                }.contains(operation)
                    ? testTunnelArtifactHostExecutionCapability()
                    : null,
              )),
    );
