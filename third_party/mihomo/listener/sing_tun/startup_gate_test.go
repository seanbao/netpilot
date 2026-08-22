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
