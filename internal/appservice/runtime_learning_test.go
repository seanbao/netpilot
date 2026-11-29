package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestManualMetricDiagnosticsAndLegacyLatencyReducer(t *testing.T) {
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
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy:        "latency_first",
		CacheTTLSeconds: 60,
	})
	if config.RuntimePolicy.Strategy != "latency_first" {
		t.Fatalf("strategy = %q, want latency_first", config.RuntimePolicy.Strategy)
	}
	evidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-42", MatchKind: "DOMAIN",
				MatchValue: "latency.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  120,
				RecordedAt: 198,
			},
			{ID: "test-metric-runtime-learning-50", MatchKind: "DOMAIN",
				MatchValue: "latency.example",
				Path:       model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Success:    true,
				LatencyMS:  30,
				RecordedAt: 200,
			},
		},
	}, time.Unix(201, 0))
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	config = evidence.RuntimeConfig
	if len(config.DecisionCache) != 0 || evidence.ExecutableRouteChanged || evidence.AcceptedCount != 2 {
		t.Fatalf("manual endpoint diagnostics were lost or gained production cache authority: %#v", evidence)
	}
	// The legacy scoring algorithm remains a pure compatibility unit. Calling
	// it explicitly does not confer reporting authority or prove granted native
	// execution. The same real ManualProbe report above must not build a cache.
	store := svc.stateStore()
	store.mu.Lock()
	samples := cloneMetricSamples(store.state.MetricSamples[profile.ID])
	store.mu.Unlock()
	cache, ok := chooseCacheFromSamplesAt(config.Profile, profile.ID, config.RuntimePolicy, samples, nil, 201)
	if !ok {
		t.Fatal("legacy latency reducer did not select a path")
	}
	if cache.SelectedPath.Name != "AUTO" {
		t.Fatalf("selected path = %#v, want AUTO", cache.SelectedPath)
	}
	if cache.Reason != "highest_weighted_score" {
		t.Fatalf("reason = %q, want latency reason", cache.Reason)
	}
	if cache.SampleCount != 2 {
		t.Fatalf("sample count = %d, want 2", cache.SampleCount)
	}
	if cache.LastSampleAt != 200 {
		t.Fatalf("last sample at = %d, want 200", cache.LastSampleAt)
	}
}

func TestPathMetricAveragesDoNotOverflowInt64(t *testing.T) {
	maxInt64 := int64(^uint64(0) >> 1)
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}

	t.Run("latency first", func(t *testing.T) {
		stats := aggregatePathStats([]model.MetricSample{
			{Path: direct, Success: true, LatencyMS: maxInt64},
			{Path: direct, Success: true, LatencyMS: maxInt64},
			{Path: proxy, Success: true, LatencyMS: 100},
		}, 0)
		if got := stats[pathKey(direct)].avgLatency(); got != maxInt64 {
			t.Fatalf("direct average latency = %d, want %d", got, maxInt64)
		}
		selected, reason, ok := selectPath(model.RuntimePolicy{
			CandidatePaths: []model.PathRef{direct, proxy},
			Strategy:       "latency_first",
		}, stats)
		if !ok || selected != proxy || reason != "highest_weighted_score" {
			t.Fatalf("latency selection = (%#v, %q, %t), want proxy", selected, reason, ok)
		}
	})

	t.Run("bandwidth first", func(t *testing.T) {
		stats := aggregatePathStats([]model.MetricSample{
			{Path: direct, Success: true, ThroughputBPS: maxInt64},
			{Path: direct, Success: true, ThroughputBPS: maxInt64},
			{Path: proxy, Success: true, ThroughputBPS: 100},
		}, 0)
		if got := stats[pathKey(direct)].avgThroughput(); got != maxInt64 {
			t.Fatalf("direct average throughput = %d, want %d", got, maxInt64)
		}
		selected, reason, ok := selectPath(model.RuntimePolicy{
			CandidatePaths: []model.PathRef{direct, proxy},
			Strategy:       "bandwidth_first",
		}, stats)
		if !ok || selected != direct || reason != "highest_weighted_score" {
			t.Fatalf("bandwidth selection = (%#v, %q, %t), want direct", selected, reason, ok)
		}
	})
}

