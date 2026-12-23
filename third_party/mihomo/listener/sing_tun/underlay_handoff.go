package sing_tun

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

// The OS can advertise a default network before its physical route has
// passed validation and the VPN's DNS and binding transaction has committed.
// Delay only new TCP dispatch and DNS work in their own existing goroutines.
// Keep at least one second of the DNS relay budget for the lookup itself.
// No packet copies, retry dials, polling worker or lock on socket binds.
const (
	handoffWindow = 4 * time.Second
	handoffLimit  = 128
)

var errUnderlayChanged = errors.New("physical route unavailable during handoff")

type UnderlayHandoff struct {
	gate       *StartupDispatchGate
	wake       chan struct{}
	physical   chan struct{}
	dns        *dnsGeneration
	ready      bool // Published by closing wake.
	refreshing atomic.Bool
	inherited  bool
}

var handoffCounters struct {
	begun, held, resumed, expired, full, cancelled atomic.Int64
	refresh, published, fallback                   atomic.Int64
}

// PauseForUnderlay is scoped to this listener's lifetime. Startup and
// shutdown have separate owners; neither may be resumed by a handoff.
func (l *Listener) PauseForUnderlay() *UnderlayHandoff {
	if l == nil || l.startupGate == nil || l.startupGate.state.Load() != dispatchReleased {
		return nil
	}
	g := l.startupGate
	h := &UnderlayHandoff{gate: g, wake: make(chan struct{}), physical: make(chan struct{}), dns: newDNSGeneration()}
	for {
		prev := g.handoff.Load()
		if prev != nil && !prev.refreshing.Load() {
			h.dns.cancel()
			return nil
		}
		// A second physical change can overtake the asynchronous routing
		// publication. Replace it without opening dispatch between changes.
		h.inherited = prev != nil
		if g.handoff.CompareAndSwap(prev, h) {
			if old := g.dns.Swap(h.dns); old != nil {
				old.cancel()
			}
			if prev != nil {
				close(prev.wake) // CAS owns the old wake. ready remains false.
			}
			break
		}
	}
	if g.state.Load() != dispatchReleased {
		h.Finish(false)
		h.dns.cancel()
		return nil
	}
	handoffCounters.begun.Add(1)
	return h
}

// Finish returns false for a stale or already released handoff.
func (h *UnderlayHandoff) Finish(ready bool) bool {
	return h.finish(ready)
}

func (h *UnderlayHandoff) finish(ready bool) bool {
	if h == nil || h.gate == nil || !h.gate.handoff.CompareAndSwap(h, nil) {
		return false
	}
	h.ready = ready
	close(h.wake)
	return true
}

// The physical route is usable. A previously active policy is rebuilt
// asynchronously. Give its publisher one bounded opportunity to catch up.
// If it never arrives, including after revocation, use ordinary routing.
// This limit is inside, not added to, each caller's original handoff window.
func (h *UnderlayHandoff) RouteCommitted(expectRefresh bool) {
	if h == nil || h.gate == nil || h.gate.handoff.Load() != h {
		return
	}
	if !expectRefresh && !h.inherited {
		h.Finish(true)
		return
	}
	if h.refreshing.CompareAndSwap(false, true) {
		// Android has committed the exact physical binding and DNS policy.
		// Only business connections need the optional scoped-plan refresh.
		close(h.physical)
		handoffCounters.refresh.Add(1)
		time.AfterFunc(450*time.Millisecond, func() {
			if h.finish(true) {
				handoffCounters.fallback.Add(1)
			}
		})
	}
}

// Callers capture the exact pending wait before checking the new publication.
// Neither a stale timer nor a callback for another listener can release it.
func (l *Listener) PendingRouteRefresh() *UnderlayHandoff {
	if l == nil || l.startupGate == nil {
		return nil
	}
	if h := l.startupGate.handoff.Load(); h != nil && h.refreshing.Load() {
		return h
	}
	return nil
}

func (h *UnderlayHandoff) RoutePublished() {
	if h != nil && h.refreshing.Load() && h.finish(true) {
		handoffCounters.published.Add(1)
	}
}

// The normal path adds one atomic load. Cancellation, a second handoff or
// a retired listener must never release work into a replacement session.
func (g *StartupDispatchGate) waitForUnderlay(ctx context.Context) error {
	if g == nil {
		return nil
	}
	return g.waitForPublication(ctx, g.handoff.Load(), nil)
}

// A nil physical signal keeps application traffic on the full publication path.
func (g *StartupDispatchGate) waitForPublication(ctx context.Context, h *UnderlayHandoff, physical <-chan struct{}) error {
	if h == nil {
		return nil
	}
	if g.waiters.Add(1) > handoffLimit {
		g.waiters.Add(-1)
		handoffCounters.full.Add(1)
		return errUnderlayChanged
	}
	defer g.waiters.Add(-1)
	handoffCounters.held.Add(1)
	timer := time.NewTimer(handoffWindow)
	defer timer.Stop()
	var expected *UnderlayHandoff
	ready := true
	select {
	case <-ctx.Done():
		handoffCounters.cancelled.Add(1)
		return ctx.Err()
	case <-timer.C:
		handoffCounters.expired.Add(1)
		return errUnderlayChanged
	case <-physical:
		// The optional policy may be published while this waiter wakes.
		expected = h
	case <-h.wake:
		ready = h.ready
	}
	if err := ctx.Err(); err != nil {
		handoffCounters.cancelled.Add(1)
		return err
	}
	if next := g.handoff.Load(); !ready || g.state.Load() != dispatchReleased || next != nil && next != expected {
		handoffCounters.cancelled.Add(1)
		return errUnderlayChanged
	}
	handoffCounters.resumed.Add(1)
	return nil
}

func AppendUnderlayCounts(stats map[string]int64) {
	stats["underlayChanges"] = handoffCounters.begun.Load()
	stats["underlayRefresh"] = handoffCounters.refresh.Load()
	stats["underlayPublished"] = handoffCounters.published.Load()
	stats["underlayFallback"] = handoffCounters.fallback.Load()
	stats["underlayHeld"] = handoffCounters.held.Load()
	stats["underlayResumed"] = handoffCounters.resumed.Load()
	stats["underlayExpired"] = handoffCounters.expired.Load()
	stats["underlayFull"] = handoffCounters.full.Load()
	stats["underlayCancelled"] = handoffCounters.cancelled.Load()
}

// PendingHandoff distinguishes a missing physical commit from the bounded
// policy refresh. This observation can never release or prolong a pause.
func (l *Listener) PendingHandoff() (physical, policy bool) {
	if l != nil && l.startupGate != nil {
		if h := l.startupGate.handoff.Load(); h != nil {
			waiting := h.refreshing.Load()
			return !waiting, waiting
		}
	}
	return false, false
}
