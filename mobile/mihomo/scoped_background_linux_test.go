//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

type backgroundTestPlatform struct {
	testPlatform
	enabled atomic.Bool
}

func (p *backgroundTestPlatform) BackgroundHandshakeAllowed(net, rev int64) bool {
	return p.enabled.Load() && net == 7 && rev == 3
}

type backgroundTestDNS struct {
	scopedStaleHostMapper
	resolver.Resolver
	until   int64
	retired atomic.Bool
}

// Mihomo Resolver.Invalid reports the presence of a configured upstream.
func (m *backgroundTestDNS) Invalid() bool { return true }
func (m *backgroundTestDNS) LookupIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	if host != m.host && host != "8.8.8.8" || m.retired.Load() {
		return nil, resolver.ErrIPNotFound
	}
	return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, ctx.Err()
}
func (m *backgroundTestDNS) LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	return m.LookupIPv4(ctx, host)
}
func (m *backgroundTestDNS) LookupIPv6(context.Context, string) ([]netip.Addr, error) {
	return nil, resolver.ErrIPNotFound
}

func (m *backgroundTestDNS) FindHostMappingByIP(ip netip.Addr) resolver.HostMappingEvidence {
	if m.retired.Load() || ip.String() != "8.8.8.8" {
		return resolver.HostMappingEvidence{}
	}
	return resolver.HostMappingEvidence{Host: m.host, Source: "dns", Confidence: "corroborated", DNSValidUntilUnixMS: m.until}
}

func TestScopedBackgroundTLS(t *testing.T) {
	for _, name := range []string{
		"original", "challenger", "direct", "faster-proxy", "old", "relay-control",
		"challenger-control", "faster-proxy-control", "multi-control",
		"group", "group-control", "mapped-group",
		"power", "stop", "revoke", "move", "shutdown", "untrusted", "single",
		"prompt", "near", "immediate", "concurrent", "metered", "wrong-sni", "shift-opening",
		"stale-dns", "burst-a", "burst-b", "shift-a", "shift-b", "multi", "body",
		"network", "deadline", "pressure", "cold-roots", "foreground-race",
		"mapped-valid", "mapped-private", "mapped-virtual", "mapped-zero", "mapped-wrong",
		"mapped-bounce", "mapped-stall", "mapped-oversize", "mapped-untrusted",
		"mapped-unsupported", "mapped-disabled", "mapped-expired",
		"mapped-profile", "mapped-mixed", "mapped-base", "mapped-rapid", "mapped-replaced",
		"mapped-custom-pool",
	} {
		t.Run(name, func(t *testing.T) { inScopedDirectNamespace(t, func(t *testing.T) { runScopedBackground(t, name) }) })
	}
}

