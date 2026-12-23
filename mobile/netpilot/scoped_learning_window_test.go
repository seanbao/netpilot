package netpilot

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestScopedWorkerBurstHasOneNonSlidingDeadline(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	clock := &renewalTestClock{now: time.Now(), changed: make(chan struct{}, 32)}
	start := clock.Now()
	c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
	c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
	c.ports.coalesceWindow = scopedLearningWindow
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	var available, consumed, drains atomic.Int32
	c.ports.drain = func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		drains.Add(1)
		n := available.Swap(0)
		if n > int32(limit) {
			t.Error("over capacity")
		}
		rows := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, n)
		for i := range rows {
			rows[i] = scopedControllerTestOutcome{}
		}
		return rows
	}
	c.ports.ingest = func(_ context.Context, _ *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		consumed.Add(int32(len(rows)))
		clock.signal()
		return nil
	}
	wake, done := make(chan struct{}), make(chan struct{})
	go func() { defer close(done); c.runWorker(wake) }()
	defer func() { close(wake); <-done }()
	available.Add(1)
	wake <- struct{}{}
	until := start.Add(scopedLearningWindow)
	awaitRenewalTest(t, clock, func() bool { return clock.activeAt(until) })
	clock.advance(scopedLearningWindow - time.Microsecond)
	for range 31 {
		available.Add(1)
		wake <- struct{}{}
	}
	if !clock.activeAt(until) || drains.Load() != 0 || consumed.Load() != 0 {
		t.Fatal("a wake moved or bypassed the first deadline")
	}
	clock.advance(time.Microsecond)
	awaitRenewalTest(t, clock, func() bool { return consumed.Load() == 32 })
	if drains.Load() != 1 || clock.activeCount() != 0 {
		t.Fatal("unexpected polling or duplicate batch", drains.Load(), clock.activeCount())
	}
}

func TestScopedWorkerSuccessorWakeSurvivesBusyCarrier(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	clock := &renewalTestClock{now: time.Now(), changed: make(chan struct{}, 32)}
	start := clock.Now()
	c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
	c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
	a, b := &datagramControllerQueueRow{protocol: "adapter_return"}, &datagramControllerQueueRow{protocol: "adapter_return"}
	var drains, consumed atomic.Int32
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		switch drains.Add(1) {
		case 1:
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{a}
		case 2:
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{b}
		default:
			return nil
		}
	}
	c.ports.ingest = func(_ context.Context, _ *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		n := consumed.Add(1)
		if len(rows) != 1 || n <= 2 && rows[0] != a || n == 3 && rows[0] != b || n > 3 {
			t.Error("changed the original or replayed the successor", n)
		}
		if n == 1 {
			return context.DeadlineExceeded
		}
		clock.signal()
		return nil
	}
	wake, done := make(chan struct{}), make(chan struct{})
	go func() { defer close(done); c.runWorker(wake) }()
	defer func() { close(wake); <-done }()
	wake <- struct{}{}
	awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(50 * time.Millisecond)) })
	for range 5 {
		wake <- struct{}{}
	}
	if consumed.Load() != 1 || drains.Load() != 1 {
		t.Fatal("a wake bypassed the existing backoff")
	}
	clock.advance(50 * time.Millisecond)
	awaitRenewalTest(t, clock, func() bool { return consumed.Load() == 3 })
	if drains.Load() != 2 || clock.activeCount() != 0 {
		t.Fatal("successor was lost or worker polled", drains.Load(), clock.activeCount())
	}
}

// An original batch can predate its first worker notification (e.g. a
// cancelled foreground flush). The only wake may belong to the next batch.
func TestScopedWorkerDoesNotSpendSuccessorWakeOnRetainedBatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		window time.Duration
	}{
		{"coalesced", scopedLearningWindow},
		{"immediate", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, service, _, _, _, _ := scopedControllerFixture(t)
			clock := &renewalTestClock{now: time.Now(), changed: make(chan struct{}, 32)}
			c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
			c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
			c.ports.coalesceWindow = tc.window
			c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
			a, b := &datagramControllerQueueRow{protocol: "adapter_return"}, &datagramControllerQueueRow{protocol: "adapter_return"}
			c.pending = []appservice.RuntimeEnhancementTargetOutcomeWitness{a}
			c.pendingLearner, c.pendingUntil = c.learner, time.Now().Add(scopedEnhancementPendingRetryBudget)
			var drains, consumed atomic.Int32
			c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
				if drains.Add(1) != 1 || consumed.Load() != 1 {
					t.Error("out of order or extra drain")
					return nil
				}
				return []appservice.RuntimeEnhancementTargetOutcomeWitness{b}
			}
			c.ports.ingest = func(_ context.Context, _ *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
				n := consumed.Add(1)
				if len(rows) != 1 || n == 1 && rows[0] != a || n == 2 && rows[0] != b || n > 2 {
					t.Error("changed custody", n)
				}
				clock.signal()
				return nil
			}
			wake, done := make(chan struct{}), make(chan struct{})
			go func() { defer close(done); c.runWorker(wake) }()
			defer func() { close(wake); <-done }()
			wake <- struct{}{}
			// No further wake or clock advance, including the coalescing
			// window. The retained batch has already waited.
			awaitRenewalTest(t, clock, func() bool { return consumed.Load() == 2 })
			if drains.Load() != 1 || clock.activeCount() != 0 {
				t.Fatal("lost successor or extra timer", drains.Load(), clock.activeCount())
			}
		})
	}
}

func TestScopedWriterParkOnceBeforeDrain(t *testing.T) {
	for _, release := range []bool{false, true} {
		c, service, _, _, _, _ := scopedControllerFixture(t)
		c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
		clock := &renewalTestClock{now: time.Now(), changed: make(chan struct{}, 32)}
		c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
		c.ports.coalesceWindow = scopedLearningWindow
		start := clock.Now()
		ready := make(chan struct{})
		var checks, drains atomic.Int32
		c.ports.writerRelease = func(s *appservice.Service) <-chan struct{} { checks.Add(1); return ready }
		c.ports.drain = func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
			drains.Add(1)
			clock.signal()
			return nil
		}
		wake, done := make(chan struct{}), make(chan struct{})
		go func() { defer close(done); c.runWorker(wake) }()
		wake <- struct{}{}
		awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(scopedLearningWindow)) })
		clock.advance(scopedLearningWindow)
		awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(scopedLearningWindow + scopedWriterPark)) })
		if !c.mu.TryLock() {
			t.Fatal("parked under controller mutex")
		}
		c.mu.Unlock()
		for range 4 {
			wake <- struct{}{}
		}
		if checks.Load() != 1 || drains.Load() != 0 {
			t.Fatal("sliding delay or early dequeue")
		}
		if release {
			close(ready)
		} else {
			clock.advance(scopedWriterPark)
		}
		awaitRenewalTest(t, clock, func() bool { return drains.Load() > 0 })
		close(wake)
		<-done
		if checks.Load() != 1 || drains.Load() != 1 || clock.activeCount() != 0 {
			t.Fatal("repeated park", checks.Load(), drains.Load())
		}
	}
}
