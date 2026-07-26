package routing

import (
	"errors"
	"testing"
)

func TestRoutePlanCanonicalValidatorRejectsTampering(t *testing.T) {
	graph, spec := rankFixture(t, "balanced", 101)
	network := rankNetwork(t, graph, spec)
	input := rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID))
	plan, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		mutate func(*RoutePlan)
	}{
		{name: "schema", mutate: func(value *RoutePlan) { value.SchemaVersion++ }},
		{name: "empty candidates", mutate: func(value *RoutePlan) { value.OrderedCandidates = nil }},
		{name: "eligible count", mutate: func(value *RoutePlan) { value.EligibleCandidateCount = 0 }},
		{name: "duplicate candidate", mutate: func(value *RoutePlan) { value.OrderedCandidates[1] = value.OrderedCandidates[0] }},
		{name: "wrong primary", mutate: func(value *RoutePlan) { value.Primary = value.OrderedCandidates[1] }},
		{name: "hedge without secondary", mutate: func(value *RoutePlan) { value.Secondary = nil }},
		{name: "wrong secondary", mutate: func(value *RoutePlan) {
			candidate := value.OrderedCandidates[0]
			value.Secondary = &candidate
		}},
		{name: "invalid reason", mutate: func(value *RoutePlan) { value.ReasonCode = "another_ranker" }},
		{name: "invalid confidence", mutate: func(value *RoutePlan) { value.ConfidenceBPS = PolicyWeightScale + 1 }},
		{name: "invalid hash", mutate: func(value *RoutePlan) { value.PolicySHA256 = "invalid" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := cloneRoutePlan(plan)
			test.mutate(&candidate)
			if _, err := CanonicalRoutePlanBytes(candidate); !errors.Is(err, ErrInvalidRoutePlan) {
				t.Fatalf("error = %v, want ErrInvalidRoutePlan", err)
			}
		})
	}

	wrongIdentity := cloneRoutePlan(plan)
	wrongIdentity.NetworkContextID = "context:other"
	if err := ValidateRoutePlan(input, wrongIdentity); !errors.Is(err, ErrRankFence) {
		t.Fatalf("identity error = %v, want ErrRankFence", err)
	}
	reordered := cloneRoutePlan(plan)
	reordered.OrderedCandidates[0], reordered.OrderedCandidates[1] =
		reordered.OrderedCandidates[1], reordered.OrderedCandidates[0]
	reordered.Primary = reordered.OrderedCandidates[0]
	secondary := reordered.OrderedCandidates[1]
	reordered.Secondary = &secondary
	if err := ValidateRoutePlan(input, reordered); !errors.Is(err, ErrInvalidRoutePlan) {
		t.Fatalf("reordered error = %v, want ErrInvalidRoutePlan", err)
	}
	expired := cloneRoutePlan(plan)
	expired.ValidUntilUnixMS = input.NowUnixMS
	if err := ValidateRoutePlan(input, expired); !errors.Is(err, ErrInvalidRoutePlan) {
		t.Fatalf("expired error = %v, want ErrInvalidRoutePlan", err)
	}
	hash, err := RoutePlanSHA256(plan)
	if err != nil || !validSHA256(hash) {
		t.Fatalf("RoutePlan hash = %q, err=%v", hash, err)
	}
}

func TestPreparedRankContextClonesCanonicalInputs(t *testing.T) {
	graph, spec := rankFixture(t, "balanced", 102)
	originalPolicySHA, err := CanonicalPolicySHA256(spec)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := PrepareRankContext(graph, spec)
	if err != nil {
		t.Fatal(err)
	}
	clonedPolicySHA, err := CanonicalPolicySHA256(prepared.policy)
	if err != nil || clonedPolicySHA != originalPolicySHA {
		t.Fatalf("prepared policy canonical identity changed: got=%q want=%q err=%v", clonedPolicySHA, originalPolicySHA, err)
	}
	if err := validatePathGraph(prepared.graph); err != nil {
		t.Fatalf("prepared graph lost canonical empty collections: %v", err)
	}
	network := rankNetwork(t, graph, spec)
	graph.Roots[0].Path.Type = PathTypeNode
	spec.AllowedPaths[0].Name = "caller-mutated"
	input := RankInput{
		Flow:           FlowContext{MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "example.com"}},
		Health:         unknownRankHealth(network.OpaqueID),
		Network:        network,
		NowUnixMS:      2_000_000,
		PlanGeneration: 2,
		Prepared:       prepared,
	}
	plan, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Primary.Name == "caller-mutated" || plan.Primary.Type == PathTypeNode && plan.Primary.Name == "" {
		t.Fatalf("prepared input retained caller alias: %#v", plan.Primary)
	}
}

func TestRankValidatesDynamicHealthAndFlowInputs(t *testing.T) {
	graph, spec := rankFixture(t, "balanced", 103)
	network := rankNetwork(t, graph, spec)
	base := rankInput(graph, spec, network, unknownRankHealth(network.OpaqueID))

	allowed := findBoundPath(t, spec.AllowedPaths, PathTypeProxyGroup, "AUTO")
	restricted := base
	restricted.Flow.AllowedPaths = []BoundPathRef{allowed}
	plan, err := Rank(restricted)
	if err != nil || plan.Primary != allowed || plan.EligibleCandidateCount != 1 {
		t.Fatalf("flow allowed constraint plan=%#v err=%v", plan, err)
	}

	duplicateFlow := base
	duplicateFlow.Flow.AllowedPaths = []BoundPathRef{allowed, allowed}
	if _, err := Rank(duplicateFlow); !errors.Is(err, ErrInvalidRankInput) {
		t.Fatalf("duplicate flow error = %v", err)
	}

	path := spec.AllowedPaths[0]
	invalidHealthCases := []PathHealth{
		{Path: path, ContextID: network.OpaqueID, State: "invalid"},
		{Path: path, ContextID: network.OpaqueID, State: PathHealthHealthy, ThroughputEWMABPS: MaxHealthThroughputBPS + 1},
		{Path: path, ContextID: network.OpaqueID, State: PathHealthHealthy, ConnectLatencyP50MS: 2, ConnectLatencyP95MS: 1},
	}
	for index, health := range invalidHealthCases {
		input := base
		input.Health.Paths = []PathHealth{health}
		if _, err := Rank(input); !errors.Is(err, ErrInvalidRankInput) {
			t.Fatalf("invalid health %d error = %v", index, err)
		}
	}

	duplicateHealth := base
	value := healthyPath(9_000, 10, 20, 1_000)
	value.Path = path
	value.ContextID = network.OpaqueID
	duplicateHealth.Health.Paths = []PathHealth{value, value}
	if _, err := Rank(duplicateHealth); !errors.Is(err, ErrInvalidRankInput) {
		t.Fatalf("duplicate health error = %v", err)
	}

	zeroPrepared := base
	zeroPrepared.Prepared = PreparedRankContext{}
	if _, err := Rank(zeroPrepared); !errors.Is(err, ErrInvalidRankInput) {
		t.Fatalf("zero prepared error = %v", err)
	}
}

func cloneRoutePlan(value RoutePlan) RoutePlan {
	value.OrderedCandidates = append([]BoundPathRef(nil), value.OrderedCandidates...)
	if value.Secondary != nil {
		secondary := *value.Secondary
		value.Secondary = &secondary
	}
	return value
}
