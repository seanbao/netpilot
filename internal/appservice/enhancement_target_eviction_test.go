package appservice

import (
	"fmt"
	"testing"
	"time"
)

// Four legal batches fill the real Core history. The next eviction must
// block the missing proof without cancelling unrelated in-flight requests.
func TestScopedEvictionOnlyFencesForgottenReceipts(t *testing.T) {
	for _, sameTick := range []bool{false, true} {
		t.Run(fmt.Sprintf("same-ms=%v", sameTick), func(t *testing.T) {
			svc, l, lease, q, _, clock := enhancementLearningFixture(t)
			at := clock.Add(10)
			outcome := func(target, id string, when int64) *enhancementLearningTestWitness {
				query := q
				query.Target.Identity.Value = target
				return &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{
					Query: query, CandidateIdentity: query.Candidates[1].Identity, AttemptID: id, Kind: "adapter_error", ErrorKind: "connection_refused",
					StartedAtUnixMS: when - 5, ObservedAtUnixMS: when, ElapsedMS: 5}}
			}
			for i := 0; i < maxRuntimeEnhancementTargetPairs; i += 64 {
				batch := make([]RuntimeEnhancementTargetOutcomeWitness, 64)
				for j := range batch {
					batch[j] = outcome(fmt.Sprintf("target-%03d.example", i+j), fmt.Sprintf("synthetic:%d", i+j), at)
				}
				if got, err := l.Ingest(t.Context(), batch); err != nil || got.Accepted != len(batch) {
					t.Fatal("fill", i, got, err)
				}
			}
			before := l.private.cache.view.Load()
			if len(before.entries) != maxRuntimeEnhancementTargetPairs {
				t.Fatal(len(before.entries))
			}
			when := at
			if !sameTick {
				when = clock.Add(1)
			}
			incoming := outcome("first.example", "synthetic:new", when)
			got, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{incoming})
			if err != nil || got.Accepted != 1 {
				t.Fatal("eviction", got, err)
			}
			view := l.private.cache.view.Load()
			if len(view.entries) != maxRuntimeEnhancementTargetPairs || len(svc.stateStore().state.RuntimeScopedTargetCache.Entries) != len(view.entries) {
				t.Fatal("postcommit publication recreated a pruned or phantom key", len(view.entries))
			}
			if _, ok := l.Read(lease, incoming.facts.Query, when); !ok {
				t.Fatal("staged real failure lost tie with an older record")
			}
			var removed, retained *enhancementLearningTestWitness
			for i := 0; i < maxRuntimeEnhancementTargetPairs; i++ {
				candidate := outcome(fmt.Sprintf("target-%03d.example", i), fmt.Sprintf("synthetic:%d", i), at)
				key, ok := l.private.key(lease, candidate.facts.Query, when)
				if !ok {
					t.Fatal("invalid original")
				}
				_, exists := view.entries[key]
				if exists {
					retained = candidate
				} else {
					removed = candidate
				}
				if selectionViewAllowsIssued(view, key, at) != exists {
					t.Errorf("eviction fence changed unrelated decisions, retained=%v", exists)
					break
				}
			}
			if t.Failed() {
				return
			}
			if removed == nil || retained == nil {
				t.Fatal("missing control")
			}
			late := outcome(retained.facts.Query.Target.Identity.Value, "synthetic:late", at)
			clock.Add(1)
			got, err = l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{removed, late})
			if err != nil || got.Accepted != 1 || got.Ignored != 1 {
				t.Fatal("replayed a missing receipt or lost unrelated evidence", got, err)
			}
			if _, ok := l.Read(lease, removed.facts.Query, clock.Load()); ok {
				t.Fatal("evicted receipt revived")
			}
			cold := newRuntimeEnhancementTargetLearningStore(svc.stateStore().state.RuntimeScopedTargetCache).view.Load()
			key, _ := l.private.key(lease, late.facts.Query, clock.Load())
			if selectionViewAllowsIssued(cold, key, at) {
				t.Fatal("restart minted a RAM-only exception to the global replay watermark")
			}
			if len(before.entries) != maxRuntimeEnhancementTargetPairs || before.discardThrough != 0 {
				t.Fatal("edited published predecessor")
			}
		})
	}
}

