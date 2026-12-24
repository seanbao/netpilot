//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/quic-go"
	M "github.com/metacubex/sing/common/metadata"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
)

// Linux runs with only loopback inside the namespace. An unprivileged
// Android test binary can also run the negative control and termination
// fixtures using only loopback peers. It never attempts the positive
// public-unicast race, which requires a private network namespace.
func TestScopedTransportLearning(t *testing.T) {
	for _, kind := range []string{"socks", "dial-only", "stop", "reset", "late"} {
		if runtime.GOOS == "android" && kind == "socks" {
			continue
		}
		t.Run(kind, func(t *testing.T) {
			if runtime.GOOS == "android" {
				testScopedTransport(t, kind)
				return
			}
			inScopedDirectNamespace(t, func(t *testing.T) { testScopedTransport(t, kind) })
		})
	}
}

// Hold the challenger inside socket setup until the primary can answer.
// No non-loopback connect is allowed. The Hysteria2 client needs an ephemeral
// UDP bind for its local peer. The test owns a private, non-parallel process.
func blockTransportChallenger(t *testing.T) {
	t.Helper()
	prior := dialer.DefaultSocketHook
	var blocked atomic.Int32
	dialer.DefaultSocketHook = func(network, addr string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(addr)
		if err == nil && ap.Addr().IsLoopback() {
			return nil
		}
		if (network == "udp4" || network == "udp6") && (addr == ":0" || addr == "" ||
			err == nil && ap.Addr().IsUnspecified() && ap.Port() == 0) {
			return nil
		}
		blocked.Add(1)
		time.Sleep(42 * time.Millisecond)
		return syscall.ENETUNREACH
	}
	t.Cleanup(func() {
		dialer.DefaultSocketHook = prior
		t.Logf("test-only pre-connect nonloopback rejects=%d", blocked.Load())
		if blocked.Load() == 0 {
			t.Fatal("missing dial-only challenger")
		}
	})
}

func testScopedTransport(t *testing.T, kind string) {
	blocked := kind == "dial-only" || runtime.GOOS == "android"
	socks := kind == "socks" || kind == "dial-only"
	drainScopedTCPQueueForTest()
	defer drainScopedTCPQueueForTest()
	ip := netip.MustParseAddr("8.8.8.8")
	address := net.JoinHostPort(ip.String(), "443")
	if blocked {
		ip = netip.MustParseAddr("192.0.2.53") // metadata only, denied before connect
		address = "127.0.0.1:0"
	}
	direct := func(a string) bool { p, _ := netip.ParseAddrPort(a); return p.Addr() == ip }
	cert, roots := siblingTLSCert(t)
	var served atomic.Int32
	var flip atomic.Bool
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || r.Host != r.TLS.ServerName {
			http.Error(w, "wrong endpoint", 409)
			return
		}
		served.Add(1)
		if direct(r.RemoteAddr) {
			fmt.Fprint(w, "DIRECT")
		} else {
			fmt.Fprint(w, "US")
		}
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	origin.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		delay := 160 * time.Millisecond
		if direct(h.Conn.RemoteAddr().String()) == flip.Load() {
			delay = 29 * time.Millisecond
		}
		time.Sleep(delay)
		return nil, nil
	}}
	address = origin.Listener.Addr().String()
	origin.StartTLS()
	t.Cleanup(origin.Close)
	us := shortRequestProxyPort(t, address, "US", "127.0.0.3", 0)
	hk := shortRequestProxyPort(t, address, "HK", "127.0.0.2", 0)
	leaf := fmt.Sprintf("type: socks5, server: 127.0.0.1, port: %d", us)
	if !socks {
		peer := newQuietQUICService(t, quietQUICPeer{start: func(ctx context.Context, c net.Conn, m M.Metadata) error {
			dst, err := (&net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 3)}}).DialContext(ctx, "tcp4", address)
			if err != nil {
				return err
			}
			defer dst.Close()
			if sh, ok := c.(interface{ HandshakeSuccess() error }); ok {
				if err = sh.HandshakeSuccess(); err != nil {
					return err
				}
			}
			go func() { _, _ = io.Copy(dst, c) }()
			_, err = io.Copy(c, dst)
			if kind == "late" {
				time.Sleep(320 * time.Millisecond)
			}
			if kind == "reset" {
				c.(interface{ CancelRead(quic.StreamErrorCode) }).CancelRead(42)
			}
			return err
		}})
		leaf = fmt.Sprintf("type: hysteria2, server: 127.0.0.1, port: %d, password: stream-test, sni: loopback.example, skip-cert-verify: true", peer.Port())
	}
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: US, %s}
  - {name: HK, type: socks5, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US, HK]}
rules:
  - MATCH,Review
