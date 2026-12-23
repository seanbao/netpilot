package outbound

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/quicvarint"
)

type refusalTestStream struct {
	hysteria2ResponseStream
	frame        []byte
	readErr      error
	readBody     []byte
	reads, peeks int
}

func (s *refusalTestStream) StreamID() quic.StreamID { return 12 }
func (s *refusalTestStream) Peek(p []byte) (int, error) {
	s.peeks++
	n := copy(p, s.frame)
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
func (s *refusalTestStream) Read(p []byte) (int, error) {
	s.reads++
	return copy(p, s.readBody), s.readErr
}

func refusalFrame(message, padding int) []byte {
	b := quicvarint.Append([]byte{1}, uint64(message))
	b = append(b, make([]byte, message)...)
	b = quicvarint.Append(b, uint64(padding))
	return append(b, make([]byte, padding)...)
}

func TestScopedHysteria2RetainsOnlyCompleteNegativeFrames(t *testing.T) {
	opaque := errors.New("arbitrary remote text")
	good := refusalFrame(97, 120)
	cases := []struct {
		name string
		wire []byte
		err  error
		want bool
	}{
		{"negative", good, opaque, true},
		{"empty", refusalFrame(0, 0), opaque, true},
		{"limits", refusalFrame(2048, 4096), opaque, true},
		{"success", []byte{0, 0, 0}, errors.New("remote error: forged"), false},
		{"reserved", []byte{2, 0, 0}, opaque, false},
		{"no_frame", nil, opaque, false},
		{"missing_length", []byte{1}, opaque, false},
		{"incomplete_varint", []byte{1, 0xc0, 1}, opaque, false},
		{"truncated_message", []byte{1, 3, 1, 2}, opaque, false},
		{"missing_padding_length", []byte{1, 1, 0}, opaque, false},
		{"truncated_padding", good[:len(good)-1], opaque, false},
		{"overlong_message", refusalFrame(2049, 0), opaque, false},
		{"overlong_padding", refusalFrame(0, 4097), opaque, false},
		{"no_error", good, nil, false},
		{"cancelled", good, context.Canceled, false},
		{"closed", good, net.ErrClosed, false},
		{"eof", good, io.EOF, false},
		{"short", good, io.ErrUnexpectedEOF, false},
		{"deadline", good, os.ErrDeadlineExceeded, false},
		{"reset", good, &quic.StreamError{Remote: true, StreamID: 12, ErrorCode: 1}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &refusalTestStream{frame: tc.wire, readErr: tc.err}
			c := &scopedHysteria2Conn{hysteria2ResponseStream: s}
			n, err := c.Read(make([]byte, 8))
			var marker *hysteria2Refusal
			if n != 0 || !errors.Is(err, tc.err) || errors.As(err, &marker) != tc.want || marker != nil && marker.Hysteria2RefusalStream() != 12 || s.reads != 1 {
				t.Fatalf("unexpected result: %d %T, reads=%d", n, err, s.reads)
			}
			peeks := s.peeks
			s.frame = good
			s.readErr = opaque
			if _, err = c.Read(make([]byte, 8)); s.peeks != peeks || s.reads != 2 || err != opaque {
				t.Fatal("second read reinterpreted as a proxy response")
			}
		})
	}
}

func TestScopedHysteria2BodyPreserved(t *testing.T) {
	payload := refusalFrame(12, 64)
	for _, frame := range [][]byte{{0, 0, 0}, refusalFrame(2, 3)} {
		s := &refusalTestStream{frame: frame, readErr: io.EOF, readBody: payload}
		c := &scopedHysteria2Conn{hysteria2ResponseStream: s}
		p := make([]byte, len(payload))
		n, err := c.Read(p)
		if err != io.EOF || n != len(p) || !bytes.Equal(p, payload) || s.reads != 1 || frame[0] == 0 && s.peeks != 1 {
			t.Fatalf("application read changed, n=%d err=%v peeks=%d", n, err, s.peeks)
		}
	}
}

type openingHysteriaStream struct {
	refusalTestStream
	writeCount, outgoing int
	deadline             time.Time
	block                bool
	interrupt            chan struct{}
	mu                   sync.Mutex
}

func (s *openingHysteriaStream) Context() context.Context { return context.Background() }
func (s *openingHysteriaStream) NeedHandshake() bool      { return s.writeCount == 0 }
func (s *openingHysteriaStream) Write(p []byte) (int, error) {
	s.writeCount++
	s.outgoing += len(p)
	return len(p), nil
}
func (s *openingHysteriaStream) SetDeadline(t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deadline = t
	if s.interrupt != nil && !t.IsZero() && !time.Now().Before(t) {
		select {
		case <-s.interrupt:
		default:
			close(s.interrupt)
		}
	}
	return nil
}
func (s *openingHysteriaStream) Peek(p []byte) (int, error) {
	if s.block {
		<-s.interrupt
		return 0, context.Canceled
	}
	return s.refusalTestStream.Peek(p)
}

func TestScopedHysteria2OnlyAcceptsFreshAffirmativeConnect(t *testing.T) {
	for _, mode := range []string{"ordinary", "bound", "negative", "reserved", "missing message", "partial padding", "large message", "large padding", "cancelled", "unbounded", "already written", "withdrawn", "retired after peek", "expires"} {
		t.Run(mode, func(t *testing.T) {
			s := &openingHysteriaStream{}
			s.frame = refusalFrame(88, 176)
			s.frame[0] = 0
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			calls := 0
			current := func() bool { calls++; return mode != "withdrawn" && (mode != "retired after peek" || calls < 3) }
			switch mode {
			case "bound":
				s.frame = refusalFrame(2048, 4096)
				s.frame[0] = 0
			case "negative":
				s.frame[0] = 1
			case "reserved":
				s.frame[0] = 7
			case "missing message":
				s.frame = s.frame[:9]
			case "partial padding":
				s.frame = s.frame[:len(s.frame)-1]
			case "large message":
				s.frame = refusalFrame(2049, 0)
				s.frame[0] = 0
			case "large padding":
				s.frame = refusalFrame(0, 4097)
				s.frame[0] = 0
			case "cancelled":
				cancel()
			case "unbounded":
				ctx = context.Background()
			case "already written":
				s.writeCount = 1
			case "expires":
				s.block = true
				s.interrupt = make(chan struct{})
				var finish context.CancelFunc
				ctx, finish = context.WithTimeout(t.Context(), 25*time.Millisecond)
				defer finish()
			}
			c := &scopedHysteria2Conn{hysteria2ResponseStream: s}
			ok := mode == "ordinary" || mode == "bound"
			if err := c.prepareConnect(ctx, current); (err == nil) != ok || s.outgoing != 0 || s.reads != 0 || s.writeCount > 1 {
				t.Fatal("incorrect acceptance or unexpected data", err, s.reads, s.outgoing, s.writeCount)
			}
			if mode == "cancelled" || mode == "unbounded" || mode == "withdrawn" {
				if s.writeCount != 0 {
					t.Fatal("unauthorized write")
				}
			}
			if ok {
				if s.writeCount != 1 || !s.deadline.IsZero() {
					t.Fatal("not one control request or retained deadline")
				}
				if c.prepareConnect(ctx, current) == nil || s.writeCount != 1 {
					t.Fatal("reused active stream")
				}
				s.readBody = []byte("payload")
				old := s.peeks
				p := make([]byte, 12)
				n, err := c.Read(p)
				if err != nil || string(p[:n]) != "payload" || s.peeks != old {
					t.Fatal("body consumed by preparation")
				}
			}
		})
	}
}
