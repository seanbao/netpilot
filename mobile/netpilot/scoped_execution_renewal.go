package netpilot

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// Timers share one immutable deadline. Budget separately for a pending TCP
// handoff and the refresh itself. After both, the old grant must still cover
// a *strictly* complete setup, including one busy-worker scheduling tick.
// This advances maintenance only. It cannot move a grant's actual deadline.
const (
	scopedRenewalBusyTick       = 50 * time.Millisecond
	scopedHandoffRenewalReserve = native.ScopedSetupWindow + scopedEnhancementControllerBudget + scopedRenewalBusyTick
	scopedLeaseRenewalLead      = scopedHandoffRenewalReserve + scopedEnhancementControllerBudget
)

// One brief, explicitly known-busy wait stays inside the original callback
// budget. Unknown/source failures are never retried, and this is not polling.
func lockScopedLeaseRenewal(ctx context.Context, mu *sync.Mutex) error {
	if ctx == nil {
		return context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if mu.TryLock() {
		return nil
	}
	timer := time.NewTimer(scopedRenewalBusyTick)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	if !mu.TryLock() {
		return appservice.ErrRuntimeEnhancementControlBusy
	}
	return nil
}

func init() {
	// Collection refresh starts this worker; bind after the controller value
	// exists instead of creating a package initialization dependency cycle.
	productionScopedEnhancements.ports.renewals = productionScopedLeaseRenewals
	// Schedule changes and traffic receipts have distinct effects. Both
	// notifications are bounded and coalesce independently on one worker.
	changes := make(chan struct{}, 1)
	productionScopedEnhancements.ports.scheduleChanges = changes
	productionScopedEnhancements.schedule.notify = changes
	productionTemporaryTargets.schedule.notify = changes
	productionPersistentRepairs.schedule.notify = changes
}

// Each controller publishes a new immutable timer ticket while it owns
// its lane, after native installation and local ownership agree. A reader
// cannot miss a successful publication because the lane is still locked.
// Only the callback can renew, under the original custody checks.
type scopedLeaseSchedule struct {
	latest atomic.Pointer[scopedLeaseRenewal]
	notify chan<- struct{}
}

func (s *scopedLeaseSchedule) publish(work *scopedLeaseRenewal) {
	if s.latest.Swap(work) == nil && work == nil {
		return
	}
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

func (s *scopedLeaseSchedule) read() *scopedLeaseRenewal {
	work := s.latest.Load()
	if work == nil {
		return nil
	}
	owner, ok := work.key.(interface{ RenewalScheduleDeadlineUnixMS() int64 })
	if !ok || work.deadline <= 0 || owner.RenewalScheduleDeadlineUnixMS() != work.deadline {
		return nil
	}
	return work
}

// Metadata for one complete currently owned collection, not a public route,
// target, retained record or permission. The callback rechecks opaque custody.
type scopedLeaseRenewal struct {
	lane            int
	key             any
	deadline        int64
	refresh         func(context.Context) error
	pendingHandoffs func() <-chan struct{}
}

// Only the normal scheduled renewal may yield to TCP setup. Sample the
// current batch once, outside the controller lock. A failure to observe it
// must not prevent the original renewal from doing its full custody check.
func (r scopedLeaseRenewal) handoffWait(now time.Time) (<-chan struct{}, time.Duration) {
	defer func() { _ = recover() }()
	remaining := time.UnixMilli(r.deadline).Add(-scopedHandoffRenewalReserve).Sub(now)
	if r.lane != 2 || r.pendingHandoffs == nil || remaining <= 0 {
		return nil, 0
	}
	return r.pendingHandoffs(), remaining
}

type scopedLeaseRenewalAttempt struct {
	key      any
	deadline int64
}

type scopedWorkerTimer interface {
	channel() <-chan time.Time
	Reset(time.Duration) bool
	Stop() bool
}

type realScopedWorkerTimer struct{ *time.Timer }

func (t realScopedWorkerTimer) channel() <-chan time.Time { return t.C }
func stopScopedWorkerTimer(t scopedWorkerTimer) {
	if !t.Stop() {
		select {
		case <-t.channel():
		default:
		}
	}
}

func sameScopedLeaseRenewal(a, b *scopedLeaseRenewal) bool {
	return a == nil && b == nil || a != nil && b != nil && a.lane == b.lane && a.key == b.key && a.deadline == b.deadline
}

func nextScopedLeaseRenewal(rows []scopedLeaseRenewal, attempted [3]scopedLeaseRenewalAttempt, now time.Time) *scopedLeaseRenewal {
	var next *scopedLeaseRenewal
	for _, row := range rows {
		if row.lane < 0 || row.lane >= len(attempted) || row.key == nil || row.refresh == nil || row.deadline <= now.UnixMilli() ||
			row.deadline <= attempted[row.lane].deadline {
			continue
		}
		if next == nil || row.deadline < next.deadline {
			copy := row
			next = &copy
		}
	}
	return next
}

func (c *scopedEnhancementController) leaseRenewals() (rows []scopedLeaseRenewal) {
	defer func() {
		if recover() != nil {
			rows = nil
		}
	}()
	if c != nil && c.ports.renewals != nil {
		rows = c.ports.renewals()
	}
	return rows
}

func (r scopedLeaseRenewal) run(now time.Time) {
	defer func() { _ = recover() }()
	if r.refresh == nil || now.UnixMilli() >= r.deadline {
		return // A delayed timer cannot revive an expired source or owner.
	}
	ctx, cancel := context.WithTimeout(context.Background(), scopedEnhancementControllerBudget)
	defer cancel()
	_ = r.refresh(ctx) // Failure remains pending; no automatic lease retry.
}

func productionScopedLeaseRenewals() []scopedLeaseRenewal {
	rows := make([]scopedLeaseRenewal, 0, 3)
	if row := productionTemporaryTargets.leaseRenewal(); row != nil {
		rows = append(rows, *row)
	}
	if row := productionPersistentRepairs.leaseRenewal(); row != nil {
		rows = append(rows, *row)
	}
	if row := productionScopedEnhancements.leaseRenewal(); row != nil {
		rows = append(rows, *row)
	}
	return rows
}

func (c *scopedEnhancementController) leaseRenewal() *scopedLeaseRenewal {
	if c == nil {
		return nil
	}
	return c.schedule.read()
}

func (c *scopedEnhancementController) makeRenewalLocked() *scopedLeaseRenewal {
	owned, core, learner, service, prior := c.owned, c.ownedCore, c.learner, c.service, c.renewalRequest
	if owned == nil || core == nil || learner == nil || service == nil || prior == nil || prior.NetworkContext == nil {
		return nil
	}
	deadline := owned.RenewalScheduleDeadlineUnixMS()
	if deadline <= 0 {
		return nil
	}
	return &scopedLeaseRenewal{lane: 2, key: owned, deadline: deadline, pendingHandoffs: owned.PendingTCPHandoffs, refresh: func(ctx context.Context) error {
		if ctx == nil || ctx.Err() != nil {
			return native.ErrScopedEnhancementUnavailable
		}
		if err := lockScopedLeaseRenewal(ctx, &c.mu); err != nil {
			return err
		}
		defer c.mu.Unlock()
		resume := owned.PauseTCPSelectionsForRenewal()
		defer resume()
		binding := core.Binding()
		check := func() (native.ScopedExecutionRenewalReference, error) {
			if c.owned != owned || c.ownedCore != core || c.learner != learner || c.service != service || c.renewalRequest != prior ||
				!owned.PreparedWith(core, learner) || owned.ValidUntilUnixMS() != deadline || c.ports.renewalSource == nil {
				return native.ScopedExecutionRenewalReference{}, native.ErrScopedEnhancementUnavailable
			}
			// This native read checks the exact installed token, its Core
			// collection (including this learner), DNS and every lease once.
			ref, err := c.ports.renewalSource(owned, ctx)
			if err != nil || ref.CatalogCaptureID != binding.CatalogCaptureID || ref.Publication != binding.Publication {
				return native.ScopedExecutionRenewalReference{}, native.ErrScopedEnhancementUnavailable
			}
			return ref, nil
		}
		reference, err := check()
		if err != nil {
			return err
		}
		if reference.RefreshRequired {
			if err := service.RefreshRuntimeScopedExecutionMetadata(ctx, binding.ProfileID, reference.CatalogCaptureID, reference.Publication); err != nil {
				return err
			}
		}
		if _, err := check(); err != nil {
			return err
		}
		request, next, err := service.PrepareRuntimeScopedEnhancementRenewal(ctx, core, *prior)
		if err != nil {
			return err
		}
		if _, err := check(); err != nil {
			return err
		}
		return c.installPreparedLocked(ctx, service, request, next, owned)
	}}
}

func (c *temporaryTargetScopedController) leaseRenewal() *scopedLeaseRenewal {
	if c == nil {
		return nil
	}
	return c.schedule.read()
}

func (c *temporaryTargetScopedController) makeRenewalLocked() *scopedLeaseRenewal {
	owned, service, profile := c.owned, c.service, c.profile
	if service == nil || profile == "" || owned == nil {
		return nil
	}
	deadline := owned.RenewalScheduleDeadlineUnixMS()
	if deadline <= 0 {
		return nil
	}
	return &scopedLeaseRenewal{lane: 0, key: owned, deadline: deadline, refresh: func(ctx context.Context) error {
		if err := lockScopedLeaseRenewal(ctx, &c.mu); err != nil {
			return err
		}
		defer c.mu.Unlock()
		if c.owned != owned || c.service != service || c.profile != profile || owned.RenewalDeadlineUnixMS() != deadline {
			return nil
		}
		reference, err := owned.ReadContextForRenewal(ctx)
		if err != nil {
			return err
		}
		if reference.RefreshRequired {
			if err := service.RefreshRuntimeScopedExecutionMetadata(ctx, profile, reference.CatalogCaptureID, reference.Publication); err != nil {
				return err
			}
		}
		return c.refreshLocked(ctx, service, profile)
	}}
}

func (c *persistentTargetScopedController) leaseRenewal() *scopedLeaseRenewal {
	if c == nil {
		return nil
	}
	return c.schedule.read()
}

func (c *persistentTargetScopedController) makeRenewalLocked() *scopedLeaseRenewal {
	owned, service, profile := c.owned, c.service, c.profile
	if service == nil || profile == "" || owned == nil {
		return nil
	}
	deadline := owned.RenewalScheduleDeadlineUnixMS()
	if deadline <= 0 {
		return nil
	}
	return &scopedLeaseRenewal{lane: 1, key: owned, deadline: deadline, refresh: func(ctx context.Context) error {
		if err := lockScopedLeaseRenewal(ctx, &c.mu); err != nil {
			return err
		}
		defer c.mu.Unlock()
		if c.owned != owned || c.service != service || c.profile != profile || owned.RenewalDeadlineUnixMS() != deadline {
			return nil
		}
		reference, err := owned.ReadContextForRenewal(ctx)
		if err != nil {
			return err
		}
		if reference.RefreshRequired {
			if err := service.RefreshRuntimeScopedExecutionMetadata(ctx, profile, reference.CatalogCaptureID, reference.Publication); err != nil {
				return err
			}
		}
		return c.refreshLocked(ctx, service, profile)
	}}
}
