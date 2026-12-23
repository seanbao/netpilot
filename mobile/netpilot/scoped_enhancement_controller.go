package netpilot

import (
	"context"
	"reflect"
	"sync"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

const scopedEnhancementControllerBudget = 2 * time.Second
const scopedEnhancementPendingRetryBudget = 500 * time.Millisecond

// Coalesce new asynchronous notifications only. A wake never restarts
// this window. Explicit flushes, retries and scheduled renewals keep their
// own deadlines and the socket path never waits for the consumer.
const scopedLearningWindow = 4 * time.Millisecond
const scopedLearningRetry = 50 * time.Millisecond

// These unexported ports are fixed by the in-process composition, never by a
// protobuf envelope. Tests can exercise replacement orchestration without
// manufacturing Core consent or pretending to be an actual native owner.
type scopedEnhancementControllerPorts struct {
	writerRelease      func(*appservice.Service) <-chan struct{}
	scheduleChanges    <-chan struct{}
	coalesceWindow     time.Duration
	renewalSource      func(*native.ScopedEnhancementExecutionCollection, context.Context) (native.ScopedExecutionRenewalReference, error)
	prepareCore        func(context.Context, *appservice.Service, appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error)
	hasScopes          func(*appservice.RuntimeEnhancementExecutionCollection) bool
	prepareLearner     func(context.Context, *appservice.Service, *appservice.RuntimeEnhancementExecutionCollection) (*appservice.RuntimeEnhancementTargetLearner, error)
	prepare            func(context.Context, *appservice.RuntimeEnhancementExecutionCollection, *appservice.RuntimeEnhancementTargetLearner) (*native.ScopedEnhancementExecutionCollection, error)
	install            func(context.Context, *native.ScopedEnhancementExecutionCollection, *native.ScopedEnhancementExecutionCollection) error
	clear              func(context.Context, *appservice.RuntimeEnhancementExecutionCollection, *native.ScopedEnhancementExecutionCollection) error
	empty              func() bool
	learnerCurrent     func(*appservice.RuntimeEnhancementTargetLearner) bool
	drainChains        func(int) []appservice.RuntimeEnhancementTargetChainRetirementWitness
	retireChains       func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetChainRetirementWitness) (appservice.RuntimeEnhancementTargetChainRetirementResult, error)
	drain              func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness
	ingest             func(context.Context, *appservice.RuntimeEnhancementTargetLearner, []appservice.RuntimeEnhancementTargetOutcomeWitness) error
	wake               func() <-chan struct{}
	observationPending func() bool
	renewals           func() []scopedLeaseRenewal
	now                func() time.Time
	newTimer           func(time.Duration) scopedWorkerTimer
}

type scopedEnhancementController struct {
	schedule       scopedLeaseSchedule
	mu             sync.Mutex
	owned          *native.ScopedEnhancementExecutionCollection
	ownedCore      *appservice.RuntimeEnhancementExecutionCollection
	learner        *appservice.RuntimeEnhancementTargetLearner
	service        *appservice.Service
	renewalRequest *appservice.RuntimeEnhancementExecutionCollectionRequest
	pending        []appservice.RuntimeEnhancementTargetOutcomeWitness
	pendingLearner *appservice.RuntimeEnhancementTargetLearner
	pendingUntil   time.Time
	positions      [64]uint8
	batch          *appservice.LearningBatch
	pendingBatch   uint64 // Scheduling identity only; never observation authority.
	retryLimit     int    // Nonzero only after an original source recheck failed.
	priorityUsed   bool   // At most one deadline-driven partition per drained batch.
	workerOnce     sync.Once
	ports          scopedEnhancementControllerPorts
}

