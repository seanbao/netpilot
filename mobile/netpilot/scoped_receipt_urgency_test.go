package netpilot

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

type timedLearningRow struct {
	scopedRetryRow
	until int64
	flow  *appservice.RuntimeEnhancementTargetFlow
}

func (r *timedLearningRow) TerminalObservationRetryUntilUnixMS() int64 { return r.until }
func (r *timedLearningRow) TerminalObservationPending() bool           { return r.pending }
func (r *timedLearningRow) Facts() appservice.RuntimeEnhancementTargetOutcome {
	f := r.scopedRetryRow.Facts()
	f.Flow = r.flow
	return f
}

func receiptQueue() []pendingOutcome {
	rows := make([]pendingOutcome, 64)
	for i := range rows {
		host := fmt.Sprintf("p%d.example", i)
		rows[i] = &timedLearningRow{scopedRetryRow: scopedRetryRow{host: host, id: host, scopedControllerDatagramOutcome: scopedControllerDatagramOutcome{kind: "datagram_bidirectional", pending: true}}}
	}
	return rows
}

// Original source #0 is unconfirmed. A finite independent observation at
// the back must not wait for repeated failed attempts on #0. No clocks
// are advanced artificially and no valid observation is manufactured.
func TestScopedUrgentReceiptsBypassUnrelatedBlockedTarget(t *testing.T) {
	for _, kind := range []string{"quic_initial_timeout", "datagram_bidirectional", "transport_closed"} {
		t.Run(kind, func(t *testing.T) {
			c, service, _, _, _, _ := scopedControllerFixture(t)
			learner := &appservice.RuntimeEnhancementTargetLearner{}
			c.service, c.learner = service, learner
			source := receiptQueue()
			last := source[63].(*timedLearningRow)
			last.kind = kind
			if kind == "transport_closed" {
				last.flow = &appservice.RuntimeEnhancementTargetFlow{}
			}
			c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
			drains, calls := 0, 0
			c.ports.drain = func(int) []pendingOutcome { drains++; return slices.Clone(source) }
			c.ports.ingest = func(_ context.Context, l *appservice.RuntimeEnhancementTargetLearner, rows []pendingOutcome) error {
				calls++
				if l != learner {
					t.Fatal("receipt reassigned")
				}
				if calls == 1 {
					if !slices.Equal(source, rows) {
						t.Fatal("reordered the fresh batch")
					}
					last.until = time.Now().Add(65 * time.Millisecond).UnixMilli()
					return appservice.ErrRuntimeEnhancementObservationPending
				}
				t.Logf("second submission rows=%d urgent=%t", len(rows), slices.Contains(rows, source[63]))
				if len(rows) != 1 || rows[0] != source[63] || c.position(0) != uint64(1)<<63 {
					t.Fatal("late receipt still blocked")
				}
				last.pending = false
				return nil
			}
			if wait, _, err := c.flushScheduled(0); err != appservice.ErrRuntimeEnhancementObservationPending || wait != scopedLearningWindow {
				t.Fatal(wait, err)
			}
			until, batch, deadline := c.pendingUntil, c.pendingBatch, last.until
			if wait, _, err := c.flushScheduled(0); err != appservice.ErrRuntimeEnhancementObservationPending || wait != scopedLearningWindow {
				t.Fatal(wait, err)
			}
			if !slices.Equal(c.pending, source[:63]) || c.pendingLearner != learner || drains != 1 || c.pendingUntil != until || c.pendingBatch != batch || deadline != last.until || calls != 2 {
				t.Fatal("reassigned or extended a receipt")
			}
		})
	}
}

func TestScopedExpiringDependencyClosure(t *testing.T) {
	c := &scopedEnhancementController{}
	rows := receiptQueue()
	c.pending = slices.Clone(rows)
	c.beginBatch()
	at := time.Now()
	last := rows[63].(*timedLearningRow)
	last.until = at.Add(60 * time.Millisecond).UnixMilli()
	rows[32].(*timedLearningRow).host = last.host
	rows[14].(*timedLearningRow).id = rows[32].(*timedLearningRow).id
	rows[7].(*timedLearningRow).flow = &appservice.RuntimeEnhancementTargetFlow{}
	rows[14].(*timedLearningRow).flow = rows[7].(*timedLearningRow).flow
	if c.prioritizeClosingReceipts(at.Add(-time.Second)) {
		t.Fatal("too early")
	}
	if !c.prioritizeClosingReceipts(at) || c.retryLimit != 4 || c.prioritizeClosingReceipts(at) {
		t.Fatal("partition missing or repeated")
	}
	if !slices.Equal(c.pending[:4], []pendingOutcome{rows[7], rows[14], rows[32], rows[63]}) {
		t.Fatal("missing causal predecessor")
	}
	for i, row := range c.pending {
		if row != rows[c.positions[i]] {
			t.Fatal("incorrect position")
		}
	}
}

