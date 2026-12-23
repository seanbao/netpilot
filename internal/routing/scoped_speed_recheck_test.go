package routing

import (
	"reflect"
	"slices"
	"testing"
)

func TestScopedNativeSpeedPriorRechecksConsistentPairWithoutAwardingWin(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 501)
	pool := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}, {Identity: "a", Direction: "proxy"},
		{Identity: "b", Direction: "proxy"}, {Identity: "c", Direction: "proxy"}}
	tls, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, pool)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, pool)
	if err != nil {
		t.Fatal(err)
	}
	rank := func(r *ScopedNativeRanker, in ScopedNativeRankInput) ScopedNativeRankResult {
		t.Helper()
		result, err := r.Rank(in)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	const now = int64(25 * 3_600_000)
	in := ScopedNativeRankInput{Network: rankNetwork(t, graph, policy), NowUnixMS: now, ValidUntilUnixMS: now + 5_000,
		ColdOriginalIdentity: "direct", ProfileFallbackProtocol: TargetTCP, BackupChallengers: []string{"a", "b", "c"}}
	pairs := func(winner, other string) []SpeedPriorPair {
		makePair := func(a, b uint64, observed int64) SpeedPriorPair {
			return SpeedPriorPair{Tier: SpeedPriorRegistrable,
				Winner:     SpeedPriorSide{tls.paths[winner], a << 20, a << 20},
				Other:      SpeedPriorSide{tls.paths[other], b << 20, b << 20},
				ObservedMS: observed, ExpiresMS: now + 60_000}
		}
		return []SpeedPriorPair{makePair(80, 30, now-10_000), makePair(20, 5, now-50_000)}
	}
	base := rank(tls, in)
	in.SpeedPriors = pairs("c", "direct")
	for _, tier := range []SpeedPriorTier{SpeedPriorRegistrable, SpeedPriorTarget} {
		for i := range in.SpeedPriors {
			in.SpeedPriors[i].Tier = tier
		}
		for range 2 {
			got := rank(tls, in)
			if got.Plan.Primary != tls.paths["direct"] || got.Plan.Secondary == nil || *got.Plan.Secondary != tls.paths["c"] ||
				got.Plan.ReasonCode != RoutePlanReasonOriginalPreferred || got.Plan.HedgeDelayMS != base.Plan.HedgeDelayMS ||
				got.StrongL1(now) || len(got.SpeedPriorPairs) != 2 || got.Plan.ValidUntilUnixMS != base.Plan.ValidUntilUnixMS {
				t.Fatalf("cold recheck changed primary, evidence or race: %v", got)
			}
			slices.Reverse(in.SpeedPriors)
		}
	}
	for label, change := range map[string]func(*ScopedNativeRankInput){
		"no MATCH":               func(x *ScopedNativeRankInput) { x.ProfileFallbackProtocol = "" },
		"outside challenger set": func(x *ScopedNativeRankInput) { x.BackupChallengers = []string{"a", "b"} },
		"same timestamp":         func(x *ScopedNativeRankInput) { x.SpeedPriors[0].ObservedMS = x.SpeedPriors[1].ObservedMS },
		"expires during plan":    func(x *ScopedNativeRankInput) { x.SpeedPriors[0].ExpiresMS = now + 1 },
		"old":                    func(x *ScopedNativeRankInput) { x.SpeedPriors[0].ObservedMS = now - 7*3_600_000 },
		"weak individual lead":   func(x *ScopedNativeRankInput) { x.SpeedPriors[1].Other.Upper = 19 << 20 },
		"opposite direction": func(x *ScopedNativeRankInput) {
			p := &x.SpeedPriors[1]
			p.Winner.Path, p.Other.Path = p.Other.Path, p.Winner.Path
		},
		"another winner": func(x *ScopedNativeRankInput) { x.SpeedPriors[1].Winner.Path = tls.paths["b"] },
		"other opponent": func(x *ScopedNativeRankInput) { x.SpeedPriors = pairs("c", "a") },
		"live target": func(x *ScopedNativeRankInput) {
			x.ColdOriginalIdentity = ""
			x.MatchKey = RouteMatchKey{"DOMAIN", "download.example"}
			x.HealthObservedAtUnixMS = now - 1
			h := healthyPath(9800, 100, 110, 1_000_000)
			h.ContextID, h.LastObservedUnixMS = x.Network.OpaqueID, now-1
			x.Health = []ScopedNativeRankHealth{{"direct", h}}
		},
	} {
		t.Run(label, func(t *testing.T) {
			x := in
			x.SpeedPriors = slices.Clone(in.SpeedPriors)
			change(&x)
			got := rank(tls, x)
			x.SpeedPriors = nil
			if want := rank(tls, x); !reflect.DeepEqual(got, want) {
				t.Fatalf("unexpected history effect: %v, want %v", got, want)
			}
		})
	}
	in.ProfileFallbackProtocol, in.BackupChallengers = TargetUDP, []string{"a"}
	in.SpeedPriors = nil
	last := rank(serial, in).OrderedCandidateIdentities[3]
	in.SpeedPriors = pairs(last, "direct")
	if got := rank(serial, in); !slices.Equal(got.OrderedCandidateIdentities[:3], []string{"direct", "a", last}) || got.Plan.Secondary != nil {
		t.Fatal("lost selected group member or acquired a second socket", got)
	}
	in.ProfileFallbackProtocol, in.BackupChallengers, in.ColdOriginalIdentity = TargetTCP, nil, "a"
	in.OriginalGroup = []string{"a", "b", "c"}
	in.SpeedPriors = pairs("direct", "a")
	if got := rank(serial, in); !slices.Equal(got.OrderedCandidateIdentities[:2], []string{"a", "direct"}) || got.Plan.Secondary != nil {
		t.Fatal("serial recheck changed primary or missed tied direct backup", got)
	}
	in.SpeedPriors = nil
	other := rank(tls, in).OrderedCandidateIdentities[3]
	in.SpeedPriors = pairs(other, "a")
	if got := rank(tls, in); !slices.Equal(got.OrderedCandidateIdentities[:3], []string{"a", "direct", other}) {
		t.Fatal("cold backup displaced direct race", got)
	}
}

