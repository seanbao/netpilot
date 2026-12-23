package mihomo

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

const routeAttemptBufferCapacity = 512
const routeAttemptBatchLimit = 128
const routeAttemptBatchByteLimit = 256 * 1024

type routeAttemptBufferEntry struct {
	Sequence    uint64                         `json:"sequence"`
	Observation tunnel.RouteAttemptObservation `json:"observation"`
	witness     *tunnel.RouteAttemptObservationWitness
	owner       *routeAuthorityOwner
	dns         *dnsCaptureState
	jsonBound   int
}

type routeAttemptLoss struct {
	Capacity          uint64 `json:"capacity"`
	Contended         uint64 `json:"contended"`
	Invalid           uint64 `json:"invalid"`
	SequenceExhausted uint64 `json:"sequence_exhausted"`
}

type routeAttemptBufferStatus struct {
	BufferEpoch         string           `json:"buffer_epoch"`
	Capacity            int              `json:"capacity"`
	MaxBatchBytes       int              `json:"max_batch_bytes"`
	Retained            int              `json:"retained"`
	AcknowledgedThrough uint64           `json:"acknowledged_through"`
	LastSequence        uint64           `json:"last_sequence"`
	Offered             uint64           `json:"offered"`
	Dropped             routeAttemptLoss `json:"dropped"`
	PendingBatch        bool             `json:"pending_batch"`
	EvidenceKind        string           `json:"evidence_kind"`
}

type routeAttemptBatch struct {
	BufferEpoch   string                    `json:"buffer_epoch"`
	BatchToken    string                    `json:"batch_token,omitempty"`
	FirstSequence uint64                    `json:"first_sequence"`
	LastSequence  uint64                    `json:"last_sequence"`
	Entries       []routeAttemptBufferEntry `json:"entries"`
	Status        routeAttemptBufferStatus  `json:"status"`
}

type routeAttemptAcknowledgement struct {
	BufferEpoch  string `json:"buffer_epoch"`
	BatchToken   string `json:"batch_token"`
	LastSequence uint64 `json:"last_sequence"`
}

type routeAttemptAckResult struct {
	BufferEpoch         string `json:"buffer_epoch"`
	AcknowledgedThrough uint64 `json:"acknowledged_through"`
	Replayed            bool   `json:"replayed"`
}

type routeAttemptObservationBuffer struct {
	mu                                sync.Mutex
	witnessMu                         sync.Mutex
	epoch                             string
	ring                              []routeAttemptBufferEntry
	head, size                        int
	nextSequence, acknowledgedThrough uint64
	pending                           atomic.Pointer[routeAttemptBatch] // Immutable until exact ACK; readers never take the producer lock.
	pendingWitnessEntries             []routeAttemptBufferEntry
	lastAck                           *routeAttemptAcknowledgement
	retained                          atomic.Int32
	offered                           atomic.Uint64
	droppedCapacity                   atomic.Uint64
	droppedContended                  atomic.Uint64
	droppedInvalid                    atomic.Uint64
	droppedExhausted                  atomic.Uint64
}

func newRouteAttemptObservationBuffer(capacity int) (*routeAttemptObservationBuffer, error) {
	if capacity < 1 || capacity > routeAttemptBufferCapacity {
		return nil, errors.New("route attempt buffer capacity invalid")
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return nil, errors.New("route attempt buffer identity unavailable")
	}
	return &routeAttemptObservationBuffer{epoch: hex.EncodeToString(entropy[:]), ring: make([]routeAttemptBufferEntry, capacity)}, nil
}

var routeAttemptObservations, routeAttemptObservationInitializationError = newRouteAttemptObservationBuffer(routeAttemptBufferCapacity)

func init() {
	if routeAttemptObservationInitializationError == nil {
		routeAttemptObservationInitializationError = tunnel.SetRouteAttemptWitnessObserver(routeAttemptObservations.offerWitness)
	}
}

// offer is the synchronous native hook: bounded copying, no I/O, no goroutine,
// and no waiting for a reader/ack lock. Lost telemetry is counted separately;
// it never fabricates a dial failure and never overwrites an unacknowledged item.
func (b *routeAttemptObservationBuffer) offer(observation tunnel.RouteAttemptObservation) {
	b.offerEntry(observation, nil, nil, nil)
}

