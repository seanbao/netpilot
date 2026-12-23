package dns

import (
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/metacubex/mihomo/common/lru"
	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
)

type ResolverEnhancer struct {
	ipv6          bool
	mode          C.DNSMode
	fakeIPPool    *fakeip.Pool
	fakeIPPool6   *fakeip.Pool
	fakeIPSkipper *fakeip.Skipper
	fakeIPTTL     int
	mapping       *lru.LruCache[netip.Addr, hostMappingRecord]
	useHosts      bool
}

type nativeFakeIPMappingObservation struct {
	owner  *ResolverEnhancer
	native *fakeip.MappingObservation
}

func (*nativeFakeIPMappingObservation) MarshalJSON() ([]byte, error) {
	return nil, resolver.ErrFakeIPMappingCustody
}
func (*nativeFakeIPMappingObservation) UnmarshalJSON([]byte) error {
	return resolver.ErrFakeIPMappingCustody
}
func (o *nativeFakeIPMappingObservation) Host() string {
	if o == nil || o.native == nil {
		return ""
	}
	return o.native.Host()
}
func (o *nativeFakeIPMappingObservation) IP() netip.Addr {
	if o == nil || o.native == nil {
		return netip.Addr{}
	}
	return o.native.IP()
}
func (o *nativeFakeIPMappingObservation) Current() bool {
	return o != nil && o.owner != nil && o.native != nil && resolver.DefaultHostMapper == o.owner && o.native.Current()
}
func (o *nativeFakeIPMappingObservation) AcquirePin() (resolver.FakeIPMappingPin, error) {
	if !o.Current() {
		return nil, resolver.ErrFakeIPMappingCustody
	}
	pin, err := o.native.AcquirePin()
	if err != nil {
		return nil, err
	}
	if resolver.DefaultHostMapper != o.owner {
		pin.Release()
		return nil, resolver.ErrFakeIPMappingCustody
	}
	return pin, nil
}
func (h *ResolverEnhancer) mappingPool(ip netip.Addr) *fakeip.Pool {
	if h != nil && resolver.DefaultHostMapper == h && h.IsFakeIP(ip) {
		for _, pool := range []*fakeip.Pool{h.fakeIPPool, h.fakeIPPool6} {
			if pool != nil && pool.IPNet().Contains(ip) {
				return pool
			}
		}
	}
	return nil
}

func (h *ResolverEnhancer) ObserveFakeIPMapping(ip netip.Addr) (resolver.FakeIPMappingObservation, error) {
	pool := h.mappingPool(ip)
	if pool == nil {
		return nil, resolver.ErrFakeIPMappingCustody
	}
	observation, err := pool.ObserveMapping(ip)
	if err != nil {
		return nil, err
	}
	return &nativeFakeIPMappingObservation{owner: h, native: observation}, nil
}

func (h *ResolverEnhancer) LookupFakeIPForUDP(ip netip.Addr) (resolver.FakeIPMappingObservation, resolver.FakeIPMappingPin) {
	pool := h.mappingPool(ip)
	if pool == nil {
		return nil, nil
	}
	observation, pin, err := pool.LookupAndPin(ip)
	if err != nil {
		return nil, nil
	}
	m := &nativeFakeIPMappingObservation{owner: h, native: observation}
	if !m.Current() {
		pin.Release()
		return nil, nil
	}
	return m, pin
}

// Native routing still uses the most recently written Host. The remaining
// fields are evidence only: they do not expire/refresh the native reverse cache
// or alter DNS replies. The bounded cache retains no list of queried names.
type hostMappingRecord struct {
	Host, Source, TerminalCNAME, TerminalCaptureID string
	AliasConflictedUntil                           int64
	DNSValidUntilUnixMS                            int64
	ConflictedUntilUnixMS                          int64
	UnboundedConflict                              bool
	Unverified                                     bool
}

func recordHostMapping(mapping *lru.LruCache[netip.Addr, hostMappingRecord], ip netip.Addr, host, source string, validUntil, now int64, unverified bool) {
	recordDNSHostMapping(mapping, ip, host, source, validUntil, now, unverified, "", "")
}

