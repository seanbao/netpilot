package tunnel

// WARNING: all function in this file should only be using in dns module

import (
	"context"
	"fmt"
	"net"
	"strings"

	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/component/dialer"
	"github.com/metacubex/mihomo/component/proxydialer"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

const DnsRespectRules = "RULES"

// WithBootstrapRouting keeps a private DNS upstream's named proxy, rule
// matches, and any nested dialer-proxy on the same candidate.
func WithBootstrapRouting(ctx context.Context, mode TunnelMode, proxies map[string]C.Proxy, rules []C.Rule, subRules map[string][]C.Rule, providers map[string]P.RuleProvider) context.Context {
	b := &proxydialer.BootstrapRouting{Proxies: proxies, DNSRoute: func(m *C.Metadata) (C.Proxy, C.Rule, error) {
		switch mode {
		case Direct:
			return proxies["DIRECT"], nil, nil
		case Global:
			return proxies["GLOBAL"], nil, nil
		default:
			// DNSDialer already resolved this upstream using its default nameserver.
			return matchRules(m, C.RuleMatchHelper{
				CheckPassRule: checkPassRule(m, proxies),
				RuleProvider:  func(name string) C.RuleProviderMatcher { return providers[name] },
			}, proxies, rules, subRules)
		}
	}}
	return b.WithContext(ctx)
}

type DNSDialer struct {
	r            resolver.Resolver
	proxyAdapter C.ProxyAdapter
	proxyName    string
}

func NewDNSDialer(r resolver.Resolver, proxyAdapter C.ProxyAdapter, proxyName string) *DNSDialer {
	return &DNSDialer{r: r, proxyAdapter: proxyAdapter, proxyName: proxyName}
}

// SupportsBoundedRecovery reports whether an IP endpoint can be dialled without
// entering a proxy, rule selector, interface override or recursive bootstrap.
func (d *DNSDialer) SupportsBoundedRecovery() bool {
	return d != nil && d.proxyAdapter == nil && d.proxyName == ""
}

// A background lookup must not enter another rule selection, a relay or
// an interface override. DIRECT is a reserved root, not a group label.
func (d *DNSDialer) SupportsBackgroundDNS() bool {
	return d != nil && d.proxyAdapter == nil && (d.proxyName == "" || d.proxyName == "DIRECT")
}

func (d *DNSDialer) upstreamProxy(ctx context.Context, metadata *C.Metadata) (C.ProxyAdapter, C.Rule, string, error) {
	if d.proxyAdapter != nil || d.proxyName == "" {
		return d.proxyAdapter, nil, "", nil
	}
	bootstrap := proxydialer.BootstrapFromContext(ctx)
	if d.proxyName == DnsRespectRules {
		var proxy C.Proxy
		var rule C.Rule
		var err error
		if bootstrap != nil {
			proxy, rule, err = bootstrap.DNSRoute(metadata)
		} else {
			proxy, rule, err = resolveMetadataContext(ctx, metadata)
		}
		return proxy, rule, "", err
	}
	var proxies map[string]C.Proxy
	if bootstrap != nil {
		proxies = bootstrap.Proxies
	} else {
		proxies = Proxies()
	}
	if proxy := proxies[d.proxyName]; proxy != nil {
		metadata.SpecialProxy = d.proxyName
		return proxy, nil, "", nil
	}
	return nil, nil, d.proxyName, nil // DNS may also specify a network interface.
}

// NamedHTTPSProxy deliberately excludes rule resolution, ordinary direct
// DNS and interface names. Resolve against the same graph as DialContext.
func (d *DNSDialer) NamedHTTPSProxy(ctx context.Context) C.ProxyAdapter {
	if d == nil || d.proxyName == "" || d.proxyName == DnsRespectRules {
		return nil
	}
	proxy, _, _, err := d.upstreamProxy(ctx, &C.Metadata{Type: C.INNER, NetWork: C.TCP})
	if err != nil || proxy == nil {
		return nil
	}
	return proxy
}

func (d *DNSDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	r := d.r
	proxyName := d.proxyName
	proxyAdapter := d.proxyAdapter
	var opts []dialer.Option
	metadata := &C.Metadata{
		UnderlayGeneration: statistic.UnderlayGeneration(),
		NetWork:            C.TCP,
		Type:               C.INNER,
	}
	err := metadata.SetRemoteAddress(addr) // tcp can resolve host by remote
	if err != nil {
		return nil, err
	}
	if metadata.DstIP.Is6() {
		opts = append(opts, dialer.WithAllowIPv6Literal())
		if proxyAdapter != nil || proxyName != "" {
			ctx = dialer.WithIPv6DNSUpstream(ctx, metadata.AddrPort())
		}
	}
	if !strings.Contains(network, "tcp") {
		metadata.NetWork = C.UDP
		if !metadata.Resolved() {
			// udp must resolve host first
			dstIP, err := resolver.ResolveIPWithResolver(ctx, metadata.Host, r)
			if err != nil {
				return nil, err
			}
			metadata.DstIP = dstIP
		}
	}

	if proxyAdapter == nil && proxyName == DnsRespectRules && !metadata.Resolved() {
		dstIP, err := resolver.ResolveIPWithResolver(ctx, metadata.Host, r)
		if err != nil {
			return nil, err
		}
		metadata.DstIP = dstIP
	}
	proxyAdapter, rule, iface, err := d.upstreamProxy(ctx, metadata)
	if err != nil {
		return nil, err
	}
	if iface != "" {
		opts = append(opts, dialer.WithInterface(iface))
	}

	if metadata.NetWork == C.TCP {
		if proxyAdapter == nil {
			opts = append(opts, dialer.WithResolver(r))
			return dialer.DialContext(ctx, network, addr, opts...)
		}

		if proxyAdapter.IsL3Protocol(metadata) { // L3 proxy should resolve domain before to avoid loopback
			if !metadata.Resolved() {
				dstIP, err := resolver.ResolveIPWithResolver(ctx, metadata.Host, r)
				if err != nil {
					return nil, err
				}
				metadata.DstIP = dstIP
			}
			metadata.Host = "" // clear host to avoid double resolve in proxy
		}

		conn, err := proxyAdapter.DialContext(ctx, metadata)
		if err != nil {
			logMetadataErr(metadata, rule, proxyAdapter, err)
			return nil, err
		}
		if proxydialer.BootstrapFromContext(ctx) != nil {
			return conn, nil
		}
		logMetadata(metadata, rule, conn)

		tracked := statistic.NewTCPTracker(conn, statistic.DefaultManager, metadata, rule, 0, 0, false)

		if tracked == nil {
			return nil, statistic.ErrUnderlayChanged
		}
		return tracked, nil
	} else {
		if proxyAdapter == nil {
			return dialer.DialContext(ctx, network, metadata.AddrPort().String(), opts...)
		}

		if !proxyAdapter.SupportUDP() {
			return nil, fmt.Errorf("proxy adapter [%s] UDP is not supported", proxyAdapter)
		}

		packetConn, err := proxyAdapter.ListenPacketContext(ctx, metadata)
		if err != nil {
			logMetadataErr(metadata, rule, proxyAdapter, err)
			return nil, err
		}
		if proxydialer.BootstrapFromContext(ctx) != nil {
			return N.NewBindPacketConn(packetConn, metadata.UDPAddr()), nil
		}
		logMetadata(metadata, rule, packetConn)

		tracked := statistic.NewUDPTracker(packetConn, statistic.DefaultManager, metadata, rule, 0, 0, false)

		if tracked == nil {
			return nil, statistic.ErrUnderlayChanged
		}
		return N.NewBindPacketConn(tracked, metadata.UDPAddr()), nil
	}

}

func (d *DNSDialer) ListenPacket(ctx context.Context, network, addr string) (net.PacketConn, error) {
	r := d.r
	var opts []dialer.Option
	metadata := &C.Metadata{
		UnderlayGeneration: statistic.UnderlayGeneration(),
		NetWork:            C.UDP,
		Type:               C.INNER,
	}
	err := metadata.SetRemoteAddress(addr)
	if err != nil {
		return nil, err
	}
	if metadata.DstIP.Is6() {
		opts = append(opts, dialer.WithAllowIPv6Literal())
	}
	if !metadata.Resolved() {
		// udp must resolve host first
		dstIP, err := resolver.ResolveIPWithResolver(ctx, metadata.Host, r)
		if err != nil {
			return nil, err
		}
		metadata.DstIP = dstIP
	}

	proxyAdapter, rule, iface, err := d.upstreamProxy(ctx, metadata)
	if err != nil {
		return nil, err
	}
	if iface != "" {
		opts = append(opts, dialer.WithInterface(iface))
	}

	if proxyAdapter == nil {
		return dialer.NewDialer(opts...).ListenPacket(ctx, network, "", metadata.AddrPort())
	}

	if !proxyAdapter.SupportUDP() {
		return nil, fmt.Errorf("proxy adapter [%s] UDP is not supported", proxyAdapter)
	}

	packetConn, err := proxyAdapter.ListenPacketContext(ctx, metadata)
	if err != nil {
		logMetadataErr(metadata, rule, proxyAdapter, err)
		return nil, err
	}
	if proxydialer.BootstrapFromContext(ctx) != nil {
		return packetConn, nil
	}
	logMetadata(metadata, rule, packetConn)

	tracked := statistic.NewUDPTracker(packetConn, statistic.DefaultManager, metadata, rule, 0, 0, false)

	if tracked == nil {
		return nil, statistic.ErrUnderlayChanged
	}
	return tracked, nil
}