func TestScopedNativeSpeedPriorComparesOnlyReliableRelativeLeads(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 601)
	pool := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}, {Identity: "a", Direction: "proxy"}, {Identity: "b", Direction: "proxy"}}
	r, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, pool)
	if err != nil {
		t.Fatal(err)
	}
	const now int64 = 25 * 3_600_000
	in := ScopedNativeRankInput{Network: rankNetwork(t, graph, policy), NowUnixMS: now, ValidUntilUnixMS: now + 5000, ColdOriginalIdentity: "direct", ProfileFallbackProtocol: TargetTCP, BackupChallengers: []string{"a", "b"}}
	rank := func(input ScopedNativeRankInput) ScopedNativeRankResult {
		t.Helper()
		got, err := r.Rank(input)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	base := rank(in)
	if !slices.Equal(base.OrderedCandidateIdentities, []string{"direct", "a", "b"}) {
		t.Fatal("missing natural control order", base)
	}
	pair := func(id string, fast, slow uint64, stamp int64) SpeedPriorPair {
		return SpeedPriorPair{SpeedPriorRegistrable, SpeedPriorSide{r.paths[id], fast, fast}, SpeedPriorSide{r.paths["direct"], slow, slow}, stamp, now + 30000}
	}
	// Both routes beat the original twice. B's weakest improvement is
	// still larger than A's best even though A has the fastest single file.
	in.SpeedPriors = []SpeedPriorPair{pair("a", 800, 400, now-1000), pair("a", 40, 20, now-2000), pair("b", 400, 100, now-3000), pair("b", 90, 20, now-4000)}
	for _, tier := range []SpeedPriorTier{SpeedPriorTarget, SpeedPriorCNAME, SpeedPriorRegistrable} {
		for i := range in.SpeedPriors {
			in.SpeedPriors[i].Tier = tier
		}
		for range 2 {
			got := rank(in)
			if !slices.Equal(got.OrderedCandidateIdentities, []string{"direct", "b", "a"}) || got.Plan.Primary != base.Plan.Primary || got.Plan.Secondary == nil || *got.Plan.Secondary != r.paths["b"] || got.StrongL1(now) || got.Plan.ValidUntilUnixMS != base.Plan.ValidUntilUnixMS || len(got.SpeedPriorPairs) != 4 {
				t.Fatalf("wrong trial order or new authority: %+v", got)
			}
			slices.Reverse(in.SpeedPriors)
		}
	}
	for name, change := range map[string]func(*ScopedNativeRankInput){
		"unconfirmed member": func(x *ScopedNativeRankInput) { x.SpeedPriors = x.SpeedPriors[:3] },
		"single round":       func(x *ScopedNativeRankInput) { x.SpeedPriors[2].ObservedMS = x.SpeedPriors[3].ObservedMS },
		"overlap":            func(x *ScopedNativeRankInput) { x.SpeedPriors[0].Winner.Upper = 1650 },
		"out of scope":       func(x *ScopedNativeRankInput) { x.BackupChallengers = []string{"a"} },
		"unrelated exit": func(x *ScopedNativeRankInput) {
			for i := range x.SpeedPriors {
				x.SpeedPriors[i].Tier = SpeedPriorExit
			}
		},
		"contradiction": func(x *ScopedNativeRankInput) {
			x.SpeedPriors[3].Winner.Path, x.SpeedPriors[3].Other.Path = r.paths["direct"], r.paths["b"]
		},
		"not a clear win": func(x *ScopedNativeRankInput) { x.SpeedPriors[0].Other.Upper = 730 },
	} {
		t.Run(name, func(t *testing.T) {
			x := in
			x.SpeedPriors = slices.Clone(in.SpeedPriors)
			change(&x)
			got := rank(x)
			x.SpeedPriors = nil
			if !reflect.DeepEqual(got, rank(x)) {
				t.Fatalf("ambiguous evidence moved plan %+v", got)
			}
		})
	}
}
