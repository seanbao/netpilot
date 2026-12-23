package mihomo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	mdns "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	D "github.com/miekg/dns"
)

type underlayTestTun struct{ generation int }

func (*underlayTestTun) Close() error { return nil }

func setUnderlayTestTun(t *testing.T, generation int) {
	t.Helper()
	state.mu.Lock()
	previous, previousUnderlay := state.tun, state.underlay
	state.underlay = &underlaySession{first: statistic.AdvanceUnderlayGeneration()}
	state.tun = &underlayTestTun{generation: generation}
	state.mu.Unlock()
	t.Cleanup(func() {
		state.mu.Lock()
		state.tun, state.underlay = previous, previousUnderlay
		state.mu.Unlock()
	})
}

func trackUnderlayTestTCP(t *testing.T, manager *statistic.Manager, conn net.Conn) statistic.Tracker {
	t.Helper()
	tracker := statistic.NewTCPTracker(outbound.NewConn(conn, outbound.NewDirect()), manager, &C.Metadata{UnderlayGeneration: statistic.UnderlayGeneration()}, nil, 0, 0, false)
	t.Cleanup(func() {
		if manager.Get(tracker.ID()) != nil {
			_ = tracker.Close()
		}
	})
	return tracker
}

func TestUnderlayCutoffClosesOnlyPreCutoverTCPAndUDP(t *testing.T) {
	checkUnderlayCutoff(t, CaptureUnderlayConnectionCutoff)
}

func checkUnderlayCutoff(t *testing.T, capture func() *UnderlayConnectionCutoff) {
	t.Helper()
	setUnderlayTestTun(t, 1)
	manager := &statistic.Manager{}
	oldTCP, oldPeer := net.Pipe()
	defer oldPeer.Close()
	staleTCP := trackUnderlayTestTCP(t, manager, oldTCP)
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	staleUDP := statistic.NewUDPTracker(outbound.NewPacketConn(udp, outbound.NewDirect()), manager, &C.Metadata{UnderlayGeneration: statistic.UnderlayGeneration()}, nil, 0, 0, false)
	cutoff := capture()

	newTCP, newPeer := net.Pipe()
	defer newPeer.Close()
	fresh := trackUnderlayTestTCP(t, manager, newTCP)
	count, err := cutoff.closeStaleConnections(manager, time.Second)
	if err != nil || count != 2 {
		t.Fatalf("close pre-cutover trackers: count=%d, error=%v", count, err)
	}
	if manager.Get(staleTCP.ID()) != nil || manager.Get(staleUDP.ID()) != nil || manager.Get(fresh.ID()) != fresh {
		t.Fatal("recovery did not preserve the post-cutover tracker")
	}
	_ = oldPeer.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err := oldPeer.Write([]byte{1}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("stale TCP transport survived the close: %v", err)
	}
	if _, err := udp.WriteTo([]byte{1}, udp.LocalAddr()); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("stale UDP transport survived the close: %v", err)
	}
}

type wakeDNSClient struct {
	generation atomic.Int32
	queries    atomic.Int32
}

func (c *wakeDNSClient) Address() string  { return "wake.test" }
func (c *wakeDNSClient) ResetConnection() { c.generation.Add(1) }
func (c *wakeDNSClient) ExchangeContext(_ context.Context, q *D.Msg) (*D.Msg, error) {
	c.queries.Add(1)
	reply := new(D.Msg).SetReply(q)
	reply.Answer = []D.RR{&D.A{
		Hdr: D.RR_Header{Name: q.Question[0].Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 600},
		A:   net.IPv4(192, 0, 2, byte(c.generation.Load()+1)),
	}}
	return reply, nil
}

type wakeHTTPPool struct {
	http.RoundTripper
	closed int
}

func (p *wakeHTTPPool) CloseIdleConnections() { p.closed++ }

type wakeProxy struct {
	C.Proxy
	resets int
}

func (p *wakeProxy) ResetConnections() { p.resets++ }

