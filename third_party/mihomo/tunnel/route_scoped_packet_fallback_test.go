package tunnel

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/sniffer"
	C "github.com/metacubex/mihomo/constant"
	quic "github.com/metacubex/quic-go"
	tls "github.com/metacubex/tls"
)

const scopedQUICFixtureTimeout = 75 * time.Millisecond

var scopedQUICFixturePeer = netip.MustParseAddrPort("198.51.100.10:443")

type scopedQUICFixtureRead struct {
	data []byte
	peer net.Addr
	put  func()
	err  error
}

type scopedQUICFixtureSocket struct {
	C.PacketConn
	incoming     chan scopedQUICFixtureRead
	writes       chan []byte
	reading      chan struct{}
	closeStarted chan struct{}
	closed       chan struct{}
	beforeClose  func()
	closeErr     error
}

func newScopedQUICFixtureSocket() *scopedQUICFixtureSocket {
	return &scopedQUICFixtureSocket{
		incoming: make(chan scopedQUICFixtureRead, 2), writes: make(chan []byte, 8), reading: make(chan struct{}, 2),
		closeStarted: make(chan struct{}), closed: make(chan struct{}),
	}
}

func (s *scopedQUICFixtureSocket) WaitReadFrom() ([]byte, func(), net.Addr, error) {
	select {
	case s.reading <- struct{}{}:
	default:
	}
	select {
	case read := <-s.incoming:
		return read.data, read.put, read.peer, read.err
	case <-s.closed:
		return nil, nil, nil, net.ErrClosed
	}
}

func (s *scopedQUICFixtureSocket) ReadFrom(data []byte) (int, net.Addr, error) {
	packet, put, peer, err := s.WaitReadFrom()
	if put != nil {
		defer put()
	}
	return copy(data, packet), peer, err
}

func (s *scopedQUICFixtureSocket) WriteTo(data []byte, _ net.Addr) (int, error) {
	select {
	case <-s.closed:
		return 0, net.ErrClosed
	case s.writes <- bytes.Clone(data):
		return len(data), nil
	}
}

func (s *scopedQUICFixtureSocket) Close() error {
	close(s.closeStarted)
	if s.beforeClose != nil {
		s.beforeClose()
	}
	close(s.closed)
	return s.closeErr
}

func (*scopedQUICFixtureSocket) SetReadDeadline(time.Time) error  { return nil }
func (*scopedQUICFixtureSocket) SetWriteDeadline(time.Time) error { return nil }

func scopedQUICFixtureAttempt(raw C.PacketConn, ordinal uint32) *routeScopedUDPAttempt {
	return &routeScopedUDPAttempt{raw: raw, io: raw, ordinal: ordinal, association: &RouteScopedUDPAssociation{peer: scopedQUICFixturePeer}}
}

func scopedQUICFixtureConn(t *testing.T, a *routeScopedUDPAttempt, limit uint32, dial func(context.Context, *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error)) *routeScopedUDPPacketConn {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	conn := &routeScopedUDPPacketConn{ctx: ctx, cancel: cancel, active: a, peer: a.association.peer,
		timeout: scopedQUICFixtureTimeout, attemptLimit: limit, dialNext: dial}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func scopedQUICFixtureTake[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for socket operation")
		var zero T
		return zero
	}
}

func scopedQUICFixtureInitial(t *testing.T) []byte {
	t.Helper()
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := quic.DialAddr(ctx, socket.LocalAddr().String(),
			&tls.Config{ServerName: "scope.example", NextProtos: []string{"h3"}, CurvePreferences: []tls.CurveID{tls.X25519}},
			&quic.Config{Versions: []quic.Version{quic.Version1}})
		if err == nil {
			_ = c.CloseWithError(0, "")
		}
	}()
	defer func() { cancel(); <-done }()
	_ = socket.SetReadDeadline(time.Now().Add(2 * time.Second))
	data := make([]byte, 8192)
	n, _, err := socket.ReadFrom(data)
	if err != nil {
		t.Fatal(err)
	}
	initial := data[:n]
	if info, ok := sniffer.InspectQUICInitial(initial); !ok || !info.InitialOnly {
		t.Fatalf("quic-go did not emit an Initial-only datagram: %+v", info)
	}
	return initial
}

