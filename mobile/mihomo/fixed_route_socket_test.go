package mihomo

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// The virtual documentation destination is only carried in the real SOCKS
// protocol. Both fixture outlets map this exact target to their loopback-only
// origin. No socket or DNS packet is ever sent to the documentation address.
const fixedSocketVirtualIP = "198.51.100.10"

type fixedSocketSocks struct {
	port         string
	udpAddress   net.Addr
	connections  atomic.Int64
	connects     atomic.Int64
	associations atomic.Int64
	datagrams    atomic.Int64
	replies      atomic.Int64
}

func newFixedSocketSocks(t *testing.T, tcpOrigin, udpOrigin string) *fixedSocketSocks {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return newFixedSocketSocksOnListener(t, listener, tcpOrigin, udpOrigin)
}

func newFixedSocketSocksOnListener(t *testing.T, listener net.Listener, tcpOrigin, udpOrigin string) *fixedSocketSocks {
	t.Helper()
	// A TCP reservation does not reserve its numeric port for UDP. Keep both
	// independently allocated sockets open and advertise the actual UDP relay
	// endpoint in UDP ASSOCIATE, rather than assuming the TCP port is free.
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		_ = listener.Close()
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	fixture := &fixedSocketSocks{port: port, udpAddress: packet.LocalAddr()}
	var workers sync.WaitGroup
	var mu sync.Mutex
	connections := map[net.Conn]bool{}
	workers.Add(2)
	go func() {
		defer workers.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			fixture.connections.Add(1)
			mu.Lock()
			connections[conn] = true
			mu.Unlock()
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer func() { _ = conn.Close(); mu.Lock(); delete(connections, conn); mu.Unlock() }()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				addr, command, err := fixedSocketServerHandshake(conn, packet.LocalAddr())
				if err != nil {
					return
				}
				if command == socks5.CmdUDPAssociate {
					fixture.associations.Add(1)
					_, _ = io.Copy(io.Discard, conn)
					return
				}
				if command != socks5.CmdConnect || !fixedSocketAllowedTarget(addr.String(), tcpOrigin) {
					return
				}
				upstream, err := net.DialTimeout("tcp4", tcpOrigin, time.Second)
				if err != nil {
					return
				}
				defer upstream.Close()
				_ = upstream.SetDeadline(time.Now().Add(5 * time.Second))
				fixture.connects.Add(1)
				done := make(chan struct{})
				go func() { _, _ = io.Copy(upstream, conn); close(done) }()
				_, _ = io.Copy(conn, upstream)
				_ = conn.Close()
				_ = upstream.Close()
				<-done
			}()
		}
	}()
	go func() {
		defer workers.Done()
		for {
			buf := make([]byte, 65536)
			n, peer, err := packet.ReadFrom(buf)
			if err != nil {
				return
			}
			addr, payload, err := socks5.DecodeUDPPacket(buf[:n])
			if err != nil || !fixedSocketAllowedTarget(addr.String(), udpOrigin) {
				continue
			}
			fixture.datagrams.Add(1)
			upstream, err := net.DialTimeout("udp4", udpOrigin, time.Second)
			if err != nil {
				continue
			}
			_ = upstream.SetDeadline(time.Now().Add(time.Second))
			_, writeErr := upstream.Write(payload)
			reply := make([]byte, 65536)
			n, readErr := upstream.Read(reply)
			_ = upstream.Close()
			if writeErr != nil || readErr != nil {
				continue
			}
			encoded, err := socks5.EncodeUDPPacket(addr, reply[:n])
			if err == nil {
				if count, err := packet.WriteTo(encoded, peer); err == nil && count == len(encoded) {
					fixture.replies.Add(1)
				}
			}
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		_ = packet.Close()
		mu.Lock()
		for conn := range connections {
			_ = conn.Close()
		}
		mu.Unlock()
		workers.Wait()
	})
	return fixture
}

// This fixture supports the existing no-auth CONNECT/UDP ASSOCIATE clients.
// The upstream convenience ServerHandshake returns conn.LocalAddr() for both
// commands; a real SOCKS UDP relay may instead use an independent bound port.
// Only this test peer's response is specialized, not the production client.
func fixedSocketServerHandshake(conn net.Conn, udpAddress net.Addr) (socks5.Addr, socks5.Command, error) {
	var greeting [2]byte
	if _, err := io.ReadFull(conn, greeting[:]); err != nil {
		return nil, 0, err
	}
	if greeting[0] != 5 || greeting[1] == 0 {
		return nil, 0, fmt.Errorf("fixture invalid SOCKS greeting")
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return nil, 0, err
	}
	if !bytes.Contains(methods, []byte{0}) {
		return nil, 0, fmt.Errorf("fixture requires no-auth SOCKS client")
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return nil, 0, err
	}
	var header [3]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return nil, 0, err
	}
	if header[0] != 5 || header[2] != 0 {
		return nil, 0, fmt.Errorf("fixture invalid SOCKS request")
	}
	command := socks5.Command(header[1])
	address, err := socks5.ReadAddr0(conn)
	if err != nil {
		return nil, 0, err
	}
	bound := conn.LocalAddr()
	switch command {
	case socks5.CmdConnect:
	case socks5.CmdUDPAssociate:
		bound = udpAddress
	default:
		return nil, 0, fmt.Errorf("fixture unsupported SOCKS command %d", command)
	}
	encoded := socks5.ParseAddrToSocksAddr(bound)
	if encoded == nil {
		return nil, 0, fmt.Errorf("fixture invalid bound SOCKS address")
	}
	if _, err := conn.Write(append([]byte{5, 0, 0}, encoded...)); err != nil {
		return nil, 0, err
	}
	return address, command, nil
}

