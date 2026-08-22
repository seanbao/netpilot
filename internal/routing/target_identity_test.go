package routing

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeTargetCanonicalIdentityAndIsolation(t *testing.T) {
	tests := []struct {
		host       string
		wantKind   TargetKind
		wantValue  string
		wantFamily TargetAddressFamily
	}{
		{"ExAmPlE.COM.", TargetDomain, "example.com", TargetFamilyAny},
		{"BÜCHER.example。", TargetDomain, "xn--bcher-kva.example", TargetFamilyAny},
		{"faß.de", TargetDomain, "xn--fa-hia.de", TargetFamilyAny},
		{"192.0.2.1", TargetIPv4, "192.0.2.1", TargetFamilyIPv4},
		{"[2001:DB8::0001]", TargetIPv6, "2001:db8::1", TargetFamilyIPv6},
		{"::ffff:192.0.2.1", TargetIPv4, "192.0.2.1", TargetFamilyIPv4},
	}
	for _, test := range tests {
		t.Run(test.host, func(t *testing.T) {
			got, err := NormalizeTarget(TargetInput{Hostname: test.host, Port: 443, Protocol: TargetTCP,
				Source: TargetSourceExplicit, Confidence: TargetConfidenceObserved, NowUnixMS: 1000})
			if err != nil || got.Identity.Kind != test.wantKind || got.Identity.Value != test.wantValue || got.Identity.Family != test.wantFamily {
				t.Fatalf("NormalizeTarget = %+v, %v", got, err)
			}
			if err := ValidateTargetIdentity(got.Identity); err != nil {
				t.Fatal(err)
			}
		})
	}
	identities := map[TargetIdentity]bool{}
	for _, host := range []string{"a.example", "b.example"} {
		for _, port := range []uint16{80, 443} {
			for _, protocol := range []TargetProtocol{TargetTCP, TargetUDP} {
				for _, family := range []TargetAddressFamily{TargetFamilyAny, TargetFamilyIPv4, TargetFamilyIPv6} {
					destination := "192.0.2.1"
					if family == TargetFamilyIPv6 {
						destination = "2001:db8::1"
					}
					got, err := NormalizeTarget(TargetInput{Hostname: host, DestinationIP: destination, Port: port, Protocol: protocol,
						Family: family, Source: TargetSourceDNS, Confidence: TargetConfidenceCorroborated, DNSValidUntilUnixMS: 2000, NowUnixMS: 1000})
					if err != nil {
						t.Fatal(err)
					}
					if identities[got.Identity] {
						t.Fatalf("cross-target collision: %+v", got)
					}
					identities[got.Identity] = true
				}
			}
		}
	}
}

func TestNormalizeTargetRejectsURLsAmbiguityAndExpiredSyntheticAddresses(t *testing.T) {
	for _, host := range []string{"https://example.com/a?secret=x", "user@example.com", "example.com:443", "*.example.com",
		"a..example", "_service.example", "a.example..", " example.com", "example.com ", "-a.example", "a-.example",
		"fe80::1%wlan0", strings.Repeat("a", 64) + ".example", strings.Repeat("a", 1025)} {
		t.Run(host, func(t *testing.T) {
			_, err := NormalizeTarget(TargetInput{Hostname: host, Port: 443, Protocol: TargetTCP,
				Source: TargetSourceExplicit, Confidence: TargetConfidenceObserved, NowUnixMS: 1000})
			if !errors.Is(err, ErrInvalidTarget) {
				t.Fatalf("accepted %q: %v", host, err)
			}
		})
	}
	base := TargetInput{Hostname: "a.example", DestinationIP: "198.18.0.1", Port: 443, Protocol: TargetTCP,
		Source: TargetSourceFakeIP, Confidence: TargetConfidenceCurrentMapping, DNSValidUntilUnixMS: 0, NowUnixMS: 1000, DestinationIsFakeIP: true}
	if _, err := NormalizeTarget(base); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*TargetInput){
		func(in *TargetInput) { in.DNSValidUntilUnixMS = 1000 },
		func(in *TargetInput) { in.MappingConflicted = true },
		func(in *TargetInput) { in.Hostname = "" },
		func(in *TargetInput) { in.Hostname = "198.18.0.1" },
		func(in *TargetInput) { in.Source = TargetSourceExplicit },
	} {
		input := base
		mutate(&input)
		if _, err := NormalizeTarget(input); !errors.Is(err, ErrInvalidTarget) {
			t.Fatalf("synthetic escape: %+v, %v", input, err)
		}
	}
	base.Source, base.DestinationIsFakeIP, base.DestinationIP, base.DNSValidUntilUnixMS = TargetSourceDNS, false, "192.0.2.9", 1000
	base.Confidence = TargetConfidenceCorroborated
	got, err := NormalizeTarget(base)
	if err != nil || got.Identity.Kind != TargetIPv4 || got.Identity.Value != "192.0.2.9" || got.Source != TargetSourceIP {
		t.Fatalf("expired ordinary mapping did not become explicit IP: %+v %v", got, err)
	}
	base.Family = TargetFamilyIPv6
	if _, err := NormalizeTarget(base); !errors.Is(err, ErrInvalidTarget) {
		t.Fatal("accepted v4 for v6-only target")
	}
}

