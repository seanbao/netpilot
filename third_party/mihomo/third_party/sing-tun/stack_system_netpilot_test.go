//go:build linux

package tun

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/sing/common/logger"
	M "github.com/metacubex/sing/common/metadata"
	"golang.org/x/sys/unix"
)

type netpilotAcceptedConn struct {
	net.Conn
	port       uint16
	closeError error
	closeCount atomic.Int32
	closed     chan struct{}
}

func (c *netpilotAcceptedConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(c.port)}
}

func (c *netpilotAcceptedConn) Close() error {
	n := c.closeCount.Add(1)
	err := c.Conn.Close()
	if n == 1 {
		close(c.closed)
	}
	if c.closeError != nil {
		return c.closeError
	}
	return err
}

type netpilotAcceptedListener struct {
	connections []net.Conn
	acceptError error
	acceptCount int
}

func (l *netpilotAcceptedListener) Accept() (net.Conn, error) {
	l.acceptCount++
	if len(l.connections) == 0 {
		return nil, l.acceptError
	}
	c := l.connections[0]
	l.connections = l.connections[1:]
	return c, nil
}

func (*netpilotAcceptedListener) Close() error { return nil }
func (*netpilotAcceptedListener) Addr() net.Addr {
	return &net.UnixAddr{Net: "unix", Name: "socketpair"}
}

type netpilotAcceptedHandler struct {
	Handler
	connection func(context.Context, net.Conn, M.Metadata) error
}

func (h netpilotAcceptedHandler) NewConnection(ctx context.Context, conn net.Conn, metadata M.Metadata) error {
	return h.connection(ctx, conn, metadata)
}

func netpilotAcceptedSocketPair(t *testing.T, port uint16) (*netpilotAcceptedConn, net.Conn, syscall.RawConn) {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	connections := make([]net.Conn, 0, 2)
	for index, fd := range fds {
		file := os.NewFile(uintptr(fd), "netpilot-accepted-socketpair")
		conn, conversionError := net.FileConn(file)
		_ = file.Close() // FileConn owns a duplicate; retain no fixture copy.
		if conversionError != nil {
			for _, remaining := range fds[index+1:] {
				_ = unix.Close(remaining)
			}
			for _, opened := range connections {
				_ = opened.Close()
			}
			t.Fatal(conversionError)
		}
		connections = append(connections, conn)
		t.Cleanup(func() { _ = conn.Close() })
	}
	raw, err := connections[0].(syscall.Conn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	return &netpilotAcceptedConn{Conn: connections[0], port: port, closed: make(chan struct{})}, connections[1], raw
}

func netpilotAssertAcceptedSocketClosed(t *testing.T, conn *netpilotAcceptedConn, peer net.Conn, raw syscall.RawConn) {
	t.Helper()
	if count := conn.closeCount.Load(); count != 1 {
		t.Fatalf("accepted connection Close calls = %d, want 1", count)
	}
	accessible := false
	err := raw.Control(func(uintptr) { accessible = true })
	if accessible || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("closed accepted descriptor remains usable: callback=%v error=%v", accessible, err)
	}
	if err := peer.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var buffer [1]byte
	if n, err := peer.Read(buffer[:]); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("peer has not observed complete accepted-socket closure: n=%d error=%v", n, err)
	}
}

func TestNetpilotSystemAcceptClosesUnknownSessions(t *testing.T) {
	const count = 64
	listener := &netpilotAcceptedListener{acceptError: errors.New("accept stopped")}
	accepted := make([]*netpilotAcceptedConn, 0, count)
	peers := make([]net.Conn, 0, count)
	raw := make([]syscall.RawConn, 0, count)
	closeError := errors.New("close reported an error")
	for i := 0; i < count; i++ {
		conn, peer, descriptor := netpilotAcceptedSocketPair(t, uint16(10000+i))
		conn.closeError = closeError
		listener.connections = append(listener.connections, conn)
		accepted = append(accepted, conn)
		peers = append(peers, peer)
		raw = append(raw, descriptor)
	}
	var handlerCalls atomic.Int32
	system := &System{
		ctx: context.Background(), logger: logger.NOP(),
		inet4NextAddress: netip.MustParseAddr("127.0.0.1"), tcpNat: &TCPNat{},
		handler: netpilotAcceptedHandler{connection: func(context.Context, net.Conn, M.Metadata) error {
			handlerCalls.Add(1)
			return errors.New("unknown session must not be handed off")
		}},
	}
	system.acceptLoop(listener)
	if listener.acceptCount != count+1 || handlerCalls.Load() != 0 {
		t.Fatalf("accept loop stopped early or handed off an unknown session: accepts=%d handlers=%d", listener.acceptCount, handlerCalls.Load())
	}
	for i, conn := range accepted {
		netpilotAssertAcceptedSocketClosed(t, conn, peers[i], raw[i])
	}
}

