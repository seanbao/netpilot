package tunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func packetObservationMetadata() *C.Metadata {
	return &C.Metadata{NetWork: C.UDP, Type: C.TUN, Host: "datagram.example", DstIP: netip.MustParseAddr("192.0.2.10"), DstPort: 443,
		RouteOwnerEpoch: "owner:udp", RoutePlanIdentity: "sha256:" + strings.Repeat("a", 64), RoutePlanGeneration: 9,
		RouteTargetScopeIdentity: "sha256:" + strings.Repeat("b", 64), RouteTargetScopeEpoch: 3,
		RouteTargetHostSource: "explicit", RouteTargetHostConfidence: "observed", RoutePlanValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli()}
}

func TestRoutePacketObservationRequiresMatchedSuccessfulSend(t *testing.T) {
	for _, mode := range []string{"match", "read_before_send_return", "unsolicited", "wrong_peer", "wrong_port", "shared_peer_other_host", "other_port", "write_error", "expired", "silent", "non_udp_peer"} {
		t.Run(mode, func(t *testing.T) {
			events := routeAttemptTestObserver(t)
			m := packetObservationMetadata()
			proxy := &temporaryTestPacketProxy{Proxy: &routeDialTestProxy{name: "UDP-PATH"},
				listen: func(context.Context, *C.Metadata) (C.PacketConn, error) { return &temporaryTestPacketConn{}, nil }}
			_, recorder, err := listenRoutePacket(context.Background(), proxy, m)
			if err != nil || recorder == nil || len(events) != 2 {
				t.Fatalf("socket creation was lost or settled as reachability: %v", err)
			}
			o := newRoutePacketObservation(recorder, m, m)
			peer := m.UDPAddr()
			if mode == "unsolicited" {
				o.readFrom(peer)
			}
			o.beforeSend(m, peer)
			if mode == "read_before_send_return" || mode == "write_error" {
				o.readFrom(peer)
				if len(events) != 2 {
					t.Fatal("pending send counted as success")
				}
			}
			var sendErr error
			if mode == "write_error" {
				sendErr = io.ErrShortWrite
			}
			o.afterSend(sendErr)
			var from net.Addr = peer
			switch mode {
			case "wrong_peer":
				from = net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.11:443"))
			case "wrong_port":
				from = net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.10:444"))
			case "shared_peer_other_host", "other_port":
				other := m.Clone()
				if mode == "shared_peer_other_host" {
					other.Host = "unrelated.example"
				} else {
					other.DstPort++
				}
				o.beforeSend(other, other.UDPAddr())
				o.afterSend(nil)
			case "expired":
				o.until = time.Now().Add(-time.Second).UnixMilli()
			case "non_udp_peer":
				from = &net.TCPAddr{IP: peer.IP, Port: peer.Port}
			}
			if mode != "silent" && mode != "unsolicited" {
				o.readFrom(from)
			}
			o.close()
			var settled []RouteAttemptObservation
			for len(events) > 0 {
				e := <-events
				if e.Stage == "settled" {
					settled = append(settled, e)
				}
			}
			want := mode == "match" || mode == "read_before_send_return"
			if len(settled) > 1 {
				t.Fatal("more than one sample per association")
			}
			got := len(settled) == 1 && settled[0].Disposition == "bidirectional_datagram"
			if got != want {
				t.Fatalf("mode=%s observations=%+v", mode, settled)
			}
			for _, e := range settled {
				if e.FailureKind != "" || e.DialOutcome != "returned_packet_connection" || e.Host != m.Host || e.OwnerEpoch != m.RouteOwnerEpoch {
					t.Fatalf("association changed target, owner, layer, or invented failure: %+v", e)
				}
			}
		})
	}
}