func TestWakeRecoveryFlushesDNSAndIdlePoolsBeforeClosingPreWakeTrackers(t *testing.T) {
	configured, system, pool, proxy := &wakeDNSClient{}, &wakeDNSClient{}, &wakeHTTPPool{}, &wakeProxy{}
	oldResolver, oldSystem, oldHTTP := resolver.DefaultResolver, resolver.SystemResolver, http.DefaultTransport
	oldProxies, oldProviders := tunnel.Proxies(), tunnel.Providers()
	resolver.DefaultResolver = mdns.NewResolverFromClient(configured)
	resolver.SystemResolver = mdns.NewResolverFromClient(system)
	http.DefaultTransport = pool
	tunnel.UpdateProxies(map[string]C.Proxy{"fixture": proxy}, nil)
	defer func() {
		resolver.DefaultResolver, resolver.SystemResolver, http.DefaultTransport = oldResolver, oldSystem, oldHTTP
		tunnel.UpdateProxies(oldProxies, oldProviders)
	}()
	checkAnswers := func(want string, queries int32) {
		t.Helper()
		for _, r := range []resolver.Resolver{resolver.DefaultResolver, resolver.SystemResolver} {
			ips, err := r.LookupIPv4(t.Context(), "wake.test")
			if err != nil || len(ips) != 1 || ips[0].String() != want {
				t.Fatalf("wanted %s from resolver, got %v, %v", want, ips, err)
			}
		}
		if configured.queries.Load() != queries || system.queries.Load() != queries {
			t.Fatalf("expected %d upstream exchanges per resolver", queries)
		}
	}
	checkAnswers("192.0.2.1", 1)
	checkAnswers("192.0.2.1", 1)
	setUnderlayTestTun(t, 1)
	manager := statistic.DefaultManager
	old, peer := net.Pipe()
	defer peer.Close()
	stale := trackUnderlayTestTCP(t, manager, old)
	// A busy config/transport operation must not delay wake acceptance.
	operations.Lock()
	accepted := make(chan *UnderlayConnectionCutoff, 1)
	go func() { accepted <- CaptureUnderlayConnectionCutoff() }()
	var cutoff *UnderlayConnectionCutoff
	select {
	case cutoff = <-accepted:
		operations.Unlock()
	case <-time.After(time.Second):
		operations.Unlock()
		t.Fatal("wake acceptance waited on worker operations")
	}
	conn, postWakePeer := net.Pipe()
	defer postWakePeer.Close()
	fresh := trackUnderlayTestTCP(t, manager, conn)
	if pool.closed != 0 || proxy.resets != 0 {
		t.Fatal("wake acceptance performed pool I/O")
	}
	for range 2 {
		n, err := cutoff.FlushPoolsAndCloseStale()
		if err != nil || n != 1 || manager.Get(stale.ID()) != nil || manager.Get(fresh.ID()) != fresh {
			t.Fatalf("wake cutoff closed the wrong trackers: count=%d err=%v", n, err)
		}
	}
	checkAnswers("192.0.2.2", 2)
	if pool.closed != 1 || proxy.resets != 1 {
		t.Fatalf("HTTP pool closes = %d, proxy resets = %d", pool.closed, proxy.resets)
	}
}

