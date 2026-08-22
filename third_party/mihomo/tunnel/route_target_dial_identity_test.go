package tunnel_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/process"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/sniffer"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	CS "github.com/metacubex/mihomo/constant/sniffer"
	M_DNS "github.com/metacubex/mihomo/dns"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	D "github.com/miekg/dns"
)

type dialIdentityMapper struct {
	resolver.Enhancer
	evidence resolver.HostMappingEvidence
}

func TestUDPHostsPureDirectPacketKeepsPinnedAddress(t *testing.T) {
	server, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	_ = server.SetDeadline(time.Now().Add(3 * time.Second))
	served := make(chan error, 1)
	go func() {
		buffer := make([]byte, 64)
		n, peer, err := server.ReadFrom(buffer)
		if err == nil {
			if string(buffer[:n]) != "one-datagram" {
				err = fmt.Errorf("unexpected datagram: %q", buffer[:n])
			} else {
				_, err = server.WriteTo([]byte("one-response"), peer)
			}
		}
		served <- err
	}()
	address := server.LocalAddr().(*net.UDPAddr)
	metadata := &C.Metadata{NetWork: C.UDP, DNSMode: C.DNSHosts, Host: "pinned-udp.invalid", DstIP: netip.MustParseAddr("127.0.0.1"), DstPort: uint16(address.Port),
		RouteTargetHostSource: "hosts", RouteTargetHostConfidence: "corroborated", RouteTargetOriginalIP: "127.0.0.1", RouteTargetDNSValidUntilUnixMS: 1234}
	want := metadata.RouteTargetIdentity()
	dial := metadata.Pure()
	// Use the actual UDP adapter call used by the tunnel. The invalid hostname
	// cannot supply the destination if Pure accidentally restores the dial host.
	pc, err := outbound.NewDirect().ListenPacketContext(context.Background(), dial)
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	_ = pc.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := pc.WriteTo([]byte("one-datagram"), dial.UDPAddr()); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 64)
	n, _, err := pc.ReadFrom(buffer)
	if err != nil || string(buffer[:n]) != "one-response" {
		t.Fatalf("UDP response=%q err=%v", buffer[:n], err)
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	if dial.Host != "" || dial.DstIP != metadata.DstIP || dial.RouteTargetIdentity() != want || metadata.Host != "pinned-udp.invalid" {
		t.Fatal("UDP identity changed address pinning or DNS evidence")
	}
}

func (*dialIdentityMapper) FakeIPEnabled() bool                      { return true }
func (*dialIdentityMapper) MappingEnabled() bool                     { return true }
func (m *dialIdentityMapper) FindHostByIP(netip.Addr) (string, bool) { return m.evidence.Host, true }
func (m *dialIdentityMapper) FindHostMappingByIP(netip.Addr) resolver.HostMappingEvidence {
	return m.evidence
}

func (*dialIdentityMapper) IsFakeIP(ip netip.Addr) bool {
	return netip.MustParsePrefix("198.18.0.0/16").Contains(ip)
}

// Exercise the real tunnel path, real CONNECT rejection, hosts pinning, direct
// socket, business bytes, and tracker publication. No public-network claim is
// made by this isolated local regression.
func TestTCPHostsPurePreservesTargetEvidenceAndFlowWinner(t *testing.T) {
	for _, mapping := range []resolver.HostMappingEvidence{
		{Host: "pure-target.example", Source: "fake_ip", Confidence: "current_mapping", DestinationIsFakeIP: true},
		{Host: "pure-target.example", Source: "hosts", Confidence: "corroborated", DNSValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli()},
	} {
		t.Run(mapping.Source, func(t *testing.T) { testTCPHostsPure(t, mapping) })
	}
}

