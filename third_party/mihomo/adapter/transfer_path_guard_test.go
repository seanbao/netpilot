package adapter

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
)

// This is a typed restriction fixture, not an enhancement grant. The actual
// Proxy TCP/UDP wrappers and counted loopback delegates execute below.
type adapterTransferGuard struct {
	expected []string
	tcpOnly  bool
	retired  atomic.Bool
	calls    atomic.Int32
}

func (*adapterTransferGuard) Allows(*C.Metadata) bool {
	panic("actual traversal must not re-peek a mutable native group")
}

func (a *adapterTransferGuard) CheckChain(m *C.Metadata, chain []string, terminal bool) bool {
	a.calls.Add(1)
	if a.retired.Load() || m == nil || a.tcpOnly && m.NetWork != C.TCP || len(chain) > len(a.expected) || terminal && len(chain) != len(a.expected) {
		return false
	}
	for i, name := range chain {
		if name != a.expected[i] {
			return false
		}
	}
	return true
}

type adapterTransferDelegate struct {
	*outbound.Base
	peer, bind         string
	tcpCalls, udpCalls atomic.Int32
}

func newAdapterTransferDelegate(name, peer string) *adapterTransferDelegate {
	return &adapterTransferDelegate{Base: outbound.NewBase(outbound.BaseOption{Name: name, Type: C.Direct, UDP: true}), peer: peer, bind: "127.0.0.1:0"}
}

func (p *adapterTransferDelegate) DialContext(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
	p.tcpCalls.Add(1)
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp4", p.peer)
	if err != nil {
		return nil, err
	}
	return outbound.NewConn(conn, p), nil
}

func (p *adapterTransferDelegate) ListenPacketContext(ctx context.Context, _ *C.Metadata) (C.PacketConn, error) {
	p.udpCalls.Add(1)
	pc, err := (&net.ListenConfig{}).ListenPacket(ctx, "udp4", p.bind)
	if err != nil {
		return nil, err
	}
	return outbound.NewPacketConn(pc, p), nil
}

type adapterTransferGroup struct {
	*outbound.Base
	child              C.Proxy
	tcpCalls, udpCalls atomic.Int32
}

func (p *adapterTransferGroup) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	p.tcpCalls.Add(1)
	return p.child.DialContext(ctx, m)
}
func (p *adapterTransferGroup) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	p.udpCalls.Add(1)
	return p.child.ListenPacketContext(ctx, m)
}

func adapterTransferLoopbackPeer(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("loopback listener did not settle")
		}
	})
	return listener.Addr().String()
}

func TestProxyTransferGuardTCPUDPSymmetricBeforeAllocation(t *testing.T) {
	peer := adapterTransferLoopbackPeer(t)
	for _, network := range []C.NetWork{C.TCP, C.UDP} {
		for _, scenario := range []string{"valid", "missing_guard", "retired", "wrong_member", "wrong_chain", "tcp_only_restriction", "cancelled", "deadline"} {
			t.Run(network.String()+"/"+scenario, func(t *testing.T) {
				leafName, rootName := "leaf", "root"
				if scenario == "wrong_member" {
					leafName = "wrong-leaf"
				}
				if scenario == "wrong_chain" {
					rootName = "wrong-root"
				}
				leaf := newAdapterTransferDelegate(leafName, peer)
				group := &adapterTransferGroup{Base: outbound.NewBase(outbound.BaseOption{Name: rootName, Type: C.Selector, UDP: true}), child: &Proxy{ProxyAdapter: leaf}}
				proxy := &Proxy{ProxyAdapter: group}
				gate := &adapterTransferGuard{expected: []string{"root", "leaf"}, tcpOnly: scenario == "tcp_only_restriction"}
				gate.retired.Store(scenario == "retired")
				m := &C.Metadata{NetWork: network, RouteTransferPathAdmission: gate}
				if scenario == "missing_guard" {
					// Flags and labels are not a typed restriction/capability. This
					// adapter foundation must not rewrite ordinary native routing.
					m.RouteTransferPathAdmission = nil
					m.RoutePlanEnforced = true
					m.RouteOwnerEpoch = "counterfeit-owner-label"
				}
				ctx, cancel := context.WithCancel(context.Background())
				wantContext := error(nil)
				if scenario == "cancelled" {
					cancel()
					wantContext = context.Canceled
				}
				if scenario == "deadline" {
					cancel()
					ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
					wantContext = context.DeadlineExceeded
				}
				defer cancel()
				var err error
				var allocated bool
				if network == C.TCP {
					conn, dialErr := proxy.DialContext(ctx, m)
					err, allocated = dialErr, conn != nil
					if conn != nil {
						_ = conn.Close()
					}
				} else {
					pc, listenErr := proxy.ListenPacketContext(ctx, m)
					err, allocated = listenErr, pc != nil
					if pc != nil {
						_ = pc.Close()
					}
				}
				allowed := scenario == "valid" || scenario == "missing_guard" || scenario == "tcp_only_restriction" && network == C.TCP
				calls, groupCalls := leaf.tcpCalls.Load()+leaf.udpCalls.Load(), group.tcpCalls.Load()+group.udpCalls.Load()
				if allowed {
					if err != nil || !allocated || calls != 1 || groupCalls != 1 {
						t.Fatalf("valid/native allocation lost: allocated=%t leaf=%d group=%d err=%v", allocated, calls, groupCalls, err)
					}
					if scenario == "missing_guard" && gate.calls.Load() != 0 || scenario != "missing_guard" && gate.calls.Load() != 2 {
						t.Fatal("typed restriction callback count differs", gate.calls.Load())
					}
				} else {
					if allocated || calls != 0 || !errors.Is(err, C.ErrTransferPathChanged) {
						t.Fatalf("restriction allocated business socket: allocated=%t leaf=%d err=%v", allocated, calls, err)
					}
					if wantContext != nil && (!errors.Is(err, wantContext) || gate.calls.Load() != 0 || groupCalls != 0) {
						t.Fatal("caller cancellation touched delegate or lost control identity", err)
					}
					if scenario == "wrong_member" && (groupCalls != 1 || gate.calls.Load() != 2) {
						t.Fatal("actual child boundary was not checked", groupCalls, gate.calls.Load())
					}
					if (scenario == "retired" || scenario == "wrong_chain" || scenario == "tcp_only_restriction") && groupCalls != 0 {
						t.Fatal("invalid root restriction entered group delegate")
					}
				}
				if network == C.TCP && leaf.udpCalls.Load() != 0 || network == C.UDP && leaf.tcpCalls.Load() != 0 {
					t.Fatal("guard changed transport")
				}
			})
		}
	}
}

