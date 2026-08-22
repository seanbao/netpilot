package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// Existing issued Core cohort and trusted unit reader; no network/device proof.
func TestCollectionContextObservationPreservesOriginalGuardsAndIdentifiesExactContext(t *testing.T) {
	type fact struct {
		current, retired, leaseRetired, recovered bool
		reason                                    string
		clockCalls                                int
		sourceCalls                               int64
	}
	for _, mode := range []string{"ready", "parent-cancelled", "parent-deadline", "lease-loop-cancelled", "lease-loop-deadline", "validator-cancelled", "validator-deadline", "final-cancelled", "final-deadline", "validator-transient"} {
		t.Run(mode, func(t *testing.T) {
			run := func(observe bool) (fact, runtimeCollectionContextObservation, time.Time, time.Time) {
				cohort, reader, now := enhancementCollectionDiagnosticFixture(t)
				parent, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
				defer cancel()
				if mode == "parent-deadline" {
					cancel()
					var pastCancel context.CancelFunc
					parent, pastCancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
					defer pastCancel()
				}
				if mode == "parent-cancelled" {
					cancel()
				}
				parentDeadline, _ := parent.Deadline()
				originalClock := cohort.private.clock
				clockCalls := 0
				sourceDeadline := time.Time{}
				cohort.private.clock = func() time.Time {
					clockCalls++
					if (mode == "lease-loop-cancelled" && clockCalls == 1) || (mode == "final-cancelled" && clockCalls == 2) {
						cancel()
					}
					if (mode == "lease-loop-deadline" && clockCalls == 1) || (mode == "final-deadline" && clockCalls == 2) {
						<-parent.Done()
					}
					return now
				}
				reader.onSource = func(ctx context.Context) {
					deadline, _ := ctx.Deadline()
					sourceDeadline = deadline
					if mode == "validator-cancelled" {
						cancel()
						<-ctx.Done()
					}
					if mode == "validator-deadline" {
						<-ctx.Done()
					}
				}
				if mode == "validator-transient" {
					reader.sourceErr = context.DeadlineExceeded
				}
				calls := reader.sourceCalls.Load()
				var current bool
				var reason string
				var observation runtimeCollectionContextObservation
				if observe {
					current, reason, observation.point, observation.context.errorCode, observation.context.deadlineKnown, observation.context.deadline, observation.context.observedAt = cohort.CurrentWithContextAndObservation(parent)
				} else {
					current, reason = cohort.CurrentWithContext(parent)
				}
				out := fact{current: current, retired: cohort.private.retired.Load(), leaseRetired: cohort.private.leases[0].private.retired.Load(), reason: reason, clockCalls: clockCalls, sourceCalls: int64(reader.sourceCalls.Load() - calls)}
				reader.onSource = nil
				reader.sourceErr = nil
				cohort.private.clock = originalClock
				out.recovered = cohort.Current()
				return out, observation, parentDeadline, sourceDeadline
			}
			original, _, _, _ := run(false)
			actual, observation, parentDeadline, sourceDeadline := run(true)
			if !reflect.DeepEqual(original, actual) {
				t.Fatal("observing collection context changed original guards/calls/retirement", mode, original, actual, observation)
			}
			if actual.retired || actual.leaseRetired || !actual.recovered {
				t.Fatal("context observation consumed current authority", mode, actual)
			}
			expectedPoint := ""
			switch mode {
			case "parent-cancelled", "parent-deadline":
				expectedPoint = "parent"
			case "lease-loop-cancelled", "lease-loop-deadline":
				expectedPoint = "lease_loop"
			case "validator-cancelled", "validator-deadline":
				expectedPoint = "validator_error"
			case "final-cancelled", "final-deadline":
				expectedPoint = "final"
			}
			if observation.point != expectedPoint {
				t.Fatal("wrong exact original Err branch", mode, observation)
			}
			if mode == "ready" || mode == "validator-transient" {
				if observation.context.errorCode != "" || observation.context.deadlineKnown || !observation.context.deadline.IsZero() || !observation.context.observedAt.IsZero() {
					t.Fatal("unknown nested false/success manufactured context evidence", mode, observation)
				}
				if actual.current != (mode == "ready") {
					t.Fatal("ready/transient return changed", mode, actual)
				}
			} else {
				if actual.current {
					t.Fatal("expired/cancelled context admitted", mode, actual)
				}
				deadlineMode := mode == "parent-deadline" || mode == "lease-loop-deadline" || mode == "validator-deadline" || mode == "final-deadline"
				if !deadlineMode {
					if observation.context.errorCode != "cancelled" || observation.context.deadlineKnown || !observation.context.observedAt.IsZero() {
						t.Fatal("caller cancellation mislabeled as expiry", mode, observation)
					}
				} else {
					if observation.context.errorCode != "deadline_exceeded" || !observation.context.deadlineKnown || observation.context.observedAt.Before(observation.context.deadline) {
						t.Fatal("actual same-context deadline error not observed", mode, observation)
					}
					if mode == "parent-deadline" {
						if observation.context.deadline != parentDeadline {
							t.Fatal("parent deadline identity changed", observation, parentDeadline)
						}
					} else if !observation.context.deadline.Before(parentDeadline) {
						t.Fatal("Core child deadline relabeled as Native parent", mode, observation, parentDeadline)
					}
					if (mode == "validator-deadline" || mode == "final-deadline") && observation.context.deadline != sourceDeadline {
						t.Fatal("observation used a different context than original source validator", mode, observation, sourceDeadline)
					}
				}
			}
		})
	}
}
