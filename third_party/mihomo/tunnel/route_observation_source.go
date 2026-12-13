package tunnel

import (
	"fmt"
	"slices"

	C "github.com/metacubex/mihomo/constant"
)

// The outermost adapter in the returned chain is the rule's effective exit.
// For a scoped actor inside the same group, compare the real leaf with the
// leaf observed during the original rule match.
func recordObservedRouteSource(metadata *C.Metadata, chain C.Chain, scoped *routeScopedProxy, scopedFallback bool) {
	metadata.RouteSource, metadata.RouteChangeReason, metadata.RouteGrantSHA256 = "", "", ""
	metadata.RecordedStallFallback = nil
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
