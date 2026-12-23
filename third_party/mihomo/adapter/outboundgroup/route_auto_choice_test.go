package outboundgroup

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func TestNativeAutoChoiceOriginalCacheOrderPinAndBusy(t *testing.T) {
	first, _, provider := routeInspectionFixture(t)
	providers := []P.ProxyProvider{provider}
	option := GroupCommonOption{Name: "bounded-native", URL: "http://127.0.0.1:0", Lazy: true}
	u, _ := NewURLTest(option, URLTestOption{Tolerance: 31}, first, providers)
	f, _ := NewFallback(option, FallbackOption{}, first, providers)
	ctx := context.Background()
	for _, group := range []interface {
		TryNativeAutoChoice(context.Context) (C.Proxy, uint64, error)
		ReadNativeAutoChoice(context.Context) (C.Proxy, uint64, bool)
	}{u, f} {
		if child, generation, err := group.TryNativeAutoChoice(ctx); child != nil || generation != 0 || err == nil {
			t.Fatal("cold automatic member cache was silently warmed")
		}
	}
	if u.fast(false) != first || f.findAliveProxy(false) != first {
		t.Fatal("ordinary ordered original choice changed")
	}
	source := ruleauthority.Read()
	versions := append([]uint32(nil), u.providerVersions...)
	proxies := append([]C.Proxy(nil), u.providerProxies...)
	for _, group := range []interface {
		TryNativeAutoChoice(context.Context) (C.Proxy, uint64, error)
		ReadNativeAutoChoice(context.Context) (C.Proxy, uint64, bool)
	}{u, f} {
		child, generation, err := group.TryNativeAutoChoice(ctx)
		if err != nil || child != first || generation == 0 {
			t.Fatal("bounded choice diverged from native cache", err)
		}
		read, currentGeneration, known := group.ReadNativeAutoChoice(ctx)
		if !known || read != first || currentGeneration != generation {
			t.Fatal("pure read changed native generation")
		}
	}
	u.getProxiesMutex.Lock()
	started := time.Now()
	if _, _, err := u.TryNativeAutoChoice(ctx); err == nil || time.Since(started) > 100*time.Millisecond {
		t.Fatal("contended member cache waited or guessed")
	}
	u.getProxiesMutex.Unlock()
	u.selectionMutex.Lock()
	u.fastCache.Store(nil)
	if _, _, err := u.TryNativeAutoChoice(ctx); err == nil {
		t.Fatal("busy native algorithm guessed choice")
	}
	u.selectionMutex.Unlock()
	if !ruleauthority.Current(source) || !reflect.DeepEqual(versions, u.providerVersions) || !reflect.DeepEqual(proxies, u.providerProxies) || u.failedTimes != 0 || f.failedTimes != 0 {
		t.Fatal("bounded decline changed publication/provider cache/negative health")
	}
	u.ForceSet("unresolved-pin")
	f.ForceSet("unresolved-pin")
	for _, group := range []interface {
		TryNativeAutoChoice(context.Context) (C.Proxy, uint64, error)
	}{u, f} {
		if _, _, err := group.TryNativeAutoChoice(ctx); err == nil {
			t.Fatal("manual automatic pin bypassed")
		}
	}
}

