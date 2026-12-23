package appservice

import (
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// A paid QUIC challenger may give way earlier to the *exact* already
// progressing incumbent. Unknown first contact, a slow or unstable peer,
// an unanswered recovery and an ordinary UDP association keep the full
// native timeout. This hint cannot reorder attempts or create a failure.
func (w *quicResponseWindow) challengerWait(incumbent string, order []string, now, through int64) time.Duration {
	if len(order) < 2 || incumbent == "" || order[1] != incumbent || order[0] == incumbent {
		return 0
	}
	path := w.paths[incumbent]
	var low, high uint32
	for _, s := range path.last {
		if s.at <= 0 || s.at > now || s.until <= through || s.reply == 0 {
			return 0
		}
		wait, stalled, delivered := s.followup()
		if !delivered || stalled != 0 || wait == 0 {
			return 0
		}
		if low == 0 || s.reply < low {
			low = s.reply
		}
		high = max(high, s.reply, wait)
	}
	// Keep twice the slowest observed interval and another prompt budget.
	// A broad distribution, or a challenger with prior delays, vetoes it.
	if high >= 300 || high > low+promptFirstResponseMS {
		return 0
	}
	for _, s := range w.paths[order[0]].last {
		if s.at > 0 && s.until > now && (s.at > now || s.reply > high || s.stillWaiting(now)) {
			return 0
		}
	}
	return time.Duration(max(450, 2*high+promptFirstResponseMS)) * time.Millisecond
}

// QUICChallengerWait is consumed only by the exact native ordered sequence.
// Rechecking live authorization and peer identity remains native's job.
func (t *RuntimeEnhancementTargetSelectionTicket) QUICChallengerWait(first, second string) time.Duration {
	if t == nil || t.private == nil || t.private.quicTurn == nil || t.private.quicWait == 0 || first == "" || second == "" {
		return 0
	}
	ordered := t.private.ranked.OrderedCandidateIdentities
	if len(ordered) < 2 || ordered[0] != first || ordered[1] != second {
		return 0
	}
	return t.private.quicWait
}

// QUICConfirmedWait can shorten the first wait after a real comparison,
// never a cold contact. Require the exact addresses and chain generation
// used by both measured paths. Paired, rotating and incomplete observations
// cannot spend this allowance. Native still owns its one timer and closes
// the primary before attempting its already authorized successor.
func (t *RuntimeEnhancementTargetSelectionTicket) QUICConfirmedWait(first, second, peer string) time.Duration {
	if t == nil || t.private == nil {
		return 0
	}
	p := t.private
	if p.quicOrigin == nil || p.quicTurn != nil || p.quicPaired || p.learner == nil || p.learner.cache == nil || p.learner.clock == nil || p.retired.Load() {
		return 0
	}
	order := p.ranked.OrderedCandidateIdentities
	if len(order) < 2 || first != order[0] || second != order[1] || peer == "" || peer != p.quicOrigin.peer {
		return 0
	}
	view := p.learner.cache.view.Load()
	now := p.learner.clock().UnixMilli()
	const fullWaitMS = 700
	if view == nil || view.observedAt > now || now < p.issued || p.until <= now+fullWaitMS {
		return 0
	}
	e := view.entries[p.key]
	if !e.ownsQUICOrigin(p.quicOrigin) || !e.quic.current(p) {
		return 0
	}
	return e.quic.confirmedWait(order, p.health.Health, now, now+fullWaitMS)
}

func (w *quicResponseWindow) confirmedWait(order []string, health []routing.ScopedNativeRankHealth, now, through int64) time.Duration {
	if w.fastRescue == nil || w.fastRescue.Load() || w.previous != nil || w.through <= through || len(order) < 2 {
		return 0
	}
	for _, id := range order[:2] {
		healthy := false
		for _, h := range health {
			if h.Identity == id && h.Health.State == routing.PathHealthHealthy && h.Health.EvidenceCount >= shortExplorationSamples && !shortPathFailed(h.Health, now) {
				healthy = true
				break
			}
		}
		if !healthy {
			return 0
		}
	}
	incumbent := w.paths[order[0]]
	standby := w.paths[order[1]]
	if !incumbent.stats(now, through).beats(standby.stats(now, through)) {
		return 0
	}
	for _, r := range incumbent.last {
		delay, stall, delivered := r.followup()
		if delay == 0 || stall != 0 || !delivered {
			return 0
		}
	}
	wait := w.challengerWait(order[1], order, now, through)
	if wait <= 0 || !w.fastRescue.CompareAndSwap(false, true) {
		return 0
	}
	return wait
}
