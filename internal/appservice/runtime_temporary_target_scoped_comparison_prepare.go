package appservice

import (
	"context"
	"encoding/json"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Only the trusted ledger supplies provenance. An optional public Scoped
// reference is checked against it; its old read generation never becomes the
// authority for a newly issued grant.
func (s *Service) resolveRuntimeScopedTemporaryTargetComparison(ctx context.Context, req RuntimeTemporaryTargetRouteContextRequest,
	reference, selected string, reader RuntimeTemporaryTargetScopedPrepareReader, clock func() time.Time) (RuntimeTemporaryTargetRouteContextResult, *runtimeTemporaryTargetScopedPreviewLease, error) {
	var zero RuntimeTemporaryTargetRouteContextResult
	prepare, prepares := reader.(RuntimeTemporaryTargetScopedComparisonPrepareReader)
	ledger, reads := reader.(RuntimeTemporaryTargetScopedComparisonReader)
	if !prepares || !reads || ctx == nil || ctx.Err() != nil || req.Observation != (RuntimeTemporaryTargetRouteObservationRef{}) ||
		!runtimeCatalogBoundedText(req.ProfileID, 128) || !validConfigurationRevision(req.ExpectedConfigurationRevision) ||
		!runtimeCatalogBoundedText(reference, 256) || !runtimeCatalogBoundedText(selected, 256) {
		return zero, nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	comparison, err := ledger.ReadRuntimeTemporaryTargetScopedComparison(ctx, reference)
	if err != nil || !temporaryScopedComparisonCurrent(comparison) {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	encoded, err := json.Marshal(comparison.Facts())
	if err != nil || len(encoded) > routing.MaxComparisonBytes {
		return zero, nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	var proof RuntimeTemporaryTargetScopedComparisonFacts
	if json.Unmarshal(encoded, &proof) != nil || proof.ComparisonReference != reference || proof.SelectedCandidateReference != selected ||
		proof.OriginalCandidateReference == selected || proof.IdentitySHA256 == "" {
		return zero, nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	identity, identityErr := RuntimeTemporaryTargetScopedComparisonIdentity(proof)
	nowMS := clock().UnixMilli()
	if identityErr != nil || identity != proof.IdentitySHA256 || proof.VerifiedAtUnixMS <= 0 ||
		proof.StartedAtUnixMS > proof.VerifiedAtUnixMS || proof.VerifiedAtUnixMS-proof.StartedAtUnixMS > 15_000 ||
		nowMS < proof.VerifiedAtUnixMS || nowMS >= proof.ValidUntilUnixMS || proof.ValidUntilUnixMS-proof.VerifiedAtUnixMS > 120_000 {
		return zero, nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	// Match the five-second native maintenance lead. The completed proof
	// stays independently bounded by its original verification deadline.
	const reviewLead = 5 * time.Second
	grant, current, err := s.issueRuntimeTemporaryScopedCurrentGrant(ctx, req, proof.GrantRecordID, proof.GrantRecordSHA256,
		proof.GrantSlotRevision, proof.Publication, proof.ObservationReference, proof.Target, clock, reviewLead)
	if err != nil {
		return zero, nil, err
	}
	binding := grant.Binding()
	witness, err := prepare.PrepareRuntimeTemporaryTargetScopedComparison(ctx, RuntimeTemporaryTargetScopedComparisonPrepareRequest{
		ComparisonReference: reference, SelectedCandidateReference: selected, ObservationReference: proof.ObservationReference, Target: proof.Target, Grant: grant})
	if err != nil || witness == nil || witness.Grant() != grant || !temporaryScopedNativeCurrent(witness) || ctx.Err() != nil {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	facts := cloneRuntimeTemporaryTargetScopedContext(RuntimeTemporaryTargetScopedContext{Source: witness.Facts()}).Source
	custody := &runtimeTemporaryTargetScopedPreviewLease{Witness: witness, Grant: grant, Request: current, Comparison: comparison, ComparisonFacts: &proof}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	sample := sampleRuntimeEnhancementControlClockLocked(store, clock)
	now := sample.at
	if runtimeTemporaryTargetClockLocked(store, now.UnixMilli()) != nil || store.versionLocked() != current.Scoped.ExpectedStateVersion ||
		!temporaryScopedGrantCoreCurrentWithFloorLocked(store, custody, now, sample.floor, sample.epoch) ||
		!temporaryScopedNativeCurrent(witness) || !temporaryScopedComparisonCurrent(comparison) ||
		!temporaryScopedFactsCurrentWithHistoryLocked(store, binding, *current.Scoped, facts, now.UnixMilli(), true) ||
		proof.VerifiedAtUnixMS >= facts.ObservationValidUntilUnixMS ||
		facts.Target.DNSValidUntilUnixMS != 0 && proof.VerifiedAtUnixMS >= facts.Target.DNSValidUntilUnixMS {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	value := RuntimeTemporaryTargetScopedContext{Grant: binding, Source: facts, Candidates: facts.Candidates}
	if !temporaryScopedComparisonValid(proof, value, reference, selected, now.UnixMilli()) || facts.ValidUntilUnixMS > proof.ValidUntilUnixMS {
		return zero, nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	value.VerifiedAddresses = []routing.TemporaryTargetVerifiedAddress{{Address: proof.DestinationIP,
		VerificationIdentitySHA256: proof.IdentitySHA256, VerifiedAtUnixMS: proof.VerifiedAtUnixMS, ValidUntilUnixMS: proof.ValidUntilUnixMS}}
	finished := clock()
	if finished.Before(now) || finished.UnixMilli() >= facts.ValidUntilUnixMS || !temporaryScopedNativeCurrent(witness) ||
		!temporaryScopedComparisonCurrent(comparison) || ctx.Err() != nil {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	if runtimeTemporaryTargetClockLocked(store, finished.UnixMilli()) != nil {
		return zero, nil, ErrRuntimeTemporaryTargetRouteSource
	}
	return RuntimeTemporaryTargetRouteContextResult{Scoped: &value, SourceStateVersion: store.versionLocked(),
		ConfigurationRevision: req.ExpectedConfigurationRevision, ResolvedAtUnixMS: now.UnixMilli(), SourceValidUntilUnixMS: facts.ValidUntilUnixMS}, custody, nil
}

// A committed grant may issue a NEW metadata-bound opaque lease, never renew
// an expired lease or consent. Current Core state, the slot, original record,
// configuration and publication all constrain that issuance.
func (s *Service) issueRuntimeTemporaryScopedCurrentGrant(ctx context.Context, req RuntimeTemporaryTargetRouteContextRequest,
	recordID, recordSHA, slotRevision string, publication RuntimeCatalogPublication, observation string, target routing.TargetIdentity,
	clock func() time.Time, newReviewLead time.Duration) (*RuntimeEnhancementExecutionLease, RuntimeTemporaryTargetRouteContextRequest, error) {
	store := s.stateStore()
	store.mu.Lock()
	if err := store.ensureWritableLocked(); err != nil {
		store.mu.Unlock()
		return nil, req, err
	}
	now := clock()
	catalog := store.runtimeCatalogAccepted
	if catalog == nil || catalog.Publication != publication || catalog.Catalog.Source.Profile.ID != req.ProfileID ||
		catalog.Catalog.Source.ConfigurationRevision != req.ExpectedConfigurationRevision ||
		now.UnixMilli() < runtimeEnhancementAuthorityClockFloorLocked(store) || runtimeTemporaryTargetClockLocked(store, now.UnixMilli()) != nil {
		store.mu.Unlock()
		return nil, req, ErrRuntimeTemporaryTargetRouteSource
	}
	var found *model.EnhancementGrantRecord
	if grants := store.state.EnhancementGrants; grants != nil {
		for _, slot := range grants.Slots {
			if slot.ProfileID == req.ProfileID && slot.Record != nil && slot.Record.ID == recordID && slot.State == model.EnhancementGrantActive &&
				slot.Record.IdentitySHA256 == recordSHA && enhancementGrantSlotRevision(grants, store.version.Lineage, req.ProfileID, slot.ScopeSHA256) == slotRevision {
				if found != nil {
					store.mu.Unlock()
					return nil, req, ErrRuntimeTemporaryTargetRouteSource
				}
				found = slot.Record
			}
		}
	}
	if found == nil {
		store.mu.Unlock()
		return nil, req, ErrRuntimeTemporaryTargetRouteSource
	}
	reference := RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: store.versionLocked(),
		CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, ObservationReference: observation, Target: target,
		GrantRecordID: recordID, GrantRecordRevision: found.Revision, GrantRecordSHA256: recordSHA, GrantSlotRevision: slotRevision}
	if old := req.Scoped; old != nil && (validateRuntimeTemporaryTargetScopedReference(req) != nil ||
		old.ExpectedStateVersion.Lineage != reference.ExpectedStateVersion.Lineage || old.ExpectedStateVersion.Generation > reference.ExpectedStateVersion.Generation ||
		old.CatalogIdentitySHA256 != reference.CatalogIdentitySHA256 ||
		old.ObservationReference != observation || old.Target != target || old.GrantRecordID != recordID ||
		old.GrantRecordRevision != found.Revision || old.GrantRecordSHA256 != recordSHA || old.GrantSlotRevision != slotRevision) {
		store.mu.Unlock()
		return nil, req, ErrRuntimeTemporaryTargetRouteSource
	}
	store.mu.Unlock()
	current := req
	current.Scoped = &reference
	grant, err := s.issueRuntimeEnhancementExecutionForWindow(ctx, RuntimeEnhancementBindingRequest{ProfileID: req.ProfileID, RecordID: recordID,
		ExpectedStateVersion: reference.ExpectedStateVersion, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: reference.CatalogIdentitySHA256}, clock, newReviewLead)
	if err != nil || grant == nil || !grant.Current() {
		return nil, req, ErrRuntimeTemporaryTargetRouteSource
	}
	binding := grant.Binding()
	if binding.Publication != publication || binding.RecordID != recordID || binding.RecordRevision != reference.GrantRecordRevision ||
		binding.RecordSHA256 != recordSHA || binding.SlotRevision != slotRevision || binding.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return nil, req, ErrRuntimeTemporaryTargetRouteSource
	}
	return grant, current, nil
}
