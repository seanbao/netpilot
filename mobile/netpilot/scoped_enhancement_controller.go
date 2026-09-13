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

// These unexported ports are fixed by the in-process composition, never by a
// protobuf envelope. Tests can exercise replacement orchestration without
// manufacturing Core consent or pretending to be an actual native owner.
type scopedEnhancementControllerPorts struct {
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
	mu             sync.Mutex
	owned          *native.ScopedEnhancementExecutionCollection
	ownedCore      *appservice.RuntimeEnhancementExecutionCollection
	learner        *appservice.RuntimeEnhancementTargetLearner
	service        *appservice.Service
	renewalRequest *appservice.RuntimeEnhancementExecutionCollectionRequest
	pending        []appservice.RuntimeEnhancementTargetOutcomeWitness
	pendingLearner *appservice.RuntimeEnhancementTargetLearner
	pendingUntil   time.Time
	pendingBatch   uint64 // Scheduling identity only; never observation authority.
	workerOnce     sync.Once
	ports          scopedEnhancementControllerPorts
}

var productionScopedEnhancements = scopedEnhancementController{ports: scopedEnhancementControllerPorts{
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
		_, err := learner.Ingest(ctx, outcomes)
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

// One existing worker and one64-row Core transaction budget serve both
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
	ctx, cancel := context.WithTimeout(parent, scopedEnhancementControllerBudget)
	defer cancel()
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
		return nil // Retired/expired original batch yields; never drain its successor here.
	}
	// The queue is bounded256 and Core accepts64 witnesses per transaction. The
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
			}
		}
		if len(outcomes) == 0 {
			if c.ports.observationPending != nil && c.ports.observationPending() {
				return appservice.ErrRuntimeEnhancementObservationPending
			}
			return nil
		}
		// Each private terminal keeps its original Close-anchored fence, even when
		// first dequeue happened near that boundary. Never rebase it to now.
		live := outcomes[:0]
		for _, w := range outcomes {
			if deadline, ok := w.(interface{ TerminalObservationRetryUntilUnixMS() int64 }); ok {
				if until := deadline.TerminalObservationRetryUntilUnixMS(); until != 0 && time.Now().UnixMilli() >= until {
					continue
				}
			}
			live = append(live, w)
		}
		outcomes, c.pending = live, live
		if len(outcomes) == 0 {
			c.clearPending()
			if existingBatch {
				return nil
			}
			continue
		}
		if !time.Now().Before(c.pendingUntil) {
			// Ordinary facts keep the original batch's 500ms budget. A real
			// closed TCP receipt has its own immutable native Close deadline;
			// keep only that original carrier, never extend the whole batch or
			// reassign it to the current learner. Native also bounds it by the
			// original monotonic Close and fails closed on wall-clock rollback.
			kept := outcomes[:0]
			for _, w := range outcomes {
				if w == nil {
					continue
				}
				facts := w.Facts()
				deadline, ok := w.(interface{ TerminalObservationRetryUntilUnixMS() int64 })
				if facts.Kind == "transport_closed" && facts.Flow != nil && ok &&
					deadline.TerminalObservationRetryUntilUnixMS() > time.Now().UnixMilli() && scopedUnsettledTerminal(w) {
					kept = append(kept, w)
				}
			}
			outcomes, c.pending = kept, kept
			if len(outcomes) == 0 {
				c.clearPending()
				if existingBatch {
					return nil
				}
				continue
			}
		}
		if !c.ports.learnerCurrent(batchLearner) {
			// A short metadata read window is not an established-flow lifetime.
			// Only real, independently current opaque flow handles may cross this
			// boundary; late dial/JSON facts never acquire observation authority.
			established := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, 0, len(outcomes))
			for _, w := range outcomes {
				if w != nil && w.Facts().Flow != nil && (w.Current() || scopedUnsettledTerminal(w)) {
					established = append(established, w)
				}
			}
			if len(established) == 0 {
				// Contention/expiry without flow custody retains the original
				// short retry budget, never extends validity or creates failures.
				return appservice.ErrRuntimeEnhancementObservationPending
			}
			outcomes = established
		}
		if err := c.ports.ingest(ctx, batchLearner, outcomes); err != nil {
			return err
		}
		// Ingest may conservatively ignore a terminal fact while a nonblocking
		// source fence is contended. Nil error is not its durable per-row ACK.
		// Ordinary failed attempts likewise require their per-row durable ACK.
		// Retain only the original raw carrier within the same existing batch
		// budget; Core's source/lease/DNS checks still deny every stale retry.
		unsettled := c.pending[:0]
		for _, w := range c.pending {
			if scopedUnsettledTerminal(w) || scopedUnsettledNonFlowFailure(w) {
				unsettled = append(unsettled, w)
			}
		}
		if len(unsettled) != 0 {
			c.pending = unsettled
			return appservice.ErrRuntimeEnhancementObservationPending
		}
		c.clearPending()
		if existingBatch || len(outcomes) < 64 {
			return nil
		}
	}
	return ctx.Err()
}

