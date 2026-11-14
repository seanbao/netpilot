package mihomo

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

type ownerTestPlatform struct {
	testPlatform
	calls atomic.Int32
	read  func() *ConnectionOwner
}

func (p *ownerTestPlatform) ResolveConnectionOwner(int32, string, int32, string, int32) *ConnectionOwner {
	p.calls.Add(1)
	return p.read()
}

func installOwnerTestPlatform(t *testing.T, read func() *ConnectionOwner) *ownerTestPlatform {
	t.Helper()
	p := &ownerTestPlatform{read: read}
	state.mu.Lock()
	platform, underlay, cache := state.platform, state.underlay, state.owners
	state.platform, state.underlay, state.owners = p, &underlaySession{}, nil
	state.mu.Unlock()
	t.Cleanup(func() {
		state.mu.Lock()
		state.platform, state.underlay, state.owners = platform, underlay, cache
		state.mu.Unlock()
	})
	return p
}

func lookupTestOwner(network C.NetWork, port uint16) (uint32, string) {
	return resolveAndroidConnectionOwner(context.Background(), network,
		netip.AddrPortFrom(netip.MustParseAddr("192.0.2.1"), port), netip.MustParseAddrPort("198.51.100.1:443"))
}

func TestTCPOwnerCoalescesConcurrentIdenticalLookups(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		p := installOwnerTestPlatform(t, func() *ConnectionOwner {
			<-release
			return &ConnectionOwner{UID: 42}
		})
		var workers sync.WaitGroup
		for range 64 {
			workers.Go(func() {
				if uid, _ := lookupTestOwner(C.TCP, 1000); uid != 42 {
					t.Errorf("TCP burst owner = %d", uid)
				}
			})
		}
		synctest.Wait()
		if calls := p.calls.Load(); calls != 1 {
			t.Errorf("concurrent TCP lookups issued %d calls", calls)
		}
		close(release)
		workers.Wait()
	})
}

func TestOverlappingUDPOwnerLookupsDoNotShareAnEarlierSample(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var sampled atomic.Int32
	installOwnerTestPlatform(t, func() *ConnectionOwner {
		if sampled.Add(1) == 1 {
			close(entered)
			<-release
			return &ConnectionOwner{UID: 42}
		}
		return &ConnectionOwner{UID: 73}
	})
	first := make(chan uint32, 1)
	go func() { uid, _ := lookupTestOwner(C.UDP, 1000); first <- uid }()
	<-entered
	second, _ := lookupTestOwner(C.UDP, 1000)
	close(release)
	if old := <-first; old != 42 || second != 73 {
		t.Fatalf("overlapping UDP owners = %d, %d", old, second)
	}
}

func TestUDPOwnerAlwaysRechecksReassignedTuple(t *testing.T) {
	var next *ConnectionOwner
	p := installOwnerTestPlatform(t, func() *ConnectionOwner { return next })
	for _, owner := range []ConnectionOwner{{UID: 42, PackageName: "app.first"}, {UID: 73, PackageName: "app.second"}, {}, {UID: 17}} {
		next = &owner
		if uid, name := lookupTestOwner(C.UDP, 1000); uid != uint32(owner.UID) || name != owner.PackageName {
			t.Fatalf("reused tuple owner = %d %q, want %+v", uid, name, owner)
		}
	}
	if p.calls.Load() != 4 {
		t.Fatal("completed lookup was reused")
	}
}

func TestOwnerBurstWaitsForAvailableBinderSlots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		useOwnerSlotsInTestBubble(t)
		var active, peak atomic.Int32
		p := installOwnerTestPlatform(t, func() *ConnectionOwner {
			n := active.Add(1)
			for old := peak.Load(); old < n && !peak.CompareAndSwap(old, n); old = peak.Load() {
			}
			time.Sleep(2 * time.Millisecond)
			active.Add(-1)
			return &ConnectionOwner{UID: 42}
		})
		var workers sync.WaitGroup
		for i := range 24 {
			workers.Go(func() {
				if uid, _ := lookupTestOwner(C.TCP, uint16(1000+i)); uid != 42 {
					t.Errorf("burst tuple %d owner = %d", i, uid)
				}
			})
		}
		workers.Wait()
		if peak.Load() != 8 || p.calls.Load() != 24 {
			t.Fatalf("peak active = %d, calls = %d", peak.Load(), p.calls.Load())
		}
	})
}

func TestOwnerSlotWaitSharesLookupDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		useOwnerSlotsInTestBubble(t)
		p := installOwnerTestPlatform(t, func() *ConnectionOwner {
			time.Sleep(80 * time.Millisecond)
			return &ConnectionOwner{UID: 42}
		})
		var workers sync.WaitGroup
		for i := range 8 {
			workers.Go(func() { lookupTestOwner(C.UDP, uint16(1000+i)) })
		}
		synctest.Wait()
		start := time.Now()
		if uid, _ := lookupTestOwner(C.UDP, 2000); uid != 0 || time.Since(start) != androidOwnerTimeout {
			t.Fatalf("queued owner = %d after %s", uid, time.Since(start))
		}
		if p.calls.Load() != 9 || len(androidConnectionOwnerSlots) != 1 {
			t.Fatal("timed-out Binder call lost its slot")
		}
		workers.Wait()
		time.Sleep(80 * time.Millisecond)
		synctest.Wait()
		if len(androidConnectionOwnerSlots) != 0 {
			t.Fatal("completed Binder call retained its slot")
		}
	})
}

// The virtual clock advances only when every blocked channel belongs to the bubble.
func useOwnerSlotsInTestBubble(t *testing.T) {
	t.Helper()
	original := androidConnectionOwnerSlots
	androidConnectionOwnerSlots = make(chan struct{}, cap(original))
	t.Cleanup(func() { androidConnectionOwnerSlots = original })
}

func TestStalledUDPOwnerExpiresWithoutReleasingBinderSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		first, second := make(chan struct{}), make(chan struct{})
		var started atomic.Int32
		p := installOwnerTestPlatform(t, func() *ConnectionOwner {
			if started.Add(1) == 1 {
				<-first
				return &ConnectionOwner{UID: 70}
			}
			<-second
			return &ConnectionOwner{UID: 71}
		})
		results := make(chan uint32, 2)
		look := func() { uid, _ := lookupTestOwner(C.UDP, 1000); results <- uid }
		go look()
		synctest.Wait()
		time.Sleep(100 * time.Millisecond)
		if uid := <-results; uid != 0 || len(androidConnectionOwnerSlots) != 1 {
			t.Fatal("deadline must release the caller but retain the Binder slot")
		}
		go look()
		synctest.Wait()
		close(first)
		synctest.Wait()
		go look() // Each UDP ingress takes a fresh owner sample.
		synctest.Wait()
		close(second)
		if <-results != 71 || <-results != 71 || p.calls.Load() != 3 {
			t.Fatal("replacement lookup was lost or an expired owner was returned")
		}
	})
}

func TestUDPOwnerInvalidationRejectsInflightResult(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var older atomic.Bool
	p := installOwnerTestPlatform(t, func() *ConnectionOwner {
		if older.CompareAndSwap(false, true) {
			close(started)
			<-release
			return &ConnectionOwner{UID: 100}
		}
		return &ConnectionOwner{UID: 101}
	})
	result := make(chan uint32, 1)
	go func() { uid, _ := lookupTestOwner(C.UDP, 1000); result <- uid }()
	<-started
	ClearConnectionOwnerCache()
	uid, _ := lookupTestOwner(C.UDP, 1000)
	close(release)
	if old := <-result; old != 0 || uid != 101 {
		t.Fatalf("retired owner = %d, new owner = %d", old, uid)
	}
	if uid, _ := lookupTestOwner(C.UDP, 1000); uid != 101 || p.calls.Load() != 3 {
		t.Fatal("retired lookup replaced the current result")
	}
}

func TestUDPOwnerClearedAtRuntimeBoundaries(t *testing.T) {
	var nextUID atomic.Int32
	p := installOwnerTestPlatform(t, func() *ConnectionOwner { return &ConnectionOwner{UID: nextUID.Add(1)} })
	setInitializedRuntimeStateForTest()
	t.Cleanup(resetRuntimeStateForTest)
	state.mu.Lock()
	state.platform = p
	state.homeDir, state.tempDir = t.TempDir(), t.TempDir()
	home, temp := state.homeDir, state.tempDir
	state.mu.Unlock()
	for _, transition := range []struct {
		name string
		run  func()
	}{
		{"initial", func() {}},
		{"package change", ClearConnectionOwnerCache},
		{"load", func() { _ = LoadConfig("") }},
		{"reload", func() { _ = ReloadConfig("") }},
		{"platform refresh", func() {
			if err := Init(home, temp, p); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		before := p.calls.Load()
		transition.run()
		if uid, _ := lookupTestOwner(C.UDP, 1000); uid != uint32(before+1) {
			t.Fatalf("%s reused owner %d", transition.name, uid)
		}
	}
	for _, stop := range []func(){StopTun, func() {
		if err := Shutdown(); err != nil {
			t.Fatal(err)
		}
	}} {
		stop()
		if uid, _ := lookupTestOwner(C.UDP, 1000); uid != 0 {
			t.Fatal("retired TUN still returned an owner")
		}
		before := p.calls.Load()
		state.mu.Lock()
		state.platform, state.underlay = p, &underlaySession{}
		state.mu.Unlock()
		if uid, _ := lookupTestOwner(C.UDP, 1000); uid != uint32(before+1) {
			t.Fatalf("successor reused owner %d", uid)
		}
	}
}
