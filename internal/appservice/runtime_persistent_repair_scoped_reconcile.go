package appservice

import (
	"context"
	"errors"
	"time"

	"github.com/seanbao/netpilot/internal/rulerepair"
)

func retireRuntimeScopedPersistentRepair(store *stateStore, expected RuntimePersistentRepairStoredRecord, now time.Time) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := runtimePersistentRepairClockLocked(store, now.UnixMilli()); err != nil {
		return err
	}
	if err := store.ensureWritableLocked(); err != nil {
		return err
	}
	v := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	if v == nil {
		return ErrRuntimePersistentRepairConflict
	}
	for i, r := range v.Records {
		if r.Scoped != nil && r.RecordID() == expected.RecordID() && r.RecordSHA256() == expected.RecordSHA256() && r.Revision == expected.Revision && (r.State == RuntimePersistentRepairEnabled || r.State == RuntimePersistentRepairDisabled) {
			if err := transitionRuntimePersistentRepair(v, i, RuntimePersistentRepairNeedsReview, now.UnixMilli()); err != nil {
				return err
			}
			return store.mutateAndSaveLocked(func() { store.state.RuntimePersistentRepairs = v })
		}
	}
	return ErrRuntimePersistentRepairConflict
}

func rememberRuntimeScopedPersistentNativeBinding(store *stateStore, expected RuntimePersistentRepairStoredRecord, publication RuntimeCatalogPublication) error {
	if expected.NativeBinding != nil && expected.NativeBinding.OwnerEpoch == publication.OwnerEpoch {
		return nil
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return err
	}
	v := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	if v == nil {
		return ErrRuntimePersistentRepairConflict
	}
	for i, r := range v.Records {
		if r.Scoped != nil && r.RecordID() == expected.RecordID() && r.RecordSHA256() == expected.RecordSHA256() && r.Revision == expected.Revision && (r.State == RuntimePersistentRepairEnabled || r.State == RuntimePersistentRepairDisabled) {
			v.Records[i].NativeBinding = &RuntimePersistentRepairNativeBinding{OwnerEpoch: publication.OwnerEpoch, RuleRevision: publication.RuleRevision, ProxyRevision: publication.ProxyRevision}
			return store.mutateAndSaveLocked(func() { store.state.RuntimePersistentRepairs = v })
		}
	}
	return ErrRuntimePersistentRepairConflict
}

// A control-lane source audit includes disabled records. Equal-content source
// ABA cannot be hidden by toggling off before refresh, then toggling back on.
// Native source acquisition runs outside Core and sends no business/probe I/O.
func (s *Service) ReconcileRuntimePersistentRepairScopedBindings(ctx context.Context, req RuntimePersistentRepairScopedExecutionCollectionRequest, reader RuntimePersistentRepairScopedBindingReader) error {
	if ctx == nil || ctx.Err() != nil || reader == nil {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	store := s.stateStore()
	store.mu.Lock()
	catalog := store.runtimeCatalogAccepted
	configuration, err := profileConfigurationRevision(store.state, req.ProfileID, store.version.Lineage)
	if err != nil || configuration != req.ExpectedConfigurationRevision || catalog == nil || catalog.Catalog.IdentitySHA256 != req.CatalogIdentitySHA256 || store.versionLocked() != req.ExpectedStateVersion {
		store.mu.Unlock()
		return ErrRuntimePersistentRepairConflict
	}
	records := []RuntimePersistentRepairStoredRecord{}
	if v := store.state.RuntimePersistentRepairs; v != nil {
		for _, r := range v.Records {
			if r.Scoped != nil && r.ProfileID() == req.ProfileID && (r.State == RuntimePersistentRepairEnabled || r.State == RuntimePersistentRepairDisabled) {
				records = append(records, persistentScopedClone(r))
			}
		}
	}
	capture, publication := catalog.CaptureID, catalog.Publication
	store.mu.Unlock()
	for _, r := range records {
		w, readErr := reader.PrepareRuntimePersistentRepairScopedBinding(ctx, RuntimePersistentRepairScopedBindingRequest{Record: r.Scoped, ProfileID: req.ProfileID, ConfigurationRevision: configuration, CatalogCaptureID: capture, Publication: publication})
		changed := errors.Is(readErr, rulerepair.ErrPersistentRepairNeedsReview)
		if readErr != nil && !changed {
			return readErr
		}
		if !changed {
			if w == nil || !persistentScopedNativeCurrent(w) {
				return ErrRuntimeTemporaryTargetRouteSource
			}
			facts := w.Facts()
			changed = facts.SourceBindingSHA256 != r.Scoped.Reviewed.SourceBindingSHA256 || facts.RecipeIdentitySHA256 != r.Scoped.Reviewed.Recipe.IdentitySHA256 || facts.Rule != r.Scoped.Reviewed.Rule || r.NativeBinding != nil && r.NativeBinding.OwnerEpoch == publication.OwnerEpoch && (r.NativeBinding.RuleRevision != publication.RuleRevision || r.NativeBinding.ProxyRevision != publication.ProxyRevision)
		}
		if changed {
			if err := retireRuntimeScopedPersistentRepair(store, r, time.Now()); err != nil {
				return err
			}
		} else if err := rememberRuntimeScopedPersistentNativeBinding(store, r, publication); err != nil {
			return err
		}
	}
	return ctx.Err()
}
