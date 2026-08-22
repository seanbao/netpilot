package routing

import (
	"errors"
	"os"
	"reflect"
	"runtime"
	"runtime/debug"
	"sort"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRankUsesWeightsAndPreferenceThroughOneDeterministicPipeline(t *testing.T) {
	graph, balanced := rankFixture(t, "balanced", 70)
	latency := compileRankPolicy(t, graph, "latency_first", nil)
	bandwidth := compileRankPolicy(t, graph, "bandwidth_first", nil)
	network := rankNetwork(t, graph, balanced)
	health := rankHealth(network.OpaqueID, balanced.AllowedPaths, map[string]PathHealth{
		"direct:":          healthyPath(9_500, 180, 190, 20_000_000),
		"proxy_group:AUTO": healthyPath(9_500, 40, 50, 2_000_000),
		"node:standalone":  healthyPath(9_500, 90, 100, 8_000_000),
	})

	latencyNetwork := rankNetwork(t, graph, latency)
	latencyPlan, err := Rank(rankInput(graph, latency, latencyNetwork, rebindHealthContext(health, latencyNetwork.OpaqueID)))
	if err != nil {
		t.Fatal(err)
	}
	if latencyPlan.Primary.Type != PathTypeProxyGroup || latencyPlan.Primary.Name != "AUTO" {
		t.Fatalf("latency primary = %#v", latencyPlan.Primary)
	}
	bandwidthNetwork := rankNetwork(t, graph, bandwidth)
	bandwidthPlan, err := Rank(rankInput(graph, bandwidth, bandwidthNetwork, rebindHealthContext(health, bandwidthNetwork.OpaqueID)))
	if err != nil {
		t.Fatal(err)
	}
	if bandwidthPlan.Primary.Type != PathTypeDirect {
		t.Fatalf("bandwidth primary = %#v", bandwidthPlan.Primary)
	}

	first, err := Rank(rankInput(graph, balanced, network, health))
	if err != nil {
		t.Fatal(err)
	}
	second, err := Rank(rankInput(graph, balanced, network, health))
	if err != nil {
		t.Fatal(err)
	}
	firstBytes, err := CanonicalRoutePlanBytes(first)
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, err := CanonicalRoutePlanBytes(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstBytes) != string(secondBytes) {
		t.Fatalf("Rank is nondeterministic:\n%s\n%s", firstBytes, secondBytes)
	}
}

func TestRankAppliesFlowNetworkCircuitAndMinimumHealthBeforeScoring(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 71)
	if err != nil {
		t.Fatal(err)
	}
	policy := routingTestRuntimePolicy(profile.ID)
	policy.CandidatePaths = []model.PathRef{
		{Type: "direct"},
		{Type: "node", Name: "node-a"},
		{Type: "node", Name: "standalone"},
	}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{Graph: graph, RuntimePolicy: policy})
	if err != nil {
		t.Fatal(err)
	}
	network := rankNetwork(t, graph, spec)
	health := rankHealth(network.OpaqueID, spec.AllowedPaths, map[string]PathHealth{
		"direct:":         healthyPath(9_000, 20, 25, 1_000_000),
		"node:node-a":     healthyPath(9_000, 100, 120, 1_000_000),
		"node:standalone": healthyPath(2_000, 10, 15, 100_000_000),
	})
	for index := range health.Paths {
		if health.Paths[index].Path.Name == "standalone" {
			health.Paths[index].State = PathHealthDegraded
		}
	}
	input := rankInput(graph, spec, network, health)
	input.Flow.ForbiddenPaths = []BoundPathRef{findBoundPath(t, spec.AllowedPaths, PathTypeDirect, "")}
	plan, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Primary.Type != PathTypeNode || plan.Primary.Name != "node-a" || plan.EligibleCandidateCount != 1 {
		t.Fatalf("hard-filtered plan = %#v", plan)
	}

	input.Network.IPv4Available = false
	input.Flow.RequireIPv4 = true
	if plan, err := Rank(input); err != nil || plan.Primary.Name != "node-a" {
		t.Fatalf("proxy destination family must not require that underlay family: plan=%#v err=%v", plan, err)
	}

	input.Network.IPv4Available = true
	for index := range input.Health.Paths {
		if input.Health.Paths[index].Path.Name == "node-a" {
			input.Health.Paths[index].CircuitOpenUntilUnixMS = input.NowUnixMS + 1
		}
	}
	if _, err := Rank(input); !errors.Is(err, ErrNoEligiblePath) {
		t.Fatalf("open circuit error = %v", err)
	}
}

