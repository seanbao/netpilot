package constant

import (
	"encoding/json"
	"net/netip"
	"strconv"
	"strings"
	"testing"
)

func TestPureSeparatesTargetIdentityFromTCPAndUDPDialAddress(t *testing.T) {
	for _, network := range []NetWork{TCP, UDP} {
		for _, mode := range []DNSMode{DNSMapping, DNSHosts} {
			for _, source := range []struct {
				name, confidence, original string
				deadline                   int64
				fake                       bool
			}{
				{"fake_ip", "current_mapping", "198.18.0.4", 0, true},
				{"fake_ip", "conflicted", "198.18.0.4", 0, true},
				{"hosts", "corroborated", "183.2.172.177", 1789000000000, false},
				{"hosts", "current_mapping", "183.2.172.177", 0, false},
				{"dns", "expired", "183.2.172.177", 1234, false},
			} {
				t.Run(network.String()+"/"+strconv.Itoa(int(mode))+"/"+source.name+"/"+source.confidence, func(t *testing.T) {
					original := &Metadata{NetWork: network, DNSMode: mode, Host: "target.example", DstIP: netip.MustParseAddr("183.2.172.177"), DstPort: 443,
						RouteTargetHostSource: source.name, RouteTargetHostConfidence: source.confidence,
						RouteTargetOriginalIP: source.original, RouteTargetDestinationIsFakeIP: source.fake, RouteTargetDNSValidUntilUnixMS: source.deadline}
					want := original.RouteTargetIdentity()
					pure := original.Pure()
					if pure == original || pure.Host != "" || pure.DstIP != original.DstIP || original.Host != "target.example" {
						t.Fatal("Pure changed pinned dialing or original metadata")
					}
					candidate := pure.Clone()
					candidate.DstIP = netip.MustParseAddr("192.168.1.4")
					candidate.Host, candidate.RouteTargetHostSource, candidate.RouteTargetHostConfidence = "later.example", "sniffed", "observed"
					candidate.RouteTargetDNSValidUntilUnixMS = 9999999999999
					candidate.RouteTargetOriginalIP, candidate.RouteTargetDestinationIsFakeIP = "10.0.0.1", false
					if candidate.RouteTargetIdentity() != want || candidate.Pure().RouteTargetIdentity() != want || pure.RouteTargetIdentity() != want {
						t.Fatal("candidate mutation replaced the original identity or extended its DNS lease")
					}
					if candidate.DstIP.String() != "192.168.1.4" || candidate.Pure().DstIP != candidate.DstIP {
						t.Fatal("target evidence overwrote the actual private destination")
					}
					encoded, err := json.Marshal(pure)
					if err != nil || strings.Contains(string(encoded), "target.example") {
						t.Fatal("internal observation snapshot leaked through dialing metadata JSON")
					}
				})
			}
		}
	}
}

func TestPureCapturedEmptyTargetCannotBorrowLaterDialHost(t *testing.T) {
	original := &Metadata{NetWork: TCP, DNSMode: DNSMapping, DstIP: netip.MustParseAddr("183.2.172.177"), RouteTargetHostSource: "destination_ip", RouteTargetHostConfidence: "observed"}
	pure := original.Pure()
	pure.Host, pure.RouteTargetHostSource = "unrelated.example", "explicit"
	if pure.RouteTargetIdentity().Host != "" || pure.RouteTargetIdentity().HostSource != "destination_ip" {
		t.Fatal("an originally absent domain was replaced by a later dialing host")
	}
}

func TestRouteTargetIdentityConfirmedTCPSniffSeparatesLogicalAndDialHost(t *testing.T) {
	for _, tc := range []struct {
		name, source, confidence, sniff, want string
		network                               NetWork
	}{
		{"confirmed-different-name", "sniffed", "observed", "alpha.example", "alpha.example", TCP},
		{"confirmed-same-name", "sniffed", "observed", "beta.example", "beta.example", TCP},
		{"caller-sniff-host-without-native-source", "dns", "observed", "alpha.example", "beta.example", TCP},
		{"conflicted-source", "sniffed", "conflicted", "alpha.example", "beta.example", TCP},
		{"missing-sniff-host", "sniffed", "observed", "", "beta.example", TCP},
		{"UDP-cannot-use-TCP-confirmation", "sniffed", "observed", "alpha.example", "beta.example", UDP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []DNSMode{DNSNormal, DNSMapping, DNSHosts} {
				original := &Metadata{NetWork: tc.network, DNSMode: mode, Host: "beta.example", SniffHost: tc.sniff,
					DstIP: netip.MustParseAddr("8.8.8.8"), DstPort: 34720, RouteTargetHostSource: tc.source,
					RouteTargetHostConfidence: tc.confidence, RouteTargetOriginalIP: "8.8.8.8"}
				want := original.RouteTargetIdentity()
				if want.Host != tc.want || original.Host != "beta.example" || original.DstIP.String() != "8.8.8.8" {
					t.Fatal("logical evidence changed native dial metadata or used an unconfirmed sniff", want, original)
				}
				fixed := original.WithFixedDialAddress(netip.MustParseAddr("1.1.1.1"))
				fixed.Host, fixed.SniffHost = "later.example", "later-sniff.example"
				fixed.RouteTargetHostSource, fixed.RouteTargetHostConfidence = "sniffed", "observed"
				fixed.RouteTargetDNSValidUntilUnixMS = 9999999999999
				if fixed.RouteTargetIdentity() != want || fixed.Clone().RouteTargetIdentity() != want {
					t.Fatal("captured fixed dial copy borrowed a later target", fixed.RouteTargetIdentity(), want)
				}
				if mode != DNSNormal {
					pure := original.Pure()
					pure.Host, pure.SniffHost = "later.example", "later-sniff.example"
					pure.RouteTargetDNSValidUntilUnixMS = 9999999999999
					if pure.RouteTargetIdentity() != want || pure.Clone().RouteTargetIdentity() != want {
						t.Fatal("captured pure dial copy borrowed a later target", pure.RouteTargetIdentity(), want)
					}
				}
			}
		})
	}
}
