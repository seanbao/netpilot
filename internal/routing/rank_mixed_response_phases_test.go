package routing

import (
	"slices"
	"testing"
)

func mixedPhaseHealth(early, full, count uint32) PathHealth {
	h := healthyPath(9500, 0, 0, 0)
	if early > 0 {
		h.ResponseStartWaitingP50MS, h.ResponseStartSampleCount = early, 16
	}
	h.ShortExchangeWaitingP50MS, h.ShortExchangeSampleCount = full, count
	return h
}

// Exact latency scores use a fixed relative penalty. Adding a remote
// outlier can no longer stretch the interval of the measured pair.
// The clocks, subset ordering and all non-latency features stay fixed.
func TestMixedPhaseFeaturesKeepCommonClockPositions(t *testing.T) {
	paths := []BoundPathRef{{Type: PathTypeNode, Name: "first", GraphGeneration: 1}, {Type: PathTypeNode, Name: "second", GraphGeneration: 1}, {Type: PathTypeNode, Name: "third", GraphGeneration: 1}, {Type: PathTypeNode, Name: "unmeasured", GraphGeneration: 1}}
	for _, tc := range []struct {
		name                string
		early, late, counts []uint32
		want                []uint16
	}{
		{"three-real-leaves", []uint32{281, 449, 605, 0}, []uint32{0, 917, 1166, 0}, []uint32{0, 5, 3, 0}, []uint16{10000, 1488, 449, 5000}},
		{"reversed-complete-subset", []uint32{20, 50, 90, 0}, []uint32{190, 0, 110, 0}, []uint32{3, 0, 4, 0}, []uint16{309, 1479, 10000, 5000}},
		{"equal-complete-keeps-early-order", []uint32{20, 50, 90, 0}, []uint32{190, 0, 190, 0}, []uint32{3, 0, 4, 0}, []uint16{10000, 1479, 309, 5000}},
		{"all-comparable-use-real-later-scale", []uint32{20, 50, 90, 0}, []uint32{190, 150, 110, 0}, []uint32{4, 3, 4, 0}, []uint16{1056, 3209, 10000, 5000}},
		{"all-later-equal", []uint32{20, 50, 90, 0}, []uint32{190, 190, 190, 0}, []uint32{4, 3, 4, 0}, []uint16{10000, 10000, 10000, 5000}},
		{"low-count-insufficient", []uint32{20, 50, 90, 0}, []uint32{190, 0, 110, 0}, []uint32{3, 0, 2, 0}, []uint16{10000, 1479, 309, 5000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cur := map[pathIdentity]PathHealth{}
			early := map[pathIdentity]PathHealth{}
			for i, p := range paths {
				h := mixedPhaseHealth(tc.early[i], tc.late[i], tc.counts[i])
				h.MeteredCostBPS = uint16(250 * i)
				h.ThroughputEWMABPS = uint64(i+1) * 10000
				cur[pathIdentityOf(p)] = h
				h.ShortExchangeSampleCount = 0
				h.ShortExchangeWaitingP50MS = 0
				early[pathIdentityOf(p)] = h
			}
			for _, order := range [][]int{{0, 1, 2, 3}, {2, 3, 1, 0}} {
				var pp []BoundPathRef
				for _, idx := range order {
					pp = append(pp, paths[idx])
				}
				before := normalizeRankFeaturesWithHealth(pp, early, true)
				after := normalizeRankFeaturesWithHealth(pp, cur, true)
				for i, idx := range order {
					g := after[i]
					if g.connectLatency != tc.want[idx] {
						t.Errorf("path %d got %d want %d", idx, g.connectLatency, tc.want[idx])
					}
					g.connectLatency = before[i].connectLatency
					if g != before[i] {
						t.Fatal("other feature moved", g, before[i])
					}
				}
			}
		})
	}
}
func TestMixedPhaseRealRankKeepsPolicyAndHardLimits(t *testing.T) {
	graph, _ := rankFixture(t, "latency_first", 802)
	for _, mode := range []string{"latency_first", "bandwidth_first", "metered", "unhealthy", "forbidden", "expired"} {
		t.Run(mode, func(t *testing.T) {
			strategy := "latency_first"
			if mode == "bandwidth_first" {
				strategy = mode
			}
			policy := compileRankPolicy(t, graph, strategy, nil)
			network := rankNetwork(t, graph, policy)
			raw := mixedPhaseHealth(281, 0, 0)
			full := mixedPhaseHealth(449, 917, 5)
			less := mixedPhaseHealth(605, 1166, 3)
			if mode == "bandwidth_first" {
				raw.ThroughputEWMABPS = 100
				full.ThroughputEWMABPS = 1000
				less.ThroughputEWMABPS = 1 << 24
			}
			if mode == "unhealthy" {
				raw.State = PathHealthUnhealthy
				raw.AvailabilityConfidenceBPS = 0
			}
			if mode == "metered" {
				network.Metered = true
				full.ResponseStartWaitingP50MS = 282
				less.ResponseStartWaitingP50MS, less.ShortExchangeWaitingP50MS = 2000, 3000
				raw.MeteredCostBPS = 10000
				full.MeteredCostBPS = 1
				less.MeteredCostBPS = 2000
			}
			rows := map[string]PathHealth{"direct:": raw, "proxy_group:AUTO": full, "node:standalone": less}
			h := rankHealth(network.OpaqueID, policy.AllowedPaths, rows)
			in := rankInput(graph, policy, network, h)
			direct := findBoundPath(t, policy.AllowedPaths, PathTypeDirect, "")
			if mode == "forbidden" || mode == "expired" {
				in.Flow.ForbiddenPaths = []BoundPathRef{direct}
			}
			if mode == "expired" {
				in.NowUnixMS = h.ObservedAtUnixMS + int64(policy.PlanTTLSeconds)*1000
			}
			p, err := Rank(in)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "latency_first" && p.Primary != direct || mode == "bandwidth_first" && p.Primary.Name != "standalone" {
				t.Fatal("wrong actual policy winner", mode, p.Primary)
			}
			if (mode == "forbidden" || mode == "unhealthy" || mode == "expired") && slices.Contains(p.OrderedCandidates, direct) {
				t.Fatal("ineligible entered order", mode)
			}
			if mode == "expired" && p.ConfidenceBPS != 0 {
				t.Fatal("expired clocks contributed")
			}
			if mode == "metered" && p.Primary.Name != "AUTO" {
				t.Fatal("metered cost failed to outweigh the one-millisecond early difference")
			}
		})
	}
}

