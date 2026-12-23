package tunnel

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/sniffer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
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
	afterWrite   func([]byte)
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
		if s.afterWrite != nil {
			s.afterWrite(data)
		}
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
func (*scopedQUICFixtureSocket) RemoteDestination() string        { return "" }
func (*scopedQUICFixtureSocket) Chains() C.Chain                  { return nil }
func (*scopedQUICFixtureSocket) ProviderChains() C.Chain          { return nil }

func scopedQUICFixtureAttempt(raw C.PacketConn, ordinal uint32) *routeScopedUDPAttempt {
	return &routeScopedUDPAttempt{raw: raw, io: raw, ordinal: ordinal, association: &RouteScopedUDPAssociation{peer: scopedQUICFixturePeer}}
}

func scopedQUICFixtureConn(t *testing.T, a *routeScopedUDPAttempt, limit uint32, dial func(context.Context, *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error)) *routeScopedUDPPacketConn {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	conn := &routeScopedUDPPacketConn{ctx: ctx, cancel: cancel, active: a, peer: a.association.peer,
		timeout: scopedQUICFixtureTimeout, attemptLimit: limit, dialNext: func(ctx context.Context, prior *routeScopedUDPAttempt, _ *C.Metadata) (*routeScopedUDPAttempt, error) {
			return dial(ctx, prior)
		}}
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
	return scopedQUICFixtureInitialFlight(t, []string{"h3"}, 1)[0]
}

func scopedQUICFixtureInitialFlight(t *testing.T, alpn []string, count int) [][]byte {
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
			&tls.Config{ServerName: "scope.example", NextProtos: alpn, CurvePreferences: []tls.CurveID{tls.X25519}},
			&quic.Config{Versions: []quic.Version{quic.Version1}})
		if err == nil {
			_ = c.CloseWithError(0, "")
		}
	}()
	defer func() { cancel(); <-done }()
	_ = socket.SetReadDeadline(time.Now().Add(2 * time.Second))
	flight := make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		data := make([]byte, 8192)
		n, _, err := socket.ReadFrom(data)
		if err != nil {
			t.Fatal(err)
		}
		if info, ok := sniffer.ClassifyQUICInitialForFallback(data[:n]); !ok || !info.InitialOnly {
			t.Fatalf("quic-go did not emit an Initial-only datagram: %+v", info)
		}
		flight = append(flight, data[:n])
	}
	return flight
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
			timeout := first.association.QUICInitialTimeoutOutcome()
			winner := second.association.MatchedOutcome().Facts()
			if socketError && timeout != nil || !socketError && (timeout == nil || timeout.Facts().Kind != "quic_initial_timeout" ||
				timeout.Facts().QUICInitialAttemptCount != 1 || timeout.Facts().QUICInitialFallbackUsed) {
				t.Fatalf("incorrect timeout classification: %+v", timeout)
			}
			if winner.Kind != "datagram_bidirectional" || winner.QUICInitialAttemptCount != 2 || !winner.QUICInitialFallbackUsed || winner.FirstReplyElapsedMS == 0 {
				t.Fatalf("unexpected winner receipt: %+v", winner)
			}
		})
	}
}