func (b *routeAttemptObservationBuffer) offerWitness(w *tunnel.RouteAttemptObservationWitness) {
	if w == nil {
		return
	}
	var owner *routeAuthorityOwner
	var dns *dnsCaptureState
	// The original tuple is immutable. Look up that exact occurrence, never
	// the current owner. The consumer validates live ownership independently.
	if ref := w.SourceFacts().MatchReference; ref != "" && nativeTargetMatchRetention.mu.TryRLock() {
		observed := nativeTargetMatchRetention.byReference[ref]
		nativeTargetMatchRetention.mu.RUnlock()
		if observed != nil && w.MatchesObservedContext(observed.native) {
			owner, dns = observed.owner, observed.dns
		}
	}
	b.offerEntry(w.Facts(), w, owner, dns)
}

func (b *routeAttemptObservationBuffer) offerEntry(observation tunnel.RouteAttemptObservation, w *tunnel.RouteAttemptObservationWitness, owner *routeAuthorityOwner, dns *dnsCaptureState) {
	b.offered.Add(1)
	bound := routeAttemptEntryJSONBound(observation)
	if bound == 0 {
		b.droppedInvalid.Add(1)
		return
	}
	observation.AdapterChain = append([]string(nil), observation.AdapterChain...)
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
	b.ring[(b.head+b.size)%len(b.ring)] = routeAttemptBufferEntry{Sequence: b.nextSequence, Observation: observation, witness: w, owner: owner, dns: dns, jsonBound: bound}
	b.size++
	b.retained.Store(int32(b.size))
}

// Batch custody resolves only the existing exact pending ring entries. There
// is no second queue, JSON attestation, execution actor or permission here.
type RouteAttemptObservationBatchWitness struct {
	self    *RouteAttemptObservationBatchWitness
	buffer  *routeAttemptObservationBuffer
	pending *routeAttemptBatch
	facts   routeAttemptBatch
}

type RouteAttemptObservationOwnerFacts struct {
	Sequence                                 uint64
	OwnerEpoch, ArtifactSHA256, RuntimeToken string
}

type RouteAttemptObservationRowSourceFacts struct {
	Sequence                                              uint64
	OwnerEpoch, ArtifactSHA256, RuntimeToken              string
	NetworkContextID, DNSContextID, DNSCaptureID          string
	AndroidNetworkGeneration, NetworkGeneration, DNSEpoch uint64
	Match                                                 tunnel.RouteAttemptObservationSourceFacts
}

// Every row keeps its own original source, even in a mixed-source batch. These
// detached values describe private custody; they do not reconstruct it.
func (w *RouteAttemptObservationBatchWitness) SourceFacts() []RouteAttemptObservationRowSourceFacts {
	if !w.Authentic() {
		return nil
	}
	facts := make([]RouteAttemptObservationRowSourceFacts, len(w.facts.Entries))
	for i, row := range w.facts.Entries {
		facts[i] = row.sourceFacts()
	}
	return facts
}

func (w *RouteAttemptObservationBatchWitness) OwnerFacts() []RouteAttemptObservationOwnerFacts {
	if !w.Authentic() {
		return nil
	}
	facts := make([]RouteAttemptObservationOwnerFacts, len(w.facts.Entries))
	for i, row := range w.facts.Entries {
		facts[i] = RouteAttemptObservationOwnerFacts{Sequence: row.Sequence, OwnerEpoch: row.owner.OwnerEpoch, ArtifactSHA256: row.owner.ArtifactSHA256, RuntimeToken: row.owner.RuntimeToken}
	}
	return facts
}

