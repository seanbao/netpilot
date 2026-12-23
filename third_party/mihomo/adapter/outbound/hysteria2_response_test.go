package outbound

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"testing"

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
