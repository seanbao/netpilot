package mihomo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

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
	checkUnderlayCutoff(t, PrepareWakeRecoveryCutoff)
	checkAnswers("192.0.2.2", 2)
	if pool.closed != 1 || proxy.resets != 1 {
		t.Fatalf("HTTP pool closes = %d, proxy resets = %d", pool.closed, proxy.resets)
	}
}

func TestWakeRetiredAndStoppedSessionsCannotAdvanceGeneration(t *testing.T) {
	setUnderlayTestTun(t, 1)
	previous := CaptureUnderlayRecoverySession()
	setUnderlayTestTun(t, 2)
	before := statistic.UnderlayGeneration()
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
