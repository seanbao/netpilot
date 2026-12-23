package sing_tun

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	LC "github.com/metacubex/mihomo/listener/config"
	"github.com/metacubex/mihomo/listener/sing"
	"github.com/metacubex/sing/common/buf"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
)

func TestStartupDispatchGateReleaseAbortCancellationAndNilDefault(t *testing.T) {
	t.Run("nil-default-ready", func(t *testing.T) {
		var gate *StartupDispatchGate
		if err := gate.Wait(nil); err != nil || !gate.Release() {
			t.Fatal("nil gate changed default constructor dispatch", err)
		}
		gate.Abort()
	})
	t.Run("pending-release-then-abort", func(t *testing.T) {
		gate := NewStartupDispatchGate()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		entered, result := make(chan struct{}), make(chan error, 1)
		go func() { close(entered); result <- gate.Wait(ctx) }()
		<-entered
		select {
		case err := <-result:
			t.Fatal("pending gate admitted dispatch", err)
		case <-time.After(5 * time.Millisecond):
		}
		if !gate.Release() || gate.Release() {
			t.Fatal("gate release was not one-shot")
		}
		if err := <-result; err != nil {
			t.Fatal("released waiter failed", err)
		}
		gate.Abort()
		if gate.Release() || !errors.Is(gate.Wait(ctx), ErrStartupDispatchAborted) {
			t.Fatal("abort revived gate or admitted a future dispatch")
		}
	})
	t.Run("abort-pending-and-zero-value", func(t *testing.T) {
		gate := new(StartupDispatchGate)
		result := make(chan error, 1)
		go func() { result <- gate.Wait(t.Context()) }()
		gate.Abort()
		if err := <-result; !errors.Is(err, ErrStartupDispatchAborted) || gate.Release() {
			t.Fatal("abort did not retire pending zero-value gate", err)
		}
		gate.Abort()
	})
	t.Run("cancel-does-not-release", func(t *testing.T) {
		gate := NewStartupDispatchGate()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := gate.Wait(ctx); !errors.Is(err, context.Canceled) {
			t.Fatal("wait ignored caller cancellation", err)
		}
		if !gate.Release() {
			t.Fatal("cancel changed ownership of gate")
		}
		if err := gate.Wait(ctx); !errors.Is(err, context.Canceled) {
			t.Fatal("release revived a cancelled dispatch", err)
		}
	})
}

func TestStartupDispatchGateCloseAbortsAndCleansExactResourcesOnce(t *testing.T) {
	gate := NewStartupDispatchGate()
	resource := &startupTestResource{}
	l := &Listener{startupGate: gate, tunIf: resource, tunStack: resource}
	result := make(chan error, 1)
	go func() { result <- gate.Wait(t.Context()) }()
	l.AbortStartupDispatch()
	if resource.closes.Load() != 0 || l.closed.Load() || gate.Release() {
		t.Fatal("explicit retirement closed resources or revived dispatch")
	}
	l.AbortStartupDispatch()
	var closers sync.WaitGroup
	for i := 0; i < 8; i++ {
		closers.Add(1)
		go func() { defer closers.Done(); _ = l.Close() }()
	}
	closers.Wait()
	if err := <-result; !errors.Is(err, ErrStartupDispatchAborted) || !l.closed.Load() || gate.Release() {
		t.Fatal("Close failed to abort pending dispatch", err)
	}
	// The fixture uses the same object for two independent fields; each field
	// is closed once by the original common.Close resource enumeration.
	if resource.closes.Load() != 2 {
		t.Fatal("gated Close repeated exact resource cleanup", resource.closes.Load())
	}
}

