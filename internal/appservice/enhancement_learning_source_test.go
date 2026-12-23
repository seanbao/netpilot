package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"testing"
	"time"
)

func TestLearningSourcePreparationBoundedAndStillFenced(t *testing.T) {
	for _, mode := range []string{"contention", "unbounded", "cancel", "timeout", "invalid", "changed_after"} {
		t.Run(mode, func(t *testing.T) {
			svc, l, _, _, r, _ := enhancementLearningFixture(t)
			t.Cleanup(func() { _ = svc.Close() })
			c := l.private.collection
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			if mode == "unbounded" {
				ctx = context.Background()
			}
			if mode == "cancel" {
				cancel()
			}
			calls := 0
			r.onSource = func(check context.Context) {
				calls++
				bounded := RuntimeEnhancementExecutionSourceMayWait(check)
				if bounded == (mode == "unbounded") {
					t.Fatalf("wrong wait permission %v", bounded)
				}
				if deadline, ok := check.Deadline(); !ok || time.Until(deadline) > runtimeEnhancementExecutionCheckBudget {
					t.Fatal("source wait escaped check budget")
				}
				switch mode {
				case "contention", "unbounded":
					if !bounded {
						r.sourceErr = context.DeadlineExceeded
					}
				case "timeout":
					<-check.Done()
				case "invalid":
					r.sourceErr = ErrRuntimeCatalogSource
				case "changed_after":
					if calls == 2 {
						r.sourceErr = ErrRuntimeCatalogSource
					}
				}
			}
			got, err := svc.PrepareRuntimeEnhancementTargetLearning(ctx, c)
			if mode == "contention" {
				if got == nil || err != nil || calls != 2 {
					t.Fatal(got, err, calls)
				}
				return
			}
			if got != nil || err == nil {
				t.Fatal("lost authority issue", got, err)
			}
			if mode == "cancel" && calls != 0 || mode == "changed_after" && calls != 2 {
				t.Fatal("wrong boundary", calls)
			}
			r.onSource, r.sourceErr = nil, nil
			if valid := c.Current(); valid == (mode == "invalid" || mode == "changed_after") {
				t.Fatal("incorrect permanent retirement", valid)
			}
		})
	}
}

type learningDeadlineWitness struct {
	*enhancementLearningTestWitness
	seen   int
	failed bool
}

func (w *learningDeadlineWitness) CurrentForLearning(ctx context.Context, owner RuntimeEnhancementTargetOutcomeWitness) bool {
	if owner != w {
		return owner.Current()
	}
	deadline, ok := ctx.Deadline()
	w.seen++
	w.failed = w.failed || !ok || time.Until(deadline) > runtimeEnhancementExecutionCheckBudget
	return w.current && ctx.Err() == nil
}

