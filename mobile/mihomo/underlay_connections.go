package mihomo

import (
	"context"
	"errors"
	"io"
	"reflect"
	"sync"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// UnderlayConnectionCutoff belongs to one native TUN and uses the same monotonic clock as the
// live TCP and UDP trackers. Android captures it with outbound route admission suspended.
type UnderlayConnectionCutoff struct {
	tun    io.Closer
	before time.Time
}

func CaptureUnderlayConnectionCutoff() *UnderlayConnectionCutoff {
	state.mu.RLock()
	defer state.mu.RUnlock()
	if state.tun == nil || !reflect.TypeOf(state.tun).Comparable() {
		return nil
	}
	return &UnderlayConnectionCutoff{tun: state.tun, before: time.Now()}
}

var (
	underlayCloseWorker sync.Mutex
	errUnderlayRetired  = errors.New("underlay recovery TUN retired")
	errUnderlayBusy     = errors.New("underlay recovery close in progress")
	errUnderlayClose    = errors.New("underlay recovery connection close failed")
)

func (c *UnderlayConnectionCutoff) current() bool {
	state.mu.RLock()
	defer state.mu.RUnlock()
	return c != nil && c.tun != nil && state.tun == c.tun
}

// CloseStaleConnections closes only live trackers older than the cutover. Fresh transport and
// DNS/FakeIP state are independent of tracker removal. A slow adapter close may finish after the
// caller's deadline. Keep the worker claimed until it returns and stop before the next tracker.
func (c *UnderlayConnectionCutoff) CloseStaleConnections() (int32, error) {
	return c.closeStaleConnections(statistic.DefaultManager, time.Second)
}

func (c *UnderlayConnectionCutoff) closeStaleConnections(manager *statistic.Manager, timeout time.Duration) (int32, error) {
	if !c.current() {
		return 0, errUnderlayRetired
	}
	if !underlayCloseWorker.TryLock() {
		return 0, errUnderlayBusy
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	type outcome struct {
		closed int32
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result := outcome{}
		manager.Range(func(tracker statistic.Tracker) bool {
			if ctx.Err() != nil {
				return false
			}
			if !tracker.Info().Start.Before(c.before) {
				return true
			}
			if !c.current() {
				result.err = errUnderlayRetired
				return false
			}
			closed, err := tunnel.CloseTrackedTransport(tracker)
			if err != nil {
				result.err = errUnderlayClose
			} else if closed {
				result.closed++
			}
			return true
		})
		underlayCloseWorker.Unlock()
		done <- result
	}()
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case result := <-done:
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		return result.closed, result.err
	}
}
