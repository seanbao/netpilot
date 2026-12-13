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
	if _, exists := targetEvidenceLease(previous, target); !exists {
		result := cloneTargetEvidenceSnapshot(previous)
		result.ObservedAtUnixMS = nowUnixMS
		return result, TargetEvidenceLease{Target: target}, nil
	}
	result, lease, err := AcquireTargetEvidenceLease(previous, target, nowUnixMS)
	if err != nil {
		return TargetEvidenceSnapshot{}, TargetEvidenceLease{}, err
	}
	if _, existed := targetEvidenceLease(previous, target); existed {
		if result.NextTargetEpoch == math.MaxUint64 {
			return TargetEvidenceSnapshot{}, TargetEvidenceLease{}, ErrTargetEvidenceFence
		}
		result.NextTargetEpoch++
		lease.Epoch = result.NextTargetEpoch
		lease.IssuedAtUnixMS = nowUnixMS
		for i := range result.Leases {
			if result.Leases[i].Target == target {
				result.Leases[i] = lease
			}
		}
	}
	result.Records = slices.DeleteFunc(result.Records, func(record TargetEvidenceRecord) bool { return record.Key.Target == target })
	return result, lease, nil
}

// ReduceTargetEvidence is deterministic, has no IO and never writes PathHealth.
// It may be used after deserialization to validate/recompute persisted facts;
// stored summaries are never treated as authority. The owner serializes writes
// or CASes this value; this function does not own a global mutable cache.
func ReduceTargetEvidence(input ReduceTargetEvidenceInput) (TargetEvidenceSnapshot, error) {
	return reduceTargetEvidence(input, false)
}

func reduceTargetEvidence(input ReduceTargetEvidenceInput, allowColdAdmission bool) (TargetEvidenceSnapshot, error) {
	if len(input.Events) > MaxTargetEvidenceBatch {
		return TargetEvidenceSnapshot{}, ErrTargetEvidenceCapacity
	}
	if err := ValidateTargetEvidenceSnapshot(input.Previous, input.Scope, input.ScopeEpoch, input.NowUnixMS); err != nil {
		return TargetEvidenceSnapshot{}, err
	}
	result := cloneTargetEvidenceSnapshot(input.Previous)
	result.ObservedAtUnixMS = input.NowUnixMS
	compactTargetEvidenceHistories(&result, input.NowUnixMS)
	// Empty records retain their per-key replay watermark until their target is
	// evicted. Their summaries are unconfirmed and they never yield a plan hit.
	events := slices.Clone(input.Events)
	sort.Slice(events, func(i, j int) bool { return compareTargetObservation(events[i], events[j]) < 0 })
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
			return TargetEvidenceSnapshot{}, ErrTargetEvidenceFence
		}
		record.Events = append(record.Events, event)
		compactTargetEvidenceHistories(&result, input.NowUnixMS)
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

// Layer/verification records are independent facts but share one bounded
// target×path history. Adding TLS/HTTP checks cannot multiply the 16-event
// budget. A single empty record preserves the pair's replay watermark.
func compactTargetEvidenceHistories(snapshot *TargetEvidenceSnapshot, nowUnixMS int64) {
	type history struct {
		first     TargetEvidenceRecord
		watermark int64
		events    []TargetObservation
	}
	pairs := make(map[targetEvidencePair]*history)
	for _, record := range snapshot.Records {
		pair := targetEvidencePairOf(record.Key)
		item := pairs[pair]
		if item == nil {
			item = &history{first: record}
			pairs[pair] = item
		}
		if compareTargetEvidenceKey(record.Key, item.first.Key) < 0 {
			item.first = record
		}
		item.watermark = max(item.watermark, record.DiscardThroughUnixMS)
		for _, event := range record.Events {
			if event.ValidUntilUnixMS <= nowUnixMS {
				item.watermark = max(item.watermark, event.ObservedAtUnixMS)
			} else {
				item.events = append(item.events, event)
			}
		}
	}
	result := make([]TargetEvidenceRecord, 0, len(snapshot.Records))
	for _, item := range pairs {
		sort.Slice(item.events, func(i, j int) bool { return compareTargetObservation(item.events[i], item.events[j]) < 0 })
		if excess := len(item.events) - int(snapshot.Limits.EventsPerEntry); excess > 0 {
			item.watermark = max(item.watermark, item.events[excess-1].ObservedAtUnixMS)
			item.events = item.events[excess:]
		}
		if len(item.events) == 0 {
			item.first.Events = []TargetObservation{}
			item.first.DiscardThroughUnixMS = item.watermark
			result = append(result, item.first)
			continue
		}
		byKey := make(map[TargetEvidenceKey]int)
		for _, event := range item.events {
			index, exists := byKey[event.Key]
			if !exists {
				index = len(result)
				byKey[event.Key] = index
				result = append(result, TargetEvidenceRecord{Key: event.Key, TargetEpoch: targetObservationEpoch(event),
					DiscardThroughUnixMS: item.watermark, Events: []TargetObservation{}})
			}
			result[index].Events = append(result[index].Events, event)
		}
	}
	snapshot.Records = result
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
	latencies := make([]uint32, 0, len(events))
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
