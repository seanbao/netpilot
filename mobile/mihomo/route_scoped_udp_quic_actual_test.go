package mihomo

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	http "github.com/metacubex/http"
	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	componentSniffer "github.com/metacubex/mihomo/component/sniffer"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	snifferTypes "github.com/metacubex/mihomo/constant/sniffer"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	tls "github.com/metacubex/tls"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

type scopedUDPActualIngressPacket struct {
	payload []byte
	local   net.Addr
	write   func([]byte, net.Addr) (int, error)
}

func (p *scopedUDPActualIngressPacket) Data() []byte        { return p.payload }
func (p *scopedUDPActualIngressPacket) LocalAddr() net.Addr { return p.local }
func (*scopedUDPActualIngressPacket) Drop()                 {}
func (p *scopedUDPActualIngressPacket) WriteBack(data []byte, from net.Addr) (int, error) {
	return p.write(data, from)
}

// Actual loopback datagrams enter the unmodified public native packet handler.
// It is a host ingress fixture, not a real Android/TUN capture or UDP witness.
func scopedUDPActualIngress(t *testing.T, host string, destination netip.AddrPort) net.PacketConn {
	t.Helper()
	front, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var handled sync.WaitGroup
	go func() {
		defer close(done)
		for {
			data := make([]byte, 65536)
			n, peer, err := front.ReadFrom(data)
			if err != nil {
				return
			}
			ingress := &scopedUDPActualIngressPacket{payload: data[:n], local: peer, write: func(reply []byte, _ net.Addr) (int, error) { return front.WriteTo(reply, peer) }}
			handled.Add(1)
			packet := &pinTrackedIngressPacket{scopedUDPActualIngressPacket: ingress, finished: &handled}
			tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: host,
				DstIP: destination.Addr(), DstPort: destination.Port()})
		}
	}()
	t.Cleanup(func() {
		_ = front.SetReadDeadline(time.Now())
		<-done
		handled.Wait()
		_ = front.Close()
	})
	return front
}

func TestScopedUDPSetupFailureRetryUsesOriginalObservation(t *testing.T) {
	now := time.Now().UnixMilli()
	for _, age := range []int64{0, 501} {
		row := &ScopedEnhancementUDPOutcome{facts: appservice.RuntimeEnhancementTargetOutcome{
			Kind: "adapter_error", ObservedAtUnixMS: now - age,
		}}
		if row.TerminalObservationRetryUntilUnixMS() != now-age+500 || row.TargetObservationPending() != (age == 0) {
			t.Fatalf("wrong setup failure retry at age %d", age)
		}
		row.AcknowledgeCommittedTargetObservation()
		if row.TargetObservationPending() {
			t.Fatal("acknowledged setup failure is still pending")
		}
	}
}

func TestScopedUDPActualHeldQUICSurvivesPublicRevokeAndOriginalDeadline(t *testing.T) {
	t.Run("v1_explicit", func(t *testing.T) {
		testScopedUDPActualHeldQUIC(t, quic.Version1, "quic_v1_initial", false)
	})
	t.Run("v2_verified_fake_ip", func(t *testing.T) {
		testScopedUDPActualHeldQUIC(t, quic.Version2, "quic_v2_initial", true)
	})
}

