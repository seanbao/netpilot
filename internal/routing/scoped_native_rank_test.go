package routing

import (
	"reflect"
	"slices"
	"testing"
)

func TestScopedNativeRankColdGroupFallbacks(t *testing.T) {
	graph, policy := rankFixture(t, "latency_first", 493)
	paths := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}, {Identity: "backup", Direction: "proxy"}, {Identity: "original", Direction: "proxy"}}
	ranker, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	input := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_001_000, Network: rankNetwork(t, graph, policy),
		MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "target.example"}, ColdOriginalIdentity: "original", OriginalGroup: []string{"original", "backup"}}
	check := func(want ...string) {
		t.Helper()
		got, err := ranker.Rank(input)
		if err != nil || !slices.Equal(got.OrderedCandidateIdentities, want) || got.Plan.Primary != ranker.paths[want[0]] ||
			got.Plan.Secondary == nil || *got.Plan.Secondary != ranker.paths[want[1]] {
			t.Fatalf("got %v, want %v: %v", got.OrderedCandidateIdentities, want, err)
		}
	}
	check("original", "backup", "direct")
	input.OriginalGroup = []string{"original"} // backup belongs to another root
	check("original", "direct", "backup")
	input.ColdOriginalIdentity = "backup"
	input.OriginalGroup = []string{"backup"}
	check("backup", "direct", "original")
	input.ColdOriginalIdentity = "original"
	input.OriginalGroup = []string{"original", "backup", "direct"}
	check("original", "direct", "backup")
	input.ColdOriginalIdentity = "direct"
	got, err := ranker.Rank(input)
	if err != nil || got.OrderedCandidateIdentities[0] != "direct" {
		t.Fatal("cold DIRECT lost its original preference", got, err)
	}
	input.OriginalGroup = []string{"original", "backup"}
	input.ColdOriginalIdentity = ""
	input.HealthObservedAtUnixMS = input.NowUnixMS - 1
	good := healthyPath(9900, 20, 25, 1000000)
	good.ContextID, good.LastObservedUnixMS = input.Network.OpaqueID, input.HealthObservedAtUnixMS
	bad := good
	bad.State, bad.ConsecutiveFailures = PathHealthDegraded, 1
	input.Health = []ScopedNativeRankHealth{{"original", good}}
	check("original", "backup", "direct")
	row := PathHealth{State: PathHealthUnknown, ContextID: good.ContextID, LastObservedUnixMS: good.LastObservedUnixMS}
	input.Health = append(input.Health, ScopedNativeRankHealth{"direct", row})
	check("original", "backup", "direct")
	input.Health[1].Health.State = PathHealthWarming
	check("original", "direct", "backup")
	input.Health[1].Identity = "backup"
	check("original", "direct", "backup")
	input.Health = []ScopedNativeRankHealth{{"original", bad}, {"direct", good}}
	check("direct", "backup", "original")
}

