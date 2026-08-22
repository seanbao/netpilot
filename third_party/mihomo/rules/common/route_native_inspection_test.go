package common

import (
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

func TestRouteNativeLeafGeodataMetadataDoesNotInitializeOrLoadMatchers(t *testing.T) {
	// Construct the actual built-in private metadata without initialization.
	// Inspection may read country/ASN but must not load geodata or a provider.
	for _, rule := range []C.Rule{
		&GEOIP{country: "cn", adapter: "DIRECT"},
		&GEOIP{country: "cn", adapter: "DIRECT", isSourceIP: true},
		&GEOSITE{country: "private", adapter: "DIRECT"},
		&ASN{asn: "64512", adapter: "DIRECT"},
		&ASN{asn: "64512", adapter: "DIRECT", isSourceIP: true},
	} {
		got, ok := InspectRouteNativeLeaf(rule)
		if !ok || got.Kind != rule.RuleType() || got.Value != rule.Payload() || got.Adapter != rule.Adapter() {
			t.Fatalf("actual immutable geodata metadata lost: %+v %v", got, ok)
		}
	}
}