func TestRouteScopedUDPWriteWaitsForPendingFallback(t *testing.T) {
	first, next := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
	a, b := scopedQUICFixtureAttempt(first, 1), scopedQUICFixtureAttempt(next, 2)
	dialing := make(chan context.Context, 1)
	allowDial := make(chan struct{})
	c := scopedQUICFixtureConn(t, a, 2, func(ctx context.Context, _ *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		dialing <- ctx
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-allowDial:
			return b, nil
		}
	})
	addr := net.UDPAddrFromAddrPort(c.peer)
	initial := scopedQUICFixtureInitial(t)
	if _, err := c.WriteTo(initial, addr); err != nil {
		t.Fatal(err)
	}
	dialCtx := scopedQUICFixtureTake(t, dialing)
	writing, written := make(chan struct{}), make(chan error, 1)
	later := []byte("ordinary UDP after the first Initial")
	go func() {
		close(writing)
		_, err := c.WriteTo(later, addr)
		written <- err
	}()
	<-writing
	select {
	case <-dialCtx.Done():
		t.Fatal("a waiting write canceled the fallback dial")
	case err := <-written:
		t.Fatalf("write returned before a new socket was available: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(allowDial)
	if err := scopedQUICFixtureTake(t, written); err != nil {
		t.Fatal(err)
	}
	for _, want := range [][]byte{initial, later} {
		if got := scopedQUICFixtureTake(t, next.writes); !bytes.Equal(got, want) {
			t.Fatal("fallback changed or reordered the replay and the waiting write")
		}
	}
}

func TestRouteScopedUDPEarlyBackupReplyKeepsAllInitialFragments(t *testing.T) {
	alpn := []string{"h3"}
	for _, ch := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		alpn = append(alpn, strings.Repeat(ch, 240))
	}
	flight := scopedQUICFixtureInitialFlight(t, alpn, 2)
	firstInfo, _ := sniffer.ClassifyQUICInitialForFallback(flight[0])
	secondInfo, _ := sniffer.ClassifyQUICInitialForFallback(flight[1])
	if !firstInfo.StartsClientHello || secondInfo.StartsClientHello || firstInfo.Connection != secondInfo.Connection || bytes.Equal(flight[0], flight[1]) {
		t.Fatal("fixture did not capture two distinct fragments of one ClientHello")
	}
	first, next := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
	a, b := scopedQUICFixtureAttempt(first, 1), scopedQUICFixtureAttempt(next, 2)
	continueReplay := make(chan struct{})
	next.afterWrite = func(data []byte) {
		if bytes.Equal(data, flight[0]) {
			select {
			case <-continueReplay:
			case <-next.closed:
			}
		}
	}
	c := scopedQUICFixtureConn(t, a, 3, func(_ context.Context, prior *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		if prior != a {
			t.Error("a backup reply permitted another retry")
			return nil, net.ErrClosed
		}
		return b, nil
	})
	addr := net.UDPAddrFromAddrPort(c.peer)
	for _, fragment := range flight {
		if _, err := c.WriteTo(fragment, addr); err != nil {
			t.Fatal(err)
		}
	}
	if got := scopedQUICFixtureTake(t, next.writes); !bytes.Equal(got, flight[0]) {
		t.Fatal("first backup fragment changed")
	}
	next.incoming <- scopedQUICFixtureRead{data: []byte("reply"), peer: addr}
	reply, _, _, err := c.WaitReadFrom()
	if err != nil || string(reply) != "reply" {
		t.Fatal("backup reply did not reach the client", err)
	}
	close(continueReplay)
	if got := scopedQUICFixtureTake(t, next.writes); !bytes.Equal(got, flight[1]) {
		t.Fatal("backup reply truncated the replay batch")
	}
	c.mu.Lock()
	pinned := c.pinned && c.active == b && c.timer == nil
	sample := b.ring.slots[0]
	if sample.UploadBytes != 0 || sample.UploadPackets != 0 || sample.DownloadPackets != 1 || sample.DownloadBytes != uint64(len(reply)) {
		t.Error("early matched reply or replay accounting", sample)
	}
	c.mu.Unlock()
	if !pinned {
		t.Fatal("early backup reply did not pin attempt 2")
	}
}

func TestRouteScopedUDPInitialDisarmsForAnotherQUICConnection(t *testing.T) {
	first, second := scopedQUICFixtureInitial(t), scopedQUICFixtureInitial(t)
	a, _ := sniffer.ClassifyQUICInitialForFallback(first)
	b, _ := sniffer.ClassifyQUICInitialForFallback(second)
	if a.Connection.Version != b.Connection.Version || a.Connection == b.Connection {
		t.Fatal("fixture must use two distinct connections of the same version")
	}
	socket := newScopedQUICFixtureSocket()
	attempt := scopedQUICFixtureAttempt(socket, 1)
	c := scopedQUICFixtureConn(t, attempt, 2, func(context.Context, *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		t.Error("different QUIC connections entered the same replay batch")
		return nil, net.ErrClosed
	})
	addr := net.UDPAddrFromAddrPort(c.peer)
	for _, want := range [][]byte{first, second} {
		if _, err := c.WriteTo(want, addr); err != nil {
			t.Fatal(err)
		}
		if got := scopedQUICFixtureTake(t, socket.writes); !bytes.Equal(got, want) {
			t.Fatal("original socket changed its datagram")
		}
	}
	c.mu.Lock()
	pinned := c.pinned && len(c.buffer) == 0 && c.timer == nil
	c.mu.Unlock()
	if !pinned {
		t.Fatal("new connection did not disarm replay")
	}
	socket.incoming <- scopedQUICFixtureRead{err: syscall.ECONNREFUSED}
	if _, _, err := c.ReadFrom(nil); !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatal("pinned association retried a read error", err)
	}
}