func TestScopedMatchWithFiveProxiesIncludesUntriedDirectInAttemptBudget(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 493)
	group := []string{"original", "backup-a", "backup-b", "backup-c", "backup-d"}
	paths := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}}
	for _, id := range group {
		paths = append(paths, ScopedNativeRankCandidate{Identity: id, Direction: "proxy"})
	}
	parallel, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	base := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_001_000, Network: rankNetwork(t, graph, policy),
		MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "target.example"}, ColdOriginalIdentity: "original", OriginalGroup: group}
	for _, tc := range []struct {
		name      string
		protocol  TargetProtocol
		ranker    *ScopedNativeRanker
		wantIndex int
		wantDelay uint32
	}{
		{"explicit-rule", "", parallel, 5, policy.HedgeDelayMS},
		{"tcp-match", TargetTCP, parallel, 1, minimumHedgeDelayMS},
		{"tcp-match-without-hedge", TargetTCP, serial, 2, 0},
		{"udp-match", TargetUDP, serial, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := base
			input.ProfileFallbackProtocol = tc.protocol
			for _, warm := range []bool{false, true} {
				if warm {
					input.ColdOriginalIdentity = ""
					h := healthyPath(9900, 80, 90, 1_000_000)
					h.ContextID, h.LastObservedUnixMS = input.Network.OpaqueID, input.NowUnixMS-1
					input.HealthObservedAtUnixMS = h.LastObservedUnixMS
					input.Health = []ScopedNativeRankHealth{{"original", h}}
				}
				got, err := tc.ranker.Rank(input)
				if err != nil || len(got.OrderedCandidateIdentities) != len(paths) || got.OrderedCandidateIdentities[0] != "original" ||
					got.OrderedCandidateIdentities[tc.wantIndex] != "direct" || got.Plan.HedgeDelayMS != tc.wantDelay {
					t.Fatalf("warm=%t got %v, delay %d: %v", warm, got.OrderedCandidateIdentities, got.Plan.HedgeDelayMS, err)
				}
				if tc.wantDelay != 0 && (got.Plan.Secondary == nil || *got.Plan.Secondary != got.Plan.OrderedCandidates[1]) {
					t.Fatal("ranked secondary differs from executable order", got.Plan)
				}
			}
		})
	}
	base.ProfileFallbackProtocol = TargetTCP
	base.SpeedPriors = []SpeedPriorPair{{Tier: SpeedPriorTarget,
		Winner: SpeedPriorSide{parallel.paths["original"], 500, 600}, Other: SpeedPriorSide{parallel.paths["backup-a"], 100, 120},
		ObservedMS: base.NowUnixMS - 1, ExpiresMS: base.ValidUntilUnixMS}}
	got, err := parallel.Rank(base)
	if err != nil || !got.StrongL1(base.NowUnixMS) || got.Plan.HedgeDelayMS != policy.HedgeDelayMS ||
		got.OrderedCandidateIdentities[1] == "direct" {
		t.Fatal("strong exact comparison was displaced by exploration", got, err)
	}
	base.SpeedPriors = nil
	base.RequireIPv6, base.Network.IPv6Available = true, false
	got, err = parallel.Rank(base)
	if err != nil || slices.Contains(got.OrderedCandidateIdentities, "direct") {
		t.Fatal("unavailable address family entered race", got, err)
	}
	base.RequireIPv6 = false
	base.ColdOriginalIdentity = ""
	failed := healthyPath(9000, 20, 30, 1000)
	failed.State, failed.ConsecutiveFailures = PathHealthDegraded, 1
	failed.ContextID, failed.LastObservedUnixMS = base.Network.OpaqueID, base.NowUnixMS-1
	base.Health = []ScopedNativeRankHealth{{"direct", failed}}
	base.HealthObservedAtUnixMS = failed.LastObservedUnixMS
	got, err = parallel.Rank(base)
	if err != nil || got.OrderedCandidateIdentities[len(paths)-1] != "direct" || got.Plan.HedgeDelayMS != policy.HedgeDelayMS {
		t.Fatal("direct failure lost its serial fallback position", got, err)
	}
}

func TestScopedDirectMatchGivesAnUnmeasuredProxyTimeToCompete(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 493)
	paths := []ScopedNativeRankCandidate{{Identity: "local", Direction: "direct"}, {Identity: "relay", Direction: "proxy"}}
	ranker, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	input := ScopedNativeRankInput{
		NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_005_000, Network: rankNetwork(t, graph, policy),
		MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "target.example"}, ColdOriginalIdentity: "local",
	}
	check := func(wantDelay uint32) {
		t.Helper()
		got, err := ranker.Rank(input)
		if err != nil || !slices.Equal(got.OrderedCandidateIdentities, []string{"local", "relay"}) ||
			got.Plan.Secondary == nil || *got.Plan.Secondary != ranker.paths["relay"] || got.Plan.HedgeDelayMS != wantDelay {
			t.Fatalf("order %v, delay %d, want %d: %v", got.OrderedCandidateIdentities, got.Plan.HedgeDelayMS, wantDelay, err)
		}
	}
	check(policy.HedgeDelayMS) // No final MATCH authorization.
	input.ProfileFallbackProtocol = TargetTCP
	check(minimumHedgeDelayMS)
	input.ColdOriginalIdentity = ""
	input.HealthObservedAtUnixMS = input.NowUnixMS - 1
	local := healthyPath(9900, 160, 180, 1_000_000)
	local.ContextID, local.LastObservedUnixMS = input.Network.OpaqueID, input.HealthObservedAtUnixMS
	input.Health = []ScopedNativeRankHealth{{"local", local}}
	check(policy.HedgeDelayMS) // A hot DIRECT winner may have come from a proxy rule.
	relay := local
	relay.ConnectLatencyP50MS, relay.ConnectLatencyP95MS = 210, 230
	input.Health = append(input.Health, ScopedNativeRankHealth{"relay", relay})
	check(policy.HedgeDelayMS) // Both paths now have evidence.
	input.Health[1].Health.ConnectLatencyP50MS, input.Health[1].Health.ConnectLatencyP95MS = 60, 80
	got, err := ranker.Rank(input)
	if err != nil || !slices.Equal(got.OrderedCandidateIdentities, []string{"relay", "local"}) ||
		got.Plan.HedgeDelayMS != policy.HedgeDelayMS {
		t.Fatal("measured faster proxy did not become the primary", got, err)
	}
	input.Health[1].Health.State, input.Health[1].Health.ConsecutiveFailures = PathHealthDegraded, 1
	got, err = ranker.Rank(input)
	if err != nil || got.Plan.Secondary != nil || got.Plan.HedgeDelayMS != 0 ||
		!slices.Equal(got.OrderedCandidateIdentities, []string{"local", "relay"}) {
		t.Fatal("a failing proxy must stay a serial fallback", got, err)
	}
}

