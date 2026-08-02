package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestCoreMutationJournalExecutesRuntimeOperationsExactlyOnce(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Second)
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "runtime-journal.yaml",
		Content:    mutationProfileContent(t),
	})
	if err != nil {
		t.Fatalf("save runtime journal profile: %v", err)
	}

	policyRequest := mutationRequestForTest(
		t,
		base,
		700,
		CoreMutationUpsertRuntimePolicy,
		validRuntimePolicyMutationPayload(profile.ID),
	)
	executeRuntimeMutationAndReplay(t, svc, policyRequest, base)
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	if config.RuntimePolicy.Strategy != "latency_first" || config.RuntimePolicy.LogLevel != "info" {
		t.Fatalf("journaled runtime policy = %#v", config.RuntimePolicy)
	}

	createRequest := mutationRequestForTest(
		t,
		base,
		701,
		CoreMutationUpsertRuleOverlay,
		upsertRuleOverlayMutationPayload{
			ProfileID: profile.ID,
			Create:    validRuleOverlayMutationCommand("create.example"),
		},
	)
	executeRuntimeMutationAndReplay(t, svc, createRequest, base.Add(time.Second))
	config = runtimeConfigForMutationTest(t, svc, profile.ID)
	if len(config.RuleOverlays) != 1 {
		t.Fatalf("created rule overlays = %#v", config.RuleOverlays)
	}
	ruleID := config.RuleOverlays[0].ID
	wantRuleID := "rule_" + shortHash([]byte(createRequest.LogicalID))
	if ruleID != wantRuleID {
		t.Fatalf("created rule ID = %q, want deterministic %q", ruleID, wantRuleID)
	}

	updateCommand := validRuleOverlayMutationCommand("updated.example")
	updateCommand.Strategy = "RUNTIME_STRATEGY_MANUAL_ORDER"
	updateRequest := mutationRequestForTest(
		t,
		base,
		702,
		CoreMutationUpsertRuleOverlay,
		upsertRuleOverlayMutationPayload{
			ProfileID: profile.ID,
			Update: &updateRuleOverlayMutationCommand{
				Rule:   *updateCommand,
				RuleID: ruleID,
			},
		},
	)
	executeRuntimeMutationAndReplay(t, svc, updateRequest, base.Add(2*time.Second))
	config = runtimeConfigForMutationTest(t, svc, profile.ID)
	if len(config.RuleOverlays) != 1 || config.RuleOverlays[0].Value != "updated.example" {
		t.Fatalf("updated rule overlays = %#v", config.RuleOverlays)
	}

	deleteRequest := mutationRequestForTest(
		t,
		base,
		703,
		CoreMutationDeleteRuleOverlay,
		deleteRuleOverlayMutationPayload{ProfileID: profile.ID, RuleID: ruleID},
	)
	executeRuntimeMutationAndReplay(t, svc, deleteRequest, base.Add(3*time.Second))
	if config = runtimeConfigForMutationTest(t, svc, profile.ID); len(config.RuleOverlays) != 0 {
		t.Fatalf("deleted rule survived: %#v", config.RuleOverlays)
	}

	seedRuntimeCacheForMutationTest(t, svc, profile.ID, "restore.example")
	clearRequest := mutationRequestForTest(
		t,
		base,
		704,
		CoreMutationClearDecisionCache,
		clearDecisionCacheMutationPayload{
			ProfileID: profile.ID,
			Match: &decisionCacheMatchMutation{
				MatchKind:  "RUNTIME_MATCH_KIND_DOMAIN",
				MatchValue: "restore.example",
			},
		},
	)
	executeRuntimeMutationAndReplay(t, svc, clearRequest, base.Add(4*time.Second))
	config = runtimeConfigForMutationTest(t, svc, profile.ID)
	if len(config.DecisionCache) != 0 || len(config.MetricSamples) != 0 {
		t.Fatalf("journaled cache clear left runtime learning: cache=%#v samples=%#v", config.DecisionCache, config.MetricSamples)
	}
	clearChange := findRuntimeChange(config.ChangeHistory, "decision_cache", "clear_match")
	if clearChange.ID == "" || clearChange.PreviousDecisionCache == nil {
		t.Fatalf("clear change omitted Core-owned rollback snapshot: %#v", clearChange)
	}
	if len(clearChange.PreviousMetricSamples) != 0 {
		t.Fatalf("typed clear persisted metric samples for rollback: %#v", clearChange.PreviousMetricSamples)
	}

	restoreRequest := mutationRequestForTest(
		t,
		base,
		705,
		CoreMutationRestoreDecisionCache,
		restoreDecisionCacheMutationPayload{
			ProfileID:       profile.ID,
			RuntimeChangeID: clearChange.ID,
		},
	)
	executeRuntimeMutationAndReplay(t, svc, restoreRequest, base.Add(5*time.Second))
	config = runtimeConfigForMutationTest(t, svc, profile.ID)
	if len(config.DecisionCache) != 1 || config.DecisionCache[0].Source != "restored" {
		t.Fatalf("journaled cache restore = %#v", config.DecisionCache)
	}
	if len(config.MetricSamples) != 0 {
		t.Fatalf("cache restore reintroduced learning samples: %#v", config.MetricSamples)
	}

	seedRuntimeDiagnosticsForMutationTest(t, svc, profile.ID)
	diagnosticsRequest := mutationRequestForTest(
		t,
		base,
		706,
		CoreMutationClearRuntimeDiagnostics,
		clearRuntimeDiagnosticsMutationPayload{ProfileID: profile.ID},
	)
	executeRuntimeMutationAndReplay(t, svc, diagnosticsRequest, base.Add(6*time.Second))
	config = runtimeConfigForMutationTest(t, svc, profile.ID)
	if len(config.Observations) != 0 || len(config.MetricSamples) != 0 || len(config.DecisionCache) != 0 {
		t.Fatalf("journaled diagnostics clear left data: %#v", config)
	}

	list, err := svc.ListCoreMutations(context.Background(), CoreMutationListRequest{})
	if err != nil {
		t.Fatalf("list Core mutations: %v", err)
	}
	wantOperations := map[CoreMutationOperation]bool{
		CoreMutationUpsertRuntimePolicy:     true,
		CoreMutationUpsertRuleOverlay:       true,
		CoreMutationDeleteRuleOverlay:       true,
		CoreMutationClearDecisionCache:      true,
		CoreMutationRestoreDecisionCache:    true,
		CoreMutationClearRuntimeDiagnostics: true,
	}
	for _, item := range list.Mutations {
		delete(wantOperations, item.Operation)
	}
	if len(wantOperations) != 0 {
		t.Fatalf("runtime operations missing from shared Core journal: %#v", wantOperations)
	}
}

