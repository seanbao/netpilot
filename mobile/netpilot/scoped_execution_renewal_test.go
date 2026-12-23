package netpilot

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// A deterministic control-worker clock/queue. These callbacks have no Core or
// Native authority and do not stand in for an installed route or Android test.
type renewalTestClock struct {
	mu      sync.Mutex
	now     time.Time
	timers  []*renewalTestTimer
	changed chan struct{}
}
type renewalTestTimer struct {
	clock  *renewalTestClock
	ch     chan time.Time
	due    time.Time
	active bool
}

func (c *renewalTestClock) signal() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
}
func (c *renewalTestClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *renewalTestClock) NewTimer(d time.Duration) scopedWorkerTimer {
	c.mu.Lock()
	t := &renewalTestTimer{clock: c, ch: make(chan time.Time, 1), due: c.now.Add(d), active: true}
	c.timers = append(c.timers, t)
	c.mu.Unlock()
	c.signal()
	return t
}
func (t *renewalTestTimer) channel() <-chan time.Time { return t.ch }
func (t *renewalTestTimer) Stop() bool {
	c := t.clock
	c.mu.Lock()
	was := t.active
	t.active = false
	c.mu.Unlock()
	c.signal()
	return was
}
func (t *renewalTestTimer) Reset(d time.Duration) bool {
	c := t.clock
	c.mu.Lock()
	was := t.active
	t.active, t.due = true, c.now.Add(d)
	if d <= 0 {
		t.active = false
		select {
		case t.ch <- c.now:
		default:
		}
	}
	c.mu.Unlock()
	c.signal()
	return was
}
func (c *renewalTestClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	for _, timer := range c.timers {
		if timer.active && !timer.due.After(c.now) {
			timer.active = false
			select {
			case timer.ch <- c.now:
			default:
			}
		}
	}
	c.mu.Unlock()
	c.signal()
}
func (c *renewalTestClock) activeAt(at time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, timer := range c.timers {
		if timer.active && timer.due.Equal(at) {
			return true
		}
	}
	return false
}
func (c *renewalTestClock) activeCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, timer := range c.timers {
		if timer.active {
			n++
		}
	}
	return n
}
func awaitRenewalTest(t *testing.T, clock *renewalTestClock, predicate func() bool) {
	t.Helper()
	until := time.NewTimer(2 * time.Second)
	defer until.Stop()
	for !predicate() {
		select {
		case <-clock.changed:
		case <-until.C:
			t.Fatal("control worker did not reach the deterministic queue checkpoint")
		}
	}
}

