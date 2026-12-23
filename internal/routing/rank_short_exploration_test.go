package routing

import (
	"slices"
	"testing"
)

func TestShortQuietTrialOrdersOnlyAdmittedSerialFallbacks(t *testing.T) {
	graph, policy := rankFixture(t, "latency_first", 493)
	r, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, []ScopedNativeRankCandidate{
		{Identity: "A", Direction: "proxy"}, {Identity: "B", Direction: "proxy"}, {Identity: "C", Direction: "proxy"}, {Identity: "D", Direction: "direct"},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_005_000, Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "waiting.example"},
		ProfileFallbackProtocol: TargetTCP, ShortExplorationIdentity: "B", QuietFallbackLast: []string{"D", "A"}}
	got, err := r.Rank(in)
	if err != nil || got.Plan.ReasonCode != RoutePlanReasonShortExploration || len(got.OrderedCandidateIdentities) != 4 ||
		!slices.Equal(got.OrderedCandidateIdentities[:2], []string{"B", "C"}) || got.Plan.Secondary != nil {
		t.Fatal("untried member must be the serial fallback", got, err)
	}
	in.HealthObservedAtUnixMS, in.HealthValidUntilUnixMS = in.NowUnixMS, in.ValidUntilUnixMS
	in.Health = []ScopedNativeRankHealth{{Identity: "C", Health: PathHealth{ContextID: in.Network.OpaqueID, State: PathHealthUnhealthy, EvidenceCount: 4, ConsecutiveFailures: 2, CircuitOpenUntilUnixMS: in.ValidUntilUnixMS}}}
	filtered, err := r.Rank(in)
	if err != nil || len(filtered.OrderedCandidateIdentities) < 2 || filtered.OrderedCandidateIdentities[0] != "B" || slices.Contains(filtered.OrderedCandidateIdentities, "C") {
		t.Fatal("unavailable member was revived", filtered, err)
	}
	for _, last := range [][]string{{"A"}, {"D", "D"}, {"D", "A", "A"}, {"D", "B"}, {"D", "other"}} {
		bad := in
		bad.QuietFallbackLast = last
		if _, err := r.Rank(bad); err == nil {
			t.Fatal("accepted invalid quiet paths", last)
		}
	}
	for _, change := range []func(*ScopedNativeRankInput){
		func(q *ScopedNativeRankInput) { q.ProfileFallbackProtocol = TargetUDP },
		func(q *ScopedNativeRankInput) { q.ShortExplorationIdentity = "" },
		func(q *ScopedNativeRankInput) { q.ShortExplorationSource = "A" },
		func(q *ScopedNativeRankInput) { q.PostHelloAgainst = "A" },
	} {
		bad := in
		change(&bad)
		if _, err := r.Rank(bad); err == nil {
			t.Fatal("a different lane admitted quiet fallback hints")
		}
	}
}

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
			withOffer, err := rank(in, nil, scopedRankOptions{short: &scopedShortPath{path: other}})
			if err != nil || withOffer.Primary != original.Primary || withOffer.ReasonCode != original.ReasonCode || withOffer.ReasonCode == RoutePlanReasonShortExploration {
				t.Fatal("short connection displaced the download plan", original, withOffer, err)
			}
			held, err := rank(in, nil, scopedRankOptions{protocol: TargetTCP, short: &scopedShortPath{path: other, against: &original.Primary}})
			if err != nil || held.Primary != original.Primary || held.ReasonCode != original.ReasonCode {
				t.Fatal("post-handshake preference displaced the download plan", original, held, err)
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

func TestShortComparisonSeparatesHistoryAndCurrentEvidence(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 520)
	ranker, err := PrepareScopedNativeTLSHelloRank(graph.ProfileIdentity, graph.Generation, policy, []ScopedNativeRankCandidate{
		{Identity: "via", Direction: "proxy"}, {Identity: "other", Direction: "proxy"}, {Identity: "DIRECT", Direction: "direct"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const hour = int64(3600000)
	const now = 25 * hour
	for _, v := range []struct {
		tier     SpeedPriorTier
		age      int64
		protects bool
	}{
		{SpeedPriorTarget, 1, true}, {SpeedPriorTarget, 6*hour - 1, true}, {SpeedPriorTarget, 6 * hour, false}, {SpeedPriorTarget, 17 * hour, false},
		{SpeedPriorCNAME, 1, false}, {SpeedPriorRegistrable, 1, false}, {SpeedPriorPrefix, 1, false}, {SpeedPriorExit, 1, false},
	} {
		pair := SpeedPriorPair{Tier: v.tier, Winner: SpeedPriorSide{ranker.paths["via"], 5_000_000, 6_000_000},
			Other: SpeedPriorSide{ranker.paths["DIRECT"], 900_000, 1_000_000}, ObservedMS: now - v.age, ExpiresMS: now + 1000}
		input := ScopedNativeRankInput{Network: rankNetwork(t, graph, policy), NowUnixMS: now, ValidUntilUnixMS: now + 1000,
			MatchKey: RouteMatchKey{Kind: "MATCH"}, SpeedPriors: []SpeedPriorPair{pair}}
		ordinary, err := ranker.Rank(input)
		if err != nil || len(ordinary.SpeedPriorPairs) != 1 || ordinary.Plan.Primary != pair.Winner.Path {
			t.Fatal("missing control prior", v, err)
		}
		input.ShortExplorationIdentity = "DIRECT"
		measurement, err := ranker.Rank(input)
		if err != nil || len(measurement.SpeedPriorPairs) != 1 {
			t.Fatal("lost history", v, err)
		}
		if v.protects {
			if measurement.Plan.Primary != pair.Winner.Path || measurement.Plan.ReasonCode == RoutePlanReasonShortExploration || !measurement.StrongL1(now) {
				t.Fatal("lost exact protection", v)
			}
		} else if measurement.Plan.Primary != pair.Other.Path || measurement.Plan.ReasonCode != RoutePlanReasonShortExploration || measurement.Plan.Secondary != nil {
			t.Error("weak or aged history vetoed measurement", v)
		}
	}
}

func TestMeasuredFirstTrialBreaksOnlyItsOwnTie(t *testing.T) {
	for _, mode := range []string{"balanced", "latency_first", "manual_order", "sticky", "bandwidth_first"} {
		t.Run(mode, func(t *testing.T) {
			graph, policy := rankFixture(t, mode, 525)
			ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, []ScopedNativeRankCandidate{
				{Identity: "relay", Direction: "proxy"}, {Identity: "other", Direction: "proxy"}, {Identity: "plain", Direction: "direct"},
			})
			if err != nil {
				t.Fatal(err)
			}
			n := rankNetwork(t, graph, policy)
			equal := healthyPath(8500, 0, 0, 0)
			equal.ContextID, equal.LastObservedUnixMS = n.OpaqueID, 2000
			for _, ids := range [][2]string{{"plain", "relay"}, {"relay", "plain"}} {
				in := ScopedNativeRankInput{Network: n, NowUnixMS: 2001, ValidUntilUnixMS: 8000, HealthObservedAtUnixMS: 2000, HealthValidUntilUnixMS: 7100,
					MatchKey: RouteMatchKey{Kind: "MATCH"}, ProfileFallbackProtocol: TargetTCP, FirstTrialWinner: ids[0], FirstTrialAgainst: ids[1],
					Health: []ScopedNativeRankHealth{{Identity: ids[0], Health: equal}, {Identity: ids[1], Health: equal}}}
				got, err := ranker.Rank(in)
				if !policy.PrefersInteraction() {
					if err != ErrRankFence {
						t.Fatal("policy should not permit a short trial tie", err)
					}
					continue
				}
				if err != nil || got.Plan.ReasonCode != RoutePlanReasonPreferenceTieBreak || got.OrderedCandidateIdentities[0] != ids[0] {
					t.Fatalf("lost measured tie %v, got %v, %v", ids, got.OrderedCandidateIdentities, err)
				}
				for _, phase := range []string{"one dial", "two dials", "response", "proxy setup"} {
					challenge := in
					challenge.Health = slices.Clone(in.Health)
					winner, against := &challenge.Health[0].Health, &challenge.Health[1].Health
					against.ConnectLatencyP50MS, against.ConnectLatencyP95MS = 1, 1
					want := ids[0]
					switch phase {
					case "two dials":
						winner.ConnectLatencyP50MS, winner.ConnectLatencyP95MS = 160, 180
						want = ids[1]
					case "response":
						against.ResponseStartSampleCount, against.ResponseStartWaitingP50MS = 3, 90
						winner.ResponseStartSampleCount, winner.ResponseStartWaitingP50MS = 3, 800
						want = ids[1]
					case "proxy setup":
						if ids[1] != "relay" {
							continue
						}
						against.ConnectLatencyP50MS, against.ConnectLatencyP95MS = 0, 0
						against.ProxySetupSampleCount, against.ProxySetupLatencyP50MS = 3, 30
					}
					decision, err := ranker.Rank(challenge)
					if err != nil || decision.OrderedCandidateIdentities[0] != want {
						t.Fatalf("%s with %v selected %v, want %s (%v)", phase, ids, decision.OrderedCandidateIdentities, want, err)
					}
				}
				in.Health[0].Health.AvailabilityConfidenceBPS = 7100
				got, err = ranker.Rank(in)
				if err != nil || got.OrderedCandidateIdentities[0] != ids[1] {
					t.Fatal("overruled superior availability", got.OrderedCandidateIdentities, err)
				}
				in.Health[0].Health = equal
				third := equal
				third.AvailabilityConfidenceBPS = 9900
				in.Health = append(in.Health, ScopedNativeRankHealth{Identity: "other", Health: third})
				got, err = ranker.Rank(in)
				if err != nil || got.OrderedCandidateIdentities[0] != "other" {
					t.Fatal("displaced a better third member", err)
				}
				in.Health = in.Health[:2]
				for _, change := range []func(*ScopedNativeRankInput){
					func(v *ScopedNativeRankInput) { v.FirstTrialAgainst = "missing" },
					func(v *ScopedNativeRankInput) { v.FirstTrialAgainst = v.FirstTrialWinner },
					func(v *ScopedNativeRankInput) { v.FirstTrialWinner = "" },
					func(v *ScopedNativeRankInput) { v.ProfileFallbackProtocol = TargetUDP },
					func(v *ScopedNativeRankInput) { v.ShortExplorationIdentity = v.FirstTrialWinner },
				} {
					v := in
					change(&v)
					if _, err := ranker.Rank(v); err != ErrRankFence {
						t.Fatal("invalid comparison admitted", err)
					}
				}
			}
		})
	}
}

func TestScopedRankPreservesManualDirectionTieBreak(t *testing.T) {
	graph, spec := rankFixture(t, "manual_order", 521)
	requests := []ScopedNativeRankCandidate{{Identity: "node", Direction: "proxy"}, {Identity: "plain", Direction: "direct"}}
	for _, first := range []string{"plain", "node"} {
		policy := spec
		policy.PreferenceOrder = append([]BoundPathRef(nil), spec.PreferenceOrder...)
		if first == "node" {
			policy.PreferenceOrder[0], policy.PreferenceOrder[1] = policy.PreferenceOrder[1], policy.PreferenceOrder[0]
		}
		ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, requests)
		if err != nil {
			t.Fatal(err)
		}
		netw := rankNetwork(t, graph, policy)
		good := healthyPath(9900, 40, 50, 1_000_000)
		good.ContextID, good.LastObservedUnixMS = netw.OpaqueID, 2000
		in := ScopedNativeRankInput{Network: netw, NowUnixMS: 2001, ValidUntilUnixMS: 8000, HealthObservedAtUnixMS: 2000, HealthValidUntilUnixMS: 7100,
			MatchKey: RouteMatchKey{Kind: "MATCH"}, Health: []ScopedNativeRankHealth{{Identity: "node", Health: good}, {Identity: "plain", Health: good}}}
		plan, err := ranker.Rank(in)
		if err != nil || plan.Plan.ReasonCode != RoutePlanReasonPreferenceTieBreak || plan.OrderedCandidateIdentities[0] != first {
			t.Errorf("lost tie preference %s: %v %v", first, plan.OrderedCandidateIdentities, err)
		}
		in.ProfileFallbackProtocol, in.UDPOriginalIdentity = TargetUDP, plan.OrderedCandidateIdentities[1]
		udp, err := ranker.Rank(in)
		if err != nil || udp.OrderedCandidateIdentities[0] != first {
			t.Fatal("manual order lost to UDP default", first, udp, err)
		}
		in.ProfileFallbackProtocol, in.UDPOriginalIdentity = "", ""
		in.Health = nil
		in.HealthObservedAtUnixMS = 0
		in.HealthValidUntilUnixMS = 0
		in.ColdOriginalIdentity = "node"
		cold, err := ranker.Rank(in)
		if err != nil || cold.OrderedCandidateIdentities[0] != "node" {
			t.Fatal("unmeasured preference displaced configured original", err)
		}
	}
}

func TestPostHelloReplyRequiresTheExactEligiblePair(t *testing.T) {
	g, policy := rankFixture(t, "latency_first", 494)
	r, err := PrepareScopedNativeTLSHelloRank(g.ProfileIdentity, g.Generation, policy, []ScopedNativeRankCandidate{
		{Identity: "A", Direction: "proxy"}, {Identity: "B", Direction: "proxy"}, {Identity: "D", Direction: "direct"}})
	if err != nil {
		t.Fatal(err)
	}
	in := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_005_000, Network: rankNetwork(t, g, policy), MatchKey: RouteMatchKey{Kind: "MATCH"}, ProfileFallbackProtocol: TargetTCP}
	normal, err := r.Rank(in)
	if err != nil || len(normal.OrderedCandidateIdentities) != 3 {
		t.Fatal(normal, err)
	}
	first, other, third := normal.OrderedCandidateIdentities[0], normal.OrderedCandidateIdentities[1], normal.OrderedCandidateIdentities[2]
	in.PostHelloAgainst = first
	if _, err = r.Rank(in); err == nil {
		t.Fatal("missing proven reply")
	}
	in.ShortExplorationIdentity = other
	favored, err := r.Rank(in)
	if err != nil || favored.OrderedCandidateIdentities[0] != other || favored.Plan.ReasonCode != RoutePlanReasonPostHelloReply || favored.Plan.Secondary != nil || favored.Plan.HedgeDelayMS != 0 {
		t.Fatal(favored, err)
	}
	in.PostHelloAgainst = third
	neither, err := r.Rank(in)
	if err != nil || neither.OrderedCandidateIdentities[0] != first || neither.Plan.ReasonCode == RoutePlanReasonPostHelloReply {
		t.Fatal("unrelated winner displaced", neither, err)
	}
	for _, invalid := range []string{"unknown", other} {
		in.PostHelloAgainst = invalid
		if _, err := r.Rank(in); err == nil {
			t.Fatal("unbound or same-path replacement")
		}
	}
	in.PostHelloAgainst = first
	in.ProfileFallbackProtocol = TargetUDP
	if _, err := r.Rank(in); err == nil {
		t.Fatal("post-TLS evidence used for UDP")
	}
	in.ProfileFallbackProtocol = TargetTCP
	in.HealthObservedAtUnixMS, in.HealthValidUntilUnixMS = in.NowUnixMS, in.ValidUntilUnixMS
	in.Health = []ScopedNativeRankHealth{{Identity: other, Health: PathHealth{ContextID: in.Network.OpaqueID, State: PathHealthUnhealthy, EvidenceCount: 4, ConsecutiveFailures: 2, CircuitOpenUntilUnixMS: in.ValidUntilUnixMS}}}
	failed, err := r.Rank(in)
	if err != nil || failed.OrderedCandidateIdentities[0] == other || failed.Plan.ReasonCode == RoutePlanReasonPostHelloReply {
		t.Fatal("restored an unhealthy path", failed, err)
	}
}

