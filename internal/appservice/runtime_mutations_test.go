package appservice

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestClearRuntimeDiagnosticsClearsRuntimeEvidence(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{
			{
				ID:          "conn-1",
				State:       "closed",
				Host:        "blocked.example.invalid",
				UploadBytes: 512,
				ClosedAt:    100,
			},
		},
	}); err != nil {
		t.Fatalf("report observation: %v", err)
	}
	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:         "live-before-clear",
			State:      "active",
			Host:       "live.example",
			ObservedAt: time.Now().Unix(),
		}},
	}); err != nil {
		t.Fatalf("report live observation: %v", err)
	}
	if _, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-mutations-43", MatchKind: "DOMAIN",
				MatchValue:    "blocked.example.invalid",
				Path:          model.PathRef{Type: "direct"},
				Success:       false,
				TransferBytes: 512,
				FailureReason: "closed without downstream traffic",
				RecordedAt:    101,
			},
		},
	}); err != nil {
		t.Fatalf("report sample: %v", err)
	}
	before, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("runtime config before clear: %v", err)
	}
	if len(before.Observations) == 0 || len(before.MetricSamples) == 0 {
		t.Fatalf("expected runtime evidence before clear: %#v", before)
	}
	cleared := clearRuntimeDiagnosticsForTest(t, svc, profile.ID)
	if len(cleared.Observations) != 0 {
		t.Fatalf("observations after clear = %#v, want empty", cleared.Observations)
	}
	if len(cleared.MetricSamples) != 0 {
		t.Fatalf("metric samples after clear = %#v, want empty", cleared.MetricSamples)
	}
	if len(cleared.DecisionCache) != 0 {
		t.Fatalf("decision cache after clear = %#v, want empty", cleared.DecisionCache)
	}
}

func TestDeleteProfileClearsProcessLocalRuntimeObservations(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "delete-live.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:         "live-before-delete",
			State:      "active",
			Host:       "live.example",
			ObservedAt: time.Now().Unix(),
		}},
	}); err != nil {
		t.Fatalf("report live observation: %v", err)
	}
	if _, err := svc.deleteProfileDirectForTest(context.Background(), model.ProfileIDRequest{ProfileID: profile.ID}); err != nil {
		t.Fatalf("delete profile: %v", err)
	}
	store := svc.stateStore()
	store.mu.Lock()
	remaining := len(store.liveObservations[profile.ID])
	store.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("deleted profile retained %d process-local observations", remaining)
	}
}

func TestJournalDeleteProfileClearsProcessLocalRuntimeObservations(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "journal-delete-live.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:         "live-before-journal-delete",
			State:      "active",
			Host:       "live.example",
			ObservedAt: time.Now().Unix(),
		}},
	}); err != nil {
		t.Fatalf("report live observation: %v", err)
	}
	request := mutationRequestForTest(
		t,
		mutationTestNow,
		991,
		CoreMutationDeleteProfile,
		model.DeleteProfileRequest{
			ProfileID: profile.ID,
			Owner:     profileCatalogMutationOwnerForTest(t, svc, profile.ID),
		},
	)
	outcome := executeMutationForTest(t, svc, request, mutationTestNow)
	if outcome.State != MutationStateCommitted {
		t.Fatalf("delete mutation outcome = %#v", outcome)
	}
	store := svc.stateStore()
	store.mu.Lock()
	remaining := len(store.liveObservations[profile.ID])
	store.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("journal-deleted profile retained %d process-local observations", remaining)
	}
}

func TestClearDecisionCacheAlsoRemovesMatchingMetricSamples(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-mutations-95", MatchKind: "DOMAIN",
				MatchValue: "clear-one.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
			{ID: "test-metric-runtime-mutations-102", MatchKind: "DOMAIN",
				MatchValue: "keep.example",
				Path:       model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Success:    true,
				LatencyMS:  24,
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "clear-one.example", SelectedPath: model.PathRef{Type: "direct"}},
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "keep.example", SelectedPath: model.PathRef{Type: "proxy_group", Name: "AUTO"}},
	)
	_ = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "clear-one.example",
	}})
	_ = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "keep.example",
	}})

	config = clearDecisionCacheMatchForTest(
		t,
		svc,
		profile.ID,
		"DOMAIN",
		"clear-one.example",
	)
	for _, cache := range config.DecisionCache {
		if cache.MatchKind == "DOMAIN" && cache.MatchValue == "clear-one.example" {
			t.Fatalf("cleared cache was rebuilt from stale metric samples: %#v", cache)
		}
	}
	_ = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "keep.example",
	}})
	for _, sample := range config.MetricSamples {
		if sample.MatchKind == "DOMAIN" && sample.MatchValue == "clear-one.example" {
			t.Fatalf("cleared metric sample survived: %#v", sample)
		}
	}
	var keptSample bool
	for _, sample := range config.MetricSamples {
		if sample.MatchKind == "DOMAIN" && sample.MatchValue == "keep.example" {
			keptSample = true
		}
	}
	if !keptSample {
		t.Fatalf("unrelated metric sample was removed: %#v", config.MetricSamples)
	}
}

