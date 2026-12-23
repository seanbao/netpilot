package outbound

import (
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"

	"github.com/metacubex/quic-go"
	"github.com/metacubex/quic-go/quicvarint"
)

// sing-quic opens a stream before the egress has accepted CONNECT. Its
// client reads the proxy response on the first Read, and a negative reply
// returns an untyped error containing remote text. Keep that text opaque.
// Only scoped streams expose a one-shot, stream-bound control observation.
type hysteria2ResponseStream interface {
	net.Conn
	NeedHandshake() bool
	Peek([]byte) (int, error)
	StreamID() quic.StreamID
	Context() context.Context
}

type scopedHysteria2Conn struct {
	hysteria2ResponseStream
	started atomic.Bool
}

type hysteria2Refusal struct {
	error
	stream quic.StreamID
}

func (r *hysteria2Refusal) Unwrap() error                         { return r.error }
func (r *hysteria2Refusal) Hysteria2RefusalStream() quic.StreamID { return r.stream }

func (c *scopedHysteria2Conn) Read(p []byte) (int, error) {
	if c.started.Load() || !c.started.CompareAndSwap(false, true) {
		return c.hysteria2ResponseStream.Read(p)
	}
	var status [1]byte
	n, err := c.Peek(status[:])
	negative := n == 1 && err == nil && status[0] == 1 && completeHysteria2Refusal(c.hysteria2ResponseStream)
	n, err = c.hysteria2ResponseStream.Read(p)
	if negative && n == 0 && err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) &&
		!errors.Is(err, net.ErrClosed) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		var networkError net.Error
		var reset *quic.StreamError
		if !errors.As(err, &networkError) && !errors.As(err, &reset) {
			return 0, &hysteria2Refusal{error: err, stream: c.StreamID()}
		}
	}
	return n, err
}

// Only a negative status requires checking the rest of the Hysteria2 TCP
// response frame. Match sing-quic's message and padding bounds. Peek uses
// the stream's existing deadline and never consumes bytes. No payload is
// inspected, and no message or padding is retained.
func completeHysteria2Refusal(s hysteria2ResponseStream) bool {
	const maxMessage, maxPadding = 2048, 4096
	var frame [1 + 8 + maxMessage + 8 + maxPadding]byte
	peek := func(end int) bool {
		n, err := s.Peek(frame[:end])
		return err == nil && n == end && frame[0] == 1
	}
	offset := 1
	for _, limit := range [...]uint64{maxMessage, maxPadding} {
		if !peek(offset + 1) {
			return false
		}
		size := 1 << (frame[offset] >> 6)
		if size > 1 && !peek(offset+size) {
			return false
		}
		value, _, err := quicvarint.Parse(frame[offset : offset+size])
		if err != nil || value > limit {
			return false
		}
		offset += size + int(value)
	}
	return peek(offset)
}
