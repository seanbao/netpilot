package appservice

import (
	"encoding/json"
	"reflect"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// One bounded generation of inert row encodings. Reuse requires equality
// of the actual stored fields, including nested histories. Neither pointer
// identity, a timestamp nor the target alone proves an unchanged entry.
type targetEvidenceImage struct {
	inventory evidenceInventory
	// Existing detached, immutable Store rows are safe to share with the
	// next target-only projection. They NEVER serve as validation proofs.
	// The encoded entries below own independent, sealed copies.
	projection    []runtimeEnhancementTargetCacheStoredEntry
	active, saved []*encodedScopedEvidence
	recent        []*encodedRecentEvent
}

type encodedScopedEvidence struct {
	pairs   int
	entry   runtimeEnhancementTargetCacheStoredEntry
	payload []byte
	digest  string
}

func encodeScopedEntry(entry *runtimeEnhancementTargetCacheStoredEntry) (*encodedScopedEvidence, error) {
	payload, err := json.Marshal(entry)
	if err != nil {
		return nil, err
	}
	return &encodedScopedEvidence{entry: cloneScopedCacheEntry(*entry), payload: payload, digest: sha256Hex(payload), pairs: scopedEvidencePairCount(&entry.Snapshot)}, nil
}

func equalScopedSlice[T comparable](a, b []T) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func sameScopedHistory(a, b *routing.TargetEvidenceSnapshot) bool {
	if a.SchemaVersion != b.SchemaVersion || a.Scope != b.Scope || a.ScopeEpoch != b.ScopeEpoch || a.NextTargetEpoch != b.NextTargetEpoch ||
		a.ObservedAtUnixMS != b.ObservedAtUnixMS || a.Limits != b.Limits || !equalScopedSlice(a.Paths, b.Paths) || !equalScopedSlice(a.Leases, b.Leases) ||
		(a.Records == nil) != (b.Records == nil) || len(a.Records) != len(b.Records) {
		return false
	}
	for i := range a.Records {
		x, y := &a.Records[i], &b.Records[i]
		if x.Key != y.Key || x.TargetEpoch != y.TargetEpoch || x.DiscardThroughUnixMS != y.DiscardThroughUnixMS || x.Summary != y.Summary ||
			!equalScopedSlice(x.Events, y.Events) {
			return false
		}
	}
	return true
}

func (r *encodedScopedEvidence) matches(v *runtimeEnhancementTargetCacheStoredEntry) bool {
	return r != nil && sameStoredTargetEntry(&r.entry, v)
}

func sameStoredTargetEntry(e, v *runtimeEnhancementTargetCacheStoredEntry) bool {
	return e.LastUsedUnixMS == v.LastUsedUnixMS && e.Key == v.Key &&
		e.DatagramAttemptsTruncated == v.DatagramAttemptsTruncated &&
		equalScopedSlice(e.Candidates, v.Candidates) && sameScopedHistory(&e.Snapshot, &v.Snapshot) &&
		reflect.DeepEqual(e.ShortBudget, v.ShortBudget) && reflect.DeepEqual(e.PassiveQualification, v.PassiveQualification) &&
		reflect.DeepEqual(e.UDPTransfer, v.UDPTransfer) && reflect.DeepEqual(e.Transfer, v.Transfer) &&
		(e.Adoptions == nil && v.Adoptions == nil || reflect.DeepEqual(e.Adoptions, v.Adoptions)) &&
		(e.DatagramAttempts == nil && v.DatagramAttempts == nil || reflect.DeepEqual(e.DatagramAttempts, v.DatagramAttempts))
}

// Published entries are ordered. A stable run needs no hash table. Build a
// temporary lookup only if a new/deleted key shifts the order of other rows.
type scopedEvidenceLookup struct {
	ordered []*encodedScopedEvidence
	byKey   map[runtimeEnhancementLearningKey]*encodedScopedEvidence
}

func (l *scopedEvidenceLookup) find(i int, v *runtimeEnhancementTargetCacheStoredEntry) *encodedScopedEvidence {
	if len(l.ordered) == 0 {
		return nil
	}
	if i < len(l.ordered) && l.ordered[i].entry.Key == v.Key {
		return l.ordered[i]
	}
	if l.byKey == nil {
		l.byKey = make(map[runtimeEnhancementLearningKey]*encodedScopedEvidence, len(l.ordered))
		for _, r := range l.ordered {
			l.byKey[r.entry.Key] = r
		}
	}
	return l.byKey[v.Key]
}

func scopedEvidencePairCount(snapshot *routing.TargetEvidenceSnapshot) int {
	if len(snapshot.Records) < 2 {
		return len(snapshot.Records)
	}
	paths := map[routing.BoundPathRef]struct{}{}
	for i := range snapshot.Records {
		paths[snapshot.Records[i].Key.Path] = struct{}{}
	}
	return len(paths)
}

type encodedRecentEvent struct {
	event   RuntimeTargetEvent
	payload []byte
	digest  string
}

func encodeRecentEvent(event *RuntimeTargetEvent) (*encodedRecentEvent, error) {
	payload, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	return &encodedRecentEvent{event: cloneRecentEvent(*event), payload: payload, digest: sha256Hex(payload)}, nil
}

// This value is local to one synchronous Commit. No code may mutate the
// candidate between the comparison, validation and encoding. A nil slot
// requires full validation and a fresh canonical encoding. Only the image
// of a successful transaction can be used as the next comparison source.
type matchedTargetEvidence struct{ image targetEvidenceImage }

func matchTargetEvidence(previous *targetEvidenceImage, state *stateFile) *matchedTargetEvidence {
	result := &matchedTargetEvidence{}
	if previous == nil {
		return result
	}
	match := func(entries []runtimeEnhancementTargetCacheStoredEntry, old []*encodedScopedEvidence) []*encodedScopedEvidence {
		if len(entries) == 0 || len(entries) > maxRuntimeEnhancementTargetPairs || len(old) == 0 {
			return nil
		}
		matched := make([]*encodedScopedEvidence, len(entries))
		lookup := scopedEvidenceLookup{ordered: old}
		for i := range entries {
			entry := &entries[i]
			if row := lookup.find(i, entry); row.matches(entry) {
				matched[i] = row
			}
		}
		return matched
	}
	if cache := state.RuntimeScopedTargetCache; cache != nil {
		result.image.active = match(cache.Entries, previous.active)
		if cache.Saved != nil {
			result.image.saved = match(cache.Saved.Entries, previous.saved)
		}
	}
	if ledger := state.RuntimeTargetLearning; ledger != nil && len(previous.recent) != 0 && len(ledger.RecentEvents) <= runtimeTargetRecentLimit {
		result.image.recent = matchRecentEvents(ledger.RecentEvents, previous.recent)
	}
	return result
}

// A target-only transaction normally replaces one of the two immutable
// ledgers. If both sides use exactly the same object, perform its complete
// comparison against the sealed image just once in this transaction. The
// affected ledger and the two business headers are always checked separately.
func (candidate *matchedTargetEvidence) predecessor(sealed *targetEvidenceImage, before, after *stateFile) *matchedTargetEvidence {
	prior := *before
	sameScoped := prior.RuntimeScopedTargetCache == after.RuntimeScopedTargetCache
	sameRecent := prior.RuntimeTargetLearning == after.RuntimeTargetLearning
	if sameScoped {
		prior.RuntimeScopedTargetCache = nil
	}
	if sameRecent {
		prior.RuntimeTargetLearning = nil
	}
	proof := matchTargetEvidence(sealed, &prior)
	if sameScoped {
		proof.image.active, proof.image.saved = candidate.image.active, candidate.image.saved
	}
	if sameRecent {
		proof.image.recent = candidate.image.recent
	}
	return proof
}

// The recent event ring advances by a prefix eviction and a suffix append.
// Match stationary events by position, then use the original attempt to
// locate shifted rows. The complete event, not its ID, proves equality.
func matchRecentEvents(events []RuntimeTargetEvent, old []*encodedRecentEvent) []*encodedRecentEvent {
	matched := make([]*encodedRecentEvent, len(events))
	var moved map[ordinaryEventKey]*encodedRecentEvent
	for i := range events {
		event := &events[i]
		if i < len(old) && old[i].event.AttemptID == event.AttemptID && reflect.DeepEqual(&old[i].event, event) {
			matched[i] = old[i]
			continue
		}
		if event.OrdinaryObservation == nil {
			continue
		}
		if moved == nil {
			moved = make(map[ordinaryEventKey]*encodedRecentEvent, len(old))
			for _, row := range old {
				if row.event.OrdinaryObservation != nil {
					moved[ordinaryEventID(&row.event)] = row
				}
			}
		}
		if row := moved[ordinaryEventID(event)]; row != nil && reflect.DeepEqual(&row.event, event) {
			matched[i] = row
		}
	}
	return matched
}