// These authorityless carriers verify maintenance fairness only. Real opaque
// ACK/source/bytes and the unchanged Close deadline are exercised by the Native
// composition test, never by these scheduling literals.
func TestScopedWorkerDeferredMaintenanceCannotBeExtendedByAnotherBatch(t *testing.T) {
	for _, release := range []string{"clear", "successor_batch", "expiry", "busy_then_clear", "handoff_after_clear"} {
		t.Run(release, func(t *testing.T) {
			c, service, _, _, _, _ := scopedControllerFixture(t)
			c.learner, c.service = &appservice.RuntimeEnhancementTargetLearner{}, service
			clock := &renewalTestClock{now: time.Now(), changed: make(chan struct{}, 32)}
			start := clock.Now()
			until := time.Now().Add(500 * time.Millisecond).UnixMilli()
			w := &scopedControllerTerminalOutcome{until: until, flow: &appservice.RuntimeEnhancementTargetFlow{}}
			c.pending, c.pendingLearner, c.pendingUntil, c.pendingBatch = []appservice.RuntimeEnhancementTargetOutcomeWitness{w}, c.learner, time.Now().Add(500*time.Millisecond), 1
			c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
			c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool { return true }
			c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness { return nil }
			var ingests, renewals atomic.Int32
			c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
				ingests.Add(1)
				clock.signal()
				return nil // Deliberately not a per-row ACK.
			}
			key := new(int)
			var handoff chan struct{}
			if release == "handoff_after_clear" {
				handoff = make(chan struct{})
			}
			deadline := start.Add(scopedLeaseRenewalLead + 25*time.Millisecond).UnixMilli()
			c.ports.renewals = func() []scopedLeaseRenewal {
				return []scopedLeaseRenewal{{lane: 2, key: key, deadline: deadline, pendingHandoffs: func() <-chan struct{} { return handoff }, refresh: func(context.Context) error {
					renewals.Add(1)
					clock.signal()
					return nil
				}}}
			}
			wake, done := make(chan struct{}, 1), make(chan struct{})
			go func() { defer close(done); c.runWorker(wake) }()
			defer func() { close(wake); <-done }()
			wake <- struct{}{}
			awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(50 * time.Millisecond)) })
			clock.advance(25 * time.Millisecond)
			awaitRenewalTest(t, clock, func() bool { return ingests.Load() >= 2 })
			if renewals.Load() != 0 {
				t.Fatal("unACKed original terminal did not retain its finite priority")
			}
			if release == "expiry" {
				if wait := time.Until(time.UnixMilli(until + 1)); wait > 0 {
					time.Sleep(wait)
				}
			} else {
				c.mu.Lock()
				if release == "busy_then_clear" {
					clock.advance(50 * time.Millisecond)
					awaitRenewalTest(t, clock, func() bool { return clock.activeAt(clock.Now().Add(50 * time.Millisecond)) })
					if renewals.Load() != 0 {
						t.Error("busy admission was treated as absent original pending")
					}
				}
				if release == "successor_batch" {
					c.pending = []appservice.RuntimeEnhancementTargetOutcomeWitness{&scopedControllerTerminalOutcome{until: until + 10_000, flow: &appservice.RuntimeEnhancementTargetFlow{}}}
					c.pendingBatch++ // A successor cannot renew the earlier scheduling priority.
				} else {
					c.clearPending()
				}
				c.mu.Unlock()
			}
			clock.advance(100 * time.Millisecond)
			if handoff != nil {
				awaitRenewalTest(t, clock, func() bool { return clock.activeAt(time.UnixMilli(deadline).Add(-scopedHandoffRenewalReserve)) })
				if renewals.Load() != 0 {
					t.Fatal("terminal release bypassed an outstanding TCP handoff")
				}
				close(handoff)
			}
			awaitRenewalTest(t, clock, func() bool { return renewals.Load() == 1 })
			if w.until != until {
				t.Fatal("maintenance changed the old deadline")
			}
		})
	}
}

const (
	renewalAt30s = 30*time.Second - scopedLeaseRenewalLead
	handoffAt30s = 30*time.Second - scopedHandoffRenewalReserve
	renewalAt60s = 60*time.Second - scopedLeaseRenewalLead
)

func TestScopedRenewalHandoffKeepsAFullSetupWindow(t *testing.T) {
	start := time.Unix(1000, 0)
	deadline := start.Add(30 * time.Second)
	busy := make(chan struct{})
	r := scopedLeaseRenewal{
		lane: 2, deadline: deadline.UnixMilli(),
		pendingHandoffs: func() <-chan struct{} { return busy },
	}
	due := start.Add(renewalAt30s)
	done, wait := r.handoffWait(due)
	if done != busy || wait <= 0 {
		t.Fatal("normal maintenance must still yield to the in-flight setup")
	}
	end := due.Add(wait + scopedEnhancementControllerBudget)
	if remaining := deadline.Sub(end); remaining <= native.ScopedSetupWindow {
		t.Fatalf("after handoff and refresh only %s remains, need more than %s for setup", remaining, native.ScopedSetupWindow)
	}
	late := deadline.Add(-native.ScopedSetupWindow - time.Millisecond)
	if done, wait := r.handoffWait(late); done != nil || wait != 0 {
		t.Fatal("a late worker must not add a second delay")
	}
}

