package provider

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
)

type blockingHealthCheckProxy struct {
	C.Proxy

	entered       chan struct{}
	cancelled     chan struct{}
	release       chan struct{}
	enteredOnce   sync.Once
	cancelledOnce sync.Once
	calls         atomic.Int32
	active        atomic.Int32
}

func newBlockingHealthCheckProxy() *blockingHealthCheckProxy {
	return &blockingHealthCheckProxy{
		entered:   make(chan struct{}),
		cancelled: make(chan struct{}),
		release:   make(chan struct{}),
	}
}

func (p *blockingHealthCheckProxy) Name() string {
	return "blocking-health-check"
}

func (p *blockingHealthCheckProxy) URLTest(
	ctx context.Context,
	_ string,
	_ utils.IntRanges[uint16],
) (uint16, error) {
	p.calls.Add(1)
	p.active.Add(1)
	defer p.active.Add(-1)
	p.enteredOnce.Do(func() {
		close(p.entered)
	})

	<-ctx.Done()
	p.cancelledOnce.Do(func() {
		close(p.cancelled)
	})
	<-p.release
	return 0, ctx.Err()
}

func (p *blockingHealthCheckProxy) AliveForTestUrl(string) bool {
	return false
}

func (p *blockingHealthCheckProxy) LastDelayForTestUrl(string) uint16 {
	return 0
}

type countingHealthCheckProxy struct {
	C.Proxy
	name  string
	calls atomic.Int32
}

func (p *countingHealthCheckProxy) Name() string { return p.name }

func (p *countingHealthCheckProxy) URLTest(context.Context, string, utils.IntRanges[uint16]) (uint16, error) {
	p.calls.Add(1)
	return 1, nil
}

func (p *countingHealthCheckProxy) AliveForTestUrl(string) bool       { return true }
func (p *countingHealthCheckProxy) LastDelayForTestUrl(string) uint16 { return 1 }

func TestHealthCheckSharedURLProbesUnionOfRegisteredGroups(t *testing.T) {
	for _, tc := range []struct {
		name    string
		filters []string
		want    [3]int32
	}{
		{"filtered then all", []string{"^A$", ""}, [3]int32{1, 1, 1}},
		{"all then filtered", []string{"", "^A$"}, [3]int32{1, 1, 1}},
		{"two filtered groups", []string{"^A$", "^B$"}, [3]int32{1, 1, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &countingHealthCheckProxy{name: "A"}
			b := &countingHealthCheckProxy{name: "B"}
			c := &countingHealthCheckProxy{name: "C"}
			hc := NewHealthCheck([]C.Proxy{a, b, c}, "", 1000, 0, true, nil)
			defer hc.close()
			for _, filter := range tc.filters {
				hc.registerHealthCheckTask("https://example.invalid/health", nil, filter, 30)
			}

			hc.check()
			got := [3]int32{a.calls.Load(), b.calls.Load(), c.calls.Load()}
			if got != tc.want {
				t.Fatalf("URLTest calls for A, B, C = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHealthCheckCloseCancelsAndWaitsForEnteredURLTest(t *testing.T) {
	proxy := newBlockingHealthCheckProxy()
	hc := NewHealthCheck(
		[]C.Proxy{proxy},
		"https://example.invalid/generate_204",
		5000,
		0,
		false,
		nil,
	)

	checkReturned := make(chan struct{})
	go func() {
		hc.check()
		close(checkReturned)
	}()

	waitForHealthCheckSignal(t, proxy.entered, "URLTest entry")

	closeReturned := make(chan struct{})
	go func() {
		hc.close()
		close(closeReturned)
	}()

	waitForHealthCheckSignal(t, proxy.cancelled, "URLTest cancellation")
	select {
	case <-closeReturned:
		t.Fatal("close returned while the admitted URLTest was still running")
	case <-time.After(50 * time.Millisecond):
	}

	close(proxy.release)
	waitForHealthCheckSignal(t, checkReturned, "check return")
	waitForHealthCheckSignal(t, closeReturned, "close return")

	if got := proxy.active.Load(); got != 0 {
		t.Fatalf("active URLTest calls after close: got %d, want 0", got)
	}
	if got := proxy.calls.Load(); got != 1 {
		t.Fatalf("URLTest calls: got %d, want 1", got)
	}
}

func TestHealthCheckCloseRejectsChecksAfterClosure(t *testing.T) {
	proxy := newBlockingHealthCheckProxy()
	hc := NewHealthCheck(
		[]C.Proxy{proxy},
		"https://example.invalid/generate_204",
		5000,
		0,
		false,
		nil,
	)

	hc.close()

	const attempts = 32
	var callers sync.WaitGroup
	callers.Add(attempts)
	for i := 0; i < attempts; i++ {
		go func() {
			defer callers.Done()
			hc.check()
		}()
	}
	callers.Wait()

	if got := proxy.calls.Load(); got != 0 {
		t.Fatalf("URLTest calls admitted after close: got %d, want 0", got)
	}
}

func TestHealthCheckProviderRefreshProbesNewMembersDuringOldCheck(t *testing.T) {
	old, current := newBlockingHealthCheckProxy(), newBlockingHealthCheckProxy()
	hc := NewHealthCheck([]C.Proxy{old}, "http://health.invalid", 5000, 1, false, nil)
	defer func() {
		close(old.release)
		close(current.release)
		hc.close()
	}()
	go hc.check()
	waitForHealthCheckSignal(t, old.entered, "old member probe")
	hc.setProxies([]C.Proxy{current})
	go hc.check()
	select {
	case <-current.entered:
	case <-time.After(time.Second):
		t.Fatal("provider refresh reused a pending probe for a retired member")
	}
}

func TestHealthCheckCloseWaitsForAutomaticProcess(t *testing.T) {
	proxy := newBlockingHealthCheckProxy()
	hc := NewHealthCheck(
		[]C.Proxy{proxy},
		"https://example.invalid/generate_204",
		5000,
		3600,
		false,
		nil,
	)

	processReturned := make(chan struct{})
	go func() {
		hc.process()
		close(processReturned)
	}()
	waitForHealthCheckSignal(t, proxy.entered, "automatic URLTest entry")

	closeReturned := make(chan struct{})
	go func() {
		hc.close()
		close(closeReturned)
	}()
	waitForHealthCheckSignal(t, proxy.cancelled, "automatic URLTest cancellation")

	select {
	case <-closeReturned:
		t.Fatal("close returned while the automatic health-check process was active")
	case <-time.After(50 * time.Millisecond):
	}

	close(proxy.release)
	waitForHealthCheckSignal(t, processReturned, "automatic process return")
	waitForHealthCheckSignal(t, closeReturned, "close return")
}

func waitForHealthCheckSignal(t *testing.T, signal <-chan struct{}, name string) {
	t.Helper()

	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", name)
	}
}