var productionScopedEnhancements = scopedEnhancementController{ports: scopedEnhancementControllerPorts{
	writerRelease:  (*appservice.Service).LearningWriterRelease,
	coalesceWindow: scopedLearningWindow,
	renewalSource:  (*native.ScopedEnhancementExecutionCollection).ReadContextForRenewal,
	prepareCore: func(ctx context.Context, service *appservice.Service, req appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
		return service.PrepareRuntimeEnhancementExecutionCollection(ctx, req)
	},
	hasScopes: func(core *appservice.RuntimeEnhancementExecutionCollection) bool { return len(core.Leases()) != 0 },
	prepareLearner: func(ctx context.Context, service *appservice.Service, core *appservice.RuntimeEnhancementExecutionCollection) (*appservice.RuntimeEnhancementTargetLearner, error) {
		return service.PrepareRuntimeEnhancementTargetLearning(ctx, core)
	},
	prepare: func(ctx context.Context, core *appservice.RuntimeEnhancementExecutionCollection, learner *appservice.RuntimeEnhancementTargetLearner) (*native.ScopedEnhancementExecutionCollection, error) {
		return native.PrepareScopedEnhancementExecutionCollection(ctx, core, native.ScopedEnhancementLearnerHealth(learner))
	},
	install:        native.InstallScopedEnhancementExecutionCollection,
	clear:          native.ClearScopedEnhancementExecutionCollection,
	empty:          native.ScopedEnhancementExecutionRegistryEmpty,
	learnerCurrent: func(learner *appservice.RuntimeEnhancementTargetLearner) bool { return learner.Current() },
	drainChains:    native.DrainScopedEnhancementChainRetirements,
	retireChains: func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetChainRetirementWitness) (appservice.RuntimeEnhancementTargetChainRetirementResult, error) {
		return learner.RetireTransferChains(ctx, rows)
	},
	drain: drainScopedEnhancementOutcomes,
	ingest: func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, outcomes []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		var startedUnixNS int64
		for _, outcome := range outcomes {
			if observed, ok := outcome.(interface{ TargetIngestDiagnosticEnabled() bool }); ok && observed.TargetIngestDiagnosticEnabled() {
				startedUnixNS = time.Now().UnixNano()
				break
			}
		}
		_, err := learner.IngestPending(ctx, outcomes)
		if ctx.Err() == nil && (err == context.DeadlineExceeded || err == appservice.ErrRuntimeEnhancementControlBusy) {
			for _, row := range outcomes {
				if tcp, ok := row.(*native.ScopedEnhancementTCPOutcome); ok {
					tcp.ObserveTerminalDeferral()
				}
			}
		}
		if startedUnixNS != 0 {
			finishedUnixNS := time.Now().UnixNano()
			for _, outcome := range outcomes {
				if observed, ok := outcome.(interface{ ObserveTargetIngestFirstReturn(int64, int64, error) }); ok {
					observed.ObserveTargetIngestFirstReturn(startedUnixNS, finishedUnixNS, err)
				}
			}
		}
		if err == nil {
			for _, outcome := range outcomes {
				if ack, ok := outcome.(interface{ AcknowledgeSettledTargetOutcome() }); ok {
					ack.AcknowledgeSettledTargetOutcome()
				}
			}
		}
		return err
	},
	wake:               native.ScopedEnhancementTCPOutcomeWake,
	observationPending: native.ScopedEnhancementUDPObservationPending,
}}

// One existing worker and one 64-row Core transaction budget serve both
// protocols. Reserve half a batch for each under sustained load; unused room
// goes to the other queue. Native drains re-signal the same bounded wake slot.
func drainScopedEnhancementOutcomes(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	return drainScopedEnhancementOutcomeBatch(limit, native.DrainScopedEnhancementTCPOutcomes, native.DrainScopedEnhancementUDPObservations)
}

func drainScopedEnhancementOutcomeBatch(limit int, tcp, udp func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	if limit <= 0 {
		return nil
	}
	limit = min(limit, native.MaxScopedEnhancementTCPOutcomeDrain)
	rows := tcp((limit + 1) / 2)
	if remaining := limit - len(rows); remaining > 0 {
		rows = append(rows, udp(remaining)...)
	}
	if len(rows) < limit {
		rows = append(rows, tcp(limit-len(rows))...)
	}
	return rows
}

// flush receives only opaque receipts drained by the actual native lane. It
// precedes catalog re-admission: an old accepted capture cannot be extended just
// to ingest a late receipt. This process-local cache never advances the request's
// configuration/state fence. Source-invalid receipts are discarded, not failures.
func (c *scopedEnhancementController) flush(parent context.Context, service *appservice.Service) (err error) {
	defer func() {
		if recover() != nil {
			err = native.ErrScopedEnhancementUnavailable
		}
	}()
	if c == nil || parent == nil || parent.Err() != nil || service == nil {
		return native.ErrScopedEnhancementUnavailable
	}
	if !c.mu.TryLock() {
		return appservice.ErrRuntimeEnhancementControlBusy
	}
	defer c.mu.Unlock()
	return c.flushLocked(parent, service)
}

func (c *scopedEnhancementController) flushLocked(parent context.Context, service *appservice.Service) error {
	err := c.flushOutcomesLocked(parent, service)
	// The original finite Close carrier gets its next attempt before unrelated
	// maintenance can spend its two-second control budget. Once this batch is
	// ACKed/expired, the self pass yields before draining another batch below.
	if c.pendingTerminalUntilLocked() > time.Now().UnixMilli() {
		if other := flushCompanionScopedOutcomes(parent); err == nil {
			err = other
		}
		return err
	}
	if other := productionPersistentRepairs.flushOwned(parent); err == nil {
		err = other
	}
	if other := productionTemporaryTargets.flushOwned(parent); err == nil {
		err = other
	}
	return err
}