func TestStartupDispatchConstructedHookOrderAndFailure(t *testing.T) {
	for _, kind := range []string{"success", "error", "panic", "close-in-hook", "start-error", "start-panic"} {
		t.Run(kind, func(t *testing.T) {
			gate := NewStartupDispatchGate()
			resource := &startupTestResource{}
			if kind == "start-error" {
				resource.startErr = errors.New("controlled stack start failure")
			}
			resource.startPanic = kind == "start-panic"
			l := &Listener{startupGate: gate, tunIf: resource}
			calls := 0
			err := l.startConstructedStack(resource, func(actual *Listener) error {
				calls++
				if actual != l || actual.tunIf != resource || actual.tunStack != resource || resource.starts.Load() != 0 {
					t.Fatal("hook ran before actual construction or after Start")
				}
				switch kind {
				case "error":
					return errors.New("controlled source binding failure")
				case "panic":
					panic("private callback content must not be echoed")
				case "close-in-hook":
					return actual.Close()
				}
				return nil
			})
			if calls != 1 || (err == nil) != (kind == "success") {
				t.Fatal("hook/start outcome changed", calls, err)
			}
			if kind == "success" || kind == "start-error" || kind == "start-panic" {
				if resource.starts.Load() != 1 {
					t.Fatal("actual Start was not exactly once")
				}
			} else if resource.starts.Load() != 0 {
				t.Fatal("failed hook started business stack")
			}
			// Same rollback used by the constructor's existing deferred cleanup.
			if err != nil {
				_ = l.Close()
				if !errors.Is(gate.Wait(t.Context()), ErrStartupDispatchAborted) {
					t.Fatal("factory rollback left pending gate current")
				}
				if resource.closes.Load() != 2 {
					t.Fatal("failed hook/start did not close constructed resources exactly once", resource.closes.Load())
				}
			} else {
				if !gate.Release() {
					t.Fatal("successful construction did not retain owner's release")
				}
				_ = l.Close()
			}
		})
	}
}

func TestStartupDispatchFactoryEarlyFailureAbortsWithoutHook(t *testing.T) {
	gate := NewStartupDispatchGate()
	called := false
	l, err := NewWithStartupGate(LC.Tun{IncludeUIDRange: []string{"invalid-range"}}, &startupTestTunnel{}, gate,
		func(*Listener) error { called = true; return nil })
	if err == nil || l != nil || called || gate.Release() || !errors.Is(gate.Wait(t.Context()), ErrStartupDispatchAborted) {
		t.Fatal("early constructor failure left a live gate or invoked hook", err)
	}
}

func TestStartupDispatchHandlerNoDNSUDPOrICMPBypassOnAbort(t *testing.T) {
	for _, kind := range []string{"tcp", "tcp-dns", "udp-packet", "udp-dns", "udp-conn", "udp-conn-dns", "icmp-disabled"} {
		t.Run(kind, func(t *testing.T) {
			gate := NewStartupDispatchGate()
			gate.Abort()
			h := &ListenerHandler{startupGate: gate, DisableICMPForwarding: true,
				DnsAddrPorts: []netip.AddrPort{netip.MustParseAddrPort("127.0.0.1:53")}}
			meta := M.Metadata{Destination: M.ParseSocksaddr("127.0.0.1:443")}
			if kind == "tcp-dns" || kind == "udp-dns" || kind == "udp-conn-dns" {
				meta.Destination = M.ParseSocksaddr("127.0.0.1:53")
			}
			switch kind {
			case "tcp", "tcp-dns":
				if err := h.NewConnection(t.Context(), nil, meta); !errors.Is(err, ErrStartupDispatchAborted) {
					t.Fatal("TCP/DNS bypassed gate", err)
				}
			case "udp-packet", "udp-dns":
				packet := buf.NewSize(64)
				_, _ = packet.Write([]byte("original-not-copied"))
				called := false
				h.NewPacket(t.Context(), netip.AddrPort{}, packet, meta, func(N.PacketConn) N.PacketWriter {
					called = true
					return nil
				})
				if called || packet.Len() != 0 || packet.Cap() != 0 {
					t.Fatal("denied UDP reached DNS init or leaked retained original buffer")
				}
			case "udp-conn", "udp-conn-dns":
				if err := h.NewPacketConnection(t.Context(), nil, meta); !errors.Is(err, ErrStartupDispatchAborted) {
					t.Fatal("UDP association/DNS bypassed gate", err)
				}
			default:
				if _, err := h.PrepareConnection(N.NetworkICMP, M.Socksaddr{}, meta.Destination, nil, time.Second); !errors.Is(err, ErrStartupDispatchAborted) {
					t.Fatal("disabled/fake ICMP echo bypassed gate", err)
				}
			}
		})
	}
}

