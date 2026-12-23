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
	succeeded := 0
	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err == nil {
				succeeded++
			} else if !errors.Is(err, ErrMappingChanged) {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("opposite clones formed a pool-lock cycle")
		}
	}
	if succeeded != 1 || a.custodyRetired.Load() == b.custodyRetired.Load() {
		t.Fatal("opposite ownership transfers left no unique live allocator")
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

func TestMappingPinRepeatedReplacementKeepsOldestSocket(t *testing.T) {
	for _, releaseOriginal := range []bool{false, true} {
		opts := Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1}
		first, _ := New(opts)
		second, _ := New(opts)
		third, _ := New(opts)
		ip := first.Lookup("socket.example")
		pin := func(p *Pool) *MappingPin {
			obs, err := p.ObserveMapping(ip)
			if err != nil {
				t.Fatal(err)
			}
			held, err := obs.AcquirePin()
			if err != nil {
				t.Fatal(err)
			}
			return held
		}
		a := pin(first)
		if err := second.TryCloneFrom(first); err != nil {
			t.Fatal(err)
		}
		b := pin(second)
		if second.mappingRecords[ip] == first.mappingRecords[ip] {
			t.Fatal("cloned private observation")
		}
		if err := third.TryCloneFrom(second); err != nil {
			t.Fatal(err)
		}
		if releaseOriginal {
			a.Release()
		} else {
			b.Release()
		}
		if err := third.FlushFakeIP(); err != nil {
			t.Fatal(err)
		}
		if got := third.Lookup("other.example"); !got.IsValid() || got == ip {
			t.Fatalf("one release freed an older live socket, releaseOriginal=%t", releaseOriginal)
		}
		if got := third.Lookup("socket.example"); got != ip {
			t.Fatal("lost original pinned host")
		}
		a.Release()
		b.Release()
		if err := third.FlushFakeIP(); err != nil {
			t.Fatal(err)
		}
		if got := third.Lookup("other.example"); got != ip {
			t.Fatal("last release did not free original IP")
		}
	}
}

func TestMappingPinPrefixTransitionKeepsOnlyUsableAnswers(t *testing.T) {
	first, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/28"), Size: 16})
	for i := 0; i < 5; i++ {
		first.Lookup(string(rune('a'+i)) + ".example")
	}
	reserved := first.Lookup("held.example")
	narrow, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.8/29"), Size: 16})
	if reserved != narrow.Gateway() {
		t.Fatal("test needs an address equal to the replacement gateway")
	}
	obs, err := first.ObserveMapping(reserved)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := obs.AcquirePin()
	if err != nil {
		t.Fatal(err)
	}
	defer pin.Release()
	if err := narrow.TryCloneFrom(first); err != nil {
		t.Fatal(err)
	}
	if ip, err := narrow.TryLookup("held.example"); err != nil || !narrow.usable(ip) {
		t.Fatal("old occupancy returned a reserved address", ip, err)
	}
	if host, ok := narrow.LookBack(reserved); ok || host != "" || narrow.Exist(reserved) {
		t.Fatal("gateway returned a synthetic mapping")
	}
	wide, _ := New(Options{IPNet: first.IPNet(), Size: 16})
	if err := wide.TryCloneFrom(narrow); err != nil {
		t.Fatal(err)
	}
	if err := wide.FlushFakeIP(); err != nil {
		t.Fatal(err)
	}
	if got := wide.Lookup("held.example"); got != reserved {
		t.Fatal("live occupancy lost across narrowing and re-expansion")
	}
	for i := 0; i < 24; i++ {
		if got := wide.Lookup(string(rune('a'+i)) + ".invalid"); got == reserved || !wide.usable(got) {
			t.Fatal("live address reassigned after prefix transition", got)
		}
	}
}

func TestMappingPinSingleSuccessorUnderConcurrentOwnershipTransfer(t *testing.T) {
	opts := Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 3}
	a, _ := New(opts)
	b, _ := New(opts)
	c, _ := New(opts)
	ip := a.Lookup("source.example")
	ob, err := a.ObserveMapping(ip)
	if err != nil {
		t.Fatal(err)
	}
	held, err := ob.AcquirePin()
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, p := range []*Pool{b, c} {
		go func(dst *Pool) { <-start; done <- dst.TryCloneFrom(a) }(p)
	}
	close(start)
	one, two := <-done, <-done
	if (one == nil) == (two == nil) || one != nil && !errors.Is(one, ErrMappingChanged) || two != nil && !errors.Is(two, ErrMappingChanged) {
		t.Fatal("one old generation must not mint two independent successors", one, two)
	}
}

