package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestMetricSamplesBuildLatencyFirstCache(t *testing.T) {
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
	if len(config.DecisionCache) != 1 {
		t.Fatalf("decision cache count = %d, want 1", len(config.DecisionCache))
	}
	cache := config.DecisionCache[0]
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
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy:         "manual_order",
		CacheTTLSeconds:  600,
		SuspectThreshold: 2,
	})
	reportAt := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
	initialEvidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-107", MatchKind: "DOMAIN",
				MatchValue: "flip.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	}, reportAt)
	if err != nil {
		t.Fatalf("report initial metric samples: %v", err)
	}
	if initialEvidence.ExecutableRouteChanged || initialEvidence.CommittedUnixSeconds != 0 ||
		initialEvidence.CommittedStateVersion != initialEvidence.RuntimeConfig.StateVersion {
		t.Fatalf("initial cache projection invented executable evidence = %#v", initialEvidence)
	}
	config := initialEvidence.RuntimeConfig
	cache := findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "flip.example",
	}})
	if cache.SelectedPath.Type != "direct" {
		t.Fatalf("initial selected path = %#v, want direct", cache.SelectedPath)
	}

	unconfirmedEvidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-130", MatchKind: "DOMAIN",
				MatchValue:    "flip.example",
				Path:          model.PathRef{Type: "direct"},
				Success:       false,
				FailureReason: "runtime connection closed without downstream traffic",
			},
			{ID: "test-metric-runtime-learning-137", MatchKind: "DOMAIN",
				MatchValue:    "flip.example",
				Path:          model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Success:       true,
				LatencyMS:     86,
				ThroughputBPS: 8_000_000,
			},
		},
	}, reportAt.Add(time.Second))
	if err != nil {
		t.Fatalf("report failover metric samples: %v", err)
	}
	if unconfirmedEvidence.ExecutableRouteChanged || unconfirmedEvidence.CommittedUnixSeconds != 0 {
		t.Fatalf("unconfirmed failure invented route-change evidence: %#v", unconfirmedEvidence)
	}
	config = unconfirmedEvidence.RuntimeConfig
	cache = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "flip.example",
	}})
	if cache.SelectedPath.Type != "direct" {
		t.Fatalf("selected path = %#v, want direct before failure confirmation", cache.SelectedPath)
	}

	confirmedEvidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-161", MatchKind: "DOMAIN",
				MatchValue:    "flip.example",
				Path:          model.PathRef{Type: "direct"},
				Success:       false,
				FailureReason: "runtime connection closed without downstream traffic",
			},
			{ID: "test-metric-runtime-learning-168", MatchKind: "DOMAIN",
				MatchValue: "flip.example",
				Path:       model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Success:    true,
				LatencyMS:  86,
			},
		},
	}, reportAt.Add(2*time.Second))
	if err != nil {
		t.Fatalf("report confirmed failover metric samples: %v", err)
	}
	if confirmedEvidence.ExecutableRouteChanged || confirmedEvidence.CommittedUnixSeconds != 0 ||
		confirmedEvidence.CommittedStateVersion != confirmedEvidence.RuntimeConfig.StateVersion ||
		confirmedEvidence.CommittedStateVersion.Generation <= initialEvidence.CommittedStateVersion.Generation {
		t.Fatalf("confirmed failover commit evidence = %#v", confirmedEvidence)
	}
	config = confirmedEvidence.RuntimeConfig
	cache = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "flip.example",
	}})
	if cache.SelectedPath.Type != "proxy_group" || cache.SelectedPath.Name != "AUTO" {
		t.Fatalf("selected path = %#v, want AUTO after confirmed direct failures", cache.SelectedPath)
	}
}

