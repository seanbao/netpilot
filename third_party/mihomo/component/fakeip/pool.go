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

var ErrEmptyFakeIPHost = errors.New("fake-ip host is empty")

type store interface {
	GetByHost(host string) (netip.Addr, bool)
	Bind(host string, ip netip.Addr) error
	GetByIP(ip netip.Addr) (string, bool)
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
	publishing        netip.Addr
	published         chan struct{}
	mux               sync.Mutex
	ipnet             netip.Prefix
	store             store
	mappingRecords    map[netip.Addr]*mappingRecord
	mappingGeneration uint64
	pinnedByIP        map[netip.Addr]*mappingReservation
	pinnedByHost      map[string]*mappingReservation
	heldMappings      sync.Map       // netip.Addr -> *mappingRecord, bounded by pinnedByIP
	pinReferences     *atomic.Uint32 // Shared by the succession of allocators, never reset by a replacement.
	custodyRetired    atomic.Bool    // Successful owner transfer forbids new old-owner custody, not reads/Release.
}

// Lookup return a fake ip with host
func (p *Pool) Lookup(host string) netip.Addr {
	ip, _ := p.TryLookup(host)
	return ip
}

// DNS callers use the typed error; legacy Lookup never returns another host's
// pinned address or loops forever when the usable address space is occupied.
func (p *Pool) TryLookup(host string) (netip.Addr, error) {
	if strings.Trim(host, ".") == "" {
		return netip.Addr{}, ErrEmptyFakeIPHost
	}
	host = strings.ToLower(host)
	p.mux.Lock()
	defer p.mux.Unlock()
	for {
		if r := p.pinnedByHost[host]; r != nil && r.refs.Load() != 0 {
			return r.ip, nil
		}
		if ip, exist := p.store.GetByHost(host); exist && p.usable(ip) && ip != p.publishing {
			if r := p.occupiedMappingLocked(ip); r == nil || r.host == host {
				return ip, nil
			}
		}
		// A writer commits outside this lock. Hits on a different
		// address keep flowing. Recheck colliding addresses and misses
		// after publication so a second writer never races the cursor.
		done := p.published
		if done == nil {
			break
		}
		p.mux.Unlock()
		<-done
		p.mux.Lock()
	}
	// After a successful owner transfer the old resolver may still read
	// existing answers, but must not rewrite the successor's shared cache.
	if p.custodyRetired.Load() {
		return netip.Addr{}, ErrMappingChanged
	}
	ip := p.nextAvailable()
	if !ip.IsValid() {
		return netip.Addr{}, ErrFakeIPSpaceExhausted
	}
	if err := p.bindLocked(host, ip); err != nil {
		return netip.Addr{}, err
	}
	p.forgetUnpinnedObservationLocked(ip)
	p.offset = ip
	return ip, nil
}

func (p *Pool) usable(ip netip.Addr) bool {
	return ip.IsValid() && p.ipnet.Contains(ip) && !ip.Less(p.first) && ip.Less(p.last)
}

// Wait only for a colliding lookup or another writer. Private mapping
// observations never wait: they reject the pending address and may still
// confirm other connections while a persistent update is in progress.
func (p *Pool) lockSettled(ip netip.Addr) {
	for {
		p.mux.Lock()
		done := p.published
		if done == nil || ip.IsValid() && ip != p.publishing {
			return
		}
		p.mux.Unlock()
		<-done
	}
}

func (p *Pool) bindLocked(host string, ip netip.Addr) error {
	disk, ok := p.store.(*cachefileStore)
	if !ok {
		return p.store.Bind(host, ip)
	}
	p.publishing, p.published = ip, make(chan struct{})
	p.mux.Unlock()
	defer func() {
		p.mux.Lock()
		close(p.published)
		p.publishing, p.published = netip.Addr{}, nil
	}()
	return disk.Bind(host, ip)
}

// LookBack return host with the fake ip
func (p *Pool) LookBack(ip netip.Addr) (string, bool) {
	if r := p.heldMapping(ip); r != nil {
		return r.host, true
	}
	p.lockSettled(ip)
	defer p.mux.Unlock()
	if !p.usable(ip) {
		return "", false
	}
	if r := p.occupiedMappingLocked(ip); r != nil {
		return r.host, true
	}

	return p.store.GetByIP(ip)
}

