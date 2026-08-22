package outboundgroup

import (
	"sync"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func TestManualGroupSelectionPublishesAuthorityAndRetainsOrdinaryGroup(t *testing.T) {
	first := adapter.NewProxy(outbound.NewDirectWithOption(outbound.DirectOption{Name: "first"}))
	second := adapter.NewProxy(outbound.NewDirectWithOption(outbound.DirectOption{Name: "second"}))
	members := []C.Proxy{first, second}
	hc := AP.NewHealthCheck(members, "", 0, 0, true, nil)
	p, err := AP.NewCompatibleProvider("fixture", members, hc)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	providers := []P.ProxyProvider{p}
	s, _ := NewSelector(GroupCommonOption{Name: "selector"}, SelectorOption{}, first, providers)
	f, _ := NewFallback(GroupCommonOption{Name: "fallback"}, FallbackOption{}, first, providers)
	u, _ := NewURLTest(GroupCommonOption{Name: "urltest"}, URLTestOption{}, first, providers)
	groups := []interface {
		Set(string) error
		ForceSet(string)
		Now() string
	}{s, f, u}
	for _, group := range groups {
		before := ruleauthority.Read()
		if err := group.Set("second"); err != nil {
			t.Fatal(err)
		}
		if ruleauthority.Current(before) || group.Now() != "second" {
			t.Fatal("manual Set did not publish before returning the selected node")
		}
		before = ruleauthority.Read()
		group.ForceSet("first")
		if ruleauthority.Current(before) || group.Now() != "first" {
			t.Fatal("ForceSet failed to invalidate the previous authority")
		}
		before = ruleauthority.Read()
		if err := group.Set("missing"); err == nil || !ruleauthority.Current(before) {
			t.Fatal("invalid selection mutated authority")
		}
	}
	// Concurrent live selection must not race the normal group read path.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			s.ForceSet("second")
			f.ForceSet("second")
			u.ForceSet("second")
		}
	}()
	for i := 0; i < 300; i++ {
		_ = s.Now()
		_ = f.Now()
		_ = u.Now()
	}
	wg.Wait()
}