func TestScopedEvictionWindowDropsOnlyOldExceptions(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	key, _ := l.private.key(lease, q, clock.Load())
	start := clock.Load()
	view := &runtimeEnhancementTargetLearningView{discardThrough: start}
	for i := 1; i <= maxRuntimeEnhancementTargetPairs+3; i++ {
		prior := view
		view = prior.successor(start + int64(i))
		view.recordEvictions([]string{fmt.Sprintf("unrelated-%d", i)}, view.observedAt)
		if prior.discardThrough != view.observedAt-1 || len(view.evictions.rows) > maxRuntimeEnhancementTargetPairs {
			t.Fatal("unbounded or mutating eviction history")
		}
	}
	if view.allowsIssued(key, start+3) || !view.allowsIssued(key, start+4) {
		t.Fatal("retired compacted time granted an exception, or a known interval rejected")
	}
	view.discardThrough++
	if view.allowsIssued(key, start+4) {
		t.Fatal("historical window overrode an unknown barrier")
	}
	view.recordEvictions([]string{"next"}, view.discardThrough+1)
	if view.allowsIssued(key, start+4) {
		t.Fatal("new eviction forgot previous unknown barrier")
	}
}

// Admission occurs between two evictions. The fresh connection has not
// produced its first receipt, so its own cache entry is still absent.
func TestScopedEvictionPreservesNewAdmissionBeforeFirstReceipt(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	now := clock.Add(100)
	p := l.private
	key, ok := p.key(lease, q, now)
	if !ok {
		t.Fatal("target key")
	}
	e, err := p.newEntry(key, q, now)
	if err != nil {
		t.Fatal(err)
	}
	view := p.cache.view.Load().successor(now)
	view.recordEvictions([]string{e.order}, now)
	p.cache.view.Store(view)
	if view.allowsIssued(key, now) || !view.allowsIssued(key, now+1) {
		t.Fatal("first eviction fence")
	}
	f := scopedTransferOpened(t, l, lease, q, clock, "fresh", q.Candidates[1].Identity, nil)
	started := f.private.facts.StartedAtUnixMS
	if f.private.key != key || started <= now || !f.Current() {
		t.Fatal("missing fresh opaque admission")
	}
	next := view.successor(clock.Add(1))
	next.recordEvictions([]string{"other"}, next.observedAt)
	p.cache.view.Store(next)
	if next.allowsIssued(key, started) {
		t.Fatal("a timestamp alone manufactured a new admission")
	}
	if !f.Current() || f.TerminalRejection() != RuntimeTerminalUnconfirmed {
		t.Fatal("evicting B revoked a fresh, in-flight first receipt of A")
	}
	cold := runtimeEnhancementTargetLearningView{discardThrough: next.discardThrough}
	if cold.allowsAfterEviction(key, started, f.private) {
		t.Fatal("restart waived the global barrier")
	}
	newer := next.successor(clock.Load() + 1)
	newer.recordEvictions([]string{e.order}, newer.observedAt)
	if newer.allowsAfterEviction(key, started, f.private) {
		t.Fatal("later eviction of A allowed old receipt")
	}
	terminal := scopedTerminalFacts(f, 110*time.Millisecond)
	clock.Store(terminal.ObservedAtUnixMS)
	result, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}})
	if err != nil || result.Accepted != 1 || !f.TerminalSettled() {
		t.Fatal("fresh receipt lost", result, err)
	}
}

func TestTerminalRejectionRequiresAnIrreversibleBarrier(t *testing.T) {
	for _, kind := range []string{"busy", "early", "revoked", "cleared", "expired", "evicted", "other"} {
		t.Run(kind, func(t *testing.T) {
			_, l, lease, q, _, clock := enhancementLearningFixture(t)
			f := scopedTransferOpened(t, l, lease, q, clock, "test-close", q.Candidates[0].Identity, nil)
			p := f.private
			now := clock.Load()
			view := p.learner.cache.view.Load().successor(now)
			want := RuntimeTerminalUnconfirmed
			switch kind {
			case "busy":
				if !p.learner.cache.mu.TryLock() {
					t.Fatal("setup")
				}
				defer p.learner.cache.mu.Unlock()
			case "revoked":
				lease.private.observationRetired.Store(true)
				want = RuntimeTerminalRevoked
			case "cleared":
				view.barriers = append(view.barriers, runtimeEnhancementTargetClearBarrier{ProfileID: p.key.Scope.ProfileID, Target: p.key.Target, ClearedAtUnixMS: now})
				want = RuntimeTerminalCleared
			case "evicted":
				e, err := l.private.newEntry(p.key, p.facts.Query, now)
				if err != nil {
					t.Fatal(err)
				}
				view.recordEvictions([]string{e.order}, now)
				want = RuntimeTerminalEvicted
			case "other":
				view.recordEvictions([]string{"other"}, now)
			case "early":
				clock.Store(p.positiveUntil - 1)
			case "expired":
				clock.Store(p.positiveUntil)
				want = RuntimeTerminalWindowElapsed
			}
			p.learner.cache.view.Store(view)
			if got := f.TerminalRejection(); got != want || f.TerminalSettled() {
				t.Fatalf("got %d want %d, ack=%v", got, want, f.TerminalSettled())
			}
		})
	}
}
