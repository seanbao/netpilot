package controlv1

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
	"google.golang.org/protobuf/proto"
)

func TestExecutorListsBoundedBuiltInPolicyCatalogFromExactSnapshot(t *testing.T) {
	service := appservice.New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "policy-catalog.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	listed, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles: %v", err)
	}
	minimum, err := stateVersionMessage(listed.StateVersion)
	if err != nil {
		t.Fatalf("map state version: %v", err)
	}
	base := time.Unix(1_735_689_600, 0).UTC()
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(
		base,
		"list-built-in-policies",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListBuiltInPolicies{
			ListBuiltInPolicies: &contractv1.ListBuiltInPoliciesRequest{
				ProfileId:                    profile.ID,
				ExpectedProfileContentSha256: profile.ContentSHA256,
				MinimumStateVersion:          minimum,
			},
		}},
	))
	catalog := response.GetExecute().GetListBuiltInPolicies()
	if catalog == nil || catalog.GetProfileId() != profile.ID ||
		catalog.GetProfileContentSha256() != profile.ContentSHA256 ||
		catalog.GetCatalogSha256() != policycatalog.CatalogSHA256() ||
		len(catalog.GetPolicies()) != 6 ||
		catalog.GetStateVersion().GetLineage() != listed.StateVersion.Lineage ||
		catalog.GetStateVersion().GetGeneration() != listed.StateVersion.Generation {
		t.Fatalf("OP131 response = %#v; envelope error = %#v", catalog, response.GetError())
	}
	if size := proto.Size(catalog); size <= 0 || size >= 64*1024 {
		t.Fatalf("OP131 response size = %d, want 1..%d", size, 64*1024-1)
	}
	for index, item := range catalog.GetPolicies() {
		if item.GetRef().GetVersion() != policycatalog.CurrentBuiltInPolicyModelVersion || item.GetDisplayOrder() != uint32(index+1) ||
			item.GetDisplayNameKey() == "" || item.GetDescriptionKey() == "" || item.GetIconKey() == "" {
			t.Fatalf("OP131 item %d = %#v", index, item)
		}
	}
}

func TestExecutorListBuiltInPoliciesMapsStaleFencesToRetryableConflict(t *testing.T) {
	service := appservice.New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "policy-catalog.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	base := time.Unix(1_735_689_600, 0).UTC()
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	for name, request := range map[string]*contractv1.ListBuiltInPoliciesRequest{
		"content": {
			ProfileId:                    profile.ID,
			ExpectedProfileContentSha256: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		},
		"version": {
			ProfileId:                    profile.ID,
			ExpectedProfileContentSha256: profile.ContentSHA256,
			MinimumStateVersion: &contractv1.StateVersion{
				Lineage:    "s1:11111111111111111111111111111111",
				Generation: 99,
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			failure := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(
				base,
				"list-built-in-policies-stale-"+name,
				&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ListBuiltInPolicies{ListBuiltInPolicies: request}},
			)).GetError()
			if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT || !failure.GetRetryable() {
				t.Fatalf("stale %s failure = %#v", name, failure)
			}
		})
	}
}

func TestExecutorAdoptsLegacyRoutingPolicyAuthorityWithDurableReplay(t *testing.T) {
	service := appservice.New()
	if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "adoption.yaml",
		Content:    runtimeExecutorProfile,
	}); err != nil {
		t.Fatalf("save profile: %v", err)
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list baseline: %v", err)
	}
	version, err := stateVersionMessage(baseline.StateVersion)
	if err != nil {
		t.Fatalf("map baseline version: %v", err)
	}
	legacy := false
	payload := &contractv1.AdoptLegacyRoutingPolicyAuthorityRequest{
		ExpectedCatalogStateVersion: version,
		LegacySmartRouting:          &legacy,
		LegacyPreferencesGeneration: 7,
		LegacyHostStateVersion: &contractv1.HostStateVersion{
			Lineage:    "h1:11111111111111111111111111111111",
			Generation: 9,
		},
	}
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	request := runtimeMutationEnvelopeForTest(
		t,
		base,
		"adopt-routing-policy-authority",
		contractv1.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
		payload,
		132,
	)
	first := executeEnvelopeForTest(t, executor, request)
	adoption := first.GetExecute().GetAdoptLegacyRoutingPolicyAuthority()
	if adoption == nil || adoption.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED ||
		!contentSHA256Pattern.MatchString(adoption.GetAdoptionWitnessSha256()) {
		t.Fatalf("OP132 response = %#v error %#v", adoption, first.GetError())
	}
	replayed := executeEnvelopeForTest(t, executor, request).GetExecute().GetAdoptLegacyRoutingPolicyAuthority()
	if replayed == nil ||
		replayed.GetAdoptionWitnessSha256() != adoption.GetAdoptionWitnessSha256() ||
		!proto.Equal(replayed.GetMutation().GetRef(), adoption.GetMutation().GetRef()) ||
		!proto.Equal(replayed.GetMutation().GetStateVersion(), adoption.GetMutation().GetStateVersion()) {
		t.Fatalf("OP132 replay = %#v, want witness/receipt %#v", replayed, adoption)
	}
	query := coreReadEnvelopeForTest(
		base,
		"query-routing-policy-adoption",
		&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{
			QueryMutation: &contractv1.QueryMutationRequest{Ref: proto.Clone(request.GetMutationRef()).(*contractv1.MutationRef)},
		}},
	)
	queried := executeEnvelopeForTest(t, executor, query).GetExecute().GetQueryMutation()
	if queried == nil || queried.GetReceipt().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED ||
		queried.CommittedProfileId != nil {
		t.Fatalf("queried OP132 receipt = %#v", queried)
	}
}