func TestFixedSocketHandshakeAdvertisesIndependentlyReservedUDPRelay(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	firstPacket := packet
	t.Cleanup(func() { _ = firstPacket.Close() })
	// If two independent namespaces happen to choose the same numeric port,
	// keep the first UDP reservation live while obtaining a second one. The
	// second allocation cannot reuse that occupied UDP port; no delay/retry to
	// race another process or release/rebind window is involved.
	if packet.LocalAddr().String() == listener.Addr().String() {
		packet, err = net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		secondPacket := packet
		t.Cleanup(func() { _ = secondPacket.Close() })
	}
	if packet.LocalAddr().String() == listener.Addr().String() {
		t.Fatal("UDP relay was not independently reserved")
	}
	for _, command := range []socks5.Command{socks5.CmdConnect, socks5.CmdUDPAssociate} {
		server := make(chan error, 1)
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				server <- err
				return
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			address, actualCommand, err := fixedSocketServerHandshake(conn, packet.LocalAddr())
			if err == nil && (actualCommand != command || address.String() != net.JoinHostPort(fixedSocketVirtualIP, "443")) {
				err = fmt.Errorf("fixture lost actual request address/command")
			}
			server <- err
		}()
		client, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = client.SetDeadline(time.Now().Add(time.Second))
		bound, err := socks5.ClientHandshake(client, socks5.ParseAddr(net.JoinHostPort(fixedSocketVirtualIP, "443")), command, nil)
		_ = client.Close()
		if err != nil {
			t.Fatal("real SOCKS client rejected fixture bound address", err)
		}
		want := listener.Addr().String()
		if command == socks5.CmdUDPAssociate {
			want = packet.LocalAddr().String()
		}
		if bound.String() != want {
			t.Fatal("SOCKS reply advertised the wrong reserved endpoint", bound.String(), want)
		}
		if err := <-server; err != nil {
			t.Fatal(err)
		}
	}
}

func fixedSocketAllowedTarget(address, origin string) bool {
	host, port, err := net.SplitHostPort(address)
	_, originPort, _ := net.SplitHostPort(origin)
	if err != nil || port != originPort {
		return false
	}
	switch host {
	case fixedSocketVirtualIP, "positive.example", "allow-provider.example", "group.example", "unmatched.example", "ordered.example":
		return true
	}
	return false
}

type fixedSocketLab struct {
	special    string
	body       []byte
	tcpOrigin  *httptest.Server
	udpOrigin  net.PacketConn
	tcpPort    uint16
	udpPort    uint16
	originTCP  atomic.Int64
	originUDP  atomic.Int64
	original   *fixedSocketSocks
	fixed      *fixedSocketSocks
	dnsAddress string
}

func newFixedSocketLab(t *testing.T) *fixedSocketLab {
	t.Helper()
	lab := &fixedSocketLab{body: bytes.Repeat([]byte("explicit-fixed-full-response\n"), 2048)}
	lab.tcpOrigin = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lab.originTCP.Add(1)
		w.Header().Set("Content-Length", strconv.Itoa(len(lab.body)))
		w.Header().Set("Connection", "close")
		if n, err := w.Write(lab.body); err != nil || n != len(lab.body) {
			t.Errorf("loopback origin incomplete body: %d %v", n, err)
		}
	}))
	t.Cleanup(lab.tcpOrigin.Close)
	var err error
	lab.udpOrigin, err = net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			buf := make([]byte, 65536)
			n, peer, err := lab.udpOrigin.ReadFrom(buf)
			if err != nil {
				return
			}
			lab.originUDP.Add(1)
			_, _ = lab.udpOrigin.WriteTo(buf[:n], peer)
		}
	}()
	t.Cleanup(func() { _ = lab.udpOrigin.Close(); <-done })
	_, tcpPort, _ := net.SplitHostPort(lab.tcpOrigin.Listener.Addr().String())
	_, udpPort, _ := net.SplitHostPort(lab.udpOrigin.LocalAddr().String())
	tcp, _ := strconv.ParseUint(tcpPort, 10, 16)
	udp, _ := strconv.ParseUint(udpPort, 10, 16)
	lab.tcpPort, lab.udpPort = uint16(tcp), uint16(udp)
	lab.original = newFixedSocketSocks(t, lab.tcpOrigin.Listener.Addr().String(), lab.udpOrigin.LocalAddr().String())
	lab.fixed = newFixedSocketSocks(t, lab.tcpOrigin.Listener.Addr().String(), lab.udpOrigin.LocalAddr().String())
	lab.dnsAddress = fixedSocketDNS(t)
	return lab
}

