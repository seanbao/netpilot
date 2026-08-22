package fakeip

import (
	"errors"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/metacubex/mihomo/component/profile/cachefile"

	"go4.org/netipx"
)

const (
	offsetKey = "key-offset-fake-ip"
	cycleKey  = "key-cycle-fake-ip"
)

type store interface {
	GetByHost(host string) (netip.Addr, bool)
	PutByHost(host string, ip netip.Addr)
	GetByIP(ip netip.Addr) (string, bool)
	PutByIP(ip netip.Addr, host string)
	DelByIP(ip netip.Addr)
	Exist(ip netip.Addr) bool
	CloneTo(store)
	FlushFakeIP() error
}

// Pool is an implementation about fake ip generator without storage
type Pool struct {
	gateway           netip.Addr
	first             netip.Addr
	last              netip.Addr
	offset            netip.Addr
	cycle             bool
	mux               sync.Mutex
	ipnet             netip.Prefix
	store             store
	mappingRecords    map[netip.Addr]*mappingRecord
	mappingGeneration uint64
	pinnedByIP        map[netip.Addr]*mappingRecord
	pinnedByHost      map[string]*mappingRecord
	inheritedPins     map[netip.Addr]*mappingRecord
	pinReferences     atomic.Uint32
	custodyRetired    bool // Successful owner transfer forbids new old-owner custody, not reads/Release.
}

// Lookup return a fake ip with host
func (p *Pool) Lookup(host string) netip.Addr {
	ip, _ := p.TryLookup(host)
	return ip
}

// DNS callers use the typed error; legacy Lookup never returns another host's
// pinned address or loops forever when the usable address space is occupied.
func (p *Pool) TryLookup(host string) (netip.Addr, error) {
	p.mux.Lock()
	defer p.mux.Unlock()
	p.pruneReleasedPinsLocked()

	// RFC4343: DNS Case Insensitive, we SHOULD return result with all cases.
	host = strings.ToLower(host)
	if r := p.pinnedByHost[host]; r != nil {
		return r.ip, nil
	}
	for _, r := range p.inheritedPins {
		if r.host == host {
			return r.ip, nil
		}
	}
	if ip, exist := p.store.GetByHost(host); exist {
		if r := p.occupiedMappingLocked(ip); r == nil || r.host == host {
			return ip, nil
		}
	}

	ip := p.get(host)
	if !ip.IsValid() {
		return netip.Addr{}, ErrFakeIPSpaceExhausted
	}
	p.store.PutByHost(host, ip)
	return ip, nil
}

// LookBack return host with the fake ip
func (p *Pool) LookBack(ip netip.Addr) (string, bool) {
	p.mux.Lock()
	defer p.mux.Unlock()
	p.pruneReleasedPinsLocked()
	if r := p.occupiedMappingLocked(ip); r != nil {
		return r.host, true
	}

	return p.store.GetByIP(ip)
}

// LookBackVerified checks both directions under the pool lock without creating
// a mapping. The result describes this lookup only: pool entries have no TTL
// and may be recycled or evicted immediately afterwards.
func (p *Pool) LookBackVerified(ip netip.Addr) (host, confidence string) {
	p.mux.Lock()
	defer p.mux.Unlock()
	return p.lookBackVerifiedLocked(ip)
}

func (p *Pool) lookBackVerifiedLocked(ip netip.Addr) (host, confidence string) {
	p.pruneReleasedPinsLocked()
	if !p.ipnet.Contains(ip) || ip == p.gateway || ip == p.last {
		return "", "missing"
	}
	if r := p.occupiedMappingLocked(ip); r != nil {
		return r.host, "current_mapping"
	}
	host, exists := p.store.GetByIP(ip)
	if !exists || host == "" {
		return "", "missing"
	}
	forward, exists := p.store.GetByHost(host)
	if !exists || forward != ip {
		return "", "conflicted"
	}
	return host, "current_mapping"
}

// Exist returns if given ip exists in fake-ip pool
func (p *Pool) Exist(ip netip.Addr) bool {
	p.mux.Lock()
	defer p.mux.Unlock()
	p.pruneReleasedPinsLocked()
	if p.occupiedMappingLocked(ip) != nil {
		return true
	}

	return p.store.Exist(ip)
}

// Gateway return gateway ip
func (p *Pool) Gateway() netip.Addr {
	return p.gateway
}

// Broadcast return the last ip
func (p *Pool) Broadcast() netip.Addr {
	return p.last
}

// IPNet return raw ipnet
func (p *Pool) IPNet() netip.Prefix {
	return p.ipnet
}

// CloneFrom clone cache from old pool
func (p *Pool) CloneFrom(o *Pool) {
	_ = p.TryCloneFrom(o)
}

