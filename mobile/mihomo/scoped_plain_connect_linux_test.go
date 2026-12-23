//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"context"
	"crypto/tls"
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

	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	M "github.com/metacubex/sing/common/metadata"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
)

type plainConnectDNS struct {
	*backgroundTestDNS
	lag   time.Duration
	calls atomic.Int32
}

func (d *plainConnectDNS) LookupIPv4(ctx context.Context, name string) ([]netip.Addr, error) {
	d.calls.Add(1)
	select {
	case <-time.After(d.lag):
		return d.backgroundTestDNS.LookupIPv4(ctx, name)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (d *plainConnectDNS) LookupIP(ctx context.Context, name string) ([]netip.Addr, error) {
	return d.LookupIPv4(ctx, name)
}

// Measure only transport readiness, not the server's response. The proxy
// completes a real connection before acknowledging CONNECT. A request
// observed on the discarded stream would increment the origin's count.
func TestScopedPlainVLESSOriginal(t *testing.T) {
	for _, mode := range []string{"challenger", "primary", "no-hedge", "cancel", "revoke"} {
		t.Run(mode, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 20*time.Second, func(t *testing.T) { plainConnectExchange(t, "Review", "vless", mode) })
		})
	}
}

func TestScopedPlainTCPConnect(t *testing.T) {
	t.Run("hysteria2/DIRECT/negative", func(t *testing.T) {
		inScopedDirectNamespaceFor(t, 20*time.Second, func(t *testing.T) { plainConnectExchange(t, "DIRECT", "hysteria2", "negative") })
	})
	t.Run("vless/DIRECT/lazy", func(t *testing.T) {
		inScopedDirectNamespaceFor(t, 20*time.Second, func(t *testing.T) { plainConnectExchange(t, "DIRECT", "vless", "lazy") })
	})
	for _, protocol := range []string{"http", "socks5", "hysteria2"} {
		for _, original := range []string{"Review", "DIRECT"} {
			for _, mode := range []string{"challenger", "primary", "no-hedge", "cancel", "revoke"} {
				t.Run(protocol+"/"+original+"/"+mode, func(t *testing.T) {
					t.Parallel()
					inScopedDirectNamespaceFor(t, 20*time.Second, func(t *testing.T) { plainConnectExchange(t, original, protocol, mode) })
				})
			}
		}
	}
}

