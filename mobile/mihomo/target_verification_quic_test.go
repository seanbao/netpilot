package mihomo

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	http "github.com/metacubex/http"
	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/tunnel"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	tls "github.com/metacubex/tls"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

const (
	targetQUICFixtureHost = "quic-check.example"
	targetQUICFixturePath = "/verification-resource"
	targetQUICFixtureBody = "complete HTTP/3 verification resource\n"
)

var (
	targetQUICAssociation = targetverify.Layer{Name: "adapter", Outcome: "returned_packet_connection"}
	targetQUICVerified    = targetverify.Layer{Name: "quic_handshake", Outcome: "verified"}
	targetHTTP3Verified   = targetverify.Layer{Name: "http3", Outcome: "verified"}
)

func TestTargetVerificationQUICHandshakeAndHTTP3(t *testing.T) {
	for _, tc := range []struct {
		name, mode, failure string
		contractHash        string
		bodyLimit           int64
		trust, matchingIP   bool
	}{
		{name: "handshake", mode: routing.TargetVerificationQUICHandshake, trust: true, matchingIP: true},
		{name: "matching_SHA256", mode: routing.TargetVerificationHTTP3, trust: true, matchingIP: true, bodyLimit: 1024},
		{name: "mismatched_SHA256", mode: routing.TargetVerificationHTTP3, trust: true, matchingIP: true, bodyLimit: 1024,
			contractHash: quicVerificationHash([]byte("different")), failure: "contract_mismatch"},
		{name: "HTTP3_body_budget", mode: routing.TargetVerificationHTTP3, trust: true, matchingIP: true, bodyLimit: 4,
			failure: "byte_budget_exhausted"},
		{name: "untrusted_certificate", mode: routing.TargetVerificationQUICHandshake, matchingIP: true, failure: "certificate_invalid"},
		{name: "wrong_certificate_identity", mode: routing.TargetVerificationQUICHandshake, trust: true, failure: "certificate_invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origin, cert, requests := targetQUICOrigin(t, targetQUICFixtureBody, tc.matchingIP)
			roots := x509.NewCertPool()
			if tc.trust {
				roots.AddCert(cert)
			}
			_, request := manualVerificationFixture(t, roots)
			request.Target.Protocol = routing.TargetUDP
			request.Target.Port = origin.LocalAddr().(*net.UDPAddr).AddrPort().Port()
			request.VerificationMode = &tc.mode
			if tc.mode == routing.TargetVerificationHTTP3 {
				request.HTTP = &targetverify.HTTPContract{Path: targetQUICFixturePath, StatusCode: 200,
					BodySHA256: quicVerificationHash([]byte(targetQUICFixtureBody)), BodyLimit: tc.bodyLimit}
				if tc.contractHash != "" {
					request.HTTP.BodySHA256 = tc.contractHash
				}
			}

			receipt := runQUICVerification(t, request)
			if receipt.Disposition != "completed" || receipt.VerificationMode != tc.mode || len(receipt.Results) != 1 {
				t.Fatalf("unexpected verification receipt: %+v", receipt)
			}
			row := receipt.Results[0]
			if row.ActualAdapter != "DIRECT" || !reflect.DeepEqual(row.ActualChain, []string{"DIRECT"}) ||
				!row.ContextValid || row.Layers[0] != targetQUICAssociation || row.ReadBytes <= 0 || row.WrittenBytes <= 0 {
				t.Fatalf("missing bounded UDP association evidence: %+v", row)
			}
			if tc.failure == "certificate_invalid" {
				assertQUICLayers(t, row, targetQUICAssociation, targetverify.Layer{Name: "quic_handshake", Outcome: "failed", Failure: tc.failure})
				if row.NegotiatedALPN != "" || row.QUICHandshakeMS != 0 || row.CertificateSHA256 != "" || requests.Load() != 0 {
					t.Fatalf("failed certificate promoted to QUIC or HTTP/3 evidence: %+v", row)
				}
				return
			}
			assertQUICIdentity(t, row, cert)
			if request.HTTP == nil {
				assertQUICLayers(t, row, targetQUICAssociation, targetQUICVerified)
				if requests.Load() != 0 || row.HTTPContractID != "" {
					t.Fatalf("handshake-only check sent an HTTP request: %+v", row)
				}
				return
			}
			if requests.Load() != 1 || row.HTTPStatus != 200 || row.HTTPContractID != targetverify.ContractID(request.Target, *request.HTTP) {
				t.Fatalf("missing HTTP/3 request or contract binding: %+v", row)
			}
			content := targetHTTP3Verified
			switch tc.failure {
			case "byte_budget_exhausted":
				content = targetverify.Layer{Name: "http3", Outcome: "unknown", Failure: tc.failure}
				if row.BodyComplete || row.BodyBytes != tc.bodyLimit+1 {
					t.Fatalf("oversized HTTP/3 body became complete: %+v", row)
				}
			default:
				if !row.BodyComplete || row.BodyBytes != int64(len(targetQUICFixtureBody)) ||
					row.BodySHA256 != quicVerificationHash([]byte(targetQUICFixtureBody)) {
					t.Fatalf("missing actual status or full body proof: %+v", row)
				}
				if tc.failure != "" {
					content = targetverify.Layer{Name: "http3", Outcome: "failed", Failure: tc.failure}
				}
			}
			assertQUICLayers(t, row, targetQUICAssociation, targetQUICVerified, content)
		})
	}
}