func TestURLTestRefreshReplacesCachedSameNameAdapterImmediately(t *testing.T) {
	old := routeInspectionProxy(t, "stable-name", "reject")
	current := routeInspectionProxy(t, "stable-name", "direct")
	member := old
	pd, err := AP.NewProxySetProvider("refresh", 0, []map[string]any{{"type": "direct"}},
		func([]byte) ([]C.Proxy, error) { return []C.Proxy{member}, nil },
		resource.NewFileVehicle(filepath.Join(t.TempDir(), "provider.yaml")), AP.NewHealthCheck(nil, "", 0, 0, true, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer pd.Close()
	group, err := NewURLTest(GroupCommonOption{Name: "url-test"}, URLTestOption{}, old, []P.ProxyProvider{pd})
	if err != nil || group.Unwrap(nil, false) != old {
		t.Fatal("could not prime original URL-test choice", err)
	}
	member = current
	if _, same, err := pd.SideUpdate([]byte("updated")); err != nil || same {
		t.Fatal("could not publish replacement", err, same)
	}
	if got := group.Unwrap(nil, true); got != current {
		t.Fatal("cached URL-test choice still routes to the retired adapter type", got.Type())
	}
	if got, _, err := group.TryNativeAutoChoice(t.Context()); err != nil || got != current {
		t.Fatal("bounded selection did not retain the new native choice", got, err)
	}
	ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	deadline := time.Now().Add(time.Second)
	_ = ln.SetDeadline(deadline)
	target := ln.Addr().(*net.TCPAddr).AddrPort()
	conn, err := group.DialContext(t.Context(), &C.Metadata{NetWork: C.TCP, DstIP: target.Addr(), DstPort: target.Port()})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("replacement")); err != nil {
		t.Fatal(err)
	}
	peer, err := ln.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetReadDeadline(deadline)
	data := make([]byte, len("replacement"))
	if _, err := io.ReadFull(peer, data); err != nil || string(data) != "replacement" {
		t.Fatal("subsequent connection did not use the replacement", err)
	}
}

func TestURLTestKeepsOnlyHealthyCurrentMembersWithinTolerance(t *testing.T) {
	first := routeInspectionProxy(t, "first", "direct")
	second := routeInspectionProxy(t, "second", "direct")
	retired := routeInspectionProxy(t, "second", "direct")
	members := []C.Proxy{first, second}
	for _, tc := range []struct {
		name              string
		previous, want    C.Proxy
		firstAlive        bool
		firstMS, secondMS uint16
		tolerance         uint16
	}{
		{"first member within tolerance", first, first, true, 115, 100, 15},
		{"improvement exceeds tolerance", first, second, true, 116, 100, 15},
		{"same name after provider replacement", retired, second, true, 200, 100, 15},
		{"latency plus tolerance above uint16", second, second, true, 65520, 65530, 30},
		{"unmeasured healthy member beats dead first", first, second, false, 65535, 65535, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			alive := func(p C.Proxy) bool { return p != first || tc.firstAlive }
			delay := func(p C.Proxy) uint16 {
				if p == first {
					return tc.firstMS
				}
				return tc.secondMS
			}
			if got := nativeSelectFast(members, "", tc.previous, tc.tolerance, alive, delay); got != tc.want {
				t.Fatalf("selected %p %s, want current member %p %s", got, got.Name(), tc.want, tc.want.Name())
			}
		})
	}
}

func TestFallbackFailedPinRestoresConfiguredPriority(t *testing.T) {
	down := routeInspectionProxy(t, "down", "direct")
	preferred := routeInspectionProxy(t, "preferred", "direct")
	pinned := routeInspectionProxy(t, "pinned", "direct")
	backup := routeInspectionProxy(t, "backup", "direct")
	members := []C.Proxy{down, preferred, pinned, backup}
	alive := func(p C.Proxy) bool { return p == preferred || p == backup }
	for _, tc := range []struct {
		pin, replacement string
		want             C.Proxy
		shouldClear      bool
	}{
		{"pinned", "", preferred, true},
		{"missing", "", preferred, false},
		{"backup", "", backup, false},
		{"pinned", "backup", backup, true},
	} {
		cleared := false
		got := nativeSelectFirstAlive(members, tc.pin, alive, func(pin string) string {
			cleared = true
			if pin != tc.pin {
				t.Fatal("cleared a different pin", pin)
			}
			return tc.replacement
		})
		if got != tc.want || cleared != tc.shouldClear {
			t.Errorf("pin %q, replacement %q: got %q, cleared %v; want %q, cleared %v", tc.pin, tc.replacement, got.Name(), cleared, tc.want.Name(), tc.shouldClear)
		}
	}
}