func (lab *fixedSocketLab) yaml(ruleBlock string) string {
	return fmt.Sprintf(`mode: rule
dns:
  enable: true
  nameserver: [%s]
  default-nameserver: [%s]
proxies:
  - name: original-node
    type: socks5
    server: 127.0.0.1
    port: %s
    udp: true
  - name: fixed-node
    type: socks5
    server: 127.0.0.1
    port: %s
    udp: true
proxy-groups:
  - name: AUTO
    type: select
    proxies: [original-node, DIRECT]
  - name: FIXED
    type: select
    proxies: [fixed-node, DIRECT]
  - name: GROUP_REJECT
    type: select
    proxies: [REJECT, original-node]
%s
`, lab.dnsAddress, lab.dnsAddress, lab.original.port, lab.fixed.port, ruleBlock)
}

func fixedSocketDNS(t *testing.T) string {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &D.Server{PacketConn: conn, Handler: D.HandlerFunc(func(w D.ResponseWriter, request *D.Msg) {
		response := new(D.Msg)
		response.SetReply(request)
		for _, question := range request.Question {
			host := strings.TrimSuffix(question.Name, ".")
			ip := net.ParseIP(fixedSocketVirtualIP)
			if host == "allow.local.example" || host == "late-local.example" {
				ip = net.IPv4(127, 0, 0, 1)
			} else if !strings.HasSuffix(host, ".example") {
				response.Rcode = D.RcodeNameError
				continue
			}
			if question.Qtype == D.TypeA {
				response.Answer = append(response.Answer, &D.A{Hdr: D.RR_Header{Name: question.Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 30}, A: ip})
			}
		}
		_ = w.WriteMsg(response)
	})}
	done := make(chan struct{})
	go func() { _ = server.ActivateAndServe(); close(done) }()
	t.Cleanup(func() { _ = server.Shutdown(); _ = conn.Close(); <-done })
	return conn.LocalAddr().String()
}

func fixedSocketActivate(t *testing.T, source string) {
	t.Helper()
	parsed, err := nativeconfig.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	oldHosts, oldSystemHosts := resolver.DefaultHosts, resolver.UseSystemHosts
	oldResolver, oldDirect, oldProxy := resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver
	resolver.DefaultHosts, resolver.UseSystemHosts = resolver.NewHosts(trie.New[resolver.HostValue]()), false
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
	resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver = dns.Resolver, dns.Resolver, dns.Resolver
	oldStatus := tunnel.Status()
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(func() {
		dns.ResetConnection()
		resolver.DefaultHosts, resolver.UseSystemHosts = oldHosts, oldSystemHosts
		resolver.DefaultResolver, resolver.DirectHostResolver, resolver.ProxyServerHostResolver = oldResolver, oldDirect, oldProxy
		tunnel.ClearRouteResolutionSelector()
		tunnel.ClearRouteResolutionObserver()
		_ = tunnel.SetRouteAttemptObserver(routeAttemptObservations.offer)
		if oldStatus == tunnel.Running {
			tunnel.OnRunning()
		} else if oldStatus == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
	})
}

type fixedSocketResult struct {
	metadata   *C.Metadata
	resolution tunnel.RouteResolution
	attempts   []tunnel.RouteAttemptObservation
	bodyBytes  int
	bodySHA256 [32]byte
}