func TestStickyCacheExitsAfterConfirmedSelectedPathFailure(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "sticky.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy:         "sticky",
		LogLevel:         "info",
		CacheTTLSeconds:  600,
		SuspectThreshold: 2,
	})

	reportAt := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
	initial, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "sticky-initial-direct", MatchKind: "DOMAIN", MatchValue: "sticky.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 500},
			{ID: "sticky-initial-proxy", MatchKind: "DOMAIN", MatchValue: "sticky.example", Path: model.PathRef{Type: "proxy_group", Name: "AUTO"}, Success: true, LatencyMS: 10},
		},
	}, reportAt)
	if err != nil {
		t.Fatalf("seed sticky cache: %v", err)
	}
	if initial.ExecutableRouteChanged || initial.CommittedUnixSeconds != 0 {
		t.Fatalf("initial sticky cache invented executable evidence: %#v", initial)
	}
	initialCache := findCacheForSamples(t, initial.RuntimeConfig.DecisionCache, []model.MetricSample{{
		MatchKind: "DOMAIN", MatchValue: "sticky.example",
	}})
	if initialCache.SelectedPath != (model.PathRef{Type: "proxy_group", Name: "AUTO"}) {
		t.Fatalf("initial sticky path = %#v, want AUTO", initialCache.SelectedPath)
	}

	retained, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "sticky-new-direct", MatchKind: "DOMAIN", MatchValue: "sticky.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 1},
			{ID: "sticky-proxy-failure-1", MatchKind: "DOMAIN", MatchValue: "sticky.example", Path: model.PathRef{Type: "proxy_group", Name: "AUTO"}, Success: false, FailureReason: "probe timeout"},
		},
	}, reportAt.Add(time.Second))
	if err != nil {
		t.Fatalf("report contrary sticky evidence: %v", err)
	}
	if retained.ExecutableRouteChanged || retained.CommittedUnixSeconds != 0 ||
		retained.CommittedStateVersion != retained.RuntimeConfig.StateVersion {
		t.Fatalf("sticky retention invented reload evidence: %#v", retained)
	}
	retainedCache := findCacheForSamples(t, retained.RuntimeConfig.DecisionCache, []model.MetricSample{{
		MatchKind: "DOMAIN", MatchValue: "sticky.example",
	}})
	if retainedCache.SelectedPath != initialCache.SelectedPath ||
		retainedCache.CreatedAt != initialCache.CreatedAt || retainedCache.ExpiresAt != initialCache.ExpiresAt {
		t.Fatalf("sticky route identity changed before expiry: got %#v, want route %#v", retainedCache, initialCache)
	}

	switched, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "sticky-proxy-failure-2", MatchKind: "DOMAIN", MatchValue: "sticky.example", Path: model.PathRef{Type: "proxy_group", Name: "AUTO"}, Success: false, FailureReason: "probe timeout"},
		},
	}, reportAt.Add(2*time.Second))
	if err != nil {
		t.Fatalf("report confirmed sticky failure: %v", err)
	}
	if switched.ExecutableRouteChanged || switched.CommittedUnixSeconds != 0 ||
		switched.CommittedStateVersion != switched.RuntimeConfig.StateVersion ||
		switched.CommittedStateVersion.Generation <= retained.CommittedStateVersion.Generation {
		t.Fatalf("confirmed sticky failover evidence = %#v", switched)
	}
	switchedCache := findCacheForSamples(t, switched.RuntimeConfig.DecisionCache, []model.MetricSample{{
		MatchKind: "DOMAIN", MatchValue: "sticky.example",
	}})
	if switchedCache.SelectedPath != (model.PathRef{Type: "direct"}) {
		t.Fatalf("sticky cache path = %#v, want direct after threshold", switchedCache.SelectedPath)
	}
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatalf("flush switched sticky samples: %v", err)
	}
	persisted, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("read flushed sticky config: %v", err)
	}
	persistedCache := findCacheForSamples(t, persisted.DecisionCache, []model.MetricSample{{
		MatchKind: "DOMAIN", MatchValue: "sticky.example",
	}})
	if persistedCache != switchedCache || persisted.MetricSampleTotal != 5 {
		t.Fatalf("flushed sticky state = cache %#v, metric total %d", persistedCache, persisted.MetricSampleTotal)
	}
}

