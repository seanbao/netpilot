package singledo

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/atomic"

	"github.com/stretchr/testify/assert"
)

func TestTryDoContextSharesOrdinaryCacheAndDeclinesInFlight(t *testing.T) {
	s := NewSingle[int](time.Second)
	entered, release := make(chan struct{}), make(chan struct{})
	completed := make(chan int, 1)
	go func() {
		v, _, _ := s.Do(func() (int, error) { close(entered); <-release; return 41, nil })
		completed <- v
	}()
	<-entered
	called := false
	if _, _, _, known := s.TryDoContext(context.Background(), func() (int, error) { called = true; return 99, nil }); known || called {
		close(release)
		t.Fatal("bounded read entered or waited on ordinary in-flight call")
	}
	close(release)
	if <-completed != 41 {
		t.Fatal("ordinary result changed")
	}
	v, err, shared, known := s.TryDoContext(context.Background(), func() (int, error) { called = true; return 99, nil })
	if err != nil || !shared || !known || v != 41 || called {
		t.Fatal("bounded lane replaced ordinary cached result")
	}
	s.mux.Lock()
	if _, _, _, known := s.TryDoContext(context.Background(), func() (int, error) { called = true; return 99, nil }); known || called {
		t.Fatal("contended cache guessed a selection")
	}
	s.mux.Unlock()
	s.Reset()
	ctx, cancel := context.WithCancel(context.Background())
	if _, _, _, known := s.TryDoContext(ctx, func() (int, error) { cancel(); return 99, nil }); known || s.result != nil {
		t.Fatal("cancelled CPU callback published a cache result")
	}
}

func TestBasic(t *testing.T) {
	t.Parallel()
	single := NewSingle[int](time.Millisecond * 200)
	foo := 0
	shardCount := atomic.NewInt32(0)
	call := func() (int, error) {
		foo++
		time.Sleep(time.Millisecond * 20)
		return 0, nil
	}

	var wg sync.WaitGroup
	const n = 5
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			_, _, shard := single.Do(call)
			if shard {
				shardCount.Add(1)
			}
			wg.Done()
		}()
	}

	wg.Wait()
	assert.Equal(t, 1, foo)
	assert.Equal(t, int32(4), shardCount.Load())
}

func TestTimer(t *testing.T) {
	t.Parallel()
	single := NewSingle[int](time.Millisecond * 200)
	foo := 0
	callM := func() (int, error) {
		foo++
		return 0, nil
	}

	_, _, _ = single.Do(callM)
	time.Sleep(100 * time.Millisecond)
	_, _, shard := single.Do(callM)

	assert.Equal(t, 1, foo)
	assert.True(t, shard)
}

func TestReset(t *testing.T) {
	t.Parallel()
	single := NewSingle[int](time.Millisecond * 200)
	foo := 0
	callM := func() (int, error) {
		foo++
		return 0, nil
	}

	_, _, _ = single.Do(callM)
	single.Reset()
	_, _, _ = single.Do(callM)

	assert.Equal(t, 2, foo)
}

func TestSharedCachedSelectionDoesNotExcludeAnotherReader(t *testing.T) {
	s := NewSingle[int](time.Minute)
	s.Do(func() (int, error) { return 42, nil })
	s.mux.RLock()
	v, e, shared, known := s.TryDoContext(context.Background(), func() (int, error) { return 7, nil })
	s.mux.RUnlock()
	if v != 42 || e != nil || !shared || !known {
		t.Fatal("warm choice was spuriously unavailable")
	}
	s.Reset()
	v, e, shared, known = s.TryDoContext(context.Background(), func() (int, error) { return 7, nil })
	if v != 7 || e != nil || shared || !known {
		t.Fatal("stale value survived reset")
	}
}