// Ordinary native ingress owns matching and outbound execution. Observer
// receipts are retained only for assertions, never fed back as capabilities.
func (lab *fixedSocketLab) request(t *testing.T, network, host string, ip netip.Addr, succeeds bool) fixedSocketResult {
	t.Helper()
	var result fixedSocketResult
	resolution := make(chan tunnel.RouteResolution, 4)
	observations := make(chan tunnel.RouteAttemptObservation, 64)
	var drops atomic.Int64
	tunnel.SetRouteResolutionObserver(func(r tunnel.RouteResolution) {
		select {
		case resolution <- r:
		default:
			drops.Add(1)
		}
	})
	if err := tunnel.SetRouteAttemptObserver(func(e tunnel.RouteAttemptObservation) {
		select {
		case observations <- e:
		default:
			drops.Add(1)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if network == "tcp" {
		client, ingress := net.Pipe()
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: lab.tcpPort, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32002, SpecialProxy: lab.special}
		result.metadata = m
		done := make(chan struct{})
		go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
		_ = client.SetDeadline(time.Now().Add(3 * time.Second))
		_, writeErr := fmt.Fprintf(client, "GET /fixed-fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host)
		response, readErr := http.ReadResponse(bufio.NewReader(client), nil)
		var body []byte
		if readErr == nil {
			body, readErr = io.ReadAll(io.LimitReader(response.Body, int64(len(lab.body)+1)))
			_ = response.Body.Close()
		}
		_ = client.Close()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Fatal("fixed ordinary TCP ingress did not settle")
		}
		result.bodyBytes, result.bodySHA256 = len(body), sha256.Sum256(body)
		if succeeds {
			if writeErr != nil || readErr != nil || response.StatusCode != http.StatusOK || response.ContentLength != int64(len(lab.body)) || len(body) != len(lab.body) || result.bodySHA256 != sha256.Sum256(lab.body) {
				t.Fatalf("fixed ordinary TCP incomplete business response: %s write=%v read=%v bytes=%d", host, writeErr, readErr, len(body))
			}
		} else if readErr == nil || len(body) != 0 {
			t.Fatalf("native hard denial delivered business response: %s bytes=%d err=%v", host, len(body), readErr)
		}
	} else {
		front, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer front.Close()
		client, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		// Reserve the source port through fixture cleanup so no subsequent case
		// can accidentally reuse this ordinary native NAT session.
		t.Cleanup(func() { _ = client.Close() })
		payload := []byte(fmt.Sprintf("fixed-datagram-%s-%s-%s", host, network, client.LocalAddr()))
		_ = front.SetReadDeadline(time.Now().Add(time.Second))
		_, err = client.WriteTo(payload, front.LocalAddr())
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 65536)
		n, peer, err := front.ReadFrom(buf)
		if err != nil {
			t.Fatal(err)
		}
		packet := &fixedSocketIngressPacket{payload: append([]byte(nil), buf[:n]...), local: peer, write: func(reply []byte, _ net.Addr) (int, error) {
			n, err := front.WriteTo(reply, peer)
			if err == nil {
				return n, io.EOF
			} // delivered, then close this exact session
			return n, err
		}}
		tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: host, DstIP: ip, DstPort: lab.udpPort, SpecialProxy: lab.special})
		wait := 2 * time.Second
		if !succeeds {
			wait = 200 * time.Millisecond
		}
		_ = client.SetReadDeadline(time.Now().Add(wait))
		n, _, err = client.ReadFrom(buf)
		if succeeds && (err != nil || !bytes.Equal(buf[:n], payload)) {
			t.Fatalf("fixed ordinary UDP incomplete business response: %s bytes=%d err=%v", host, n, err)
		}
		if !succeeds && err == nil {
			t.Fatalf("native hard denial delivered datagram: %s bytes=%d", host, n)
		}
		if err == nil {
			result.bodyBytes, result.bodySHA256 = n, sha256.Sum256(buf[:n])
		}
	}
	select {
	case result.resolution = <-resolution:
	case <-time.After(time.Second):
		t.Fatal("missing original native resolution receipt")
	}
	deadline := time.NewTimer(300 * time.Millisecond)
	defer deadline.Stop()
	settled := false
	for !settled {
		select {
		case event := <-observations:
			result.attempts = append(result.attempts, event)
			settled = event.Stage == "settled"
		case <-deadline.C:
			if network == "udp" && len(result.attempts) == 0 {
				// Native UDP without an execution receipt intentionally has no
				// owner-bound attempt observer. The actual original resolution and
				// complete client response / exact zero proxy counters remain the
				// independent controls. Fixed positives must have their own receipt.
				settled = true
				continue
			}
			t.Fatalf("missing ordinary native settlement: host=%s attempts=%+v", host, result.attempts)
		}
	}
	for len(observations) > 0 {
		result.attempts = append(result.attempts, <-observations)
	}
	if drops.Load() != 0 {
		t.Fatalf("fixture observer dropped %d native facts", drops.Load())
	}
	return result
}

type fixedSocketIngressPacket struct {
	payload []byte
	local   net.Addr
	write   func([]byte, net.Addr) (int, error)
}

func (p *fixedSocketIngressPacket) Data() []byte                                { return p.payload }
func (p *fixedSocketIngressPacket) LocalAddr() net.Addr                         { return p.local }
func (p *fixedSocketIngressPacket) Drop()                                       {}
func (p *fixedSocketIngressPacket) WriteBack(b []byte, a net.Addr) (int, error) { return p.write(b, a) }

