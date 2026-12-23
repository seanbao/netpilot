package routing

import (
	"cmp"
	"math"
	"slices"
	"sort"
)

// NewTargetEvidenceSnapshot starts an explicitly fenced learning scope. The
// owner must monotonically advance scopeEpoch on reset/disable/context change;
// starting a new process is not permission to reuse an old epoch.
func NewTargetEvidenceSnapshot(scope TargetEvidenceScope, scopeEpoch uint64, paths []BoundPathRef,
	limits TargetEvidenceLimits, nowUnixMS int64) (TargetEvidenceSnapshot, error) {
	snapshot := TargetEvidenceSnapshot{
		SchemaVersion: TargetEvidenceSchemaVersion, Scope: scope, ScopeEpoch: scopeEpoch,
		ObservedAtUnixMS: nowUnixMS, Limits: limits, Paths: slices.Clone(paths),
		Leases: []TargetEvidenceLease{}, Records: []TargetEvidenceRecord{},
	}
	if err := ValidateTargetEvidenceSnapshot(snapshot, scope, scopeEpoch, nowUnixMS); err != nil {
		return TargetEvidenceSnapshot{}, err
	}
	return snapshot, nil
}

// AcquireTargetEvidenceLease runs on the Core update path, before publishing a
// target plan. A capacity eviction removes all facts AND the lease for that
// target; re-admission cannot accept receipts from its previous incarnation.
func AcquireTargetEvidenceLease(previous TargetEvidenceSnapshot, target TargetIdentity,
	nowUnixMS int64) (TargetEvidenceSnapshot, TargetEvidenceLease, error) {
	if err := ValidateTargetEvidenceSnapshot(previous, previous.Scope, previous.ScopeEpoch, nowUnixMS); err != nil {
		return TargetEvidenceSnapshot{}, TargetEvidenceLease{}, err
	}
	return acquireValidatedTargetLease(previous, target, nowUnixMS)
}

// The caller validated the entire predecessor at nowUnixMS. The returned
// snapshot is detached and may be reduced in place by the same operation.
func acquireValidatedTargetLease(previous TargetEvidenceSnapshot, target TargetIdentity, nowUnixMS int64) (TargetEvidenceSnapshot, TargetEvidenceLease, error) {
	if err := ValidateTargetIdentity(target); err != nil {
		return TargetEvidenceSnapshot{}, TargetEvidenceLease{}, err
	}
	result := cloneTargetEvidenceSnapshot(previous)
	result.ObservedAtUnixMS = nowUnixMS
	for i := range result.Leases {
		if result.Leases[i].Target == target {
			result.Leases[i].LastUsedUnixMS = nowUnixMS
			return result, result.Leases[i], nil
		}
	}
	if result.NextTargetEpoch == math.MaxUint64 {
		return TargetEvidenceSnapshot{}, TargetEvidenceLease{}, ErrTargetEvidenceFence
	}
	if len(result.Leases) >= int(result.Limits.MaxEntries) {
		evictLeastRecentlyUsedTarget(&result, TargetIdentity{})
	}
	result.NextTargetEpoch++
	lease := TargetEvidenceLease{Target: target, Epoch: result.NextTargetEpoch, IssuedAtUnixMS: nowUnixMS, LastUsedUnixMS: nowUnixMS}
	result.Leases = append(result.Leases, lease)
	return result, lease, nil
}

