package appservice

import (
	"context"
	"math"

	"github.com/seanbao/netpilot/internal/routing"
)

// A paid first trial can finish before comparable timing medians exist.
// Reconsider the original only for a verified, exceptional lead. Rank
// still compares all eligible candidates without adding any points, a
// new trial allowance, or an observation to either endpoint.
func (t *runtimeScopedSelectionTicket) coldLead(ctx context.Context, r routing.ScopedNativeRankResult, ranker *routing.ScopedNativeRanker, in routing.ScopedNativeRankInput, source selectionEvidence, e *runtimeEnhancementTargetLearningEntry) routing.ScopedNativeRankResult {
	switch r.Plan.ReasonCode {
	case routing.RoutePlanReasonPreviousHysteresis, routing.RoutePlanReasonPreferenceTieBreak, routing.RoutePlanReasonWeightedScore:
	default:
		return r
	}
	if in.ProfileFallbackProtocol != routing.TargetTCP || in.TransferCollectionPreference != nil ||
		in.TransferTrialPreference != nil || in.TransferComparison != nil || source.empty || source.view == nil ||
		len(r.SpeedPriorPairs) != 0 || r.StrongL1(in.NowUnixMS) ||
		len(r.OrderedCandidateIdentities) < 2 || r.OrderedCandidateIdentities[0] != t.facts.Query.OriginalCandidateIdentity {
		return r
	}
	id, deadline := e.fastFirstTrial(ctx, t, in.NowUnixMS, source.through)
	if id == "" {
		return r
	}
	in.PreviousRoutePlan = nil
	// Rank discarded these pairs (e.g. inconsistent cohorts). Do not let
	// them veto the live trial or acquire weight when removing hysteresis.
	in.SpeedPriors = nil
	in.FirstTrialWinner, in.FirstTrialAgainst = id, t.facts.Query.OriginalCandidateIdentity
	in.ValidUntilUnixMS = min(in.ValidUntilUnixMS, deadline)
	raw, err := ranker.Rank(in)
	if err != nil || (raw.Plan.ReasonCode != routing.RoutePlanReasonWeightedScore && raw.Plan.ReasonCode != routing.RoutePlanReasonPreferenceTieBreak) ||
		raw.Plan.ValidUntilUnixMS <= source.through || len(raw.OrderedCandidateIdentities) < 2 || raw.OrderedCandidateIdentities[0] != id {
		return r
	}
	return raw
}

