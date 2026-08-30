package mihomo

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/metacubex/mihomo/component/resolver"
)

const dnsBufferCapacity = 512
const dnsBatchLimit = 128
const dnsBatchByteLimit = 256 * 1024

type dnsBufferEntry struct {
	Sequence    uint64                  `json:"sequence"`
	Observation resolver.DNSObservation `json:"observation"`
	jsonBound   int
}

type dnsLoss struct {
	Capacity          uint64 `json:"capacity"`
	Contended         uint64 `json:"contended"`
	Invalid           uint64 `json:"invalid"`
	SequenceExhausted uint64 `json:"sequence_exhausted"`
}

type dnsBufferStatus struct {
	BufferEpoch         string  `json:"buffer_epoch"`
	Capacity            int     `json:"capacity"`
	MaxBatchBytes       int     `json:"max_batch_bytes"`
	Retained            int     `json:"retained"`
	AcknowledgedThrough uint64  `json:"acknowledged_through"`
	LastSequence        uint64  `json:"last_sequence"`
	Offered             uint64  `json:"offered"`
	Dropped             dnsLoss `json:"dropped"`
	PendingBatch        bool    `json:"pending_batch"`
	EvidenceKind        string  `json:"evidence_kind"`
}

type dnsBatch struct {
	BufferEpoch   string           `json:"buffer_epoch"`
	BatchToken    string           `json:"batch_token,omitempty"`
	FirstSequence uint64           `json:"first_sequence"`
	LastSequence  uint64           `json:"last_sequence"`
	Entries       []dnsBufferEntry `json:"entries"`
	Status        dnsBufferStatus  `json:"status"`
}

type dnsAcknowledgement struct {
	BufferEpoch  string `json:"buffer_epoch"`
	BatchToken   string `json:"batch_token"`
	LastSequence uint64 `json:"last_sequence"`
}

type dnsAckResult struct {
	BufferEpoch         string `json:"buffer_epoch"`
	AcknowledgedThrough uint64 `json:"acknowledged_through"`
	Replayed            bool   `json:"replayed"`
}

type dnsObservationBuffer struct {
	mu                                sync.Mutex
	epoch                             string
	ring                              []dnsBufferEntry
	head, size                        int
	nextSequence, acknowledgedThrough uint64
	pending                           *dnsBatch
	lastAck                           *dnsAcknowledgement
	retained                          atomic.Int32
	offered                           atomic.Uint64
	droppedCapacity                   atomic.Uint64
	droppedContended                  atomic.Uint64
	droppedInvalid                    atomic.Uint64
	droppedExhausted                  atomic.Uint64
}

func newDNSObservationBuffer(capacity int) (*dnsObservationBuffer, error) {
	if capacity < 1 || capacity > dnsBufferCapacity {
		return nil, errors.New("DNS buffer capacity invalid")
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return nil, errors.New("DNS buffer identity unavailable")
	}
	return &dnsObservationBuffer{epoch: hex.EncodeToString(entropy[:]), ring: make([]dnsBufferEntry, capacity)}, nil
}

var dnsObservations, dnsObservationInitializationError = newDNSObservationBuffer(dnsBufferCapacity)

func init() {
	if dnsObservationInitializationError == nil {
		dnsObservationInitializationError = resolver.SetDNSObserver(dnsObservations.offer)
	}
}

// offer is the synchronous native hook: bounded copying, no I/O, no goroutine,
// and no waiting for a reader/ack lock. Lost telemetry is counted separately;
// it never fabricates a DNS or node failure and never overwrites an unacknowledged item.
func (b *dnsObservationBuffer) offer(observation resolver.DNSObservation) {
	b.offered.Add(1)
	bound := dnsEntryJSONBound(observation)
	if bound == 0 {
		b.droppedInvalid.Add(1)
		return
	}
	noteDNSRecoveryTrigger(observation)
	observation.Addresses = append([]string(nil), observation.Addresses...)
	if !b.mu.TryLock() {
		b.droppedContended.Add(1)
		return
	}
	defer b.mu.Unlock()
	if b.size == len(b.ring) {
		b.droppedCapacity.Add(1)
		return
	}
	if b.nextSequence == math.MaxUint64 {
		b.droppedExhausted.Add(1)
		return
	}
	b.nextSequence++
	b.ring[(b.head+b.size)%len(b.ring)] = dnsBufferEntry{Sequence: b.nextSequence, Observation: observation, jsonBound: bound}
	b.size++
	b.retained.Store(int32(b.size))
}