func recordDNSHostMapping(mapping *lru.LruCache[netip.Addr, hostMappingRecord], ip netip.Addr, host, source string, validUntil, now int64, unverified bool, terminal, captureID string) {
	if mapping == nil {
		return
	}
	mapping.Compute(ip, func(old hostMappingRecord, loaded bool) (hostMappingRecord, bool) {
		current := hostMappingRecord{TerminalCNAME: terminal, TerminalCaptureID: captureID, Host: host, Source: source, DNSValidUntilUnixMS: validUntil, Unverified: unverified}
		if loaded {
			current.AliasConflictedUntil = old.AliasConflictedUntil
			if old.TerminalCNAME != terminal && strings.EqualFold(strings.TrimSuffix(old.Host, "."), strings.TrimSuffix(host, ".")) && old.DNSValidUntilUnixMS > now && old.DNSValidUntilUnixMS > current.AliasConflictedUntil {
				current.AliasConflictedUntil = old.DNSValidUntilUnixMS
			}
			current.ConflictedUntilUnixMS, current.UnboundedConflict = old.ConflictedUntilUnixMS, old.UnboundedConflict
			if !strings.EqualFold(strings.TrimSuffix(old.Host, "."), strings.TrimSuffix(host, ".")) {
				if old.DNSValidUntilUnixMS == 0 {
					current.UnboundedConflict = true
				} else if old.DNSValidUntilUnixMS > now && old.DNSValidUntilUnixMS > current.ConflictedUntilUnixMS {
					current.ConflictedUntilUnixMS = old.DNSValidUntilUnixMS
				}
			}
		}
		return current, false
	})
}

// FindHostMappingByIP separates current mapping evidence from the legacy
// host/bool lookup. Fake-IP answer TTL is deliberately never used as a lease.
func (h *ResolverEnhancer) FindHostMappingByIP(ip netip.Addr) resolver.HostMappingEvidence {
	if h.IsFakeIP(ip) {
		evidence := resolver.HostMappingEvidence{Source: "fake_ip", Confidence: "missing", DestinationIsFakeIP: true}
		for _, pool := range []*fakeip.Pool{h.fakeIPPool, h.fakeIPPool6} {
			if pool != nil && pool.IPNet().Contains(ip) {
				evidence.Host, evidence.Confidence = pool.LookBackVerified(ip)
				return evidence
			}
		}
		return evidence
	}
	if h.mapping != nil {
		if record, exists := h.mapping.Get(ip); exists {
			return mappingRecordEvidence(record, time.Now().UnixMilli())
		}
	}
	return resolver.HostMappingEvidence{Source: "destination_ip", Confidence: "missing"}
}

func mappingRecordEvidence(record hostMappingRecord, now int64) resolver.HostMappingEvidence {
	evidence := resolver.HostMappingEvidence{Host: record.Host, Source: record.Source, DNSValidUntilUnixMS: record.DNSValidUntilUnixMS, Confidence: "corroborated"}
	switch {
	case record.UnboundedConflict || record.ConflictedUntilUnixMS > now:
		evidence.Confidence = "conflicted"
	case record.Unverified:
		evidence.Confidence = "unverified"
	case record.DNSValidUntilUnixMS == 0:
		evidence.Confidence = "current_mapping"
	case record.DNSValidUntilUnixMS <= now:
		evidence.Confidence = "expired"
	}
	if evidence.Confidence == "corroborated" && record.Source == "dns" && record.AliasConflictedUntil <= now {
		evidence.TerminalCNAME, evidence.TerminalCaptureID = record.TerminalCNAME, record.TerminalCaptureID
	}
	return evidence
}

func (h *ResolverEnhancer) FakeIPEnabled() bool {
	return h.mode == C.DNSFakeIP
}

func (h *ResolverEnhancer) MappingEnabled() bool {
	return h.mode == C.DNSFakeIP || h.mode == C.DNSMapping
}

func (h *ResolverEnhancer) IsExistFakeIP(ip netip.Addr) bool {
	if !h.FakeIPEnabled() {
		return false
	}

	if pool := h.fakeIPPool; pool != nil {
		if pool.Exist(ip) {
			return true
		}
	}

	if pool6 := h.fakeIPPool6; pool6 != nil {
		if pool6.Exist(ip) {
			return true
		}
	}

	return false
}

