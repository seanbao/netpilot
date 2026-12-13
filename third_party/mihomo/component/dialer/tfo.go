package dialer

import (
	"context"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/net/deadline"
	"github.com/metacubex/tfo-go"
)

var DisableTFO = false

type tfoConn struct {
	mu       sync.RWMutex
	conn     net.Conn
	closed   bool
	dialOnce sync.Once
	dialed   chan struct{}
	dialErr  error
	cancel   context.CancelFunc
	ctx      context.Context
	dialFn   func(ctx context.Context, earlyData []byte) (net.Conn, error)

	readDeadline, writeDeadline time.Time
	readWait, writeWait         deadline.PipeDeadline
}

func newTFOConn(ctx context.Context, cancel context.CancelFunc, dialFn func(context.Context, []byte) (net.Conn, error)) *tfoConn {
	return &tfoConn{
		ctx:       ctx,
		cancel:    cancel,
		dialFn:    dialFn,
		dialed:    make(chan struct{}),
		readWait:  deadline.MakePipeDeadline(),
		writeWait: deadline.MakePipeDeadline(),
	}
}

func (c *tfoConn) state() (net.Conn, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.conn, c.closed
}

// The first writer owns the early bytes. A cancellation during the dial
// either closes the published socket or makes the writer close its late return.
func (c *tfoConn) dial(earlyData []byte) (first bool, err error) {
	expired := c.writeWait.Wait()
	select {
	case <-expired:
		// No bytes have been offered for this write. A later deadline can retry it.
		return false, os.ErrDeadlineExceeded
	default:
	}
	c.dialOnce.Do(func() {
		first = true
		defer close(c.dialed)
		ctx, cancel := context.WithCancel(c.ctx)
		defer cancel()
		go func() {
			select {
			case <-expired:
				cancel()
			case <-ctx.Done():
			}
		}()
		conn, err := c.dialFn(ctx, earlyData)
		c.mu.Lock()
		if c.closed {
			err = io.ErrClosedPipe
		} else {
			select {
			case <-expired:
				err = os.ErrDeadlineExceeded
			default:
			}
		}
		// Transfer the latest deadlines before publishing the socket to readers or writers.
		if err == nil && !c.readDeadline.IsZero() {
			err = conn.SetReadDeadline(c.readDeadline)
		}
		if err == nil && !c.writeDeadline.IsZero() {
			err = conn.SetWriteDeadline(c.writeDeadline)
		}
		if err == nil {
			c.conn = conn
		}
		c.dialErr = err
		c.readWait.Set(time.Time{})
		c.writeWait.Set(time.Time{})
		c.mu.Unlock()
		if err != nil && conn != nil {
			_ = conn.Close()
		}
	})
	return first, c.dialErr
}

func (c *tfoConn) Dial(earlyData []byte) error {
	_, err := c.dial(earlyData)
	return err
}

func (c *tfoConn) Read(b []byte) (int, error) {
	conn, closed := c.state()
	if closed {
		return 0, io.ErrClosedPipe
	}
	if conn == nil {
		select {
		case <-c.readWait.Wait():
			return 0, os.ErrDeadlineExceeded
		case <-c.ctx.Done():
			return 0, io.ErrUnexpectedEOF
		case <-c.dialed:
			if c.dialErr != nil {
				return 0, c.dialErr
			}
			conn, _ = c.state()
		}
	}
	return conn.Read(b)
}

func (c *tfoConn) Write(b []byte) (int, error) {
	conn, closed := c.state()
	if closed {
		return 0, io.ErrClosedPipe
	}
	if conn == nil {
		first, err := c.dial(b)
		if err != nil {
			return 0, err
		}
		if first {
			return len(b), nil
		}
		conn, _ = c.state()
	}
	return conn.Write(b)
}

func (c *tfoConn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	conn := c.conn
	c.readWait.Set(time.Time{})
	c.writeWait.Set(time.Time{})
	c.mu.Unlock()
	c.cancel()
	if conn != nil {
		return conn.Close()
	}
	return nil
}

func (c *tfoConn) LocalAddr() net.Addr {
	if conn, _ := c.state(); conn != nil {
		return conn.LocalAddr()
	}
	return &net.TCPAddr{}
}

func (c *tfoConn) RemoteAddr() net.Addr {
	if conn, _ := c.state(); conn != nil {
		return conn.RemoteAddr()
	}
	return &net.TCPAddr{}
}

func (c *tfoConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	if c.conn != nil {
		return c.conn.SetDeadline(t)
	}
	c.readDeadline, c.writeDeadline = t, t
	c.readWait.Set(t)
	c.writeWait.Set(t)
	return nil
}

func (c *tfoConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	if c.conn != nil {
		return c.conn.SetReadDeadline(t)
	}
	c.readDeadline = t
	c.readWait.Set(t)
	return nil
}

func (c *tfoConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	if c.conn != nil {
		return c.conn.SetWriteDeadline(t)
	}
	c.writeDeadline = t
	c.writeWait.Set(t)
	return nil
}

func (c *tfoConn) Upstream() any {
	conn, _ := c.state()
	return conn
}

func (c *tfoConn) NeedAdditionalReadDeadline() bool { return c.NeedHandshake() }

func (c *tfoConn) NeedHandshake() bool {
	conn, _ := c.state()
	return conn == nil
}

func (c *tfoConn) ReaderReplaceable() bool { return !c.NeedHandshake() }
func (c *tfoConn) WriterReplaceable() bool { return !c.NeedHandshake() }

func dialTFO(ctx context.Context, netDialer net.Dialer, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultTCPTimeout)
	dialer := tfo.Dialer{Dialer: netDialer, DisableTFO: false}
	return newTFOConn(ctx, cancel, func(ctx context.Context, earlyData []byte) (net.Conn, error) {
		return dialer.DialContext(ctx, network, address, earlyData)
	}), nil
}