func TestStartupDispatchActualTCPHandlerWaitsThenUsesSameConnection(t *testing.T) {
	gate := NewStartupDispatchGate()
	tunnel := &startupTestTunnel{}
	base, err := sing.NewListenerHandler(sing.ListenerConfig{Tunnel: tunnel, Type: C.TUN})
	if err != nil {
		t.Fatal(err)
	}
	h := &ListenerHandler{ListenerHandler: base, startupGate: gate}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	result := make(chan error, 1)
	go func() {
		result <- h.NewConnection(t.Context(), left, M.Metadata{Destination: M.ParseSocksaddr("127.0.0.1:443")})
	}()
	select {
	case err := <-result:
		t.Fatal("pending TCP dispatch escaped before owner release", err)
	case <-time.After(5 * time.Millisecond):
	}
	if tunnel.tcp.Load() != 0 {
		t.Fatal("TCP reached original handler before release")
	}
	if !gate.Release() {
		t.Fatal("owner release rejected")
	}
	if err := <-result; err != nil || tunnel.tcp.Load() != 1 || tunnel.conn != left {
		t.Fatal("release copied/replaced/discarded original connection", err)
	}
	gate.Abort()
	if err := h.NewConnection(t.Context(), right, M.Metadata{}); !errors.Is(err, ErrStartupDispatchAborted) || tunnel.tcp.Load() != 1 {
		t.Fatal("post-release Abort admitted new connection", err)
	}
}

func TestUnderlayPauseDoesNotOpenStartupOrReleaseAnotherSession(t *testing.T) {
	var noListener *Listener
	if noListener.PauseForUnderlay() != nil || new(Listener).PauseForUnderlay() != nil {
		t.Fatal("missing listener or gate created a pause")
	}
	for _, action := range []string{"commit", "abort", "cancel", "withdraw"} {
		t.Run(action, func(t *testing.T) {
			g := NewStartupDispatchGate()
			l := &Listener{startupGate: g}
			if l.PauseForUnderlay() != nil || !g.Release() {
				t.Fatal("handoff interfered with startup")
			}
			p := l.PauseForUnderlay()
			if p == nil || l.PauseForUnderlay() != nil {
				t.Fatal("expected exactly one owner")
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- g.waitForUnderlay(ctx) }()
			awaitUnderlayWaiters(t, g, 1)
			switch action {
			case "commit":
				p.Finish(true)
			case "abort":
				l.AbortStartupDispatch()
			case "cancel":
				cancel()
			case "withdraw":
				p.Finish(false)
			}
			select {
			case err := <-done:
				if (err == nil) != (action == "commit") || action == "cancel" && !errors.Is(err, context.Canceled) {
					t.Fatal("unverified handoff", err)
				}
			case <-time.After(time.Second):
				t.Fatal("waiter stranded")
			}
			p.Finish(false)
			if g.waiters.Load() != 0 {
				t.Fatal("waiter leaked")
			}
			next := l.PauseForUnderlay()
			p.Finish(true)
			if action == "abort" {
				if next != nil || g.Wait(t.Context()) == nil {
					t.Fatal("aborted listener restarted")
				}
				return
			}
			if next == nil || g.handoff.Load() != next {
				t.Fatal("old completion released another handoff")
			}
			next.Finish(true)
		})
	}
}

