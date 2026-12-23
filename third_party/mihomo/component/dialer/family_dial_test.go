package dialer_test

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	D "github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/resolver"
)

type dialResolver struct {
	resolver.Resolver
	lookup func(context.Context, func([]netip.Addr)) error
}

func (r *dialResolver) Invalid() bool { return true }
func (r *dialResolver) LookupIPForDial(ctx context.Context, host string, f func([]netip.Addr)) error {
	return r.lookup(ctx, f)
}
func TestScopedFamilyDialDoesNotWaitForUnrelatedDNS(t *testing.T) {
	resolvedTestPreserve(t)
	D.SetTcpConcurrent(true)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	for _, deniedFirst := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cancelled := make(chan struct{})
		var guards atomic.Int32
		first := make(chan struct{})
		r := &dialResolver{lookup: func(ctx context.Context, f func([]netip.Addr)) error {
			defer close(cancelled)
			if deniedFirst {
				f([]netip.Addr{netip.MustParseAddr("::1")})
				select {
				case <-first:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			f([]netip.Addr{netip.MustParseAddr("127.0.0.1")})
			<-ctx.Done()
			return ctx.Err()
		}}
		guard := &resolvedTestGuard{check: func(ctx context.Context, n string, ip netip.Addr, p string, lazy bool) error {
			guards.Add(1)
			if ip.Is6() {
				close(first)
				return errors.New("not permitted")
			}
			return nil
		}}
		collector := D.NewTCPConnectCollector()
		c, err := D.DialContext(ctx, "tcp", "dual.test:"+port, D.WithResolver(r), D.WithResolvedDestinationGuard(guard), D.WithTCPConnectCollector(collector))
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if collector.TakeWinner(c) == nil {
			t.Error("lost winner receipt")
		}
		_ = c.Close()
		select {
		case <-cancelled:
		case <-ctx.Done():
			t.Error("losing lookup still alive")
		}
		cancel()
		want := int32(1)
		if deniedFirst {
			want++
		}
		if guards.Load() != want {
			t.Fatal(guards.Load())
		}
	}
}
func TestScopedFamilyDialStopsBeforeLateAnswer(t *testing.T) {
	resolvedTestPreserve(t)
	D.SetTcpConcurrent(true)
	ctx, cancel := context.WithCancel(context.Background())
	var dials atomic.Int32
	guard := &resolvedTestGuard{check: func(context.Context, string, netip.Addr, string, bool) error {
		dials.Add(1)
		return errors.New("cancelled")
	}}
	done := make(chan struct{})
	r := &dialResolver{lookup: func(ctx context.Context, f func([]netip.Addr)) error {
		defer close(done)
		cancel()
		f([]netip.Addr{netip.MustParseAddr("127.0.0.1")})
		return nil
	}}
	c, err := D.DialContext(ctx, "tcp", "dual.test:443", D.WithResolver(r), D.WithResolvedDestinationGuard(guard), D.WithTCPConnectCollector(D.NewTCPConnectCollector()))
	if c != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("%v %v", c, err)
	}
	<-done
	if dials.Load() != 0 {
		t.Fatal("dial after cancellation")
	}
}

func TestScopedFamilyLookupRequiresLiveConcurrentPolicy(t *testing.T) {
	resolvedTestPreserve(t)
	D.SetTcpConcurrent(true)
	var calls atomic.Int32
	r := &dialResolver{lookup: func(context.Context, func([]netip.Addr)) error {
		calls.Add(1)
		return errors.New("unexpected lookup")
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if resolver.ConcurrentDialResolver(ctx, "dual.test", r) != r {
		t.Fatal("ordinary candidate unavailable")
	}
	if resolver.ConcurrentDialResolver(ctx, "192.0.2.1", r) != nil {
		t.Fatal("literal sent to resolver")
	}
	if resolver.ConcurrentDialResolver((&resolver.BootstrapDNS{}).WithContext(ctx), "dual.test", r) != nil {
		t.Fatal("bootstrap dial subscribed to parent lookup")
	}
	resolver.DisableIPv6 = true
	if resolver.ConcurrentDialResolver(ctx, "dual.test", r) != nil {
		t.Fatal("single-stack policy ignored")
	}
	resolver.DisableIPv6 = false
	cancel()
	if resolver.ConcurrentDialResolver(ctx, "dual.test", r) != nil {
		t.Fatal("cancelled dial selected a resolver")
	}
	c, err := D.DialContext(ctx, "tcp", "dual.test:443", D.WithResolver(r), D.WithResolvedDestinationGuard(&resolvedTestGuard{}), D.WithTCPConnectCollector(D.NewTCPConnectCollector()))
	if c != nil || !errors.Is(err, context.Canceled) || calls.Load() != 0 {
		t.Fatalf("pre-cancel got %v %v, calls %d", c, err, calls.Load())
	}
}
