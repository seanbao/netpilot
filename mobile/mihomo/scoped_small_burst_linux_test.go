//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// Keep the handshake order fixed. Only the test origin can see which carrier
// is paying a slow handler or whether all three pay the same processing cost.
func TestScopedHTTP2SmallBurstDelivery(t *testing.T) {
	inScopedDirectNamespaceFor(t, 2*time.Minute, func(t *testing.T) {
		for _, original := range []string{"Review", "DIRECT"} {
			t.Run(original, func(t *testing.T) { smallBurstPage(t, original, false) })
		}
		t.Run("same_processing", func(t *testing.T) { smallBurstPage(t, "Review", true) })
	})
}

func smallBurstPage(t *testing.T, original string, shared bool) {
	t.Helper()
	drainScopedTCPQueueForTest()
	const host = "example.com"
	const attempts = 15
	const size = 8 << 10
	const delay = 470 * time.Millisecond
	ip := netip.MustParseAddr("8.8.8.8") // loopback alias in this namespace only
	leaf := map[netip.Addr]string{ip: "DIRECT", netip.MustParseAddr("127.0.0.3"): "US", netip.MustParseAddr("127.0.0.2"): "HK"}
	latency := map[string]time.Duration{"US": 15 * time.Millisecond, "DIRECT": 95 * time.Millisecond, "HK": 125 * time.Millisecond}
	var served atomic.Int32
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		path := leaf[peer.Addr()]
		if err != nil || path == "" || r.ProtoMajor != 2 || r.Host != host || r.URL.Path != "/page" {
			http.Error(w, "bad test request", 400)
			return
		}
		if shared || path == "US" {
			time.Sleep(delay)
		}
		w.Header().Set("X-Carrier", path)
		io.WriteString(w, strings.Repeat("q", size))
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", net.JoinHostPort(ip.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	origin.EnableHTTP2 = true
	origin.TLS = &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		path := leaf[h.Conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()]
		time.Sleep(latency[path])
		return nil, nil
	}}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	prior := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = prior })
	if err = resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
		t.Fatal(err)
	}
	address := origin.Listener.Addr().String()
	us := shortRequestProxyPort(t, address, "US", "127.0.0.3", 0)
	hk := shortRequestProxyPort(t, address, "HK", "127.0.0.2", 0)
	f := shortRequestMatchFixture(t, original, hk, us)
	plan := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	if original == "DIRECT" {
		issueShortBackupPermission(t, f, true)
	} else {
		issueProxyRuleGrant(t, f, 0, true, true)
	}
	_, learner := scopedMigrationRefresh(t, f, plan, nil)
	measured, trials, adopted := 0, 0, 0
	for i := 1; i <= attempts; i++ {
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443, SrcPort: uint16(32100 + i)}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		tr := origin.Client().Transport.(*http.Transport).Clone()
		tr.DisableKeepAlives = true
		tr.Proxy = nil
		tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
		start := time.Now()
		resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Second}).Get("https://" + host + "/page")
		first := time.Since(start)
		var body []byte
		if err == nil {
			body, err = io.ReadAll(resp.Body)
			resp.Body.Close()
		}
		tr.CloseIdleConnections()
		client.Close()
		<-done
		if err != nil || resp.StatusCode != 200 || resp.ProtoMajor != 2 || len(resp.TLS.VerifiedChains) == 0 || len(body) != size || m.RouteScopedExecution == nil || served.Load() != int32(i) {
			t.Fatal("lost or duplicated real request", i, err, served.Load())
		}
		exit := resp.Header.Get("X-Carrier")
		rows := DrainScopedEnhancementTCPOutcomes(64)
		closeCount := 0
		var receipt bool
		for _, w := range rows {
			x := w.Facts()
			if x.Kind != "transport_closed" {
				continue
			}
			closeCount++
			if len(x.AdapterChain) == 0 || x.AdapterChain[0] != exit {
				t.Fatalf("different origin and selected carrier %v vs %s", x.AdapterChain, exit)
			}
			native := w.(*ScopedEnhancementTCPOutcome)
			timing, ok := native.ResponseStartTiming()
			if ok && (timing.ShortExchangeElapsed != 0 || timing.InitialDataElapsed != 0) {
				t.Fatal("H2 burst crossed a different timing boundary")
			}
			if elapsed, band, valid := native.TargetTCPSmallBurst(); valid {
				if !ok || band != 2 || elapsed < timing.Elapsed || (shared || exit == "US") && elapsed < delay {
					t.Fatalf("invalid timing %v %d", elapsed, band)
				}
				measured++
				receipt = true
			}
		}
		r, e := learner.Ingest(t.Context(), rows)
		if e != nil || r.Accepted == 0 || closeCount != 1 {
			t.Fatal("failed evidence ingestion", i, closeCount, r, e)
		}
		trial := m.RouteSelectionBasis == "exploration"
		if trial {
			trials++
		}
		if !trial && exit != "US" && receipt {
			adopted++
		}
		t.Logf("visit=%d via=%s first=%d basis=%s detail=%s observed=%t", i, exit, first.Milliseconds(), m.RouteSelectionBasis, m.RouteSelectionDetail, receipt)
		time.Sleep(12 * time.Millisecond)
	}
	if f.outer.Now() != "US" || trials > 6 || measured < attempts/2 {
		t.Fatalf("selector, budget or observation regression: %s trials=%d measured=%d", f.outer.Now(), trials, measured)
	}
	if shared && adopted != 0 || !shared && adopted < 2 {
		t.Fatalf("wrong delivery choice after learning: adopted=%d trials=%d", adopted, trials)
	}
}