func TestManualOrderSwitchesAfterConfirmedFailures(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	paths := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}
	f := currentManual(t, nil, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: paths, Strategy: "manual_order", SuspectThreshold: 2, CacheTTLSeconds: 600}, nil, "rule", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "flip.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
	before := cloneStateFile(f.svc.stateStore().state)
	if f.selected(t) != paths[0] {
		t.Fatal("cold original manual order lost")
	}
	f.sample(t, 0, "manual-initial-real-success", "transport_closed", 12)
	initial, ticket := f.prepare(t)
	f.adopt(t, initial, ticket, 0)
	f.sample(t, 0, "manual-unknown", "adapter_return", 12)
	f.sample(t, 1, "manual-good", "transport_closed", 86)
	if f.selected(t) != paths[0] {
		t.Fatal("unknown lazy connection switched manual original")
	}
	f.sample(t, 0, "manual-refused-1", "adapter_error", 12)
	if f.selected(t) != paths[1] {
		t.Fatal("the first confirmed refusal did not demote the original")
	}
	f.sample(t, 0, "manual-refused-2", "adapter_error", 12)
	if f.selected(t) != paths[1] {
		t.Fatal("confirmed original failures did not choose granted actual alternative")
	}
	other := f.query
	other.Target.Identity.Value = "other.example"
	if _, ok := f.learner.Read(f.lease, other, f.clock.Load()); ok {
		t.Fatal("failure escaped exact target")
	}
	f.unchanged(t, before)
}

func TestStickyCacheExitsAfterConfirmedSelectedPathFailure(t *testing.T) {
	// Public STICKY policy and a returned opaque flow adopt an actual branch.
	// One unknown does not switch it; two authenticated failures cool it. Raw
	// persisted health survives restart, but private execution history never
	// becomes authority from SQLite/JSON or receives a renewed deadline.
	// The current tests below are assertion reuse, not extra unique coverage.
	t.Run("public-sticky-positive-and-two-failures", TestScopedSelectionStickyPublicPolicyRetainsActualPathUntilFailureOrOriginalExpiry)
	t.Run("same-source-recapture-keeps-issued-until", TestScopedSelectionEquivalentRecaptureKeepsOriginalActualPriorWindow)
	t.Run("sqlite-keeps-facts-not-opaque-adoption", TestScopedSelectionRestartLoadsHistoryWithoutAnyActualPriorCustody)
	t.Run("scope-clear-and-source-aba", TestScopedSelectionClearAndActualGenerationChangeCannotRevive)
}

func TestConfirmedFailureClearsStaleDecisionCache(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	paths := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}
	f := currentManual(t, nil, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: paths, Strategy: "manual_order", CacheTTLSeconds: 600}, nil, "group", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "stale.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
	f.sample(t, 0, "stale-real-success", "transport_closed", 12)
	r, ticket := f.prepare(t)
	f.adopt(t, r, ticket, 0)
	original := ticket.private.store.priors[ticket.private.key]
	f.sample(t, 0, "stale-failure-1", "adapter_error", 12)
	if f.selected(t) != paths[1] {
		t.Fatal("stale adoption displaced the untried alternate after a refusal")
	}
	f.sample(t, 0, "stale-failure-2", "adapter_error", 12)
	next, _ := f.prepare(t)
	if next.OrderedCandidateIdentities[0] == f.query.Candidates[0].Identity || next.Plan.ReasonCode == routing.RoutePlanReasonPreviousHysteresis {
		t.Fatal("failed actual prior survived", next)
	}
	if original.issued != ticket.private.store.priors[ticket.private.key].issued || original.until != ticket.private.store.priors[ticket.private.key].until {
		t.Fatal("failure renewed original window")
	}
}

