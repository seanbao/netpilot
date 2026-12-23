//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"crypto/tls"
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
	inScopedDirectNamespace(t, func(t *testing.T) { runScopedShortRequestsForTwoSites(t, "Review", true) })
}

// A rule may allow a direct alternative but forbid switching proxy members.
// Keep the third socket available so a permission leak is visible at the origin.
func TestScopedShortRequestsMatchDirectPermissionOnly(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { runScopedShortRequestsForTwoSites(t, "Review", false) })
}

// Reverse the baseline without changing the origin, paths or site delays.
// The reviewed group includes both members even though its selector stays on US.
func TestScopedShortRequestsMatchBackupPermissionOnly(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { runScopedShortRequestsForTwoSites(t, "DIRECT", false) })
}

func TestScopedShortRequestsKeepFastDirectAndDeferSlowBackup(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		// Same IP, origin and grant. The fast site needs no comparison. A
		// slower site can try the proxy once, but it should not keep paying
		// for a clearly inferior backup while the observations are fresh.
		var degraded atomic.Bool
		f, request := shortRequestSites(t, "DIRECT", false, func(host, path string) time.Duration {
			switch {
			case path != "DIRECT":
				return 700 * time.Millisecond
			case degraded.Load():
				return 420 * time.Millisecond
			case host == "one.example":
				return 5 * time.Millisecond
			default:
				// Stay above the single-observation threshold. A separate
				// two-site comparison exercises the near-boundary case.
				return 160 * time.Millisecond
			}
		})
		tried := map[string]int{}
		for visit := 1; visit <= 8; visit++ {
			fast := request("one.example")
			if fast.leaf != "DIRECT" || fast.explored || fast.firstMS > 100 || fast.totalMS > 250 {
				t.Fatalf("fast site visit %d: %+v", visit, fast)
			}
			slower := request("two.example")
			if visit == 2 || visit == 4 {
				tried[slower.leaf]++
				if slower.leaf == "DIRECT" || !slower.explored || slower.firstMS < 700 {
					t.Fatalf("slower site never measured the authorized backup: %+v", slower)
				}
			} else if slower.leaf != "DIRECT" || slower.explored || slower.firstMS < 160 {
				t.Fatalf("slower site visit %d: %+v", visit, slower)
			}
		}
		if tried["US"] != 1 || tried["HK"] != 1 {
			t.Fatalf("missing or repeated slow candidate: %v", tried)
		}
		// Previously fast DIRECT has not needed a relay. A single late
		// reply followed by recovery must not send the next request to one.
		degraded.Store(true)
		if slow := request("one.example"); slow.leaf != "DIRECT" || slow.explored || slow.firstMS < 420 {
			t.Fatalf("missing isolated DIRECT slowdown: %+v", slow)
		}
		degraded.Store(false)
		if recovered := request("one.example"); recovered.leaf != "DIRECT" || recovered.explored || recovered.firstMS > 100 || recovered.totalMS > 250 {
			t.Fatalf("isolated delay spent a relay visit: %+v", recovered)
		}

		// The recovered site needs three fresh slow replies. The second
		// site already has consecutive slow replies, so a change that ends
		// its backup cooldown can reopen the comparison immediately.
		degraded.Store(true)
		for _, site := range []struct {
			host   string
			rounds int
		}{{"one.example", 3}, {"two.example", 1}} {
			for round := 1; round <= site.rounds; round++ {
				if slow := request(site.host); slow.leaf != "DIRECT" || slow.explored || slow.firstMS < 420 {
					t.Fatalf("DIRECT slowdown on %s round %d: %+v", site.host, round, slow)
				}
			}
			if next := request(site.host); next.leaf == "DIRECT" || !next.explored || next.firstMS < 700 || f.outer.Now() != "US" {
				t.Fatalf("new comparison missing after DIRECT slowed down on %s: %+v", site.host, next)
			}
		}
		t.Log("8 fast DIRECT visits, one visit per slow backup at the other site, both comparisons reopened after DIRECT slowed down")
	})
}