func enableScopedUDPTestSniffer(t *testing.T, forceDomain ...C.DomainMatcher) {
	t.Helper()
	if tunnel.IsSniffing() {
		t.Fatal("fixture requires the original sniffer to be inactive")
	}
	dispatcher, err := componentSniffer.NewDispatcher(&componentSniffer.Config{
		Enable: true, ParsePureIp: true, ForceDomain: forceDomain,
		Sniffers: map[snifferTypes.Type]componentSniffer.SnifferConfig{snifferTypes.QUIC: {OverrideDest: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateSniffer(dispatcher)
	t.Cleanup(func() {
		disabled, _ := componentSniffer.NewDispatcher(&componentSniffer.Config{})
		tunnel.UpdateSniffer(disabled)
	})
}

func TestScopedUDPSniffRequiredQUICRespectsNativeReject(t *testing.T) {
	f, planning, relay, otherRelay, _, _, destination := scopedUDPActualLab(t, "udp4")
	force := trie.New[struct{}]()
	for _, host := range []string{"scope.example", "blocked.example"} {
		if err := force.Insert(host, struct{}{}); err != nil {
			t.Fatal(err)
		}
	}
	enableScopedUDPTestSniffer(t, force.NewDomainSet())
	ordinal := uint32(0)
	_, _ = scopedMigrationInstall(t, f, planning, &ordinal, 50304)
	if tunnel.RouteScopedUDPAssociationLaneAvailable("") || tunnel.RouteScopedUDPAssociationLaneAvailable("scope.example") {
		t.Fatal("unresolved and force-domain targets must use native sniffing")
	}
	blockedSNI := captureScopedQUICInitial(t, "blocked.example")
	allowedSNI := captureScopedQUICInitial(t, "scope.example")
	for _, test := range []struct {
		name, host string
		datagram   []byte
	}{
		{"pure_ip", "", blockedSNI},
		{"force_domain", "scope.example", blockedSNI},
		{"force_domain_original_reject", "blocked.example", allowedSNI},
	} {
		t.Run(test.name, func(t *testing.T) {
			matches := make(chan tunnel.RouteResolution, 1)
			tunnel.SetRouteResolutionObserver(func(row tunnel.RouteResolution) {
				if row.Network == "udp" && row.DestinationPort == 443 && row.OriginalAdapter == "REJECT" {
					select {
					case matches <- row:
					default:
					}
				}
			})
			defer tunnel.ClearRouteResolutionObserver()
			local, err := net.ListenPacket("udp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer local.Close()
			packet := &scopedIngressPacket{payload: test.datagram, local: local.LocalAddr(), reply: make(chan []byte, 1), dropped: make(chan struct{})}
			tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: test.host, DstIP: destination, DstPort: 443})
			select {
			case row := <-matches:
				if row.Host != "blocked.example" || row.OriginalAdapter != "REJECT" {
					t.Fatalf("original rules did not receive the native sniffed host: %q -> %q", row.Host, row.OriginalAdapter)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("native QUIC sniff and match did not run")
			}
			select {
			case <-packet.dropped:
			case <-time.After(time.Second):
				t.Fatal("native REJECT did not settle packet ownership")
			}
			select {
			case reply := <-packet.reply:
				t.Fatalf("rejected QUIC received %d bytes", len(reply))
			default:
			}
		})
	}
	if relay.associations.Load() != 0 || otherRelay.associations.Load() != 0 || len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
		t.Fatal("native REJECT allocated a scoped proxy or learned a datagram")
	}
}

func captureScopedQUICInitial(t *testing.T, host string) []byte {
	t.Helper()
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	if err := socket.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := quic.DialAddr(ctx, socket.LocalAddr().String(),
			&tls.Config{ServerName: host, NextProtos: []string{"h3"}, CurvePreferences: []tls.CurveID{tls.X25519}},
			&quic.Config{Versions: []quic.Version{quic.Version2}})
		if err == nil {
			_ = conn.CloseWithError(0, "")
		}
	}()
	defer func() { cancel(); <-done }()
	packet := make([]byte, 2048)
	n, _, err := socket.ReadFrom(packet)
	if err != nil {
		t.Fatal("capture actual client Initial", err)
	}
	if info, ok := componentSniffer.InspectQUICInitial(packet[:n]); !ok || info.SNI != host {
		t.Fatalf("fixture needs a single complete ClientHello: %+v", info)
	}
	return packet[:n]
}

func testScopedUDPActualHeldQUIC(t *testing.T, version quic.Version, initialState string, fakeIP bool) {
	t.Helper()
	f, planning, relay, _, _, _, destination := scopedUDPActualLab(t, "udp6")
	enableScopedUDPTestSniffer(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "scope.example"}, DNSNames: []string{"scope.example"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	pc, err := net.ListenPacket("udp6", "[::1]:0")
	if err != nil {
		t.Fatal("actual IPv6 HTTP3 origin", err)
	}
	documentationPeer := netip.AddrPortFrom(destination, 443)
	ingressPeer, ingressHost := documentationPeer, "scope.example"
	if fakeIP {
		ingressPeer, ingressHost = scopedQUICMappedEndpoint(t, ingressHost, destination), ""
	}
	relay.mu.Lock()
	relay.allowed[documentationPeer.String()] = pc.LocalAddr().(*net.UDPAddr)
	relay.mu.Unlock()
	body := bytes.Repeat([]byte("actual held HTTP3 native scoped IPv6 origin body\n"), 8192)
	var requests atomic.Int64
	requestID := "scoped-udp-quic-held-once"
	serverReceipt := make(chan string, 2)
	bodyStarted, resume := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(resume) }) }
	t.Cleanup(release)
	server := &http3.Server{TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS13},
		QUICConfig: &quic.Config{Versions: []quic.Version{version}},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if r.ProtoMajor != 3 || r.TLS == nil || r.TLS.ServerName != "scope.example" || r.URL.Path != "/complete" ||
				r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
				t.Error("actual HTTP3 request/security identity changed")
			}
			id := r.Header.Get("X-Lab-Request")
			serverReceipt <- id
			w.Header().Set("X-Lab-Request", id)
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
			_, _ = w.Write(body[:4096])
			w.(http.Flusher).Flush()
			close(bodyStarted)
			<-resume
			_, _ = w.Write(body[4096:])
		})}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(pc) }()
	t.Cleanup(func() { release(); _ = server.Close(); _ = pc.Close(); <-serverDone })
	collection, learner := scopedMigrationInstall(t, f, planning, nil, 50103)
	if status := scopedCollectionStatus(t); !status.Current || status.TCPOnly || !status.UDPEnabled || !status.UDPSniffBlocked {
		t.Fatal("active QUIC and native-sniffed UDP were not distinguished", status)
	}
	selections := make(chan tunnel.RouteSelectionDiagnosticResult, 4)
	t.Cleanup(tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if row.EventKind == "selection_return" && row.MetadataScoped {
			select {
			case selections <- row:
			default:
			}
		}
	}))
	lease := collection.private.core.Leases()[0]
	originalDeadline := lease.Binding().ValidUntilUnixMS
	front := scopedUDPActualIngress(t, ingressHost, ingressPeer)
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		qcfg.KeepAlivePeriod = time.Second
		qcfg.Versions = []quic.Version{version}
		return quic.DialAddr(ctx, front.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = transport.Close() })
	client := &http.Client{Transport: transport, Timeout: 45 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://scope.example/complete", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Lab-Request", requestID)
	response, err := client.Do(req)
	if err != nil {
		t.Fatal("actual authenticated HTTP3", err)
	}
	defer response.Body.Close()
	select {
	case <-bodyStarted:
	case <-time.After(time.Second):
		t.Fatal("real HTTP3 held body did not start")
	}
	first := make([]byte, 4096)
	if _, err := io.ReadFull(response.Body, first); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || response.ProtoMajor != 3 || response.TLS == nil || !response.TLS.HandshakeComplete ||
		len(response.TLS.VerifiedChains) == 0 || response.TLS.ServerName != "scope.example" || !bytes.Equal(first, body[:4096]) ||
		response.Header.Get("X-Lab-Request") != requestID || <-serverReceipt != requestID {
		t.Fatal("verified TLS/HTTP3 server/body identity missing")
	}
	select {
	case row := <-selections:
		if row.PlanReason != "confirmed_scoped_native_udp_rank" || !row.SelectorScoped {
			t.Fatal("QUIC bypassed scoped UDP Rank", row.PlanReason)
		}
	default:
		t.Fatal("QUIC was not scoped while sniffing was active")
	}
	rows := DrainScopedEnhancementUDPOutcomes(64)
	// The worker drains both kinds before doing storage I/O. Collect the
	// setup failure while its 500 ms retry window is live, independently
	// of how long ingesting the successful HTTP/3 observation takes.
	setup := DrainScopedEnhancementUDPObservations(64)
	if len(setup) != 1 || setup[0].Facts().Kind != "adapter_error" || setup[0].Facts().ErrorKind != "connection_refused" {
		t.Fatalf("original refused proxy must emit its concrete setup failure: rows=%d", len(setup))
	}
	failure := setup[0].(*ScopedEnhancementUDPOutcome)
	if failure.native.Association() != nil || !failure.TargetDatagramSetupFailed() || failure.native.MatchedBidirectional() {
		t.Fatal("concrete setup error acquired association or match custody")
	}
	if failure.TerminalObservationRetryUntilUnixMS() != failure.native.Facts().ObservedAtUnixMS+500 || !failure.TargetObservationPending() {
		t.Fatal("unacknowledged UDP setup failure lost its original retry window")
	}
	result, err := learner.Ingest(context.Background(), rows)
	if err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("actual QUIC underlying UDP receipt", result, err)
	}
	var query appservice.RuntimeEnhancementTargetQuery
	for _, w := range rows {
		if w.Facts().Kind == "datagram_bidirectional" {
			query = w.Facts().Query
			exchange, ok := w.(*ScopedEnhancementUDPOutcome).TargetDatagramExchange()
			if !ok || exchange.FirstReplyElapsedMS == 0 || exchange.QUICInitialState != initialState ||
				w.Facts().DestinationIsFakeIP != fakeIP {
				t.Fatal("actual QUIC first-reply facts lost", exchange, w.Facts().DestinationIsFakeIP)
			}
			t.Logf("scoped QUIC state=%s first_reply_elapsed_ms=%d", exchange.QUICInitialState, exchange.FirstReplyElapsedMS)
		}
	}
	if query.Target.Identity.Protocol != routing.TargetUDP || query.Target.Identity.Port != 443 {
		t.Fatal("encrypted QUIC inferred as TLS/HTTP Core evidence")
	}
	if health, ok := learner.Read(lease, query, time.Now().UnixMilli()); !ok || len(health.Health) != 1 || health.Health[0].Health.ConnectLatencyP50MS != 0 || health.Trial != nil {
		t.Fatal("UDP outcome fabricated RTT/transfer proof", health)
	}
	if result, err := learner.Ingest(t.Context(), setup); err != nil || result.Accepted != 1 || result.Ignored != 0 || !failure.settled.Load() || failure.TargetObservationPending() {
		t.Fatal("concrete pre-fallback failure did not settle on the control path", result, err)
	}
	// Reachable origin, trusted root, wrong requested TLS name: the UDP exchange
	// can be real while certificate/HTTP completion is explicitly not true.
	badFront := scopedUDPActualIngress(t, "invalid.example", documentationPeer)
	badTransport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		qcfg.Versions = []quic.Version{version}
		return quic.DialAddr(ctx, badFront.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = badTransport.Close() })
	badClient := &http.Client{Transport: badTransport, Timeout: 5 * time.Second}
	badResponse, badErr := badClient.Get("https://invalid.example/complete")
	if badResponse != nil {
		_ = badResponse.Body.Close()
	}
	if badErr == nil || !strings.Contains(badErr.Error(), "certificate") || !strings.Contains(badErr.Error(), "invalid.example") || requests.Load() != 1 {
		t.Fatal("reachable certificate mismatch did not fail before business HTTP", badErr, requests.Load())
	}
	badRows := DrainScopedEnhancementUDPOutcomes(64)
	badResult, err := learner.Ingest(context.Background(), badRows)
	if err != nil || badResult.Accepted != 1 || badResult.Ignored != 0 {
		t.Fatal("certificate negative must retain only real lower-layer UDP exchange", badResult, err)
	}
	for _, w := range badRows {
		if w.Facts().Flow != nil || w.Facts().Trial != nil || w.Facts().Query.Target.Identity.Value != "invalid.example" || w.Facts().Query.Target.Identity.Protocol != routing.TargetUDP {
			t.Fatal("certificate failure changed evidence level")
		}
	}
	scopedUDPActualRevoke(t, f, lease)
	if originalDeadline != lease.Binding().ValidUntilUnixMS || originalDeadline <= time.Now().UnixMilli() {
		t.Fatal("original deadline changed or real expiry counterfactual was not prepared")
	}
	wait := time.Until(time.UnixMilli(originalDeadline + 150))
	if wait <= 0 || wait > 31*time.Second {
		t.Fatal("unexpected actual original scope deadline", wait)
	}
	timer := time.NewTimer(wait)
	<-timer.C // Real clock, no test retiming/renewal/re-admission.
	if time.Now().UnixMilli() < originalDeadline || originalDeadline != lease.Binding().ValidUntilUnixMS || lease.Current() {
		t.Fatal("old scope authority revived after original actual deadline")
	}
	release()
	rest, err := io.ReadAll(io.LimitReader(response.Body, int64(len(body))))
	full := append(first, rest...)
	if err != nil || len(full) != len(body) || sha256.Sum256(full) != sha256.Sum256(body) || requests.Load() != 1 || relay.associations.Load() != 2 || len(serverReceipt) != 0 {
		t.Fatal("held actual QUIC body/socket was interrupted or business request replayed", err, len(full), requests.Load(), relay.associations.Load())
	}
	if len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
		t.Fatal("expired/revoked association renewed UDP learning")
	}
	t.Logf("actual UDP6 origin HTTP3/TLS1.3 verified SNI, one request id=%s fullbytes=%d SHA256=%x; originaldeadline=%d retained no newpc/replay after publicrevoke+actualexpiry; certnegative has UDP-only receipt; host ingress not Android VPN", requestID, len(full), sha256.Sum256(full), originalDeadline)
}

func scopedQUICMappedEndpoint(t *testing.T, ingressHost string, destination netip.Addr) netip.AddrPort {
	t.Helper()

	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/16"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	oldMapper, oldHosts := resolver.DefaultHostMapper, resolver.DefaultHosts
	resolver.DefaultHostMapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHostMapper, resolver.DefaultHosts = oldMapper, oldHosts })
	if err := resolver.DefaultHosts.Insert(ingressHost, resolver.HostValue{IPs: []netip.Addr{destination}}); err != nil {
		t.Fatal(err)
	}
	return netip.AddrPortFrom(pool.Lookup(ingressHost), 443)
}