func TestRouteScopedUDPShutdownClosesAssociationBetweenTrackers(t *testing.T) {
	pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1})
	if err != nil {
		t.Fatal(err)
	}
	address := pool.Lookup("scope.example")
	mapping, err := pool.ObserveMapping(address)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := mapping.AcquirePin()
	if err != nil {
		t.Fatal(err)
	}
	defer pin.Release()
	first, next := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
	a, b := scopedQUICFixtureAttempt(first, 1), scopedQUICFixtureAttempt(next, 2)
	dialing := make(chan struct{})
	c := scopedQUICFixtureConn(t, a, 2, func(ctx context.Context, _ *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		close(dialing)
		<-ctx.Done()
		return b, nil // A late adapter return must still be closed without replay.
	})
	c.mappingPin = pin
	tracker := statistic.NewScopedUDPTracker(a.raw, c, statistic.DefaultManager, &C.Metadata{}, nil)
	a.io, a.tracker = tracker, tracker
	entry := &routeScopedUDPEntry{slot: routeScopedUDPSlot{source: t.Name()}, actor: &routeScopedProxy{}, sender: newPacketSender()}
	entry.connection.Store(c)
	if _, created := retainRouteScopedUDPEntry(entry); !created {
		t.Fatal("could not register logical association")
	}
	defer entry.remove()
	if _, err := c.WriteTo(scopedQUICFixtureInitial(t), net.UDPAddrFromAddrPort(c.peer)); err != nil {
		t.Fatal(err)
	}
	scopedQUICFixtureTake(t, dialing)
	if statistic.DefaultManager.Get(tracker.ID()) != nil {
		t.Fatal("previous egress tracker still live during the fallback gap")
	}
	CloseRouteScopedUDPAssociations()
	scopedQUICFixtureTake(t, next.closed)
	if len(next.writes) != 0 || !entry.closed.Load() || entry.sender.ctx.Err() == nil {
		t.Fatal("shutdown left a fallback replay or sender running")
	}
	if err := pool.FlushFakeIP(); err != nil {
		t.Fatal(err)
	}
	if got := pool.Lookup("other.example"); got != address {
		t.Fatal("the fake IP pin survived logical association shutdown", got)
	}
}