func TestConfirmedFailureClearsStaleDecisionCache(t *testing.T) {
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
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy:         "manual_order",
		CacheTTLSeconds:  600,
		SuspectThreshold: 2,
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-215", MatchKind: "DOMAIN",
				MatchValue: "stale.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
		},
	})
	if err != nil {
		t.Fatalf("report initial metric samples: %v", err)
	}
	_ = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "stale.example",
	}})

	config, err = reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-235", MatchKind: "DOMAIN",
				MatchValue:    "stale.example",
				Path:          model.PathRef{Type: "direct"},
				Success:       false,
				FailureReason: "runtime connection closed without downstream traffic",
			},
		},
	})
	if err != nil {
		t.Fatalf("report failure metric samples: %v", err)
	}
	_ = findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "stale.example",
	}})

	config, err = reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-255", MatchKind: "DOMAIN",
				MatchValue:    "stale.example",
				Path:          model.PathRef{Type: "direct"},
				Success:       false,
				FailureReason: "runtime connection closed without downstream traffic",
			},
		},
	})
	if err != nil {
		t.Fatalf("report confirmed failure metric samples: %v", err)
	}
	for _, cache := range config.DecisionCache {
		if cache.MatchKind == "DOMAIN" && cache.MatchValue == "stale.example" {
			t.Fatalf("stale cache survived confirmed failure: %#v", cache)
		}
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
	if !foundOverlayPrimary {
		t.Fatalf("overlay primary rule not applied after clearing stale cache: %#v", result.RuntimeRulesApplied)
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
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "proxy_group", Name: "AUTO"},
			{Type: "direct"},
		},
		Strategy:        "manual_order",
		CacheTTLSeconds: 600,
	})
	createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{
		Enabled: true,
		Kind:    "IP-CIDR",
		Value:   "198.18.0.0/16",
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "AUTO"},
		},
		Strategy: "manual_order",
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-456", MatchKind: "IP-CIDR",
				MatchValue: "198.18.0.1/32",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  12,
			},
			{ID: "test-metric-runtime-learning-463", MatchKind: "IP-CIDR",
				MatchValue: "198.18.0.1/32",
				Path:       model.PathRef{Type: "proxy_group", Name: "AUTO"},
				Success:    true,
				LatencyMS:  4,
			},
		},
	})
	if err != nil {
		t.Fatalf("report cidr metric samples: %v", err)
	}
	cache := findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "IP-CIDR",
		MatchValue: "198.18.0.1/32",
	}})
	if cache.SelectedPath.Type != "direct" {
		t.Fatalf("selected path = %#v, want direct from cidr overlay manual order", cache.SelectedPath)
	}
	result, err := svc.CompileProfile(context.Background(), model.CompileProfileRequest{
		ProfileID:                    profile.ID,
		Target:                       "mihomo",
		RuntimeEvaluationUnixSeconds: testRuntimeEvaluationUnixSeconds,
		HostExecutionCapability:      testTunnelArtifactHostExecutionCapability(),
	})
	if err != nil {
		t.Fatalf("compile with cidr cache: %v", err)
	}
	if !strings.Contains(result.ConfigYAML, "- IP-CIDR,198.18.0.0/16,DIRECT") ||
		strings.Contains(result.ConfigYAML, "- IP-CIDR,198.18.0.1/32,AUTO") {
		t.Fatalf("compiled config did not preserve cidr overlay authority:\n%s", result.ConfigYAML)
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
	scenarioPath := "../../fixtures/netpilot/runtime-scenarios.json"
	content, err := os.ReadFile(scenarioPath)
	if err != nil {
		t.Fatalf("read scenarios: %v", err)
	}
	if err := json.Unmarshal(content, &fixture); err != nil {
		t.Fatalf("parse scenarios: %v", err)
	}
	profilePath := filepath.Clean(filepath.Join(filepath.Dir(scenarioPath), fixture.Profile))
	profileContent, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatalf("read profile fixture: %v", err)
	}

	for _, scenario := range fixture.Scenarios {
		t.Run(scenario.Name, func(t *testing.T) {
			for index := range scenario.MetricSamples {
				scenario.MetricSamples[index].ID = fmt.Sprintf("scenario-metric-%d", index)
			}
			dataDir := t.TempDir()
			store, err := newFileStore(dataDir)
			if err != nil {
				t.Fatalf("new file store: %v", err)
			}
			svc := newServiceWithStore(store)
			profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
				SourceName: profilePath,
				Content:    string(profileContent),
			})
			if err != nil {
				t.Fatalf("save profile: %v", err)
			}
			upsertRuntimePolicyForTest(t, svc, profile.ID, scenario.RuntimePolicy)
			for _, rule := range scenario.RuleOverlays {
				rule.ID = ""
				createRuleOverlayForTest(t, svc, profile.ID, rule)
			}
			before, err := svc.RuntimeConfig(
				context.Background(),
				model.ListRuntimeConfigRequest{ProfileID: profile.ID},
			)
			if err != nil {
				t.Fatalf("read runtime config before report: %v", err)
			}
			reportAt := time.Unix(testRuntimeEvaluationUnixSeconds, 0)
			seed, err := PlanRuntimePath(model.RuntimePathPlanRequest{
				RuntimeConfig: before,
				Host:          scenario.MetricSamples[0].MatchValue,
				NowUnixMS:     reportAt.Add(-time.Second).UnixMilli(),
			})
			if err != nil || seed.RoutePlan == nil {
				t.Fatalf("seed canonical route plan: result=%#v err=%v", seed, err)
			}
			for index := range scenario.MetricSamples {
				scenario.MetricSamples[index].NetworkContextID = seed.RoutePlan.NetworkContextID
				scenario.MetricSamples[index].RoutePlanGeneration = seed.RoutePlan.Generation
			}
			evidence, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
				ProfileID: profile.ID,
				Samples:   scenario.MetricSamples,
			}, reportAt)
			if err != nil {
				t.Fatalf("report metric samples: %v", err)
			}
			config := evidence.RuntimeConfig
			if evidence.ExecutableRouteChanged ||
				evidence.CommittedStateVersion != config.StateVersion ||
				evidence.CommittedUnixSeconds != 0 ||
				config.StateVersion.Lineage != before.StateVersion.Lineage ||
				config.StateVersion.Generation <= before.StateVersion.Generation {
				t.Fatalf("cache projection evidence = %#v, before = %#v", evidence, before.StateVersion)
			}
			cache := findCacheForSamples(t, config.DecisionCache, scenario.MetricSamples)
			if cache.SelectedPath.Type != scenario.ExpectedSelectedPath.Type || cache.SelectedPath.Name != scenario.ExpectedSelectedPath.Name {
				t.Fatalf("selected path = %#v, want %#v", cache.SelectedPath, scenario.ExpectedSelectedPath)
			}
			if evidence.NextDecisionExpiryUnixSeconds != cache.ExpiresAt || cache.ExpiresAt <= reportAt.Unix() {
				t.Fatalf("next decision expiry = %d, cache = %#v", evidence.NextDecisionExpiryUnixSeconds, cache)
			}

			replay, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
				ProfileID: profile.ID,
				Samples:   scenario.MetricSamples,
			}, reportAt.Add(time.Second))
			if err != nil {
				t.Fatalf("replay metric samples: %v", err)
			}
			if replay.ExecutableRouteChanged || replay.CommittedUnixSeconds != 0 ||
				replay.CommittedStateVersion != config.StateVersion ||
				replay.AcceptedCount != 0 || replay.DuplicateCount != len(scenario.MetricSamples) {
				t.Fatalf("idempotent replay invented reload evidence: %#v", replay)
			}

			reloadedStore, err := newFileStore(dataDir)
			if err != nil {
				t.Fatalf("reload file store: %v", err)
			}
			reloadedService := newServiceWithStore(reloadedStore)
			persisted, err := reloadedService.RuntimeConfig(
				context.Background(),
				model.ListRuntimeConfigRequest{ProfileID: profile.ID, IncludeHealthEvidence: true},
			)
			if err != nil {
				t.Fatalf("read persisted runtime config: %v", err)
			}
			if persisted.StateVersion != config.StateVersion {
				t.Fatalf("persisted StateVersion = %#v, want %#v", persisted.StateVersion, config.StateVersion)
			}
			persistedCache := findCacheForSamples(t, persisted.DecisionCache, scenario.MetricSamples)
			if persistedCache.SelectedPath != scenario.ExpectedSelectedPath {
				t.Fatalf("persisted selected path = %#v, want %#v", persistedCache.SelectedPath, scenario.ExpectedSelectedPath)
			}

			result, err := BuildRuntimeRoutePlanSnapshot(model.RuntimePathPlanRequest{
				RuntimeConfig: persisted,
				NowUnixMS:     reportAt.Add(time.Second).UnixMilli(),
			})
			if err != nil {
				t.Fatalf("build route-plan snapshot from persisted learning: %v", err)
			}
			matchKind := strings.ToUpper(strings.TrimSpace(scenario.MetricSamples[0].MatchKind))
			matchValue := strings.TrimSpace(scenario.MetricSamples[0].MatchValue)
			selectedPlan := result.Snapshot.DefaultEntry.Plan
			matched := false
			for _, entry := range result.Snapshot.Entries {
				if entry.Plan.MatchKey.Kind == matchKind && entry.Plan.MatchKey.Value == matchValue {
					selectedPlan = entry.Plan
					matched = true
					break
				}
			}
			if !matched {
				t.Fatalf("canonical snapshot omitted selected rule %s,%s", matchKind, matchValue)
			}
			if string(selectedPlan.Primary.Type) != scenario.ExpectedSelectedPath.Type ||
				selectedPlan.Primary.Name != scenario.ExpectedSelectedPath.Name {
				t.Fatalf(
					"canonical plan = %#v, want primary %#v; persisted samples=%#v",
					selectedPlan,
					scenario.ExpectedSelectedPath,
					persisted.MetricSamples,
				)
			}
		})
	}
}

