package appservice

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestAdoptedProfileSaveCreatesInitialBuiltinAndReconcilesCustomDrift(t *testing.T) {
	service, profileID := adoptedRoutingPolicyServiceForTest(t)
	store := service.stateStore()
	store.mu.Lock()
	baseProfile := cloneProfile(store.state.Profiles[profileID].Profile)
	baseContent := store.state.Profiles[profileID].Content
	baseBundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()

	updatedContent := baseContent + "\n# profile save keeps paths\n"
	update := mutationRequestForTest(t, mutationTestNow.Add(time.Second), 104101, CoreMutationSaveProfile, model.ImportProfileRequest{
		ProfileID:                    &profileID,
		SourceName:                   "updated.yaml",
		Content:                      updatedContent,
		ExpectedProfileContentSHA256: &baseProfile.ContentSHA256,
	})
	updated := executeMutationForTest(t, service, update, mutationTestNow.Add(time.Second))
	if updated.State != MutationStateCommitted {
		t.Fatalf("same-path Profile update = %#v", updated)
	}
	store.mu.Lock()
	updatedProfile := cloneProfile(store.state.Profiles[profileID].Profile)
	updatedBundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()
	if updatedBundle.ResolvedProfileContentSHA256 != updatedProfile.ContentSHA256 ||
		updatedBundle.PolicySHA256 == baseBundle.PolicySHA256 ||
		updatedBundle.Compatibility != model.RoutingPolicyCompatibilityApplicable {
		t.Fatalf("same-path reconciled bundle = %#v", updatedBundle)
	}

	newContent := baseContent + "\n# independent Profile\n"
	_, newHash := profileContentMetadata(newContent)
	initial := json.RawMessage(fmt.Sprintf(
		`{"built_in":{"expected_profile_content_sha256":%q,"ref":{"id":"smart-balanced-v1","version":1}}}`,
		newHash,
	))
	create := mutationRequestForTest(t, mutationTestNow.Add(2*time.Second), 104102, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName:           "created.yaml",
		Content:              newContent,
		InitialRoutingPolicy: initial,
	})
	created := executeMutationForTest(t, service, create, mutationTestNow.Add(2*time.Second))
	if created.State != MutationStateCommitted {
		t.Fatalf("initial built-in Profile create = %#v", created)
	}
	createdID := mutationResultProfileIDForTest(t, created)
	store.mu.Lock()
	createdBundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[createdID])
	store.mu.Unlock()
	if createdBundle.Mode != model.RoutingPolicyModeBuiltIn ||
		createdBundle.BuiltIn == nil || createdBundle.BuiltIn.ID != "smart-balanced-v1" ||
		createdBundle.PolicySHA256 == "" {
		t.Fatalf("created Profile bundle = %#v", createdBundle)
	}

	customContent := baseContent + "\n# initial custom Profile\n"
	_, customHash := profileContentMetadata(customContent)
	dynamicRules := false
	enabled := true
	customInitialBytes, err := json.Marshal(initialRoutingPolicySelectionMutation{
		Custom: &upsertCustomRoutingPolicyMutationCommand{
			DynamicRulesEnabled:          &dynamicRules,
			ExpectedProfileContentSHA256: customHash,
			RuntimePolicy: runtimePolicyMutationCommand{
				BandwidthBytes:   262144,
				CacheTTLSeconds:  3600,
				CandidatePaths:   []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
				Enabled:          &enabled,
				LogLevel:         "RUNTIME_LOG_LEVEL_DEBUG",
				ProbeExpected:    "204",
				ProbeTimeoutMS:   2500,
				Strategy:         "RUNTIME_STRATEGY_MANUAL_ORDER",
				SuspectThreshold: 4,
			},
		},
	})
	if err != nil {
		t.Fatalf("encode initial custom policy: %v", err)
	}
	customCreate := mutationRequestForTest(t, mutationTestNow.Add(2500*time.Millisecond), 104105, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName:           "initial-custom.yaml",
		Content:              customContent,
		InitialRoutingPolicy: customInitialBytes,
	})
	customCreated := executeMutationForTest(t, service, customCreate, mutationTestNow.Add(2500*time.Millisecond))
	if customCreated.State != MutationStateCommitted {
		t.Fatalf("initial custom Profile create = %#v", customCreated)
	}
	customID := mutationResultProfileIDForTest(t, customCreated)
	store.mu.Lock()
	customBundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[customID])
	store.mu.Unlock()
	if customBundle.Mode != model.RoutingPolicyModeCustom || customBundle.BuiltIn != nil ||
		customBundle.DynamicRulesEnabled == nil || *customBundle.DynamicRulesEnabled ||
		customBundle.RuntimePolicy.ProbeTimeoutMS != 2500 {
		t.Fatalf("initial custom bundle = %#v", customBundle)
	}

	directFirstBytes, err := json.Marshal(initialRoutingPolicySelectionMutation{
		BuiltIn: &selectBuiltInPolicyMutationCommand{
			ExpectedProfileContentSHA256: customHash,
			Ref:                          builtInPolicyMutationRef{ID: "direct-first-v1", Version: 1},
		},
	})
	if err != nil {
		t.Fatalf("encode direct-first selection: %v", err)
	}
	directFirst := mutationRequestForTest(t, mutationTestNow.Add(2750*time.Millisecond), 104106, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName:           "direct-first-needs-path.yaml",
		Content:              customContent,
		InitialRoutingPolicy: directFirstBytes,
	})
	if outcome := executeMutationForTest(t, service, directFirst, mutationTestNow.Add(2750*time.Millisecond)); outcome.State != MutationStateRejectedTerminal || outcome.ErrorCode != "failed_precondition" {
		t.Fatalf("unselected direct-first create = %#v", outcome)
	}

	missingInitial := mutationRequestForTest(t, mutationTestNow.Add(3*time.Second), 104103, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "missing-initial.yaml",
		Content:    newContent + "\n# missing initial\n",
	})
	rejected := executeMutationForTest(t, service, missingInitial, mutationTestNow.Add(3*time.Second))
	if rejected.State != MutationStateRejectedTerminal || rejected.ErrorCode != "failed_precondition" {
		t.Fatalf("missing initial policy outcome = %#v", rejected)
	}

	minimal := "mixed-port: 7890\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n"
	_, minimalHash := profileContentMetadata(minimal)
	acknowledge := true
	reconcileBytes, err := json.Marshal(routingPolicyReconcileMutation{
		AcknowledgeCustomNeedsAttention: &acknowledge,
		ExpectedCurrentPolicySHA256:     updatedBundle.PolicySHA256,
	})
	if err != nil {
		t.Fatalf("encode reconcile: %v", err)
	}
	drift := mutationRequestForTest(t, mutationTestNow.Add(4*time.Second), 104104, CoreMutationSaveProfile, model.ImportProfileRequest{
		ProfileID:                    &profileID,
		SourceName:                   "path-drift.yaml",
		Content:                      minimal,
		ExpectedProfileContentSHA256: &updatedProfile.ContentSHA256,
		RoutingPolicyReconcile:       reconcileBytes,
	})
	drifted := executeMutationForTest(t, service, drift, mutationTestNow.Add(4*time.Second))
	if drifted.State != MutationStateCommitted {
		t.Fatalf("acknowledged custom drift = %#v", drifted)
	}
	store.mu.Lock()
	driftBundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()
	if driftBundle.ResolvedProfileContentSHA256 != minimalHash ||
		driftBundle.Compatibility != model.RoutingPolicyCompatibilityProfileChanged ||
		len(driftBundle.Issues) == 0 || driftBundle.PolicySHA256 == "" {
		t.Fatalf("acknowledged drift bundle = %#v", driftBundle)
	}
}

