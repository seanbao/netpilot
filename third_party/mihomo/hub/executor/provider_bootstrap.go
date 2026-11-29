package executor

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/component/ca"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
)

func needsHTTPBootstrap[T P.Provider](providers map[string]T) bool {
	for _, provider := range providers {
		if provider.VehicleType() == P.HTTP {
			if p, ok := any(provider).(interface{ Initialized() bool }); !ok || !p.Initialized() {
				return true
			}
		}
	}
	return false
}

func bootstrapContext(ctx context.Context, cfg *config.Config) (context.Context, func(), error) {
	ctx, err := ca.WithCertificates(ctx, cfg.TLS.CustomTrustCert)
	if err != nil {
		return nil, nil, fmt.Errorf("provider bootstrap trust: %w", err)
	}
	b := &resolver.BootstrapDNS{Hosts: resolver.NewHosts(cfg.Hosts), IPv6: cfg.General.IPv6, UseSystemHosts: cfg.DNS.UseSystemHosts}
	var rs dns.Resolvers
	if cfg.DNS.Enable {
		rs = configuredResolvers(cfg.DNS, b.IPv6 && cfg.DNS.IPv6)
	} else {
		rs.Resolver = dns.NewSystemResolver()
	}
	b.Main, b.Direct, b.Proxy = rs.Resolver, rs.Resolver, rs.Resolver
	if rs.DirectResolver.Invalid() {
		b.Direct = rs.DirectResolver
	}
	if rs.ProxyResolver.Invalid() {
		b.Proxy = rs.ProxyResolver
	}
	ctx = tunnel.WithBootstrapRouting(ctx, cfg.General.Mode, cfg.Proxies, cfg.Rules, cfg.SubRules, cfg.RuleProviders)
	return b.WithContext(ctx), rs.CloseBootstrap, nil
}

// Read configured membership, including static members which are themselves
// groups. GetProxies would substitute an empty group's runtime fallback.
func providerWaves(proxies map[string]C.Proxy, providers map[string]P.ProxyProvider) ([]map[string]P.ProxyProvider, error) {
	pending := make(map[string]int, len(providers))
	dependents := make(map[string][]string)
	for name, p := range providers {
		pending[name] = 0
		v, ok := p.(providerWithVehicle)
		if !ok || v.Vehicle().Proxy() == "" {
			continue
		}
		seen := make(map[string]bool)
		requires := make(map[string]bool)
		var visit func(C.Proxy)
		visit = func(proxy C.Proxy) {
			if proxy == nil || seen[proxy.Name()] {
				return
			}
			seen[proxy.Name()] = true
			if relay := proxy.ProxyInfo().DialerProxy; relay != "" {
				visit(proxies[relay])
			}
			group, ok := proxy.Adapter().(outboundgroup.ProxyGroup)
			if !ok {
				return
			}
			for _, member := range group.Providers() {
				if _, owned := providers[member.Name()]; owned {
					requires[member.Name()] = true
				}
				if member.VehicleType() == P.Compatible || member.VehicleType() == P.Inline {
					for _, child := range member.Proxies() {
						visit(child)
					}
				}
			}
		}
		visit(proxies[v.Vehicle().Proxy()])
		pending[name] = len(requires)
		for dependency := range requires {
			dependents[dependency] = append(dependents[dependency], name)
		}
	}
	var waves []map[string]P.ProxyProvider
	wave := make(map[string]P.ProxyProvider)
	for name, count := range pending {
		if count == 0 {
			wave[name] = providers[name]
		}
	}
	for len(wave) > 0 {
		waves = append(waves, wave)
		next := make(map[string]P.ProxyProvider)
		for name := range wave {
			delete(pending, name)
			for _, dependent := range dependents[name] {
				pending[dependent]--
				if pending[dependent] == 0 {
					next[dependent] = providers[dependent]
				}
			}
		}
		wave = next
	}
	if len(pending) != 0 {
		var blocked []string
		for name := range pending {
			blocked = append(blocked, name)
		}
		sort.Strings(blocked)
		return nil, fmt.Errorf("proxy provider dependency cycle blocks %s", strings.Join(blocked, ", "))
	}
	return waves, nil
}