func TestRestoreDecisionCacheUsesCoreOwnedClearSnapshotUntilTTL(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:         true,
		LogLevel:        "info",
		CacheTTLSeconds: 604800,
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-mutations-176", MatchKind: "DOMAIN",
				MatchValue: "restore-cache.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "restore-cache.example", SelectedPath: model.PathRef{Type: "direct"}},
	)
	original := findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "restore-cache.example",
	}})
	config = clearDecisionCacheMatchForTest(
		t,
		svc,
		profile.ID,
		"DOMAIN",
		"restore-cache.example",
	)
	clearChange := findRuntimeChange(config.ChangeHistory, "decision_cache", "clear_match")
	if clearChange.RollbackAction != "restore_cache" || clearChange.PreviousDecisionCache == nil {
		t.Fatalf("clear change missing cache snapshot: %#v", clearChange)
	}
	if clearChange.PreviousDecisionCache.ID != original.ID {
		t.Fatalf("snapshot cache id = %q, want %q", clearChange.PreviousDecisionCache.ID, original.ID)
	}
	if len(clearChange.PreviousMetricSamples) != 0 {
		t.Fatalf("typed clear persisted caller-restorable samples: %#v", clearChange.PreviousMetricSamples)
	}
	if len(config.DecisionCache) != 0 {
		t.Fatalf("decision cache survived clear: %#v", config.DecisionCache)
	}
	config = restoreDecisionCacheForTest(t, svc, profile.ID, clearChange.ID)
	restored := findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "restore-cache.example",
	}})
	if restored.SelectedPath != original.SelectedPath {
		t.Fatalf("restored path = %#v, want %#v", restored.SelectedPath, original.SelectedPath)
	}
	if restored.Source != "restored" {
		t.Fatalf("restored source = %q, want restored", restored.Source)
	}
	restoreChange := findRuntimeChange(config.ChangeHistory, "decision_cache", "restore")
	if restoreChange.TargetID != original.ID || restoreChange.RollbackAction != "clear_cache" {
		t.Fatalf("restore change mismatch: %#v", restoreChange)
	}
}

func TestClearDecisionCacheAllAlsoRemovesMetricSamples(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled:  true,
		LogLevel: "info",
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-mutations-249", MatchKind: "DOMAIN",
				MatchValue: "clear-all.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "clear-all.example", SelectedPath: model.PathRef{Type: "direct"}},
	)
	if len(config.DecisionCache) == 0 || len(config.MetricSamples) == 0 {
		t.Fatalf("test setup did not build cache and samples: %#v", config)
	}

	config = clearAllDecisionCacheForTest(t, svc, profile.ID)
	if len(config.DecisionCache) != 0 {
		t.Fatalf("decision cache survived clear all: %#v", config.DecisionCache)
	}
	if len(config.MetricSamples) != 0 {
		t.Fatalf("metric samples survived clear all: %#v", config.MetricSamples)
	}
}

func TestCacheAndRuleOverlayMutationsRejectUnknownProfile(t *testing.T) {
	svc := New()
	tests := []struct {
		operation CoreMutationOperation
		payload   any
	}{
		{
			operation: CoreMutationDeleteRuleOverlay,
			payload: deleteRuleOverlayMutationPayload{
				ProfileID: "missing-profile",
				RuleID:    "rule-1",
			},
		},
		{
			operation: CoreMutationClearDecisionCache,
			payload: clearDecisionCacheMutationPayload{
				ProfileID: "missing-profile",
				Match: &decisionCacheMatchMutation{
					MatchKind:  "RUNTIME_MATCH_KIND_DOMAIN",
					MatchValue: "missing.example",
				},
			},
		},
		{
			operation: CoreMutationRestoreDecisionCache,
			payload: restoreDecisionCacheMutationPayload{
				ProfileID:       "missing-profile",
				RuntimeChangeID: "change-missing",
			},
		},
	}
	for _, test := range tests {
		outcome := executeRuntimeMutationCommandForTest(t, svc, test.operation, test.payload)
		if outcome.State != MutationStateRejectedTerminal ||
			outcome.ErrorCode != "not_found" ||
			!outcome.Terminal {
			t.Fatalf("%s outcome = %#v, want terminal not_found", test.operation, outcome)
		}
	}
}

