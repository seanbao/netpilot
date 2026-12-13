package routing

import (
	"slices"
	"testing"
)

func TestScopedArchivedTransferCannotBypassAnUnmeasuredHigherScoringPath(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 692)
	paths := []ScopedNativeRankCandidate{
		{Identity: "measured-direct", Direction: "direct"},
		{Identity: "other-proxy", Direction: "proxy"},
		{Identity: "baseline", Direction: "proxy"},
		{Identity: "challenger", Direction: "proxy"},
	}
	ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, paths)
	if err != nil {
		t.Fatal(err)
	}
	const now int64 = 1_000_000
	input := ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 1000,
		Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "download.example"}, HealthObservedAtUnixMS: now - 1}
	for i, latency := range []uint32{2, 20, 120, 160} {
		row := healthyPath(9000, latency, latency, 0)
		row.ContextID, row.LastObservedUnixMS = input.Network.OpaqueID, now-1
		input.Health = append(input.Health, ScopedNativeRankHealth{Identity: paths[i].Identity, Health: row})
	}
	ordinary, err := ranker.Rank(input)
	if err != nil || len(ordinary.OrderedCandidateIdentities) != len(paths) ||
		!slices.Equal(ordinary.OrderedCandidateIdentities[:2], []string{"measured-direct", "other-proxy"}) {
		t.Fatal("independent ordinary scores must place both paths ahead of the measured pair", ordinary, err)
	}
	for _, winner := range []string{"baseline", "challenger"} {
		t.Run(winner, func(t *testing.T) {
			base := TargetTransferComparison{MatchKey: input.MatchKey, Baseline: ranker.paths["baseline"], Candidate: ranker.paths["challenger"], RetentionBaseline: ranker.paths["baseline"],
				BaselineLowerBPS: 8_000_000, BaselineUpperBPS: 8_100_000, CandidateLowerBPS: 1_000_000, CandidateUpperBPS: 1_100_000,
				BaselineSamples: 3, CandidateSamples: 3, ObservedAtUnixMS: now - 1, ValidUntilUnixMS: now + 900, RequestedDestinationRelation: TransferSameRequestedDestination}
			if winner == "challenger" {
				base.BaselineLowerBPS, base.CandidateLowerBPS = base.CandidateLowerBPS, base.BaselineLowerBPS
				base.BaselineUpperBPS, base.CandidateUpperBPS = base.CandidateUpperBPS, base.BaselineUpperBPS
			}
			base.ArchivedBounds[0] = TransferArchivedBound{Path: ranker.paths["measured-direct"], UpperBPS: 1_100_000,
				ValidUntilUnixMS: now + 600, RequestedDestinationRelation: TransferSameRequestedDestination}
			for _, tc := range []struct {
				name        string
				secondUpper uint64
				validForMS  int64
				promotes    bool
			}{{"unmeasured_second", 0, 0, false}, {"unproved_rate_advantage_on_second", 7_900_000, 500, false},
				{"second_measurement_expired", 1_050_000, 0, false}, {"both_independently_slower", 1_050_000, 500, true}} {
				t.Run(tc.name, func(t *testing.T) {
					comparison := base
					if tc.secondUpper > 0 {
						comparison.ArchivedBounds[1] = TransferArchivedBound{Path: ranker.paths["other-proxy"], UpperBPS: tc.secondUpper,
							ValidUntilUnixMS: now + tc.validForMS, RequestedDestinationRelation: TransferSameRequestedDestination}
					}
					query := input
					query.TransferComparison = &comparison
					got, err := ranker.Rank(query)
					if err != nil || len(got.OrderedCandidateIdentities) != len(paths) {
						t.Fatal("legal historical bounds broke scoped ranking", err)
					}
					selected := got.OrderedCandidateIdentities[0]
					if tc.promotes && selected != winner || !tc.promotes && (selected == "baseline" || selected == "challenger") {
						t.Fatalf("winner=%s selected=%s second bound=%d", winner, selected, tc.secondUpper)
					}
					if tc.promotes && got.Plan.ValidUntilUnixMS > now+tc.validForMS {
						t.Fatal("issued selection outlives the archived measurement needed to displace the second path")
					}
					if tc.promotes {
						query.Health = slices.Clone(input.Health)
						for i := range query.Health {
							if query.Health[i].Identity == winner {
								query.Health[i].Health.CircuitOpenUntilUnixMS = now + 600
							}
						}
						blocked, err := ranker.Rank(query)
						if err != nil || blocked.OrderedCandidateIdentities[0] == winner {
							t.Fatal("archive overrode the measured winner's open circuit", err)
						}
						query.Health = input.Health
						foreign := comparison.Candidate
						foreign.Name = "outside-the-reviewed-group"
						comparison.Candidate = foreign
						if _, err := ranker.Rank(query); err == nil {
							t.Fatal("archived measurements bypassed the authorized graph")
						}
					}
				})
			}
		})
	}
}