func testTCPHostsPure(t *testing.T, mapping resolver.HostMappingEvidence) {
	host := mapping.Host
	originalIP := "127.0.0.1"
	if mapping.DestinationIsFakeIP {
		originalIP = "198.18.0.4"
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.URL.Path != "/once" {
			t.Errorf("wrong business destination: %s %s", r.Host, r.URL.Path)
		}
		_, _ = io.WriteString(w, "complete-body-once")
	}))
	defer origin.Close()
	originAddr := origin.Listener.Addr().(*net.TCPAddr)
	connectAuthorities := make(chan string, 4)
	reject := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connectAuthorities <- r.Host
		http.Error(w, "authority rejected", http.StatusForbidden)
	}))
	defer reject.Close()
	rejectAddr := reject.Listener.Addr().(*net.TCPAddr)
	proxyAdapter, err := outbound.NewHttp(outbound.HttpOption{Name: "ORIGINAL", Server: "127.0.0.1", Port: rejectAddr.Port})
	if err != nil {
		t.Fatal(err)
	}
	original, direct := adapter.NewProxy(proxyAdapter), adapter.NewProxy(outbound.NewDirect())
	oldProxies, oldProviders := Proxies(), Providers()
	UpdateProxies(map[string]C.Proxy{"ORIGINAL": original, "DIRECT": direct}, nil)
	t.Cleanup(func() { UpdateProxies(oldProxies, oldProviders) })
	oldRules, oldRuleProviders, oldMode, oldStatus, oldProcess := Rules(), RuleProviders(), Mode(), Status(), FindProcessMode()
	oldSniff := IsSniffing()
	t.Cleanup(func() {
		ClearRouteResolutionSelector()
		UpdateRules(oldRules, nil, oldRuleProviders)
		SetMode(oldMode)
		switch oldStatus {
		case Running:
			OnRunning()
		case Inner:
			OnInnerLoading()
		default:
			OnSuspend()
		}
		SetFindProcessMode(oldProcess)
		SetSniffing(oldSniff)
		statistic.DefaultManager.ResetRecentlyClosed()
	})
	UpdateRules([]C.Rule{RC.NewDomain(host, "ORIGINAL")}, nil, nil)
	SetMode(Rule)
	OnRunning()
	SetFindProcessMode(process.FindProcessOff)
	SetSniffing(false)
	oldMapper, oldHosts, oldSystemHosts := resolver.DefaultHostMapper, resolver.DefaultHosts, resolver.UseSystemHosts
	resolver.DefaultHostMapper = &dialIdentityMapper{evidence: mapping}
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	resolver.UseSystemHosts = false
	t.Cleanup(func() {
		resolver.DefaultHostMapper, resolver.DefaultHosts, resolver.UseSystemHosts = oldMapper, oldHosts, oldSystemHosts
	})
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}); err != nil {
		t.Fatal(err)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{Adapter: "ORIGINAL", SecondaryAdapter: "DIRECT", HedgeDelayMS: 2_000,
			Enforce: true, SnapshotGeneration: 7, PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64)}
	})
	observed := make(chan RouteAttemptObservation, 128)
	if err := SetRouteAttemptObserver(func(e RouteAttemptObservation) { observed <- e }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ClearRouteAttemptObserver)
	metadata := &C.Metadata{NetWork: C.TCP, Type: C.TUN, DstIP: netip.MustParseAddr(originalIP), DstPort: uint16(originAddr.Port)}
	local, inbound := net.Pipe()
	defer local.Close()
	defer inbound.Close()
	_ = local.SetDeadline(time.Now().Add(5 * time.Second))
	done := make(chan struct{})
	go func() { Tunnel.HandleTCPConn(inbound, metadata); close(done) }()
	if _, err := fmt.Fprintf(local, "GET /once HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(local), nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK || string(body) != "complete-body-once" {
		t.Fatalf("business response: status=%d body=%q err=%v", response.StatusCode, body, err)
	}
	_ = local.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("tunnel did not close")
	}
	select {
	case authority := <-connectAuthorities:
		if authority != net.JoinHostPort("127.0.0.1", strconv.Itoa(originAddr.Port)) {
			t.Fatalf("hosts pinning was lost at CONNECT: %q", authority)
		}
	default:
		t.Fatal("real original CONNECT was not attempted")
	}
	var events []RouteAttemptObservation
	for settled := 0; settled < 2; {
		select {
		case event := <-observed:
			events = append(events, event)
			if event.Stage == "settled" {
				settled++
			}
		case <-time.After(time.Second):
			t.Fatalf("missing settled observations: %+v", events)
		}
	}
	for _, event := range events {
		if event.Host != host || event.HostSource != mapping.Source || event.HostConfidence != mapping.Confidence ||
			event.OriginalIP != originalIP || event.DestinationIsFakeIP != mapping.DestinationIsFakeIP || event.DNSValidUntilUnixMS != mapping.DNSValidUntilUnixMS || event.DestinationIP != "127.0.0.1" {
			t.Errorf("Pure lost target identity or changed the dial address: %+v", event)
		}
		if event.CandidateAdapter == "ORIGINAL" && event.Stage == "settled" &&
			(event.FailureKind != "proxy_connect_rejected" || event.Disposition != "failed") {
			t.Errorf("CONNECT 403 was not a typed failed attempt: %+v", event)
		}
	}
	if metadata.Host != host || metadata.DstIP.String() != "127.0.0.1" || metadata.RoutePlanWinnerAdapter != "DIRECT" ||
		!metadata.RoutePlanApplied || !metadata.RoutePlanHedged || len(metadata.RoutePlanFailedAdapters) != 1 || metadata.RoutePlanFailedAdapters[0] != "ORIGINAL" {
		t.Errorf("flow lost final winner or inbound target: %+v", metadata)
	}
	found := false
	for _, flow := range statistic.DefaultManager.SnapshotWithRecentlyClosed(time.Minute).Connections {
		if flow.Metadata != nil && flow.Metadata.Host == host && flow.Metadata.DstPort == metadata.DstPort {
			found = flow.Rule == "Domain" && flow.RulePayload == host && flow.Chain[0] == "DIRECT" && flow.Metadata.RoutePlanWinnerAdapter == "DIRECT"
		}
	}
	if !found {
		t.Error("recently closed production tracker lost the winning route")
	}
}

