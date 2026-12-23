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

func TestScopedRecheckReducesOnlyOriginalPendingBatch(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.learner, c.service = learner, service
	var all []appservice.RuntimeEnhancementTargetOutcomeWitness
	for range 64 {
		all = append(all, &scopedControllerDatagramOutcome{kind: "datagram_bidirectional"})
	}
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	drains := 0
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		drains++
		return slices.Clone(all)
	}
	at := 0
	current := 0
	c.ports.ingest = func(_ context.Context, l *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		sizes := []int{64, 32, 16, 48}
		if l != learner || current >= len(sizes) || len(rows) != sizes[current] || !slices.Equal(rows, all[at:at+len(rows)]) {
			t.Fatal("reordered or substituted receipts", current, at, len(rows))
		}
		current++
		if current <= 2 {
			return appservice.ErrRuntimeEnhancementObservationPending
		}
		at += len(rows)
		return nil
	}
	var deadline time.Time
	base := map[string]int64{}
	appservice.AppendLearningCounts(base)
	for pass := 0; pass < 4; pass++ {
		err := c.flushOutcomesLocked(t.Context(), service)
		if pass == 0 {
			deadline = c.pendingUntil
		}
		if pass < 3 && (err != appservice.ErrRuntimeEnhancementObservationPending || deadline.IsZero() || c.pendingUntil != deadline || c.pendingLearner != learner || !slices.Equal(c.pending, all[at:])) {
			t.Fatal("old batch lost or renewed", pass, len(c.pending), err)
		}
		if pass == 3 && (err != nil || len(c.pending) != 0 || c.retryLimit != 0 || c.pendingLearner != nil || at != 64 || drains != 1 || c.pendingBatch != 1) {
			t.Fatal("batch not settled exactly once", at, drains, err)
		}
	}
	stats := map[string]int64{}
	appservice.AppendLearningCounts(stats)
	for name, want := range map[string]int64{"learningBatchOpened": 1, "learningBatchCombined": 1, "learningBatchClosed": 1, "learningBatchSplit": 2,
		"learningRowsOriginal": 64, "learningRowsPending": 0, "learningRowsSubmitted": 160, "learningRowsResubmitted": 96, "learningRowsReturned": 64, "learningRowsConfirmed": 0} {
		if got := stats[name] - base[name]; got != want {
			t.Errorf("counter %s=%d want %d", name, got, want)
		}
	}
	// A durable error cannot be treated as an unstable row or trigger
	// progressive subset commits.
	disk := errors.New("storage unavailable")
	c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		return disk
	}
	if err := c.flushOutcomesLocked(t.Context(), service); err != disk || c.retryLimit != 0 || len(c.pending) != 64 {
		t.Fatal("storage failure lost", err)
	}
}

// These synthetic rows exercise scheduling only. The native source and
// durable receipt checks are still owned by the real Ingest path.
type scopedRetryRow struct {
	scopedControllerDatagramOutcome
	host, id string
}

func (r *scopedRetryRow) Facts() appservice.RuntimeEnhancementTargetOutcome {
	f := r.scopedControllerDatagramOutcome.Facts()
	f.AttemptID = r.id
	f.Query.Target.Identity.Value = r.host
	return f
}

func TestScopedRecheckCannotStarveOtherTargets(t *testing.T) {
	for _, mode := range []string{"unconfirmed", "ignored"} {
		t.Run(mode, func(t *testing.T) {
			c, service, _, _, _, _ := scopedControllerFixture(t)
			learner := &appservice.RuntimeEnhancementTargetLearner{}
			c.service, c.learner = service, learner
			rows := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, 64)
			for i := range rows {
				host := "other.example"
				if i == 0 || i == 17 {
					host = "deferred.example"
				}
				rows[i] = &scopedRetryRow{host: host, id: fmt.Sprintf("receipt-%d", i), scopedControllerDatagramOutcome: scopedControllerDatagramOutcome{kind: "datagram_bidirectional", pending: true}}
			}
			drains := 0
			c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
				drains++
				if drains != 1 {
					t.Fatal("drained another batch")
				}
				return slices.Clone(rows)
			}
			c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
			release := false
			var got []appservice.RuntimeEnhancementTargetOutcomeWitness
			c.ports.ingest = func(_ context.Context, l *appservice.RuntimeEnhancementTargetLearner, b []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
				if l != learner || len(b) == 0 {
					t.Fatal("changed learner")
				}
				if !release && slices.Contains(b, rows[0]) {
					if mode == "ignored" && len(b) == 1 {
						return nil
					}
					return appservice.ErrRuntimeEnhancementObservationPending
				}
				if !release && slices.Contains(b, rows[17]) {
					t.Fatal("same-target order broken")
				}
				got = append(got, b...)
				for _, w := range b {
					w.(*scopedRetryRow).pending = false
				}
				return nil
			}
			var cutoff time.Time
			for pass := 0; pass < 9 && len(got) == 0; pass++ {
				if err := c.flushOutcomesLocked(t.Context(), service); err != appservice.ErrRuntimeEnhancementObservationPending {
					t.Fatal("pending original lost", err)
				}
				if pass == 0 {
					cutoff = c.pendingUntil
				}
				if c.pendingUntil != cutoff || c.pendingLearner != learner || c.pendingBatch != 1 {
					t.Fatal("renewed or substituted carrier")
				}
			}
			if !slices.Equal(got, append(slices.Clone(rows[1:17]), rows[18:]...)) || !slices.Equal(c.pending, []appservice.RuntimeEnhancementTargetOutcomeWitness{rows[0], rows[17]}) {
				t.Fatal("one unconfirmed receipt starved independent targets", len(got), len(c.pending))
			}
			release = true
			if err := c.flushOutcomesLocked(t.Context(), service); err != nil || len(c.pending) != 0 || len(got) != 64 || got[62] != rows[0] || got[63] != rows[17] || drains != 1 {
				t.Fatal("original failed to settle in order", err)
			}
		})
	}
}

func TestScopedRecheckOnlyAcceleratesActualSplits(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	c.service, c.learner = service, &appservice.RuntimeEnhancementTargetLearner{}
	for i := 0; i < 64; i++ {
		c.pending = append(c.pending, &scopedControllerDatagramOutcome{kind: "datagram_bidirectional", pending: true})
	}
	c.pendingLearner = c.learner
	deadline := time.Now().Add(400 * time.Millisecond)
	c.pendingUntil = deadline
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	failure := appservice.ErrRuntimeEnhancementObservationPending
	c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		return failure
	}
	for i := 0; i < 8; i++ {
		delay, _, err := c.flushScheduled(0)
		if err != failure || delay != map[bool]time.Duration{true: scopedLearningWindow, false: 50 * time.Millisecond}[i < 6] || c.pendingUntil != deadline || len(c.pending) != 64 {
			t.Fatal("retry escaped deadline or backoff", i, err, delay)
		}
	}
	for _, e := range []error{appservice.ErrRuntimeEnhancementControlBusy, errors.New("durability uncertain")} {
		c.retryLimit = 0
		failure = e
		delay, _, err := c.flushScheduled(0)
		if delay != 50*time.Millisecond || err != failure || c.retryLimit != 0 || c.pendingUntil != deadline || len(c.pending) != 64 {
			t.Fatal("unexpected split on busy writer or storage error", delay, err)
		}
	}
}