func TestUpsertRuleOverlayClearsPreexistingLearningForMatch(t *testing.T) {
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
			{ID: "test-metric-runtime-learning-290", MatchKind: "DOMAIN",
				MatchValue: "overlay-new.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report pre-overlay samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN", MatchValue: "overlay-new.example", SelectedPath: model.PathRef{Type: "direct"}},
	)
	_ = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "overlay-new.example",
	}})

	config, _ = createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{
		Enabled: true,
		Kind:    "DOMAIN",
		Value:   "overlay-new.example",
		CandidatePaths: []model.PathRef{
			{Type: "proxy_group", Name: "AUTO"},
			{Type: "direct"},
		},
		Strategy: "manual_order",
	})
	for _, cache := range config.DecisionCache {
		if cache.MatchKind == "DOMAIN" && cache.MatchValue == "overlay-new.example" {
			t.Fatalf("pre-overlay cache survived after upsert: %#v", cache)
		}
	}
	for _, sample := range config.MetricSamples {
		if sample.MatchKind == "DOMAIN" && sample.MatchValue == "overlay-new.example" {
			t.Fatalf("pre-overlay sample survived after upsert: %#v", sample)
		}
	}
	result, err := svc.CompileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID:                    profile.ID,
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("compile after upsert overlay: %v", err)
	}
	var foundOverlayPrimary bool
	for _, rule := range result.RuntimeRulesApplied {
		if rule.Source == "overlay_primary" &&
			rule.MatchKind == "DOMAIN" &&
			rule.MatchValue == "overlay-new.example" &&
			rule.Path.Type == "proxy_group" &&
			rule.Path.Name == "AUTO" {
			foundOverlayPrimary = true
		}
		if rule.Source == "decision_cache" && rule.MatchValue == "overlay-new.example" {
			t.Fatalf("stale decision cache applied for new overlay: %#v", rule)
		}
	}
	if foundOverlayPrimary {
		t.Fatalf("candidate-only metadata was mistaken for compiled routing authorization: %#v", result.RuntimeRulesApplied)
	}
}

func TestUpsertRuleOverlayClearsBroaderPreexistingLearning(t *testing.T) {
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
			{ID: "test-metric-runtime-learning-369", MatchKind: "DOMAIN-SUFFIX",
				MatchValue: "example.com",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report suffix metric samples: %v", err)
	}
	config = seedHistoricalDecisionCachesForLifecycleTest(t, svc, profile.ID,
		model.DecisionCache{MatchKind: "DOMAIN-SUFFIX", MatchValue: "example.com", SelectedPath: model.PathRef{Type: "direct"}},
	)
	_ = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN-SUFFIX",
		MatchValue: "example.com",
	}})

	config, _ = createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{
		Enabled: true,
		Kind:    "DOMAIN",
		Value:   "api.example.com",
		CandidatePaths: []model.PathRef{
			{Type: "proxy_group", Name: "AUTO"},
			{Type: "direct"},
		},
		Strategy: "manual_order",
	})
	for _, cache := range config.DecisionCache {
		if cache.MatchKind == "DOMAIN-SUFFIX" && cache.MatchValue == "example.com" {
			t.Fatalf("broader suffix cache survived exact overlay: %#v", cache)
		}
	}
	for _, sample := range config.MetricSamples {
		if sample.MatchKind == "DOMAIN-SUFFIX" && sample.MatchValue == "example.com" {
			t.Fatalf("broader suffix sample survived exact overlay: %#v", sample)
		}
	}
	result, err := svc.CompileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID:                    profile.ID,
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("compile after exact overlay: %v", err)
	}
	for _, rule := range result.RuntimeRulesApplied {
		if rule.Source == "decision_cache" && rule.MatchKind == "DOMAIN-SUFFIX" && rule.MatchValue == "example.com" {
			t.Fatalf("broader suffix cache still applied before exact overlay: %#v", rule)
		}
	}
}

func TestIPCIDRRuleOverlayMatchesRuntimeIPAddressSample(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	paths := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}
	overlay := model.RuleOverlay{Enabled: true, Kind: "IP-CIDR", Value: "8.8.0.0/16", CandidatePaths: paths, Strategy: "manual_order"}
	f := currentManual(t, nil, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{paths[1], paths[0]}, Strategy: "manual_order", CacheTTLSeconds: 600}, []model.RuleOverlay{overlay}, "target", routing.TargetIdentity{Kind: routing.TargetIPv4, Value: "8.8.8.8", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyIPv4}, paths)
	before := cloneStateFile(f.svc.stateStore().state)
	if f.selected(t) != paths[0] {
		t.Fatal("exact current observed IP lost original order")
	}
	f.sample(t, 0, "cidr-own-target", "transport_closed", 12)
	if f.selected(t) != paths[0] {
		t.Fatal("exact IP successful original lost")
	}
	for _, ip := range []string{"8.8.8.9", "9.9.9.9", "198.18.0.1"} {
		q := f.query
		q.Target.Identity.Value = ip
		if _, ok := f.learner.Read(f.lease, q, f.clock.Load()); ok {
			t.Fatal("IP range predicate broadened exact TARGET authorization", ip)
		}
	}
	f.unchanged(t, before)
	result, err := f.svc.CompileProfile(t.Context(), model.CompileProfileRequest{ProfileID: f.profile, Target: "mihomo", RuntimeEvaluationUnixSeconds: time.Now().Unix(), HostExecutionCapability: testTunnelArtifactHostExecutionCapability()})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.ConfigYAML, "198.18.0.1/32,AUTO") || !reflect.DeepEqual(before.Profiles, f.svc.stateStore().state.Profiles) {
		t.Fatal("learned private IP altered original YAML")
	}
}

