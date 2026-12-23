//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
)

// Learn three independent decisions through the real scoped transport. The
// holdouts share a service but not a target. No preseeded scores or permits.
func TestScopedSiblingTLSOpening(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 2*time.Minute, func(t *testing.T) { runSiblingTLS(t, original, false) })
		})
	}
}

// Run without stored comparisons. Each training name gets one real HTTPS
// exchange. The first conflicting handoff must withdraw any suggestion.
func TestScopedSiblingTLSLive(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) { runSiblingTLS(t, original, true) })
		})
	}
}

func siblingTLSCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"*.example.com", "*.example.org"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, pool
}

func runSiblingTLS(t *testing.T, original string, live bool) {
	t.Helper()
	drainScopedTCPQueueForTest()
	defer drainScopedTCPQueueForTest()
	ip := netip.MustParseAddr("8.8.8.8") // Namespace contains only loopback.
	address := net.JoinHostPort(ip.String(), "443")
	leaf := func(peer string) string {
		p, _ := netip.ParseAddrPort(peer)
		switch p.Addr() {
		case ip:
			return "DIRECT"
		case netip.MustParseAddr("127.0.0.3"):
			return "US"
		case netip.MustParseAddr("127.0.0.2"):
			return "HK"
		}
		return "unknown"
	}
	isOriginal := func(path string) bool { return (original == "DIRECT") == (path == "DIRECT") }
	var served atomic.Int64
	us := shortRequestProxyPort(t, address, "US", "127.0.0.3", 0)
	hk := shortRequestProxyPort(t, address, "HK", "127.0.0.2", 0)
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: US, type: socks5, server: 127.0.0.1, port: %d}
  - {name: HK, type: socks5, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US, HK]}
rules:
  - MATCH,%s