func TestExecutorPolicySelectionHydratesOneAuthoritativeBundleAndLegacyProjection(t *testing.T) {
	service := appservice.New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "policy-selection.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list baseline: %v", err)
	}
	version, err := stateVersionMessage(baseline.StateVersion)
	if err != nil {
		t.Fatalf("map state version: %v", err)
	}
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	legacy := true
	adoptionRequest := runtimeMutationEnvelopeForTest(
		t,
		base,
		"adopt-before-policy-selection",
		contractv1.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
		&contractv1.AdoptLegacyRoutingPolicyAuthorityRequest{
			ExpectedCatalogStateVersion: version,
			LegacySmartRouting:          &legacy,
			LegacyPreferencesGeneration: 1,
			LegacyHostStateVersion: &contractv1.HostStateVersion{
				Lineage: "h1:22222222222222222222222222222222", Generation: 1,
			},
		},
		1321,
	)
	if adopted := executeEnvelopeForTest(t, executor, adoptionRequest).GetExecute().GetAdoptLegacyRoutingPolicyAuthority(); adopted == nil {
		t.Fatal("routing-policy adoption failed")
	}
	readRuntime := func(requestID string) *contractv1.RuntimeConfigResponse {
		t.Helper()
		return executeEnvelopeForTest(
			t,
			executor,
			runtimeReadEnvelopeForTest(profile.ID, base, requestID),
		).GetExecute().GetGetRuntimeConfig()
	}
	initial := readRuntime("runtime-after-adoption")
	if initial.RoutingPolicy == nil || initial.GetRoutingPolicy().GetPolicySha256() == "" ||
		!proto.Equal(initial.GetRuntimePolicy(), initial.GetRoutingPolicy().GetRuntimePolicy()) {
		t.Fatalf("initial OP110 bundle/projection = %#v", initial)
	}

	builtInCommand := &contractv1.UpsertRuntimePolicyRequest{
		ProfileId: profile.ID,
		BuiltIn: &contractv1.SelectBuiltInPolicyCommand{
			Ref:                          &contractv1.BuiltInPolicyRef{Id: "stable-v1", Version: 1},
			ExpectedProfileContentSha256: profile.ContentSHA256,
			ExpectedCurrentPolicySha256:  initial.GetRoutingPolicy().GetPolicySha256(),
		},
	}
	builtInMutation := runtimeMutationEnvelopeForTest(
		t,
		base,
		"select-stable-policy",
		contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY,
		builtInCommand,
		1111,
	)
	requireRuntimeCommitForTest(
		t,
		executeEnvelopeForTest(t, executor, builtInMutation).GetExecute().GetUpsertRuntimePolicy(),
		profile.ID,
	)
	builtIn := readRuntime("runtime-after-stable")
	if builtIn.GetRoutingPolicy().GetMode() != contractv1.RoutingPolicyMode_ROUTING_POLICY_MODE_BUILT_IN ||
		builtIn.GetRoutingPolicy().GetBuiltIn().GetId() != "stable-v1" ||
		builtIn.GetRoutingPolicy().GetRuntimePolicy().GetStrategy() != contractv1.RuntimeStrategy_RUNTIME_STRATEGY_STICKY ||
		!proto.Equal(builtIn.GetRuntimePolicy(), builtIn.GetRoutingPolicy().GetRuntimePolicy()) {
		t.Fatalf("built-in OP110 = %#v", builtIn.GetRoutingPolicy())
	}

	enabled := true
	dynamicRules := false
	customCommand := &contractv1.UpsertRuntimePolicyRequest{
		ProfileId: profile.ID,
		Custom: &contractv1.UpsertCustomRoutingPolicyCommand{
			DynamicRulesEnabled:          &dynamicRules,
			ExpectedProfileContentSha256: profile.ContentSHA256,
			ExpectedCurrentPolicySha256:  builtIn.GetRoutingPolicy().GetPolicySha256(),
			RuntimePolicy: &contractv1.RuntimePolicyCommand{
				Enabled:          &enabled,
				CandidatePaths:   []*contractv1.PathRef{{Type: contractv1.PathType_PATH_TYPE_DIRECT}},
				Strategy:         contractv1.RuntimeStrategy_RUNTIME_STRATEGY_MANUAL_ORDER,
				LogLevel:         contractv1.RuntimeLogLevel_RUNTIME_LOG_LEVEL_DEBUG,
				CacheTtlSeconds:  3600,
				SuspectThreshold: 4,
				ProbeTimeoutMs:   2500,
				ProbeExpected:    "204",
				BandwidthBytes:   262144,
			},
		},
	}
	customMutation := runtimeMutationEnvelopeForTest(
		t,
		base,
		"select-custom-policy",
		contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY,
		customCommand,
		1112,
	)
	requireRuntimeCommitForTest(
		t,
		executeEnvelopeForTest(t, executor, customMutation).GetExecute().GetUpsertRuntimePolicy(),
		profile.ID,
	)
	custom := readRuntime("runtime-after-custom")
	if custom.GetRoutingPolicy().GetMode() != contractv1.RoutingPolicyMode_ROUTING_POLICY_MODE_CUSTOM ||
		custom.GetRoutingPolicy().BuiltIn != nil ||
		custom.GetRoutingPolicy().DynamicRulesEnabled == nil || custom.GetRoutingPolicy().GetDynamicRulesEnabled() ||
		custom.GetRoutingPolicy().GetRuntimePolicy().GetProbeTimeoutMs() != 2500 ||
		!proto.Equal(custom.GetRuntimePolicy(), custom.GetRoutingPolicy().GetRuntimePolicy()) {
		t.Fatalf("custom OP110 = %#v", custom.GetRoutingPolicy())
	}
	prepare := func(requestID, policyHash string) *contractv1.ResponseEnvelope {
		t.Helper()
		return executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(
			base,
			requestID,
			&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PrepareTunnelArtifact{
				PrepareTunnelArtifact: &contractv1.PrepareTunnelArtifactRequest{
					ProfileId:               profile.ID,
					MinimumStateVersion:     proto.Clone(custom.GetStateVersion()).(*contractv1.StateVersion),
					Target:                  contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO,
					ExpectedPolicySha256:    policyHash,
					HostExecutionCapability: tunnelArtifactHostExecutionCapabilityForTest(),
				},
			}},
		))
	}
	artifact := prepare("prepare-authoritative-policy", custom.GetRoutingPolicy().GetPolicySha256())
	evidence := artifact.GetExecute().GetPrepareTunnelArtifact().GetRoutingPolicyEvidence()
	if evidence == nil || evidence.GetPolicySha256() != custom.GetRoutingPolicy().GetPolicySha256() ||
		evidence.GetMode() != contractv1.RoutingPolicyMode_ROUTING_POLICY_MODE_CUSTOM ||
		evidence.DynamicRulesEnabled == nil || evidence.GetDynamicRulesEnabled() {
		t.Fatalf("OP109 routing-policy evidence = %#v error %#v", evidence, artifact.GetError())
	}
	staleArtifact := prepare("prepare-stale-policy", "sha256:"+strings.Repeat("f", 64)).GetError()
	if staleArtifact.GetCode() != contractv1.ErrorCode_ERROR_CODE_CONFLICT || !staleArtifact.GetRetryable() {
		t.Fatalf("stale OP109 policy failure = %#v", staleArtifact)
	}
}

