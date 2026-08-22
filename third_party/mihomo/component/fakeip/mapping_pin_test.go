package fakeip

import (
	"encoding/json"
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"
)

func TestMappingPinKeepsExactHostAcrossLRUCycleFlushAndRelease(t *testing.T) {
	for _, prefix := range []string{"198.18.0.0/29", "2001:db8::/125"} {
		t.Run(prefix, func(t *testing.T) {
			p, err := New(Options{IPNet: netip.MustParsePrefix(prefix), Size: 1})
			if err != nil {
				t.Fatal(err)
			}
			ip := p.Lookup("a.example")
			observation, err := p.ObserveMapping(ip)
			if err != nil {
				t.Fatal(err)
			}
			pin, err := observation.AcquirePin()
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 8; i++ {
				other, err := p.TryLookup("b.example")
				if err != nil || other == ip {
					t.Fatal("pinned mapping recycled", other, err)
				}
			}
			if err := p.FlushFakeIP(); err != nil {
				t.Fatal(err)
			}
			if got := p.Lookup("a.example"); got != ip {
				t.Fatal("pinned original host renamed after flush", got)
			}
			if host, confidence := p.LookBackVerified(ip); host != "a.example" || confidence != "current_mapping" || !p.Exist(ip) {
				t.Fatal("pin depended on evictable LRU", host, confidence)
			}
			other, err := p.TryLookup("b.example")
			if err != nil || other == ip {
				t.Fatal("flush let B borrow A", other, err)
			}
			pin.Release()
			pin.Release()
			if p.pinReferences.Load() != 0 {
				t.Fatal("exactonce release leaked reference")
			}
			if err := p.FlushFakeIP(); err != nil {
				t.Fatal(err)
			}
			if next := p.Lookup("b.example"); next != ip {
				t.Fatal("released occupancy did not restore original allocation", next, ip)
			}
			if observation.Current() {
				t.Fatal("old observation revived after release/flush/recycle")
			}
		})
	}
}

type controlledPinCloneStore struct {
	store
	entered, release chan struct{}
}

func (s *controlledPinCloneStore) CloneTo(destination store) {
	close(s.entered)
	<-s.release
	s.store.CloneTo(destination)
}

func TestMappingPinCloneConcurrentLateAcquisitionCannotLoseOccupancy(t *testing.T) {
	old, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1})
	ip := old.Lookup("a.example")
	observation, _ := old.ObserveMapping(ip)
	gate := &controlledPinCloneStore{store: old.store, entered: make(chan struct{}), release: make(chan struct{})}
	old.store = gate
	next, _ := New(Options{IPNet: old.IPNet(), Size: 1})
	cloned := make(chan error, 1)
	go func() { cloned <- next.TryCloneFrom(old) }()
	select {
	case <-gate.entered:
	case <-time.After(time.Second):
		t.Fatal("actual clone-store cutpoint unavailable")
	}
	pin, acquireErr := observation.AcquirePin()
	close(gate.release)
	if err := <-cloned; err != nil {
		t.Fatal(err)
	}
	if acquireErr != nil {
		if pin != nil {
			t.Fatal("failed acquire returned custody")
		}
		return
	} // Bounded denial during atomic clone is valid.
	defer pin.Release()
	_ = next.FlushFakeIP()
	if got := next.Lookup("b.example"); got == ip {
		t.Fatal("source pin admitted during clone was omitted from target occupancy")
	}
}

func TestMappingPinOppositeDirectionCloneHasNoPoolLockCycle(t *testing.T) {
	a, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 2})
	b, _ := New(Options{IPNet: a.IPNet(), Size: 2})
	a.Lookup("a.example")
	b.Lookup("b.example")
	done := make(chan error, 2)
	go func() { done <- a.TryCloneFrom(b) }()
	go func() { done <- b.TryCloneFrom(a) }()
	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("opposite clones formed a pool-lock cycle")
		}
	}
}

func TestMappingPinCompletedCloneRetiresOldAdmissionBeforeMapperSwap(t *testing.T) {
	old, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 2})
	ip := old.Lookup("a.example")
	observation, _ := old.ObserveMapping(ip)
	held, _ := observation.AcquirePin()
	defer held.Release()
	next, _ := New(Options{IPNet: old.IPNet(), Size: 2})
	if err := next.TryCloneFrom(old); err != nil {
		t.Fatal(err)
	}
	// The actual mapper swap has not occurred. Clone completion itself must
	// prevent a later old-owner admission not included in the copied occupancy.
	if observation.Current() {
		t.Fatal("completed clone left old observation admitting before mapper swap")
	}
	if late, err := observation.AcquirePin(); err == nil || late != nil {
		if late != nil {
			late.Release()
		}
		t.Fatal("post-clone/pre-swap old owner admitted an uncopied new pin")
	}
	if _, err := old.ObserveMapping(ip); err == nil {
		t.Fatal("retired old pool minted a fresh observation")
	}
	if host, confidence := old.LookBackVerified(ip); host != "a.example" || confidence != "current_mapping" {
		t.Fatal("retirement erased held old socket occupancy")
	}
	if next.Lookup("a.example") != ip {
		t.Fatal("new owner failed to retain held occupancy")
	}
}

