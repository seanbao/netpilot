package resolver

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/trie"

	"github.com/metacubex/randv2"
	"github.com/miekg/dns"
)

var (
	// DefaultResolver aim to resolve ip
	DefaultResolver Resolver

	// ProxyServerHostResolver resolve ip for proxies server host, only nil when DefaultResolver is nil
	ProxyServerHostResolver Resolver

	// DirectHostResolver resolve ip for direct outbound host, only nil when DefaultResolver is nil
	DirectHostResolver Resolver

	// SystemResolver always using system dns, and was init in dns module
	SystemResolver Resolver

	// DisableIPv6 means don't resolve ipv6 host
	// default value is true
	DisableIPv6 = true

	// DefaultHosts aim to resolve hosts
	DefaultHosts = NewHosts(trie.New[HostValue]())

	// DefaultDNSTimeout defined the default dns request timeout
	DefaultDNSTimeout = time.Second * 5
)

var (
	ErrIPNotFound   = errors.New("couldn't find ip")
	ErrIPVersion    = errors.New("ip version error")
	ErrIPv6Disabled = errors.New("ipv6 disabled")
)

type Resolver interface {
	LookupIP(ctx context.Context, host string) (ips []netip.Addr, err error)
	LookupIPv4(ctx context.Context, host string) (ips []netip.Addr, err error)
	LookupIPv6(ctx context.Context, host string) (ips []netip.Addr, err error)
	ResolveECH(ctx context.Context, host string) ([]byte, error)
	ExchangeContext(ctx context.Context, m *dns.Msg) (msg *dns.Msg, err error)
	Invalid() bool
	ClearCache()
	ResetConnection()
}

// BootstrapDNS travels with a candidate's HTTP and nested proxy/DNS dials.
// Explicit upstream resolvers (e.g. default-nameserver) retain their role.
type BootstrapDNS struct {
	Hosts                Hosts
	UseSystemHosts, IPv6 bool
	Main, Direct, Proxy  Resolver
}

type bootstrapDNSKey struct{}

func (b *BootstrapDNS) WithContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, bootstrapDNSKey{}, b)
}

func BootstrapFromContext(ctx context.Context) *BootstrapDNS {
	b, _ := ctx.Value(bootstrapDNSKey{}).(*BootstrapDNS)
	return b
}

func DefaultResolverFor(ctx context.Context) Resolver {
	if b := BootstrapFromContext(ctx); b != nil {
		return b.Main
	}
	return DefaultResolver
}

func ProxyResolverFor(ctx context.Context) Resolver {
	if b := BootstrapFromContext(ctx); b != nil {
		return b.Proxy
	}
	return ProxyServerHostResolver
}

func DirectResolverFor(ctx context.Context) Resolver {
	if b := BootstrapFromContext(ctx); b != nil {
		return b.Direct
	}
	return DirectHostResolver
}

func (b *BootstrapDNS) lookup(ctx context.Context, host string, r Resolver, family int) ([]netip.Addr, error) {
	if family == 6 && !b.IPv6 {
		return nil, ErrIPv6Disabled
	}
	if node, found := b.Hosts.search(host, false, b.UseSystemHosts); found {
		var ips []netip.Addr
		for _, ip := range node.IPs {
			if (ip.Is4() && family != 6) || (ip.Is6() && b.IPv6 && family != 4) {
				ips = append(ips, ip)
			}
		}
		if len(ips) == 0 {
			return nil, ErrIPVersion
		}
		return ips, nil
	} else if node != nil && node.IsDomain {
		host = node.Domain
	}
	if r == nil || !r.Invalid() {
		r = b.Main
	}
	switch {
	case family == 4 || !b.IPv6:
		return r.LookupIPv4(ctx, host)
	case family == 6:
		return r.LookupIPv6(ctx, host)
	default:
		return r.LookupIP(ctx, host)
	}
}

