package mihomo

import (
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
)

// These values are detached synthetic predicate fixtures. They do not enter
// an actual warm scenario, create an actor/lease, or claim source permission.
func warmBudgetClassifierFixture() (warmBudgetOriginalOccurrence, tunnel.RouteSelectionDiagnosticResult) {
	deadline := time.Now().Add(50 * time.Millisecond)
	original := warmBudgetOriginalOccurrence{deadline: deadline, deadlineKnown: true, source: ruleauthority.Source{NativeEpoch: 1, RuleRevision: "synthetic-rule-source", ProxyRevision: "synthetic-proxy-source"}, ruleFingerprint: "synthetic-predicate-rule", ruleIndex: 1, network: "tcp", destinationPort: 80, sourcePort: 32101}
	result := tunnel.RouteSelectionDiagnosticResult{
		EventKind: "selection_return", Reason: "scoped_selection_declined", SelectorScoped: true, OriginalRetained: true,
		Source: original.source, RuleFingerprint: original.ruleFingerprint, RuleIndex: original.ruleIndex, Network: original.network,
		DestinationPort: original.destinationPort, SourcePort: original.sourcePort,
		ApplyStage: "scoped_apply_sequence_ticket", ApplyGuardKnown: true, ApplyGuardStage: "proxy_ticket", ApplyGuardTicketStage: "ticket_final_context",
		ApplyTicketContextError: "deadline_exceeded", ApplyTicketDeadlineKnown: true,
		ApplyTicketDeadline: deadline, ApplyTicketObservedAt: deadline.Add(time.Nanosecond),
		ApplyTicketDeadlineUnixNS: deadline.UnixNano(), ApplyTicketObservedUnixNS: deadline.Add(time.Nanosecond).UnixNano(),
	}
	return original, result
}

