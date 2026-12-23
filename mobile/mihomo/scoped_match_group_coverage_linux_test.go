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

// The group default is usable. DIRECT accepts TCP but replies slowly to
// ClientHello. The last proxy is much faster than either. Its first useful
// comparison must not require sending any HTTPS request twice.
func TestScopedMatchGroupHandshakeCoverage(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) {
		drainScopedTCPQueueForTest()
		const host = "example.com"
		ip := netip.MustParseAddr("8.8.8.8")
		var served atomic.Int32
		var hellos [6]atomic.Int32
		leafID := func(addr string) int {
			src := netip.MustParseAddrPort(addr).Addr()
			if src == ip {
				return 0
			}
			if !src.Is4() || !src.IsLoopback() {
				return -1
			}
			n := int(src.As4()[3]) - 1
			if n < 1 || n >= len(hellos) {
				return -1
			}
			return n
		}
		s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if leafID(r.RemoteAddr) < 0 || r.Method != "GET" || r.Host != host || r.URL.Path != "/fixture" {
				w.WriteHeader(404)
				return
			}
			served.Add(1)
			fmt.Fprint(w, leafID(r.RemoteAddr))
		}))
		s.Listener.Close()
		l, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "443"))
		if err != nil {
			t.Fatal(err)
		}
		s.Listener = l
		delays := []time.Duration{590, 210, 295, 320, 352, 18}
		s.TLS = &tls.Config{GetConfigForClient: func(c *tls.ClientHelloInfo) (*tls.Config, error) {
			i := leafID(c.Conn.RemoteAddr().String())
			if i < 0 {
				return nil, fmt.Errorf("unexpected peer")
			}
			hellos[i].Add(1)
			time.Sleep(delays[i] * time.Millisecond)
			return nil, nil
		}}
		s.StartTLS()
		defer s.Close()
		saved := resolver.DefaultHosts
		resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
		defer func() { resolver.DefaultHosts = saved }()
		if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
			t.Fatal(err)
		}
		var ports []netip.AddrPort
		for i := range 5 {
			src := netip.AddrFrom4([4]byte{127, 0, 0, byte(i + 2)})
			port := shortRequestProxyPort(t, s.Listener.Addr().String(), fmt.Sprintf("proxy-%d", i+1), src.String(), 0)
			ports = append(ports, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port))
		}
		f := proxyMatchFixture(t, ports, "proxy-1")
		planning := scopedEnhancementDNSPlanning(t, f)
		scopedMigrationIngress(t)
		issueProxyRuleGrant(t, f, 1, true, true)
		_, learner := scopedMigrationRefresh(t, f, planning, nil)
		var firstFast int
		const visits = 10
		for i := 1; i <= visits; i++ {
			m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443, SrcPort: uint16(34000 + i)}
			client, ingress := net.Pipe()
			done := make(chan struct{})
			go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
			tr := s.Client().Transport.(*http.Transport).Clone()
			tr.DisableKeepAlives = true
			tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
			resp, err := (&http.Client{Transport: tr, Timeout: 4 * time.Second}).Get("https://" + host + "/fixture")
			if err != nil {
				client.Close()
				t.Fatal(err)
			}
			b, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			tr.CloseIdleConnections()
			client.Close()
			<-done
			if err != nil || len(b) != 1 || resp.TLS == nil || len(resp.TLS.VerifiedChains) == 0 || int(served.Load()) != i || m.RouteScopedExecution == nil || m.RouteOriginalAdapter != "Review" || f.outer.Now() != "proxy-1" {
				t.Fatal("authorization or request violated", i)
			}
			if b[0] == '5' && firstFast == 0 {
				firstFast = i
			}
			rows := DrainScopedEnhancementTCPOutcomes(64)
			if i <= 2 && (!m.RouteDirectRaced || b[0] != '1') {
				t.Fatalf("initial comparison %d lost the default or DIRECT", i)
			}
			scopedTransferIngestLiveOriginalRows(t, learner, rows)
		}
		if firstFast == 0 || firstFast > 8 || hellos[0].Load() > 4 || hellos[5].Load() == 0 || served.Load() != visits {
			t.Fatalf("fast member first used at %d, DIRECT handshakes %d, fast handshakes %d, HTTP requests %d", firstFast, hellos[0].Load(), hellos[5].Load(), served.Load())
		}
	})
}