// LookupIPv4WithResolver same as LookupIPv4, but with a resolver
func LookupIPv4WithResolver(ctx context.Context, host string, r Resolver) ([]netip.Addr, error) {
	if b := BootstrapFromContext(ctx); b != nil {
		return b.lookup(ctx, host, r, 4)
	}
	if node, ok := DefaultHosts.Search(host, false); ok {
		if addrs := utils.Filter(node.IPs, func(ip netip.Addr) bool {
			return ip.Is4()
		}); len(addrs) > 0 {
			return addrs, nil
		}
	}

	ip, err := netip.ParseAddr(host)
	if err == nil {
		ip = ip.Unmap()
		if ip.Is4() {
			return []netip.Addr{ip}, nil
		}
		return []netip.Addr{}, ErrIPVersion
	}

	if r != nil && r.Invalid() {
		return r.LookupIPv4(ctx, host)
	}

	return SystemResolver.LookupIPv4(ctx, host)
}

// LookupIPv4 with a host, return ipv4 list
func LookupIPv4(ctx context.Context, host string) ([]netip.Addr, error) {
	return LookupIPv4WithResolver(ctx, host, DefaultResolverFor(ctx))
}

// ResolveIPv4WithResolver same as ResolveIPv4, but with a resolver
func ResolveIPv4WithResolver(ctx context.Context, host string, r Resolver) (netip.Addr, error) {
	ips, err := LookupIPv4WithResolver(ctx, host, r)
	if err != nil {
		return netip.Addr{}, err
	} else if len(ips) == 0 {
		return netip.Addr{}, fmt.Errorf("%w: %s", ErrIPNotFound, host)
	}
	return ips[randv2.IntN(len(ips))], nil
}

// ResolveIPv4 with a host, return ipv4
func ResolveIPv4(ctx context.Context, host string) (netip.Addr, error) {
	return ResolveIPv4WithResolver(ctx, host, DefaultResolverFor(ctx))
}

// LookupIPv6WithResolver same as LookupIPv6, but with a resolver
func LookupIPv6WithResolver(ctx context.Context, host string, r Resolver) ([]netip.Addr, error) {
	if b := BootstrapFromContext(ctx); b != nil {
		return b.lookup(ctx, host, r, 6)
	}
	if DisableIPv6 {
		return nil, ErrIPv6Disabled
	}

	if node, ok := DefaultHosts.Search(host, false); ok {
		if addrs := utils.Filter(node.IPs, func(ip netip.Addr) bool {
			return ip.Is6()
		}); len(addrs) > 0 {
			return addrs, nil
		}
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.Is6() {
			return []netip.Addr{ip}, nil
		}
		return nil, ErrIPVersion
	}

	if r != nil && r.Invalid() {
		return r.LookupIPv6(ctx, host)
	}

	return SystemResolver.LookupIPv6(ctx, host)
}

// LookupIPv6 with a host, return ipv6 list
func LookupIPv6(ctx context.Context, host string) ([]netip.Addr, error) {
	return LookupIPv6WithResolver(ctx, host, DefaultResolverFor(ctx))
}

// ResolveIPv6WithResolver same as ResolveIPv6, but with a resolver
func ResolveIPv6WithResolver(ctx context.Context, host string, r Resolver) (netip.Addr, error) {
	ips, err := LookupIPv6WithResolver(ctx, host, r)
	if err != nil {
		return netip.Addr{}, err
	} else if len(ips) == 0 {
		return netip.Addr{}, fmt.Errorf("%w: %s", ErrIPNotFound, host)
	}
	return ips[randv2.IntN(len(ips))], nil
}

func ResolveIPv6(ctx context.Context, host string) (netip.Addr, error) {
	return ResolveIPv6WithResolver(ctx, host, DefaultResolverFor(ctx))
}

// FamilyResolver can deliver each policy-filtered family independently.
// The callback runs synchronously within LookupIPForDial, at most once per
// family. Only the intended dial subscribes, never a nested DNS request.
type FamilyResolver interface {
	Resolver
	LookupIPForDial(context.Context, string, func([]netip.Addr)) error
}

// Resolve the choice on the caller before any workers start. A late worker
// must not keep re-reading process-wide hosts or IP policy after handoff.
// Overrides, bootstrap and system resolution stay on their original paths.
func ConcurrentDialResolver(ctx context.Context, host string, r Resolver) FamilyResolver {
	f, ok := r.(FamilyResolver)
	if !ok || ctx.Err() != nil || BootstrapFromContext(ctx) != nil || DisableIPv6 || !r.Invalid() {
		return nil
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return nil
	}
	if _, found := DefaultHosts.Search(host, false); found {
		return nil
	}
	return f
}

