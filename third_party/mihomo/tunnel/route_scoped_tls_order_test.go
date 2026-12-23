package tunnel

import (
	"testing"
	"time"
)

func TestScopedTLSWinnerUsesVerifiedTimeNotNotification(t *testing.T) {
	start := time.Now()
	peer := func(ms int) *scopedTLSAttempt {
		return &scopedTLSAttempt{finished: true, verified: true, response: scopedServerHello{complete: start.Add(time.Duration(ms) * time.Millisecond)}}
	}
	for _, test := range []struct {
		name                   string
		closed, invalid, retry bool
		ms                     int
		swap                   bool
	}{
		{"primary_descheduled", false, false, false, 21, true},
		{"late_hello", false, false, false, 81, false},
		{"unfinished_or_invalid", false, true, false, 10, false},
		{"closed", true, false, false, 10, false},
		{"retry", false, false, true, 10, true},
		{"equal", false, false, false, 40, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			first, other := peer(40), peer(test.ms)
			other.verified, other.stopped, other.response.retry = !test.invalid, test.closed, test.retry
			otherFailed := peer(2)
			otherFailed.verified = false
			want := first
			if test.swap {
				want = other
			}
			for _, attempts := range [][]*scopedTLSAttempt{{first, other}, {other, first}, {otherFailed, other, first}} {
				if earliestVerifiedHello(first, attempts) != want {
					t.Fatal("incorrect winner")
				}
			}
		})
	}
}
