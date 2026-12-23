package appservice

import (
	"context"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

type RuntimeTemporaryTargetScopedExecutionRequest struct {
	ProfileID, RecordID                         string
	ExpectedRecordRevision                      uint64
	ExpectedRecordSHA256, ExpectedSlotRevision  string
	ExpectedStateVersion                        model.StateVersion
	ExpectedConfigurationRevision               string
	CatalogIdentitySHA256, ObservationReference string
}

// New native allocations consume this opaque lease, not persisted records.
// The original directive expiry and selected branch are immutable. Preparing
// a new <=30s capture cannot revive a revoked, expired or invalidated slot.
type RuntimeTemporaryTargetScopedExecutionLease struct {
	private *runtimeTemporaryTargetScopedExecutionLease
}
type runtimeTemporaryTargetScopedExecutionLease struct {
	store        *stateStore
	lineage      string
	stored       RuntimeTemporaryTargetRouteStoredRecord
	slotRevision string
	custody      *runtimeTemporaryTargetScopedPreviewLease
	source       RuntimeTemporaryTargetScopedPreparedFacts
	issued       time.Time
	validUntil   int64
	clock        func() time.Time
	retired      atomic.Bool
}

func (RuntimeTemporaryTargetScopedExecutionLease) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeTemporaryTargetRouteSource
}
func (*RuntimeTemporaryTargetScopedExecutionLease) UnmarshalJSON([]byte) error {
	return ErrRuntimeTemporaryTargetRouteSource
}
func (l *RuntimeTemporaryTargetScopedExecutionLease) Record() *RuntimeTemporaryTargetScopedRecord {
	if l == nil || l.private == nil {
		return nil
	}
	v := cloneRuntimeTemporaryTargetRoutes(&runtimeTemporaryTargetRouteState{Records: []RuntimeTemporaryTargetRouteStoredRecord{l.private.stored}})
	return v.Records[0].Scoped
}
func (l *RuntimeTemporaryTargetScopedExecutionLease) Grant() *RuntimeEnhancementExecutionLease {
	if l == nil || l.private == nil {
		return nil
	}
	return l.private.custody.Grant
}

// The trusted native producer can retrieve only its original prepared custody.
// This does not expose an adapter or let a request reconstruct that custody.
func (l *RuntimeTemporaryTargetScopedExecutionLease) NativePreparation() RuntimeTemporaryTargetScopedPreparedWitness {
	if l == nil || l.private == nil {
		return nil
	}
	return l.private.custody.Witness
}
func (l *RuntimeTemporaryTargetScopedExecutionLease) ValidUntilUnixMS() int64 {
	if l == nil || l.private == nil {
		return 0
	}
	return l.private.validUntil
}
func (l *RuntimeTemporaryTargetScopedExecutionLease) Current() bool {
	return l.CurrentReadStatus() == RuntimeScopedCurrentReady
}

func (l *RuntimeTemporaryTargetScopedExecutionLease) CurrentReadStatus() RuntimeScopedCurrentStatus {
	if l == nil || l.private == nil || l.private.retired.Load() {
		return RuntimeScopedCurrentUnavailable
	}
	if !l.private.store.mu.TryLock() {
		return RuntimeScopedCurrentStoreBusy
	}
	defer l.private.store.mu.Unlock()
	return l.currentReadStatusLocked()
}

func (l *RuntimeTemporaryTargetScopedExecutionLease) currentReadStatusLocked() RuntimeScopedCurrentStatus {
	p := l.private
	if p.retired.Load() {
		return RuntimeScopedCurrentUnavailable
	}
	clockSample := sampleRuntimeEnhancementControlClockLocked(p.store, p.clock)
	now := clockSample.at
	if now.Before(p.issued) || now.UnixMilli() >= p.validUntil || p.store.version.Lineage != p.lineage ||
		!temporaryScopedRecordStillCurrentLocked(p.store, p.stored, p.slotRevision, now.UnixMilli()) ||
		!temporaryScopedGrantCoreCurrentWithFloorLocked(p.store, p.custody, now, clockSample.floor, clockSample.epoch) || !temporaryScopedNativeCurrent(p.custody.Witness) {
		p.retired.Store(true)
		return RuntimeScopedCurrentUnavailable
	}
	after := p.clock()
	if after.Before(now) || after.UnixMilli() >= p.validUntil || after.UnixMilli() < p.store.runtimeTemporaryTargetClockUnixMS.Load() {
		p.retired.Store(true)
		return RuntimeScopedCurrentUnavailable
	}
	return RuntimeScopedCurrentReady
}