func TestRoutePacketObservationCloseBeforeSendReturn(t *testing.T) {
	for _, mode := range []string{"matched", "failed_write", "short_write", "malformed_counts", "no_reply", "reply_after_close", "wrong_peer", "mixed_target", "expired"} {
		t.Run(mode, func(t *testing.T) {
			events := routeAttemptTestObserver(t)
			m := packetObservationMetadata()
			proxy := &temporaryTestPacketProxy{Proxy: &routeDialTestProxy{name: "UDP-PATH"},
				listen: func(context.Context, *C.Metadata) (C.PacketConn, error) { return &temporaryTestPacketConn{}, nil }}
			_, recorder, err := listenRoutePacket(context.Background(), proxy, m)
			if err != nil || recorder == nil {
				t.Fatalf("listen: %v", err)
			}
			o := newRoutePacketObservation(recorder, m, m)
			peer := m.UDPAddr()
			o.beforeSend(m, peer)
			if mode == "mixed_target" {
				other := m.Clone()
				other.Host = "other.example"
				o.beforeSend(other, peer)
			}
			if mode != "no_reply" && mode != "reply_after_close" {
				from := peer
				if mode == "wrong_peer" {
					from = net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.11:443"))
				}
				o.readFrom(from, 9)
			}
			if mode == "expired" {
				o.until = time.Now().Add(-time.Second).UnixMilli()
			}
			o.close()
			if mode == "matched" {
				// Closing freezes the already received match: a later reply
				// cannot replace its byte count or borrow another origin.
				o.readFrom(peer, 99)
				other := m.Clone()
				other.Host = "after-close.example"
				o.beforeSend(other, peer)
			}
			if mode == "reply_after_close" {
				o.readFrom(peer, 9)
			}
			switch mode {
			case "failed_write":
				o.afterSend(io.ErrClosedPipe, 7, 7)
			case "short_write":
				o.afterSend(nil, 3, 7)
			case "malformed_counts":
				o.afterSend(nil, 7)
			default:
				o.afterSend(nil, 7, 7)
			}
			o.close()
			o.afterSend(nil, 7, 7)
			var settled []RouteAttemptObservation
			for len(events) > 0 {
				if event := <-events; event.Stage == "settled" {
					settled = append(settled, event)
				}
			}
			if len(settled) != 1 {
				t.Fatalf("expected exactly one terminal receipt: %+v", settled)
			}
			last := settled[0]
			matched := last.Disposition == "bidirectional_datagram"
			if matched != (mode == "matched") {
				t.Fatalf("mode=%s wrong attribution: %+v", mode, last)
			}
			if !matched && (last.Disposition != "association_closed" || !last.ConnectionCloseRequested) {
				t.Fatalf("unproven send/reply did not remain a closed association: %+v", last)
			}
			if matched {
				facts := recorder.datagram.Load()
				if facts == nil || facts.peer != peer.AddrPort() || facts.sent != 7 || facts.received != 9 || last.ConnectionCloseRequested {
					t.Fatalf("pre-close matched exchange lost its exact byte/peer witness: %+v %+v", last, facts)
				}
			}
		})
	}
}

type observedUDPPacket struct {
	C.UDPPacket
	payload []byte
}

func (p *observedUDPPacket) Data() []byte { return p.payload }
func (p *observedUDPPacket) Drop()        {}
func (p *observedUDPPacket) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 32001}
}

type observedUDPWriteBack struct{ received chan string }

func (w *observedUDPWriteBack) WriteBack(b []byte, _ net.Addr) (int, error) {
	w.received <- string(b)
	return len(b), io.EOF
}

type realObservedPacketConn struct {
	C.PacketConn
	socket             net.PacketConn
	writeReturnBarrier <-chan struct{}
}

func (c *realObservedPacketConn) Chains() C.Chain { return C.Chain{"UDP-TEST"} }
func (c *realObservedPacketConn) Close() error    { return c.socket.Close() }
func (c *realObservedPacketConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	n, err := c.socket.WriteTo(b, addr)
	if c.writeReturnBarrier != nil {
		<-c.writeReturnBarrier
	}
	return n, err
}
func (c *realObservedPacketConn) SetReadDeadline(at time.Time) error {
	return c.socket.SetReadDeadline(at)
}
func (c *realObservedPacketConn) WaitReadFrom() ([]byte, func(), net.Addr, error) {
	b := make([]byte, 65536)
	n, from, err := c.socket.ReadFrom(b)
	return b[:n], nil, from, err
}

