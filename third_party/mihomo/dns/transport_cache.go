package dns

import (
	"context"
	"sync"
	"sync/atomic"
)

// A resolver can have many simultaneous queries but needs only one transport.
// Never hold mu across a dial, a probe, or transport cleanup. A network reset
// must be able to cancel the dial and let the next network start immediately.
type transportCache[T any] struct {
	generation atomic.Uint64
	mu         sync.Mutex
	current    *T
	closed     bool
	opening    chan struct{}
	cancel     context.CancelFunc
	slots      chan struct{}
}

func (c *transportCache[T]) get(ctx context.Context, generation uint64, open func(context.Context) (*T, error), dispose func(*T) error) (*T, bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		c.mu.Lock()
		if c.closed || generation != c.generation.Load() {
			c.mu.Unlock()
			return nil, false, context.Canceled
		}
		if cached := c.current; cached != nil {
			c.mu.Unlock()
			return cached, true, nil
		}
		if done := c.opening; done != nil {
			c.mu.Unlock()
			select {
			case <-done:
				continue
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
		}

		// Allow one replaced dial to unwind. Even a dialer slow to honor
		// cancellation cannot accumulate work across repeated network changes.
		if c.slots == nil {
			c.slots = make(chan struct{}, 2)
		}
		dialCtx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		c.opening, c.cancel = done, cancel
		c.mu.Unlock()

		var conn *T
		var err error
		select {
		case c.slots <- struct{}{}:
			if err = dialCtx.Err(); err == nil {
				conn, err = open(dialCtx)
			}
			<-c.slots
		case <-dialCtx.Done():
			err = dialCtx.Err()
		}
		cancel()

		c.mu.Lock()
		if c.opening != done {
			err = context.Canceled // detached during setup
		} else {
			c.opening, c.cancel = nil, nil
			if err == nil {
				c.current = conn
			}
			close(done)
		}
		c.mu.Unlock()
		if err != nil && conn != nil {
			_ = dispose(conn)
			conn = nil
		}
		return conn, false, err
	}
}

func (c *transportCache[T]) detach(permanent bool) *T {
	c.mu.Lock()
	c.generation.Add(1)
	c.closed = c.closed || permanent
	old, cancel := c.current, c.cancel
	c.current, c.cancel = nil, nil
	if c.opening != nil {
		close(c.opening)
		c.opening = nil
	}
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return old
}

// An error from a retired transport must not evict its replacement or
// invalidate the replacement's QUIC token store.
func (c *transportCache[T]) remove(failed *T, resetTokens func()) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if failed == nil || c.current != failed {
		return false
	}
	c.current = nil
	if resetTokens != nil {
		resetTokens()
	}
	return true
}
