package outbound

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/sing-quic/hysteria2"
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

func (scopedHysteriaPeer) NewPacketConnection(context.Context, N.PacketConn, M.Metadata) error {
	return errors.New("unexpected UDP stream")
}

func TestHysteria2DeadlineAndCloseAffectOnlyOneQUICStream(t *testing.T) {
	certServer := httptest.NewTLSServer(nil)
	cert := certServer.TLS.Certificates[0]
	certServer.Close()
	peer := scopedHysteriaPeer{streams: make(chan M.Metadata, 2)}
	service, err := hysteria2.NewService[string](hysteria2.ServiceOptions{Context: context.Background(), Logger: logger.NOP(), Handler: peer, UDPDisabled: true,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: cert.Certificate, PrivateKey: cert.PrivateKey}}}})
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	service.UpdateUsers([]string{"test"}, []string{"stream-test"})
	if err := service.Start(udp); err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	h, err := NewHysteria2(Hysteria2Option{Name: "test", Server: "127.0.0.1", Port: udp.LocalAddr().(*net.UDPAddr).Port, Password: "stream-test", SkipCertVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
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
	h := &Hysteria2{openStream: make(chan struct{}, 1)}
	h.openStream <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if conn, err := h.DialContext(ctx, stageMetadata()); conn != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled waiter entered or disturbed the ongoing handshake", conn, err)
	}
}
