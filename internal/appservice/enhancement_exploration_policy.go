package appservice

// TCP and QUIC share a decision scale, never observations, grants or
// counters. The caller owns admissibility, the actual debit and the final
// Rank. This policy only orders already permitted measurement opportunities.
const (
	exploreRepeat = iota
	exploreNew
	exploreDirection
	exploreConfirm
	exploreOpposite
)

// Comparing an authorized alternative costs a whole natural request. At
// moderate waits require both an absolute and a relative opportunity, even
// after allowing another full spread of the recent independent replies.
// This schedules an observation, never a score or an assumed response time.
const explorationGainMS = 50

func meaningfulReplyLead(fast, slow uint32) bool {
	return fast > 0 && uint64(fast)+explorationGainMS <= uint64(slow) && 4*uint64(fast) <= 3*uint64(slow)
}

// A single completed exchange close to the prompt boundary is noisy.
// Two independent, recent deliveries can corroborate a smaller absolute
// difference, but both must still clear the same relative (25%) margin.
// Faster peers, overlapping intervals, stale samples or a different native
// chain cannot improve confidence. This never requests a background probe.
func relayOpeningDemand(rows []runtimeScopedResponseStart, actual runtimeScopedResponseStart, now int64) bool {
	if meaningfulReplyLead(promptFirstResponseMS, actual.ElapsedMS) {
		return true
	}
	if len(rows) != 2 || actual.AttemptID == "" || actual.explored || actual.StartedAtUnixMS <= 0 ||
		actual.ObservedAtUnixMS > now || now-actual.ObservedAtUnixMS > observationFreshnessMS {
		return false
	}
	peer := rows[0]
	if peer.AttemptID == actual.AttemptID {
		peer = rows[1]
	} else if rows[1].AttemptID != actual.AttemptID {
		return false
	}
	return peer.AttemptID != "" && peer.AttemptID != actual.AttemptID && !peer.explored &&
		peer.CandidateIdentity == actual.CandidateIdentity && peer.StartedAtUnixMS > 0 &&
		peer.ObservedAtUnixMS > peer.StartedAtUnixMS && peer.ObservedAtUnixMS <= actual.StartedAtUnixMS &&
		peer.shortObserved <= actual.StartedAtUnixMS && peer.interactionEnd <= actual.StartedAtUnixMS &&
		peer.ValidUntilUnixMS > now && now-peer.ObservedAtUnixMS < responseComparisonTTLMS &&
		sameScopedSelectionChainMetadata(peer.chain.metadata, actual.chain.metadata) &&
		4*promptFirstResponseMS <= 3*uint64(min(peer.ElapsedMS, actual.ElapsedMS))
}

func medianReplyMS(a, b, c uint32) uint32 {
	if a > b {
		a, b = b, a
	}
	return max(a, min(b, c))
}

// Confirming an existing comparison and choosing the path for future
// requests have different costs. At least three independent serving
// rounds must be available before using this less restrictive margin.
func usefulConfirmation(fast, slow uint32) bool {
	return meaningfulReplyLead(fast, slow) && slow-fast >= promptFirstResponseMS
}

func stableReplyDemand(low, high uint32) bool {
	return high >= low && high-low < low && meaningfulReplyLead(promptFirstResponseMS, low-(high-low))
}

// Short decisions use one confidence scale. A single trial may dislodge
// hysteresis, but only independent deliveries may earn a return preference.
// All comparisons use the slowest completed exchange vs the quickest first
// byte on the other path. No mean, best-of-three or idle time as throughput.
const interactionLeadMS = 350

func clearInteractionLead(fast, slow int64) bool {
	return fast <= promptExchangeMS && separatedInteraction(fast, slow)
}

func separatedInteraction(fast, slow int64) bool {
	return fast > 0 && slow >= max(4*fast, fast+interactionLeadMS)
}

type explorationChoice struct {
	priority int
	wait     uint32
	space    bool
	last     int64 // Only comparable repeat measurements have an age.
}

func (c explorationChoice) before(other explorationChoice) bool {
	if c.priority != other.priority {
		return c.priority > other.priority
	}
	if c.wait != other.wait {
		return c.wait < other.wait
	}
	return c.last < other.last
}

// An exceptional opening has enough headroom to justify one later
// comparison. The timer starts at the receipt, before asynchronous work.
// Reserve at most one extra response window. After the usual minute the
// claimant also needs a confirmed terminal exchange (not an idle socket).
func openingReviewMS(first uint32) int64 {
	if first >= 3*promptExchangeMS {
		return shortSlowRetryMS + responseComparisonTTLMS
	}
	return shortSlowRetryMS
}

func (r *interactionRow) spread() uint32 {
	return r.fastUpper - r.fastMedian + (r.slowMedian - r.slowLower)
}

func (r *interactionRow) tightSpread() bool {
	return r.slowLower > r.fastUpper && r.spread() <= (r.slowLower-r.fastUpper)/4
}

// Confidence is a property of the gap after including both measured tails.
// The clock is anchored at the first visit, not the most recent lookup.
// A result close to noise can only affect a new opening briefly. A tight,
// exceptionally separated pair may survive an overnight idle period.
// The row's own expiry and all network and authorization fences still win.
func (r *interactionRow) firstChoiceUntil() int64 {
	const hour int64 = 60 * 60 * 1000
	life := hour
	if r.decisive() {
		life = 6 * hour
		spread := r.spread()
		gap := r.slowLower - r.fastUpper
		switch {
		case spread >= gap:
			life = hour
		case spread > gap/2:
			life = 3 * hour
		case spread <= gap/4 && clearInteractionLead(int64(r.fastUpper), int64(r.slowLower)):
			life = 12 * hour
		}
	}
	return min(r.expires, r.first+life)
}