func TestTargetVerificationQUICUsesRequestedDNSAndRuleAddressFamily(t *testing.T) {
	for _, tc := range []struct {
		family              routing.TargetAddressFamily
		network, bind, deny string
	}{
		{routing.TargetFamilyIPv6, "udp6", "[::1]:0", "127.0.0.1/32"},
		{routing.TargetFamilyIPv4, "udp4", "127.0.0.1:0", "::1/128"},
	} {
		t.Run(string(tc.family), func(t *testing.T) {
			origin, cert, _ := targetQUICOriginOn(t, targetQUICFixtureBody, false, tc.network, tc.bind)
			roots := x509.NewCertPool()
			roots.AddCert(cert)
			dns, request := manualVerificationFixtureWithIPv6(t, roots, true)
			dns.answerIP.Store("127.0.0.1")
			dns.mode.Store(1)
			wrongFamily, err := RC.NewIPCIDR(tc.deny, "REJECT")
			if err != nil {
				t.Fatal(err)
			}
			tunnel.UpdateRules([]C.Rule{wrongFamily, RC.NewMatch("DIRECT")}, nil, nil)
			request.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: targetQUICFixtureHost,
				Port: origin.LocalAddr().(*net.UDPAddr).AddrPort().Port(), Protocol: routing.TargetUDP, Family: tc.family}
			mode := routing.TargetVerificationQUICHandshake
			request.VerificationMode = &mode
			receipt := runQUICVerification(t, request)
			if receipt.Disposition != "completed" || receipt.OriginalAdapter != "DIRECT" || len(receipt.Results) != 1 ||
				receipt.DNSExchanges != 1 || dns.queries.Load() != 1 {
				t.Fatalf("requested family did not select the matching DNS answer and rule: %+v", receipt)
			}
			assertQUICLayers(t, receipt.Results[0], targetQUICAssociation, targetQUICVerified)
			assertQUICIdentity(t, receipt.Results[0], cert)
		})
	}
}

func TestQUICVerificationHandshakeMillisClampsToReceiptBounds(t *testing.T) {
	for _, tc := range []struct {
		elapsed time.Duration
		want    uint32
	}{
		{time.Microsecond, 1},
		{25 * time.Millisecond, 25},
		{targetverify.MaxDuration, 15_000},
		{targetverify.MaxDuration + time.Millisecond, 15_000},
	} {
		if got := targetQUICHandshakeMillis(tc.elapsed); got != tc.want {
			t.Errorf("handshake duration %s = %d ms, want %d ms", tc.elapsed, got, tc.want)
		}
	}
}