func TestRuntimeScenariosCommitLearningAndBuildCanonicalRoutePlan(t *testing.T) {
	var fixture struct {
		Profile   string `json:"profile"`
		Scenarios []struct {
			Name                 string               `json:"name"`
			RuntimePolicy        model.RuntimePolicy  `json:"runtime_policy"`
			RuleOverlays         []model.RuleOverlay  `json:"rule_overlays"`
			MetricSamples        []model.MetricSample `json:"metric_samples"`
			ExpectedSelectedPath model.PathRef        `json:"expected_selected_path"`
		} `json:"scenarios"`
	}
	path := "../../fixtures/netpilot/runtime-scenarios.json"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Clean(filepath.Join(filepath.Dir(path), fixture.Profile)))
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range fixture.Scenarios {
		t.Run(scenario.Name, func(t *testing.T) {
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			paths := scenario.RuntimePolicy.CandidatePaths
			if len(scenario.RuleOverlays) > 0 {
				paths = scenario.RuleOverlays[0].CandidatePaths
			}
			target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: scenario.MetricSamples[0].MatchValue, Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
			f := currentManual(t, store, string(content), scenario.RuntimePolicy, scenario.RuleOverlays, "target", target, paths)
			// Preserve global diagnostics as data, never promote their DTO/name into
			// a current candidate or permission. Actual scoped Native facts are separate.
			for i := range scenario.MetricSamples {
				scenario.MetricSamples[i].ID = fmt.Sprintf("old-global-scenario:%d", i)
			}
			reported, err := reportMetricSamplesWithEvidenceAtForTest(f.svc, t.Context(), model.ReportMetricSampleRequest{ProfileID: f.profile, Samples: scenario.MetricSamples}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if reported.ExecutableRouteChanged || reported.AcceptedCount != len(scenario.MetricSamples) {
				t.Fatal("diagnostics gained routing authority or were dropped")
			}
			before := cloneStateFile(store.state)
			initial := f.svc.stateStore().versionLocked()
			winner := -1
			for i, p := range paths {
				if p == scenario.ExpectedSelectedPath {
					winner = i
				}
			}
			if winner < 0 {
				t.Fatal("scenario expected role not in reviewed native candidate fixture")
			}
			for i, sample := range scenario.MetricSamples {
				index := -1
				for j, p := range paths {
					if p == sample.Path {
						index = j
					}
				}
				if index < 0 {
					t.Fatal("scenario sample outside explicit scope")
				}
				if !sample.Success {
					f.sample(t, index, fmt.Sprintf("actual-failed-%d-a", i), "adapter_error", 5)
					f.sample(t, index, fmt.Sprintf("actual-failed-%d-b", i), "adapter_error", 5)
				} else if scenario.Name == "openai-latency-prefers-openai-group" || scenario.Name == "sticky-initial-cache-prefers-healthiest-path" {
					currentScenarioResponseStart(t, f, index, fmt.Sprintf("scenario-response-%d", i), sample.LatencyMS)
				} else {
					f.sample(t, index, fmt.Sprintf("actual-native-rtt-%d", i), "adapter_return", max(1, sample.LatencyMS))
					f.sample(t, index, fmt.Sprintf("actual-two-way-%d", i), "transport_closed", max(1, sample.LatencyMS))
				}
			}
			if strings.Contains(scenario.Name, "bandwidth") {
				currentScenarioFairRounds(t, &f, scenario.MetricSamples)
			}
			rank, ticket := f.prepare(t)
			if rank.OrderedCandidateIdentities[0] != f.query.Candidates[winner].Identity {
				t.Fatal("one actual Rank chose wrong qualified role", scenario.Name, rank.OrderedCandidateIdentities, winner)
			}
			if strings.Contains(scenario.Name, "bandwidth") {
				currentScenarioFairAdopt(t, &f, rank, ticket)
			} else {
				f.adopt(t, rank, ticket, 0)
			}
			if f.selected(t) != scenario.ExpectedSelectedPath {
				t.Fatal("actual adopted same-target primary lost")
			}
			other := f.query
			other.Target.Identity.Value = "unrelated.example"
			if _, ok := f.learner.Read(f.lease, other, f.clock.Load()); ok {
				t.Fatal("target source became global evidence")
			}
			f.unchanged(t, before)
			if err := f.svc.Flush(t.Context()); err != nil {
				t.Fatal(err)
			}
			expected := cloneStateFile(store.state)
			version := store.versionLocked()
			if version.Lineage != initial.Lineage || version.Generation <= initial.Generation {
				t.Fatal("durable actual receipts not committed")
			}
			if err := f.svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			svc := newServiceWithStore(reopened)
			defer svc.Close()
			persisted, err := svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile, IncludeHealthEvidence: true})
			if err != nil {
				t.Fatal(err)
			}
			if reopened.version != version || !reflect.DeepEqual(expected.Profiles[f.profile].ContentRef, reopened.state.Profiles[f.profile].ContentRef) || !reflect.DeepEqual(expected.RuleOverlays, reopened.state.RuleOverlays) || !reflect.DeepEqual(expected.MetricSamples[f.profile], persisted.MetricSamples) || !reflect.DeepEqual(expected.RuntimeScopedTargetCache, reopened.state.RuntimeScopedTargetCache) || len(reopened.enhancementGrantCommitted) != 0 {
				t.Fatal("restart lost useful raw data or reconstructed execution", "metrics", len(expected.MetricSamples[f.profile]), len(persisted.MetricSamples))
			}
		})
	}
}