func assertFixedSocketResult(t *testing.T, snapshot routing.RoutePlanSnapshot, result fixedSocketResult, network, original, candidate, actual string, fixed bool) {
	t.Helper()
	source := snapshot.CatalogExecution.Source
	if result.resolution.OriginalAdapter != original || result.resolution.AuthoritySource.NativeEpoch != source.NativeEpoch ||
		result.resolution.AuthoritySource.RuleRevision != source.RuleRevision || result.resolution.AuthoritySource.ProxyRevision != source.ProxyRevision {
		t.Fatalf("fixed operation changed original native receipt/source: %+v", result.resolution)
	}
	if len(result.attempts) != 3 && (fixed || network != "udp" || len(result.attempts) != 0) {
		t.Fatalf("ordinary native attempt missing stages: %+v", result.attempts)
	}
	for index, event := range result.attempts {
		wantActual := actual
		if index == 0 {
			wantActual = ""
		}
		if event.Stage != []string{"started", "completed", "settled"}[index] || event.AttemptID != result.attempts[0].AttemptID ||
			event.OriginalAdapter != original || event.CandidateAdapter != candidate || event.ActualAdapter != wantActual || event.Transport != network ||
			event.RuleFingerprint != result.resolution.RuleFingerprint || event.TargetEpoch != 0 || event.TransferTrialIdentitySHA256 != "" {
			t.Fatalf("fixed/native attempt escaped original binding or borrowed target/trial authority: %+v", event)
		}
		if event.CatalogIdentitySHA256 != "" {
			if event.NativeEpoch != source.NativeEpoch || event.RuleRevision != source.RuleRevision || event.ProxyRevision != source.ProxyRevision ||
				event.RuleIndexKnown != result.resolution.RuleIndexKnown || event.RuleIndex != result.resolution.RuleIndex {
				t.Fatalf("source-bound attempt mismatched actual native receipt: %+v", event)
			}
		} else if event.NativeEpoch != 0 || event.RuleRevision != "" || event.ProxyRevision != "" || event.RuleIndexKnown {
			t.Fatalf("ordinary diagnostic fabricated catalog authority: %+v", event)
		}
		if fixed {
			operation := snapshot.CatalogExecution.FixedRouteOperations.Entries[0]
			if event.RouteSelectionKind != "fixed_rule" || event.PlanIdentity != operation.IdentitySHA256 || event.OwnerEpoch != source.OwnerEpoch ||
				event.CatalogIdentitySHA256 != snapshot.CatalogExecution.CatalogIdentitySHA256 || event.TemplateIdentitySHA256 != "" || event.TargetScopeIdentity != "" || event.TargetScopeEpoch != 0 {
				t.Fatalf("explicit fixed operation lost independent identity: %+v", event)
			}
			if network == "udp" && event.Stage == "settled" && event.Disposition != "bidirectional_datagram" {
				t.Fatalf("fixed UDP association was mistaken for complete two-way response: %+v", event)
			}
		} else if event.RouteSelectionKind == "fixed_rule" {
			t.Fatalf("hard boundary retained fixed admission: %+v", event)
		}
	}
	if m := result.metadata; m != nil {
		if fixed {
			op := snapshot.CatalogExecution.FixedRouteOperations.Entries[0]
			if !m.RoutePlanEnforced || !m.RoutePlanApplied || m.RouteFixedRecordID != op.RecordID || m.RouteFixedOperationIdentitySHA256 != op.IdentitySHA256 ||
				m.RouteFixedExecutionIdentitySHA256 != snapshot.CatalogExecution.FixedRouteOperations.IdentitySHA256 || m.RouteFixedAdmission == nil {
				t.Fatalf("true fixed switch missing native admission: %+v", m)
			}
		} else if m.RoutePlanEnforced || m.RoutePlanApplied || m.RouteFixedAdmission != nil || m.RouteFixedRecordID != "" {
			t.Fatalf("hard boundary did not restore native authority: %+v", m)
		}
		if m.RoutePlanHedged || m.RoutePlanSecondaryAdapter != "" || len(m.RoutePlanFallbackAdapters) != 0 {
			t.Fatalf("manual fixed instruction gained adaptive side effects: %+v", m)
		}
	}
	t.Logf("network=%s original=%s candidate=%s actual=%s fixed=%v rule_known=%v rule_index=%d body_bytes=%d body_sha256=%x", network, original, candidate, actual, fixed, result.resolution.RuleIndexKnown, result.resolution.RuleIndex, result.bodyBytes, result.bodySHA256)
}

