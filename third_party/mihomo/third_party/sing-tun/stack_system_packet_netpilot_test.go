package tun

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/sing-tun/internal/gtcpip/checksum"
	"github.com/metacubex/sing-tun/internal/gtcpip/header"
	"github.com/metacubex/sing/common/buf"
	"github.com/metacubex/sing/common/logger"
	M "github.com/metacubex/sing/common/metadata"
	N "github.com/metacubex/sing/common/network"
)

func netpilotTCPPacket(src, dst netip.AddrPort) []byte {
	const payload = "payload"
	const size = header.TCPMinimumSize + len(payload)
	var packet []byte
	if src.Addr().Is4() {
		packet = make([]byte, header.IPv4MinimumSize+size)
		ip := header.IPv4(packet)
		ip.Encode(&header.IPv4Fields{TotalLength: uint16(len(packet)), TTL: 47, Protocol: uint8(header.TCPProtocolNumber)})
		ip.SetSourceAddr(src.Addr())
		ip.SetDestinationAddr(dst.Addr())
		ip.SetChecksum(^ip.CalculateChecksum())
	} else {
		packet = make([]byte, header.IPv6MinimumSize+size)
		ip := header.IPv6(packet)
		ip[0] = 6 << 4
		ip.SetPayloadLength(uint16(size))
		ip.SetHopLimit(47)
		ip.SetNextHeader(uint8(header.TCPProtocolNumber))
		ip.SetSourceAddr(src.Addr())
		ip.SetDestinationAddr(dst.Addr())
	}
	tcp := header.TCP(packet[len(packet)-size:])
	tcp.Encode(&header.TCPFields{SrcPort: src.Port(), DstPort: dst.Port(), SeqNum: 70001, DataOffset: header.TCPMinimumSize, Flags: header.TCPFlagAck})
	copy(tcp.Payload(), payload)
	tcp.SetChecksum(^checksum.Checksum(tcp, header.PseudoHeaderChecksum(header.TCPProtocolNumber, src.Addr().AsSlice(), dst.Addr().AsSlice(), uint16(size))))
	return packet
}

func netpilotPacketStack(t *testing.T) *System {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ip4 := netip.MustParseAddr("192.0.2.1")
	ip6 := netip.MustParseAddr("2001:db8:100::1")
	return &System{
		ctx: ctx, logger: logger.NOP(), tcpNat: NewNat(ctx, time.Hour),
		inet4Address: ip4, inet4NextAddress: ip4.Next(), tcpPort: 34567,
		inet6Address: ip6, inet6NextAddress: ip6.Next(), tcpPort6: 34568,
	}
}

