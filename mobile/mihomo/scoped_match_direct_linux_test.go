//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/listener/inbound"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

func TestScopedMatchFiveProxyGroupLearnsDirect(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { testScopedMatchFiveProxyGroup(t, proxyMatchGrants{}) })
}

type proxyMatchGrants struct {
	group, ruleFirst      bool
	denyDirect, denyHedge bool
}

func TestScopedMatchAndSelectorGrantLearnDirect(t *testing.T) {
	for _, tc := range []struct {
		name   string
		grants proxyMatchGrants
	}{
		{"rule-first", proxyMatchGrants{group: true, ruleFirst: true}},
		{"group-first", proxyMatchGrants{group: true}},
		{"rule-denies-direct", proxyMatchGrants{group: true, denyDirect: true}},
		{"rule-denies-hedge", proxyMatchGrants{group: true, ruleFirst: true, denyHedge: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) { testScopedMatchFiveProxyGroup(t, tc.grants) })
		})
	}
}

// A separate explicitly routed domain precedes the catch-all. Only the latter
// is authorized. Its selector contains only proxy leaves.
func proxyMatchFixture(t *testing.T, endpoints []netip.AddrPort, selected string) enhancementGrantNativeFixture {
	t.Helper()
	var nodes strings.Builder
	var names []string
	for i, endpoint := range endpoints {
		name := fmt.Sprintf("proxy-%d", i+1)
		fmt.Fprintf(&nodes, "  - {name: %s, type: socks5, server: %s, port: %d, udp: true}\n", name, endpoint.Addr(), endpoint.Port())
		names = append(names, name)
	}
	yaml := "mode: rule\nproxies:\n" + nodes.String() +
		"proxy-groups:\n  - {name: Inner, type: select, proxies: [proxy-1]}\n  - {name: Review, type: select, proxies: [" + strings.Join(names, ", ") + "]}\n" +
		"rules:\n  - DOMAIN,protected.example.com,Inner\n  - MATCH,Review\n"
	return newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": names[0], "Review": selected})
}

func installProxyMatchGrant(t *testing.T, f enhancementGrantNativeFixture, planning ScopedEnhancementPlanningContext, hedge bool) (*ScopedEnhancementExecutionCollection, *appservice.RuntimeEnhancementTargetLearner) {
	t.Helper()
	issueProxyRuleGrant(t, f, 1, true, hedge)
	return scopedMigrationRefresh(t, f, planning, nil)
}

func issueProxyRuleGrant(t *testing.T, f enhancementGrantNativeFixture, ordinal uint32, direct, hedge bool) {
	t.Helper()
	issueProxyRulePermissions(t, f, ordinal, true, direct, hedge)
}

func issueProxyRulePermissions(t *testing.T, f enhancementGrantNativeFixture, ordinal uint32, within, direct, hedge bool) {
	t.Helper()
	issueProxyRulePermissionsWithID(t, f, ordinal, within, direct, hedge, 64110+uint64(ordinal))
}

func issueProxyRulePermissionsWithID(t *testing.T, f enhancementGrantNativeFixture, ordinal uint32, within, direct, hedge bool, id uint64) {
	t.Helper()
	c := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	no := false
	review, err := f.service.PreviewEnhancementRuleGrant(t.Context(), appservice.EnhancementRuleGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: c.StateVersion, ExpectedConfigurationRevision: c.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: ordinal,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &within, OtherGroupNames: []string{}, ProxyToDirect: &direct, DirectToProxy: &no, Hedge: &hedge, ActiveProbe: &no},
	})
	if err != nil {
		t.Fatal(err)
	}
	scopedEnhancementIssue(t, f, review, id)
}

func issueProxyGroupGrant(t *testing.T, f enhancementGrantNativeFixture) {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	yes, no := true, false
	review, err := f.service.PreviewEnhancementGroupGrant(t.Context(), appservice.EnhancementGroupGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review",
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, ProxyToDirect: &yes, DirectToProxy: &no, ActiveProbe: &no, Hedge: &yes},
	})
	if err != nil {
		t.Fatal(err)
	}
	scopedEnhancementIssue(t, f, review, 64119)
}

