package netpilot

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"

	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// These tests prove refusal, scheduling isolation and retention only. Literal
// opaque pointers never provide a positive Current, an ACK or route authority.
func TestScopedFailureBoundaryForeignRenewalTokenCannotReplaceCustody(t *testing.T) {
	c, service, config, network, result, calls := scopedControllerFixture(t)
	owned, foreign := &native.ScopedEnhancementExecutionCollection{}, &native.ScopedEnhancementExecutionCollection{}
	core, learner := &appservice.RuntimeEnhancementExecutionCollection{}, &appservice.RuntimeEnhancementTargetLearner{}
	request := scopedControllerRequest(config, network, result)
	pending := &scopedControllerTestOutcome{}
	until := time.Now().Add(scopedEnhancementPendingRetryBudget)
	c.owned, c.ownedCore, c.learner, c.service = owned, core, learner, service
	c.renewalRequest = &request
	c.pending, c.pendingLearner, c.pendingUntil = []appservice.RuntimeEnhancementTargetOutcomeWitness{pending}, learner, until
	c.mu.Lock()
	err := c.refreshLocked(t.Context(), service, request, foreign)
	c.mu.Unlock()
	if !errors.Is(err, native.ErrScopedEnhancementCollectionConflict) || len(*calls) != 1 || (*calls)[0] != "core" ||
		c.owned != owned || c.ownedCore != core || c.learner != learner || c.service != service || c.renewalRequest != &request ||
		len(c.pending) != 1 || c.pending[0] != pending || c.pendingLearner != learner || c.pendingUntil != until {
		t.Fatal("foreign renewal reached publication or changed original custody", err, *calls)
	}
	if owned.Current() || foreign.Current() || core.Current() || learner.Current() {
		t.Fatal("negative orchestration references unexpectedly acquired authority")
	}
}

func TestScopedFailureBoundaryRenewalAdmissionPanicDoesNotPoisonNextRead(t *testing.T) {
	key := new(int)
	deadline := time.Now().Add(30 * time.Second).UnixMilli()
	admissions, refreshes := 0, 0
	row := scopedLeaseRenewal{lane: 2, key: key, deadline: deadline, refresh: func(context.Context) error {
		refreshes++
		return errors.New("negative scheduling model has no source")
	}}
	c := &scopedEnhancementController{ports: scopedEnhancementControllerPorts{renewals: func() []scopedLeaseRenewal {
		admissions++
		panic("controlled renewal admission failure")
	}}}
	if rows := c.leaseRenewals(); rows != nil || admissions != 1 || refreshes != 0 {
		t.Fatal("panicking admission published a ticket or invoked maintenance", admissions, refreshes)
	}
	c.ports.renewals = func() []scopedLeaseRenewal {
		admissions++
		return []scopedLeaseRenewal{row}
	}
	rows := c.leaseRenewals()
	if len(rows) != 1 || rows[0].key != key || rows[0].deadline != deadline || rows[0].lane != row.lane ||
		admissions != 2 || refreshes != 0 || c.owned != nil || c.service != nil || len(c.pending) != 0 {
		t.Fatal("admission recovery rebased or invoked the original scheduling ticket")
	}
}

type scopedFailureCompanionState struct {
	temporaryService, persistentService   *appservice.Service
	temporaryOwned                        *native.TemporaryTargetScopedExecutionCollection
	persistentOwned                       *native.PersistentRepairScopedExecutionCollection
	temporaryProfile, persistentProfile   string
	temporarySequence, persistentSequence uint64
	temporaryUntil, persistentUntil       time.Time
}

// Both peer mutexes are held by the caller; no queue or Native read is needed.
func scopedFailureCompanionStateLocked() scopedFailureCompanionState {
	return scopedFailureCompanionState{
		temporaryService: productionTemporaryTargets.service, persistentService: productionPersistentRepairs.service,
		temporaryOwned: productionTemporaryTargets.owned, persistentOwned: productionPersistentRepairs.owned,
		temporaryProfile: productionTemporaryTargets.profile, persistentProfile: productionPersistentRepairs.profile,
		temporarySequence: productionTemporaryTargets.observationSequence, persistentSequence: productionPersistentRepairs.observationSequence,
		temporaryUntil: productionTemporaryTargets.observationRetryUntil, persistentUntil: productionPersistentRepairs.observationRetryUntil,
	}
}

