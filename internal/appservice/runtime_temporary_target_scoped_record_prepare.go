package appservice

import (
	"context"
	"reflect"
	"time"
)

// This process-local authority proves only one committed, still-active target
// slot. It grants no socket and contains no reconstructed native actor. A
// trusted producer must additionally recover its original private proof/source
// and join the separately issued current grant before minting a short permit.
type RuntimeTemporaryTargetScopedRecordAuthority struct {
	store   *stateStore
	lineage string
	stored  RuntimeTemporaryTargetRouteStoredRecord
	slot    string
	issued  time.Time
	clock   func() time.Time
}

func (RuntimeTemporaryTargetScopedRecordAuthority) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeTemporaryTargetRouteSource
}
func (*RuntimeTemporaryTargetScopedRecordAuthority) UnmarshalJSON([]byte) error {
	return ErrRuntimeTemporaryTargetRouteSource
}
func (a *RuntimeTemporaryTargetScopedRecordAuthority) Record() *RuntimeTemporaryTargetScopedRecord {
	if a == nil || a.store == nil || a.stored.Scoped == nil {
		return nil
	}
	return cloneRuntimeTemporaryTargetRoutes(&runtimeTemporaryTargetRouteState{Records: []RuntimeTemporaryTargetRouteStoredRecord{a.stored}}).Records[0].Scoped
}
func (a *RuntimeTemporaryTargetScopedRecordAuthority) Current() bool {
	if a == nil || a.store == nil || a.clock == nil || !a.store.mu.TryLock() {
		return false
	}
	defer a.store.mu.Unlock()
	now := a.clock()
	return !now.Before(a.issued) && a.store.version.Lineage == a.lineage &&
		now.UnixMilli() >= runtimeEnhancementAuthorityClockFloorLocked(a.store) &&
		temporaryScopedRecordStillCurrentLocked(a.store, a.stored, a.slot, now.UnixMilli())
}

func (s *Service) prepareRuntimeScopedTemporarySavedExecution(ctx context.Context, req RuntimeTemporaryTargetScopedExecutionRequest,
	owned RuntimeTemporaryTargetRouteStoredRecord, reader RuntimeTemporaryTargetScopedPrepareReader, clock func() time.Time) (*RuntimeTemporaryTargetScopedExecutionLease, error) {
	port, supported := reader.(RuntimeTemporaryTargetScopedRecordPrepareReader)
	if !supported || owned.Scoped == nil || owned.Scoped.Source.SelectedCandidate == nil || len(owned.Scoped.Source.VerifiedAddresses) != 1 {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	old := owned.Scoped.Source
	if req.ObservationReference != old.Source.ObservationReference {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	request := RuntimeTemporaryTargetRouteContextRequest{ProfileID: req.ProfileID, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		Scoped: &RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: req.ExpectedStateVersion,
			CatalogIdentitySHA256: req.CatalogIdentitySHA256, ObservationReference: old.Source.ObservationReference, Target: old.Source.Target.Identity,
			GrantRecordID: old.Grant.RecordID, GrantRecordRevision: old.Grant.RecordRevision,
			GrantRecordSHA256: old.Grant.RecordSHA256, GrantSlotRevision: old.Grant.SlotRevision}}
	grant, current, err := s.issueRuntimeTemporaryScopedCurrentGrant(ctx, request, old.Grant.RecordID, old.Grant.RecordSHA256,
		old.Grant.SlotRevision, old.Source.Publication, old.Source.ObservationReference, old.Source.Target.Identity, clock, 0)
	if err != nil {
		return nil, err
	}
	authority := &RuntimeTemporaryTargetScopedRecordAuthority{store: s.stateStore(), lineage: current.Scoped.ExpectedStateVersion.Lineage,
		stored: owned, slot: req.ExpectedSlotRevision, issued: clock(), clock: clock}
	if !authority.Current() {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	witness, err := port.PrepareRuntimeTemporaryTargetScopedRecord(ctx, RuntimeTemporaryTargetScopedRecordPrepareRequest{Record: authority, Grant: grant})
	if err != nil || witness == nil || witness.Grant() != grant || !temporaryScopedNativeCurrent(witness) || ctx.Err() != nil {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	fresh := cloneRuntimeTemporaryTargetScopedContext(RuntimeTemporaryTargetScopedContext{Source: witness.Facts()}).Source
	custody := &runtimeTemporaryTargetScopedPreviewLease{Witness: witness, Grant: grant, Request: current}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	sample := sampleRuntimeEnhancementControlClockLocked(store, clock)
	now := sample.at
	if store.versionLocked() != current.Scoped.ExpectedStateVersion ||
		!temporaryScopedRecordStillCurrentLocked(store, owned, req.ExpectedSlotRevision, now.UnixMilli()) ||
		!temporaryScopedGrantCoreCurrentWithFloorLocked(store, custody, now, sample.floor, sample.epoch) ||
		!temporaryScopedNativeCurrent(witness) ||
		!temporaryScopedFactsCurrentWithHistoryLocked(store, grant.Binding(), *current.Scoped, fresh, now.UnixMilli(), true) ||
		old.Source.Publication != fresh.Publication || old.Source.Target != fresh.Target || !reflect.DeepEqual(old.Source.Rule, fresh.Rule) ||
		old.Source.NetworkContextID != fresh.NetworkContextID || old.Source.DNSContextID != fresh.DNSContextID ||
		old.Source.ObservationReference != fresh.ObservationReference || old.Source.Observation != fresh.Observation ||
		old.Source.OriginalObservedAtUnixMS != fresh.OriginalObservedAtUnixMS || old.Source.ObservationValidUntilUnixMS != fresh.ObservationValidUntilUnixMS ||
		old.Source.OriginalCandidateReference != fresh.OriginalCandidateReference || old.Source.OriginalDirection != fresh.OriginalDirection {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	selected := false
	for _, candidate := range fresh.Candidates {
		selected = selected || reflect.DeepEqual(candidate, *old.SelectedCandidate)
	}
	if !selected {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	// The verified address remains immutable evidence. Its reading deadline
	// cannot revoke an independently confirmed directive or renew that proof.
	proof := old.VerifiedAddresses[0]
	if fresh.Observation.DestinationIP != proof.Address || owned.Scoped.CreatedAtUnixMS < proof.VerifiedAtUnixMS ||
		owned.Scoped.CreatedAtUnixMS >= proof.ValidUntilUnixMS {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	until := min(fresh.ValidUntilUnixMS, owned.Scoped.ExpiresAtUnixMS)
	finished := clock()
	if finished.Before(now) || finished.UnixMilli() >= until || runtimeTemporaryTargetClockLocked(store, finished.UnixMilli()) != nil ||
		!temporaryScopedNativeCurrent(witness) || ctx.Err() != nil {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	return &RuntimeTemporaryTargetScopedExecutionLease{private: &runtimeTemporaryTargetScopedExecutionLease{store: store, lineage: store.version.Lineage,
		stored: owned, slotRevision: req.ExpectedSlotRevision, custody: custody, source: fresh, issued: finished, validUntil: until, clock: clock}}, nil
}
