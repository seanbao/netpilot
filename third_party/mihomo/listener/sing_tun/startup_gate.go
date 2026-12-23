package sing_tun

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	tun "github.com/metacubex/sing-tun"
)

var ErrStartupDispatchAborted = errors.New("TUN startup dispatch aborted")

// StartupDispatchGate is a one-shot dispatch barrier, not a payload queue or
// source/route capability. The startup owner releases it only after its exact
// original context is bound and its operations lock is no longer held.
// A nil gate preserves the ordinary constructor's immediately-ready behavior.
type StartupDispatchGate struct {
	state    atomic.Uint32
	initWake sync.Once
	wake     chan struct{}
	handoff  atomic.Pointer[UnderlayHandoff]
	dns      atomic.Pointer[dnsGeneration]
	waiters  atomic.Int32
}

const (
	dispatchPending uint32 = iota
	dispatchReleased
	dispatchAborted
)

func NewStartupDispatchGate() *StartupDispatchGate {
	return new(StartupDispatchGate)
}

// Only startup waiters and the first transition out of pending need a
// channel. Keep the zero value valid and the per-packet path read-only.
func (g *StartupDispatchGate) signal() chan struct{} {
	g.initWake.Do(func() { g.wake = make(chan struct{}) })
	return g.wake
}

// Release cannot revive an aborted listener. The owner must not call Release
// from beforeStart: first finish startup/GC, unlock, then release dispatch.
func (g *StartupDispatchGate) Release() bool {
	if g == nil {
		return true
	}
	if g.dns.Load() == nil {
		first := newDNSGeneration()
		if !g.dns.CompareAndSwap(nil, first) {
			first.cancel()
		}
	}
	if !g.state.CompareAndSwap(dispatchPending, dispatchReleased) {
		return false
	}
	close(g.signal())
	return true
}

// Exactly one transition owns the wake. Abort can still retire a released
// listener without ever closing the same channel twice.
func (g *StartupDispatchGate) Abort() {
	if g == nil {
		return
	}
	if g.state.Swap(dispatchAborted) == dispatchPending {
		close(g.signal())
	}
	g.handoff.Load().Finish(false)
	if epoch := g.dns.Load(); epoch != nil {
		epoch.cancel()
	}
}

func (g *StartupDispatchGate) Wait(ctx context.Context) error {
	if g == nil {
		return nil
	}
	if ctx == nil {
		return errors.New("TUN startup dispatch context is missing")
	}
	state := g.state.Load()
	if state == dispatchPending {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-g.signal():
			state = g.state.Load()
		}
	}
	if state == dispatchAborted {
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
