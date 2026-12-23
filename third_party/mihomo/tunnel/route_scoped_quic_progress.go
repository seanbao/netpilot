package tunnel

import (
	"sync/atomic"
	"time"
)

// QUIC can deliver an Initial promptly and then repeatedly exchange setup
// traffic without getting past it. Observe a bounded prefix on the socket
// that already won. No timers, packet retention or new attempts are created.
const (
	quicOpeningWatch      = 8 * time.Second
	quicOpeningShortBytes = 1200 // Stop observing once a packet's worth has arrived.
)

// Only these detached fields can outlive the association. Zero wait means no
// confirmed short-header exchange. A wait is never an HTTP status or RTT.
type scopedQUICProgress struct {
	waitMS       atomic.Uint32
	waitingSince atomic.Int64
	delivered    atomic.Bool
}

func (p *scopedQUICProgress) snapshot() (uint32, int64, bool) {
	if p.delivered.Load() {
		return p.waitMS.Load(), 0, true
	}
	return p.waitMS.Load(), p.waitingSince.Load(), false
}

// All writes are serialized by the existing packet connection lock. The
// observation starts only on the first matched, non-fallback QUIC receipt.
type scopedQUICOpening struct {
	signal                          *scopedQUICProgress
	pending, firstShort, lastFlight time.Time
	longest                         time.Duration
	bytes                           int
	flights, answered, late         int
	repeated, answeredThisFlight    bool
}

func (w *scopedQUICOpening) sent(now time.Time, short bool) {
	if w.pending.IsZero() {
		w.pending = now
		w.repeated = false
	} else if now.Sub(w.pending) >= 100*time.Millisecond {
		// A burst of ACKs sent together is still one flight.
		w.repeated = true
	}
	if w.firstShort.IsZero() {
		if !short {
			return
		}
		w.firstShort = now
	}
	// After a short-header send, the peer may keep answering only with
	// long-header packets. Require two further, spaced client flights AND
	// incoming activity. Idle time and one-sided writes cannot vote.
	if w.flights < 3 && (w.lastFlight.IsZero() || now.Sub(w.lastFlight) >= defaultRouteScopedQUICInitialTimeout) {
		w.lastFlight = now
		w.flights++
		w.answeredThisFlight = false
		w.checkLongReplies(now)
	}
}

func (w *scopedQUICOpening) checkLongReplies(now time.Time) {
	if w.flights >= 3 && w.answered >= 2 && w.bytes == 0 {
		w.signal.waitingSince.CompareAndSwap(0, now.UnixMilli())
	}
}

// A slow stream can still deliver data after the observation period.
// Only withdraw a pending suggestion. Never generate a late speed sample.
func (w *scopedQUICOpening) lateDelivery(short bool, n int) bool {
	if w.signal.waitingSince.Load() == 0 {
		return true
	}
	if short {
		w.bytes += n
		if w.bytes >= quicOpeningShortBytes {
			w.signal.delivered.Store(true)
			return true
		}
	}
	return false
}

// Return true when we can discard the bounded observer. Exclude client
// think time: a wait starts with the first outstanding write. Subsequent
// writes do not move the start forward.
func (w *scopedQUICOpening) reply(now time.Time, short bool, n int) bool {
	if w.lastFlight.IsZero() {
		if !w.pending.IsZero() {
			if elapsed := now.Sub(w.pending); elapsed > w.longest {
				w.longest = elapsed
			}
			w.pending = time.Time{}
		}
		return false
	}
	if !short {
		// Count at most one response per flight. A single late packet,
		// even when fragmented, cannot make one-way traffic look blocked.
		if !w.answeredThisFlight {
			w.answeredThisFlight = true
			w.answered++
			w.checkLongReplies(now)
		}
		return false
	}
	p := w.signal
	if !w.pending.IsZero() {
		elapsed := now.Sub(w.pending)
		if elapsed > w.longest {
			w.longest = elapsed
		}
		// One delayed exchange is only a reason to withhold a speed
		// advantage. Two distinct active waits can justify a fresh trial.
		if !w.pending.Before(w.firstShort) && w.repeated && elapsed >= defaultRouteScopedQUICInitialTimeout {
			w.late++
			if w.late == 2 {
				p.waitingSince.CompareAndSwap(0, now.UnixMilli())
			}
		}
		w.pending = time.Time{}
	}
	if w.bytes == 0 {
		if w.longest < time.Millisecond {
			w.longest = time.Millisecond
		}
		p.waitMS.Store(uint32(w.longest.Milliseconds()))
		reviews.udpQUICFollowups.Add(1)
	}
	w.bytes += n
	if w.bytes >= quicOpeningShortBytes {
		// A late delivery cancels the suggestion even if a later
		// connection already inspected the original receipt.
		p.delivered.Store(true)
		return true
	}
	return false
}
