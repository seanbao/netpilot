package outboundgroup

import (
	"net/netip"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestFixedDialAddressPreservesConfiguredGroupSelectionKey(t *testing.T) {
	original := &C.Metadata{Host: "downloads.example.com", DstIP: netip.MustParseAddr("1.1.1.1"), DstPort: 443, SrcIP: netip.MustParseAddr("10.0.0.2")}
	for _, address := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		fixed := original.WithFixedDialAddress(netip.MustParseAddr(address))
		if getKey(fixed) != getKey(original) || getKeyWithSrcAndDst(fixed) != getKeyWithSrcAndDst(original) {
			t.Fatal("fixed destination changed configured group hash input")
		}
		if fixed.Host != "" || fixed.SniffHost != "" || fixed.DstIP.String() != address || fixed.AddrType() == C.AtypDomainName {
			t.Fatal("leaf adapter can still encode a domain destination")
		}
		if fixed.Clone().DialSelectionHost() != original.Host || original.Host != "downloads.example.com" || original.DstIP.String() != "1.1.1.1" {
			t.Fatal("pinning mutated source metadata or lost group identity on clone")
		}
	}
}
