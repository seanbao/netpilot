package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// A network poller can observe the monotonic deadline while the context
// timer is still runnable. Model that interleaving without sleeps.
type pendingDialTimer struct {
	context.Context
	at time.Time
}

func (c pendingDialTimer) Deadline() (time.Time, bool) { return c.at, true }

func TestScopedInternalDialDeadlineBeforeAndAfterNotification(t *testing.T) {
	now := time.Now()
	whole, stop := context.WithTimeout(t.Context(), time.Minute)
	defer stop()
	dial := pendingDialTimer{whole, now.Add(-time.Millisecond)}
	expired, done := context.WithDeadlineCause(whole, dial.at, errRouteScopedTCPAttemptBudget)
	defer done()
	if dial.Err() != nil || expired.Err() != context.DeadlineExceeded {
		t.Fatal("invalid interleaving")
	}
	socket := &net.OpError{Op: "dial", Net: "tcp", Err: os.ErrDeadlineExceeded}
	other, otherStop := context.WithDeadline(whole, dial.at)
	defer otherStop()
	cancelled, cancel := context.WithCancel(whole)
	cancel()
	elapsed := pendingDialTimer{whole, now.Add(-time.Microsecond)}
	for _, tt := range []struct {
		name         string
		parent, dial context.Context
		err          error
		want         bool
	}{
		{"socket-first", whole, dial, socket, true},
		{"timeout-wrapped", whole, dial, fmt.Errorf("dial: %w", socket), true},
		{"also-reports-eof", whole, dial, errors.Join(io.EOF, socket), false},
		{"also-cancelled", whole, dial, errors.Join(context.Canceled, socket), false},
		{"adapter-deadline", whole, dial, context.DeadlineExceeded, true},
		{"timer-first", whole, expired, socket, true},
		{"unowned-deadline", whole, other, socket, false},
		{"no-stage", nil, dial, socket, false},
		{"no-parent-deadline", context.Background(), dial, socket, false},
		{"stage-not-yet-expired", whole, pendingDialTimer{whole, now.Add(time.Second)}, socket, false},
		{"same-deadline", dial, dial, socket, false},
		{"parent-clock-expired", elapsed, dial, socket, false},
		{"parent-cancelled", cancelled, dial, socket, false},
		{"request-cancelled", whole, pendingDialTimer{cancelled, dial.at}, socket, false},
		{"cancelled-adapter", whole, dial, context.Canceled, false},
		{"no-adapter-timeout", whole, dial, io.EOF, false},
		{"no-error", whole, dial, nil, false},
		{"withdrawn", whole, expired, errors.Join(socket, C.ErrScopedExecutionRevoked), false},
		{"network-changed", whole, dial, errors.Join(socket, C.ErrTransferPathChanged), false},
		{"socket-was-returned", whole, expired, errors.Join(socket, errRouteScopedTCPReturnedConnection), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := scopedTCPLeafAttempt{parent: tt.parent}
			if got := a.budgetExpired(tt.dial, tt.err); got != tt.want {
				t.Fatalf("budgetExpired=%t want %t", got, tt.want)
			}
		})
	}
}