func TestExecutorSaveProfileReconcilesOrRequiresInitialAuthoritativePolicy(t *testing.T) {
	service := appservice.New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "profile-before-adoption.yaml",
		Content:    runtimeExecutorProfile,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list baseline: %v", err)
	}
	version, _ := stateVersionMessage(baseline.StateVersion)
	base := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	legacy := true
	adopt := runtimeMutationEnvelopeForTest(
		t,
		base,
		"adopt-before-profile-save",
		contractv1.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
		&contractv1.AdoptLegacyRoutingPolicyAuthorityRequest{
			ExpectedCatalogStateVersion: version,
			LegacySmartRouting:          &legacy,
			LegacyPreferencesGeneration: 1,
			LegacyHostStateVersion: &contractv1.HostStateVersion{
				Lineage: "h1:33333333333333333333333333333333", Generation: 1,
			},
		},
		1322,
	)
	if got := executeEnvelopeForTest(t, executor, adopt).GetExecute().GetAdoptLegacyRoutingPolicyAuthority(); got == nil {
		t.Fatal("adoption before Profile save failed")
	}

	draft := runtimeExecutorProfile + "\n# same paths, new content identity\n"
	updateLease := stageProfileContentForTest(t, executor, base, draft, 141)
	updateRequest := &contractv1.SaveProfileRequest{
		SourceName:                   "profile-after-adoption.yaml",
		ProfileId:                    stringPointer(profile.ID),
		ExpectedProfileContentSha256: stringPointer(profile.ContentSHA256),
		ContentDescriptor:            proto.Clone(updateLease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
	}
	update := runtimeMutationEnvelopeForTest(
		t,
		base,
		"save-profile-after-adoption",
		contractv1.Operation_OPERATION_SAVE_PROFILE,
		updateRequest,
		1041,
	)
	update.ProfileContentLease = proto.Clone(updateLease).(*contractv1.ProfileContentLease)
	updated := executeEnvelopeForTest(t, executor, update)
	if updated.GetExecute().GetSaveProfile() == nil {
		t.Fatalf("adopted Profile update failed: %#v", updated.GetError())
	}
	updatedProfileHash := canonicalContentSHA256(draft)
	runtime := executeEnvelopeForTest(
		t,
		executor,
		runtimeReadEnvelopeForTest(profile.ID, base, "runtime-after-profile-update"),
	).GetExecute().GetGetRuntimeConfig()
	if runtime.GetRoutingPolicy().GetResolvedProfileContentSha256() != updatedProfileHash ||
		runtime.GetRoutingPolicy().GetPolicySha256() == "" {
		t.Fatalf("updated Profile routing policy = %#v", runtime.GetRoutingPolicy())
	}

	createLease := stageProfileContentForTest(t, executor, base, runtimeExecutorProfile, 142)
	createRequest := &contractv1.SaveProfileRequest{
		SourceName:        "new-profile-after-adoption.yaml",
		ContentDescriptor: proto.Clone(createLease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor),
		InitialRoutingPolicy: &contractv1.InitialRoutingPolicySelection{
			Selection: &contractv1.InitialRoutingPolicySelection_BuiltIn{
				BuiltIn: &contractv1.SelectBuiltInPolicyCommand{
					Ref:                          &contractv1.BuiltInPolicyRef{Id: "smart-balanced-v1", Version: 1},
					ExpectedProfileContentSha256: canonicalContentSHA256(runtimeExecutorProfile),
				},
			},
		},
	}
	create := runtimeMutationEnvelopeForTest(
		t,
		base,
		"create-profile-after-adoption",
		contractv1.Operation_OPERATION_SAVE_PROFILE,
		createRequest,
		1042,
	)
	create.ProfileContentLease = proto.Clone(createLease).(*contractv1.ProfileContentLease)
	created := executeEnvelopeForTest(t, executor, create)
	createdProfile := created.GetExecute().GetSaveProfile().GetProfileId()
	if createdProfile == "" {
		t.Fatalf("adopted Profile create failed: %#v", created.GetError())
	}
	createdRuntime := executeEnvelopeForTest(
		t,
		executor,
		runtimeReadEnvelopeForTest(createdProfile, base, "runtime-after-profile-create"),
	).GetExecute().GetGetRuntimeConfig()
	if createdRuntime.GetRoutingPolicy().GetBuiltIn().GetId() != "smart-balanced-v1" ||
		createdRuntime.GetRoutingPolicy().GetPolicySha256() == "" {
		t.Fatalf("created Profile routing policy = %#v", createdRuntime.GetRoutingPolicy())
	}
}