func TestFixedRouteNativeOrdinarySocketsPreserveOriginalHardBoundariesAndRealSwitch(t *testing.T) {
	for _, network := range []string{"tcp", "udp"} {
		t.Run(network, func(t *testing.T) {
			lab := newFixedSocketLab(t)
			source := lab.yaml(`rule-providers:
  denied:
    type: inline
    behavior: domain
    payload: [blocked-provider.example, allow-provider.example]
rules:
  - DOMAIN,reject.example,REJECT
  - DOMAIN,allow.local.example,DIRECT
  - DOMAIN-SUFFIX,local.example,REJECT
  - IP-CIDR,127.0.0.0/8,DIRECT,no-resolve
  - DOMAIN,allow-provider.example,AUTO
  - RULE-SET,denied,REJECT
  - DOMAIN,group.example,GROUP_REJECT
  - MATCH,AUTO`)
			fixedSocketActivate(t, source)
			snapshot, _ := noScopeGrantPipelineFixtureWithYAML(t, source, "original-node", model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "FIXED"}})
			if snapshot.CatalogExecution.FixedRouteOperations == nil || len(snapshot.CatalogExecution.FixedRouteOperations.Entries) != 1 || len(snapshot.Entries) != 0 || len(snapshot.CatalogExecution.ExcludedBindings) != 0 || snapshot.CatalogExecution.AutomaticRoutingState != routing.AutomaticRoutingMigrationRequired {
				t.Fatalf("fixed instruction omitted or synthetic/automatic authority retained: %+v", snapshot)
			}
			cases := []struct {
				host                        string
				ip                          netip.Addr
				original, candidate, actual string
				succeeds, fixed             bool
			}{
				{"positive.example", netip.MustParseAddr(fixedSocketVirtualIP), "AUTO", "FIXED", "fixed-node", true, true},
				{"reject.example", netip.MustParseAddr(fixedSocketVirtualIP), "REJECT", "REJECT", "REJECT", false, false},
				{"allow.local.example", netip.MustParseAddr("127.0.0.1"), "DIRECT", "DIRECT", "DIRECT", true, false},
				{"denied.local.example", netip.MustParseAddr(fixedSocketVirtualIP), "REJECT", "REJECT", "REJECT", false, false},
				{"", netip.MustParseAddr("127.0.0.1"), "DIRECT", "DIRECT", "DIRECT", true, false},
				{"blocked-provider.example", netip.MustParseAddr(fixedSocketVirtualIP), "REJECT", "REJECT", "REJECT", false, false},
				{"allow-provider.example", netip.MustParseAddr(fixedSocketVirtualIP), "AUTO", "FIXED", "fixed-node", true, true},
				{"group.example", netip.MustParseAddr(fixedSocketVirtualIP), "GROUP_REJECT", "GROUP_REJECT", "REJECT", false, false},
			}
			for _, tc := range cases {
				beforeOrigin, beforeFixed := lab.originTCP.Load()+lab.originUDP.Load(), lab.fixed.connects.Load()+lab.fixed.datagrams.Load()
				beforeFixedConnections := lab.fixed.connections.Load()
				result := lab.request(t, network, tc.host, tc.ip, tc.succeeds)
				assertFixedSocketResult(t, snapshot, result, network, tc.original, tc.candidate, tc.actual, tc.fixed)
				wantOrigin, wantFixed := int64(0), int64(0)
				if tc.succeeds {
					wantOrigin = 1
				}
				if tc.fixed {
					wantFixed = 1
				}
				if lab.originTCP.Load()+lab.originUDP.Load()-beforeOrigin != wantOrigin || lab.fixed.connects.Load()+lab.fixed.datagrams.Load()-beforeFixed != wantFixed ||
					lab.fixed.connections.Load()-beforeFixedConnections != wantFixed || lab.original.connections.Load() != 0 || lab.original.connects.Load()+lab.original.datagrams.Load() != 0 {
					t.Fatalf("native boundary/switch exact socket counters: %+v", tc)
				}
			}
			// A real manual group change revokes the old proxy source. Its
			// previous fixed collection cannot be reused after that mutation.
			group := tunnel.Proxies()["GROUP_REJECT"].Adapter().(*outboundgroup.Selector)
			if err := group.Set("original-node"); err != nil {
				t.Fatal(err)
			}
			result := lab.request(t, network, "group.example", netip.MustParseAddr(fixedSocketVirtualIP), true)
			if !ruleauthority.IsCurrent(result.resolution.AuthoritySource) || result.resolution.AuthoritySource.ProxyRevision == snapshot.CatalogExecution.Source.ProxyRevision || result.resolution.OriginalAdapter != "GROUP_REJECT" || result.resolution.MatchedAdapterDisposition != "route" {
				t.Fatalf("manual group mutation did not publish its real new native source: %+v", result.resolution)
			}
			for _, event := range result.attempts {
				if event.CandidateAdapter != "GROUP_REJECT" || event.RouteSelectionKind != "" || event.CatalogIdentitySHA256 != "" || event.TargetEpoch != 0 || event.Stage != "started" && event.ActualAdapter != "original-node" {
					t.Fatalf("stale fixed source survived manual group change: %+v", event)
				}
			}
			if result.metadata != nil && (result.metadata.RouteFixedAdmission != nil || result.metadata.RoutePlanEnforced || result.metadata.RoutePlanApplied) {
				t.Fatalf("old fixed admission survived source mutation: %+v", result.metadata)
			}
			if group.Now() != "original-node" || lab.originTCP.Load()+lab.originUDP.Load() != 5 || lab.fixed.connects.Load()+lab.fixed.datagrams.Load() != 2 || lab.original.connects.Load()+lab.original.datagrams.Load() != 1 || lab.fixed.connections.Load() != 2 || lab.original.connections.Load() != 1 {
				t.Fatal("stale fixed program changed manual group or full-response counters")
			}
			if network == "udp" && (lab.fixed.associations.Load() != 2 || lab.fixed.replies.Load() != 2 || lab.original.associations.Load() != 1 || lab.original.replies.Load() != 1) {
				t.Fatal("fixed UDP proof did not traverse exact real SOCKS associations/replies")
			}
		})
	}
}

func TestFixedRouteNativeGroupContainingRejectIsNotRejectedWhenCurrentLeafRoutes(t *testing.T) {
	for _, network := range []string{"tcp", "udp"} {
		t.Run(network, func(t *testing.T) {
			lab := newFixedSocketLab(t)
			source := strings.Replace(lab.yaml("rules:\n  - MATCH,GROUP_REJECT"), "proxies: [REJECT, original-node]", "proxies: [original-node, REJECT]", 1)
			fixedSocketActivate(t, source)
			snapshot, _ := noScopeGrantPipelineFixtureWithYAML(t, source, "original-node", model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "FIXED"}})
			result := lab.request(t, network, "group.example", netip.MustParseAddr(fixedSocketVirtualIP), true)
			assertFixedSocketResult(t, snapshot, result, network, "GROUP_REJECT", "FIXED", "fixed-node", true)
			if lab.originTCP.Load()+lab.originUDP.Load() != 1 || lab.fixed.connections.Load() != 1 || lab.fixed.connects.Load()+lab.fixed.datagrams.Load() != 1 || lab.original.connections.Load() != 0 || tunnel.Proxies()["GROUP_REJECT"].Adapter().(*outboundgroup.Selector).Now() != "original-node" {
				t.Fatal("fixed operation treated containing REJECT as actual reject or changed group")
			}
		})
	}
}

