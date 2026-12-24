package tunnel

import (
	"sync/atomic"
	"time"
)

// Keep a small lead for the configured route. Only an already claimed
// opening (normally 10 ms) with an inspected ClientHello can reach here.
// A proposal never changes the actors, permission, serial tail or deadline.
const siblingOpeningDelay = 4 * time.Millisecond

// Anonymous, process-wide rolling budget, independent of the authority to
// race. A full window keeps the normal 10 ms timer. No goroutine or wall
// clock reset is needed and concurrent arrivals cannot spend a slot twice.
type siblingTimingBudget [8]atomic.Int64

var siblingPilotStart = time.Now()
var siblingPilotBudget siblingTimingBudget
var transportPilotBudget siblingTimingBudget
var transportPilot, transportControl siblingRaceTotals
var transportDeferred atomic.Int64

func (b *siblingTimingBudget) take(elapsed time.Duration) bool {
	for i := range b {
		next := b[i].Load()
		if int64(elapsed) >= next && b[i].CompareAndSwap(next, int64(elapsed+time.Minute)) {
			return true
		}
	}
	return false
}

func (r *scopedTLSRace) openingTimer() (time.Duration, *siblingRaceTotals) {
	if r.stagger != scopedTLSOpeningDelay || len(r.actors) < 2 {
		return r.stagger, nil
	}
	t := r.actors[0].selectionTicket
	reviewer, ok := t.(interface{ SiblingTLSOpening() (bool, bool) })
	if !ok || !isRouteScopedCoreTicket(t) {
		return r.stagger, nil
	}
	suggested, pilot := reviewer.SiblingTLSOpening()
	if !suggested {
		// Reuse the same two actors, deadline and comparison accounting.
		// Higher-specificity sibling proposals (including controls) win.
		if link, ok := t.(interface{ TransportTLSOpening() (bool, bool) }); ok {
			if proposed, treatment := link.TransportTLSOpening(); proposed {
				if !treatment {
					return r.stagger, &transportControl
				}
				if !transportPilotBudget.take(time.Since(siblingPilotStart)) {
					transportDeferred.Add(1)
					return r.stagger, nil
				}
				return 2 * scopedTLSOpeningDelay, &transportPilot
			}
		}
		return r.stagger, nil
	}
	if pilot {
		if !siblingPilotBudget.take(time.Since(siblingPilotStart)) {
			// Do not mix a throttled pilot into the control arm.
			reviews.siblingDeferred.Add(1)
			return r.stagger, nil
		}
		return siblingOpeningDelay, &reviews.siblingPilot
	}
	return r.stagger, &reviews.siblingControl
}

// Only count the actual returned socket. An idle peer is not a loss, and
// winning a staggered handshake does not measure the cancelled peer's RTT.
// The counters have no route back to the learner.
type siblingRaceTotals struct {
	idle, primary, standby, other atomic.Int64
	direct                        atomic.Int64
	writes, bytes, handoffMicros  atomic.Int64
}

// All workers are joined before the handoff exits. Include the cost of
// partial writes and replacements even when no outcome is comparable.
func (c *siblingRaceTotals) record(attempts []*scopedTLSAttempt, h *scopedTLSHandoff, size int, elapsed time.Duration) {
	for _, a := range attempts {
		if a.overlapBytes > 0 {
			c.writes.Add(1)
			c.bytes.Add(int64(a.overlapBytes))
		}
	}
	switch {
	case h == nil || len(attempts) == 0 || len(attempts) > 2 || attempts[0].response.retry:
		c.other.Add(1)
		return
	case h.primaryOnly && h.actor == attempts[0].actor:
		c.idle.Add(1)
	case len(attempts) != 2 || !attempts[1].overlappedPeer || attempts[1].overlapBytes != size ||
		attempts[0].canFallback() || attempts[1].canFallback() || attempts[1].response.retry:
		c.other.Add(1)
		return
	case h.actor == attempts[0].actor:
		c.primary.Add(1)
	case h.actor == attempts[1].actor:
		c.standby.Add(1)
	default:
		c.other.Add(1)
		return
	}
	if h.actor.execution.direction == "direct" {
		c.direct.Add(1)
	}
	c.handoffMicros.Add(elapsed.Microseconds())
}
