//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
)

func TestScopedFirstPlainRequestAfterRestart(t *testing.T) {
	for _, tc := range []struct {
		name, original               string
		withGroup, delayedComparison bool
	}{
		{"Review", "Review", false, false},
		{"DIRECT", "DIRECT", false, false},
		{"rule-and-group", "Review", true, false},
		{"proxy-recovered-with-jitter", "Review", false, true},
		{"direct-recovered-with-jitter", "DIRECT", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) {
				testFirstPlainRequestAfterRestart(t, tc.original, tc.withGroup, tc.delayedComparison)
			})
		})
	}
}

// Actual SOCKS and direct TCP, no probe or handshake permission, one server.
// Close the database and replace all native handles before each first visit.
func testFirstPlainRequestAfterRestart(t *testing.T, original string, withGroup, delayedComparison bool) {
	drainScopedTCPQueueForTest()
	ip := netip.MustParseAddr("8.8.8.8")
	const host = "one.example.com"
	ln, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "80"))
	if err != nil {
		t.Fatal(err)
	}
	var served atomic.Int32
	var reversed, delayed atomic.Bool
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || r.Host != host || r.URL.Path != "/fixture" {
			http.Error(w, "bad request", 400)
			return
		}
		served.Add(1)
		leaf := map[string]string{ip.String(): "DIRECT", "127.0.0.2": "HK", "127.0.0.3": "US"}[peer.Addr().String()]
		if reversed.Load() && (original == "DIRECT") != (leaf == "DIRECT") {
			time.Sleep(360 * time.Millisecond)
		} else if reversed.Load() && delayedComparison && delayed.CompareAndSwap(false, true) {
			// The first trial still wins by over 100 ms, but no longer by
			// a factor of two. It cannot decide the result on its own.
			time.Sleep(210 * time.Millisecond)
		} else if !reversed.Load() && (original == "DIRECT") == (leaf == "DIRECT") {
			time.Sleep(240 * time.Millisecond)
		} else if leaf == "HK" {
			time.Sleep(300 * time.Millisecond)
		} else {
			time.Sleep(32 * time.Millisecond)
		}
		w.Header().Set("Transfer-Encoding", "identity")
		fmt.Fprint(w, leaf)
	})}
	go server.Serve(ln)
	t.Cleanup(func() { _ = server.Close() })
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
  - MATCH,%s
