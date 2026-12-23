package mihomo

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

type validationWaitProbe struct {
	context.Context
	began time.Time
}

func (g validationWaitProbe) RouteScopedTCPGuardStart() time.Time { return g.began }

func TestTransportGuardContentionNeverRenewsWait(t *testing.T) {
	// Distinguish the shared 25 ms wait cutoff from the 50 ms parent
	// deadline even if the host deschedules the test across both.
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		parent, cancel := context.WithDeadline(t.Context(), started.Add(50*time.Millisecond))
		defer cancel()
		guard := validationWaitProbe{parent, started}
		time.Sleep(25*time.Millisecond - time.Microsecond)
		if !appservice.RuntimeEnhancementExecutionSourceMayWait(guard) {
			t.Fatal("wait cut short")
		}
		if err := yieldForNativeSource(guard, 3); err != context.DeadlineExceeded || time.Since(started) != 25*time.Millisecond {
			t.Fatal("yield crossed shared cutoff", err, time.Since(started))
		}
		time.Sleep(time.Millisecond)
		for _, attempt := range []int{0, 3, 9} {
			if err := yieldForNativeSource(guard, attempt); err != context.DeadlineExceeded {
				t.Fatal("spent wait granted", attempt, err)
			}
		}
		if parent.Err() != nil || appservice.RuntimeEnhancementExecutionSourceMayWait(guard) {
			t.Fatal("parent cancelled or old wait restored")
		}
		cancel()
		if err := yieldForNativeSource(guard, 0); err != context.Canceled {
			t.Fatal("cancellation lost", err)
		}
	})
}