func TestCoreRuntimeMutationJournalReloadResumesAllOperationsWithoutReapplying(t *testing.T) {
	base := mutationTestNow
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "runtime-reload.yaml",
		Content:    mutationProfileContent(t),
	})
	if err != nil {
		t.Fatalf("save reload profile: %v", err)
	}

	requests := make([]CoreMutationExecuteRequest, 0, 6)
	execute := func(request CoreMutationExecuteRequest, now time.Time) {
		t.Helper()
		outcome := executeMutationForTest(t, svc, request, now)
		if outcome.State != MutationStateCommitted || outcome.Replayed {
			t.Fatalf("initial %s outcome = %#v", request.Operation, outcome)
		}
		requests = append(requests, request)
	}

	policy := mutationRequestForTest(t, base, 750, CoreMutationUpsertRuntimePolicy, validRuntimePolicyMutationPayload(profile.ID))
	execute(policy, base)

	create := mutationRequestForTest(t, base, 751, CoreMutationUpsertRuleOverlay, upsertRuleOverlayMutationPayload{
		ProfileID: profile.ID,
		Create:    validRuleOverlayMutationCommand("reload.example"),
	})
	execute(create, base.Add(time.Second))
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	if len(config.RuleOverlays) != 1 {
		t.Fatalf("created reload rule = %#v", config.RuleOverlays)
	}
	remove := mutationRequestForTest(t, base, 752, CoreMutationDeleteRuleOverlay, deleteRuleOverlayMutationPayload{
		ProfileID: profile.ID,
		RuleID:    config.RuleOverlays[0].ID,
	})
	execute(remove, base.Add(2*time.Second))

	seedRuntimeCacheForMutationTest(t, svc, profile.ID, "reload-cache.example")
	clear := mutationRequestForTest(t, base, 753, CoreMutationClearDecisionCache, clearDecisionCacheMutationPayload{
		ProfileID: profile.ID,
		Match: &decisionCacheMatchMutation{
			MatchKind:  "RUNTIME_MATCH_KIND_DOMAIN",
			MatchValue: "reload-cache.example",
		},
	})
	execute(clear, base.Add(3*time.Second))
	config = runtimeConfigForMutationTest(t, svc, profile.ID)
	clearChange := findRuntimeChange(config.ChangeHistory, "decision_cache", "clear_match")
	if clearChange.ID == "" {
		t.Fatal("cache clear did not persist a restorable runtime change")
	}
	restore := mutationRequestForTest(t, base, 754, CoreMutationRestoreDecisionCache, restoreDecisionCacheMutationPayload{
		ProfileID:       profile.ID,
		RuntimeChangeID: clearChange.ID,
	})
	execute(restore, base.Add(4*time.Second))

	seedRuntimeDiagnosticsForMutationTest(t, svc, profile.ID)
	clearDiagnostics := mutationRequestForTest(t, base, 755, CoreMutationClearRuntimeDiagnostics, clearRuntimeDiagnosticsMutationPayload{
		ProfileID: profile.ID,
	})
	execute(clearDiagnostics, base.Add(5*time.Second))

	wantGeneration := storeGenerationForTest(store)
	wantConfig := runtimeConfigForMutationTest(t, svc, profile.ID)
	reloadedStore, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload runtime mutation store: %v", err)
	}
	if reloadedStore.version.Generation != wantGeneration {
		t.Fatalf("reloaded generation = %d, want %d", reloadedStore.version.Generation, wantGeneration)
	}
	reloadedService := newServiceWithStore(reloadedStore)
	loadedConfig := runtimeConfigForMutationTest(t, reloadedService, profile.ID)
	if loadedConfig.ProfileID != wantConfig.ProfileID ||
		loadedConfig.StateVersion.Generation != wantConfig.StateVersion.Generation ||
		loadedConfig.RuntimePolicy.Strategy != wantConfig.RuntimePolicy.Strategy ||
		len(loadedConfig.RuleOverlays) != len(wantConfig.RuleOverlays) ||
		len(loadedConfig.DecisionCache) != len(wantConfig.DecisionCache) ||
		len(loadedConfig.Observations) != len(wantConfig.Observations) ||
		len(loadedConfig.MetricSamples) != len(wantConfig.MetricSamples) ||
		len(loadedConfig.ChangeHistory) != len(wantConfig.ChangeHistory) {
		t.Fatalf("reloaded runtime state does not match committed state\ngot:  %#v\nwant: %#v", loadedConfig, wantConfig)
	}
	for index, request := range requests {
		outcome, resumeErr := reloadedService.resumeCoreMutationAt(
			context.Background(),
			CoreMutationResumeRequest{LogicalID: request.LogicalID},
			base.Add(time.Duration(10+index)*time.Second),
		)
		if resumeErr != nil {
			t.Fatalf("resume reloaded %s: %v", request.Operation, resumeErr)
		}
		if outcome.State != MutationStateCommitted || !outcome.Replayed || outcome.StateVersion.Generation == 0 {
			t.Fatalf("resumed reloaded %s outcome = %#v", request.Operation, outcome)
		}
	}
	if reloadedStore.version.Generation != wantGeneration {
		t.Fatalf("replayed runtime mutations advanced generation to %d, want %d", reloadedStore.version.Generation, wantGeneration)
	}
	if got := runtimeConfigForMutationTest(t, reloadedService, profile.ID); !reflect.DeepEqual(got, loadedConfig) {
		t.Fatalf("runtime state changed after reload replay\ngot:  %#v\nwant: %#v", got, loadedConfig)
	}
}