func TestTargetVerificationQUICAssociationWithoutHandshake(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		sink, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		defer sink.Close()
		_, request := manualVerificationFixture(t, nil)
		mode := routing.TargetVerificationQUICHandshake
		request.VerificationMode = &mode
		request.Target.Protocol = routing.TargetUDP
		request.Target.Port = sink.LocalAddr().(*net.UDPAddr).AddrPort().Port()
		request.TimeoutMS, request.DeadlineUnixMS = 750, time.Now().Add(750*time.Millisecond).UnixMilli()
		receipt := runQUICVerification(t, request)
		if len(receipt.Results) != 1 || receipt.Disposition != "cancelled" {
			t.Fatalf("silent UDP peer did not time out: %+v", receipt)
		}
		row := receipt.Results[0]
		assertQUICLayers(t, row, targetQUICAssociation, targetverify.Layer{Name: "quic_handshake", Outcome: "unknown", Failure: "timeout"})
		if row.NegotiatedALPN != "" || row.QUICHandshakeMS != 0 || row.ReadBytes != 0 || row.WrittenBytes == 0 {
			t.Fatalf("silent peer produced handshake proof: %+v", row)
		}
	})
	t.Run("no_UDP_support", func(t *testing.T) {
		_, request := manualVerificationFixture(t, nil)
		proxy := &targetQUICNoUDPProxy{Proxy: adapter.NewProxy(outbound.NewDirect())}
		tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": proxy}, nil)
		mode := routing.TargetVerificationQUICHandshake
		request.VerificationMode = &mode
		request.Target.Protocol = routing.TargetUDP
		receipt := runQUICVerification(t, request)
		if receipt.Disposition != "completed" || len(receipt.Results) != 1 || proxy.calls.Load() != 0 {
			t.Fatalf("unsupported adapter reached an active dial: %+v", receipt)
		}
		row := receipt.Results[0]
		assertQUICLayers(t, row, targetverify.Layer{Name: "adapter", Outcome: "failed", Failure: "udp_unsupported"})
		if row.WrittenBytes != 0 || row.ReadBytes != 0 || len(row.ActualChain) != 0 || row.NegotiatedALPN != "" {
			t.Fatalf("unsupported adapter returned transport proof: %+v", row)
		}
	})
	t.Run("ordinary_UDP", func(t *testing.T) {
		_, request := manualVerificationFixture(t, nil)
		request.Target.Protocol, request.Target.Port = routing.TargetUDP, 53
		encoded, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := BeginTargetVerificationJSON(string(encoded)); !errors.Is(err, routing.ErrInvalidTargetComparison) {
			t.Fatalf("non-QUIC UDP reached verification admission: %v", err)
		}
	})
}

