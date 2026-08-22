package dialer_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	D "github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
)

type resolvedTestResolver struct {
	resolver.Resolver
	ips []netip.Addr
}

// This is a restriction-plumbing fixture, not a native scope permit. Native
// scope issuance rejects UDP entirely until association-use is implemented.
type packetRestriction struct{}

func (g *packetRestriction) CheckAdapter(ctx context.Context, _ *C.Metadata, _ C.ProxyAdapter, _ C.NetWork) (context.Context, error) {
	return ctx, nil
}
func (g *packetRestriction) CheckDirectDestination(_ context.Context, _ *C.Metadata, address netip.Addr, _ C.NetWork) error {
	if !address.Unmap().IsGlobalUnicast() || address.Unmap().IsPrivate() || address.Unmap().IsLoopback() {
		return C.ErrScopedExecutionRevoked
	}
	return nil
}

func TestScopedResolvedDestinationDirectUDPLateDNSBeforeAllocationOrdinaryUnchanged(t *testing.T) {
	resolvedTestPreserve(t)
	oldResolver := resolver.DirectHostResolver
	t.Cleanup(func() { resolver.DirectHostResolver = oldResolver })
	resolver.DirectHostResolver = &resolvedTestResolver{ips: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}
	var allocated atomic.Int32
	D.DefaultSocketHook = func(string, string, syscall.RawConn) error { allocated.Add(1); return nil }
	restriction := &packetRestriction{}
	m := &C.Metadata{NetWork: C.UDP, Type: C.INNER, Host: "late-private.example", DstIP: netip.MustParseAddr("192.0.2.90"), DstPort: 443, RouteScopedExecution: restriction}
	direct := outbound.NewDirect()
	ctx := C.WithScopedExecutionGuard(context.Background(), restriction)
	conn, err := direct.ListenPacketContext(ctx, m)
	if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) || allocated.Load() != 0 || m.DstIP != netip.MustParseAddr("127.0.0.1") {
		t.Fatal("late Direct UDP private IP allocated a socket", err, allocated.Load(), m.DstIP)
	}
	ordinary := m.Clone()
	ordinary.RouteScopedExecution = nil
	conn, err = direct.ListenPacketContext(context.Background(), ordinary)
	if err != nil || conn == nil {
		t.Fatal("ordinary Direct UDP changed", err)
	}
	defer conn.Close()
	if allocated.Load() != 1 {
		t.Fatal("ordinary native UDP did not allocate exactly once", allocated.Load())
	}
}

func (r *resolvedTestResolver) Invalid() bool { return true }
func (r *resolvedTestResolver) LookupIP(context.Context, string) ([]netip.Addr, error) {
	return r.ips, nil
}
func (r *resolvedTestResolver) LookupIPv4(context.Context, string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, ip := range r.ips {
		if ip.Unmap().Is4() {
			out = append(out, ip)
		}
	}
	return out, nil
}
func (r *resolvedTestResolver) LookupIPv6(context.Context, string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, ip := range r.ips {
		if ip.Is6() {
			out = append(out, ip)
		}
	}
	return out, nil
}

type resolvedTestGuard struct {
	check func(context.Context, string, netip.Addr, string, bool) error
}

func (g *resolvedTestGuard) CheckResolvedDestination(ctx context.Context, n string, ip netip.Addr, p string, lazy bool) error {
	return g.check(ctx, n, ip, p, lazy)
}

func resolvedTestPreserve(t *testing.T) {
	t.Helper()
	oldConcurrent, oldV6, oldIP4P, oldTFO, oldHook := D.GetTcpConcurrent(), resolver.DisableIPv6, resolver.GetIP4PEnable(), D.DisableTFO, D.DefaultSocketHook
	t.Cleanup(func() {
		D.SetTcpConcurrent(oldConcurrent)
		resolver.DisableIPv6 = oldV6
		resolver.SetIP4PEnable(oldIP4P)
		D.DisableTFO = oldTFO
		D.DefaultSocketHook = oldHook
	})
	resolver.DisableIPv6 = false
	D.DisableTFO = false
	D.DefaultSocketHook = nil
}