func TestCoreRuntimeMutationValidationIsFailClosed(t *testing.T) {
	profileID := "profile-runtime"
	validRule := validRuleOverlayMutationCommand("valid.example")
	duplicatePolicyPaths := validRuntimePolicyMutationPayload(profileID)
	duplicatePolicyPaths.Policy.CandidatePaths = append(
		duplicatePolicyPaths.Policy.CandidatePaths,
		runtimeMutationPath{Type: "PATH_TYPE_DIRECT"},
	)
	invalidPolicyLogLevel := validRuntimePolicyMutationPayload(profileID)
	invalidPolicyLogLevel.Policy.LogLevel = "RUNTIME_LOG_LEVEL_UNSPECIFIED"
	invalidPolicyProbe := validRuntimePolicyMutationPayload(profileID)
	invalidPolicyProbe.Policy.ProbeExpected = " auto "
	missingRulePath := *validRule
	missingRulePath.CandidatePaths = nil
	missingRulePath.FixedPath = nil
	invalidFixedPath := *validRule
	invalidFixedPath.FixedPath = &runtimeMutationPath{Type: "PATH_TYPE_DIRECT", Name: "named-direct"}
	invalidCIDR := *validRule
	invalidCIDR.Kind = "RUNTIME_MATCH_KIND_IP_CIDR"
	invalidCIDR.Value = "2001:db8::/32"
	tests := []struct {
		name      string
		operation CoreMutationOperation
		payload   any
	}{
		{
			name:      "policy enabled presence",
			operation: CoreMutationUpsertRuntimePolicy,
			payload: upsertRuntimePolicyMutationPayload{
				ProfileID: profileID,
				Policy:    &runtimePolicyMutationCommand{},
			},
		},
		{
			name:      "policy duplicate paths",
			operation: CoreMutationUpsertRuntimePolicy,
			payload:   duplicatePolicyPaths,
		},
		{
			name:      "policy unsupported log level",
			operation: CoreMutationUpsertRuntimePolicy,
			payload:   invalidPolicyLogLevel,
		},
		{
			name:      "policy probe text is not canonical",
			operation: CoreMutationUpsertRuntimePolicy,
			payload:   invalidPolicyProbe,
		},
		{
			name:      "rule action absent",
			operation: CoreMutationUpsertRuleOverlay,
			payload:   upsertRuleOverlayMutationPayload{ProfileID: profileID},
		},
		{
			name:      "rule action ambiguous",
			operation: CoreMutationUpsertRuleOverlay,
			payload: upsertRuleOverlayMutationPayload{
				ProfileID: profileID,
				Create:    validRule,
				Update:    &updateRuleOverlayMutationCommand{RuleID: "rule-existing", Rule: *validRule},
			},
		},
		{
			name:      "rule path selection absent",
			operation: CoreMutationUpsertRuleOverlay,
			payload: upsertRuleOverlayMutationPayload{
				ProfileID: profileID,
				Create:    &missingRulePath,
			},
		},
		{
			name:      "rule fixed path invalid",
			operation: CoreMutationUpsertRuleOverlay,
			payload: upsertRuleOverlayMutationPayload{
				ProfileID: profileID,
				Create:    &invalidFixedPath,
			},
		},
		{
			name:      "rule CIDR family mismatch",
			operation: CoreMutationUpsertRuleOverlay,
			payload: upsertRuleOverlayMutationPayload{
				ProfileID: profileID,
				Create:    &invalidCIDR,
			},
		},
		{
			name:      "rule update identity missing",
			operation: CoreMutationUpsertRuleOverlay,
			payload: upsertRuleOverlayMutationPayload{
				ProfileID: profileID,
				Update:    &updateRuleOverlayMutationCommand{Rule: *validRule},
			},
		},
		{
			name:      "cache scope absent",
			operation: CoreMutationClearDecisionCache,
			payload:   clearDecisionCacheMutationPayload{ProfileID: profileID},
		},
		{
			name:      "cache scope ambiguous",
			operation: CoreMutationClearDecisionCache,
			payload: clearDecisionCacheMutationPayload{
				All:       &clearAllDecisionCacheMutation{},
				Match:     &decisionCacheMatchMutation{MatchKind: "RUNTIME_MATCH_KIND_DOMAIN", MatchValue: "example.com"},
				ProfileID: profileID,
			},
		},
		{
			name:      "cache match value missing",
			operation: CoreMutationClearDecisionCache,
			payload: clearDecisionCacheMutationPayload{
				Match:     &decisionCacheMatchMutation{MatchKind: "RUNTIME_MATCH_KIND_DOMAIN"},
				ProfileID: profileID,
			},
		},
		{
			name:      "restore change identity missing",
			operation: CoreMutationRestoreDecisionCache,
			payload:   restoreDecisionCacheMutationPayload{ProfileID: profileID},
		},
		{
			name:      "diagnostics profile identity is not canonical",
			operation: CoreMutationClearRuntimeDiagnostics,
			payload:   clearRuntimeDiagnosticsMutationPayload{ProfileID: " profile-runtime"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw := mustMarshalMutationPayload(t, test.payload)
			if _, _, _, err := canonicalRuntimeMutationPayload(test.operation, raw); err == nil {
				t.Fatal("invalid runtime command was accepted")
			}
		})
	}
}

