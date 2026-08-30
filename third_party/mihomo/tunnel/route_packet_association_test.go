package tunnel_test

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/nat"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

type associationUDPPacket struct {
	local       net.Addr
	message     string
	replies     chan string
	dropped     chan struct{}
	diagnostics chan string
}

func (p *associationUDPPacket) Data() []byte        { return []byte(p.message) }
func (p *associationUDPPacket) LocalAddr() net.Addr { return p.local }
func (p *associationUDPPacket) Drop()               { close(p.dropped) }
func (p *associationUDPPacket) WriteBack(b []byte, source net.Addr) (int, error) {
	if p.diagnostics != nil {
		p.diagnostics <- fmt.Sprintf("writeback receiver_message=%q local=%s response=%q peer=%s", p.message, p.local, b, source)
	}
	p.replies <- string(b)
	return len(b), nil
}

type associationUDPProxy struct {
	C.Proxy
	opened chan C.PacketConn
	closed chan struct{}
	calls  atomic.Int32
}

func (p *associationUDPProxy) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	p.calls.Add(1)
	pc, err := p.Proxy.ListenPacketContext(ctx, m)
	if err != nil {
		return nil, err
	}
	wrapped := &catalogLocalUDPConn{PacketConn: pc, closed: p.closed}
	p.opened <- wrapped
	return wrapped, nil
}