func scopedNativeRankFixture(t *testing.T) (*ScopedNativeRanker, ScopedNativeRankInput) {
	t.Helper()
	graph, behavior := rankFixture(t, "latency_first", 491)
	ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, behavior,
		[]ScopedNativeRankCandidate{{Identity: "actual-A/duplicate-name-instance-1", Direction: "proxy"}, {Identity: "actual-B/duplicate-name-instance-2", Direction: "proxy"}})
	if err != nil {
		t.Fatal(err)
	}
	return ranker, ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_001_000,
		Network: rankNetwork(t, graph, behavior), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "example.com"}}
}

func TestScopedNativeRankColdKeepsActualOriginalCandidate(t *testing.T) {
	ranker, input := scopedNativeRankFixture(t)
	input.ColdOriginalIdentity = "actual-B/duplicate-name-instance-2"
	first, err := ranker.Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ranker.Rank(input)
	if err != nil || !reflect.DeepEqual(first, second) || first.OrderedCandidateIdentities[0] != input.ColdOriginalIdentity ||
		first.Plan.ReasonCode != RoutePlanReasonOriginalPreferred || first.Plan.ValidUntilUnixMS != input.ValidUntilUnixMS || first.Plan.Secondary != nil {
		t.Fatal("cold native preference, fixed deadline or single Rank changed", err, first)
	}
	if first.Plan.Primary.Name == input.ColdOriginalIdentity || first.Plan.ConfidenceBPS != 0 {
		t.Fatal("projection is not a native name or target success assertion")
	}
	first.OrderedCandidateIdentities[0] = "caller-edit"
	if third, err := ranker.Rank(input); err != nil || third.OrderedCandidateIdentities[0] != input.ColdOriginalIdentity {
		t.Fatal("returned candidate IDs alias private projection", err)
	}
}

func TestScopedNativeRankCanonicalPreviousHysteresisAndFullFence(t *testing.T) {
	graph, behavior := rankFixture(t, "sticky", 492)
	candidates := []ScopedNativeRankCandidate{{Identity: "qualified:first", Direction: "proxy"}, {Identity: "qualified:second", Direction: "proxy"}}
	ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, behavior, candidates)
	if err != nil {
		t.Fatal(err)
	}
	input := ScopedNativeRankInput{NowUnixMS: 1000000, ValidUntilUnixMS: 1001000, Network: rankNetwork(t, graph, behavior), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "exact.example"},
		HealthObservedAtUnixMS: 999999, HealthValidUntilUnixMS: 1000500}
	a, b := healthyPath(9900, 20, 25, 1000000), healthyPath(9000, 40, 45, 1000000)
	a.ContextID, b.ContextID = input.Network.OpaqueID, input.Network.OpaqueID
	a.LastObservedUnixMS, b.LastObservedUnixMS = 999999, 999999
	input.Health = []ScopedNativeRankHealth{{Identity: candidates[0].Identity, Health: a}, {Identity: candidates[1].Identity, Health: b}}
	first, err := ranker.Rank(input)
	if err != nil || first.OrderedCandidateIdentities[0] != candidates[0].Identity {
		t.Fatal(first, err)
	}
	a, b = healthyPath(9000, 50, 55, 1000000), healthyPath(9100, 48, 53, 1000000)
	a.ContextID, b.ContextID = input.Network.OpaqueID, input.Network.OpaqueID
	a.LastObservedUnixMS, b.LastObservedUnixMS = 999999, 999999
	input.Health = []ScopedNativeRankHealth{{Identity: candidates[0].Identity, Health: a}, {Identity: candidates[1].Identity, Health: b}}
	without, err := ranker.Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	input.PreviousRoutePlan = &first.Plan
	retained, err := ranker.Rank(input)
	if err != nil || retained.OrderedCandidateIdentities[0] != candidates[0].Identity || retained.Plan.ReasonCode != RoutePlanReasonPreviousHysteresis {
		t.Fatal("canonical actual history absent", retained, err)
	}
	if without.OrderedCandidateIdentities[0] == retained.OrderedCandidateIdentities[0] {
		t.Fatal("fixture did not distinguish real hysteresis from stable same-input ordering")
	}
	for _, name := range []string{"target", "network", "policy", "graph", "expired"} {
		t.Run(name, func(t *testing.T) {
			prior := first.Plan
			switch name {
			case "target":
				prior.MatchKey.Value = "other.example"
			case "network":
				prior.NetworkContextID = "foreign-network"
			case "policy":
				prior.PolicySHA256 = "sha256:" + string(make([]byte, 64))
			case "graph":
				prior.GraphGeneration++
			case "expired":
				prior.ValidUntilUnixMS = input.NowUnixMS
			}
			copy := input
			copy.PreviousRoutePlan = &prior
			actual, err := ranker.Rank(copy)
			if err != nil || !reflect.DeepEqual(actual, without) {
				t.Fatal("unbound historical DTO influenced canonical result", name, actual, without, err)
			}
		})
	}
	input.Health[0].Health.State = PathHealthUnhealthy
	failed, err := ranker.Rank(input)
	if err != nil || failed.OrderedCandidateIdentities[0] == candidates[0].Identity {
		t.Fatal("previous bypassed actual hard health filter", failed, err)
	}
}

