package appservice

import (
	"context"
	"testing"
	"time"
)

// These are actual Context deadline values, not reconstructed Unix timestamps.
// The issued host fixture remains unit evidence, not a data-plane admission.
func TestTicketAndCollectionObservationRetainOriginalMonotonicDeadline(t *testing.T) {
	f := newSelectionFixture(t)
	_, ticket := f.prepare(t)
	cohort, _, _ := enhancementCollectionDiagnosticFixture(t)
	nativeDeadline := time.Now().Add(-time.Millisecond)
	native, cancelNative := context.WithDeadline(context.Background(), nativeDeadline)
	defer cancelNative()
	inherited, cancelInherited := context.WithTimeout(native, time.Hour)
	defer cancelInherited()
	inheritedDeadline, known := inherited.Deadline()
	if !known || inheritedDeadline != nativeDeadline || inheritedDeadline == inheritedDeadline.Round(0) {
		t.Fatal("context did not preserve the exact original monotonic deadline", nativeDeadline, inheritedDeadline)
	}
	current, reason, errorCode, known, deadline, observed := ticket.CurrentWithContextObservationFor(inherited, ticket)
	if current || reason != "ticket_original_parent_context" || errorCode != "deadline_exceeded" || !known || deadline != inheritedDeadline || deadline == deadline.Round(0) || observed.IsZero() || observed == observed.Round(0) {
		t.Fatal("Ticket scalar transport lost original monotonic values", current, reason, errorCode, known, deadline, observed)
	}
	current, reason, point, errorCode, known, deadline, observed := cohort.CurrentWithContextAndObservation(inherited)
	if current || reason != "scoped_cohort_current_validator_context" || point != "parent" || errorCode != "deadline_exceeded" || !known || deadline != inheritedDeadline || deadline == deadline.Round(0) || observed.IsZero() || observed == observed.Round(0) {
		t.Fatal("Collection scalar transport lost original monotonic values", current, reason, point, errorCode, known, deadline, observed)
	}
	// A wall-equal time with monotonic data stripped must not be accepted as
	// the exact inherited time identity. Equal deliberately falls back to wall.
	stripped := inheritedDeadline.Round(0)
	if !stripped.Equal(inheritedDeadline) || stripped.UnixNano() != inheritedDeadline.UnixNano() || stripped == inheritedDeadline {
		t.Fatal("wall equality did not expose stripped monotonic identity", stripped, inheritedDeadline)
	}
	earlierDeadline := nativeDeadline.Add(-25 * time.Millisecond)
	earlier, cancelEarlier := context.WithDeadline(native, earlierDeadline)
	defer cancelEarlier()
	current, _, errorCode, known, deadline, observed = ticket.CurrentWithContextObservationFor(earlier, ticket)
	if current || errorCode != "deadline_exceeded" || !known || deadline != earlierDeadline || deadline == nativeDeadline || !deadline.Before(nativeDeadline) || deadline == deadline.Round(0) || observed == observed.Round(0) {
		t.Fatal("an earlier child was relabelled as the original deadline", current, errorCode, known, deadline, nativeDeadline)
	}
}