// Peers also own finite EOF receipts (500ms). Offer both existing report
// passes before synchronous maintenance; defer only their observation refresh.
// This helper never prepares/replaces a holder or invents an ACK.
func flushCompanionScopedOutcomes(parent context.Context) error {
	if parent == nil || parent.Err() != nil {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	ctx, cancel := context.WithTimeout(parent, scopedEnhancementControllerBudget)
	defer cancel()
	err := func() error {
		peer := &productionPersistentRepairs
		if !peer.mu.TryLock() {
			return appservice.ErrRuntimeEnhancementControlBusy
		}
		defer peer.mu.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return peer.flushLocked(ctx)
	}()
	other := func() error {
		peer := &productionTemporaryTargets
		if !peer.mu.TryLock() {
			return appservice.ErrRuntimeEnhancementControlBusy
		}
		defer peer.mu.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if peer.service == nil {
			return nil
		} // Preserve flushOwned's no-owner/no-drain boundary.
		return peer.flushLocked(ctx, peer.service)
	}()
	if err == nil {
		err = other
	}
	return err
}

// Caller holds mu. This is the existing opaque consumer, including its original
// chain retirement/source fences; it does not allocate any new ACK capability.
func (c *scopedEnhancementController) flushOutcomesLocked(parent context.Context, service *appservice.Service) error {
	if c.learner == nil || c.service != service {
		return nil // No owned learner: never drain another Service's live receipt.
	}
	existingBatch := len(c.pending) != 0
	if existingBatch && c.batch == nil {
		c.beginBatch()
	}
	defer c.publishBatch()
	ctx, cancel := context.WithTimeout(parent, scopedEnhancementControllerBudget)
	defer cancel()
	// The last native drain may requeue an unconfirmed UDP receipt after
	// its wake was consumed. Check even on a short or expired TCP batch.
	finish := func() error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if c.ports.observationPending != nil && c.ports.observationPending() {
			return appservice.ErrRuntimeEnhancementObservationPending
		}
		return nil
	}
	if c.ports.drainChains != nil && c.ports.retireChains != nil {
		rows := c.ports.drainChains(64)
		if len(rows) != 0 {
			result, err := c.ports.retireChains(ctx, c.learner, rows)
			native.AcknowledgeScopedEnhancementChainRetirements(rows, result)
			if err != nil {
				return err
			}
			for i := range rows {
				if i >= len(result.Settled) || !result.Settled[i] {
					return native.ErrScopedEnhancementUnavailable
				}
			}
		}
	}
	if c.pendingLearner != c.learner {
		c.retainEstablishedPending()
	}
	if existingBatch && len(c.pending) == 0 {
		return finish() // Retired/expired original batch yields; never drain its successor here.
	}
	// The queue is bounded at 256 and Core accepts 64 witnesses per transaction. The
	// native dequeue re-signals any remainder if this cooperative budget expires.
	for batch := 0; batch < 4; batch++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		outcomes := c.pending
		batchLearner := c.pendingLearner
		if len(outcomes) == 0 {
			outcomes = c.ports.drain(64)
			batchLearner = c.learner
			if len(outcomes) != 0 {
				c.pending, c.pendingLearner = outcomes, c.learner
				c.pendingUntil = time.Now().Add(scopedEnhancementPendingRetryBudget)
				c.pendingBatch++
				c.beginBatch()
			}
		}
		if len(outcomes) == 0 {
			return finish()
		}
		// Each private terminal keeps its original Close-anchored fence, even when
		// first dequeue happened near that boundary. Never rebase it to now.
		c.retireFinishedReceipts()
		outcomes = c.pending
		if len(outcomes) == 0 {
			c.clearPending()
			if existingBatch {
				return finish()
			}
			continue
		}
		if !time.Now().Before(c.pendingUntil) {
			// Ordinary facts keep the original batch's 500ms budget. A real
			// closed TCP receipt has its own immutable native Close deadline;
			// keep only that original carrier, never extend the whole batch or
			// reassign it to the current learner. Native also bounds it by the
			// original monotonic Close and fails closed on wall-clock rollback.
			c.filterPending(func(_ int, w pendingOutcome) appservice.LearningDisposition {
				if tcp, ok := w.(*native.ScopedEnhancementTCPOutcome); ok {
					if tcp.TerminalObservationPending() {
						return appservice.LearningPending
					}
				} else if deadline, ok := w.(interface{ TerminalObservationRetryUntilUnixMS() int64 }); ok && deadline.TerminalObservationRetryUntilUnixMS() > time.Now().UnixMilli() {
					if facts := w.Facts(); facts.Kind == "transport_closed" && facts.Flow != nil && scopedUnsettledTerminal(w) {
						return appservice.LearningPending
					}
				}
				return appservice.LearningExpired
			})
			outcomes = c.pending
			if len(outcomes) == 0 {
				c.clearPending()
				if existingBatch {
					return finish()
				}
				continue
			}
		}
		// After a failed final fence, narrow the next attempt within
		// the original batch. The learner, per-target order and all
		// deadlines survive both narrowing and independent retries.
		end := len(c.pending)
		if c.retryLimit > 0 && end > c.retryLimit {
			end = c.retryLimit
			outcomes = outcomes[:end]
		}
		var mask uint64
		if !c.ports.learnerCurrent(batchLearner) {
			// A short metadata read window is not an established-flow lifetime.
			// Only real, independently current opaque flow handles may cross this
			// boundary; late dial/JSON facts never acquire observation authority.
			established := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, 0, len(outcomes))
			for i, w := range outcomes {
				if w != nil && w.Facts().Flow != nil && (w.Current() || scopedUnsettledTerminal(w)) {
					mask |= c.position(i)
					established = append(established, w)
				}
			}
			if len(established) == 0 {
				// A previously narrowed prefix may contain no established
				// flow even when a later receipt has independent custody.
				c.retryLimit = 0
				// Contention/expiry without flow custody retains the original
				// short retry budget, never extends validity or creates failures.
				return appservice.ErrRuntimeEnhancementObservationPending
			}
			outcomes = established
		} else {
			for i := range end {
				mask |= c.position(i)
			}
		}
		if err := c.ports.ingest(c.batch.Submit(ctx, mask), batchLearner, outcomes); err != nil {
			if err == appservice.ErrRuntimeEnhancementObservationPending {
				// A definite expiry already reduced the failed batch. Keep
				// the remaining rows together before resorting to bisection.
				// Never merge a previously isolated prefix with its suffix.
				if end == len(c.pending) {
					c.retireFinishedReceipts()
					if len(c.pending) < end {
						c.retryLimit = len(c.pending)
						if c.retryLimit == 0 {
							c.clearPending()
							return finish()
						}
						return err
					}
				}
				if end > 1 {
					c.batch.Split()
					c.retryLimit = (end + 1) / 2
				} else if len(c.pending) > 1 {
					c.deferPendingTarget()
				}
			}
			return err
		}
		// Ingest may conservatively ignore a terminal fact while a nonblocking
		// source fence is contended. Nil error is not its durable per-row ACK.
		// Ordinary failed attempts likewise require their per-row durable ACK.
		// Retain only the original raw carrier within the same existing batch
		// budget; Core's source/lease/DNS checks still deny every stale retry.
		before := len(c.pending)
		c.filterPending(func(i int, w pendingOutcome) appservice.LearningDisposition {
			if i >= end {
				return appservice.LearningPending
			}
			if tcp, ok := w.(*native.ScopedEnhancementTCPOutcome); ok {
				if tcp.RetryUnconfirmedTerminal() || tcp.TargetObservationPending() {
					return appservice.LearningPending
				}
			} else if scopedUnsettledTerminal(w) || scopedUnsettledNonFlowFailure(w) {
				return appservice.LearningPending
			}
			if mask&c.position(i) == 0 {
				return appservice.LearningWithdrawn
			}
			return appservice.LearningReturned
		})
		if before == len(c.pending) && end == 1 && before > 1 {
			c.deferPendingTarget()
		} else {
			c.retryLimit = 0
		}
		if len(c.pending) != 0 {
			return appservice.ErrRuntimeEnhancementObservationPending
		}
		c.clearPending()
		if existingBatch || len(outcomes) < 64 {
			return finish()
		}
	}
	return finish()
}

