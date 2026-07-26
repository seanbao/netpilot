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