// dnsEntryJSONBound validates the observation and returns its conservative wire bound.
func dnsEntryJSONBound(o resolver.DNSObservation) int {
	if !resolver.ValidDNSObservationSource(o.DNSObservationSource) {
		return 0
	}
	if o.SchemaVersion != resolver.DNSObservationSchemaVersion || o.OperationID == "" || len(o.OperationID) > 64 || len(o.ParentOperationID) > 64 || len(o.Addresses) > 16 {
		return 0
	}
	if o.Stage != "started" && o.Stage != "completed" {
		return 0
	}
	switch o.Phase {
	case "dns_exchange", "dns_upstream", "pre_match_mapping", "pre_match_resolve", "pre_match_sniff", "dns_recovery":
	default:
		return 0
	}
	if len(o.Host) > 253 || len(o.OriginalIP) > 64 || len(o.DestinationIP) > 64 || len(o.CorrelationKey) > 64 {
		return 0
	}
	for _, value := range []string{o.HostSource, o.HostConfidence, o.Phase, o.Stage, o.ResolverKind, o.CacheState, o.Outcome, o.FailureKind, o.ContextState, o.Transport} {
		if len(value) > 64 {
			return 0
		}
	}
	total := 0
	for _, value := range dnsObservationStrings(o) {
		if len(value) > 253 {
			return 0
		}
		total += len(value)
	}
	if total > 8*1024 {
		return 0
	}
	// Every input byte expands to at most six JSON bytes. Fixed keys and
	// numbers are covered by the base bound.
	return 4096 + 6*(total)
}

func dnsObservationStrings(o resolver.DNSObservation) []string {
	values := []string{o.OperationID, o.ParentOperationID, o.CorrelationKind, o.CorrelationKey, o.Stage, o.Phase, o.Host, o.HostSource, o.HostConfidence, o.OriginalIP, o.DestinationIP, o.Transport, o.ResolverKind, o.CacheState, o.Outcome, o.FailureKind, o.ContextState, o.CaptureID, o.OwnerEpoch, o.ArtifactSHA256, o.NetworkContextID, o.DNSContextID, o.RecoveryID, o.RecoveryTriggerOperationID, o.RecoveryCandidateID}
	return append(values, o.Addresses...)
}

func (b *dnsObservationBuffer) statusLocked() dnsBufferStatus {
	dropped := dnsLoss{Capacity: b.droppedCapacity.Load(), Contended: b.droppedContended.Load(), Invalid: b.droppedInvalid.Load(), SequenceExhausted: b.droppedExhausted.Load()}
	// Producers increment offered first. Read it last so a concurrent TryLock
	// rejection cannot make this snapshot report more drops than offers.
	return dnsBufferStatus{BufferEpoch: b.epoch, Capacity: len(b.ring), MaxBatchBytes: dnsBatchByteLimit, Retained: b.size, AcknowledgedThrough: b.acknowledgedThrough, LastSequence: b.nextSequence, Offered: b.offered.Load(), Dropped: dropped, PendingBatch: b.pending != nil, EvidenceKind: "native_dns_and_pre_match_facts_only"}
}

func cloneDNSBatch(batch dnsBatch) dnsBatch {
	batch.Entries = append([]dnsBufferEntry{}, batch.Entries...)
	for index := range batch.Entries {
		batch.Entries[index].Observation.Addresses = append([]string(nil), batch.Entries[index].Observation.Addresses...)
	}
	return batch
}

func (b *dnsObservationBuffer) read(limit int) (dnsBatch, error) {
	if limit < 1 || limit > dnsBatchLimit {
		return dnsBatch{}, errors.New("DNS batch limit must be 1..128")
	}
	b.mu.Lock()
	batch := b.freezeBatchLocked(limit)
	b.mu.Unlock()
	return cloneDNSBatch(batch), nil
}

