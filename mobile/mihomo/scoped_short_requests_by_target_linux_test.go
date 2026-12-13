//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Keep the three routes independently observable at the origin. Both SOCKS
// listeners forward to the same real server with distinct TCP source addresses.
type shortRequestProxyOrigin struct {
	C.Tunnel
	origin string
	source net.IP
	delay  time.Duration
}

func (p shortRequestProxyOrigin) HandleTCPConn(client net.Conn, _ *C.Metadata) {
	defer client.Close()
	time.Sleep(p.delay)
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: p.source}, Timeout: time.Second}
	upstream, err := dialer.Dial("tcp4", p.origin)
	if err != nil {
		return
	}
	defer upstream.Close()
	N.Relay(client, upstream)
}

func shortRequestProxyPort(t *testing.T, origin, name, source string, delay time.Duration) uint16 {
	t.Helper()
	server, err := inbound.NewSocks(&inbound.SocksOption{
		BaseOption: inbound.BaseOption{NameStr: name, Listen: "127.0.0.1", Port: "0"}, Users: inbound.AuthUsers{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Listen(shortRequestProxyOrigin{origin: origin, source: net.ParseIP(source), delay: delay}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	return netip.MustParseAddrPort(server.Address()).Port()
}

func TestScopedShortRequestsLearnDistinctRoutesForTwoSites(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { runScopedShortRequestsForTwoSites(t, true) })
}

// A rule may allow a direct alternative but forbid switching proxy members.
// Keep the third socket available so a permission leak is visible at the origin.
func TestScopedShortRequestsMatchDirectPermissionOnly(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { runScopedShortRequestsForTwoSites(t, false) })
}

func TestScopedShortHTTPSRaceWinnerStillExploresThirdRoute(t *testing.T) {
	inScopedDirectNamespace(t, runScopedShortHTTPSRace)
}

func runScopedShortHTTPSRace(t *testing.T) {
	drainScopedTCPQueueForTest()
	const host = "example.com" // Covered by httptest's fixture certificate.
	public := netip.MustParseAddr("8.8.8.8")
	peers := map[string]string{public.String(): "DIRECT", "127.0.0.2": "proxy-2", "127.0.0.3": "proxy-1"}
	var requests atomic.Int32
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || peers[peer.Addr().String()] == "" || r.Host != host || r.URL.Path != "/fixture" {
			http.Error(w, "unexpected socket or request", http.StatusBadRequest)
			return
		}
		requests.Add(1)
		fmt.Fprint(w, peers[peer.Addr().String()])
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", net.JoinHostPort(public.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	originalHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = originalHosts })
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{public}}); err != nil {
		t.Fatal(err)
	}
	// US starts as the manual primary. DIRECT wins the first TLS race.
	// The distinct Hong Kong proxy can only record a business sample if selected.
	us := shortRequestProxyPort(t, origin.Listener.Addr().String(), "US", "127.0.0.3", tunnel.RouteScopedTCPAttemptBudget/2+75*time.Millisecond)
	hk := shortRequestProxyPort(t, origin.Listener.Addr().String(), "HK", "127.0.0.2", 0)
	local := netip.MustParseAddr("127.0.0.1")
	f := proxyMatchFixture(t, []netip.AddrPort{netip.AddrPortFrom(local, us), netip.AddrPortFrom(local, hk)}, "proxy-1")
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	_, learner := installProxyMatchGrant(t, f, planning, true)
	var hkSamples, directRaceCloses int
	for i := 0; i < 18; i++ {
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: public, DstPort: 443}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		tr := origin.Client().Transport.(*http.Transport).Clone()
		tr.DisableKeepAlives = true
		tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
		resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Second}).Get("https://" + host + "/fixture")
		var body []byte
		if err == nil {
			body, err = io.ReadAll(resp.Body)
			resp.Body.Close()
		}
		tr.CloseIdleConnections()
		client.Close()
		<-done
		if err != nil || resp.StatusCode != 200 || len(resp.TLS.VerifiedChains) == 0 || m.RouteScopedExecution == nil || requests.Load() != int32(i+1) {
			t.Fatalf("request %d: err=%v scoped=%t origin count=%d", i+1, err, m.RouteScopedExecution != nil, requests.Load())
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		var terminal appservice.RuntimeEnhancementTargetOutcome
		for _, w := range rows {
			facts := w.Facts()
			if facts.Kind == "transport_closed" {
				if terminal.AttemptID != "" {
					t.Fatal("multiple business socket closes")
				}
				terminal = facts
			}
		}
		leaf := string(body)
		if terminal.AttemptID == "" || len(terminal.AdapterChain) == 0 || terminal.AdapterChain[0] != leaf {
			t.Fatalf("request %d: actual TLS business leaf %q does not match terminal", i+1, leaf)
		}
		r, err := learner.Ingest(t.Context(), rows)
		if err != nil || r.Accepted == 0 {
			t.Fatal("native terminal ingestion", r, err)
		}
		id := terminal.Query.Target.Identity
		cache, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile.ID, Target: &id, NowUnixMS: time.Now().UnixMilli()})
		if err != nil || len(cache.Entries) != 1 {
			t.Fatal("read exact target cache", err)
		}
		var close *appservice.RuntimeEnhancementTargetTransferAdoption
		if transfer := cache.Entries[0].Transfer; transfer != nil {
			for j := range transfer.Adoptions {
				a := &transfer.Adoptions[j]
				if a.AttemptID == terminal.AttemptID && a.Stage == "transport_closed" && a.CandidateIdentity == terminal.CandidateIdentity && slices.Equal(a.AdapterChain, terminal.AdapterChain) {
					close = a
				}
			}
		}
		if close == nil {
			t.Fatalf("request %d: missing exact Core close for %s, hedged=%t", i+1, leaf, m.RoutePlanHedged)
		}
		if m.RoutePlanHedged && leaf == "DIRECT" && close.Selection.ActualAttemptLane == "tls_hello_race" {
			directRaceCloses++
		}
		if leaf == "proxy-2" && close.Selection.RankBasis == "short_connection_exploration" {
			hkSamples++
		}
	}
	if directRaceCloses == 0 || hkSamples < 1 || hkSamples > 3 || f.outer.Now() != "proxy-1" {
		t.Fatalf("genuine DIRECT race closes=%d independent short HK trials=%d manual=%q", directRaceCloses, hkSamples, f.outer.Now())
	}
	t.Logf("18 verified HTTPS exchanges, %d joined DIRECT race closes, %d naturally explored HK requests", directRaceCloses, hkSamples)
}