func TestLearningSourceIngestSharedChecks(t *testing.T) {
	svc, l, lease, q, r, clock := enhancementLearningFixture(t)
	t.Cleanup(func() { _ = svc.Close() })
	now := clock.Add(10)
	facts := enhancementNonFlowSettlementFacts(lease, q, now, "native:busy")
	w := &learningDeadlineWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	r.onSource = func(ctx context.Context) {
		if RuntimeEnhancementExecutionSourceMayWait(ctx) {
			r.sourceErr = nil
		} else {
			r.sourceErr = context.DeadlineExceeded
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	result, err := l.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || result.Accepted != 1 || w.seen < 4 || w.failed {
		t.Fatal(result, err, w.seen, w.failed)
	}
	if l.Current() || lease.Current() {
		t.Fatal("ordinary Current waited for a busy source")
	}
	r.onSource, r.sourceErr = nil, nil
	if !l.Current() || !lease.Current() {
		t.Fatal("temporary contention consumed original authority")
	}
}

func TestLearningSourceBudgetDoesNotRenewPerRow(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	checks := newLearningSourceChecks(ctx)
	if checks.check(func(c context.Context) bool { <-c.Done(); return true }) {
		t.Fatal("overdue validation was accepted")
	}
	for i := 0; i < 64; i++ {
		if !checks.check(func(c context.Context) bool { _, waiting := c.Deadline(); return !waiting }) {
			t.Fatal("row obtained a new wait budget", i)
		}
	}
	cancel()
	if checks.check(func(context.Context) bool { t.Fatal("cancelled operation checked another row"); return true }) {
		t.Fatal("cancelled operation succeeded")
	}
}

// The pre-optimization encoding is an oracle only. Sort the detached records
// by the complete JSON keys, including escaped text and optional dimensions.
func learningProjectionReference(view *runtimeEnhancementTargetLearningView) *runtimeEnhancementTargetCacheState {
	v := &runtimeEnhancementTargetCacheState{SchemaVersion: 1, ObservedAtUnixMS: view.observedAt, DiscardThroughUnixMS: view.discardThrough, Barriers: append([]runtimeEnhancementTargetClearBarrier{}, view.barriers...)}
	for key, e := range view.entries {
		v.Entries = append(v.Entries, runtimeEnhancementTargetCacheStoredEntry{ShortBudget: e.shortBudget, PassiveQualification: e.passiveQualification, Key: key, Candidates: e.candidates, Snapshot: e.snapshot, LastUsedUnixMS: e.lastUsed, UDPTransfer: e.udpTransfer, Transfer: e.transfer, Adoptions: cloneScopedAdoptions(e.adoptions), DatagramAttempts: cloneScopedDatagramAttempts(e.datagramAttempts), DatagramAttemptsTruncated: e.datagramAttemptsTruncated})
	}
	sort.Slice(v.Entries, func(i, j int) bool {
		a, _ := json.Marshal(v.Entries[i].Key)
		b, _ := json.Marshal(v.Entries[j].Key)
		return string(a) < string(b)
	})
	return cloneRuntimeEnhancementTargetCacheState(v)
}
func learningProjectionFixture(size int) *runtimeEnhancementTargetLearningView {
	raw := scopedCacheFullGraphFixture()
	seed := raw.Entries[0]
	raw.Entries = nil
	for i := 0; i < size; i++ {
		row := seed
		row.Key.OriginalAdapter = fmt.Sprintf("代理-%d&<>", i%9)
		row.Key.CandidateWindow = uint16(i % 13)
		row.Key.Target.Value = fmt.Sprintf("scope-%d.example", i)
		raw.Entries = append(raw.Entries, row)
	}
	return newRuntimeEnhancementTargetLearningStore(raw).view.Load()
}
func TestLearningCacheProjectionKeepsExactStoredOrder(t *testing.T) {
	for _, size := range []int{0, 1, 64, 256} {
		view := learningProjectionFixture(size)
		for k, e := range view.entries {
			e.order = ""
			view.entries[k] = e
			break
		}
		got, want := runtimeEnhancementTargetCacheStateFromView(view), learningProjectionReference(view)
		if !reflect.DeepEqual(got, want) {
			t.Fatal("saved cache differs", size)
		}
		mutateScopedCacheLeaves(reflect.ValueOf(got))
		if !reflect.DeepEqual(runtimeEnhancementTargetCacheStateFromView(view), want) {
			t.Fatal("saved graph aliased live state", size)
		}
	}
}
func BenchmarkLearningCacheProjection(b *testing.B) {
	view := learningProjectionFixture(128)
	for _, tc := range []struct {
		name string
		fn   func(*runtimeEnhancementTargetLearningView) *runtimeEnhancementTargetCacheState
	}{{"reference", learningProjectionReference}, {"cached", runtimeEnhancementTargetCacheStateFromView}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = tc.fn(view)
			}
		})
	}
}