func TestWarmBudgetClassifierRejectsAmbiguousOrDifferentContext(t *testing.T) {
	original, baseline := warmBudgetClassifierFixture()
	classify := func(o warmBudgetOriginalOccurrence, x tunnel.RouteSelectionDiagnosticResult) bool {
		return confirmedOriginalNativeBudgetExpiry(true, "initial", "operations", 30*time.Millisecond, "", o, x)
	}
	if !classify(original, baseline) {
		t.Fatal("exact synthetic original-deadline predicate was not recognized")
	}
	changes := []struct {
		name   string
		change func(*tunnel.RouteSelectionDiagnosticResult)
	}{
		{"unknown nested false", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketContextError = "" }},
		{"cancelled", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketContextError = "cancelled" }},
		{"other error", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketContextError = "context_error" }},
		{"Core earlier deadline", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyTicketDeadline = original.deadline.Add(-15 * time.Millisecond)
			x.ApplyTicketDeadlineUnixNS = x.ApplyTicketDeadline.UnixNano()
		}},
		{"Core earlier deadline with aliased Unix scalar", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyTicketDeadline = original.deadline.Add(-15 * time.Millisecond)
		}},
		{"wall-only deadline alias", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketDeadline = original.deadline.Round(0) }},
		{"wall-only observation", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyTicketObservedAt = x.ApplyTicketObservedAt.Round(0)
		}},
		{"same wall instant different location identity", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyTicketDeadline = original.deadline.In(time.FixedZone("synthetic-location", 0))
		}},
		{"before original deadline", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyTicketObservedAt = original.deadline.Add(-time.Nanosecond)
			x.ApplyTicketObservedUnixNS = x.ApplyTicketObservedAt.UnixNano()
		}},
		{"deadline unknown", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketDeadlineKnown = false }},
		{"zero deadline", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketDeadline = time.Time{} }},
		{"zero observation", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketObservedAt = time.Time{} }},
		{"another occurrence", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyTicketDeadline = original.deadline.Add(time.Nanosecond)
			x.ApplyTicketDeadlineUnixNS = x.ApplyTicketDeadline.UnixNano()
		}},
		{"stale deadline scalar", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketDeadlineUnixNS++ }},
		{"stale observation scalar", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyTicketObservedUnixNS++ }},
		{"successful admission known", func(x *tunnel.RouteSelectionDiagnosticResult) { x.AdmissionTimingKnown = true }},
		{"successful admission within", func(x *tunnel.RouteSelectionDiagnosticResult) { x.AdmissionWithinDeadline = true }},
		{"stale admission timestamp", func(x *tunnel.RouteSelectionDiagnosticResult) { x.AdmissionUnixNS = 1 }},
		{"stale validation deadline", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ValidationDeadlineUnixNS = 1 }},
		{"stale admission elapsed", func(x *tunnel.RouteSelectionDiagnosticResult) { x.AdmissionElapsedNS = 1 }},
		{"stale validation remaining", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ValidationRemainingNS = 1 }},
		{"not original retained", func(x *tunnel.RouteSelectionDiagnosticResult) { x.OriginalRetained = false }},
		{"not selected scoped", func(x *tunnel.RouteSelectionDiagnosticResult) { x.SelectorScoped = false }},
		{"metadata scoped", func(x *tunnel.RouteSelectionDiagnosticResult) { x.MetadataScoped = true }},
		{"different event", func(x *tunnel.RouteSelectionDiagnosticResult) { x.EventKind = "scoped_dial_return" }},
		{"stale outcome stage", func(x *tunnel.RouteSelectionDiagnosticResult) { x.OutcomeStage = "transport_closed" }},
		{"different reason", func(x *tunnel.RouteSelectionDiagnosticResult) { x.Reason = "scoped_selection_applied" }},
		{"another source epoch", func(x *tunnel.RouteSelectionDiagnosticResult) { x.Source.NativeEpoch++ }},
		{"another rule publication", func(x *tunnel.RouteSelectionDiagnosticResult) { x.Source.RuleRevision += "-other" }},
		{"another proxy publication", func(x *tunnel.RouteSelectionDiagnosticResult) { x.Source.ProxyRevision += "-other" }},
		{"another rule", func(x *tunnel.RouteSelectionDiagnosticResult) { x.RuleFingerprint += "-other" }},
		{"another index", func(x *tunnel.RouteSelectionDiagnosticResult) { x.RuleIndex++ }},
		{"another network", func(x *tunnel.RouteSelectionDiagnosticResult) { x.Network = "udp" }},
		{"another destination", func(x *tunnel.RouteSelectionDiagnosticResult) { x.DestinationPort++ }},
		{"another original ingress", func(x *tunnel.RouteSelectionDiagnosticResult) { x.SourcePort++ }},
		{"guard unknown", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyGuardKnown = false }},
		{"different rejecting guard", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyGuardStage = "accepted" }},
		{"different outer apply guard", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyStage = "scoped_apply_sequence_execution" }},
		{"outer already applied", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyStage = "scoped_apply_applied" }},
		{"unknown outer guard", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyStage = "unspecified" }},
		{"stale permit rejection", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyGuardPermitStage = "scoped_current_lease_declined"
		}},
		{"stale lease rejection", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyGuardLeaseStage = "lease_retired" }},
		{"unknown ticket branch", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyGuardTicketStage = "ticket_lease_current" }},
		{"earlier source mismatch", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyGuardTicketStage = "ticket_admission_facts" }},
		{"earlier ticket expiry", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyGuardTicketStage = "ticket_initial_window_or_view"
		}},
		{"earlier comparison unknown", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyGuardTicketStage = "ticket_comparison_current" }},
		{"contradictory Native cancellation", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyNativeContextError = "cancelled"
			x.ApplyNativeRefusalPoint = "before_consume"
		}},
		{"partial stale Native point", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyNativeRefusalPoint = "final_admission_clock" }},
		{"partial stale Native scalar", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyNativeObservedUnixNS = original.deadline.UnixNano()
		}},
		{"partial stale Collection point", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyCollectionContextPoint = "final" }},
		{"partial stale Collection deadline", func(x *tunnel.RouteSelectionDiagnosticResult) { x.ApplyCollectionDeadline = original.deadline }},
		{"partial stale Collection scalar", func(x *tunnel.RouteSelectionDiagnosticResult) {
			x.ApplyCollectionObservedUnixNS = original.deadline.UnixNano()
		}},
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			changed := baseline
			tc.change(&changed)
			if classify(original, changed) {
				t.Fatal("an ambiguous, stale or different refusing predicate acquired original-budget classification")
			}
		})
	}
	for _, tc := range []struct {
		name   string
		change func(*warmBudgetOriginalOccurrence)
	}{
		{"wall-only original", func(o *warmBudgetOriginalOccurrence) { o.deadline = o.deadline.Round(0) }},
		{"original unknown", func(o *warmBudgetOriginalOccurrence) { o.deadlineKnown = false }},
		{"different original", func(o *warmBudgetOriginalOccurrence) { o.deadline = o.deadline.Add(time.Nanosecond) }},
		{"original source unknown", func(o *warmBudgetOriginalOccurrence) { o.source = ruleauthority.Source{} }},
		{"original rule publication unknown", func(o *warmBudgetOriginalOccurrence) { o.source.RuleRevision = "" }},
		{"original proxy publication unknown", func(o *warmBudgetOriginalOccurrence) { o.source.ProxyRevision = "" }},
		{"original rule unknown", func(o *warmBudgetOriginalOccurrence) { o.ruleFingerprint = "" }},
		{"original port unknown", func(o *warmBudgetOriginalOccurrence) { o.sourcePort = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := original
			tc.change(&changed)
			if classify(changed, baseline) {
				t.Fatal("missing or different original occurrence identity was accepted")
			}
		})
	}
}