func TestMappingPinBookkeepingRemainsBoundedOnRepeatedRecycling(t *testing.T) {
	p, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1})
	for i := 0; i < 5*MaxMappingPinReferences; i++ {
		ip := p.Lookup(string(rune(0x5000+i)) + ".example")
		ob, err := p.ObserveMapping(ip)
		if err != nil {
			t.Fatal(err)
		}
		pin, err := ob.AcquirePin()
		if err != nil {
			t.Fatal(err)
		}
		pin.Release()
		if len(p.pinnedByIP) > 3 || len(p.pinnedByHost) > 3 {
			t.Fatal("released host index leaked", len(p.pinnedByIP), len(p.pinnedByHost))
		}
	}
}

// The mapping owner is busy with a different address. No cache or database
// access is necessary while the old socket still protects this exact slot.
func TestHeldMappingReopensWithoutAllocator(t *testing.T) {
	for _, prefix := range []string{"198.18.0.0/29", "2001:db8::/125"} {
		t.Run(prefix, func(t *testing.T) {
			p, _ := New(Options{IPNet: netip.MustParsePrefix(prefix), Size: 1})
			const host = "held.example"
			ip := p.Lookup(host)
			first, err := p.ObserveMapping(ip)
			if err != nil {
				t.Fatal(err)
			}
			pin, err := first.AcquirePin()
			if err != nil {
				t.Fatal(err)
			}
			if err = p.FlushFakeIP(); err != nil {
				t.Fatal(err)
			}
			p.mux.Lock()
			defer p.mux.Unlock()
			observed, err := p.ObserveMapping(ip)
			if err != nil || !observed.Current() || observed.Host() != host || observed.IP() != ip {
				t.Fatal("lost an occupied mapping", err)
			}
			next, err := observed.AcquirePin()
			if err != nil {
				t.Fatal("lost the next datagram before the first send", err)
			}
			pin.Release()
			if !first.Current() || !observed.Current() || p.pinReferences.Load() != 1 {
				t.Fatal("old close also retired the new socket")
			}
			next.Release()
			if first.Current() || p.pinReferences.Load() != 0 {
				t.Fatal("resurrected an unoccupied mapping")
			}
			if o, err := p.ObserveMapping(ip); err == nil || o != nil {
				t.Fatal("stale held observation")
			}
			if x, err := observed.AcquirePin(); err == nil || x != nil {
				t.Fatal("revived the last pin without verifying the allocation")
			}
		})
	}
}

func TestHeldMappingReservationSharesFirstPinCapacity(t *testing.T) {
	p, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/24"), Size: 16})
	a, b := p.Lookup("first.example"), p.Lookup("other.example")
	first, err := p.ObserveMapping(a)
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.ObserveMapping(b)
	if err != nil {
		t.Fatal(err)
	}
	const room = 12
	pins := make([]*MappingPin, 0, MaxMappingPinReferences)
	for i := 0; i < MaxMappingPinReferences-room; i++ {
		pin, err := first.AcquirePin()
		if err != nil {
			t.Fatal(err)
		}
		pins = append(pins, pin)
	}
	ready := make(chan struct{})
	result := make(chan *MappingPin, room*8)
	for i := 0; i < cap(result); i++ {
		target := first
		if i == 0 {
			target = second
		}
		go func(o *MappingObservation) {
			<-ready
			pin, err := o.AcquirePin()
			if err != nil && !errors.Is(err, ErrMappingPinCapacity) {
				t.Error(err)
			}
			result <- pin
		}(target)
	}
	close(ready)
	for i := 0; i < cap(result); i++ {
		if pin := <-result; pin != nil {
			pins = append(pins, pin)
		}
	}
	if len(pins) != MaxMappingPinReferences || p.pinReferences.Load() != MaxMappingPinReferences {
		t.Fatalf("accepted %d, charged %d", len(pins), p.pinReferences.Load())
	}
	for _, pin := range pins {
		pin.Release()
	}
	if p.pinReferences.Load() != 0 || p.heldMapping(a) != nil || p.heldMapping(b) != nil {
		t.Fatal("unbalanced releases")
	}
}