func (*RouteAttemptObservationBatchWitness) MarshalJSON() ([]byte, error) {
	return nil, errors.New("ordinary observation witness is not serializable")
}
func (*RouteAttemptObservationBatchWitness) UnmarshalJSON([]byte) error {
	return errors.New("ordinary observation witness is not serializable")
}
func (w *RouteAttemptObservationBatchWitness) Facts() routeAttemptBatch {
	if w == nil || w.self != w {
		return routeAttemptBatch{}
	}
	return cloneRouteAttemptBatch(w.facts)
}
func (w *RouteAttemptObservationBatchWitness) Rows() []*tunnel.RouteAttemptObservationWitness {
	if w == nil || w.self != w {
		return nil
	}
	rows := make([]*tunnel.RouteAttemptObservationWitness, len(w.facts.Entries))
	for i, row := range w.facts.Entries {
		rows[i] = row.witness
	}
	return rows
}
func (w *RouteAttemptObservationBatchWitness) Authentic() bool {
	if w == nil || w.self != w || w.buffer == nil || w.pending == nil || len(w.facts.Entries) == 0 {
		return false
	}
	for _, row := range w.facts.Entries {
		if row.witness == nil || row.owner == nil || row.dns == nil || !row.witness.Authentic() {
			return false
		}
	}
	return true
}
func checkObservationOwner(owner *routeAuthorityOwner, dns *dnsCaptureState) error {
	if owner == nil || dns == nil || currentRouteAuthorityOwner.Load() != owner {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	if !operations.TryRLock() {
		return appservice.ErrRuntimeOrdinaryObservationBusy
	}
	defer operations.RUnlock()
	return checkObservationOwnerLocked(owner, dns)
}

// Both callers hold the shared lifecycle lock. Keep the packet callback
// non-blocking, including during a state transition.
func checkObservationOwnerLocked(owner *routeAuthorityOwner, dns *dnsCaptureState) error {
	if owner == nil || dns == nil || currentRouteAuthorityOwner.Load() != owner || dnsCapture != dns || dns.revoked.Load() || owner.ArtifactSHA256 != dnsLoadedArtifactSHA256 || owner.RuntimeToken != dnsRuntimeToken {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	if !state.mu.TryRLock() {
		return appservice.ErrRuntimeOrdinaryObservationBusy
	}
	defer state.mu.RUnlock()
	if !state.initialized || !state.configLoaded || state.tun != owner.tun {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	return nil
}
func (w *RouteAttemptObservationBatchWitness) pendingCurrent() bool {
	return w != nil && w.self == w && w.buffer != nil && w.pending != nil && w.pending.BufferEpoch == w.facts.BufferEpoch &&
		w.buffer.epoch == w.facts.BufferEpoch && w.buffer.pending.Load() == w.pending
}

func (w *RouteAttemptObservationBatchWitness) NativeCurrent() bool {
	if !w.pendingCurrent() || len(w.facts.Entries) == 0 {
		return false
	}
	for _, row := range w.facts.Entries {
		if !row.witness.NativeCurrent() || checkObservationOwner(row.owner, row.dns) != nil {
			return false
		}
	}
	return w.pendingCurrent()
}

// The existing pending batch can legitimately mix producers and retired
// sources. One unknown row must not lend custody to another row or prevent an
// independently retained current original row from being inspected.
func (w *RouteAttemptObservationBatchWitness) rowNativeCurrent(index int) bool {
	return w.checkRowNativeCurrent(index) == nil
}

func (w *RouteAttemptObservationBatchWitness) checkRowNativeCurrent(index int) error {
	if !w.pendingCurrent() || index < 0 || index >= len(w.facts.Entries) {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	row := &w.facts.Entries[index]
	if !row.witness.NativeCurrent() {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	if err := checkObservationOwner(row.owner, row.dns); err != nil {
		return err
	}
	if !w.pendingCurrent() {
		return appservice.ErrRuntimeOrdinaryTargetObservation
	}
	return nil
}

func (w *RouteAttemptObservationBatchWitness) rowSourceFacts(index int) (RouteAttemptObservationRowSourceFacts, bool) {
	if !w.rowNativeCurrent(index) {
		return RouteAttemptObservationRowSourceFacts{}, false
	}
	return w.facts.Entries[index].sourceFacts(), true
}

func (row *routeAttemptBufferEntry) sourceFacts() RouteAttemptObservationRowSourceFacts {
	s := row.dns.source
	return RouteAttemptObservationRowSourceFacts{Sequence: row.Sequence, OwnerEpoch: row.owner.OwnerEpoch, ArtifactSHA256: row.owner.ArtifactSHA256, RuntimeToken: row.owner.RuntimeToken,
		NetworkContextID: s.NetworkContextID, DNSContextID: s.DNSContextID, DNSCaptureID: s.CaptureID, AndroidNetworkGeneration: s.AndroidNetworkGeneration,
		NetworkGeneration: s.NetworkGeneration, DNSEpoch: s.DNSEpoch, Match: row.witness.SourceFacts()}
}
func (b *routeAttemptObservationBuffer) readWitness(limit int) (*RouteAttemptObservationBatchWitness, error) {
	if limit < 1 || limit > routeAttemptBatchLimit {
		return nil, errors.New("route attempt batch limit must be 1..128")
	}
	// Serialize custody enrichment independently of producers and ACK.
	b.witnessMu.Lock()
	defer b.witnessMu.Unlock()
	b.mu.Lock()
	facts := b.freezeBatchLocked(limit)
	pending := b.pending.Load()
	if b.pendingWitnessEntries != nil {
		facts.Entries = b.pendingWitnessEntries
	}
	b.mu.Unlock()
	if len(facts.Entries) == 0 {
		return nil, nil
	}
	entries, err := resolvePendingOriginalSources(facts.Entries)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	if b.pending.Load() != pending {
		b.mu.Unlock()
		return nil, errors.New("ordinary observation pending batch changed")
	}
	if entries != nil {
		b.pendingWitnessEntries = entries
		facts.Entries = entries
	}
	b.mu.Unlock()
	w := &RouteAttemptObservationBatchWitness{buffer: b, pending: pending, facts: facts}
	w.self = w
	return w, nil
}

// The synchronous producer never waits for the match index. If that lookup
// was busy, the consumer can still retain the exact original native match.
// This fills private custody once in the existing pending batch; it does not
// change public rows, sequence, token, time or any already captured source.
func resolvePendingOriginalSources(entries []routeAttemptBufferEntry) ([]routeAttemptBufferEntry, error) {
	type missingSource struct {
		index int
		ref   string
		match *nativeObservedTargetMatch
	}
	var missing []missingSource
	now := time.Now().UnixMilli()
	for i, row := range entries {
		if row.owner != nil || row.dns != nil || row.witness == nil || !row.witness.Authentic() {
			continue
		}
		source := row.witness.SourceFacts()
		// Expired or definitely retired occurrences must reach the normal
		// rejection path even while the current control lock remains busy.
		if now >= source.ValidUntilUnixMS || ordinaryObservationSourceReplaced(source.Authority) {
			continue
		}
		missing = append(missing, missingSource{index: i, ref: source.MatchReference})
	}
	if len(missing) == 0 {
		return nil, nil
	}
	if !nativeTargetMatchRetention.mu.TryRLock() {
		return nil, appservice.ErrRuntimeOrdinaryObservationBusy
	}
	for i := range missing {
		missing[i].match = nativeTargetMatchRetention.byReference[missing[i].ref]
	}
	nativeTargetMatchRetention.mu.RUnlock()
	var enriched []routeAttemptBufferEntry
	for _, item := range missing {
		i, original := item.index, item.match
		row := entries[i]
		if original != nil && row.witness.MatchesObservedContext(original.native) {
			if enriched == nil {
				enriched = slices.Clone(entries)
			}
			enriched[i].owner, enriched[i].dns = original.owner, original.dns
		}
	}
	return enriched, nil
}

func ReadRouteAttemptObservationWitness(limit int32) (*RouteAttemptObservationBatchWitness, error) {
	if routeAttemptObservationInitializationError != nil {
		return nil, routeAttemptObservationInitializationError
	}
	return routeAttemptObservations.readWitness(int(limit))
}

// routeAttemptEntryJSONBound validates the observation and returns its conservative wire bound.
func routeAttemptEntryJSONBound(o tunnel.RouteAttemptObservation) int {
	if o.SchemaVersion != tunnel.RouteAttemptObservationSchemaVersion || o.AttemptID == "" || len(o.AttemptID) > 64 || len(o.AdapterChain) > 8 {
		return 0
	}
	if len(o.OwnerEpoch) > 64 || len(o.HostSource) > 64 || len(o.HostConfidence) > 64 || len(o.OriginalIP) > 64 {
		return 0
	}
	if o.Stage != "started" && o.Stage != "completed" && o.Stage != "settled" && o.Stage != "cancel_requested" {
		return 0
	}
	values := []string{o.OwnerEpoch, o.Host, o.HostSource, o.HostConfidence, o.OriginalIP, o.DestinationIP, o.Transport, o.InboundType, o.ResolutionKind, o.ResolutionMode, o.RuleFingerprint, o.OriginalAdapter, o.PlanIdentity, o.TargetScopeIdentity, o.CandidateAdapter, o.ActualAdapter, o.DialOutcome, o.FailureKind, o.ContextState, o.Disposition, o.CancellationReason, o.CloseFailureKind}
	values = append(values, o.AdapterChain...)
	values = append(values, o.CatalogIdentitySHA256, o.TemplateIdentitySHA256, o.RuleSpace, o.RuleRevision, o.ProxyRevision)
	values = append(values, o.RouteSelectionKind, o.PersistentRecordID, o.PersistentExecutionIdentitySHA256, o.TemporaryRecordID, o.TemporaryExecutionIdentitySHA256)
	total := 0
	for _, value := range values {
		if len(value) > 512 {
			return 0
		}
		total += len(value)
	}
	if total > 8*1024 {
		return 0
	}
	// Every input byte expands to at most six JSON bytes. Fixed keys and
	// numbers are covered by the base bound.
	return 4096 + 6*(total+len(o.AttemptID)+len(o.Stage))
}

func (b *routeAttemptObservationBuffer) statusLocked() routeAttemptBufferStatus {
	dropped := routeAttemptLoss{Capacity: b.droppedCapacity.Load(), Contended: b.droppedContended.Load(), Invalid: b.droppedInvalid.Load(), SequenceExhausted: b.droppedExhausted.Load()}
	// Producers increment offered first. Read it last so a concurrent TryLock
	// rejection cannot make this snapshot report more drops than offers.
	return routeAttemptBufferStatus{BufferEpoch: b.epoch, Capacity: len(b.ring), MaxBatchBytes: routeAttemptBatchByteLimit, Retained: b.size, AcknowledgedThrough: b.acknowledgedThrough, LastSequence: b.nextSequence, Offered: b.offered.Load(), Dropped: dropped, PendingBatch: b.pending.Load() != nil, EvidenceKind: "adapter_transport_facts_only"}
}

func cloneRouteAttemptBatch(batch routeAttemptBatch) routeAttemptBatch {
	batch.Entries = append([]routeAttemptBufferEntry{}, batch.Entries...)
	for index := range batch.Entries {
		batch.Entries[index].Observation.AdapterChain = append([]string(nil), batch.Entries[index].Observation.AdapterChain...)
	}
	return batch
}

func (b *routeAttemptObservationBuffer) read(limit int) (routeAttemptBatch, error) {
	if limit < 1 || limit > routeAttemptBatchLimit {
		return routeAttemptBatch{}, errors.New("route attempt batch limit must be 1..128")
	}
	b.mu.Lock()
	batch := b.freezeBatchLocked(limit)
	if b.pendingWitnessEntries != nil {
		// Preserve the private custody returned by in-process readers without
		// mutating the frozen batch or any older witness.
		batch.Entries = b.pendingWitnessEntries
	}
	b.mu.Unlock()
	return cloneRouteAttemptBatch(batch), nil
}

func (b *routeAttemptObservationBuffer) freezeBatchLocked(limit int) routeAttemptBatch {
	if pending := b.pending.Load(); pending != nil {
		return *pending
	}
	batch := routeAttemptBatch{BufferEpoch: b.epoch, Entries: []routeAttemptBufferEntry{}, Status: b.statusLocked()}
	if b.size == 0 {
		return batch
	}
	count := min(b.size, limit)
	encodedBound := 4096 // envelope, cursor, counters and token
	for index := 0; index < count; index++ {
		entry := b.ring[(b.head+index)%len(b.ring)]
		if encodedBound+entry.jsonBound > routeAttemptBatchByteLimit {
			break
		}
		encodedBound += entry.jsonBound
		if index == 0 {
			batch.Entries = make([]routeAttemptBufferEntry, 0, min(count, routeAttemptBatchByteLimit/4096))
		}
		batch.Entries = append(batch.Entries, entry)
	}
	batch.FirstSequence = batch.Entries[0].Sequence
	batch.LastSequence = batch.Entries[len(batch.Entries)-1].Sequence
	batch.BatchToken = b.epoch + ":" + strconv.FormatUint(batch.FirstSequence, 10) + ":" + strconv.FormatUint(batch.LastSequence, 10)
	batch.Status.PendingBatch = true
	b.pending.Store(&batch)
	return batch
}

func (b *routeAttemptObservationBuffer) ack(ack routeAttemptAcknowledgement) (routeAttemptAckResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ack.BufferEpoch != b.epoch || ack.BatchToken == "" || ack.LastSequence == 0 {
		return routeAttemptAckResult{}, errors.New("route attempt acknowledgement owner invalid")
	}
	if b.lastAck != nil && *b.lastAck == ack {
		return routeAttemptAckResult{BufferEpoch: b.epoch, AcknowledgedThrough: ack.LastSequence, Replayed: true}, nil
	}
	pending := b.pending.Load()
	if pending == nil || pending.BatchToken != ack.BatchToken || pending.LastSequence != ack.LastSequence {
		return routeAttemptAckResult{}, errors.New("route attempt acknowledgement does not match pending batch")
	}
	count := len(pending.Entries)
	if count > b.size || b.ring[b.head].Sequence != pending.FirstSequence {
		return routeAttemptAckResult{}, errors.New("route attempt retained batch invariant failed")
	}
	for index := 0; index < count; index++ {
		b.ring[(b.head+index)%len(b.ring)] = routeAttemptBufferEntry{}
	}
	b.head = (b.head + count) % len(b.ring)
	b.size -= count
	b.retained.Store(int32(b.size))
	b.acknowledgedThrough = ack.LastSequence
	b.pending.Store(nil)
	b.pendingWitnessEntries = nil
	copyAck := ack
	b.lastAck = &copyAck
	return routeAttemptAckResult{BufferEpoch: b.epoch, AcknowledgedThrough: ack.LastSequence}, nil
}

// HasPendingRouteAttemptObservations also sees failed dials with no live tracker.
func HasPendingRouteAttemptObservations() bool {
	return routeAttemptObservations != nil && routeAttemptObservations.retained.Load() != 0
}

// ReadRouteAttemptObservationsJSON peeks one immutable batch. A failed Host/Core
// delivery must retry this read and MUST NOT ack; reading never consumes facts.
func ReadRouteAttemptObservationsJSON(limit int32) (string, error) {
	if routeAttemptObservationInitializationError != nil {
		return "", routeAttemptObservationInitializationError
	}
	batch, err := routeAttemptObservations.read(int(limit))
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(batch)
	return string(payload), err
}

// AckRouteAttemptObservationsJSON removes only the exact previously read batch.
// The immediately previous exact ack is idempotent even after another read.
func AckRouteAttemptObservationsJSON(encoded string) (string, error) {
	if routeAttemptObservationInitializationError != nil {
		return "", routeAttemptObservationInitializationError
	}
	if len(encoded) > 1024 {
		return "", errors.New("route attempt acknowledgement too large")
	}
	var ack routeAttemptAcknowledgement
	decoder := json.NewDecoder(strings.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&ack); err != nil {
		return "", errors.New("route attempt acknowledgement invalid")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return "", errors.New("route attempt acknowledgement has trailing input")
	}
	result, err := routeAttemptObservations.ack(ack)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(result)
	return string(payload), err
}

// RouteAttemptObservationStatusJSON exposes current loss counters even while an
// unacknowledged batch remains byte-for-byte stable for retry.
func RouteAttemptObservationStatusJSON() (string, error) {
	if routeAttemptObservationInitializationError != nil {
		return "", routeAttemptObservationInitializationError
	}
	routeAttemptObservations.mu.Lock()
	status := routeAttemptObservations.statusLocked()
	routeAttemptObservations.mu.Unlock()
	payload, err := json.Marshal(status)
	return string(payload), err
}
