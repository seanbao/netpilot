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

// A successful request alone does not prove convergence. The fast peer
// could still be paying the entire hedge delay on every new connection.
// Check which socket actually started, in both directions, with no replays.
func TestScopedShortHTTPSStopsRepeatingLostHeadStart(t *testing.T) {
	for _, first := range []string{"DIRECT", "proxy-1"} {
		t.Run(first, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) { testDelayedHTTPSWinner(t, first, false) })
		})
	}
	// The late actor participated but returned no ServerHello before
	// cancellation. The next short request must not go to it alone. After
	// the link reverses, the same actor should still be able to win.
	t.Run("contested", func(t *testing.T) {
		inScopedDirectNamespace(t, func(t *testing.T) { testDelayedHTTPSWinner(t, "proxy-1", true) })
	})
}

func testDelayedHTTPSWinner(t *testing.T, first string, contested bool) {
	drainScopedTCPQueueForTest()
	const host = "example.com"
	ip := netip.MustParseAddr("8.8.8.8") // isolated loopback only
	proxyIP := netip.MustParseAddr("127.0.0.2")
	peers := map[netip.Addr]string{ip: "DIRECT", proxyIP: "proxy-1"}
	var changed atomic.Bool
	var requests, oldHellos, comparisons atomic.Int32
	origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || peers[peer.Addr()] == "" || r.Host != host || r.URL.Path != "/fixture" {
			http.Error(w, "bad fixture", 400)
			return
		}
		requests.Add(1)
		fmt.Fprint(w, peers[peer.Addr()])
	}))
	origin.Listener.Close()
	var err error
	origin.Listener, err = net.Listen("tcp4", net.JoinHostPort(ip.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	origin.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		peer := hello.Conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr()
		if changed.Load() {
			if peers[peer] == first {
				oldHellos.Add(1)
				time.Sleep(590 * time.Millisecond)
			} else {
				time.Sleep(32 * time.Millisecond)
			}
		} else if contested {
			if peers[peer] == first {
				time.Sleep(290 * time.Millisecond)
			} else {
				comparisons.Add(1)
				time.Sleep(1100 * time.Millisecond)
			}
		} else if peers[peer] == first {
			time.Sleep(14 * time.Millisecond)
		} else {
			time.Sleep(170 * time.Millisecond)
		}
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
	port := shortRequestProxyPort(t, origin.Listener.Addr().String(), "proxy", proxyIP.String(), 0)
	f := proxyMatchFixture(t, []netip.AddrPort{netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)}, "proxy-1")
	plan := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	_, learner := installProxyMatchGrant(t, f, plan, true)
	const warm = 16
	var oldTail, renewed int
	for i := 0; i < warm+16; i++ {
		changed.Store(i >= warm)
		before := oldHellos.Load()
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443, SrcPort: uint16(32100 + i)}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		tr := origin.Client().Transport.(*http.Transport).Clone()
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
		if contested && i < warm && string(body) != first {
			t.Fatalf("request %d sent to losing competitor even though the incumbent was responsive, standby handshakes %d", i+1, comparisons.Load())
		}
		if i >= warm-5 && i < warm && string(body) == first {
			oldTail++
		}
		if i >= warm+10 && string(body) != first && oldHellos.Load() == before && !m.RoutePlanHedged {
			renewed++
		}
		if _, err := learner.Ingest(t.Context(), DrainScopedEnhancementTCPOutcomes(64)); err != nil {
			t.Fatal(err)
		}
	}
	if contested && comparisons.Load() < 3 {
		t.Fatal("not enough genuine competing handshakes", comparisons.Load())
	}
	if oldTail < 4 || oldHellos.Load() < 3 || renewed < 5 || f.outer.Now() != "proxy-1" {
		t.Fatalf("initial path %s, warm tail %d/5, stale starts %d, new path without repeated hedge %d/6", first, oldTail, oldHellos.Load(), renewed)
	}
}