func TestRuleOverlayPolicyOverridesGlobalCacheStrategy(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/realistic.yaml")
	if err != nil {
		t.Fatal(err)
	}
	paths := []model.PathRef{{Type: "node", Name: "tokyo-hysteria2"}, {Type: "node", Name: "香港 VPS Hysteria2"}}
	overlay := model.RuleOverlay{Enabled: true, Kind: "DOMAIN-SUFFIX", Value: "download.example", CandidatePaths: paths, Strategy: "bandwidth_first", CacheTTLSeconds: 60}
	f := currentManual(t, nil, string(content), model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "Proxy"}}, Strategy: "latency_first", CacheTTLSeconds: 600}, []model.RuleOverlay{overlay}, "rule", routing.TargetIdentity{Kind: routing.TargetDomain, Value: "assets.download.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, paths)
	before := cloneStateFile(f.svc.stateStore().state)
	if config := runtimeConfigForMutationTest(t, f.svc, f.profile); config.RuleOverlays[0].Strategy != "bandwidth_first" || config.RuntimePolicy.Strategy != "latency_first" {
		t.Fatal("overlay policy overwritten")
	}
	f.sample(t, 0, "overlay-original-native-rtt", "adapter_return", 10)
	f.sample(t, 0, "overlay-original-two-way", "transport_closed", 10)
	f.sample(t, 1, "overlay-alternate-native-rtt", "adapter_return", 80)
	f.sample(t, 1, "overlay-alternate-two-way", "transport_closed", 80)
	// Qualified same-target transport windows, not the old URL byte/score
	// DTOs, must drive this current single Rank bandwidth comparison.
	f.qualifiedPair(t, 1, "overlay-qualified-")
	if f.selected(t) != paths[1] {
		t.Fatal("permitted actual alternative lost overlay scope")
	}
	q := f.query
	q.Target.Identity.Value = "other.example"
	if _, ok := f.learner.Read(f.lease, q, f.clock.Load()); ok {
		t.Fatal("suffix evidence became global endpoint evidence")
	}
	f.unchanged(t, before)
}
