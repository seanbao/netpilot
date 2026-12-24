package appservice

import (
	"context"

	"github.com/seanbao/netpilot/internal/routing"
)

// A paid observation can bridge the gap before ordinary medians exist.
// Each pair belongs to one target only. A quorum-only pair cannot pick
// the next path by itself, renew a preference or become durable history.
type firstDelivery struct {
	quorumOnly               bool
	winner, against, attempt string
	upper, lower             uint32
	started, until           int64
	firstChain, secondChain  RuntimeEnhancementTargetNativeChainMetadata
}

func clearFirstDelivery(upper, lower uint32) bool {
	return upper > 0 && upper <= promptFirstResponseMS && lower <= 30000 && lower >= max(4*upper, upper+3*explorationGainMS)
}

// While there is still a realistic path to a durable comparison, don't
// starve it of its remaining original receipts. A session-only link cannot
// carry any timing into the next session. An exceptional delay already
// qualifies for immediate relief, independent of persistence. Neither path
// permits saving a prior without two complete sets of independent receipts.
func bridgeFirstDelivery(persistent bool, originals int, upper, lower uint32, burst func() bool) bool {
	return clearFirstDelivery(upper, lower) &&
		(!persistent || originals >= shortExplorationSamples || clearInteractionLead(int64(upper), int64(lower)) || burst != nil && burst())
}

func (d *firstDelivery) sameTrial(old *firstDelivery) bool {
	return old != nil && d.attempt != "" && old.attempt == d.attempt && old.started == d.started &&
		old.winner == d.winner && old.against == d.against &&
		sameScopedSelectionChainMetadata(old.firstChain, d.firstChain) && sameScopedSelectionChainMetadata(old.secondChain, d.secondChain)
}

func (e *runtimeEnhancementTargetLearningEntry) firstDelivery(k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, now int64, events map[routing.TargetObservation]bool, prior *runtimeEnhancementTargetLearningView) *firstDelivery {
	o := e.shortOffer
	if !e.nativeAuthenticated || o == nil || !o.firstMeasurement || o.coverage.ordinal != 1 || !e.recentShortReply(now) ||
		!e.shortAttempt.answered || o.coverage.source != q.OriginalCandidateIdentity || o.original != q.OriginalCandidateIdentity ||
		o.original == o.candidate || e.recentTLSRace(now) || e.completedPassive == nil ||
		!scopedComparisonWriteCurrent(*e) || scopedTransferChainWithdrawn(*e) ||
		!sameEnhancementLearningCandidates(e.candidates, q.Candidates) ||
		len(e.responseStarts) != len(e.completedPassive.responseStarts) || len(e.responseStarts) < 2 ||
		len(e.responseStarts) > maxResponseStartsPerCandidate {
		return nil
	}
	a, b := e.candidateIndex(o.original), e.candidateIndex(o.candidate)
	if a < 0 || b < 0 || len(e.paths) != len(e.candidates) || e.candidates[a].Direction == e.candidates[b].Direction {
		return nil
	}
	d := firstDelivery{winner: o.candidate, against: o.original, until: min(o.until, e.shortAttempt.at+liveFetchWindowMS, e.shortCollectionDeadline(now))}
	if q.Target.DNSValidUntilUnixMS > 0 {
		d.until = min(d.until, q.Target.DNSValidUntilUnixMS)
	}
	var current, trial bool
	var baseEnd, baseStart int64
	var originals int
	for i := range e.completedPassive.responseStarts {
		r := &e.completedPassive.responseStarts[i]
		if !r.completedInteraction(q, now) || r.StartedAtUnixMS < e.responseCut(r.CandidateIdentity) {
			return nil
		}
		index := a
		switch r.CandidateIdentity {
		case o.original:
			if r.explored || trial || r.interactionEnd > o.claimedAt.Load() {
				return nil
			}
			if d.lower == 0 {
				d.lower, d.firstChain = r.ElapsedMS, r.chain.metadata
			}
			if !sameScopedSelectionChainMetadata(d.firstChain, r.chain.metadata) {
				return nil
			}
			d.lower = min(d.lower, r.ElapsedMS)
			if r.StartedAtUnixMS < baseStart {
				return nil
			}
			if r.StartedAtUnixMS >= baseEnd {
				originals++
			}
			baseStart = r.StartedAtUnixMS
			baseEnd = max(baseEnd, r.interactionEnd, baseStart+1)
		case o.candidate:
			index = b
			if !trial {
				if !r.explored || r.AttemptID != e.shortAttempt.id || r.interactionEnd != e.shortAttempt.at ||
					r.StartedAtUnixMS < o.claimedAt.Load() || baseEnd == 0 || r.StartedAtUnixMS < baseEnd {
					return nil
				}
				trial, d.attempt, d.started, d.secondChain = true, r.AttemptID, r.StartedAtUnixMS, r.chain.metadata
			} else if r.explored || r.StartedAtUnixMS < e.shortAttempt.at || !sameScopedSelectionChainMetadata(d.secondChain, r.chain.metadata) {
				return nil
			}
			d.upper = max(d.upper, r.ElapsedMS, uint32(r.interactionEnd-r.StartedAtUnixMS))
		default:
			return nil
		}
		if !qualifiedInteraction(e.completedPassive.snapshot, e.paths[index], *r, now) {
			return nil
		}
		d.until = min(d.until, r.ValidUntilUnixMS)
		for event := range events {
			if r.deliveredBy(&event, now) && event.ObservedAtUnixMS <= r.interactionEnd {
				current = true
				d.until = min(d.until, event.ValidUntilUnixMS)
			}
		}
	}
	persistent := k.Scope.Network.StableUnderlaySHA256 != "" && speedPriorFamily(k, q.SpeedDestination) != ""
	if !trial || !current || d.until <= now {
		return nil
	}
	same := d.sameTrial(e.recentDelivery)
	if !bridgeFirstDelivery(persistent, originals, d.upper, d.lower, func() bool {
		// During a multi-target burst, requiring every target to fall
		// back together to collect more samples would recreate the cost
		// spike that pacing avoids. Only the target's own complete pair
		// can pick a winner. Other exchanges merely defer extra sampling.
		// Capture the overlap once against the previous published view,
		// independent of map order. Subsequent receipts may only withdraw
		// or narrow this specific lead.
		key := trialPath{trialScopeFor(k, q), e.candidates[a]}
		return same || prior.concurrentOriginals(key, k.Target.Value, now, d.firstChain, baseStart, baseEnd) >= 2
	}) {
		// A slower but still useful trial must pass a separate live
		// corroboration check at both ranking and adoption. A sibling
		// prediction retains its own much stronger separation test.
		if !currentMappedName(q) || !d.supportsSibling(true) && !(networkOpening(q) && d.materialLead()) {
			return nil
		}
		d.quorumOnly = true
	}
	// A different result during admission must invalidate the old ticket.
	// Identical or stronger confirmations need not invalidate its peers.
	if old := e.recentDelivery; same && old.quorumOnly == d.quorumOnly && old.lower <= d.lower && old.upper >= d.upper && old.until <= d.until {
		return old
	}
	return &d
}

