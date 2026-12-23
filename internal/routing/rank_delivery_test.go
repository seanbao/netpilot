package routing

import (
	"slices"
	"testing"
)

// One endpoint can serve short control messages as well as larger chunks.
// Count completions and byte milestones on the same number of first replies.
func deliveryHealth(reply, short, block, payload, shortCount, blockCount, payloadCount uint32) PathHealth {
	h := mixedPhaseHealth(reply, short, shortCount)
	h.Initial64KiBWaitingP50MS, h.Initial64KiBSampleCount = block, blockCount
	h.Initial512KiBWaitingP50MS, h.Initial512KiBSampleCount = payload, payloadCount
	return h
}

func TestRankDeliveryRespectsDominantMeasuredWorkload(t *testing.T) {
	paths := []BoundPathRef{{Type: PathTypeDirect}, {Type: PathTypeNode, Name: "alternate"}, {Type: PathTypeNode, Name: "partial"}}
	for _, tc := range []struct {
		name                                 string
		shortCount, blockCount, payloadCount uint32
		bodyWins                             bool
	}{
		{"mostly chunks", 3, 13, 13, true},
		{"mostly short", 13, 3, 3, false},
		{"same coverage", 8, 8, 8, false},
		{"incomplete long responses", 3, 13, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := []PathHealth{
				deliveryHealth(25, 45, 120, 1400, tc.shortCount, tc.blockCount, tc.payloadCount),
				deliveryHealth(95, 165, 260, 350, tc.shortCount, tc.blockCount, tc.payloadCount),
			}
			features := normalizeRankFeaturesWithHealth(paths, map[pathIdentity]PathHealth{pathIdentityOf(paths[0]): h[0], pathIdentityOf(paths[1]): h[1]}, false)
			if (features[1].connectLatency > features[0].connectLatency) != tc.bodyWins || features[0].throughput != features[1].throughput || features[2].connectLatency != 5000 {
				t.Fatal("wrong workload or non-neutral missing path", features)
			}
			winner := []string{"direct", "alternate"}
			if tc.bodyWins {
				slices.Reverse(winner)
			}
			r := ScopedNativeRankResult{OrderedCandidateIdentities: winner}
			if !r.InitialTLSRaceHasMeasuredLead([]ScopedNativeRankHealth{{"direct", h[0]}, {"alternate", h[1]}}) {
				t.Fatal("handshake lost the measured delivery lead")
			}
		})
	}
}

func TestRankDeliveryPartialPayloadKeepsOtherPositions(t *testing.T) {
	paths := []BoundPathRef{{Type: PathTypeDirect}, {Type: PathTypeNode, Name: "alternate"}, {Type: PathTypeNode, Name: "block"}, {Type: PathTypeNode, Name: "first"}}
	h := []PathHealth{
		deliveryHealth(25, 0, 120, 1400, 0, 13, 13),
		deliveryHealth(95, 0, 260, 350, 0, 13, 13),
		deliveryHealth(300, 0, 410, 0, 0, 14, 0),
		mixedPhaseHealth(420, 0, 0),
	}
	all := map[pathIdentity]PathHealth{}
	blocks := map[pathIdentity]PathHealth{}
	for i, p := range paths {
		all[pathIdentityOf(p)] = h[i]
		b := h[i]
		b.Initial512KiBWaitingP50MS, b.Initial512KiBSampleCount = 0, 0
		blocks[pathIdentityOf(p)] = b
	}
	for _, n := range []int{3, 4} {
		for range 2 {
			before := normalizeRankFeaturesWithHealth(paths[:n], blocks, false)
			after := normalizeRankFeaturesWithHealth(paths[:n], all, false)
			var direct, other uint16
			for i, p := range paths[:n] {
				switch p.Name {
				case "":
					direct = after[i].connectLatency
				case "alternate":
					other = after[i].connectLatency
				default:
					if before[i] != after[i] {
						t.Fatal("changed unrelated path", p.Name, before, after)
					}
				}
			}
			if other <= direct {
				t.Fatal("64 KiB-only backup erased the 512 KiB lead", after)
			}
			slices.Reverse(paths[:n])
		}
	}
	r := ScopedNativeRankResult{OrderedCandidateIdentities: []string{"second", "first", "partial"}}
	if !r.InitialTLSRaceHasMeasuredLead([]ScopedNativeRankHealth{{"first", h[0]}, {"second", h[1]}, {"partial", h[2]}}) {
		t.Fatal("third path vetoed selected pair's larger boundary")
	}
}

func TestScopedNativeSpeedPriorDefersToMeasuredDelivery(t *testing.T) {
	graph, policy := rankFixture(t, "balanced", 501)
	ranker, err := PrepareScopedNativeRank(graph.ProfileIdentity, graph.Generation, policy, []ScopedNativeRankCandidate{{Identity: "original", Direction: "proxy"}, {Identity: "other", Direction: "direct"}})
	if err != nil {
		t.Fatal(err)
	}
	const now int64 = 25 * 3_600_000
	in := ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 5000, Network: rankNetwork(t, graph, policy), MatchKey: RouteMatchKey{"DOMAIN", "media.example"}}
	prior := SpeedPriorPair{Tier: SpeedPriorRegistrable, Winner: SpeedPriorSide{ranker.paths["original"], 500, 600}, Other: SpeedPriorSide{ranker.paths["other"], 100, 120}, ObservedMS: now - 1000, ExpiresMS: now + 10000}
	in.SpeedPriors = []SpeedPriorPair{prior}
	cold, err := ranker.Rank(in)
	if err != nil || cold.Plan.Primary != prior.Winner.Path || len(cold.SpeedPriorPairs) != 1 {
		t.Fatal("lost cold prior", cold, err)
	}
	in.PreviousRoutePlan = &cold.Plan
	in.HealthObservedAtUnixMS = now - 1
	for i, h := range []PathHealth{
		deliveryHealth(25, 0, 110, 1480, 0, 16, 16),
		deliveryHealth(150, 0, 220, 320, 0, 16, 16),
	} {
		h.ContextID, h.LastObservedUnixMS = in.Network.OpaqueID, now-1
		in.Health = append(in.Health, ScopedNativeRankHealth{[]string{"original", "other"}[i], h})
	}
	for _, tier := range []SpeedPriorTier{SpeedPriorCNAME, SpeedPriorRegistrable, SpeedPriorPrefix, SpeedPriorExit} {
		in.SpeedPriors[0].Tier = tier
		warm, err := ranker.Rank(in)
		if err != nil || warm.Plan.Primary != prior.Other.Path || len(warm.SpeedPriorPairs) != 0 {
			t.Fatal("borrowed speed overrode live delivery", tier, warm.Plan.ReasonCode, warm.OrderedCandidateIdentities, err)
		}
	}
	in.SpeedPriors[0].Tier = SpeedPriorTarget
	exact, err := ranker.Rank(in)
	if err != nil || !exact.StrongL1(now) || len(exact.SpeedPriorPairs) != 1 {
		t.Fatal("lost fresh exact comparison", err)
	}
}