`, us, hk, original)
	dir := t.TempDir()
	defaults := map[string]string{"Review": "US", "Inner": "US"}
	prior := resolver.DefaultHosts
	t.Cleanup(func() { resolver.DefaultHosts = prior })
	var profile *model.Profile
	var current enhancementGrantNativeFixture
	var learner *appservice.RuntimeEnhancementTargetLearner
	checkPairs := func(expected int) {
		t.Helper()
		db, err := sql.Open("sqlite3", filepath.Join(dir, "netpilot-runtime-history.sqlite3"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var n int
		if err = db.QueryRow("SELECT count(*) FROM core_interaction_prior").Scan(&n); err != nil || n != expected {
			t.Fatalf("qualified pairs, rows=%d want=%d error=%v", n, expected, err)
		}
	}
	launch := func(i int, proof string, expected int) {
		t.Helper()
		if profile != nil {
			ClearScopedEnhancementExecution(current.catalog.Catalog.Source.OwnerEpoch)
			ClearRouteAuthorityOwner(current.catalog.Catalog.Source.OwnerEpoch)
			if err := current.service.Close(); err != nil {
				t.Fatal(err)
			}
			checkPairs(expected)
		}
		svc, err := appservice.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		current = retainedEnhancementGrantNativeFixture(t, yaml, "RUNTIME_STRATEGY_BALANCED", model.TunnelArtifactOwnerRuleResolutionUnavailable,
			svc, true, profile, fmt.Sprintf("rm1:%032x:%d", 49101+i, 1+i), defaults)
		plan := scopedEnhancementDNSPlanning(t, current)
		plan.Network.StableUnderlaySHA256 = "sha256:" + strings.Repeat(proof, 64)
		if profile == nil {
			scopedMigrationIngress(t)
			if original == "DIRECT" {
				issueShortBackupPermission(t, current, false)
			} else {
				issueProxyRulePermissions(t, current, 0, false, true, false)
				if withGroup {
					issueProxyGroupGrant(t, current)
				}
			}
		}
		profile = current.profile
		resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
		if err = resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
			t.Fatal(err)
		}
		var installed *ScopedEnhancementExecutionCollection
		installed, learner = scopedMigrationRefresh(t, current, plan, nil)
		if withGroup && installed.Len() != 2 {
			t.Fatal("reopening lost one of the two permissions", i)
		}
	}
	visit := func() (string, string) {
		t.Helper()
		n := served.Load()
		body, m, err := scopedTCPExchangeDestination(t, host, 80, ip)
		if err != nil || m.RouteScopedExecution == nil || m.RoutePlanHedged || served.Load() != n+1 {
			t.Fatal("expected one ordinary exchange", err, served.Load()-n)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		basis := ""
		for _, w := range rows {
			if w.Lease().Binding().Scope.Kind != "rule" {
				t.Fatal("learned outside the MATCH grant")
			}
			f := w.Facts()
			if f.Kind != "transport_closed" {
				continue
			}
			if basis != "" || f.Selection == nil || len(f.AdapterChain) == 0 || f.AdapterChain[0] != string(body) {
				t.Fatal("expected one terminal with actual carrier", string(body))
			}
			basis = f.Selection.RankBasis
			t.Logf("original=%s visit=%d exit=%s basis=%s total_ms=%d", original, n+1, body, basis, f.ObservedAtUnixMS-f.StartedAtUnixMS)
		}
		if basis == "" {
			t.Fatal("missing terminal")
		}
		// Preserve the actual producer's order and settle the drained batch
		// together, as the mobile controller does. Do not turn each observed
		// phase of one visit into a separate synchronous SQLite transaction.
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		start := time.Now()
		result, err := learner.IngestPending(ctx, rows)
		if err != nil || result.Accepted != len(rows) || result.Ignored != 0 {
			t.Fatal("original batch was not fully acknowledged", len(rows), result, time.Since(start), err)
		}
		t.Logf("rows=%d settle_us=%d", len(rows), time.Since(start).Microseconds())
		return string(body), basis
	}
	launch(0, "a", 0)
	initial, preferred := "US", "DIRECT"
	if original == "DIRECT" {
		initial, preferred = preferred, initial
	}
	for i := range 16 {
		got, basis := visit()
		if i == 0 && (got != initial || basis != "original_rule_preferred") {
			t.Fatal("unknown destination bypassed original", got, basis)
		}
		if i == 5 && original == "Review" && (got != preferred || basis != "short_connection_exploration") {
			t.Errorf("unused third comparison after two clean prompt alternate replies: %s %s", got, basis)
		}
	}
	launch(1, "a", 1)
	if got, basis := visit(); got != preferred || basis != "interaction_history_preferred" {
		t.Errorf("same link did not resume the measured short interaction: %s %s", got, basis)
	}
	launch(2, "b", 1)
	if got, basis := visit(); got != initial || basis != "original_rule_preferred" {
		t.Errorf("other link inherited history: %s %s", got, basis)
	}
	// Return to the original link, but make the former winner slower than
	// even the previous loser's fastest response. One new receipt must
	// withdraw the old lead without granting the other route a win.
	reversed.Store(true)
	launch(3, "a", 1)
	if got, basis := visit(); got != preferred || basis != "interaction_history_preferred" {
		t.Fatalf("lost the previous link's independent comparison: %s %s", got, basis)
	}
	checkPairs(0)
	// An otherwise healthy path cannot keep a slower incumbent forever
	// just because the original has no current-session timing samples.
	comparisons := 0
	for i := 1; i <= 10; i++ {
		got, basis := visit()
		if i <= 2 && (basis == "short_connection_exploration" || got != preferred) {
			t.Error("a single outlier or a sibling stole the next comparison", i, got, basis)
		}
		if basis == "short_connection_exploration" {
			if got != initial {
				t.Error("unexpected comparison", got)
			}
			comparisons++
		}
		if i >= 8 && (got != initial || basis != "highest_weighted_score") {
			t.Errorf("live convergence did not survive reversal, n=%d, got %s %s", i, got, basis)
		}
	}
	if comparisons != 3 {
		t.Fatalf("expected three ordinary, independent, paid visits, got %d", comparisons)
	}
	launch(4, "a", 1)
	if got, basis := visit(); got != initial || basis != "interaction_history_preferred" {
		t.Fatal("fresh reverse comparison did not replace withdrawn preference", got, basis)
	}
}
