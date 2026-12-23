package resolver

import (
	"context"
	"errors"
	"net/netip"
)

var DefaultHostMapper Enhancer

// HostMappingEvidence describes a lookup snapshot. A zero DNS deadline is not
// an infinite lease: fake-IP pools have no TTL and can only attest to the
// mapping checked by this lookup. Confidence must be examined before using Host
// as a target identity; native reverse-lookup routing remains a separate API.
type HostMappingEvidence struct {
	TerminalCNAME, TerminalCaptureID string `json:"-"` // Only the real, unexpired DNS answer chain.
	Host                             string
	Source                           string
	Confidence                       string
	DNSValidUntilUnixMS              int64
	DestinationIsFakeIP              bool
}

// DNSMappingSource identifies the owner active when this DNS query began.
// An explicitly unbound parent cannot borrow a later observation source.
func DNSMappingSource(ctx context.Context) DNSObservationSource {
	return captureDNSObservationSource(ctx)
}

type HostMappingEvidenceProvider interface {
	FindHostMappingByIP(netip.Addr) HostMappingEvidence
}

// Optional process-local native custody. Public host/IP strings and DNS facts
// cannot construct an observation or reserve a mapping for an actual socket.
type FakeIPMappingPin interface{ Release() }
type FakeIPMappingObservation interface {
	Host() string
	IP() netip.Addr
	Current() bool
	AcquirePin() (FakeIPMappingPin, error)
}
type FakeIPMappingPinProvider interface {
	ObserveFakeIPMapping(netip.Addr) (FakeIPMappingObservation, error)
}

var ErrFakeIPMappingCustody = errors.New("current native fake-ip mapping custody unavailable")

func ObserveFakeIPMapping(ip netip.Addr) (FakeIPMappingObservation, error) {
	if provider, ok := DefaultHostMapper.(FakeIPMappingPinProvider); ok {
		return provider.ObserveFakeIPMapping(ip)
	}
	return nil, ErrFakeIPMappingCustody
}

// LookupFakeIPForUDP uses the native mapper's atomic lookup when
// available. Providers with the observation-only interface keep the
// post-selection AcquirePin call. An error never grants a mapping.
func LookupFakeIPForUDP(ip netip.Addr) (FakeIPMappingObservation, FakeIPMappingPin) {
	if m, ok := DefaultHostMapper.(interface {
		LookupFakeIPForUDP(netip.Addr) (FakeIPMappingObservation, FakeIPMappingPin)
	}); ok {
		return m.LookupFakeIPForUDP(ip)
	}
	mapping, _ := ObserveFakeIPMapping(ip)
	return mapping, nil
}

type Enhancer interface {
	FakeIPEnabled() bool
	MappingEnabled() bool
	IsFakeIP(netip.Addr) bool
	IsFakeBroadcastIP(netip.Addr) bool
	IsExistFakeIP(netip.Addr) bool
	FindHostByIP(netip.Addr) (string, bool)
	FlushFakeIP() error
	InsertHostByIP(netip.Addr, string)
	StoreFakePoolState()
}

func FakeIPEnabled() bool {
	if mapper := DefaultHostMapper; mapper != nil {
		return mapper.FakeIPEnabled()
	}

	return false
}

func MappingEnabled() bool {
	if mapper := DefaultHostMapper; mapper != nil {
		return mapper.MappingEnabled()
	}

	return false
}

func IsFakeIP(ip netip.Addr) bool {
	if mapper := DefaultHostMapper; mapper != nil {
		return mapper.IsFakeIP(ip)
	}

	return false
}

func IsFakeBroadcastIP(ip netip.Addr) bool {
	if mapper := DefaultHostMapper; mapper != nil {
		return mapper.IsFakeBroadcastIP(ip)
	}

	return false
}

func IsExistFakeIP(ip netip.Addr) bool {
	if mapper := DefaultHostMapper; mapper != nil {
		return mapper.IsExistFakeIP(ip)
	}

	return false
}

func InsertHostByIP(ip netip.Addr, host string) {
	if mapper := DefaultHostMapper; mapper != nil {
		mapper.InsertHostByIP(ip, host)
	}
}

func FindHostByIP(ip netip.Addr) (string, bool) {
	if mapper := DefaultHostMapper; mapper != nil {
		return mapper.FindHostByIP(ip)
	}

	return "", false
}

func FindHostMappingByIP(ip netip.Addr) HostMappingEvidence {
	if mapper := DefaultHostMapper; mapper != nil {
		if provider, ok := mapper.(HostMappingEvidenceProvider); ok {
			return provider.FindHostMappingByIP(ip)
		}
		// An older mapper supplies no origin, expiry or consistency evidence.
		// Preserve its routing API, but never promote a host/bool to proof.
		return HostMappingEvidence{Source: "unknown", Confidence: "unverified", DestinationIsFakeIP: mapper.IsFakeIP(ip)}
	}
	return HostMappingEvidence{Source: "destination_ip", Confidence: "missing"}
}

func FlushFakeIP() error {
	if mapper := DefaultHostMapper; mapper != nil {
		return mapper.FlushFakeIP()
	}
	return nil
}

func StoreFakePoolState() {
	if mapper := DefaultHostMapper; mapper != nil {
		mapper.StoreFakePoolState()
	}
}
