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

type mappingRecord struct {
	ip         netip.Addr
	host       string
	generation uint64
	refs       atomic.Uint32
}

// No exported fields/JSON can construct the private pool/record/generation
// join. An observation has no expiry/consent authority and reserves no IP.
type MappingObservation struct {
	pool       *Pool
	record     *mappingRecord
	generation uint64
}

type MappingPin struct {
	pool       *Pool
	record     *mappingRecord
	generation uint64
	released   atomic.Bool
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

// Pool mutex never calls Native/Core/observers or socket I/O. Callers must not
// acquire this facet while holding their registry/queue/authorization locks.
func (p *Pool) ObserveMapping(ip netip.Addr) (*MappingObservation, error) {
	if p == nil || !ip.IsValid() || ip.Zone() != "" {
		return nil, ErrMappingChanged
	}
	if !p.mux.TryLock() {
		return nil, ErrMappingChanged
	}
	defer p.mux.Unlock()
	if p.custodyRetired {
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
		record = &mappingRecord{ip: ip, host: host, generation: p.mappingGeneration}
		p.mappingRecords[ip] = record
	}
	return &MappingObservation{pool: p, record: record, generation: record.generation}, nil
}

func (o *MappingObservation) currentLocked() bool {
	if o == nil || o.pool == nil || o.pool.custodyRetired || o.record == nil || o.generation == 0 || o.record.generation != o.generation || o.pool.mappingRecords[o.record.ip] != o.record {
		return false
	}
	host, confidence := o.pool.lookBackVerifiedLocked(o.record.ip)
	return confidence == "current_mapping" && host == o.record.host
}
func (o *MappingObservation) Current() bool {
	if o == nil || o.pool == nil {
		return false
	}
	if !o.pool.mux.TryLock() {
		return false
	}
	defer o.pool.mux.Unlock()
	return o.currentLocked()
}
func (o *MappingObservation) AcquirePin() (*MappingPin, error) {
	if o == nil || o.pool == nil {
		return nil, ErrMappingChanged
	}
	p := o.pool
	if !p.mux.TryLock() {
		return nil, ErrMappingChanged
	}
	defer p.mux.Unlock()
	if !o.currentLocked() {
		return nil, ErrMappingChanged
	}
	p.pruneReleasedPinsLocked()
	refs := uint64(p.pinReferences.Load())
	for _, r := range p.inheritedPins {
		refs += uint64(r.refs.Load())
	}
	if refs >= MaxMappingPinReferences {
		return nil, ErrMappingPinCapacity
	}
	if p.pinnedByIP == nil {
		p.pinnedByIP = make(map[netip.Addr]*mappingRecord)
		p.pinnedByHost = make(map[string]*mappingRecord)
	}
	if old := p.pinnedByIP[o.record.ip]; old != nil && old != o.record {
		return nil, ErrMappingChanged
	}
	p.pinnedByIP[o.record.ip], p.pinnedByHost[o.record.host] = o.record, o.record
	o.record.refs.Add(1)
	p.pinReferences.Add(1)
	return &MappingPin{pool: p, record: o.record, generation: o.generation}, nil
}
func (pin *MappingPin) Release() {
	if pin == nil || pin.pool == nil || pin.record == nil || pin.generation == 0 || !pin.released.CompareAndSwap(false, true) {
		return
	}
	// Close may be invoked under unrelated runtime locks. Release is exact
	// atomic bookkeeping only; map cleanup happens in a later pool operation.
	pin.record.refs.Add(^uint32(0))
	pin.pool.pinReferences.Add(^uint32(0))
}

func (p *Pool) pruneReleasedPinsLocked() {
	for ip, r := range p.pinnedByIP {
		if r.refs.Load() == 0 {
			delete(p.pinnedByIP, ip)
			if p.pinnedByHost[r.host] == r {
				delete(p.pinnedByHost, r.host)
			}
		}
	}
	for ip, r := range p.inheritedPins {
		if r.refs.Load() == 0 {
			delete(p.inheritedPins, ip)
		}
	}
}

func (p *Pool) occupiedMappingLocked(ip netip.Addr) *mappingRecord {
	if r := p.pinnedByIP[ip]; r != nil && r.refs.Load() > 0 {
		return r
	}
	if r := p.inheritedPins[ip]; r != nil && r.refs.Load() > 0 {
		return r
	}
	return nil
}

func (p *Pool) forgetUnpinnedObservationLocked(ip netip.Addr) {
	if r := p.mappingRecords[ip]; r != nil && r.refs.Load() == 0 {
		delete(p.mappingRecords, ip)
	}
}