func testScopedMatchFiveProxyGroup(t *testing.T, grants proxyMatchGrants) {
	drainScopedTCPQueueForTest()
	const host, body = "example.com", "one application request\n"
	public := netip.MustParseAddr("8.8.8.8") // Bound only in the isolated namespace.
	var requests atomic.Int32
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		io.WriteString(w, body)
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", net.JoinHostPort(public.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	origin.StartTLS()
	t.Cleanup(origin.Close)

	var slow atomic.Bool
	slow.Store(true)
	var endpoints [5]netip.AddrPort
	for i := range endpoints {
		name := fmt.Sprintf("proxy-%d", i+1)
		server, err := inbound.NewSocks(&inbound.SocksOption{
			BaseOption: inbound.BaseOption{NameStr: name, Listen: "127.0.0.1", Port: "0"},
			Users:      inbound.AuthUsers{},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := server.Listen(scopedRealityOrigin{address: origin.Listener.Addr().String(), delay: &slow}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { server.Close() })
		endpoints[i] = netip.MustParseAddrPort(server.Address())
	}
	f := proxyMatchFixture(t, endpoints[:], "proxy-1")
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/16"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	oldMapper, oldHosts := resolver.DefaultHostMapper, resolver.DefaultHosts
	resolver.DefaultHostMapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHostMapper, resolver.DefaultHosts = oldMapper, oldHosts })
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{public}}); err != nil {
		t.Fatal(err)
	}
	request := func(target string) *C.Metadata {
		t.Helper()
		meta := &C.Metadata{NetWork: C.TCP, Type: C.INNER, DstIP: pool.Lookup(target), DstPort: 443}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, meta) }()
		tr := origin.Client().Transport.(*http.Transport).Clone()
		tr.DisableKeepAlives = true
		tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
		defer func() { tr.CloseIdleConnections(); client.Close(); <-done }()
		resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Second}).Get("https://" + target)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		got, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK || string(got) != body || len(resp.TLS.VerifiedChains) == 0 {
			t.Fatalf("HTTPS response %d, body %q, err %v", resp.StatusCode, got, err)
		}
		return meta
	}
	// Prove the original proxy can serve the same application before authorizing alternatives.
	if m := request(host); m.RouteScopedExecution != nil || requests.Load() != 1 {
		t.Fatal("expected one original proxy request")
	}
	// MATCH and the selected group can both have an independent grant. A
	// group declaration must neither cancel the rule nor lend it permission.
	if grants.group && !grants.ruleFirst {
		issueProxyGroupGrant(t, f)
	}
	issueProxyRuleGrant(t, f, 1, !grants.denyDirect, !grants.denyHedge)
	if grants.group && grants.ruleFirst {
		issueProxyGroupGrant(t, f)
	}
	collection, learner := scopedMigrationRefresh(t, f, planning, nil)
	var rule, group *ScopedEnhancementExecution
	for _, s := range collection.private.set.sessions {
		switch s.facts.ScopeKind {
		case "rule":
			rule = s
		case "group":
			group = s
		}
	}
	if rule == nil || (group != nil) != grants.group {
		t.Fatal("missing rule or unexpected group in the installed cohort")
	}
	if grants.denyDirect || grants.denyHedge {
		m := request(host)
		if m.RouteScopedExecution == nil || requests.Load() != 2 || m.RouteSelectionBasis == "" ||
			m.RouteDirectCandidate == grants.denyDirect || m.RouteDirectRaced || m.RoutePlanWinnerAdapter == "DIRECT" ||
			group.lastTLSHelloRace.Load() != nil || grants.denyHedge && (rule.lastTLSHelloRace.Load() != nil || m.RoutePlanHedged) {
			t.Fatalf("wrong authority: scoped=%t direct=%t raced=%t hedged=%t winner=%q",
				m.RouteScopedExecution != nil, m.RouteDirectCandidate, m.RouteDirectRaced, m.RoutePlanHedged, m.RoutePlanWinnerAdapter)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		if len(rows) == 0 {
			t.Fatal("no learning evidence for the rule")
		}
		for _, row := range rows {
			if row.Lease() != rule.lease {
				t.Fatal("learning used the broader group")
			}
		}
		return
	}
	var firstAttempt string
	for i := 0; i < 2; i++ {
		m := request(host)
		if m.RouteScopedExecution == nil || m.RoutePlanWinnerAdapter != "DIRECT" || requests.Load() != int32(2+i) ||
			m.RouteSource != "netpilot" || m.RouteGrantSHA256 != rule.facts.RecordSHA256 || !m.RouteDirectCandidate {
			t.Fatalf("request %d: scoped=%v winner=%q original=%q source=%q direct_candidate=%v requests=%d", i+1,
				m.RouteScopedExecution != nil, m.RoutePlanWinnerAdapter, m.RouteOriginalAdapter, m.RouteSource, m.RouteDirectCandidate, requests.Load())
		}
		if group != nil && group.lastTLSHelloRace.Load() != nil {
			t.Fatal("also raced the group for one rule-owned request")
		}
		race := rule.lastTLSHelloRace.Load()
		if i == 0 {
			if race == nil || !race.Hedged() || race.WinnerIdentity() != race.CandidateIdentities()[1] || !m.RouteDirectRaced {
				t.Fatal("DIRECT did not beat the healthy original proxy in the first race")
			}
			firstAttempt = race.AttemptID()
		} else if race == nil || race.AttemptID() == firstAttempt || race.WinnerIdentity() != race.CandidateIdentities()[0] {
			t.Fatal("the next request did not start on the learned DIRECT route")
		}
		r, err := learner.Ingest(t.Context(), DrainScopedEnhancementTCPOutcomes(64))
		if err != nil || r.Accepted == 0 {
			t.Fatal("persist actual target outcome", r, err)
		}
	}
	if m := request("protected.example.com"); m.RouteScopedExecution != nil || requests.Load() != 4 || f.outer.Now() != "proxy-1" {
		t.Fatal("catch-all grant affected a protected rule or the manual selector")
	}
}

