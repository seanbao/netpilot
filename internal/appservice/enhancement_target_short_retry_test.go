package appservice

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Real SQLite and committed group grant. Synthetic trusted Native candidates,
// selection source and I/O receipts. A retry after a post-commit witness
// loss can publish only its original unclaimed offer, once.
func TestShortExplorationTerminalRetryIsIdempotent(t *testing.T) {
	for _, scenario := range []string{"normal", "precommit", "first_offer", "once", "twice", "expired", "revoked", "reloaded_budget", "failed_challenger"} {
		t.Run(scenario, func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f := newScopedFairRoundFixture(t, store)
			p := f.learner.private
			q := f.query
			for _, suffix := range []string{"fourth", "fifth", "sixth"} {
				c := routing.ScopedNativeRankCandidate{Identity: "actual-root/actual-" + suffix, Direction: "proxy"}
				q.Candidates = append(q.Candidates, c)
				f.chains[c.Identity] = scopedChainCustodyForTest(c.Identity, 1)
			}
			// Supply the trusted test occurrence for the committed group.
			q.BindingOrdinal = 0
			p.collection.private.catalog.NativeRules = []RuntimeCatalogNativeRule{{BindingOrdinal: 0, RuleSpace: q.RuleSpace,
				RuleFingerprint: q.RuleFingerprint, OriginalAdapter: q.OriginalAdapter, AdapterIsGroup: true,
				ResolutionKind: routing.RuleResolutionProfileFallback, Disposition: routing.RouteCatalogRoute}}
			if !p.collection.private.catalog.shortExplorationAllowed(f.lease, q) || !f.lease.Current() {
				t.Fatal("missing reviewed group")
			}
			var members []string
			for _, c := range q.Candidates {
				members = append(members, c.Identity)
			}
			base := q.OriginalCandidateIdentity
			key, valid := p.key(f.lease, q, f.clock.Load())
			if !valid {
				t.Fatal("target key")
			}
			var original *runtimeShortExplorationOffer
			complete := func(id, candidate string, explore bool, fail int) {
				t.Helper()
				now := f.clock.Add(20)
				chain := f.chains[candidate]
				basis := "highest_weighted_score"
				if explore {
					basis = "short_connection_exploration"
				}
				query := q
				if scenario == "expired" && fail > 0 {
					query.Target.DNSValidUntilUnixMS = now + 185
				}
				w := &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: candidate, AttemptID: id, Kind: "transport_opened",
					StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, StartedUnixNS: now * 1e6, ObservedUnixNS: now * 1e6, AdapterChain: chain.Metadata().AdapterChain, NativeChain: chain,
					Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: basis, ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: candidate}}}
				flow, err := f.learner.AdmitEstablishedFlow(w)
				if err != nil {
					t.Fatal(err)
				}
				facts := scopedTerminalFacts(flow, 180*time.Millisecond)
				f.clock.Store(facts.ObservedAtUnixMS)
				witness := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}, valid: true,
					timing: RuntimeEnhancementResponseStartTiming{AttemptID: id, CandidateIdentity: candidate, StartedAtUnixMS: now, FinishedAtUnixMS: now + 39, Elapsed: 39 * time.Millisecond}}
				if explore {
					offer := f.entry(t).shortOffer
					if offer == nil || offer.candidate != candidate || offer.claimedAt.Load() <= 0 {
						t.Fatal("missing original claimed ticket")
					}
					witness.ticket = shortAttemptReceipt{offer: offer}.TargetTCPSelectionTicket()
				}
				if fail < 0 {
					previous := store.versionLocked()
					calls := 0
					witness.onCurrent = func() {
						calls++
						if calls == 3 {
							witness.current = false
						}
					}
					result, _ := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
					if result.Accepted != 0 || store.versionLocked() != previous || flow.TerminalSettled() || flow.private.shortRetry != nil {
						t.Fatal("precommit failure not isolated")
					}
					witness.current = true
					witness.onCurrent = nil
				}
				for attempt := 0; attempt < fail; attempt++ {
					previous := store.versionLocked()
					witness.onCurrent = func() {
						if store.versionLocked() != previous {
							witness.current = false
						}
					}
					result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
					if err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 || witness.current || flow.TerminalSettled() {
						t.Fatal("could not inject final failure", result, err)
					}
					e := f.entry(t)
					retry := flow.private.shortRetry
					if explore {
						if retry != nil || e.shortAttempt.offer == witness.ticket.private.shortOffer && e.shortAttempt.terminal {
							t.Fatal("withdrawn challenger gained an offer or published a terminal")
						}
					} else {
						if retry == nil || retry.budget != e.shortBudget || retry.offer.claimedAt.Load() != 0 {
							t.Fatal("original pending slot missing")
						}
						if original != nil && original != retry.offer {
							t.Fatal("repeat failure replaced original offer")
						}
						original = retry.offer
					}
					if e.shortOffer != nil {
						t.Fatal("failed transaction published offer")
					}
					witness.current = true
					witness.onCurrent = nil
					f.clock.Add(10)
				}
				if fail > 0 {
					switch scenario {
					case "revoked":
						f.lease.private.observationRetired.Store(true)
					case "reloaded_budget":
						view := p.cache.view.Load()
						raw := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(view)).view.Load().entries[key]
						if raw.shortOffer != nil || raw.shortBudget == flow.private.shortRetry.budget {
							t.Fatal("raw state carried live reservation")
						}
						// Replace only the budget. Keep enough real response samples
						// to isolate the pointer check from the sample threshold.
						changed := *view
						changed.entries = maps.Clone(view.entries)
						e := changed.entries[key]
						e.shortBudget = raw.shortBudget
						changed.entries[key] = e
						p.cache.view.Store(&changed)
					}
				}
				result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
				if fail > 0 && (scenario == "expired" || scenario == "revoked") {
					if flow.Current() || result.Accepted != 0 || flow.TerminalSettled() || f.entry(t).shortOffer != nil {
						t.Fatal("expired or revoked terminal became usable")
					}
					return
				}
				if err != nil || result.Accepted != 1 || !flow.TerminalSettled() || flow.private.shortRetry != nil {
					t.Fatal("failed settle", result, err)
				}
				if fail > 0 {
					replay, _ := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
					if replay.Accepted != 0 {
						t.Fatal("completed terminal replayed")
					}
				}
			}
			for i := 0; i < 3; i++ {
				fail := 0
				if scenario == "first_offer" && i == 2 {
					fail = 1
				}
				complete(fmt.Sprint("base-", i), base, false, fail)
			}
			offer := f.entry(t).shortOffer
			if offer == nil {
				t.Fatal("baseline produced no offer")
			}
			if scenario == "first_offer" && offer != original {
				t.Fatal("first reservation changed on retry")
			}
			alternate := offer.candidate
			claim := func() *runtimeShortExplorationOffer {
				t.Helper()
				o := p.claimShortExploration(t.Context(), f.lease, key, q, members, RuntimeEnhancementTargetHealth{}, f.clock.Load())
				if o == nil {
					t.Fatal("offer not claimable")
				}
				return o
			}
			for i := 0; i < 2; i++ {
				if claim().candidate != alternate {
					t.Fatal("unexpected alternate")
				}
				complete(fmt.Sprint("alternate-", i), alternate, true, 0)
				if i == 0 {
					complete("between", base, false, 0)
				}
			}
			pre := f.entry(t)
			if len(scopedResponseStartSamples(pre, alternate, f.clock.Load(), true)) != 2 {
				t.Fatal("missing first two real response samples")
			}
			expected := slices.Clone(pre.shortBudget.Reserved)
			for i, c := range pre.candidates {
				if c.Identity == alternate {
					expected[i]++
				}
			}
			fail := 1
			switch scenario {
			case "normal", "first_offer", "failed_challenger":
				fail = 0
			case "precommit":
				fail = -1
			case "twice":
				fail = 2
			}
			complete("one-ordinary-terminal", base, false, fail)
			after := f.entry(t)
			if !slices.Equal(after.shortBudget.Reserved, expected) || after.shortBudget.StartedUnixMS != pre.shortBudget.StartedUnixMS {
				t.Fatal("one terminal changed another reservation or the budget horizon", after.shortBudget.Reserved)
			}
			if scenario == "expired" || scenario == "revoked" || scenario == "reloaded_budget" {
				if after.shortOffer != nil {
					t.Fatal("withdrawn offer revived")
				}
				return
			}
			if after.shortOffer == nil || after.shortOffer.candidate != alternate || fail > 0 && after.shortOffer != original {
				t.Fatal("lost the original reservation")
			}
			o := claim()
			if p.claimShortExploration(t.Context(), f.lease, key, q, members, RuntimeEnhancementTargetHealth{}, f.clock.Load()) != nil {
				t.Fatal("same offer claimed twice")
			}
			if scenario == "failed_challenger" {
				complete("third-challenger", o.candidate, true, 1)
				e := f.entry(t)
				if len(scopedResponseStartSamples(e, alternate, f.clock.Load(), true)) != 3 || !slices.Equal(e.shortBudget.Reserved, expected) || e.shortOffer != nil {
					t.Fatal("challenger retry spent a new slot or lost a measured sample")
				}
			}
		})
	}
}
