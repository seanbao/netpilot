//go:build linux && netpilot_datagram_lab

package mihomo

import (
	"net"
	"net/netip"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

type datagramIngressPacket struct {
	payload []byte
	local   net.Addr
	write   func([]byte, net.Addr) (int, error)
}

func (p *datagramIngressPacket) Data() []byte                                { return p.payload }
func (p *datagramIngressPacket) LocalAddr() net.Addr                         { return p.local }
func (p *datagramIngressPacket) Drop()                                       {}
func (p *datagramIngressPacket) WriteBack(b []byte, a net.Addr) (int, error) { return p.write(b, a) }

// Real client-facing socket standing in for a TUN packet delivery. The payload
// is copied once for ownership, sent once into native, and returned unchanged.
func datagramIngress(t *testing.T, host string, destination netip.AddrPort) net.PacketConn {
	t.Helper()
	front, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			b := make([]byte, 65536)
			n, client, err := front.ReadFrom(b)
			if err != nil {
				return
			}
			peer := client
			packet := &datagramIngressPacket{payload: b[:n], local: peer, write: func(reply []byte, _ net.Addr) (int, error) { return front.WriteTo(reply, peer) }}
			tunnel.Tunnel.HandleUDPPacket(packet, &C.Metadata{Type: C.INNER, NetWork: C.UDP, Host: host, DstIP: destination.Addr(), DstPort: destination.Port()})
		}
	}()
	t.Cleanup(func() { _ = front.Close(); <-done })
	return front
}
