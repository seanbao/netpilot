package fakeip

import (
	"errors"
	"math"
	"net/netip"
	"sync"
	"sync/atomic"
)

// Separate bounded process-local custody, not the native LRU cache Size or a
// DNS TTL/execution grant. A pin preserves occupancy for an admitted socket.
const MaxMappingPinReferences = 1024
const MaxMappingObservations = 1024

var ErrMappingChanged = errors.New("fake-ip mapping custody changed")
var ErrMappingPinCapacity = errors.New("fake-ip mapping pin capacity exhausted")
var ErrFakeIPSpaceExhausted = errors.New("fake-ip address space is pinned")

// Control-plane clone serialization only. Hot Observe/Acquire remain bounded
// TryLock and Release is atomic; no Native/Core lock or callback is acquired.
var mappingCloneMu sync.Mutex

// Only address occupancy can cross an owner replacement. Generation and
// private observation identity are always local to the admitting pool.
type mappingReservation struct {
	ip    netip.Addr
	host  string
	refs  atomic.Uint32
	total *atomic.Uint32 // Stable across owner transfers, like the address and host.
}

type mappingRecord struct {
	*mappingReservation
	generation uint64
}

// No exported fields/JSON can construct the private pool/record/generation
// join. An observation has no expiry/consent authority and reserves no IP.
type MappingObservation struct {
	pool       *Pool
	record     *mappingRecord
	generation uint64
}

type MappingPin struct {
	self        *MappingPin
	reservation *mappingReservation
	released    atomic.Bool
}

func (*MappingObservation) MarshalJSON() ([]byte, error) { return nil, ErrMappingChanged }
func (*MappingObservation) UnmarshalJSON([]byte) error   { return ErrMappingChanged }
func (*MappingPin) MarshalJSON() ([]byte, error)         { return nil, ErrMappingChanged }
func (*MappingPin) UnmarshalJSON([]byte) error           { return ErrMappingChanged }
func (o *MappingObservation) Host() string {
	if o == nil || o.record == nil {
		return ""
	}
	return o.record.host
}
func (o *MappingObservation) IP() netip.Addr {
	if o == nil || o.record == nil {
		return netip.Addr{}
	}
	return o.record.ip
}

// An active pin guarantees address occupancy, even across LRU eviction
// and flush. Only a pin issued here publishes this pool's generation. A
// zero reference count is always a miss, including during reassignment.
func (p *Pool) heldMapping(ip netip.Addr) *mappingRecord {
	v, _ := p.heldMappings.Load(ip)
	if r, _ := v.(*mappingRecord); r != nil && r.refs.Load() != 0 && !p.custodyRetired.Load() {
		return r
	}
	return nil
}

// Pool mutex never calls Native/Core/observers or socket I/O. Callers must not
// acquire this facet while holding their registry/queue/authorization locks.
func (p *Pool) ObserveMapping(ip netip.Addr) (*MappingObservation, error) {
	if p == nil || !ip.IsValid() || ip.Zone() != "" {
		return nil, ErrMappingChanged
	}
	if r := p.heldMapping(ip); r != nil {
		return &MappingObservation{pool: p, record: r, generation: r.generation}, nil
	}
	if !p.mux.TryLock() {
		return nil, ErrMappingChanged
	}
	defer p.mux.Unlock()
	return p.observeMappingLocked(ip)
}

// LookupAndPin is the reverse lookup for a new UDP flow. Resolve and
// protect the address in one allocator read, before rule selection. Unlike
// lockSettled, never wait for a pending address to be reassigned. The packet
// owner must release on every non-admission, including a losing concurrent
// bind. Never call this under a connection, policy or registry lock.
func (p *Pool) LookupAndPin(ip netip.Addr) (*MappingObservation, *MappingPin, error) {
	if p == nil || !ip.IsValid() || ip.Zone() != "" {
		return nil, nil, ErrMappingChanged
	}
	var o *MappingObservation
	if r := p.heldMapping(ip); r != nil {
		o = &MappingObservation{pool: p, record: r, generation: r.generation}
		if pin, err := o.sharePin(); err != nil {
			return nil, nil, err
		} else if pin != nil {
			return o, pin, nil
		}
	}
	p.mux.Lock()
	defer p.mux.Unlock()
	if o == nil {
		var err error
		if o, err = p.observeMappingLocked(ip); err != nil {
			return nil, nil, err
		}
	} else if !o.currentLocked() {
		// The previous pin closed during lookup. Reject a recycled record.
		return nil, nil, ErrMappingChanged
	}
	pin, err := o.acquirePinLocked()
	if err != nil {
		return nil, nil, err
	}
	return o, pin, nil
}

