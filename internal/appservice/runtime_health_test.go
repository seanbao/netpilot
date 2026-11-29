package appservice

import (
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestRuntimeHealthDoesNotScorePersistedPassiveLifetimeThroughput(t *testing.T) {
	path := model.PathRef{Type: "direct"}
	config := runtimePlanConfig(model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{path}, Strategy: "balanced"}, nil, []model.PathRef{path})
	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		t.Fatal(err)
	}
	spec, err := runtimeCanonicalPolicy(config.Profile, graph, config.RuntimePolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	policyHash, err := routing.CanonicalPolicySHA256(spec)
	if err != nil {
		t.Fatal(err)
	}
	network, err := runtimeRankNetworkContext(config, policyHash, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source string
		monitor      bool
		want         uint64
		wantLatency  uint32
	}{
		{"legacy", "", false, 0, 20}, {"passive", "passive", false, 0, 20},
		{"monitor_with_probe_label", "warm_probe", true, 0, 0}, {"endpoint_probe", "warm_probe", false, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sample := model.MetricSample{ID: "persisted-sample", Path: path, MatchKind: "DOMAIN", MatchValue: "another.example",
				Success: true, LatencyMS: 20, TransferBytes: 9_000_000, ThroughputBPS: 8_000_000, RecordedAt: 9,
				NetworkContextID: network.OpaqueID, RoutePlanGeneration: 1, AttemptSource: tc.source}
			if tc.monitor {
				sample.Provenance = &model.RuntimeEvidenceProvenance{Producer: model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerConnectionMonitor}}
			}
			health, err := runtimePathHealthSnapshot(spec, network, []model.MetricSample{sample}, 10_000)
			if err != nil || len(health.Paths) != 1 {
				t.Fatalf("health: %+v %v", health, err)
			}
			if health.Paths[0].ThroughputEWMABPS != tc.want || health.Paths[0].ConnectLatencyP50MS != tc.wantLatency {
				t.Fatalf("passive lifetime throughput or endpoint diagnostic entered health: %+v", health.Paths[0])
			}
		})
	}
}

func TestRuntimeHealthCapsStableNetworkEvidenceBelowDefaultPolicyTTL(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	config := runtimePlanConfig(model.RuntimePolicy{
		Enabled:          true,
		CandidatePaths:   []model.PathRef{direct, proxy},
		Strategy:         "manual_order",
		CacheTTLSeconds:  defaultCacheTTLSeconds,
		SuspectThreshold: 2,
	}, nil, []model.PathRef{direct, proxy})
	network := &model.RuntimeNetworkContextObservation{
		AndroidNetworkGeneration: 1,
		Revision:                 1,
		Transport:                "cellular",
		IPv4Available:            true,
		DNSEpoch:                 1,
		RouteEpoch:               1,
	}
	request := model.RuntimePathPlanRequest{
		RuntimeConfig:  config,
		Host:           "subway.example",
		NowUnixMS:      10_000,
		NetworkContext: network,
	}
	baseline, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if baseline.RoutePlan.Primary.Type != routing.PathTypeDirect {
		t.Fatalf("baseline route = %#v", baseline.RoutePlan)
	}
	config.MetricSamples = append(config.MetricSamples, model.MetricSample{
		ID:                  "subway-preconnect-failure",
		MatchKind:           "DOMAIN",
		MatchValue:          "subway.example",
		Path:                direct,
		FailureReason:       "pre-connect candidate failed before winner",
		RecordedAt:          9,
		NetworkContextID:    baseline.RoutePlan.NetworkContextID,
		RoutePlanGeneration: baseline.RoutePlan.Generation,
	})
	request.RuntimeConfig = config
	affected, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if affected.RoutePlan.Primary.Type != routing.PathTypeProxyGroup || affected.RoutePlan.Primary.Name != "AUTO" ||
		affected.RoutePlan.ValidUntilUnixMS != 9_000+maxRuntimePathHealthEvidenceAgeMS {
		t.Fatalf("fresh failure boundary = %#v", affected.RoutePlan)
	}
	request.NowUnixMS = 9_000 + maxRuntimePathHealthEvidenceAgeMS
	recovered, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.RoutePlan.Primary.Type != routing.PathTypeDirect || recovered.RoutePlan.ConfidenceBPS != 0 {
		t.Fatalf("expired volatile evidence still influenced route = %#v", recovered.RoutePlan)
	}
}

