package netpilot

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"google.golang.org/protobuf/proto"
)

func TestExecuteCoreControlV1ReturnsTypedErrorForEmptyEnvelope(t *testing.T) {
	var response contractv1.ResponseEnvelope
	if err := proto.Unmarshal(ExecuteCoreControlV1(nil), &response); err != nil {
		t.Fatalf("decode binary Core error: %v", err)
	}
	if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		response.GetError().GetOrigin() != contractv1.ErrorOrigin_ERROR_ORIGIN_CORE {
		t.Fatalf("binary Core error = %#v", response.GetError())
	}
}

func executeMobileRuntimeRead(t *testing.T, profileID string) *contractv1.RuntimeConfigResponse {
	t.Helper()
	now := time.Now()
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := "mobile-runtime-read"
	deadline := now.Add(30 * time.Second).UnixMilli()
	request := &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_GetRuntimeConfig{GetRuntimeConfig: &contractv1.RuntimeConfigRequest{
				ProfileId:          profileID,
				ObservationLimit:   200,
				MetricSampleLimit:  200,
				ChangeHistoryLimit: 50,
			}},
		}},
	}
	response := executeMobileControlV1(t, request)
	if response.GetError() != nil || response.GetExecute().GetGetRuntimeConfig() == nil {
		t.Fatalf("runtime read response = %#v", response)
	}
	return response.GetExecute().GetGetRuntimeConfig()
}

func executeMobileTunnelArtifact(
	t *testing.T,
	profileID string,
	minimum *contractv1.StateVersion,
) *contractv1.PrepareTunnelArtifactResponse {
	t.Helper()
	if !validMobileStateVersion(minimum) {
		t.Fatalf("invalid minimum state version = %#v", minimum)
	}
	now := time.Now()
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := "mobile-prepare-tunnel-artifact"
	deadline := now.Add(30 * time.Second).UnixMilli()
	smartRouting := true
	request := &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_PrepareTunnelArtifact{
				PrepareTunnelArtifact: &contractv1.PrepareTunnelArtifactRequest{
					ProfileId:               profileID,
					MinimumStateVersion:     proto.Clone(minimum).(*contractv1.StateVersion),
					Target:                  contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO,
					SmartRouting:            &smartRouting,
					HostExecutionCapability: mobileTunnelArtifactHostExecutionCapability(),
				},
			},
		}},
	}
	response := executeMobileControlV1(t, request)
	artifact := response.GetExecute().GetPrepareTunnelArtifact()
	if response.GetError() != nil || artifact == nil {
		t.Fatalf("prepare tunnel artifact failed: %#v", response)
	}
	if !proto.Equal(artifact.GetHostExecutionCapability(), mobileTunnelArtifactHostExecutionCapability()) {
		t.Fatalf("prepare tunnel artifact Host capability echo = %#v", artifact.GetHostExecutionCapability())
	}
	return artifact
}

func mobileTunnelArtifactHostExecutionCapability() *contractv1.TunnelArtifactHostExecutionCapability {
	autoRoute := true
	strictRoute := true
	routeAutoDetectInterface := true
	return &contractv1.TunnelArtifactHostExecutionCapability{
		CapabilityId: "netpilot.mobile.test",
		Revision:     1,
		Platform:     contractv1.Platform_PLATFORM_ANDROID,
		IngressMode:  contractv1.TunnelArtifactIngressMode_TUNNEL_ARTIFACT_INGRESS_MODE_TUN,
		Tun: &contractv1.TunnelArtifactTunExecutionCapability{
			Addresses:      []string{"172.19.0.1/30"},
			Mtu:            9000,
			DnsCaptureMode: contractv1.TunnelArtifactDNSCaptureMode_TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
			DnsAddresses:   []string{"172.19.0.2"},
			AutoRoute:      &autoRoute,
			StrictRoute:    &strictRoute,
			Stack:          "system",
		},
		RouteAutoDetectInterface: &routeAutoDetectInterface,
		RuleSetPolicy:            contractv1.TunnelArtifactRuleSetPolicy_TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE,
		OwnerRuleResolution:      contractv1.TunnelArtifactOwnerRuleResolution_TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
	}
}

func mobileRuntimeEvidenceProvenance(
	profileID string,
	sourceStateVersion *contractv1.StateVersion,
	kind contractv1.RuntimeEvidenceProducerKind,
) *contractv1.RuntimeEvidenceProvenance {
	prefix := map[contractv1.RuntimeEvidenceProducerKind]string{
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR: "rm1",
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE:    "ap1",
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE:       "mp1",
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST:  "sp1",
	}[kind]
	smartRouting := true
	return &contractv1.RuntimeEvidenceProvenance{
		ProfileId: profileID,
		TunnelSession: &contractv1.TunnelSessionCursor{
			Ref: &contractv1.TunnelSessionRef{
				OpaqueId:   strings.Repeat("a", 64),
				Generation: 1,
			},
			Revision:      1,
			UpdatedUnixMs: 100,
		},
		TunnelArtifact: &contractv1.TunnelArtifactIdentity{
			ConfigSha256:       strings.Repeat("b", 64),
			SourceStateVersion: proto.Clone(sourceStateVersion).(*contractv1.StateVersion),
			SmartRouting:       &smartRouting,
		},
		Producer: &contractv1.RuntimeEvidenceProducerRef{
			OpaqueId:   prefix + ":" + strings.Repeat("c", 32),
			Generation: 1,
			Kind:       kind,
		},
	}
}

