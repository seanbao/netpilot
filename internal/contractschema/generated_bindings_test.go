package contractschema

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestGoBindingsPreserveCatalogOnlyStatusWithoutGlobalPath(t *testing.T) {
	installed, empty := true, false
	const catalog = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	for _, tc := range []struct {
		name   string
		status *contractv1.AdaptiveRoutePlanStatus
	}{
		{name: "owner_unobserved"},
		{name: "observed_no_snapshot", status: &contractv1.AdaptiveRoutePlanStatus{Installed: &empty}},
		{name: "catalog_templates_targets_overlays", status: &contractv1.AdaptiveRoutePlanStatus{
			Installed: &installed, DefaultEntryAbsent: true, CatalogIdentitySha256: catalog,
			PlanCount: 6, TemplateCount: 2, TargetPlanCount: 3, OverlayPlanCount: 1,
		}},
		// An all-REJECT catalog is an installed snapshot with no executable
		// plan. Its explicit default absence must survive zero-value omission.
		{name: "catalog_reject_only", status: &contractv1.AdaptiveRoutePlanStatus{
			Installed: &installed, DefaultEntryAbsent: true, CatalogIdentitySha256: catalog,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := &contractv1.RuntimeMonitorStatus{AdaptiveRoutePlan: tc.status}
			wire, err := proto.Marshal(original)
			if err != nil {
				t.Fatal(err)
			}
			var decoded contractv1.RuntimeMonitorStatus
			if err := proto.Unmarshal(wire, &decoded); err != nil {
				t.Fatal(err)
			}
			got := decoded.GetAdaptiveRoutePlan()
			if tc.status == nil {
				if got != nil {
					t.Fatal("unobserved owner became an observed empty snapshot")
				}
				return
			}
			if got == nil || got.Installed == nil || got.GetInstalled() != tc.status.GetInstalled() {
				t.Fatalf("observed installed state lost optional presence: %v", got)
			}
			if got.GetPrimary() != nil || got.GetSecondary() != nil {
				t.Fatal("catalog-only status fabricated a global path")
			}
			if got.GetDefaultEntryAbsent() != tc.status.GetDefaultEntryAbsent() || got.GetCatalogIdentitySha256() != tc.status.GetCatalogIdentitySha256() {
				t.Fatalf("catalog identity/default-absence meaning lost: %v", got)
			}
			if got.GetTemplateCount() != tc.status.GetTemplateCount() || got.GetTargetPlanCount() != tc.status.GetTargetPlanCount() || got.GetOverlayPlanCount() != tc.status.GetOverlayPlanCount() || got.GetPlanCount() != tc.status.GetPlanCount() {
				t.Fatalf("independent catalog plan populations changed: %v", got)
			}
		})
	}
}

