package tunnel

import (
	"context"
	"testing"
	"time"
)

// A deadline notification may lag its real clock. This context models only
// that notification, never a Native permit, source, lease or witness.
type delayedScopedDeadlineNotification struct {
	context.Context
	deadline time.Time
}

func (c delayedScopedDeadlineNotification) Deadline() (time.Time, bool) { return c.deadline, true }

func TestScopedApplyAdmissionChecksOriginalDeadlineSynchronously(t *testing.T) {
	past := time.Now().Add(-time.Millisecond)
	delayed := delayedScopedDeadlineNotification{Context: context.Background(), deadline: past}
	if delayed.Err() != nil {
		t.Fatal("timer notification is meant to remain pending")
	}
	if _, deadline, accepted := scopedApplyAdmissionTime(delayed); accepted || deadline != past {
		t.Fatal("expired original deadline was accepted before timer notification", accepted, deadline)
	}
	future := time.Now().Add(MaxRouteScopedValidationDuration)
	live := delayedScopedDeadlineNotification{Context: context.Background(), deadline: future}
	at, deadline, accepted := scopedApplyAdmissionTime(live)
	if !accepted || deadline != future || !at.Before(deadline) {
		t.Fatal("live original deadline not retained", accepted)
	}
	cancelled, cancel := context.WithCancel(live)
	cancel()
	if _, _, accepted := scopedApplyAdmissionTime(cancelled); accepted {
		t.Fatal("original caller cancellation accepted")
	}
	if _, _, accepted := scopedApplyAdmissionTime(context.Background()); accepted {
		t.Fatal("unbounded context manufactured a new apply budget")
	}
	if _, _, accepted := scopedApplyAdmissionTime(nil); accepted {
		t.Fatal("nil context accepted")
	}
}

func TestScopedDecisionCountsKeepLateAndOnTimeDeclinesSeparate(t *testing.T) {
	var counts scopedDecisionCounts
	delayed := delayedScopedDeadlineNotification{Context: context.Background(), deadline: time.Now().Add(-time.Millisecond)}
	counts.rejected(delayed)
	cancelled, cancel := context.WithTimeout(t.Context(), time.Hour)
	cancel()
	counts.rejected(cancelled)
	counts.rejected(nil)
	if counts.applyExpired.Load() != 1 || counts.declined.Load() != 2 || counts.applied.Load() != 0 || counts.planExpired.Load() != 0 {
		t.Fatal("a refused guard is not proof of a deadline, application failure or admission")
	}
}