func TestScopedWarmUDPTieIsNotADirectionPreference(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 527)
	r, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, []ScopedNativeRankCandidate{
		{Identity: "node", Direction: "proxy"}, {Identity: "plain", Direction: "direct"},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := ScopedNativeRankInput{NowUnixMS: 1000000, ValidUntilUnixMS: 1001800, Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "MATCH"},
		ProfileFallbackProtocol: TargetUDP, UDPOriginalIdentity: "node", HealthObservedAtUnixMS: 999999, HealthValidUntilUnixMS: 1000900}
	h := healthyPath(8500, 0, 0, 0)
	h.ContextID, h.LastObservedUnixMS, h.EvidenceCount = in.Network.OpaqueID, in.HealthObservedAtUnixMS, 3
	in.Health = []ScopedNativeRankHealth{{"node", h}, {"plain", h}}
	in.Health[1].Health.EvidenceCount = 1
	want := func(who string, reason RoutePlanReasonCode) RoutePlan {
		t.Helper()
		res, err := r.Rank(in)
		if err != nil || res.OrderedCandidateIdentities[0] != who || res.Plan.Secondary != nil || res.Plan.ValidUntilUnixMS != in.HealthValidUntilUnixMS ||
			reason != "" && res.Plan.ReasonCode != reason {
			t.Fatalf("want %s %s, got %v %v %v", who, reason, res.OrderedCandidateIdentities, res.Plan.ReasonCode, err)
		}
		return res.Plan
	}
	// One trial can show availability but cannot select its own continuation.
	want("node", RoutePlanReasonPreferenceTieBreak)
	in.ShortExplorationIdentity = "plain"
	want("plain", RoutePlanReasonShortExploration)
	in.ShortExplorationIdentity = ""
	in.UDPOriginalIdentity = "plain"
	prior := want("plain", RoutePlanReasonPreferenceTieBreak)
	in.UDPOriginalIdentity = "node"
	in.PreviousRoutePlan = &prior
	want("plain", "")
	in.PreviousRoutePlan = nil
	want("node", RoutePlanReasonPreferenceTieBreak)
	// A properly measured advantage wins in both directions.
	for i, id := range []string{"node", "plain"} {
		in.UDPOriginalIdentity = in.Health[1-i].Identity
		for k := range in.Health {
			h := &in.Health[k].Health
			h.ResponseStartSampleCount, h.EvidenceCount, h.ResponseStartWaitingP50MS = 3, 3, 450
		}
		in.Health[i].Health.ResponseStartWaitingP50MS = 35
		want(id, RoutePlanReasonWeightedScore)
	}
	in.Health[0].Health, in.Health[1].Health = h, h
	in.Health[0].Health.State, in.Health[0].Health.ConsecutiveFailures = PathHealthDegraded, 1
	want("plain", "")
	in.Health[0].Health.State = PathHealthUnhealthy
	want("plain", "")
	in.Health[0].Health = h
	for _, bad := range []struct {
		proto TargetProtocol
		id    string
	}{{TargetTCP, "node"}, {"", "node"}, {TargetUDP, "missing"}} {
		in.ProfileFallbackProtocol, in.UDPOriginalIdentity = bad.proto, bad.id
		if _, err := r.Rank(in); err == nil {
			t.Fatalf("accepted invalid hint %+v", bad)
		}
	}
}

