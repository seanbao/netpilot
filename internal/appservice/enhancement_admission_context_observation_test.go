package appservice

import (
	"context"
	"testing"
	"time"
)

// Strictly negative unit witnesses. No lease, ticket, actor or admission is
// created; Facts/Lease must never be consulted by the native-current helper.
type admissionContextObservationOwner struct {
	nativeCalls, facetCalls, factsCalls, leaseCalls int
	wait, value, panics                             bool
}

func (w *admissionContextObservationOwner) NativeCurrent() bool {
	w.nativeCalls++
	if w.panics {
		panic("unit negative native")
	}
	return false
}
func (w *admissionContextObservationOwner) NativeCurrentWithContextFor(ctx context.Context, _ interface{ NativeCurrent() bool }) bool {
	w.facetCalls++
	if w.panics {
		panic("unit negative contextual native")
	}
	if w.wait {
		<-ctx.Done()
	}
	return w.value
}
func (w *admissionContextObservationOwner) Lease() *RuntimeEnhancementExecutionLease {
	w.leaseCalls++
	return nil
}
func (w *admissionContextObservationOwner) Facts() RuntimeEnhancementTargetSelectionAdmissionFacts {
	w.factsCalls++
	return RuntimeEnhancementTargetSelectionAdmissionFacts{}
}

type admissionContextNonPointerValue struct {
	*admissionContextObservationOwner
}

func TestAdmissionContextObservationPreservesOriginalNegativeShortCircuits(t *testing.T) {
	for _, mode := range []string{"nil-witness", "typed-nil-witness", "nonpointer-witness", "nil-context", "cancelled-before-call", "deadline-after-true", "unknown-false-after-deadline", "unknown-false-now", "contextual-panic", "unbounded"} {
		t.Run(mode, func(t *testing.T) {
			type fact struct {
				accepted                            bool
				native, facet, facts, lease, errors int
			}
			run := func(observe bool) (fact, runtimeTicketContextObservation, time.Time) {
				parent, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
				defer cancel()
				deadline, _ := parent.Deadline()
				if mode == "cancelled-before-call" {
					cancel()
				}
				counted := &countedChainObservationContext{Context: parent}
				var ctx context.Context = counted
				if mode == "nil-context" {
					ctx = nil
				}
				if mode == "unbounded" {
					counted.Context = context.Background()
				}
				owner := &admissionContextObservationOwner{wait: mode == "deadline-after-true" || mode == "unknown-false-after-deadline", value: mode == "deadline-after-true", panics: mode == "contextual-panic"}
				var witness RuntimeEnhancementTargetSelectionAdmissionWitness = owner
				if mode == "nil-witness" {
					witness = nil
				}
				if mode == "typed-nil-witness" {
					var absent *admissionContextObservationOwner
					witness = absent
				}
				if mode == "nonpointer-witness" {
					witness = admissionContextNonPointerValue{owner}
				}
				var output runtimeTicketContextObservation
				var current bool
				if observe {
					current = selectionAdmissionCurrentWithContextObservation(ctx, witness, &output)
				} else {
					current = selectionAdmissionCurrentWithContext(ctx, witness)
				}
				return fact{current, owner.nativeCalls, owner.facetCalls, owner.factsCalls, owner.leaseCalls, counted.errors}, output, deadline
			}
			original, _, _ := run(false)
			observed, output, deadline := run(true)
			if original != observed || observed.accepted || observed.facts != 0 || observed.lease != 0 {
				t.Fatal("admission observation altered original decision/metadata/calls", mode, original, observed, output)
			}
			switch mode {
			case "nil-witness", "typed-nil-witness", "nonpointer-witness", "nil-context":
				if observed.native != 0 || observed.facet != 0 || observed.errors != 0 || output.errorCode != "" || !output.observedAt.IsZero() {
					t.Fatal("missing/invalid witness or context acquired an observation", mode, observed, output)
				}
			case "cancelled-before-call":
				if output.errorCode != "cancelled" || output.deadlineKnown || !output.observedAt.IsZero() || observed.facet != 0 || observed.errors != 1 {
					t.Fatal("cancelled entry was relabelled as deadline", observed, output)
				}
			case "deadline-after-true":
				if output.errorCode != "deadline_exceeded" || !output.deadlineKnown || output.deadline != deadline || output.observedAt.Before(deadline) || observed.facet != 1 || observed.errors != 2 {
					t.Fatal("original successful delegate's second Err was not retained", observed, output)
				}
			case "unknown-false-after-deadline", "unknown-false-now", "contextual-panic":
				if output.errorCode != "" || output.deadlineKnown || !output.observedAt.IsZero() || observed.facet != 1 || observed.errors != 1 {
					t.Fatal("false/panic delegate acquired a post-hoc deadline", mode, observed, output)
				}
			case "unbounded":
				if output.errorCode != "" || observed.native != 1 || observed.facet != 0 || observed.errors != 1 {
					t.Fatal("unbounded witness entered contextual observer", observed, output)
				}
			}
		})
	}
}