func TestCoreRuntimeMutationCanonicalFingerprintsMatchContractFixtures(t *testing.T) {
	enabled := true
	tests := []struct {
		operation CoreMutationOperation
		payload   any
		want      string
	}{
		{
			CoreMutationUpsertRuntimePolicy,
			upsertRuntimePolicyMutationPayload{
				ProfileID: "profile-home",
				Policy: &runtimePolicyMutationCommand{
					BandwidthBytes:   524288,
					CacheTTLSeconds:  604800,
					CandidatePaths:   []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
					Enabled:          &enabled,
					LogLevel:         "RUNTIME_LOG_LEVEL_INFO",
					ProbeExpected:    "auto",
					ProbeTimeoutMS:   5000,
					Strategy:         "RUNTIME_STRATEGY_BALANCED",
					SuspectThreshold: 2,
				},
			},
			"f9a26124255f37fc0de1d405dd1045cff517fbc5d30d0f82fd1c1718581c39b8",
		},
		{
			CoreMutationUpsertRuleOverlay,
			upsertRuleOverlayMutationPayload{
				Create: &ruleOverlayMutationCommand{
					CacheTTLSeconds: 604800,
					CandidatePaths:  []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
					Enabled:         &enabled,
					FixedPath:       &runtimeMutationPath{Type: "PATH_TYPE_DIRECT"},
					Kind:            "RUNTIME_MATCH_KIND_DOMAIN_SUFFIX",
					Name:            "Example",
					Strategy:        "RUNTIME_STRATEGY_MANUAL_ORDER",
					Value:           "example.com",
				},
				ProfileID: "profile-home",
			},
			"30437dadad5e8403b579c3542457f2a87fd117bc8f752acf7d1923a34f85f990",
		},
		{
			CoreMutationDeleteRuleOverlay,
			deleteRuleOverlayMutationPayload{ProfileID: "profile-home", RuleID: "rule-example"},
			"d654f68e6d36a9ba2790f645b4495315542cde846893f874750d930104a63fb7",
		},
		{
			CoreMutationClearDecisionCache,
			clearDecisionCacheMutationPayload{
				Match: &decisionCacheMatchMutation{
					MatchKind:  "RUNTIME_MATCH_KIND_DOMAIN",
					MatchValue: "example.com",
				},
				ProfileID: "profile-home",
			},
			"b6795136cea117b90b569b0b645815c5271f059707ab0ba4f94ef7ae20f06cad",
		},
		{
			CoreMutationRestoreDecisionCache,
			restoreDecisionCacheMutationPayload{ProfileID: "profile-home", RuntimeChangeID: "change-clear-example"},
			"5b8b5459f89912ae3ce5f2bdf9a36015ceae577701460ac2782ab33d716101b6",
		},
		{
			CoreMutationClearRuntimeDiagnostics,
			clearRuntimeDiagnosticsMutationPayload{ProfileID: "profile-home"},
			"1af21c45b620219f8dbca3d559bd3d2cb1d1f6137b7f5692423c984a1255bd25",
		},
	}
	for _, test := range tests {
		t.Run(string(test.operation), func(t *testing.T) {
			raw := mustMarshalMutationPayload(t, test.payload)
			canonical, _, err := canonicalCoreMutationPayload(test.operation, raw)
			if err != nil {
				t.Fatalf("canonicalize fixture payload: %v", err)
			}
			if got := sha256Hex(canonical); got != test.want {
				t.Fatalf("canonical payload %s fingerprint = %s, want %s\npayload=%s", test.operation, got, test.want, canonical)
			}
		})
	}
}

