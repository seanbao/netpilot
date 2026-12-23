package appservice

import (
	"context"
	"sync"
	"sync/atomic"
)

// deadlineMutex is a zero-value mutex with cancellable admission. A bounded
// caller can withdraw without polling or leaving a goroutine behind. State
// writers may queue here. Smart-routing and installed repair allocations
// read the published authority without joining this queue.
type deadlineMutex struct {
	owner   atomic.Uint32
	once    sync.Once
	turn    chan struct{}
	release atomic.Pointer[chan struct{}]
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
	if l.owner.Load() != 0 {
		l.owner.Store(0)
	}
	select {
	case <-l.turn:
		if wake := l.release.Load(); wake != nil && l.release.CompareAndSwap(wake, nil) {
			close(*wake)
		}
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

// afterRelease is used only when a writer is busy. One edge per
// occupied interval, no resident goroutine, no wait from the packet path.
// Recheck after registration to cover an unlock racing the timeout.
func (l *deadlineMutex) afterRelease() <-chan struct{} {
	l.init()
	wake := l.release.Load()
	if wake == nil {
		ch := make(chan struct{})
		if l.release.CompareAndSwap(nil, &ch) {
			wake = &ch
		} else if wake = l.release.Load(); wake == nil {
			close(ch)
			return ch
		}
	}
	if len(l.turn) == 0 && l.release.CompareAndSwap(wake, nil) {
		close(*wake)
	}
	return *wake
}

// The optional label is strictly diagnostic. A waiter samples once, so a
// handoff can be reported as unclassified. Never derive admission from it.
const (
	writerDNS uint32 = iota + 1
	writerTelemetry
	writerOrdinary
	writerLearning
	writerCatalog
)

func (l *deadlineMutex) label(kind uint32) { l.owner.Store(kind) }
func (l *deadlineMutex) recordLearningBlocker() {
	switch l.owner.Load() {
	case writerDNS:
		learningCounts.blockedDNS.Add(1)
	case writerTelemetry:
		learningCounts.blockedTelemetry.Add(1)
	case writerOrdinary:
		learningCounts.blockedOrdinary.Add(1)
	case writerLearning:
		learningCounts.blockedLearning.Add(1)
	case writerCatalog:
		learningCounts.blockedCatalog.Add(1)
	default:
		learningCounts.blockedOther.Add(1)
	}
}
