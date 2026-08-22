package mihomo

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
)

// Optional test-only tracing calls the original selector exactly once and
// observes its actual return. It never checks Current again, recaptures,
// reserves, changes the returned selection, or retries the business request.
func scopedTransferTraceOriginalSelection(t *testing.T) {
	t.Helper()
	if os.Getenv("NETPILOT_SCOPED_SELECTION_TRACE") != "1" {
		return
	}
	type sample struct {
		index                      uint32
		reason, stage              string
		scoped                     bool
		elapsed                    time.Duration
		startedUnixNS, endedUnixNS int64
	}
	var count atomic.Uint32
	var samples [32]atomic.Pointer[sample]
	var lastDecline atomic.Pointer[sample]
	var appliedCount atomic.Uint32
	var applied [32]atomic.Pointer[tunnel.RouteSelectionDiagnosticResult]
	var lastAppliedDecline atomic.Pointer[tunnel.RouteSelectionDiagnosticResult]
	var currentCount atomic.Uint32
	var currentReads [32]atomic.Pointer[RuntimeEnhancementTransferCurrentDiagnostic]
	restoreCurrent := SetRuntimeEnhancementTransferCurrentDiagnosticObserver(func(value RuntimeEnhancementTransferCurrentDiagnostic) {
		index := currentCount.Add(1) - 1
		currentReads[index%uint32(len(currentReads))].Store(&value)
	})
	restoreApplied := tunnel.SetRouteSelectionDiagnosticObserver(func(value tunnel.RouteSelectionDiagnosticResult) {
		index := appliedCount.Add(1) - 1
		applied[index%uint32(len(applied))].Store(&value)
		if !value.MetadataScoped {
			lastAppliedDecline.Store(&value)
		}
	})
	previousLevel := log.Level()
	if os.Getenv("NETPILOT_SCOPED_SELECTION_DEBUG") != "0" {
		// The existing native diagnostic records the real apply return after
		// this wrapper exits. It distinguishes selector rejection from an
		// admitted selection later declined by apply without calling Current
		// or apply a second time.
		log.SetLevel(log.DEBUG)
	}
	tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		start := time.Now()
		selected := selectInstalledRoutePlan(r)
		ended := time.Now()
		index := count.Add(1) - 1
		row := sample{index: index, reason: selected.DiagnosticReason, stage: selected.DiagnosticStage, scoped: selected.ScopedExecution != nil,
			elapsed: ended.Sub(start), startedUnixNS: start.UnixNano(), endedUnixNS: ended.UnixNano()}
		samples[index%uint32(len(samples))].Store(&row)
		if !row.scoped {
			lastDecline.Store(&row)
		}
		return selected
	})
	t.Cleanup(func() {
		restoreCurrent()
		restoreApplied()
		tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
		log.SetLevel(previousLevel)
		for i := range samples {
			if row := samples[i].Load(); row != nil {
				t.Logf("original selector trace[%d]: reason=%s stage=%s scoped=%t elapsed=%s started_unix_ns=%d ended_unix_ns=%d", row.index, row.reason, row.stage, row.scoped, row.elapsed, row.startedUnixNS, row.endedUnixNS)
			}
		}
		if row := lastDecline.Load(); row != nil {
			t.Logf("original selector last decline[%d]: reason=%s stage=%s elapsed=%s", row.index, row.reason, row.stage, row.elapsed)
		}
		for index := range applied {
			if row := applied[index].Load(); row != nil {
				t.Logf("actual selection apply[%d]: selector_scoped=%t metadata_scoped=%t original_retained=%t reason=%s plan_reason=%s plan_stage=%s apply_stage=%s outcome_stage=%s error_code=%s guard_current_known=%t guard_current=%t rule=%s ordinal=%d network=%s port=%d source=%+v started_unix_ns=%d finished_unix_ns=%d", index,
					row.SelectorScoped, row.MetadataScoped, row.OriginalRetained, row.Reason, row.PlanReason, row.PlanStage, row.ApplyStage, row.OutcomeStage, row.ErrorCode, row.GuardCurrentKnown, row.GuardCurrent, row.RuleFingerprint, row.RuleIndex,
					row.Network, row.DestinationPort, row.Source, row.StartedUnixNS, row.FinishedUnixNS)
			}
		}
		if row := lastAppliedDecline.Load(); row != nil {
			t.Logf("actual selection apply last decline: selector_scoped=%t metadata_scoped=%t reason=%s plan_reason=%s plan_stage=%s apply_stage=%s outcome_stage=%s error_code=%s guard_current_known=%t guard_current=%t started_unix_ns=%d finished_unix_ns=%d", row.SelectorScoped, row.MetadataScoped, row.Reason, row.PlanReason, row.PlanStage, row.ApplyStage, row.OutcomeStage, row.ErrorCode, row.GuardCurrentKnown, row.GuardCurrent, row.StartedUnixNS, row.FinishedUnixNS)
		}
		for index := range currentReads {
			if row := currentReads[index].Load(); row != nil {
				t.Logf("original current-read[%d]: stage=%s source_phase=%s source_guard=%s checked=%t known=%t current=%t operations_checked=%t operations_acquired=%t state_checked=%t state_acquired=%t parent_ctx_checked=%t parent_ctx_error=%s ctx_phase=%s ctx_checked=%t ctx_error=%s branch=%d network=%s branch_error=%s matches=%d trial_meta_checked=%t budget_lock_checked=%t budget_lock_acquired=%t account_checked=%t account_found=%t account_identity_checked=%t account_matches=%t profile=%s record=%s record_sha=%s scope_sha=%s catalog_sha=%s owner=%s network_id=%s dns_id=%s trial_sha=%s ordinal=%d", index,
					row.Stage, row.SourcePhase, row.SourceGuard, row.SourceChecked, row.SourceKnown, row.SourceCurrent, row.OperationsChecked, row.OperationsAcquired, row.StateChecked, row.StateAcquired,
					row.ParentContextChecked, row.ParentContextErrorKind, row.ContextPhase, row.ContextChecked, row.ContextErrorKind, row.BranchIndex, row.BranchNetwork, row.BranchErrorKind, row.SessionMatches,
					row.TrialMetadataChecked, row.BudgetLockChecked, row.BudgetLockAcquired, row.AccountChecked, row.AccountFound, row.AccountIdentityChecked, row.AccountMatches,
					row.ProfileID, row.RecordID, row.RecordSHA256, row.ScopeSHA256, row.CatalogIdentitySHA256, row.OwnerEpoch, row.NetworkContextID, row.DNSContextID, row.TrialIdentitySHA256, row.BindingOrdinal)
			}
		}
	})
}