func TestNormalizeTargetCurrentFakeIPAndHostsMappingsDoNotInventTTL(t *testing.T) {
	for _, source := range []TargetSource{TargetSourceFakeIP, TargetSourceHosts} {
		input := TargetInput{Hostname: "a.example", DestinationIP: "198.18.0.1", Port: 443, Protocol: TargetTCP,
			Source: source, Confidence: TargetConfidenceCurrentMapping, NowUnixMS: 1000, DestinationIsFakeIP: source == TargetSourceFakeIP}
		got, err := NormalizeTarget(input)
		if err != nil || got.Source != source || got.Confidence != TargetConfidenceCurrentMapping || got.DNSValidUntilUnixMS != 0 || got.Identity.Kind != TargetDomain {
			t.Fatalf("current mapping was represented as a TTL lease: %+v %v", got, err)
		}
		input.DNSValidUntilUnixMS = 2000
		if _, err := NormalizeTarget(input); !errors.Is(err, ErrInvalidTarget) {
			t.Fatal("accepted invented mapping TTL")
		}
	}
}

func TestNormalizeTargetKeepsSniffedHostWhenOriginalDestinationWasFakeIP(t *testing.T) {
	input := TargetInput{Hostname: "Real.EXAMPLE.", DestinationIP: "198.18.0.1", Port: 443, Protocol: TargetTCP,
		Source: TargetSourceSniffed, Confidence: TargetConfidenceObserved, NowUnixMS: 1000, DestinationIsFakeIP: true}
	got, err := NormalizeTarget(input)
	if err != nil || got.Identity.Value != "real.example" || got.Identity.Kind != TargetDomain || got.Source != TargetSourceSniffed || got.DNSValidUntilUnixMS != 0 {
		t.Fatalf("sniffed host was lost or attributed to DNS: %+v %v", got, err)
	}
	input.Hostname = ""
	if _, err := NormalizeTarget(input); !errors.Is(err, ErrInvalidTarget) {
		t.Fatal("missing sniffed hostname leaked a synthetic IP identity")
	}
}

func TestValidateTargetIdentityRejectsUnnormalizedPersistedValues(t *testing.T) {
	for _, target := range []TargetIdentity{
		{Kind: TargetDomain, Value: "EXAMPLE.com", Port: 443, Protocol: TargetTCP, Family: TargetFamilyAny},
		{Kind: TargetDomain, Value: "192.0.2.1", Port: 443, Protocol: TargetTCP, Family: TargetFamilyAny},
		{Kind: TargetIPv4, Value: "192.0.2.1", Port: 443, Protocol: TargetTCP, Family: TargetFamilyAny},
		{Kind: TargetIPv6, Value: "2001:DB8::1", Port: 443, Protocol: TargetTCP, Family: TargetFamilyIPv6},
		{Kind: TargetDomain, Value: "example.com", Port: 0, Protocol: TargetTCP, Family: TargetFamilyAny},
		{Kind: TargetDomain, Value: "example.com", Port: 443, Protocol: "quic", Family: TargetFamilyAny},
	} {
		if err := ValidateTargetIdentity(target); !errors.Is(err, ErrInvalidTarget) {
			t.Fatalf("accepted %+v", target)
		}
	}
}

func TestNormalizeTargetRejectsConflictingLiteralAndMissingDNSMapping(t *testing.T) {
	for _, input := range []TargetInput{
		{Hostname: "192.0.2.1", DestinationIP: "192.0.2.2", Source: TargetSourceExplicit},
		{Hostname: "a.example", Source: TargetSourceDNS, DNSValidUntilUnixMS: 2000},
		{Hostname: "a.example", DestinationIP: "192.0.2.1", Family: TargetFamilyIPv6, Source: TargetSourceDNS, DNSValidUntilUnixMS: 2000},
	} {
		input.Port, input.Protocol, input.Confidence, input.NowUnixMS = 443, TargetTCP, TargetConfidenceObserved, 1000
		if _, err := NormalizeTarget(input); !errors.Is(err, ErrInvalidTarget) {
			t.Fatalf("ambiguous mapping accepted: %+v %v", input, err)
		}
	}
}