func runScopedShortRequestsForTwoSites(t *testing.T, within bool) {
	drainScopedTCPQueueForTest()
	directSite, proxySite := "one.example", "two.example"
	fastProxy := "US"
	if within {
		// Reverse the fast paths for the same names and destination IP.
		directSite, proxySite = proxySite, directSite
		fastProxy = "HK"
	}
	public := netip.MustParseAddr("8.8.8.8") // Present only on the isolated loopback.
	origin, err := net.Listen("tcp4", net.JoinHostPort(public.String(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	var served atomic.Int32
	routeByPeer := map[string]string{public.String(): "DIRECT", "127.0.0.2": "HK", "127.0.0.3": "US"}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || (r.Host != directSite && r.Host != proxySite) || r.URL.Path != "/fixture" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		path := routeByPeer[peer.Addr().String()]
		if path == "" {
			http.Error(w, "unknown source", http.StatusForbidden)
			return
		}
		delay := 200 * time.Millisecond
		if r.Host == directSite && path == "DIRECT" || r.Host == proxySite && path == fastProxy {
			delay = 5 * time.Millisecond
		}
		time.Sleep(delay)
		served.Add(1)
		fmt.Fprintf(w, "%s via %s", r.Host, path)
	})}
	go server.Serve(origin)
	t.Cleanup(func() { _ = server.Close() })

	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: HK, type: socks5, server: 127.0.0.1, port: %d}
  - {name: US, type: socks5, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US, HK]}
rules:
  - MATCH,Review
