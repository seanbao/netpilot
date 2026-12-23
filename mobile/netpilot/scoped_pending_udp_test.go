package netpilot

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// A mixed drain can return only its TCP part when UDP puts a busy receipt
// back. There is no second packet to wake the worker in this test.
func TestScopedDatagramWorkerShortBatchRetriesRequeuedUDP(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	clock := &renewalTestClock{now: time.Now(), changed: make(chan struct{}, 16)}
	start := clock.Now()
	c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
	c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	c.ports.renewals = func() []scopedLeaseRenewal { return nil }
	tcp := &datagramControllerQueueRow{protocol: "adapter_return"}
	udp := &datagramControllerPendingRow{datagramControllerQueueRow: datagramControllerQueueRow{protocol: "datagram_bidirectional"}, until: start.Add(500 * time.Millisecond).UnixMilli()}
	var drains, ingests atomic.Int32
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		switch drains.Add(1) {
		case 1:
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{tcp}
		case 2:
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{udp}
		default:
			return nil
		}
	}
	c.ports.observationPending = func() bool { return drains.Load() == 1 }
	c.ports.ingest = func(_ context.Context, owner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		n := ingests.Add(1)
		if owner != c.learner || len(rows) != 1 || n == 1 && rows[0] != tcp || n == 2 && rows[0] != udp {
			t.Error("retry replaced a row or the learner")
		}
		if n == 2 {
			udp.settled.Store(true)
			clock.signal()
		}
		return nil
	}
	wake, done := make(chan struct{}, 1), make(chan struct{})
	go func() { defer close(done); c.runWorker(wake) }()
	defer func() { close(wake); <-done }()
	wake <- struct{}{}
	awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(50 * time.Millisecond)) })
	clock.advance(49 * time.Millisecond)
	if drains.Load() != 1 || ingests.Load() != 1 || clock.activeCount() != 1 {
		t.Fatal("requeue bypassed bounded backoff")
	}
	clock.advance(time.Millisecond)
	awaitRenewalTest(t, clock, udp.settled.Load)
	c.mu.Lock()
	defer c.mu.Unlock()
	if drains.Load() != 2 || ingests.Load() != 2 || len(c.pending) != 0 || udp.until != start.Add(500*time.Millisecond).UnixMilli() || clock.activeCount() != 0 {
		t.Fatal("worker replayed the short batch, left the retry armed, or extended UDP custody")
	}
}

// A queued packet can arrive while the worker already owns a retry timer.
// Expiring the old batch must not consume that packet's only scheduling hint.
func TestScopedDatagramWorkerExpiryPreservesRequeuedHint(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
	c.pendingLearner = c.learner
	c.pendingUntil = time.Now().Add(500 * time.Millisecond)
	prior := &datagramControllerPendingRow{datagramControllerQueueRow: datagramControllerQueueRow{protocol: "datagram_bidirectional"}, until: time.Now().Add(-time.Millisecond).UnixMilli()}
	c.pending = []appservice.RuntimeEnhancementTargetOutcomeWitness{prior}
	c.ports.observationPending = func() bool { return true }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		t.Fatal("early successor drain")
		return nil
	}
	if err := c.flushOutcomesLocked(t.Context(), service); err != appservice.ErrRuntimeEnhancementObservationPending || len(c.pending) != 0 || prior.settled.Load() {
		t.Fatal("expiry lost the pending hint or settled a stale row", err)
	}
}
