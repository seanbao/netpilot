package netpilot

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

type scheduledOwner struct{ until atomic.Int64 }

func (o *scheduledOwner) RenewalScheduleDeadlineUnixMS() int64 { return o.until.Load() }

func TestScopedSchedulePublicationDoesNotDrainOrStealReceiptWake(t *testing.T) {
	clock := &renewalTestClock{now: time.Unix(1000, 0), changed: make(chan struct{}, 32)}
	start := clock.Now()
	changes, wake := make(chan struct{}, 1), make(chan struct{}, 1)
	var drains, renewals atomic.Int32
	c := &scopedEnhancementController{learner: &appservice.RuntimeEnhancementTargetLearner{}}
	c.schedule.notify = changes
	c.ports = scopedEnhancementControllerPorts{
		now: clock.Now, newTimer: clock.NewTimer, scheduleChanges: changes,
		renewals: func() []scopedLeaseRenewal {
			if work := c.leaseRenewal(); work != nil {
				return []scopedLeaseRenewal{*work}
			}
			return nil
		},
		drain: func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
			drains.Add(1)
			clock.signal()
			return nil
		},
	}
	publish := func(lifetime time.Duration) *scheduledOwner {
		h := new(scheduledOwner)
		h.until.Store(start.Add(lifetime).UnixMilli())
		c.schedule.publish(&scopedLeaseRenewal{lane: 2, key: h, deadline: h.until.Load(), refresh: func(context.Context) error { renewals.Add(1); clock.signal(); return nil }})
		return h
	}
	c.mu.Lock()
	locked := true
	defer func() {
		if locked {
			c.mu.Unlock()
		}
	}()
	old := publish(45 * time.Second)
	current := publish(30 * time.Second)
	old.until.Store(0)
	if len(changes) != 1 || c.leaseRenewal() == nil || c.leaseRenewal().key != current {
		t.Fatal("lost post-install ticket while controller remained locked")
	}
	done := make(chan struct{})
	go func() { defer close(done); c.runWorker(wake) }()
	defer func() { close(wake); <-done }()
	due := func(offset time.Duration) bool { return clock.activeAt(start.Add(offset)) }
	awaitRenewalTest(t, clock, func() bool { return due(renewalAt30s) })
	// A schedule change under control contention must be visible. It must
	// not create a busy receipt retry, or take the controller's lock.
	next := publish(60 * time.Second)
	awaitRenewalTest(t, clock, func() bool { return due(renewalAt60s) })
	if clock.activeCount() != 1 || drains.Load() != 0 {
		t.Fatal("schedule change consumed the learning lane")
	}
	wake <- struct{}{}
	awaitRenewalTest(t, clock, func() bool { return due(50 * time.Millisecond) })
	clock.advance(10 * time.Millisecond)
	publish(30 * time.Second)
	awaitRenewalTest(t, clock, func() bool { return due(renewalAt30s) })
	if !due(50*time.Millisecond) || drains.Load() != 0 {
		t.Fatal("maintenance reset or consumed receipt retry")
	}
	c.mu.Unlock()
	locked = false
	clock.advance(40 * time.Millisecond)
	awaitRenewalTest(t, clock, func() bool { return drains.Load() == 1 })
	clock.advance(renewalAt30s - 50*time.Millisecond)
	awaitRenewalTest(t, clock, func() bool { return renewals.Load() == 1 })
	if drains.Load() != 1 {
		t.Fatal("duplicate receipt drain")
	}
	next.until.Store(0)
	c.schedule.publish(nil)
	if c.leaseRenewal() != nil {
		t.Fatal("cleared schedule remained visible")
	}
}

func TestScopedScheduleCannotRebaseDeadlineOrReviveRemovedOwner(t *testing.T) {
	var slot scopedLeaseSchedule
	h := new(scheduledOwner)
	h.until.Store(10)
	slot.publish(&scopedLeaseRenewal{key: h, deadline: 10})
	if slot.read() == nil {
		t.Fatal("missing initial schedule")
	}
	for _, until := range []int64{11, 9, 0} {
		h.until.Store(until)
		if slot.read() != nil {
			t.Fatal("changed owner deadline inherited a schedule")
		}
	}
	slot.publish(nil)
	h.until.Store(10)
	if slot.read() != nil {
		t.Fatal("removed work reappeared")
	}
}
