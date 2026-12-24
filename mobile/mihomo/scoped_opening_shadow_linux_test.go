//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"io"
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

// Every new connection uses a real TLS origin, independent client and SOCKS
// proxy in a network namespace containing only loopback. A new publication with
// a similar environment but no matching strict proof must not inherit first choice.
func TestScopedOpeningShadow(t *testing.T) {
	for _, strict := range []bool{true, false} {
		for _, fault := range []string{"", "abort-", "recover-"} {
			t.Run(fmt.Sprintf("%sproof-%t", fault, strict), func(t *testing.T) {
				inScopedDirectNamespace(t, func(t *testing.T) { checkOpeningShadow(t, strict, fault) })
			})
		}
	}
}

func checkOpeningShadow(t *testing.T, strict bool, fault string) {
	drainScopedTCPQueueForTest()
	ip := netip.MustParseAddr("8.8.8.8")
	const host = "example.com"
	var served, hellos atomic.Int32
	path := func(remote net.Addr) string {
		if remote.(*net.TCPAddr).AddrPort().Addr().Unmap() == ip {
			return "DIRECT"
		}
		return "US"
	}
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || r.Host != host {
			http.Error(w, "unexpected request", 400)
			return
		}
		fmt.Fprint(w, path(net.TCPAddrFromAddrPort(peer)))
	}))
	origin.Listener.Close()
	ln, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	origin.Listener = ln
	origin.TLS = &tls.Config{GetConfigForClient: func(ch *tls.ClientHelloInfo) (*tls.Config, error) {
		hellos.Add(1)
		if path(ch.Conn.RemoteAddr()) == "DIRECT" {
			time.Sleep(20 * time.Millisecond)
		} else {
			time.Sleep(210 * time.Millisecond)
		}
		return nil, nil
	}}
	origin.StartTLS()
	t.Cleanup(origin.Close)
	us := shortRequestProxyPort(t, ln.Addr().String(), "US", "127.0.0.3", 0)
	hk := shortRequestProxyPort(t, ln.Addr().String(), "HK", "127.0.0.2", 0)
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: US, type: socks5, server: 127.0.0.1, port: %d}
  - {name: HK, type: socks5, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US, HK]}
rules:
  - MATCH,Review