func TestScopedWorkerWaitsForTCPHandoffWithoutDelayingPeerRenewals(t *testing.T) {
	for _, end := range []string{"handoff", "cutoff", "expired", "replacement", "stop"} {
		t.Run(end, func(t *testing.T) {
			clock := &renewalTestClock{now: time.Unix(1000, 0), changed: make(chan struct{}, 32)}
			start := clock.Now()
			handoff := make(chan struct{})
			var reads, checks, replacements atomic.Int32
			var calls [3]atomic.Int32
			var replaced atomic.Bool
			c := &scopedEnhancementController{}
			c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
			rows := []scopedLeaseRenewal{
				{lane: 0, key: new(int), deadline: start.Add(31 * time.Second).UnixMilli()},
				{lane: 1, key: new(int), deadline: start.Add(31500 * time.Millisecond).UnixMilli()},
				{lane: 2, key: new(int), deadline: start.Add(30 * time.Second).UnixMilli()},
			}
			for i := range rows {
				rows[i].pendingHandoffs = func() <-chan struct{} {
					if i != 2 || !c.mu.TryLock() {
						t.Error("handoff queried for a peer or under the controller lock")
						return nil
					}
					c.mu.Unlock()
					checks.Add(1)
					return handoff
				}
				rows[i].refresh = func(context.Context) error {
					calls[i].Add(1)
					clock.signal()
					return nil
				}
			}
			successor := scopedLeaseRenewal{lane: 2, key: new(int), deadline: start.Add(60 * time.Second).UnixMilli(),
				refresh: func(context.Context) error { replacements.Add(1); clock.signal(); return nil }}
			c.ports.renewals = func() []scopedLeaseRenewal {
				reads.Add(1)
				defer clock.signal()
				if replaced.Load() {
					return []scopedLeaseRenewal{successor}
				}
				return rows
			}
			wake, done := make(chan struct{}, 1), make(chan struct{})
			go func() { defer close(done); c.runWorker(wake) }()
			t.Cleanup(func() {
				select {
				case <-done:
				default:
					close(wake)
					<-done
				}
			})
			at := func(d time.Duration) bool { return clock.activeAt(start.Add(d)) }
			awaitRenewalTest(t, clock, func() bool { return at(renewalAt30s) })
			clock.advance(renewalAt30s)
			awaitRenewalTest(t, clock, func() bool { return at(renewalAt30s+time.Second) && at(handoffAt30s) })
			before := reads.Load()
			wake <- struct{}{}
			awaitRenewalTest(t, clock, func() bool { return reads.Load() > before })
			clock.advance(time.Second)
			awaitRenewalTest(t, clock, func() bool { return calls[0].Load() == 1 && at(renewalAt30s+1500*time.Millisecond) })
			clock.advance(500 * time.Millisecond)
			awaitRenewalTest(t, clock, func() bool { return calls[1].Load() == 1 })
			if calls[2].Load() != 0 || checks.Load() != 1 || !at(handoffAt30s) {
				t.Fatal("wake or peer renewal bypassed or rebased the handoff wait")
			}
			switch end {
			case "handoff":
				close(handoff)
			case "cutoff":
				clock.advance(handoffAt30s - renewalAt30s - 1500*time.Millisecond)
			case "expired":
				clock.advance(scopedLeaseRenewalLead - time.Second)
			case "replacement":
				replaced.Store(true)
				wake <- struct{}{}
				awaitRenewalTest(t, clock, func() bool { return at(renewalAt60s) && !at(handoffAt30s) })
				close(handoff)
				clock.advance(30 * time.Second)
				awaitRenewalTest(t, clock, func() bool { return replacements.Load() == 1 })
			case "stop":
				close(wake)
				<-done
				close(handoff)
			}
			want := int32(0)
			if end == "handoff" || end == "cutoff" {
				want = 1
			}
			awaitRenewalTest(t, clock, func() bool { return calls[2].Load() == want && clock.activeCount() == 0 })
			if checks.Load() != 1 {
				t.Fatal("the same handoff was polled")
			}
		})
	}
}