// Ask the existing ranker to order only this pair. It retains independent
// health, third winners, availability, current measured delivery, policy and
// all normal native checks. Neither route receives a score adjustment.
func (t *runtimeScopedSelectionTicket) rankFirstDelivery(ctx context.Context, ranker *routing.ScopedNativeRanker, input routing.ScopedNativeRankInput, e *runtimeEnhancementTargetLearningEntry, through int64) (routing.ScopedNativeRankResult, bool) {
	d, q, p := e.recentDelivery, t.facts.Query, t.learner
	var none routing.ScopedNativeRankResult
	if d == nil || ctx.Err() != nil || d.started > input.NowUnixMS || d.until <= through || d.against != q.OriginalCandidateIdentity ||
		len(input.SpeedPriors) != 0 || len(input.Health) == 0 || input.ProfileFallbackProtocol != routing.TargetTCP ||
		!e.recentShortReply(input.NowUnixMS) || !scopedComparisonWriteCurrent(*e) || scopedTransferChainWithdrawn(*e) ||
		!sameScopedSelectionChainMetadata(t.captures[d.against].metadata, d.firstChain) ||
		!sameScopedSelectionChainMetadata(t.captures[d.winner].metadata, d.secondChain) ||
		!p.collection.private.planning.Behavior.PrefersInteraction() || !p.collection.private.catalog.matchedProfileFallback(q) ||
		!p.collection.private.catalog.shortExplorationAllowed(t.lease, q) || !t.lease.private.binding.permitsFallbackComparison(q) ||
		!scopedTransferControlEnabled(p.collection.private.store, t.key.Scope.ProfileID, t.key.Target) {
		return none, false
	}
	i := e.candidateIndex(d.winner)
	if i < 0 || !t.lease.private.binding.allowsShortCandidate(q, e.candidates[i]) {
		return none, false
	}
	var agreement networkAgreement
	if d.quorumOnly {
		original := e.candidateIndex(d.against)
		if original < 0 {
			return none, false
		}
		var ok bool
		agreement, ok = t.networkAgreement(p.cache.view.Load(), e.candidates[original], d, input.NowUnixMS, through)
		if !ok {
			return none, false
		}
		input.ValidUntilUnixMS = min(input.ValidUntilUnixMS, agreement.until)
	}
	input.PreviousRoutePlan = nil
	input.InteractionWinner, input.InteractionAgainst = d.winner, d.against
	t.historyRead.short = true
	input.ValidUntilUnixMS = min(input.ValidUntilUnixMS, d.until)
	r, err := ranker.Rank(input)
	if err != nil || r.Plan.ReasonCode != routing.RoutePlanReasonInteractionHistory || len(r.OrderedCandidateIdentities) < 2 ||
		r.OrderedCandidateIdentities[0] != d.winner || r.Plan.ValidUntilUnixMS <= through {
		return none, false
	}
	if d.quorumOnly {
		t.confirmation = &agreement
	}
	t.recentDelivery = d
	return r, true
}
