package outboundgroup

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func TestGroupFailureThresholdAndConcurrentHealthCheck(t *testing.T) {
	group := NewGroupBase(GroupBaseOption{Name: "failure-threshold", MaxFailedTimes: 1})
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	var checks atomic.Int32
	check := func() {
		if checks.Add(1) == 1 {
			close(started)
		}
		<-release
	}
	group.onDialFailed(C.Http, errors.New("network is unreachable"), check)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("one failed dial did not trigger the configured health check")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			group.onDialSuccess()
			group.onDialFailed(C.Http, errors.New("connection refused"), check)
		}()
	}
	wg.Wait()
	if got := checks.Load(); got != 1 {
		t.Fatalf("%d health checks started for the same failure burst", got)
	}
}

func TestFallbackEstablishedTCPResetsPriorFailure(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	first, _, provider := routeInspectionFixture(t)
	group, err := NewFallback(GroupCommonOption{Name: "fallback", MaxFailedTimes: 2}, FallbackOption{}, first, []P.ProxyProvider{provider})
	if err != nil {
		t.Fatal(err)
	}
	group.onDialFailed(C.Http, errors.New("network is unreachable"), group.healthCheck)
	peer := ln.Addr().(*net.TCPAddr).AddrPort()
	conn, err := group.DialContext(t.Context(), &C.Metadata{NetWork: C.TCP, DstIP: peer.Addr(), DstPort: peer.Port()})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if group.failedTimes != 0 {
		t.Fatal("established TCP connection left a preceding dial failure active")
	}
}

func TestGroupFailureWindowStartsWithCurrentFailure(t *testing.T) {
	group := NewGroupBase(GroupBaseOption{Name: "failure-window", MaxFailedTimes: 2, TestTimeout: 1000})
	group.failedTime = time.Now().Add(-time.Hour)
	group.failedTimes = 1
	checks := make(chan struct{}, 2)
	check := func() { checks <- struct{}{} }
	group.onDialFailed(C.Http, errors.New("network is unreachable"), check)
	group.onDialFailed(C.Http, context.Canceled, check)
	group.failedTestMux.Lock()
	count := group.failedTimes
	group.failedTestMux.Unlock()
	if count != 1 {
		t.Fatalf("expired history or caller cancellation affected current failures: count %d", count)
	}
	group.onDialFailed(C.Http, errors.New("network is unreachable"), check)
	select {
	case <-checks:
	case <-time.After(time.Second):
		t.Fatal("the first failure in the new window was discarded")
	}
}

// A DNS outage can involve the whole group. Avoid repeated full sweeps, but
// allow an initial check so a bad proxy hostname can still fail over.
func TestLookupFailureCoalescesFastFailedChecksWithoutHidingRefusal(t *testing.T) {
	group := NewGroupBase(GroupBaseOption{Name: "dns-failure", MaxFailedTimes: 1, TestTimeout: 5000})
	var checks atomic.Int32
	check := func() { checks.Add(1) }
	waitIdle := func() {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			group.failedTestMux.Lock()
			checking := group.failedTesting
			group.failedTestMux.Unlock()
			if !checking {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("health check stalled")
	}
	for i := 0; i < 12; i++ {
		group.onDialFailed(C.Http, &net.DNSError{Err: "connection refused", IsTemporary: true}, check)
		waitIdle()
	}
	if n := checks.Load(); n != 1 {
		t.Errorf("%d sweeps in one DNS outage", n)
	}
	group.onDialFailed(C.Http, errors.New("connection refused"), check)
	waitIdle()
	if n := checks.Load(); n != 2 {
		t.Errorf("real refusal must still recheck: %d", n)
	}
}