// Pure finite scheduling metadata from already retained opaque carriers. A new
// batch cannot extend an earlier batch's maintenance priority. Every actual
// retry still enters the original learner and all of its authority checks.
func (c *scopedEnhancementController) pendingTerminalUntilLocked() int64 {
	var until int64
	for _, w := range c.pending {
		if tcp, ok := w.(*native.ScopedEnhancementTCPOutcome); ok {
			if tcp.TerminalObservationPending() {
				until = max(until, tcp.TerminalObservationRetryUntilUnixMS())
			}
			continue
		}
		if w != nil && w.Facts().Kind == "transport_closed" && scopedUnsettledTerminal(w) {
			if deadline, ok := w.(interface{ TerminalObservationRetryUntilUnixMS() int64 }); ok {
				until = max(until, deadline.TerminalObservationRetryUntilUnixMS())
			}
		}
	}
	return until
}

func scopedUnsettledNonFlowFailure(w appservice.RuntimeEnhancementTargetOutcomeWitness) bool {
	// The actual sealed carriers already test stage and ownership.
	// Do not clone every candidate and transfer window just to schedule.
	switch nativeRow := w.(type) {
	case *native.ScopedEnhancementTCPOutcome:
		return nativeRow.TargetObservationPending()
	case *native.ScopedEnhancementUDPOutcome:
		return nativeRow.TargetObservationPending()
	}
	if w == nil {
		return false
	}
	f := w.Facts()
	pending, ok := w.(interface{ TargetObservationPending() bool })
	return f.Kind == "adapter_error" && f.Flow == nil && f.Trial == nil && ok && pending.TargetObservationPending()
}

func scopedUnsettledTerminal(w appservice.RuntimeEnhancementTargetOutcomeWitness) bool {
	// The actual sealed carriers already test stage and ownership.
	// Do not clone every candidate and transfer window just to schedule.
	switch nativeRow := w.(type) {
	case *native.ScopedEnhancementTCPOutcome:
		return nativeRow.TerminalObservationPending()
	case *native.ScopedEnhancementUDPOutcome:
		return nativeRow.DatagramObservationPending()
	}
	if w == nil {
		return false
	}
	f := w.Facts()
	if pending, ok := w.(interface{ DatagramObservationPending() bool }); ok &&
		(f.Kind == "datagram_bidirectional" || f.Kind == "quic_initial_timeout") {
		return pending.DatagramObservationPending()
	}
	pending, ok := w.(interface{ TerminalObservationPending() bool })
	return f.Kind == "transport_closed" && f.Flow != nil && ok && pending.TerminalObservationPending()
}

func (c *scopedEnhancementController) clearPending() {
	if len(c.pending) > 0 {
		c.filterPending(func(int, pendingOutcome) appservice.LearningDisposition { return appservice.LearningWithdrawn })
	}
	c.publishBatch()
	c.batch = nil
	c.pending, c.pendingLearner = nil, nil
	c.retryLimit = 0
	c.priorityUsed = false
	c.pendingUntil = time.Time{}
}