func TestNetpilotTCPNatIPv4AndIPv6RoundTrip(t *testing.T) {
	s := netpilotPacketStack(t)
	for _, family := range []struct {
		name, src, dst  string
		forwarder, next netip.Addr
		port            uint16
	}{
		{"IPv4", "192.0.2.1:12345", "198.51.100.5:443", s.inet4Address, s.inet4NextAddress, s.tcpPort},
		{"IPv6", "[2001:db8:100::1]:12345", "[2001:db8:200::5]:443", s.inet6Address, s.inet6NextAddress, s.tcpPort6},
	} {
		t.Run(family.name, func(t *testing.T) {
			src, dst := netip.MustParseAddrPort(family.src), netip.MustParseAddrPort(family.dst)
			p := netpilotTCPPacket(src, dst)
			if !s.processPacket(p) {
				t.Fatal("valid packet dropped")
			}
			port := s.tcpNat.Lookup(src, dst)
			client := netip.AddrPortFrom(family.next, port)
			listener := netip.AddrPortFrom(family.forwarder, family.port)
			if port == 0 || !bytes.Equal(p, netpilotTCPPacket(client, listener)) {
				t.Fatal("forward translation changed data, checksum or endpoints")
			}
			back := netpilotTCPPacket(listener, client)
			if !s.processPacket(back) || !bytes.Equal(back, netpilotTCPPacket(dst, src)) {
				t.Fatal("reverse translation changed data, checksum or endpoints")
			}
			for _, other := range []netip.AddrPort{netip.AddrPortFrom(family.next.Next(), port), netip.AddrPortFrom(family.next, 0)} {
				p = netpilotTCPPacket(listener, other)
				if s.processPacket(p) || !bytes.Equal(p, netpilotTCPPacket(listener, other)) {
					t.Fatal("wrong reverse peer or port was translated")
				}
			}
			if s.tcpNat.accept(port, !family.next.Is6()) != nil {
				t.Fatal("cross-family accept")
			}
			// Only the NAT capacity test exercises the full port space. Check
			// the packet-level refusal without allocating either space again.
			oldCount := s.tcpNat.count
			s.tcpNat.count = 1<<16 - firstTCPNatPort
			other := netip.AddrPortFrom(dst.Addr(), 8443)
			p = netpilotTCPPacket(src, other)
			if s.processPacket(p) || !bytes.Equal(p, netpilotTCPPacket(src, other)) {
				t.Fatal("exhausted mapping rewrote the packet")
			}
			if !s.processPacket(netpilotTCPPacket(src, dst)) {
				t.Fatal("exhausted mapping lost an established connection")
			}
			s.tcpNat.count = oldCount
		})
	}
	v4Port := s.tcpNat.Lookup(netip.MustParseAddrPort("192.0.2.1:12345"), netip.MustParseAddrPort("198.51.100.5:443"))
	v6Port := s.tcpNat.Lookup(netip.MustParseAddrPort("[2001:db8:100::1]:12345"), netip.MustParseAddrPort("[2001:db8:200::5]:443"))
	if s.processPacket(netpilotTCPPacket(netip.AddrPortFrom(s.inet4Address, s.tcpPort), netip.AddrPortFrom(s.inet4NextAddress, v6Port))) ||
		s.processPacket(netpilotTCPPacket(netip.AddrPortFrom(s.inet6Address, s.tcpPort6), netip.AddrPortFrom(s.inet6NextAddress, v4Port))) {
		t.Fatal("cross-family response translated")
	}
}

type netpilotBatchAdapter struct {
	LinuxTUN
	read    []byte
	written [][]byte
}

func (a *netpilotBatchAdapter) BatchRead(buffers [][]byte, offset int, readN []int) (int, error) {
	if a.read == nil {
		return 0, net.ErrClosed
	}
	readN[0] = copy(buffers[0][offset:], a.read)
	a.read = nil
	return 1, nil
}
func (a *netpilotBatchAdapter) BatchWrite(buffers [][]byte, offset int) (int, error) {
	for _, record := range buffers {
		if len(record) < offset {
			a.written = append(a.written, nil)
			continue
		}
		a.written = append(a.written, bytes.Clone(record[offset:]))
	}
	return len(buffers), nil
}
func TestNetpilotTCPNatFirstBatchContainsOnlyRealPackets(t *testing.T) {
	s := netpilotPacketStack(t)
	s.mtu, s.frontHeadroom = 1500, 32
	adapter := &netpilotBatchAdapter{read: netpilotTCPPacket(netip.MustParseAddrPort("192.0.2.1:12345"), netip.MustParseAddrPort("198.51.100.5:443"))}
	s.batchLoopLinux(adapter, 16)
	want := netpilotTCPPacket(netip.AddrPortFrom(s.inet4NextAddress, 10000), netip.AddrPortFrom(s.inet4Address, s.tcpPort))
	if len(adapter.written) != 1 || !bytes.Equal(want, adapter.written[0]) {
		t.Fatalf("first batch contained %d records or malformed data", len(adapter.written))
	}
}

type netpilotUDPReply struct {
	Tun
	Handler
	writer N.PacketWriter
	write  func([]byte) (int, error)
}