// LookupIPWithResolver same as LookupIP, but with a resolver
func LookupIPWithResolver(ctx context.Context, host string, r Resolver) ([]netip.Addr, error) {
	if b := BootstrapFromContext(ctx); b != nil {
		return b.lookup(ctx, host, r, 0)
	}
	if node, ok := DefaultHosts.Search(host, false); ok {
		return node.IPs, nil
	}

	if r != nil && r.Invalid() {
		if DisableIPv6 {
			return r.LookupIPv4(ctx, host)
		}
		return r.LookupIP(ctx, host)
	} else if DisableIPv6 {
		return LookupIPv4WithResolver(ctx, host, r)
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return []netip.Addr{ip}, nil
	}

	return SystemResolver.LookupIP(ctx, host)
}

// LookupIP with a host, return ip
func LookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	return LookupIPWithResolver(ctx, host, DefaultResolverFor(ctx))
}

// ResolveIPWithResolver same as ResolveIP, but with a resolver
func ResolveIPWithResolver(ctx context.Context, host string, r Resolver) (netip.Addr, error) {
	ips, err := LookupIPWithResolver(ctx, host, r)
	if err != nil {
		return netip.Addr{}, err
	} else if len(ips) == 0 {
		return netip.Addr{}, fmt.Errorf("%w: %s", ErrIPNotFound, host)
	}
	ipv4s, ipv6s := SortationAddr(ips)
	if len(ipv4s) > 0 {
		return ipv4s[randv2.IntN(len(ipv4s))], nil
	}
	return ipv6s[randv2.IntN(len(ipv6s))], nil
}

// ResolveIP with a host, return ip and priority return TypeA
func ResolveIP(ctx context.Context, host string) (netip.Addr, error) {
	return ResolveIPWithResolver(ctx, host, DefaultResolverFor(ctx))
}

// ResolveIPPrefer6WithResolver same as ResolveIP, but with a resolver
func ResolveIPPrefer6WithResolver(ctx context.Context, host string, r Resolver) (netip.Addr, error) {
	ips, err := LookupIPWithResolver(ctx, host, r)
	if err != nil {
		return netip.Addr{}, err
	} else if len(ips) == 0 {
		return netip.Addr{}, fmt.Errorf("%w: %s", ErrIPNotFound, host)
	}
	ipv4s, ipv6s := SortationAddr(ips)
	if len(ipv6s) > 0 {
		return ipv6s[randv2.IntN(len(ipv6s))], nil
	}
	return ipv4s[randv2.IntN(len(ipv4s))], nil
}

// ResolveIPPrefer6 with a host, return ip and priority return TypeAAAA
func ResolveIPPrefer6(ctx context.Context, host string) (netip.Addr, error) {
	return ResolveIPPrefer6WithResolver(ctx, host, DefaultResolverFor(ctx))
}

func ResolveECHWithResolver(ctx context.Context, host string, r Resolver) ([]byte, error) {
	if r != nil && r.Invalid() {
		return r.ResolveECH(ctx, host)
	}
	return SystemResolver.ResolveECH(ctx, host)
}

func ResolveECH(ctx context.Context, host string) ([]byte, error) {
	return ResolveECHWithResolver(ctx, host, DefaultResolverFor(ctx))
}

func ClearCache() {
	if DefaultResolver != nil {
		go DefaultResolver.ClearCache()
	}
	go SystemResolver.ClearCache() // SystemResolver unneeded check nil
}

// FlushUnderlay detaches all transports before publishing any fresh cache generation.
func FlushUnderlay() {
	SystemResolver.ResetConnection()
	if DefaultResolver != nil {
		DefaultResolver.ResetConnection()
	}
	ClearCacheSync()
}

// ClearCacheSync clears both cache generations before returning.
func ClearCacheSync() {
	// A configured resolver can bootstrap through the system cache.
	SystemResolver.ClearCache()
	if DefaultResolver != nil {
		DefaultResolver.ClearCache()
	}
}

func ResetConnection() {
	if DefaultResolver != nil {
		go DefaultResolver.ResetConnection()
	}
	go SystemResolver.ResetConnection() // SystemResolver unneeded check nil
}

func SortationAddr(ips []netip.Addr) (ipv4s, ipv6s []netip.Addr) {
	for _, v := range ips {
		if v.Unmap().Is4() {
			ipv4s = append(ipv4s, v)
		} else {
			ipv6s = append(ipv6s, v)
		}
	}
	return
}