func TestRuntimePolicyNormalizesCandidatePaths(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	config := upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "proxy_group", Name: "MISSING"},
			{Type: "proxy_group", Name: "AUTO"},
			{Type: "direct"},
			{Type: "node", Name: "demo-ss-1"},
		},
		Strategy:        "manual_order",
		CacheTTLSeconds: 600,
	})
	want := []model.PathRef{
		{Type: "proxy_group", Name: "AUTO"},
		{Type: "direct"},
		{Type: "node", Name: "demo-ss-1"},
	}
	if !reflect.DeepEqual(config.RuntimePolicy.CandidatePaths, want) {
		t.Fatalf("candidate paths = %#v, want %#v", config.RuntimePolicy.CandidatePaths, want)
	}
}

func TestDisabledRuntimePolicyClearsAndSuppressesDecisionCache(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "basic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-mutations-365", MatchKind: "DOMAIN",
				MatchValue: "disabled.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report initial metric samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "disabled.example", SelectedPath: model.PathRef{Type: "direct"}},
	)
	if len(config.DecisionCache) != 1 {
		t.Fatalf("decision cache count = %d, want 1", len(config.DecisionCache))
	}

	config = upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled: false,
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy:        "manual_order",
		CacheTTLSeconds: 600,
	})
	if config.RuntimePolicy.Enabled {
		t.Fatalf("runtime policy enabled = true, want false")
	}
	if len(config.DecisionCache) != 0 {
		t.Fatalf("decision cache survived disable: %#v", config.DecisionCache)
	}
	if len(config.MetricSamples) != 0 {
		t.Fatalf("metric samples survived disable: %#v", config.MetricSamples)
	}

	config, err = reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-mutations-403", MatchKind: "DOMAIN",
				MatchValue: "disabled.example",
				Path:       model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Success:    true,
				LatencyMS:  20,
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples while disabled: %v", err)
	}
	if len(config.DecisionCache) != 0 {
		t.Fatalf("decision cache rebuilt while disabled: %#v", config.DecisionCache)
	}
	if len(config.MetricSamples) != 0 {
		t.Fatalf("metric samples recorded while disabled: %#v", config.MetricSamples)
	}

	config = upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy:        "manual_order",
		CacheTTLSeconds: 600,
	})
	if len(config.DecisionCache) != 0 {
		t.Fatalf("decision cache rebuilt from disabled samples after re-enable: %#v", config.DecisionCache)
	}
	if len(config.MetricSamples) != 0 {
		t.Fatalf("metric samples restored after re-enable: %#v", config.MetricSamples)
	}
}

func TestRuntimePolicyLearningChangeInvalidatesHistoricalCacheWithoutGrantingManualProbe(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "policy-invalidation.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	basePolicy := model.RuntimePolicy{
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy:         "manual_order",
		LogLevel:         "info",
		CacheTTLSeconds:  600,
		SuspectThreshold: 2,
		ProbeTimeoutMS:   5_000,
		ProbeExpected:    "auto",
		BandwidthBytes:   512 * 1024,
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, basePolicy)
	reportAt := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
	seed, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{{
			ID: "policy-old-direct", MatchKind: "DOMAIN", MatchValue: "policy.example",
			Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 10,
		}},
	}, reportAt)
	if err != nil {
		t.Fatalf("seed decision cache: %v", err)
	}
	if seed.ExecutableRouteChanged || seed.CommittedUnixSeconds != 0 || len(seed.RuntimeConfig.DecisionCache) != 0 {
		t.Fatalf("seed route evidence = %#v", seed)
	}
	seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "policy.example", SelectedPath: model.PathRef{Type: "direct"}},
	)

	logOnly := basePolicy
	logOnly.LogLevel = "debug"
	preserved := upsertRuntimePolicyForTest(t, svc, profile.ID, logOnly)
	if len(preserved.DecisionCache) != 1 || preserved.MetricSampleTotal != 1 {
		t.Fatalf("log-level-only policy update discarded learning: %#v", preserved)
	}

	autoOnly := logOnly
	autoOnly.CandidatePaths = []model.PathRef{{Type: "proxy_group", Name: "AUTO"}}
	invalidated := upsertRuntimePolicyForTest(t, svc, profile.ID, autoOnly)
	if len(invalidated.DecisionCache) != 0 || invalidated.MetricSampleTotal != 0 {
		t.Fatalf("candidate-path update retained stale learning: %#v", invalidated)
	}
	if !reflect.DeepEqual(invalidated.RuntimePolicy.CandidatePaths, autoOnly.CandidatePaths) {
		t.Fatalf("updated candidate paths = %#v, want %#v", invalidated.RuntimePolicy.CandidatePaths, autoOnly.CandidatePaths)
	}

	relearned, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "policy-rejected-direct", MatchKind: "DOMAIN", MatchValue: "policy.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 1},
			{ID: "policy-new-auto", MatchKind: "DOMAIN", MatchValue: "policy.example", Path: model.PathRef{Type: "proxy_group", Name: "AUTO"}, Success: true, LatencyMS: 20},
		},
	}, reportAt.Add(time.Second))
	if err != nil {
		t.Fatalf("relearn under updated policy: %v", err)
	}
	if relearned.ExecutableRouteChanged || relearned.CommittedUnixSeconds != 0 ||
		relearned.AcceptedCount != 2 || relearned.IgnoredCount != 0 {
		t.Fatalf("updated policy report evidence = %#v", relearned)
	}
	if len(relearned.RuntimeConfig.DecisionCache) != 0 {
		t.Fatalf("policy metadata update granted ManualProbe cache authority: %#v", relearned.RuntimeConfig.DecisionCache)
	}
}