// Routine same-Service capture replacement can retire allocation custody but
// cannot transfer an established flow to a newly-issued cohort. Keep only its
// genuinely current opaque flow witnesses, the original learner and the same
// short pending deadline; the old lease never gains future execution rights.
func (c *scopedEnhancementController) retainEstablishedPending() {
	c.filterPending(func(_ int, w pendingOutcome) appservice.LearningDisposition {
		if tcp, ok := w.(*native.ScopedEnhancementTCPOutcome); ok && tcp.RetireFinishedTerminal() {
			return appservice.LearningUnconfirmed
		}
		if w != nil && w.Facts().Flow != nil && (w.Current() || scopedUnsettledTerminal(w)) {
			return appservice.LearningPending
		}
		return appservice.LearningWithdrawn
	})
	if len(c.pending) == 0 {
		c.clearPending()
	} else {
		c.publishBatch()
	}
}

// One process-lifetime worker sleeps on a buffer1 native wake signal or the
// next actual owned execution-lease deadline. It never polls or probes. Cache writes
// run only through Core on this asynchronous control worker. A
// busy controller schedules one bounded retry timer, not an unbounded goroutine
// per outcome. All learner publication and ingestion share the same lock.
func (c *scopedEnhancementController) startWorker() {
	if c.ports.wake == nil {
		return
	}
	c.workerOnce.Do(func() {
		wake := c.ports.wake()
		if wake != nil {
			go c.runWorker(wake)
		}
	})
}

