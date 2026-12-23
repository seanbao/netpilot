package routing

import (
	"slices"
	"testing"
)

func TestScopedInteractionOnlyReservesOneAuthorizedComparison(t *testing.T) {
	for _, strategy := range []string{"balanced", "latency_first", "sticky", "manual_order", "bandwidth_first"} {
		t.Run(strategy, func(t *testing.T) {
			graph, policy := rankFixture(t, strategy, 493)
			c := []ScopedNativeRankCandidate{{Identity: "relay", Direction: "proxy"}, {Identity: "local", Direction: "direct"}}
			parallel, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, c)
			if err != nil {
				t.Fatal(err)
			}
			serial, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, c)
			if err != nil {
				t.Fatal(err)
			}
			for _, first := range []string{"relay", "local"} {
				other := "local"
				if first == other {
					other = "relay"
				}
				in := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_060_000, Network: rankNetwork(t, graph, policy),
					MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "page.example"}, ColdOriginalIdentity: first, ProfileFallbackProtocol: TargetTCP, FastOpening: true}
				r, err := parallel.Rank(in)
				allowed := strategy == "balanced" || strategy == "latency_first"
				if err != nil || (r.Plan.HedgeDelayMS == 10) != allowed || r.OrderedCandidateIdentities[0] != first {
					t.Fatal("unexpected opening", r.Plan, err)
				}
				in.FastOpening = false
				if next, err := parallel.Rank(in); err != nil || next.Plan.HedgeDelayMS == 10 {
					t.Fatal("ordinary visit reused fast offset", err)
				}
				in.FastOpening = true
				in.InteractionWinner = other
				got, err := serial.Rank(in)
				if !allowed {
					if err == nil {
						t.Fatal("history bypassed strategy")
					}
					continue
				}
				if err != nil || got.Plan.ReasonCode != RoutePlanReasonInteractionHistory || got.Plan.Secondary != nil ||
					!slices.Equal(got.OrderedCandidateIdentities, []string{other, first}) || got.Plan.ConfidenceBPS != 0 {
					t.Fatal("first serial request", got, err)
				}
				both, err := parallel.Rank(in)
				if err != nil || both.Plan.Secondary == nil || *both.Plan.Secondary != parallel.paths[first] || both.Plan.HedgeDelayMS != 50 || both.StrongL1(in.NowUnixMS) {
					t.Fatal("must recheck proven pair", both, err)
				}
				for _, protocol := range []TargetProtocol{"", TargetUDP} {
					bad := in
					bad.ProfileFallbackProtocol = protocol
					if _, err := parallel.Rank(bad); err == nil {
						t.Fatal("history crossed scope", protocol)
					}
				}
				in.Network.IPv6Available = false
				in.RequireIPv6 = true
				v4, err := parallel.Rank(in)
				if err != nil || !slices.Equal(v4.OrderedCandidateIdentities, []string{"relay"}) || v4.Plan.Secondary != nil || v4.Plan.ReasonCode == RoutePlanReasonInteractionHistory {
					t.Fatal("restored filtered direction", v4, err)
				}
			}
		})
	}
}