func executeMobileDecisionCacheExpiry(
	t *testing.T,
	profileID string,
) *contractv1.ReconcileExpiredDecisionCachesResponse {
	t.Helper()
	now := time.Now()
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := "mobile-reconcile-decision-cache-expiry"
	deadline := now.Add(30 * time.Second).UnixMilli()
	request := &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ReconcileExpiredDecisionCaches{
				ReconcileExpiredDecisionCaches: &contractv1.ReconcileExpiredDecisionCachesRequest{
					ProfileId: profileID,
				},
			},
		}},
	}
	response := executeMobileControlV1(t, request)
	expiry := response.GetExecute().GetReconcileExpiredDecisionCaches()
	if response.GetError() != nil || expiry == nil {
		t.Fatalf("reconcile decision-cache expiry failed: %#v", response)
	}
	return expiry
}

func executeMobileRuntimeMutation(
	t *testing.T,
	profileID string,
	operation contractv1.Operation,
	payload proto.Message,
	nonce uint64,
) *contractv1.RuntimeMutationResponse {
	t.Helper()
	response := executeMobileMutation(t, operation, payload, nonce)
	if response.GetError() != nil {
		t.Fatalf("runtime mutation %s failed: %#v", operation, response.GetError())
	}
	var mutation *contractv1.RuntimeMutationResponse
	switch operation {
	case contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY:
		mutation = response.GetExecute().GetUpsertRuntimePolicy()
	case contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY:
		mutation = response.GetExecute().GetUpsertRuleOverlay()
	case contractv1.Operation_OPERATION_DELETE_RULE_OVERLAY:
		mutation = response.GetExecute().GetDeleteRuleOverlay()
	case contractv1.Operation_OPERATION_CLEAR_DECISION_CACHE:
		mutation = response.GetExecute().GetClearDecisionCache()
	case contractv1.Operation_OPERATION_RESTORE_DECISION_CACHE:
		mutation = response.GetExecute().GetRestoreDecisionCache()
	case contractv1.Operation_OPERATION_CLEAR_RUNTIME_DIAGNOSTICS:
		mutation = response.GetExecute().GetClearRuntimeDiagnostics()
	default:
		t.Fatalf("unsupported runtime operation %s", operation)
	}
	if mutation == nil || mutation.GetProfileId() != profileID ||
		mutation.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED ||
		!validMobileStateVersion(mutation.GetMutation().GetStateVersion()) {
		t.Fatalf("runtime mutation %s commit = %#v", operation, mutation)
	}
	return mutation
}

func executeMobileMutation(
	t *testing.T,
	operation contractv1.Operation,
	payload proto.Message,
	nonce uint64,
) *contractv1.ResponseEnvelope {
	return executeMobileMutationWithLease(t, operation, payload, nonce, nil)
}

func executeMobileMutationWithLease(
	t *testing.T,
	operation contractv1.Operation,
	payload proto.Message,
	nonce uint64,
	lease *contractv1.ProfileContentLease,
) *contractv1.ResponseEnvelope {
	t.Helper()
	canonical, err := controlv1.CanonicalMutationPayload(payload)
	if err != nil {
		t.Fatalf("canonicalize %s: %v", operation, err)
	}
	digest := sha256.Sum256(canonical)
	now := time.Now()
	created := now.UnixMilli()
	expires := now.Add(24 * time.Hour).UnixMilli()
	deadline := now.Add(30 * time.Second).UnixMilli()
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	requestID := fmt.Sprintf("mobile-mutation-%d-%d", operation, nonce)
	request := &contractv1.RequestEnvelope{
		ProtocolVersion:   &protocol,
		SchemaFingerprint: &fingerprint,
		RequestId:         &requestID,
		DeadlineUnixMs:    &deadline,
		MutationRef: &contractv1.MutationRef{
			LogicalId:          fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce),
			Operation:          operation,
			PayloadFingerprint: "sha256:" + hex.EncodeToString(digest[:]),
			CreatedUnixMs:      created,
			ExpiresUnixMs:      expires,
		},
		ProfileContentLease: lease,
		Request:             &contractv1.RequestEnvelope_Execute{Execute: mobileExecuteRequest(t, payload)},
	}
	return executeMobileControlV1(t, request)
}