func TestFixedRouteNativeOrdinarySocketsAllowGenuineUnmatchedDirectWithoutFabricatedRow(t *testing.T) {
	for _, network := range []string{"tcp", "udp"} {
		t.Run(network, func(t *testing.T) {
			lab := newFixedSocketLab(t)
			// An empty rule list is imported with an explicit MATCH,DIRECT.
			// This unrelated rule leaves the request genuinely unmatched.
			source := lab.yaml("rules:\n  - DOMAIN,other.example,DIRECT")
			fixedSocketActivate(t, source)
			snapshot, _ := noScopeGrantPipelineFixtureWithYAML(t, source, "original-node", model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "FIXED"}})
			result := lab.request(t, network, "unmatched.example", netip.MustParseAddr(fixedSocketVirtualIP), true)
			assertFixedSocketResult(t, snapshot, result, network, "DIRECT", "FIXED", "fixed-node", true)
			if result.resolution.Kind != tunnel.RouteResolutionUnmatched || result.resolution.RuleIndexKnown || result.resolution.RuleIndex != 0 || result.resolution.RuleSpace != "" || result.resolution.RuleType != "" {
				t.Fatalf("unmatched native DIRECT borrowed fictional catalog row: %+v", result.resolution)
			}
			if lab.originTCP.Load()+lab.originUDP.Load() != 1 || lab.fixed.connects.Load()+lab.fixed.datagrams.Load() != 1 || lab.original.connects.Load()+lab.original.datagrams.Load() != 0 {
				t.Fatal("unmatched fixed switch was not a complete real socket response")
			}
		})
	}
}

func TestFixedRouteNativePredicateDNSLocalDiscoveryKeepsOriginalBeforeAnyFixedSocket(t *testing.T) {
	for _, network := range []string{"tcp", "udp"} {
		t.Run(network, func(t *testing.T) {
			lab := newFixedSocketLab(t)
			source := lab.yaml("rules:\n  - MATCH,DIRECT")
			fixedSocketActivate(t, source)
			snapshot, _ := noScopeGrantPipelineFixtureWithYAML(t, source, "original-node", model.RuleOverlay{Enabled: true, Kind: "IP-CIDR", Value: "127.0.0.0/8", FixedPath: &model.PathRef{Type: "proxy_group", Name: "FIXED"}})
			// No DstIP is supplied: the native fixed IP predicate invokes the real
			// DNS helper and discovers local only after the original MATCH.
			result := lab.request(t, network, "late-local.example", netip.Addr{}, true)
			assertFixedSocketResult(t, snapshot, result, network, "DIRECT", "DIRECT", "DIRECT", false)
			if result.resolution.DestinationIP != "" || result.resolution.RuleType != "Match" || lab.originTCP.Load()+lab.originUDP.Load() != 1 || lab.fixed.connects.Load()+lab.fixed.datagrams.Load()+lab.fixed.associations.Load() != 0 {
				t.Fatalf("native helper local discovery was not pre-fixed: %+v", result.resolution)
			}
		})
	}
}

