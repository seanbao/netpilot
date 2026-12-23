package outbound

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/metacubex/sing-quic/hysteria2"
	"github.com/metacubex/sing/common/buf"
	"github.com/metacubex/sing/common/logger"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
	"github.com/metacubex/tls"
)

func TestScopedTLSHelloRaceConcreteTransports(t *testing.T) {
	vision := func(b BasicOption) ProxyAdapter {
		public := [32]byte{9}
		v, err := NewVless(VlessOption{BasicOption: b, Name: "vision", Server: "127.0.0.1", Port: 443,
			UUID: "00000000-0000-0000-0000-000000000001", Flow: "xtls-rprx-vision", TLS: true,
			RealityOpts: RealityOptions{PublicKey: base64.RawURLEncoding.EncodeToString(public[:])}})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, tc := range []struct {
		name string
		leaf func(BasicOption) ProxyAdapter
	}{
		{"direct", func(b BasicOption) ProxyAdapter { return NewDirectWithOption(DirectOption{BasicOption: b}) }},
		{"http", func(b BasicOption) ProxyAdapter { return &Http{option: &HttpOption{BasicOption: b}} }},
		{"socks5", func(b BasicOption) ProxyAdapter { return &Socks5{option: &Socks5Option{BasicOption: b}} }},
		{"shadowsocks", func(b BasicOption) ProxyAdapter { return &ShadowSocks{option: &ShadowSocksOption{BasicOption: b}} }},
		{"shadowsocks_simple_obfs", func(b BasicOption) ProxyAdapter {
			return &ShadowSocks{option: &ShadowSocksOption{BasicOption: b, Plugin: "obfs"}}
		}},
		{"shadowsocksr", func(b BasicOption) ProxyAdapter { return &ShadowSocksR{option: &ShadowSocksROption{BasicOption: b}} }},
		{"trojan", func(b BasicOption) ProxyAdapter { return &Trojan{option: &TrojanOption{BasicOption: b}} }},
		{"vless_vision_reality", vision},
		{"vmess_ws", func(b BasicOption) ProxyAdapter { return &Vmess{option: &VmessOption{BasicOption: b, Network: "ws"}} }},
		{"hysteria2", func(b BasicOption) ProxyAdapter { return &Hysteria2{option: &Hysteria2Option{BasicOption: b}} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, b := range []BasicOption{{}, {TFO: true}, {DialerProxy: "chain"}, {DialerForAPI: &dialer.Dialer{}}} {
				adapter := &autoCloseProxyAdapter{ProxyAdapter: tc.leaf(b)}
				if got, want := adapter.SupportsScopedTLSHelloRace(), !b.TFO && b.DialerForAPI == nil && b.DialerProxy == ""; got != want {
					t.Fatalf("dial options %+v: got %v want %v", b, got, want)
				}
			}
		})
	}
	for _, leaf := range []ProxyAdapter{&AnyTLS{}, &Tuic{}, &SingMux{ProxyAdapter: NewDirect()},
		&Hysteria2{option: &Hysteria2Option{RealmOpts: Hysteria2RealmOption{Enable: true}}},
		&ShadowSocks{option: &ShadowSocksOption{Plugin: "v2ray-plugin"}},
		&Trojan{option: &TrojanOption{Network: "grpc"}}, &Vmess{option: &VmessOption{Network: "h2"}},
		&Vless{option: &VlessOption{Network: "xhttp"}},
		&Vless{option: &VlessOption{Network: "ws", WSOpts: WSOptions{Path: "/stream?ed=1024"}}},
		&Vmess{option: &VmessOption{Network: "ws", WSOpts: WSOptions{MaxEarlyData: 1024}}},
		&Vmess{option: &VmessOption{TLSMirrorOpts: TLSMirrorOptions{PrimaryKey: "enabled"}}},
	} {
		if (&autoCloseProxyAdapter{ProxyAdapter: leaf}).SupportsScopedTLSHelloRace() {
			t.Fatalf("unsafe leaf %T admitted", leaf)
		}
	}
}

type scopedHysteriaPeer struct{ streams chan M.Metadata }

func (p scopedHysteriaPeer) NewConnection(_ context.Context, c net.Conn, m M.Metadata) error {
	defer c.Close()
	p.streams <- m
	if m.Destination.Port == 8443 {
		_, err := io.Copy(io.Discard, c)
		return err
	}
	_, err := io.Copy(c, c)
	return err
}

func (p scopedHysteriaPeer) NewPacketConnection(_ context.Context, c N.PacketConn, m M.Metadata) error {
	// The test server owns its UDP associations until its context is canceled.
	// sing-quic's per-association Close callback captures the first packet,
	// which ReadPacket has already returned to the process-wide message pool.
	b := buf.NewPacket()
	destination, err := c.ReadPacket(b)
	if err != nil {
		b.Release()
		return err
	}
	p.streams <- m
	return c.WritePacket(b, destination)
}

func newLoopbackHysteria2(t *testing.T) (*Hysteria2, scopedHysteriaPeer) {
	t.Helper()
	certServer := httptest.NewTLSServer(nil)
	cert := certServer.TLS.Certificates[0]
	certServer.Close()
	peer := scopedHysteriaPeer{streams: make(chan M.Metadata, 8)}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	service, err := hysteria2.NewService[string](hysteria2.ServiceOptions{
		Context: ctx, Logger: logger.NOP(), Handler: peer, UDPTimeout: 10 * time.Second, UdpMTU: 1197,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: cert.Certificate, PrivateKey: cert.PrivateKey}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = udp.Close() })
	service.UpdateUsers([]string{"test"}, []string{"stream-test"})
	if err := service.Start(udp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	h, err := NewHysteria2(Hysteria2Option{Name: "test", Server: "127.0.0.1", Port: udp.LocalAddr().(*net.UDPAddr).Port, Password: "stream-test", SkipCertVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h, peer
}

func TestHysteria2DeadlineAndCloseAffectOnlyOneQUICStream(t *testing.T) {
	h, peer := newLoopbackHysteria2(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	open := func(port uint16) net.Conn {
		m := stageMetadata()
		m.DstPort = port
		c, err := h.DialContext(ctx, m)
		if err != nil {
			t.Fatal(err)
		}
		if err = c.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
			t.Fatal(err)
		}
		return c
	}
	healthy, blackhole := open(443), open(8443)
	defer healthy.Close()
	defer blackhole.Close()
	echo := func(value byte) {
		var b [1]byte
		if _, err := healthy.Write([]byte{value}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(healthy, b[:]); err != nil || b[0] != value {
			t.Fatal("sibling stream", b, err)
		}
	}
	echo('a')
	if _, err := blackhole.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	var source M.Socksaddr
	for i := 0; i < 2; i++ {
		select {
		case m := <-peer.streams:
			if i == 1 && source != m.Source {
				t.Fatal("test streams used different QUIC sessions")
			}
			source = m.Source
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	done := make(chan error, 1)
	go func() { var b [1]byte; _, err := blackhole.Read(b[:]); done <- err }()
	if err := blackhole.SetDeadline(time.Now()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		var timeout net.Error
		if !errors.As(err, &timeout) || !timeout.Timeout() {
			t.Fatal("expected stream timeout", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := blackhole.Close(); err != nil {
		t.Fatal(err)
	}
	echo('b')
}

func TestHysteria2CancelledAllocationDoesNotWaitForSharedAuthentication(t *testing.T) {
	h, err := NewHysteria2(Hysteria2Option{Server: "127.0.0.1", Port: 443})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	s, _, err := h.acquire(context.Background(), statistic.UnderlayGeneration())
	if err != nil {
		t.Fatal(err)
	}
	defer h.release(s, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if conn, err := h.DialContext(ctx, stageMetadata()); conn != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled waiter entered or disturbed the ongoing handshake", conn, err)
	}
}

func TestHysteria2UnderlaySwitchPreservesOnlyFreshTCPAndUDP(t *testing.T) {
	oldGeneration := statistic.AdvanceUnderlayGeneration()
	h, peer := newLoopbackHysteria2(t)
	proxy := NewAutoCloseProxyAdapter(h)
	defer proxy.Close()
	idle := proxy.(interface{ CloseIdleConnections() })
	retire := proxy.(interface{ RetireUnderlayBefore(uint64) })
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	nextSource := func() M.Socksaddr {
		t.Helper()
		select {
		case m := <-peer.streams:
			return m.Source
		case <-ctx.Done():
			t.Fatal("loopback server did not receive the data")
			return M.Socksaddr{}
		}
	}
	echo := func(c net.Conn) {
		t.Helper()
		var b [1]byte
		if _, err := c.Write([]byte{42}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(c, b[:]); err != nil || b[0] != 42 {
			t.Fatalf("TCP echo: %v %v", b, err)
		}
	}
	tcp := func() (net.Conn, M.Socksaddr) {
		t.Helper()
		c, err := proxy.DialContext(ctx, stageMetadata())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		_ = c.SetDeadline(deadline)
		echo(c)
		return c, nextSource()
	}
	addr := netip.MustParseAddr("192.0.2.1")
	target := net.UDPAddrFromAddrPort(netip.AddrPortFrom(addr, 443))
	udp := func() (net.PacketConn, M.Socksaddr) {
		t.Helper()
		c, err := proxy.ListenPacketContext(ctx, &C.Metadata{NetWork: C.UDP, DstIP: addr, DstPort: 443})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		_ = c.SetReadDeadline(deadline)
		if _, err := c.WriteTo([]byte{37}, target); err != nil {
			t.Fatal(err)
		}
		var b [1]byte
		if _, _, err := c.ReadFrom(b[:]); err != nil || b[0] != 37 {
			t.Fatalf("UDP echo: %v %v", b, err)
		}
		return c, nextSource()
	}
	oldTCP, before := tcp()
	idle.CloseIdleConnections()
	echo(oldTCP)
	oldUDP, same := udp()
	if same != before {
		t.Fatal("idle refresh lost the shared QUIC tunnel")
	}
	cutoff := statistic.AdvanceUnderlayGeneration()
	// UDP must create the new tunnel before the delayed worker runs.
	_, after := udp()
	if after == before {
		t.Fatal("new network reused the old QUIC tunnel")
	}
	if _, err := oldUDP.WriteTo([]byte{1}, target); err == nil {
		t.Fatal("old UDP association survived underlay retirement")
	}
	retire.RetireUnderlayBefore(cutoff)
	stale := stageMetadata()
	stale.UnderlayGeneration = oldGeneration
	if c, err := proxy.DialContext(ctx, stale); c != nil || !errors.Is(err, statistic.ErrUnderlayChanged) {
		t.Fatalf("late old request used fresh tunnel: %v", err)
	}
	freshTCP, reused := tcp()
	if after != reused {
		t.Fatal("delayed worker evicted the new UDP tunnel")
	}
	retire.RetireUnderlayBefore(cutoff)
	echo(freshTCP)
	retire.RetireUnderlayBefore(statistic.AdvanceUnderlayGeneration())
	if h.session != nil {
		t.Fatal("worker left old session alive with no new dial")
	}
	if err := proxy.Close(); err != nil {
		t.Fatal(err)
	}
	statistic.AdvanceUnderlayGeneration()
	if c, err := proxy.DialContext(ctx, stageMetadata()); c != nil || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("closed adapter reopened: %v", err)
	}
}

func TestHysteria2DetachedCloseCannotRetireRestartedTun(t *testing.T) {
	first := statistic.AdvanceUnderlayGeneration()
	h, _ := newLoopbackHysteria2(t)
	proxy := NewAutoCloseProxyAdapter(h)
	defer proxy.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dial := func() C.Conn {
		conn, err := proxy.DialContext(ctx, stageMetadata())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	dial()
	cutoff := statistic.AdvanceUnderlayGeneration()
	stop := proxy.(interface{ DetachUnderlay(uint64, uint64) func() })
	if stop.DetachUnderlay(cutoff, cutoff+1) != nil {
		t.Fatal("foreign TUN detached an earlier session")
	}
	release := stop.DetachUnderlay(first, cutoff)
	if release == nil || h.session != nil || stop.DetachUnderlay(first, cutoff) != nil {
		t.Fatal("stop must detach the matching session exactly once")
	}
	fresh := dial()
	release()
	if stop.DetachUnderlay(first, cutoff) != nil {
		t.Fatal("stale stop detached a fresh session")
	}
	_ = fresh.SetDeadline(time.Now().Add(time.Second))
	if _, err := fresh.Write([]byte{43}); err != nil {
		t.Fatal(err)
	}
	var response [1]byte
	if _, err := io.ReadFull(fresh, response[:]); err != nil || response[0] != 43 {
		t.Fatalf("fresh session lost after late old release: %v %v", response, err)
	}
}

type hysteriaWaitContext struct {
	context.Context
	waiting chan struct{}
}

func (c hysteriaWaitContext) Done() <-chan struct{} {
	close(c.waiting)
	return c.Context.Done()
}

func TestHysteria2UnderlaySwitchReleasesWaitersWithoutWaitingForOldAuthentication(t *testing.T) {
	h, _ := newLoopbackHysteria2(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	old, opening, err := h.acquire(ctx, statistic.UnderlayGeneration())
	if err != nil {
		t.Fatal(err)
	}
	waiter := hysteriaWaitContext{ctx, make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		_, err := h.DialContext(waiter, stageMetadata())
		done <- err
	}()
	select {
	case <-waiter.waiting:
	case <-ctx.Done():
		t.Fatal("second dial did not queue")
	}
	statistic.AdvanceUnderlayGeneration()
	fresh, err := h.DialContext(ctx, stageMetadata())
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if !errors.Is(opening.Err(), context.Canceled) {
		t.Fatal("old authentication was not cancelled")
	}
	if err := <-done; !errors.Is(err, statistic.ErrUnderlayChanged) {
		t.Fatalf("old waiter: %v", err)
	}
	current := h.session
	if err := h.release(old, nil); !errors.Is(err, statistic.ErrUnderlayChanged) || h.session != current {
		t.Fatalf("late old authentication disturbed replacement: %v", err)
	}
}
