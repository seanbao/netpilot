package singledo

import (
	"context"
	"sync"
	"time"
)

// TryDoContext shares the real result/cache with Do. Its callback must be
// bounded CPU-only; busy/in-flight selection never waits or launches a worker.
func (s *Single[T]) TryDoContext(ctx context.Context, fn func() (T, error)) (v T, err error, shared, known bool) {
	if s == nil || ctx == nil || ctx.Err() != nil || !s.mux.TryRLock() {
		return v, ctxErr(ctx), false, false
	}
	result := s.cached()
	s.mux.RUnlock()
	if result != nil {
		return result.Val, result.Err, true, true
	}
	if !s.mux.TryLock() {
		return v, ctxErr(ctx), false, false
	}
	defer s.mux.Unlock()
	if ctx.Err() != nil {
		return v, ctx.Err(), false, false
	}
	if result := s.cached(); result != nil {
		return result.Val, result.Err, true, true
	}
	if s.call != nil {
		return v, nil, false, false
	}
	v, err = fn()
	if err != nil || ctx.Err() != nil {
		return v, err, false, false
	}
	s.result = &Result[T]{Val: v, Time: time.Now()}
	return v, nil, false, true
}

func ctxErr(ctx context.Context) error {
	if ctx == nil {
		return context.Canceled
	}
	return ctx.Err()
}

type call[T any] struct {
	wg  sync.WaitGroup
	val T
	err error
}

type Single[T any] struct {
	mux    sync.RWMutex
	wait   time.Duration
	call   *call[T]
	result *Result[T]
}

type Result[T any] struct {
	Val  T
	Err  error
	Time time.Time
}

// Callers hold a read or write lock. The result is immutable once published.
func (s *Single[T]) cached() *Result[T] {
	if r := s.result; r != nil && time.Since(r.Time) < s.wait {
		return r
	}
	return nil
}

// Do single.Do likes sync.singleFlight
func (s *Single[T]) Do(fn func() (T, error)) (v T, err error, shared bool) {
	s.mux.RLock()
	result := s.cached()
	s.mux.RUnlock()
	if result != nil {
		return result.Val, result.Err, true
	}
	s.mux.Lock()
	if result := s.cached(); result != nil {
		s.mux.Unlock()
		return result.Val, result.Err, true
	}
	s.result = nil // The result has expired, clear it

	if callM := s.call; callM != nil {
		s.mux.Unlock()
		callM.wg.Wait()
		return callM.val, callM.err, true
	}

	callM := &call[T]{}
	callM.wg.Add(1)
	s.call = callM
	s.mux.Unlock()
	callM.val, callM.err = fn()
	callM.wg.Done()

	s.mux.Lock()
	if s.call == callM { // maybe reset when fn is running
		s.call = nil
		s.result = &Result[T]{callM.val, callM.err, time.Now()}
	}
	s.mux.Unlock()
	return callM.val, callM.err, false
}

func (s *Single[T]) Reset() {
	s.mux.Lock()
	s.call = nil
	s.result = nil
	s.mux.Unlock()
}

func NewSingle[T any](wait time.Duration) *Single[T] {
	return &Single[T]{wait: wait}
}
