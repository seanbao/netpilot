package appservice

import (
	"context"
	"math/bits"
	"sync/atomic"
	"time"
)

// One controller dequeue has at most 64 original positions. Retry prefixes,
// lane changes and compaction carry those positions, never a new batch ID.
// This is anonymous control-plane accounting, not a commit cursor. It holds
// no interface, address, per-target ID, profile, clock or receipt.
type LearningDisposition uint8

const (
	LearningPending   LearningDisposition = iota
	LearningConfirmed                     // A per-carrier settlement scalar was observed.
	LearningReturned                      // No per-carrier acknowledgement exists for this row.
	LearningExpired
	LearningWithdrawn
	LearningRejected
	LearningUnconfirmed
	learningDispositions
)

type batchTotals struct {
	batches, combined, finished, original, submitted, retried, splits, rotations int64
	queued, waits, timeouts, recovered, waitMicros                               int64
	closed                                                                       [learningDispositions]int64
}
type batchSummary struct {
	batchTotals
	id int64
}
type batchTraceKey struct{}
type LearningBatch struct {
	// Single writer: only the control owner and its synchronous Ingest.
	id               int64
	seen, ended      uint64
	ready            <-chan struct{}
	total, published batchTotals
}

var nextBatchID atomic.Int64
var receiptTotals atomic.Pointer[receiptSnapshot]

// One publication covers the totals and their matching queue history. The
// latter is copied only when a queued batch finishes, never for each row.
// Unrelated single-row successes cannot evict evidence of a wait.
type receiptSnapshot struct {
	batchTotals
	recent *[32]*batchSummary
}

func (s *receiptSnapshot) pushQueued(batch *batchSummary) {
	rows := new([32]*batchSummary)
	if s.recent != nil {
		copy(rows[1:], s.recent[:])
	}
	rows[0] = batch
	s.recent = rows
}

func NewLearningBatch(n int) *LearningBatch {
	if n <= 0 || n > 64 {
		return nil
	}
	b := &LearningBatch{id: nextBatchID.Add(1)}
	b.total.batches, b.total.original = 1, int64(n)
	if n > 1 {
		b.total.combined = 1
	}
	return b
}

func (b *LearningBatch) Submit(ctx context.Context, positions uint64) context.Context {
	if b == nil {
		return ctx
	}
	b.ready = nil
	positions &= (uint64(1)<<uint(b.total.original) - 1) &^ b.ended
	b.total.submitted += int64(bits.OnesCount64(positions))
	b.total.retried += int64(bits.OnesCount64(positions & b.seen))
	b.seen |= positions
	return context.WithValue(ctx, batchTraceKey{}, b)
}

func (b *LearningBatch) Retire(i uint8, status LearningDisposition) {
	if b == nil || int64(i) >= b.total.original || status <= LearningPending || status >= learningDispositions {
		return
	}
	bit := uint64(1) << i
	if b.ended&bit != 0 {
		return
	}
	b.ended |= bit
	b.total.closed[status]++
}
func (b *LearningBatch) Split() {
	if b != nil {
		b.total.splits++
	}
}
func (b *LearningBatch) Rotate() {
	if b != nil {
		b.total.rotations++
	}
}

// WriterReady is a one-shot scheduling hint for the original batch. No
// ownership, evidence or permission is conveyed by a closed channel.
func (b *LearningBatch) WriterReady() <-chan struct{} {
	if b == nil {
		return nil
	}
	return b.ready
}

func recordWriterWait(ctx context.Context, elapsed time.Duration, timeout bool) {
	if b, _ := ctx.Value(batchTraceKey{}).(*LearningBatch); b != nil {
		b.total.queued = 1
		b.total.waits++
		b.total.waitMicros += elapsed.Microseconds()
		if timeout {
			b.total.timeouts++
		}
	}
}

func (t *batchTotals) pending() int64 {
	n := t.original
	for _, v := range t.closed {
		n -= v
	}
	return n
}

// Publish a coherent delta at each control turn. Counters never require
// taking the controller or SQLite locks, even when an ingest queue stalls.
func (b *LearningBatch) Publish() {
	if b == nil {
		return
	}
	s := b.total
	old := b.published
	if old.finished != 0 || s == old {
		return
	}
	if s.pending() == 0 {
		s.finished = 1
		if s.timeouts > 0 && s.closed[LearningConfirmed] > 0 && s.closed[LearningConfirmed]+s.closed[LearningReturned] == s.original {
			s.recovered = 1
		}
	}
	for {
		before := receiptTotals.Load()
		var after receiptSnapshot
		if before != nil {
			after = *before
		}
		after.batches += s.batches - old.batches
		after.combined += s.combined - old.combined
		after.finished += s.finished - old.finished
		after.original += s.original - old.original
		after.submitted += s.submitted - old.submitted
		after.retried += s.retried - old.retried
		after.splits += s.splits - old.splits
		after.rotations += s.rotations - old.rotations
		after.queued += s.queued - old.queued
		after.waits += s.waits - old.waits
		after.waitMicros += s.waitMicros - old.waitMicros
		after.timeouts += s.timeouts - old.timeouts
		after.recovered += s.recovered - old.recovered
		for i := range s.closed {
			after.closed[i] += s.closed[i] - old.closed[i]
		}
		if s.finished != 0 && s.queued != 0 {
			after.pushQueued(&batchSummary{batchTotals: s, id: b.id})
		}
		if receiptTotals.CompareAndSwap(before, &after) {
			break
		}
	}
	b.published = s
}