func (r *netpilotUDPReply) NewPacket(_ context.Context, _ netip.AddrPort, b *buf.Buffer, _ M.Metadata, init func(N.PacketConn) N.PacketWriter) {
	r.writer = init(nil)
	b.Release()
}

func (r *netpilotUDPReply) Write(p []byte) (int, error) { return r.write(p) }

func netpilotUDPFrame(src, dst netip.AddrPort, payload []byte) []byte {
	size := header.UDPMinimumSize + len(payload)
	var p []byte
	if src.Addr().Is4() {
		p = make([]byte, header.IPv4MinimumSize+size)
		ip := header.IPv4(p)
		ip.Encode(&header.IPv4Fields{TotalLength: uint16(len(p)), TTL: 46, Protocol: uint8(header.UDPProtocolNumber)})
		ip.SetSourceAddr(src.Addr())
		ip.SetDestinationAddr(dst.Addr())
		ip.SetChecksum(^ip.CalculateChecksum())
	} else {
		p = make([]byte, header.IPv6MinimumSize+size)
		ip := header.IPv6(p)
		ip[0] = 6 << 4
		ip.SetPayloadLength(uint16(size))
		ip.SetHopLimit(46)
		ip.SetNextHeader(uint8(header.UDPProtocolNumber))
		ip.SetSourceAddr(src.Addr())
		ip.SetDestinationAddr(dst.Addr())
	}
	udp := header.UDP(p[len(p)-size:])
	udp.SetSourcePort(src.Port())
	udp.SetDestinationPort(dst.Port())
	udp.SetLength(uint16(size))
	copy(udp.Payload(), payload)
	udp.SetChecksum(^checksum.Checksum(udp, header.PseudoHeaderChecksum(header.UDPProtocolNumber, src.Addr().AsSlice(), dst.Addr().AsSlice(), uint16(size))))
	return p
}

func TestNetpilotSystemUDPReplyOwnership(t *testing.T) {
	for _, family := range []struct{ name, client, server string }{
		{"IPv4", "192.0.2.1:51234", "192.0.2.2:53"},
		{"IPv6", "[2001:db8::1]:51234", "[2001:db8::2]:53"},
	} {
		t.Run(family.name, func(t *testing.T) {
			src, dst := netip.MustParseAddrPort(family.client), netip.MustParseAddrPort(family.server)
			req := netpilotUDPFrame(src, dst, []byte("query"))
			r := new(netpilotUDPReply)
			s := netpilotPacketStack(t)
			s.tun, s.handler = r, r
			if s.processPacket(req) || r.writer == nil {
				t.Fatal("missing UDP reply writer")
			}
			// The TUN loop reuses its first read buffer immediately.
			for i := range req {
				req[i] = 0xff
			}
			reply := []byte("longer UDP reply")
			want := netpilotUDPFrame(dst, src, reply)
			addr := M.SocksaddrFromNetIP(dst)
			r.write = func(p []byte) (int, error) {
				if !bytes.Equal(p[PacketOffset:], want) {
					t.Error("UDP reply changed header, checksum or payload")
				}
				return len(p), nil
			}
			write := func(wantErr error) {
				b := buf.NewSize(2048)
				b.Write(reply)
				err := r.writer.WritePacket(b, addr)
				if err != wantErr || b.RawCap() != 0 {
					t.Errorf("UDP write error %v, input capacity after write %d", err, b.RawCap())
				}
				if err != nil {
					b.Release() // The DNS relay also releases on error.
				}
			}
			var done sync.WaitGroup
			for i := 0; i < 4; i++ {
				done.Add(1)
				go func() {
					defer done.Done()
					write(nil)
				}()
			}
			done.Wait()
			borrowed := buf.As(reply)
			if err := r.writer.WritePacket(borrowed, addr); err != nil || !bytes.Equal(borrowed.Bytes(), reply) {
				t.Fatal("borrowed UDP reply was consumed")
			}
			r.write = func([]byte) (int, error) { return 0, net.ErrClosed }
			write(net.ErrClosed)
		})
	}
}