func TestScopedWorkerRenewsWholeOwnedCollectionBeforeExpiryAndStopsWithoutPolling(t *testing.T) {
	clock := &renewalTestClock{now: time.Unix(1000, 0), changed: make(chan struct{}, 32)}
	start := clock.Now()
	var mu sync.Mutex
	var calls atomic.Int32
	first, second := new(int), new(int)
	rows := []scopedLeaseRenewal{{lane: 2, key: first, deadline: start.Add(30 * time.Second).UnixMilli()}}
	rows[0].refresh = func(ctx context.Context) error {
		if ctx.Err() != nil {
			t.Error("renewal entered with cancelled control context")
		}
		calls.Add(1)
		mu.Lock()
		rows = []scopedLeaseRenewal{{lane: 2, key: second, deadline: start.Add(60 * time.Second).UnixMilli(), refresh: func(context.Context) error { calls.Add(1); return nil }}}
		mu.Unlock()
		clock.signal()
		return nil
	}
	c := &scopedEnhancementController{ports: scopedEnhancementControllerPorts{now: clock.Now, newTimer: clock.NewTimer,
		renewals: func() []scopedLeaseRenewal {
			mu.Lock()
			defer mu.Unlock()
			return append([]scopedLeaseRenewal(nil), rows...)
		}}}
	wake, done := make(chan struct{}, 1), make(chan struct{})
	go func() { defer close(done); c.runWorker(wake) }()
	t.Cleanup(func() {
		select {
		case <-done:
		default:
			close(wake)
			<-done
		}
	})
	awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(renewalAt30s)) })
	clock.advance(renewalAt30s - time.Second)
	if calls.Load() != 0 {
		t.Fatal("renewal polled before its collection deadline")
	}
	clock.advance(time.Second)
	awaitRenewalTest(t, clock, func() bool { return calls.Load() == 1 && clock.activeAt(start.Add(renewalAt60s)) })
	// Missing admission removes new work, but does not prove that the exact
	// scheduled holder is gone. Keep only its old timer; a late delivery after
	// the original deadline must not run or revive it.
	mu.Lock()
	rows = nil
	mu.Unlock()
	wake <- struct{}{}
	awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(renewalAt60s)) })
	clock.advance(60 * time.Second)
	close(wake)
	<-done
	if calls.Load() != 1 || clock.activeCount() != 0 {
		t.Fatal("inactive/closed worker retained a timer or revived old work", calls.Load(), clock.activeCount())
	}
}

func TestScopedWorkerFailedUnknownOrNonAdvancingLeaseGetsOnlyOneAttempt(t *testing.T) {
	for _, scenario := range []string{"unknown", "nonadvancing", "expired"} {
		t.Run(scenario, func(t *testing.T) {
			clock := &renewalTestClock{now: time.Unix(1000, 0), changed: make(chan struct{}, 32)}
			start := clock.Now()
			var mu sync.Mutex
			var calls atomic.Int32
			var snapshots atomic.Int32
			rows := []scopedLeaseRenewal{{lane: 2, key: new(int), deadline: start.Add(30 * time.Second).UnixMilli()}}
			rows[0].refresh = func(context.Context) error {
				calls.Add(1)
				if scenario == "nonadvancing" {
					mu.Lock()
					rows[0].key = new(int) // A new holder with the old short deadline.
					mu.Unlock()
				}
				clock.signal()
				return errors.New("actual source outcome is unknown")
			}
			c := &scopedEnhancementController{ports: scopedEnhancementControllerPorts{now: clock.Now, newTimer: clock.NewTimer,
				renewals: func() []scopedLeaseRenewal {
					mu.Lock()
					result := append([]scopedLeaseRenewal(nil), rows...)
					mu.Unlock()
					snapshots.Add(1)
					clock.signal()
					return result
				}}}
			wake, done := make(chan struct{}, 1), make(chan struct{})
			go func() { defer close(done); c.runWorker(wake) }()
			t.Cleanup(func() {
				select {
				case <-done:
				default:
					close(wake)
					<-done
				}
			})
			awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(renewalAt30s)) })
			if scenario == "expired" {
				clock.advance(30 * time.Second)
			} else {
				clock.advance(renewalAt30s)
				awaitRenewalTest(t, clock, func() bool { return calls.Load() == 1 })
			}
			awaitRenewalTest(t, clock, func() bool { return snapshots.Load() >= 2 && clock.activeCount() == 0 })
			clock.advance(time.Second)
			close(wake)
			<-done
			want := int32(1)
			if scenario == "expired" {
				want = 0
			}
			if calls.Load() != want || clock.activeCount() != 0 {
				t.Fatal("lease deadline renewed/retried after failure or expiry", calls.Load(), want)
			}
		})
	}
}

