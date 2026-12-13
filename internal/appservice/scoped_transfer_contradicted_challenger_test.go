package appservice

import (
	"reflect"
	"testing"
	"time"
)

func TestIndependentContradictoryChallengerCannotRewriteAuthorityOrEvidence(t *testing.T) {
	for _, scenario := range []string{"advance", "grant_revoked", "original_deadline", "two_candidates", "unknown_account", "unspent_account"} {
		t.Run(scenario, func(t *testing.T) {
			f := newScopedFairRoundFixture(t, nil)
			prior := enhancementCollectionRequest(t, f.svc, f.lease.Binding().ProfileID)
			if scenario == "two_candidates" {
				f.query.Candidates = f.query.Candidates[:2]
			}
			firstDeadline := f.clock.Load() + 28_500
			if scenario == "advance" {
				firstDeadline += 25_000
			}
			f.query.Target.DNSValidUntilUnixMS = firstDeadline
			old, last := f.firstComparison(t)
			m := old.Metadata()
			before := cloneScopedTransferState(f.entry(t).transfer)
			budget := f.budgets[m.IdentitySHA256]
			seq := int64(4)
			for ; seq <= 12; seq++ {
				scopedTransferWindow(t, f.learner, last, f.clock, seq, time.Second, 16<<10)
				if f.entry(t).transfer.Decision.CohortInvalidatedBy != nil {
					break
				}
			}
			at := f.entry(t)
			if old.Current() || at.transfer.Decision.CohortInvalidatedBy == nil || len(at.transfer.CompletedRounds) > 0 {
				t.Fatal("an active but contradicted candidate kept its original credits or became measured history")
			}
			early, _ := f.learner.Read(f.lease, f.query, f.clock.Load())
			if early.TransferComparison != nil || early.Trial != nil {
				t.Fatal("invalidated measurements or unclosed native trial still authorizes a selection")
			}
			budget.active = 0
			if scenario == "unknown_account" {
				budget.unknown = true
			}
			if scenario == "unspent_account" {
				budget.used = 2
				budget.remaining = 1
			}
			elapsed := time.Second
			if scenario == "original_deadline" {
				elapsed = time.Duration(firstDeadline-f.clock.Load()) * time.Millisecond
				if elapsed <= 0 {
					t.Fatal("test reached the initial deadline too early")
				}
				// A larger DNS lifetime in a new request cannot extend the first grant.
				f.query.Target.DNSValidUntilUnixMS += 60_000
			}
			if scenario == "grant_revoked" {
				grants, err := f.svc.ReadEnhancementGrants(t.Context(), f.lease.Binding().ProfileID)
				if err != nil || len(grants.Slots) != 1 || grants.Slots[0].Record == nil {
					t.Fatal("current grant unavailable", err)
				}
				rec := grants.Slots[0].Record
				mutation := mutationRequestForTest(t, time.Now(), 968982, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{ProfileID: grants.ProfileID, RecordID: rec.ID, ExpectedRecordRevision: rec.Revision, ExpectedRecordSHA256: rec.IdentitySHA256, ExpectedCollectionRevision: grants.CollectionRevision, ExpectedSlotRevision: f.lease.Binding().SlotRevision})
				out, err := f.svc.ExecuteCoreMutation(t.Context(), mutation)
				if err != nil || out.State != MutationStateCommitted || f.lease.Current() {
					t.Fatal("public grant withdrawal failed", err)
				}
			}
			facts := scopedTransferNextFacts(last, f.clock, seq+1, elapsed, 16<<10)
			facts.Kind = "transport_closed"
			facts.Windows[0].Terminal = true
			result, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}})
			if err != nil {
				t.Fatal(err)
			}
			final := f.entry(t)
			got, _ := f.learner.Read(f.lease, f.query, f.clock.Load())
			if old.Current() || old.Metadata() != m {
				t.Fatal("old source or credits were revived")
			}
			if scenario != "advance" {
				if got.Trial != nil || got.TransferComparison != nil || len(final.transfer.CompletedRounds) != 0 || scenario == "grant_revoked" && result.Accepted != 0 {
					t.Fatalf("%s allowed new credits/comparison or rewrote history", scenario)
				}
				return
			}
			newTrial := got.Trial
			if newTrial == nil || !newTrial.Current() || newTrial == old || len(final.transfer.CompletedRounds) != 1 || got.TransferComparison != nil {
				t.Fatalf("unused authorized leaf failed to get a separate allowance after the contradicted flow closed: new=%t history=%d comparison=%t", newTrial != nil, len(final.transfer.CompletedRounds), got.TransferComparison != nil)
			}
			next := newTrial.Metadata()
			if next.IdentitySHA256 == m.IdentitySHA256 || next.CandidateIdentity == m.CandidateIdentity || next.BaselineIdentity != f.query.Candidates[0].Identity || next.CandidateIdentity == next.BaselineIdentity || next.ValidUntilUnixMS > firstDeadline || final.transfer.ExplorationUntilUnixMS != firstDeadline || before.Decision.CreatedUnixMS != final.transfer.Decision.CreatedUnixMS {
				t.Fatal("continuation changed incumbent/identity or extended the original deadline")
			}
			archived := final.transfer.CompletedRounds[0]
			if archived.Decision.CohortInvalidatedBy == nil || !reflect.DeepEqual(archived.Decision.Samples, before.Decision.Samples) || len(final.transfer.Decision.Samples) != 3 {
				t.Fatal("contradicted history was rewritten or original valid baseline was lost")
			}
			if _, comparison := scopedTransferSelectedComparison(final.transfer, f.clock.Load()); comparison != nil {
				t.Fatal("old contradicted measurements projected a new preference")
			}
			// Check the first subsequent full pair: invalidated old samples
			// must not even contribute an upper rate on the third path.
			binding := f.learner.private.collection.Binding()
			now := f.clock.Load()
			nextCapture := cloneEnhancementReviewCapture(f.reader.graph)
			nextCapture.CaptureID = "000000000000000000000000000000a1"
			nextCapture.IssuedAtUnixMS = now
			nextCapture.ValidUntilUnixMS = now + 30000
			f.reader.fresh = nextCapture
			clock := func() time.Time { return time.UnixMilli(f.clock.Load()) }

			if err := f.svc.refreshRuntimeScopedExecutionMetadata(t.Context(), binding.ProfileID, binding.CatalogCaptureID, binding.Publication, clock); err != nil {
				t.Fatal(err)
			}
			plans, err := f.svc.readRuntimeScopedEnhancementRenewalPlans(t.Context(), binding, prior, clock)
			if err != nil {
				t.Fatal(err)
			}
			collection, err := f.svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), plans, clock)
			if err != nil {
				t.Fatal(err)
			}
			f.learner, err = f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
			if err != nil {
				t.Fatal(err)
			}
			f.lease = collection.Leases()[0]
			refreshed, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if !ok || refreshed.Trial == nil || refreshed.Trial.Metadata().IdentitySHA256 != next.IdentitySHA256 {
				t.Fatal("renewal replaced an unexpired legitimate new leaf")
			}
			trial := refreshed.Trial
			nb := f.budget(t, trial)
			for i := 0; i < 3; i++ {
				nb.used, nb.active, nb.remaining = uint32(i+1), 1, uint32(2-i)
				stream := scopedChainOpenedForTest(t, f.learner, f.lease, f.query, f.clock, "independent-new-leaf-"+string(rune('a'+i)), next.CandidateIdentity, trial, f.chains[next.CandidateIdentity])
				for j := int64(1); j <= 3; j++ {
					scopedTransferWindow(t, f.learner, stream, f.clock, j, time.Second, 2<<20)
				}
				nb.active = 0
			}
			measured, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
			if !ok || measured.TransferComparison == nil || measured.TransferComparison.CandidateLowerBPS != 2<<20 {
				t.Fatal("actual 3+3 on the remaining leaf did not yield its own measured comparison")
			}
			for _, archived := range measured.TransferComparison.ArchivedBounds {
				if archived.UpperBPS != 0 {
					t.Fatal("invalidated trial or old candidate polluted the subsequent winner's archived upper rates")
				}
			}
			state := cloneStateFile(f.svc.stateStore().state)
			if err := validateRuntimeEnhancementTargetCacheState(&state); err != nil {
				t.Fatal("fresh archived invalidation cannot survive checked durable reload", err)
			}
		})
	}
}