func TestWakeResetsIdleProductionTrustTunnelPoolAndPreservesPostWakeStream(t *testing.T) {
	if err := Init(t.TempDir(), t.TempDir(), testPlatform{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Shutdown() })
	// Return the physical HTTP/2 connection identity on every CONNECT stream.
	type connIDKey struct{}
	var next atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{r.Context().Value(connIDKey{}).(byte)})
		w.(http.Flusher).Flush()
		if r.Host == "stream.test:443" {
			var b [1]byte
			if _, err := io.ReadFull(r.Body, b[:]); err == nil {
				w.Write(b[:])
			}
		}
	}))
	server.Config.ConnContext = func(ctx context.Context, _ net.Conn) context.Context {
		return context.WithValue(ctx, connIDKey{}, byte(next.Add(1)))
	}
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	address := server.Listener.Addr().(*net.TCPAddr)
	out, err := adapter.ParseProxy(map[string]any{
		"name": "wake", "type": "trusttunnel", "server": address.IP.String(), "port": address.Port,
		"skip-cert-verify": true, "max-connections": 2, "min-streams": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	previous, providers := tunnel.Proxies(), tunnel.Providers()
	tunnel.UpdateProxies(map[string]C.Proxy{"wake": out}, nil)
	defer tunnel.UpdateProxies(previous, providers)
	setUnderlayTestTun(t, 1)
	open := func(host string) (net.Conn, byte) {
		t.Helper()
		c, err := out.DialContext(t.Context(), &C.Metadata{Host: host, DstPort: 443})
		if err != nil {
			t.Fatal(err)
		}
		var id [1]byte
		if _, err := io.ReadFull(c, id[:]); err != nil {
			c.Close()
			t.Fatal(err)
		}
		return c, id[0]
	}
	short := func() byte {
		t.Helper()
		c, id := open("short.test")
		defer c.Close()
		if _, err := io.Copy(io.Discard, c); err != nil {
			t.Fatal(err)
		}
		return id
	}
	before, _ := open("stream.test")
	oldIdle := short()
	if short() != oldIdle {
		before.Close()
		t.Fatal("the adapter did not reuse its idle pool connection")
	}
	before.Close()
	cutoff := CaptureUnderlayConnectionCutoff()
	fresh, _ := open("stream.test")
	defer fresh.Close()
	if _, err := cutoff.FlushPoolsAndCloseStale(); err != nil {
		t.Fatal(err)
	}
	if short() == oldIdle {
		t.Fatal("wake reused the idle pre-wake HTTP/2 session")
	}
	var echo [1]byte
	if _, err := fresh.Write([]byte{42}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(fresh, echo[:]); err != nil || echo[0] != 42 {
		t.Fatalf("post-wake TrustTunnel stream lost: %v %v", echo, err)
	}
}

func TestWakeRetiredAndStoppedSessionsCannotAdvanceGeneration(t *testing.T) {
	setUnderlayTestTun(t, 1)
	cutoff := CaptureUnderlayConnectionCutoff()
	previous := CaptureUnderlayRecoverySession()
	setUnderlayTestTun(t, 2)
	before := statistic.UnderlayGeneration()
	if _, err := cutoff.FlushPoolsAndCloseStale(); !errors.Is(err, errUnderlayRetired) {
		t.Fatalf("retired wake cutoff accepted: %v", err)
	}
	if previous.PrepareWakeRecoveryCutoff() != nil {
		t.Fatal("retired broadcast recovered replacement TUN")
	}
	state.mu.Lock()
	state.tun = nil
	state.mu.Unlock()
	if PrepareWakeRecoveryCutoff() != nil || statistic.UnderlayGeneration() != before {
		t.Fatal("stopped or retired session advanced the generation")
	}
}

func TestUnderlayCutoffCannotActOnAReplacementTun(t *testing.T) {
	setUnderlayTestTun(t, 1)
	cutoff := CaptureUnderlayConnectionCutoff()
	setUnderlayTestTun(t, 2)
	manager := &statistic.Manager{}
	client, peer := net.Pipe()
	defer peer.Close()
	tracker := trackUnderlayTestTCP(t, manager, client)

	if _, err := cutoff.closeStaleConnections(manager, time.Second); !errors.Is(err, errUnderlayRetired) {
		t.Fatalf("retired TUN cutoff was accepted: %v", err)
	}
	if manager.Get(tracker.ID()) != tracker {
		t.Fatal("a retired cutoff removed a replacement TUN tracker")
	}
}

func TestUnderlayCloseDeadlineKeepsSlowTrackerCloseSingleFlight(t *testing.T) {
	setUnderlayTestTun(t, 1)
	manager := &statistic.Manager{}
	client, peer := net.Pipe()
	defer peer.Close()
	gated := &gatedSelectorClose{Conn: client, entered: make(chan struct{}), release: make(chan struct{})}
	trackUnderlayTestTCP(t, manager, gated)
	cutoff := CaptureUnderlayConnectionCutoff()
	done := make(chan error, 1)
	go func() {
		_, err := cutoff.closeStaleConnections(manager, 250*time.Millisecond)
		done <- err
	}()
	defer func() {
		select {
		case <-gated.release:
		default:
			close(gated.release)
		}
	}()
	select {
	case <-gated.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("tracker close did not start")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("slow tracker returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("slow tracker close prevented the caller deadline")
	}
	// A second cutover on this TUN must close other sockets while the first Close is blocked.
	other, otherPeer := net.Pipe()
	defer otherPeer.Close()
	trackUnderlayTestTCP(t, manager, other)
	next := CaptureUnderlayConnectionCutoff()
	if _, err := next.closeStaleConnections(manager, 20*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("overlapping cutoff lost the pending close: %v", err)
	}
	_ = otherPeer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := otherPeer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("unrelated stale socket was starved: %v", err)
	}
	close(gated.release)
	if n, err := cutoff.closeStaleConnections(manager, time.Second); err != nil || n != 1 {
		t.Fatalf("first cutoff retry: %d, %v", n, err)
	}
	if n, err := next.closeStaleConnections(manager, time.Second); err != nil || n != 2 {
		t.Fatalf("second cutoff retry: %d, %v", n, err)
	}
}

type underlayHandshake struct {
	peer    net.Conn
	release chan struct{}
}
type underlayHandshakeProxy struct {
	C.Proxy
	handshakes chan underlayHandshake
}

func (p *underlayHandshakeProxy) DialContext(ctx context.Context, _ *C.Metadata) (C.Conn, error) {
	c, peer := net.Pipe()
	h := underlayHandshake{peer: peer, release: make(chan struct{})}
	select {
	case p.handshakes <- h:
	case <-ctx.Done():
		peer.Close()
		c.Close()
		return nil, ctx.Err()
	}
	select {
	case <-h.release:
		return outbound.NewConn(c, p), nil
	case <-ctx.Done():
		c.Close()
		peer.Close()
		return nil, ctx.Err()
	}
}

func TestUnderlayTunnelDialFinishingAcrossCutover(t *testing.T) {
	if err := Init(t.TempDir(), t.TempDir(), testPlatform{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Shutdown() })
	port, err := AvailablePort()
	if err != nil {
		t.Fatal(err)
	}
	if err := LoadConfig(fmt.Sprintf("external-controller: 127.0.0.1:%d\nsecret: test-underlay-controller-secret\nmixed-port: 0\nproxies:\n  - {name: handshake, type: direct}\nrules:\n  - MATCH,handshake\n", port)); err != nil {
		t.Fatal(err)
	}
	setUnderlayTestTun(t, 1)
	proxies := maps.Clone(tunnel.Proxies())
	barrier := &underlayHandshakeProxy{Proxy: proxies["handshake"], handshakes: make(chan underlayHandshake)}
	proxies["handshake"] = barrier
	tunnel.UpdateProxies(proxies, tunnel.Providers())
	tunnel.OnRunning()
	open := func() (net.Conn, underlayHandshake, <-chan struct{}) {
		t.Helper()
		client, ingress := net.Pipe()
		t.Cleanup(func() { client.Close() })
		done := make(chan struct{})
		go func() {
			defer close(done)
			tunnel.Tunnel.HandleTCPConn(ingress, &C.Metadata{Type: C.TUN, NetWork: C.TCP, SrcIP: netip.MustParseAddr("172.19.0.1"), SrcPort: 35111, DstIP: netip.MustParseAddr("192.0.2.11"), DstPort: 443})
		}()
		select {
		case h := <-barrier.handshakes:
			t.Cleanup(func() { h.peer.Close() })
			_ = h.peer.SetDeadline(time.Now().Add(3 * time.Second))
			return client, h, done
		case <-time.After(5 * time.Second):
			t.Fatal("outbound dial did not start")
			return nil, underlayHandshake{}, nil
		}
	}
	stale, h, stopped := open()
	cutoff := CaptureUnderlayConnectionCutoff()
	if n, err := cutoff.CloseStaleConnections(); n != 0 || err != nil {
		t.Fatalf("pending dial appeared as an established tracker: %d %v", n, err)
	}
	close(h.release)
	var buf [1]byte
	if _, err := h.peer.Read(buf[:]); !errors.Is(err, io.EOF) {
		t.Fatalf("late old dial survived tracker publication: %v", err)
	}
	stale.Close()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("stale flow did not retire")
	}

	fresh, next, finished := open()
	close(next.release)
	if _, err := fresh.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(next.peer, buf[:]); err != nil || buf[0] != 'a' {
		t.Fatalf("new underlay failed to relay: %v", err)
	}
	fresh.Close()
	next.peer.Close()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("fresh flow did not finish")
	}
}

