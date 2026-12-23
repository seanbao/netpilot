package appservice

import (
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// A closure over detached native timing only. No bytes, address, authority,
// socket or application outcome are retained. A late burst of downstream
// data can retract a wait even after the Initial was observed.
type quicProgress func() (waitMS uint32, waitingSinceUnixMS int64, delivered bool)

func (r quicRound) followup() (uint32, int64, bool) {
	if r.progress == nil {
		return 0, 0, false
	}
	return r.progress()
}

func (r quicRound) stillWaiting(at int64) bool {
	if r.at <= 0 || r.until <= at {
		return false
	}
	_, since, delivered := r.followup()
	return !delivered && since > r.at && since <= at
}

// This is demand for a paid comparison, never evidence that a site failed.
// Keep the short series only after one actual wait. Each predecessor must
// already be waiting when the next independent association starts. No rate
// or preference crosses an address change.
type quicRecoveryWindow struct {
	original    RuntimeEnhancementTargetNativeChainMetadata
	rounds      [shortExplorationSamples]quicRound
	alternative string
}

func (w *quicResponseWindow) recoveryAfter(t *runtimeScopedSelectionTicket, x RuntimeEnhancementTargetDatagramExchange, receipt quicRound, settles bool) *quicRecoveryWindow {
	if x.CandidateIdentity == w.original {
		last := w.paths[w.original]
		if settles || last.last[0].at != w.latest || !last.last[0].stillWaiting(x.StartedAtUnixMS) {
			return nil
		}
		next := &quicRecoveryWindow{original: last.chain}
		next.rounds[0], next.rounds[1] = receipt, last.last[0]
		if w.recovery != nil && w.recovery.alternative == "" {
			copy(next.rounds[2:], w.recovery.rounds[1:])
		}
		return next
	}
	// A paid confirmation must settle within the original window. A late
	// reply can't turn a spent opportunity into another one.
	if !settles || x.ObservedAtUnixMS >= w.through || t.quicOrigin != w.quicResponseOrigin || w.recovery == nil ||
		w.recovery.alternative != "" && x.CandidateIdentity != w.recovery.alternative {
		return nil
	}
	next := *w.recovery
	next.alternative = x.CandidateIdentity
	return &next
}

func (w *quicResponseWindow) recoveryCandidate(t *runtimeScopedSelectionTicket, ids []string, in routing.ScopedNativeRankInput, through int64) (string, int64) {
	h := w.recovery
	if h == nil || len(ids) < 2 || ids[0] != w.original ||
		!w.hasTrialBudget(in.NowUnixMS) || w.through <= through || !w.current(t) {
		return "", 0
	}
	q := t.facts.Query
	primary := slices.IndexFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == w.original })
	chain, ok := t.captures[w.original]
	if primary < 0 || !ok || !sameScopedSelectionChainMetadata(chain.metadata, h.original) || !t.lease.private.binding.permitsFallbackComparison(q) {
		return "", 0
	}
	until := w.through
	rounds := h.rounds[:]
	// Pull one comparison forward only on an unchanged wire address
	// with an already measured standby. Neither unresolved Initials nor
	// an earlier visit to a different CDN peer can shorten the series.
	warm := rounds[len(rounds)-1].at == 0
	if warm {
		if h.alternative != "" || w.previous != nil || w.mapped || w.peer == "" || w.peer != w.requested ||
			rounds[0].at != w.latest || rounds[1].at >= rounds[0].at {
			return "", 0
		}
		rounds = rounds[:len(rounds)-1]
	}
	for _, r := range rounds {
		if !r.stillWaiting(in.NowUnixMS) || r.until <= through {
			return "", 0
		}
		until = min(until, r.until)
	}
	if h.alternative != "" {
		// Spending a further turn requires actual downstream delivery on
		// the last paid association. A mere handshake cannot earn a repeat.
		last := w.paths[h.alternative].last[0]
		wait, stalled, delivered := last.followup()
		if last.at != w.latest || last.at > in.NowUnixMS || last.until <= through || wait == 0 || stalled != 0 || !delivered {
			return "", 0
		}
		until = min(until, last.until)
	}
	for _, id := range ids[1:] {
		if h.alternative != "" && id != h.alternative {
			continue
		}
		i := slices.IndexFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == id })
		if i < 0 || q.Candidates[i].Direction == q.Candidates[primary].Direction ||
			!t.lease.private.binding.allowsShortCandidate(q, q.Candidates[i]) ||
			w.paths[id].last[0].stillWaiting(in.NowUnixMS) ||
			slices.ContainsFunc(in.Health, func(h routing.ScopedNativeRankHealth) bool {
				return h.Identity == id && shortPathFailed(h.Health, in.NowUnixMS)
			}) {
			continue
		}
		if warm {
			// Require three actual downstream deliveries, with the last
			// one preceding both blocked attempts. The ordinary budget,
			// eligibility and single-use claim are still mandatory.
			path := w.paths[id]
			prior := path.stats(in.NowUnixMS, through)
			if prior.count != shortExplorationSamples || prior.incomplete || prior.upperBound() > promptExchangeMS ||
				path.last[0].at >= rounds[1].at-int64(rounds[1].reply) ||
				!slices.ContainsFunc(in.Health, func(h routing.ScopedNativeRankHealth) bool {
					return h.Identity == id && h.Health.State == routing.PathHealthHealthy && h.Health.EvidenceCount >= shortExplorationSamples
				}) {
				continue
			}
			until = min(until, prior.until)
		}
		return id, until
	}
	return "", 0
}