// Native configuration replaces a fresh pool. Merging two already-active
// owners could exceed the private custody budget or contradict live mappings;
// that unsupported operation fails rather than copying partial reservations.
func (p *Pool) TryCloneFrom(o *Pool) error {
	if p == nil || o == nil || p == o {
		return nil
	}
	// Copy cache and occupancy under one source lifetime fence. The shared
	// control-plane clone lock prevents opposite-direction clones deadlocking;
	// pin admission on either pool fails promptly while this copy is active.
	mappingCloneMu.Lock()
	defer mappingCloneMu.Unlock()
	o.mux.Lock()
	defer o.mux.Unlock()
	p.mux.Lock()
	defer p.mux.Unlock()
	o.pruneReleasedPinsLocked()
	occupancy := make(map[netip.Addr]*mappingRecord, len(o.pinnedByIP)+len(o.inheritedPins))
	for ip, r := range o.inheritedPins {
		occupancy[ip] = r
	}
	for ip, r := range o.pinnedByIP {
		occupancy[ip] = r
	}
	p.pruneReleasedPinsLocked()
	if p.pinReferences.Load() != 0 || len(p.inheritedPins) != 0 {
		return ErrMappingChanged
	}
	if len(occupancy) > MaxMappingPinReferences {
		return ErrMappingPinCapacity
	}
	o.store.CloneTo(p.store)
	for ip, r := range p.mappingRecords {
		if r.refs.Load() == 0 {
			delete(p.mappingRecords, ip)
		}
	}
	p.pruneReleasedPinsLocked()
	if p.inheritedPins == nil {
		p.inheritedPins = make(map[netip.Addr]*mappingRecord)
	}
	for ip, r := range occupancy {
		if r.refs.Load() > 0 && p.ipnet.Contains(ip) && p.pinnedByIP[ip] == nil && len(p.inheritedPins) < MaxMappingPinReferences {
			p.inheritedPins[ip] = r
		}
	}
	// Commit the transfer before releasing either pool lock. A packet whose
	// old mapper is still installed cannot admit an uncopied later pin in the
	// CloneFrom -> mapper-swap interval. Existing old pins/reads remain valid.
	o.custodyRetired = true
	return nil
}

func (p *Pool) get(host string) netip.Addr {
	// At most pinned-count+1 candidates: no address-space-sized scan, even
	// for IPv6; if a small space is all pinned the typed caller fails closed.
	for scanned := 0; scanned <= len(p.pinnedByIP)+len(p.inheritedPins); scanned++ {
		p.offset = p.offset.Next()
		if !p.offset.Less(p.last) {
			p.cycle = true
			p.offset = p.first
		}
		if p.occupiedMappingLocked(p.offset) != nil {
			continue
		}
		p.forgetUnpinnedObservationLocked(p.offset)
		if p.cycle || p.store.Exist(p.offset) {
			p.store.DelByIP(p.offset)
		}
		p.store.PutByIP(p.offset, host)
		return p.offset
	}
	return netip.Addr{}
}

func (p *Pool) FlushFakeIP() error {
	p.mux.Lock()
	defer p.mux.Unlock()
	err := p.store.FlushFakeIP()
	if err == nil {
		for ip, r := range p.mappingRecords {
			if r.refs.Load() == 0 {
				delete(p.mappingRecords, ip)
			}
		}
		p.cycle = false
		p.offset = p.first.Prev()
	}
	return err
}

func (p *Pool) StoreState() {
	if s, ok := p.store.(*cachefileStore); ok {
		s.PutByHost(offsetKey, p.offset)
		if p.cycle {
			s.PutByHost(cycleKey, p.offset)
		}
	}
}

func (p *Pool) restoreState() {
	if s, ok := p.store.(*cachefileStore); ok {
		if _, exist := s.GetByHost(cycleKey); exist {
			p.cycle = true
		}

		if offset, exist := s.GetByHost(offsetKey); exist {
			if p.ipnet.Contains(offset) {
				p.offset = offset
			} else {
				_ = p.FlushFakeIP()
			}
		} else if s.Exist(p.first) {
			_ = p.FlushFakeIP()
		}
	}
}

type Options struct {
	IPNet netip.Prefix

	// Size sets the maximum number of entries in memory
	// and does not work if Persistence is true
	Size int

	// Persistence will save the data to disk.
	// Size will not work and record will be fully stored.
	Persistence bool
}

// New return Pool instance
func New(options Options) (*Pool, error) {
	var (
		hostAddr = options.IPNet.Masked().Addr()
		gateway  = hostAddr.Next()
		first    = gateway.Next().Next().Next() // default start with 198.18.0.4
		last     = netipx.PrefixLastIP(options.IPNet)
	)

	if !options.IPNet.IsValid() || !first.IsValid() || !first.Less(last) {
		return nil, errors.New("ipnet don't have valid ip")
	}

	pool := &Pool{
		gateway: gateway,
		first:   first,
		last:    last,
		offset:  first.Prev(),
		cycle:   false,
		ipnet:   options.IPNet,
	}
	if options.Persistence {
		pool.store = newCachefileStore(cachefile.Cache(), options.IPNet)
	} else {
		pool.store = newMemoryStore(options.Size)
	}

	pool.restoreState()

	return pool, nil
}