func TestMixedPhaseSimilarStartDifferentBusinessTimes(t *testing.T) {
	for _, tc := range []struct {
		name, strategy           string
		early, complete, partial uint32
		previous                 bool
		want                     string
	}{
		{"identical-start", "latency_first", 40, 1900, 300, false, "fast"},
		{"identical-start-previous", "balanced", 40, 1900, 300, true, "fast"},
		{"near-start", "latency_first", 41, 1900, 300, true, "fast"},
		{"near-start-previous", "balanced", 60, 1900, 300, true, "fast"},
		{"faster-first-only", "balanced", 40, 1900, 10, false, "partial"},
		{"slower-first-only", "balanced", 40, 1900, 600, false, "fast"},
		{"slower-first-only-previous", "balanced", 40, 1900, 600, true, "fast"},
		{"small-real-advantage", "balanced", 40, 126, 300, true, "direct"},
		{"sticky", "sticky", 40, 1900, 300, true, "direct"},
		{"bandwidth-policy", "bandwidth_first", 40, 1900, 300, true, "direct"},
		{"manual", "manual_order", 40, 1900, 300, false, "direct"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph, policy := rankFixture(t, tc.strategy, 802)
			paths := []ScopedNativeRankCandidate{{Identity: "direct", Direction: "direct"}, {Identity: "fast", Direction: "proxy"}, {Identity: "partial", Direction: "proxy"}}
			ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, paths)
			if err != nil {
				t.Fatal(err)
			}
			const now int64 = 1_000_000
			input := ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 1000, Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{Kind: "DOMAIN", Value: "short.example"}, HealthObservedAtUnixMS: now - 1}
			for i, h := range []PathHealth{mixedPhaseHealth(40, tc.complete, 3), mixedPhaseHealth(tc.early, 120, 3), mixedPhaseHealth(tc.partial, 0, 0)} {
				h.ContextID = input.Network.OpaqueID
				h.LastObservedUnixMS = now - 1
				input.Health = append(input.Health, ScopedNativeRankHealth{Identity: paths[i].Identity, Health: h})
			}
			if tc.previous {
				first := input
				first.Health = slices.Clone(input.Health)
				for i := range first.Health {
					first.Health[i].Health.ShortExchangeSampleCount = 0
					first.Health[i].Health.ShortExchangeWaitingP50MS = 0
				}
				previous, err := ranker.Rank(first)
				if err != nil || previous.OrderedCandidateIdentities[0] != "direct" {
					t.Fatal("bad previous plan", previous, err)
				}
				input.PreviousRoutePlan = &previous.Plan
			}
			p, err := ranker.Rank(input)
			if err != nil || p.OrderedCandidateIdentities[0] != tc.want {
				t.Fatal("wrong primary", p.OrderedCandidateIdentities, p.Plan.ReasonCode, tc.want, err)
			}
			if tc.want == "fast" && p.OrderedCandidateIdentities[1] != "direct" {
				t.Fatal("incomplete measurement gained an unearned position", p.OrderedCandidateIdentities)
			}
		})
	}
}