func TestScopedNativeRankOrdinaryPreviousCannotCoverQualifiedTransferLane(t *testing.T) {
	ranker, input := scopedNativeRankFixture(t)
	a, b := healthyPath(9500, 10, 12, 1000000), healthyPath(9500, 20, 22, 1000000)
	a.ContextID, b.ContextID = input.Network.OpaqueID, input.Network.OpaqueID
	a.LastObservedUnixMS, b.LastObservedUnixMS = input.NowUnixMS-1, input.NowUnixMS-1
	input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = input.NowUnixMS-1, input.NowUnixMS+500
	input.Health = []ScopedNativeRankHealth{{Identity: "actual-A/duplicate-name-instance-1", Health: a}, {Identity: "actual-B/duplicate-name-instance-2", Health: b}}
	ordinary, err := ranker.Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	input.PreviousRoutePlan = &ordinary.Plan
	baseline, candidate := ranker.paths[input.Health[1].Identity], ranker.paths[input.Health[0].Identity]
	for _, lane := range []string{"collect", "trial", "compare"} {
		t.Run(lane, func(t *testing.T) {
			current := input
			switch lane {
			case "collect":
				current.TransferCollectionPreference = &TransferCollectionPreference{MatchKey: current.MatchKey, Baseline: baseline, ValidUntilUnixMS: current.NowUnixMS + 400}
			case "trial":
				current.TransferTrialPreference = &TransferTrialPreference{MatchKey: current.MatchKey, Baseline: baseline, Candidate: candidate, ValidUntilUnixMS: current.NowUnixMS + 400}
			case "compare":
				current.TransferComparison = &TargetTransferComparison{MatchKey: current.MatchKey, Baseline: candidate, Candidate: baseline, BaselineUpperBPS: 1000000, CandidateLowerBPS: 4000000, BaselineSamples: 3, CandidateSamples: 3, ObservedAtUnixMS: current.NowUnixMS - 1, ValidUntilUnixMS: current.NowUnixMS + 400, RequestedDestinationRelation: TransferSameRequestedDestination}
			}
			with, err := ranker.Rank(current)
			if err != nil {
				t.Fatal(err)
			}
			current.PreviousRoutePlan = nil
			without, err := ranker.Rank(current)
			if err != nil || !reflect.DeepEqual(with, without) || with.OrderedCandidateIdentities[0] != input.Health[1].Identity {
				t.Fatal("ordinary adopted history displaced a qualified transfer decision", lane, with, without, err)
			}
		})
	}
}

func TestScopedNativeRankUsesExistingHealthPipelineWithExactBranchIdentity(t *testing.T) {
	ranker, input := scopedNativeRankFixture(t)
	input.HealthObservedAtUnixMS = input.NowUnixMS - 1
	input.HealthValidUntilUnixMS = input.NowUnixMS + 500
	a := healthyPath(9500, 100, 120, 1_000_000)
	b := healthyPath(9500, 10, 12, 1_000_000)
	a.ContextID, b.ContextID = input.Network.OpaqueID, input.Network.OpaqueID
	a.LastObservedUnixMS, b.LastObservedUnixMS = input.NowUnixMS-1, input.NowUnixMS-1
	input.Health = []ScopedNativeRankHealth{{Identity: "actual-A/duplicate-name-instance-1", Health: a}, {Identity: "actual-B/duplicate-name-instance-2", Health: b}}
	result, err := ranker.Rank(input)
	if err != nil || result.OrderedCandidateIdentities[0] != input.Health[1].Identity || result.Plan.ValidUntilUnixMS != input.HealthValidUntilUnixMS {
		t.Fatal("native IDs bypassed the existing latency/evidence/deadline pipeline", err, result)
	}
	input.Health[1].Health.State = PathHealthUnhealthy
	result, err = ranker.Rank(input)
	if err != nil || len(result.OrderedCandidateIdentities) != 1 || result.OrderedCandidateIdentities[0] != input.Health[0].Identity {
		t.Fatal("hard health filter bypassed", err, result)
	}
}

