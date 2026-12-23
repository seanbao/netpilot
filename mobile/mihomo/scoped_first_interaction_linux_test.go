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
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// A new Core, profile, grant and transport on every visit. Distinct socket
// sources at the same origin identify the actual HTTP carrier. The dormant
// second proxy is also backed by a real socket to expose any accidental send.
func TestScopedFirstInteraction(t *testing.T) {
	inScopedDirectNamespaceFor(t, 2*time.Minute, func(t *testing.T) {
		for _, original := range []string{"Review", "DIRECT"} {
			for _, d := range [][2]int{{54, 20}, {185, 25}, {25, 185}, {3, 185}} {
				name := fmt.Sprintf("%s-%d-%d", original, d[0], d[1])
				t.Run(name, func(t *testing.T) {
					firstInteraction(t, original, d[0], d[1], false)
				})
			}
		}
	})
}

func TestScopedConcurrentFirstTLS(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { firstInteraction(t, "Review", 205, 5, true) })
}

func firstInteraction(t *testing.T, original string, primaryMS, otherMS int, burst bool) {
	t.Helper()
	drainScopedTCPQueueForTest()
	const host = "example.com"
	ip := netip.MustParseAddr("8.8.8.8") // Inside the isolated namespace only.
	var served, hellos, primaries, backups atomic.Int32
	startFollowers, allStarted := make(chan struct{}), make(chan struct{})
	before := map[string]int64{}
	tunnel.AppendSelectionReviewCounts(before)
	direct := original == "DIRECT"
	path := func(a netip.Addr) string {
		if a == ip {
			return "DIRECT"
		}
		if a == netip.MustParseAddr("127.0.0.2") || a == netip.MustParseAddr("127.0.0.3") {
			return "proxy"
		}
		return "unexpected"
	}
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || r.Host != host || r.URL.Path != "/page" {
			http.Error(w, "unexpected request", 400)
			return
		}
		fmt.Fprint(w, path(peer.Addr()))
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", net.JoinHostPort(ip.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	origin.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		hellos.Add(1)
		peer := hello.Conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()
		wait := otherMS
		if (peer == ip) == direct {
			wait = primaryMS
			if burst && primaries.Add(1) == 4 {
				close(allStarted)
			}
		} else if burst && backups.Add(1) == 1 {
			// Let each sibling reach its original dial before the leader
			// returns the single confirmed response. Do not publish learning.
			close(startFollowers)
			select {
			case <-allStarted:
			case <-time.After(time.Second):
			}
		}
		time.Sleep(time.Duration(wait) * time.Millisecond)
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
	us := shortRequestProxyPort(t, origin.Listener.Addr().String(), "US", "127.0.0.3", 0)
	hk := shortRequestProxyPort(t, origin.Listener.Addr().String(), "HK", "127.0.0.2", 0)
	f := shortRequestMatchFixture(t, original, hk, us)
	plan := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	if direct {
		issueShortBackupPermission(t, f, true)
	} else {
		issueProxyRuleGrant(t, f, 0, true, true)
	}
	_, learner := scopedMigrationRefresh(t, f, plan, nil)
	type result struct {
		body       string
		elapsed    time.Duration
		hedged, ok bool
	}
	results := make(chan result, 4)
	run := func(index int) {
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443, SrcPort: uint16(32100 + index)}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		tr := origin.Client().Transport.(*http.Transport).Clone()
		tr.DisableKeepAlives = true
		tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
		start := time.Now()
		resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Second}).Get("https://" + host + "/page")
		var body []byte
		if err == nil {
			body, err = io.ReadAll(resp.Body)
			resp.Body.Close()
		}
		elapsed := time.Since(start)
		tr.CloseIdleConnections()
		client.Close()
		<-done

		results <- result{string(body), elapsed, m.RoutePlanHedged, err == nil && resp.StatusCode == 200 && len(resp.TLS.VerifiedChains) > 0 && m.RouteScopedExecution != nil}
	}
	requests := 1
	go run(0)
	if burst {
		select {
		case <-startFollowers:
		case <-time.After(3 * time.Second):
			t.Fatal("first alternate did not participate")
		}
		requests = 4
		for i := 1; i < requests; i++ {
			go run(i)
		}
	}
	var got result
	for range requests {
		got = <-results
		if !got.ok || burst && (!got.hedged || got.body != "DIRECT") {
			t.Fatalf("unexpected interaction %+v", got)
		}
		t.Logf("completed exit=%s elapsed_us=%d", got.body, got.elapsed.Microseconds())
	}
	if served.Load() != int32(requests) {
		t.Fatal("business payload count", served.Load())
	}
	after := map[string]int64{}
	tunnel.AppendSelectionReviewCounts(after)
	for key, v := range before {
		after[key] -= v
	}
	if after["tcpHelloOpening"] != 1 || after["tcpHelloStandbyFailed"] != 0 || after["tcpHelloPrimaryFailed"] != 0 {
		t.Fatal("wrong handshake accounting", after)
	}
	if burst {
		if after["tcpHelloFollowup"] != 2 || after["tcpHelloStandbyValid"] != 4 || after["tcpHelloPrimaryCancelled"] != 4 {
			t.Fatal("expected two accelerated waits and four confirmed secondaries", after)
		}
		t.Logf("fast=%d followup=%d cancelled=%d extra_writes=%d extra_bytes=%d", after["tcpHelloOpening"], after["tcpHelloFollowup"], after["tcpHelloPrimaryCancelled"], after["tcpHelloOverlapWrites"], after["tcpHelloOverlapBytes"])
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	closes := 0
	for _, w := range rows {
		if f := w.Facts(); f.Kind == "transport_closed" {
			closes++
			if len(f.AdapterChain) == 0 || (f.AdapterChain[0] == "DIRECT") != (got.body == "DIRECT") {
				t.Fatalf("actual origin path %q disagrees with carrier %v", got.body, f.AdapterChain)
			}
		}
	}
	if r, err := learner.Ingest(t.Context(), rows); err != nil || r.Accepted == 0 || closes != requests {
		t.Fatal("missing completed, authenticated interaction", closes, r, err)
	}
	if burst {
		return
	}
	want := "proxy"
	if direct == (primaryMS < otherMS) {
		want = "DIRECT"
	}
	t.Logf("first-page original=%s primary_ms=%d other_ms=%d chosen=%s want=%s elapsed_us=%d hellos=%d hedged=%t", original, primaryMS, otherMS, got.body, want, got.elapsed.Microseconds(), hellos.Load(), got.hedged)
	if got.body != want || hellos.Load() > 2 || primaryMS > otherMS && !got.hedged {
		t.Errorf("first business request used %s, want %s", got.body, want)
	}
}
