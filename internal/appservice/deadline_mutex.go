package appservice

import (
	"context"
	"sync"
)

// deadlineMutex is a zero-value mutex with cancellable admission. A bounded
// caller can withdraw without polling or leaving a goroutine behind. State
// writers may queue here. Smart-routing and installed repair allocations
// read the published authority without joining this queue.
type deadlineMutex struct {
	once sync.Once
	turn chan struct{}
}

func (l *deadlineMutex) init() { l.once.Do(func() { l.turn = make(chan struct{}, 1) }) }

func (l *deadlineMutex) Lock() {
	l.init()
	l.turn <- struct{}{}
}

func (l *deadlineMutex) TryLock() bool {
	l.init()
	select {
	case l.turn <- struct{}{}:
		return true
	default:
		return false
	}
}

func (l *deadlineMutex) Unlock() {
	select {
	case <-l.turn:
	default:
		panic("appservice: unlock of unheld mutex")
	}
}

func (l *deadlineMutex) lockContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.init()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case l.turn <- struct{}{}:
		if err := ctx.Err(); err != nil {
			l.Unlock()
			return err
		}
		return nil
	}
}