func TestScopedNativeRankRejectsForeignOrAmbiguousProjection(t *testing.T) {
	ranker, original := scopedNativeRankFixture(t)
	for _, name := range []string{"foreign-health-id", "foreign-health-context", "supplied-bound-path", "duplicate-health", "cold-with-health", "unknown-original", "expired", "profile-changed", "invalid-time"} {
		t.Run(name, func(t *testing.T) {
			input := original
			health := healthyPath(9500, 10, 12, 1_000_000)
			health.ContextID, health.LastObservedUnixMS = input.Network.OpaqueID, input.NowUnixMS-1
			input.Health = []ScopedNativeRankHealth{{Identity: "actual-A/duplicate-name-instance-1", Health: health}}
			switch name {
			case "foreign-health-id":
				input.Health[0].Identity = "global-node-name"
			case "foreign-health-context":
				input.Health[0].Health.ContextID = "old-network"
			case "supplied-bound-path":
				input.Health[0].Health.Path = ranker.paths[input.Health[0].Identity]
			case "duplicate-health":
				input.Health = append(input.Health, input.Health[0])
			case "cold-with-health":
				input.ColdOriginalIdentity = input.Health[0].Identity
			case "unknown-original":
				input.Health = nil
				input.ColdOriginalIdentity = "not-admitted"
			case "expired":
				input.ValidUntilUnixMS = input.NowUnixMS
			case "profile-changed":
				input.Network.ProfileContentSHA256 = "sha256:" + string(make([]byte, 64))
			case "invalid-time":
				input.NowUnixMS = 0
			}
			if _, err := ranker.Rank(input); err == nil {
				t.Fatal("invalid scoped projection/evidence accepted")
			}
		})
	}
	graph, behavior := rankFixture(t, "balanced", 492)
	for _, candidates := range [][]ScopedNativeRankCandidate{nil, {{Identity: "same", Direction: "proxy"}, {Identity: "same", Direction: "proxy"}},
		{{Identity: "direct-A", Direction: "direct"}, {Identity: "direct-B", Direction: "direct"}}, {{Identity: "A", Direction: "unknown"}}, {{Identity: " A ", Direction: "proxy"}}} {
		if _, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, behavior, candidates); err == nil {
			t.Fatal("ambiguous or incomplete candidate projection accepted", candidates)
		}
	}
}

func TestScopedNativeRankKeepsRecentlyFailedPathAsSerialFallback(t *testing.T) {
	ranker, input := scopedNativeRankFixture(t)
	const a, b = "actual-A/duplicate-name-instance-1", "actual-B/duplicate-name-instance-2"
	input.ColdOriginalIdentity = a
	first, err := ranker.Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	input.PreviousRoutePlan, input.ColdOriginalIdentity = &first.Plan, ""
	input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = input.NowUnixMS-1, input.NowUnixMS+200
	degraded := PathHealth{State: PathHealthDegraded, ConsecutiveFailures: 1, ContextID: input.Network.OpaqueID, LastObservedUnixMS: input.HealthObservedAtUnixMS}
	healthy := healthyPath(9000, 50, 60, 1000000)
	healthy.ContextID, healthy.LastObservedUnixMS = input.Network.OpaqueID, input.HealthObservedAtUnixMS
	for _, other := range []*PathHealth{nil, &healthy} {
		input.Health = []ScopedNativeRankHealth{{Identity: a, Health: degraded}}
		if other != nil {
			input.Health = append(input.Health, ScopedNativeRankHealth{Identity: b, Health: *other})
		}
		next, err := ranker.Rank(input)
		if err != nil || !reflect.DeepEqual(next.OrderedCandidateIdentities, []string{b, a}) || next.Plan.Secondary != nil || next.Plan.ValidUntilUnixMS != input.HealthValidUntilUnixMS {
			t.Fatal("failed original should remain a bounded serial fallback", next, err)
		}
	}
	input.Health = []ScopedNativeRankHealth{{Identity: a, Health: degraded}, {Identity: b, Health: degraded}}
	if both, err := ranker.Rank(input); err != nil || len(both.OrderedCandidateIdentities) != 2 {
		t.Fatal("all degraded", both, err)
	}
	input.Health[1].Health.State = PathHealthQuarantined
	if last, err := ranker.Rank(input); err != nil || !reflect.DeepEqual(last.OrderedCandidateIdentities, []string{a}) {
		t.Fatal("last permitted path", last, err)
	}
}

