package appservice

import (
	"context"
	"reflect"
	"time"
)

// Historical actual allocated-use receipts, not authorization, ranking or
// proof of TLS/HTTP/application completion. Only original privately issued
// lease pointers can join these native facts to a saved directive.
func (s *Service) ReportRuntimeScopedPersistentRepairUses(ctx context.Context, profile string, rows []RuntimePersistentRepairScopedUseWitness) (RuntimePersistentRepairScopedUseReportResult, error) {
	var zero RuntimePersistentRepairScopedUseReportResult
	if ctx == nil || ctx.Err() != nil || !runtimeCatalogBoundedText(profile, 128) || len(rows) > 128 {
		return zero, ErrRuntimePersistentRepairConflict
	}
	type retained struct {
		native RuntimePersistentRepairScopedUseWitness
		lease  *RuntimePersistentRepairScopedExecutionLease
		facts  RuntimePersistentRepairScopedUseFacts
	}
	input := make([]retained, 0, len(rows))
	for _, w := range rows {
		if w == nil || !persistentScopedNativeCurrent(w) {
			return zero, ErrRuntimeTemporaryTargetRouteSource
		}
		l := w.Execution()
		if l == nil || l.private == nil {
			return zero, ErrRuntimePersistentRepairConflict
		}
		input = append(input, retained{w, l, persistentScopedClone(w.Facts())})
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	now := time.Now().UnixMilli()
	if err := runtimePersistentRepairClockLocked(store, now); err != nil {
		return zero, err
	}
	if err := store.ensureWritableLocked(); err != nil {
		return zero, err
	}
	v := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	if v == nil {
		return zero, ErrRuntimePersistentRepairConflict
	}
	result := RuntimePersistentRepairScopedUseReportResult{AcceptedAttemptReferences: []string{}}
	changed := false
	batch := map[string]bool{}
	duplicates := make([]bool, 0, len(input))
	for _, row := range input {
		l, f := row.lease.private, row.facts
		if l.store != store || l.lineage != store.version.Lineage || l.stored.ProfileID() != profile || f.Publication != l.publication || f.ActivationRevision != l.stored.Revision || !scopedPersistentUseMatchesStored(f, l.stored) || f.StartedAtUnixMS < l.issued.UnixMilli() || f.StartedAtUnixMS >= l.validUntil || f.EndedAtUnixMS > now || now-f.EndedAtUnixMS > runtimePersistentRepairReportWindowMS || !row.lease.MatchesScope(f.Rule, f.Target, f.DestinationIP, f.DestinationIsFakeIP) || !persistentScopedNativeCurrent(row.native) {
			return zero, ErrRuntimePersistentRepairConflict
		}
		issued := false
		if retained, ok := row.native.(RuntimePersistentRepairScopedUseCollectionWitness); ok {
			c := retained.ScopedUseCollection()
			if c != nil && c.private != nil && c.private.store == store && c.private.lineage == l.lineage && c.private.binding.ProfileID == profile && c.private.binding.Epoch == f.CollectionEpoch && c.private.binding.Publication == f.Publication && f.StartedAtUnixMS >= c.private.issued.UnixMilli() && f.StartedAtUnixMS < c.private.binding.ValidUntilUnixMS {
				for _, original := range c.private.leases {
					if original == row.lease {
						issued = true
					}
				}
			}
		}
		for _, ticket := range store.runtimePersistentRepairIssued {
			c := ticket.Scoped
			if c == nil || c.private == nil || c.private.store != store || c.private.binding.Epoch != f.CollectionEpoch || c.private.binding.Publication != f.Publication {
				continue
			}
			for _, original := range c.private.leases {
				if original == row.lease {
					issued = true
				}
			}
		}
		if !issued {
			return zero, ErrRuntimePersistentRepairConflict
		}
		index := -1
		for i, r := range v.Records {
			if r.Scoped != nil && r.RecordID() == f.RecordID && r.RecordSHA256() == f.RecordSHA256 {
				index = i
				break
			}
		}
		if index < 0 {
			return zero, ErrRuntimePersistentRepairConflict
		}
		duplicate := batch[f.AttemptReference]
		for _, r := range v.Records {
			for _, prior := range r.ScopedRecentUses {
				if prior.AttemptReference == f.AttemptReference {
					if !reflect.DeepEqual(prior, f) {
						return zero, ErrRuntimePersistentRepairConflict
					}
					duplicate = true
				}
			}
		}
		batch[f.AttemptReference] = true
		duplicates = append(duplicates, duplicate)
		if !duplicate {
			v.Records[index].ScopedRecentUses = append(v.Records[index].ScopedRecentUses, f)
			changed = true
		}
	}
	if changed {
		v.ClockUnixMS = now
		pruneScopedPersistentUses(v)
		check := store.state
		check.RuntimePersistentRepairs = v
		if err := validateRuntimePersistentRepairs(&check); err != nil {
			return zero, err
		}
		if err := store.mutateAndSaveLocked(func() { store.state.RuntimePersistentRepairs = v }); err != nil {
			return zero, err
		}
	}
	// Admission is not a claim of durable retention: the bounded history may
	// prune an otherwise genuine old terminal, including an evicted replay.
	// Confirm exact duplicate/new rows only after pruning and successful save.
	retainedFacts := make(map[string]RuntimePersistentRepairScopedUseFacts)
	for _, record := range v.Records {
		for _, facts := range record.ScopedRecentUses {
			retainedFacts[facts.AttemptReference] = facts
		}
	}
	for i, row := range input {
		if facts, exists := retainedFacts[row.facts.AttemptReference]; exists && reflect.DeepEqual(facts, row.facts) {
			if duplicates[i] {
				result.DuplicateCount++
			} else {
				result.AcceptedCount++
			}
			result.AcceptedAttemptReferences = append(result.AcceptedAttemptReferences, row.facts.AttemptReference)
		}
	}
	return result, nil
}
func pruneScopedPersistentUses(v *runtimePersistentRepairState) {
	pruneRuntimePersistentRepairUses(v)
}
