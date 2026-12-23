package appservice

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

type gatedOrdinaryWitness struct {
	*ordinaryObservationTestWitness
	ready chan struct{}
	once  sync.Once
}

func (w *gatedOrdinaryWitness) Facts() RuntimeOrdinaryTargetObservationFacts {
	f := w.ordinaryObservationTestWitness.Facts()
	w.once.Do(func() { close(w.ready) })
	return f
}

func TestOrdinaryWriterWaitsOnlyForPendingOriginal(t *testing.T) {
	for _, scenario := range []string{"release", "interactive", "expiry", "cancel", "replace", "busy", "unbounded"} {
		t.Run(scenario, func(t *testing.T) {
			svc, w, now := newOrdinaryObservationFixture(t, nil)
			store := svc.stateStore()
			if scenario == "replace" {
				w.changeAfter = 1
			}
			captured := &gatedOrdinaryWitness{ordinaryObservationTestWitness: w, ready: make(chan struct{})}
			batch := []RuntimeOrdinaryTargetObservationWitness{captured}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			at := time.UnixMilli(now)
			clock := func() time.Time { return at }
			switch scenario {
			case "unbounded":
				ctx = t.Context()
			case "interactive":
				clock = nil
			case "expiry":
				clock = func() time.Time { return time.UnixMilli(w.source.ValidUntilUnixMS) }
			}
			before := store.versionLocked()
			store.mu.Lock()
			release := sync.OnceFunc(store.mu.Unlock)
			defer release()
			var got RuntimeTargetReportResult
			var err error
			done := make(chan struct{})
			go func() { defer close(done); got, err = svc.reportOrdinary(ctx, batch, at, clock) }()
			select {
			case <-captured.ready:
			case <-time.After(time.Second):
				t.Fatal("native pre-read blocked on storage")
			}
			switch scenario {
			case "cancel":
				cancel()
			case "release", "replace", "expiry":
				select {
				case <-done:
					t.Fatal("pending batch dropped rather than queued", err)
				case <-time.After(2 * time.Millisecond):
				}
				release()
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("writer ignored bounded wait")
			}
			release()
			if scenario == "release" {
				if err != nil || got.AcceptedCount != 1 || store.versionLocked().Generation != before.Generation+1 {
					t.Fatal("pending original did not commit once", got, err)
				}
				return
			}
			if got.AcceptedCount != 0 || got.DuplicateCount != 0 || store.versionLocked() != before || store.state.RuntimeTargetLearning != nil {
				t.Fatal("unexpected state or acknowledgment", scenario, got, err)
			}
			switch scenario {
			case "interactive", "unbounded", "busy":
				if !errors.Is(err, ErrRuntimeOrdinaryObservationBusy) {
					t.Fatal("lost busy reason", err)
				}
			case "expiry":
				if err != nil || got.RejectedCount != 1 {
					t.Fatal("renewed original source on writer entry", got, err)
				}
			case "replace":
				if !errors.Is(err, ErrRuntimeOrdinaryTargetObservation) {
					t.Fatal("source replacement lost", err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatal("writer ignored cancellation", err)
				}
			}
		})
	}
}

func TestOrdinaryMixedDuplicateRetainsPostCommitGuard(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, original, now := newOrdinaryObservationFixture(t, store)
	submit := func(ws ...RuntimeOrdinaryTargetObservationWitness) (RuntimeTargetReportResult, error) {
		return svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), ws, time.UnixMilli(now))
	}
	if r, err := submit(original); err != nil || r.AcceptedCount != 1 {
		t.Fatal(r, err)
	}
	fresh := *original
	fresh.facts = cloneOrdinaryFacts(original.facts)
	fresh.facts.Event.AttemptID = "fresh:1"
	original.reads, original.changeAfter = 0, 2
	before := store.versionLocked()
	got, err := submit(original, &fresh)
	if !errors.Is(err, ErrRuntimeOrdinaryTargetObservation) || len(got.Receipts) != 0 || store.versionLocked().Generation != before.Generation+1 {
		t.Fatal("an old duplicate crossed an intervening source change during another row's commit", got.DuplicateCount, err)
	}
	original.changeAfter = 0
	confirmed := store.versionLocked()
	got, err = submit(original, &fresh)
	if err != nil || got.DuplicateCount != 2 || store.versionLocked() != confirmed || len(store.state.RuntimeTargetLearning.RecentEvents) != 2 {
		t.Fatal("retry rewrote a committed batch", got, err)
	}
}

func TestOrdinaryWriterDeferredFailureAndPendingBaseline(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, w, now := newOrdinaryObservationFixture(t, store)
	before := cloneStateFile(store.state)
	version := store.versionLocked()
	fault := errors.New("previous deferred runtime save")
	store.mu.Lock()
	store.runtimeSaveErr = fault
	store.mu.Unlock()
	report := func() (RuntimeTargetReportResult, error) {
		return svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	}
	if r, err := report(); !errors.Is(err, fault) || r.AcceptedCount != 0 || !reflect.DeepEqual(store.state, before) || store.versionLocked() != version {
		t.Fatal("deferred failure overwritten", r, err)
	}
	store.mu.Lock()
	store.lastRuntimeSaveAt = time.Now()
	err = store.mutateAndSaveRuntimeLocked(func() {})
	pending := store.runtimeSavePending
	store.mu.Unlock()
	if err != nil || !pending {
		t.Fatal("expected pending baseline", err)
	}
	if r, err := report(); err != nil || r.AcceptedCount != 1 {
		t.Fatal(r, err)
	}
	store.mu.Lock()
	pending = store.runtimeSavePending || store.runtimeSaveBaseline != nil
	after := store.versionLocked()
	store.mu.Unlock()
	if pending || after.Generation != version.Generation+1 {
		t.Fatal("deferred baseline left pending or version advanced twice")
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	defer fresh.Close()
	if reopened.versionLocked() != after || len(reopened.state.RuntimeTargetLearning.RecentEvents) != 1 {
		t.Fatal("lost report at actual restart")
	}
}

func TestOrdinaryDeadlineIsDistinctFromWitnessLoss(t *testing.T) {
	svc, w, _ := newOrdinaryObservationFixture(t, nil)
	ctx, cancel := context.WithDeadline(t.Context(), time.Unix(1, 0))
	defer cancel()
	batch := []RuntimeOrdinaryTargetObservationWitness{w}
	before := map[string]int64{}
	AppendLearningCounts(before)
	if _, err := svc.ReportPendingOrdinaryObservations(ctx, batch); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("lost expired context", err)
	}
	w.live = false
	if _, err := svc.ReportPendingOrdinaryObservations(t.Context(), batch); !errors.Is(err, ErrRuntimeOrdinaryObservationUnconfirmed) {
		t.Fatal("lost source withdrawal", err)
	}
	after := map[string]int64{}
	AppendLearningCounts(after)
	if after["ordinaryDeadline"] != before["ordinaryDeadline"]+1 || after["ordinaryUnconfirmed"] != before["ordinaryUnconfirmed"]+1 || after["ordinaryCommitted"] != before["ordinaryCommitted"] {
		t.Fatal("incorrect pending batch diagnostic counters")
	}
}
