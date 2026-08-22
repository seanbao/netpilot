import 'dart:io';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

void main() {
  test(
    'Dart bindings preserve fingerprint, optional, enum, and oneof semantics',
    () {
      final descriptor =
          File('../../contracts/netpilot/v1/schema.pb').readAsBytesSync();
      final expectedFingerprint = 'sha256:${sha256.convert(descriptor)}';
      expect(netPilotSchemaFingerprint, expectedFingerprint);
      expect(netPilotProtocolVersion, 1);
      final save = SaveProfileRequest(
        sourceName: 'saved.yaml',
        contentDescriptor: ProfileContentDescriptor(
          contentSizeBytes: Int64(9),
          contentSha256:
              'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
        ),
      );
      expect(save.hasProfileId(), isFalse);
      save
        ..profileId = 'profile_000102030405060708090a0b0c0d0e0f'
        ..expectedProfileContentSha256 =
            'sha256:abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789';
      final saveDecoded = SaveProfileRequest.fromBuffer(save.writeToBuffer());
      expect(saveDecoded.hasProfileId(), isTrue);
      expect(saveDecoded.hasExpectedProfileContentSha256(), isTrue);
      expect(
        saveDecoded.profileId,
        'profile_000102030405060708090a0b0c0d0e0f',
      );
      final owner = ProfileCatalogMutationOwner(
        catalogStateVersion: StateVersion(
          lineage: 's1:11111111111111111111111111111111',
          generation: Int64(7),
        ),
        catalogActiveProfileId: saveDecoded.profileId,
        summary: ProfileSummary(
          id: saveDecoded.profileId,
          sourceName: 'saved.yaml',
          engine: 'mihomo',
          contentSizeBytes: Int64(9),
          contentSha256: saveDecoded.expectedProfileContentSha256,
          active: true,
        ),
      );
      final rename = RenameProfileRequest(
        profileId: saveDecoded.profileId,
        sourceName: 'renamed.yaml',
        owner: owner,
      );
      final renameDecoded =
          RenameProfileRequest.fromBuffer(rename.writeToBuffer());
      expect(renameDecoded.owner.catalogStateVersion.generation, Int64(7));
      expect(renameDecoded.owner.catalogActiveProfileId, saveDecoded.profileId);
      expect(
        renameDecoded.owner.summary.contentSha256,
        saveDecoded.expectedProfileContentSha256,
      );
      final delete = DeleteProfileRequest(
        profileId: saveDecoded.profileId,
        owner: owner,
      );
      final deleteDecoded =
          DeleteProfileRequest.fromBuffer(delete.writeToBuffer());
      expect(deleteDecoded.owner.summary.id, saveDecoded.profileId);
      final list = ListProfilesRequest(
        pageSize: 2,
        minimumStateVersion: StateVersion(
          lineage: 's1:11111111111111111111111111111111',
          generation: Int64(8),
        ),
      );
      final listDecoded = ListProfilesRequest.fromBuffer(list.writeToBuffer());
      expect(listDecoded.hasMinimumStateVersion(), isTrue);
      expect(listDecoded.minimumStateVersion.generation, Int64(8));
      expect(Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT.value, 109);
      expect(
        TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_TUN.value,
        1,
      );
      expect(
        TunnelArtifactDNSCaptureMode
            .TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK.value,
        1,
      );
      expect(
        TunnelArtifactRuleSetPolicy
            .TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE.value,
        2,
      );
      expect(Operation.OPERATION_RECOVER_TUNNEL_SESSION.value, 215);
      expect(Operation.OPERATION_GET_HOST_DIAGNOSTICS.value, 218);
      expect(
        Operation.OPERATION_RECONCILE_EXPIRED_DECISION_CACHES.value,
        122,
      );
      expect(Operation.OPERATION_GET_PROFILE_CONTENT.value, 124);
      expect(Operation.OPERATION_PUT_PROFILE_CONTENT.value, 125);
      expect(Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT.value, 126);
      expect(Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS.value, 127);
      expect(Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES.value, 128);
      expect(Operation.OPERATION_LIST_RUNTIME_CHANGES.value, 129);
      expect(Operation.OPERATION_GET_PROFILE_DETAIL.value, 130);
      expect(Operation.OPERATION_LIST_BUILT_IN_POLICIES.value, 131);
      expect(
        Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY.value,
        132,
      );
      expect(
        RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED.value,
        3,
      );
      expect(
        TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING.value,
        2,
      );
      expect(
        TunnelArtifactTunExecutionMode
            .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD.value,
        1,
      );

      final executionSummary = TunnelArtifactExecutionSummary(
        mihomo: MihomoExecutionSummary(
          tunExecutionMode: TunnelArtifactTunExecutionMode
              .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
          firstMatchRuleTarget: 'DIRECT',
        ),
      );
      expect(
        executionSummary.whichEngine(),
        TunnelArtifactExecutionSummary_Engine.mihomo,
      );
      expect(executionSummary.mihomo.hasFirstMatchRuleTarget(), isTrue);
      expect(executionSummary.mihomo.firstMatchRuleTarget, 'DIRECT');

      final envelope = RequestEnvelope();
      expect(envelope.hasProtocolVersion(), isFalse);
      envelope.protocolVersion = 0;
      expect(envelope.hasProtocolVersion(), isTrue);

      envelope.negotiate = NegotiateRequest(clientName: 'dart-ui');
      expect(envelope.whichRequest(), RequestEnvelope_Request.negotiate);
      expect(envelope.hasNegotiate(), isTrue);
      envelope.cancel = CancelRequest(targetRequestId: 'request-1');
      expect(envelope.whichRequest(), RequestEnvelope_Request.cancel);
      expect(envelope.hasNegotiate(), isFalse);

      final decoded = RequestEnvelope.fromBuffer(envelope.writeToBuffer());
      expect(decoded.hasProtocolVersion(), isTrue);
      expect(decoded.whichRequest(), RequestEnvelope_Request.cancel);
      expect(decoded.cancel.targetRequestId, 'request-1');

      final status = TunnelStatusResponse();
      expect(status.hasLifecycle(), isFalse);
      status.lifecycle = TunnelLifecycleSnapshot(
        artifactApply: TunnelArtifactApplySnapshot(
          state: TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
          targetCoreStateVersion: StateVersion(
            lineage: 's1:11111111111111111111111111111111',
            generation: Int64(7),
          ),
        ),
      );
      expect(status.hasLifecycle(), isTrue);
      expect(
        status.lifecycle.artifactApply.hasTargetCoreStateVersion(),
        isTrue,
      );
      expect(
        status.lifecycle.artifactApply.hasAppliedCoreStateVersion(),
        isFalse,
      );

      final hostExecution = TunnelArtifactHostExecutionCapability(
        capabilityId: 'netpilot.test.tun',
        revision: 1,
        platform: Platform.PLATFORM_LINUX,
        ingressMode: TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_TUN,
        tun: TunnelArtifactTunExecutionCapability(
          addresses: const ['10.0.0.1/30'],
          mtu: 1500,
          dnsCaptureMode: TunnelArtifactDNSCaptureMode
              .TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
          dnsAddresses: const ['10.0.0.2'],
          autoRoute: false,
          strictRoute: false,
        ),
        routeAutoDetectInterface: false,
        ruleSetPolicy: TunnelArtifactRuleSetPolicy
            .TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED,
        ownerRuleResolution: TunnelArtifactOwnerRuleResolution
            .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
      );
      final prepare = PrepareTunnelArtifactRequest(
        profileId: 'profile-1',
        hostExecutionCapability: hostExecution,
      );
      final prepareDecoded = PrepareTunnelArtifactRequest.fromBuffer(
        prepare.writeToBuffer(),
      );
      expect(prepareDecoded.hasHostExecutionCapability(), isTrue);
      expect(prepareDecoded.hostExecutionCapability.platform,
          Platform.PLATFORM_LINUX);
      expect(prepareDecoded.hostExecutionCapability.tun.hasAutoRoute(), isTrue);
      expect(prepareDecoded.hostExecutionCapability.tun.autoRoute, isFalse);
      expect(
        prepareDecoded.hostExecutionCapability.hasRouteAutoDetectInterface(),
        isTrue,
      );
      expect(
        prepareDecoded.hostExecutionCapability.routeAutoDetectInterface,
        isFalse,
      );
      expect(
        prepareDecoded.hostExecutionCapability.ownerRuleResolution,
        TunnelArtifactOwnerRuleResolution
            .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
      );

      final contentRequest = ExecuteRequest(
        getProfileContent: GetProfileContentRequest(
          profileId: 'profile_000102030405060708090a0b0c0d0e0f',
          expectedContentSha256:
              'sha256:1111111111111111111111111111111111111111111111111111111111111111',
        ),
      );
      expect(
        contentRequest.whichOperation(),
        ExecuteRequest_Operation.getProfileContent,
      );
      expect(contentRequest.hasListProfiles(), isFalse);
      final contentResponse = ExecuteResponse(
        getProfileContent: GetProfileContentResponse(
          profileId: 'profile_000102030405060708090a0b0c0d0e0f',
          content: 'raw\n',
        ),
      );
      expect(
        contentResponse.whichResult(),
        ExecuteResponse_Result.getProfileContent,
      );
      expect(contentResponse.getProfileContent.content, 'raw\n');

      final detailRequest = ExecuteRequest(
        getProfileDetail: GetProfileDetailRequest(
          profileId: 'profile_000102030405060708090a0b0c0d0e0f',
          expectedContentSha256:
              'sha256:1111111111111111111111111111111111111111111111111111111111111111',
          minimumStateVersion: StateVersion(
            lineage: 's1:11111111111111111111111111111111',
            generation: Int64(8),
          ),
        ),
      );
      expect(
        detailRequest.whichOperation(),
        ExecuteRequest_Operation.getProfileDetail,
      );
      expect(detailRequest.getProfileDetail.hasMinimumStateVersion(), isTrue);
      expect(detailRequest.hasGetProfileContent(), isFalse);
      final detailResponse = ExecuteResponse(
        getProfileDetail: GetProfileDetailResponse(
          profile: Profile(
            id: 'profile_000102030405060708090a0b0c0d0e0f',
            sourceName: 'profile.yaml',
            engine: 'mihomo',
          ),
          updatedUnixSeconds: Int64(1),
          stateVersion: StateVersion(
            lineage: 's1:11111111111111111111111111111111',
            generation: Int64(8),
          ),
        ),
      );
      expect(
        detailResponse.whichResult(),
        ExecuteResponse_Result.getProfileDetail,
      );
      expect(detailResponse.getProfileDetail.hasProfile(), isTrue);
      expect(detailResponse.getProfileDetail.hasStateVersion(), isTrue);
    },
  );
}
