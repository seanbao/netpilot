package fakeip

import (
	"fmt"
	"net/netip"
	"sync"
	"testing"
)

func TestPoolVerifiedLookupRejectsInconsistentPairWithoutAllocating(t *testing.T) {
	pool, err := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/24"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	ip := pool.Lookup("alpha.example")
	if host, state := pool.LookBackVerified(ip); host != "alpha.example" || state != "current_mapping" {
		t.Fatalf("valid pair rejected: %q %q", host, state)
	}
	pool.mux.Lock()
	store := pool.store.(*memoryStore)
	store.byHost["alpha.example"] = store.order.PushFront(memoryPair{"alpha.example", ip.Next()})
	offset := pool.offset
	pool.mux.Unlock()
	if host, state := pool.LookBackVerified(ip); host != "" || state != "conflicted" {
		t.Fatalf("conflict accepted: %q %q", host, state)
	}
	pool.mux.Lock()
	unchanged := pool.offset == offset
	pool.mux.Unlock()
	if !unchanged {
		t.Fatal("verification allocated a new fake IP")
	}
	for _, missing := range []netip.Addr{ip.Next(), pool.Gateway(), pool.Broadcast(), netip.MustParseAddr("192.0.2.1")} {
		if _, state := pool.LookBackVerified(missing); state != "missing" {
			t.Fatalf("missing address accepted: %v %q", missing, state)
		}
	}
}

func TestPoolVerifiedLookupConcurrentAllocationAndFlush(t *testing.T) {
	pool, err := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/24"), Size: 16})
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	workers.Add(3)
	go func() {
		defer workers.Done()
		for i := 0; i < 1000; i++ {
			pool.Lookup(fmt.Sprintf("host%d.example", i%32))
		}
	}()
	go func() {
		defer workers.Done()
		for i := 0; i < 1000; i++ {
			pool.LookBackVerified(netip.MustParseAddr("198.18.0.4"))
		}
	}()
	go func() {
		defer workers.Done()
		for i := 0; i < 100; i++ {
			if err := pool.FlushFakeIP(); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	workers.Wait()
	ip := pool.Lookup("final.example")
	if host, state := pool.LookBackVerified(ip); host != "final.example" || state != "current_mapping" {
		t.Fatalf("pool broken after concurrent use: %q %q", host, state)
	}
}
