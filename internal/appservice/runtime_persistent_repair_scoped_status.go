package appservice

import (
	"context"
	"reflect"
	"time"
)

func (s *Service) ReadRuntimePersistentRepairsWithScopedExecution(ctx context.Context, profile string, reader RuntimePersistentRepairScopedExecutionReader) (RuntimePersistentRepairReadResult, error) {
	if ctx == nil || reader == nil {
		return RuntimePersistentRepairReadResult{}, ErrRuntimeTemporaryTargetRouteSource
	}
	// Native lookup is outside Core. The returned witness retains installed
	// original opaque leases; desired metadata/hashes cannot replace membership.
	w, readErr := reader.ReadRuntimePersistentRepairScopedExecution(ctx, profile)
	legacy, _ := reader.(RuntimePersistentRepairExecutionReader)
	result, err := s.readRuntimePersistentRepairsWithExecution(ctx, profile, time.Now, legacy)
	if err != nil {
		return result, err
	}
	if readErr != nil || w == nil || !persistentScopedNativeCurrent(w) || ctx.Err() != nil {
		return result, nil
	}
	facts := persistentScopedClone(w.Facts())
	installed := w.Installed()
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	now := time.Now()
	if facts.ProfileID != profile || facts.CollectionRevision != result.CollectionRevision || facts.Epoch != result.Epoch || facts.ObservedAtUnixMS <= 0 || facts.ObservedAtUnixMS > now.UnixMilli() || now.UnixMilli()-facts.ObservedAtUnixMS > 5000 || now.UnixMilli() >= facts.ValidUntilUnixMS {
		return result, nil
	}
	index := map[string]*RuntimePersistentRepairScopedExecutionLease{}
	for _, lease := range installed {
		if lease == nil || lease.private == nil || lease.private.store != store || index[lease.private.stored.RecordID()] != nil {
			return result, nil
		}
		index[lease.private.stored.RecordID()] = lease
	}
	var original *RuntimePersistentRepairScopedExecutionCollection
	for _, ticket := range store.runtimePersistentRepairIssued {
		c := ticket.Scoped
		if c == nil || c.private == nil || c.private.store != store {
			continue
		}
		b := c.private.binding
		if b.ProfileID != profile || b.CollectionRevision != facts.CollectionRevision || b.Epoch != facts.Epoch || b.Publication != facts.Publication || b.CatalogIdentitySHA256 != facts.CatalogIdentitySHA256 || !reflect.DeepEqual(b.RecordIDs, facts.RecordIDs) || len(c.private.leases) != len(installed) {
			continue
		}
		same := true
		for _, l := range c.private.leases {
			same = same && index[l.private.stored.RecordID()] == l
		}
		if same {
			original = c
			break
		}
	}
	if original == nil || !persistentScopedCollectionCoreCurrentLocked(original.private, now) || !persistentScopedNativeCurrent(w) {
		return result, nil
	}
	for _, r := range result.Records {
		if r.Scoped == nil {
			continue
		}
		status := RuntimePersistentRepairExecutionStatus{State: "confirmed_inactive", ReasonCode: "scoped_native_not_installed", ObservedAtUnixMS: now.UnixMilli(), CollectionEpoch: facts.Epoch, OwnerEpoch: facts.Publication.OwnerEpoch, RecordID: r.RecordID(), RecordRevision: r.Revision, RecordSHA256: r.RecordSHA256()}
		if l := index[r.RecordID()]; l != nil && l.private.stored.Revision == r.Revision && l.private.stored.RecordSHA256() == r.RecordSHA256() {
			status.State, status.ReasonCode = "confirmed_active", "scoped_native_installed"
		}
		result.ExecutionStatuses[r.RecordID()] = status
	}
	return result, nil
}