func TestFixedRouteNativeDynamicProviderUpdatesKeepRealDenyAndDoNotReviveOldProgram(t *testing.T) {
	for _, network := range []string{"tcp", "udp"} {
		t.Run(network, func(t *testing.T) {
			oldHome := C.Path.HomeDir()
			C.SetHomeDir(t.TempDir())
			t.Cleanup(func() { C.SetHomeDir(oldHome) })
			var deny atomic.Bool
			var providerRequests atomic.Int64
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				providerRequests.Add(1)
				w.Header().Set("Content-Type", "application/yaml")
				if deny.Load() {
					_, _ = io.WriteString(w, "payload:\n  - positive.example\n")
				} else {
					_, _ = io.WriteString(w, "payload:\n  - blocked-provider.example\n")
				}
			}))
			t.Cleanup(provider.Close)
			lab := newFixedSocketLab(t)
			source := lab.yaml(fmt.Sprintf(`rule-providers:
  dynamic:
    type: http
    behavior: domain
    format: yaml
    url: %s
    path: ./fixed-dynamic-fixture.yaml
    proxy: DIRECT
    interval: 0
rules:
  - RULE-SET,dynamic,REJECT
  - MATCH,AUTO`, provider.URL))
			fixedSocketActivate(t, source)
			snapshot, _ := noScopeGrantPipelineFixtureWithYAML(t, source, "original-node", model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "FIXED"}})
			nativeProvider := tunnel.RuleProviders()["dynamic"]
			if nativeProvider == nil {
				t.Fatal("real dynamic rule provider missing")
			}
			if closer, ok := nativeProvider.(io.Closer); ok {
				t.Cleanup(func() { _ = closer.Close() })
			}
			initial := lab.request(t, network, "positive.example", netip.MustParseAddr(fixedSocketVirtualIP), true)
			assertFixedSocketResult(t, snapshot, initial, network, "AUTO", "FIXED", "fixed-node", true)
			deny.Store(true)
			if err := nativeProvider.Update(); err != nil {
				t.Fatal(err)
			}
			denied := lab.request(t, network, "positive.example", netip.MustParseAddr(fixedSocketVirtualIP), false)
			if denied.resolution.OriginalAdapter != "REJECT" || denied.resolution.RuleType != "RuleSet" || denied.resolution.AuthoritySource == initial.resolution.AuthoritySource || !ruleauthority.IsCurrent(denied.resolution.AuthoritySource) {
				t.Fatalf("dynamic provider deny did not come from actual new native match/source: %+v", denied.resolution)
			}
			for _, event := range denied.attempts {
				if event.CandidateAdapter != "REJECT" || event.RouteSelectionKind != "" {
					t.Fatalf("fixed crossed actual dynamic provider denial: %+v", event)
				}
			}
			if lab.originTCP.Load()+lab.originUDP.Load() != 1 || lab.fixed.connections.Load() != 1 || lab.original.connections.Load() != 0 {
				t.Fatal("dynamic denial contacted any fixture outlet or returned response")
			}
			deny.Store(false)
			if err := nativeProvider.Update(); err != nil {
				t.Fatal(err)
			}
			returned := lab.request(t, network, "positive.example", netip.MustParseAddr(fixedSocketVirtualIP), true)
			if returned.resolution.OriginalAdapter != "AUTO" || returned.resolution.AuthoritySource == initial.resolution.AuthoritySource || !ruleauthority.IsCurrent(returned.resolution.AuthoritySource) {
				t.Fatalf("provider A-B-A reused old source: %+v", returned.resolution)
			}
			for _, event := range returned.attempts {
				if event.CandidateAdapter != "AUTO" || event.RouteSelectionKind != "" || event.Stage != "started" && event.ActualAdapter != "original-node" {
					t.Fatalf("old fixed revived after provider A-B-A: %+v", event)
				}
			}
			if providerRequests.Load() != 3 || lab.originTCP.Load()+lab.originUDP.Load() != 2 || lab.fixed.connections.Load() != 1 || lab.original.connections.Load() != 1 {
				t.Fatal("dynamic provider did not cross three real HTTP revisions and exact independent socket responses")
			}
		})
	}
}

func TestFixedRouteNativeEngineModesAndSpecialOutletNeverApplyEnhancement(t *testing.T) {
	for _, network := range []string{"tcp", "udp"} {
		for _, mode := range []string{"direct", "global", "special"} {
			t.Run(network+"/"+mode, func(t *testing.T) {
				lab := newFixedSocketLab(t)
				source := lab.yaml("rules:\n  - MATCH,AUTO")
				fixedSocketActivate(t, source)
				noScopeGrantPipelineFixtureWithYAML(t, source, "original-node", model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "FIXED"}})
				host, ip, original, kind := "positive.example", netip.MustParseAddr(fixedSocketVirtualIP), "GLOBAL", tunnel.RouteResolutionEngineMode
				switch mode {
				case "direct":
					tunnel.SetMode(tunnel.Direct)
					host, ip, original = "", netip.MustParseAddr("127.0.0.1"), "DIRECT"
				case "global":
					if err := tunnel.Proxies()["GLOBAL"].Adapter().(*outboundgroup.Selector).Set("original-node"); err != nil {
						t.Fatal(err)
					}
					tunnel.SetMode(tunnel.Global)
				case "special":
					lab.special, original, kind = "original-node", "original-node", tunnel.RouteResolutionSpecialProxy
				}
				result := lab.request(t, network, host, ip, true)
				if result.resolution.Kind != kind || result.resolution.OriginalAdapter != original || result.resolution.RuleIndexKnown || !ruleauthority.IsCurrent(result.resolution.AuthoritySource) {
					t.Fatalf("engine/special control did not preserve real native decision: %+v", result.resolution)
				}
				for _, event := range result.attempts {
					if event.CandidateAdapter != original || event.RouteSelectionKind != "" || event.CatalogIdentitySHA256 != "" {
						t.Fatalf("engine/special outlet acquired fixed authority: %+v", event)
					}
				}
				if result.metadata != nil && (result.metadata.RouteFixedAdmission != nil || result.metadata.RoutePlanEnforced || result.metadata.RoutePlanApplied) {
					t.Fatalf("mode control retained fixed admission: %+v", result.metadata)
				}
				wantOriginal := int64(1)
				if mode == "direct" {
					wantOriginal = 0
				}
				if lab.originTCP.Load()+lab.originUDP.Load() != 1 || lab.fixed.connections.Load() != 0 || lab.original.connections.Load() != wantOriginal {
					t.Fatal("native mode/special control did not keep exact original full-response socket path")
				}
			})
		}
	}
}