func (c *scopedEnhancementController) runWorker(wake <-chan struct{}) {
	now, newTimer := c.ports.now, c.ports.newTimer
	if now == nil {
		now = time.Now
	}
	if newTimer == nil {
		newTimer = func(d time.Duration) scopedWorkerTimer { return realScopedWorkerTimer{time.NewTimer(d)} }
	}
	timer, renewalTimer := newTimer(time.Hour), newTimer(time.Hour)
	stopScopedWorkerTimer(timer)
	stopScopedWorkerTimer(renewalTimer)
	defer stopScopedWorkerTimer(timer)
	defer stopScopedWorkerTimer(renewalTimer)
	var retry <-chan time.Time
	var writer scopedWriterTurn
	var queuedWake bool
	changes := c.ports.scheduleChanges
	armReceipts := func(delay time.Duration) {
		timer.Reset(delay)
		retry = timer.channel()
	}
	var renewal <-chan time.Time
	var scheduled *scopedLeaseRenewal
	var deferred *scopedLeaseRenewal
	var deferredBatch uint64
	var deferredUntil int64
	var attempted [3]scopedLeaseRenewalAttempt
	var retained [3]*scopedLeaseRenewal
	// Park just the normal lease while its existing TCP attempts pass their
	// final guards. Keep the receipt retry and both peer lanes independently
	// schedulable, even if no handoff completes before the absolute cutoff.
	var handoffWork *scopedLeaseRenewal
	var handoffDone <-chan struct{}
	var handoffLimit <-chan time.Time
	var handoffTimer scopedWorkerTimer
	cancelHandoff := func() {
		if handoffWork != nil {
			stopScopedWorkerTimer(handoffTimer)
			handoffWork, handoffDone, handoffLimit = nil, nil, nil
		}
	}
	defer cancelHandoff()
	run := func(work *scopedLeaseRenewal) {
		attempted[work.lane] = scopedLeaseRenewalAttempt{key: work.key, deadline: work.deadline}
		work.run(now())
	}
	runOrWait := func(work *scopedLeaseRenewal) {
		done, delay := work.handoffWait(now())
		if done == nil {
			run(work)
			return
		}
		if handoffTimer == nil {
			handoffTimer = newTimer(delay)
		} else {
			handoffTimer.Reset(delay)
		}
		handoffWork, handoffDone, handoffLimit = work, done, handoffTimer.channel()
	}
	finishHandoff := func() {
		work := handoffWork
		cancelHandoff()
		run(work) // Recheck the original owner and deadline. Never rearm this batch.
	}
	for {
		if deferred != nil {
			// A pending batch owns only its original Close window. Completion,
			// expiry, Stop or a changed batch gives the deferred maintenance its
			// turn before any newly drained batch can claim another priority.
			released := time.Now().UnixMilli() >= deferredUntil
			if c.mu.TryLock() {
				released = released || c.pendingBatch != deferredBatch || c.pendingTerminalUntilLocked() == 0
				c.mu.Unlock()
			}
			if released {
				work := deferred
				deferred = nil
				runOrWait(work)
			}
		}
		// A bounded admission read may be temporarily busy. Missing rows are
		// not proof that an admitted opaque holder was cleared. Keep at most
		// one original ticket per lane, so another visible lane cannot erase
		// an earlier or later missing row. These are not renewed references:
		// each callback still rechecks the real owner/source/original deadline.
		for _, row := range c.leaseRenewals() {
			if row.lane >= 0 && row.lane < len(retained) && row.key != nil && row.refresh != nil {
				copy := row
				retained[row.lane] = &copy
			}
		}
		candidates := make([]scopedLeaseRenewal, 0, len(retained))
		for lane, row := range retained {
			if handoffWork != nil && lane == handoffWork.lane {
				if sameScopedLeaseRenewal(row, handoffWork) {
					continue
				}
				cancelHandoff() // A new holder supersedes the old maintenance ticket.
			}
			if row != nil && row.deadline > now().UnixMilli() && row.deadline > attempted[lane].deadline {
				candidates = append(candidates, *row)
			} else {
				retained[lane] = nil
			}
		}
		next := nextScopedLeaseRenewal(candidates, attempted, now())
		if deferred == nil && !sameScopedLeaseRenewal(scheduled, next) {
			stopScopedWorkerTimer(renewalTimer)
			renewal, scheduled = nil, next
			if next != nil {
				delay := time.UnixMilli(next.deadline).Add(-scopedLeaseRenewalLead).Sub(now())
				if delay < 0 {
					delay = 0
				}
				renewalTimer.Reset(delay)
				renewal = renewalTimer.channel()
			}
		}
		var window time.Duration
		select {
		case <-handoffDone:
			finishHandoff()
			continue
		case <-handoffLimit:
			finishHandoff()
			continue
		case _, open := <-changes:
			// Recompute the earliest lease only. An installation does not
			// imply there are outcomes, and must not consume an existing
			// receipt wake, take the writer lane or reset its retry timer.
			if !open {
				changes = nil
			}
			continue
		case _, open := <-wake:
			if !open {
				return
			}
			// One notification covers any number of new arrivals. A retained
			// batch can also come from a foreground flush, before this worker
			// has ever armed its own retry. Only a fresh turn spends the wake.
			queuedWake = true
			if retry != nil {
				continue
			}
			if deferred == nil && handoffWork == nil &&
				(scheduled == nil || now().Add(c.ports.coalesceWindow+scopedLeaseRenewalLead).Before(time.UnixMilli(scheduled.deadline))) {
				window = c.ports.coalesceWindow
			}
		case <-writer.ready:
			// A release can shorten a timed retry once. Keep the timer as a
			// fallback until then. Pending receipts still re-enter normal fencing.
			stopScopedWorkerTimer(timer)
			retry, writer.ready = nil, nil
		case <-retry:
			retry, writer.ready = nil, nil
		case <-renewal:
			work := scheduled
			if work == nil {
				continue
			}
			if !c.mu.TryLock() {
				// Busy is unknown, not proof that the original pending is empty.
				// Leave the existing retry timer alone and retain this due ticket.
				renewalTimer.Reset(scopedRenewalBusyTick)
				renewal = renewalTimer.channel()
				continue
			}
			batch, until := c.pendingBatch, c.pendingTerminalUntilLocked()
			renewal, scheduled = nil, nil
			if until > time.Now().UnixMilli() {
				deferred, deferredBatch, deferredUntil = work, batch, until
				// Give this already pending carrier an attempt now, before the
				// synchronous maintenance call. Further attempts use the same
				// bounded retry timer; repeated wakeups cannot move it later.
				// Keep the same admission lock from the pending snapshot through
				// its self-only attempt. A foreground Clear/recapture cannot make
				// this turn drain a successor batch or run companion maintenance.
				err := func() (err error) {
					defer c.mu.Unlock()
					defer func() {
						if recover() != nil {
							err = native.ErrScopedEnhancementUnavailable
						}
					}()
					err = c.flushOutcomesLocked(context.Background(), c.service)
					if other := flushCompanionScopedOutcomes(context.Background()); err == nil {
						err = other
					}
					return err
				}()
				if err != nil && retry == nil {
					armReceipts(scopedLearningRetry)
				}
				continue
			}
			c.mu.Unlock()
			runOrWait(work)
			// This lane's attempted deadline is a monotonic maintenance floor.
			// A newly installed holder with no added lease time cannot bypass it
			// by changing opaque key or disappearing from one busy admission read.
			continue
		}
		// An imminent renewal, a handoff or an older receipt must keep its
		// original schedule. Only fresh worker turns can share idle time.
		share := deferred == nil && handoffWork == nil &&
			(scheduled == nil || now().Add(scopedLearningRetry+scopedLeaseRenewalLead).Before(time.UnixMilli(scheduled.deadline)))
		var hint *scopedWriterTurn
		if share {
			hint = &writer
		} else {
			writer = scopedWriterTurn{}
		}
		delay, fresh, err := c.flushTurn(window, hint)
		if fresh {
			queuedWake = false
		}
		if err != nil || delay > 0 {
			armReceipts(delay)
		} else if queuedWake {
			armReceipts(0)
		}
	}
}

func (c *scopedEnhancementController) flushOwned() error {
	_, _, err := c.flushScheduled(0)
	return err
}

// Decide coalescing under the same admission as the flush. A pending batch
// already waited and must get its turn without delaying its original deadline.
func (c *scopedEnhancementController) flushScheduled(window time.Duration) (delay time.Duration, fresh bool, err error) {
	return c.flushTurn(window, nil)
}