func TestTargetVerificationQUICOriginalAndFixedCandidate(t *testing.T) {
	original, originalCert, originalRequests := targetQUICOrigin(t, "different response on the original path", false)
	candidate, candidateCert, candidateRequests := targetQUICOrigin(t, targetQUICFixtureBody, false)
	originalRelay, candidateRelay := newScopedUDPRelayFixture(t), newScopedUDPRelayFixture(t)
	roots := x509.NewCertPool()
	roots.AddCert(originalCert)
	roots.AddCert(candidateCert)
	dns, request := manualVerificationFixture(t, roots)
	// This public-looking address is matched only inside the loopback relays.
	// Both outlets receive the same pinned wire destination and TLS server name.
	peer := netip.AddrPortFrom(netip.MustParseAddr("8.8.8.8"), candidate.LocalAddr().(*net.UDPAddr).AddrPort().Port())
	scopedQUICFallbackAllow(originalRelay, peer, original)
	scopedQUICFallbackAllow(candidateRelay, peer, candidate)
	source := fmt.Sprintf(`mode: rule
proxies:
  - {name: original-node, type: socks5, server: 127.0.0.1, port: %d, udp: true}
  - {name: selected-node, type: socks5, server: 127.0.0.1, port: %d, udp: true}
proxy-groups:
  - {name: AUTO, type: select, proxies: [original-node, DIRECT]}
  - {name: FIXED, type: select, proxies: [selected-node, DIRECT]}
rules:
  - DOMAIN,%s,AUTO
  - MATCH,REJECT
`, originalRelay.tcp.Addr().(*net.TCPAddr).Port, candidateRelay.tcp.Addr().(*net.TCPAddr).Port, targetQUICFixtureHost)
	snapshot, _ := noScopeGrantPipelineFixtureWithYAML(t, source, "original-node", model.RuleOverlay{
		Enabled: true, Kind: "DOMAIN", Value: targetQUICFixtureHost, FixedPath: &model.PathRef{Type: "proxy_group", Name: "FIXED"},
	})
	dns.source.OwnerEpoch = snapshot.CatalogExecution.Source.OwnerEpoch
	dns.source.ArtifactSHA256 = snapshot.CatalogExecution.Source.ArtifactSHA256
	dns.source.AndroidNetworkGeneration, dns.source.NetworkGeneration, dns.source.DNSEpoch =
		snapshot.AndroidNetworkGeneration, snapshot.NetworkGeneration, snapshot.DNSEpoch
	networkID, dnsID, err := resolver.DNSObservationContextIDs(snapshot.AndroidNetworkGeneration, snapshot.NetworkGeneration, snapshot.DNSEpoch)
	if err != nil {
		t.Fatal(err)
	}
	dns.source.NetworkContextID, dns.source.DNSContextID = networkID, dnsID
	request.Ticket.Source = installMobileDNSSource(t, dns.source)
	request.Ticket.RouteSnapshotSHA256, request.Ticket.RouteSnapshotGeneration = snapshot.ContentSHA256, snapshot.Generation
	request.ProfileID = snapshot.ProfileIdentity.ID
	request.Target = routing.TargetIdentity{Kind: routing.TargetDomain, Value: targetQUICFixtureHost,
		Port: peer.Port(), Protocol: routing.TargetUDP, Family: routing.TargetFamilyIPv4}
	request.FixedDestinationIP = peer.Addr().String()
	mode := routing.TargetVerificationHTTP3
	request.VerificationMode = &mode
	request.HTTP = &targetverify.HTTPContract{Path: targetQUICFixturePath, StatusCode: 200,
		BodySHA256: quicVerificationHash([]byte(targetQUICFixtureBody)), BodyLimit: 1024}
	request.CandidateTags, request.UseRulePaths = nil, true
	request.DeadlineUnixMS = time.Now().Add(3 * time.Second).UnixMilli()

	receipt := runQUICVerification(t, request)
	if receipt.Disposition != "completed" || receipt.OriginalAdapter != "AUTO" || receipt.FixedDestinationIP != peer.Addr().String() ||
		receipt.DNSExchanges != 0 || receipt.ComparisonIdentitySHA256 != "" || len(receipt.Results) != 2 {
		t.Fatalf("did not compare the current authorized outlets at the same destination: %+v", receipt)
	}
	a, b := receipt.Results[0], receipt.Results[1]
	if a.ActualAdapter != "AUTO" || !reflect.DeepEqual(a.ActualChain, []string{"original-node", "AUTO"}) ||
		b.ActualAdapter != "FIXED" || !reflect.DeepEqual(b.ActualChain, []string{"selected-node", "FIXED"}) ||
		originalRelay.associations.Load() != 1 || candidateRelay.associations.Load() != 1 ||
		originalRequests.Load() != 1 || candidateRequests.Load() != 1 {
		t.Fatalf("both configured wire paths were not exercised independently: %+v", receipt.Results)
	}
	assertQUICIdentity(t, a, originalCert)
	assertQUICIdentity(t, b, candidateCert)
	assertQUICLayers(t, a, targetQUICAssociation, targetQUICVerified, targetverify.Layer{Name: "http3", Outcome: "failed", Failure: "contract_mismatch"})
	assertQUICLayers(t, b, targetQUICAssociation, targetQUICVerified, targetHTTP3Verified)
	if !b.BodyComplete || b.BodySHA256 != request.HTTP.BodySHA256 || a.BodySHA256 == b.BodySHA256 {
		t.Fatalf("same-address comparison obscured different responses: %+v", receipt.Results)
	}

	request.Ticket.VerificationID = "verify:unfixed"
	request.CandidateTags, request.UseRulePaths = []string{"AUTO", "FIXED"}, false
	request.FixedDestinationIP = ""
	request.DeadlineUnixMS = time.Now().Add(3 * time.Second).UnixMilli()
	denied := runQUICVerification(t, request)
	if denied.Disposition != "rejected" || denied.ReasonCode != "candidate_not_authorized" ||
		originalRelay.associations.Load() != 1 || candidateRelay.associations.Load() != 1 {
		t.Fatalf("unfixed request borrowed the alternate path: %+v", denied)
	}
}