func TestLearningWriterContentionOnlyForSnapshotHooks(t *testing.T) {
	svc, learner, lease, _, reader, _ := enhancementLearningFixture(t)
	t.Cleanup(func() { _ = svc.Close() })
	store, cache := svc.stateStore(), learner.private.cache
	req := enhancementCollectionRequest(t, svc, lease.Binding().ProfileID)
	parent, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	hook := RuntimeEnhancementSnapshotHookContext(parent)
	for _, tc := range []struct {
		ctx  context.Context
		want error
	}{{parent, context.DeadlineExceeded}, {hook, ErrRuntimeEnhancementControlBusy}} {
		store.mu.Lock()
		_, collectionErr := svc.PrepareRuntimeEnhancementExecutionCollection(tc.ctx, req)
		_, prepareErr := svc.PrepareRuntimeEnhancementTargetLearning(tc.ctx, learner.private.collection)
		persistErr := persistRuntimeEnhancementTargetLearningView(tc.ctx, store, cache, cache.view.Load())
		store.mu.Unlock()
		cache.mu.Lock()
		_, ingestErr := learner.Ingest(tc.ctx, nil)
		_, retireErr := learner.RetireTransferChains(tc.ctx, nil)
		cache.mu.Unlock()
		for _, e := range []error{collectionErr, prepareErr, persistErr, ingestErr, retireErr} {
			if e != tc.want {
				t.Fatal("wrong lock classification", e, tc.want)
			}
		}
		if !learner.Current() || !lease.Current() {
			t.Fatal("writer contention retired valid custody")
		}
	}
	reader.sourceErr = ErrRuntimeCatalogSource
	if l, err := svc.PrepareRuntimeEnhancementTargetLearning(hook, learner.private.collection); l != nil || err != ErrRuntimeEnhancementTargetLearning {
		t.Fatal("actual source loss was relabeled as writer contention", err)
	}
	cancel()
	if scopedWriterContention(hook) != context.Canceled {
		t.Fatal("retry would mask cancellation")
	}
}

func TestPendingSourceLossBeforeAndAfterWriteHasNoACK(t *testing.T) {
	for _, after := range []bool{false, true} {
		t.Run(fmt.Sprint("after=", after), func(t *testing.T) {
			svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
			t.Cleanup(func() { _ = svc.Close() })
			facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "pending-source-recheck")
			w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
			calls := 0
			w.onCurrent = func() {
				calls++
				events, _ := enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
				if after && events > 0 || !after && calls == 3 {
					w.current = false
				}
			}
			counts := map[string]int64{}
			AppendLearningCounts(counts)
			field := "learningBeforeWrite"
			if after {
				field = "learningAfterWrite"
			}
			start := counts[field]
			res, err := learner.IngestPending(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			AppendLearningCounts(counts)
			events, _ := enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
			if err != ErrRuntimeEnhancementObservationPending || res.Accepted != 0 || w.acknowledgements != 0 || (events > 0) != after || counts[field] <= start {
				t.Fatal("late loss misclassified or acknowledged", calls, events, res, err, counts)
			}
			w.current, w.onCurrent = true, nil
			res, err = learner.IngestPending(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			events, _ = enhancementNonFlowRetainedCounts(svc.stateStore(), facts.AttemptID)
			if err != nil || events != 1 || w.acknowledgements != 1 {
				t.Fatal("original retry did not settle exactly once", res, events, w.acknowledgements, err)
			}
		})
	}
}

func TestScopedSelectionContextBorrowsOnlyTighterCallerDeadline(t *testing.T) {
	background := context.Background()
	ordinary, end := scopedSelectionCheckContext(background)
	end()
	if ordinary != background || RuntimeEnhancementExecutionSourceMayWait(ordinary) {
		t.Fatal("one-shot read received wait permission")
	}
	capped, cancel := enhancementCheckContext(ordinary)
	if RuntimeEnhancementExecutionSourceMayWait(capped) {
		t.Fatal("internal timeout became permission")
	}
	nested, release := enhancementCheckContext(capped)
	release()
	if nested != capped || capped.Err() != nil {
		t.Fatal("nested check created or cancelled a lifetime")
	}
	cancel()
	if nested.Err() != context.Canceled {
		t.Fatal("lost cancellation")
	}
	parent, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	limited, finish := scopedSelectionCheckContext(parent)
	defer finish()
	deadline, ok := limited.Deadline()
	if !ok || time.Until(deadline) > runtimeEnhancementExecutionCheckBudget || !RuntimeEnhancementExecutionSourceMayWait(limited) {
		t.Fatal("lost selection time bound or original intent")
	}
	borrowed, closeCheck := scopedSelectionCheckContext(limited)
	closeCheck()
	if borrowed != limited || limited.Err() != nil {
		t.Fatal("nested ticket lost original lifetime")
	}
	stop()
	if borrowed.Err() != context.Canceled {
		t.Fatal("parent cancellation lost")
	}
}