type sharedConnectDNSResolver struct{ resolver.Resolver }

func (*sharedConnectDNSResolver) ExchangeContext(_ context.Context, query *D.Msg) (*D.Msg, error) {
	answer := new(D.Msg)
	answer.SetReply(query)
	answer.Answer = []D.RR{&D.A{Hdr: D.RR_Header{Name: query.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 60}, A: net.ParseIP("192.0.2.12")}}
	return answer, nil
}

// Real DNS mapping middleware, ClientHello sniffing, native rule match, and the
// original HTTP adapter are exercised. The local proxy closes after CONNECT;
// this proves its requested authority, not a completed TLS/business exchange.
func TestTargetMappingSharedIPTCPConnectRespectsExplicitSnifferOverride(t *testing.T) {
	for _, override := range []bool{false, true} {
		t.Run(fmt.Sprintf("override=%t", override), func(t *testing.T) {
			targetMappingSharedIPTCPConnect(t, override)
		})
	}
}

func targetMappingSharedIPTCPConnect(t *testing.T, override bool) {
	t.Helper()
	PreserveSharedConnectTestState(t)
	const mainHost, otherHost = "download.main.example", "download.other.example"
	const port = uint16(34760)
	authority := make(chan string, 1)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT only", http.StatusBadRequest)
			return
		}
		select {
		case authority <- r.Host:
		default:
		}
		conn, buffered, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = buffered.Flush()
		header := make([]byte, 5)
		_, _ = buffered.Read(header)
	}))
	defer proxy.Close()
	proxyAddress := proxy.Listener.Addr().(*net.TCPAddr)
	httpAdapter, err := outbound.NewHttp(outbound.HttpOption{Name: "ORIGINAL", Server: "127.0.0.1", Port: proxyAddress.Port})
	if err != nil {
		t.Fatal(err)
	}
	UpdateProxies(map[string]C.Proxy{"ORIGINAL": adapter.NewProxy(httpAdapter)}, nil)
	UpdateRules([]C.Rule{RC.NewDomain(mainHost, "ORIGINAL"), RC.NewMatch("ORIGINAL")}, nil, nil)
	dispatcher, err := sniffer.NewDispatcher(&sniffer.Config{Enable: true, ForceDnsMapping: true, Sniffers: map[CS.Type]sniffer.SnifferConfig{CS.TLS: {Ports: utils.IntRanges[uint16]{utils.NewRange(port, port)}, OverrideDest: override}}})
	if err != nil {
		t.Fatal(err)
	}
	UpdateSniffer(dispatcher)
	mapper := M_DNS.NewEnhancer(M_DNS.EnhancerConfig{EnhancedMode: C.DNSMapping})
	oldMapper, oldHosts, oldUseSystemHosts := resolver.DefaultHostMapper, resolver.DefaultHosts, resolver.UseSystemHosts
	resolver.DefaultHostMapper = mapper
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	resolver.UseSystemHosts = false
	t.Cleanup(func() {
		resolver.DefaultHostMapper, resolver.DefaultHosts, resolver.UseSystemHosts = oldMapper, oldHosts, oldUseSystemHosts
	})
	service := M_DNS.NewService(&sharedConnectDNSResolver{}, mapper)
	for _, name := range []string{mainHost, otherHost} {
		query := new(D.Msg)
		query.SetQuestion(name+".", D.TypeA)
		if _, err := service.ServeMsg(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	ip := netip.MustParseAddr("192.0.2.12")
	mapping := mapper.FindHostMappingByIP(ip)
	if mapping.Host != otherHost || mapping.Confidence != "conflicted" {
		t.Fatalf("real shared-IP DNS mapping not staged: %+v", mapping)
	}
	observed := make(chan RouteResolution, 1)
	SetRouteResolutionObserver(func(r RouteResolution) {
		select {
		case observed <- r:
		default:
		}
	})
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstIP: ip, DstPort: port, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32123}
	client, inbound := net.Pipe()
	defer client.Close()
	defer inbound.Close()
	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	done := make(chan struct{})
	go func() { Tunnel.HandleTCPConn(inbound, m); close(done) }()
	tlsClient := tls.Client(client, &tls.Config{ServerName: mainHost, MinVersion: tls.VersionTLS12})
	if err := tlsClient.Handshake(); err == nil {
		t.Fatal("local CONNECT observer unexpectedly completed TLS")
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("original ingress did not terminate")
	}
	var got string
	select {
	case got = <-authority:
	default:
		t.Fatal("no actual CONNECT captured")
	}
	var resolution RouteResolution
	select {
	case resolution = <-observed:
	default:
		t.Fatal("actual native rule not observed")
	}
	wantHost, wantIP := otherHost, ip
	if override {
		wantHost, wantIP = mainHost, netip.Addr{}
	}
	if m.Host != wantHost || m.DstIP != wantIP || m.SniffHost != mainHost || m.RouteTargetHostSource != "sniffed" || m.RouteTargetHostConfidence != "observed" ||
		resolution.Host != mainHost || resolution.RuleType != "Domain" || !resolution.RuleIndexKnown || resolution.RuleIndex != 0 || resolution.OriginalAdapter != "ORIGINAL" ||
		resolution.AuthoritySource.NativeEpoch == 0 || m.RouteTargetOriginalIP != ip.String() || m.RouteTargetDNSValidUntilUnixMS != 0 {
		t.Fatalf("original mapping/sniff/rule source not established: metadata=%+v resolution=%+v", m, resolution)
	}
	t.Logf("actual CONNECT=%q DNSHost=%q TCP-SNI=%q ruleHost=%q source=%s/%s originalIP=%s", got, m.Host, m.SniffHost, resolution.Host, m.RouteTargetHostSource, m.RouteTargetHostConfidence, m.RouteTargetOriginalIP)
	if got != net.JoinHostPort(wantHost, fmt.Sprint(port)) {
		t.Fatalf("CONNECT ignored explicit override=%t: got %q want %q", override, got, net.JoinHostPort(wantHost, fmt.Sprint(port)))
	}
	if mapper.FindHostMappingByIP(ip) != mapping {
		t.Fatal("one connection's sniff override rewrote the shared DNS evidence")
	}
}
