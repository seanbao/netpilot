package appservice

import (
	"sync"
	"testing"
	"time"
)

func TestLearningBatchSubmissionIdentityAndSettlement(t *testing.T) {
	if NewLearningBatch(65) != nil || NewLearningBatch(0) != nil {
		t.Fatal("invalid batch tracked")
	}
	b := NewLearningBatch(64)
	ctx := b.Submit(t.Context(), ^uint64(0))
	recordWriterWait(ctx, time.Millisecond, true)
	b.Split()
	b.Rotate()
	b.Submit(t.Context(), 1<<63|1)
	b.Retire(0, LearningConfirmed)
	b.Retire(0, LearningExpired)
	b.Retire(64, LearningExpired)
	b.Publish()
	if b.published.pending() != 63 || b.published.retried != 2 || b.published.timeouts != 1 || b.published.waits != 1 || b.published.waitMicros != 1000 || b.published.closed[LearningConfirmed] != 1 {
		t.Fatalf("lost retry identity %+v", b.published)
	}
	ctx = b.Submit(t.Context(), 1<<63|1)
	recordWriterWait(ctx, 2*time.Millisecond, false)
	for i := 1; i < 64; i++ {
		b.Retire(uint8(i), LearningReturned)
	}
	b.Publish()
	if b.published.finished != 1 || b.published.original != 64 || b.published.recovered != 1 || b.published.retried != 3 || b.published.submitted != 67 || b.published.closed[LearningReturned] != 63 || b.published.closed[LearningExpired] != 0 {
		t.Fatalf("double counted %+v", b.published)
	}
	saved := receiptTotals.Load()
	b.Publish()
	if receiptTotals.Load() != saved {
		t.Fatal("duplicate publication")
	}
}

func TestLearningBatchProcessSnapshotIsCoherent(t *testing.T) {
	var g sync.WaitGroup
	for range 6 {
		g.Go(func() {
			for range 64 {
				b := NewLearningBatch(6)
				b.Submit(t.Context(), 63)
				for i := range uint8(6) {
					b.Retire(i, LearningDisposition(i+1))
					b.Publish()
					m := map[string]int64{}
					AppendLearningCounts(m)
					added := int64(0)
					for _, s := range []string{"Confirmed", "Returned", "Expired", "Withdrawn", "Rejected", "Unconfirmed", "Pending"} {
						added += m["learningRows"+s]
					}
					if m["learningRowsOriginal"] != added || m["learningRowsPending"] < 0 {
						t.Error("torn settlement snapshot")
						return
					}
				}
			}
		})
	}
	g.Wait()
}

func TestLearningRecentQueueSnapshotOnlyContainsClosedQueuedBatches(t *testing.T) {
	var saved *receiptSnapshot
	var first, newest int64
	for i := 1; i <= 34; i++ {
		b := NewLearningBatch(2)
		if i == 1 {
			first = b.id
		}
		newest = b.id
		ctx := b.Submit(t.Context(), 3)
		recordWriterWait(ctx, time.Duration(35-i)*time.Millisecond, i%2 == 0)
		b.Retire(1, LearningUnconfirmed)
		b.Publish()
		if got := receiptTotals.Load(); got.recent != nil && got.recent[0].id == b.id {
			t.Fatal("pending row already in closed queue")
		}
		b.Retire(0, LearningConfirmed)
		b.Publish()
		if i == 1 {
			saved = receiptTotals.Load()
		}
	}
	noise := NewLearningBatch(1)
	noise.Retire(0, LearningReturned)
	noise.Publish()
	m := make(map[string]int64)
	AppendLearningCounts(m)
	if saved.recent[0].id != first || m["learningLastQueuedId"] != newest || m["learningRecentQueuedBatches"] != 32 ||
		m["learningRecentQueuedMaxWaitMicros"] != 32000 || m["learningRecentQueuedUnconfirmed"] != 32 {
		t.Fatal("unrelated work, eviction order or stale publication changed the queue")
	}
}