type wakeSharedSession struct {
	outbound.ProxyAdapter
	cutoffs []uint64
}

type tunStopPool struct {
	outbound.ProxyAdapter
	ranges  [][2]uint64
	release chan struct{}
	closed  chan struct{}
}

func (p *tunStopPool) DetachUnderlay(first, cutoff uint64) func() {
	p.ranges = append(p.ranges, [2]uint64{first, cutoff})
	return func() { <-p.release; close(p.closed) }
}

func TestUnderlayStopOnlyDetachesOutgoingTun(t *testing.T) {
	setUnderlayTestTun(t, 1)
	first := statistic.UnderlayGeneration()
	statistic.AdvanceUnderlayGeneration()
	p := &tunStopPool{ProxyAdapter: outbound.NewDirect(), release: make(chan struct{}), closed: make(chan struct{})}
	wrapped := adapter.NewProxy(outbound.NewAutoCloseProxyAdapter(p))
	defer wrapped.Close()
	prev, providers := tunnel.Proxies(), tunnel.Providers()
	tunnel.UpdateProxies(map[string]C.Proxy{"shared": wrapped, "alias": wrapped}, nil)
	defer tunnel.UpdateProxies(prev, providers)
	done := make(chan struct{})
	go func() { StopTun(); StopTun(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		close(p.release)
		<-done
		t.Fatal("blocked transport close stalled the lifecycle")
	}
	close(p.release)
	if len(p.ranges) != 1 || p.ranges[0] != ([2]uint64{first, statistic.UnderlayGeneration()}) {
		t.Fatalf("unexpected stop scope %v", p.ranges)
	}
	select {
	case <-p.closed:
	case <-time.After(time.Second):
		t.Fatal("detached transport not closed")
	}
}

func (s *wakeSharedSession) RetireUnderlayBefore(generation uint64) {
	s.cutoffs = append(s.cutoffs, generation)
}

func TestUnderlayIdleWakePreservesActiveTransportAndGeneration(t *testing.T) {
	setUnderlayTestTun(t, 1)
	shared := &wakeSharedSession{ProxyAdapter: outbound.NewDirect()}
	wrapped := adapter.NewProxy(outbound.NewAutoCloseProxyAdapter(shared))
	defer wrapped.Close()
	previousProxies, providers := tunnel.Proxies(), tunnel.Providers()
	tunnel.UpdateProxies(map[string]C.Proxy{"shared": wrapped}, nil)
	defer tunnel.UpdateProxies(previousProxies, providers)
	owner := CaptureUnderlayRecoverySession()
	manager := statistic.DefaultManager
	conn, peer := net.Pipe()
	defer peer.Close()
	tracker := trackUnderlayTestTCP(t, manager, conn)
	pool := &wakeHTTPPool{}
	previous := http.DefaultTransport
	http.DefaultTransport = pool
	defer func() { http.DefaultTransport = previous }()
	generation := statistic.UnderlayGeneration()
	if err := owner.RefreshIdlePools(); err != nil {
		t.Fatal(err)
	}
	if pool.closed != 1 || len(shared.cutoffs) != 0 || manager.Get(tracker.ID()) != tracker || statistic.UnderlayGeneration() != generation {
		t.Fatal("idle wake changed an established transport or its generation")
	}
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	_ = peer.SetDeadline(time.Now().Add(time.Second))
	go func() { _, _ = peer.Write([]byte("ssh")) }()
	var buf [3]byte
	if _, err := io.ReadFull(conn, buf[:]); err != nil || string(buf[:]) != "ssh" {
		t.Fatalf("established stream did not carry data after wake: %q %v", buf, err)
	}
	// A subsequent real cutover retires only the previous generation.
	cutoff := CaptureUnderlayConnectionCutoff()
	newConn, newPeer := net.Pipe()
	defer newPeer.Close()
	fresh := trackUnderlayTestTCP(t, manager, newConn)
	if n, err := cutoff.FlushPoolsAndCloseStale(); n != 1 || err != nil || manager.Get(fresh.ID()) != fresh {
		t.Fatalf("real underlay change: closed=%d err=%v", n, err)
	}
	if len(shared.cutoffs) != 1 || shared.cutoffs[0] != cutoff.generation {
		t.Fatalf("expected one proxy cutoff at %d, got %v", cutoff.generation, shared.cutoffs)
	}
	setUnderlayTestTun(t, 2)
	if err := owner.RefreshIdlePools(); !errors.Is(err, errUnderlayRetired) || pool.closed != 2 {
		t.Fatalf("retired wake refreshed replacement pools: closes=%d err=%v", pool.closed, err)
	}
}