func TestCoreRuntimeMutationMissingTargetsRejectWithoutBusinessEffects(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Second)
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "runtime-missing.yaml",
		Content:    mutationProfileContent(t),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	tests := []struct {
		operation CoreMutationOperation
		payload   any
	}{
		{
			CoreMutationUpsertRuleOverlay,
			upsertRuleOverlayMutationPayload{
				ProfileID: profile.ID,
				Update: &updateRuleOverlayMutationCommand{
					RuleID: "missing-rule",
					Rule:   *validRuleOverlayMutationCommand("missing.example"),
				},
			},
		},
		{
			CoreMutationDeleteRuleOverlay,
			deleteRuleOverlayMutationPayload{ProfileID: profile.ID, RuleID: "missing-rule"},
		},
		{
			CoreMutationRestoreDecisionCache,
			restoreDecisionCacheMutationPayload{ProfileID: profile.ID, RuntimeChangeID: "missing-change"},
		},
	}
	for index, test := range tests {
		request := mutationRequestForTest(t, base, 720+index, test.operation, test.payload)
		outcome := executeMutationForTest(t, svc, request, base.Add(time.Duration(index)*time.Second))
		if outcome.State != MutationStateRejectedTerminal || outcome.ErrorCode != "not_found" {
			t.Fatalf("%s missing target outcome = %#v", test.operation, outcome)
		}
	}
	if config := runtimeConfigForMutationTest(t, svc, profile.ID); len(config.RuleOverlays) != 0 || len(config.DecisionCache) != 0 {
		t.Fatalf("rejected runtime mutations changed business state: %#v", config)
	}
}