func TestGoBindingsPreserveFingerprintPresenceEnumAndOneof(t *testing.T) {
	descriptorHash := sha256.Sum256(readFile(t, schemaRoot+"/schema.pb"))
	expectedFingerprint := "sha256:" + hex.EncodeToString(descriptorHash[:])
	if contractv1.SchemaFingerprint != expectedFingerprint {
		t.Fatalf("generated schema fingerprint = %q, want %q", contractv1.SchemaFingerprint, expectedFingerprint)
	}
	if contractv1.ProtocolVersion != protocolVersion {
		t.Fatalf("generated protocol version = %d, want %d", contractv1.ProtocolVersion, protocolVersion)
	}
	contentSize := uint64(1 << 20)
	contentHash := "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	contentDescriptor := &contractv1.ProfileContentDescriptor{
		ContentSizeBytes: &contentSize,
		ContentSha256:    &contentHash,
	}
	save := &contractv1.SaveProfileRequest{
		SourceName:        "saved.yaml",
		ContentDescriptor: contentDescriptor,
	}
	profileIDField := save.ProtoReflect().Descriptor().Fields().ByName("profile_id")
	if save.ProtoReflect().Has(profileIDField) {
		t.Fatal("unset SaveProfile profile_id unexpectedly has presence")
	}
	stableProfileID := "profile_000102030405060708090a0b0c0d0e0f"
	save.ProfileId = &stableProfileID
	saveWire, err := proto.Marshal(save)
	if err != nil {
		t.Fatalf("marshal SaveProfile optional identity: %v", err)
	}
	var saveDecoded contractv1.SaveProfileRequest
	if err := proto.Unmarshal(saveWire, &saveDecoded); err != nil {
		t.Fatalf("unmarshal SaveProfile optional identity: %v", err)
	}
	if !saveDecoded.ProtoReflect().Has(profileIDField) ||
		saveDecoded.GetProfileId() != stableProfileID {
		t.Fatal("generated Go binding lost SaveProfile profile_id presence")
	}
	owner := &contractv1.ProfileCatalogMutationOwner{
		CatalogStateVersion: &contractv1.StateVersion{
			Lineage:    "s1:11111111111111111111111111111111",
			Generation: 7,
		},
		CatalogActiveProfileId: stableProfileID,
		Summary: &contractv1.ProfileSummary{
			Id:            stableProfileID,
			SourceName:    "saved.yaml",
			Engine:        "mihomo",
			ConfigHash:    "config-hash",
			ContentSha256: contentHash,
		},
	}
	rename := &contractv1.RenameProfileRequest{
		ProfileId:  stableProfileID,
		SourceName: "renamed.yaml",
		Owner:      owner,
	}
	renameWire, err := proto.Marshal(rename)
	if err != nil {
		t.Fatalf("marshal RenameProfile owner: %v", err)
	}
	var renameDecoded contractv1.RenameProfileRequest
	if err := proto.Unmarshal(renameWire, &renameDecoded); err != nil {
		t.Fatalf("unmarshal RenameProfile owner: %v", err)
	}
	if renameDecoded.GetOwner().GetCatalogStateVersion().GetGeneration() != 7 ||
		renameDecoded.GetOwner().GetCatalogActiveProfileId() != stableProfileID ||
		renameDecoded.GetOwner().GetSummary().GetContentSha256() != contentHash {
		t.Fatal("generated Go binding lost RenameProfile catalogue owner")
	}
	deleteRequest := &contractv1.DeleteProfileRequest{
		ProfileId: stableProfileID,
		Owner:     owner,
	}
	deleteWire, err := proto.Marshal(deleteRequest)
	if err != nil {
		t.Fatalf("marshal DeleteProfile owner: %v", err)
	}
	var deleteDecoded contractv1.DeleteProfileRequest
	if err := proto.Unmarshal(deleteWire, &deleteDecoded); err != nil {
		t.Fatalf("unmarshal DeleteProfile owner: %v", err)
	}
	if deleteDecoded.GetOwner().GetSummary().GetId() != stableProfileID {
		t.Fatal("generated Go binding lost DeleteProfile catalogue owner")
	}
	list := &contractv1.ListProfilesRequest{
		PageSize: 2,
		MinimumStateVersion: &contractv1.StateVersion{
			Lineage:    "s1:11111111111111111111111111111111",
			Generation: 8,
		},
	}
	listWire, err := proto.Marshal(list)
	if err != nil {
		t.Fatalf("marshal ListProfiles causal fence: %v", err)
	}
	var listDecoded contractv1.ListProfilesRequest
	if err := proto.Unmarshal(listWire, &listDecoded); err != nil {
		t.Fatalf("unmarshal ListProfiles causal fence: %v", err)
	}
	if listDecoded.GetPageSize() != 2 ||
		listDecoded.GetMinimumStateVersion().GetGeneration() != 8 {
		t.Fatal("generated Go binding lost ListProfiles minimum StateVersion")
	}
	listResponse := &contractv1.ListProfilesResponse{
		ActiveProfileId: stableProfileID,
		Profiles: []*contractv1.ProfileSummary{
			{
				Id:                  stableProfileID,
				SourceName:          "saved.yaml",
				Engine:              "mihomo",
				ConfigHash:          "config-hash",
				ImportedUnixSeconds: 1,
				UpdatedUnixSeconds:  2,
				NodeCount:           3,
				ProxyGroupCount:     4,
				RuleCount:           5,
				WarningCount:        6,
				Active:              true,
				ContentSizeBytes:    contentSize,
				ContentSha256:       contentHash,
			},
		},
		StateVersion: &contractv1.StateVersion{
			Lineage:    "s1:11111111111111111111111111111111",
			Generation: 8,
		},
	}
	listResponseWire, err := proto.Marshal(listResponse)
	if err != nil {
		t.Fatalf("marshal ListProfiles summary response: %v", err)
	}
	var listResponseDecoded contractv1.ListProfilesResponse
	if err := proto.Unmarshal(listResponseWire, &listResponseDecoded); err != nil {
		t.Fatalf("unmarshal ListProfiles summary response: %v", err)
	}
	decodedSummary := listResponseDecoded.GetProfiles()[0]
	if decodedSummary.GetId() != stableProfileID ||
		decodedSummary.GetContentSha256() != contentHash ||
		decodedSummary.GetContentSizeBytes() != contentSize ||
		decodedSummary.GetNodeCount() != 3 ||
		!decodedSummary.GetActive() {
		t.Fatalf("generated Go binding lost OP105 profile summary: %#v", decodedSummary)
	}
	if got := contractv1.Operation_OPERATION_RECOVER_TUNNEL_SESSION.Number(); got != 215 {
		t.Fatalf("recover tunnel operation number = %d, want 215", got)
	}
	if got := contractv1.Operation_OPERATION_PREPARE_TUNNEL_ARTIFACT.Number(); got != 109 {
		t.Fatalf("prepare tunnel artifact operation number = %d, want 109", got)
	}
	if got := contractv1.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_TUN.Number(); got != 1 {
		t.Fatalf("TUN ingress mode number = %d, want 1", got)
	}
	if got := contractv1.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK.Number(); got != 1 {
		t.Fatalf("DNS hijack mode number = %d, want 1", got)
	}
	if got := contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED.Number(); got != 1 {
		t.Fatalf("self-contained ruleset policy number = %d, want 1", got)
	}
	if got := contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO.Number(); got != 2 {
		t.Fatalf("Mihomo tunnel artifact target number = %d, want 2", got)
	}
	if got := contractv1.TunnelArtifactTunExecutionMode_TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD.Number(); got != 1 {
		t.Fatalf("Host external-FD TUN execution mode number = %d, want 1", got)
	}
	if got := contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE.Number(); got != 2 {
		t.Fatalf("engine-managed remote ruleset policy number = %d, want 2", got)
	}
	if got := contractv1.Operation_OPERATION_RECONCILE_EXPIRED_DECISION_CACHES.Number(); got != 122 {
		t.Fatalf("expiry maintenance operation number = %d, want 122", got)
	}
	if got := contractv1.Operation_OPERATION_GET_PROFILE_CONTENT.Number(); got != 124 {
		t.Fatalf("profile content operation number = %d, want 124", got)
	}
	if got := contractv1.Operation_OPERATION_PUT_PROFILE_CONTENT.Number(); got != 125 {
		t.Fatalf("put profile content operation number = %d, want 125", got)
	}
	if got := contractv1.Operation_OPERATION_PREVIEW_PROFILE_ARTIFACT.Number(); got != 126 {
		t.Fatalf("preview profile artifact operation number = %d, want 126", got)
	}
	if got := contractv1.Operation_OPERATION_LIST_RUNTIME_OBSERVATIONS.Number(); got != 127 {
		t.Fatalf("runtime observation list operation number = %d, want 127", got)
	}
	if got := contractv1.Operation_OPERATION_LIST_RUNTIME_METRIC_SAMPLES.Number(); got != 128 {
		t.Fatalf("runtime metric sample list operation number = %d, want 128", got)
	}
	if got := contractv1.Operation_OPERATION_LIST_RUNTIME_CHANGES.Number(); got != 129 {
		t.Fatalf("runtime change list operation number = %d, want 129", got)
	}
	if got := contractv1.Operation_OPERATION_GET_PROFILE_DETAIL.Number(); got != 130 {
		t.Fatalf("profile detail operation number = %d, want 130", got)
	}
	if got := contractv1.Operation_OPERATION_LIST_BUILT_IN_POLICIES.Number(); got != 131 {
		t.Fatalf("built-in policy list operation number = %d, want 131", got)
	}
	if got := contractv1.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY.Number(); got != 132 {
		t.Fatalf("routing-policy adoption operation number = %d, want 132", got)
	}
	if got := contractv1.RuntimeMonitorConnectionState_RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED.Number(); got != 3 {
		t.Fatalf("runtime monitor connected state number = %d, want 3", got)
	}
	if got := contractv1.TunnelArtifactApplyState_TUNNEL_ARTIFACT_APPLY_STATE_FAILED.Number(); got != 4 {
		t.Fatalf("tunnel artifact apply failed state number = %d, want 4", got)
	}
	apply := &contractv1.TunnelArtifactApplySnapshot{}
	targetField := apply.ProtoReflect().Descriptor().Fields().ByName("target_core_state_version")
	if apply.ProtoReflect().Has(targetField) {
		t.Fatal("unset tunnel artifact apply target unexpectedly has presence")
	}
	apply.TargetCoreStateVersion = &contractv1.StateVersion{
		Lineage:    "s1:11111111111111111111111111111111",
		Generation: 1,
	}
	if !apply.ProtoReflect().Has(targetField) {
		t.Fatal("explicit tunnel artifact apply target version lost presence")
	}

	firstMatchTarget := "DIRECT"
	executionSummary := &contractv1.TunnelArtifactExecutionSummary{
		Engine: &contractv1.TunnelArtifactExecutionSummary_Mihomo{
			Mihomo: &contractv1.MihomoExecutionSummary{
				TunExecutionMode:     contractv1.TunnelArtifactTunExecutionMode_TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
				FirstMatchRuleTarget: &firstMatchTarget,
			},
		},
	}
	if executionSummary.GetMihomo() == nil ||
		executionSummary.GetMihomo().FirstMatchRuleTarget == nil ||
		executionSummary.GetMihomo().GetFirstMatchRuleTarget() != firstMatchTarget {
		t.Fatal("Mihomo execution summary oneof or optional first MATCH target lost presence")
	}

	envelope := &contractv1.RequestEnvelope{}
	protocolField := envelope.ProtoReflect().Descriptor().Fields().ByName("protocol_version")
	if envelope.ProtoReflect().Has(protocolField) {
		t.Fatal("unset optional protocol_version unexpectedly has presence")
	}
	zero := uint32(0)
	envelope.ProtocolVersion = &zero
	if !envelope.ProtoReflect().Has(protocolField) {
		t.Fatal("explicit optional protocol_version=0 lost presence")
	}

	envelope.Request = &contractv1.RequestEnvelope_Negotiate{
		Negotiate: &contractv1.NegotiateRequest{ClientName: "dart-ui"},
	}
	if envelope.GetNegotiate() == nil || envelope.GetCancel() != nil {
		t.Fatal("negotiate oneof selection is inconsistent")
	}
	envelope.Request = &contractv1.RequestEnvelope_Cancel{
		Cancel: &contractv1.CancelRequest{TargetRequestId: "request-1"},
	}
	if envelope.GetCancel() == nil || envelope.GetNegotiate() != nil {
		t.Fatal("cancel oneof did not replace negotiate")
	}

	wire, err := proto.Marshal(envelope)
	if err != nil {
		t.Fatalf("marshal generated envelope: %v", err)
	}
	var decoded contractv1.RequestEnvelope
	if err := proto.Unmarshal(wire, &decoded); err != nil {
		t.Fatalf("unmarshal generated envelope: %v", err)
	}
	if !decoded.ProtoReflect().Has(protocolField) || decoded.GetCancel().GetTargetRequestId() != "request-1" {
		t.Fatal("generated Go binding did not preserve optional/oneof wire semantics")
	}

	autoRoute := false
	strictRoute := false
	autoDetect := false
	prepare := &contractv1.PrepareTunnelArtifactRequest{
		ProfileId: "profile-1",
		HostExecutionCapability: &contractv1.TunnelArtifactHostExecutionCapability{
			CapabilityId: "netpilot.test.tun",
			Revision:     1,
			Platform:     contractv1.Platform_PLATFORM_LINUX,
			IngressMode:  contractv1.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_TUN,
			Tun: &contractv1.TunnelArtifactTunExecutionCapability{
				Addresses:      []string{"10.0.0.1/30"},
				Mtu:            1500,
				DnsCaptureMode: contractv1.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
				DnsAddresses:   []string{"10.0.0.2"},
				AutoRoute:      &autoRoute,
				StrictRoute:    &strictRoute,
				Stack:          "system",
			},
			RouteAutoDetectInterface: &autoDetect,
			RuleSetPolicy:            contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE,
			OwnerRuleResolution:      contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
		},
	}
	prepareWire, err := proto.Marshal(prepare)
	if err != nil {
		t.Fatalf("marshal OP109 Host capability: %v", err)
	}
	var prepareDecoded contractv1.PrepareTunnelArtifactRequest
	if err := proto.Unmarshal(prepareWire, &prepareDecoded); err != nil {
		t.Fatalf("unmarshal OP109 Host capability: %v", err)
	}
	hostExecution := prepareDecoded.GetHostExecutionCapability()
	if hostExecution.GetPlatform() != contractv1.Platform_PLATFORM_LINUX ||
		hostExecution.GetTun().AutoRoute == nil || hostExecution.GetTun().GetAutoRoute() ||
		hostExecution.RouteAutoDetectInterface == nil || hostExecution.GetRouteAutoDetectInterface() ||
		hostExecution.GetOwnerRuleResolution() !=
			contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE {
		t.Fatal("generated Go binding did not preserve OP109 capability presence and values")
	}

	contentRequest := &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_GetProfileContent{
			GetProfileContent: &contractv1.GetProfileContentRequest{
				ProfileId:             stableProfileID,
				ExpectedContentSha256: "sha256:1111111111111111111111111111111111111111111111111111111111111111",
			},
		},
	}
	if contentRequest.GetGetProfileContent().GetProfileId() != stableProfileID ||
		contentRequest.GetListProfiles() != nil {
		t.Fatal("generated Go binding lost OP124 request oneof")
	}
	contentResponse := &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_GetProfileContent{
			GetProfileContent: &contractv1.GetProfileContentResponse{
				ProfileId: stableProfileID,
				Content:   "raw\n",
			},
		},
	}
	if contentResponse.GetGetProfileContent().GetContent() != "raw\n" ||
		contentResponse.GetListProfiles() != nil {
		t.Fatal("generated Go binding lost OP124 response oneof")
	}

	detailRequest := &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_GetProfileDetail{
			GetProfileDetail: &contractv1.GetProfileDetailRequest{
				ProfileId:             stableProfileID,
				ExpectedContentSha256: contentHash,
				MinimumStateVersion: &contractv1.StateVersion{
					Lineage:    "s1:11111111111111111111111111111111",
					Generation: 8,
				},
			},
		},
	}
	detailWire, err := proto.Marshal(detailRequest)
	if err != nil {
		t.Fatalf("marshal OP130 request: %v", err)
	}
	var detailDecoded contractv1.ExecuteRequest
	if err := proto.Unmarshal(detailWire, &detailDecoded); err != nil {
		t.Fatalf("unmarshal OP130 request: %v", err)
	}
	if detailDecoded.GetGetProfileDetail().GetProfileId() != stableProfileID ||
		detailDecoded.GetGetProfileDetail().GetMinimumStateVersion().GetGeneration() != 8 ||
		detailDecoded.GetGetProfileContent() != nil {
		t.Fatal("generated Go binding lost OP130 request oneof or minimum StateVersion")
	}
	detailResponse := &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_GetProfileDetail{
			GetProfileDetail: &contractv1.GetProfileDetailResponse{
				Profile:            &contractv1.Profile{Id: stableProfileID, ContentSha256: contentHash},
				UpdatedUnixSeconds: 1,
				StateVersion:       &contractv1.StateVersion{Lineage: "s1:11111111111111111111111111111111", Generation: 8},
			},
		},
	}
	if detailResponse.GetGetProfileDetail().GetProfile().GetId() != stableProfileID ||
		detailResponse.GetGetProfileContent() != nil {
		t.Fatal("generated Go binding lost OP130 response oneof")
	}

	token := "lease-1"
	createdUnixMS := int64(1_735_689_600_000)
	expiresUnixMS := int64(1_735_689_900_000)
	lease := &contractv1.ProfileContentLease{
		OpaqueToken:   &token,
		Descriptor_:   contentDescriptor,
		CreatedUnixMs: &createdUnixMS,
		ExpiresUnixMs: &expiresUnixMS,
	}
	attachment := &contractv1.RequestEnvelope{
		ProfileContentLease: lease,
		Request: &contractv1.RequestEnvelope_Execute{
			Execute: &contractv1.ExecuteRequest{
				Operation: &contractv1.ExecuteRequest_ImportProfile{
					ImportProfile: &contractv1.ImportProfileRequest{
						SourceName:        "one-mebibyte.yaml",
						ContentDescriptor: contentDescriptor,
					},
				},
			},
		},
	}
	attachmentWire, err := proto.Marshal(attachment)
	if err != nil {
		t.Fatalf("marshal profile content attachment: %v", err)
	}
	var attachmentDecoded contractv1.RequestEnvelope
	if err := proto.Unmarshal(attachmentWire, &attachmentDecoded); err != nil {
		t.Fatalf("unmarshal profile content attachment: %v", err)
	}
	decodedLease := attachmentDecoded.GetProfileContentLease()
	decodedDescriptor := attachmentDecoded.GetExecute().GetImportProfile().GetContentDescriptor()
	if decodedLease == nil || decodedLease.GetDescriptor_() == nil ||
		decodedLease.GetOpaqueToken() != token ||
		decodedLease.GetDescriptor_().GetContentSizeBytes() != 1<<20 ||
		decodedLease.GetDescriptor_().GetContentSha256() != contentHash ||
		!proto.Equal(decodedLease.GetDescriptor_(), decodedDescriptor) {
		t.Fatal("generated Go binding lost RequestEnvelope field 7 lease or OP103 descriptor")
	}

	chunkHash := "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	offset := uint64(0)
	chunk := make([]byte, 48*1024)
	put := &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_PutProfileContent{
			PutProfileContent: &contractv1.PutProfileContentRequest{
				Action: &contractv1.PutProfileContentRequest_Begin{
					Begin: &contractv1.BeginPutProfileContentRequest{Lease: lease},
				},
			},
		},
	}
	if put.GetPutProfileContent().GetBegin() == nil {
		t.Fatal("generated Go binding lost OP125 begin action")
	}
	put.GetPutProfileContent().Action = &contractv1.PutProfileContentRequest_Append{
		Append: &contractv1.AppendPutProfileContentRequest{
			Lease:       lease,
			OffsetBytes: &offset,
			Chunk:       chunk,
			ChunkSha256: &chunkHash,
		},
	}
	putWire, err := proto.Marshal(put)
	if err != nil {
		t.Fatalf("marshal OP125 append: %v", err)
	}
	var putDecoded contractv1.ExecuteRequest
	if err := proto.Unmarshal(putWire, &putDecoded); err != nil {
		t.Fatalf("unmarshal OP125 append: %v", err)
	}
	appendDecoded := putDecoded.GetPutProfileContent().GetAppend()
	if appendDecoded == nil || appendDecoded.GetLease() == nil ||
		len(appendDecoded.GetChunk()) != 48*1024 ||
		appendDecoded.GetChunkSha256() != chunkHash ||
		appendDecoded.OffsetBytes == nil || appendDecoded.GetOffsetBytes() != 0 {
		t.Fatal("generated Go binding lost OP125 48 KiB chunk or append presence")
	}
	putDecoded.GetPutProfileContent().Action = &contractv1.PutProfileContentRequest_Finalize{
		Finalize: &contractv1.FinalizePutProfileContentRequest{Lease: lease},
	}
	if putDecoded.GetPutProfileContent().GetFinalize() == nil ||
		putDecoded.GetPutProfileContent().GetAppend() != nil {
		t.Fatal("generated Go binding did not replace OP125 append with finalize")
	}

	smartRouting := false
	baseProfileID := stableProfileID
	expectedBaseHash := contentHash
	preview := &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_PreviewProfileArtifact{
			PreviewProfileArtifact: &contractv1.PreviewProfileArtifactRequest{
				SourceName:                       "draft.yaml",
				ContentDescriptor:                contentDescriptor,
				BaseProfileId:                    &baseProfileID,
				ExpectedBaseProfileContentSha256: &expectedBaseHash,
				SmartRouting:                     &smartRouting,
				HostExecutionCapability:          prepare.HostExecutionCapability,
			},
		},
	}
	previewWire, err := proto.Marshal(preview)
	if err != nil {
		t.Fatalf("marshal OP126 preview: %v", err)
	}
	var previewDecoded contractv1.ExecuteRequest
	if err := proto.Unmarshal(previewWire, &previewDecoded); err != nil {
		t.Fatalf("unmarshal OP126 preview: %v", err)
	}
	previewRequest := previewDecoded.GetPreviewProfileArtifact()
	if previewRequest == nil ||
		previewRequest.BaseProfileId == nil ||
		previewRequest.ExpectedBaseProfileContentSha256 == nil ||
		previewRequest.SmartRouting == nil ||
		previewRequest.GetSmartRouting() ||
		previewDecoded.GetPutProfileContent() != nil {
		t.Fatal("generated Go binding lost OP126 optional fields or oneof selection")
	}

	picked := &contractv1.PickedProfileFile{
		SourceName:   proto.String("one-mebibyte.yaml"),
		ContentLease: lease,
	}
	pickedDescriptor := picked.ProtoReflect().Descriptor()
	if picked.GetContentLease() == nil ||
		pickedDescriptor.Fields().ByName("content") != nil ||
		pickedDescriptor.Fields().ByName("content_size_bytes") != nil ||
		pickedDescriptor.Fields().ByName("content_sha256") != nil {
		t.Fatal("generated PickedProfileFile restored raw content instead of source_name plus lease")
	}
}

