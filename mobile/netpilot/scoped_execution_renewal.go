package netpilot

import (
	"context"
	"sync"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

const scopedLeaseRenewalLead = 5 * time.Second

// One brief, explicitly known-busy wait stays inside the original callback
// budget. Unknown/source failures are never retried, and this is not polling.
func lockScopedLeaseRenewal(ctx context.Context, mu *sync.Mutex) error {
	if ctx == nil || ctx.Err() != nil {
		return appservice.ErrRuntimeEnhancementControlBusy
	}
	if mu.TryLock() {
		return nil
	}
	timer := time.NewTimer(50 * time.Millisecond)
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
}

// Metadata for one complete currently owned collection, not a public route,
// target, retained record or permission. The callback rechecks opaque custody.
type scopedLeaseRenewal struct {
	lane     int
	key      any
	deadline int64
	refresh  func(context.Context) error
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
	if c == nil || !c.mu.TryLock() {
		return nil
	}
	defer c.mu.Unlock()
	owned, core, learner, service, prior := c.owned, c.ownedCore, c.learner, c.service, c.renewalRequest
	if owned == nil || core == nil || learner == nil || service == nil || prior == nil || prior.NetworkContext == nil {
		return nil
	}
	deadline := owned.RenewalScheduleDeadlineUnixMS()
	if deadline <= 0 {
		return nil
	}
	return &scopedLeaseRenewal{lane: 2, key: owned, deadline: deadline, refresh: func(ctx context.Context) error {
		if ctx == nil || ctx.Err() != nil {
			return native.ErrScopedEnhancementUnavailable
		}
		if err := lockScopedLeaseRenewal(ctx, &c.mu); err != nil {
			return err
		}
		defer c.mu.Unlock()
		current := func() bool {
			return c.owned == owned && c.ownedCore == core && c.learner == learner && c.service == service && c.renewalRequest == prior &&
				owned.RenewalDeadlineUnixMS() == deadline && core.Current() && c.ports.learnerCurrent(learner)
		}
		if !current() {
			return native.ErrScopedEnhancementUnavailable
		}
		// The detached OP133 network input alone is never currentness proof.
		// Native checks the actual installed owner, source and DNS/network before
		// this same accepted reader can receive one fresh metadata inspection.
		reference, err := owned.ReadContextForRenewal(ctx)
		binding := core.Binding()
		if err != nil || reference.CatalogCaptureID != binding.CatalogCaptureID || reference.Publication != binding.Publication {
			return native.ErrScopedEnhancementUnavailable
		}
		if reference.RefreshRequired {
			if err := service.RefreshRuntimeScopedExecutionMetadata(ctx, binding.ProfileID, reference.CatalogCaptureID, reference.Publication); err != nil {
				return err
			}
		}
		if !current() {
			return native.ErrScopedEnhancementUnavailable
		}
		request, err := service.ReadRuntimeScopedEnhancementRenewalPlans(ctx, binding, *prior)
		if err != nil {
			return err
		}
		if !current() {
			return native.ErrScopedEnhancementUnavailable
		}
		return c.refreshLocked(ctx, service, request, owned)
	}}
}

func (c *temporaryTargetScopedController) leaseRenewal() *scopedLeaseRenewal {
	if c == nil || !c.mu.TryLock() {
		return nil
	}
	defer c.mu.Unlock()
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
	if c == nil || !c.mu.TryLock() {
		return nil
	}
	defer c.mu.Unlock()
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
