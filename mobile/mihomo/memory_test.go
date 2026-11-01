package mihomo

import (
	"runtime/debug"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConfigureMemoryBudget(t *testing.T) {
	previousLimit := debug.SetMemoryLimit(-1)
	previousGC := debug.SetGCPercent(100)
	defer debug.SetMemoryLimit(previousLimit)
	defer debug.SetGCPercent(previousGC)
	for _, tc := range []struct{ request, want int32 }{{1, 32}, {64, 64}, {1000, 192}, {0, 192}, {-1, 192}} {
		ConfigureMemoryBudget(tc.request)
		if got := debug.SetMemoryLimit(-1); got != int64(tc.want)<<20 {
			t.Fatalf("budget %d: got %d bytes", tc.request, got)
		}
	}
	if got := debug.SetGCPercent(previousGC); got != 60 {
		t.Fatalf("GC target = %d", got)
	}
}

func TestTrimMemoryDebouncesConcurrentCallbacks(t *testing.T) {
	var last atomic.Pointer[time.Time]
	var workers sync.WaitGroup
	var accepted atomic.Int32
	now := time.Now()
	for i := 0; i < 32; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if claimMemoryTrim(&last, now) {
				accepted.Add(1)
			}
		}()
	}
	workers.Wait()
	if accepted.Load() != 1 || claimMemoryTrim(&last, now.Add(5*time.Second-time.Nanosecond)) ||
		!claimMemoryTrim(&last, now.Add(5*time.Second)) {
		t.Fatal("expected a single trim per five-second window")
	}
}