`, us, hk, original)
	dir := t.TempDir()
	prior := resolver.DefaultHosts
	t.Cleanup(func() { resolver.DefaultHosts = prior })
	var f enhancementGrantNativeFixture
	var profile *model.Profile
	var learner *appservice.RuntimeEnhancementTargetLearner
	const visits = 32
	launch := func(id int, proof string) {
		t.Helper()
		if profile != nil {
			ClearScopedEnhancementExecution(f.catalog.Catalog.Source.OwnerEpoch)
			ClearRouteAuthorityOwner(f.catalog.Catalog.Source.OwnerEpoch)
			if err := f.service.Close(); err != nil {
				t.Fatal(err)
			}
		}
		svc, err := appservice.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		f = retainedEnhancementGrantNativeFixture(t, yaml, "RUNTIME_STRATEGY_BALANCED", model.TunnelArtifactOwnerRuleResolutionUnavailable, svc, true, profile,
			fmt.Sprintf("rm1:%032x:%d", 63101+id, id+1), map[string]string{"Review": "US", "Inner": "US"})
		plan := scopedEnhancementDNSPlanning(t, f)
		plan.Network.StableUnderlaySHA256 = "sha256:" + strings.Repeat(proof, 64)
		if profile == nil {
			scopedMigrationIngress(t)
			if original == "DIRECT" {
				issueShortBackupPermission(t, f, true)
			} else {
				issueProxyRulePermissions(t, f, 0, false, true, true)
			}
		}
		profile = f.profile
		resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
		for _, name := range []string{"a.example.com", "b.example.com", "c.example.com", "holdout.example.org", "moved.example.com"} {
			if err := resolver.DefaultHosts.Insert(name, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
				t.Fatal(err)
			}
		}
		for i := range visits {
			if err := resolver.DefaultHosts.Insert(fmt.Sprintf("new%d.example.com", i), resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
				t.Fatal(err)
			}
		}
		_, learner = scopedMigrationRefresh(t, f, plan, nil)
	}
	launch(0, "a")
	db, err := sql.Open("sqlite3", filepath.Join(dir, "netpilot-runtime-history.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var longestIngest time.Duration
	defer func() { t.Logf("maximum training ingest %v", longestIngest) }()
	settle := func() {
		t.Helper()
		rows := DrainScopedEnhancementTCPOutcomes(64)
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		started := time.Now()
		res, err := learner.IngestPending(ctx, rows)
		elapsed := time.Since(started)
		longestIngest = max(longestIngest, elapsed)
		if len(rows) == 0 || err != nil || res.Accepted != len(rows) || res.Ignored != 0 {
			// First unsuccessful ingest in an isolated process. Keep the
			// original failure, without retrying or re-reading the ledger.
			stats := map[string]int64{}
			appservice.AppendLearningCounts(stats)
			t.Fatalf("training rows=%d result=%+v err=%v duration=%v parent=%v deadline=%d busy=%d before=%d after=%d write=%d invalid=%d",
				len(rows), res, err, elapsed, ctx.Err(), stats["learningDeadline"], stats["learningBusy"], stats["learningBeforeWrite"],
				stats["learningAfterWrite"], stats["learningWriteError"], stats["learningInvalid"])
		}
	}
	if !live {
		ln, err := net.Listen("tcp4", address)
		if err != nil {
			t.Fatal(err)
		}
		plain := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			served.Add(1)
			path := leaf(r.RemoteAddr)
			if isOriginal(path) {
				time.Sleep(240 * time.Millisecond)
			} else if path == "HK" {
				time.Sleep(340 * time.Millisecond)
			} else {
				time.Sleep(24 * time.Millisecond)
			}
			w.Header().Set("Transfer-Encoding", "identity")
			fmt.Fprint(w, path)
		})}
		go plain.Serve(ln)
		t.Cleanup(func() { _ = plain.Close() })
		for i, host := range []string{"a.example.com", "b.example.com", "c.example.com"} {
			var pairs int
			for j := 0; j < 16 && pairs <= i; j++ {
				n := served.Load()
				body, m, err := scopedTCPExchangeDestination(t, host, 443, ip)
				if err != nil || m.RouteScopedExecution == nil || served.Load() != n+1 || m.RoutePlanHedged {
					t.Fatal("one plain exchange required", err)
				}
				settle()
				if err = db.QueryRow("SELECT count(*) FROM core_interaction_prior WHERE service_hash<>''").Scan(&pairs); err != nil {
					t.Fatal(err)
				}
				t.Logf("training domain=%d visit=%d carrier=%s rows=%d", i, j, body, pairs)
			}
			if pairs != i+1 {
				t.Fatal("missing qualified training receipt", i, pairs)
			}
		}
		if err = plain.Close(); err != nil {
			t.Fatal(err)
		}
	}
	type delays struct{ primary, alternate int }
	// Include previously fast sites that are now slower, a near tie and
	// a true tie. Neither tie is evidence for or against the prediction.
	timings := []delays{{55, 20}, {24, 17}, {3, 85}, {17, 42}, {130, 30}, {9, 85}, {21, 20}, {19, 19}}
	byName := map[string]delays{"holdout.example.org": timings[0], "moved.example.com": timings[0]}
	for i := range visits {
		byName[fmt.Sprintf("new%d.example.com", i)] = timings[i%len(timings)]
	}
	for _, name := range []string{"a.example.com", "b.example.com", "c.example.com"} {
		byName[name] = delays{220, 18}
	}
	cert, roots := siblingTLSCert(t)
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		if r.TLS == nil || r.Host != r.TLS.ServerName || r.URL.Path != "/page" {
			http.Error(w, "wrong endpoint", 409)
			return
		}
		fmt.Fprint(w, leaf(r.RemoteAddr))
	}))
	origin.Listener.Close()
	origin.Listener, err = net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	origin.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		d, ok := byName[h.ServerName]
		if !ok {
			return nil, fmt.Errorf("unexpected TLS name")
		}
		wait := d.alternate
		if isOriginal(leaf(h.Conn.RemoteAddr().String())) {
			wait = d.primary
		}
		time.Sleep(time.Duration(wait) * time.Millisecond)
		return nil, nil
	}}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	visit := func(host string, expect bool) string {
		t.Helper()
		d := byName[host]
		n := served.Load()
		before, after := map[string]int64{}, map[string]int64{}
		tunnel.AppendSelectionReviewCounts(before)
		start := time.Now()
		ex := siblingTLSGET(t, host, ip, roots)
		elapsed := time.Since(start)
		tunnel.AppendSelectionReviewCounts(after)
		for name, v := range before {
			after[name] -= v
		}
		arm, disposition := "none", "none"
		total := after["tcpSiblingDeferred"]
		if total != 0 {
			arm = "Deferred"
		}
		for _, a := range []string{"Control", "Pilot"} {
			for _, kind := range []string{"Primary", "Standby", "Idle", "Other"} {
				if c := after["tcpSibling"+a+kind]; c > 0 {
					total += c
					arm = a
					disposition = kind
				}
			}
		}
		if (total == 1) != expect || total > 1 || after["tcpHelloOpening"] != 1 || served.Load() != n+1 ||
			(ex != "DIRECT" && ex != "US") || after["tcpHelloPrimaryFailed"] != 0 || after["tcpHelloStandbyFailed"] != 0 {
			t.Fatalf("holdout %s want suggestion=%v got %d, carrier=%s, delivered=%d, opening=%d", host, expect, total, ex, served.Load()-n, after["tcpHelloOpening"])
		}
		if expect && arm != "Deferred" && (after["tcpSibling"+arm+"OverlapBytes"] != after["tcpHelloOverlapBytes"] ||
			after["tcpSibling"+arm+"OverlapWrites"] != after["tcpHelloOverlapWrites"] ||
			disposition != "Other" && ((after["tcpSibling"+arm+"Direct"] == 1) != (ex == "DIRECT") ||
				(disposition == "Standby") == isOriginal(ex) || after["tcpSibling"+arm+"HandoffMicros"] <= 0)) {
			t.Fatal("diagnostic disagreed with origin", arm, disposition, ex)
		}
		t.Logf("holdout=%s original=%s delay=%d alternate=%d arm=%s exit=%s elapsed_us=%d hellos=%d bytes=%d result=%s", host, original, d.primary, d.alternate, arm, ex, elapsed.Microseconds(), 1+after["tcpHelloOverlapWrites"], after["tcpHelloOverlapBytes"], disposition)
		if live {
			settle()
		} else {
			// Holdouts in the timing sweep never train later predictions.
			drainScopedTCPQueueForTest()
		}
		return ex
	}
	if live {
		for _, name := range []string{"a.example.com", "b.example.com", "c.example.com"} {
			if isOriginal(visit(name, false)) {
				t.Fatal("missing a late-starting challenger win")
			}
		}
		if isOriginal(visit("new0.example.com", true)) {
			t.Fatal("expected challenger handoff")
		}
		if !isOriginal(visit("new3.example.com", true)) {
			t.Fatal("expected original handoff")
		}
		visit("new4.example.com", false)
		var n int
		if err = db.QueryRow("SELECT count(*) FROM core_interaction_prior").Scan(&n); err != nil || n != 0 {
			t.Fatal("a handshake created a durable preference", err, n)
		}
		launch(1, "a")
		visit("new5.example.com", false)
		if err := f.service.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	launch(1, "a")
	visit("holdout.example.org", false)
	for i := range visits {
		visit(fmt.Sprintf("new%d.example.com", i), true)
	}
	launch(2, "b")
	visit("moved.example.com", false)
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
}

func siblingTLSGET(t *testing.T, host string, ip netip.Addr, roots *x509.CertPool) string {
	t.Helper()
	client, ingress := net.Pipe()
	done := make(chan struct{})
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443, SrcPort: 32121}
	go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
	tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, DialContext: func(context.Context, string, string) (net.Conn, error) { return client, nil }}
	resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Second}).Get("https://" + host + "/page")
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	client.Close()
	tr.CloseIdleConnections()
	<-done
	if err != nil || resp.StatusCode != 200 || len(resp.TLS.VerifiedChains) == 0 || m.RouteScopedExecution == nil {
		t.Fatal("invalid delivery", err)
	}
	return string(body)
}