func TestCloseTrackedTransportKeepsTheReplacementUDPEgress(t *testing.T) {
	first, next := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
	a, b := scopedQUICFixtureAttempt(first, 1), scopedQUICFixtureAttempt(next, 2)
	c := scopedQUICFixtureConn(t, a, 2, nil)
	defer c.Close()
	for _, attempt := range []*routeScopedUDPAttempt{a, b} {
		tracker := statistic.NewScopedUDPTracker(attempt.raw, c, statistic.DefaultManager, &C.Metadata{}, nil)
		attempt.io, attempt.tracker = tracker, tracker
	}
	if err := a.closeSocket(); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.active = b
	c.mu.Unlock()

	if closed, err := CloseTrackedTransport(a.tracker); closed || err != nil || statistic.DefaultManager.Get(b.tracker.ID()) != b.tracker {
		t.Fatalf("old tracker affected its replacement: closed=%t err=%v", closed, err)
	}
	select {
	case <-next.closed:
		t.Fatal("old tracker closed the replacement socket")
	default:
	}
	if closed, err := CloseTrackedTransport(b.tracker); !closed || err != nil {
		t.Fatalf("active tracker failed to close its egress: closed=%t err=%v", closed, err)
	}
	scopedQUICFixtureTake(t, next.closed)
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

// Use the actual UDP receive queue for both receive APIs.
type scopedSamplingSocket struct {
	C.PacketConn
	socket *net.UDPConn
}

func (s scopedSamplingSocket) ReadFrom(data []byte) (int, net.Addr, error) {
	return s.socket.ReadFrom(data)
}
func (s scopedSamplingSocket) WriteTo(data []byte, a net.Addr) (int, error) {
	return s.socket.WriteTo(data, a)
}
func (s scopedSamplingSocket) WaitReadFrom() ([]byte, func(), net.Addr, error) {
	b := make([]byte, 4096)
	n, a, e := s.ReadFrom(b)
	return b[:n], nil, a, e
}
func (s scopedSamplingSocket) Close() error { return s.socket.Close() }

func TestRouteScopedUDPSamplerRealSocketsAndBothReceiveAPIs(t *testing.T) {
	socket := func() *net.UDPConn {
		s, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { s.Close() })
		s.SetDeadline(time.Now().Add(3 * time.Second))
		return s
	}
	client, peer, foreign := socket(), socket(), socket()
	a := scopedQUICFixtureAttempt(scopedSamplingSocket{socket: client}, 1)
	a.association.peer = peer.LocalAddr().(*net.UDPAddr).AddrPort()
	c := scopedQUICFixtureConn(t, a, 1, nil)
	if _, e := c.WriteTo([]byte("first"), peer.LocalAddr()); e != nil {
		t.Fatal(e)
	}
	buf := make([]byte, 4096)
	if n, _, e := peer.ReadFrom(buf); e != nil || string(buf[:n]) != "first" {
		t.Fatal(n, e)
	}
	for _, p := range []struct {
		s    *net.UDPConn
		size int
		wait bool
	}{{foreign, 120, false}, {peer, 900, false}, {peer, 1300, true}} {
		if _, e := p.s.WriteTo(make([]byte, p.size), client.LocalAddr()); e != nil {
			t.Fatal(e)
		}
		if p.wait {
			data, put, _, e := c.WaitReadFrom()
			if put != nil {
				put()
			}
			if len(data) != p.size || e != nil {
				t.Fatal(len(data), e)
			}
		} else if n, _, e := c.ReadFrom(buf); n != p.size || e != nil {
			t.Fatal(n, e)
		}
	}
	if _, e := peer.WriteTo(make([]byte, 1100), client.LocalAddr()); e != nil {
		t.Fatal(e)
	}
	if n, _, e := c.ReadFrom(buf[:1000]); e != nil || n != 1000 {
		t.Fatal("truncated read changed packet API", n, e)
	}
	if _, e := c.WriteTo(nil, peer.LocalAddr()); e != nil {
		t.Fatal(e)
	}
	if n, _, e := peer.ReadFrom(buf); e != nil || n != 0 {
		t.Fatal("empty upload", n, e)
	}
	if _, e := peer.WriteTo(nil, client.LocalAddr()); e != nil {
		t.Fatal(e)
	}
	if n, _, e := c.ReadFrom(buf); e != nil || n != 0 {
		t.Fatal("empty download", n, e)
	}
	slot := a.ring.slots[0]
	if slot.UploadBytes != 5 || slot.UploadPackets != 2 || slot.DownloadBytes != 2200 || slot.DownloadPackets != 3 {
		t.Fatal(slot)
	}
	if v := a.ring.completed(a.ring.start.Add(999 * time.Millisecond)); len(v) != 0 {
		t.Fatal("partial close tail", v)
	}
	got := a.ring.completed(a.ring.start.Add(time.Second))
	if len(got) != 1 || got[0] != slot {
		t.Fatal(got)
	}
}
func TestRouteScopedUDPRingRolloverSnapshotsAndGaps(t *testing.T) {
	start := time.Now()
	r := routeScopedUDPRing{start: start}
	var before []RouteScopedUDPWindow
	for i := 0; i <= 12; i++ {
		at := start.Add(time.Duration(i) * time.Second)
		snapshot := r.completed(at)
		if i == 8 {
			before = snapshot
		}
		if i != 9 {
			r.record(at, 900+i, false)
		}
	}
	after := r.completed(start.Add(13 * time.Second))
	if len(before) != 8 || before[0].Sequence != 1 || before[7].Sequence != 8 || len(after) != 8 {
		t.Fatal(before, after)
	}
	for _, w := range after {
		if w.Sequence == 10 || w.Elapsed != time.Second || w.DownloadPackets != 1 {
			t.Fatal(w)
		}
	}
	if after[len(after)-1].Sequence != 13 || before[0].DownloadBytes != 900 {
		t.Fatal("detached rollover snapshot", before, after)
	}
}

type scopedPartialWriteSocket struct {
	*scopedQUICFixtureSocket
	partial bool
}

