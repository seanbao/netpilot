package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Public exact Rule0/1 consent and opaque Core flow/trial/chain-guard factories
// over the established trusted Native test port. No real Native chain/sockets,
// device routing, throughput or application outcome is claimed by this fixture.
func currentScopedPathRetirementPersistsAndReads(t *testing.T) {
	for _, row := range []uint32{0, 1} {
		t.Run(fmt.Sprint(row), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			f := newDefaultScopedTransfer(t, store, row, false)
			baseline, candidate := f.query.Candidates[0].Identity, f.query.Candidates[1].Identity
			baseChain, candidateChain := scopedChainCustodyForTest(baseline, 3), scopedChainCustodyForTest(candidate, 3)
			scopedChainThreeForTest(t, f.learner, f.lease, f.query, f.clock, "path-original-", baseline, nil, baseChain, 256000)
			h := f.health(t)
			if h.Trial == nil || h.ChainGuard == nil {
				t.Fatal("positive original3 did not issue actual private trial/guard")
			}
			trial := h.Trial
			metadata := trial.Metadata()
			scopedChainThreeForTest(t, f.learner, f.lease, f.query, f.clock, "path-trial-", candidate, trial, candidateChain, 1024000)
			h = f.health(t)
			if h.TransferComparison == nil || h.TransferComparison.BaselineSamples != 3 || h.TransferComparison.CandidateSamples != 3 ||
				h.ChainGuard == nil || len(h.ChainGuard.Metadata().Paths) != 2 || f.rank(t, h).OrderedCandidateIdentities[0] != candidate {
				t.Fatal("public scope original3+trial3 actual comparison/two private chain paths missing", h)
			}
			guard := h.ChainGuard
			proxy := baseline
			if f.query.Candidates[1].Direction == "proxy" {
				proxy = candidate
			}
			before := cloneScopedTransferState(f.entry(t).transfer)
			durable := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
			for name, mutate := range map[string]func(*scopedChainTestRetirementWitness){
				"unchanged_observed_chain_and_generations": func(w *scopedChainTestRetirementWitness) {
					w.facts.ObservedGenerations = w.original.Metadata().Generations
				},
				"changed_guard_lifetime": func(w *scopedChainTestRetirementWitness) {
					p := *guard.private
					p.validUntil++
					w.facts.Guard = &RuntimeEnhancementTransferChainGuard{private: &p}
				},
				"foreign_dns_source": func(w *scopedChainTestRetirementWitness) {
					p := *guard.private
					p.key.DNSContextID += "-foreign"
					w.facts.Guard = &RuntimeEnhancementTransferChainGuard{private: &p}
				},
				"foreign_target_port": func(w *scopedChainTestRetirementWitness) {
					p := *guard.private
					p.key.Target.Port++
					w.facts.Guard = &RuntimeEnhancementTransferChainGuard{private: &p}
				},
				"observation_at_expiry": func(w *scopedChainTestRetirementWitness) {
					w.facts.ObservedAtUnixMS = guard.Metadata().ValidUntilUnixMS
				},
				"application_failure":     func(w *scopedChainTestRetirementWitness) { w.facts.Kind = "application_failure" },
				"foreign_private_custody": func(w *scopedChainTestRetirementWitness) { w.original = scopedChainCustodyForTest(proxy, 3) },
				"wrong_target_candidate":  func(w *scopedChainTestRetirementWitness) { w.facts.CandidateIdentity = "foreign-target-candidate" },
				"literal_guard":           func(w *scopedChainTestRetirementWitness) { w.facts.Guard = &RuntimeEnhancementTransferChainGuard{} },
			} {
				w := scopedChainRetirementForTest(f.lease, guard, proxy, name, f.clock.Load())
				mutate(w)
				result, err := f.learner.RetireTransferChains(t.Context(), []RuntimeEnhancementTargetChainRetirementWitness{w})
				if err != nil || result.Accepted != 0 || result.Ignored != 1 || result.Settled[0] || !trial.Current() || !reflect.DeepEqual(durable, store.state.RuntimeScopedTargetCache) {
					t.Fatal("forged path/DTO retirement withdrew healthy current comparison or ACKed", name, result, err)
				}
			}
			f.reader.sourceErr = context.DeadlineExceeded
			busy := scopedChainRetirementForTest(f.lease, guard, proxy, "source-busy", f.clock.Load())
			if result, err := f.learner.RetireTransferChains(t.Context(), []RuntimeEnhancementTargetChainRetirementWitness{busy}); err != nil || result.Accepted != 0 || result.Settled[0] || !reflect.DeepEqual(durable, store.state.RuntimeScopedTargetCache) {
				t.Fatal("unknown source invented durable path retirement", result, err)
			}
			f.reader.sourceErr = nil
			if !trial.Current() {
				t.Fatal("source read contention irreversibly retired current allowance")
			}
			w := scopedChainRetirementForTest(f.lease, guard, proxy, "actual-retained-proxy-generation-change", f.clock.Add(1))
			db := store.coreState.history.db
			if _, err := db.Exec("CREATE TRIGGER fail_path_retirement BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'injected retirement failure'); END"); err != nil {
				t.Fatal(err)
			}
			result, err := f.learner.RetireTransferChains(t.Context(), []RuntimeEnhancementTargetChainRetirementWitness{w})
			if err == nil || result.Accepted != 0 || result.Settled[0] || trial.Current() || !reflect.DeepEqual(durable, store.state.RuntimeScopedTargetCache) || len(f.entry(t).transfer.ChainRetirements) != 0 {
				t.Fatal("actual SQL ABORT claimed durable ACK or returned old optimistic allowance", result, err)
			}
			failed, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if ok && (failed.TransferComparison != nil || failed.Trial != nil || failed.TransferTrialPreference != nil || failed.TransferCollectionPreference != nil) {
				t.Fatal("failed decisive path retirement republished cached preference", failed)
			}
			if _, err := db.Exec("DROP TRIGGER fail_path_retirement"); err != nil {
				t.Fatal(err)
			}
			wrong := scopedChainRetirementForTest(f.lease, guard, proxy, "mixed-wrong-private-chain", f.clock.Load())
			wrong.original = scopedChainCustodyForTest(proxy, 3)
			result, err = f.learner.RetireTransferChains(t.Context(), []RuntimeEnhancementTargetChainRetirementWitness{wrong, w})
			if err != nil || result.Accepted != 1 || result.Ignored != 1 || result.Settled[0] || !result.Settled[1] {
				t.Fatal("mixed row count ACKed the wrong private chain", result, err)
			}
			after := f.entry(t).transfer
			if len(after.ChainRetirements) != 1 || after.ChainRetirements[0].CandidateIdentity != proxy || after.ChainRetirements[0].AttemptID != w.facts.AttemptID ||
				!reflect.DeepEqual(before.Decision.Samples, after.Decision.Samples) || !reflect.DeepEqual(before.Decision.Trial, after.Decision.Trial) ||
				before.Decision.ValidUntilUnixMS != after.Decision.ValidUntilUnixMS || trial.Current() || trial.Metadata() != metadata {
				t.Fatal("retirement changed full original cohort/credit/deadline")
			}
			page := scopedTransferReadForTest(t, f.svc, f.lease, f.clock.Load())
			if page.Transfer == nil || page.Transfer.State != "incomparable" || page.Transfer.ComparisonIdentitySHA256 != "" || page.Transfer.Withdrawal == nil ||
				page.Transfer.Withdrawal.ReasonCode != "actual_path_changed" || page.Transfer.Withdrawal.AttemptID != w.facts.AttemptID {
				t.Fatal("public read retained executable old comparison", page.Transfer)
			}
			retiredHealth := f.health(t)
			if retiredHealth.TransferComparison != nil || retiredHealth.Trial != nil || retiredHealth.TransferTrialPreference != nil ||
				retiredHealth.TransferCollectionPreference != nil || f.rank(t, retiredHealth).Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
				t.Fatal("retired cohort remained executable through current rank", retiredHealth)
			}
			version := store.versionLocked()
			if duplicate, err := f.learner.RetireTransferChains(t.Context(), []RuntimeEnhancementTargetChainRetirementWitness{w}); err != nil || !duplicate.Settled[0] || store.versionLocked() != version {
				t.Fatal("exact retirement replay rewrote durable facts", duplicate, err)
			}
			if err := validateRuntimeEnhancementTargetCacheState(&store.state); err != nil {
				t.Fatal(err)
			}
			raw := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
			if err := f.svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			resumed := newServiceWithStore(reopened)
			defer resumed.Close()
			if !reflect.DeepEqual(raw, reopened.state.RuntimeScopedTargetCache) || version != reopened.versionLocked() || len(reopened.enhancementGrantCommitted) != 0 || trial.Current() {
				t.Fatal("actual SQLite reopen lost retirement or revived private allowance")
			}
			for _, entry := range newRuntimeEnhancementTargetLearningStore(reopened.state.RuntimeScopedTargetCache).view.Load().entries {
				if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.chainFence != nil || len(entry.chainCaptures) != 0 || len(entry.transfer.ChainRetirements) != 1 {
					t.Fatal("inert reopen minted guard/source/credit")
				}
			}
		})
	}
}