func (e *runtimeEnhancementTargetLearningEntry) fastFirstTrial(ctx context.Context, t *runtimeScopedSelectionTicket, now, through int64) (string, int64) {
	o, a := e.shortOffer, e.shortAttempt
	// One slot belongs to the trial. A full original-path buffer might
	// have evicted a faster response, so don't infer an initial burst there.
	if !e.nativeAuthenticated || len(e.responseStarts) < 2 || len(e.responseStarts) > maxResponseStartsPerCandidate ||
		!e.closedShortTrial(now) || !o.firstMeasurement ||
		!a.answered || o.original != t.facts.Query.OriginalCandidateIdentity || o.candidate == o.original ||
		e.recentTLSRace(now) || !scopedComparisonWriteCurrent(*e) ||
		!sameEnhancementLearningCandidates(t.facts.Query.Candidates, e.candidates) {
		return "", 0
	}
	// A first observation can be followed by a second slow visit before
	// the same paid comparison runs. Outside that exact pair only one
	// overlapping burst is allowed. Each additional observation can only
	// weaken a lead or shorten its lifetime.
	until := min(o.until, a.at+responseComparisonTTLMS, e.shortCollectionDeadline(now))
	var other *runtimeScopedResponseStart
	var lastStart int64
	firstReply, fastest := int64(math.MaxInt64), int64(math.MaxInt64)
	for i := range e.responseStarts {
		x := &e.responseStarts[i]
		if x.AttemptID == "" || x.StartedAtUnixMS <= 0 || x.ObservedAtUnixMS < x.StartedAtUnixMS ||
			x.ObservedAtUnixMS > now || x.ElapsedMS == 0 {
			return "", 0
		}
		for j := range i {
			if e.responseStarts[j].AttemptID == x.AttemptID {
				return "", 0
			}
		}
		until = min(until, x.ValidUntilUnixMS)
		if x.CandidateIdentity == o.original && !x.explored {
			firstReply = min(firstReply, x.ObservedAtUnixMS)
			lastStart = max(lastStart, x.StartedAtUnixMS)
			fastest = min(fastest, int64(x.ElapsedMS))
			continue
		}
		if other != nil || x.CandidateIdentity != o.candidate || !x.explored || x.AttemptID != a.id ||
			x.StartedAtUnixMS < o.claimedAt.Load() || x.ObservedAtUnixMS > a.at {
			return "", 0
		}
		other = x
	}
	if other == nil || firstReply > o.issued || until <= through {
		return "", 0
	}
	if lastStart >= firstReply {
		if !o.paidAfterTwoOpenings(e.responseStarts, other, a.at) {
			return "", 0
		}
	} else if !e.recentShortReply(now) {
		return "", 0
	}
	// Compare a conservative upper bound for the *complete* trial against
	// the original's fastest first response. Neither ServerHello alone nor a
	// successful dial can meet this condition.
	whole := max(a.at-other.StartedAtUnixMS, int64(other.ElapsedMS))
	if !clearInteractionLead(whole, fastest) {
		return "", 0
	}
	for i := range e.responseStarts {
		x := &e.responseStarts[i]
		if x.StartedAtUnixMS < e.responseCut(x.CandidateIdentity) ||
			!sameScopedSelectionChainMetadata(x.chain.metadata, t.captures[x.CandidateIdentity].metadata) ||
			!scopedNativeChainCaptureCurrentWithContext(ctx, x.chain) {
			return "", 0
		}
	}
	return o.candidate, until
}

// Only the originally reserved comparison can use these two receipts.
// They must both have finished before the trial, on the same serving
// chain, in the same phase. An intervening ordinary visit or a second
// debit must go through the general comparison instead. Use terminal
// timestamps for ordering only. The lead still compares the slowest
// full delivery with the earliest byte on the original.
func (o *runtimeShortExplorationOffer) paidAfterTwoOpenings(rows []runtimeScopedResponseStart, trial *runtimeScopedResponseStart, closed int64) bool {
	d := o.serial
	if d == nil || len(rows) != 3 || trial != &rows[2] || trial.interactionEnd != closed ||
		closed < trial.ObservedAtUnixMS || d.source != o.original || o.measure != measureFirstReply ||
		o.coverage.source != o.original || o.coverage.ordinal != 1 {
		return false
	}
	a, b := &rows[0], &rows[1]
	if !d.validOpening(a, closed) || !d.validOpening(b, closed) ||
		a.interactionOriginal != o.original || b.interactionOriginal != o.original ||
		a.ElapsedMS < 2*promptExchangeMS || b.ElapsedMS < 2*promptExchangeMS ||
		a.originalEnd() < a.ObservedAtUnixMS || a.originalEnd() >= b.StartedAtUnixMS ||
		b.originalEnd() < b.ObservedAtUnixMS || b.originalEnd() > trial.StartedAtUnixMS ||
		closed-a.ObservedAtUnixMS >= 2*shortSlowRetryMS || !sameScopedSelectionChainMetadata(a.chain.metadata, b.chain.metadata) {
		return false
	}
	if d.missedOpening != "" {
		return o.coverage.replaced && d.cadence == measureFirstReply && d.missedOpening == a.AttemptID &&
			d.attempt == b.AttemptID && o.coverage.attempt == b.AttemptID
	}
	return d.openings == 1 && d.attempt == a.AttemptID && o.coverage.attempt == a.AttemptID ||
		d.openings == 2 && d.peerAttempt == a.AttemptID && d.attempt == b.AttemptID && o.coverage.attempt == b.AttemptID
}