func TestScopedShortHTTPSRaceWinnerStillExploresThirdRoute(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { runScopedShortHTTPSRace(t, "Review") })
}

func TestScopedShortHTTPSMatchDirectLearnsFasterBackup(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { runScopedShortHTTPSRace(t, "DIRECT") })
}

func runScopedShortHTTPSRace(t *testing.T, original string) {
	drainScopedTCPQueueForTest()
	const host = "example.com" // Covered by httptest's fixture certificate.
	public := netip.MustParseAddr("8.8.8.8")
	peers := map[string]string{public.String(): "DIRECT", "127.0.0.2": "proxy-2", "127.0.0.3": "proxy-1"}
	// A 130ms DIRECT handshake can beat a 300ms primary and still leave
	// room to compare the permitted third route on subsequent requests.
	usDelay, directDelay := 300*time.Millisecond, 130*time.Millisecond
	direct := original == "DIRECT"
	if direct {
		peers["127.0.0.2"], peers["127.0.0.3"] = "HK", "US"
		usDelay, directDelay = 340*time.Millisecond, 200*time.Millisecond
	}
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
	var directHellos, hkHellos atomic.Int32
	// Both DIRECT delays are below the ordinary balanced stagger.
	origin.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		peer := hello.Conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()
		if peer == public {
			directHellos.Add(1)
			time.Sleep(directDelay)
		} else if direct && peers[peer.String()] == "HK" {
			hkHellos.Add(1)
		}
		return nil, nil
	}}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	originalHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = originalHosts })
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{public}}); err != nil {
		t.Fatal(err)
	}
	us := shortRequestProxyPort(t, origin.Listener.Addr().String(), "US", "127.0.0.3", usDelay)
	hk := shortRequestProxyPort(t, origin.Listener.Addr().String(), "HK", "127.0.0.2", 0)
	var f enhancementGrantNativeFixture
	if direct {
		f = shortRequestMatchFixture(t, original, hk, us)
	} else {
		local := netip.MustParseAddr("127.0.0.1")
		f = proxyMatchFixture(t, []netip.AddrPort{netip.AddrPortFrom(local, us), netip.AddrPortFrom(local, hk)}, "proxy-1")
	}
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	if direct {
		issueShortBackupPermission(t, f, true)
	} else {
		issueProxyRuleGrant(t, f, 1, true, true)
	}
	_, learner := scopedMigrationRefresh(t, f, planning, nil)
	var hkSamples, directRaceCloses int
	for i := 0; i < 18; i++ {
		before := directHellos.Load()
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
		if direct {
			if m.RouteOriginalAdapter != original || f.outer.Now() != "US" ||
				(i == 0 && leaf != "DIRECT") || (i == 1 && (leaf != "HK" || hkHellos.Load() != 1 || close.Selection.ActualAttemptLane != "tls_hello_race")) ||
				(i >= 15 && leaf != "HK") {
				t.Fatalf("request %d: original=%q winner=%q manual=%q HK hellos=%d", i+1, m.RouteOriginalAdapter, leaf, f.outer.Now(), hkHellos.Load())
			}
			if i == 0 && (!m.RoutePlanHedged || directHellos.Load() != 1 || close.Selection.ActualAttemptLane != "tls_hello_race") {
				t.Fatalf("first handshake never compared DIRECT with the backup: %+v", close.Selection)
			}
			if i >= 15 && (m.RoutePlanHedged || directHellos.Load() != before || close.Selection.RankBasis == "short_connection_exploration" ||
				close.Selection.SelectedCandidateIdentity != terminal.CandidateIdentity) {
				t.Fatalf("request %d: did not retain faster backup without another comparison: %+v", i+1, close.Selection)
			}
			continue
		}
		if m.RoutePlanHedged && leaf == "DIRECT" && close.Selection.ActualAttemptLane == "tls_hello_race" {
			directRaceCloses++
		}
		if leaf == "proxy-2" && close.Selection.RankBasis == "short_connection_exploration" {
			hkSamples++
		}
	}
	if direct {
		t.Logf("18 verified HTTPS requests with non-current winner, DIRECT handshakes=%d", directHellos.Load())
		return
	}
	if directRaceCloses == 0 || hkSamples < 1 || hkSamples > 3 || f.outer.Now() != "proxy-1" {
		t.Fatalf("genuine DIRECT race closes=%d independent short HK trials=%d manual=%q", directRaceCloses, hkSamples, f.outer.Now())
	}
	t.Logf("18 verified HTTPS exchanges, %d joined DIRECT race closes, %d naturally explored HK requests", directRaceCloses, hkSamples)
}