// ClearTargetEvidence retains a target-specific tombstone. Other targets'
// epochs, facts and in-flight receipts are unchanged. An absent target is an
// idempotent no-op and returns a zero-epoch lease: its receipts are already
// rejected, and clearing it must not evict somebody else's valid lease.
func ClearTargetEvidence(previous TargetEvidenceSnapshot, target TargetIdentity,
	nowUnixMS int64) (TargetEvidenceSnapshot, TargetEvidenceLease, error) {
	if err := ValidateTargetEvidenceSnapshot(previous, previous.Scope, previous.ScopeEpoch, nowUnixMS); err != nil {
		return TargetEvidenceSnapshot{}, TargetEvidenceLease{}, err
	}
	if err := ValidateTargetIdentity(target); err != nil {
		return TargetEvidenceSnapshot{}, TargetEvidenceLease{}, err
	}
	result := cloneTargetEvidenceSnapshot(previous)
	result.ObservedAtUnixMS = nowUnixMS
	i := slices.IndexFunc(result.Leases, func(l TargetEvidenceLease) bool { return l.Target == target })
	if i < 0 {
		return result, TargetEvidenceLease{Target: target}, nil
	}
	if result.NextTargetEpoch == math.MaxUint64 {
		return TargetEvidenceSnapshot{}, TargetEvidenceLease{}, ErrTargetEvidenceFence
	}
	result.NextTargetEpoch++
	lease := TargetEvidenceLease{Target: target, Epoch: result.NextTargetEpoch, IssuedAtUnixMS: nowUnixMS, LastUsedUnixMS: nowUnixMS}
	result.Leases[i] = lease
	result.Records = slices.DeleteFunc(result.Records, func(record TargetEvidenceRecord) bool { return record.Key.Target == target })
	return result, lease, nil
}

// ReduceTargetEvidence is deterministic, has no IO and never writes PathHealth.
// It may be used after deserialization to validate/recompute persisted facts;
// stored summaries are never treated as authority. The owner serializes writes
// or CASes this value; this function does not own a global mutable cache.
func ReduceTargetEvidence(input ReduceTargetEvidenceInput) (TargetEvidenceSnapshot, error) {
	return reduceTargetEvidenceThrough(input, input.NowUnixMS)
}

// ProjectTargetEvidence returns a detached read for a new connection. Only
// evidence valid through setup can own the decision. Validate and compute
// ages at the real clock, so a future observation cannot become current.
// This projection never writes an expiry, lease or watermark to the store.
func ProjectTargetEvidence(snapshot TargetEvidenceSnapshot, now, through int64) (TargetEvidenceSnapshot, error) {
	if through < now {
		return TargetEvidenceSnapshot{}, ErrTargetEvidenceFence
	}
	return reduceTargetEvidenceThrough(ReduceTargetEvidenceInput{Previous: snapshot, Scope: snapshot.Scope, ScopeEpoch: snapshot.ScopeEpoch, NowUnixMS: now}, through)
}

func reduceTargetEvidenceThrough(input ReduceTargetEvidenceInput, through int64) (TargetEvidenceSnapshot, error) {
	if len(input.Events) > MaxTargetEvidenceBatch {
		return TargetEvidenceSnapshot{}, ErrTargetEvidenceCapacity
	}
	if err := ValidateTargetEvidenceSnapshot(input.Previous, input.Scope, input.ScopeEpoch, input.NowUnixMS); err != nil {
		return TargetEvidenceSnapshot{}, err
	}
	input.Previous = cloneTargetEvidenceSnapshot(input.Previous)
	if len(input.Events) > 1 {
		input.Events = slices.Clone(input.Events)
	}
	return reduceOwnedTargetEvidence(input, false, through)
}