func TestWarmBudgetClassifierScopeKeepsOrdinaryAndShortRacePositivesUnconditional(t *testing.T) {
	original, baseline := warmBudgetClassifierFixture()
	eligible := 0
	for _, boundary := range []string{"initial", "apply"} {
		for _, lock := range []string{"operations", "state"} {
			if !confirmedOriginalNativeBudgetExpiry(true, boundary, lock, 30*time.Millisecond, "", original, baseline) {
				t.Fatal("one of the four eligible cells missing", boundary, lock)
			}
			eligible++
		}
	}
	if eligible != 4 {
		t.Fatal("eligible long-contention scope changed", eligible)
	}
	for _, tc := range []struct {
		race           bool
		boundary, lock string
		hold           time.Duration
		withdrawn      string
	}{
		{false, "initial", "operations", 30 * time.Millisecond, ""},
		{false, "apply", "state", 30 * time.Millisecond, ""},
		{true, "initial", "operations", 2 * time.Millisecond, ""},
		{true, "apply", "state", 2 * time.Millisecond, ""},
		{true, "combined", "operations", 2 * time.Millisecond, ""},
		{true, "qualified", "state", 2 * time.Millisecond, ""},
		{true, "combined", "operations", 20 * time.Millisecond, ""},
		{true, "initial", "operations", 65 * time.Millisecond, ""},
		{true, "apply", "state", 65 * time.Millisecond, ""},
		{true, "initial", "unknown", 30 * time.Millisecond, ""},
		{true, "initial", "operations", 30 * time.Millisecond, "source"},
		{true, "initial", "operations", 30 * time.Millisecond, "permission"},
		{true, "initial", "operations", 30 * time.Millisecond, "cancelled_selector_context"},
		{true, "initial", "operations", 30 * time.Millisecond, "caller_cancel_after_selector"},
	} {
		if confirmedOriginalNativeBudgetExpiry(tc.race, tc.boundary, tc.lock, tc.hold, tc.withdrawn, original, baseline) {
			t.Fatal("classifier weakened an unconditional positive or original negative", tc)
		}
	}
}

