package outboundgroup

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
)

type selectorDelayMember struct {
	C.Proxy
	name  string
	calls atomic.Int32
	run   func(context.Context) (uint16, error)
}

func (m *selectorDelayMember) Name() string { return m.name }

func (m *selectorDelayMember) URLTestNoHistory(ctx context.Context, _ string, _ ...utils.IntRanges[uint16]) (uint16, error) {
	m.calls.Add(1)
	if m.run != nil {
		return m.run(ctx)
	}
	return 10, nil
}

func TestBoundedSelectorDelayChecksTheRosterBeforeProbing(t *testing.T) {
	first := &selectorDelayMember{name: "First"}
	second := &selectorDelayMember{name: "Second"}
	selector := &Selector{GroupBase: &GroupBase{providerProxies: []C.Proxy{first, first, second}}}
	ctx := context.Background()
	delays, err := selector.BoundedURLTest(ctx, "", nil, 1, time.Second)
	if err != nil || len(delays) != 1 || delays[first.name] != 10 || first.calls.Load() != 1 || second.calls.Load() != 0 {
		t.Fatalf("probe escaped bounded unique roster: %v, %v", delays, err)
	}
	delays, err = selector.BoundedURLTest(ctx, "", nil, 2, time.Second)
	if err != nil || len(delays) != 2 || first.calls.Load() != 2 || second.calls.Load() != 1 {
		t.Fatalf("each unique member should be tested once per batch: %v, %v", delays, err)
	}
}

func TestSelectorDelayReturnsFirst512Members(t *testing.T) {
	members := make([]C.Proxy, 513)
	for i := range members {
		members[i] = &selectorDelayMember{name: fmt.Sprint(i)}
	}
	s := &Selector{GroupBase: &GroupBase{providerProxies: members}}
	result, err := s.BoundedURLTest(t.Context(), "", nil, 512, time.Second)
	if err != nil || len(result) != 512 || result["511"] != 10 || members[512].(*selectorDelayMember).calls.Load() != 0 {
		t.Fatalf("large selector probe returned %d results, error %v", len(result), err)
	}
}

type probeHTTPAdapter struct {
	C.ProxyAdapter
	name, addr string
}

func (p *probeHTTPAdapter) Name() string { return p.name }
func (p *probeHTTPAdapter) DialContext(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp4", p.addr)
	if err != nil {
		return nil, err
	}
	return outbound.NewConn(conn, p), nil
}

func TestManualSelectorDelayEnforcesStatusAndPreservesAutomaticHealth(t *testing.T) {
	const url = "http://probe.test/check"
	expected, _ := utils.NewUnsignedRanges[uint16]("204")
	var members []C.Proxy
	for _, code := range []int{403, 502, 204} {
		code := code
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		defer srv.Close()
		p := adapter.NewProxy(&probeHTTPAdapter{ProxyAdapter: outbound.NewDirect(), name: fmt.Sprint(code), addr: srv.Listener.Addr().String()})
		// Seed distinct automatic state, including an unhealthy 204 and healthy 403.
		other, _ := utils.NewUnsignedRanges[uint16]("403")
		if _, err := p.URLTest(context.Background(), url, other); err != nil {
			t.Fatal(err)
		}
		global, perURL, alive := p.DelayHistory(), p.ExtraDelayHistories(), p.AliveForTestUrl(url)
		t.Cleanup(func() {
			if !reflect.DeepEqual(p.DelayHistory(), global) || !reflect.DeepEqual(p.ExtraDelayHistories(), perURL) ||
				p.AliveForTestUrl(url) != alive {
				t.Errorf("manual probe changed %s health", p.Name())
			}
		})
		members = append(members, p)
	}
	s := &Selector{GroupBase: &GroupBase{providerProxies: members}, expectedStatus: expected}
	broad, _ := utils.NewUnsignedRanges[uint16]("200-599")
	for _, policy := range []utils.IntRanges[uint16]{expected, nil, broad} {
		results, err := s.BoundedURLTest(context.Background(), url, policy, 512, time.Second)
		if err != nil || len(results) != 1 || results["204"] == 0 {
			t.Fatalf("eligible fastest candidates = %v, %v", results, err)
		}
	}
}

func TestManualSelectorDelayBoundsConcurrentDialsAcrossRequests(t *testing.T) {
	entered := make(chan struct{}, 128)
	release := make(chan struct{})
	var active, peak atomic.Int32
	var members []C.Proxy
	for i := 0; i < 64; i++ {
		members = append(members, &selectorDelayMember{name: fmt.Sprint(i), run: func(ctx context.Context) (uint16, error) {
			n := active.Add(1)
			defer active.Add(-1)
			for old := peak.Load(); old < n && !peak.CompareAndSwap(old, n); old = peak.Load() {
			}
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 30*time.Second {
				t.Error("missing overall deadline")
			}
			entered <- struct{}{}
			select {
			case <-release:
				return 12, nil
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}})
	}
	s := &Selector{GroupBase: &GroupBase{providerProxies: members}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan map[string]uint16, 2)
	for i := 0; i < 2; i++ {
		go func() { r, _ := s.BoundedURLTest(ctx, "", nil, 512, time.Second); done <- r }()
	}
	for i := 0; i < manualProbeConcurrency; i++ {
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatal("probe workers did not fill budget")
		}
	}
	cancel()
	for i := 0; i < 2; i++ {
		select {
		case got := <-done:
			if len(got) != 0 {
				t.Fatal(got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("cancellation did not release queued work")
		}
	}
	close(release)
	results, err := s.BoundedURLTest(context.Background(), "", nil, 512, time.Second)
	if err != nil || len(results) != len(members) || peak.Load() != manualProbeConcurrency || active.Load() != 0 {
		t.Fatalf("results=%d peak=%d active=%d err=%v", len(results), peak.Load(), active.Load(), err)
	}
}

func TestManualSelectorDelayCancellationDoesNotWaitForSlowAdapter(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	member := &selectorDelayMember{name: "slow", run: func(context.Context) (uint16, error) {
		close(entered)
		<-release
		return 2, nil
	}}
	s := &Selector{GroupBase: &GroupBase{providerProxies: []C.Proxy{member}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan map[string]uint16, 1)
	go func() { results, _ := s.BoundedURLTest(ctx, "", nil, 512, time.Second); done <- results }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("adapter did not start")
	}
	cancel()
	select {
	case results := <-done:
		if len(results) != 0 {
			t.Fatal(results)
		}
	case <-time.After(time.Second):
		t.Fatal("group probe waited for the adapter after its context ended")
	}
}

func TestManualSelectorDelaySlowFirstWaveLeavesTimeForQueuedMembers(t *testing.T) {
	var members []C.Proxy
	for i := 0; i < manualProbeConcurrency; i++ {
		members = append(members, &selectorDelayMember{name: fmt.Sprint(i), run: func(ctx context.Context) (uint16, error) {
			<-ctx.Done()
			return 0, ctx.Err()
		}})
	}
	members = append(members, &selectorDelayMember{name: "healthy"})
	s := &Selector{GroupBase: &GroupBase{providerProxies: members}}
	results, err := s.BoundedURLTest(context.Background(), "", nil, len(members), 100*time.Millisecond)
	if err != nil || len(results) != 1 || results["healthy"] != 10 {
		t.Fatalf("queued healthy member lost its probe budget: %v, %v", results, err)
	}
}
