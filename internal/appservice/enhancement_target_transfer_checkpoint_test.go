package appservice

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Real SQLite and opaque Core grants/flows, with a clock and trusted Native
// budget port. Three attempts can yield only two qualifying downloads. A later
// unrelated receipt loss must neither reset that account nor stall its expiry.
func TestScopedTransferSettledExplorationAcrossRenewalsAndFinalFenceLoss(t *testing.T) {
	for _, scenario := range []string{"renewal_only", "with_final_fence_drop", "baseline_download_drop", "unsettled_prefix"} {
		t.Run(scenario, func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f := newScopedFairRoundFixture(t, store)
			for _, name := range []string{"fourth", "fifth", "sixth"} {
				candidate := routing.ScopedNativeRankCandidate{Identity: "actual-root/actual-" + name, Direction: "proxy"}
				f.query.Candidates = append(f.query.Candidates, candidate)
				f.chains[candidate.Identity] = scopedChainCustodyForTest(candidate.Identity, 1)
			}
			clock := func() time.Time { return time.UnixMilli(f.clock.Load()) }
			original := f.lease.Binding()
			prior := enhancementCollectionRequest(t, f.svc, original.ProfileID)
			renewals := 0
			// Refresh the admitted reader and obtain a new collection through the same
			// Core entry points as the mobile owner, substituting only its clock.
			renewIfDue := func() {
				t.Helper()
				binding := f.learner.private.collection.Binding()
				now := f.clock.Load()
				if binding.ValidUntilUnixMS-now > 6000 {
					return
				}
				if now >= binding.ValidUntilUnixMS {
					t.Fatal("missed source renewal")
				}
				fresh := cloneEnhancementReviewCapture(f.reader.graph)
				fresh.CaptureID = fmt.Sprintf("%032x", renewals+1)
				fresh.IssuedAtUnixMS = now
				fresh.ValidUntilUnixMS = now + 30_000
				f.reader.fresh = fresh
				if err := f.svc.refreshRuntimeScopedExecutionMetadata(t.Context(), binding.ProfileID, binding.CatalogCaptureID, binding.Publication, clock); err != nil {
					t.Fatal("refresh admitted graph", err)
				}
				next, err := f.svc.readRuntimeScopedEnhancementRenewalPlans(t.Context(), binding, prior, clock)
				if err != nil {
					t.Fatal("renew retained plans", err)
				}
				collection, err := f.svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), next, clock)
				if err != nil || len(collection.Leases()) != 1 {
					t.Fatal("renew collection", err)
				}
				learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
				if err != nil {
					t.Fatal(err)
				}
				lease := collection.Leases()[0]
				b := lease.Binding()
				if b.RecordSHA256 != original.RecordSHA256 || b.ScopeSHA256 != original.ScopeSHA256 || b.Publication != original.Publication || b.ValidUntilUnixMS <= binding.ValidUntilUnixMS || b.ValidUntilUnixMS > now+30_000 || f.lease.Current() {
					t.Fatal("renewal changed authorization or left old lease executable")
				}
				f.learner, f.lease, prior = learner, lease, next
				renewals++
			}

			until := func(deadline int64) {
				for f.clock.Load() < deadline {
					f.clock.Add(min(1000, deadline-f.clock.Load()))
					renewIfDue()
				}
			}
			complete := func(label, actor string, trial *RuntimeEnhancementTransferTrial, rate int64, drop bool) {
				t.Helper()
				renewIfDue()
				flow := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, label, actor, trial, f.chains[actor])
				facts := scopedTerminalFacts(flow, 50*time.Millisecond)
				if rate > 0 {
					for seq := int64(1); seq < 3; seq++ {
						scopedTransferWindow(t, f.learner, flow, f.clock, seq, time.Second, rate)
					}
					facts = scopedTransferNextFacts(flow, f.clock, 3, time.Second, rate)
					facts.Kind = "transport_closed"
					facts.Windows[0].Terminal = true
				}
				f.clock.Store(facts.ObservedAtUnixMS)
				witness := &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}
				if drop {
					// Fail only after the real SQLite commit. The original
					// carrier must remain retryable, without new passive credit.
					previous := store.versionLocked()
					witness.onCurrent = func() {
						if store.versionLocked() != previous {
							witness.current = false
						}
					}
					res, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
					if err != ErrRuntimeEnhancementTargetLearning || res.Accepted != 0 || witness.current || flow.TerminalSettled() {
						t.Fatal("failed to inject a post-commit fence loss", err, res, witness.current)
					}
					failed := f.entry(t)
					if scenario == "unsettled_prefix" {
						if failed.transferAuthenticated || failed.trial != nil {
							t.Fatal("withdrawal authenticated an open transfer sample")
						}
						return
					}
					if !failed.transferAuthenticated || failed.trial == nil || !failed.trial.Current() {
						t.Fatal("unrelated receipt loss discarded fully settled exploration")
					}
					for _, record := range failed.snapshot.Records {
						for _, event := range record.Events {
							if event.RequestID == label {
								t.Fatal("failed receipt was authenticated")
							}
						}
					}
					witness.current = true
					witness.onCurrent = nil
					f.clock.Add(10)
				}
				res, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{witness})
				if err != nil || res.Accepted != 1 || !flow.TerminalSettled() {
					t.Fatal("transfer not settled", label, res, err)
				}
			}
			candidate := f.query.OriginalCandidateIdentity
			for i := 0; i < 3; i++ {
				complete(fmt.Sprint("baseline-", i), candidate, nil, 64<<10, false)
			}
			for round := 1; round <= 2; round++ {
				e := f.entry(t)
				if e.trial == nil || len(e.transfer.CompletedRounds) != round-1 {
					t.Fatal("expect trial", round)
				}
				trial := e.trial
				who := trial.Metadata().CandidateIdentity
				budget := f.budget(t, trial)
				for i := 1; i <= 3; i++ {
					budget.used = uint32(i)
					budget.remaining = uint32(3 - i)
					rate := int64(512 << 10)
					if round == 2 {
						rate = 128 << 10
					}
					complete(fmt.Sprint("round-", round, "-", i), who, trial, rate, false)
				}
			}
			third := f.entry(t)
			if third.trial == nil || len(third.transfer.CompletedRounds) != 2 {
				t.Fatal("missing third-round actual trial")
			}
			trial := third.trial
			m := trial.Metadata()
			candidate = m.CandidateIdentity
			budget := f.budget(t, trial)
			for i := 1; i <= 3; i++ {
				budget.used = uint32(i)
				budget.remaining = uint32(3 - i)
				rate := int64(128 << 10)
				if i == 2 {
					rate = 0
				}
				if scenario == "unsettled_prefix" && i == 3 {
					flow := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, "unfinished-challenger", candidate, trial, f.chains[candidate])
					for seq := int64(1); seq <= 3; seq++ {
						scopedTransferWindow(t, f.learner, flow, f.clock, seq, time.Second, rate)
					}
				} else {
					complete(fmt.Sprint("third-", i), candidate, trial, rate, false)
				}
			}
			before := f.entry(t)
			if len(before.transfer.Decision.Samples) != 5 || !before.transferAuthenticated || before.trial != trial || !trial.Current() {
				t.Fatal("expected 3 baseline + 2 qualified challenger observations")
			}
			until(m.ValidUntilUnixMS - 5500)
			if renewals < 3 || !trial.Current() || f.entry(t).trial != trial {
				t.Fatal("same-source collection renewal changed the exploration")
			}
			if scenario == "with_final_fence_drop" {
				checkSettledExplorationVetoes(t, &f, trial)
			}
			rate := int64(0)
			if scenario == "baseline_download_drop" {
				rate = 512 << 10
			}
			complete("unrelated-terminal", m.BaselineIdentity, nil, rate, scenario != "renewal_only")
			if scenario == "unsettled_prefix" {
				return
			}
			afterRetry := f.entry(t)
			current := scopedTransferReadForTest(t, f.svc, f.lease, f.clock.Load()).Transfer.Current
			if afterRetry.trial != trial || !reflect.DeepEqual(before.transfer, afterRetry.transfer) ||
				current == nil || current.ReceiptCustodyCurrent == nil || !*current.ReceiptCustodyCurrent ||
				current.Trial == nil || current.Trial.UsedConnections == nil || *current.Trial.UsedConnections != 3 ||
				current.Trial.RemainingConnections == nil || *current.Trial.RemainingConnections != 0 {
				t.Fatal("retry changed the settled samples, original trial or spent account")
			}
			until(m.ValidUntilUnixMS + 200)
			for _, name := range []string{"unknown", "active", "retired", "old_account"} {
				budget.unknown = name == "unknown"
				budget.retired = name == "retired"
				budget.active = 0
				if name == "active" {
					budget.active = 1
				}
				oldReader := f.reader.read
				f.reader.read = func(ctx context.Context, r RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
					v, err := oldReader(ctx, r)
					if name == "old_account" && v.Trial != nil {
						v.Trial.IdentitySHA256 = before.transfer.CompletedRounds[0].OpaqueIdentitySHA256
					}
					return v, err
				}
				complete("invalid-"+name, m.BaselineIdentity, nil, 0, false)
				if e := f.entry(t); e.trial != trial || len(e.transfer.CompletedRounds) != 2 || trial.Current() || budget.used != 3 || budget.remaining != 0 {
					t.Fatal("invalid debit advanced or refilled a trial", name)
				}
				f.reader.read = oldReader
			}
			complete("post-expiry", m.BaselineIdentity, nil, 0, false)
			after := f.entry(t)
			if after.transfer == nil || len(after.transfer.CompletedRounds) != 3 || !reflect.DeepEqual(after.transfer.CompletedRounds[:2], before.transfer.CompletedRounds) || after.transfer.ExplorationUntilUnixMS != before.transfer.ExplorationUntilUnixMS || trial.Current() || m != trial.Metadata() {
				t.Fatal("immutable prior/expiry changed")
			}
			if after.trial == nil || after.trial == trial || after.trial.Metadata().BaselineIdentity != m.BaselineIdentity ||
				after.trial.Metadata().CandidateIdentity == m.CandidateIdentity || !after.transfer.CompletedRounds[2].ExpiredIncomplete {
				t.Error("no independent next candidate after prior 3 attempts, 2 samples, inactive and expired, despite unchanged source and renewed grant")
			}
		})
	}
}