// Both public intake paths validate their predecessor exactly once. This
// private reducer owns the resulting detached snapshot and any mutable batch.
// Verify any change to raw history independently before returning it.
func reduceOwnedTargetEvidence(input ReduceTargetEvidenceInput, allowColdAdmission bool, through int64) (TargetEvidenceSnapshot, error) {
	result := input.Previous
	result.ObservedAtUnixMS = input.NowUnixMS
	compacted := compactTargetEvidenceHistories(&result, through)
	// Empty records retain their per-key replay watermark until their target is
	// evicted. Their summaries are unconfirmed and they never yield a plan hit.
	events := input.Events
	if len(events) > 1 {
		sort.Slice(events, func(i, j int) bool { return compareTargetObservation(events[i], events[j]) < 0 })
	}
	for _, event := range events {
		if !allowColdAdmission && event.CoreAdmission != (TargetColdAdmission{}) {
			return TargetEvidenceSnapshot{}, ErrTargetEvidenceFence
		}
		if err := validateTargetObservation(result, event, input.NowUnixMS); err != nil {
			return TargetEvidenceSnapshot{}, err
		}
		if event.ValidUntilUnixMS <= input.NowUnixMS {
			return TargetEvidenceSnapshot{}, ErrTargetEvidenceFence
		}
		index := slices.IndexFunc(result.Records, func(record TargetEvidenceRecord) bool { return record.Key == event.Key })
		if index < 0 {
			pairCount, pairExists, watermark := targetEvidencePairState(result.Records, targetEvidencePairOf(event.Key))
			if !pairExists && pairCount >= int(result.Limits.MaxEntries) && !evictLeastRecentlyUsedTarget(&result, event.Key.Target) {
				return TargetEvidenceSnapshot{}, ErrTargetEvidenceCapacity
			}
			result.Records = append(result.Records, TargetEvidenceRecord{Key: event.Key, TargetEpoch: targetObservationEpoch(event),
				DiscardThroughUnixMS: watermark, Events: []TargetObservation{}})
			index = len(result.Records) - 1
		}
		record := &result.Records[index]
		duplicate := false
		for _, retained := range record.Events {
			if sameTargetAttempt(retained, event) {
				if retained != event {
					return TargetEvidenceSnapshot{}, ErrInvalidTargetEvidence
				}
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		if event.ObservedAtUnixMS <= record.DiscardThroughUnixMS {
			return TargetEvidenceSnapshot{}, ErrTargetEvidenceSuperseded
		}
		insertTargetObservation(&result, index, event)
		for i := range result.Leases {
			if result.Leases[i].Target == event.Key.Target {
				result.Leases[i].LastUsedUnixMS = input.NowUnixMS
			}
		}
	}
	for i := range result.Records {
		result.Records[i].Summary = summarizeTargetEvidence(result.Records[i].Events, result.Limits, input.NowUnixMS)
	}
	sort.Slice(result.Records, func(i, j int) bool { return compareTargetEvidenceKey(result.Records[i].Key, result.Records[j].Key) < 0 })
	// A read with no compaction has exactly the raw facts checked on entry.
	// Only summaries, record order and a nondecreasing clock changed. The
	// validation bounds on admissions, observations and leases are upper
	// bounds against that clock. New events and watermark edits still take
	// the full output validation below.
	if !compacted && len(events) == 0 {
		return result, nil
	}
	if err := ValidateTargetEvidenceSnapshot(result, input.Scope, input.ScopeEpoch, input.NowUnixMS); err != nil {
		return TargetEvidenceSnapshot{}, err
	}
	return result, nil
}

type targetEvidencePair struct {
	target TargetIdentity
	path   BoundPathRef
}

func targetEvidencePairOf(key TargetEvidenceKey) targetEvidencePair {
	return targetEvidencePair{target: key.Target, path: key.Path}
}

func targetEvidencePairState(records []TargetEvidenceRecord, wanted targetEvidencePair) (int, bool, int64) {
	pairs := make(map[targetEvidencePair]struct{})
	watermark := int64(0)
	for _, record := range records {
		pair := targetEvidencePairOf(record.Key)
		pairs[pair] = struct{}{}
		if pair == wanted {
			watermark = max(watermark, record.DiscardThroughUnixMS)
		}
	}
	_, exists := pairs[wanted]
	return len(pairs), exists, watermark
}

// Validation established a single watermark and a bounded, sorted history
// per target/path, across protocol and verification layers. Only an expired
// event or a restored empty record needs reconciliation before a batch.
func compactTargetEvidenceHistories(snapshot *TargetEvidenceSnapshot, now int64) bool {
	type expiredPair struct {
		first     int
		watermark int64
		live      bool
	}
	var affected map[targetEvidencePair]expiredPair
	for i := range snapshot.Records {
		r := &snapshot.Records[i]
		watermark := r.DiscardThroughUnixMS
		n := len(r.Events)
		r.Events = slices.DeleteFunc(r.Events, func(e TargetObservation) bool {
			if e.ValidUntilUnixMS > now {
				return false
			}
			watermark = max(watermark, e.ObservedAtUnixMS)
			return true
		})
		if n > 0 && n == len(r.Events) {
			continue
		}
		if affected == nil {
			affected = make(map[targetEvidencePair]expiredPair)
		}
		pair := targetEvidencePairOf(r.Key)
		state, ok := affected[pair]
		if !ok || compareTargetEvidenceKey(r.Key, snapshot.Records[state.first].Key) < 0 {
			state.first = i
		}
		state.watermark = max(state.watermark, watermark)
		affected[pair] = state
	}
	if len(affected) == 0 {
		return false
	}
	for i := range snapshot.Records {
		r := &snapshot.Records[i]
		if len(r.Events) == 0 {
			continue
		}
		pair := targetEvidencePairOf(r.Key)
		if state, ok := affected[pair]; ok {
			state.live = true
			affected[pair] = state
		}
	}
	out := snapshot.Records[:0]
	for i := range snapshot.Records {
		r := &snapshot.Records[i]
		if state, ok := affected[targetEvidencePairOf(r.Key)]; ok {
			if len(r.Events) == 0 {
				// Only the least key survives as an empty replay barrier.
				if state.live || state.first != i {
					continue
				}
				r.Events = []TargetObservation{}
			}
			r.DiscardThroughUnixMS = state.watermark
		}
		out = append(out, *r)
	}
	clear(snapshot.Records[len(out):])
	snapshot.Records = out
	return true
}

// A single event can displace at most one of the 16 events sharing this
// target/path. Each layer is already ordered, so only the heads compete for
// eviction. Preserve the same total order and watermark for late arrivals.
func insertTargetObservation(snapshot *TargetEvidenceSnapshot, index int, event TargetObservation) {
	records := snapshot.Records
	target, path := event.Key.Target, event.Key.Path
	count, oldest, empty := 0, -1, -1
	for i := range records {
		r := &records[i]
		if r.Key.Target != target || r.Key.Path != path {
			continue
		}
		if len(r.Events) == 0 {
			if i != index {
				empty = i
			}
			continue
		}
		count += len(r.Events)
		if oldest < 0 || compareTargetObservation(r.Events[0], records[oldest].Events[0]) < 0 {
			oldest = i
		}
	}
	keep := true
	if count == int(snapshot.Limits.EventsPerEntry) {
		first := &records[oldest]
		discarded := event.ObservedAtUnixMS
		if compareTargetObservation(event, first.Events[0]) < 0 {
			keep = false
			if len(records[index].Events) == 0 {
				empty = index
			}
		} else {
			discarded = first.Events[0].ObservedAtUnixMS
			first.Events = slices.Delete(first.Events, 0, 1)
			if len(first.Events) == 0 && oldest != index {
				empty = oldest
			}
		}
		for i := range records {
			r := &records[i]
			if r.Key.Target == target && r.Key.Path == path {
				r.DiscardThroughUnixMS = max(r.DiscardThroughUnixMS, discarded)
			}
		}
	}
	if keep {
		history := records[index].Events
		pos, _ := slices.BinarySearchFunc(history, event, compareTargetObservation)
		records[index].Events = slices.Insert(history, pos, event)
	}
	if empty >= 0 {
		snapshot.Records = slices.Delete(records, empty, empty+1)
	}
}

// LookupTargetEvidence returns a copied, freshly reduced fact only for the
// exact current scope and target lease. Consumers must bound plan validity by
// Summary.ValidUntilUnixMS and their independent policy/snapshot deadline.
func LookupTargetEvidence(snapshot TargetEvidenceSnapshot, query TargetEvidenceQuery) (TargetEvidenceRecord, bool) {
	if err := ValidateTargetEvidenceSnapshot(snapshot, query.Scope, query.ScopeEpoch, query.NowUnixMS); err != nil {
		return TargetEvidenceRecord{}, false
	}
	lease, ok := targetEvidenceLease(snapshot, query.Key.Target)
	if !ok || lease.Epoch != query.TargetEpoch {
		return TargetEvidenceRecord{}, false
	}
	for _, record := range snapshot.Records {
		if record.Key != query.Key {
			continue
		}
		record.Events = slices.Clone(record.Events)
		record.Events = slices.DeleteFunc(record.Events, func(event TargetObservation) bool { return event.ValidUntilUnixMS <= query.NowUnixMS })
		if len(record.Events) == 0 {
			return TargetEvidenceRecord{}, false
		}
		record.Summary = summarizeTargetEvidence(record.Events, snapshot.Limits, query.NowUnixMS)
		return record, true
	}
	return TargetEvidenceRecord{}, false
}

func summarizeTargetEvidence(events []TargetObservation, limits TargetEvidenceLimits, nowUnixMS int64) TargetEvidenceSummary {
	result := TargetEvidenceSummary{State: TargetEvidenceUnconfirmed}
	var latencyBuffer [MaxTargetEvidencePerEntry]uint32
	latencies := latencyBuffer[:0]
	lastDefiniteOutcome := TargetEvidenceUnknown
	var lastSuccessAt int64
	for _, event := range events {
		if event.ValidUntilUnixMS <= nowUnixMS {
			continue
		}
		result.LastObservedUnixMS = max(result.LastObservedUnixMS, event.ObservedAtUnixMS)
		if result.ValidUntilUnixMS == 0 || event.ValidUntilUnixMS < result.ValidUntilUnixMS {
			result.ValidUntilUnixMS = event.ValidUntilUnixMS
		}
		switch event.Outcome {
		case TargetEvidenceSuccess:
			result.SuccessCount++
			result.ConsecutiveFailures = 0
			result.CooldownUntilUnixMS = 0
			if lastSuccessAt == event.ObservedAtUnixMS {
				result.ConfidenceBPS = max(result.ConfidenceBPS, event.ConfidenceBPS)
			} else {
				result.ConfidenceBPS = event.ConfidenceBPS
			}
			lastSuccessAt = event.ObservedAtUnixMS
			lastDefiniteOutcome = event.Outcome
			latencies = append(latencies, event.LatencyMS)
		case TargetEvidenceFailure:
			// Recompute from the raw, possibly persisted events. Do not edit
			// their identities or let an old upload-only close count towards
			// a new cooldown, even when mixed with genuine failures.
			if event.FailureCode == TargetFailureZeroDownloadStall {
				result.UnknownCount++
				continue
			}
			result.FailureCount++
			// Concurrent receipts have millisecond timestamps. Keep every
			// failure, but a success at the same instant breaks the streak
			// regardless of where its opaque receipt ID sorts.
			if event.ObservedAtUnixMS == lastSuccessAt {
				continue
			}
			// A completed cooldown begins a new episode; querying old facts
			// must not keep extending it without another real observation.
			if result.CooldownUntilUnixMS > 0 && event.ObservedAtUnixMS >= result.CooldownUntilUnixMS {
				result.ConsecutiveFailures = 0
				result.CooldownUntilUnixMS = 0
			}
			result.ConsecutiveFailures++
			result.ConfidenceBPS = event.ConfidenceBPS
			lastDefiniteOutcome = event.Outcome
			if (result.ConsecutiveFailures >= limits.FailureThreshold || event.FailureCode == TargetFailureQUICInitialTimeout) && result.CooldownUntilUnixMS == 0 {
				result.CooldownUntilUnixMS = saturatedAddInt64(event.ObservedAtUnixMS, limits.CooldownMS)
			}
		case TargetEvidenceUnknown:
			result.UnknownCount++
		case TargetEvidenceCancelled:
			result.CancelledCount++
		}
	}
	if result.CooldownUntilUnixMS > nowUnixMS {
		result.State = TargetEvidenceCooling
		result.ValidUntilUnixMS = min(result.ValidUntilUnixMS, result.CooldownUntilUnixMS)
	} else if result.CooldownUntilUnixMS > 0 {
		result.State = TargetEvidenceUnconfirmed
		result.ConsecutiveFailures = 0
		result.CooldownUntilUnixMS = 0
	} else if lastDefiniteOutcome == TargetEvidenceSuccess {
		result.State = TargetEvidenceAvailable
	} else if lastDefiniteOutcome == TargetEvidenceFailure {
		result.State = TargetEvidenceDegraded
	}
	slices.Sort(latencies)
	result.LatencyP50MS = quantileUint32(latencies, 50)
	return result
}

func cloneTargetEvidenceSnapshot(value TargetEvidenceSnapshot) TargetEvidenceSnapshot {
	value.Paths = slices.Clone(value.Paths)
	value.Leases = slices.Clone(value.Leases)
	value.Records = slices.Clone(value.Records)
	for i := range value.Records {
		value.Records[i].Events = slices.Clone(value.Records[i].Events)
	}
	return value
}

func targetEvidenceLease(snapshot TargetEvidenceSnapshot, target TargetIdentity) (TargetEvidenceLease, bool) {
	for _, lease := range snapshot.Leases {
		if lease.Target == target {
			return lease, true
		}
	}
	return TargetEvidenceLease{}, false
}

func evictLeastRecentlyUsedTarget(snapshot *TargetEvidenceSnapshot, except TargetIdentity) bool {
	index := -1
	for i, lease := range snapshot.Leases {
		if lease.Target == except {
			continue
		}
		if index < 0 || lease.LastUsedUnixMS < snapshot.Leases[index].LastUsedUnixMS ||
			lease.LastUsedUnixMS == snapshot.Leases[index].LastUsedUnixMS && lease.Epoch < snapshot.Leases[index].Epoch {
			index = i
		}
	}
	if index < 0 {
		return false
	}
	target := snapshot.Leases[index].Target
	snapshot.Leases = slices.Delete(snapshot.Leases, index, index+1)
	snapshot.Records = slices.DeleteFunc(snapshot.Records, func(record TargetEvidenceRecord) bool { return record.Key.Target == target })
	return true
}

func compareTargetEvidenceKey(a, b TargetEvidenceKey) int {
	for _, pair := range [][2]string{{string(a.Target.Kind), string(b.Target.Kind)}, {a.Target.Value, b.Target.Value},
		{string(a.Target.Protocol), string(b.Target.Protocol)}, {string(a.Target.Family), string(b.Target.Family)},
		{string(a.Path.Type), string(b.Path.Type)}, {a.Path.Name, b.Path.Name}, {string(a.Level), string(b.Level)}, {a.VerificationID, b.VerificationID}} {
		if compared := cmp.Compare(pair[0], pair[1]); compared != 0 {
			return compared
		}
	}
	return cmp.Compare(a.Target.Port, b.Target.Port)
}

func compareTargetObservation(a, b TargetObservation) int {
	if compared := cmp.Compare(a.ObservedAtUnixMS, b.ObservedAtUnixMS); compared != 0 {
		return compared
	}
	if compared := compareTargetEvidenceKey(a.Key, b.Key); compared != 0 {
		return compared
	}
	if compared := cmp.Compare(a.RequestID, b.RequestID); compared != 0 {
		return compared
	}
	return cmp.Compare(a.AttemptID, b.AttemptID)
}

func sameTargetAttempt(a, b TargetObservation) bool {
	return a.RequestID == b.RequestID && a.AttemptID == b.AttemptID
}
