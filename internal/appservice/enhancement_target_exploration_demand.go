package appservice

func (d shortSerialDemand) validOpening(r *runtimeScopedResponseStart, now int64) bool {
	return r.CandidateIdentity == d.source && r.AttemptID != "" && r.StartedAtUnixMS > 0 &&
		r.ObservedAtUnixMS >= r.StartedAtUnixMS && r.ObservedAtUnixMS <= now &&
		!r.explored && r.postHelloClosed == 0 && r.InitialDataMS == 0 && r.PayloadMS == 0
}

// Persistent sockets can spend a long time open after an otherwise small
// exchange. An exceptionally slow opening, or two stable independent ones,
// may pay for one comparison before EOF. Bind the offer to the same evidence
// at claim. A new reply, body phase, race or expiry cancels that one visit.
func (d shortSerialDemand) openingDeadline(rows []runtimeScopedResponseStart, now int64) int64 {
	if len(rows) != d.openings || len(rows) == 0 || len(rows) >= shortExplorationSamples {
		return 0
	}
	first, last := &rows[0], &rows[len(rows)-1]
	if first.StartedAtUnixMS > last.StartedAtUnixMS {
		first, last = last, first
	}
	if last.AttemptID != d.attempt || len(rows) == 2 &&
		(first.AttemptID != d.peerAttempt || first.AttemptID == last.AttemptID || first.ObservedAtUnixMS > last.StartedAtUnixMS ||
			!sameScopedSelectionChainMetadata(first.chain.metadata, last.chain.metadata)) {
		return 0
	}
	for i := range rows {
		if !d.validOpening(&rows[i], now) {
			return 0
		}
	}
	low, high := responseRange(rows)
	if low < 2*promptExchangeMS && (len(rows) < 2 || !stableReplyDemand(low, high)) {
		return 0
	}
	// An exceptional first wait can pay for one comparison. A page visited
	// every half minute must fit the next visit *and* its dial within the
	// reservation. Keep the ordinary window for moderate two-reply demand.
	// Never slide the clock on a parallel receipt or a later claim.
	window := int64(responseComparisonTTLMS)
	if len(rows) == 1 && low >= 2*promptExchangeMS {
		window = openingReviewMS(low)
	}
	return min(first.ValidUntilUnixMS, last.ValidUntilUnixMS, first.ObservedAtUnixMS+window)
}

// One exceptionally slow reply can already pay for a single future
// comparison. A peer that was in flight at the same time is not a new
// round. Preserve that exact reservation only when every peer independently
// clears the single-reply bar. Never chain overlapping intervals, combine
// moderate replies, extend the deadline, or charge a second debit.
func (d shortSerialDemand) parallelOpeningDeadline(rows []runtimeScopedResponseStart, now int64) int64 {
	if len(rows) > maxResponseStartsPerCandidate {
		return 0
	}
	for i := range rows {
		anchor := &rows[i]
		if anchor.AttemptID != d.attempt {
			continue
		}
		until := d.openingDeadline(rows[i:i+1], now)
		if until <= now {
			return 0
		}
		for j := range rows {
			if j == i {
				continue
			}
			peer := &rows[j]
			if peer.AttemptID == d.attempt || !d.validOpening(peer, now) || peer.ElapsedMS < 2*promptExchangeMS ||
				peer.StartedAtUnixMS >= anchor.ObservedAtUnixMS || peer.ObservedAtUnixMS <= anchor.StartedAtUnixMS ||
				!sameScopedSelectionChainMetadata(peer.chain.metadata, anchor.chain.metadata) {
				return 0
			}
			until = min(until, peer.ValidUntilUnixMS)
		}
		return until
	}
	return 0
}

// A slow, fully completed follow-up may already have been in flight
// by the time the worker published the first observation. Keep the one
// paid comparison only if every additional independent visit supports
// it. Without an explicit deferral, require the same severe wait that
// paid for the opening. Disallow a mixture of overlapping and later
// visits. No later receipt can move the original deadline forward.
func (d shortSerialDemand) openingTrialDeadline(rows []runtimeScopedResponseStart, deferredAt, now int64) int64 {
	if d.openings == 1 && len(rows) > 0 && now-rows[0].ObservedAtUnixMS >= shortSlowRetryMS {
		// The extended portion is for one finished, independently verified
		// exchange. A new visit, parallel activity or a changed phase cannot
		// turn the old reservation into fresh evidence.
		first := &rows[0]
		end := first.originalEnd()
		if len(rows) != 1 || first.interactionOriginal != d.source || end < first.ObservedAtUnixMS ||
			end > now || end-first.ObservedAtUnixMS > 3000 {
			return 0
		}
	}
	if len(rows) <= d.openings {
		return d.openingDeadline(rows, now)
	}
	if d.openings <= 0 || d.openings >= shortExplorationSamples || len(rows) > maxResponseStartsPerCandidate || deferredAt < 0 || deferredAt > now {
		return 0
	}
	if deferredAt == 0 {
		if d.openings != 1 {
			return 0
		}
		if until := d.parallelOpeningDeadline(rows, now); until > 0 {
			return until
		}
	}
	until := d.openingDeadline(rows[:d.openings], now)
	if until <= now {
		return 0
	}
	after := deferredAt
	for i := range rows {
		r := &rows[i]
		// A delayed, clean close may establish the end of the
		// previous interval. It never supplies a duration or a win.
		end := r.originalEnd()
		if !d.validOpening(r, now) || end < r.ObservedAtUnixMS || end > now ||
			r.ElapsedMS <= promptFirstResponseMS || !sameScopedSelectionChainMetadata(r.chain.metadata, rows[0].chain.metadata) {
			return 0
		}
		if deferredAt == 0 && (r.ElapsedMS < 2*promptExchangeMS || r.interactionOriginal != d.source) {
			return 0
		}
		if i < d.openings {
			if deferredAt == 0 {
				after = end
			} else if end > deferredAt {
				return 0
			}
			continue
		}
		if r.AttemptID == d.attempt || r.AttemptID == d.peerAttempt || r.StartedAtUnixMS < after || deferredAt == 0 && r.StartedAtUnixMS == after {
			return 0
		}
		after = end
		until = min(until, r.ValidUntilUnixMS)
	}
	return until
}
