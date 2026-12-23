package mihomo

import (
	"context"

	"sync"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// The renewal worker may use the slack *before* its deadline to avoid
// retiring a successfully dialling actor. No lock spans a socket operation,
// and this signal can neither keep an actor current nor delay revocation.
type scopedTCPHandoffs struct {
	mu     sync.Mutex
	active int
	idle   chan struct{}
}

// BeginRouteScopedTCPHandoff brackets only setup, including any TLS race
// and serial fallback. The tunnel releases it before relaying a live stream.
func (s *ScopedEnhancementExecution) BeginRouteScopedTCPHandoff() func() {
	if s == nil || s.installation == nil {
		return nil
	}
	h := &s.installation.handoffs
	h.mu.Lock()
	h.active++
	h.mu.Unlock()
	return h.end
}

func (h *scopedTCPHandoffs) end() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.active--
	if h.active == 0 && h.idle != nil {
		close(h.idle)
		h.idle = nil
	}
}

// PendingTCPHandoffs is advisory scheduling information for this holder
// only. Allocate a wake-up channel only if renewal actually overlaps setup.
func (c *ScopedEnhancementExecutionCollection) PendingTCPHandoffs() <-chan struct{} {
	if c == nil || c.private == nil {
		return nil
	}
	h := &c.private.handoffs
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active == 0 {
		return nil
	}
	if h.idle == nil {
		h.idle = make(chan struct{})
	}
	return h.idle
}

// PauseTCPSelectionsForRenewal closes only the admission window on the
// outgoing holder. The controller serializes this with other publications.
// Never consult this bit in Current: a dial already in flight must keep its
// normal permission checks while the next collection is prepared.
func (c *ScopedEnhancementExecutionCollection) PauseTCPSelectionsForRenewal() func() {
	if c == nil || c.private == nil {
		return func() {}
	}
	p := c.private
	gate := &scopedTCPRenewal{done: make(chan struct{})}
	if !p.renewing.CompareAndSwap(nil, gate) {
		return func() {}
	}
	return func() {
		if p.renewing.CompareAndSwap(gate, nil) {
			close(gate.done)
		}
	}
}

type scopedTCPRenewal struct{ done chan struct{} }

// Give a concurrent metadata publication one brief chance to finish before
// selection begins. A notification conveys no permission. Selection still
// reads all live authorities exactly once through the normal entry point.
func awaitScopedTCPRenewal(r tunnel.RouteResolution) {
	if r.Network != C.TCP.String() {
		return
	}
	current := installedScopedEnhancements.Load()
	if current == nil || current.collection == nil {
		return
	}
	gate := current.collection.renewing.Load()
	if gate == nil {
		return
	}
	ctx := r.ScopedValidationContext()
	if ctx == nil || ctx.Err() != nil {
		return
	}
	for _, s := range current.sessions {
		if s != nil && s.scopedDeclarationMatches(r) {
			gate.wait(ctx)
			return
		}
	}
}

func (g *scopedTCPRenewal) wait(ctx context.Context) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return
	}
	// Retain four fifths of the remaining occurrence budget for the
	// actual selector and apply. Never allocate a timer on normal traffic.
	budget := min(time.Until(deadline), tunnel.MaxRouteScopedValidationDuration) / 5
	if budget <= 0 {
		return
	}
	t := time.NewTimer(budget)
	defer t.Stop()
	select {
	case <-ctx.Done():
		observedRoutes.renewalCanceled.Add(1)
	case <-t.C:
		observedRoutes.renewalTimeout.Add(1)
	case <-g.done:
		observedRoutes.renewalNotified.Add(1)
	}

}

// RenewalScheduleDeadlineUnixMS is passive timer metadata, not evidence that a
// cohort is executable. Source validation may inspect providers or enter Core;
// the observation worker must not do that while merely choosing its next timer.
// The renewal callback still uses RenewalDeadlineUnixMS, ReadContextForRenewal
// and the exact original collection before preparing or installing anything.
func (c *ScopedEnhancementExecutionCollection) RenewalScheduleDeadlineUnixMS() int64 {
	if !c.Installed() || c.private.expired.Load() || c.private.set == nil || len(c.private.set.sessions) == 0 {
		return 0
	}
	p := c.private
	first := p.set.sessions[0]
	now := time.Now()
	if first == nil || first.native == nil || first.owner == nil || currentRouteAuthorityOwner.Load() != first.owner ||
		now.Before(first.native.created) || now.UnixMilli() >= p.deadline {
		return 0
	}
	return p.deadline
}

// A STATE publication can retain an older target lease in addition to Core's
// newly prepared leases. Include each original immutable deadline without
// calling a lease or native witness's Current method.
func (c *TemporaryTargetScopedExecutionCollection) RenewalScheduleDeadlineUnixMS() int64 {
	if !c.Installed() || len(c.private.leases) == 0 || len(c.private.leases) > 16 {
		return 0
	}
	h := c.private
	if h.native == nil || h.owner == nil || h.dns == nil || h.dns.revoked.Load() || currentRouteAuthorityOwner.Load() != h.owner {
		return 0
	}
	until := min(h.binding.ValidUntilUnixMS, h.native.header.ValidUntilUnixMS)
	for _, lease := range h.leases {
		if lease == nil {
			return 0
		}
		until = min(until, lease.ValidUntilUnixMS())
	}
	now := time.Now().UnixMilli()
	if now < h.binding.IssuedAtUnixMS || now >= until {
		return 0
	}
	return until
}

// Installed() on this collection validates native bindings, so the timer path
// deliberately reads only the published registry pointer and atomic retirement.
func (c *PersistentRepairScopedExecutionCollection) RenewalScheduleDeadlineUnixMS() int64 {
	if c == nil || c.private == nil {
		return 0
	}
	h := c.private
	if !h.installed.Load() || h.retired.Load() || installedPersistentScopedHolder.Load() != h || len(h.leases) == 0 ||
		h.owner == nil || h.dns == nil || h.dns.revoked.Load() || currentRouteAuthorityOwner.Load() != h.owner {
		return 0
	}
	now := time.Now().UnixMilli()
	if now < h.binding.IssuedAtUnixMS || now >= h.binding.ValidUntilUnixMS {
		return 0
	}
	return h.binding.ValidUntilUnixMS
}