func executeRuntimeMutationAndReplay(
	t *testing.T,
	svc *Service,
	request CoreMutationExecuteRequest,
	now time.Time,
) {
	t.Helper()
	first := executeMutationForTest(t, svc, request, now)
	if first.State != MutationStateCommitted || !first.Terminal || first.Replayed {
		t.Fatalf("first %s outcome = %#v", request.Operation, first)
	}
	store := svc.stateStore()
	beforeGeneration := storeGenerationForTest(store)
	store.mu.Lock()
	beforeChanges := cloneRuntimeChanges(store.state.RuntimeChanges[mutationResultProfileIDForTest(t, first)])
	store.mu.Unlock()
	replayed := executeMutationForTest(t, svc, request, now.Add(time.Second))
	if !replayed.Replayed || !reflect.DeepEqual(replayed.Result, first.Result) || replayed.StateVersion.Generation != first.StateVersion.Generation {
		t.Fatalf("replayed %s outcome = %#v, want %#v", request.Operation, replayed, first)
	}
	if got := storeGenerationForTest(store); got != beforeGeneration {
		t.Fatalf("replayed %s advanced generation from %d to %d", request.Operation, beforeGeneration, got)
	}
	store.mu.Lock()
	afterChanges := cloneRuntimeChanges(store.state.RuntimeChanges[mutationResultProfileIDForTest(t, first)])
	store.mu.Unlock()
	if !reflect.DeepEqual(afterChanges, beforeChanges) {
		t.Fatalf("replayed %s duplicated runtime history", request.Operation)
	}
}

