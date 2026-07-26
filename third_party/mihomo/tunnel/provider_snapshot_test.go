package tunnel

import (
	"sync"
	"testing"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

func TestProviderSnapshotGettersSynchronizeWithReplacement(t *testing.T) {
	previousProxies := Proxies()
	previousProviders := Providers()
	previousRules := Rules()
	previousRuleProviders := RuleProviders()
	t.Cleanup(func() {
		UpdateProxies(previousProxies, previousProviders)
		UpdateRules(previousRules, nil, previousRuleProviders)
	})

	const iterations = 1000
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		for i := 0; i < iterations; i++ {
			UpdateProxies(
				make(map[string]C.Proxy),
				make(map[string]P.ProxyProvider),
			)
			UpdateRules(
				nil,
				nil,
				make(map[string]P.RuleProvider),
			)
		}
	}()
	go func() {
		defer workers.Done()
		for i := 0; i < iterations; i++ {
			_ = len(Proxies())
			_ = len(Providers())
			_ = len(RuleProviders())
			_ = len(Tunnel.Proxies())
			_ = len(Tunnel.Providers())
			_ = len(Tunnel.RuleProviders())
		}
	}()
	workers.Wait()
}