func TestMixedPhaseKeepsFirstByteOnlyPositions(t *testing.T) {
	paths := []BoundPathRef{{Type: PathTypeNode, Name: "first"}, {Type: PathTypeNode, Name: "second"}, {Type: PathTypeNode, Name: "third"}, {Type: PathTypeNode, Name: "fourth"}}
	for _, early := range []uint32{1, 39, 40, 41, 70, 200, 1000, 120000} {
		health := map[pathIdentity]PathHealth{}
		for i, h := range []PathHealth{mixedPhaseHealth(40, 1900, 3), mixedPhaseHealth(40, 120, 3), mixedPhaseHealth(early, 0, 0), mixedPhaseHealth(6000, 0, 0)} {
			health[pathIdentityOf(paths[i])] = h
		}
		result := normalizeRankFeaturesWithHealth(paths, health, false)
		first := result[0].connectLatency
		second := result[1].connectLatency
		outsider := result[2].connectLatency
		if early < 40 && (first >= outsider || second >= outsider) ||
			early == 40 && (first != outsider || second != outsider) ||
			early > 40 && (first <= outsider || second <= outsider) {
			t.Fatalf("first-byte-only at %d ms crossed earned positions (%d, %d, %d)", early, first, second, outsider)
		}
	}
}

func TestResponseWaitingScaleAndSwitchHysteresis(t *testing.T) {
	for _, tc := range []struct {
		name, strategy                string
		current, alternative, outlier uint32
		full, switchPath              bool
	}{
		{"one-ms", "latency_first", 2, 1, 0, false, false},
		{"near-first-byte", "latency_first", 41, 40, 0, false, false},
		{"near-very-fast", "balanced", 36, 35, 110000, false, false},
		{"consistent-lead", "balanced", 215, 155, 0, false, true},
		{"same-lead-slow-third", "balanced", 215, 155, 480, false, true},
		{"same-lead-outlier", "balanced", 215, 155, 30000, true, true},
		{"stability-cost-still-applies", "sticky", 215, 155, 480, false, false},
		{"near-complete", "latency_first", 122, 121, 0, true, false},
		{"twice-as-fast", "balanced", 60, 30, 0, false, true},
		{"twice-as-fast-complete", "balanced", 240, 120, 0, true, true},
		{"slow-third", "balanced", 198, 35, 952, false, true},
		{"slow-third-complete", "balanced", 618, 252, 1004, true, true},
		{"max-response-time", "balanced", 320, 40, 120000, false, true},
		{"max-short-exchange-time", "balanced", 320, 40, 30000, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph, policy := rankFixture(t, tc.strategy, 803)
			network := rankNetwork(t, graph, policy)
			rows := map[string]PathHealth{}
			observed := func(wait uint32) PathHealth {
				if tc.full {
					return mixedPhaseHealth(40, wait, 3)
				}
				return mixedPhaseHealth(wait, 0, 0)
			}
			rows["direct:"] = observed(tc.current)
			in := rankInput(graph, policy, network, rankHealth(network.OpaqueID, policy.AllowedPaths, rows))
			previous, err := Rank(in)
			if err != nil || previous.Primary.Type != PathTypeDirect {
				t.Fatal("expected established direct plan", previous, err)
			}
			rows["proxy_group:AUTO"] = observed(tc.alternative)
			if tc.outlier > 0 {
				rows["node:standalone"] = observed(tc.outlier)
			} else {
				in.Flow.ForbiddenPaths = []BoundPathRef{findBoundPath(t, policy.AllowedPaths, PathTypeNode, "standalone")}
			}
			in.Health = rankHealth(network.OpaqueID, policy.AllowedPaths, rows)
			in.PreviousRoutePlan = &previous
			got, err := Rank(in)
			if err != nil || (got.Primary.Name == "AUTO") != tc.switchPath || !tc.switchPath && got.Primary.Type != PathTypeDirect {
				t.Fatal("unexpected change under the configured switching margin", got, err)
			}
		})
	}
}