func TestScopedNativeSpeedPriorHierarchyDecayAndLivePrecedence(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 501)
	const hour = int64(3600_000)
	now := int64(25) * hour
	pool := []ScopedNativeRankCandidate{{Identity: "original", Direction: "proxy"}, {Identity: "other", Direction: "proxy"}}
	ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, pool)
	if err != nil {
		t.Fatal(err)
	}
	input := ScopedNativeRankInput{Network: rankNetwork(t, graph, policy), NowUnixMS: now, ValidUntilUnixMS: now + 1000, ColdOriginalIdentity: "original"}
	pair := SpeedPriorPair{Winner: SpeedPriorSide{ranker.paths["other"], 500, 600}, Other: SpeedPriorSide{ranker.paths["original"], 100, 120}, ObservedMS: now - 1, ExpiresMS: now + 1000}
	tiers := []SpeedPriorTier{SpeedPriorTarget, SpeedPriorCNAME, SpeedPriorRegistrable, SpeedPriorPrefix, SpeedPriorExit}
	for i := range tiers {
		input.SpeedPriors = nil
		for j := len(tiers) - 1; j >= i; j-- {
			p := pair
			p.Tier = tiers[j]
			if j != i {
				p.Winner.Path, p.Other.Path = p.Other.Path, p.Winner.Path
			}
			input.SpeedPriors = append(input.SpeedPriors, p)
		}
		result, err := ranker.Rank(input)
		if err != nil || result.Plan.Primary != pair.Winner.Path || result.StrongL1(now) != (i == 0) || result.StrongL1(now-1) || len(result.SpeedPriorPairs) != 1 {
			t.Fatal(tiers[i], result, err)
		}
	}
	pair.Tier = SpeedPriorTarget
	for _, tc := range []struct {
		age   int64
		score uint16
	}{{1, 10000}, {6 * hour, 10000}, {6*hour + 1, 7500}, {12 * hour, 7500}, {12*hour + 1, 6250}, {24*hour - 1, 6250}, {24 * hour, 5000}} {
		p := pair
		p.ObservedMS = now - tc.age
		p.ExpiresMS = p.ObservedMS + 24*hour
		features := []normalizedFeatures{{throughput: 5000}, {throughput: 5000}}
		v := rankValidation{prepared: &ranker.prepared}
		d := applySpeedPriorFeatures(RankInput{SpeedPriors: []SpeedPriorPair{p}, NowUnixMS: now}, v, []BoundPathRef{p.Other.Path, p.Winner.Path}, features)
		if features[1].throughput != tc.score || (d.tier != "") != (tc.age < 24*hour) {
			t.Fatal(tc, features, d)
		}
		input.SpeedPriors = []SpeedPriorPair{p}
		result, err := ranker.Rank(input)
		if err != nil || result.StrongL1(now) != (tc.age < 6*hour) {
			t.Fatal(tc, result, err)
		}
	}
	contrary := pair
	contrary.Winner.Path, contrary.Other.Path = pair.Other.Path, pair.Winner.Path
	lower := pair
	lower.Tier = SpeedPriorExit
	input.SpeedPriors = []SpeedPriorPair{pair, contrary, lower}
	result, err := ranker.Rank(input)
	if err != nil || result.Plan.Primary != pair.Other.Path || len(result.SpeedPriorPairs) != 0 {
		t.Fatal("conflict fell through", result, err)
	}
	input.SpeedPriors = []SpeedPriorPair{pair}
	input.ColdOriginalIdentity = ""
	input.MatchKey = RouteMatchKey{"DOMAIN", "sample.com"}
	input.TransferCollectionPreference = &TransferCollectionPreference{MatchKey: input.MatchKey, Baseline: pair.Other.Path, ValidUntilUnixMS: now + 1000}
	result, err = ranker.Rank(input)
	if err != nil || result.Plan.ReasonCode != RoutePlanReasonTransferCollection || len(result.SpeedPriorPairs) != 0 {
		t.Fatal("live collection lost precedence", result, err)
	}
	policy.MaxParallelAttempts, policy.FallbackPermissions.AllowHedge = 2, true
	hedgeRank, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, pool)
	if err != nil {
		t.Fatal(err)
	}
	result, err = hedgeRank.Rank(input)
	if err != nil || !result.StrongL1(now) || result.Plan.ReasonCode != RoutePlanReasonTransferCollection || len(result.SpeedPriorPairs) != 0 {
		t.Fatal("collection must preserve an independent exact-prior race veto", result, err)
	}
	input.TransferCollectionPreference = nil
	input.Health = []ScopedNativeRankHealth{{Identity: "other", Health: PathHealth{ContextID: input.Network.OpaqueID, State: PathHealthQuarantined, CircuitOpenUntilUnixMS: now + 900}}}
	result, err = ranker.Rank(input)
	if err != nil || result.Plan.Primary != pair.Other.Path || len(result.SpeedPriorPairs) != 0 {
		t.Fatal("excluded path applied prior", result, err)
	}
	input.Health = nil
	ranker.prepared.policy.Weights.ConnectLatency += ranker.prepared.policy.Weights.Throughput
	ranker.prepared.policy.Weights.Throughput = 0
	result, err = ranker.Rank(input)
	if err != nil || len(result.SpeedPriorPairs) != 0 {
		t.Fatal("zero weight applied prior", result, err)
	}
}