func validRuntimePolicyMutationPayload(profileID string) upsertRuntimePolicyMutationPayload {
	enabled := true
	return upsertRuntimePolicyMutationPayload{
		ProfileID: profileID,
		Policy: &runtimePolicyMutationCommand{
			BandwidthBytes:   512 * 1024,
			CacheTTLSeconds:  3600,
			CandidatePaths:   []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
			Enabled:          &enabled,
			LogLevel:         "RUNTIME_LOG_LEVEL_INFO",
			ProbeExpected:    "auto",
			ProbeTimeoutMS:   5000,
			Strategy:         "RUNTIME_STRATEGY_LATENCY_FIRST",
			SuspectThreshold: 2,
		},
	}
}

func validRuleOverlayMutationCommand(value string) *ruleOverlayMutationCommand {
	enabled := true
	return &ruleOverlayMutationCommand{
		CacheTTLSeconds: 3600,
		CandidatePaths:  []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
		Enabled:         &enabled,
		Kind:            "RUNTIME_MATCH_KIND_DOMAIN",
		Strategy:        "RUNTIME_STRATEGY_LATENCY_FIRST",
		Value:           value,
	}
}

func runtimeConfigForMutationTest(t *testing.T, svc *Service, profileID string) *model.RuntimeConfig {
	t.Helper()
	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{
		ProfileID:        profileID,
		MaxObservations:  200,
		MaxMetricSamples: 200,
		MaxChangeHistory: 50,
	})
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	return config
}

func seedRuntimeCacheForMutationTest(t *testing.T, svc *Service, profileID string, value string) {
	t.Helper()
	store := svc.stateStore()
	store.mu.Lock()
	version := store.versionLocked()
	err := store.mutateAndSaveLocked(func() {
		store.state.DecisionCache[profileID] = []model.DecisionCache{{
			ID:           cacheID(profileID, "DOMAIN", value),
			ProfileID:    profileID,
			MatchKind:    "DOMAIN",
			MatchValue:   value,
			SelectedPath: model.PathRef{Type: "direct"},
			Strategy:     "latency_first",
			Source:       "runtime",
			CreatedAt:    mutationTestNow.Unix(),
			UpdatedAt:    mutationTestNow.Unix(),
			ExpiresAt:    0,
		}}
		store.state.MetricSamples[profileID] = storedMetricSamplesForTest(profileID, version, []model.MetricSample{{
			ProfileID:  profileID,
			MatchKind:  "DOMAIN",
			MatchValue: value,
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
			LatencyMS:  10,
			RecordedAt: mutationTestNow.Unix(),
		}})
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed runtime cache: %v", err)
	}
}

func seedRuntimeDiagnosticsForMutationTest(t *testing.T, svc *Service, profileID string) {
	t.Helper()
	store := svc.stateStore()
	store.mu.Lock()
	version := store.versionLocked()
	err := store.mutateAndSaveLocked(func() {
		store.state.Observations[profileID] = storedRuntimeObservationsForTest(profileID, version, []model.RuntimeObservation{{
			ID:        "observation-runtime-journal",
			ProfileID: profileID,
			State:     "closed",
			Host:      "diagnostic.example",
			Suspect:   true,
		}})
		store.state.MetricSamples[profileID] = storedMetricSamplesForTest(profileID, version, []model.MetricSample{{
			ProfileID:  profileID,
			MatchKind:  "DOMAIN",
			MatchValue: "diagnostic.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    false,
		}})
		store.state.DecisionCache[profileID] = []model.DecisionCache{{
			ID:           cacheID(profileID, "DOMAIN", "diagnostic.example"),
			ProfileID:    profileID,
			MatchKind:    "DOMAIN",
			MatchValue:   "diagnostic.example",
			SelectedPath: model.PathRef{Type: "direct"},
			ExpiresAt:    0,
		}}
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed runtime diagnostics: %v", err)
	}
}

func mustMarshalMutationPayload(t *testing.T, payload any) []byte {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal mutation payload: %v", err)
	}
	return raw
}