func mobileExecuteRequest(t *testing.T, payload proto.Message) *contractv1.ExecuteRequest {
	t.Helper()
	request := &contractv1.ExecuteRequest{}
	switch value := payload.(type) {
	case *contractv1.SaveProfileRequest:
		request.Operation = &contractv1.ExecuteRequest_SaveProfile{SaveProfile: value}
	case *contractv1.ActivateProfileRequest:
		request.Operation = &contractv1.ExecuteRequest_ActivateProfile{ActivateProfile: value}
	case *contractv1.RenameProfileRequest:
		request.Operation = &contractv1.ExecuteRequest_RenameProfile{RenameProfile: value}
	case *contractv1.DeleteProfileRequest:
		request.Operation = &contractv1.ExecuteRequest_DeleteProfile{DeleteProfile: value}
	case *contractv1.UpsertRuntimePolicyRequest:
		request.Operation = &contractv1.ExecuteRequest_UpsertRuntimePolicy{UpsertRuntimePolicy: value}
	case *contractv1.UpsertRuleOverlayRequest:
		request.Operation = &contractv1.ExecuteRequest_UpsertRuleOverlay{UpsertRuleOverlay: value}
	case *contractv1.DeleteRuleOverlayRequest:
		request.Operation = &contractv1.ExecuteRequest_DeleteRuleOverlay{DeleteRuleOverlay: value}
	case *contractv1.ClearDecisionCacheRequest:
		request.Operation = &contractv1.ExecuteRequest_ClearDecisionCache{ClearDecisionCache: value}
	case *contractv1.RestoreDecisionCacheRequest:
		request.Operation = &contractv1.ExecuteRequest_RestoreDecisionCache{RestoreDecisionCache: value}
	case *contractv1.ConfirmEnhancementGrantRequest:
		request.Operation = &contractv1.ExecuteRequest_ConfirmEnhancementGrant{ConfirmEnhancementGrant: value}
	case *contractv1.ClearRuntimeEnhancementTargetCacheRequest:
		request.Operation = &contractv1.ExecuteRequest_ClearRuntimeEnhancementTargetCache{ClearRuntimeEnhancementTargetCache: value}
	case *contractv1.RestoreRuntimeEnhancementTargetCacheRequest:
		request.Operation = &contractv1.ExecuteRequest_RestoreRuntimeEnhancementTargetCache{RestoreRuntimeEnhancementTargetCache: value}
	case *contractv1.ClearRuntimeDiagnosticsRequest:
		request.Operation = &contractv1.ExecuteRequest_ClearRuntimeDiagnostics{ClearRuntimeDiagnostics: value}
	default:
		t.Fatalf("unsupported runtime payload %T", payload)
	}
	return request
}

func executeMobileRead(
	t *testing.T,
	requestID string,
	execute *contractv1.ExecuteRequest,
) *contractv1.ResponseEnvelope {
	return executeMobileReadWithLease(t, requestID, execute, nil)
}

func executeMobileReadWithLease(
	t *testing.T,
	requestID string,
	execute *contractv1.ExecuteRequest,
	lease *contractv1.ProfileContentLease,
) *contractv1.ResponseEnvelope {
	t.Helper()
	now := time.Now()
	protocol := contractv1.ProtocolVersion
	fingerprint := contractv1.SchemaFingerprint
	deadline := now.Add(30 * time.Second).UnixMilli()
	return executeMobileControlV1(t, &contractv1.RequestEnvelope{
		ProtocolVersion:     &protocol,
		SchemaFingerprint:   &fingerprint,
		RequestId:           &requestID,
		DeadlineUnixMs:      &deadline,
		ProfileContentLease: lease,
		Request:             &contractv1.RequestEnvelope_Execute{Execute: execute},
	})
}

func mobileProfileCatalogMutationOwner(
	t *testing.T,
	requestID string,
	profileID string,
) *contractv1.ProfileCatalogMutationOwner {
	t.Helper()
	response := executeMobileRead(t, requestID, &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ListProfiles{
			ListProfiles: &contractv1.ListProfilesRequest{},
		},
	})
	catalog := response.GetExecute().GetListProfiles()
	if response.GetError() != nil || catalog == nil ||
		!validMobileStateVersion(catalog.GetStateVersion()) ||
		catalog.GetActiveProfileId() == "" {
		t.Fatalf("profile catalog owner read = %#v", response)
	}
	for _, summary := range catalog.GetProfiles() {
		if summary.GetId() != profileID {
			continue
		}
		return &contractv1.ProfileCatalogMutationOwner{
			CatalogStateVersion:    proto.Clone(catalog.GetStateVersion()).(*contractv1.StateVersion),
			CatalogActiveProfileId: catalog.GetActiveProfileId(),
			Summary:                proto.Clone(summary).(*contractv1.ProfileSummary),
		}
	}
	t.Fatalf("profile catalog owner target %q is missing: %#v", profileID, catalog)
	return nil
}

