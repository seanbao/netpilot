package outboundgroup

import (
	"context"
	"errors"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func TestHTTPSRetryIsLocalToOneUnpinnedGroup(t *testing.T) {
	a := routeInspectionProxy(t, "one", "ss")
	b := routeInspectionProxy(t, "two", "ss")
	makeGroup := func(name string, members ...C.Proxy) *Fallback {
		pd := routeInspectionProvider(t, name, P.Compatible, members)
		f, err := NewFallback(GroupCommonOption{Name: name, Lazy: true}, FallbackOption{}, a, []P.ProxyProvider{pd})
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := makeGroup("resources", a, b)
	other := makeGroup("other", a, b)
	choice, degraded := f.PrepareHTTPSRetry()
	if choice == nil || degraded {
		t.Fatal("no automatic recovery")
	}
	ctx := choice(context.Background())
	inner := &C.Metadata{Type: C.INNER, NetWork: C.TCP}
	for _, v := range []struct {
		group *Fallback
		meta  *C.Metadata
		want  C.Proxy
	}{
		{f, inner, b}, {other, inner, a}, {f, &C.Metadata{Type: C.INNER, NetWork: C.UDP}, a}, {f, &C.Metadata{Type: C.TUN, NetWork: C.TCP}, a},
	} {
		got, err := v.group.dialMember(ctx, v.meta)
		if err != nil || got != v.want || f.Now() != a.Name() {
			t.Fatal("retry escaped its scope", err)
		}
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if got, err := f.dialMember(cancelled, inner); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled retry")
	}
	f.ForceSet("one")
	if bind, _ := f.PrepareHTTPSRetry(); bind != nil {
		t.Fatal("offer while pinned")
	}
	if got, err := f.dialMember(ctx, inner); got != nil || err == nil || f.Now() != "one" {
		t.Fatal("late pin was ignored")
	}
	if bind, _ := makeGroup("single", a).PrepareHTTPSRetry(); bind != nil {
		t.Fatal("one member was offered twice")
	}
	if bind, _ := makeGroup("direct", a, routeInspectionProxy(t, "last", "direct"), b).PrepareHTTPSRetry(); bind != nil {
		t.Fatal("crossed DIRECT in an ordered group")
	}
}