// Exercise the production send/receive loops with real IPv4 and IPv6 sockets.
// In the negative control both domains share one actual peer and source port;
// the server delays its response until it has received both distinct packets.
func TestRoutePacketRealExchangePreservesTargetAttribution(t *testing.T) {
	for _, tc := range []struct {
		network, address string
		shared           bool
	}{
		{"udp4", "127.0.0.1:0", false}, {"udp6", "[::1]:0", false}, {"udp4", "127.0.0.1:0", true},
	} {
		name := tc.network
		if tc.shared {
			name += "_shared_peer"
		}
		t.Run(name, func(t *testing.T) {
			events := routeAttemptTestObserver(t)
			server, err := net.ListenPacket(tc.network, tc.address)
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			if err := server.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}
			served := make(chan error, 1)
			go func() {
				var peer net.Addr
				for _, expected := range func() []string {
					if tc.shared {
						return []string{"first", "other"}
					}
					return []string{"first"}
				}() {
					b := make([]byte, 32)
					n, from, err := server.ReadFrom(b)
					if err != nil {
						served <- err
						return
					}
					if string(b[:n]) != expected || peer != nil && peer.String() != from.String() {
						served <- errors.New("unexpected or duplicated datagram/source")
						return
					}
					peer = from
				}
				_, err := server.WriteTo([]byte("matched-reply"), peer)
				served <- err
			}()
			m := packetObservationMetadata()
			peer := server.LocalAddr().(*net.UDPAddr).AddrPort()
			m.DstIP, m.DstPort = peer.Addr(), peer.Port()
			readDone, sendDone := make(chan struct{}), make(chan struct{})
			proxy := &temporaryTestPacketProxy{Proxy: &routeDialTestProxy{name: "UDP-TEST"}, listen: func(context.Context, *C.Metadata) (C.PacketConn, error) {
				socket, err := net.ListenPacket(tc.network, tc.address)
				if err != nil {
					return nil, err
				}
				conn := &realObservedPacketConn{socket: socket}
				if !tc.shared {
					// The real reply and WriteBack EOF must close the receive
					// loop before the successful WriteTo return is observed.
					conn.writeReturnBarrier = readDone
				}
				return conn, nil
			}}
			pc, recorder, err := listenRoutePacket(context.Background(), proxy, m)
			if err != nil || recorder == nil {
				t.Fatalf("listen: %v", err)
			}
			defer pc.Close()
			sender := newPacketSender()
			defer sender.Close()
			sender.AddMapping(m, m)
			sender.observation = newRoutePacketObservation(recorder, m, m)
			if sender.observation == nil {
				t.Fatal("missing association observation")
			}
			writer := &observedUDPWriteBack{received: make(chan string, 1)}
			go func() {
				defer close(readDone)
				handleUDPToLocal(writer, pc, sender, "test-observed-udp", peer, sender.observation)
			}()
			go func() { defer close(sendDone); sender.Process(pc, nil) }()
			t.Cleanup(func() { _ = pc.Close(); sender.Close(); <-readDone; <-sendDone })
			sender.Send(C.NewPacketAdapter(&observedUDPPacket{payload: []byte("first")}, m))
			if tc.shared {
				other := m.Clone()
				other.Host = "other.example"
				sender.AddMapping(other, other)
				sender.Send(C.NewPacketAdapter(&observedUDPPacket{payload: []byte("other")}, other))
			}
			select {
			case got := <-writer.received:
				if got != "matched-reply" {
					t.Fatal(got)
				}
			case <-time.After(4 * time.Second):
				t.Fatal("UDP forwarding did not complete")
			}
			if err := <-served; err != nil {
				t.Fatal(err)
			}
			<-readDone
			<-sendDone
			collected := routeAttemptTestCollect(t, events, 1)
			last := collected[len(collected)-1]
			if (last.Disposition == "bidirectional_datagram") == tc.shared {
				t.Fatalf("wrong attribution: %+v", last)
			}
			if !tc.shared && (last.DestinationIP != peer.Addr().String() || last.DestinationPort != peer.Port() || last.ActualAdapter != "UDP-TEST") {
				t.Fatalf("lost actual endpoint: %+v", last)
			}
		})
	}
}
