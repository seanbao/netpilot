//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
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

// Change only the native DNS witness between accepted visits to one
// endpoint. The HTTP body, peer and the real terminal must agree on the
// selected path; a failed comparison cannot buy a replay.
func TestScopedPlainEndpointOpening(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 32*time.Second, func(t *testing.T) {
				testPlainEndpointOpening(t, original)
			})
		})
	}
}

func plainOpeningLab(t *testing.T, original string, entered chan<- string, gate <-chan struct{}) (netip.Addr, *atomic.Int32, *appservice.RuntimeEnhancementTargetLearner) {
	return plainOpeningWithCost(t, original, entered, gate, nil)
}

func plainOpeningWithCost(t *testing.T, original string, entered chan<- string, gate <-chan struct{}, cost func(string, bool) time.Duration) (netip.Addr, *atomic.Int32, *appservice.RuntimeEnhancementTargetLearner) {
	drainScopedTCPQueueForTest()
	ip := netip.MustParseAddr("8.8.8.8")
	l, err := net.Listen("tcp4", "8.8.8.8:80")
	if err != nil {
		t.Fatal(err)
	}
	var count atomic.Int32
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		peer := netip.MustParseAddrPort(r.RemoteAddr).Addr()
		exit := map[string]string{ip.String(): "DIRECT", "127.0.0.3": "US"}[peer.String()]
		if entered != nil {
			select {
			case entered <- exit:
			default:
			}
		}
		if cost != nil {
			time.Sleep(cost(r.Host, (exit == "DIRECT") == (original == "DIRECT")))
		} else if (exit == "DIRECT") == (original == "DIRECT") {
			if gate == nil {
				time.Sleep(810 * time.Millisecond)
			} else {
				<-gate
			}
		} else {
			time.Sleep(30 * time.Millisecond)
		}
		w.Header().Set("Transfer-Encoding", "identity")
		fmt.Fprint(w, exit)
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	us := shortRequestProxyPort(t, l.Addr().String(), "US", "127.0.0.3", 0)

	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: US, type: socks5, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US]}
rules:
  - MATCH,%s
