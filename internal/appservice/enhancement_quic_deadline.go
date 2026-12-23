package appservice

import "time"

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
