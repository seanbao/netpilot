package appservice

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// These tests hold the same gate used by a foreground telemetry update.
// No timing change is made to the SQLite transaction, observer or lease.
func TestLearningWriterOnlyBoundedPendingMayQueue(t *testing.T) {
	for _, mode := range []string{"original", "unbounded", "hook", "release", "cancel", "deadline", "revocation"} {
		t.Run(mode, func(t *testing.T) {
			svc, l, lease, q, _, clock := enhancementLearningFixture(t)
			defer svc.Close()
			store := svc.stateStore()
			facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "waiting:1")
			w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if mode == "hook" {
				ctx = RuntimeEnhancementSnapshotHookContext(ctx)
			}
			if mode == "unbounded" {
				ctx = context.Background()
			}
			pending := mode != "original"
			if mode == "deadline" {
				short, stop := context.WithTimeout(ctx, 5*time.Millisecond)
				defer stop()
				ctx = short
			}
			before := store.version
			old := l.private.cache.view.Load()
			store.mu.Lock()
			var once sync.Once
			release := func() { once.Do(store.mu.Unlock) }
			defer release()
			pass := make(chan struct{})
			var first sync.Once
			w.onCurrent = func() { first.Do(func() { close(pass) }) }
			var got RuntimeEnhancementTargetIngestResult
			var err error
			done := make(chan struct{})
			go func() {
				defer close(done)
				if pending {
					got, err = l.IngestPending(ctx, []RuntimeEnhancementTargetOutcomeWitness{w})
				} else {
					got, err = l.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{w})
				}
			}()
			select {
			case <-pass:
			case <-done:
				if mode != "deadline" {
					t.Fatal("didn't reach source", err)
				}
			case <-time.After(time.Second):
				t.Fatal("source blocked on state writer")
			}
			switch mode {
			case "release", "revocation", "cancel":
				select {
				case <-done:
					t.Fatal("lost the original transaction before the writer was available", err)
				case <-time.After(time.Millisecond):
				}
				if mode == "cancel" {
					cancel()
				}
				if mode == "revocation" {
					guard := beginRuntimeEnhancementAuthorityMutationLocked(store)
					delete(store.enhancementGrantCommitted, lease.Binding().RecordID)
					endRuntimeEnhancementAuthorityMutationLocked(store, guard)
				}
				release()
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("uncancellable writer")
			}
			release()
			if mode == "release" {
				if err != nil || got.Accepted != 1 || w.acknowledgements != 1 || store.version.Generation != before.Generation+1 {
					t.Fatal("missed handoff", err, got, w.acknowledgements)
				}
			} else {
				if err == nil || got.Accepted != 0 || w.acknowledgements != 0 || store.version != before || old != l.private.cache.view.Load() {
					t.Fatal("unexpected publication after denied admission", err, got, w.acknowledgements)
				}
				if mode == "hook" && !errors.Is(err, ErrRuntimeEnhancementControlBusy) {
					t.Fatal("lost one-shot classification", err)
				}
				if mode == "revocation" && lease.Current() {
					t.Fatal("revocation crossed waiting batch")
				}
			}
			if !store.mu.TryLock() {
				t.Fatal("failed writer leaked permit")
			}
			store.mu.Unlock()
		})
	}
}

func TestLearningWriterBackoffIsSharedAndBounded(t *testing.T) {
	const delay = 50 * time.Millisecond
	parent, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	svc, _, _, _, _, _ := enhancementLearningFixture(t)
	defer svc.Close()
	s := svc.stateStore()
	ctx, spent := ShareLearningWriterBackoff(parent, delay)
	s.mu.Lock()
	defer s.mu.Unlock()
	// Neither synchronous writes nor a snapshot hook can take the credit.
	for _, w := range []learningWriter{
		newLearningWriter(ctx, s, false),
		newLearningWriter(RuntimeEnhancementSnapshotHookContext(ctx), s, true),
	} {
		if w.remaining != 0 || w.lock(s) == nil || spent() != 0 {
			t.Fatal("unexpected scheduled wait")
		}
	}
	w := newLearningWriter(ctx, s, true)
	if err := w.lock(s); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("per-turn limit did not withdraw the queued writer", err)
	}
	if spent() != delay/2 || w.remaining > 0 || ctx.Err() != nil {
		t.Fatal("outer deadline or accounting changed", spent(), w.remaining)
	}
	if err := w.lock(s); err == nil || spent() != delay/2 {
		t.Fatal("a second persistence stage topped up this turn")
	}
	if next := ctx.Value(writerBackoffKey{}).(*writerBackoff); next.take() != 0 {
		t.Fatal("another batch reused an already charged wait")
	}
}