// Owned by the single worker. Never park an admitted or retained batch.
// We trade a bounded portion of a possible retry for coalescing while a
// known state mutation is still running. Neither mutex is held while parked.
type scopedWriterTurn struct {
	ready  <-chan struct{}
	parked time.Time
}

const scopedWriterPark = scopedLearningRetry/2 - scopedLearningWindow

func (c *scopedEnhancementController) flushTurn(window time.Duration, hint *scopedWriterTurn) (delay time.Duration, fresh bool, err error) {
	delay = scopedLearningRetry
	var parked time.Time
	if hint != nil {
		parked = hint.parked
		*hint = scopedWriterTurn{}
	}
	defer func() {
		if recover() != nil {
			err = native.ErrScopedEnhancementUnavailable
		}
	}()
	if c == nil {
		return delay, false, native.ErrScopedEnhancementUnavailable
	}
	if !c.mu.TryLock() {
		return delay, false, appservice.ErrRuntimeEnhancementControlBusy
	}
	defer c.mu.Unlock()
	if len(c.pending) == 0 && window > 0 {
		return window, false, nil
	}
	fresh = len(c.pending) == 0
	prior, before, batch := c.retryLimit, len(c.pending), c.pendingBatch
	ctx := context.Background()
	var spent func() time.Duration
	if hint != nil && fresh {
		if parked.IsZero() && c.learner != nil && c.service != nil && c.ports.writerRelease != nil {
			if ready := c.ports.writerRelease(c.service); ready != nil {
				hint.ready, hint.parked = ready, time.Now()
				return scopedWriterPark, false, nil
			}
		}
		ctx, spent = appservice.ShareLearningWriterBackoff(ctx, delay)
	}
	err = c.flushLocked(ctx, c.service)
	if err == nil {
		return 0, fresh, nil
	}
	if spent != nil {
		delay -= spent()
		if !parked.IsZero() {
			delay -= min(time.Since(parked), scopedWriterPark)
		}
		if err == context.DeadlineExceeded && c.batch != nil && len(c.pending) > 0 {
			hint.ready = c.batch.WriterReady()
		}
	}
	// The next prefix can shrink through either expiry or bisection.
	// Spend a short coalescing window on an actual reduction, keeping ordinary backoff
	// for a fixed prefix, an isolated row, a busy writer or any disk error.
	// A narrowed prefix that actually drained also frees the untouched
	// suffix. Give it a turn without imposing another full retry delay.
	// No accelerated loop when even one row of that prefix remains.
	narrowed := c.retryLimit > 0 && (fresh || c.retryLimit < before) && (prior == 0 || c.retryLimit < prior)
	advanced := prior > 0 && prior < before && batch == c.pendingBatch && len(c.pending) == before-prior && c.retryLimit == 0
	if err == appservice.ErrRuntimeEnhancementObservationPending && (c.prioritizeClosingReceipts(time.Now()) || narrowed || advanced) {
		delay = scopedLearningWindow
	}
	return delay, fresh, err
}

// refresh runs only after trusted native catalog admission and canonical OP133
// validation. It issues every currently committed private anchor as one cohort,
// never a caller-selected subset, a restored desiredActive bit or old all_rules.
// Source/network expiry requires fresh Core issuance and exact native CAS;
// neither the old collection nor its actors are renewed in place.
func (c *scopedEnhancementController) refresh(parent context.Context, service *appservice.Service, request appservice.RuntimeEnhancementExecutionCollectionRequest, result appservice.RuntimeRoutePlanSnapshotResult) (err error) {
	defer func() {
		if recover() != nil {
			err = native.ErrScopedEnhancementUnavailable
		}
	}()
	if parent == nil || parent.Err() != nil || service == nil || request.NetworkContext == nil ||
		request.ProfileID == "" || result.ProfileID != request.ProfileID || result.SourceStateVersion.ValidateCommitted() != nil ||
		request.ExpectedStateVersion != result.SourceStateVersion || request.ExpectedConfigurationRevision == "" ||
		result.Snapshot.CatalogExecution == nil || request.CatalogIdentitySHA256 == "" ||
		request.CatalogIdentitySHA256 != result.Snapshot.CatalogExecution.CatalogIdentitySHA256 || c == nil {
		return native.ErrScopedEnhancementUnavailable
	}
	if !c.mu.TryLock() {
		return appservice.ErrRuntimeEnhancementControlBusy
	}
	defer c.mu.Unlock()
	return c.refreshLocked(parent, service, request, nil)
}