func TestRuntimeHealthSameSecondPreservesRetainedSampleOrder(t *testing.T) {
	path := model.PathRef{Type: "direct"}
	config := runtimePlanConfig(model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{path}, Strategy: "balanced", SuspectThreshold: 2}, nil, []model.PathRef{path})
	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		t.Fatal(err)
	}
	spec, err := runtimeCanonicalPolicy(config.Profile, graph, config.RuntimePolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	network := routing.NetworkContext{OpaqueID: "context:ordered"}
	sample := model.MetricSample{Path: path, MatchKind: "DOMAIN", MatchValue: "same.example", RecordedAt: 10, NetworkContextID: network.OpaqueID, RoutePlanGeneration: 1}
	receipts := []model.MetricSample{sample, sample, sample}
	receipts[0].ID, receipts[1].ID, receipts[2].ID = "z", "b", "a"
	receipts[0].Success = true
	for _, tc := range []struct {
		order []model.MetricSample
		open  bool
	}{
		{receipts, true}, {[]model.MetricSample{receipts[1], receipts[2], receipts[0]}, false},
	} {
		got, err := runtimePathHealthSnapshot(spec, network, tc.order, 10000)
		if err != nil || len(got.Paths) != 1 || got.Paths[0].LastObservedUnixMS != 10000 || (got.Paths[0].CircuitOpenUntilUnixMS > 0) != tc.open {
			t.Fatalf("same-second retained order: %+v %v", got, err)
		}
	}
}

func TestRuntimeHealthRebuildDoesNotRenewFailedCircuit(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	config := runtimePlanConfig(model.RuntimePolicy{
		Enabled: true, CandidatePaths: []model.PathRef{direct, proxy}, Strategy: "latency_first",
		SuspectThreshold: 2, CacheTTLSeconds: 60,
	}, nil, []model.PathRef{direct, proxy})
	request := model.RuntimePathPlanRequest{RuntimeConfig: config, Host: "health.example", NowUnixMS: 10_000}
	seed, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	for index, at := range []int64{8, 9} {
		config.MetricSamples = append(config.MetricSamples, model.MetricSample{
			ID: []string{"failure-a", "failure-b"}[index], MatchKind: "DOMAIN", MatchValue: "health.example",
			Path: direct, RecordedAt: at, NetworkContextID: seed.RoutePlan.NetworkContextID,
			RoutePlanGeneration: seed.RoutePlan.Generation,
		})
	}
	for _, now := range []int64{10_000, 20_000, 38_999} {
		request.NowUnixMS = now
		plan, err := PlanRuntimePath(request)
		if err != nil {
			t.Fatal(err)
		}
		if plan.RoutePlan.Primary.Name != "AUTO" || plan.RoutePlan.ValidUntilUnixMS != 39_000 {
			t.Fatalf("at %d: failed path selected: %#v", now, plan.RoutePlan)
		}
	}
	request.NowUnixMS = 39_000
	plan, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if plan.RoutePlan.Primary.Type != routing.PathTypeDirect || plan.RoutePlan.ConfidenceBPS != 0 {
		t.Fatalf("replayed old failures renewed the cooldown: %#v", plan.RoutePlan)
	}
	// A successful observation after the old circuit closes starts fresh recovery evidence.
	config.MetricSamples = append(config.MetricSamples, model.MetricSample{
		ID: "recovered", MatchKind: "DOMAIN", MatchValue: "health.example", Path: direct,
		Success: true, LatencyMS: 20, RecordedAt: 40, NetworkContextID: seed.RoutePlan.NetworkContextID,
		RoutePlanGeneration: seed.RoutePlan.Generation,
	})
	request.NowUnixMS = 41_000
	recovered, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.RoutePlan.Primary.Type != routing.PathTypeDirect || recovered.RoutePlan.ConfidenceBPS != routing.PolicyWeightScale {
		t.Fatalf("old failures contaminated recovery: %#v", recovered.RoutePlan)
	}
	for index, at := range []int64{41, 42} {
		config.MetricSamples = append(config.MetricSamples, model.MetricSample{
			ID: []string{"new-failure-a", "new-failure-b"}[index], MatchKind: "DOMAIN", MatchValue: "health.example",
			Path: direct, RecordedAt: at, NetworkContextID: seed.RoutePlan.NetworkContextID,
			RoutePlanGeneration: seed.RoutePlan.Generation,
		})
	}
	request.NowUnixMS = 43_000
	reopened, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	// Retained older samples may conservatively request an earlier refresh.
	if reopened.RoutePlan.Primary.Name != "AUTO" || reopened.RoutePlan.ValidUntilUnixMS > 72_000 {
		t.Fatalf("new failures did not reopen an event-time circuit: %#v", reopened.RoutePlan)
	}
}