// Pure finite scheduling metadata from already retained opaque carriers. A new
// batch cannot extend an earlier batch's maintenance priority. Every actual
// retry still enters the original learner and all of its authority checks.
func (c *scopedEnhancementController) pendingTerminalUntilLocked() int64 {
	var until int64
	for _, w := range c.pending {
		if w != nil && w.Facts().Kind == "transport_closed" && scopedUnsettledTerminal(w) {
			if deadline, ok := w.(interface{ TerminalObservationRetryUntilUnixMS() int64 }); ok {
				until = max(until, deadline.TerminalObservationRetryUntilUnixMS())
			}
		}
	}
	return until
}

func scopedUnsettledNonFlowFailure(w appservice.RuntimeEnhancementTargetOutcomeWitness) bool {
	if w == nil {
		return false
	}
	f := w.Facts()
	pending, ok := w.(interface{ TargetObservationPending() bool })
	return f.Kind == "adapter_error" && f.Flow == nil && f.Trial == nil && ok && pending.TargetObservationPending()
}

func scopedUnsettledTerminal(w appservice.RuntimeEnhancementTargetOutcomeWitness) bool {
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
	c.pending, c.pendingLearner = nil, nil
	c.pendingUntil = time.Time{}
}

// Routine same-Service capture replacement can retire allocation custody but
// cannot transfer an established flow to a newly-issued cohort. Keep only its
// genuinely current opaque flow witnesses, the original learner and the same
// short pending deadline; the old lease never gains future execution rights.
func (c *scopedEnhancementController) retainEstablishedPending() {
	kept := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, 0, len(c.pending))
	for _, w := range c.pending {
		if w != nil && w.Facts().Flow != nil && (w.Current() || scopedUnsettledTerminal(w)) {
			kept = append(kept, w)
		}
	}
	if len(kept) == 0 {
		c.clearPending()
		return
	}
	c.pending = kept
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
	var renewal <-chan time.Time
	var scheduled *scopedLeaseRenewal
	var deferred *scopedLeaseRenewal
	var deferredBatch uint64
	var deferredUntil int64
	var attempted [3]scopedLeaseRenewalAttempt
	var retained [3]*scopedLeaseRenewal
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
				attempted[work.lane] = scopedLeaseRenewalAttempt{key: work.key, deadline: work.deadline}
				work.run(now()) // Rechecks the same original maintenance deadline.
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
		select {
		case _, open := <-wake:
			if !open {
				return
			}
			if retry != nil {
				continue // One existing bounded retry already owns receipt work.
			}
		case <-retry:
			retry = nil
		case <-renewal:
			work := scheduled
			if work == nil {
				continue
			}
			if !c.mu.TryLock() {
				// Busy is unknown, not proof that the original pending is empty.
				// Leave the existing retry timer alone and retain this due ticket.
				renewalTimer.Reset(50 * time.Millisecond)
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
					timer.Reset(50 * time.Millisecond)
					retry = timer.channel()
				}
				continue
			}
			c.mu.Unlock()
			attempted[work.lane] = scopedLeaseRenewalAttempt{key: work.key, deadline: work.deadline}
			work.run(now())
			// This lane's attempted deadline is a monotonic maintenance floor.
			// A newly installed holder with no added lease time cannot bypass it
			// by changing opaque key or disappearing from one busy admission read.
			continue
		}
		if err := c.flushOwned(); err != nil {
			timer.Reset(50 * time.Millisecond)
			retry = timer.channel()
		}
	}
}

func (c *scopedEnhancementController) flushOwned() (err error) {
	defer func() {
		if recover() != nil {
			err = native.ErrScopedEnhancementUnavailable
		}
	}()
	if c == nil {
		return native.ErrScopedEnhancementUnavailable
	}
	if !c.mu.TryLock() {
		return appservice.ErrRuntimeEnhancementControlBusy
	}
	defer c.mu.Unlock()
	return c.flushLocked(context.Background(), c.service)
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
	core, err := c.ports.prepareCore(ctx, service, request)
	if err != nil {
		return err
	}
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
		c.ownedCore.Current() && core.Current() && c.ports.learnerCurrent(c.learner) && expected.Current() {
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