func TestRouteScopedUDPInitialClosesBeforeDialAndDropsLateReply(t *testing.T) {
	initial := scopedQUICFixtureInitial(t)
	for _, socketError := range []bool{false, true} {
		name := "timeout"
		if socketError {
			name = "icmp_error"
		}
		t.Run(name, func(t *testing.T) {
			old, next := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
			allowClose := make(chan struct{})
			var once sync.Once
			release := func() { once.Do(func() { close(allowClose) }) }
			defer release()
			old.beforeClose = func() { <-allowClose }
			first, second := scopedQUICFixtureAttempt(old, 1), scopedQUICFixtureAttempt(next, 2)
			dialed := make(chan bool, 1)
			c := scopedQUICFixtureConn(t, first, 2, func(_ context.Context, prior *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
				select {
				case <-old.closed:
					dialed <- prior == first
				default:
					dialed <- false
				}
				return second, nil
			})
			addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
			reply := make(chan scopedQUICFixtureRead, 1)
			go func() {
				data, put, peer, err := c.WaitReadFrom()
				reply <- scopedQUICFixtureRead{data: data, put: put, peer: peer, err: err}
			}()
			scopedQUICFixtureTake(t, old.reading)
			for i := 0; i < 2; i++ {
				if _, err := c.WriteTo(bytes.Clone(initial), addr); err != nil {
					t.Fatal(err)
				}
			}
			if socketError {
				old.incoming <- scopedQUICFixtureRead{err: syscall.ECONNREFUSED}
			}
			scopedQUICFixtureTake(t, old.closeStarted)
			if !socketError {
				released := make(chan struct{})
				old.incoming <- scopedQUICFixtureRead{data: []byte("late"), peer: addr, put: func() { close(released) }}
				scopedQUICFixtureTake(t, released)
			}
			select {
			case <-dialed:
				t.Fatal("replacement dial began inside the old socket's Close")
			case <-reply:
				t.Fatal("retired socket delivered a late reply")
			default:
			}
			release()
			if !scopedQUICFixtureTake(t, dialed) {
				t.Fatal("replacement dial did not follow the actual close")
			}
			for i := 0; i < 2; i++ {
				if got := scopedQUICFixtureTake(t, next.writes); !bytes.Equal(got, initial) {
					t.Fatal("replay changed a buffered Initial")
				}
			}
			if len(next.writes) != 0 {
				t.Fatal("unexpected extra replay")
			}
			next.incoming <- scopedQUICFixtureRead{data: []byte("winner"), peer: addr}
			if got := scopedQUICFixtureTake(t, reply); got.err != nil || string(got.data) != "winner" {
				t.Fatal("wrong socket delivered to the reader", got)
			}
			timeout := first.association.QUICInitialTimeoutOutcome().Facts()
			winner := second.association.MatchedOutcome().Facts()
			if timeout.Kind != "quic_initial_timeout" || timeout.QUICInitialAttemptCount != 1 || timeout.QUICInitialFallbackUsed ||
				winner.Kind != "datagram_bidirectional" || winner.QUICInitialAttemptCount != 2 || !winner.QUICInitialFallbackUsed || winner.FirstReplyElapsedMS == 0 {
				t.Fatalf("unexpected receipts: first=%+v second=%+v", timeout, winner)
			}
		})
	}
}

func TestRouteScopedUDPInitialUnsafeWritesPinOriginalSocket(t *testing.T) {
	initial := scopedQUICFixtureInitial(t)
	dcidEnd := 6 + int(initial[5])
	early := append([]byte{0xd0}, initial[1:dcidEnd]...)
	early = append(early, 0, 20) // zero-length source CID, followed by protected length.
	early = append(early, make([]byte, 20)...)
	oversized := bytes.Repeat(initial, 3)
	for _, test := range []struct {
		name   string
		writes [][]byte
	}{
		{"non_quic", [][]byte{[]byte("ordinary UDP")}},
		{"coalesced_zero_rtt", [][]byte{append(bytes.Clone(initial), early...)}},
		{"later_zero_rtt", [][]byte{initial, early}},
		{"later_short_header", [][]byte{initial, {0x40, 0, 1}}},
		{"packet_cap", [][]byte{initial, initial, initial, initial, initial}},
		{"byte_cap", [][]byte{oversized, oversized, oversized}},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := newScopedQUICFixtureSocket()
			attempt := scopedQUICFixtureAttempt(raw, 1)
			dialed := make(chan struct{}, 1)
			c := scopedQUICFixtureConn(t, attempt, 2, func(context.Context, *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
				dialed <- struct{}{}
				return nil, errors.New("unsafe dial")
			})
			addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
			for _, data := range test.writes {
				if _, err := c.WriteTo(data, addr); err != nil {
					t.Fatal(err)
				}
			}
			c.mu.Lock()
			pinned := c.pinned && len(c.buffer) == 0 && c.bufferBytes == 0 && c.timer == nil
			c.mu.Unlock()
			raw.incoming <- scopedQUICFixtureRead{err: syscall.ECONNREFUSED}
			if _, _, err := c.ReadFrom(make([]byte, 8)); !errors.Is(err, syscall.ECONNREFUSED) {
				t.Fatal("a pinned socket retried a read error", err)
			}
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			c.mu.Lock()
			facts := attempt.outcome("association_closed", c.initialState, 0, 0).Facts()
			c.mu.Unlock()
			if !pinned || len(raw.writes) != len(test.writes) || len(dialed) != 0 || attempt.association.QUICInitialTimeoutOutcome() != nil ||
				facts.QUICInitialFallbackUsed || facts.QUICInitialAttemptCount != 1 {
				t.Fatalf("non-replayable writes moved or penalized the original socket: %+v", facts)
			}
		})
	}
}

