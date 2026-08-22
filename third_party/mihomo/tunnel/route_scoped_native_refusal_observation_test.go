package tunnel

import (
	"context"
	"testing"
	"time"
)

// This wrapper counts the original predicate. It creates no routing actor.
type nativeRefusalCountingContext struct {
	context.Context
	errors, deadlines int
}

func (c *nativeRefusalCountingContext) Err() error {
	c.errors++
	return c.Context.Err()
}

func (c *nativeRefusalCountingContext) Deadline() (time.Time, bool) {
	c.deadlines++
	return c.Context.Deadline()
}

func TestScopedApplyNativeRefusalObservesOriginalDeadlineWithoutSecondError(t *testing.T) {
	past := time.Now().Add(-time.Millisecond)
	for _, cancelled := range []bool{false, true} {
		var parent context.Context
		var cancel context.CancelFunc
		if cancelled {
			parent, cancel = context.WithCancel(context.Background())
			cancel()
		} else {
			parent, cancel = context.WithDeadline(context.Background(), past)
			defer cancel()
		}
		original := &nativeRefusalCountingContext{Context: parent}
		at, deadline, accepted := scopedApplyAdmissionTime(original)
		if accepted || !at.IsZero() || !deadline.IsZero() || original.errors != 1 || original.deadlines != 0 {
			t.Fatal("original error short circuit changed", cancelled, accepted, original)
		}
		observed := &nativeRefusalCountingContext{Context: parent}
		var observation routeScopedDeadlineObservation
		at, deadline, accepted = scopedApplyAdmissionTimeObserved(observed, &observation)
		if accepted || !at.IsZero() || !deadline.IsZero() || observed.errors != 1 || observation.point != "final_admission_context" {
			t.Fatal("observing repeated a check or changed the original refusal", cancelled, observed, observation)
		}
		if cancelled {
			if observation.errorCode != "cancelled" || observation.deadlineKnown || !observation.observedAt.IsZero() || observed.deadlines != 0 {
				t.Fatal("cancellation acquired invented deadline evidence", observation)
			}
		} else if observation.errorCode != "deadline_exceeded" || !observation.deadlineKnown || observation.deadline != past || observation.observedAt.Before(observation.deadline) || observed.deadlines != 1 {
			t.Fatal("original same-context expiry was not copied", observation)
		}
	}
}

func TestScopedApplyNativeRefusalCopiesOriginalClockFence(t *testing.T) {
	past := time.Now().Add(-time.Millisecond)
	contextWithPendingNotification := delayedScopedDeadlineNotification{Context: context.Background(), deadline: past}
	counted := &nativeRefusalCountingContext{Context: contextWithPendingNotification}
	var observation routeScopedDeadlineObservation
	at, deadline, accepted := scopedApplyAdmissionTimeObserved(counted, &observation)
	if accepted || deadline != past || counted.errors != 1 || counted.deadlines != 1 || observation.errorCode != "deadline_reached" || observation.point != "final_admission_clock" || observation.observedAt != at || observation.deadline != past {
		t.Fatal("observation did not reuse the actual original final-clock result", counted, observation)
	}
	var copied RouteSelectionDiagnosticResult
	observer := &routeSelectionDiagnosticObserver{observe: func(row RouteSelectionDiagnosticResult) { copied = row }}
	timing := routeScopedApplyTiming{refusal: observation}
	observer.publishWithApplyTiming(nil, RouteResolution{}, RouteResolutionSelection{}, "scoped_selection_declined", "", nil, nil, time.Time{}, &timing)
	if copied.AdmissionTimingKnown || copied.ApplyNativeRefusalPoint != observation.point || copied.ApplyNativeContextError != observation.errorCode || !copied.ApplyNativeDeadlineKnown || copied.ApplyNativeDeadline != observation.deadline || copied.ApplyNativeObservedAt != observation.observedAt || copied.ApplyNativeDeadlineUnixNS != observation.deadline.UnixNano() || copied.ApplyNativeObservedUnixNS != observation.observedAt.UnixNano() {
		t.Fatal("a refusal was changed into admission or lost its original deadline", copied)
	}
}