`, shortRequestProxyPort(t, origin.Addr().String(), "HK", "127.0.0.2", 0), shortRequestProxyPort(t, origin.Addr().String(), "US", "127.0.0.3", 0))
	f := newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": "US", "Review": "US"})
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	originalHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = originalHosts })
	for _, host := range []string{directSite, proxySite} {
		if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{public}}); err != nil {
			t.Fatal(err)
		}
	}
	issueProxyRulePermissions(t, f, 0, within, true, false)
	collection, learner := scopedMigrationRefresh(t, f, planning, nil)
	if collection.Len() != 1 {
		t.Fatal("expected one passive rule grant for both targets")
	}

	port := uint16(origin.Addr().(*net.TCPAddr).Port)
	visits := map[string]int{}
	request := func(host string) string {
		t.Helper()
		before := served.Load()
		body, m, err := scopedTCPExchangeDestination(t, host, port, public)
		if err != nil || m.RouteScopedExecution == nil || m.RouteOriginalAdapter != "Review" || served.Load() != before+1 {
			t.Fatalf("short request for %s: err=%v scoped=%t original=%q served=%d", host, err, m.RouteScopedExecution != nil, m.RouteOriginalAdapter, served.Load()-before)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		leaf := ""
		for _, w := range rows {
			facts := w.Facts()
			if facts.Kind != "transport_closed" {
				continue
			}
			timed, ok := w.(appservice.RuntimeEnhancementResponseStartTimingWitness)
			if !ok || len(facts.AdapterChain) == 0 || facts.Query.Target.Identity.Value != host ||
				facts.Query.Target.Identity.Port != port || facts.Query.BindingOrdinal != 0 || w.Lease() != collection.private.set.sessions[0].lease {
				t.Fatalf("missing target-specific terminal receipt for %s", host)
			}
			timing, ok := timed.ResponseStartTiming()
			if leaf != "" || !ok || timing.AttemptID != facts.AttemptID || timing.CandidateIdentity != facts.CandidateIdentity {
				t.Fatal("expected one independent first-response receipt per request")
			}
			leaf = facts.AdapterChain[0]
			visits[host]++
			if !within {
				switch visits[host] {
				case 1:
					if leaf != "US" {
						t.Fatalf("cold request bypassed the original member: %s", leaf)
					}
				case 2:
					if leaf != "DIRECT" || facts.Selection == nil || facts.Selection.RankBasis != "short_connection_exploration" || facts.Selection.ActualAttemptLane != "rank_selected" || m.RoutePlanHedged {
						t.Fatalf("second request did not measure the sole alternative: leaf=%s candidates=%d selection=%+v", leaf, len(facts.Query.Candidates), facts.Selection)
					}
				}
			}
		}
		if !within && leaf == "HK" {
			t.Fatal("unapproved proxy member received business traffic")
		}
		if !slices.Contains([]string{"DIRECT", "HK", "US"}, leaf) || string(body) != host+" via "+leaf {
			t.Fatalf("native terminal chain and origin TCP source disagree for %s: leaf=%q body=%q", host, leaf, body)
		}
		scopedTransferIngestLiveOriginalRows(t, learner, rows)
		return leaf
	}

	bySite := map[string]map[string]int{directSite: {}, proxySite: {}}
	// Ordinary business may run between candidate samples. Bound the number
	// of distinct client requests, never replay a request or inject a sample.
	for range 25 {
		complete := true
		for _, site := range []string{directSite, proxySite} {
			count := bySite[site]
			if count["DIRECT"] < 3 || (within && count["HK"] < 3) || count["US"] < 3 {
				count[request(site)]++
				complete = false
			}
		}
		if complete {
			break
		}
	}
	for _, count := range bySite {
		if count["DIRECT"] < 3 || (within && count["HK"] < 3) || count["US"] < 3 {
			t.Fatalf("sites did not naturally sample every authorized route: %v", bySite)
		}
	}
	for range 3 {
		direct, proxy := request(directSite), request(proxySite)
		if direct != "DIRECT" || proxy != fastProxy || f.outer.Now() != "US" {
			t.Fatalf("warm routes direct-site=%s proxy-site=%s manual=%s", direct, proxy, f.outer.Now())
		}
	}
	t.Logf("natural samples %v; subsequent direct-site=DIRECT and proxy-site=%s for 3 requests each; total source requests=%d", bySite, fastProxy, served.Load())
}