func TestRoutingPolicyProfileMutationCanonicalShapesFailClosed(t *testing.T) {
	validHash := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	currentHash := "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	enabled := true
	dynamicRules := true
	validRuntime := runtimePolicyMutationCommand{
		BandwidthBytes:   524288,
		CacheTTLSeconds:  604800,
		CandidatePaths:   []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
		Enabled:          &enabled,
		LogLevel:         "RUNTIME_LOG_LEVEL_ERROR",
		ProbeExpected:    "auto",
		ProbeTimeoutMS:   5000,
		Strategy:         "RUNTIME_STRATEGY_BALANCED",
		SuspectThreshold: 2,
	}
	validBuiltIn := &selectBuiltInPolicyMutationCommand{
		ExpectedProfileContentSHA256: validHash,
		Ref:                          builtInPolicyMutationRef{ID: "stable-v1", Version: 1},
	}
	validCustom := &upsertCustomRoutingPolicyMutationCommand{
		DynamicRulesEnabled:          &dynamicRules,
		ExpectedProfileContentSHA256: validHash,
		RuntimePolicy:                validRuntime,
	}
	initialCases := []json.RawMessage{
		json.RawMessage(`{`),
		json.RawMessage(`{}`),
		mustJSONForRoutingPolicyTest(t, initialRoutingPolicySelectionMutation{BuiltIn: validBuiltIn, Custom: validCustom}),
		mustJSONForRoutingPolicyTest(t, initialRoutingPolicySelectionMutation{BuiltIn: &selectBuiltInPolicyMutationCommand{
			ExpectedCurrentPolicySHA256:  currentHash,
			ExpectedProfileContentSHA256: validHash,
			Ref:                          builtInPolicyMutationRef{ID: "stable-v1", Version: 1},
		}}),
		mustJSONForRoutingPolicyTest(t, initialRoutingPolicySelectionMutation{BuiltIn: &selectBuiltInPolicyMutationCommand{
			ExpectedProfileContentSHA256: validHash,
			Ref:                          builtInPolicyMutationRef{ID: "INVALID", Version: 0},
		}}),
		mustJSONForRoutingPolicyTest(t, initialRoutingPolicySelectionMutation{Custom: &upsertCustomRoutingPolicyMutationCommand{
			DynamicRulesEnabled:          &dynamicRules,
			ExpectedCurrentPolicySHA256:  currentHash,
			ExpectedProfileContentSHA256: validHash,
			RuntimePolicy:                validRuntime,
		}}),
		mustJSONForRoutingPolicyTest(t, initialRoutingPolicySelectionMutation{Custom: &upsertCustomRoutingPolicyMutationCommand{
			ExpectedProfileContentSHA256: validHash,
			RuntimePolicy:                validRuntime,
		}}),
	}
	for index, raw := range initialCases {
		if _, _, err := canonicalInitialRoutingPolicySelection(raw); err == nil {
			t.Fatalf("invalid initial routing-policy case %d succeeded", index)
		}
	}

	validReconcileBuiltIn := *validBuiltIn
	validReconcileBuiltIn.ExpectedCurrentPolicySHA256 = currentHash
	reconcileCases := []json.RawMessage{
		json.RawMessage(`{`),
		json.RawMessage(`{}`),
		mustJSONForRoutingPolicyTest(t, routingPolicyReconcileMutation{
			AcceptBuiltinResolution:         &validReconcileBuiltIn,
			AcknowledgeCustomNeedsAttention: &dynamicRules,
			ExpectedCurrentPolicySHA256:     currentHash,
		}),
		mustJSONForRoutingPolicyTest(t, routingPolicyReconcileMutation{
			AcceptBuiltinResolution: &selectBuiltInPolicyMutationCommand{
				ExpectedCurrentPolicySHA256:  validHash,
				ExpectedProfileContentSHA256: validHash,
				Ref:                          builtInPolicyMutationRef{ID: "stable-v1", Version: 1},
			},
			ExpectedCurrentPolicySHA256: currentHash,
		}),
		mustJSONForRoutingPolicyTest(t, routingPolicyReconcileMutation{
			AcknowledgeCustomNeedsAttention: boolPointerForRoutingPolicyTest(false),
			ExpectedCurrentPolicySHA256:     currentHash,
		}),
	}
	for index, raw := range reconcileCases {
		if _, _, err := canonicalRoutingPolicyReconcile(raw); err == nil {
			t.Fatalf("invalid routing-policy reconcile case %d succeeded", index)
		}
	}
}

func mustJSONForRoutingPolicyTest(t *testing.T, value any) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal routing-policy test value: %v", err)
	}
	return encoded
}