func (s scopedPartialWriteSocket) WriteTo(b []byte, a net.Addr) (int, error) {
	n, err := s.scopedQUICFixtureSocket.WriteTo(b, a)
	if s.partial {
		return n - 1, err
	}
	return n, err
}
func TestRouteScopedUDPEarlyReplyCommitsOnlyAfterFullWrite(t *testing.T) {
	for _, partial := range []bool{false, true} {
		raw := newScopedQUICFixtureSocket()
		release := make(chan struct{})
		raw.afterWrite = func([]byte) { <-release }
		a := scopedQUICFixtureAttempt(scopedPartialWriteSocket{raw, partial}, 1)
		c := scopedQUICFixtureConn(t, a, 1, nil)
		addr := net.UDPAddrFromAddrPort(c.peer)
		written := make(chan error, 1)
		go func() { _, e := c.WriteTo([]byte("send"), addr); written <- e }()
		scopedQUICFixtureTake(t, raw.writes)
		raw.incoming <- scopedQUICFixtureRead{data: []byte("reply"), peer: addr}
		data, _, _, e := c.WaitReadFrom()
		close(release)
		if e != nil || string(data) != "reply" || scopedQUICFixtureTake(t, written) != nil {
			t.Fatal("early reply failed", e)
		}
		slot := a.ring.slots[0]
		if partial {
			if slot.Sequence != 0 || a.association.MatchedOutcome() != nil {
				t.Fatal("partial write published sample", slot)
			}
		} else if slot.UploadPackets != 1 || slot.DownloadPackets != 1 || slot.UploadBytes != 4 || slot.DownloadBytes != 5 || a.association.MatchedOutcome() == nil {
			t.Fatal("lost early reply", slot)
		}
	}
}

func TestSelectorCutoffDuringScopedUDPFallback(t *testing.T) {
	first, next := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
	a, b := scopedQUICFixtureAttempt(first, 1), scopedQUICFixtureAttempt(next, 2)
	swapping, release := make(chan struct{}), make(chan struct{})
	c := scopedQUICFixtureConn(t, a, 2, func(ctx context.Context, prior *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		close(swapping)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return b, nil
		}
	})
	defer c.Close()
	c.track = func(attempt *routeScopedUDPAttempt) bool {
		tracker := statistic.NewScopedUDPTracker(attempt.raw, c, statistic.DefaultManager, &C.Metadata{}, nil)
		attempt.io, attempt.tracker = tracker, tracker
		return true
	}
	c.track(a)
	old := a.tracker
	if _, err := c.WriteTo(scopedQUICFixtureInitial(t), net.UDPAddrFromAddrPort(c.peer)); err != nil {
		t.Fatal(err)
	}
	scopedQUICFixtureTake(t, swapping)
	result := make(chan bool, 1)
	go func() { closed, _ := CloseTrackedTransport(old); result <- closed }()
	close(release)
	if <-result {
		t.Fatal("cutoff counted an egress already retired by fallback")
	}
	scopedQUICFixtureTake(t, next.writes)
	select {
	case <-next.closed:
		t.Fatal("cutoff closed the replacement")
	default:
	}
}

func TestRouteScopedUDPShortTrialCannotMintAFullTimeout(t *testing.T) {
	initial := scopedQUICFixtureInitial(t)
	first, second, third := newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket(), newScopedQUICFixtureSocket()
	a, b, d := scopedQUICFixtureAttempt(first, 1), scopedQUICFixtureAttempt(second, 2), scopedQUICFixtureAttempt(third, 3)
	c := scopedQUICFixtureConn(t, a, 3, func(_ context.Context, prior *routeScopedUDPAttempt) (*routeScopedUDPAttempt, error) {
		if prior.association.ClosedAtUnixMS() == 0 {
			t.Error("attempts overlapped")
		}
		if prior == a {
			return b, nil
		}
		return d, nil
	})
	c.challengerWait = 10 * time.Millisecond
	fast, timers, setup, replies := reviews.udpRescueEarly.Load(), reviews.udpRescueTimers.Load(), reviews.udpRescueSetups.Load(), reviews.udpRescueReplies.Load()
	addr := net.UDPAddrFromAddrPort(scopedQUICFixturePeer)
	if _, err := c.WriteTo(initial, addr); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []*scopedQUICFixtureSocket{first, second, third} {
		if !bytes.Equal(scopedQUICFixtureTake(t, raw.writes), initial) {
			t.Fatal("unexpected flight")
		}
	}
	third.incoming <- scopedQUICFixtureRead{data: []byte("answer"), peer: addr}
	if _, _, err := c.ReadFrom(make([]byte, 200)); err != nil {
		t.Fatal(err)
	}
	if a.association.QUICInitialTimeoutOutcome() != nil || b.association.QUICInitialTimeoutOutcome() == nil || d.association.MatchedOutcome() == nil {
		t.Fatal("wrong branch classified as a timeout")
	}
	if reviews.udpRescueEarly.Load() != fast+1 || reviews.udpRescueTimers.Load() != timers+2 || reviews.udpRescueSetups.Load() != setup+2 || reviews.udpRescueReplies.Load() != replies+1 {
		t.Fatal("stages counted more than once")
	}
}
