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
	C "github.com/metacubex/mihomo/constant"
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
	go func() {
		defer close(done)
		for {
			data := make([]byte, 65536)
			n, peer, err := front.ReadFrom(data)
			if err != nil {
				return
			}
			packet := &scopedUDPActualIngressPacket{payload: data[:n], local: peer, write: func(reply []byte, _ net.Addr) (int, error) { return front.WriteTo(reply, peer) }}
			tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: host,
				DstIP: destination.Addr(), DstPort: destination.Port()})
		}
	}()
	t.Cleanup(func() { _ = front.Close(); <-done })
	return front
}

func TestScopedUDPActualHeldQUICSurvivesPublicRevokeAndOriginalDeadline(t *testing.T) {
	f, planning, relay, _, _, _, destination := scopedUDPActualLab(t, "udp6")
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
	lease := collection.private.core.Leases()[0]
	originalDeadline := lease.Binding().ValidUntilUnixMS
	front := scopedUDPActualIngress(t, "scope.example", documentationPeer)
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		qcfg.KeepAlivePeriod = time.Second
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
	rows := DrainScopedEnhancementUDPOutcomes(64)
	result, err := learner.Ingest(context.Background(), rows)
	if err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("actual QUIC underlying UDP receipt", result, err)
	}
	var query appservice.RuntimeEnhancementTargetQuery
	for _, w := range rows {
		if w.Facts().Kind == "datagram_bidirectional" {
			query = w.Facts().Query
		}
	}
	if query.Target.Identity.Protocol != routing.TargetUDP || query.Target.Identity.Port != 443 {
		t.Fatal("encrypted QUIC inferred as TLS/HTTP Core evidence")
	}
	if health, ok := learner.Read(lease, query, time.Now().UnixMilli()); !ok || len(health.Health) != 1 || health.Health[0].Health.ConnectLatencyP50MS != 0 || health.Trial != nil {
		t.Fatal("UDP outcome fabricated RTT/transfer proof", health)
	}
	// Reachable origin, trusted root, wrong requested TLS name: the UDP exchange
	// can be real while certificate/HTTP completion is explicitly not true.
	badFront := scopedUDPActualIngress(t, "invalid.example", documentationPeer)
	badTransport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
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