`, leaf, hk)
	svc, err := appservice.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := retainedEnhancementGrantNativeFixture(t, yaml, "RUNTIME_STRATEGY_BALANCED", model.TunnelArtifactOwnerRuleResolutionUnavailable, svc, true, nil,
		fmt.Sprintf("rm1:%032x:%d", 64001, 1), map[string]string{"Review": "US", "Inner": "US"})
	plan := scopedEnhancementDNSPlanning(t, f)
	plan.Network.StableUnderlaySHA256 = ""
	scopedMigrationIngress(t)
	issueProxyRulePermissions(t, f, 0, false, true, true)
	prior := resolver.DefaultHosts
	t.Cleanup(func() { resolver.DefaultHosts = prior })
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	name := func(i int) string { return fmt.Sprintf("egress%d.example.com", i) }
	const visits = 18
	for i := 0; i < visits; i++ {
		if err := resolver.DefaultHosts.Insert(name(i), resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
			t.Fatal(err)
		}
	}
	_, learner := scopedMigrationRefresh(t, f, plan, nil)
	if blocked {
		blockTransportChallenger(t)
	}
	totals := func() map[string]int64 {
		m := map[string]int64{}
		appservice.AppendLearningCounts(m)
		tunnel.AppendSelectionReviewCounts(m)
		return m
	}
	initial := totals()
	var fastBeforeRevisit int64
	for i := 0; i < visits; i++ {
		before := totals()
		var path string
		if socks {
			flip.Store(i == visits-2)
			path = siblingTLSGET(t, name(i), ip, roots)
		} else {
			path = egressReadThroughFIN(t, name(i), ip, roots)
		}
		if served.Load() != int32(i+1) || (path == "DIRECT") != (flip.Load() && !blocked) || path != "DIRECT" && path != "US" {
			t.Fatal("unexpected delivery", i, path, served.Load())
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		result, err := learner.IngestPending(t.Context(), rows)
		if err != nil || len(rows) == 0 || result.Accepted != len(rows) {
			t.Fatal("settlement", i, result, err)
		}
		m := totals()
		count := func(k string) int64 { return m["learningTransport"+k] - initial["learningTransport"+k] }
		arm := func(k string) int64 {
			var n int64
			for _, field := range []string{"Primary", "Idle", "Standby", "Other"} {
				key := "tcpTransport" + k + field
				n += m[key] - before[key]
			}
			return n
		}
		t.Logf("link kind=%s visit=%d path=%s tcp=%d quic=%d suppressed=%d stop=%d recovered=%d late=%d reset=%d short=%d eligible=%d fast=%d hit=%d raced=%d miss=%d overturned=%d confirmed=%d control=%d pilot=%d", kind, i+1, path, count("TCP"), count("QUIC"), count("Suppressed"), count("PeerStopEOF"), count("Recovered"), count("PeerStopLate"), count("PeerReset"), m["learningShortClosed"]-initial["learningShortClosed"], count("Eligible"), count("Fast"), count("Hit"), count("RaceHit"), count("Miss"), count("Overturned"), count("Confirmed"), arm("Control"), arm("Pilot"))
		if !socks {
			if i < 2 {
				continue
			}
			if count("QUIC") < 1 || count("Shared") < 1 {
				t.Fatal("no outer QUIC sample")
			}
			if kind == "late" && (count("PeerStopLate") != 3 || count("Recovered") != 0) {
				t.Fatal("delayed FIN learned as a fast delivery")
			}
			if kind == "stop" && (count("Recovered") == 0 || count("Recovered") > count("PeerStopEOF")) {
				t.Fatal("expected a strict peer EOF")
			}
			if kind == "reset" && (count("PeerReset") == 0 || count("Recovered") != 0) {
				t.Fatal("reset accepted as EOF")
			}
			return
		}
		if (blocked || i < 6 || i == visits-1) && arm("Control")+arm("Pilot") != 0 {
			t.Fatal("unearned timer")
		}
		if i == visits-2 {
			fastBeforeRevisit = count("Fast")
		}
		if i == visits-1 {
			if count("TCP") != visits || count("Hit") < 3 || count("Confirmed") < 1 || count("Fast") != fastBeforeRevisit {
				t.Fatal("prediction, withdrawal or coverage")
			}
			if blocked {
				if count("Direct") != 0 || count("Proxy") != visits || count("Overturned") != 0 || count("Miss") == 0 || count("RaceHit") != 0 {
					t.Fatal("a dial without a peer ClientHello must not validate the timer")
				}
				return
			}
			if count("Direct") != 1 || count("Proxy") != visits-1 || count("Overturned") != 1 {
				t.Fatal("missing DIRECT crossover")
			}
			if m["tcpTransportControlPrimary"]+m["tcpTransportPilotPrimary"] == 0 {
				t.Fatal("never entered the validated opening comparison")
			}
		}
		time.Sleep(4 * time.Millisecond)
	}
}

// This client consumes the complete, verified HTTPS exchange and peer FIN
// before closing its raw socket. A TLS close_notify write after a remote stop
// would be a real write error and must stay outside the recovery path.
func egressReadThroughFIN(t *testing.T, host string, ip netip.Addr, roots *x509.CertPool) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.Dial("tcp4", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	ingress, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443, SrcPort: 32122}
	go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
	c := tls.Client(client, &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12})
	req, _ := http.NewRequest("GET", "https://"+host+"/page", nil)
	req.Close = true
	if err = req.Write(c); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(c), req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || len(c.ConnectionState().VerifiedChains) == 0 {
		t.Fatal("TLS response", err)
	}
	if _, err = io.Copy(io.Discard, client); err != nil {
		t.Fatal("FIN", err)
	}
	client.Close()
	<-done
	return string(body)
}