func TestNetpilotSystemAcceptKeepsKnownSessionUntilHandlerReturns(t *testing.T) {
	for _, handlerError := range []error{nil, errors.New("handler failed")} {
		name := "success"
		if handlerError != nil {
			name = "handler-error"
		}
		t.Run(name, func(t *testing.T) {
			conn, peer, raw := netpilotAcceptedSocketPair(t, 12001)
			ctx := context.WithValue(context.Background(), struct{}{}, "original-context")
			source := netip.MustParseAddrPort("192.0.2.10:23000")
			destination := netip.MustParseAddrPort("198.51.100.20:443")
			entered := make(chan struct{})
			release := make(chan struct{})
			system := &System{
				ctx: ctx, logger: logger.NOP(),
				inet4NextAddress: netip.MustParseAddr("127.0.0.1"), tcpNat: &TCPNat{timeout: time.Minute, portIndex: 12001},
				handler: netpilotAcceptedHandler{connection: func(actualContext context.Context, actual net.Conn, metadata M.Metadata) error {
					if actualContext != ctx || actual != conn || metadata.Source != M.SocksaddrFromNetIP(source) || metadata.Destination != M.SocksaddrFromNetIP(destination) {
						t.Error("accepted connection, context or NAT endpoints changed during handoff")
					}
					close(entered)
					<-release
					return handlerError
				}},
			}
			if system.tcpNat.Lookup(source, destination) != 12001 {
				t.Fatal("fixture port mismatch")
			}
			listener := &netpilotAcceptedListener{connections: []net.Conn{conn}, acceptError: errors.New("accept stopped")}
			system.acceptLoop(listener)
			select {
			case <-entered:
			case <-time.After(time.Second):
				close(release)
				t.Fatal("known accepted connection was not handed off")
			}
			session := system.tcpNat.session(12001)
			session.Lock()
			session.LastActive = time.Now().Add(-time.Hour)
			session.Unlock()
			system.tcpNat.checkTimeout()
			if system.tcpNat.LookupBack(12001) != session {
				close(release)
				t.Fatal("active socket lost its NAT association")
			}
			if conn.closeCount.Load() != 0 {
				close(release)
				t.Fatal("accept loop closed a connection while the handler still owned it")
			}
			var descriptorError error
			if err := raw.Control(func(fd uintptr) {
				_, descriptorError = unix.FcntlInt(fd, unix.F_GETFD, 0)
			}); err != nil || descriptorError != nil {
				close(release)
				t.Fatalf("handler-owned descriptor is unusable: control=%v descriptor=%v", err, descriptorError)
			}
			close(release)
			select {
			case <-conn.closed:
			case <-time.After(time.Second):
				t.Fatal("accepted connection was not closed after the handler returned")
			}
			netpilotAssertAcceptedSocketClosed(t, conn, peer, raw)
		})
	}
}

func TestNetpilotSystemAcceptRejectsUnrelatedPeerWithKnownPort(t *testing.T) {
	s := netpilotPacketStack(t)
	port := s.tcpNat.Lookup(netip.MustParseAddrPort("192.0.2.1:51000"), netip.MustParseAddrPort("198.51.100.1:443"))
	conn, peer, raw := netpilotAcceptedSocketPair(t, port)
	s.handler = netpilotAcceptedHandler{connection: func(context.Context, net.Conn, M.Metadata) error {
		t.Error("unrelated peer inherited a valid port")
		return nil
	}}
	s.acceptLoop(&netpilotAcceptedListener{connections: []net.Conn{conn}, acceptError: net.ErrClosed})
	netpilotAssertAcceptedSocketClosed(t, conn, peer, raw)
	if s.tcpNat.session(port).handlers.Load() != 0 {
		t.Fatal("wrong peer pinned an existing session")
	}
}
