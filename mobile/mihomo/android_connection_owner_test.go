package mihomo

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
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

func TestUDPOwnerSharedBurstExpiryAndTCP(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	p := installOwnerTestPlatform(t, func() *ConnectionOwner {
		once.Do(func() { close(started) })
		<-release
		return &ConnectionOwner{UID: 42, PackageName: "app.example"}
	})
	var workers sync.WaitGroup
	for i := 0; i < 64; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if uid, name := lookupTestOwner(C.UDP, 1000); uid != 42 || name != "app.example" {
				t.Errorf("burst owner = %d %q", uid, name)
			}
		}()
	}
	<-started
	close(release)
	workers.Wait()
	if p.calls.Load() != 1 {
		t.Fatalf("one UDP tuple issued %d lookups", p.calls.Load())
	}
	time.Sleep(udpOwnerTTL)
	lookupTestOwner(C.UDP, 1000)
	lookupTestOwner(C.TCP, 1000)
	lookupTestOwner(C.TCP, 1000)
	if p.calls.Load() != 4 {
		t.Fatalf("expiry and two TCP dials: %d lookups", p.calls.Load())
	}
}

func TestUDPOwnerRetriesFailuresAndBoundsPositiveCache(t *testing.T) {
	var attempts atomic.Int32
	p := installOwnerTestPlatform(t, func() *ConnectionOwner {
		if attempts.Add(1) == 1 {
			return nil
		}
		return &ConnectionOwner{UID: 17} // Known UID without a unique package.
	})
	if uid, _ := lookupTestOwner(C.UDP, 1); uid != 0 {
		t.Fatal("unknown owner accepted")
	}
	for port := 1; port <= udpOwnerCapacity+1; port++ {
		if uid, name := lookupTestOwner(C.UDP, uint16(port)); uid != 17 || name != "" {
			t.Fatalf("lookup %d = %d %q", port, uid, name)
		}
	}
	before := p.calls.Load()
	lookupTestOwner(C.UDP, udpOwnerCapacity+1)
	lookupTestOwner(C.UDP, 1)
	if p.calls.Load() != before+1 {
		t.Fatal("expected only the evicted tuple to be queried again")
	}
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
	if uid, _ := lookupTestOwner(C.UDP, 1000); uid != 101 || p.calls.Load() != 2 {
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