func TestScopedUrgentReceiptsDoNotBypassWriterFailure(t *testing.T) {
	for _, failure := range []error{appservice.ErrRuntimeEnhancementControlBusy, errors.New("storage unavailable")} {
		c, service, _, _, _, _ := scopedControllerFixture(t)
		c.service, c.learner = service, &appservice.RuntimeEnhancementTargetLearner{}
		rows := receiptQueue()
		rows[63].(*timedLearningRow).until = time.Now().Add(55 * time.Millisecond).UnixMilli()
		c.ports.drain = func(int) []pendingOutcome { return slices.Clone(rows) }
		c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
		c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []pendingOutcome) error {
			return failure
		}
		wait, _, err := c.flushScheduled(0)
		if wait != scopedLearningRetry || err != failure || c.retryLimit != 0 || !slices.Equal(rows, c.pending) {
			t.Fatal(wait, err)
		}
	}
}

func TestScopedKnownExpiryBeforeRetryKeepsSurvivorsTogether(t *testing.T) {
	for _, expired := range []int{0, 32, 63} {
		t.Run(fmt.Sprint(expired), func(t *testing.T) {
			c, service, _, _, _, _ := scopedControllerFixture(t)
			learner := &appservice.RuntimeEnhancementTargetLearner{}
			c.service, c.learner = service, learner
			c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
			rows := receiptQueue()
			retiring := rows[expired].(*timedLearningRow)
			retiring.until = time.Now().Add(time.Second).UnixMilli()
			remaining := slices.Delete(slices.Clone(rows), expired, expired+1)
			drain, calls := 0, 0
			c.ports.drain = func(int) []pendingOutcome { drain++; return slices.Clone(rows) }
			var until time.Time
			c.ports.ingest = func(_ context.Context, owner *appservice.RuntimeEnhancementTargetLearner, got []pendingOutcome) error {
				calls++
				if owner != learner || drain != 1 {
					t.Fatal("changed consumer")
				}
				if calls == 1 {
					if !slices.Equal(rows, got) {
						t.Fatal("initial order")
					}
					until = c.pendingUntil
					retiring.until = time.Now().Add(-time.Millisecond).UnixMilli()
					return appservice.ErrRuntimeEnhancementObservationPending
				}
				if c.pendingUntil != until || !slices.Equal(remaining, got) {
					t.Fatal("renewed or split survivors", len(got))
				}
				for i, w := range got {
					if rows[c.positions[i]] != w {
						t.Fatal("moved a receipt to a new diagnostic slot")
					}
					w.(*timedLearningRow).pending = false
				}
				return nil
			}
			if delay, _, err := c.flushScheduled(0); delay != scopedLearningWindow || err != appservice.ErrRuntimeEnhancementObservationPending {
				t.Fatal("wrong retry", delay, err)
			}
			if delay, _, err := c.flushScheduled(0); delay != 0 || err != nil || calls != 2 || len(c.pending) != 0 {
				t.Fatal("unsettled suffix", delay, err, calls, len(c.pending))
			}
		})
	}
}