func TestRankAppliesPreviousPlanPenaltyAndHysteresis(t *testing.T) {
	graph, spec := rankFixture(t, "manual_order", 72)
	network := rankNetwork(t, graph, spec)
	initialHealth := rankHealth(network.OpaqueID, spec.AllowedPaths, map[string]PathHealth{
		"direct:":          healthyPath(9_900, 20, 25, 1_000_000),
		"proxy_group:AUTO": healthyPath(8_000, 40, 50, 1_000_000),
		"node:standalone":  healthyPath(8_000, 60, 70, 1_000_000),
	})
	initial, err := Rank(rankInput(graph, spec, network, initialHealth))
	if err != nil {
		t.Fatal(err)
	}
	if initial.Primary.Type != PathTypeDirect {
		t.Fatalf("initial primary = %#v", initial.Primary)
	}

	nearTie := rankHealth(network.OpaqueID, spec.AllowedPaths, map[string]PathHealth{
		"direct:":          healthyPath(9_000, 50, 55, 1_000_000),
		"proxy_group:AUTO": healthyPath(9_100, 48, 53, 1_000_000),
		"node:standalone":  healthyPath(8_000, 80, 90, 1_000_000),
	})
	input := rankInput(graph, spec, network, nearTie)
	input.PreviousRoutePlan = &initial
	next, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	if next.Primary != initial.Primary || next.ReasonCode != RoutePlanReasonPreviousHysteresis {
		t.Fatalf("hysteresis plan = %#v", next)
	}
}

func TestRankBuildsAtMostOneSecondaryAndFixedPathUsesSameRank(t *testing.T) {
	graph, spec := rankFixture(t, "balanced", 73)
	network := rankNetwork(t, graph, spec)
	plan, err := Rank(rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID)))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Secondary == nil || *plan.Secondary != plan.OrderedCandidates[1] ||
		plan.Primary != plan.OrderedCandidates[0] || plan.HedgeDelayMS == 0 || len(plan.OrderedCandidates) > MaxRoutePlanCandidates {
		t.Fatalf("fallback plan = %#v", plan)
	}

	fixedPath := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	fixedSpec, err := CompileCanonicalPolicy(PolicyCompileInput{
		Graph:         graph,
		RuntimePolicy: routingTestRuntimePolicy(graph.ProfileIdentity.ID),
		Overlay:       &model.RuleOverlay{Enabled: true, FixedPath: &fixedPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	fixedNetwork := rankNetwork(t, graph, fixedSpec)
	fixed, err := Rank(rankInput(graph, fixedSpec, fixedNetwork, unknownRankHealth(fixedNetwork.OpaqueID)))
	if err != nil {
		t.Fatal(err)
	}
	if len(fixed.OrderedCandidates) != 1 || fixed.Secondary != nil ||
		fixed.Primary.Name != "AUTO" || fixed.ReasonCode != RoutePlanReasonFixedPath {
		t.Fatalf("fixed Rank plan = %#v", fixed)
	}
}

func TestRankTopKIsBoundedAndProvesEligibleCount(t *testing.T) {
	profile := &model.Profile{ID: "profile-capacity", ContentSHA256: testProfileContentSHA256}
	policy := model.RuntimePolicy{
		ProfileID:        profile.ID,
		Enabled:          true,
		Strategy:         "balanced",
		CacheTTLSeconds:  60,
		SuspectThreshold: 2,
		ProbeTimeoutMS:   5000,
		ProbeExpected:    "auto",
		BandwidthBytes:   1,
	}
	for index := 0; index < 20; index++ {
		name := "node-" + fixedWidthIndex(index)
		profile.Nodes = append(profile.Nodes, model.Node{DisplayName: name})
		policy.CandidatePaths = append(policy.CandidatePaths, model.PathRef{Type: "node", Name: name})
	}
	graph, err := BuildPathGraph(profile, 74)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{Graph: graph, RuntimePolicy: policy})
	if err != nil {
		t.Fatal(err)
	}
	network := rankNetwork(t, graph, spec)
	plan, err := Rank(rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID)))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.OrderedCandidates) != MaxRoutePlanCandidates || plan.EligibleCandidateCount != 20 {
		t.Fatalf("top-k plan = %#v", plan)
	}
	if err := ValidateRoutePlan(rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID)), plan); err != nil {
		t.Fatal(err)
	}
}

func TestRankRejectsContextPolicyGraphAndHealthFences(t *testing.T) {
	graph, spec := rankFixture(t, "balanced", 75)
	network := rankNetwork(t, graph, spec)
	input := rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID))

	badPolicy := input
	badPolicy.Network.PolicySHA256 = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if _, err := Rank(badPolicy); !errors.Is(err, ErrRankFence) {
		t.Fatalf("policy fence error = %v", err)
	}
	badHealth := input
	badHealth.Health.ContextID = "another-context"
	if _, err := Rank(badHealth); !errors.Is(err, ErrRankFence) {
		t.Fatalf("health fence error = %v", err)
	}
	badTime := input
	badTime.NowUnixMS = 0
	if _, err := Rank(badTime); !errors.Is(err, ErrInvalidRankInput) {
		t.Fatalf("time error = %v", err)
	}
}

