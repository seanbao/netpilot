package appservice

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Drive the real retain, stage and claim operations. Until three live
// measurements are available ordinary connections stay on the slow branch.
// Count an offer only after its consumer has actually acquired it.
func TestCoverageSurvivesConcurrentVisitRotation(t *testing.T) {
	for _, width := range []int{1, 2, 6, 8, 16} {
		for _, gap := range []int64{2_000, 22_000, 26_000, 32_000, 40_000} {
			t.Run(fmt.Sprintf("sockets_%d/gap_%d", width, gap), func(t *testing.T) {
				p, e, f, x := pacedResponseFixture(t, gap)
				base := x.ObservedAtUnixMS
				normal := e.responseStarts[0].chain
				peer, ok := scopedNativeChainCapture(scopedChainCustodyForTest("DIRECT", 1))
				if !ok {
					t.Fatal("missing peer custody")
				}
				e.responseStarts = nil
				e.snapshot.Limits = routing.DefaultTargetEvidenceLimits()
				e.snapshot.Limits.TTLMS = defaultTransferDecisionTTLMS
				x.Query.Target.DNSValidUntilUnixMS = base + defaultTransferDecisionTTLMS
				key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
				claims := 0
				for visit := 0; visit < 12 && claims < shortExplorationSamples; visit++ {
					now := base + gap*int64(visit)
					if now+5050 >= x.Query.Target.DNSValidUntilUnixMS {
						break
					}
					var trial *runtimeShortExplorationOffer
					if o := e.shortOffer; o != nil && o.until > now+5050 {
						p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
						trial = p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now)
						if trial != nil {
							if trial.candidate != "DIRECT" {
								t.Fatalf("unmeasured sibling ahead of clear lead at visit %d", visit)
							}
							claims++
						}
					}
					for k := range width {
						start := now + int64(k)*3
						id := fmt.Sprintf("%d-%d", visit, k)
						sampled := trial != nil && k == 0
						name, chain, delay := "US", normal, 600*time.Millisecond
						x.Selection.RankBasis = string(routing.RoutePlanReasonWeightedScore)
						if sampled {
							name, chain, delay = "DIRECT", peer, 55*time.Millisecond
							x.Selection.RankBasis = string(routing.RoutePlanReasonShortExploration)
						}
						x.AttemptID, x.CandidateIdentity, x.ObservedAtUnixMS = id, name, start+delay.Milliseconds()
						x.Selection.SelectedCandidateIdentity = name
						f.facts.StartedAtUnixMS = start
						receipt := RuntimeEnhancementResponseStartTiming{AttemptID: id, CandidateIdentity: name, StartedAtUnixMS: start, FinishedAtUnixMS: x.ObservedAtUnixMS, Elapsed: delay, explored: sampled, chain: chain}
						if e.retainResponseStart(receipt, x.Query, x.ObservedAtUnixMS+1) == measureNone {
							t.Fatal("lost natural receipt")
						}
						if sampled {
							e.observeShortAttempt(shortAttemptReceipt{offer: trial}, x)
						}
						e = p.stageShortExploration(e, f, x, x.ObservedAtUnixMS+1, nil)
					}
					if len(e.displaced.rows) > maxVisitRows-maxResponseStartsPerCandidate || len(scopedResponseStartSamples(e, "US", now+1000, true)) > maxResponseStartsPerCandidate {
						t.Fatal("exceeded evidence limit")
					}
				}
				if claims != shortExplorationSamples || e.shortBudget == nil || e.shortBudget.Reserved[2] != shortExplorationSamples || e.shortBudget.Rechecks != 0 {
					t.Fatalf("%d confirmed trials, budget %+v", claims, e.shortBudget)
				}
			})
		}
	}
}