func TestScopedLeaseRenewalAdmissionUsesOriginalDeadlineFloorAndEarliestCohort(t *testing.T) {
	now := time.Unix(1000, 0)
	first, second, third := new(int), new(int), new(int)
	rows := []scopedLeaseRenewal{{lane: 0, key: first, deadline: now.Add(30 * time.Second).UnixMilli(), refresh: func(context.Context) error { return nil }},
		{lane: 1, key: second, deadline: now.Add(20 * time.Second).UnixMilli(), refresh: func(context.Context) error { return nil }},
		{lane: 2, key: third, deadline: now.Add(25 * time.Second).UnixMilli(), refresh: func(context.Context) error { return nil }}}
	var attempted [3]scopedLeaseRenewalAttempt
	if next := nextScopedLeaseRenewal(rows, attempted, now); next == nil || next.key != second {
		t.Fatal("maintenance did not select the earliest actual collection")
	}
	attempted[1] = scopedLeaseRenewalAttempt{key: second, deadline: rows[1].deadline}
	if next := nextScopedLeaseRenewal(rows, attempted, now); next == nil || next.key != third {
		t.Fatal("one failed collection suppressed another independent owner")
	}
	attempted[2] = scopedLeaseRenewalAttempt{key: third, deadline: rows[2].deadline}
	if next := nextScopedLeaseRenewal(rows, attempted, now); next == nil || next.key != first {
		t.Fatal("normal F1 renewal suppressed a saved directive's independent work")
	}
	if next := nextScopedLeaseRenewal(rows, attempted, now.Add(30*time.Second)); next != nil {
		t.Fatal("an expired timer revived a source", next)
	}
	if nextScopedLeaseRenewal(nil, attempted, now) != nil {
		t.Fatal("empty or unavailable collections scheduled work")
	}
	var calls int
	rows[0].refresh = func(context.Context) error { calls++; return nil }
	rows[0].run(now.Add(30 * time.Second))
	if calls != 0 {
		t.Fatal("a queued late timer invoked the original source callback")
	}
}

func TestScopedWorkerSameDeadlineReplacementCannotBypassAttemptFloorAcrossMissingAdmission(t *testing.T) {
	clock := &renewalTestClock{now: time.Unix(1000, 0), changed: make(chan struct{}, 32)}
	start := clock.Now()
	var mu sync.Mutex
	var attempts, reads atomic.Int32
	visible := true
	a, b, ckey := new(int), new(int), new(int)
	row := scopedLeaseRenewal{lane: 2, key: a, deadline: start.Add(30 * time.Second).UnixMilli()}
	row.refresh = func(context.Context) error {
		attempts.Add(1)
		mu.Lock()
		row.key = b     // Actual replacement can keep the parent's old deadline.
		visible = false // Its first post-callback admission is temporarily busy.
		mu.Unlock()
		clock.signal()
		return nil
	}
	c := &scopedEnhancementController{ports: scopedEnhancementControllerPorts{now: clock.Now, newTimer: clock.NewTimer,
		renewals: func() []scopedLeaseRenewal {
			mu.Lock()
			defer mu.Unlock()
			reads.Add(1)
			defer clock.signal()
			if !visible {
				return nil
			}
			return []scopedLeaseRenewal{row}
		}}}
	wake, done := make(chan struct{}, 1), make(chan struct{})
	go func() { defer close(done); c.runWorker(wake) }()
	t.Cleanup(func() {
		select {
		case <-done:
		default:
			close(wake)
			<-done
		}
	})
	awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(renewalAt30s)) })
	clock.advance(renewalAt30s)
	awaitRenewalTest(t, clock, func() bool { return attempts.Load() == 1 && reads.Load() >= 2 && clock.activeCount() == 0 })
	mu.Lock()
	visible = true // The later Install wake can now see B with the same deadline.
	mu.Unlock()
	wake <- struct{}{}
	awaitRenewalTest(t, clock, func() bool { return reads.Load() >= 3 })
	clock.advance(time.Second)
	if attempts.Load() != 1 || clock.activeCount() != 0 {
		t.Fatal("same-window B bypassed the attempted deadline floor after a missing admission")
	}
	mu.Lock()
	row = scopedLeaseRenewal{lane: 2, key: ckey, deadline: start.Add(60 * time.Second).UnixMilli(), refresh: func(context.Context) error { attempts.Add(1); clock.signal(); return nil }}
	mu.Unlock()
	wake <- struct{}{}
	awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(renewalAt60s)) })
	clock.advance(29 * time.Second)
	awaitRenewalTest(t, clock, func() bool { return attempts.Load() == 2 && clock.activeCount() == 0 })
	clock.advance(time.Hour)
	close(wake)
	<-done
	if attempts.Load() != 2 {
		t.Fatal("strictly forward C was suppressed, or an attempted window was retried", attempts.Load())
	}
}