func TestScopedMatchLargeGroupSerialFallbackToDirect(t *testing.T) {
	for _, size := range []int{10, 64} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) { testLargeGroupSerialFallbackToDirect(t, size) })
		})
	}
}

func testLargeGroupSerialFallbackToDirect(t *testing.T, size int) {
	drainScopedTCPQueueForTest()
	const host = "large-group.example"
	const payload = "large group DIRECT response"
	public := netip.MustParseAddr("8.8.8.8")
	origin, err := net.Listen("tcp4", net.JoinHostPort(public.String(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(origin.Addr().(*net.TCPAddr).Port)
	var requests atomic.Int32
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.URL.Path != "/fixture" {
			http.NotFound(w, r)
			return
		}
		requests.Add(1)
		io.WriteString(w, payload)
	})}
	go func() { _ = server.Serve(origin) }()
	t.Cleanup(func() { _ = server.Close() })

	endpoints := make([]netip.AddrPort, size)
	baseline := newScopedSOCKSFixture(t)
	spare := newScopedSOCKSFixture(t)
	for _, proxy := range []*scopedSOCKSFixture{baseline, spare} {
		proxy.refuseTCP.Store(true)
		proxy.allowedTCP = map[string]bool{
			net.JoinHostPort(host, fmt.Sprint(port)): true, origin.Addr().String(): true,
		}
	}
	for i := range endpoints {
		endpoints[i] = netip.MustParseAddrPort(spare.listener.Addr().String())
	}
	endpoints[size-1] = netip.MustParseAddrPort(baseline.listener.Addr().String())
	selected := fmt.Sprintf("proxy-%d", size)
	f := proxyMatchFixture(t, endpoints, selected)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	oldHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = oldHosts })
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{public}}); err != nil {
		t.Fatal(err)
	}
	issueProxyRuleGrant(t, f, 0, false, false)
	collection, _ := installProxyMatchGrant(t, f, planning, false)
	if collection.Len() != 2 {
		t.Fatal("large and single-member rule grants must install together", collection.Len())
	}
	got, m, err := scopedTCPExchangeDestination(t, host, port, public)
	if err != nil || string(got) != payload || m.RouteScopedExecution == nil || m.RouteOriginalAdapter != "Review" || m.RouteChangeReason != "fallback" {
		t.Fatalf("cold serial request: original %q, reason %q, body %q, err %v", m.RouteOriginalAdapter, m.RouteChangeReason, got, err)
	}
	var directTerminals int
	for _, witness := range DrainScopedEnhancementTCPOutcomes(64) {
		facts := witness.Facts()
		if facts.Kind == "transport_closed" && containsHTTP502DirectChain(facts.AdapterChain, "DIRECT") {
			directTerminals++
		}
	}
	if directTerminals != 1 {
		t.Fatal("expected one completed DIRECT transport", directTerminals)
	}
	if baseline.tcpConnects.Load() != 1 || spare.tcpConnects.Load() != 1 || requests.Load() != 1 || f.outer.Now() != selected {
		t.Fatalf("SOCKS attempts %d baseline and %d spare, HTTP requests %d, selector %q", baseline.tcpConnects.Load(), spare.tcpConnects.Load(), requests.Load(), f.outer.Now())
	}
}

