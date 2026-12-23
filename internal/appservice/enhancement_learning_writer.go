package appservice

import (
	"context"
	"sync/atomic"
	"time"
)

type writerBackoffKey struct{}

type writerBackoff struct {
	limit time.Duration
	taken atomic.Bool
	spent atomic.Int64
}

// ShareLearningWriterBackoff lets the async consumer spend at most half its
// next retry delay in the existing FIFO instead of throwing away a prepared
// batch and revalidating it immediately after the current owner finishes.
// The returned duration must be deducted from that retry. A whole worker
// turn, including any companion flush, gets at most one such wait.
func ShareLearningWriterBackoff(ctx context.Context, delay time.Duration) (context.Context, func() time.Duration) {
	credit := &writerBackoff{limit: min(delay/2, runtimeEnhancementExecutionCheckBudget)}
	return context.WithValue(ctx, writerBackoffKey{}, credit), func() time.Duration {
		return time.Duration(credit.spent.Load())
	}
}

func (b *writerBackoff) take() time.Duration {
	if b != nil && b.limit > 0 && b.taken.CompareAndSwap(false, true) {
		return b.limit
	}
	return 0
}

// Only the asynchronous owner of a finite batch can queue for the state
// writer. The three possible writes share one allowance. A snapshot hook
// already runs under an external control request and must remain one-shot.
type learningWriter struct {
	replacements []coverageHandoff
	interactions []interactionWrite // Only for the authenticated passive qualification transaction.
	pending      bool
	ctx          context.Context
	remaining    time.Duration
	head         *runtimeEnhancementAuthorityHead
	fence        uint64
}

func newLearningWriter(ctx context.Context, store *stateStore, pending bool) learningWriter {
	w := learningWriter{ctx: ctx, pending: pending}
	hook, _ := ctx.Value(scopedSnapshotHookKey{}).(bool)
	if !pending || hook || store == nil || store.runtimeAuthority == nil {
		return w
	}
	if _, ok := ctx.Deadline(); !ok {
		return w
	}
	w.fence = store.runtimeAuthority.fence.Load()
	if head, current := readRuntimeEnhancementAuthority(store); current {
		w.head = head
		w.remaining = runtimeEnhancementExecutionCheckBudget
	}
	return w
}

// A context-limited wait only grants access to state. It cannot authorize
// a stale publication. Check the original configuration fence even if the
// writer was available by the time the detached projection was ready.
func (w *learningWriter) lock(store *stateStore) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if !store.mu.TryLock() {
		if w.remaining <= 0 {
			if w.pending {
				learningCounts.writerDeferred.Add(1)
			}
			return scopedWriterContention(w.ctx)
		}
		learningCounts.writerQueued.Add(1)
		// A snapshot hook, unbounded call or already spent batch cannot
		// reach here. The parent deadline always wins. Charge only time
		// actually used past the ordinary allowance, including cancellation.
		backoff, _ := w.ctx.Value(writerBackoffKey{}).(*writerBackoff)
		extra := backoff.take()
		allowed := w.remaining + extra
		start := time.Now()
		ctx, cancel := context.WithDeadline(w.ctx, start.Add(allowed))
		err := store.mu.lockContext(ctx)
		elapsed := time.Since(start)
		recordWriterWait(w.ctx, elapsed, err != nil || elapsed >= allowed)
		cancel()
		if extra > 0 && elapsed > w.remaining {
			backoff.spent.Store(int64(min(extra, elapsed-w.remaining)))
		}
		w.remaining -= elapsed
		if err != nil {
			learningCounts.writerExpired.Add(1)
			return err
		}
		if elapsed >= allowed {
			learningCounts.writerExpired.Add(1)
			store.mu.Unlock()
			return scopedWriterContention(w.ctx)
		}
		learningCounts.writerAcquired.Add(1)
	}
	if err := w.ctx.Err(); err != nil {
		store.mu.Unlock()
		return err
	}
	if w.head != nil {
		head, current := readRuntimeEnhancementAuthority(store)
		if !current || store.runtimeAuthority.fence.Load() != w.fence || head.version.Generation < w.head.version.Generation ||
			head != w.head && !runtimeEnhancementAuthorityFactsEqual(w.head, head) {
			store.mu.Unlock()
			learningCounts.writerFenced.Add(1)
			return ErrRuntimeEnhancementObservationPending
		}
	}
	return nil
}

type interactionWrite struct {
	row interactionRow
	key runtimeEnhancementLearningKey
}

// The source can change while the receipt waits for SQLite. An unconfirmed
// preference is dropped without blocking settlement of unrelated observations.
func (w *learningWriter) qualifiedInteractions(store *stateStore, now int64) []interactionRow {
	if len(w.interactions) == 0 {
		return nil
	}
	rows := make([]interactionRow, 0, len(w.interactions))
	for _, update := range w.interactions {
		k, r := update.key, update.row
		if r.winner != "" {
			expiry, ok := store.committedPriorExpiry(r.profile, r.grant, k.Scope.Lineage, k.Scope.ConfigurationRevision, r.expires, now)
			if !ok || !scopedTransferControlEnabled(store, r.profile, k.Target) {
				continue
			}
			r.expires = expiry
			r.aliasUntil = min(r.aliasUntil, expiry)
		}
		rows = append(rows, r)
	}
	return rows
}
