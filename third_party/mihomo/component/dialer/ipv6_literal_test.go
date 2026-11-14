package dialer

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/metacubex/mihomo/component/resolver"
)

type ipv4LookupOnly struct{ resolver.Resolver }

func (ipv4LookupOnly) Invalid() bool { return true }
func (ipv4LookupOnly) LookupIPv4(context.Context, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("192.0.2.53")}, nil
}

func TestAllowIPv6LiteralPreservesZoneAndHostnameFamily(t *testing.T) {
	prior := resolver.DisableIPv6
	resolver.DisableIPv6 = true
	defer func() { resolver.DisableIPv6 = prior }()
	opt := applyOptions(WithAllowIPv6Literal(), WithResolver(ipv4LookupOnly{}))
	for _, tc := range []struct{ network, address, want string }{
		{"udp", "[fe80::1%wlan0]:53", "fe80::1%wlan0"},
		{"tcp6", "[fe80::1%2]:53", "fe80::1%2"},
		{"tcp", "nameserver.test:53", "192.0.2.53"},
	} {
		ips, port, err := parseAddr(context.Background(), tc.network, tc.address, opt)
		if err != nil || len(ips) != 1 || ips[0].String() != tc.want || port != "53" {
			t.Fatalf("%s %s: %v %s %v", tc.network, tc.address, ips, port, err)
		}
	}
	if _, _, err := parseAddr(context.Background(), "udp4", "[::1]:53", opt); !errors.Is(err, resolver.ErrIPVersion) {
		t.Fatalf("IPv4-only socket accepted an IPv6 upstream: %v", err)
	}
	routed := WithIPv6DNSUpstream(context.Background(), netip.MustParseAddrPort("[::1]:53"))
	for _, other := range []string{"[::1]:443", "[::2]:53"} {
		if _, _, err := parseAddr(routed, "tcp", other, option{}); !errors.Is(err, resolver.ErrIPVersion) {
			t.Fatalf("DNS exception reached a different endpoint %s: %v", other, err)
		}
	}
}