func plainConnectExchange(t *testing.T, original, protocol, mode string) {
	const host = "small.example.com"
	drainScopedTCPQueueForTest()
	defer drainScopedTCPQueueForTest()
	ln, err := net.Listen("tcp4", "8.8.8.8:80")
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	var cert *tls.Config
	if protocol == "vless" && original == "Review" {
		temp := httptest.NewTLSServer(http.NotFoundHandler())
		cert = temp.TLS.Clone()
		temp.Close()
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Host != host || r.URL.Path != "/fixture" || r.Method != "POST" {
			http.Error(w, "wrong target", 400)
			return
		}
		data, _ := io.ReadAll(r.Body)
		if string(data) != "single" {
			http.Error(w, "request changed", 400)
			return
		}
		path := "DIRECT"
		if strings.HasPrefix(r.RemoteAddr, "127.0.0.3:") {
			path = "US"
		}
		fmt.Fprint(w, path)
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	proxy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d := &plainConnectDNS{backgroundTestDNS: &backgroundTestDNS{scopedStaleHostMapper: scopedStaleHostMapper{host: host}, until: time.Now().Add(time.Minute).UnixMilli()}}
	originalWait, otherWait := 340*time.Millisecond, 30*time.Millisecond
	abort := mode == "cancel" || mode == "revoke"
	if mode == "primary" {
		originalWait, otherWait = 50*time.Millisecond, 340*time.Millisecond
	}
	if abort {
		otherWait = originalWait
	}
	d.lag = otherWait
	relayWait := originalWait
	if original == "DIRECT" {
		d.lag, relayWait = relayWait, d.lag
	}
	relayStarted := make(chan struct{})
	relayDone := make(chan struct{})
	go func() {
		defer close(relayDone)
		client, err := proxy.Accept()
		if err != nil {
			return
		}
		defer client.Close()
		if mode == "lazy" || mode == "no-hedge" && original == "DIRECT" {
			t.Error("standby was dialed without a qualifying transport or permission")
			return
		}
		_ = client.SetDeadline(time.Now().Add(4 * time.Second))
		if cert != nil {
			close(relayStarted)
			time.Sleep(relayWait)
			channel := tls.Server(client, cert)
			if err := channel.Handshake(); err != nil {
				return
			}
			defer channel.Close()
			header := make([]byte, 23+len(host))
			if _, err := io.ReadFull(channel, header); err != nil {
				return
			}
			if header[0] != 0 || header[17] != 0 || header[18] != 1 || header[19] != 0 || header[20] != 80 || header[21] != 2 || int(header[22]) != len(host) || string(header[23:]) != host {
				t.Error("wrong VLESS destination")
				return
			}
			if abort || mode == "challenger" {
				t.Error("unselected VLESS received application data")
				return
			}
			dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP("127.0.0.3")}, Timeout: time.Second}
			target, err := dialer.Dial("tcp4", ln.Addr().String())
			if err != nil {
				return
			}
			defer target.Close()
			if _, err = channel.Write([]byte{0, 0}); err == nil {
				N.Relay(channel, target)
			}
			return
		}
		r := bufio.NewReader(client)
		var ack []byte
		if protocol == "http" {
			req, err := http.ReadRequest(r)
			if err != nil || req.Method != "CONNECT" || req.Host != host+":80" {
				return
			}
			ack = []byte("HTTP/1.1 200 Connection Established\r\n\r\n")
		} else {
			var header [5]byte
			if _, err = io.ReadFull(r, header[:2]); err != nil || header[0] != 5 {
				return
			}
			if _, err = io.CopyN(io.Discard, r, int64(header[1])); err != nil {
				return
			}
			if _, err = client.Write([]byte{5, 0}); err != nil {
				return
			}
			if _, err = io.ReadFull(r, header[:]); err != nil || header[1] != 1 || header[3] != 3 {
				return
			}
			address := make([]byte, int(header[4])+2)
			if _, err = io.ReadFull(r, address); err != nil || string(address) != host+"\x00\x50" {
				return
			}
			ack = []byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80}
		}
		close(relayStarted)
		time.Sleep(relayWait)
		dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP("127.0.0.3")}, Timeout: time.Second}
		target, err := dialer.Dial("tcp4", ln.Addr().String())
		if err != nil {
			return
		}
		defer target.Close()
		if _, err = client.Write(ack); err == nil {
			N.Relay(client, target)
		}
	}()
	t.Cleanup(func() { proxy.Close(); <-relayDone })
	relayPort := proxy.Addr().(*net.TCPAddr).Port
	if protocol == "hysteria2" {
		relayPort = int(newQuietQUICService(t, quietQUICPeer{start: func(ctx context.Context, c net.Conn, m M.Metadata) error {
			if mode == "no-hedge" && original == "DIRECT" {
				t.Error("unauthorized standby")
			}
			if m.Destination.Fqdn != host || m.Destination.Port != uint16(ln.Addr().(*net.TCPAddr).Port) {
				t.Error("wrong target")
				return net.ErrClosed
			}
			close(relayStarted)
			select {
			case <-time.After(relayWait):
			case <-ctx.Done():
				return ctx.Err()
			}
			if mode == "negative" {
				return c.(interface{ HandshakeFailure(error) error }).HandshakeFailure(fmt.Errorf("not accepted"))
			}
			dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP("127.0.0.3")}, Timeout: time.Second}
			target, err := dialer.DialContext(ctx, "tcp4", ln.Addr().String())
			if err != nil {
				return err
			}
			defer target.Close()
			_ = target.SetDeadline(time.Now().Add(3 * time.Second))
			if err = c.(interface{ HandshakeSuccess() error }).HandshakeSuccess(); err != nil {
				return err
			}
			N.Relay(c, target)
			return nil
		}}).Port())
	}
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: US, type: %s, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US]}
rules:
  - MATCH,%s