`, us, hk)
	dir := t.TempDir()
	defaults := map[string]string{"Review": "US", "Inner": "US"}
	prior := resolver.DefaultHosts
	t.Cleanup(func() { resolver.DefaultHosts = prior })
	var profile *model.Profile
	var current enhancementGrantNativeFixture
	var learner *appservice.RuntimeEnhancementTargetLearner

	counts := func() map[string]int64 { c := map[string]int64{}; appservice.AppendLearningCounts(c); return c }
	saved := counts()
	launch := func(i int, proof string) {
		t.Helper()
		if profile != nil {
			ClearScopedEnhancementExecution(current.catalog.Catalog.Source.OwnerEpoch)
			ClearRouteAuthorityOwner(current.catalog.Catalog.Source.OwnerEpoch)
			if err := current.service.Close(); err != nil {
				t.Fatal(err)
			}
		}
		svc, err := appservice.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		current = retainedEnhancementGrantNativeFixture(t, yaml, "RUNTIME_STRATEGY_BALANCED", model.TunnelArtifactOwnerRuleResolutionUnavailable,
			svc, true, profile, fmt.Sprintf("rm1:%032x:%d", 49101+i, 1+i), defaults)
		plan := scopedEnhancementDNSPlanning(t, current)
		// Each reconnect gets a new Ready revision. Bind the same DNS configuration
		// to that revision so the real native capture fence follows it.
		network := &plan.Network
		if i > 0 {
			network.Generation += uint64(i)
			network.OpaqueID = fmt.Sprintf("dns-network-v1:%d:%d", network.AndroidNetworkGeneration, network.Generation)
			installMobileDNSSource(t, resolver.DNSObservationSource{
				OwnerEpoch: current.catalog.Catalog.Source.OwnerEpoch, ArtifactSHA256: current.catalog.Catalog.Source.ArtifactSHA256,
				AndroidNetworkGeneration: network.AndroidNetworkGeneration, NetworkGeneration: network.Generation,
				DNSEpoch: network.DNSEpoch, NetworkContextID: network.OpaqueID,
				DNSContextID: fmt.Sprintf("%s:dns:%d", network.OpaqueID, network.DNSEpoch),
			})
		}
		network.StableUnderlaySHA256 = "sha256:" + strings.Repeat(proof, 64)
		if !strict {
			network.StableUnderlaySHA256 = ""
		}
		generation, revision := int64(network.AndroidNetworkGeneration), int64(network.Generation)
		appservice.ObserveLearningEnvironment(generation, revision, network.StableUnderlaySHA256, "sha256:"+strings.Repeat("d", 64))
		if i > 0 {
			// A delayed invalidation for the previous revision must not erase the new hint.
			appservice.ObserveLearningEnvironment(generation, revision-1, "", "")
		}
		if profile == nil {
			scopedMigrationIngress(t)
			issueProxyRulePermissions(t, current, 0, false, true, true)
		}
		profile = current.profile
		resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
		if err = resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
			t.Fatal(err)
		}

		_, learner = scopedMigrationRefresh(t, current, plan, nil)
	}
	reject := fault != ""
	var visits int32
	visit := func(wantRace bool) {
		t.Helper()
		n := visits
		visits++
		before := hellos.Load()
		index := n
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443, SrcPort: uint16(32100 + index)}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		tr := origin.Client().Transport.(*http.Transport).Clone()
		tr.DisableKeepAlives = true
		tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }

		resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Second}).Get("https://" + host + "/page")

		var body []byte
		if err == nil {
			body, err = io.ReadAll(resp.Body)
			resp.Body.Close()
		}

		tr.CloseIdleConnections()
		client.Close()
		<-done

		if err != nil || resp.StatusCode != 200 || len(resp.TLS.VerifiedChains) == 0 {
			t.Fatal(err)
		}

		if m.RouteScopedExecution == nil || served.Load() != visits || string(body) != "DIRECT" || m.RoutePlanHedged != wantRace {
			t.Fatalf("visit=%d served=%d result=%s hedged=%t expected=%t", n+1, served.Load(), body, m.RoutePlanHedged, wantRace)
		}
		if !wantRace && hellos.Load()-before != 1 {
			t.Fatalf("serial visit %d sent %d ClientHellos", visits, hellos.Load()-before)
		}
		prev := counts()
		rows := DrainScopedEnhancementTCPOutcomes(64)
		result, err := learner.IngestPending(t.Context(), rows)
		if err != nil || result.Accepted != len(rows) || len(rows) == 0 {
			t.Fatal("unconfirmed rows", err, result)
		}
		if n < 3 || wantRace {
			// Only the test waits for the optional worker. No acknowledgment
			// or subsequent rank is allowed to depend on it in production.
			// Wait for the recovery bookkeeping as well as the SQL result:
			// the failure counter alone cannot prove that evidence is queued.
			want := "learningShadowWriteCommitted"
			if reject {
				want = "learningShadowWriteFailed"
			}
			until := time.Now().Add(2 * time.Second)
			for {
				c := counts()
				queued := c["learningShadowRecoveryQueued"] - saved["learningShadowRecoveryQueued"]
				recovered := c["learningShadowRecoveryCommitted"] - saved["learningShadowRecoveryCommitted"]
				if c[want] == prev[want]+1 && (!reject || queued > 0) && (fault != "recover-" || n != 1 || recovered == 1) {
					break
				}
				if time.Now().After(until) {
					t.Fatalf("visit=%d missing %s: busy=%d stale=%d failed=%d committed=%d queued=%d recovered=%d", visits, want,
						c["learningShadowWriteBusy"], c["learningShadowWriteStale"], c["learningShadowWriteFailed"], c["learningShadowWriteCommitted"], queued, recovered)
				}
				time.Sleep(time.Millisecond)
			}
		}
		t.Logf("visit=%d hedged=%t hellos=%d", n+1, m.RoutePlanHedged, hellos.Load()-before)
	}
	launch(0, "a")
	db, err := sql.Open("sqlite3", filepath.Join(dir, "netpilot-runtime-history.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if reject {
		if _, err := db.Exec("CREATE TRIGGER reject_shadow BEFORE INSERT ON core_opening_prior BEGIN SELECT RAISE(ABORT,'shadow-only injection'); END"); err != nil {
			t.Fatal(err)
		}
	}
	visit(true)
	firstClose := time.Now().UnixMilli()
	expected := 1
	if strict {
		expected = 2
	}
	// Both possible keys must preserve the original raced interval. The
	// subsequent serial stream may add a delivery, never a new race or
	// an executable paired preference.
	checkRows := func(want, deliveries int) {
		t.Helper()
		var paired, stored, valid int
		err := db.QueryRow(`SELECT (SELECT count(*) FROM core_interaction_prior),count(*),
			count(CASE WHEN races=1 AND deliveries=? AND last_race_ms<=? THEN 1 END)
			FROM core_opening_prior`, deliveries, firstClose).Scan(&paired, &stored, &valid)
		if err != nil || paired != 0 || stored != want || valid != want {
			t.Fatalf("deliveries=%d paired=%d stored=%d valid=%d want=%d err=%v", deliveries, paired, stored, valid, want, err)
		}
	}
	if reject {
		checkRows(0, 0)
		c := counts()
		if c["learningShadowRecoveryQueued"]-saved["learningShadowRecoveryQueued"] != 1 ||
			c["learningShadowWriteCommitted"] != saved["learningShadowWriteCommitted"] {
			t.Fatal("failed race must queue exactly one target, with no committed shadow batch")
		}
		if fault == "recover-" {
			if _, err := db.Exec("DROP TRIGGER reject_shadow"); err != nil {
				t.Fatal(err)
			}
			reject = false
		}
	}
	visit(false)
	if reject {
		checkRows(0, 0)
		c := counts()
		if c["learningTLSRaces"]-saved["learningTLSRaces"] != 1 || c["learningShortClosed"]-saved["learningShortClosed"] != 2 ||
			c["learningShadowWriteFailed"]-saved["learningShadowWriteFailed"] != 2 ||
			c["learningShadowRecoveryCommitted"] != saved["learningShadowRecoveryCommitted"] ||
			c["learningShadowWriteCommitted"] != saved["learningShadowWriteCommitted"] {
			t.Fatal("persistent shadow abort changed production settlement or published uncommitted evidence")
		}
		return
	}
	checkRows(expected, 2)
	if fault == "recover-" {
		c := counts()
		if c["learningShadowWriteFailed"]-saved["learningShadowWriteFailed"] != 1 ||
			c["learningShadowWriteCommitted"]-saved["learningShadowWriteCommitted"] != 1 ||
			c["learningShadowRecoveryCommitted"]-saved["learningShadowRecoveryCommitted"] != 1 {
			t.Fatal("serial delivery did not recover exactly one previously aborted target in one batch")
		}
	}
	visit(false)
	if c := counts(); c["learningShadowStored"] <= saved["learningShadowStored"] || c["learningShadowStrengthened"] <= saved["learningShadowStrengthened"] {
		t.Fatalf("no confirmed opening or natural reinforcement, stored=%d stronger=%d", c["learningShadowStored"], c["learningShadowStrengthened"])
	}
	totals := counts()
	want := map[string]int64{"learningTLSRaces": 1, "learningTLSRepeated": 0, "learningShortClosed": 3}
	if fault == "recover-" {
		want["learningShadowRecoveryQueued"] = 1
		want["learningShadowRecoveryCommitted"] = 1
		want["learningShadowWriteCommitted"] = 2
		want["learningShadowWriteFailed"] = 1
	}
	if strict {
		want["learningShortTargets"] = 1
		want["learningShortOneSided"] = 3
		want["learningShortEligible"] = 3
	} else {
		want["learningShortNoProof"] = 3
	}
	for k, n := range want {
		if delta := totals[k] - saved[k]; delta != n {
			t.Errorf("%s=%d want %d", k, delta, n)
		}
	}
	checkRows(expected, 3)
	launch(1, "b")
	checkRows(expected, 3)
	visit(true)
	c := counts()
	if c["learningShadowSimilar"] <= saved["learningShadowSimilar"] || c["learningShadowMatched"] <= saved["learningShadowMatched"] || c["learningShadowDisagree"] <= saved["learningShadowDisagree"] {
		t.Fatalf("shadow did not forecast and observe the approved physical winner: similar=%d matched=%d disagree=%d", c["learningShadowSimilar"], c["learningShadowMatched"], c["learningShadowDisagree"])
	}
	if c["learningShadowDisagreeClosed"] <= saved["learningShadowDisagreeClosed"] || c["learningShadowDisagreeMatched"] <= saved["learningShadowDisagreeMatched"] ||
		(c["learningShadowReviewQueued"] > saved["learningShadowReviewQueued"]) != strict || c["learningShadowReviewShadow"] != saved["learningShadowReviewShadow"] {
		t.Fatal("same race used as independent evidence, or missing disagreement")
	}
	if strict {
		launch(2, "a")
		visit(false)
		if counts()["learningShadowExact"] <= saved["learningShadowExact"] {
			t.Fatal("lost strict history")
		}
	}
}