func TestRuleOverlayPolicyOverridesGlobalCacheStrategy(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/realistic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "realistic.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{
		Enabled: true,
		CandidatePaths: []model.PathRef{
			{Type: "direct"},
			{Type: "proxy_group", Name: "Proxy"},
		},
		Strategy:        "latency_first",
		CacheTTLSeconds: 600,
		BandwidthBytes:  512 * 1024,
	})
	createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{
		Enabled: true,
		Kind:    "DOMAIN-SUFFIX",
		Value:   "download.example",
		CandidatePaths: []model.PathRef{
			{Type: "node", Name: "tokyo-hysteria2"},
			{Type: "node", Name: "香港 VPS Hysteria2"},
		},
		Strategy:        "bandwidth_first",
		CacheTTLSeconds: 60,
	})
	config, err := reportMetricSamplesForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profile.ID,
		Samples: []model.MetricSample{
			{ID: "test-metric-runtime-learning-601", MatchKind: "DOMAIN",
				MatchValue:    "assets.download.example",
				Path:          model.PathRef{Type: "node", Name: "tokyo-hysteria2"},
				Success:       true,
				LatencyMS:     10,
				ThroughputBPS: 80_000_000,
				TransferBytes: 128 * 1024,
			},
			{ID: "test-metric-runtime-learning-610", MatchKind: "DOMAIN",
				MatchValue:    "assets.download.example",
				Path:          model.PathRef{Type: "node", Name: "香港 VPS Hysteria2"},
				Success:       true,
				LatencyMS:     80,
				ThroughputBPS: 52_000_000,
				TransferBytes: 2 * 1024 * 1024,
			},
		},
	})
	if err != nil {
		t.Fatalf("report metric samples: %v", err)
	}
	cache := findCacheForSamples(t, config.DecisionCache, []model.MetricSample{{
		MatchKind:  "DOMAIN",
		MatchValue: "assets.download.example",
	}})
	if cache.Strategy != "bandwidth_first" {
		t.Fatalf("cache strategy = %q, want bandwidth_first", cache.Strategy)
	}
	if cache.SelectedPath.Name != "香港 VPS Hysteria2" {
		t.Fatalf("selected path = %#v, want 香港 VPS Hysteria2", cache.SelectedPath)
	}
}
