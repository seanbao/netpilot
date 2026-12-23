package tunnel

import (
	"strings"
	"testing"
	"time"
)

func TestRouteSelectionPrepareFailureDiagnosticProjectionIsClosed(t *testing.T) {
	labels := []string{
		"context_missing", "context_done", "learner_current", "admission_current", "key_invalid", "lease_current",
		"candidate_chain_count", "original_candidate_missing", "chain_capture", "chain_candidate_missing", "chain_candidate_duplicate",
		"rank_prepare", "target_match_key", "comparison_view_missing", "comparison_transfer_missing", "comparison_fence_missing",
		"comparison_write_current", "comparison_changed", "store_busy", "store_prune", "store_capacity", "rank",
		"post_rank_context_done", "post_rank_admission_current", "post_rank_lease_current", "rank_expired", "setup_window", "ticket_current",
		"publish_store_busy", "publish_store_prune", "publish_store_capacity",
	}
	var result RouteSelectionDiagnosticResult
	observer := &routeSelectionDiagnosticObserver{observe: func(row RouteSelectionDiagnosticResult) { result = row }}
	for _, label := range labels {
		stage := "scoped_target_prepare_" + label
		observer.publish(nil, RouteResolution{Network: "tcp"}, RouteResolutionSelection{DiagnosticReason: stage, DiagnosticStage: stage}, "scoped_selection_declined", nil, nil, time.Now())
		if result.PlanReason != stage || result.PlanStage != stage || result.SelectorScoped || result.MetadataScoped || !result.OriginalRetained {
			t.Fatal("closed original prepare decision altered passive result", label, result)
		}
	}
	for _, raw := range []string{"scoped_target_prepare_accepted", "scoped_target_prepare_store_busy/private-password", "scoped_target_prepare_context_done\nprivate", "https://user:secret@example.test/"} {
		observer.publish(nil, RouteResolution{}, RouteResolutionSelection{DiagnosticReason: raw, DiagnosticStage: raw}, raw, nil, nil, time.Now())
		if result.Reason != "unspecified" || result.PlanReason != "unspecified" || result.PlanStage != "unspecified" || strings.Contains(result.PlanStage, "private") {
			t.Fatal("untrusted/success prepare stage escaped native closed projection", result)
		}
	}
}
