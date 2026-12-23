package fakeip

import (
	"errors"
	"net/netip"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/bbolt"
	"github.com/metacubex/mihomo/component/profile/cachefile"
)

func netpilotPersistentPool(t *testing.T, cidr, path string) (*Pool, *bbolt.DB) {
	t.Helper()
	opts := Options{IPNet: netip.MustParsePrefix(cidr), Size: 16}
	p, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	db, err := bbolt.Open(path, 0600, &bbolt.Options{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	p.store = newCachefileStore(&cachefile.CacheFile{DB: db}, opts.IPNet)
	p.restoreState()
	return p, db
}

func TestNetpilotPersistentMappingSurvivesUncleanRestartAndWriteFailure(t *testing.T) {
	for _, cidr := range []string{"198.18.0.0/29", "2001:db8::/125"} {
		t.Run(cidr, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cache.db")
			p, db := netpilotPersistentPool(t, cidr, path)
			before := p.offset
			for _, host := range []string{"", "."} {
				if ip, err := p.TryLookup(host); !errors.Is(err, ErrEmptyFakeIPHost) || ip.IsValid() || p.offset != before {
					t.Fatal("root consumed a slot", ip, err)
				}
			}
			a := p.Lookup("First.example")
			b := p.Lookup("Second.example")
			if !a.IsValid() || b != a.Next() {
				t.Fatal("bad fixture")
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			} // deliberately skip shutdown hook
			if ip, err := p.TryLookup("third.example"); ip.IsValid() || err == nil || p.offset != b || p.published != nil {
				t.Fatal("failed transaction published a synthetic answer or advanced the cursor")
			}
			next, _ := netpilotPersistentPool(t, cidr, path)
			if next.Lookup("third.example") != b.Next() || next.Lookup("first.example") != a {
				t.Fatal("lost persisted cursor or verified pair")
			}
			if ip := next.Lookup("fourth.example"); ip != a {
				t.Fatal("failed to cycle")
			}
			if host, ok := next.LookBack(a); !ok || host != "fourth.example" {
				t.Fatal("wrong reverse after wrap")
			}
			if ip := next.Lookup("first.example"); ip != b {
				t.Fatal("old forward entry survived recycling")
			}
		})
	}
}

func TestNetpilotPendingMappingLeavesUnrelatedPinsAvailable(t *testing.T) {
	p, db := netpilotPersistentPool(t, "198.18.0.0/29", filepath.Join(t.TempDir(), "cache.db"))
	pendingIP := p.Lookup("retired.example")
	busy, err := p.ObserveMapping(pendingIP)
	if err != nil {
		t.Fatal(err)
	}
	stableIP := p.Lookup("stable.example")
	stable, err := p.ObserveMapping(stableIP)
	if err != nil {
		t.Fatal(err)
	}
	held, err := stable.AcquirePin()
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	cachedIP := p.Lookup("other.example")
	tx, err := db.Begin(true)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	done := make(chan netip.Addr, 1)
	go func() { done <- p.Lookup("new.example") }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if p.mux.TryLock() {
			active := p.published != nil && p.publishing == pendingIP
			p.mux.Unlock()
			if active {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("database writer monopolized the pool or never started")
		}
		runtime.Gosched()
	}
	if o, pin, err := p.LookupAndPin(pendingIP); err == nil || o != nil || pin != nil {
		t.Fatal("pre-match lookup authorized an uncommitted reassignment")
	}
	if o, pin, err := p.LookupAndPin(cachedIP); err != nil || !o.Current() {
		t.Fatal("pending publication blocked a different address", err)
	} else {
		pin.Release()
	}
	if busy.Current() {
		t.Fatal("predecessor remains eligible during reassignment")
	}
	if pin, err := busy.AcquirePin(); err == nil || pin != nil {
		t.Fatal("colliding IP acquired before durability")
	}
	if !stable.Current() {
		t.Fatal("unrelated established observation lost")
	}
	if pin, err := stable.AcquirePin(); err != nil {
		t.Fatal("unrelated admission blocked", err)
	} else {
		pin.Release()
	}
	// A pending allocation may block its predecessor, the new address
	// and other writers, but not unrelated pinned or disk-backed hits.
	for host, want := range map[string]netip.Addr{"stable.example": stableIP, "other.example": cachedIP} {
		answer := make(chan netip.Addr, 1)
		go func(name string) { answer <- p.Lookup(name) }(host)
		select {
		case got := <-answer:
			if got != want {
				t.Fatalf("unrelated lookup changed address: %v", got)
			}
		case <-time.After(250 * time.Millisecond):
			t.Errorf("unrelated %s lookup queued behind a blocked database writer", host)
		}
	}
	reverse := make(chan string, 1)
	go func() { host, _ := p.LookBack(pendingIP); reverse <- host }()
	const readers = 10
	var wg sync.WaitGroup
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := p.Lookup("new.example"); got != pendingIP {
				t.Error("duplicate allocator", got)
			}
		}()
	}
	select {
	case <-done:
		t.Fatal("address published before database transaction")
	default:
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got != pendingIP {
		t.Fatal("candidate changed during commit")
	}
	if got := <-reverse; got != "new.example" {
		t.Fatal("reader observed half-committed pair")
	}
	wg.Wait()
	if busy.Current() || !stable.Current() {
		t.Fatal("incorrect postcommit proof")
	}
	if p.offset != pendingIP {
		t.Fatal("concurrent DNS requests allocated more than once")
	}
}

func TestNetpilotInheritedPinsShareOneCapacityBudget(t *testing.T) {
	opts := Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1}
	old, _ := New(opts)
	next, _ := New(opts)
	ip := old.Lookup("app.example")
	observation, _ := old.ObserveMapping(ip)
	original, err := observation.AcquirePin()
	if err != nil {
		t.Fatal(err)
	}
	defer original.Release()
	if err := next.TryCloneFrom(old); err != nil {
		t.Fatal(err)
	}
	fresh, err := next.ObserveMapping(ip)
	if err != nil {
		t.Fatal(err)
	}
	pins := make([]*MappingPin, 0, MaxMappingPinReferences)
	for i := 1; i < MaxMappingPinReferences; i++ {
		held, err := fresh.AcquirePin()
		if err != nil {
			t.Fatal("inherited reference counted twice", i, err)
		}
		pins = append(pins, held)
	}
	if _, err := fresh.AcquirePin(); !errors.Is(err, ErrMappingPinCapacity) {
		t.Fatal("capacity not enforced")
	}
	original.Release()
	held, err := fresh.AcquirePin()
	if err != nil {
		t.Fatal("old owner release was not returned to the shared budget", err)
	}
	held.Release()
	for _, p := range pins {
		p.Release()
	}
	if next.pinReferences.Load() != 0 || old.pinReferences.Load() != 0 {
		t.Fatal("allocation owner leaked a pin")
	}
}