func FuzzRankIsDeterministicAndBounded(f *testing.F) {
	f.Add(uint16(9_000), uint32(50), uint64(1_000_000), true)
	f.Add(uint16(0), uint32(0), uint64(0), false)
	f.Fuzz(func(t *testing.T, availability uint16, latency uint32, throughput uint64, metered bool) {
		if availability > PolicyWeightScale {
			return
		}
		graph, spec := rankFixture(t, "balanced", 80)
		network := rankNetwork(t, graph, spec)
		network.Metered = metered
		health := rankHealth(network.OpaqueID, spec.AllowedPaths, map[string]PathHealth{})
		for index := range health.Paths {
			health.Paths[index] = healthyPath(availability, latency, latency, throughput)
			health.Paths[index].Path = spec.AllowedPaths[index]
			health.Paths[index].ContextID = network.OpaqueID
		}
		input := rankInput(graph, spec, network, health)
		first, err := Rank(input)
		if err != nil {
			return
		}
		second, err := Rank(input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(first, second) || len(first.OrderedCandidates) > MaxRoutePlanCandidates {
			t.Fatalf("nondeterministic or unbounded plans: %#v %#v", first, second)
		}
	})
}

func BenchmarkRankMaxPolicyCandidates(b *testing.B) {
	input := maxCandidateRankInput(b)
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := Rank(input); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRankMaxCandidatesP99Budget(t *testing.T) {
	if os.Getenv("NETPILOT_ROUTING_PERFORMANCE_GATE") != "1" {
		t.Skip("P99 timing runs only in the explicit non-instrumented performance gate")
	}
	input := maxCandidateRankInput(t)
	for index := 0; index < 200; index++ {
		if _, err := Rank(input); err != nil {
			t.Fatal(err)
		}
	}
	previousGC := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(previousGC)
	previousProcs := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previousProcs)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const samples = 2_000
	durations := make([]time.Duration, samples)
	for index := range durations {
		started := time.Now()
		if _, err := Rank(input); err != nil {
			t.Fatal(err)
		}
		durations[index] = time.Since(started)
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	p50 := durations[samples/2]
	p99 := durations[(samples*99+99)/100-1]
	t.Logf("Rank max-candidate latency p50=%s p99=%s samples=%d", p50, p99, samples)
	if p99 >= 200*time.Microsecond {
		t.Fatalf("Rank P99 %s exceeds 200us budget", p99)
	}
}

func maxCandidateRankInput(t testing.TB) RankInput {
	t.Helper()
	profile := &model.Profile{ID: "profile-benchmark", ContentSHA256: testProfileContentSHA256}
	policy := model.RuntimePolicy{
		ProfileID: profile.ID, Enabled: true, Strategy: "balanced", CacheTTLSeconds: 60,
		SuspectThreshold: 2, ProbeTimeoutMS: 5000, ProbeExpected: "auto", BandwidthBytes: 1,
	}
	for index := 0; index < MaxPolicyPaths; index++ {
		name := "node-" + fixedWidthIndex(index)
		profile.Nodes = append(profile.Nodes, model.Node{DisplayName: name})
		policy.CandidatePaths = append(policy.CandidatePaths, model.PathRef{Type: "node", Name: name})
	}
	graph, err := BuildPathGraph(profile, 90)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{Graph: graph, RuntimePolicy: policy})
	if err != nil {
		t.Fatal(err)
	}
	network := rankNetwork(t, graph, spec)
	return rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID))
}

func rankFixture(t testing.TB, strategy string, generation uint64) (PathGraph, CanonicalPolicySpec) {
	t.Helper()
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, generation)
	if err != nil {
		t.Fatal(err)
	}
	return graph, compileRankPolicy(t, graph, strategy, nil)
}

func compileRankPolicy(t testing.TB, graph PathGraph, strategy string, candidates []model.PathRef) CanonicalPolicySpec {
	t.Helper()
	policy := routingTestRuntimePolicy(graph.ProfileIdentity.ID)
	policy.Strategy = strategy
	if candidates != nil {
		policy.CandidatePaths = candidates
	}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{Graph: graph, RuntimePolicy: policy})
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func rankNetwork(t testing.TB, graph PathGraph, spec CanonicalPolicySpec) NetworkContext {
	t.Helper()
	policyHash, err := CanonicalPolicySHA256(spec)
	if err != nil {
		t.Fatal(err)
	}
	return NetworkContext{
		OpaqueID:             "context:" + policyHash[len(policyHash)-16:],
		Generation:           1,
		Transport:            NetworkTransportWiFi,
		IPv4Available:        true,
		IPv6Available:        true,
		ProfileContentSHA256: graph.ProfileIdentity.ContentSHA256,
		PolicySHA256:         policyHash,
	}
}