func TestRuntimePolicyLearningSemanticsClassification(t *testing.T) {
	base := model.RuntimePolicy{
		ProfileID: "profile-a", Enabled: true,
		CandidatePaths:   []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}},
		Strategy:         "manual_order",
		LogLevel:         "info",
		CacheTTLSeconds:  600,
		SuspectThreshold: 2,
		ProbeTimeoutMS:   5_000,
		ProbeExpected:    "auto",
		BandwidthBytes:   512 * 1024,
	}
	tests := []struct {
		name    string
		mutate  func(*model.RuntimePolicy)
		changed bool
	}{
		{name: "identical", mutate: func(*model.RuntimePolicy) {}, changed: false},
		{name: "log level", mutate: func(policy *model.RuntimePolicy) { policy.LogLevel = "debug" }, changed: false},
		{name: "enabled", mutate: func(policy *model.RuntimePolicy) { policy.Enabled = false }, changed: true},
		{name: "candidate order", mutate: func(policy *model.RuntimePolicy) {
			policy.CandidatePaths[0], policy.CandidatePaths[1] = policy.CandidatePaths[1], policy.CandidatePaths[0]
		}, changed: true},
		{name: "strategy", mutate: func(policy *model.RuntimePolicy) { policy.Strategy = "latency_first" }, changed: true},
		{name: "cache ttl", mutate: func(policy *model.RuntimePolicy) { policy.CacheTTLSeconds++ }, changed: true},
		{name: "suspect threshold", mutate: func(policy *model.RuntimePolicy) { policy.SuspectThreshold++ }, changed: true},
		{name: "probe timeout", mutate: func(policy *model.RuntimePolicy) { policy.ProbeTimeoutMS++ }, changed: true},
		{name: "probe expected", mutate: func(policy *model.RuntimePolicy) { policy.ProbeExpected = "204" }, changed: true},
		{name: "bandwidth bytes", mutate: func(policy *model.RuntimePolicy) { policy.BandwidthBytes++ }, changed: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			next := cloneRuntimePolicy(base)
			test.mutate(&next)
			if got := runtimePolicyLearningSemanticsChanged(base, next); got != test.changed {
				t.Fatalf("runtimePolicyLearningSemanticsChanged() = %t, want %t", got, test.changed)
			}
		})
	}
}