// LookBackVerified checks held occupancy or both cache directions without creating
// a mapping. The result describes this lookup only: pool entries have no TTL
// and may be recycled or evicted immediately afterwards.
func (p *Pool) LookBackVerified(ip netip.Addr) (host, confidence string) {
	if r := p.heldMapping(ip); r != nil {
		return r.host, "current_mapping"
	}
	p.lockSettled(ip)
	defer p.mux.Unlock()
	return p.lookBackVerifiedLocked(ip)
}

func (p *Pool) lookBackVerifiedLocked(ip netip.Addr) (host, confidence string) {
	if !p.usable(ip) || p.publishing == ip {
		return "", "missing"
	}
	if r := p.occupiedMappingLocked(ip); r != nil {
		return r.host, "current_mapping"
	}
	host, exists := p.store.GetByIP(ip)
	if !exists || host == "" {
		return "", "missing"
	}
	// Persistent reverse reads already join both keys in one bbolt
	// snapshot. A second transaction could observe a different version.
	if _, durable := p.store.(*cachefileStore); durable {
		return host, "current_mapping"
	}
	forward, exists := p.store.GetByHost(host)
	if !exists || forward != ip {
		return "", "conflicted"
	}
	return host, "current_mapping"
}

// Exist returns if given ip exists in fake-ip pool
func (p *Pool) Exist(ip netip.Addr) bool {
	if p.heldMapping(ip) != nil {
		return true
	}
	p.lockSettled(ip)
	defer p.mux.Unlock()
	if !p.usable(ip) {
		return false
	}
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
	o.lockSettled(netip.Addr{})
	defer o.mux.Unlock()
	p.lockSettled(netip.Addr{})
	defer p.mux.Unlock()
	if p.custodyRetired.Load() || o.custodyRetired.Load() || p.pinReferences.Load() != 0 {
		return ErrMappingChanged
	}
	o.pruneReleasedPinsLocked()
	if len(o.pinnedByIP) > MaxMappingPinReferences {
		return ErrMappingPinCapacity
	}
	if o.ipnet.Masked() == p.ipnet.Masked() {
		o.store.CloneTo(p.store)
		if p.usable(o.offset) {
			p.offset = o.offset
		}
	}
	// Never share the indexes or an observation token. Pins keep
	// only a reservation and the common atomic capacity counter.
	p.mappingRecords, p.pinnedByIP, p.pinnedByHost = nil, nil, nil
	p.heldMappings.Range(func(ip, _ any) bool {
		p.heldMappings.Delete(ip)
		return true
	})
	p.pinReferences = o.pinReferences
	for _, slot := range o.pinnedByIP {
		if slot.refs.Load() > 0 {
			p.indexReservationLocked(slot)
		}
	}
	// Commit the transfer before releasing either pool lock. A packet whose
	// old mapper is still installed cannot admit an uncopied later pin in the
	// CloneFrom -> mapper-swap interval. Existing old pins/reads remain valid.
	o.custodyRetired.Store(true)
	return nil
}

func (p *Pool) nextAvailable() netip.Addr {
	// At most pinned-count+1 candidates, even in a large IPv6 range.
	offset := p.offset
	for scanned := 0; scanned <= len(p.pinnedByIP); scanned++ {
		offset = offset.Next()
		if !offset.Less(p.last) {
			offset = p.first
		}
		if p.occupiedMappingLocked(offset) == nil {
			return offset
		}
	}
	return netip.Addr{}
}

func (p *Pool) FlushFakeIP() error {
	p.lockSettled(netip.Addr{})
	defer p.mux.Unlock()
	if p.custodyRetired.Load() {
		return ErrMappingChanged
	}
	err := p.store.FlushFakeIP()
	if err == nil {
		p.pruneReleasedPinsLocked()
		for ip, r := range p.mappingRecords {
			if r.refs.Load() == 0 {
				delete(p.mappingRecords, ip)
			}
		}
		p.offset = p.first.Prev()
	}
	return err
}

// Kept for the resolver shutdown hook. Every persistent Bind already
// committed the cursor, including when shutdown never ran.
func (p *Pool) StoreState() {}

func (p *Pool) restoreState() {
	if s, ok := p.store.(*cachefileStore); ok {
		if offset := s.cache.Offset(p.ipnet); p.usable(offset) {
			p.offset = offset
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
		pinReferences: new(atomic.Uint32),
		gateway:       gateway,
		first:         first,
		last:          last,
		offset:        first.Prev(),
		ipnet:         options.IPNet,
	}
	if options.Persistence {
		pool.store = newCachefileStore(cachefile.Cache(), options.IPNet)
	} else {
		pool.store = newMemoryStore(options.Size)
	}

	pool.restoreState()

	return pool, nil
}