func stageMobileProfileContent(
	t *testing.T,
	content string,
	nonce uint64,
) *contractv1.ProfileContentLease {
	t.Helper()
	raw := []byte(content)
	contentDigest := sha256.Sum256(raw)
	now := time.Now()
	created := now.UnixMilli()
	expires := now.Add(20 * time.Minute).UnixMilli()
	token := fmt.Sprintf("mobile-profile-content-%d-%x", nonce, contentDigest)
	lease := &contractv1.ProfileContentLease{
		OpaqueToken:   &token,
		Descriptor_:   mobileProfileContentDescriptor(content),
		CreatedUnixMs: &created,
		ExpiresUnixMs: &expires,
	}
	begin := executeMobileRead(t, fmt.Sprintf("mobile-stage-%d-begin", nonce), &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_PutProfileContent{
			PutProfileContent: &contractv1.PutProfileContentRequest{
				Action: &contractv1.PutProfileContentRequest_Begin{
					Begin: &contractv1.BeginPutProfileContentRequest{
						Lease: proto.Clone(lease).(*contractv1.ProfileContentLease),
					},
				},
			},
		},
	})
	if begin.GetError() != nil {
		t.Fatalf("begin mobile staged content: %#v", begin.GetError())
	}
	for offset := 0; offset < len(raw); {
		end := offset + appservice.MaxProfileContentChunkBytes
		if end > len(raw) {
			end = len(raw)
		}
		chunk := append([]byte(nil), raw[offset:end]...)
		chunkDigest := sha256.Sum256(chunk)
		chunkHash := "sha256:" + hex.EncodeToString(chunkDigest[:])
		offsetBytes := uint64(offset)
		appended := executeMobileRead(t, fmt.Sprintf("mobile-stage-%d-append-%d", nonce, offset), &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_PutProfileContent{
				PutProfileContent: &contractv1.PutProfileContentRequest{
					Action: &contractv1.PutProfileContentRequest_Append{
						Append: &contractv1.AppendPutProfileContentRequest{
							Lease:       proto.Clone(lease).(*contractv1.ProfileContentLease),
							OffsetBytes: &offsetBytes,
							Chunk:       chunk,
							ChunkSha256: &chunkHash,
						},
					},
				},
			},
		})
		if appended.GetError() != nil {
			t.Fatalf("append mobile staged content at %d: %#v", offset, appended.GetError())
		}
		offset = end
	}
	finalized := executeMobileRead(t, fmt.Sprintf("mobile-stage-%d-finalize", nonce), &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_PutProfileContent{
			PutProfileContent: &contractv1.PutProfileContentRequest{
				Action: &contractv1.PutProfileContentRequest_Finalize{
					Finalize: &contractv1.FinalizePutProfileContentRequest{
						Lease: proto.Clone(lease).(*contractv1.ProfileContentLease),
					},
				},
			},
		},
	})
	if finalized.GetError() != nil ||
		finalized.GetExecute().GetPutProfileContent().GetState() !=
			contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_COMPLETE {
		t.Fatalf("finalize mobile staged content: %#v", finalized)
	}
	return lease
}

func mobileProfileContentDescriptor(content string) *contractv1.ProfileContentDescriptor {
	raw := []byte(content)
	digest := sha256.Sum256(raw)
	hash := "sha256:" + hex.EncodeToString(digest[:])
	size := uint64(len(raw))
	return &contractv1.ProfileContentDescriptor{
		ContentSizeBytes: &size,
		ContentSha256:    &hash,
	}
}

