//go:build linux

package ping

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/metacubex/sing-tun/internal/gtcpip/header"
	"github.com/metacubex/sing/common/buf"
	"github.com/metacubex/sing/common/logger"
)

// Real IPv4 envelope handling, with a scripted receive result. This tests
// idle expiry without depending on ping permissions or any external peer.
type echoSocket struct {
	net.Conn
	packets           [][]byte
	readErr, writeErr error
}

func (s *echoSocket) SetReadDeadline(time.Time) error { return nil }
func (s *echoSocket) Close() error                    { return nil }
func (s *echoSocket) Read(b []byte) (int, error) {
	if len(s.packets) == 0 {
		return 0, s.readErr
	}
	n := copy(b, s.packets[0])
	s.packets = s.packets[1:]
	return n, nil
}
func (s *echoSocket) Write(b []byte) (int, error) {
	if s.writeErr != nil {
		return 0, s.writeErr
	}
	return len(b), nil
}

type echoLog struct {
	logger.ContextLogger
	failures, warnings, written int
}

func (l *echoLog) ErrorContext(context.Context, ...any) { l.failures++ }
func (l *echoLog) WarnContext(context.Context, ...any)  { l.warnings++ }
func (l *echoLog) WritePacket([]byte) error             { l.written++; return nil }

func echoPacket(reply bool, id uint16) []byte {
	b := make([]byte, header.IPv4MinimumSize+header.ICMPv4MinimumSize)
	src, dst := netip.MustParseAddr("198.51.100.20"), netip.MustParseAddr("198.51.100.10")
	h := header.ICMPv4(b[header.IPv4MinimumSize:])
	if reply {
		src, dst = dst, src
		id = ^id
		h.SetType(header.ICMPv4EchoReply)
	} else {
		h.SetType(header.ICMPv4Echo)
	}
	h.SetIdent(id)
	h.SetChecksum(header.ICMPv4Checksum(h, 0))
	ip := header.IPv4(b)
	ip.Encode(&header.IPv4Fields{SrcAddr: src, DstAddr: dst, Protocol: uint8(header.ICMPv4ProtocolNumber), TTL: 51, TotalLength: uint16(len(b))})
	ip.SetChecksum(^ip.CalculateChecksum())
	return b
}

func TestNetpilotEchoReadWindow(t *testing.T) {
	for _, tc := range []struct {
		name                                  string
		ids                                   []uint16
		readErr, writeErr                     error
		wantReplies, wantWarnings, wantErrors int
	}{
		{"answered then idle", []uint16{1}, os.ErrDeadlineExceeded, nil, 1, 0, 0},
		{"unrelated then answered", []uint16{2, 1, 1}, os.ErrDeadlineExceeded, nil, 1, 0, 0},
		{"unanswered", nil, os.ErrDeadlineExceeded, nil, 0, 1, 0},
		{"unrelated only", []uint16{2}, os.ErrDeadlineExceeded, nil, 0, 1, 0},
		{"failed send", []uint16{1}, os.ErrDeadlineExceeded, os.ErrClosed, 0, 0, 0},
		{"read failure", nil, errors.New("transport unavailable"), nil, 0, 0, 1},
		{"closed", nil, net.ErrClosed, nil, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dest := netip.MustParseAddr("198.51.100.10")
			socket := &echoSocket{readErr: tc.readErr, writeErr: tc.writeErr}
			for _, id := range tc.ids {
				socket.packets = append(socket.packets, echoPacket(true, id))
			}
			l := &echoLog{ContextLogger: logger.NOP()}
			d := &Destination{conn: &Conn{conn: socket, privileged: true, destination: dest}, destination: dest, ctx: context.Background(), routeContext: l, timeout: time.Second, logger: l, requests: make(map[pingRequest]time.Time)}
			if err := d.WritePacket(buf.As(echoPacket(false, 1)).ToOwned()); !errors.Is(err, tc.writeErr) {
				t.Fatal(err)
			}
			d.loopRead()
			if !d.IsClosed() || l.written != tc.wantReplies || l.failures != tc.wantErrors || l.warnings != tc.wantWarnings {
				t.Fatalf("replies=%d warnings=%d errors=%d closed=%v", l.written, l.warnings, l.failures, d.IsClosed())
			}
		})
	}
}

func TestNetpilotEchoBoundsOutstandingRequests(t *testing.T) {
	d := &Destination{timeout: time.Minute, requests: make(map[pingRequest]time.Time)}
	for i := 0; i < 1300; i++ {
		d.registerRequest(pingRequest{Sequence: uint16(i)})
	}
	if len(d.requests) != 1024 {
		t.Fatalf("pending=%d", len(d.requests))
	}
	if _, ok := d.requests[pingRequest{Sequence: 1299}]; !ok {
		t.Fatal("newest request missing")
	}
}