func TestRuntimeHealthEvidenceExpiresForPlannerAndSnapshot(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	config := runtimePlanConfig(model.RuntimePolicy{
		Enabled: true, CandidatePaths: []model.PathRef{direct, proxy}, Strategy: "latency_first", CacheTTLSeconds: 60,
	}, nil, []model.PathRef{direct, proxy})
	request := model.RuntimePathPlanRequest{RuntimeConfig: config, Host: "health.example", NowUnixMS: 10_000}
	seed, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	config.MetricSamples = []model.MetricSample{{
		ID: "known-fast", MatchKind: "DOMAIN", MatchValue: "health.example", Path: proxy,
		Success: true, LatencyMS: 20, RecordedAt: 9, NetworkContextID: seed.RoutePlan.NetworkContextID,
		RoutePlanGeneration: seed.RoutePlan.Generation,
	}}
	for _, now := range []int64{10_000, 68_999, 69_000} {
		request.NowUnixMS = now
		plan, err := PlanRuntimePath(request)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := BuildRuntimeRoutePlanSnapshot(request)
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range []routing.RoutePlan{*plan.RoutePlan, snapshot.Snapshot.DefaultEntry.Plan} {
			if now < 69_000 {
				if got.Primary.Name != "AUTO" || got.ConfidenceBPS != routing.PolicyWeightScale || got.ValidUntilUnixMS != 69_000 {
					t.Fatalf("at %d: known latency or evidence deadline lost: %#v", now, got)
				}
			} else if got.Primary.Type != routing.PathTypeDirect || got.ConfidenceBPS != 0 {
				t.Fatalf("expired success remained authoritative: %#v", got)
			}
		}
	}
	// Expiring evidence changes health only; it cannot introduce a forbidden candidate.
	config.RuntimePolicy.CandidatePaths = []model.PathRef{proxy}
	constrained, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	if constrained.RoutePlan.Primary.Name != "AUTO" || len(constrained.RoutePlan.OrderedCandidates) != 1 {
		t.Fatalf("evidence expiry widened the authorized scope: %#v", constrained.RoutePlan)
	}
}

func TestRuntimePlanExpiresAtOldestContributingEvidence(t *testing.T) {
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	config := runtimePlanConfig(model.RuntimePolicy{
		Enabled: true, CandidatePaths: []model.PathRef{direct, proxy}, Strategy: "latency_first", CacheTTLSeconds: 60,
	}, nil, []model.PathRef{direct, proxy})
	request := model.RuntimePathPlanRequest{RuntimeConfig: config, Host: "health.example", NowUnixMS: 100_000}
	seed, err := PlanRuntimePath(request)
	if err != nil {
		t.Fatal(err)
	}
	config.MetricSamples = []model.MetricSample{
		{ID: "old-failure", MatchKind: "DOMAIN", MatchValue: "health.example", Path: direct, RecordedAt: 50, NetworkContextID: seed.RoutePlan.NetworkContextID, RoutePlanGeneration: seed.RoutePlan.Generation},
		{ID: "new-success", MatchKind: "DOMAIN", MatchValue: "health.example", Path: direct, Success: true, LatencyMS: 20, RecordedAt: 99, NetworkContextID: seed.RoutePlan.NetworkContextID, RoutePlanGeneration: seed.RoutePlan.Generation},
	}
	before, err := BuildRuntimeRoutePlanSnapshot(request)
	if err != nil {
		t.Fatal(err)
	}
	if plan := before.Snapshot.DefaultEntry.Plan; plan.Primary.Name != "AUTO" || plan.ValidUntilUnixMS != 110_000 {
		t.Fatalf("aggregate outlived its oldest contributing evidence: %#v", plan)
	}
	request.NowUnixMS = 110_000
	after, err := BuildRuntimeRoutePlanSnapshot(request)
	if err != nil {
		t.Fatal(err)
	}
	if plan := after.Snapshot.DefaultEntry.Plan; plan.Primary.Type != routing.PathTypeDirect || plan.ConfidenceBPS != routing.PolicyWeightScale || plan.ValidUntilUnixMS != 159_000 {
		t.Fatalf("old evidence did not leave the refreshed aggregate: %#v", plan)
	}
}
