package appservice

import (
	"context"
	"testing"
	"time"
)

func retryMissedCoverageFixture(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	p, e, f, x := unusedOpeningWithInterval(t, 73_000)
	e.responseStarts = e.responseStarts[:2:2]
	second := e.responseStarts[1]
	x.ObservedAtUnixMS = second.ObservedAtUnixMS + 3
	x.AttemptID = second.AttemptID
	f.facts.StartedAtUnixMS = second.StartedAtUnixMS
	return p, e, f, x
}

func TestCoverageRetryAfterWriterContention(t *testing.T) {
	for _, queued := range []bool{false, true} {
		t.Run(map[bool]string{true: "bounded wait", false: "immediate deferral"}[queued], func(t *testing.T) {
			p, e, f, x := retryMissedCoverageFixture(t)
			now := x.ObservedAtUnixMS
			old := e.shortOffer
			writer := learningWriter{ctx: t.Context(), pending: true}
			if queued {
				writer.remaining = time.Millisecond
			}
			store := &stateStore{}
			store.mu.Lock()
			defer store.mu.Unlock()
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			drafted := p.stageShortExploration(e, f, x, now, nil)
			if drafted.shortOffer == old || drafted.shortOffer == nil || !drafted.shortOffer.coverage.replaced {
				t.Fatal("missing initial replacement")
			}
			writer.stageCoverage(old, drafted.shortOffer)
			view := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: drafted}}
			if err := writer.persist(store, p.cache, view); err == nil {
				t.Fatal("busy store accepted write")
			}
			if old.claimedAt.Load() != 0 {
				t.Fatal("busy writer changed the live view")
			}
			retry := p.stageShortExploration(e, f, x, now+2, nil)
			if retry.shortOffer == nil || retry.shortOffer == old || retry.shortOffer.candidate != old.candidate || retry.shortOffer.until != drafted.shortOffer.until || retry.shortBudget != e.shortBudget {
				t.Fatalf("a write that never started stranded the original debit: prior state=%d, still old=%t", old.claimedAt.Load(), retry.shortOffer == old)
			}
			publish := learningWriter{ctx: t.Context()}
			publish.stageCoverage(old, retry.shortOffer)
			if err := publish.persist(p.collection.private.store, p.cache, &runtimeEnhancementTargetLearningView{observedAt: now + 2}); err != nil {
				t.Fatal(err)
			}
			view.entries[key] = retry
			p.cache.view.Store(view)
			claim := func() *runtimeShortExplorationOffer {
				return p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+73_000)
			}
			if got := claim(); got != retry.shortOffer || claim() != nil || old.claim(t.Context(), old.issued+1) {
				t.Fatal("retry failed to keep exactly one opportunity at the next visit")
			}

		})
	}
}

func TestCoverageHandoffRunsOnceInsideWriter(t *testing.T) {
	for _, mode := range []string{"ready", "reader", "cancelled", "background", "deferred", "frozen", "cancelled writer", "race"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := retryMissedCoverageFixture(t)
			old := e.shortOffer
			draft := p.stageShortExploration(e, f, x, x.ObservedAtUnixMS, nil)
			next := draft.shortOffer
			if old == next || next == nil || !next.coverage.replaced {
				t.Fatal("missing draft")
			}
			w := learningWriter{ctx: t.Context()}
			w.stageCoverage(old, next)
			if old.claimedAt.Load() != 0 || len(w.replacements) != 1 {
				t.Fatal("draft changed published reservation")
			}
			store := p.collection.private.store
			var reader <-chan bool
			switch mode {
			case "reader":
				if !old.claim(t.Context(), old.issued+1) {
					t.Fatal("old offer no longer available")
				}
			case "cancelled":
				old.claimedAt.Store(-1)
			case "background":
				old.backgroundStarted.Store(true)
			case "deferred":
				old.deferredAt.Store(old.issued + 1)
			case "frozen":
				store = &stateStore{lifecycle: stateLifecycleFrozen}
			case "cancelled writer":
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				w.ctx = ctx
			case "race":
				done := make(chan bool, 1)
				reader = done
				go func() { done <- old.claim(t.Context(), old.issued+1) }()
			}
			if err := w.persist(store, p.cache, &runtimeEnhancementTargetLearningView{observedAt: x.ObservedAtUnixMS}); mode == "frozen" || mode == "cancelled writer" {
				if err == nil || old.claimedAt.Load() != 0 {
					t.Fatal("rejected writer consumed old reservation")
				}
				return
			} else if err != nil {
				t.Fatal(err)
			}
			if len(w.replacements) != 0 || old.claimedAt.Load() == 0 {
				t.Fatal("write did not retire predecessor")
			}
			canClaim := mode == "ready"
			if reader != nil {
				canClaim = !<-reader
			}
			w.sealCoverage()
			if next.claim(t.Context(), next.issued+1) != canClaim || next.claim(t.Context(), next.issued+2) || old.claim(t.Context(), old.issued+2) {
				t.Fatal("incorrect claim after handoff")
			}
		})
	}
}