func TestMappingObservationRejectsABAAndCannotSerializeOrMintFromFacts(t *testing.T) {
	p, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 2})
	ip := p.Lookup("a.example")
	old, err := p.ObserveMapping(ip)
	if err != nil {
		t.Fatal(err)
	}
	_ = p.FlushFakeIP()
	p.Lookup("b.example")
	_ = p.FlushFakeIP()
	if p.Lookup("a.example") != ip {
		t.Fatal("ABA fixture unavailable")
	}
	if old.Current() {
		t.Fatal("A-B-A revived exact old generation")
	}
	if pin, err := old.AcquirePin(); err == nil || pin != nil {
		t.Fatal("old observation acquired fresh pin")
	}
	if (&MappingObservation{}).Current() {
		t.Fatal("zero observation authenticated")
	}
	if pin, err := (&MappingObservation{}).AcquirePin(); err == nil || pin != nil {
		t.Fatal("zero observation minted pin")
	}
	if _, err := json.Marshal(old); err == nil {
		t.Fatal("opaque observation serialized")
	}
	current, _ := p.ObserveMapping(ip)
	pin, _ := current.AcquirePin()
	defer pin.Release()
	if _, err := json.Marshal(pin); err == nil {
		t.Fatal("opaque pin serialized")
	}
	(&MappingPin{}).Release()
}

func TestMappingPinAllSpaceExhaustionAndIndependentReferenceBound(t *testing.T) {
	p, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 16})
	var pins []*MappingPin
	for _, host := range []string{"a", "b", "c"} {
		ip, err := p.TryLookup(host)
		if err != nil {
			t.Fatal(err)
		}
		o, err := p.ObserveMapping(ip)
		if err != nil {
			t.Fatal(err)
		}
		pin, err := o.AcquirePin()
		if err != nil {
			t.Fatal(err)
		}
		pins = append(pins, pin)
	}
	if ip, err := p.TryLookup("overflow"); !errors.Is(err, ErrFakeIPSpaceExhausted) || ip.IsValid() {
		t.Fatal("all usable addresses pinned did not fail typed/bounded", ip, err)
	}
	if p.Lookup("overflow").IsValid() {
		t.Fatal("legacy Lookup returned a pinned actual IP on error")
	}
	for _, pin := range pins {
		pin.Release()
	}
	_ = p.FlushFakeIP()
	ip := p.Lookup("one")
	o, _ := p.ObserveMapping(ip)
	pins = nil
	for i := 0; i < MaxMappingPinReferences; i++ {
		pin, err := o.AcquirePin()
		if err != nil {
			t.Fatal(i, err)
		}
		pins = append(pins, pin)
	}
	if pin, err := o.AcquirePin(); !errors.Is(err, ErrMappingPinCapacity) || pin != nil {
		t.Fatal("private refs budget grew without bound")
	}
	var wg sync.WaitGroup
	for _, pin := range pins {
		wg.Add(1)
		go func(pin *MappingPin) { defer wg.Done(); pin.Release(); pin.Release() }(pin)
	}
	wg.Wait()
	if p.pinReferences.Load() != 0 {
		t.Fatal("concurrent release lost exact references")
	}
}

func TestMappingPinNewPoolCopiesOccupancyNotOldObservationAuthority(t *testing.T) {
	old, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1})
	ip := old.Lookup("a.example")
	observation, _ := old.ObserveMapping(ip)
	pin, _ := observation.AcquirePin()
	next, _ := New(Options{IPNet: old.IPNet(), Size: 1})
	next.CloneFrom(old)
	_ = next.FlushFakeIP()
	if got := next.Lookup("a.example"); got != ip {
		t.Fatal("new pool lost old socket occupancy", got, ip)
	}
	if got, err := next.TryLookup("b.example"); err != nil || got == ip {
		t.Fatal("new pool recycled old active occupancy", got, err)
	}
	if next.mappingRecords[ip] == observation.record {
		t.Fatal("new pool inherited old observation capability")
	}
	pin.Release()
	_ = next.FlushFakeIP()
	if got := next.Lookup("b.example"); got != ip {
		t.Fatal("old exact release did not free inherited occupancy", got, ip)
	}
}