func temporaryScopedRecordStillCurrentLocked(store *stateStore, expected RuntimeTemporaryTargetRouteStoredRecord, slot string, now int64) bool {
	if expected.Scoped == nil || store.lifecycle != stateLifecycleOpen || store.durabilityUncertain || store.state.RuntimeTemporaryTargetRoutes == nil ||
		now < store.runtimeTemporaryTargetClockUnixMS.Load() || now >= expected.Scoped.ExpiresAtUnixMS {
		return false
	}
	for _, stored := range store.state.RuntimeTemporaryTargetRoutes.Records {
		if stored.State == RuntimeTemporaryTargetActive && stored.Scoped != nil && stored.Scoped.RecordID == expected.Scoped.RecordID &&
			stored.Revision == expected.Revision && stored.Scoped.IdentitySHA256 == expected.Scoped.IdentitySHA256 &&
			runtimeTemporaryTargetSlotRevision(store.state.RuntimeTemporaryTargetRoutes, store.version.Lineage, stored.Scoped.ProfileID, temporaryStoredTarget(stored)) == slot {
			return true
		}
	}
	return false
}

func (s *Service) PrepareRuntimeScopedTemporaryTargetExecution(ctx context.Context, req RuntimeTemporaryTargetScopedExecutionRequest,
	reader RuntimeTemporaryTargetScopedPrepareReader) (*RuntimeTemporaryTargetScopedExecutionLease, error) {
	return s.prepareRuntimeScopedTemporaryTargetExecution(ctx, req, reader, time.Now)
}
func (s *Service) prepareRuntimeScopedTemporaryTargetExecution(ctx context.Context, req RuntimeTemporaryTargetScopedExecutionRequest,
	reader RuntimeTemporaryTargetScopedPrepareReader, clock func() time.Time) (*RuntimeTemporaryTargetScopedExecutionLease, error) {
	if !runtimeCatalogBoundedText(req.ProfileID, 128) || !validRuntimeTemporaryTargetID(req.RecordID, "ttr1:") || req.ExpectedRecordRevision == 0 ||
		!validConfigurationRevision(req.ExpectedRecordSHA256) || !validConfigurationRevision(req.ExpectedSlotRevision) ||
		req.ExpectedStateVersion.ValidateCommitted() != nil || !validConfigurationRevision(req.ExpectedConfigurationRevision) ||
		!validConfigurationRevision(req.CatalogIdentitySHA256) || !runtimeCatalogBoundedText(req.ObservationReference, 256) || ctx.Err() != nil {
		return nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	store := s.stateStore()
	store.mu.Lock()
	now := clock().UnixMilli()
	if err := runtimeTemporaryTargetClockLocked(store, now); err != nil {
		store.mu.Unlock()
		return nil, err
	}
	if err := reconcileRuntimeTemporaryTargetExpiryLocked(store, now); err != nil {
		store.mu.Unlock()
		return nil, err
	}
	if err := reconcileRuntimeTemporaryTargetScopedGrantStateLocked(store, now); err != nil {
		store.mu.Unlock()
		return nil, err
	}
	var stored RuntimeTemporaryTargetRouteStoredRecord
	if routes := store.state.RuntimeTemporaryTargetRoutes; routes != nil {
		for _, item := range routes.Records {
			if item.Scoped != nil && item.Scoped.ProfileID == req.ProfileID && item.Scoped.RecordID == req.RecordID {
				stored = item
				break
			}
		}
	}
	if stored.Scoped == nil || stored.Revision != req.ExpectedRecordRevision || stored.Scoped.IdentitySHA256 != req.ExpectedRecordSHA256 ||
		store.versionLocked() != req.ExpectedStateVersion || stored.Scoped.Source.Grant.ConfigurationRevision != req.ExpectedConfigurationRevision ||
		stored.Scoped.Source.Grant.CatalogIdentitySHA256 != req.CatalogIdentitySHA256 || !temporaryScopedRecordStillCurrentLocked(store, stored, req.ExpectedSlotRevision, now) {
		store.mu.Unlock()
		return nil, ErrRuntimeTemporaryTargetRouteConflict
	}
	owned := cloneRuntimeTemporaryTargetRoutes(&runtimeTemporaryTargetRouteState{Records: []RuntimeTemporaryTargetRouteStoredRecord{stored}}).Records[0]
	grant := owned.Scoped.Source.Grant
	store.mu.Unlock()
	if len(owned.Scoped.Source.VerifiedAddresses) != 0 {
		return s.prepareRuntimeScopedTemporarySavedExecution(ctx, req, owned, reader, clock)
	}
	reference := RuntimeTemporaryTargetRouteContextRequest{ProfileID: req.ProfileID, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		Scoped: &RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: req.ExpectedStateVersion, CatalogIdentitySHA256: req.CatalogIdentitySHA256,
			ObservationReference: req.ObservationReference, Target: owned.Scoped.Source.Source.Target.Identity,
			GrantRecordID: grant.RecordID, GrantRecordRevision: grant.RecordRevision, GrantRecordSHA256: grant.RecordSHA256, GrantSlotRevision: grant.SlotRevision}}
	resolved, custody, err := s.resolveRuntimeScopedTemporaryTargetRouteContext(ctx, reference, reader, clock, owned.Scoped.Source.SelectedCandidate.CandidateReference)
	if err != nil {
		return nil, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	clockSample := sampleRuntimeEnhancementControlClockLocked(store, clock)
	current := clockSample.at
	if !temporaryScopedRecordStillCurrentLocked(store, owned, req.ExpectedSlotRevision, current.UnixMilli()) ||
		!temporaryScopedGrantCoreCurrentWithFloorLocked(store, custody, current, clockSample.floor, clockSample.epoch) || !temporaryScopedNativeCurrent(custody.Witness) || ctx.Err() != nil {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	old, fresh := owned.Scoped.Source.Source, resolved.Scoped.Source
	selected := owned.Scoped.Source.SelectedCandidate
	compatible := old.Publication == fresh.Publication && old.Target.Identity == fresh.Target.Identity && reflect.DeepEqual(old.Rule, fresh.Rule) &&
		old.NetworkContextID == fresh.NetworkContextID && old.DNSContextID == fresh.DNSContextID &&
		grant.RecordID == resolved.Scoped.Grant.RecordID && grant.RecordSHA256 == resolved.Scoped.Grant.RecordSHA256 && grant.SlotRevision == resolved.Scoped.Grant.SlotRevision
	branch := false
	for _, candidate := range fresh.Candidates {
		branch = branch || reflect.DeepEqual(candidate, *selected)
	}
	if !compatible || !branch {
		// Once actual current preparation proves a changed branch/source, persist
		// retirement. Returning to the old branch cannot resurrect this record.
		value := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
		for i, item := range value.Records {
			if temporaryStoredRecordID(item) == owned.Scoped.RecordID {
				if err := terminateRuntimeTemporaryTargetRecord(value, i, RuntimeTemporaryTargetInvalidated, current.UnixMilli()); err != nil {
					return nil, err
				}
			}
		}
		if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTemporaryTargetRoutes = value }); err != nil {
			return nil, err
		}
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	deadline := min(fresh.ValidUntilUnixMS, owned.Scoped.ExpiresAtUnixMS)
	for _, proof := range owned.Scoped.Source.VerifiedAddresses {
		if current.UnixMilli() >= proof.ValidUntilUnixMS || fresh.Observation.DestinationIP != proof.Address {
			return nil, ErrRuntimeTemporaryTargetRouteSource
		}
		deadline = min(deadline, proof.ValidUntilUnixMS)
	}
	if current.UnixMilli() >= deadline {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	completed := clock()
	if completed.Before(current) || completed.UnixMilli() >= deadline || ctx.Err() != nil {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	return &RuntimeTemporaryTargetScopedExecutionLease{private: &runtimeTemporaryTargetScopedExecutionLease{store: store, lineage: store.version.Lineage,
		stored: owned, slotRevision: req.ExpectedSlotRevision, custody: custody, source: fresh, issued: completed, validUntil: deadline, clock: clock}}, nil
}