func TestLearningWriterOneWaiterForAllBatches(t *testing.T) {
	for _, delay := range []time.Duration{0, time.Millisecond, 50 * time.Millisecond, time.Hour} {
		ctx, spent := ShareLearningWriterBackoff(t.Context(), delay)
		b := ctx.Value(writerBackoffKey{}).(*writerBackoff)
		received := make(chan time.Duration, 32)
		for range cap(received) {
			go func() { received <- b.take() }()
		}
		var total time.Duration
		for range cap(received) {
			total += <-received
		}
		if total != min(delay/2, runtimeEnhancementExecutionCheckBudget) || spent() != 0 {
			t.Fatal("a reservation was doubled or charged without waiting", total, spent())
		}
	}
}

func TestStateLockCanceledWaiterLeavesNoOwner(t *testing.T) {
	var lock deadlineMutex
	lock.Lock()
	if lock.TryLock() {
		t.Fatal("second owner")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- lock.lockContext(ctx) }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("waiter survived cancellation")
	}
	lock.Unlock()
	if err := lock.lockContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled context got the turn", err)
	}
	if !lock.TryLock() {
		t.Fatal("leaked after cancellation")
	}
	lock.Unlock()
}

func TestLearningWriterHasOneBudgetAcrossPersistenceStages(t *testing.T) {
	svc, _, _, _, _, _ := enhancementLearningFixture(t)
	defer svc.Close()
	s := svc.stateStore()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	w := newLearningWriter(ctx, s, true)
	if w.remaining != runtimeEnhancementExecutionCheckBudget {
		t.Fatal(w.remaining)
	}
	s.mu.Lock()
	timer := time.AfterFunc(time.Millisecond, s.mu.Unlock)
	defer timer.Stop()
	if err := w.lock(s); err != nil {
		t.Fatal(err)
	}
	remaining := w.remaining
	if remaining >= runtimeEnhancementExecutionCheckBudget || remaining <= 0 {
		t.Fatal("first wait was uncharged", remaining)
	}
	if err := w.lock(s); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("second wait got a fresh turn", err)
	}
	if w.remaining > 0 {
		t.Fatal("queue time uncharged", w.remaining)
	}
	s.mu.Unlock()
}