func scopedFailureLockCompanions() func() {
	productionPersistentRepairs.mu.Lock()
	productionTemporaryTargets.mu.Lock()
	return func() {
		productionTemporaryTargets.mu.Unlock()
		productionPersistentRepairs.mu.Unlock()
	}
}

func TestScopedFailureBoundaryBusyCompanionsPreserveForeignServiceReceipt(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	foreign := appservice.New()
	t.Cleanup(func() { _ = foreign.Close() })
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	w := &scopedControllerTerminalOutcome{until: time.Now().Add(scopedEnhancementPendingRetryBudget).UnixMilli(), flow: &appservice.RuntimeEnhancementTargetFlow{}}
	c.service, c.learner = service, learner
	c.pending, c.pendingLearner, c.pendingUntil = []appservice.RuntimeEnhancementTargetOutcomeWitness{w}, learner, time.UnixMilli(w.until)
	originalUntil := c.pendingUntil
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		t.Fatal("foreign Service drained the original receipt lane")
		return nil
	}
	unlock := scopedFailureLockCompanions()
	defer unlock()
	before := scopedFailureCompanionStateLocked()
	if err := c.flush(t.Context(), foreign); !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) ||
		c.service != service || c.learner != learner || len(c.pending) != 1 || c.pending[0] != w ||
		c.pendingLearner != learner || c.pendingUntil != originalUntil || c.owned != nil ||
		scopedFailureCompanionStateLocked() != before {
		t.Fatal("busy companion result was lost or original receipt custody changed", err)
	}
}

// Trigger an actual parent cancellation precisely during WithTimeout's parent
// deadline read. Err and Done always delegate to the real cancelled context.
type scopedFailureCancelOnDeadline struct {
	context.Context
	cancel context.CancelFunc
	reads  atomic.Int32
}

func (c *scopedFailureCancelOnDeadline) Deadline() (time.Time, bool) {
	c.reads.Add(1)
	c.cancel()
	return c.Context.Deadline()
}

func TestScopedFailureBoundaryCancellationAfterCompanionAdmissionDoesNoWork(t *testing.T) {
	// Stop the production worker from entering either peer between snapshots.
	// Their actual ownership is retained; it is never reset for this test.
	productionScopedEnhancements.mu.Lock()
	defer productionScopedEnhancements.mu.Unlock()
	unlock := scopedFailureLockCompanions()
	before := scopedFailureCompanionStateLocked()
	unlock()
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := &scopedFailureCancelOnDeadline{Context: parent, cancel: cancel}
	if parent.Err() != nil {
		t.Fatal("parent was cancelled before admission")
	}
	err := flushCompanionScopedOutcomes(ctx)
	unlock = scopedFailureLockCompanions()
	defer unlock()
	if !errors.Is(err, context.Canceled) || parent.Err() != context.Canceled || ctx.reads.Load() == 0 || scopedFailureCompanionStateLocked() != before {
		t.Fatal("post-admission cancellation entered a companion report or changed ownership", err)
	}
}

type scopedFailureExpiredRow struct{ until int64 }

func (*scopedFailureExpiredRow) Current() bool { panic("expired row Current was consulted") }
func (*scopedFailureExpiredRow) Lease() *appservice.RuntimeEnhancementExecutionLease {
	panic("expired row lease was consulted")
}
func (*scopedFailureExpiredRow) Facts() appservice.RuntimeEnhancementTargetOutcome {
	panic("expired row facts were consulted")
}
func (w *scopedFailureExpiredRow) TerminalObservationRetryUntilUnixMS() int64 { return w.until }