func TestWarmBudgetClassifierBindsEachSynchronousRefusingGuard(t *testing.T) {
	original, baseline := warmBudgetClassifierFixture()
	for _, point := range []string{"ticket_original_parent_context", "ticket_context_input", "ticket_admission_current", "ticket_capture_current", "ticket_after_context_view_or_comparison", "ticket_final_context"} {
		t.Run(point, func(t *testing.T) {
			result := baseline
			result.ApplyGuardTicketStage = point
			if !confirmedOriginalNativeBudgetExpiry(true, "apply", "state", 30*time.Millisecond, "", original, result) {
				t.Fatal("exact matching synthetic Ticket refusal was not recognized")
			}
			result.ApplyTicketContextError = ""
			result.ApplyTicketDeadlineKnown = false
			result.ApplyTicketDeadline, result.ApplyTicketObservedAt = time.Time{}, time.Time{}
			result.ApplyTicketDeadlineUnixNS, result.ApplyTicketObservedUnixNS = 0, 0
			if confirmedOriginalNativeBudgetExpiry(true, "apply", "state", 30*time.Millisecond, "", original, result) {
				t.Fatal("UNKNOWN inner false became expiry merely because its branch name was eligible")
			}
		})
	}
	clearTicket := func(x *tunnel.RouteSelectionDiagnosticResult) {
		x.ApplyGuardTicketStage, x.ApplyTicketContextError = "", ""
		x.ApplyTicketDeadlineKnown = false
		x.ApplyTicketDeadline, x.ApplyTicketObservedAt = time.Time{}, time.Time{}
		x.ApplyTicketDeadlineUnixNS, x.ApplyTicketObservedUnixNS = 0, 0
	}
	for _, point := range []string{"before_actor_guards", "before_consume", "final_admission_context", "final_admission_clock", "proxy_final_context"} {
		t.Run(point, func(t *testing.T) {
			result := baseline
			clearTicket(&result)
			result.ApplyStage, result.ApplyGuardStage = "unspecified", "accepted"
			result.ApplyNativeRefusalPoint, result.ApplyNativeContextError = point, "deadline_exceeded"
			result.ApplyNativeDeadlineKnown = true
			result.ApplyNativeDeadline, result.ApplyNativeObservedAt = original.deadline, original.deadline.Add(time.Nanosecond)
			result.ApplyNativeDeadlineUnixNS, result.ApplyNativeObservedUnixNS = original.deadline.UnixNano(), result.ApplyNativeObservedAt.UnixNano()
			if point == "before_actor_guards" {
				result.ApplyGuardKnown, result.ApplyGuardStage = false, ""
			} else if point == "final_admission_clock" {
				result.ApplyNativeContextError = "deadline_reached"
			} else if point == "proxy_final_context" {
				result.ApplyGuardStage = "proxy_context_final"
			}
			if !confirmedOriginalNativeBudgetExpiry(true, "apply", "operations", 30*time.Millisecond, "", original, result) {
				t.Fatal("exact matching synthetic Native refusal was not recognized")
			}
			result.ApplyGuardStage = "proxy_ticket"
			if confirmedOriginalNativeBudgetExpiry(true, "apply", "operations", 30*time.Millisecond, "", original, result) {
				t.Fatal("Native timestamps overrode a different actual failed guard")
			}
		})
	}
	for _, point := range []string{"parent", "validator_error", "lease_loop", "final"} {
		for _, guard := range []string{"execution_permit_initial", "execution_permit_final"} {
			t.Run(point+"/"+guard, func(t *testing.T) {
				result := baseline
				clearTicket(&result)
				result.ApplyStage, result.ApplyGuardStage = "scoped_apply_primary_execution", guard
				result.ApplyGuardPermitStage = "scoped_cohort_current_validator_context"
				if point == "lease_loop" {
					result.ApplyGuardPermitStage = "scoped_cohort_current_lease_context"
				} else if point == "final" {
					result.ApplyGuardPermitStage = "scoped_cohort_current_final_context"
				}
				result.ApplyCollectionContextPoint, result.ApplyCollectionContextError = point, "deadline_exceeded"
				result.ApplyCollectionDeadlineKnown = true
				result.ApplyCollectionDeadline, result.ApplyCollectionObservedAt = original.deadline, original.deadline.Add(time.Nanosecond)
				result.ApplyCollectionDeadlineUnixNS, result.ApplyCollectionObservedUnixNS = original.deadline.UnixNano(), result.ApplyCollectionObservedAt.UnixNano()
				if !confirmedOriginalNativeBudgetExpiry(true, "initial", "state", 30*time.Millisecond, "", original, result) {
					t.Fatal("exact matching synthetic Collection refusal was not recognized")
				}
				result.ApplyGuardPermitStage = "scoped_current_lease_declined"
				if confirmedOriginalNativeBudgetExpiry(true, "initial", "state", 30*time.Millisecond, "", original, result) {
					t.Fatal("Collection timestamps overrode a different actual failed permit predicate")
				}
			})
		}
	}
}