func TestScopedTLSHelloRankUsesCanonicalStaggerAndHealthFilter(t *testing.T) {
	graph, policy := rankFixture(t, "latency_first", 491)
	candidates := []ScopedNativeRankCandidate{{Identity: "a", Direction: "direct"}, {Identity: "b", Direction: "proxy"}}
	_, input := scopedNativeRankFixture(t)
	input.ColdOriginalIdentity = "a"
	r, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, candidates)
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Rank(input)
	if err != nil || result.Plan.Secondary == nil || *result.Plan.Secondary != result.Plan.OrderedCandidates[1] || result.Plan.HedgeDelayMS != 150 {
		t.Fatal("missing calibrated Rank secondary", result, err)
	}
	input.ColdOriginalIdentity = ""
	input.Health = []ScopedNativeRankHealth{{Identity: "b", Health: PathHealth{ContextID: input.Network.OpaqueID, State: PathHealthQuarantined, CircuitOpenUntilUnixMS: input.NowUnixMS + 1000}}}
	result, err = r.Rank(input)
	if err != nil || result.Plan.Secondary != nil || len(result.OrderedCandidateIdentities) != 1 {
		t.Fatal("health-excluded candidate acquired a race lane", result, err)
	}
	input.Health = nil
	policy.MaxParallelAttempts, policy.FallbackPermissions.AllowHedge = 1, false
	r, err = PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, candidates)
	if err != nil {
		t.Fatal(err)
	}
	result, err = r.Rank(input)
	if err != nil || result.Plan.Secondary != nil || result.Plan.HedgeDelayMS != 0 {
		t.Fatal("serial policy acquired a secondary", result, err)
	}
}

func TestQUICInitialDiversifiesOnlyTheColdFallbackTie(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 493)
	paths := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}}
	proxies := []string{"base", "p2", "p3", "p4", "p5"}
	for _, id := range proxies {
		paths = append(paths, ScopedNativeRankCandidate{Identity: id, Direction: "proxy"})
	}
	r, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	base := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_001_000, Network: rankNetwork(t, graph, policy),
		MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "site.example"}, ColdOriginalIdentity: "base", OriginalGroup: proxies,
		ProfileFallbackProtocol: TargetUDP}
	rankOrder := func(in ScopedNativeRankInput) []string {
		result, err := r.Rank(in)
		if err != nil || result.Plan.Secondary != nil || result.Plan.HedgeDelayMS != 0 || len(result.OrderedCandidateIdentities) != len(paths) {
			t.Fatal(err, result.Plan)
		}
		return result.OrderedCandidateIdentities
	}
	plain := rankOrder(base)
	in := base
	in.QUICOpening = true
	order := rankOrder(in)
	if plain[0] != "base" || plain[2] != "direct" || order[0] != "base" || order[1] != "direct" ||
		order[2] != plain[1] || !slices.Equal(order[3:], plain[3:]) {
		t.Fatalf("unexpected backup change UDP=%v Initial=%v", plain, order)
	}
	for _, proto := range []TargetProtocol{"", TargetTCP} {
		base.ProfileFallbackProtocol, in.ProfileFallbackProtocol = proto, proto
		if !slices.Equal(rankOrder(base), rankOrder(in)) {
			t.Fatal("leaked out of QUIC")
		}
	}
	in.ProfileFallbackProtocol = TargetUDP
	in.ColdOriginalIdentity = ""
	in.HealthObservedAtUnixMS = in.NowUnixMS - 1
	h := healthyPath(9900, 40, 42, 1_000_000)
	h.ContextID, h.LastObservedUnixMS = in.Network.OpaqueID, in.HealthObservedAtUnixMS
	in.Health = []ScopedNativeRankHealth{{"base", h}}
	warm := rankOrder(in)
	in.QUICOpening = false
	if !slices.Equal(rankOrder(in), warm) {
		t.Fatal("changed warm order")
	}
}

func TestScopedColdDirectUDPReservesFirstBackupOnlyOnTies(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 493)
	paths := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}}
	for _, id := range []string{"one", "two", "three", "four", "five"} {
		paths = append(paths, ScopedNativeRankCandidate{Identity: id, Direction: "proxy"})
	}
	r, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	in := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_001_000, Network: rankNetwork(t, graph, policy),
		MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "site.example"}, ColdOriginalIdentity: "direct"}
	order := func() []string {
		t.Helper()
		got, err := r.Rank(in)
		if err != nil || got.Plan.Secondary != nil || len(got.OrderedCandidateIdentities) != len(paths) {
			t.Fatalf("serial result %v: %v", got, err)
		}
		return got.OrderedCandidateIdentities
	}
	normal := order()
	last := normal[len(normal)-1]
	in.BackupChallengers = []string{last}
	if !slices.Equal(order(), normal) {
		t.Fatal("explicit rule inherited MATCH preference")
	}
	in.ProfileFallbackProtocol = TargetUDP
	if got := order(); got[0] != "direct" || got[1] != last || !slices.Equal(got[2:], normal[1:len(normal)-1]) {
		t.Fatalf("group default outside QUIC attempt budget: %v -> %v", normal, got)
	}
	in.ColdOriginalIdentity = ""
	in.HealthObservedAtUnixMS = in.NowUnixMS - 1
	bad := healthyPath(9900, 100, 150, 1_000_000)
	bad.ContextID, bad.LastObservedUnixMS = in.Network.OpaqueID, in.HealthObservedAtUnixMS
	bad.State, bad.ConsecutiveFailures = PathHealthDegraded, 1
	in.Health = []ScopedNativeRankHealth{{last, bad}}
	if got := order(); got[len(got)-1] != last {
		t.Fatalf("preference overrode failure: %v", got)
	}
}

