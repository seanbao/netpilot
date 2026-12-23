//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"crypto/tls"
	"errors"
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

// The direct TCP dial succeeds, but the peer closes after receiving just
// the initial handshake. Only an authorized relay reaches the HTTPS service.
// Check the exact request at the origin, including when racing is disabled.
func TestScopedDirectHelloRefusalFindsBackup(t *testing.T) {
	for _, mode := range []string{"serial", "reset", "race"} {
		t.Run(mode, func(t *testing.T) {
			inScopedDirectNamespace(t, func(t *testing.T) {
				drainScopedTCPQueueForTest()
				const host = "example.com"
				ip := netip.MustParseAddr("8.8.8.8")
				var direct, received atomic.Int32
				site := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					received.Add(1)
					if r.Host != host || r.Method != "GET" || r.URL.Path != "/fixture" {
						http.Error(w, "bad request", 400)
						return
					}
					peer, err := netip.ParseAddrPort(r.RemoteAddr)
					if err != nil || !peer.Addr().IsLoopback() {
						http.Error(w, "unexpected peer", 403)
						return
					}
					io.WriteString(w, "one reply")
				}))
				site.Listener.Close()
				var err error
				site.Listener, err = net.Listen("tcp4", net.JoinHostPort(ip.String(), "443"))
				if err != nil {
					t.Fatal(err)
				}
				site.TLS = &tls.Config{GetConfigForClient: func(c *tls.ClientHelloInfo) (*tls.Config, error) {
					if c.Conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr() == ip {
						direct.Add(1)
						if mode == "reset" {
							_ = c.Conn.(*net.TCPConn).SetLinger(0)
						}
						_ = c.Conn.Close()
						return nil, errors.New("deliberate close before reply")
					}
					return nil, nil
				}}
				site.StartTLS()
				t.Cleanup(site.Close)
				saved := resolver.DefaultHosts
				resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
				t.Cleanup(func() { resolver.DefaultHosts = saved })
				if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
					t.Fatal(err)
				}
				us := shortRequestProxyPort(t, site.Listener.Addr().String(), "US", "127.0.0.3", 0)
				hk := shortRequestProxyPort(t, site.Listener.Addr().String(), "HK", "127.0.0.2", 0)
				f := shortRequestMatchFixture(t, "DIRECT", hk, us)
				planning := scopedEnhancementDNSPlanning(t, f)
				scopedMigrationIngress(t)
				hedge := mode == "race"
				issueShortBackupPermission(t, f, hedge)
				_, learner := scopedMigrationRefresh(t, f, planning, nil)
				for n := 1; n <= 6; n++ {
					m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443}
					client, ingress := net.Pipe()
					done := make(chan struct{})
					go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
					tr := site.Client().Transport.(*http.Transport).Clone()
					tr.DisableKeepAlives = true
					tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
					before := received.Load()
					at := time.Now()
					resp, err := (&http.Client{Transport: tr, Timeout: 4 * time.Second}).Get("https://" + host + "/fixture")
					var body []byte
					if err == nil {
						body, err = io.ReadAll(resp.Body)
						resp.Body.Close()
					}
					tr.CloseIdleConnections()
					client.Close()
					<-done
					rows := DrainScopedEnhancementTCPOutcomes(64)
					if m.RouteScopedExecution == nil || m.RouteOriginalAdapter != "DIRECT" || f.outer.Now() != "US" {
						t.Fatal("unscoped request, original rule or selector changed")
					}
					for _, row := range rows {
						x := row.Facts()
						if x.Kind == "transport_closed" {
							t.Logf("visit=%d chain=%v lane=%s basis=%s sent=%d recv=%d failed=%t elapsed=%v", n, x.AdapterChain, x.Selection.ActualAttemptLane, x.Selection.RankBasis, x.UploadBytes, x.DownloadBytes, x.CloseFailed, time.Since(at))
						}
					}
					scopedTransferIngestLiveOriginalRows(t, learner, rows)
					if n == 1 && !hedge {
						if err == nil || received.Load() != before || direct.Load() != 1 {
							t.Fatal("unexpected serial replay or response")
						}
						continue
					}
					if err != nil || string(body) != "one reply" || resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 || received.Load() != before+1 {
						t.Fatalf("visit %d: err=%v, delivered=%d direct_hellos=%d", n, err, received.Load()-before, direct.Load())
					}
				}
			})
		})
	}
}
