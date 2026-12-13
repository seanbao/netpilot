package routing

import "testing"

func TestShortExplorationCannotDisplaceDownloadCollectionTrialOrComparison(t *testing.T) {
	for _, run := range []struct {
		name  string
		input RankInput
	}{
		{"collecting", collectionRankFixture(t)},
		{"trial-in-progress", transferTrialRankFixture(t)},
		{"verified-comparison", unimprovedTransferRankInput(t, "balanced")},
	} {
		t.Run(run.name, func(t *testing.T) {
			in := run.input
			original, err := Rank(in)
			if err != nil || len(original.OrderedCandidates) < 2 {
				t.Fatal(original, err)
			}
			other := original.OrderedCandidates[1]
			withOffer, err := rank(in, nil, nil, "", &other)
			if err != nil || withOffer.Primary != original.Primary || withOffer.ReasonCode != original.ReasonCode || withOffer.ReasonCode == RoutePlanReasonShortExploration {
				t.Fatal("short connection displaced the download plan", original, withOffer, err)
			}
		})
	}
}

func TestShortExplorationOnlyUsesEligibleCandidatesAndPreservesOrdinaryHedging(t *testing.T) {
	graph, policy := rankFixture(t, "latency_first", 493)
	profile := graph.ProfileIdentity
	ranker, err := PrepareScopedNativeTLSHelloRank(profile, graph.Generation, policy, []ScopedNativeRankCandidate{{Identity: "US", Direction: "proxy"}, {Identity: "HK", Direction: "proxy"}, {Identity: "DIRECT", Direction: "direct"}})
	if err != nil {
		t.Fatal(err)
	}
	input := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_005_000, Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "short.example"}}
	ordinary, err := ranker.Rank(input)
	if err != nil || ordinary.Plan.Secondary == nil {
		t.Fatal("missing ordinary hedge", ordinary, err)
	}
	// If the first-ranked actor repeatedly loses a TLS race, the natural
	// comparison must deliver a real request on it without another race.
	first := ordinary.OrderedCandidateIdentities[0]
	input.ShortExplorationIdentity = first
	onlyFirst, err := ranker.Rank(input)
	if err != nil || onlyFirst.OrderedCandidateIdentities[0] != first || onlyFirst.Plan.Secondary != nil || onlyFirst.Plan.ReasonCode != RoutePlanReasonShortExploration {
		t.Fatal("first-ranked but unmeasured actor did not receive its sole requested sample", onlyFirst, err)
	}
	other := ordinary.OrderedCandidateIdentities[1]
	input.ShortExplorationIdentity = other
	single, err := ranker.Rank(input)
	if err != nil || single.Plan.Secondary != nil || single.Plan.HedgeDelayMS != 0 || single.OrderedCandidateIdentities[0] != other || single.Plan.ReasonCode != RoutePlanReasonShortExploration {
		t.Fatal("expected one eligible ordinary first hop", single, err)
	}
	input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = input.NowUnixMS, input.ValidUntilUnixMS
	input.Health = []ScopedNativeRankHealth{{Identity: other, Health: PathHealth{ContextID: input.Network.OpaqueID, State: PathHealthUnhealthy, EvidenceCount: 4, ConsecutiveFailures: 2, CircuitOpenUntilUnixMS: input.ValidUntilUnixMS}}}
	failed, err := ranker.Rank(input)
	if err != nil || failed.OrderedCandidateIdentities[0] == other || failed.Plan.ReasonCode == RoutePlanReasonShortExploration {
		t.Fatal("failed candidate escaped filtering", failed, err)
	}
	input.ShortExplorationIdentity = "unlisted"
	if _, err := ranker.Rank(input); err == nil {
		t.Fatal("out-of-scope candidate accepted")
	}
}