// The external OP133 entry validates its real result before taking this lock.
// Renewal enters only after independently reading the same live Core plans and
// validating the exact installed native owner/network and retained source.
func (c *scopedEnhancementController) refreshLocked(parent context.Context, service *appservice.Service, request appservice.RuntimeEnhancementExecutionCollectionRequest, renewalExpected *native.ScopedEnhancementExecutionCollection) error {
	ctx, cancel := context.WithTimeout(parent, scopedEnhancementControllerBudget)
	defer cancel()
	observation := *request.NetworkContext
	request.NetworkContext = &observation
	// A scheduled renewal has one chance per deadline. An independent,
	// authenticated snapshot may still find the same owner installed and
	// current but too short for another dial. Require a usable capture there
	// too, without preempting normal maintenance or rearming the old timer.
	input := request
	if renewalExpected == nil {
		if c.owned == nil || !c.owned.Installed() || c.renewalRequest == nil ||
			c.renewalRequest.NetworkContext == nil || *c.renewalRequest.NetworkContext != observation {
			input.AdmissionReserve = scopedLeaseRenewalLead
		} else if c.owned.ValidUntilUnixMS() <= time.Now().Add(native.ScopedSetupReviewLead).UnixMilli() {
			input.AdmissionReserve = native.ScopedSetupReviewLead
		}
	}
	core, err := c.ports.prepareCore(ctx, service, input)
	if err != nil {
		return err
	}
	return c.installPreparedLocked(ctx, service, request, core, renewalExpected)
}

// A scheduled successor and an explicit refresh must cross the same
// native holder, lifecycle and complete cohort publication checks.
func (c *scopedEnhancementController) installPreparedLocked(ctx context.Context, service *appservice.Service, request appservice.RuntimeEnhancementExecutionCollectionRequest, core *appservice.RuntimeEnhancementExecutionCollection, renewalExpected *native.ScopedEnhancementExecutionCollection) error {
	if core == nil || ctx.Err() != nil {
		return native.ErrScopedEnhancementUnavailable
	}
	// Stop/native-source changes clear their registry through an independent
	// lifecycle path. Forget a stale token only after observing actual emptiness;
	// the subsequent native CAS rechecks emptiness, preventing a raced clobber.
	expected := c.owned
	if c.ports.empty() {
		if renewalExpected != nil {
			// A lifecycle clear racing maintenance must not turn its replacement
			// CAS into a new empty-registry installation.
			return native.ErrScopedEnhancementCollectionConflict
		}
		expected = nil
		c.owned = nil
		c.ownedCore = nil
		c.learner, c.service = nil, nil
		c.renewalRequest = nil
		c.schedule.publish(nil)
		c.clearPending()
	}
	if renewalExpected != nil && expected != renewalExpected {
		return native.ErrScopedEnhancementCollectionConflict
	}
	if !c.ports.hasScopes(core) {
		if expected == nil {
			return nil
		}
		if err := c.ports.clear(ctx, core, expected); err != nil {
			return err
		}
		c.owned = nil
		c.ownedCore = nil
		c.learner, c.service = nil, nil
		c.renewalRequest = nil
		c.schedule.publish(nil)
		c.clearPending()
		return nil
	}
	// Re-preparing an identical current cohort is not a reason to retire its
	// already selected in-flight actors. Detached equality is only a filter:
	// the complete original Core/native/learner fences must still be current.
	// A forward telemetry generation in the same lineage is not a source
	// replacement. Every other binding field (including the original capture
	// and deadline), planning value and original opaque Current fence remains
	// exact. Changed capture, consent, source, network or planning uses normal CAS.
	if c.service == service && expected != nil && c.ownedCore != nil && c.learner != nil &&
		scopedEnhancementSameCapturedBinding(c.ownedCore.Binding(), core.Binding()) &&
		reflect.DeepEqual(c.ownedCore.Planning(), core.Planning()) &&
		expected.PreparedWith(c.ownedCore, c.learner) && core.Current() && expected.Current() {
		return ctx.Err() // No new publication, deadline or authority is issued.
	}
	learner, err := c.ports.prepareLearner(ctx, service, core)
	if err != nil {
		return err
	}
	if learner == nil || ctx.Err() != nil {
		return native.ErrScopedEnhancementUnavailable
	}
	next, err := c.ports.prepare(ctx, core, learner)
	if err != nil {
		return err
	}
	if next == nil || ctx.Err() != nil {
		return native.ErrScopedEnhancementUnavailable
	}
	if err := c.ports.install(ctx, next, expected); err != nil {
		return err
	}
	// Record an acknowledged publication even if cancellation races its return.
	// Reporting cancellation must not lose ownership of an already installed
	// cohort and leave the next retry unable to replace its own exact token.
	c.owned = next
	c.ownedCore = core
	if c.service == service {
		c.retainEstablishedPending()
	} else {
		c.clearPending()
	}
	c.learner, c.service = learner, service
	// Retain only the original trusted OP133 network input as metadata. It has
	// no authority without the exact installed native/current source checks.
	c.renewalRequest = &request
	c.schedule.publish(c.makeRenewalLocked())
	c.startWorker()
	return ctx.Err()
}

// Detached equality is only a no-republication filter, never authorization.
// Core's Current checks independently reject lineage/authority/clock/source
// changes, while valid observation persistence may advance only Generation.
func scopedEnhancementSameCapturedBinding(before, after appservice.RuntimeEnhancementExecutionCollectionBinding) bool {
	if before.SourceStateVersion.ValidateCommitted() != nil || after.SourceStateVersion.ValidateCommitted() != nil ||
		before.SourceStateVersion.Lineage != after.SourceStateVersion.Lineage ||
		after.SourceStateVersion.Generation < before.SourceStateVersion.Generation {
		return false
	}
	after.SourceStateVersion.Generation = before.SourceStateVersion.Generation
	return reflect.DeepEqual(before, after)
}