func TestTargetVerificationQUICCleanupRetainsAdmission(t *testing.T) {
	sink, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	_, request := manualVerificationFixture(t, nil)
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	proxy := &targetQUICHeldCloseProxy{Proxy: adapter.NewProxy(outbound.NewDirect()), release: release}
	tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": proxy}, nil)
	mode := routing.TargetVerificationQUICHandshake
	request.VerificationMode = &mode
	request.Target.Protocol = routing.TargetUDP
	request.Target.Port = sink.LocalAddr().(*net.UDPAddr).AddrPort().Port()
	request.TimeoutMS, request.DeadlineUnixMS = 750, time.Now().Add(750*time.Millisecond).UnixMilli()
	if admitted := beginManualVerification(t, request); admitted.Disposition != "running" {
		t.Fatalf("probe not admitted: %+v", admitted)
	}
	pending := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool {
		return r.NativeCallsPending
	})
	if pending.Disposition != "running" || pending.ReasonCode != "cleanup_pending" || len(pending.Results) != 1 {
		t.Fatalf("timed-out packet close did not retain the job: %+v", pending)
	}
	assertQUICLayers(t, pending.Results[0], targetverify.Layer{Name: "check", Outcome: "unknown", Failure: "timeout"})
	successor := request
	successor.Ticket.VerificationID = "verify:successor"
	successor.DeadlineUnixMS = time.Now().Add(750 * time.Millisecond).UnixMilli()
	if denied := beginManualVerification(t, successor); denied.ReasonCode != "capacity_exhausted" {
		t.Fatalf("new job reused a slot with incomplete cleanup: %+v", denied)
	}
	unblock()
	if settled := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" }); settled.Disposition != "cancelled" || settled.NativeCallsPending {
		t.Fatalf("closed connection did not settle: %+v", settled)
	}
}

type targetQUICHeldCloseProxy struct {
	C.Proxy
	release <-chan struct{}
}

func (p *targetQUICHeldCloseProxy) ListenPacketContext(ctx context.Context, metadata *C.Metadata) (C.PacketConn, error) {
	conn, err := p.Proxy.ListenPacketContext(ctx, metadata)
	if err != nil {
		return conn, err
	}
	return &targetQUICHeldPacketConn{PacketConn: conn, release: p.release}, nil
}

type targetQUICHeldPacketConn struct {
	C.PacketConn
	release <-chan struct{}
}

func (c *targetQUICHeldPacketConn) Close() error {
	err := c.PacketConn.Close()
	<-c.release
	return err
}

type targetQUICNoUDPProxy struct {
	C.Proxy
	calls atomic.Int64
}

func (*targetQUICNoUDPProxy) SupportUDP() bool { return false }