// The pending batch owns its entry slice. Ring entries and their address
// slices are immutable after publication, even when ACK reuses a ring slot.
func (b *dnsObservationBuffer) freezeBatchLocked(limit int) dnsBatch {
	if b.pending != nil {
		return *b.pending
	}
	batch := dnsBatch{BufferEpoch: b.epoch, Entries: []dnsBufferEntry{}, Status: b.statusLocked()}
	if b.size == 0 {
		return batch
	}
	count := min(b.size, limit)
	encodedBound := 4096 // envelope, cursor, counters and token
	for index := 0; index < count; index++ {
		entry := b.ring[(b.head+index)%len(b.ring)]
		if encodedBound+entry.jsonBound > dnsBatchByteLimit {
			break
		}
		encodedBound += entry.jsonBound
		if index == 0 {
			batch.Entries = make([]dnsBufferEntry, 0, min(count, dnsBatchByteLimit/4096))
		}
		batch.Entries = append(batch.Entries, entry)
	}
	batch.FirstSequence = batch.Entries[0].Sequence
	batch.LastSequence = batch.Entries[len(batch.Entries)-1].Sequence
	batch.BatchToken = b.epoch + ":" + strconv.FormatUint(batch.FirstSequence, 10) + ":" + strconv.FormatUint(batch.LastSequence, 10)
	batch.Status.PendingBatch = true
	b.pending = &batch
	return batch
}

func (b *dnsObservationBuffer) ack(ack dnsAcknowledgement) (dnsAckResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ack.BufferEpoch != b.epoch || ack.BatchToken == "" || ack.LastSequence == 0 {
		return dnsAckResult{}, errors.New("DNS acknowledgement owner invalid")
	}
	if b.lastAck != nil && *b.lastAck == ack {
		return dnsAckResult{BufferEpoch: b.epoch, AcknowledgedThrough: ack.LastSequence, Replayed: true}, nil
	}
	if b.pending == nil || b.pending.BatchToken != ack.BatchToken || b.pending.LastSequence != ack.LastSequence {
		return dnsAckResult{}, errors.New("DNS acknowledgement does not match pending batch")
	}
	count := len(b.pending.Entries)
	if count > b.size || b.ring[b.head].Sequence != b.pending.FirstSequence {
		return dnsAckResult{}, errors.New("DNS retained batch invariant failed")
	}
	for index := 0; index < count; index++ {
		b.ring[(b.head+index)%len(b.ring)] = dnsBufferEntry{}
	}
	b.head = (b.head + count) % len(b.ring)
	b.size -= count
	b.retained.Store(int32(b.size))
	b.acknowledgedThrough = ack.LastSequence
	b.pending = nil
	copyAck := ack
	b.lastAck = &copyAck
	return dnsAckResult{BufferEpoch: b.epoch, AcknowledgedThrough: ack.LastSequence}, nil
}

// HasPendingDNSObservations is a non-blocking hint for the monitor's wake.
// A regular safety sweep also reads loss counters and refreshes capture.
func HasPendingDNSObservations() bool {
	return dnsObservations != nil && dnsObservations.retained.Load() != 0
}

// ReadDNSObservationsJSON peeks one immutable batch. A failed Host/Core
// delivery must retry this read and MUST NOT ack; reading never consumes facts.
func ReadDNSObservationsJSON(limit int32) (string, error) {
	if dnsObservationInitializationError != nil {
		return "", dnsObservationInitializationError
	}
	batch, err := dnsObservations.read(int(limit))
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(batch)
	return string(payload), err
}

// AckDNSObservationsJSON removes only the exact previously read batch.
// The immediately previous exact ack is idempotent even after another read.
func AckDNSObservationsJSON(encoded string) (string, error) {
	if dnsObservationInitializationError != nil {
		return "", dnsObservationInitializationError
	}
	if len(encoded) > 1024 {
		return "", errors.New("DNS acknowledgement too large")
	}
	var ack dnsAcknowledgement
	decoder := json.NewDecoder(strings.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&ack); err != nil {
		return "", errors.New("DNS acknowledgement invalid")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return "", errors.New("DNS acknowledgement has trailing input")
	}
	result, err := dnsObservations.ack(ack)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(result)
	return string(payload), err
}

// DNSObservationStatusJSON exposes current loss counters even while an
// unacknowledged batch remains byte-for-byte stable for retry.
func DNSObservationStatusJSON() (string, error) {
	if dnsObservationInitializationError != nil {
		return "", dnsObservationInitializationError
	}
	dnsObservations.mu.Lock()
	status := dnsObservations.statusLocked()
	dnsObservations.mu.Unlock()
	payload, err := json.Marshal(status)
	return string(payload), err
}