func TestScopedMatchLargeGroupFindsLaterProxyAcrossConnections(t *testing.T) {
	drainScopedTCPQueueForTest()
	healthy := newScopedSOCKSFixture(t)
	refused, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refusedAddress := netip.MustParseAddrPort(refused.Addr().String())
	refused.Close()
	endpoints := make([]netip.AddrPort, 10)
	for i := range endpoints {
		endpoints[i] = refusedAddress
	}
	endpoints[8] = netip.MustParseAddrPort(healthy.listener.Addr().String())
	f := proxyMatchFixture(t, endpoints, "proxy-10")
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	issueProxyRuleGrant(t, f, 1, false, false)
	_, learner := scopedMigrationRefresh(t, f, planning, nil)
	for attempt := 1; attempt <= 6; attempt++ {
		body, m, reqErr := scopedTCPExchange(t, "scope.example")
		rows := DrainScopedEnhancementTCPOutcomes(64)
		if len(rows) == 0 || m.RouteScopedExecution == nil {
			t.Fatalf("connection %d has no scoped transport receipt (error %v)", attempt, reqErr)
		}
		window := rows[0].Facts().Query.CandidateWindow
		for _, row := range rows {
			if row.Facts().Query.CandidateWindow != window {
				t.Fatal("receipt escaped its actual candidate set")
			}
		}
		learned, err := learner.Ingest(t.Context(), rows)
		if err != nil || learned.Accepted != len(rows) {
			t.Fatalf("connection %d could not learn actual window %d: accepted=%d/%d, err=%v", attempt, window, learned.Accepted, len(rows), err)
		}
		if attempt < 5 {
			if reqErr == nil || len(body) != 0 || window != uint16(attempt) {
				t.Fatal("untried proxy group was not explored after failures", attempt, window, reqErr)
			}
		} else if reqErr != nil || !bytes.Equal(body, healthy.body) || window != 5 {
			t.Fatal("later available proxy was not selected and retained", attempt, window, len(body), reqErr)
		}
	}
	if healthy.httpRequests.Load() != 2 || f.outer.Now() != "proxy-10" {
		t.Fatal("late backup selection changed the manual baseline or repeated application data")
	}
}
