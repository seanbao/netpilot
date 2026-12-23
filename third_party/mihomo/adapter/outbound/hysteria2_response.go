package outbound

import (
	"context"
	"errors"
	"io"
	"net"
	"reflect"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"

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
	negative := n == 1 && err == nil && status[0] == 1 && completeHysteria2Response(c.hysteria2ResponseStream, 1)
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

// Match sing-quic's message and padding bounds. Peek uses
// the stream's existing deadline and never consumes bytes. No payload is
// inspected, and no message or padding is retained.
func completeHysteria2Response(s hysteria2ResponseStream, status byte) bool {
	const maxMessage, maxPadding = 2048, 4096
	var frame [1 + 8 + maxMessage + 8 + maxPadding]byte
	peek := func(end int) bool {
		n, err := s.Peek(frame[:end])
		return err == nil && n == end && frame[0] == status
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

// Only the private race coordinator calls this on a newly opened stream.
// In the pinned sing-quic client the first empty Write emits just the
// Hysteria2 target request. Peek requires a complete affirmative response,
// leaving both control header and application data for the usual Read.
func (c *scopedHysteria2Conn) prepareConnect(ctx context.Context, current func() bool) error {
	deadline, bounded := ctx.Deadline()
	if !bounded || !time.Now().Before(deadline) || current == nil || !current() || ctx.Err() != nil ||
		c.Context().Err() != nil || !c.NeedHandshake() || !c.started.CompareAndSwap(false, true) {
		return C.ErrScopedExecutionRevoked
	}
	if err := c.SetDeadline(deadline); err != nil {
		return err
	}
	// A cancelled competitor must also interrupt a suspended Peek. This
	// stream is still private and no other reader or writer is allowed.
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = c.SetDeadline(time.Now()); close(interrupted) })
	stopped := false
	defer func() {
		if !stopped && !stop() {
			<-interrupted
		}
	}()
	if !current() || ctx.Err() != nil {
		return C.ErrScopedExecutionRevoked
	}
	n, err := c.Write(nil)
	if err != nil {
		return err
	}
	if n != 0 || c.NeedHandshake() || !completeHysteria2Response(c.hysteria2ResponseStream, 0) {
		if err = ctx.Err(); err != nil {
			return err
		}
		return errors.New("Hysteria2 CONNECT not acknowledged")
	}
	stopped = stop()
	if !stopped || ctx.Err() != nil || !time.Now().Before(deadline) || c.Context().Err() != nil || !current() {
		return C.ErrScopedExecutionRevoked
	}
	return c.SetDeadline(time.Time{})
}

// An arbitrary ScopedExecutionGuard cannot request a protocol-only write.
// Only the private tunnel actor can receive the unexported preparation
// callback. It must check its own independent context and grant as well.
func actualHysteria2Owner(g C.ScopedExecutionGuard) bool {
	t := reflect.TypeOf(g)
	return t != nil && t.Kind() == reflect.Pointer && t.Elem().PkgPath() == "github.com/metacubex/mihomo/tunnel" && t.Elem().Name() == "routeScopedProxy"
}
