package tunnel

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestScopedApplyObserverRetainsExactMonotonicTimesAndDerivesLogs(t *testing.T) {
	originalDeadline := time.Now().Add(-time.Millisecond)
	ctx, cancel := context.WithDeadline(context.Background(), originalDeadline)
	defer cancel()
	var observation routeScopedDeadlineObservation
	if observedRouteScopedContextErr(ctx, "final_admission_context", &observation) != context.DeadlineExceeded {
		t.Fatal("actual original expired context did not refuse")
	}
	if !observation.deadlineKnown || observation.deadline != originalDeadline || observation.deadline == observation.deadline.Round(0) || observation.observedAt == observation.observedAt.Round(0) {
		t.Fatal("Native observation lost original monotonic components", observation)
	}
	timing := routeScopedApplyTiming{refusal: observation}
	timing.guard.ticketDeadlineKnown = true
	timing.guard.ticketDeadline = observation.deadline
	timing.guard.ticketObservedAt = observation.observedAt
	timing.guard.collectionDeadlineKnown = true
	timing.guard.collectionDeadline = observation.deadline
	timing.guard.collectionObservedAt = observation.observedAt
	timing.guardKnown = true
	var copied RouteSelectionDiagnosticResult
	observer := &routeSelectionDiagnosticObserver{observe: func(row RouteSelectionDiagnosticResult) { copied = row }}
	observer.publishWithApplyTiming(nil, RouteResolution{}, RouteResolutionSelection{}, "scoped_selection_declined", "", nil, nil, time.Time{}, &timing)
	for name, pair := range map[string][2]time.Time{
		"Native":     {copied.ApplyNativeDeadline, copied.ApplyNativeObservedAt},
		"Ticket":     {copied.ApplyTicketDeadline, copied.ApplyTicketObservedAt},
		"Collection": {copied.ApplyCollectionDeadline, copied.ApplyCollectionObservedAt},
	} {
		if pair[0] != observation.deadline || pair[1] != observation.observedAt || pair[0] == pair[0].Round(0) || pair[1] == pair[1].Round(0) {
			t.Fatal("in-process observer reconstructed/stripped captured time", name, pair, observation)
		}
	}
	if copied.ApplyNativeDeadlineUnixNS != observation.deadline.UnixNano() || copied.ApplyNativeObservedUnixNS != observation.observedAt.UnixNano() || copied.ApplyTicketDeadlineUnixNS != observation.deadline.UnixNano() || copied.ApplyCollectionDeadlineUnixNS != observation.deadline.UnixNano() {
		t.Fatal("explanatory log values were not derived from captured times", copied)
	}
	stripped := copied.ApplyNativeDeadline.Round(0)
	if !stripped.Equal(originalDeadline) || stripped.UnixNano() != originalDeadline.UnixNano() || stripped == originalDeadline {
		t.Fatal("wall equality alone concealed lost monotonic identity", stripped, originalDeadline)
	}
	wire, err := json.Marshal(copied)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ApplyNativeDeadline", "ApplyNativeObservedAt", "ApplyTicketDeadline", "ApplyTicketObservedAt", "ApplyCollectionDeadline", "ApplyCollectionObservedAt"} {
		if bytes.Contains(wire, []byte(`"`+name+`"`)) {
			t.Fatal("in-process monotonic time leaked into JSON", name)
		}
	}
}

func TestScopedApplyInheritedDeadlineIdentityDiffersFromEarlierChild(t *testing.T) {
	native, cancelNative := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelNative()
	original, _ := native.Deadline()
	inherited, cancelInherited := context.WithTimeout(native, time.Hour)
	defer cancelInherited()
	same, _ := inherited.Deadline()
	earlier, cancelEarlier := context.WithDeadline(native, original.Add(-25*time.Millisecond))
	defer cancelEarlier()
	child, _ := earlier.Deadline()
	if original == original.Round(0) || same != original || same == same.Round(0) {
		t.Fatal("inherited deadline did not preserve monotonic identity", original, same)
	}
	if child == original || !child.Before(original) || child == child.Round(0) {
		t.Fatal("earlier Core-style child masqueraded as Native deadline", original, child)
	}
}