func TestScopedLeaseRenewalKnownBusyWaitIsSingleBoundedAndCancellationAware(t *testing.T) {
	for _, scenario := range []string{"brief-busy", "still-busy", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			var mu sync.Mutex
			mu.Lock()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- lockScopedLeaseRenewal(ctx, &mu) }()
			switch scenario {
			case "brief-busy":
				// The in-process controller releases during the one explicit wait.
				time.Sleep(5 * time.Millisecond)
				mu.Unlock()
			case "cancelled":
				cancel()
			}
			select {
			case err := <-done:
				if scenario == "brief-busy" {
					if err != nil {
						t.Fatal("one transient collision consumed renewal", err)
					}
					mu.Unlock()
				} else {
					mu.Unlock()
					if err == nil || scenario == "still-busy" && !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
						t.Fatal("busy or cancelled controller masqueraded as successful renewal", err)
					}
				}
			case <-time.After(time.Second):
				t.Fatal("controller busy wait exceeded the original bounded context")
			}
		})
	}
}

func TestScopedWorkerKeepsOriginalScheduledTicketAcrossUnknownAdmissionWithoutPolling(t *testing.T) {
	for _, scenario := range []string{"brief-admission-busy", "cleared", "source-revoked", "late-expired", "closed"} {
		t.Run(scenario, func(t *testing.T) {
			clock := &renewalTestClock{now: time.Unix(1000, 0), changed: make(chan struct{}, 32)}
			start := clock.Now()
			var admitted, sourceCurrent atomic.Bool
			admitted.Store(true)
			sourceCurrent.Store(true)
			var snapshots, attempts, completed atomic.Int32
			row := scopedLeaseRenewal{lane: 2, key: new(int), deadline: start.Add(30 * time.Second).UnixMilli(), refresh: func(context.Context) error {
				attempts.Add(1)
				defer clock.signal()
				if !sourceCurrent.Load() {
					return errors.New("exact owned source has cleared or been revoked")
				}
				completed.Add(1)
				return nil
			}}
			c := &scopedEnhancementController{ports: scopedEnhancementControllerPorts{now: clock.Now, newTimer: clock.NewTimer,
				renewals: func() []scopedLeaseRenewal {
					snapshots.Add(1)
					defer clock.signal()
					if admitted.Load() {
						return []scopedLeaseRenewal{row}
					}
					return nil // Unknown admission, not a confirmed source/Stop fact.
				}}}
			wake, done := make(chan struct{}, 1), make(chan struct{})
			go func() { defer close(done); c.runWorker(wake) }()
			t.Cleanup(func() {
				select {
				case <-done:
				default:
					close(wake)
					<-done
				}
			})
			awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(renewalAt30s)) })
			admitted.Store(false)
			if scenario == "cleared" || scenario == "source-revoked" {
				sourceCurrent.Store(false)
			}
			wake <- struct{}{} // A successful empty flush; no later wake follows.
			awaitRenewalTest(t, clock, func() bool { return snapshots.Load() >= 2 && clock.activeAt(start.Add(renewalAt30s)) })
			if scenario == "closed" {
				close(wake)
				<-done
				clock.advance(30 * time.Second)
			} else {
				reads := snapshots.Load()
				clock.advance(renewalAt30s - time.Second)
				if attempts.Load() != 0 || snapshots.Load() != reads {
					t.Fatal("unknown admission caused polling or early callback")
				}
				if scenario == "late-expired" {
					clock.advance(6 * time.Second)
				} else {
					clock.advance(time.Second)
					awaitRenewalTest(t, clock, func() bool { return attempts.Load() == 1 })
				}
				awaitRenewalTest(t, clock, func() bool { return clock.activeCount() == 0 })
				clock.advance(time.Hour)
				close(wake)
				<-done
			}
			wantAttempts, wantCompleted := int32(1), int32(0)
			if scenario == "brief-admission-busy" {
				wantCompleted = 1
			}
			if scenario == "late-expired" || scenario == "closed" {
				wantAttempts = 0
			}
			if attempts.Load() != wantAttempts || completed.Load() != wantCompleted || clock.activeCount() != 0 {
				t.Fatal("original ticket was lost, retried, extended or used after source/Stop expiry", attempts.Load(), completed.Load())
			}
		})
	}
}

