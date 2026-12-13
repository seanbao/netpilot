package tcpip_test

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"

	tcpip "github.com/metacubex/sing-tun/internal/gtcpip"
	"github.com/metacubex/sing-tun/internal/gtcpip/header"
)

func TestAddressStringAndPrefix(t *testing.T) {
	var empty tcpip.Address
	if got := fmt.Sprint(empty); got != "" {
		t.Errorf("empty address = %q", got)
	}
	for _, want := range []string{"192.0.2.1", "2001:db8::53", "::ffff:192.0.2.1"} {
		ip := netip.MustParseAddr(want)
		address := tcpip.AddrFromSlice(ip.AsSlice())
		if got := fmt.Sprint(address); got != want {
			t.Errorf("address = %q, want %q", got, want)
		}
		prefix := address.WithPrefix()
		wantPrefix := netip.PrefixFrom(ip, ip.BitLen())
		if got := prefix.String(); got != wantPrefix.String() {
			t.Errorf("prefix = %q, want %s", got, wantPrefix)
		}
		if got := prefix.Subnet().String(); got != wantPrefix.String() {
			t.Errorf("subnet = %q, want %s", got, wantPrefix)
		}
	}
}

func TestRDNSSFormatsAndStillRejectsMulticast(t *testing.T) {
	option := make(header.NDPRecursiveDNSServer, 22) // Six-byte header, one 16-byte address.
	copy(option[6:], netip.MustParseAddr("2001:db8::53").AsSlice())
	if got := option.String(); !strings.Contains(got, "[2001:db8::53]") {
		t.Errorf("RDNSS address missing from %q", got)
	}
	copy(option[6:], netip.MustParseAddr("ff02::1").AsSlice())
	_, err := option.Addresses()
	if !errors.Is(err, header.ErrNDPOptMalformedBody) || !strings.Contains(err.Error(), "(ff02::1)") {
		t.Errorf("unexpected multicast RDNSS diagnostic: %v", err)
	}
}