func checkSettledExplorationVetoes(t *testing.T, f *scopedFairRoundFixture, trial *RuntimeEnhancementTransferTrial) {
	t.Helper()
	m := trial.Metadata()
	candidate := m.CandidateIdentity
	previous := f.learner.private.cache.view.Load()
	key := trial.private.key
	for _, name := range []string{
		"positive", "changed_candidate", "changed_generation", "different_key", "substitute_pointer", "changed_trial",
		"changed_archive", "changed_sample", "incomplete_chain", "withdrawn_chain", "retired_fence", "comparison_epoch",
		"expired", "raw_reload", "prior_raw_reload", "suspended", "review", "no_transfer", "unsettled", "revoked_source",
	} {
		t.Run(name, func(t *testing.T) {
			prior := *previous
			prior.entries = maps.Clone(previous.entries)
			old := prior.entries[key]
			next := *previous
			next.entries = maps.Clone(previous.entries)
			e := next.entries[key]
			e.candidates = slices.Clone(e.candidates)
			e.transfer = cloneScopedTransferState(e.transfer)
			e.chainCaptures = maps.Clone(e.chainCaptures)
			k := key
			switch name {
			case "changed_candidate":
				e.candidates[0].Identity += "x"
			case "changed_generation":
				c := e.chainCaptures[candidate]
				c.metadata = cloneScopedNativeChainMetadata(c.metadata)
				c.metadata.Generations[0].Generation += 2
				e.chainCaptures[candidate] = c
			case "different_key":
				k.Scope.SlotEpoch++
				delete(prior.entries, key)
				delete(next.entries, key)
			case "substitute_pointer":
				e.trial = &RuntimeEnhancementTransferTrial{private: trial.private}
			case "changed_trial":
				e.transfer.Decision.Trial.IdentitySHA256 = "changed"
			case "changed_archive":
				e.transfer.CompletedRounds[0].Decision.Samples[0].DownloadBytes++
			case "changed_sample":
				e.transfer.Decision.Samples[0].DownloadBytes++
			case "incomplete_chain":
				delete(e.chainCaptures, candidate)
			case "withdrawn_chain":
				f.chains[candidate].current.Store(false)
				defer f.chains[candidate].current.Store(true)
			case "retired_fence":
				e.chainFence = &runtimeScopedTransferChainFence{}
				e.chainFence.retired.Store(1)
			case "comparison_epoch":
				e.comparisonEpoch++
			case "expired":
				next.observedAt = m.ValidUntilUnixMS
			case "raw_reload":
				e = newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(previous)).view.Load().entries[key]
			case "prior_raw_reload":
				old = newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(previous)).view.Load().entries[key]
			case "revoked_source":
				trial.private.lease.private.observationRetired.Store(true)
				defer trial.private.lease.private.observationRetired.Store(false)
			case "suspended":
				trial.private.suspended.Store(true)
				defer trial.private.suspended.Store(false)
			case "review":
				e.transfer.Decision.ReviewContinuation = &runtimeTransferReviewContinuation{}
			case "no_transfer":
				e.transfer = nil
			case "unsettled":
				passive := *old.completedPassive
				passive.explorationStreams = maps.Clone(passive.explorationStreams)
				delete(passive.explorationStreams, e.transfer.CompletedRounds[0].Decision.Samples[0].StreamSHA256)
				old.completedPassive = &passive
			}
			prior.entries[k] = old
			next.entries[k] = e
			got := scopedIngestWithdrawnView(&prior, &next, map[runtimeEnhancementLearningKey]struct{}{k: {}}).entries[k]
			if name == "withdrawn_chain" {
				var h RuntimeEnhancementTargetHealth
				f.learner.private.projectScopedTransfer(got, next.observedAt, &h)
				if h.Trial != nil || h.TransferComparison != nil || h.TransferTrialPreference != nil || h.TransferCollectionPreference != nil {
					t.Fatal("retired native chain was again executable")
				}
				return
			}
			if name == "positive" {
				if !got.transferAuthenticated || got.trial != trial {
					t.Fatal("unchanged original missing")
				}
			} else if got.transferAuthenticated || got.trial != nil {
				t.Fatal("unauthenticated state revived")
			}
		})
	}
}
