package appservice

import "github.com/seanbao/netpilot/internal/routing"

// selectionReview is a value projection of a single rank, never an input.
// Build it while the ticket is private. Delayed readers must see the same
// answer even if the budget, network, profile or history has since changed.
type selectionReview struct {
	detail string
	gapMS  uint32
}

func (t *RuntimeEnhancementTargetSelectionTicket) RouteSelectionReview(winner string) (string, uint32) {
	if t == nil || t.private == nil || winner == "" {
		return "", 0
	}
	p := t.private
	order := p.ranked.OrderedCandidateIdentities
	if len(order) < 2 || order[0] != winner {
		return "", 0
	}
	return p.review.detail, p.review.gapMS
}

// A hold is a reason for not using a measurement, not proof that either
// route would have won. Report only a gate considered for this actual rank.
func (e *runtimeEnhancementTargetLearningEntry) reviewAt(now, through int64) string {
	o := e.shortOffer
	if o == nil || o.issued > now || o.until <= now {
		return ""
	}
	if o.claimedAt.Load() > 0 && e.awaitingShortResult(now) {
		return "waiting"
	}
	if o.until <= through && o.claimedAt.Load() == 0 {
		return "window"
	}
	return ""
}

func (t *runtimeScopedSelectionTicket) describeSelection(in routing.ScopedNativeRankInput, m selectionMeasurement) selectionReview {
	reason := t.ranked.Plan.ReasonCode
	if len(t.ranked.OrderedCandidateIdentities) < 2 || in.ProfileFallbackProtocol == "" {
		return selectionReview{}
	}
	var v selectionReview
	if in.ProfileFallbackProtocol == routing.TargetUDP {
		switch {
		case m.quicTurn != nil && m.recovering:
			v.detail = "quic_recovery"
		case m.quicTurn != nil:
			v.detail = "quic_trial"
		case m.quicOrigin != nil:
			v.detail = "quic_comparison"
		case m.hold != "":
			v.detail = m.hold
		case !knownQUICInitial(t.facts.QUICInitial) && reason == routing.RoutePlanReasonOriginalPreferred:
			v.detail = "datagram"
		case reason == routing.RoutePlanReasonOriginalPreferred:
			v.detail = "cold"
		}
		return v
	}
	switch {
	case reason == routing.RoutePlanReasonInteractionHistory && t.relatedHint != nil:
		v.detail = "history"
	case reason == routing.RoutePlanReasonInteractionHistory && t.recentDelivery != nil:
		v.detail = "short_pair"
		v.gapMS = t.recentDelivery.lower - t.recentDelivery.upper
	case reason == routing.RoutePlanReasonInteractionHistory && t.interaction != nil:
		row := t.interaction
		v.detail = "history"
		if t.revisit {
			v.detail = "recent"
		}
		if row.slowLower > row.fastUpper && row.fastUpper > 0 && row.slowLower <= 30_000 {
			v.gapMS = row.slowLower - row.fastUpper
		}
	case reason == routing.RoutePlanReasonShortExploration:
		o := m.offer
		switch {
		case t.openingWait != nil || o != nil && (o.postHello || o.quiet != nil):
			v.detail = "stalled"
		case t.openingTrial && t.openingReview != "":
			v.detail = t.openingReview
		case t.openingTrial:
			v.detail = "opening"
		case o != nil && (o.recheck != nil || o.serial != nil && o.serial.timeoutAt > 0):
			v.detail = "recheck"
		case o != nil && (o.confirmAttempt != "" || o.coverage.ordinal > 1):
			v.detail = "confirmation"
		case o != nil:
			v.detail = "discovery"
		}
	case reason == routing.RoutePlanReasonPostHelloReply:
		v.detail = "stalled"
	case reason == routing.RoutePlanReasonTransferCollection:
		v.detail = "bulk"
	case t.paced && t.pacingCost:
		v.detail = "cost_guard"
	case t.paced:
		v.detail = "batch_wait"
	case t.phase != "" && (reason == routing.RoutePlanReasonWeightedScore || reason == routing.RoutePlanReasonPreferenceTieBreak || reason == routing.RoutePlanReasonPreviousHysteresis):
		v.detail = t.phase
	case t.historyHold != "" && reason == routing.RoutePlanReasonOriginalPreferred:
		v.detail = t.historyHold
	case m.hold != "":
		v.detail = m.hold
	case reason == routing.RoutePlanReasonOriginalPreferred && in.ColdOriginalIdentity != "":
		v.detail = "cold"
	case reason == routing.RoutePlanReasonOriginalPreferred:
		v.detail = "learning"
	}
	return v
}