func TestScopedRetryPrefixCompactsByIdentity(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		dropped, prefix, suffix []int
	}{
		{"first", []int{0}, []int{1}, []int{2, 3}},
		{"last", []int{1}, []int{0}, []int{2, 3}},
		{"suffix", []int{2}, []int{0, 1}, []int{3}},
		{"both", []int{1, 3}, []int{0}, []int{2}},
		{"whole_prefix", []int{0, 1}, []int{2, 3}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, service, _, _, _, _ := scopedControllerFixture(t)
			learner := &appservice.RuntimeEnhancementTargetLearner{}
			c.service, c.learner = service, learner
			c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
			all := receiptQueue()[:4]
			drains, calls := 0, 0
			c.ports.drain = func(int) []pendingOutcome { drains++; return slices.Clone(all) }
			c.ports.ingest = func(_ context.Context, owner *appservice.RuntimeEnhancementTargetLearner, got []pendingOutcome) error {
				calls++
				if owner != learner || drains != 1 {
					t.Fatal("replaced consumer or original queue")
				}
				if calls == 1 {
					return appservice.ErrRuntimeEnhancementObservationPending
				}
				want := tc.prefix
				if calls > 2 {
					want = tc.suffix
				}
				if len(got) != len(want) {
					t.Fatalf("turn %d submitted %d rows, want original slots %v", calls, len(got), want)
				}
				for i, j := range want {
					if all[j] != got[i] || int(c.positions[i]) != j {
						t.Fatal("changed row or diagnostic slot", i, j, c.positions[i])
					}
					got[i].(*timedLearningRow).pending = false
				}
				return nil
			}
			if err := c.flushOutcomesLocked(t.Context(), service); err != appservice.ErrRuntimeEnhancementObservationPending || c.retryLimit != 2 {
				t.Fatal("did not narrow to first two rows", err)
			}
			until := c.pendingUntil
			for _, idx := range tc.dropped {
				all[idx].(*timedLearningRow).until = time.Now().Add(-time.Millisecond).UnixMilli()
			}
			err := c.flushOutcomesLocked(t.Context(), service)
			if len(tc.suffix) > 0 {
				if err != appservice.ErrRuntimeEnhancementObservationPending || len(c.pending) != len(tc.suffix) || c.pendingUntil != until || c.pendingLearner != learner {
					t.Fatal("suffix lost or deadline extended", err)
				}
				err = c.flushOutcomesLocked(t.Context(), service)
			}
			if err != nil || len(c.pending) != 0 || c.retryLimit != 0 || drains != 1 || calls < 2 {
				t.Fatal("did not settle original batch", err, calls)
			}
		})
	}
}

func TestDeferredReceiptsPreserveTransitiveOrder(t *testing.T) {
	rows := receiptQueue()[:7]
	// 0 -> 2 by target, 2 -> 4 by attempt, 4 -> 5 by flow.
	rows[2].(*timedLearningRow).host = rows[0].(*timedLearningRow).host
	rows[4].(*timedLearningRow).id = rows[2].(*timedLearningRow).id
	shared := new(appservice.RuntimeEnhancementTargetFlow)
	rows[4].(*timedLearningRow).flow = shared
	rows[5].(*timedLearningRow).flow = shared
	c := &scopedEnhancementController{pending: slices.Clone(rows)}
	c.beginBatch()
	c.deferPendingTarget()
	want := []uint8{1, 3, 6, 0, 2, 4, 5}
	if c.retryLimit != 3 || !slices.Equal(c.positions[:len(rows)], want) {
		t.Fatalf("dependent receipts overtook their predecessor: prefix=%d slots=%v", c.retryLimit, c.positions[:len(rows)])
	}
	for i, pos := range want {
		if c.pending[i] != rows[pos] {
			t.Fatal("changed retry identity")
		}
	}
	// Missing identities may never be crossed, including after compaction.
	c.pending[3] = nil
	before := slices.Clone(c.pending)
	c.deferPendingTarget()
	if !slices.Equal(before, c.pending) || !slices.Equal(c.positions[:len(rows)], want) {
		t.Fatal("crossed an unclassified receipt")
	}
}

func TestPendingRetryMaskLimits(t *testing.T) {
	rows := receiptQueue()
	if appservice.ExpiringLearningPrefix(rows[:5], 1<<5) != 0 || appservice.ExpiringLearningPrefix(rows, 0) != 0 || appservice.IndependentLearningPrefix(append(rows, nil)) != 0 {
		t.Fatal("out-of-range retry prefix")
	}
	if got := appservice.IndependentLearningPrefix(rows); got != ^uint64(1) {
		t.Fatalf("lost slot 63: %x", got)
	}
	rows[15].(*timedLearningRow).host = ""
	if appservice.ExpiringLearningPrefix(rows, 1<<63) != 0 || appservice.IndependentLearningPrefix(rows) != 0 {
		t.Fatal("missing target should block reordering")
	}
}
