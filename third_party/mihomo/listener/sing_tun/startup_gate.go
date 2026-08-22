package sing_tun

import (
	"context"
	"errors"
	"sync"

	tun "github.com/metacubex/sing-tun"
)

var ErrStartupDispatchAborted = errors.New("TUN startup dispatch aborted")

// StartupDispatchGate is a one-shot dispatch barrier, not a payload queue or
// source/route capability. The startup owner releases it only after its exact
// original context is bound and its operations lock is no longer held.
// A nil gate preserves the ordinary constructor's immediately-ready behavior.
type StartupDispatchGate struct {
	mu       sync.Mutex
	wake     chan struct{}
	released bool
	aborted  bool
}

func NewStartupDispatchGate() *StartupDispatchGate {
	return &StartupDispatchGate{wake: make(chan struct{})}
}

func (g *StartupDispatchGate) wakeLocked() chan struct{} {
	if g.wake == nil {
		g.wake = make(chan struct{})
	}
	return g.wake
}

// Release cannot revive an aborted listener. The owner must not call Release
// from beforeStart: first finish startup/GC, unlock, then release dispatch.
func (g *StartupDispatchGate) Release() bool {
	if g == nil {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.aborted || g.released {
		return false
	}
	g.released = true
	close(g.wakeLocked())
	return true
}

// Abort also withdraws a previously released gate for every future dispatch.
// It does not migrate/replay payloads or attempt to close established streams.
func (g *StartupDispatchGate) Abort() {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.aborted {
		g.aborted = true
		if !g.released {
			close(g.wakeLocked())
		}
	}
}

func (g *StartupDispatchGate) Wait(ctx context.Context) error {
	if g == nil {
		return nil
	}
	if ctx == nil {
		return errors.New("TUN startup dispatch context is missing")
	}
	g.mu.Lock()
	if g.aborted {
		g.mu.Unlock()
		return ErrStartupDispatchAborted
	}
	wake := g.wakeLocked()
	released := g.released
	g.mu.Unlock()
	if !released {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wake:
		}
	}
	g.mu.Lock()
	aborted := g.aborted
	g.mu.Unlock()
	if aborted {
		return ErrStartupDispatchAborted
	}
	return ctx.Err()
}

func invokeStartupHook(l *Listener, hook func(*Listener) error) (err error) {
	if hook == nil {
		return nil
	}
	defer func() {
		if recover() != nil {
			err = errors.New("TUN startup callback panicked")
		}
	}()
	return hook(l)
}

// Called only after the actual interface and stack have been constructed.
// Retain the stack before Start so factory rollback can see partial startup.
// The tagged failure helper additionally covers pinned Mixed.Close's skipped
// System cleanup; generic/nil-gate construction retains its original behavior.
func (l *Listener) startConstructedStack(stack tun.Stack, hook func(*Listener) error) (err error) {
	if l.startupGate != nil {
		defer func() {
			if recover() != nil {
				err = errors.New("TUN gated stack startup panicked")
			}
			if err != nil {
				err = errors.Join(err, closeFailedGatedStackSystem(stack))
			}
		}()
	}
	l.tunStack = stack
	if err := invokeStartupHook(l, hook); err != nil {
		return err
	}
	if l.closed.Load() {
		return ErrStartupDispatchAborted
	}
	return stack.Start()
}