func executeMobileSaveMutation(
	t *testing.T,
	sourceName string,
	content string,
	nonce uint64,
) *contractv1.ResponseEnvelope {
	t.Helper()
	lease := stageMobileProfileContent(t, content, nonce+100_000)
	return executeMobileMutationWithLease(
		t,
		contractv1.Operation_OPERATION_SAVE_PROFILE,
		&contractv1.SaveProfileRequest{
			SourceName:        sourceName,
			ContentDescriptor: proto.Clone(lease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
		},
		nonce,
		proto.Clone(lease).(*contractv1.ProfileContentLease),
	)
}

func executeMobileControlV1(t *testing.T, request *contractv1.RequestEnvelope) *contractv1.ResponseEnvelope {
	t.Helper()
	encoded, err := proto.MarshalOptions{Deterministic: true}.Marshal(request)
	if err != nil {
		t.Fatalf("marshal control.v1 request: %v", err)
	}
	var response contractv1.ResponseEnvelope
	if err := proto.Unmarshal(ExecuteCoreControlV1(encoded), &response); err != nil {
		t.Fatalf("decode control.v1 response: %v", err)
	}
	if response.GetRequestId() != request.GetRequestId() {
		t.Fatalf("control.v1 request correlation = %q, want %q", response.GetRequestId(), request.GetRequestId())
	}
	return &response
}

func mobileRuntimePlanningContext(
	t *testing.T,
	runtime *contractv1.RuntimeConfigResponse,
) *contractv1.RuntimePathPlanningContext {
	t.Helper()
	if runtime.GetProfileId() == "" || runtime.GetStateVersion() == nil {
		t.Fatalf("runtime planning source is incomplete: %#v", runtime)
	}
	return &contractv1.RuntimePathPlanningContext{
		ProfileId:            runtime.GetProfileId(),
		ExpectedStateVersion: proto.Clone(runtime.GetStateVersion()).(*contractv1.StateVersion),
	}
}

func TestMobileBridgeFullStatefulContract(t *testing.T) {
	initialize := executeMobileRead(t, "mobile-initialize-core", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_InitializeCore{InitializeCore: &contractv1.InitializeCoreRequest{DataDir: t.TempDir()}},
	})
	if initialize.GetError() != nil || initialize.GetExecute().GetInitializeCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_INITIALIZED {
		t.Fatalf("typed OP100 InitializeCore = %#v", initialize)
	}

	importLease := stageMobileProfileContent(t, mobileFixture, 90)
	imported := executeMobileReadWithLease(t, "mobile-import-profile", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ImportProfile{ImportProfile: &contractv1.ImportProfileRequest{
			SourceName:        "mobile-import.yaml",
			ContentDescriptor: proto.Clone(importLease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
		}},
	}, proto.Clone(importLease).(*contractv1.ProfileContentLease)).GetExecute().GetImportProfile().GetProfile()
	if imported.GetId() == "" || imported.GetSourceName() != "mobile-import.yaml" {
		t.Fatalf("typed ImportProfile response = %#v", imported)
	}

	saved := executeMobileSaveMutation(
		t,
		"mobile-saved.yaml",
		mobileFixture,
		100,
	).GetExecute().GetSaveProfile()
	profileID := saved.GetProfileId()
	if profileID == "" || saved.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatalf("typed SaveProfile response = %#v", saved)
	}

	list := executeMobileRead(t, "mobile-list-profiles", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ListProfiles{ListProfiles: &contractv1.ListProfilesRequest{}},
	}).GetExecute().GetListProfiles()
	if len(list.GetProfiles()) != 1 || list.GetProfiles()[0].GetId() != profileID {
		t.Fatalf("typed ListProfiles response = %#v", list)
	}

	activate := executeMobileMutation(
		t,
		contractv1.Operation_OPERATION_ACTIVATE_PROFILE,
		&contractv1.ActivateProfileRequest{ProfileId: profileID},
		101,
	).GetExecute().GetActivateProfile()
	if activate.GetProfileId() != profileID {
		t.Fatalf("typed ActivateProfile response = %#v", activate)
	}
	rename := executeMobileMutation(
		t,
		contractv1.Operation_OPERATION_RENAME_PROFILE,
		&contractv1.RenameProfileRequest{
			ProfileId:  profileID,
			SourceName: "mobile-renamed.yaml",
			Owner: mobileProfileCatalogMutationOwner(
				t,
				"mobile-rename-profile-owner",
				profileID,
			),
		},
		102,
	).GetExecute().GetRenameProfile()
	if rename.GetProfileId() != profileID {
		t.Fatalf("typed RenameProfile response = %#v", rename)
	}

	enabled := true
	direct := &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_DIRECT}
	executeMobileRuntimeMutation(
		t,
		profileID,
		contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY,
		&contractv1.UpsertRuntimePolicyRequest{
			ProfileId: profileID,
			Policy: &contractv1.RuntimePolicyCommand{
				Enabled:          &enabled,
				CandidatePaths:   []*contractv1.PathRef{direct},
				Strategy:         contractv1.RuntimeStrategy_RUNTIME_STRATEGY_MANUAL_ORDER,
				LogLevel:         contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_INFO,
				CacheTtlSeconds:  3600,
				SuspectThreshold: 2,
				ProbeTimeoutMs:   5000,
				ProbeExpected:    "auto",
				BandwidthBytes:   524288,
			},
		},
		1,
	)

	ruleValue := "mobile.example"
	executeMobileRuntimeMutation(
		t,
		profileID,
		contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY,
		&contractv1.UpsertRuleOverlayRequest{
			ProfileId: profileID,
			Action: &contractv1.UpsertRuleOverlayRequest_Create{Create: &contractv1.RuleOverlayCommand{
				Enabled:         &enabled,
				Kind:            contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_DOMAIN,
				Value:           ruleValue,
				CandidatePaths:  []*contractv1.PathRef{direct},
				Strategy:        contractv1.RuntimeStrategy_RUNTIME_STRATEGY_MANUAL_ORDER,
				CacheTtlSeconds: 3600,
				FixedPath:       direct,
			}},
		},
		2,
	)
	runtimeAfterRule := executeMobileRuntimeRead(t, profileID)
	var ruleID string
	for _, rule := range runtimeAfterRule.GetRuleOverlays() {
		if rule.GetValue() == ruleValue {
			ruleID = rule.GetId()
			break
		}
	}
	if ruleID == "" {
		t.Fatalf("typed rule create was not visible in runtime snapshot: %#v", runtimeAfterRule.GetRuleOverlays())
	}

	metricEnvelope := executeMobileRead(t, "mobile-report-metric-samples", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ReportMetricSamples{ReportMetricSamples: &contractv1.ReportMetricSamplesRequest{
			ProfileId:       profileID,
			EvidenceBatchId: "batch-mobile-metric-1",
			Provenance: mobileRuntimeEvidenceProvenance(
				profileID,
				runtimeAfterRule.GetStateVersion(),
				contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
			),
			Samples: []*contractv1.MetricSample{{
				Id:                  "metric-mobile-contract-1",
				ProfileId:           profileID,
				MatchKind:           "DOMAIN",
				MatchValue:          "mobile.example",
				Path:                direct,
				Success:             true,
				LatencyMs:           12,
				RecordedUnixSeconds: time.Now().Unix(),
			}},
			ObservationLimit:  200,
			MetricSampleLimit: 200,
		}},
	})
	metricEvidence := metricEnvelope.GetExecute().GetReportMetricSamples()
	if metricEnvelope.GetError() != nil || metricEvidence == nil ||
		metricEvidence.GetAcceptedCount() != 1 || metricEvidence.GetIgnoredCount() != 0 ||
		metricEvidence.GetDuplicateCount() != 0 || metricEvidence.GetRuntimeConfig() == nil ||
		metricEvidence.GetExecutableRouteChanged() ||
		!proto.Equal(metricEvidence.GetCommittedStateVersion(), metricEvidence.GetRuntimeConfig().GetStateVersion()) ||
		metricEvidence.CommittedUnixSeconds != nil ||
		metricEvidence.NextDecisionExpiryUnixSeconds != nil {
		t.Fatalf("typed OP117 durable evidence = %#v", metricEvidence)
	}
	// Accepted observations are durable evidence, not a scope grant. This
	// stateful bridge fixture has no confirmed enhancement permission, so it
	// must not manufacture an executable decision or its expiry timer.
	// OP117 may accept evidence into the deferred runtime partition while its
	// response names the previously committed baseline. Cross a real OP101
	// durability barrier before treating that sample as a committed read fence.
	metricFlush := executeMobileRead(t, "mobile-flush-metric-evidence", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_FlushCore{FlushCore: &contractv1.FlushCoreRequest{}},
	})
	if metricFlush.GetError() != nil || metricFlush.GetExecute().GetFlushCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_FLUSHED {
		t.Fatalf("typed OP101 metric evidence flush = %#v", metricFlush)
	}
	committedMetricRuntime := executeMobileRuntimeRead(t, profileID)
	if committedMetricRuntime.GetProfileId() != profileID ||
		!validMobileStateVersion(committedMetricRuntime.GetStateVersion()) ||
		committedMetricRuntime.GetStateVersion().GetLineage() != metricEvidence.GetCommittedStateVersion().GetLineage() ||
		committedMetricRuntime.GetStateVersion().GetGeneration() < metricEvidence.GetCommittedStateVersion().GetGeneration() ||
		committedMetricRuntime.GetConfigurationRevision() != runtimeAfterRule.GetConfigurationRevision() ||
		committedMetricRuntime.GetMetricSampleTotal() != 1 || len(committedMetricRuntime.GetMetricSamples()) != 1 ||
		committedMetricRuntime.GetMetricSamples()[0].GetId() != "metric-mobile-contract-1" ||
		len(committedMetricRuntime.GetDecisionCache()) != 0 {
		t.Fatalf("OP101 did not commit diagnostic evidence without route authority: %#v", committedMetricRuntime)
	}

	expiryEvidence := executeMobileDecisionCacheExpiry(t, profileID)
	if expiryEvidence.GetChanged() || expiryEvidence.GetExpiredDecisionCount() != 0 ||
		!proto.Equal(expiryEvidence.GetStateVersion(), committedMetricRuntime.GetStateVersion()) ||
		expiryEvidence.CommittedUnixSeconds != nil ||
		expiryEvidence.NextDecisionExpiryUnixSeconds != nil ||
		expiryEvidence.GetNextDecisionExpiryUnixSeconds() != metricEvidence.GetNextDecisionExpiryUnixSeconds() {
		t.Fatalf("non-expired reconciliation evidence = %#v, metric evidence %#v", expiryEvidence, metricEvidence)
	}

	preparedEvidence := executeMobileTunnelArtifact(t, profileID, committedMetricRuntime.GetStateVersion())
	if !proto.Equal(preparedEvidence.GetSourceStateVersion(), committedMetricRuntime.GetStateVersion()) ||
		preparedEvidence.GetValidUntilUnixSeconds() != 0 ||
		preparedEvidence.GetConfigYaml() == "" {
		t.Fatalf("typed OP116 artifact evidence = %#v", preparedEvidence)
	}

	observationEnvelope := executeMobileRead(t, "mobile-report-runtime-observations", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: &contractv1.ReportRuntimeObservationsRequest{
			ProfileId:       profileID,
			EvidenceBatchId: "batch-mobile-observation-1",
			Provenance: mobileRuntimeEvidenceProvenance(
				profileID,
				runtimeAfterRule.GetStateVersion(),
				contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
			),
			Observations: []*contractv1.RuntimeObservation{{
				Id:                  "observation-mobile-contract",
				ProfileId:           profileID,
				State:               "closed",
				Host:                "mobile.example",
				UploadBytes:         128,
				DownloadBytes:       256,
				ObservedUnixSeconds: time.Now().Unix(),
			}},
			ObservationLimit:  200,
			MetricSampleLimit: 200,
		}},
	})
	observationEvidence := observationEnvelope.GetExecute().GetReportRuntimeObservations()
	if observationEnvelope.GetError() != nil || observationEvidence == nil ||
		observationEvidence.GetAcceptedCount() != 1 || observationEvidence.GetIgnoredCount() != 0 ||
		observationEvidence.GetDuplicateCount() != 0 || observationEvidence.GetRuntimeConfig() == nil {
		t.Fatalf("typed OP118 durable evidence = %#v", observationEvidence)
	}

	flushed := executeMobileRead(t, "mobile-flush-core", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_FlushCore{FlushCore: &contractv1.FlushCoreRequest{}},
	})
	if flushed.GetError() != nil || flushed.GetExecute().GetFlushCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_FLUSHED {
		t.Fatalf("typed OP101 FlushCore = %#v", flushed)
	}

	runtimeConfig := executeMobileRuntimeRead(t, profileID)
	if runtimeConfig.GetProfileId() != profileID || !validMobileStateVersion(runtimeConfig.GetStateVersion()) {
		t.Fatalf("typed RuntimeConfig identity = %#v", runtimeConfig)
	}
	artifact := executeMobileTunnelArtifact(t, profileID, runtimeConfig.GetStateVersion())
	if artifact.GetProfileId() != profileID || artifact.GetConfigYaml() == "" ||
		artifact.GetSourceStateVersion().GetLineage() != runtimeConfig.GetStateVersion().GetLineage() ||
		artifact.GetSourceStateVersion().GetGeneration() < runtimeConfig.GetStateVersion().GetGeneration() {
		t.Fatalf("typed tunnel artifact = %#v", artifact)
	}
	artifactDigest := sha256.Sum256([]byte(artifact.GetConfigYaml()))
	if artifact.GetConfigHash() != hex.EncodeToString(artifactDigest[:]) {
		t.Fatalf("typed tunnel artifact hash = %q, want full SHA-256", artifact.GetConfigHash())
	}
	afterArtifact := executeMobileRuntimeRead(t, profileID)
	if !proto.Equal(afterArtifact.GetStateVersion(), runtimeConfig.GetStateVersion()) {
		t.Fatalf("pure tunnel artifact advanced Core state from %#v to %#v", runtimeConfig.GetStateVersion(), afterArtifact.GetStateVersion())
	}
	runtimePlanEnvelope := executeMobileRead(t, "mobile-plan-runtime-paths", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_PlanRuntimePaths{PlanRuntimePaths: &contractv1.PlanRuntimePathsRequest{
			Context: mobileRuntimePlanningContext(t, runtimeConfig),
			Host:    "mobile.example",
		}},
	})
	runtimePlan := runtimePlanEnvelope.GetExecute().GetPlanRuntimePaths()
	if runtimePlanEnvelope.GetError() != nil || runtimePlan == nil ||
		runtimePlan.GetProfileId() != profileID ||
		!proto.Equal(runtimePlan.GetSourceStateVersion(), runtimeConfig.GetStateVersion()) ||
		runtimePlan.GetSource() != contractv1.RuntimePathPlanSource_RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED ||
		len(runtimePlan.GetPaths()) != 1 || runtimePlan.GetPaths()[0].GetType() != contractv1.PathType_PATH_TYPE_DIRECT ||
		!proto.Equal(runtimePlan.GetPrimary(), runtimePlan.GetPaths()[0]) ||
		runtimePlan.GetReasonCode() != contractv1.RoutePlanReasonCode_ROUTE_PLAN_REASON_CODE_FIXED_PATH ||
		runtimePlan.GetRoutePlanGeneration() == 0 || runtimePlan.GetGraphGeneration() == 0 ||
		runtimePlan.GetGraphSha256() == "" || runtimePlan.GetPolicySha256() == "" ||
		runtimePlan.GetEligibleCandidateCount() != 1 || runtimePlan.GetNetworkContextId() == "" {
		t.Fatalf("typed OP123 runtime path plan = %#v", runtimePlan)
	}

	// Automatic-probe diagnostics cannot seed implicit routing health. Preserve
	// the positive durable clear/restore contract using a freshly confirmed scope
	// and actual opaque Core learner, over this same binary mobile bridge/store.
	assertMobileScopedCacheClearRestore(t, profileID, artifact)

	executeMobileRuntimeMutation(
		t,
		profileID,
		contractv1.Operation_OPERATION_DELETE_RULE_OVERLAY,
		&contractv1.DeleteRuleOverlayRequest{ProfileId: profileID, RuleId: ruleID},
		5,
	)
	executeMobileRuntimeMutation(
		t,
		profileID,
		contractv1.Operation_OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
		&contractv1.ClearRuntimeDiagnosticsRequest{ProfileId: profileID},
		6,
	)
	finalRuntime := executeMobileRuntimeRead(t, profileID)
	if len(finalRuntime.GetObservations()) != 0 || len(finalRuntime.GetMetricSamples()) != 0 ||
		len(finalRuntime.GetDecisionCache()) != 0 {
		t.Fatalf("typed diagnostics clear left runtime data: %#v", finalRuntime)
	}

	redactedEnvelope := executeMobileRead(t, "mobile-redact-text", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_RedactText{RedactText: &contractv1.RedactTextRequest{Text: "password=mobile-secret"}},
	})
	redacted := redactedEnvelope.GetExecute().GetRedactText()
	if redactedEnvelope.GetError() != nil || redacted == nil || strings.Contains(redacted.GetText(), "mobile-secret") ||
		redacted.GetText() != "password=<redacted>" {
		t.Fatalf("typed OP119 RedactText = %#v", redactedEnvelope)
	}

	deleted := executeMobileMutation(
		t,
		contractv1.Operation_OPERATION_DELETE_PROFILE,
		&contractv1.DeleteProfileRequest{
			ProfileId: profileID,
			Owner: mobileProfileCatalogMutationOwner(
				t,
				"mobile-delete-profile-owner",
				profileID,
			),
		},
		103,
	).GetExecute().GetDeleteProfile()
	if deleted.GetProfileId() != profileID || deleted.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatalf("typed DeleteProfile response = %#v", deleted)
	}

	closed := executeMobileRead(t, "mobile-close-core", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_CloseCore{CloseCore: &contractv1.CloseCoreRequest{}},
	})
	if closed.GetError() != nil || closed.GetExecute().GetCloseCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED {
		t.Fatalf("typed OP102 CloseCore = %#v", closed)
	}
	afterClose := executeMobileMutation(
		t,
		contractv1.Operation_OPERATION_SAVE_PROFILE,
		&contractv1.SaveProfileRequest{
			SourceName:        "must-not-write-after-close.yaml",
			ContentDescriptor: mobileProfileContentDescriptor(mobileFixture),
		},
		104,
	)
	if afterClose.GetError() == nil || !strings.Contains(afterClose.GetError().GetMessage(), "state service is closed") {
		t.Fatalf("typed SaveProfile after Close response = %#v", afterClose)
	}
	repeatedClose := executeMobileRead(t, "mobile-close-core-repeat", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_CloseCore{CloseCore: &contractv1.CloseCoreRequest{}},
	})
	if repeatedClose.GetError() != nil || repeatedClose.GetExecute().GetCloseCore().GetState() !=
		contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED {
		t.Fatalf("repeated typed OP102 CloseCore = %#v", repeatedClose)
	}
}

func validMobileStateVersion(version *contractv1.StateVersion) bool {
	return version != nil && strings.HasPrefix(version.GetLineage(), "s1:") &&
		len(version.GetLineage()) == len("s1:")+32 && version.GetGeneration() > 0
}

func TestMobileLifecycleRejectsRelativeDataDir(t *testing.T) {
	envelope := executeMobileRead(t, "mobile-invalid-data-dir", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_InitializeCore{InitializeCore: &contractv1.InitializeCoreRequest{DataDir: "relative/state"}},
	})
	if envelope.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("relative lifecycle data_dir response = %#v", envelope)
	}
}

const mobileFixture = `
mixed-port: 7890
proxies:
  - name: mobile-node
    type: ss
    server: mobile.example.invalid
    port: 8388
    cipher: aes-128-gcm
    password: mobile-fixture-password
proxy-groups:
  - name: SELECT
    type: select
    proxies:
      - mobile-node
      - DIRECT
rules:
  - MATCH,SELECT
`
