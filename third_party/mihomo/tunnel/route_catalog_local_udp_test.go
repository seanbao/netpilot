package tunnel_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

type catalogLocalUDPPacket struct {
	local    net.Addr
	response chan string
}

func (p *catalogLocalUDPPacket) Data() []byte        { return []byte("original-local-datagram") }
func (p *catalogLocalUDPPacket) LocalAddr() net.Addr { return p.local }
func (p *catalogLocalUDPPacket) Drop()               {}
func (p *catalogLocalUDPPacket) WriteBack(b []byte, _ net.Addr) (int, error) {
	p.response <- string(b)
	return len(b), io.EOF // End the real packet session after its one response.
}

type catalogLocalUDPConn struct {
	C.PacketConn
	once   sync.Once
	closed chan struct{}
}

func (c *catalogLocalUDPConn) Close() error {
	err := c.PacketConn.Close()
	c.once.Do(func() { close(c.closed) })
	return err
}

type catalogLocalUDPProxy struct {
	C.Proxy
	name     string
	calls    atomic.Int32
	metadata chan *C.Metadata
	closed   chan struct{}
}

func (p *catalogLocalUDPProxy) Name() string { return p.name }
func (p *catalogLocalUDPProxy) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	p.calls.Add(1)
	pc, err := p.Proxy.ListenPacketContext(ctx, m)
	if err != nil {
		return nil, err
	}
	p.metadata <- m.Clone()
	return &catalogLocalUDPConn{PacketConn: pc, closed: p.closed}, nil
}

func TestUDPCatalogFakeIPHostsLocalKeepsOriginalPacketPath(t *testing.T) {
	oldProxies, oldProviders, oldRules, oldRuleProviders, oldMode := Proxies(), Providers(), Rules(), RuleProviders(), Mode()
	t.Cleanup(func() {
		ClearRouteResolutionSelector()
		UpdateRules(oldRules, nil, oldRuleProviders)
		UpdateProxies(oldProxies, oldProviders)
		SetMode(oldMode)
	})
	SetMode(Rule)
	const host = "local-udp.example"
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	_ = server.SetDeadline(time.Now().Add(3 * time.Second))
	served := make(chan error, 1)
	go func() {
		b := make([]byte, 64)
		n, addr, err := server.ReadFrom(b)
		if err == nil && string(b[:n]) != "original-local-datagram" {
			err = fmt.Errorf("wrong datagram: %q", b[:n])
		}
		if err == nil {
			_, err = server.WriteTo([]byte("original-local-response"), addr)
		}
		served <- err
	}()
	makeProxy := func(name string) *catalogLocalUDPProxy {
		return &catalogLocalUDPProxy{Proxy: adapter.NewProxy(outbound.NewDirect()), name: name, metadata: make(chan *C.Metadata, 1), closed: make(chan struct{})}
	}
	original, alternate := makeProxy("ORIGINAL"), makeProxy("ALTERNATE")
	UpdateProxies(map[string]C.Proxy{"ORIGINAL": original, "ALTERNATE": alternate}, nil)
	UpdateRules([]C.Rule{RC.NewDomain(host, "ORIGINAL")}, nil, nil)
	oldHosts, oldSystemHosts, oldMapper := resolver.DefaultHosts, resolver.UseSystemHosts, resolver.DefaultHostMapper
	oldStatus, oldProcess, oldSniff := Status(), FindProcessMode(), IsSniffing()
	t.Cleanup(func() {
		resolver.DefaultHosts, resolver.UseSystemHosts, resolver.DefaultHostMapper = oldHosts, oldSystemHosts, oldMapper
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
	SetFindProcessMode(process.FindProcessOff)
	SetSniffing(false)
	resolver.DefaultHosts, resolver.UseSystemHosts = resolver.NewHosts(trie.New[resolver.HostValue]()), false
	resolver.DefaultHostMapper = &dialIdentityMapper{evidence: resolver.HostMappingEvidence{Host: host, Source: "fake_ip", Confidence: "current_mapping", DestinationIsFakeIP: true}}
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}); err != nil {
		t.Fatal(err)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		if r.DestinationIP != "127.0.0.1" || r.Host != host || r.OriginalAdapter != "ORIGINAL" {
			t.Errorf("existing hosts must resolve fake-IP before the original UDP rule match: %+v", r)
		}
		return RouteResolutionSelection{Adapter: "ALTERNATE", Enforce: true, SnapshotGeneration: 7, ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli(),
			PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64), CatalogIdentitySHA256: "sha256:" + strings.Repeat("b", 64), TemplateIdentitySHA256: "sha256:" + strings.Repeat("c", 64),
			RuleSpace: r.RuleSpace, RuleIndex: r.RuleIndex, RuleIndexKnown: true, NativeEpoch: r.AuthoritySource.NativeEpoch, RuleRevision: r.AuthoritySource.RuleRevision, ProxyRevision: r.AuthoritySource.ProxyRevision}
	})
	packet := &catalogLocalUDPPacket{local: &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: server.LocalAddr().(*net.UDPAddr).Port}, response: make(chan string, 1)}
	metadata := &C.Metadata{NetWork: C.UDP, Type: C.TUN, DstIP: netip.MustParseAddr("198.18.0.4"), DstPort: uint16(server.LocalAddr().(*net.UDPAddr).Port)}
	Tunnel.HandleUDPPacket(packet, metadata)
	select {
	case response := <-packet.response:
		if response != "original-local-response" {
			t.Fatalf("wrong response: %q", response)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("original local UDP access interrupted")
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	selected := original
	if alternate.calls.Load() > 0 {
		selected = alternate
	}
	select {
	case <-selected.closed:
	case <-time.After(time.Second):
		t.Fatal("UDP session did not close")
	}
	got := <-selected.metadata
	if target := got.RouteTargetIdentity(); target.Host != host || target.HostSource != "fake_ip" || target.HostConfidence != "current_mapping" || target.OriginalIP != "198.18.0.4" || !target.DestinationIsFakeIP || target.DNSValidUntilUnixMS != 0 {
		t.Fatalf("restoring original UDP path changed fake-IP provenance: %+v", target)
	}
	if original.calls.Load() != 1 || alternate.calls.Load() != 0 || got.RouteOriginalAdapter != "ORIGINAL" || got.DstIP.String() != "127.0.0.1" || got.RoutePlanGeneration != 0 || got.RouteCatalogIdentitySHA256 != "" || !got.RoutePlanEnforced || !got.RoutePlanSourceBound || got.RoutePlanValidUntilUnixMS <= time.Now().UnixMilli() {
		t.Fatalf("UDP entered an adaptive path or discarded original fences: original=%d alternate=%d metadata=%+v", original.calls.Load(), alternate.calls.Load(), got)
	}
}
