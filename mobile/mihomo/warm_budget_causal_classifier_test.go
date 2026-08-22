package mihomo

import (
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
)

// Captured from the one actual selector invocation before its original apply.
// This is test-local observation, never source authority or a new occurrence.
type warmBudgetOriginalOccurrence struct {
	deadline                 time.Time
	deadlineKnown            bool
	source                   ruleauthority.Source
	ruleFingerprint, network string
	ruleIndex                uint32
	destinationPort          uint16
	sourcePort               uint16
}

func warmBudgetHasMonotonic(at time.Time) bool {
	return !at.IsZero() && at != at.Round(0)
}

// Classify only an already-refused actual apply in four long-contention race
// cells. This does not change execution, issue permission, repeat a business
// request, or infer cause from elapsed time or a post-return context check.
func confirmedOriginalNativeBudgetExpiry(race bool, boundary, lockName string, hold time.Duration, withdrawn string, original warmBudgetOriginalOccurrence, result tunnel.RouteSelectionDiagnosticResult) bool {
	if !race || withdrawn != "" || hold != 30*time.Millisecond ||
		(boundary != "initial" && boundary != "apply") || (lockName != "operations" && lockName != "state") {
		return false
	}
	if !original.deadlineKnown || !warmBudgetHasMonotonic(original.deadline) || original.ruleFingerprint == "" ||
		original.source.NativeEpoch == 0 || original.source.RuleRevision == "" || original.source.ProxyRevision == "" ||
		original.network != "tcp" || original.destinationPort == 0 || original.sourcePort == 0 {
		return false
	}
	if result.EventKind != "selection_return" || result.OutcomeStage != "" || result.Reason != "scoped_selection_declined" ||
		!result.SelectorScoped || !result.OriginalRetained || result.MetadataScoped ||
		result.Source != original.source || result.RuleFingerprint != original.ruleFingerprint || result.RuleIndex != original.ruleIndex ||
		result.Network != original.network || result.DestinationPort != original.destinationPort || result.SourcePort != original.sourcePort {
		return false
	}
	// Any successful-admission residue contradicts an unadmitted refusal.
	if result.AdmissionTimingKnown || result.AdmissionWithinDeadline || result.AdmissionUnixNS != 0 ||
		result.ValidationDeadlineUnixNS != 0 || result.AdmissionElapsedNS != 0 || result.ValidationRemainingNS != 0 {
		return false
	}
	type observation struct {
		errorCode        string
		known            bool
		deadline, at     time.Time
		deadlineNS, atNS int64
	}
	native := observation{result.ApplyNativeContextError, result.ApplyNativeDeadlineKnown, result.ApplyNativeDeadline, result.ApplyNativeObservedAt, result.ApplyNativeDeadlineUnixNS, result.ApplyNativeObservedUnixNS}
	ticket := observation{result.ApplyTicketContextError, result.ApplyTicketDeadlineKnown, result.ApplyTicketDeadline, result.ApplyTicketObservedAt, result.ApplyTicketDeadlineUnixNS, result.ApplyTicketObservedUnixNS}
	collection := observation{result.ApplyCollectionContextError, result.ApplyCollectionDeadlineKnown, result.ApplyCollectionDeadline, result.ApplyCollectionObservedAt, result.ApplyCollectionDeadlineUnixNS, result.ApplyCollectionObservedUnixNS}
	has := func(o observation) bool {
		return o.errorCode != "" || o.known || !o.deadline.IsZero() || !o.at.IsZero() || o.deadlineNS != 0 || o.atNS != 0
	}
	hasNative := has(native) || result.ApplyNativeRefusalPoint != ""
	hasTicket := has(ticket)
	hasCollection := has(collection) || result.ApplyCollectionContextPoint != ""
	count := 0
	for _, present := range []bool{hasNative, hasTicket, hasCollection} {
		if present {
			count++
		}
	}
	// Other or partially stale observations cannot borrow this predicate's time.
	if count != 1 || result.ApplyGuardLeaseStage != "" {
		return false
	}
	actorStage := func(suffix string) bool {
		return result.ApplyStage == "scoped_apply_primary_"+suffix || result.ApplyStage == "scoped_apply_sequence_"+suffix || result.ApplyStage == "scoped_apply_trial_"+suffix
	}
	chosen := observation{}
	switch {
	case hasNative:
		if result.ApplyGuardPermitStage != "" || result.ApplyGuardTicketStage != "" || result.ApplyStage != "unspecified" {
			return false
		}
		switch result.ApplyNativeRefusalPoint {
		case "before_actor_guards":
			if result.ApplyGuardKnown || result.ApplyGuardStage != "" || native.errorCode != "deadline_exceeded" {
				return false
			}
		case "before_consume", "final_admission_context":
			if !result.ApplyGuardKnown || result.ApplyGuardStage != "accepted" || native.errorCode != "deadline_exceeded" {
				return false
			}
		case "final_admission_clock":
			if !result.ApplyGuardKnown || result.ApplyGuardStage != "accepted" || native.errorCode != "deadline_reached" {
				return false
			}
		case "proxy_final_context":
			if !result.ApplyGuardKnown || result.ApplyGuardStage != "proxy_context_final" || native.errorCode != "deadline_exceeded" {
				return false
			}
		default:
			return false
		}
		chosen = native
	case hasTicket:
		if !result.ApplyGuardKnown || result.ApplyGuardStage != "proxy_ticket" || result.ApplyGuardPermitStage != "" || !actorStage("ticket") || ticket.errorCode != "deadline_exceeded" {
			return false
		}
		switch result.ApplyGuardTicketStage {
		case "ticket_original_parent_context", "ticket_context_input", "ticket_admission_current", "ticket_capture_current", "ticket_after_context_view_or_comparison", "ticket_final_context":
		default:
			return false
		}
		chosen = ticket
	case hasCollection:
		if !result.ApplyGuardKnown || (result.ApplyGuardStage != "execution_permit_initial" && result.ApplyGuardStage != "execution_permit_final") ||
			result.ApplyGuardTicketStage != "" || !actorStage("execution") || collection.errorCode != "deadline_exceeded" {
			return false
		}
		expected := ""
		switch result.ApplyCollectionContextPoint {
		case "parent", "validator_error":
			expected = "scoped_cohort_current_validator_context"
		case "lease_loop":
			expected = "scoped_cohort_current_lease_context"
		case "final":
			expected = "scoped_cohort_current_final_context"
		default:
			return false
		}
		if result.ApplyGuardPermitStage != expected {
			return false
		}
		chosen = collection
	}
	// Exact time.Time equality includes location and the original monotonic
	// reading. Wall-only equality, an earlier Core25ms child, and a different
	// occurrence's deadline are insufficient even if Unix values coincide.
	return chosen.known && warmBudgetHasMonotonic(chosen.deadline) && warmBudgetHasMonotonic(chosen.at) &&
		chosen.deadline == original.deadline && !chosen.at.Before(chosen.deadline) &&
		chosen.deadlineNS == chosen.deadline.UnixNano() && chosen.atNS == chosen.at.UnixNano()
}
