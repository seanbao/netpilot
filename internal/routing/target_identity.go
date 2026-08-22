package routing

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"golang.org/x/net/idna"
)

var ErrInvalidTarget = errors.New("adaptive routing: invalid target identity")

type TargetKind string

const (
	TargetDomain TargetKind = "domain"
	TargetIPv4   TargetKind = "ipv4"
	TargetIPv6   TargetKind = "ipv6"
)

type TargetProtocol string

const (
	TargetTCP TargetProtocol = "tcp"
	TargetUDP TargetProtocol = "udp"
)

type TargetAddressFamily string

const (
	TargetFamilyAny  TargetAddressFamily = "any"
	TargetFamilyIPv4 TargetAddressFamily = "ipv4"
	TargetFamilyIPv6 TargetAddressFamily = "ipv6"
)

type TargetSource string

const (
	TargetSourceExplicit TargetSource = "explicit"
	TargetSourceDNS      TargetSource = "dns"
	TargetSourceFakeIP   TargetSource = "fake_ip"
	TargetSourceSniffed  TargetSource = "sniffed"
	TargetSourceIP       TargetSource = "destination_ip"
	TargetSourceHosts    TargetSource = "hosts"
)

type TargetConfidence string

const (
	TargetConfidenceObserved     TargetConfidence = "observed"
	TargetConfidenceCorroborated TargetConfidence = "corroborated"
	// CurrentMapping describes a verified mapping for this connection, not a
	// reusable DNS lease. Mihomo's fake-IP pool exposes no DNS TTL.
	TargetConfidenceCurrentMapping TargetConfidence = "current_mapping"
)

// TargetIdentity is a comparable cache key. Provenance is carried separately:
// two independently verified spellings of the same domain are one target,
// while domains sharing a resolved address always remain different targets.
type TargetIdentity struct {
	Kind     TargetKind          `json:"kind"`
	Value    string              `json:"value"`
	Port     uint16              `json:"port"`
	Protocol TargetProtocol      `json:"protocol"`
	Family   TargetAddressFamily `json:"family"`
}

type TargetDescriptor struct {
	Identity            TargetIdentity   `json:"identity"`
	Source              TargetSource     `json:"source"`
	Confidence          TargetConfidence `json:"confidence"`
	DNSValidUntilUnixMS int64            `json:"dns_valid_until_unix_ms,omitempty"`
}

// TargetInput contains host/address metadata, never a URL or request body.
// MappingConflicted and DestinationIsFakeIP must be supplied by the owner of
// the DNS mapping; this pure normalizer cannot discover synthetic addresses.
type TargetInput struct {
	Hostname            string
	DestinationIP       string
	Port                uint16
	Protocol            TargetProtocol
	Family              TargetAddressFamily
	Source              TargetSource
	Confidence          TargetConfidence
	DNSValidUntilUnixMS int64
	NowUnixMS           int64
	MappingConflicted   bool
	DestinationIsFakeIP bool
}