func TestCoverageDisplacedReceiptsAreAdmissionOnly(t *testing.T) {
	for _, mode := range []string{"steady", "fast", "other phase", "clipped", "expired", "revoked", "unavailable", "missing", "replaced", "prompt only", "dense"} {
		t.Run(mode, func(t *testing.T) {
			gap := int64(32_000)
			if mode == "dense" {
				gap = 2_000
			}
			p, e, f, x := pacedResponseFixture(t, gap)
			now := x.ObservedAtUnixMS
			seed := e.responseStarts[0]
			e.responseStarts = nil
			e.snapshot.Limits = routing.DefaultTargetEvidenceLimits()
			e.snapshot.Limits.TTLMS = defaultTransferDecisionTTLMS
			x.Query.Target.DNSValidUntilUnixMS = now + defaultTransferDecisionTTLMS
			origin := scopedChainCustodyForTest("US", 1)
			chain, ok := scopedNativeChainCapture(origin)
			if !ok {
				t.Fatal("missing original custody")
			}
			var previous runtimeEnhancementTargetLearningEntry
			for i := range 4 {
				width := maxResponseStartsPerCandidate
				if i == 0 && mode == "clipped" {
					width++
				}
				for j := range width {
					id := fmt.Sprintf("%d-%d", i, j)
					start := seed.StartedAtUnixMS + int64(i)*gap + int64(j)
					delay := 540 * time.Millisecond
					if mode == "prompt only" || (i == 0 && j == 0 && mode == "fast") {
						delay = 70 * time.Millisecond
					}
					r := RuntimeEnhancementResponseStartTiming{AttemptID: id, CandidateIdentity: "US", StartedAtUnixMS: start, FinishedAtUnixMS: start + delay.Milliseconds(), Elapsed: delay, chain: seed.chain}
					if i == 0 && j == 0 {
						r.chain = chain
						if mode == "other phase" {
							r.InitialDataElapsed = delay + time.Millisecond
						}
					}
					if e.retainResponseStart(r, x.Query, r.FinishedAtUnixMS+2) == measureNone {
						t.Fatal("lost timing")
					}
					f.facts.StartedAtUnixMS, x.AttemptID = start, id
				}
				if i == 2 {
					previous = e
				}
			}
			rows := scopedResponseStartSamples(e, "US", now, true)
			if len(rows) != maxResponseStartsPerCandidate || rows[0].AttemptID != "3-0" {
				t.Fatal("changed the ranking window")
			}
			if mode == "prompt only" {
				if len(e.displaced.rows) != 0 {
					t.Fatal("retained extra prompt receipts")
				}
				return
			}
			if len(previous.displaced.rows) < 32 || previous.displaced.rows[0].AttemptID != "0-0" || previous.displaced.rows[len(previous.displaced.rows)-1].AttemptID != "1-15" {
				t.Fatal("mutated earlier view")
			}
			if mode == "expired" {
				expired := *e.displaced.rows[0]
				expired.ValidUntilUnixMS = now
				e.displaced.rows = slices.Clone(e.displaced.rows)
				e.displaced.rows[0] = &expired
			}
			out := p.stageShortExploration(e, f, x, now, nil)
			if slices.Contains([]string{"fast", "other phase", "clipped", "expired"}, mode) {
				if out.shortOffer != nil || out.shortBudget != nil {
					t.Fatal("incomplete or mixed visit admitted")
				}
				return
			}
			o := out.shortOffer
			if o == nil || o.serial == nil || o.candidate != "DIRECT" {
				t.Fatal("missing complete visit offer")
			}
			if mode == "dense" && o.until > now+responseComparisonTTLMS {
				t.Fatal("extended a dense visit")
			}
			switch mode {
			case "revoked":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "unavailable":
				origin.current.Store(false)
			case "missing":
				out.displaced = displacedReplies{}
			case "replaced":
				out.displaced.source = "HK"
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: out}})
			got := p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+6_000)
			if (got != nil) != (mode == "steady" || mode == "dense") {
				t.Fatalf("claim %v", got != nil)
			}
		})
	}
}