func TestHeldMappingTransferRejectsLateOldOwner(t *testing.T) {
	opts := Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 2}
	p, _ := New(opts)
	dst, _ := New(opts)
	ip := p.Lookup("before.example")
	old, err := p.ObserveMapping(ip)
	if err != nil {
		t.Fatal(err)
	}
	hold, err := old.AcquirePin()
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var actors sync.WaitGroup
	for i := 0; i < 8; i++ {
		actors.Add(1)
		go func() {
			defer actors.Done()
			<-start
			for j := 0; j < 96; j++ {
				if pin, err := old.AcquirePin(); err == nil {
					pin.Release()
				} else if !errors.Is(err, ErrMappingChanged) {
					t.Error(err)
				}
			}
		}()
	}
	close(start)
	if err = dst.TryCloneFrom(p); err != nil {
		t.Fatal(err)
	}
	actors.Wait()
	if old.Current() || p.heldMapping(ip) != nil {
		t.Fatal("retired mapper still current")
	}
	if pin, err := old.AcquirePin(); err == nil || pin != nil {
		t.Fatal("retired mapper admitted a new pin")
	}
	if observed, err := p.ObserveMapping(ip); err == nil || observed != nil {
		t.Fatal("old mapper issued a new observation")
	}
	fresh, err := dst.ObserveMapping(ip)
	if err != nil || fresh.record == old.record {
		t.Fatal("transferred observation identity", err)
	}
	next, err := fresh.AcquirePin()
	if err != nil {
		t.Fatal(err)
	}
	hold.Release()
	if dst.pinReferences.Load() != 1 || !fresh.Current() {
		t.Fatal("transfer lost active reference")
	}
	next.Release()
	if dst.pinReferences.Load() != 0 {
		t.Fatal("transfer leaked capacity")
	}
}

func TestLookupAndPinKeepsOneIdentityAndCannotReviveOldMapping(t *testing.T) {
	p, err := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/29"), Size: 1})
	if err != nil {
		t.Fatal(err)
	}
	ip := p.Lookup("original.example")
	o, first, err := p.LookupAndPin(ip)
	if err != nil || o.Host() != "original.example" || !o.Current() || first == nil {
		t.Fatal("could not start first mapping", err)
	}
	p.mux.Lock()
	var repeat *MappingObservation
	var second *MappingPin
	done := make(chan struct{})
	go func() { repeat, second, err = p.LookupAndPin(ip); close(done) }()
	select {
	case <-done:
		p.mux.Unlock()
	case <-time.After(2 * time.Second):
		p.mux.Unlock()
		<-done
		t.Fatal("a current pinned lookup waited for the pool")
	}
	if err != nil || repeat.record != o.record || p.pinReferences.Load() != 2 {
		t.Fatal("shared lookup lost occupancy", err)
	}
	first.Release()
	if err := p.FlushFakeIP(); err != nil {
		t.Fatal(err)
	}
	if p.Lookup("original.example") != ip || !o.Current() {
		t.Fatal("original active mapping lost")
	}
	second.Release()
	if err := p.FlushFakeIP(); err != nil {
		t.Fatal(err)
	}
	if _, pin, err := p.LookupAndPin(ip); pin != nil || !errors.Is(err, ErrMappingChanged) {
		t.Fatal("missing mapping was pinned")
	}
	if p.Lookup("replacement.example") != ip {
		t.Fatal("expected address to be reused")
	}
	newer, third, err := p.LookupAndPin(ip)
	if err != nil || newer.record == o.record || newer.Host() != "replacement.example" || o.Current() {
		t.Fatal("recycled mapping inherited an observation", err)
	}
	if x, err := o.AcquirePin(); err == nil || x != nil {
		t.Fatal("recycled address accepted old proof")
	}
	third.Release()
}

func TestHeldMappingIndexBoundedAcrossAddresses(t *testing.T) {
	p, _ := New(Options{IPNet: netip.MustParsePrefix("198.18.0.0/16"), Size: 16})
	for i := 0; i < 2*MaxMappingPinReferences+7; i++ {
		ip := p.Lookup(string(rune(0x5000+i)) + ".example")
		_, pin, err := p.LookupAndPin(ip)
		if err != nil {
			t.Fatal(i, err)
		}
		pin.Release()
	}
	count := 0
	p.heldMappings.Range(func(key, value any) bool {
		count++
		r := value.(*mappingRecord)
		if slot := p.pinnedByIP[r.ip]; slot != r.mappingReservation || r.refs.Load() != 0 || r.ip != key {
			t.Fatal("released slot outlived its bounded index")
		}
		return true
	})
	if count > MaxMappingPinReferences || count == 0 {
		t.Fatal("unexpected number of remembered pins", count)
	}
}