// Hold the same publication gate through the pending writer's deadline.
// Readers must see only the previous, committed health until a retry
// commits the negative receipt. No release, sleep or poll on the read path.
func TestPendingWriterCannotBlockSelectionsOrPublishBeforeRetry(t *testing.T) {
	f := newSelectionFixture(t)
	f.clock.Add(300)
	f.sample(t, 0, "previous-good", "transport_closed", 2)
	current := f.query.Candidates[0].Identity
	if ranked, _ := f.prepare(t); ranked.OrderedCandidateIdentities[0] != current {
		t.Fatal("unexpected initial choice")
	}
	x := enhancementNonFlowSettlementFacts(f.lease, f.query, f.clock.Add(10), "pending-refusal")
	x.NativeChain = f.chains[current]
	w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: f.lease, current: true, facts: x}}
	rows := []RuntimeEnhancementTargetOutcomeWitness{w}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	cache := f.learner.private.cache
	old := cache.view.Load()
	store := f.learner.private.collection.private.store
	store.mu.Lock()
	var once sync.Once
	defer once.Do(store.mu.Unlock)
	const readers = 16
	selections := make(chan bool, readers)
	for range readers {
		go func() {
			r, ticket, err := f.learner.PrepareSelection(ctx, f.admission)
			selections <- err == nil && ticket != nil && ticket.Current() && len(r.OrderedCandidateIdentities) > 0 && r.OrderedCandidateIdentities[0] == current
		}()
	}
	trace := NewLearningBatch(1)
	expired := learningCounts.writerExpired.Load()
	res, err := f.learner.IngestPending(trace.Submit(ctx, 1), rows)
	if err == nil || res.Accepted != 0 || w.acknowledgements != 0 || cache.view.Load() != old || learningCounts.writerExpired.Load() != expired+1 {
		t.Fatal("pending receipt leaked through the held gate", res, err, w.acknowledgements)
	}
	for range readers {
		select {
		case ok := <-selections:
			if !ok {
				t.Fatal("reader lost the committed choice while the writer was held")
			}
		case <-ctx.Done():
			t.Fatal("reader blocked on publication")
		}
	}
	once.Do(store.mu.Unlock)
	res, err = f.learner.IngestPending(trace.Submit(ctx, 1), rows)
	if err != nil || res.Accepted != 1 || w.acknowledgements != 1 {
		t.Fatal("retry did not settle exactly once", res, err, w.acknowledgements)
	}
	trace.Retire(0, LearningConfirmed)
	trace.Publish()
	if got := trace.published; got.waits < 1 || got.timeouts != 1 || got.recovered != 1 || got.retried != 1 || got.original != 1 || got.closed[LearningConfirmed] != 1 {
		t.Fatalf("busy retry did not reconcile %+v", got)
	}
	if ranked, _ := f.prepare(t); ranked.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity {
		t.Fatal("next choice missed the committed failure")
	}
}

func TestLearningWriterRecoveryEdge(t *testing.T) {
	svc, _, _, _, _, _ := enhancementLearningFixture(t)
	defer svc.Close()
	store := svc.stateStore()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	b := NewLearningBatch(1)
	parent, spent := ShareLearningWriterBackoff(ctx, 50*time.Millisecond)
	w := newLearningWriter(b.Submit(parent, 1), store, true)
	store.mu.Lock()
	err := w.lock(store)
	wake := b.WriterReady()
	if !errors.Is(err, context.DeadlineExceeded) || wake == nil || spent() == 0 {
		store.mu.Unlock()
		t.Fatalf("not scheduled %v", err)
	}
	select {
	case <-wake:
		store.mu.Unlock()
		t.Fatal("spurious release")
	default:
	}
	store.mu.Unlock()
	select {
	case <-wake:
	case <-ctx.Done():
		t.Fatal("did not wake")
	}
	if !store.mu.TryLock() {
		t.Fatal("signal granted ownership")
	}
	store.mu.Unlock()
	b.Submit(ctx, 1)
	if b.WriterReady() != nil {
		t.Fatal("reused wake")
	}
}
func TestDeadlineMutexReleaseRace(t *testing.T) {
	var lock deadlineMutex
	for range 128 {
		lock.Lock()
		ready := make(chan (<-chan struct{}), 8)
		for range cap(ready) {
			go func() { ready <- lock.afterRelease() }()
		}
		lock.Unlock()
		for range cap(ready) {
			select {
			case <-(<-ready):
			case <-time.After(time.Second):
				t.Fatal("lost release")
			}
		}
		if lock.release.Load() != nil {
			t.Fatal("retained listener")
		}
	}
}

func TestLearningWriterBeforeDrain(t *testing.T) {
	s, _, _, _, _, _ := enhancementLearningFixture(t)
	defer s.Close()
	if s.LearningWriterRelease() != nil {
		t.Fatal("idle writer parked")
	}
	store := s.stateStore()
	store.mu.Lock()
	hint := s.LearningWriterRelease()
	other := s.LearningWriterRelease()
	store.mu.Unlock()
	if hint == nil || other != hint {
		t.Fatal("did not share the same release")
	}
	select {
	case <-hint:
	default:
		t.Fatal("waiting after release")
	}
	if !store.mu.TryLock() {
		t.Fatal("signal took ownership")
	}
	store.mu.Unlock()
}