func NormalizeTarget(input TargetInput) (TargetDescriptor, error) {
	if input.NowUnixMS <= 0 || input.Port == 0 ||
		(input.Protocol != TargetTCP && input.Protocol != TargetUDP) {
		return TargetDescriptor{}, ErrInvalidTarget
	}
	family := input.Family
	if family == "" {
		family = TargetFamilyAny
	}
	if family != TargetFamilyAny && family != TargetFamilyIPv4 && family != TargetFamilyIPv6 {
		return TargetDescriptor{}, ErrInvalidTarget
	}
	if input.MappingConflicted || input.DNSValidUntilUnixMS < 0 {
		return TargetDescriptor{}, fmt.Errorf("%w: ambiguous address mapping", ErrInvalidTarget)
	}
	hostname := input.Hostname
	if hostname != "" {
		if len(hostname) > 1024 || hostname != strings.TrimSpace(hostname) {
			return TargetDescriptor{}, ErrInvalidTarget
		}
		// Explicit literal destinations are IP identities, including mapped v4.
		if addr, err := parseTargetIP(hostname); err == nil {
			if input.DestinationIsFakeIP || input.Source == TargetSourceFakeIP ||
				(input.Source != "" && input.Source != TargetSourceExplicit && input.Source != TargetSourceIP) {
				return TargetDescriptor{}, ErrInvalidTarget
			}
			if input.DestinationIP != "" {
				destination, err := parseTargetIP(input.DestinationIP)
				if err != nil || destination != addr {
					return TargetDescriptor{}, fmt.Errorf("%w: conflicting literal destination", ErrInvalidTarget)
				}
			}
			return targetFromIP(addr, input.Port, input.Protocol, family)
		}
		if input.Source != TargetSourceExplicit && input.Source != TargetSourceDNS &&
			input.Source != TargetSourceFakeIP && input.Source != TargetSourceSniffed && input.Source != TargetSourceHosts {
			return TargetDescriptor{}, ErrInvalidTarget
		}
		if input.Confidence != TargetConfidenceObserved && input.Confidence != TargetConfidenceCorroborated && input.Confidence != TargetConfidenceCurrentMapping {
			return TargetDescriptor{}, ErrInvalidTarget
		}
		if input.Source == TargetSourceFakeIP && (input.Confidence != TargetConfidenceCurrentMapping || input.DNSValidUntilUnixMS != 0) ||
			input.Source == TargetSourceHosts && input.DNSValidUntilUnixMS > 0 && input.Confidence != TargetConfidenceCorroborated ||
			input.Confidence == TargetConfidenceCurrentMapping && input.Source != TargetSourceFakeIP && input.Source != TargetSourceHosts {
			return TargetDescriptor{}, ErrInvalidTarget
		}
		mapped := input.Source == TargetSourceDNS || input.Source == TargetSourceFakeIP || input.Source == TargetSourceHosts
		if (input.Source == TargetSourceDNS || input.Source == TargetSourceHosts && input.DNSValidUntilUnixMS > 0) &&
			input.DNSValidUntilUnixMS <= input.NowUnixMS {
			// Hosts DNS answers carry finite leases, unlike static hosts entries.
			// An expired DNS answer may retain only the actual IP identity; a
			// synthetic fake-IP must never escape as a real destination.
			if input.DestinationIsFakeIP {
				return TargetDescriptor{}, fmt.Errorf("%w: expired fake-IP mapping", ErrInvalidTarget)
			}
			return normalizeTargetDestinationIP(input, family)
		}
		if input.DestinationIsFakeIP && input.Source != TargetSourceFakeIP && input.Source != TargetSourceSniffed {
			return TargetDescriptor{}, ErrInvalidTarget
		}
		if mapped {
			address, err := parseTargetIP(input.DestinationIP)
			if err != nil {
				return TargetDescriptor{}, fmt.Errorf("%w: mapping has no valid address", ErrInvalidTarget)
			}
			if input.Source != TargetSourceFakeIP {
				if _, err := targetFromIP(address, input.Port, input.Protocol, family); err != nil {
					return TargetDescriptor{}, err
				}
			}
		}
		ascii, err := canonicalTargetDomain(hostname)
		if err != nil {
			return TargetDescriptor{}, err
		}
		return TargetDescriptor{
			Identity: TargetIdentity{Kind: TargetDomain, Value: ascii, Port: input.Port, Protocol: input.Protocol, Family: family},
			Source:   input.Source, Confidence: input.Confidence, DNSValidUntilUnixMS: input.DNSValidUntilUnixMS,
		}, nil
	}
	return normalizeTargetDestinationIP(input, family)
}

