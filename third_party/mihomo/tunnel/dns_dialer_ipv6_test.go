package tunnel_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/tunnel"
)

func TestDNSDialerIPv6LiteralWithIPv6Disabled(t *testing.T) {
	previous := resolver.DisableIPv6
	resolver.DisableIPv6 = true
	defer func() { resolver.DisableIPv6 = previous }()
	d := tunnel.NewDNSDialer(nil, nil, "")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	udp, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	udp.SetReadDeadline(deadline)
	tcp, err := net.ListenTCP("tcp6", &net.TCPAddr{IP: net.IPv6loopback})
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	tcp.SetDeadline(deadline)
	for _, upstream := range []struct{ network, addr string }{
		{"udp", udp.LocalAddr().String()}, {"tcp", tcp.Addr().String()},
	} {
		t.Run(upstream.network, func(t *testing.T) {
			if _, err := dialer.DialContext(ctx, upstream.network, upstream.addr); !errors.Is(err, resolver.ErrIPVersion) {
				t.Fatalf("ordinary dial with IPv6 disabled: %v", err)
			}
			conn, err := d.DialContext(ctx, upstream.network, upstream.addr)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := conn.Write([]byte{42}); err != nil {
				t.Fatal(err)
			}
			var buf [1]byte
			if upstream.network == "udp" {
				_, _, err = udp.ReadFromUDP(buf[:])
			} else {
				peer, acceptErr := tcp.Accept()
				if acceptErr != nil {
					t.Fatal(acceptErr)
				}
				defer peer.Close()
				peer.SetReadDeadline(deadline)
				_, err = io.ReadFull(peer, buf[:])
			}
			if err != nil || buf[0] != 42 {
				t.Fatalf("IPv6 upstream read %v, %v", buf, err)
			}
		})
	}
	pc, err := d.ListenPacket(ctx, "udp", udp.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if _, err := pc.WriteTo([]byte{53}, udp.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	var buf [1]byte
	if _, _, err := udp.ReadFromUDP(buf[:]); err != nil || buf[0] != 53 {
		t.Fatalf("IPv6 packet socket: %v, %v", buf, err)
	}
	// A DNS policy can select the DIRECT adapter, which performs its own TCP dial.
	routed, err := tunnel.NewDNSDialer(nil, outbound.NewDirect(), "").DialContext(ctx, "tcp", tcp.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	routed.Close()
}