func TestScopedShortSourceOnlyNarrowsAuthenticatedDiscovery(t *testing.T) {
	g, policy := rankFixture(t, "latency_first", 511)
	r, err := PrepareScopedNativeTLSHelloRank(g.ProfileIdentity, g.Generation, policy, []ScopedNativeRankCandidate{{Identity: "A", Direction: "proxy"}, {Identity: "B", Direction: "proxy"}, {Identity: "D", Direction: "direct"}})
	if err != nil {
		t.Fatal(err)
	}
	in := ScopedNativeRankInput{NowUnixMS: 1_000_000, ValidUntilUnixMS: 1_005_000, Network: rankNetwork(t, g, policy), MatchKey: RouteMatchKey{Kind: "MATCH"}, ProfileFallbackProtocol: TargetTCP, ShortExplorationSource: "A"}
	if _, err = r.Rank(in); err == nil {
		t.Fatal("unbound source")
	}
	in.ShortExplorationIdentity = "B"
	for _, bad := range []string{"missing", "B"} {
		in.ShortExplorationSource = bad
		if _, err = r.Rank(in); err == nil {
			t.Fatal("invalid source accepted")
		}
	}
	in.ShortExplorationSource = "A"
	in.ProfileFallbackProtocol = TargetUDP
	if _, err = r.Rank(in); err == nil {
		t.Fatal("TCP discovery affected a datagram")
	}
	in.ProfileFallbackProtocol = TargetTCP
	in.PostHelloAgainst = "D"
	if _, err = r.Rank(in); err == nil {
		t.Fatal("overlapping comparison modes")
	}
	in.PostHelloAgainst = ""
	if got, err := r.Rank(in); err != nil || got.Plan.ReasonCode != RoutePlanReasonShortExploration || got.OrderedCandidateIdentities[0] != "B" {
		t.Fatal("unmeasured tie blocked the visit", got, err)
	}
}