`, protocol, relayPort, original)
	if protocol == "hysteria2" {
		yaml = strings.Replace(yaml, "type: hysteria2,", "type: hysteria2, password: stream-test, sni: loopback.example, skip-cert-verify: true,", 1)
	}
	if cert != nil {
		yaml = strings.Replace(yaml, "type: vless,", "type: vless, uuid: 00000000-0000-0000-0000-000000000001, tls: true, servername: example.com, skip-cert-verify: true,", 1)
	}
	if mode == "lazy" {
		yaml = strings.Replace(yaml, "type: vless,", "type: vless, uuid: 00000000-0000-0000-0000-000000000001,", 1)
	}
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
		issueShortBackupPermission(t, f, mode != "no-hedge")
	} else {
		issueProxyRulePermissions(t, f, 0, false, true, mode != "no-hedge")
	}
	_, learner := scopedMigrationRefresh(t, f, plan, nil)
	previous, old := resolver.DefaultHostMapper, resolver.DirectHostResolver
	t.Cleanup(func() { resolver.DefaultHostMapper, resolver.DirectHostResolver = previous, old })
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/16"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	resolver.DefaultHostMapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
	resolver.DirectHostResolver = d
	meta := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstIP: pool.Lookup(host), DstPort: 80, SrcPort: 30307}
	client, ingress := net.Pipe()
	defer client.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	before, after := map[string]int64{}, map[string]int64{}
	tunnel.AppendSelectionReviewCounts(before)
	begin := time.Now()
	go func() { defer close(done); tunnel.Tunnel.HandleTCPConnContext(ctx, ingress, meta) }()
	_ = client.SetDeadline(begin.Add(4 * time.Second))
	_, err = fmt.Fprintf(client, "POST /fixture HTTP/1.1\r\nHost: %s\r\nConnection: close\r\nContent-Length: 6\r\n\r\nsingle", host)
	if err != nil {
		t.Fatal(err)
	}
	if abort {
		select {
		case <-relayStarted:
		case <-time.After(time.Second):
			t.Fatal("no proxy attempt")
		}
		if mode == "cancel" {
			cancel()
		} else {
			ClearScopedEnhancementExecution(f.catalog.Catalog.Source.OwnerEpoch)
		}
	}
	res, readErr := http.ReadResponse(bufio.NewReader(client), nil)
	var body []byte
	if res != nil {
		body, err = io.ReadAll(res.Body)
		res.Body.Close()
	}
	client.Close()
	<-done
	elapsed := time.Since(begin)
	tunnel.AppendSelectionReviewCounts(after)
	races := after["tcpPlainDialRaced"] - before["tcpPlainDialRaced"]
	proxy.Close()
	<-relayDone
	t.Logf("DIAL %s %s %s elapsed=%dms winner=%s sent=%d dns=%d basis=%s detail=%s skip=%s overlap=%t races=%d read=%v", protocol, original, mode, elapsed.Milliseconds(), body, requests.Load(), d.calls.Load(), meta.RouteSelectionBasis, meta.RouteSelectionDetail, meta.RouteTLSRaceSkip, meta.RoutePlanHedged, races, readErr)
	if abort {
		if readErr == nil || requests.Load() != 0 || races != 0 {
			t.Fatal("revoked request escaped")
		}
		return
	}
	if readErr != nil || err != nil || res.StatusCode != 200 || requests.Load() != 1 || meta.RouteScopedExecution == nil {
		t.Fatal("missing or repeated delivery", readErr, err)
	}
	want := "DIRECT"
	if (original == "DIRECT") == (mode == "challenger") {
		want = "US"
	}
	racing := mode != "no-hedge" && mode != "lazy" && !(cert != nil && mode == "primary")
	if cert != nil && mode == "challenger" && elapsed > 300*time.Millisecond {
		t.Fatalf("decision waited for stalled original %v", elapsed)
	}
	if string(body) != want || meta.RoutePlanHedged != racing || racing && (meta.RouteSelectionDetail != "tcp_connect_race" || races != 1 || meta.RouteSelectionBasis != "ranked" || meta.RouteTLSRaceSkip != "non_tls" || meta.RouteDirectRaced || meta.RouteServerHelloUS != 0) || !racing && (races != 0 || d.calls.Load() > 0 && original != "DIRECT" && mode == "no-hedge") {
		t.Fatal("wrong comparison", want)
	}
	directWins := after["tcpPlainDialDirectWon"] - before["tcpPlainDialDirectWon"]
	proxyWins := after["tcpPlainDialProxyWon"] - before["tcpPlainDialProxyWon"]
	if directWins+proxyWins != races || racing && (directWins == 1) != (want == "DIRECT") {
		t.Fatal("inconsistent winner counters")
	}
	rows := DrainScopedEnhancementTCPOutcomes(128)
	closed := 0
	for _, row := range rows {
		x := row.Facts()
		if x.Kind == "transport_closed" {
			closed++
			if x.Selection == nil || len(x.AdapterChain) == 0 || x.AdapterChain[0] != want || (x.Selection.ActualAttemptLane == "tcp_connect_race") != racing || x.Selection.SelectedCandidateIdentity != x.CandidateIdentity {
				t.Fatal("attribution mismatch", x.Selection)
			}
		}
	}
	if closed != 1 {
		t.Fatal("missing or duplicated terminal")
	}
	scopedTransferIngestLiveOriginalRows(t, learner, rows)
}