func TestScopedBackupChallengersOnlyAffectEligibleSecondHandshake(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 493)
	paths := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}, {Identity: "a", Direction: "proxy"}, {Identity: "b", Direction: "proxy"}, {Identity: "c", Direction: "proxy"}}
	r, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	in := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_005_000, Network: rankNetwork(t, graph, policy),
		MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "site.example"}, ColdOriginalIdentity: "direct", ProfileFallbackProtocol: TargetTCP}
	cold, err := r.Rank(in)
	if err != nil {
		t.Fatal(err)
	}
	order := cold.OrderedCandidateIdentities
	last, other := order[3], order[2]
	in.BackupChallengers = []string{last, other}
	check := func(second string) {
		t.Helper()
		got, err := r.Rank(in)
		if err != nil || got.Plan.Primary != r.paths["direct"] || got.Plan.Secondary == nil || *got.Plan.Secondary != r.paths[second] ||
			got.Plan.HedgeDelayMS != minimumHedgeDelayMS || got.OrderedCandidateIdentities[1] != second {
			t.Fatalf("unexpected secondary for %q: %v %v", second, got.OrderedCandidateIdentities, err)
		}
	}
	check(last)
	in.ProfileFallbackProtocol = ""
	ungranted, err := r.Rank(in)
	if err != nil || !slices.Equal(ungranted.OrderedCandidateIdentities, order) || ungranted.Plan.HedgeDelayMS != policy.HedgeDelayMS {
		t.Fatal("non-MATCH rule inherited fast challenger", ungranted, err)
	}
	in.ProfileFallbackProtocol = TargetTCP
	in.ColdOriginalIdentity = ""
	in.HealthObservedAtUnixMS = in.NowUnixMS - 1
	fail := healthyPath(9900, 160, 180, 1_000_000)
	fail.ContextID, fail.LastObservedUnixMS = in.Network.OpaqueID, in.HealthObservedAtUnixMS
	fail.State, fail.ConsecutiveFailures = PathHealthDegraded, 1
	in.Health = []ScopedNativeRankHealth{{last, fail}}
	check(other)
	for _, id := range []string{"direct", "outside"} {
		in.BackupChallengers = []string{id}
		if _, err := r.Rank(in); err == nil {
			t.Fatal("unqualified backup", id)
		}
	}
}

func TestScopedGroupHedgePreservesDirectFallbackAndScoredPrimary(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 493)
	paths := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}, {Identity: "a", Direction: "proxy"}, {Identity: "b", Direction: "proxy"}, {Identity: "c", Direction: "proxy"}}
	r, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	in := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_005_000, Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "site.example"}, ColdOriginalIdentity: "a", ProfileFallbackProtocol: TargetTCP, OriginalGroup: []string{"a", "b", "c"}}
	normal, err := r.Rank(in)
	if err != nil || normal.OrderedCandidateIdentities[0] != "a" || normal.OrderedCandidateIdentities[1] != "direct" {
		t.Fatal("first comparison", err, normal.OrderedCandidateIdentities)
	}
	in.BackupChallengers = []string{"b"}
	changed, err := r.Rank(in)
	if err != nil || !slices.Equal(changed.OrderedCandidateIdentities[:3], []string{"a", "b", "direct"}) || changed.Plan.Primary != normal.Plan.Primary || changed.Plan.Secondary == nil || *changed.Plan.Secondary != r.paths["b"] {
		t.Fatal("lost fallback or changed primary", err, changed.OrderedCandidateIdentities)
	}
	in.ColdOriginalIdentity = ""
	in.HealthObservedAtUnixMS = in.NowUnixMS - 1
	direct := healthyPath(9900, 18, 20, 1_000_000)
	direct.ContextID, direct.LastObservedUnixMS = in.Network.OpaqueID, in.HealthObservedAtUnixMS
	in.Health = []ScopedNativeRankHealth{{"direct", direct}}
	with, err := r.Rank(in)
	if err != nil {
		t.Fatal(err)
	}
	in.BackupChallengers = nil
	without, err := r.Rank(in)
	if err != nil || !slices.Equal(with.OrderedCandidateIdentities, without.OrderedCandidateIdentities) || with.Plan.HedgeDelayMS != without.Plan.HedgeDelayMS {
		t.Fatal("group coverage displaced measured direct", err)
	}
}