func (p *Pool) observeMappingLocked(ip netip.Addr) (*MappingObservation, error) {
	if p.custodyRetired.Load() {
		return nil, ErrMappingChanged
	}
	host, confidence := p.lookBackVerifiedLocked(ip)
	if confidence != "current_mapping" {
		return nil, ErrMappingChanged
	}
	if p.mappingRecords == nil {
		p.mappingRecords = make(map[netip.Addr]*mappingRecord)
	}
	record := p.mappingRecords[ip]
	if record == nil || record.host != host {
		if len(p.mappingRecords) >= MaxMappingObservations {
			var oldest *mappingRecord
			for _, r := range p.mappingRecords {
				if r.refs.Load() == 0 && (oldest == nil || r.generation < oldest.generation) {
					oldest = r
				}
			}
			if oldest == nil {
				return nil, ErrMappingPinCapacity
			}
			delete(p.mappingRecords, oldest.ip)
		}
		if p.mappingGeneration == math.MaxUint64 {
			return nil, ErrMappingChanged
		}
		p.mappingGeneration++
		slot := p.occupiedMappingLocked(ip)
		if slot == nil {
			slot = &mappingReservation{ip: ip, host: host, total: p.pinReferences}
		}
		record = &mappingRecord{mappingReservation: slot, generation: p.mappingGeneration}
		p.mappingRecords[ip] = record
	}
	return &MappingObservation{pool: p, record: record, generation: record.generation}, nil
}

func (o *MappingObservation) currentLocked() bool {
	if o == nil || o.pool == nil || o.pool.custodyRetired.Load() || o.record == nil || o.generation == 0 || o.record.generation != o.generation || o.pool.mappingRecords[o.record.ip] != o.record {
		return false
	}
	host, confidence := o.pool.lookBackVerifiedLocked(o.record.ip)
	return confidence == "current_mapping" && host == o.record.host
}
func (o *MappingObservation) Current() bool {
	if o == nil || o.pool == nil || o.record == nil || o.generation == 0 || o.record.generation != o.generation || o.record.mappingReservation == nil {
		return false
	}
	// Neither recycling, flush nor LRU eviction can invalidate a held
	// association. The owner may still retire, even before the mapper swap.
	if o.record.refs.Load() != 0 {
		return !o.pool.custodyRetired.Load()
	}
	if !o.pool.mux.TryLock() {
		return false
	}
	defer o.pool.mux.Unlock()
	return o.currentLocked()
}

// Charge the common capacity before incrementing occupancy. Last release
// does the reverse, so neither path can revive a vacant slot or exceed the
// budget while other associations or a successor pool are opening.
func (r *mappingReservation) reserveReference() bool {
	for n := r.total.Load(); n < MaxMappingPinReferences; n = r.total.Load() {
		if r.total.CompareAndSwap(n, n+1) {
			return true
		}
	}
	return false
}

func (r *mappingReservation) pin() *MappingPin {
	pin := &MappingPin{reservation: r}
	pin.self = pin
	return pin
}

// A nil pin and nil error means the last reference just closed.
func (o *MappingObservation) sharePin() (*MappingPin, error) {
	p, slot := o.pool, o.record.mappingReservation
	if !slot.reserveReference() {
		return nil, ErrMappingPinCapacity
	}
	// Never increment from zero here. Only the allocator below can
	// establish the first pin, with both directions revalidated.
	for n := slot.refs.Load(); n > 0; n = slot.refs.Load() {
		if slot.refs.CompareAndSwap(n, n+1) {
			pin := slot.pin()
			// A concurrent transfer carries any nonzero slot. Only
			// the current pool may admit a new user of that slot.
			if p.custodyRetired.Load() {
				pin.Release()
				return nil, ErrMappingChanged
			}
			return pin, nil
		}
	}
	slot.total.Add(^uint32(0))
	return nil, nil
}

