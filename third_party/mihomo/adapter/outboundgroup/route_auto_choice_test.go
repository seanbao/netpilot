package outboundgroup

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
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
	u.fastSingle.Reset()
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