func TestScopedFailureBoundaryFreshExpiredReceiptDropsBeforeAuthorityOrIngest(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	c.service, c.learner = service, learner
	w := &scopedFailureExpiredRow{until: time.Now().Add(-time.Millisecond).UnixMilli()}
	drains := 0
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		drains++
		if drains == 1 {
			return []appservice.RuntimeEnhancementTargetOutcomeWitness{w}
		}
		return nil
	}
	c.ports.learnerCurrent = func(*appservice.RuntimeEnhancementTargetLearner) bool {
		t.Fatal("expired receipt reached a learner authority check")
		return false
	}
	c.ports.ingest = func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		t.Fatal("expired receipt reached ingestion")
		return nil
	}
	c.mu.Lock()
	err := c.flushOutcomesLocked(t.Context(), service)
	c.mu.Unlock()
	if err != nil || drains != 2 || c.pending != nil || c.pendingLearner != nil || !c.pendingUntil.IsZero() ||
		c.owned != nil || c.service != service || c.learner != learner {
		t.Fatal("fresh expired receipt claimed another attempt, ACK or publication", err, drains)
	}
}

func TestScopedFailureBoundaryDeferredWorkerPanicKeepsOriginalReceiptAndRetry(t *testing.T) {
	c, service, _, _, _, _ := scopedControllerFixture(t)
	// Renewal tickets use Unix milliseconds. Align only the scheduler clock;
	// the receipt below retains its independent real wall-clock deadline.
	clock := &renewalTestClock{now: time.Now().Truncate(time.Millisecond), changed: make(chan struct{}, 32)}
	start := clock.Now()
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	w := &scopedControllerTerminalOutcome{until: time.Now().Add(scopedEnhancementPendingRetryBudget).UnixMilli(), flow: &appservice.RuntimeEnhancementTargetFlow{}}
	originalReceiptUntil, originalFlow := w.until, w.flow
	c.learner, c.service = learner, service
	c.pending, c.pendingLearner = []appservice.RuntimeEnhancementTargetOutcomeWitness{nil, w}, learner
	c.pendingUntil, c.pendingBatch = time.Now().Add(-time.Millisecond), 1
	originalUntil := c.pendingUntil
	c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
	c.ports.learnerCurrent = func(value *appservice.RuntimeEnhancementTargetLearner) bool { return value.Current() }
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		t.Error("retained failed receipt drained a successor batch")
		return nil
	}
	var ingests, renewals atomic.Int32
	c.ports.ingest = func(_ context.Context, got *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		if got != learner || len(rows) != 1 || rows[0] != w || rows[0].Current() || rows[0].Lease() != nil ||
			w.until != originalReceiptUntil || w.flow != originalFlow {
			t.Error("negative scheduling model acquired or changed receipt authority")
		}
		ingests.Add(1)
		clock.signal()
		panic("controlled deferred receipt consumer failure")
	}
	key := new(int)
	c.ports.renewals = func() []scopedLeaseRenewal {
		return []scopedLeaseRenewal{{lane: 2, key: key, deadline: start.Add(scopedLeaseRenewalLead + 25*time.Millisecond).UnixMilli(), refresh: func(context.Context) error {
			renewals.Add(1)
			clock.signal()
			return errors.New("negative scheduling model has no source")
		}}}
	}
	wake, done := make(chan struct{}, 1), make(chan struct{})
	go func() { defer close(done); c.runWorker(wake) }()
	t.Cleanup(func() {
		close(wake)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("failed deferred worker did not release its lane")
		}
	})
	awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(25 * time.Millisecond)) })
	clock.advance(25 * time.Millisecond)
	awaitRenewalTest(t, clock, func() bool {
		return ingests.Load() == 1 && clock.activeAt(start.Add(75*time.Millisecond))
	})
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) != 1 || c.pending[0] != w || c.pendingLearner != learner || c.pendingUntil != originalUntil ||
		c.pendingBatch != 1 || w.until != originalReceiptUntil || w.flow != originalFlow || c.owned != nil || c.ownedCore != nil ||
		c.service != service || c.learner != learner || renewals.Load() != 0 || w.Current() || learner.Current() {
		t.Fatal("deferred panic changed receipt custody, rebased its budget or published maintenance")
	}
}