func (o *MappingObservation) AcquirePin() (*MappingPin, error) {
	if o == nil || o.pool == nil || o.record == nil || o.record.mappingReservation == nil ||
		o.generation == 0 || o.generation != o.record.generation {
		return nil, ErrMappingChanged
	}
	p, slot := o.pool, o.record.mappingReservation
	if p.heldMapping(slot.ip) == o.record {
		if pin, err := o.sharePin(); pin != nil || err != nil {
			return pin, err
		}
	}
	if !p.mux.TryLock() {
		return nil, ErrMappingChanged
	}
	defer p.mux.Unlock()
	if !o.currentLocked() {
		return nil, ErrMappingChanged
	}
	return o.acquirePinLocked()
}

func (o *MappingObservation) acquirePinLocked() (*MappingPin, error) {
	p, slot := o.pool, o.record.mappingReservation
	existing := p.pinnedByIP[slot.ip]
	if existing != nil && existing != slot && existing.refs.Load() != 0 {
		return nil, ErrMappingChanged
	}
	if !slot.reserveReference() {
		return nil, ErrMappingPinCapacity
	}
	if existing != slot {
		if len(p.pinnedByIP) >= MaxMappingPinReferences {
			p.pruneReleasedPinsLocked()
		}
		p.indexReservationLocked(slot)
	}
	slot.refs.Add(1)
	p.heldMappings.Store(slot.ip, o.record)
	return slot.pin(), nil
}

func (pin *MappingPin) Release() {
	if pin == nil || pin.self != pin || !pin.released.CompareAndSwap(false, true) {
		return
	}
	// Release cannot block another runtime owner or retain the old pool.
	pin.reservation.refs.Add(^uint32(0))
	pin.reservation.total.Add(^uint32(0))
}

func (p *Pool) indexReservationLocked(slot *mappingReservation) {
	if p.pinnedByIP == nil {
		p.pinnedByIP = make(map[netip.Addr]*mappingReservation)
		p.pinnedByHost = make(map[string]*mappingReservation)
	}
	if old := p.pinnedByIP[slot.ip]; old != nil && p.pinnedByHost[old.host] == old {
		delete(p.pinnedByHost, old.host)
	}
	p.pinnedByIP[slot.ip] = slot
	// Carry addresses outside the new prefix for still-open sockets.
	// They cannot answer DNS here, even if one is now a gateway. If a
	// wider prefix returns, prefer a deterministic usable occurrence.
	if p.usable(slot.ip) {
		prior := p.pinnedByHost[slot.host]
		if prior == nil || prior.refs.Load() == 0 || slot.ip.Less(prior.ip) {
			p.pinnedByHost[slot.host] = slot
		}
	}
}

// Bounded stale indexes are swept only at capacity, flush and transfer.
// Every individual reader checks the reference count before using a slot.
func (p *Pool) pruneReleasedPinsLocked() {
	for ip, r := range p.pinnedByIP {
		if r.refs.Load() == 0 {
			delete(p.pinnedByIP, ip)
			p.heldMappings.Delete(ip)
			if p.pinnedByHost[r.host] == r {
				delete(p.pinnedByHost, r.host)
			}
		}
	}
}

func (p *Pool) occupiedMappingLocked(ip netip.Addr) *mappingReservation {
	if r := p.pinnedByIP[ip]; r != nil && r.refs.Load() != 0 {
		return r
	}
	return nil
}

func (p *Pool) forgetUnpinnedObservationLocked(ip netip.Addr) {
	if r := p.mappingRecords[ip]; r != nil && r.refs.Load() == 0 {
		delete(p.mappingRecords, ip)
	}
}