func (h *ResolverEnhancer) IsFakeIP(ip netip.Addr) bool {
	if !h.FakeIPEnabled() {
		return false
	}

	if pool := h.fakeIPPool; pool != nil {
		if pool.IPNet().Contains(ip) && ip != pool.Gateway() && ip != pool.Broadcast() {
			return true
		}
	}

	if pool6 := h.fakeIPPool6; pool6 != nil {
		if pool6.IPNet().Contains(ip) && ip != pool6.Gateway() && ip != pool6.Broadcast() {
			return true
		}
	}

	return false
}

func (h *ResolverEnhancer) IsFakeBroadcastIP(ip netip.Addr) bool {
	if !h.FakeIPEnabled() {
		return false
	}

	if pool := h.fakeIPPool; pool != nil {
		if pool.Broadcast() == ip {
			return true
		}
	}

	if pool6 := h.fakeIPPool6; pool6 != nil {
		if pool6.Broadcast() == ip {
			return true
		}
	}

	return false
}

func (h *ResolverEnhancer) FindHostByIP(ip netip.Addr) (string, bool) {
	if pool := h.fakeIPPool; pool != nil {
		if host, existed := pool.LookBack(ip); existed {
			return host, true
		}
	}

	if pool6 := h.fakeIPPool6; pool6 != nil {
		if host, existed := pool6.LookBack(ip); existed {
			return host, true
		}
	}

	if mapping := h.mapping; mapping != nil {
		if record, existed := h.mapping.Get(ip); existed {
			return record.Host, true
		}
	}

	return "", false
}

func (h *ResolverEnhancer) InsertHostByIP(ip netip.Addr, host string) {
	if mapping := h.mapping; mapping != nil {
		recordHostMapping(mapping, ip, host, "unknown", 0, time.Now().UnixMilli(), true)
	}
}

func (h *ResolverEnhancer) FlushFakeIP() error {
	var errs []error
	if pool := h.fakeIPPool; pool != nil {
		if err := pool.FlushFakeIP(); err != nil {
			errs = append(errs, err)
		}
	}
	if pool6 := h.fakeIPPool6; pool6 != nil {
		if err := pool6.FlushFakeIP(); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

func (h *ResolverEnhancer) PatchFrom(o *ResolverEnhancer) {
	if h.mapping != nil && o.mapping != nil {
		o.mapping.CloneTo(h.mapping)
	}

	if h.fakeIPPool != nil && o.fakeIPPool != nil {
		h.fakeIPPool.CloneFrom(o.fakeIPPool)
	}

	if h.fakeIPPool6 != nil && o.fakeIPPool6 != nil {
		h.fakeIPPool6.CloneFrom(o.fakeIPPool6)
	}
}

func (h *ResolverEnhancer) StoreFakePoolState() {
	if h.fakeIPPool != nil {
		h.fakeIPPool.StoreState()
	}

	if h.fakeIPPool6 != nil {
		h.fakeIPPool6.StoreState()
	}
}

type EnhancerConfig struct {
	IPv6          bool
	EnhancedMode  C.DNSMode
	FakeIPPool    *fakeip.Pool
	FakeIPPool6   *fakeip.Pool
	FakeIPSkipper *fakeip.Skipper
	FakeIPTTL     int
	UseHosts      bool
}

func NewEnhancer(cfg EnhancerConfig) *ResolverEnhancer {
	e := &ResolverEnhancer{
		ipv6:     cfg.IPv6,
		mode:     cfg.EnhancedMode,
		useHosts: cfg.UseHosts,
	}

	if cfg.EnhancedMode != C.DNSNormal {
		e.fakeIPPool = cfg.FakeIPPool
		if cfg.IPv6 {
			e.fakeIPPool6 = cfg.FakeIPPool6
		}
		e.fakeIPSkipper = cfg.FakeIPSkipper
		e.fakeIPTTL = cfg.FakeIPTTL
		if e.fakeIPTTL < 1 {
			e.fakeIPTTL = 1
		}
		e.mapping = lru.New(lru.WithSize[netip.Addr, hostMappingRecord](4096))
	}

	return e
}