func ValidateTargetIdentity(target TargetIdentity) error {
	if target.Port == 0 || (target.Protocol != TargetTCP && target.Protocol != TargetUDP) {
		return ErrInvalidTarget
	}
	if target.Kind == TargetDomain {
		value, err := canonicalTargetDomain(target.Value)
		if err != nil || value != target.Value ||
			(target.Family != TargetFamilyAny && target.Family != TargetFamilyIPv4 && target.Family != TargetFamilyIPv6) {
			return ErrInvalidTarget
		}
		return nil
	}
	addr, err := parseTargetIP(target.Value)
	if err != nil {
		return ErrInvalidTarget
	}
	descriptor, err := targetFromIP(addr, target.Port, target.Protocol, target.Family)
	if err != nil || descriptor.Identity != target {
		return ErrInvalidTarget
	}
	return nil
}

// TargetAddressFilter selects retained records by exact address without
// granting authority or selecting an identity for a future connection.
type TargetAddressFilter struct {
	Kind  TargetKind `json:"kind"`
	Value string     `json:"value"`
	Port  uint16     `json:"port"`
}

func (filter TargetAddressFilter) Validate() error {
	family := TargetFamilyAny
	if filter.Kind != TargetDomain {
		family = TargetAddressFamily(filter.Kind)
	}
	return ValidateTargetIdentity(TargetIdentity{
		Kind: filter.Kind, Value: filter.Value, Port: 1, Protocol: TargetTCP, Family: family,
	})
}

func (filter TargetAddressFilter) Matches(target TargetIdentity) bool {
	return filter.Kind == target.Kind && filter.Value == target.Value &&
		(filter.Port == 0 || filter.Port == target.Port)
}

func canonicalTargetDomain(value string) (string, error) {
	if len(value) > 1024 {
		return "", ErrInvalidTarget
	}
	// Lookup applies UTS #46/IDNA normalization, including Unicode dot forms.
	ascii, err := idna.Lookup.ToASCII(value)
	if err != nil {
		return "", ErrInvalidTarget
	}
	ascii = strings.ToLower(strings.TrimSuffix(ascii, "."))
	if ascii == "" || len(ascii) > 253 || strings.ContainsAny(ascii, "/:@[]%?#\\") {
		return "", ErrInvalidTarget
	}
	if _, err := netip.ParseAddr(ascii); err == nil {
		return "", ErrInvalidTarget
	}
	for _, label := range strings.Split(ascii, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", ErrInvalidTarget
		}
		for _, char := range label {
			if !(char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-') {
				return "", ErrInvalidTarget
			}
		}
	}
	return ascii, nil
}

func parseTargetIP(value string) (netip.Addr, error) {
	if len(value) > 64 {
		return netip.Addr{}, ErrInvalidTarget
	}
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		value = value[1 : len(value)-1]
	}
	addr, err := netip.ParseAddr(value)
	if err != nil || addr.Zone() != "" {
		return netip.Addr{}, ErrInvalidTarget
	}
	return addr.Unmap(), nil
}

func normalizeTargetDestinationIP(input TargetInput, family TargetAddressFamily) (TargetDescriptor, error) {
	if input.DestinationIsFakeIP || input.Source == TargetSourceFakeIP {
		return TargetDescriptor{}, ErrInvalidTarget
	}
	addr, err := parseTargetIP(input.DestinationIP)
	if err != nil {
		return TargetDescriptor{}, err
	}
	return targetFromIP(addr, input.Port, input.Protocol, family)
}

func targetFromIP(addr netip.Addr, port uint16, protocol TargetProtocol, family TargetAddressFamily) (TargetDescriptor, error) {
	kind, actualFamily := TargetIPv6, TargetFamilyIPv6
	if addr.Is4() {
		kind, actualFamily = TargetIPv4, TargetFamilyIPv4
	}
	if family != TargetFamilyAny && family != actualFamily {
		return TargetDescriptor{}, ErrInvalidTarget
	}
	return TargetDescriptor{
		Identity: TargetIdentity{Kind: kind, Value: addr.String(), Port: port, Protocol: protocol, Family: actualFamily},
		Source:   TargetSourceIP, Confidence: TargetConfidenceObserved,
	}, nil
}