func TestDeleteRuleOverlayRemovesRuntimeRule(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	paths := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}
	f := currentManual(t, nil, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: paths, Strategy: "manual_order", CacheTTLSeconds: 600}, []model.RuleOverlay{{Enabled: true, Kind: "DOMAIN", Value: "delete.example", CandidatePaths: paths, Strategy: "manual_order"}}, "rule", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "delete.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
	f.sample(t, 0, "delete-actual-body", "transport_closed", 12)
	if f.selected(t) != paths[0] {
		t.Fatal("live explicitly permitted overlay baseline not selected")
	}
	before := cloneStateFile(f.svc.stateStore().state)
	f.mutate(t, CoreMutationDeleteRuleOverlay, deleteRuleOverlayMutationPayload{ProfileID: f.profile, RuleID: f.ruleID}, 934100)
	config := runtimeConfigForMutationTest(t, f.svc, f.profile)
	if len(config.RuleOverlays) != 0 || f.lease.Current() || f.learner.Current() {
		t.Fatal("deleted overlay left old scoped execution active")
	}
	if !reflect.DeepEqual(before.Profiles[f.profile].Profile, f.svc.stateStore().state.Profiles[f.profile].Profile) || !reflect.DeepEqual(before.Profiles[f.profile].ContentRef, f.svc.stateStore().state.Profiles[f.profile].ContentRef) {
		t.Fatal("overlay delete rewrote imported profile")
	}
	for _, s := range config.MetricSamples {
		if s.MatchValue == "delete.example" {
			t.Fatal("deleted match global metric survived")
		}
	}
	result, err := f.svc.CompileProfile(t.Context(), model.CompileProfileRequest{ProfileID: f.profile, Target: "mihomo", RuntimeEvaluationUnixSeconds: time.Now().Unix(), HostExecutionCapability: testTunnelArtifactHostExecutionCapability()})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.ConfigYAML, "delete.example") {
		t.Fatal("deleted adaptive rule leaked into original YAML")
	}
	// A different fresh scope must obtain its own current review/confirmation;
	// the old deleted record/ticket is never restored from its name.
	g := currentManual(t, nil, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: paths, Strategy: "manual_order", CacheTTLSeconds: 600}, nil, "target", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "fresh.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
	if g.selected(t) != paths[0] {
		t.Fatal("fresh independent target cannot execute")
	}
}

func TestRuleOverlayNormalizesCandidateAndFixedPaths(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	paths := []model.PathRef{{Type: "proxy_group", Name: "AUTO"}, {Type: "direct"}}
	overlay := model.RuleOverlay{Enabled: true, Kind: "DOMAIN", Value: "normalize.example", CandidatePaths: []model.PathRef{{Type: "proxy_group", Name: "MISSING"}, paths[0], paths[1]}, FixedPath: &model.PathRef{Type: "node", Name: "missing-node"}, Strategy: "manual_order"}
	f := currentManual(t, nil, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: paths, Strategy: "manual_order", CacheTTLSeconds: 600}, []model.RuleOverlay{overlay}, "rule", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "normalize.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
	config := runtimeConfigForMutationTest(t, f.svc, f.profile)
	if len(config.RuleOverlays) != 1 || !reflect.DeepEqual(config.RuleOverlays[0].CandidatePaths, paths) || config.RuleOverlays[0].FixedPath != nil {
		t.Fatal("candidate/fixed normalization lost")
	}
	before := cloneStateFile(f.svc.stateStore().state)
	f.sample(t, 0, "normalize-real-original", "transport_closed", 20)
	if f.selected(t) != paths[0] {
		t.Fatal("normalized current real scope primary missing")
	}
	result, err := f.svc.CompileProfile(t.Context(), model.CompileProfileRequest{ProfileID: f.profile, Target: "mihomo", RuntimeEvaluationUnixSeconds: time.Now().Unix(), HostExecutionCapability: testTunnelArtifactHostExecutionCapability()})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range result.Warnings {
		if strings.Contains(w, "MISSING") || strings.Contains(w, "missing-node") {
			t.Fatal("unknown role leaked warning", w)
		}
	}
	if strings.Contains(result.ConfigYAML, "MISSING") || strings.Contains(result.ConfigYAML, "missing-node") {
		t.Fatal("unknown role leaked YAML")
	}
	f.unchanged(t, before)
}
func seedHistoricalDecisionCachesForLifecycleTest(t *testing.T, svc *Service, profileID string, caches ...model.DecisionCache) *model.RuntimeConfig {
	t.Helper()
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	store := svc.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		for index := range caches {
			caches[index].ID = cacheID(profileID, caches[index].MatchKind, caches[index].MatchValue)
			caches[index].ProfileID = profileID
			caches[index].Source = "runtime"
			caches[index].Strategy = "balanced"
			caches[index].CreatedAt = testRuntimeEvaluationUnixSeconds
			caches[index].UpdatedAt = testRuntimeEvaluationUnixSeconds
			caches[index].ExpiresAt = time.Now().Unix() + defaultCacheTTLSeconds
		}
		store.state.DecisionCache[profileID] = cloneDecisionCaches(caches)
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	return runtimeConfigForMutationTest(t, svc, profileID)
}