func TestConcurrentAutomaticReadersKeepOriginalHealthySelection(t *testing.T) {
	first, _, provider := routeInspectionFixture(t)
	option := GroupCommonOption{Name: "concurrent", URL: "http://127.0.0.1:0", Lazy: true}
	providers := []P.ProxyProvider{provider}
	f, _ := NewFallback(option, FallbackOption{}, first, providers)
	u, _ := NewURLTest(option, URLTestOption{}, first, providers)
	if f.findAliveProxy(false) != first || u.fast(false) != first {
		t.Fatal("initial member")
	}
	ctx := context.Background()
	for _, group := range []struct {
		base     *GroupBase
		choice   func(context.Context) (C.Proxy, uint64, error)
		read     func(context.Context) (C.Proxy, uint64, bool)
		ordinary func(bool) C.Proxy
	}{{f.GroupBase, f.TryNativeAutoChoice, f.ReadNativeAutoChoice, f.findAliveProxy}, {u.GroupBase, u.TryNativeAutoChoice, u.ReadNativeAutoChoice, u.fast}} {
		_, initial, ok := group.read(ctx)
		if !ok || initial == 0 {
			t.Fatal("not warm")
		}
		// An ordinary provider reader must never cause a false revocation.
		group.base.getProxiesMutex.RLock()
		candidate, revision, err := group.choice(ctx)
		group.base.getProxiesMutex.RUnlock()
		if err != nil || candidate != first || revision != initial {
			t.Fatal("peer reader excluded an authorized branch", err)
		}
		start := make(chan struct{})
		var workers sync.WaitGroup
		for i := 0; i < 12; i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				<-start
				for visit := 0; visit < 96; visit++ {
					now := group.ordinary(false)
					c, g, e := group.choice(ctx)
					rc, rg, known := group.read(ctx)
					if now != first || e != nil || !known || c != first || rc != first || g != initial || rg != initial {
						t.Error("contention invented a source loss or a new generation")
						return
					}
				}
			}()
		}
		close(start)
		workers.Wait()
		group.base.getProxiesMutex.Lock()
		_, _, err = group.choice(ctx)
		group.base.getProxiesMutex.Unlock()
		if err == nil {
			t.Fatal("an actual publication guard was bypassed")
		}
	}
}

func TestNativeSelectorWitnessChecksTheExactOriginalAndGeneration(t *testing.T) {
	first, second, provider := routeInspectionFixture(t)
	s, err := NewSelector(GroupCommonOption{Name: "scoped"}, SelectorOption{}, first, []P.ProxyProvider{provider})
	if err != nil {
		t.Fatal(err)
	}
	s.selected.Store("unresolved")
	ctx := context.Background()
	if s.MatchesNativeSelectorChoice("unresolved", first, 1) {
		t.Fatal("cold source authorized a default")
	}
	chosen, g, err := s.TryNativeAutoChoice(ctx)
	if err != nil || chosen != first || g == 0 || !s.MatchesNativeSelectorChoice("unresolved", first, g) {
		t.Fatal("unresolved first-member semantics changed", err)
	}
	if s.MatchesNativeSelectorChoice(first.Name(), first, g) || s.MatchesNativeSelectorChoice("unresolved", second, g) || s.MatchesNativeSelectorChoice("unresolved", first, g+1) {
		t.Fatal("foreign preference, member or generation was accepted")
	}
	s.selected.Store(second.Name())
	if s.MatchesNativeSelectorChoice("unresolved", first, g) {
		t.Fatal("a changed preference kept old selection current")
	}
	if _, _, ok := s.ReadNativeAutoChoice(ctx); ok {
		t.Fatal("unrecorded new preference borrowed the previous generation")
	}
	b, gb, err := s.TryNativeAutoChoice(ctx)
	if err != nil || b != second || gb <= g || !s.MatchesNativeSelectorChoice(second.Name(), second, gb) {
		t.Fatal("fresh observed choice not recognized", err)
	}
	s.selected.Store("unresolved")
	a, ga, err := s.TryNativeAutoChoice(ctx)
	if err != nil || a != first || ga <= gb || s.MatchesNativeSelectorChoice("unresolved", first, g) || !s.MatchesNativeSelectorChoice("unresolved", first, ga) {
		t.Fatal("ABA reused old generation", err)
	}
	for i := 0; i < 32; i++ {
		if _, observed, ok := s.ReadNativeAutoChoice(ctx); !ok || observed != ga {
			t.Fatal("read changed a generation")
		}
	}
}