func TestProxyTransferGuardRetirementBetweenRootAndActualMember(t *testing.T) {
	peer := adapterTransferLoopbackPeer(t)
	for _, network := range []C.NetWork{C.TCP, C.UDP} {
		t.Run(network.String(), func(t *testing.T) {
			gate := &adapterTransferGuard{expected: []string{"root", "leaf"}}
			leaf := newAdapterTransferDelegate("leaf", peer)
			root := &adapterRetiringGroup{adapterTransferGroup: adapterTransferGroup{Base: outbound.NewBase(outbound.BaseOption{Name: "root", Type: C.Selector, UDP: true}), child: &Proxy{ProxyAdapter: leaf}}, retire: func() { gate.retired.Store(true) }}
			proxy := &Proxy{ProxyAdapter: root}
			m := &C.Metadata{NetWork: network, RouteTransferPathAdmission: gate}
			var err error
			if network == C.TCP {
				conn, e := proxy.DialContext(context.Background(), m)
				err = e
				if conn != nil {
					_ = conn.Close()
					t.Fatal("retired TCP socket escaped")
				}
			} else {
				pc, e := proxy.ListenPacketContext(context.Background(), m)
				err = e
				if pc != nil {
					_ = pc.Close()
					t.Fatal("retired UDP socket escaped")
				}
			}
			if !errors.Is(err, C.ErrTransferPathChanged) || gate.calls.Load() != 2 || leaf.tcpCalls.Load() != 0 || leaf.udpCalls.Load() != 0 {
				t.Fatal("retirement after admitted group allocated at actual leaf", err)
			}
		})
	}
}

type adapterRetiringGroup struct {
	adapterTransferGroup
	retire func()
}

func (p *adapterRetiringGroup) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	p.retire()
	return p.adapterTransferGroup.DialContext(ctx, m)
}
func (p *adapterRetiringGroup) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	p.retire()
	return p.adapterTransferGroup.ListenPacketContext(ctx, m)
}

func TestProxyTransferGuardNativeDirectUDPWithoutRestriction(t *testing.T) {
	// The ordinary built-in direct adapter still creates its native loopback
	// association when no typed restriction is installed. No packet is sent.
	proxy := &Proxy{ProxyAdapter: outbound.NewDirect()}
	m := &C.Metadata{NetWork: C.UDP, DstIP: netip.MustParseAddr("127.0.0.1"), DstPort: 9}
	pc, err := proxy.ListenPacketContext(context.Background(), m)
	if err != nil || pc == nil {
		t.Fatal("native direct UDP no-guard behavior changed", err)
	}
	defer pc.Close()
	if len(pc.Chains()) != 1 || !strings.EqualFold(pc.Chains()[0], "DIRECT") {
		t.Fatal("native direct chain changed", pc.Chains())
	}
}