func TestGoBindingsPreserveRuntimeEvidenceAndPlanningPresence(t *testing.T) {
	for operation, want := range map[contractv1.Operation]protoreflect.EnumNumber{
		contractv1.Operation_OPERATION_REPORT_METRIC_SAMPLES:          117,
		contractv1.Operation_OPERATION_REPORT_RUNTIME_OBSERVATIONS:    118,
		contractv1.Operation_OPERATION_PLAN_RUNTIME_PATHS:             123,
		contractv1.Operation_OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT:      133,
		contractv1.Operation_OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE: 141,
		contractv1.Operation_OPERATION_READ_RUNTIME_TARGET_EVIDENCE:   142,
		contractv1.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE:  143,
	} {
		if got := operation.Number(); got != want {
			t.Fatalf("%s number = %d, want %d", operation, got, want)
		}
	}

	report := &contractv1.ReportMetricSamplesResponse{}
	committedField := report.ProtoReflect().Descriptor().Fields().ByName("committed_unix_seconds")
	expiryField := report.ProtoReflect().Descriptor().Fields().ByName("next_decision_expiry_unix_seconds")
	if report.ProtoReflect().Has(committedField) || report.ProtoReflect().Has(expiryField) {
		t.Fatal("unset metric evidence timestamps unexpectedly have presence")
	}
	zero := int64(0)
	report.CommittedUnixSeconds = &zero
	report.NextDecisionExpiryUnixSeconds = &zero
	if !report.ProtoReflect().Has(committedField) || !report.ProtoReflect().Has(expiryField) {
		t.Fatal("explicit zero metric evidence timestamps lost presence")
	}

	planRequest := &contractv1.PlanRuntimePathsRequest{}
	snapshotField := planRequest.ProtoReflect().Descriptor().Fields().ByName("snapshot")
	if planRequest.ProtoReflect().Has(snapshotField) {
		t.Fatal("unset runtime path snapshot unexpectedly has presence")
	}
	planRequest.Snapshot = &contractv1.RuntimePathPlanningSnapshot{}
	if !planRequest.ProtoReflect().Has(snapshotField) {
		t.Fatal("explicit runtime path snapshot lost presence")
	}

	planResponse := &contractv1.PlanRuntimePathsResponse{}
	profileField := planResponse.ProtoReflect().Descriptor().Fields().ByName("profile_id")
	if planResponse.ProtoReflect().Has(profileField) {
		t.Fatal("unset runtime path profile unexpectedly has presence")
	}
	empty := ""
	planResponse.ProfileId = &empty
	if !planResponse.ProtoReflect().Has(profileField) {
		t.Fatal("explicit empty runtime path profile lost presence")
	}

	execute := &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ReportMetricSamples{
			ReportMetricSamples: &contractv1.ReportMetricSamplesRequest{},
		},
	}
	if execute.GetReportMetricSamples() == nil || execute.GetPlanRuntimePaths() != nil {
		t.Fatal("OP117 execute oneof selection is inconsistent")
	}
	execute.Operation = &contractv1.ExecuteRequest_ReportRuntimeObservations{
		ReportRuntimeObservations: &contractv1.ReportRuntimeObservationsRequest{},
	}
	if execute.GetReportRuntimeObservations() == nil || execute.GetReportMetricSamples() != nil {
		t.Fatal("OP118 execute oneof did not replace OP117")
	}
	execute.Operation = &contractv1.ExecuteRequest_PlanRuntimePaths{
		PlanRuntimePaths: planRequest,
	}
	if execute.GetPlanRuntimePaths() == nil || execute.GetReportRuntimeObservations() != nil {
		t.Fatal("OP123 execute oneof did not replace OP118")
	}
}