func TestRouteScopedUDPInitialMatchingEmptyReplyPinsBeforeFirstWrite(t *testing.T) {
	raw := newScopedQUICFixtureSocket()
	a := scopedQUICFixtureAttempt(raw, 1)
	c := scopedQUICFixtureConn(t, a, 2, func(context.Context, *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		t.Error("matching peer already used the association")
		return nil, net.ErrClosed
	})
	addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
	raw.incoming <- scopedQUICFixtureRead{peer: addr}
	if n, _, err := c.ReadFrom(make([]byte, 8)); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := c.WriteTo(scopedQUICFixtureInitial(t), addr); err != nil {
		t.Fatal(err)
	}
	raw.incoming <- scopedQUICFixtureRead{err: syscall.ECONNREFUSED}
	if _, _, err := c.ReadFrom(make([]byte, 8)); !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatal("empty matching reply failed to lock the original socket", err)
	}
}

func TestRouteScopedUDPInitialErroredMatchingReadPinsWithoutSuccess(t *testing.T) {
	raw := newScopedQUICFixtureSocket()
	attempt := scopedQUICFixtureAttempt(raw, 1)
	c := scopedQUICFixtureConn(t, attempt, 2, func(context.Context, *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		t.Error("matching peer data already pinned the original socket")
		return nil, net.ErrClosed
	})
	addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
	if _, err := c.WriteTo(scopedQUICFixtureInitial(t), addr); err != nil {
		t.Fatal(err)
	}
	raw.incoming <- scopedQUICFixtureRead{data: []byte("partial"), peer: addr, err: io.ErrUnexpectedEOF}
	if _, _, err := c.ReadFrom(make([]byte, 8)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if attempt.association.MatchedOutcome() != nil {
		t.Fatal("an incomplete read created a successful exchange receipt")
	}
	c.mu.Lock()
	pinned := c.pinned && c.timer == nil && len(c.buffer) == 0
	c.mu.Unlock()
	if !pinned {
		t.Fatal("matching peer data left the original socket eligible for fallback")
	}
}

func TestRouteScopedUDPInitialCloseCancelsPendingDial(t *testing.T) {
	raw, replacement := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
	a := scopedQUICFixtureAttempt(raw, 1)
	dialed := make(chan struct{})
	c := scopedQUICFixtureConn(t, a, 2, func(ctx context.Context, _ *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		close(dialed)
		<-ctx.Done()
		return scopedQUICFixtureAttempt(replacement, 2), nil // A late adapter return.
	})
	addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
	if _, err := c.WriteTo(scopedQUICFixtureInitial(t), addr); err != nil {
		t.Fatal(err)
	}
	scopedQUICFixtureTake(t, dialed)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	scopedQUICFixtureTake(t, replacement.closed)
	if len(replacement.writes) != 0 {
		t.Fatal("late dial return replayed after the logical association closed")
	}
}

func TestRouteScopedUDPInitialUsesAtMostThreeSequentialPaths(t *testing.T) {
	initial := scopedQUICFixtureInitial(t)
	first, second, third := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
	a, b, d := scopedQUICFixtureAttempt(first, 1), scopedQUICFixtureAttempt(second, 2), scopedQUICFixtureAttempt(third, 3)
	c := scopedQUICFixtureConn(t, a, 3, func(_ context.Context, prior *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		if prior.association.ClosedAtUnixMS() == 0 {
			t.Error("dial started before the prior socket was closed")
		}
		switch prior {
		case a:
			return b, nil
		case b:
			return d, nil
		default:
			return nil, errors.New("attempt cap exceeded")
		}
	})
	addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
	if _, err := c.WriteTo(initial, addr); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []*scopedQUICFixtureSocket{first, second, third} {
		if !bytes.Equal(scopedQUICFixtureTake(t, raw.writes), initial) {
			t.Fatal("retry did not preserve the single client Initial")
		}
	}
	third.incoming <- scopedQUICFixtureRead{data: []byte("third"), peer: addr}
	reply := make([]byte, 8)
	n, _, err := c.ReadFrom(reply)
	if err != nil || string(reply[:n]) != "third" {
		t.Fatal("third socket did not receive", err)
	}
	if a.association.QUICInitialTimeoutOutcome() == nil || b.association.QUICInitialTimeoutOutcome() == nil ||
		d.association.MatchedOutcome().Facts().QUICInitialAttemptCount != 3 ||
		!d.association.MatchedOutcome().Facts().QUICInitialFallbackUsed {
		t.Fatal("attempt history lost the actual third socket")
	}
}

func TestRouteScopedUDPInitialCloseErrorPreventsReplay(t *testing.T) {
	raw := newScopedQUICFixtureSocket()
	raw.closeErr = errors.New("socket close not confirmed")
	a := scopedQUICFixtureAttempt(raw, 1)
	c := scopedQUICFixtureConn(t, a, 2, func(context.Context, *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		t.Error("dial followed an unconfirmed close")
		return nil, net.ErrClosed
	})
	addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
	if _, err := c.WriteTo(scopedQUICFixtureInitial(t), addr); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.ReadFrom(make([]byte, 8)); !errors.Is(err, net.ErrClosed) {
		t.Fatal("unconfirmed close did not terminate the association", err)
	}
	if a.association.QUICInitialTimeoutOutcome() != nil {
		t.Fatal("an unconfirmed close gained a cooldown witness")
	}
}
