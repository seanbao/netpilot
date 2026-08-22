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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	http "github.com/metacubex/http"
	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	quic "github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/http3"
	tls "github.com/metacubex/tls"
)

type pinTrackedIngressPacket struct {
	*scopedUDPActualIngressPacket
	once     sync.Once
	finished *sync.WaitGroup
}

func (p *pinTrackedIngressPacket) Drop() { p.once.Do(func() { p.finished.Done() }) }

func TestScopedFakeIPPinActualHeldHTTP3FlushNewNativeBAndOriginalExpiry(t *testing.T) {
	f, planning, relayA, relayB, _, originB, destination := scopedUDPActualLab(t, "udp4")
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1})
	if err != nil {
		t.Fatal(err)
	}
	oldMapper, oldHosts := resolver.DefaultHostMapper, resolver.DefaultHosts
	mapper := dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	resolver.DefaultHostMapper = mapper
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHostMapper, resolver.DefaultHosts = oldMapper, oldHosts })
	for _, host := range []string{"scope.example", "other.example"} {
		if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{destination}}); err != nil {
			t.Fatal(err)
		}
	}
	fakeA := pool.Lookup("scope.example")
	observation, err := resolver.ObserveFakeIPMapping(fakeA)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "scope.example"}, DNSNames: []string{"scope.example"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	origin, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	peer := netip.AddrPortFrom(destination, 443)
	relayA.mu.Lock()
	relayA.allowed[peer.String()] = origin.LocalAddr().(*net.UDPAddr)
	relayA.mu.Unlock()
	relayB.mu.Lock()
	relayB.allowed[peer.String()] = originB.pc.LocalAddr().(*net.UDPAddr)
	relayB.mu.Unlock()
	body := bytes.Repeat([]byte("actual pinned fakeIP verified HTTP3 complete body\n"), 8192)
	var requests atomic.Int64
	resume := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(resume) }) }
	t.Cleanup(release)
	const id = "fakeip-pin-held-single-request"
	serverIDs := make(chan string, 2)
	server := &http3.Server{TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.ProtoMajor != 3 || r.TLS == nil || r.TLS.ServerName != "scope.example" || r.URL.Path != "/complete" || r.Method != http.MethodGet || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("actual pinned HTTP3 request identity changed")
		}
		serverIDs <- r.Header.Get("X-Lab-Request")
		w.Header().Set("X-Lab-Request", r.Header.Get("X-Lab-Request"))
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		_, _ = w.Write(body[:4096])
		w.(http.Flusher).Flush()
		<-resume
		_, _ = w.Write(body[4096:])
	})}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(origin) }()
	t.Cleanup(func() { release(); _ = server.Close(); _ = origin.Close(); <-serverDone })
	ordinal := uint32(0)
	collection, learner := scopedMigrationInstall(t, f, planning, &ordinal, 50501)
	lease := collection.private.core.Leases()[0]
	deadline := lease.Binding().ValidUntilUnixMS
	front, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	clientSource := make(chan net.Addr, 1)
	frontDone := make(chan struct{})
	var handled sync.WaitGroup
	go func() {
		defer close(frontDone)
		for {
			data := make([]byte, 65536)
			n, client, err := front.ReadFrom(data)
			if err != nil {
				return
			}
			select {
			case clientSource <- client:
			default:
			}
			handled.Add(1)
			packet := &pinTrackedIngressPacket{scopedUDPActualIngressPacket: &scopedUDPActualIngressPacket{payload: data[:n], local: client, write: func(reply []byte, _ net.Addr) (int, error) { return front.WriteTo(reply, client) }}, finished: &handled}
			tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, DstIP: fakeA, DstPort: 443})
		}
	}()
	t.Cleanup(func() { _ = front.Close(); <-frontDone; handled.Wait() })
	transport := &http3.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}, Dial: func(ctx context.Context, _ string, cfg *tls.Config, qcfg *quic.Config) (*quic.Conn, error) {
		qcfg.KeepAlivePeriod = time.Second
		return quic.DialAddr(ctx, front.LocalAddr().String(), cfg, qcfg)
	}}
	t.Cleanup(func() { _ = transport.Close() })
	client := &http.Client{Transport: transport, Timeout: 45 * time.Second}
	req, _ := http.NewRequest(http.MethodGet, "https://scope.example/complete", nil)
	req.Header.Set("X-Lab-Request", id)
	response, err := client.Do(req)
	if err != nil {
		t.Fatal("real fakeIP native HTTP3", err)
	}
	defer response.Body.Close()
	first := make([]byte, 4096)
	if _, err := io.ReadFull(response.Body, first); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || response.ProtoMajor != 3 || response.TLS == nil || !response.TLS.HandshakeComplete || len(response.TLS.VerifiedChains) == 0 || response.TLS.ServerName != "scope.example" || response.Header.Get("X-Lab-Request") != id || <-serverIDs != id || !bytes.Equal(first, body[:4096]) {
		t.Fatal("verified single server/security/body identity missing")
	}
	var source net.Addr
	select {
	case source = <-clientSource:
	case <-time.After(time.Second):
		t.Fatal("actual same-source ingress identity missing")
	}
	rows := DrainScopedEnhancementUDPOutcomes(64)
	if len(rows) != 1 {
		t.Fatalf("actual opaque fakeIP exchange count=%d", len(rows))
	}
	result, err := learner.Ingest(context.Background(), rows)
	if err != nil || result.Accepted != 1 {
		t.Fatal("real original source UDP exchange rejected", result, err)
	}
	if !observation.Current() {
		t.Fatal("original real mapping did not survive actual allocation")
	}
	// This is the real pool flush/recycle path. Active A occupancy must survive
	// independently of the ordinary LRU (Size1) and old unpinned reuse policy.
	if err := pool.FlushFakeIP(); err != nil {
		t.Fatal(err)
	}
	fakeB, err := pool.TryLookup("other.example")
	if err != nil || fakeB == fakeA {
		t.Fatal("B reused active A synthetic address", fakeB, fakeA, err)
	}
	if mapping := resolver.FindHostMappingByIP(fakeA); mapping.Host != "scope.example" || mapping.Confidence != "current_mapping" {
		t.Fatal("flush dropped held A native canonical mapping", mapping)
	}
	if pool.Lookup("scope.example") != fakeA {
		t.Fatal("held A mapping moved after LRU pressure")
	}
	if mapping := resolver.FindHostMappingByIP(fakeB); mapping.Host != "other.example" || mapping.Confidence != "current_mapping" {
		t.Fatal("B current independent native mapping missing", mapping)
	}
	otherBody := []byte("new B uses its original native exit, not pinned A")
	bPacket := &scopedIngressPacket{payload: otherBody, local: source, reply: make(chan []byte, 1), dropped: make(chan struct{})}
	tunnel.Tunnel.HandleUDPPacket(bPacket, &C.Metadata{Type: C.INNER, NetWork: C.UDP, DstIP: fakeB, DstPort: 443})
	select {
	case got := <-bPacket.reply:
		if !bytes.Equal(got, append([]byte("B:"), otherBody...)) {
			t.Fatal("new B borrowed A exit", string(got))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("new native B was dropped")
	}
	if relayA.associations.Load() != 1 || relayB.associations.Load() != 1 || originB.requests.Load() != 1 || requests.Load() != 1 {
		t.Fatal("pin duplicated association/request or rerouted B")
	}
	if len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
		t.Fatal("ungranted B borrowed A health authority")
	}
	scopedUDPActualRevoke(t, f, lease)
	if deadline != lease.Binding().ValidUntilUnixMS {
		t.Fatal("pin renewed original scope deadline")
	}
	wait := time.Until(time.UnixMilli(deadline + 100))
	if wait <= 0 || wait > 31*time.Second {
		t.Fatal("real original expiry counterfactual unavailable", wait)
	}
	timer := time.NewTimer(wait)
	<-timer.C
	if lease.Current() || pool.Lookup("scope.example") != fakeA {
		t.Fatal("mapping pin revived consent or abandoned held security session")
	}
	release()
	rest, err := io.ReadAll(io.LimitReader(response.Body, int64(len(body))))
	full := append(first, rest...)
	if err != nil || len(full) != len(body) || sha256.Sum256(full) != sha256.Sum256(body) || requests.Load() != 1 || relayA.associations.Load() != 1 || len(serverIDs) != 0 {
		t.Fatal("old verified pinned HTTP3 replayed/interrupted", err, len(full), requests.Load())
	}
	if len(DrainScopedEnhancementUDPOutcomes(64)) != 0 {
		t.Fatal("expired pin renewed learning")
	}
	// Close exactly the real original association, then prove occupancy can
	// again be recycled. No grant/DNS/read clock is rewritten for this test.
	var original statistic.Tracker
	statistic.DefaultManager.Range(func(tr statistic.Tracker) bool {
		m := tr.Info().Metadata
		if m != nil && m.NetWork == C.UDP && m.Host == "scope.example" && m.DstPort == 443 {
			original = tr
		}
		return true
	})
	if original == nil {
		t.Fatal("real pinned native association not retained")
	}
	_ = original.Close()
	if err := pool.FlushFakeIP(); err != nil {
		t.Fatal(err)
	}
	if pool.Lookup("other.example") != fakeA {
		t.Fatal("actual pcClose did not release exact pin occupancy")
	}
	if observation.Current() {
		t.Fatal("released old mapping observation survived actual recycle")
	}
	t.Logf("real fakeIP pinned HTTP3/TLS1.3 one request fullbytes=%d SHA256=%x; same actualsource B got independent fakeIP/nativeexit, oldA crossed originalexpiry without authority/health renewal; originalpcClose released occupancy; hostnotAndroid", len(full), sha256.Sum256(full))
}
