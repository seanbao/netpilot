//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/sing-quic/hysteria2"
	"github.com/metacubex/sing/common/logger"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
	"github.com/metacubex/tls"
)

func quietQUICFixture(t *testing.T, address string, hk uint16, refuse bool) enhancementGrantNativeFixture {
	t.Helper()
	endpoint := newQuietQUICPeer(t, address, refuse)
	yaml := fmt.Sprintf(`mode: rule
proxies:
  - {name: HK, type: socks5, server: 127.0.0.1, port: %d}
  - {name: US, type: hysteria2, server: 127.0.0.1, port: %d, password: stream-test, sni: loopback.example, skip-cert-verify: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [US]}
  - {name: Review, type: select, proxies: [US, HK]}
rules:
  - MATCH,Review
`, hk, endpoint.Port())
	return newEnhancementGrantNativeFixtureWithYAMLStrategy(t, yaml, "RUNTIME_STRATEGY_BALANCED", map[string]string{"Inner": "US", "Review": "US"})
}

type quietQUICPeer struct {
	start   func(context.Context, net.Conn, M.Metadata) error
	address string
	refuse  bool
}

func (p quietQUICPeer) NewConnection(ctx context.Context, c net.Conn, m M.Metadata) error {
	defer c.Close()
	if p.start != nil {
		return p.start(ctx, c, m)
	}
	dst, err := (&net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 3)}}).DialContext(ctx, "tcp4", p.address)
	if err != nil {
		return err
	}
	defer dst.Close()
	if p.refuse {
		// dst is the loopback harness. It records each synthetic request and
		// releases the rejection after the same delay as the clean EOF case.
		go func() { _, _ = io.Copy(dst, c) }()
		_, _ = io.Copy(io.Discard, dst)
		return c.(interface{ HandshakeFailure(error) error }).HandshakeFailure(fmt.Errorf("refused by fixture"))
	}
	if sh, ok := c.(interface{ HandshakeSuccess() error }); ok {
		if err = sh.HandshakeSuccess(); err != nil {
			return err
		}
	}
	// The fixture always relays to its isolated origin. The request half
	// stays open until the peer sends FIN and STOP_SENDING(0).
	go func() { _, _ = io.Copy(dst, c) }()
	_, err = io.Copy(c, dst)
	return err
}

func (quietQUICPeer) NewPacketConnection(context.Context, N.PacketConn, M.Metadata) error {
	return net.ErrClosed
}

func newQuietQUICPeer(t *testing.T, address string, refuse bool) netip.AddrPort {
	t.Helper()
	return newQuietQUICService(t, quietQUICPeer{address: address, refuse: refuse})
}

func newQuietQUICService(t *testing.T, peer quietQUICPeer) netip.AddrPort {
	t.Helper()
	certServer := httptest.NewTLSServer(nil)
	cert := certServer.TLS.Certificates[0]
	certServer.Close()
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
	return udp.LocalAddr().(*net.UDPAddr).AddrPort()
}