`, us, original)

	svc, err := appservice.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	f := retainedEnhancementGrantNativeFixture(t, yaml, "RUNTIME_STRATEGY_BALANCED", model.TunnelArtifactOwnerRuleResolutionUnavailable, svc, true, nil, fmt.Sprintf("rm1:%032x:%d", 49101, 1), map[string]string{"Review": "US", "Inner": "US"})
	plan := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	plan.Network.StableUnderlaySHA256 = "sha256:" + strings.Repeat("a", 64)
	if original == "DIRECT" {
		issueShortBackupPermission(t, f, true)
	} else {
		issueProxyRulePermissions(t, f, 0, false, true, true)
	}
	_, learner := scopedMigrationRefresh(t, f, plan, nil)
	return ip, &count, learner
}

func testPlainEndpointOpening(t *testing.T, original string) {
	ip, count, learner := plainOpeningLab(t, original, nil, nil)
	prior, oldDirect := resolver.DefaultHostMapper, resolver.DirectHostResolver
	t.Cleanup(func() { resolver.DefaultHostMapper, resolver.DirectHostResolver = prior, oldDirect })
	visit := func(host string) (string, string) {
		t.Helper()
		mapper := &backgroundTestDNS{scopedStaleHostMapper: scopedStaleHostMapper{host: host}, until: time.Now().Add(time.Minute).UnixMilli()}
		resolver.DefaultHostMapper = mapper
		resolver.DirectHostResolver = mapper
		n := count.Load()
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstIP: ip, DstPort: 80, SrcPort: 32345}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		_ = client.SetDeadline(time.Now().Add(4 * time.Second))
		begin := time.Now()
		if _, err := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", host); err != nil {
			t.Fatal(err)
		}
		res, err := http.ReadResponse(bufio.NewReader(client), nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		client.Close()
		<-done
		if err != nil || res.StatusCode != 200 || m.RouteScopedExecution == nil || m.RoutePlanHedged || count.Load() != n+1 {
			t.Fatal("unscoped or repeated response", err)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		basis := ""
		for _, w := range rows {
			x := w.Facts()
			if x.Kind != "transport_closed" {
				continue
			}
			if x.Query.Target.Identity.Value != host || x.Selection == nil || len(x.AdapterChain) == 0 || x.AdapterChain[0] != string(body) || basis != "" {
				t.Fatal("bad receipt", x.Query.Target.Identity.Value)
			}
			basis = x.Selection.RankBasis
			t.Logf("route original=%s host=%s exit=%s basis=%s elapsed=%dms dns=%s confidence=%s requested=%s address=%s origin=%s", original, host, body, basis, time.Since(begin).Milliseconds(), x.Query.Target.Source, x.Query.Target.Confidence, x.RequestedAddress, x.Query.SpeedDestination.OriginAddress, x.OriginAddress)
		}
		if basis == "" {
			t.Fatal("missing close")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		result, err := learner.IngestPending(ctx, rows)
		if err != nil || result.Accepted != len(rows) || result.Ignored != 0 {
			t.Fatal("failed ingestion", result, err)
		}
		time.Sleep(3 * time.Millisecond)
		return string(body), basis
	}
	base, preferred := "US", "DIRECT"
	if original == "DIRECT" {
		base, preferred = preferred, base
	}
	for _, host := range []string{"a.static.example.com", "b.static.example.com", "c.static.example.com"} {
		if via, _ := visit(host); via != base {
			t.Fatal("early prediction", host, via)
		}
		if via, _ := visit(host); via != preferred {
			t.Fatal("missing natural comparison", host, via)
		}
	}
	if via, why := visit("d.static.example.com"); via != preferred || why != "interaction_history_preferred" {
		t.Fatal("no mapped prediction", via, why)
	}
	if via, _ := visit("e.static.example.net"); via != base {
		t.Fatal("shared address crossed service boundary")
	}
	if via, _ := visit("f.static.example.com"); via != base {
		t.Fatal("one trial reused across parallel requests")
	}
}

// A burst can have several acknowledged tunnels before the first byte.
// Drain the native queue in that interval. Exactly one later natural
// request may use the comparison; none of the four gets replayed.
func TestScopedPlainFirstWave(t *testing.T) {
	for _, original := range []string{"Review", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 20*time.Second, func(t *testing.T) { testPlainFirstWave(t, original) })
		})
	}
}
func testPlainFirstWave(t *testing.T, original string) {
	entered := make(chan string, 5)
	gate := make(chan struct{})
	ip, count, learner := plainOpeningLab(t, original, entered, gate)
	defer func() {
		if gate != nil {
			close(gate)
		}
	}()
	prior := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = prior })
	const host = "same.example.com"
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
		t.Fatal(err)
	}
	type response struct {
		path string
		m    *C.Metadata
		err  error
	}
	replies := make(chan response, 4)
	visit := func() {
		data, m, err := scopedTCPExchangeWithTimeout(t, context.Background(), host, 80, ip, 5*time.Second)
		replies <- response{string(data), m, err}
	}
	slow, fast := "US", "DIRECT"
	if original == "DIRECT" {
		slow, fast = fast, slow
	}
	next := func() string {
		select {
		case v := <-entered:
			return v
		case <-time.After(time.Second):
			t.Fatal("request missing at origin")
			return ""
		}
	}
	for range 2 {
		go visit()
		if next() != slow {
			t.Fatal("changed an opening without evidence")
		}
	}
	limit := time.Now().Add(300 * time.Millisecond)
	rows := DrainScopedEnhancementTCPOutcomes(64)
	want := 2
	if original == "DIRECT" {
		want = 4
	}
	for len(rows) < want && time.Now().Before(limit) {
		time.Sleep(time.Millisecond)
		rows = append(rows, DrainScopedEnhancementTCPOutcomes(64)...)
	}
	if len(rows) != want {
		t.Fatalf("pending receipts=%d want %d", len(rows), want)
	}
	scopedTransferIngestLiveOriginalRows(t, learner, rows)
	time.Sleep(125 * time.Millisecond)
	go visit()
	go visit()
	a, b := next(), next()
	close(gate)
	gate = nil
	if !(a == slow && b == fast || a == fast && b == slow) {
		t.Errorf("follow-up paths %s %s", a, b)
	}
	for range 4 {
		r := <-replies
		if r.err != nil || r.m.RouteScopedExecution == nil || r.m.RoutePlanHedged ||
			(r.path != slow && r.path != fast) || (r.path == fast) != (r.m.RouteSelectionBasis == "exploration") {
			t.Fatal("unconfirmed opening or invalid route", r.path, r.err)
		}
	}
	if count.Load() != 4 {
		t.Fatal("request count changed", count.Load())
	}
}
