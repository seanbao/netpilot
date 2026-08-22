package ruleauthority

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestNestedAndOverlappingPublicationsNeverBecomeStableEarly(t *testing.T) {
	c := newClock("test-process")
	before := c.Read()
	endConfig := c.Begin(Configuration)
	endRules := c.Begin(Rules)
	endProxy := c.Begin(Proxies)
	endRules()
	endConfig()
	if c.Current(before) || c.Read().Source() != (Source{}) {
		t.Fatal("partially published configuration acquired authority")
	}
	endProxy()
	endProxy() // A duplicate completion cannot erase another writer.
	after := c.Read()
	if !c.Current(after) || after.Source().NativeEpoch <= before.Source().NativeEpoch ||
		after.Source().RuleRevision == before.Source().RuleRevision || after.Source().ProxyRevision == before.Source().ProxyRevision {
		t.Fatal("completed publication did not advance all changed identities")
	}
	end := c.Begin(Rules)
	end()
	if c.Current(after) || c.Read().Source().ProxyRevision != after.Source().ProxyRevision {
		t.Fatal("rule-only publication resurrected old token or rewrote proxy revision")
	}
}

func TestProcessIncarnationAndExhaustionFailClosed(t *testing.T) {
	a, b := newClock("process-a"), newClock("process-b")
	if a.Read().Source() == b.Read().Source() || a.IsCurrent(b.Read().Source()) {
		t.Fatal("a fresh native process reused an old identity")
	}
	if c := newClock(""); c.Current(c.Read()) || c.Read().Source() != (Source{}) {
		t.Fatal("failed identity initialization authorized a token")
	}
	a.epoch = ^uint64(0)
	end := a.Begin(Configuration)
	end()
	end = a.Begin(Rules)
	end()
	if a.Current(a.Read()) || a.Read().Source() != (Source{}) {
		t.Fatal("overflow revived an earlier publication")
	}
}

func TestReadersNeverBindAcrossConcurrentPublication(t *testing.T) {
	c := newClock("racing-process")
	var left, right atomic.Uint64
	var dataMu sync.Mutex
	var wg sync.WaitGroup
	wg.Add(2)
	for worker := 0; worker < 2; worker++ {
		go func(worker uint64) {
			defer wg.Done()
			for n := uint64(1); n <= 500; n++ {
				end := c.Begin(Configuration)
				dataMu.Lock()
				left.Store(n*2 + worker)
				right.Store(n*2 + worker)
				dataMu.Unlock()
				end()
			}
		}(uint64(worker))
	}
	for i := 0; i < 4000; i++ {
		before := c.Read()
		a, b := left.Load(), right.Load()
		if c.Current(before) && a != b {
			t.Fatal("a reader bound a partially published data pair")
		}
		if source := before.Source(); c.Current(before) && !c.IsCurrent(source) {
			// Another writer may start between these two reads. Confirm only an
			// unchanged token, never require time to stop between reader calls.
			if c.Current(before) {
				t.Fatal("current token and immutable source disagreed")
			}
		}
	}
	wg.Wait()
	if !c.Current(c.Read()) {
		t.Fatal("completed concurrent publications remained unstable")
	}
}