func (p *targetQUICNoUDPProxy) ListenPacketContext(context.Context, *C.Metadata) (C.PacketConn, error) {
	p.calls.Add(1)
	return nil, C.ErrNotSupport
}

func runQUICVerification(t *testing.T, request targetVerificationBegin) targetVerificationReceipt {
	t.Helper()
	before, err := RouteAttemptObservationStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	if receipt := beginManualVerification(t, request); receipt.Disposition != "running" || receipt.VerificationMode != request.mode() {
		t.Fatalf("QUIC verification not admitted: %+v", receipt)
	}
	receipt := awaitManualVerification(t, request.Ticket, func(r targetVerificationReceipt) bool { return r.Disposition != "running" })
	if receipt.NativeCallsPending {
		t.Fatalf("terminal receipt published before cleanup: %+v", receipt)
	}
	after, err := RouteAttemptObservationStatusJSON()
	if err != nil || after != before {
		t.Fatalf("manual QUIC check published routing observations: %v", err)
	}
	return receipt
}

func assertQUICLayers(t *testing.T, row targetVerificationResult, want ...targetverify.Layer) {
	t.Helper()
	if !reflect.DeepEqual(row.Layers, want) ||
		row.ReadBytes < 0 || row.ReadBytes > targetverify.MaxReadBytes ||
		row.WrittenBytes < 0 || row.WrittenBytes > targetverify.MaxWriteBytes {
		t.Fatalf("wrong layer facts or exceeded wire budgets: %+v, want layers %+v", row, want)
	}
}

func assertQUICIdentity(t *testing.T, row targetVerificationResult, cert *x509.Certificate) {
	t.Helper()
	if !row.ContextValid || row.NegotiatedALPN != "h3" || row.QUICHandshakeMS == 0 ||
		row.CertificateSHA256 != quicVerificationHash(cert.Raw) || row.ReadBytes == 0 || row.WrittenBytes == 0 {
		t.Fatalf("missing certificate-verified QUIC, TLS and ALPN facts: %+v", row)
	}
}

func targetQUICOrigin(t *testing.T, body string, loopbackCertificate bool) (net.PacketConn, *x509.Certificate, *atomic.Int64) {
	t.Helper()
	return targetQUICOriginOn(t, body, loopbackCertificate, "udp4", "127.0.0.1:0")
}

func targetQUICOriginOn(t *testing.T, body string, loopbackCertificate bool, network, address string) (net.PacketConn, *x509.Certificate, *atomic.Int64) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{targetQUICFixtureHost},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if loopbackCertificate {
		template.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := net.ListenPacket(network, address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = packet.Close() })
	listener, err := quic.Listen(packet, &tls.Config{NextProtos: []string{"h3"}, MinVersion: tls.VersionTLS13,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	requests := &atomic.Int64{}
	server := &http3.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		host, _, _ := net.SplitHostPort(r.Host)
		requestBody, err := io.ReadAll(io.LimitReader(r.Body, 1))
		if r.ProtoMajor != 3 || r.TLS == nil || r.TLS.Version != tls.VersionTLS13 ||
			r.TLS.NegotiatedProtocol != "h3" || r.Method != http.MethodGet || r.URL.Path != targetQUICFixturePath ||
			r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" ||
			r.Header.Get("Proxy-Authorization") != "" || len(requestBody) != 0 || err != nil ||
			(loopbackCertificate && host != "127.0.0.1") ||
			(!loopbackCertificate && (host != targetQUICFixtureHost || r.TLS.ServerName != targetQUICFixtureHost)) {
			t.Errorf("unexpected HTTP/3 request identity, protocol or credentials")
		}
		w.Header().Set("Set-Cookie", "fixture=never-replayed")
		_, _ = io.WriteString(w, body)
	})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.ServeListener(listener)
	}()
	t.Cleanup(func() { _ = server.Close(); _ = listener.Close(); <-done })
	return packet, cert, requests
}