// Real native entry -> rule resolution -> Direct adapters -> socket -> return
// path. The selector is an isolated test port, not Core catalog issuance. Its
// change must affect only the new association, even on a different IP family.
func TestUDPAssociationKeepsSelectedAdapterUntilNewSource(t *testing.T) {
	for _, family := range []string{"udp4", "udp6"} {
		t.Run(family, func(t *testing.T) {
			address := "127.0.0.1:0"
			if family == "udp6" {
				address = "[::1]:0"
			}
			server, err := net.ListenPacket(family, address)
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			_ = server.SetDeadline(time.Now().Add(5 * time.Second))
			peer := server.LocalAddr().(*net.UDPAddr).AddrPort()
			oldProxies, oldProviders, oldRules, oldRuleProviders, oldMode := Proxies(), Providers(), Rules(), RuleProviders(), Mode()
			oldHosts, oldSystemHosts := resolver.DefaultHosts, resolver.UseSystemHosts
			oldStatus, oldProcess, oldSniff := Status(), FindProcessMode(), IsSniffing()
			t.Cleanup(func() {
				ClearRouteResolutionSelector()
				ClearRouteAttemptObserver()
				UpdateRules(oldRules, nil, oldRuleProviders)
				UpdateProxies(oldProxies, oldProviders)
				SetMode(oldMode)
				resolver.DefaultHosts, resolver.UseSystemHosts = oldHosts, oldSystemHosts
				SetFindProcessMode(oldProcess)
				SetSniffing(oldSniff)
				switch oldStatus {
				case Running:
					OnRunning()
				case Inner:
					OnInnerLoading()
				default:
					OnSuspend()
				}
			})
			OnRunning()
			SetMode(Rule)
			SetFindProcessMode(process.FindProcessOff)
			SetSniffing(false)
			const host = "association.invalid"
			resolver.DefaultHosts, resolver.UseSystemHosts = resolver.NewHosts(trie.New[resolver.HostValue]()), false
			if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{peer.Addr()}}); err != nil {
				t.Fatal(err)
			}
			makeProxy := func(name string) *associationUDPProxy {
				return &associationUDPProxy{
					Proxy:  adapter.NewProxy(outbound.NewDirectWithOption(outbound.DirectOption{Name: name})),
					opened: make(chan C.PacketConn, 2), closed: make(chan struct{}),
				}
			}
			a, b := makeProxy("PATH-A"), makeProxy("PATH-B")
			UpdateProxies(map[string]C.Proxy{"PATH-A": a, "PATH-B": b}, nil)
			UpdateRules([]C.Rule{RC.NewDomain(host, "PATH-A")}, nil, nil)
			var alternate atomic.Bool
			var selections atomic.Int32
			SetRouteResolutionSelector(func(RouteResolution) RouteResolutionSelection {
				selections.Add(1)
				name, generation := "PATH-A", uint64(1)
				if alternate.Load() {
					name, generation = "PATH-B", 2
				}
				return RouteResolutionSelection{Adapter: name, Enforce: true, OwnerEpoch: "owner:udp", SnapshotGeneration: generation,
					ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli(), PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64),
					TargetScopeIdentity: "sha256:" + strings.Repeat("b", 64), TargetScopeEpoch: 1}
			})
			events := make(chan RouteAttemptObservation, 16)
			if err := SetRouteAttemptObserver(func(e RouteAttemptObservation) { events <- e }); err != nil {
				t.Fatal(err)
			}
			served := make(chan error, 1)
			diagnostics := make(chan string, 16)
			go func() {
				var first string
				for i, want := range []string{"first", "held", "new"} {
					data := make([]byte, 64)
					n, source, err := server.ReadFrom(data)
					if err != nil {
						diagnostics <- fmt.Sprintf("server read step=%d want=%q error=%v", i, want, err)
						served <- err
						return
					}
					diagnostics <- fmt.Sprintf("server read step=%d want=%q payload=%q source=%s first_source=%s", i, want, data[:n], source, first)
					if string(data[:n]) != want || i == 1 && source.String() != first || i == 2 && source.String() == first {
						served <- fmt.Errorf("unexpected packet/source step=%d want=%q got=%q source=%s first_source=%s", i, want, data[:n], source, first)
						return
					}
					if i == 0 {
						first = source.String()
					}
					if _, err := server.WriteTo([]byte("reply:"+want), source); err != nil {
						served <- err
						return
					}
				}
				served <- nil
			}()
			send := func(message string, sourcePort int) {
				t.Helper()
				p := &associationUDPPacket{local: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: sourcePort}, message: message,
					replies: make(chan string, 1), dropped: make(chan struct{}), diagnostics: diagnostics}
				metadata := &C.Metadata{NetWork: C.UDP, Type: C.TUN, Host: host, DstIP: peer.Addr(), DstPort: peer.Port()}
				t.Logf("send message=%q local=%s metadata_source=%s source_valid=%t", message, p.local, metadata.SourceAddress(), metadata.SourceValid())
				Tunnel.HandleUDPPacket(p, metadata)
				select {
				case got := <-p.replies:
					if got != "reply:"+message {
						t.Fatal(got)
					}
					select {
					case <-p.dropped:
					case <-time.After(time.Second):
						t.Fatal("sender did not finish processing the packet")
					}
				case <-time.After(3 * time.Second):
					for len(diagnostics) > 0 {
						t.Log(<-diagnostics)
					}
					t.Logf("timeout message=%q selections=%d path_a_calls=%d path_b_calls=%d", message, selections.Load(), a.calls.Load(), b.calls.Load())
					select {
					case err := <-served:
						t.Logf("server completed with error=%v", err)
					default:
						t.Log("server has not completed")
					}
					t.Fatalf("real UDP response missing for %q", message)
				}
			}
			cleanupProxy := func(p *associationUDPProxy, sourcePort int) {
				t.Helper()
				select {
				case pc := <-p.opened:
					t.Cleanup(func() {
						_ = pc.Close()
						select {
						case <-p.closed:
						case <-time.After(time.Second):
							t.Error("association did not close")
						}
						// The two family fixtures reuse these source keys. Wait for
						// the reader to retire its NAT entry as well as the socket.
						table := Tunnel.NatTable().(*nat.Table)
						key := (&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: sourcePort}).String()
						for deadline := time.Now().Add(time.Second); ; {
							if _, _, exists := table.LoadNativeSource(key); !exists {
								return
							}
							if time.Now().After(deadline) {
								t.Errorf("association for %s did not leave NAT", key)
								return
							}
							time.Sleep(time.Millisecond)
						}
					})
				case <-time.After(time.Second):
					t.Fatal("adapter connection missing")
				}
			}
			send("first", 33001)
			cleanupProxy(a, 33001)
			alternate.Store(true)
			send("held", 33001)
			if selections.Load() != 1 || a.calls.Load() != 1 || b.calls.Load() != 0 {
				t.Fatal("existing association changed adapters")
			}
			send("new", 33002)
			cleanupProxy(b, 33002)
			if err := <-served; err != nil {
				t.Fatal(err)
			}
			if selections.Load() != 2 || a.calls.Load() != 1 || b.calls.Load() != 1 {
				t.Fatal("new association did not use new plan exactly once")
			}
			var settled []RouteAttemptObservation
			for len(events) > 0 {
				e := <-events
				if e.Stage == "settled" {
					settled = append(settled, e)
				}
			}
			if len(settled) != 2 {
				t.Fatalf("expected one receipt per association: %+v", settled)
			}
			for i, e := range settled {
				want := []string{"PATH-A", "PATH-B"}[i]
				if e.Disposition != "bidirectional_datagram" || e.ActualAdapter != want || e.CandidateAdapter != want || e.PlanGeneration != uint64(i+1) || e.Host != host || e.DestinationIP != peer.Addr().String() {
					t.Fatalf("incorrect native association fact: %+v", e)
				}
			}
		})
	}
}