func TestGoBindingsPreserveCoreLifecycleAndRedactionEnumsAndOneofs(t *testing.T) {
	for operation, want := range map[contractv1.Operation]protoreflect.EnumNumber{
		contractv1.Operation_OPERATION_INITIALIZE_CORE: 100,
		contractv1.Operation_OPERATION_FLUSH_CORE:      101,
		contractv1.Operation_OPERATION_CLOSE_CORE:      102,
		contractv1.Operation_OPERATION_REDACT_TEXT:     119,
	} {
		if got := operation.Number(); got != want {
			t.Fatalf("%s number = %d, want %d", operation, got, want)
		}
	}
	for state, want := range map[contractv1.CoreLifecycleState]protoreflect.EnumNumber{
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_UNSPECIFIED: 0,
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_INITIALIZED: 1,
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_FLUSHED:     2,
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED:      3,
	} {
		if got := state.Number(); got != want {
			t.Fatalf("%s number = %d, want %d", state, got, want)
		}
	}

	request := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_InitializeCore{
		InitializeCore: &contractv1.InitializeCoreRequest{DataDir: "/tmp/netpilot"},
	}}
	if request.GetInitializeCore().GetDataDir() != "/tmp/netpilot" || request.GetFlushCore() != nil {
		t.Fatal("OP100 request oneof selection is inconsistent")
	}
	request.Operation = &contractv1.ExecuteRequest_FlushCore{FlushCore: &contractv1.FlushCoreRequest{}}
	if request.GetFlushCore() == nil || request.GetInitializeCore() != nil {
		t.Fatal("OP101 request oneof did not replace OP100")
	}
	request.Operation = &contractv1.ExecuteRequest_CloseCore{CloseCore: &contractv1.CloseCoreRequest{}}
	if request.GetCloseCore() == nil || request.GetFlushCore() != nil {
		t.Fatal("OP102 request oneof did not replace OP101")
	}
	request.Operation = &contractv1.ExecuteRequest_RedactText{RedactText: &contractv1.RedactTextRequest{Text: "secret"}}
	if request.GetRedactText().GetText() != "secret" || request.GetCloseCore() != nil {
		t.Fatal("OP119 request oneof did not replace OP102")
	}

	response := &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_InitializeCore{
		InitializeCore: &contractv1.CoreLifecycleResponse{State: contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_INITIALIZED},
	}}
	if response.GetInitializeCore().GetState() != contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_INITIALIZED || response.GetFlushCore() != nil {
		t.Fatal("OP100 response oneof selection is inconsistent")
	}
	response.Result = &contractv1.ExecuteResponse_FlushCore{FlushCore: &contractv1.CoreLifecycleResponse{State: contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_FLUSHED}}
	if response.GetFlushCore().GetState() != contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_FLUSHED || response.GetInitializeCore() != nil {
		t.Fatal("OP101 response oneof did not replace OP100")
	}
	response.Result = &contractv1.ExecuteResponse_CloseCore{CloseCore: &contractv1.CoreLifecycleResponse{State: contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED}}
	if response.GetCloseCore().GetState() != contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED || response.GetFlushCore() != nil {
		t.Fatal("OP102 response oneof did not replace OP101")
	}
	response.Result = &contractv1.ExecuteResponse_RedactText{RedactText: &contractv1.RedactTextResponse{Text: "[REDACTED]"}}
	if response.GetRedactText().GetText() != "[REDACTED]" || response.GetCloseCore() != nil {
		t.Fatal("OP119 response oneof did not replace OP102")
	}
}