func TestScopedWorkerMissingLaneRetainsItsOriginalDeadlineWhileOtherLaneRemainsVisible(t *testing.T) {
	for _, missing := range []int{0, 1} {
		t.Run([]string{"missing-earliest-normal", "missing-later-temporary"}[missing], func(t *testing.T) {
			clock := &renewalTestClock{now: time.Unix(1000, 0), changed: make(chan struct{}, 32)}
			start := clock.Now()
			var visible [2]atomic.Bool
			visible[0].Store(true)
			visible[1].Store(true)
			var calls [2]atomic.Int32
			var reads atomic.Int32
			rows := []scopedLeaseRenewal{
				{lane: 2, key: new(int), deadline: start.Add(30 * time.Second).UnixMilli(), refresh: func(context.Context) error { calls[0].Add(1); clock.signal(); return nil }},
				{lane: 0, key: new(int), deadline: start.Add(40 * time.Second).UnixMilli(), refresh: func(context.Context) error { calls[1].Add(1); clock.signal(); return nil }},
			}
			c := &scopedEnhancementController{ports: scopedEnhancementControllerPorts{now: clock.Now, newTimer: clock.NewTimer,
				renewals: func() []scopedLeaseRenewal {
					reads.Add(1)
					defer clock.signal()
					var current []scopedLeaseRenewal
					for i, row := range rows {
						if visible[i].Load() {
							current = append(current, row)
						}
					}
					return current
				}}}
			wake, done := make(chan struct{}, 1), make(chan struct{})
			go func() { defer close(done); c.runWorker(wake) }()
			t.Cleanup(func() {
				select {
				case <-done:
				default:
					close(wake)
					<-done
				}
			})
			awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(renewalAt30s)) })
			visible[missing].Store(false)
			wake <- struct{}{}
			awaitRenewalTest(t, clock, func() bool { return reads.Load() >= 2 && clock.activeAt(start.Add(renewalAt30s)) })
			clock.advance(renewalAt30s)
			awaitRenewalTest(t, clock, func() bool {
				return calls[0].Load() == 1 && clock.activeAt(start.Add(40*time.Second-scopedLeaseRenewalLead))
			})
			clock.advance(10 * time.Second)
			awaitRenewalTest(t, clock, func() bool { return calls[1].Load() == 1 && clock.activeCount() == 0 })
			clock.advance(time.Hour)
			close(wake)
			<-done
			if calls[0].Load() != 1 || calls[1].Load() != 1 {
				t.Fatal("another visible lane erased, delayed, extended or retried an original ticket", calls[0].Load(), calls[1].Load())
			}
		})
	}
}