func TestScopedResolvedDestinationSerialParallelAndCustomBeforeSocket(t *testing.T) {
	resolvedTestPreserve(t)
	denied := errors.New("final IP denied")
	for _, parallel := range []bool{false, true} {
		for _, network := range []string{"tcp", "tcp4", "tcp6"} {
			t.Run(network+"/parallel="+strconv.FormatBool(parallel), func(t *testing.T) {
				D.SetTcpConcurrent(parallel)
				var allocations, checks atomic.Int32
				guard := &resolvedTestGuard{check: func(_ context.Context, _ string, ip netip.Addr, _ string, _ bool) error {
					checks.Add(1)
					if !ip.IsLoopback() {
						t.Error("unexpected final address", ip)
					}
					return denied
				}}
				custom := D.NetDialerFunc(func(context.Context, string, string) (net.Conn, error) {
					allocations.Add(1)
					a, b := net.Pipe()
					b.Close()
					return a, nil
				})
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				conn, err := D.DialContext(ctx, network, "guard.example:443", D.WithResolver(&resolvedTestResolver{ips: []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::1")}}), D.WithNetDialer(custom), D.WithResolvedDestinationGuard(guard))
				if conn != nil || !errors.Is(err, denied) || allocations.Load() != 0 || checks.Load() == 0 {
					t.Fatal("resolved restriction missed actual custom socket path", err, allocations.Load(), checks.Load())
				}
			})
		}
	}
}

func TestScopedResolvedDestinationIPv4MappedAndFinalIP4P(t *testing.T) {
	resolvedTestPreserve(t)
	denied := errors.New("final IP denied")
	resolver.SetIP4PEnable(true)
	encoded := [16]byte{0x20, 1}
	encoded[10], encoded[11], encoded[12], encoded[15] = 0x11, 0x5b, 127, 1
	for _, test := range []struct {
		ip   netip.Addr
		port string
	}{{netip.MustParseAddr("::ffff:127.0.0.1"), "443"}, {netip.AddrFrom16(encoded), "4443"}} {
		var custom atomic.Int32
		guard := &resolvedTestGuard{check: func(_ context.Context, _ string, ip netip.Addr, port string, _ bool) error {
			if ip != netip.MustParseAddr("127.0.0.1") || port != test.port {
				t.Error("guard ran before final IP/port conversion", ip, port)
			}
			return denied
		}}
		conn, err := D.DialContext(context.Background(), "tcp", "guard.example:443", D.WithResolver(&resolvedTestResolver{ips: []netip.Addr{test.ip}}), D.WithResolvedDestinationGuard(guard), D.WithNetDialer(D.NetDialerFunc(func(context.Context, string, string) (net.Conn, error) {
			custom.Add(1)
			return nil, errors.New("allocated")
		})))
		if conn != nil || !errors.Is(err, denied) || custom.Load() != 0 {
			t.Fatal("final transformed private destination dialed", err)
		}
	}
}

func TestScopedResolvedDestinationTFODeclinesBeforeDeferredSocketOrdinaryUnchanged(t *testing.T) {
	resolvedTestPreserve(t)
	D.SetTcpConcurrent(false)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var accepted atomic.Int32
	payload := make(chan byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		accepted.Add(1)
		one := []byte{0}
		if _, err := io.ReadFull(conn, one); err == nil {
			payload <- one[0]
		}
	}()
	denied := errors.New("scoped lazy TFO unsupported")
	guard := &resolvedTestGuard{check: func(_ context.Context, _ string, _ netip.Addr, _ string, lazy bool) error {
		if !lazy {
			t.Error("TFO was not marked deferred")
		}
		return denied
	}}
	ctx, cancel := context.WithCancel(context.Background())
	conn, err := D.DialContext(ctx, "tcp4", ln.Addr().String(), D.WithTFO(true), D.WithResolvedDestinationGuard(guard))
	cancel()
	if conn != nil || !errors.Is(err, denied) || accepted.Load() != 0 {
		t.Fatal("scoped TFO leaked a deferred connection", err)
	}
	ordinary, err := D.DialContext(context.Background(), "tcp4", ln.Addr().String(), D.WithTFO(true))
	if err != nil {
		t.Fatal("ordinary TFO changed", err)
	}
	defer ordinary.Close()
	if accepted.Load() != 0 {
		t.Fatal("ordinary native TFO lost lazy behavior")
	}
	if _, err := ordinary.Write([]byte{'x'}); err != nil {
		t.Fatal("ordinary TFO first write changed", err)
	}
	select {
	case got := <-payload:
		if got != 'x' {
			t.Fatal("ordinary TFO payload changed")
		}
	case <-time.After(time.Second):
		t.Fatal("ordinary TFO did not allocate on first write")
	}
}
