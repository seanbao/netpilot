package routing

import "testing"

func TestScopedTransferSinglePeakCannotMaskConsistentlyBetterChallenger(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 693)
	paths := []ScopedNativeRankCandidate{{Identity: "original", Direction: "proxy"}, {Identity: "challenger", Direction: "proxy"}, {Identity: "third", Direction: "direct"}}
	ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	const now = 1_000_000
	input := ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 1000, Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "download.example"}, HealthObservedAtUnixMS: now - 1}
	for i, latency := range []uint32{20, 120, 250} {
		row := healthyPath(9000, latency, latency, 0)
		row.ContextID, row.LastObservedUnixMS = input.Network.OpaqueID, now-1
		input.Health = append(input.Health, ScopedNativeRankHealth{Identity: paths[i].Identity, Health: row})
	}
	// Three measured windows per connection, three independent connections per route.
	base := TargetTransferComparison{MatchKey: input.MatchKey, Baseline: ranker.paths["original"], Candidate: ranker.paths["challenger"], RetentionBaseline: ranker.paths["original"],
		BaselineLowerBPS: 884773, BaselineMedianBPS: 2617000, BaselineUpperBPS: 9364000,
		CandidateLowerBPS: 4032000, CandidateMedianBPS: 5568000, CandidateUpperBPS: 5920000,
		BaselineSamples: 3, CandidateSamples: 3, ObservedAtUnixMS: now - 5, ValidUntilUnixMS: now + 800, TypicalRatesUntilUnixMS: now + 400, RequestedDestinationRelation: TransferOriginUnobserved}
	for _, tc := range []struct {
		name   string
		change func(*TargetTransferComparison)
		want   RoutePlanReasonCode
	}{
		{"one_fast_outlier", func(*TargetTransferComparison) {}, RoutePlanReasonTransferConsistency},
		{"no_current_medians", func(c *TargetTransferComparison) { c.TypicalRatesUntilUnixMS = now }, RoutePlanReasonTransferBaselineRetained},
		{"one_slow_trial", func(c *TargetTransferComparison) { c.CandidateLowerBPS = 2500000 }, RoutePlanReasonTransferBaselineRetained},
		{"small_margin", func(c *TargetTransferComparison) { c.CandidateMedianBPS = 4100000 }, RoutePlanReasonTransferBaselineRetained},
		{"missing_median", func(c *TargetTransferComparison) { c.BaselineMedianBPS = 0 }, RoutePlanReasonTransferBaselineRetained},
		{"invalid_median", func(c *TargetTransferComparison) { c.CandidateMedianBPS = 6000000 }, RoutePlanReasonTransferBaselineRetained},
		{"one_fast_trial", func(c *TargetTransferComparison) { c.CandidateLowerBPS = 1900000; c.CandidateMedianBPS = 2300000 }, RoutePlanReasonTransferBaselineRetained},
		{"strict_separation", func(c *TargetTransferComparison) { c.BaselineMedianBPS = 1000000; c.BaselineUpperBPS = 1200000 }, RoutePlanReasonTargetTransfer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			tc.change(&c)
			q := input
			q.TransferComparison = &c
			r, err := ranker.Rank(q)
			want := c.Baseline
			if tc.want != RoutePlanReasonTransferBaselineRetained {
				want = c.Candidate
			}
			if err != nil || r.Plan.Primary != want || r.Plan.ReasonCode != tc.want {
				t.Fatalf("primary=%v reason=%q err=%v", r.OrderedCandidateIdentities, r.Plan.ReasonCode, err)
			}
			if tc.want == RoutePlanReasonTransferConsistency && (r.Plan.ValidUntilUnixMS > c.TypicalRatesUntilUnixMS || r.Plan.Secondary != nil || r.strongExactUntil != 0) {
				t.Fatal("typical rates exceeded lifetime or claimed strict separation")
			}
		})
	}
	input.TransferComparison = &base
	input.Health[1].Health.CircuitOpenUntilUnixMS = now + 1000
	got, err := ranker.Rank(input)
	if err != nil || got.Plan.Primary == base.Candidate {
		t.Fatal("open circuit was not respected", err)
	}
}

func TestScopedTransferConsistencySurvivesOnlyTheSameWinningPair(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 694)
	paths := []ScopedNativeRankCandidate{{Identity: "peak", Direction: "proxy"}, {Identity: "consistent", Direction: "proxy"}, {Identity: "slow", Direction: "proxy"}, {Identity: "next", Direction: "direct"}}
	ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	const now = 1_000_000
	in := ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 1000, Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "download.example"}, HealthObservedAtUnixMS: now - 1}
	for i, latency := range []uint32{2, 100, 140, 180} {
		row := healthyPath(9000, latency, latency, 0)
		row.ContextID, row.LastObservedUnixMS = in.Network.OpaqueID, now-1
		in.Health = append(in.Health, ScopedNativeRankHealth{Identity: paths[i].Identity, Health: row})
	}
	c := TargetTransferComparison{MatchKey: in.MatchKey, Baseline: ranker.paths["consistent"], Candidate: ranker.paths["slow"], RetentionBaseline: ranker.paths["consistent"],
		BaselineLowerBPS: 4032000, BaselineMedianBPS: 5568000, BaselineUpperBPS: 5920000, CandidateLowerBPS: 65000, CandidateMedianBPS: 90000, CandidateUpperBPS: 128000,
		BaselineSamples: 3, CandidateSamples: 3, ObservedAtUnixMS: now - 5, ValidUntilUnixMS: now + 900, TypicalRatesUntilUnixMS: now + 850, RequestedDestinationRelation: TransferOriginUnobserved}
	archive := TransferArchivedBound{Path: ranker.paths["peak"], UpperBPS: 9364000, ValidUntilUnixMS: now + 800, RequestedDestinationRelation: TransferOriginUnobserved,
		PriorBaselineMedianBPS: 2617000, PriorPairUntilUnixMS: now + 300, PriorPairRelation: TransferOriginUnobserved}
	for _, tc := range []struct {
		name   string
		change func(*TransferArchivedBound)
		want   string
	}{
		{"same_evidence", func(*TransferArchivedBound) {}, "consistent"},
		{"expired", func(a *TransferArchivedBound) { a.PriorPairUntilUnixMS = now }, "peak"},
		{"different_round", func(a *TransferArchivedBound) { a.PriorBaselineMedianBPS = 0 }, "peak"},
		{"unrelated", func(a *TransferArchivedBound) { a.Path = ranker.paths["next"] }, "peak"},
		{"not_significant", func(a *TransferArchivedBound) { a.PriorBaselineMedianBPS = 5100000 }, "peak"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c.ArchivedBounds[0] = archive
			tc.change(&c.ArchivedBounds[0])
			in.TransferComparison = &c
			r, err := ranker.Rank(in)
			if err != nil || r.OrderedCandidateIdentities[0] != tc.want {
				t.Fatal("wrong incumbent", r.OrderedCandidateIdentities, err)
			}
			if tc.want == "consistent" && (r.Plan.ReasonCode != RoutePlanReasonTransferConsistency || r.Plan.ValidUntilUnixMS > archive.PriorPairUntilUnixMS || r.Plan.Secondary != nil || r.strongExactUntil != 0) {
				t.Fatal("previous pair extended or overstated", r)
			}
		})
	}
}
