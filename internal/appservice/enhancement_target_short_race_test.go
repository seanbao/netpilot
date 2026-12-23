package appservice

import (
	"fmt"
	"testing"
	"time"
)

// Exercise the same prepared selection ticket and one-shot race grant used by
// the Native tunnel. No receipt is created from handshake-only observations.
func TestActualClosedShortPreferenceAndTLSRace(t *testing.T) {
	for _, tc := range []struct {
		name            string
		early, complete [2]int64
		count           [2]int
		wantRace        bool
	}{
		{"mature_winner", [2]int64{20, 350}, [2]int64{1200, 600}, [2]int{3, 3}, false},
		{"close_to_early_clock", [2]int64{8, 78}, [2]int64{176, 92}, [2]int{3, 3}, false},
		{"unknown_third", [2]int64{20, 350}, [2]int64{1200, 600}, [2]int{3, 3}, false},
		{"expired", [2]int64{8, 78}, [2]int64{1000, 190}, [2]int{3, 3}, true},
		{"close_results", [2]int64{8, 78}, [2]int64{198, 190}, [2]int{3, 3}, true},
		{"one_leaf_unmeasured", [2]int64{8, 78}, [2]int64{1000, 190}, [2]int{2, 3}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f := newSelectionFixtureWithGrant(t, store, "latency_first", true, false)
			defer f.svc.Close()
			if tc.name == "unknown_third" {
				c := f.query.Candidates[1]
				c.Identity = "actual-root/unmeasured-third"
				chain := scopedChainCustodyForTest(c.Identity, 1)
				f.chains[c.Identity] = chain
				f.query.Candidates = append(f.query.Candidates, c)
				f.admission.facts.Query = f.query
				f.admission.facts.CandidateChains = append(f.admission.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{c.Identity, chain})
			}
			var deadline int64
			if tc.name == "expired" {
				deadline = f.clock.Load() + 10000
				f.query.Target.DNSValidUntilUnixMS = deadline
				f.admission.facts.Query = f.query
			}
			for i := range f.query.Candidates {
				f.query.Candidates[i].SemanticSHA256 = speedPriorHash(i)
			}
			for i, c := range f.query.Candidates[:2] {
				for a := 0; a < tc.count[i]; a++ {
					flow := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, fmt.Sprintf("actual-short-%d-%d", i, a), c.Identity, nil, f.chains[c.Identity])
					d := time.Duration(tc.complete[i]) * time.Millisecond
					facts := scopedTerminalFacts(flow, d)
					f.clock.Store(facts.ObservedAtUnixMS)
					start := flow.private.facts.ObservedAtUnixMS
					w := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}, valid: true,
						timing: RuntimeEnhancementResponseStartTiming{AttemptID: facts.AttemptID, CandidateIdentity: c.Identity, StartedAtUnixMS: start, FinishedAtUnixMS: start + tc.early[i], Elapsed: time.Duration(tc.early[i]) * time.Millisecond, ShortExchangeElapsed: d}}
					if r, e := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); e != nil || r.Accepted != 1 || !flow.TerminalSettled() {
						t.Fatal("unconfirmed original completion", r, e)
					}
				}
			}
			if tc.name == "expired" {
				f.clock.Store(deadline + 10)
				f.query.Target.DNSValidUntilUnixMS = deadline + 15000
				f.admission.facts.Query = f.query
			}
			rank, ticket := f.prepare(t)
			candidates := tlsHelloTestCandidates(ticket)
			if len(candidates) != len(f.query.Candidates) || rank.Plan.Secondary == nil {
				t.Fatal("must retain ordered real fallback")
			}
			if tc.name == "unknown_third" && (len(candidates) != 3 || candidates[0].CandidateIdentity != f.query.Candidates[1].Identity || candidates[1].CandidateIdentity != f.query.Candidates[0].Identity || candidates[2].CandidateIdentity != f.query.Candidates[2].Identity) {
				t.Fatal("the two measured actors must race first; the unmeasured standby is third", rank.OrderedCandidateIdentities)
			}
			if tc.name == "mature_winner" && rank.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity {
				t.Fatal("full exchange Rank did not select faster application path", rank)
			}
			d, guard, skip := ticket.ClaimTLSHelloRaceWithReason(t.Context(), candidates)
			if tc.wantRace && skip != "" || !tc.wantRace && skip != "measured_lead" {
				t.Fatalf("unexpected skip evidence %q", skip)
			}
			actual := guard != nil && guard(t.Context())
			t.Logf("ordered_primary_is_faster=%t actual_race=%t configured_stagger_ms=%d secondary_retained=true", rank.OrderedCandidateIdentities[0] == f.query.Candidates[1].Identity, actual, d.Milliseconds())
			if actual != tc.wantRace {
				t.Errorf("race eligible=%v want %v", actual, tc.wantRace)
			}
		})
	}
}