func rankInput(graph PathGraph, spec CanonicalPolicySpec, network NetworkContext, health PathHealthSnapshot) RankInput {
	prepared, err := PrepareRankContext(graph, spec)
	if err != nil {
		panic(err)
	}
	return RankInput{
		Flow:           FlowContext{MatchKey: RouteMatchKey{Kind: "DOMAIN-SUFFIX", Value: "example.com"}},
		Network:        network,
		Health:         health,
		PlanGeneration: 1,
		NowUnixMS:      1_000_000,
		Prepared:       prepared,
	}
}

func rankHealth(contextID string, paths []BoundPathRef, values map[string]PathHealth) PathHealthSnapshot {
	result := PathHealthSnapshot{ContextID: contextID, ObservedAtUnixMS: 999_000, Paths: make([]PathHealth, 0, len(paths))}
	for _, path := range paths {
		value, exists := values[boundPathKey(path)]
		if !exists {
			continue
		}
		value.Path = path
		value.ContextID = contextID
		result.Paths = append(result.Paths, value)
	}
	return result
}

func unknownRankHealth(contextID string) PathHealthSnapshot {
	return PathHealthSnapshot{ContextID: contextID, ObservedAtUnixMS: 999_000, Paths: []PathHealth{}}
}

func healthyPath(availability uint16, p50 uint32, p95 uint32, throughput uint64) PathHealth {
	return PathHealth{
		State:                     PathHealthHealthy,
		AvailabilityConfidenceBPS: availability,
		ConnectLatencyP50MS:       p50,
		ConnectLatencyP95MS:       p95,
		ThroughputEWMABPS:         throughput,
		EvidenceCount:             10,
		LastObservedUnixMS:        999_000,
	}
}

func rebindHealthContext(value PathHealthSnapshot, contextID string) PathHealthSnapshot {
	value.ContextID = contextID
	value.Paths = append([]PathHealth(nil), value.Paths...)
	for index := range value.Paths {
		value.Paths[index].ContextID = contextID
	}
	return value
}

func findBoundPath(t testing.TB, paths []BoundPathRef, pathType PathType, name string) BoundPathRef {
	t.Helper()
	for _, path := range paths {
		if path.Type == pathType && path.Name == name {
			return path
		}
	}
	t.Fatalf("path %s:%s not found", pathType, name)
	return BoundPathRef{}
}

func TestLatencyRankingDoesNotPenalizeEqualObservedLatencies(t *testing.T) {
	graph, spec := rankFixture(t, "latency_first", 800)
	network := rankNetwork(t, graph, spec)
	for _, observed := range []map[string]PathHealth{
		{"proxy_group:AUTO": healthyPath(10_000, 20, 20, 0)},
		{"proxy_group:AUTO": healthyPath(10_000, 20, 20, 0), "node:standalone": healthyPath(10_000, 20, 20, 0)},
	} {
		plan, err := Rank(rankInput(graph, spec, network, rankHealth(network.OpaqueID, spec.AllowedPaths, observed)))
		if err != nil {
			t.Fatal(err)
		}
		if plan.Primary.Name != "AUTO" {
			t.Fatalf("equal observed latency lost to unknown candidate: %#v", plan)
		}
	}
}

func TestRankExpiresEvidenceWithoutWideningHardConstraints(t *testing.T) {
	graph, spec := rankFixture(t, "latency_first", 801)
	network := rankNetwork(t, graph, spec)
	health := rankHealth(network.OpaqueID, spec.AllowedPaths, map[string]PathHealth{
		"direct:":          healthyPath(0, 10, 10, 0),
		"proxy_group:AUTO": healthyPath(10_000, 1, 1, 0),
	})
	health.Paths[0].State = PathHealthUnhealthy
	input := rankInput(graph, spec, network, health)
	input.NowUnixMS = 999_000 + int64(spec.PlanTTLSeconds)*1_000
	direct := findBoundPath(t, spec.AllowedPaths, PathTypeDirect, "")
	input.Flow.ForbiddenPaths = []BoundPathRef{direct}
	plan, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	if plan.ConfidenceBPS != 0 {
		t.Fatalf("stale evidence confidence retained: %#v", plan)
	}
	for _, path := range plan.OrderedCandidates {
		if path.Type == PathTypeDirect {
			t.Fatalf("health expiry widened forbidden scope: %#v", plan)
		}
	}
}