func awaitUnderlayWaiters(t *testing.T, g *StartupDispatchGate, want int32) {
	t.Helper()
	until := time.Now().Add(time.Second)
	for g.waiters.Load() != want {
		if time.Now().After(until) {
			t.Fatalf("got %d waiters, want %d", g.waiters.Load(), want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestUnderlayRefreshNeedsCurrentListenerAndCommit(t *testing.T) {
	g := NewStartupDispatchGate()
	g.Release()
	l := &Listener{startupGate: g}
	first := l.PauseForUnderlay()
	first.RoutePublished()
	if l.PendingRouteRefresh() != nil || g.handoff.Load() != first {
		t.Fatal("an early publication bypassed the physical transaction")
	}
	first.RouteCommitted(true)
	done := make(chan error, 1)
	go func() { done <- g.waitForUnderlay(t.Context()) }()
	awaitUnderlayWaiters(t, g, 1)
	if l.PendingRouteRefresh() != first {
		t.Fatal("expected a bounded routing refresh")
	}
	next := l.PauseForUnderlay()
	if next == nil || !errors.Is(<-done, errUnderlayChanged) {
		t.Fatal("a new cutover must retire the old dispatch")
	}
	first.RoutePublished()
	next.RouteCommitted(false) // still waiting for the interrupted refresh
	if l.PendingRouteRefresh() != next || g.handoff.Load() != next {
		t.Fatal("stale callback released a replacement")
	}
	go func() { done <- g.waitForUnderlay(t.Context()) }()
	awaitUnderlayWaiters(t, g, 1)
	next.RoutePublished()
	if err := <-done; err != nil || l.PendingRouteRefresh() != nil {
		t.Fatal("valid publication did not release a waiting connection", err)
	}
	plain := l.PauseForUnderlay()
	plain.RouteCommitted(false)
	if g.handoff.Load() != nil {
		t.Fatal("a VPN without prior grants must resume on physical commit")
	}
}

func TestUnderlayRefreshFallbackAndAbort(t *testing.T) {
	g := NewStartupDispatchGate()
	g.Release()
	l := &Listener{startupGate: g}
	h := l.PauseForUnderlay()
	h.RouteCommitted(true)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := g.waitForUnderlay(ctx); err != nil || g.handoff.Load() != nil {
		t.Fatal("unavailable policy did not fall back to normal routing", err)
	}
	h = l.PauseForUnderlay()
	h.RouteCommitted(true)
	done := make(chan error, 1)
	go func() { done <- g.waitForUnderlay(t.Context()) }()
	awaitUnderlayWaiters(t, g, 1)
	g.Abort()
	h.RoutePublished()
	if !errors.Is(<-done, errUnderlayChanged) || l.PendingRouteRefresh() != nil {
		t.Fatal("closing the listener must cancel a pending refresh")
	}
}

func TestUnderlayPauseBoundedAdmission(t *testing.T) {
	g := NewStartupDispatchGate()
	g.Release()
	l := &Listener{startupGate: g}
	p := l.PauseForUnderlay()
	defer p.Finish(false)
	done := make(chan error, handoffLimit)
	for i := 0; i < handoffLimit; i++ {
		go func() { done <- g.waitForUnderlay(t.Context()) }()
	}
	awaitUnderlayWaiters(t, g, handoffLimit)
	if !errors.Is(g.waitForUnderlay(t.Context()), errUnderlayChanged) {
		t.Fatal("waiter limit ignored")
	}
	p.Finish(true)
	for i := 0; i < handoffLimit; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if g.waiters.Load() != 0 || g.waitForUnderlay(t.Context()) != nil {
		t.Fatal("committed route did not drain")
	}
}

func TestUnderlayPauseResumesOriginalTCPOnce(t *testing.T) {
	g := NewStartupDispatchGate()
	g.Release()
	l := &Listener{startupGate: g}
	p := l.PauseForUnderlay()
	defer p.Finish(false)
	target := &startupTestTunnel{}
	base, err := sing.NewListenerHandler(sing.ListenerConfig{Tunnel: target, Type: C.TUN})
	if err != nil {
		t.Fatal(err)
	}
	h := &ListenerHandler{ListenerHandler: base, startupGate: g}
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()
	done := make(chan error, 1)
	go func() {
		done <- h.NewConnection(t.Context(), client, M.Metadata{Destination: M.ParseSocksaddr("127.0.0.1:443")})
	}()
	awaitUnderlayWaiters(t, g, 1)
	if target.tcp.Load() != 0 {
		t.Fatal("dispatched ahead of physical route")
	}
	p.Finish(true)
	if err := <-done; err != nil || target.tcp.Load() != 1 || target.conn != client {
		t.Fatal("replaced the original socket", err)
	}
}

func TestStartupDispatchHandlerCancellationAndICMPDeadline(t *testing.T) {
	gate := NewStartupDispatchGate()
	h := &ListenerHandler{startupGate: gate, DisableICMPForwarding: true}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := h.NewConnection(ctx, nil, M.Metadata{}); !errors.Is(err, context.Canceled) {
		t.Fatal("TCP ignored original cancellation", err)
	}
	if err := h.NewPacketConnection(ctx, nil, M.Metadata{}); !errors.Is(err, context.Canceled) {
		t.Fatal("UDP association ignored original cancellation", err)
	}
	packet := buf.NewSize(16)
	_, _ = packet.Write([]byte("original"))
	h.NewPacket(ctx, netip.AddrPort{}, packet, M.Metadata{}, func(N.PacketConn) N.PacketWriter {
		t.Fatal("cancelled UDP initialized a writer")
		return nil
	})
	if packet.Cap() != 0 {
		t.Fatal("cancelled UDP leaked original buffer")
	}
	started := time.Now()
	if _, err := h.PrepareConnection(N.NetworkICMP, M.Socksaddr{}, M.Socksaddr{}, nil, 5*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("ICMP startup wait ignored its original deadline", err)
	}
	if time.Since(started) > time.Second {
		t.Fatal("bounded ICMP wait exceeded control budget")
	}
	gate.Abort()
}

type startupTestResource struct {
	starts, closes atomic.Int32
	startErr       error
	startPanic     bool
}

func (r *startupTestResource) Start() error {
	r.starts.Add(1)
	if r.startPanic {
		panic("private startup content must not be echoed")
	}
	return r.startErr
}
func (r *startupTestResource) Close() error { r.closes.Add(1); return nil }
func (*startupTestResource) Read([]byte) (int, error) {
	return 0, errors.New("no actual TUN read in control fixture")
}
func (*startupTestResource) Write(p []byte) (int, error) { return len(p), nil }

type startupTestTunnel struct {
	tcp  atomic.Int32
	conn net.Conn
}

func (t *startupTestTunnel) HandleTCPConn(conn net.Conn, _ *C.Metadata)        { t.conn = conn; t.tcp.Add(1) }
func (*startupTestTunnel) HandleUDPPacket(C.UDPPacket, *C.Metadata)            {}
func (*startupTestTunnel) NatTable() C.NatTable                                { return nil }
func (*startupTestTunnel) Providers() map[string]P.ProxyProvider               { return nil }
func (*startupTestTunnel) RuleProviders() map[string]P.RuleProvider            { return nil }
func (*startupTestTunnel) RuleUpdateCallback() *utils.Callback[P.RuleProvider] { return nil }

func TestStartupDispatchConcurrentReleaseAndAbortNeverReopen(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for wave := 0; wave < 100; wave++ {
		var gate StartupDispatchGate
		var wg sync.WaitGroup
		var released atomic.Int32
		for i := 0; i < 12; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := gate.Wait(ctx); err != nil && !errors.Is(err, ErrStartupDispatchAborted) {
					t.Errorf("waiter: %v", err)
				}
			}()
		}
		for i := 0; i < 6; i++ {
			wg.Add(2)
			go func() {
				defer wg.Done()
				if gate.Release() {
					released.Add(1)
				}
			}()
			go func() { defer wg.Done(); gate.Abort() }()
		}
		wg.Wait()
		if released.Load() > 1 || gate.Release() || !errors.Is(gate.Wait(ctx), ErrStartupDispatchAborted) {
			t.Fatalf("wave %d: gate reopened or released twice", wave)
		}
	}
}

func BenchmarkStartupDispatchReleased(b *testing.B) {
	var gate StartupDispatchGate
	if !gate.Release() {
		b.Fatal("startup")
	}
	ctx := context.Background()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if err := gate.Wait(ctx); err != nil {
				b.Error(err)
				return
			}
		}
	})
}