func runScopedBackground(t *testing.T, name string) {
	t.Helper()
	drainScopedTCPQueueForTest()
	t.Cleanup(drainScopedTCPQueueForTest)
	const host = "quick.example.com"
	ip := netip.MustParseAddr("8.8.8.8") // Only the isolated loopback interface.
	address := net.JoinHostPort(ip.String(), "443")
	scenario := strings.TrimSuffix(name, "-control")
	multi := scenario == "multi"
	group := scenario == "group" || name == "mapped-group"
	direct := name == "direct" || scenario == "faster-proxy" || name == "relay-control" || multi || name == "mapped-base"
	legacy := name == "old" || scenario != name || name == "burst-a" || name == "shift-a" || name == "mapped-disabled"
	sequence := strings.HasPrefix(name, "burst-") || strings.HasPrefix(name, "shift-") || multi
	challenger := scenario == "challenger" || scenario == "faster-proxy" || name == "mapped-rapid" || group
	interrupt := name == "stop" || name == "move" || name == "shutdown" || name == "revoke" || name == "immediate" || name == "network" || name == "pressure"
	clientName := host
	if name == "wrong-sni" {
		clientName = "different.example.com"
	}
	original := "Review"
	if direct {
		original = "DIRECT"
	}
	var served, hellos, attempts atomic.Int32
	var measured atomic.Pointer[netip.Addr]
	var firstOtherRelay atomic.Int32
	cert, roots := siblingTLSCert(t)
	// Limit this child process's trust store to the lab. Make the first
	// read of that store slow in one case, without delaying either path.
	path := filepath.Join(t.TempDir(), "lab-ca.pem")
	t.Setenv("SSL_CERT_DIR", t.TempDir())
	t.Setenv("SSL_CERT_FILE", path)
	authority := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]})
	var trustRead atomic.Bool
	if name == "cold-roots" {
		if err := syscall.Mkfifo(path, 0600); err != nil {
			t.Fatal(err)
		}
		go func() {
			w, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				return
			}
			defer w.Close()
			time.Sleep(180 * time.Millisecond)
			n, err := w.Write(authority)
			trustRead.Store(err == nil && n == len(authority))
		}()
	} else if name != "untrusted" {
		if err := os.WriteFile(path, authority, 0600); err != nil {
			t.Fatal(err)
		}
	}
	pathName := func(remote string) string {
		a, _ := netip.ParseAddrPort(remote)
		if a.Addr() == ip {
			return "DIRECT"
		}
		if a.Addr().String() == "127.0.0.3" || a.Addr().String() == "127.0.0.2" {
			return "Review"
		}
		return "unknown"
	}
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		if r.Host != host || r.TLS == nil || r.TLS.ServerName != clientName || r.URL.Path != "/page" || r.Header.Get("X-User") != "application" {
			http.Error(w, "wrong request", 409)
			return
		}
		if name == "body" && pathName(r.RemoteAddr) == original {
			time.Sleep(150 * time.Millisecond)
		}
		if multi && pathName(r.RemoteAddr) != "DIRECT" {
			addr, _ := netip.ParseAddrPort(r.RemoteAddr)
			if slow := measured.Load(); slow != nil && *slow != addr.Addr() {
				firstOtherRelay.CompareAndSwap(0, attempts.Load())
			}
		}
		fmt.Fprint(w, pathName(r.RemoteAddr))
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	origin.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		if h.ServerName != clientName {
			return nil, fmt.Errorf("unexpected name")
		}
		n := hellos.Add(1)
		if name == "deadline" && n > 2 {
			select {
			case <-h.Context().Done():
			case <-time.After(2600 * time.Millisecond):
			}
			return nil, nil
		}
		if n > 2 && n <= 4 && interrupt {
			time.Sleep(900 * time.Millisecond)
			return nil, nil
		}
		if name == "prompt" {
			return nil, nil
		}
		if multi && pathName(h.Conn.RemoteAddr().String()) != "DIRECT" {
			addr := h.Conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()
			if n <= 4 {
				measured.CompareAndSwap(nil, &addr)
			}
			if slow := measured.Load(); slow != nil && *slow != addr {
				return nil, nil
			}
		}
		if strings.HasPrefix(name, "shift-") && attempts.Load() >= 4 {
			if pathName(h.Conn.RemoteAddr().String()) == original {
				time.Sleep(520 * time.Millisecond)
			}
		} else if name == "foreground-race" && pathName(h.Conn.RemoteAddr().String()) == original {
			time.Sleep(370 * time.Millisecond)
		} else if name == "shift-opening" && pathName(h.Conn.RemoteAddr().String()) == original {
			// Pay the trial with two opening receipts before their small
			// exchanges close. A later hold must not cancel it by itself.
			time.Sleep(170 * time.Millisecond)
		} else if pathName(h.Conn.RemoteAddr().String()) == original || name == "near" {
			time.Sleep(145 * time.Millisecond)
		} else if !challenger && name != "immediate" {
			time.Sleep(440 * time.Millisecond)
		}
		return nil, nil
	}}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	us := shortRequestProxyPort(t, address, "US", "127.0.0.3", 0)
	hk := shortRequestProxyPort(t, address, "HK", "127.0.0.2", 0)
	f := shortRequestMatchFixture(t, original, hk, us)
	var lab *backgroundMappingLab
	if strings.HasPrefix(name, "mapped-") {
		lab = installBackgroundMappingLab(t, name, host)
	}
	planning := scopedEnhancementDNSPlanning(t, f)
	planning.Network.StableUnderlaySHA256 = "sha256:" + strings.Repeat("a", 64)
	planning.Network.Metered = name == "metered"
	scopedMigrationIngress(t)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	yes := true
	groups := []string{}
	if multi {
		groups = append(groups, "Review")
	} else if direct {
		groups = append(groups, "Inner") // One authorized member, two paths including DIRECT.
	}
	viaProxy := !direct
	race := name == "foreground-race"
	review, err := f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 0,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &group, OtherGroupNames: groups,
			ProxyToDirect: &viaProxy, DirectToProxy: &direct, ActiveProbe: &yes, Hedge: &race, BackgroundHandshake: !legacy},
	})
	if err != nil {
		t.Fatal(err)
	}
	scopedEnhancementIssue(t, f, review, 770014)
	collection, learner := scopedMigrationRefresh(t, f, planning, nil)
	dns := &backgroundTestDNS{scopedStaleHostMapper: scopedStaleHostMapper{host: host}, until: time.Now().Add(time.Minute).UnixMilli()}
	prior, oldDirect := resolver.DefaultHostMapper, resolver.DirectHostResolver
	if lab == nil {
		resolver.DefaultHostMapper = dns
		resolver.DirectHostResolver = dns
	}
	t.Cleanup(func() { resolver.DefaultHostMapper, resolver.DirectHostResolver = prior, oldDirect })
	device := &backgroundTestPlatform{}
	device.enabled.Store(name != "power")
	state.mu.Lock()
	previous := state.platform
	state.platform = device
	state.mu.Unlock()
	t.Cleanup(func() { state.mu.Lock(); state.platform = previous; state.mu.Unlock() })
	raced := false
	visit := func() string {
		t.Helper()
		attempts.Add(1)
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstIP: ip, DstPort: 443, SrcPort: 32345}
		if lab != nil {
			m.DstIP = lab.pool.Lookup(host)
		}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		_ = client.SetDeadline(time.Now().Add(4 * time.Second))
		conn := tls.Client(client, &tls.Config{ServerName: clientName, RootCAs: roots, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}})
		if _, err := fmt.Fprintf(conn, "GET /page HTTP/1.1\r\nHost: %s\r\nX-User: application\r\nConnection: close\r\n\r\n", host); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		client.Close()
		<-done
		raced = raced || m.RoutePlanHedged
		if err != nil || resp.StatusCode != 200 || m.RouteScopedExecution == nil || served.Load() != attempts.Load() {
			t.Fatalf("delivery err=%v status=%d scoped=%v requests=%d", err, resp.StatusCode, m.RouteScopedExecution != nil, served.Load())
		}
		return string(body)
	}
	count := 2
	if name == "single" {
		count = 1
	}
	for i := 0; i < count; i++ {
		if got := visit(); got != original {
			t.Fatalf("untrained visit %d got %s", i, got)
		}
	}
	var naturalDNS int32
	naturalHellos := hellos.Load()
	if lab != nil {
		naturalDNS = lab.questions.Load()
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	for _, w := range rows {
		if o, ok := w.(*ScopedEnhancementTCPOutcome); ok {
			o.AcknowledgeSettledTargetOutcome()
			if o.TargetTCPSelectionTicket().BackgroundHandshake(o.facts.Flow) != nil {
				t.Fatal("unsettled flow authorized work")
			}
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	result, err := learner.IngestPending(ctx, rows)
	cancel()
	if err != nil || result.Accepted != len(rows) || len(rows) == 0 {
		t.Fatalf("ingest %+v err=%v rows=%d", result, err, len(rows))
	}
	if name == "stale-dns" {
		dns.retired.Store(true)
	}
	var wg sync.WaitGroup
	beforeSchedule := time.Now()
	for _, w := range rows {
		if o, ok := w.(*ScopedEnhancementTCPOutcome); ok {
			if name == "concurrent" {
				for range 128 {
					wg.Add(1)
					go func() { defer wg.Done(); o.AcknowledgeSettledTargetOutcome() }()
				}
			}
			o.AcknowledgeSettledTargetOutcome()
			o.AcknowledgeSettledTargetOutcome()
		}
	}
	wg.Wait()
	var interrupted time.Time
	pressure := false
	limit := time.Now().Add(4 * time.Second)
	for backgroundChecks.busy.Load() && time.Now().Before(limit) {
		if interrupt && interrupted.IsZero() && hellos.Load() >= 4 {
			interrupted = time.Now()
			switch name {
			case "stop":
				device.enabled.Store(false)
			case "move":
				dns.retired.Store(true)
			case "network":
				// Publish a new real native observation source. No host
				// interface or user profile changes are involved.
				operations.Lock()
				source := dnsCapture.source
				source.CaptureID = ""
				source.AndroidNetworkGeneration = 8
				source.NetworkGeneration = 4
				source.DNSEpoch = 3
				source.NetworkContextID = "dns-network-v1:8:4"
				source.DNSContextID = "dns-network-v1:8:4:dns:3"
				_, e := installDNSCaptureContextLocked(dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken, ExpectedSystemDNSPublicationToken: dnsSystemDNSPublicationToken, Source: source})
				operations.Unlock()
				if e != nil {
					t.Fatal("switch", e)
				}
			case "pressure":
				scopedTCPOutcomeQueue.mu.Lock()
				pressure = true
			case "shutdown":
				ClearScopedEnhancementExecution(f.catalog.Catalog.Source.OwnerEpoch)
			case "revoke":
				scopedUDPActualRevoke(t, f, collection.private.set.sessions[0].lease)
			case "immediate":
				if got := visit(); got != "DIRECT" {
					t.Fatal("a pending comparison changed an earlier trial", got)
				}
				if time.Since(interrupted) >= 700*time.Millisecond {
					t.Fatal("request waited for background IO")
				}
			}
		}
		time.Sleep(time.Millisecond)
	}
	if pressure {
		scopedTCPOutcomeQueue.mu.Unlock()
	}
	if backgroundChecks.busy.Load() {
		t.Fatal("background check outlived its deadline")
	}
	counters := func() map[string]int64 {
		dst := map[string]int64{}
		observedRoutes.addTo(dst)
		for k := range dst {
			if !strings.HasPrefix(k, "tcpBackground") {
				delete(dst, k)
			}
		}
		return dst
	}
	stats := counters()
	t.Log("pair", stats, "hellos", hellos.Load(), "requests", served.Load())
	if name == "cold-roots" && !trustRead.Load() {
		t.Fatal("local trust store delay not exercised")
	}
	if group {
		if stats["tcpBackgroundStarted"] != 0 || stats["tcpBackgroundDNSChecks"] != 0 ||
			!legacy && stats["tcpBackgroundCoverage"] == 0 || lab != nil && lab.questions.Load() != naturalDNS {
			t.Fatal("another unmeasured proxy must leave the original discovery turn intact", stats)
		}
		start := time.Now()
		got := visit()
		t.Logf("measurement original=%s mode=%s exit=%s elapsed_us=%d requests=%d tls_bytes=0", original, name, got, time.Since(start).Microseconds(), served.Load())
		if got != "DIRECT" || served.Load() != 3 || hellos.Load() != 3 {
			t.Fatal("ordinary MATCH discovery lost the separately approved DIRECT path", got)
		}
		return
	}
	if lab != nil {
		checks := lab.questions.Load() - naturalDNS
		t.Log("natural DNS", naturalDNS, "background DNS", checks, "redirects", lab.redirects.Load())
		if lab.redirects.Load() != 0 || checks > 1 {
			t.Fatal("DNS escaped its question budget")
		}
		if name == "mapped-disabled" {
			if lab.questions.Load() != 0 || hellos.Load() != 2 || stats["tcpBackgroundStarted"] != 0 {
				t.Fatal("legacy opt-in leaked a name")
			}
			return
		}
		if stats["tcpBackgroundDNSChecks"] != 1 || stats["tcpBackgroundStarted"] != 1 {
			t.Fatal("mapped observation did not reach the bounded DNS path")
		}
		if name != "mapped-valid" && name != "mapped-expired" && name != "mapped-profile" && name != "mapped-base" && name != "mapped-rapid" && name != "mapped-replaced" {
			if stats["tcpBackgroundDNSReady"] != 0 || stats["tcpBackgroundAttempts"] != 0 || hellos.Load() != 2 || served.Load() != 2 {
				t.Fatal("untrusted DNS reached a target")
			}
			if name == "mapped-stall" && time.Since(beforeSchedule) > 1300*time.Millisecond {
				t.Fatal("DNS exceeded its sub-deadline")
			}
			return
		}
		if stats["tcpBackgroundDNSReady"] != 1 || checks != 1 {
			t.Fatal("missing mapped endpoint")
		}
		if name == "mapped-expired" || name == "mapped-replaced" {
			if name == "mapped-expired" {
				time.Sleep(1050 * time.Millisecond)
			} else if err := lab.pool.FlushFakeIP(); err != nil {
				t.Fatal("mapping pin leaked", err)
			}
			if got := visit(); got != "DIRECT" || counters()["tcpBackgroundDeferred"] != 0 {
				t.Fatal("continued using an expired fake-IP answer")
			}
			return
		}
	}
	if interrupt && (interrupted.IsZero() || time.Since(interrupted) >= 800*time.Millisecond) {
		t.Fatal("job survived cancellation")
	}
	if served.Load() != attempts.Load() || name != "immediate" && len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
		t.Fatal("synthetic traffic reached application or learning queue")
	}
	if sequence {
		if multi && (stats["tcpBackgroundStarted"] != 0 || stats["tcpBackgroundDNSChecks"] != 0 ||
			!legacy && stats["tcpBackgroundCoverage"] == 0) {
			t.Fatal("unmeasured relay did not keep its ordinary turn", stats)
		}
		// Repeat actual page visits with a committed observation after
		// each one, so a one-request delay cannot masquerade as a gain.
		var elapsed time.Duration
		for i := 3; i <= 8; i++ {
			started := time.Now()
			got := visit()
			visitDuration := time.Since(started)
			elapsed += visitDuration
			t.Logf("visit mode=%s step=%d exit=%s elapsed_us=%d", name, i, got, visitDuration.Microseconds())
			if name == "burst-b" && got != original {
				t.Fatal("entered known slower trial in a stable short burst")
			}
			if (name == "shift-b" || name == "shift-opening") && i == 5 && got == original {
				t.Fatal("first observed reversal did not release the trial")
			}
			batch := DrainScopedEnhancementTCPOutcomes(64)
			feedback, err := learner.IngestPending(t.Context(), batch)
			if err != nil || len(batch) == 0 || feedback.Accepted != len(batch) {
				t.Fatal("feedback", feedback, err)
			}
			for _, w := range batch {
				if a, ok := w.(*ScopedEnhancementTCPOutcome); ok {
					a.AcknowledgeSettledTargetOutcome()
				}
			}
			for deadline := time.Now().Add(3 * time.Second); backgroundChecks.busy.Load(); {
				if time.Now().After(deadline) {
					t.Fatal("background busy")
				}
				time.Sleep(time.Millisecond)
			}
		}
		stats = counters()
		t.Logf("series mode=%s elapsed_us=%d requests=%d hellos=%d tls_bytes=%d deferred=%d", name, elapsed.Microseconds(), served.Load(), hellos.Load(), stats["tcpBackgroundBytes"], stats["tcpBackgroundDeferred"])
		if served.Load() != 8 || hellos.Load() != 8+int32(stats["tcpBackgroundAttempts"]) ||
			legacy && hellos.Load() != 8 || !legacy && !multi && hellos.Load() != 10 {
			t.Fatal("unexpected extra requests or TLS")
		}
		if multi {
			t.Logf("first faster member mode=%s step=%d", name, firstOtherRelay.Load())
			if firstOtherRelay.Load() != 5 || stats["tcpBackgroundDeferred"] != 0 || hellos.Load() > 10 {
				t.Fatal("a single measured relay blocked the other approved member")
			}
		}
		if name == "shift-opening" && stats["tcpBackgroundDeferred"] != 2 {
			t.Fatal("a deferred opening lost its claim before the observed slowdown")
		}
		return
	}
	switch name {
	case "foreground-race":
		if !raced || naturalHellos <= int32(count) || hellos.Load() != naturalHellos ||
			stats["tcpBackgroundStarted"] != 0 || stats["tcpBackgroundAttempts"] != 0 {
			t.Fatal("a real race must not cause extra comparison traffic", raced, naturalHellos, stats)
		}
		return
	case "old", "relay-control", "challenger-control", "faster-proxy-control",
		"power", "single", "prompt", "wrong-sni", "metered", "stale-dns":
		if int(hellos.Load()) != count || stats["tcpBackgroundStarted"] != 0 {
			t.Fatal("unexpected background traffic")
		}
		if name == "power" && stats["tcpBackgroundPaused"] == 0 {
			t.Fatal("power state never consulted")
		}
		if legacy {
			start := time.Now()
			got := visit()
			t.Logf("measurement original=%s mode=%s exit=%s elapsed_us=%d requests=%d tls_bytes=0", original, name, got, time.Since(start).Microseconds(), served.Load())
			if got == original || attempts.Load() != 3 || hellos.Load() != 3 {
				t.Fatal("legacy control did not exercise the ordinary authorized trial")
			}
		}
		return
	case "stop", "move", "shutdown", "revoke", "immediate", "untrusted", "network", "deadline", "pressure":
		if stats["tcpBackgroundStarted"] != 1 || stats["tcpBackgroundPaired"] != 0 {
			t.Fatal("withdrawn or unverified comparison")
		}
		if interrupt && stats["tcpBackgroundCanceled"] != 1 {
			t.Fatal("cancellation not observed")
		}
		if name == "deadline" && (hellos.Load() != 4 || time.Since(beforeSchedule) > 2400*time.Millisecond) {
			t.Fatal("the probe waited for a late endpoint")
		}
		return
	}
	if hellos.Load() != 4 || stats["tcpBackgroundVerified"] != 2 || stats["tcpBackgroundPaired"] != 1 || stats["tcpBackgroundBytes"] == 0 || stats["tcpBackgroundBytes"] > 80<<10 {
		t.Fatal("missing verified pair")
	}
	start := time.Now()
	got := visit()
	t.Logf("measurement original=%s mode=%s exit=%s elapsed_us=%d requests=%d tls_bytes=%d", original, name, got, time.Since(start).Microseconds(), served.Load(), stats["tcpBackgroundBytes"])
	after := counters()
	t.Log("next", got, after)
	if name == "near" || name == "body" {
		if got == original || after["tcpBackgroundSupported"]+after["tcpBackgroundDeferred"] != 0 {
			t.Fatal("near tie or slow body influenced natural trial")
		}
	} else if challenger {
		if got == original || after["tcpBackgroundSupported"] != 1 || stats["tcpBackgroundDirect"]+stats["tcpBackgroundProxy"] != 1 {
			t.Fatal("strong challenger lost its natural trial")
		}
	} else if got != original || after["tcpBackgroundDeferred"] != 1 {
		t.Fatal("slower trial was not deferred")
	}
	if served.Load() != 3 || hellos.Load() != 5 {
		t.Fatal("business was duplicated")
	}
	if name == "direct" {
		if visit() != original || counters()["tcpBackgroundDeferred"] != 2 || served.Load() != 4 || hellos.Load() != 6 {
			t.Fatal("two-way DIRECT hold lost a live result")
		}
	}
}
