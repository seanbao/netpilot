package tunnel

import (
	"fmt"
	"slices"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// The outermost adapter in the returned chain is the rule's effective exit.
// For a scoped actor inside the same group, compare the real leaf with the
// leaf observed during the original rule match.
func recordObservedRouteSource(metadata *C.Metadata, chain C.Chain, scoped *routeScopedProxy, scopedFallback bool) {
	metadata.RouteSource, metadata.RouteChangeReason, metadata.RouteGrantSHA256 = "", "", ""
	metadata.RecordedStallFallback = nil
	metadata.RouteSelectionBasis, metadata.RouteCandidateCount = "", 0
	metadata.RouteDirectMissingIPVersion = 0
	metadata.RouteTLSRaceSkip = ""
	metadata.RouteSelectionDetail, metadata.RoutePriorDeliveryGapMS = "", 0
	metadata.RouteDirectCandidate, metadata.RouteDirectRaced, metadata.RouteServerHelloUS = false, false, 0
	if scoped != nil && scoped.network == C.TCP && scoped.execution != nil && len(scoped.candidateFacts) > 1 {
		if reader, ok := scoped.execution.permit.(interface {
			RecordedTCPStallFallback(RouteResolution, []RouteScopedCandidateFact, string, string) bool
		}); ok {
			resolution, candidates := scoped.resolution, scoped.candidateFacts
			candidate, attempt := scoped.execution.candidateIdentity, fmt.Sprintf("native-scoped-tcp-v1:%d", scoped.attemptID.Load())
			metadata.RecordedStallFallback = func() bool {
				return reader.RecordedTCPStallFallback(resolution, candidates, candidate, attempt)
			}
		}
	}
	original := metadata.RouteOriginalAdapter
	if metadata.RouteResolutionMode != Rule.String() || original == "" || len(chain) == 0 {
		return
	}
	actual := chain[len(chain)-1]
	if actual == "" {
		return
	}
	switch RouteResolutionKind(metadata.RouteResolutionKind) {
	case RouteResolutionConcreteRule, RouteResolutionProfileFallback:
	default:
		return
	}

	if scoped != nil {
		// The actor embeds the rule's original root for admission. The
		// returned chain belongs to the candidate this occurrence dialed.
		if scoped.execution == nil || scoped.execution.candidateRoot == nil || scoped.execution.candidateRoot.Name() != actual {
			return
		}
		if actual != original {
			metadata.RouteSource = "netpilot"
		} else if matched := metadata.RouteMatchedAdapter; matched != "" {
			metadata.RouteSource = "yaml"
			if chain[0] != matched {
				metadata.RouteSource = "netpilot"
			}
		}
		if metadata.RouteSource != "" {
			recordScopedSelectionEvidence(metadata, scoped, scopedFallback)
		}
		if metadata.RouteSource == "netpilot" {
			metadata.RouteGrantSHA256 = scoped.execution.facts.RecordSHA256
			// TLS selection bypasses the serial dial loop. Its second actor can
			// start without overlap only after the primary transport failed.
			hello := scoped.helloReceipt
			tlsFallback := hello != nil && !hello.hedged && hello.winner == hello.ids[1] &&
				hello.winner == scoped.execution.candidateIdentity
			switch {
			case scopedFallback || scoped.attemptLane == "ordered_prebusiness_fallback" || tlsFallback:
				metadata.RouteChangeReason = "fallback"
			case scoped.attemptLane == "trial_candidate":
				metadata.RouteChangeReason = "trial"
			case scoped.attemptLane == "rank_selected" && (scoped.selectionFacts.RankBasis == "target_transfer_preferred" || scoped.selectionFacts.RankBasis == "transfer_consistency_preferred"):
				metadata.RouteChangeReason = "transfer_comparison"
			}
		}
		return
	}

	winner := metadata.RoutePlanWinnerAdapter
	if winner != "" && winner != actual {
		return
	}
	if actual == original {
		metadata.RouteSource = "yaml"
		return
	}
	if winner == "" {
		winner = metadata.RoutePlanRecommendedAdapter
	}
	if metadata.RoutePlanApplied && metadata.RoutePlanGeneration > 0 && winner == actual {
		metadata.RouteSource = "netpilot"
		if metadata.RoutePlanRecommendedAdapter != actual &&
			slices.Contains(metadata.RoutePlanFailedAdapters, metadata.RoutePlanRecommendedAdapter) {
			metadata.RouteChangeReason = "fallback"
		} else if metadata.RouteTransferTrialIdentitySHA256 != "" {
			metadata.RouteChangeReason = "trial"
		}
	}
}

// The candidate set was bound to this occurrence before dialing. A returned
// proxy may be the original winner of a race. Keep exit attribution separate
// from comparison evidence and never infer timing from ordinary traffic.
func recordScopedSelectionEvidence(m *C.Metadata, actor *routeScopedProxy, fallback bool) {
	facts := actor.candidateFacts
	if len(facts) == 0 || len(facts) > 8 || actor.execution.candidateIdentity == "" {
		return
	}
	winner, original, direct := false, false, ""
	hello := actor.helloReceipt
	var pair [2]bool
	for _, candidate := range facts {
		if candidate.Identity == "" {
			return
		}
		switch candidate.Direction {
		case "direct":
			if direct != "" {
				return
			}
			direct = candidate.Identity
		case "proxy":
		default:
			return
		}
		if candidate.Identity == actor.execution.candidateIdentity {
			winner = true
		}
		if candidate.Original {
			original = true
		}
		if hello != nil {
			for i, id := range hello.ids {
				if candidate.Identity == id {
					pair[i] = true
				}
			}
		}
	}
	if !winner || !original {
		return
	}
	lane := actor.attemptLane
	if hello != nil {
		// TLS can finish before the delayed competitor starts. The normal
		// dial loop never runs in that case. Validate the same ticket, actor,
		// attempt and pair before using either a serial or a raced result.
		if actor.network != C.TCP || !pair[0] || !pair[1] || hello.ids[0] == hello.ids[1] ||
			(hello.winner != hello.ids[0] && hello.winner != hello.ids[1]) {
			return
		}
		lane = actor.selectionObservation().ActualAttemptLane
		if lane == "" {
			return
		}
	}
	// Admission facts are still needed to verify the original and the TLS
	// pair. An execution ticket can additionally report the smaller window
	// left after network family and health checks. Never re-rank for display.
	count, hasDirect := len(facts), direct != ""
	if ticket, ok := actor.selectionTicket.(interface {
		RouteSelectionEligibility() (int, bool, uint8)
	}); ok {
		n, d, family := ticket.RouteSelectionEligibility()
		if n < 1 || n > count || d && !hasDirect || !d && actor.execution.candidateIdentity == direct ||
			hello != nil && lane == "tls_hello_race" && (n < 2 || !d && (hello.ids[0] == direct || hello.ids[1] == direct)) {
			return
		}
		if !d && hasDirect && n < count && (family == 4 || family == 6) {
			m.RouteDirectMissingIPVersion = family
		}
		count, hasDirect = n, d
	}
	basis := "scoped"
	switch {
	case lane == "tcp_connect_race" && actor.network == C.TCP && count >= 2 && hasDirect && m.RoutePlanHedged:
		basis, m.RouteSelectionDetail = "ranked", "tcp_connect_race"
	case hello != nil && lane == "tls_hello_race":
		basis = "tls_race"
		m.RouteDirectRaced = direct != "" && (hello.ids[0] == direct || hello.ids[1] == direct)
		if t, ok := hello.TLSHelloWait(); ok && t > 0 && t <= 120*time.Second {
			m.RouteServerHelloUS = t.Microseconds()
		}
	case fallback || lane == "ordered_prebusiness_fallback" || lane == "trial_restore_baseline":
		basis = "fallback"
	case lane == "trial_candidate":
		basis = "exploration"
	case lane == "rank_selected":
		switch actor.selectionFacts.RankBasis {
		case "original_rule_preferred":
			basis = "original"
		case "only_eligible_path":
			basis = "only_eligible"
		case "post_hello_reply_preferred":
			reviews.tcpPostHelloPreferred.Add(1)
			basis = "ranked"
		case "interaction_history_preferred":
			reviews.tcpInteractionHistory.Add(1)
			basis = "ranked"
		case "highest_weighted_score", "preference_tie_break":
			basis = "ranked"
		case "previous_plan_hysteresis":
			basis = "stable"
		case "transfer_baseline_collecting":
			basis = "collecting"
		case "transfer_trial_ended":
			basis = "trial_ended"
		case "transfer_baseline_retained":
			basis = "transfer_retained"
		case "target_transfer_preferred", "transfer_consistency_preferred":
			basis = "transfer"
		case "fixed_path":
			basis = "fixed"
		case "short_connection_exploration", "transfer_trial_collecting":
			basis = "exploration"
		}
	}
	// A ranked primary can lose to a real fallback or TLS exchange.
	// Never attach the primary's prediction to that different decision.
	if lane == "rank_selected" && !fallback && hello == nil && count > 1 {
		if review, ok := actor.selectionTicket.(interface{ RouteSelectionReview(string) (string, uint32) }); ok {
			m.RouteSelectionDetail, m.RoutePriorDeliveryGapMS = review.RouteSelectionReview(actor.execution.candidateIdentity)
		}
	}
	m.RouteSelectionBasis = basis
	m.RouteCandidateCount = uint8(count)
	m.RouteDirectCandidate = hasDirect
	countSelectionReview(m, actor.network, actor.execution.candidateIdentity == direct)
}