func shortRequestMatchFixture(t *testing.T, original string, hk, us uint16) enhancementGrantNativeFixture {
	t.Helper()
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: HK, type: socks5, server: 127.0.0.1, port: %d}
  - {name: US, type: socks5, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US, HK]}
rules:
  - MATCH,%s
`, hk, us, original)
	return newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": "US", "Review": "US"})
}

func issueShortBackupPermission(t *testing.T, f enhancementGrantNativeFixture, hedge bool) {
	t.Helper()
	issueShortBackupGroup(t, f, "Review", hedge)
}

func issueShortBackupGroup(t *testing.T, f enhancementGrantNativeFixture, group string, hedge bool) {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	yes, no := true, false
	review, err := f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 0,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &no, OtherGroupNames: []string{group},
			DirectToProxy: &yes, ProxyToDirect: &no, ActiveProbe: &no, Hedge: &hedge}})
	if err != nil {
		t.Fatal(err)
	}
	scopedEnhancementIssue(t, f, review, 970701)
}

type shortSiteResult struct {
	leaf             string
	explored         bool
	firstMS, totalMS int64
}

func shortRequestSites(t *testing.T, original string, within bool, delay func(host, path string) time.Duration) (enhancementGrantNativeFixture, func(string) shortSiteResult) {
	t.Helper()
	return shortRequestSitesWithTransport(t, original, within, false, delay)
}

// A multi-member proxy group with permission to cross to DIRECT should
// be able to learn from short exchanges, including a remote Hysteria2
// finish. This harness checks the application-visible source and the
// number of business requests separately from the chosen rank.
func TestScopedShortMultiMemberMatchExploresDirect(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		f, request := shortRequestSitesWithTransport(t, "Review", true, true, func(host, path string) time.Duration {
			if host == "one.example" && path == "DIRECT" || host == "two.example" && path == "US" {
				return 15 * time.Millisecond
			}
			return 240 * time.Millisecond
		})
		for _, host := range []string{"one.example", "two.example"} {
			paths := make(map[string]int)
			for turn := 1; turn <= 12; turn++ {
				result := request(host)
				t.Logf("host=%s turn=%d path=%s trial=%t first_ms=%d total_ms=%d", host, turn, result.leaf, result.explored, result.firstMS, result.totalMS)
				paths[result.leaf]++
				if host == "two.example" && turn >= 8 && result.leaf != "US" {
					t.Errorf("fast primary spent the same burst on repeated slow trials: %+v", result)
				}
				if host == "two.example" && result.leaf != "US" && !result.explored {
					t.Errorf("unexpected route preference on request %d", turn)
				}
				if turn == 1 && (result.leaf != "US" || result.explored) {
					t.Fatal("cold request changed the baseline")
				}
				if turn == 2 && (result.leaf != "DIRECT" || !result.explored) {
					t.Errorf("no first direct measurement: %+v", result)
				}
				if host == "one.example" && turn >= 10 && (result.leaf != "DIRECT" || result.explored) {
					t.Errorf("still missing a stable direct route on turn %d", turn)
				}
			}
			if host == "one.example" && paths["DIRECT"] < 3 {
				t.Error("missing independent direct samples")
			}
			if host == "two.example" && (paths["DIRECT"] < 1 || paths["DIRECT"] > 2) {
				t.Errorf("need one measurement and at most one confirmation of a slow candidate, got %v", paths)
			}
			if f.outer.Now() != "US" {
				t.Fatal("exploration pinned the selector")
			}
		}
	})
}

// Keep the target, grant, policy and actual exits unchanged. Only
// response times change. The fixture also checks single delivery, the
// observed origin address, and the native receipt for every request.
func TestScopedShortMATCHRespondsToChangedDelay(t *testing.T) {
	for _, shift := range []struct {
		rule, before, after string
		within, multi       bool
	}{
		{"Review", "DIRECT", "US", true, true},
		{"Review", "US", "DIRECT", true, true},
		{"Review", "DIRECT", "HK", true, true},
		{"Review", "US", "B", true, true},
		// Each of these allows only the configured direction of departure.
		// Re-evaluating the original does not grant a different group member.
		{"Review", "DIRECT", "US", false, false},
		{"DIRECT", "US", "DIRECT", false, false},
		{"DIRECT", "DIRECT", "US", false, false},
		{"DIRECT", "US", "HK", false, false},
		{"DIRECT", "HK", "DIRECT", false, false},
	} {
		label := fmt.Sprintf("%s-within-%t-%s-to-%s", shift.rule, shift.within, shift.before, shift.after)
		t.Run(label, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) {
				var changed atomic.Bool
				f, request := shortRequestSitesWithTransport(t, shift.rule, shift.within, shift.multi, func(_ string, path string) time.Duration {
					fast := shift.before
					if changed.Load() {
						fast = shift.after
					}
					switch path {
					case fast:
						return 16 * time.Millisecond
					case shift.before, shift.after:
						return 220 * time.Millisecond
					default:
						return 320 * time.Millisecond
					}
				})
				const warm, after = 12, 28
				before, last, selected, trials := 0, 0, 0, 0
				for turn := 1; turn <= warm+after; turn++ {
					if turn == warm+1 {
						changed.Store(true)
					}
					v := request("one.example")
					if v.explored {
						trials++
					}
					if turn <= warm {
						if turn > warm-5 && v.leaf == shift.before && !v.explored {
							before++
						}
						continue
					}
					if v.leaf == shift.after {
						selected++
						if turn > warm+after-8 && !v.explored {
							last++
						}
					}
				}
				t.Logf("initial steady=%d/5 after=%d/%d final steady=%d/8 total trials=%d", before, selected, after, last, trials)
				if before < 3 || selected < 10 || last < 6 || f.outer.Now() != "US" {
					t.Fatal("failed to learn the new path without changing the default")
				}
			})
		})
	}
}

// The incumbent stays healthy. Only a previously slower route improves.
// Keep the learner, network, grant, selector and origin unchanged. The
// shared fixture verifies one real origin request and one native terminal
// per turn, and matches the client's body to the actual TCP source address.
func TestScopedShortRevisitsImprovedPeerWithoutReset(t *testing.T) {
	for _, tc := range []struct {
		rule, primary, peer string
		multi               bool
	}{
		{"Review", "US", "DIRECT", true}, {"DIRECT", "DIRECT", "HK", false},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) {
				var improved atomic.Bool
				f, request := shortRequestSitesWithTransport(t, tc.rule, true, tc.multi, func(_ string, path string) time.Duration {
					switch path {
					case tc.primary:
						return 150 * time.Millisecond
					case tc.peer:
						if improved.Load() {
							return 15 * time.Millisecond
						}
						return 215 * time.Millisecond
					default:
						return 320 * time.Millisecond
					}
				})
				counts := map[string]int{}
				want := 3
				if tc.multi {
					want = 6
				}
				for i := 0; i < 39; i++ {
					v := request("one.example")
					counts[v.leaf]++
					covered := len(counts) == want
					for _, n := range counts {
						covered = covered && n >= 3
					}
					if covered {
						break
					}
				}
				if len(counts) != want {
					t.Fatal("incomplete initial coverage", counts)
				}
				for _, n := range counts {
					if n < 3 {
						t.Fatal("initial comparison missing", counts)
					}
				}
				improved.Store(true)
				const turns = 26
				measured, stable := 0, 0
				for i := 0; i < turns; i++ {
					v := request("one.example")
					if v.explored {
						if v.leaf != tc.peer {
							t.Fatal("unrelated trial", v)
						}
						measured++
					}
					if i >= turns-6 && v.leaf == tc.peer && !v.explored {
						stable++
					}
				}
				t.Logf("coverage=%v confirmation=%d final selections=%d/6", counts, measured, stable)
				if measured < 1 || measured > 3 || stable < 5 || f.outer.Now() != "US" {
					t.Fatal("failed to revisit a recovered path within the shared budget")
				}
			})
		})
	}
}

func shortRequestSitesWithTransport(t *testing.T, original string, within, quicProxy bool, delay func(host, path string) time.Duration) (enhancementGrantNativeFixture, func(string) shortSiteResult) {
	t.Helper()
	f, request, _ := shortSitesWithRenewal(t, original, within, quicProxy, delay)
	return f, request
}

func shortSitesWithRenewal(t *testing.T, original string, within, quicProxy bool, delay func(host, path string) time.Duration) (enhancementGrantNativeFixture, func(string) shortSiteResult, func()) {
	t.Helper()
	return shortSitesWithTail(t, original, within, quicProxy, delay, nil)
}

func shortSitesWithTail(t *testing.T, original string, within, quicProxy bool, delay, tail func(host, path string) time.Duration) (enhancementGrantNativeFixture, func(string) shortSiteResult, func()) {
	return shortSitesForWaves(t, original, within, quicProxy, delay, tail, nil)
}

func shortSitesForWaves(t *testing.T, original string, within, quicProxy bool, delay, tail func(host, path string) time.Duration, lab *shortWaveLab) (enhancementGrantNativeFixture, func(string) shortSiteResult, func()) {
	t.Helper()
	drainScopedTCPQueueForTest()
	public := netip.MustParseAddr("8.8.8.8") // Present only on the isolated loopback.
	origin, err := net.Listen("tcp4", net.JoinHostPort(public.String(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	hosts := []string{"one.example", "two.example"}
	if lab != nil {
		hosts = lab.names()
	}
	var served atomic.Int32
	routeByPeer := map[string]string{public.String(): "DIRECT", "127.0.0.2": "HK", "127.0.0.3": "US", "127.0.0.4": "B", "127.0.0.5": "C", "127.0.0.6": "D"}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !slices.Contains(hosts, r.Host) || r.URL.Path != "/fixture" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		path := routeByPeer[peer.Addr().String()]
		if path == "" {
			http.Error(w, "unknown source", http.StatusForbidden)
			return
		}
		time.Sleep(delay(r.Host, path))
		served.Add(1)
		if lab != nil {
			lab.counts[slices.Index(hosts, r.Host)].Add(1)
		}
		if quicProxy || tail != nil {
			// Delimit the small reply by peer EOF. An automatic Content-Length
			// lets the test client close its pipe before the relay has observed
			// the QUIC FIN. Such an ambiguous close must not earn a trial.
			w.Header().Set("Transfer-Encoding", "identity")
		}
		fmt.Fprintf(w, "%s via %s", r.Host, path)
		if tail != nil {
			w.(http.Flusher).Flush()
			time.Sleep(tail(r.Host, path))
		}
	})}
	go server.Serve(origin)
	t.Cleanup(func() { _ = server.Close() })

	hk := shortRequestProxyPort(t, origin.Addr().String(), "HK", "127.0.0.2", 0)
	var f enhancementGrantNativeFixture
	fullGroup := quicProxy || lab != nil && lab.fullGroup
	if fullGroup {
		address := origin.Addr().String()
		var us string
		if quicProxy {
			peer := newQuietQUICPeer(t, address, false)
			us = fmt.Sprintf(`  - {name: US, type: hysteria2, server: 127.0.0.1, port: %d, password: stream-test, sni: loopback.example, skip-cert-verify: true}`, peer.Port())
		} else {
			us = fmt.Sprintf(`  - {name: US, type: socks5, server: 127.0.0.1, port: %d}`, shortRequestProxyPort(t, address, "US", "127.0.0.3", 0))
		}
		yaml := fmt.Sprintf(`mode: rule
