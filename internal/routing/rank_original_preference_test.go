package routing

import (
	"slices"
	"testing"
)

func coldOriginalRankInput(t *testing.T) (RankInput, BoundPathRef) {
	t.Helper()
	graph, policy := rankFixture(t, "latency_first", 81)
	policy.AdaptiveScope = AdaptiveScopeAllRules
	network := rankNetwork(t, graph, policy)
	health := rankHealth(network.OpaqueID, policy.AllowedPaths, map[string]PathHealth{
		"direct:":          healthyPath(9_500, 180, 190, 20_000_000),
		"proxy_group:AUTO": healthyPath(9_500, 40, 50, 2_000_000),
		"node:standalone":  healthyPath(9_500, 90, 100, 8_000_000),
	})
	original := findBoundPath(t, policy.AllowedPaths, PathTypeDirect, "")
	input := rankInput(graph, policy, network, health)
	input.ColdOriginalPath = &original
	input.Flow.MatchKey = RouteMatchKey{Kind: RouteMatchKindColdOriginal}
	return input, original
}

func TestRankColdOriginalPreferenceProducesOneConsistentDecision(t *testing.T) {
	input, original := coldOriginalRankInput(t)
	plan, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Primary != original || plan.OrderedCandidates[0] != original || plan.ReasonCode != RoutePlanReasonOriginalPreferred {
		t.Fatalf("cold baseline lost: %#v", plan)
	}
	if plan.Secondary == nil || *plan.Secondary != plan.OrderedCandidates[1] || plan.HedgeDelayMS != calibratedHedgeDelay(input.Prepared.policy.HedgeDelayMS, 190) {
		t.Fatalf("secondary or delay derived before baseline selection: %#v", plan)
	}
	if err := ValidateRoutePlan(input, plan); err != nil {
		t.Fatal(err)
	}
	// A target decision that does not request cold preference can favor its
	// evidence. No long-lived original lock was added to the policy or health.
	input.ColdOriginalPath = nil
	input.Flow.MatchKey = RouteMatchKey{Kind: "DOMAIN", Value: "target.example"}
	hot, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	if hot.Primary == original {
		t.Fatalf("original leaked into later rank: %#v", hot)
	}
}

func TestRankColdOriginalPreferenceNeverWidensEligibility(t *testing.T) {
	for _, mode := range []string{"forbidden", "flow_subset", "unhealthy", "quarantined", "cooldown", "minimum_health"} {
		t.Run(mode, func(t *testing.T) {
			input, original := coldOriginalRankInput(t)
			switch mode {
			case "forbidden":
				input.Flow.ForbiddenPaths = []BoundPathRef{original}
			case "flow_subset":
				input.Flow.AllowedPaths = []BoundPathRef{findBoundPath(t, input.Prepared.allowed, PathTypeProxyGroup, "AUTO")}
			default:
				for i := range input.Health.Paths {
					if input.Health.Paths[i].Path != original {
						continue
					}
					health := &input.Health.Paths[i]
					switch mode {
					case "unhealthy":
						health.State = PathHealthUnhealthy
					case "quarantined":
						health.State = PathHealthQuarantined
					case "cooldown":
						health.CircuitOpenUntilUnixMS = input.NowUnixMS + 2000
					case "minimum_health":
						health.AvailabilityConfidenceBPS = 1
					}
				}
			}
			plan, err := Rank(input)
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range plan.OrderedCandidates {
				if path == original {
					t.Fatalf("ineligible original reintroduced: %#v", plan)
				}
			}
			if plan.ReasonCode == RoutePlanReasonOriginalPreferred {
				t.Fatalf("false reason: %#v", plan)
			}
		})
	}
}

func TestRankColdProxyGroupMemberBeforeCrossBoundaryDirect(t *testing.T) {
	graph, policy := rankFixture(t, "latency_first", 81)
	group := findBoundPath(t, policy.AllowedPaths, PathTypeProxyGroup, "AUTO")
	direct := findBoundPath(t, policy.AllowedPaths, PathTypeDirect, "")
	member := group
	member.Type, member.Name = PathTypeNode, "node-a"
	policy.AdaptiveScope = AdaptiveScopeAllRules
	policy.AllowedPaths = []BoundPathRef{direct, member, group}
	policy.PreferenceOrder = []BoundPathRef{direct, group, member}
	network := rankNetwork(t, graph, policy)
	input := rankInput(graph, policy, network, unknownRankHealth(network.OpaqueID))
	input.Flow.MatchKey = RouteMatchKey{Kind: RouteMatchKindColdOriginal}
	input.ColdOriginalPath = &group
	plan, err := Rank(input)
	if err != nil || !slices.Equal(plan.OrderedCandidates, []BoundPathRef{group, member, direct}) ||
		plan.Secondary == nil || *plan.Secondary != member {
		t.Fatalf("cold group order: %+v, %v", plan, err)
	}
	if err := ValidateRoutePlan(input, plan); err != nil {
		t.Fatal(err)
	}
}

func TestRankColdOriginalRejectsForeignOrNonColdContext(t *testing.T) {
	for _, mode := range []string{"legacy_policy", "foreign_graph", "foreign_profile", "previous_plan", "missing_path", "real_rule_key"} {
		t.Run(mode, func(t *testing.T) {
			input, original := coldOriginalRankInput(t)
			switch mode {
			case "real_rule_key":
				input.Flow.MatchKey = RouteMatchKey{Kind: "MATCH"}
			case "legacy_policy":
				policy := input.Prepared.policy
				policy.AdaptiveScope = AdaptiveScopeFallbackOnly
				input.Prepared, _ = PrepareRankContext(input.Prepared.graph, policy)
				input.Network = rankNetwork(t, input.Prepared.graph, policy)
			case "foreign_graph":
				original.GraphGeneration++
			case "foreign_profile":
				original.ProfileID = "foreign"
			case "previous_plan":
				input.PreviousRoutePlan = &RoutePlan{}
			case "missing_path":
				original.Type = PathTypeNode
				original.Name = "does-not-exist"
			}
			input.ColdOriginalPath = &original
			if _, err := Rank(input); err == nil {
				t.Fatal("accepted incompatible original preference")
			}
		})
	}
}

func TestRankColdKeyCannotBeUsedAsActualFlowWithoutColdContext(t *testing.T) {
	input, _ := coldOriginalRankInput(t)
	input.ColdOriginalPath = nil
	if _, err := Rank(input); err == nil {
		t.Fatal("cold key admitted as an actual flow")
	}
}
