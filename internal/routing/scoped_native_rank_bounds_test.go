package routing

import (
	"slices"
	"testing"
)

func TestScopedRankFillsOnlyRemainingSlotsWithSerialFallbacks(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 695)
	candidates := make([]ScopedNativeRankCandidate, MaxRoutePlanCandidates+4)
	for i := range candidates {
		candidates[i] = ScopedNativeRankCandidate{Identity: "branch-" + fixedWidthIndex(i), Direction: "proxy"}
	}
	ranker, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, candidates)
	if err != nil {
		t.Fatal(err)
	}
	paths := ranker.prepared.allowed
	const limit = MaxRoutePlanCandidates
	for _, ordinary := range []int{1, limit - 1, limit, limit + 1, len(paths)} {
		input := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_001_000, HealthObservedAtUnixMS: 999_999,
			Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "target.example"}}
		// Put degraded paths first in policy order. Rank must promote every
		// ordinary candidate before truncating the combined fallback order.
		split := len(paths) - ordinary
		for _, path := range paths[:split] {
			h := PathHealth{State: PathHealthDegraded, ConsecutiveFailures: 1, ContextID: input.Network.OpaqueID, LastObservedUnixMS: input.HealthObservedAtUnixMS}
			input.Health = append(input.Health, ScopedNativeRankHealth{Identity: ranker.ids[path], Health: h})
		}
		ranked, err := ranker.Rank(input)
		if err != nil {
			t.Fatal(err)
		}
		plan := ranked.Plan
		want := append(slices.Clone(paths[split:]), paths[:split]...)
		if cap(plan.OrderedCandidates) != limit || int(plan.EligibleCandidateCount) != len(paths) || !slices.Equal(plan.OrderedCandidates, want[:limit]) {
			t.Fatalf("%d ordinary paths: wrong bounded order or count: %v", ordinary, ranked.OrderedCandidateIdentities)
		}
		if ordinary == 1 && plan.Secondary != nil || ordinary > 1 && (plan.Secondary == nil || *plan.Secondary != want[1]) {
			t.Fatalf("%d ordinary paths: unexpected parallel backup", ordinary)
		}
	}
}