proxies:
%s
  - {name: HK, type: socks5, server: 127.0.0.1, port: %d}
  - {name: B, type: socks5, server: 127.0.0.1, port: %d}
  - {name: C, type: socks5, server: 127.0.0.1, port: %d}
  - {name: D, type: socks5, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US, HK, B, C, D]}
rules:
  - MATCH,%s
`, us, hk, shortRequestProxyPort(t, address, "B", "127.0.0.4", 0), shortRequestProxyPort(t, address, "C", "127.0.0.5", 0), shortRequestProxyPort(t, address, "D", "127.0.0.6", 0), original)
		f = newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": "US", "Review": "US"})
	} else {
		us := shortRequestProxyPort(t, origin.Addr().String(), "US", "127.0.0.3", 0)
		f = shortRequestMatchFixture(t, original, hk, us)
	}
	planning := scopedEnhancementDNSPlanning(t, f)
	if lab != nil && lab.linkProof != "" {
		planning.Network.StableUnderlaySHA256 = lab.linkProof
	}
	scopedMigrationIngress(t)
	originalHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = originalHosts })
	for _, host := range hosts {
		if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{public}}); err != nil {
			t.Fatal(err)
		}
	}
	if original == "DIRECT" {
		issueShortBackupPermission(t, f, false)
	} else {
		issueProxyRulePermissions(t, f, 0, within, true, false)
	}
	collection, learner := scopedMigrationRefresh(t, f, planning, nil)
	if collection.Len() != 1 {
		t.Fatal("expected one passive rule grant for both targets")
	}

	port := uint16(origin.Addr().(*net.TCPAddr).Port)
	if lab != nil {
		lab.port, lab.addr, lab.original = port, public, original
		lab.ingest = func(rows []appservice.RuntimeEnhancementTargetOutcomeWitness) {
			scopedTransferIngestLiveOriginalRows(t, learner, rows)
		}
	}
	request := func(host string) shortSiteResult {
		t.Helper()
		before := served.Load()
		_, planBefore, applyBefore, declinedBefore := tunnel.ScopedDecisionCounts()
		started := time.Now()
		body, m, err := scopedTCPExchangeDestination(t, host, port, public)
		if err != nil || m.RouteScopedExecution == nil || m.RouteOriginalAdapter != original || served.Load() != before+1 {
			// Distinguish a declined admission from a ranking mistake without
			// installing a diagnostic observer or changing the validation budget.
			_, planned, applied, declined := tunnel.ScopedDecisionCounts()
			t.Fatalf("short request %d for %s: err=%v scoped=%t original=%q served=%d elapsed=%v planExpired=%d applyExpired=%d declined=%d",
				before+1, host, err, m.RouteScopedExecution != nil, m.RouteOriginalAdapter, served.Load()-before, time.Since(started),
				planned-planBefore, applied-applyBefore, declined-declinedBefore)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		var result shortSiteResult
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
			if result.leaf != "" || !ok || timing.AttemptID != facts.AttemptID || timing.CandidateIdentity != facts.CandidateIdentity {
				t.Fatal("expected one independent first-response receipt per request")
			}
			if facts.Selection == nil || facts.Selection.ActualAttemptLane != "rank_selected" || m.RoutePlanHedged {
				t.Fatalf("expected one serial selection: %+v", facts.Selection)
			}
			if fullGroup && (m.RouteCandidateCount != 6 || !m.RouteDirectCandidate || m.RouteDirectRaced) {
				t.Fatalf("expected exactly five proxies and DIRECT in one serial decision, got %d", m.RouteCandidateCount)
			}
			result = shortSiteResult{leaf: facts.AdapterChain[0], explored: facts.Selection.RankBasis == "short_connection_exploration",
				firstMS: timing.Elapsed.Milliseconds(), totalMS: facts.ObservedAtUnixMS - timing.StartedAtUnixMS}
		}
		leaf := result.leaf
		if !within && original != "DIRECT" && leaf == "HK" {
			t.Fatal("unapproved proxy member received business traffic")
		}
		if !slices.Contains([]string{"DIRECT", "HK", "US"}, leaf) && !(fullGroup && (leaf == "B" || leaf == "C" || leaf == "D")) || string(body) != host+" via "+leaf {
			t.Fatalf("native terminal chain and origin TCP source disagree for %s: leaf=%q body=%q", host, leaf, body)
		}
		scopedTransferIngestLiveOriginalRows(t, learner, rows)
		return result
	}
	return f, request, func() {
		t.Helper()
		collection, learner = scopedMigrationRefresh(t, f, planning, collection)
		if collection.Len() != 1 || !collection.Installed() {
			t.Fatal("lost the original grant on runtime refresh")
		}
	}
}

func runScopedShortRequestsForTwoSites(t *testing.T, original string, within bool) {
	directSite, proxySite := "one.example", "two.example"
	fastProxy := "US"
	allMembers := within || original == "DIRECT"
	if allMembers {
		fastProxy = "HK"
	}
	if within {
		// Reverse the fast paths for the same names and destination IP.
		directSite, proxySite = proxySite, directSite
	}
	// Both directions have the same moderate gap. All contenders must
	// collect three measurements here. The separate six-candidate test
	// checks that an order-of-magnitude loss pauses further sampling.
	f, exchange := shortRequestSites(t, original, within, func(host, path string) time.Duration {
		if host == directSite && path == "DIRECT" {
			return 130 * time.Millisecond
		}
		if host == proxySite && path == fastProxy {
			return 130 * time.Millisecond
		}
		return 300 * time.Millisecond
	})
	initial, alternate := "US", "DIRECT"
	if original == "DIRECT" {
		initial, alternate = alternate, initial
	}
	visits := map[string]int{}
	cold := map[string]shortSiteResult{}
	request := func(host string) string {
		t.Helper()
		result := exchange(host)
		visits[host]++
		if !within {
			switch visits[host] {
			case 1:
				cold[host] = result
				if result.leaf != initial || result.explored {
					t.Fatalf("cold request bypassed the original path: %+v", result)
				}
			case 2:
				// A single moderate DIRECT response does not pay for a full
				// speculative visit. Check the measured wait, including setup,
				// as well as every later member and the final three decisions.
				if initial == "DIRECT" && cold[host].firstMS < 150 && cold[host].totalMS <= 250 {
					if result.leaf != initial || result.explored {
						t.Fatalf("moderate first reply triggered a premature comparison: %+v", result)
					}
					break
				}
				if (!allMembers && result.leaf != alternate) || result.leaf == initial || !result.explored {
					t.Fatalf("second request did not measure a permitted alternative: %+v", result)
				}
			}
		}
		return result.leaf
	}
	bySite := map[string]map[string]int{directSite: {}, proxySite: {}}
	// Ordinary business may run between candidate samples. Bound the number
	// of distinct client requests, never replay a request or inject a sample.
	for range 25 {
		complete := true
		for _, site := range []string{directSite, proxySite} {
			count := bySite[site]
			if count["DIRECT"] < 3 || (allMembers && count["HK"] < 3) || count["US"] < 3 {
				count[request(site)]++
				complete = false
			}
		}
		if complete {
			break
		}
	}
	for _, count := range bySite {
		if count["DIRECT"] < 3 || (allMembers && count["HK"] < 3) || count["US"] < 3 {
			t.Fatalf("sites did not naturally sample every authorized route: %v", bySite)
		}
	}
	for range 3 {
		direct, proxy := request(directSite), request(proxySite)
		if direct != "DIRECT" || proxy != fastProxy || f.outer.Now() != "US" {
			t.Fatalf("warm routes direct-site=%s proxy-site=%s manual=%s", direct, proxy, f.outer.Now())
		}
	}
	t.Logf("natural samples %v; subsequent direct-site=DIRECT and proxy-site=%s for 3 requests each; total source requests=%d", bySite, fastProxy, visits[directSite]+visits[proxySite])
}

func TestScopedShortDirectColdJitterBeforeSustainedDelay(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		var slow atomic.Bool
		f, request := shortRequestSites(t, "DIRECT", false, func(_, path string) time.Duration {
			if path != "DIRECT" {
				return 360 * time.Millisecond
			}
			if slow.Load() {
				return 160 * time.Millisecond
			}
			return 6 * time.Millisecond
		})
		visit := func(path string, trial bool) {
			t.Helper()
			v := request("one.example")
			t.Logf("expected=%s observed=%s trial=%t ms=%d", path, v.leaf, v.explored, v.totalMS)
			if (v.leaf == "DIRECT") != (path == "DIRECT") || v.explored != trial || f.outer.Now() != "US" {
				t.Fatal("a single slow close must not force a relay trial after a fast reply")
			}
		}
		visit("DIRECT", false)
		slow.Store(true)
		visit("DIRECT", false)
		slow.Store(false)
		visit("DIRECT", false)
		slow.Store(true)
		for range 3 {
			visit("DIRECT", false)
		}
		visit("proxy", true)
	})
}

// A single fast trial is not a permanent score. Check that the following
// independent request can confirm it instead of paying the old delay again.
func TestScopedShortQuickChallengerConfirmation(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		f, request := shortRequestSites(t, "Review", true, func(host, path string) time.Duration {
			if path == "DIRECT" {
				return 32 * time.Millisecond
			}
			return 680 * time.Millisecond
		})
		for i := 0; i < 6; i++ {
			v := request("one.example")
			t.Logf("visit=%d path=%s trial=%v time=%d", i+1, v.leaf, v.explored, v.totalMS)
			if i == 0 && (v.leaf != "US" || v.explored) || i > 0 && v.leaf != "DIRECT" || i >= 4 && v.explored {
				t.Error("unexpected cost after clear lead", i+1, v)
			}
		}
		if f.outer.Now() != "US" {
			t.Fatal("default member changed")
		}
	})
}

// An occasional moderate spike on a good route is not a reason to
// keep sending real requests to every already measured slow relay.
// Each distinct exit must still get its first independent comparison.
func TestScopedShortJitterKeepsDiscovery(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		var turn atomic.Int32
		f, request := shortRequestSitesWithTransport(t, "Review", true, true, func(_, leaf string) time.Duration {
			if leaf != "US" {
				return 825 * time.Millisecond
			}
			if turn.Load()%3 == 0 {
				return 420 * time.Millisecond
			}
			return 180 * time.Millisecond
		})
		measured := map[string]int{}
		const turns = 18
		steady := 0
		for i := 1; i <= turns; i++ {
			turn.Store(int32(i))
			r := request("one.example")
			if r.explored {
				measured[r.leaf]++
			} else if r.leaf != "US" {
				t.Fatalf("slow alternative selected without a lead on visit %d: %+v", i, r)
			} else if i > turns-5 {
				steady++
			}
		}
		// Allow one extra measurement under load. The old policy spent
		// every other visit, including the final five, on slow exits.
		if len(measured) != 5 || measured["DIRECT"] == 0 || steady < 4 || f.outer.Now() != "US" {
			t.Fatalf("incomplete discovery or repeated losses: %v, steady=%d", measured, steady)
		}
	})
}
