package appservice

import (
	"context"
	"encoding/json"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func (s *Service) PreviewRuntimeScopedTemporaryTargetRoute(ctx context.Context, req RuntimeTemporaryTargetRoutePreviewRequest,
	reader RuntimeTemporaryTargetScopedPrepareReader) (RuntimeTemporaryTargetRoutePreview, error) {
	return s.previewRuntimeScopedTemporaryTargetRoute(ctx, req, reader, time.Now)
}

func (s *Service) previewRuntimeScopedTemporaryTargetRoute(ctx context.Context, req RuntimeTemporaryTargetRoutePreviewRequest,
	reader RuntimeTemporaryTargetScopedPrepareReader, clock func() time.Time) (RuntimeTemporaryTargetRoutePreview, error) {
	var zero RuntimeTemporaryTargetRoutePreview
	lifetime, err := routing.TemporaryTargetRouteLifetimeMS(req.DurationSeconds)
	if err != nil || !validConfigurationRevision(req.ExpectedSlotRevision) || req.SelectedPath != nil ||
		req.VerifiedComparisonIdentitySHA256 != "" || req.SelectedCandidateReference != "" && !runtimeCatalogBoundedText(req.SelectedCandidateReference, 256) ||
		req.ComparisonReference != "" && (req.SelectedCandidateReference == "" || !runtimeCatalogBoundedText(req.ComparisonReference, 256)) {
		return zero, ErrRuntimeTemporaryTargetRoutePreview
	}
	var resolved RuntimeTemporaryTargetRouteContextResult
	var custody *runtimeTemporaryTargetScopedPreviewLease
	if req.ComparisonReference != "" {
		resolved, custody, err = s.resolveRuntimeScopedTemporaryTargetComparison(ctx, req.Context, req.ComparisonReference, req.SelectedCandidateReference, reader, clock)
	} else {
		resolved, custody, err = s.resolveRuntimeScopedTemporaryTargetRouteContext(ctx, req.Context, reader, clock, "")
	}
	if err != nil {
		return zero, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	clockSample := sampleRuntimeEnhancementControlClockLocked(store, clock)
	currentTime := clockSample.at
	now := currentTime.UnixMilli()
	if err := runtimeTemporaryTargetClockLocked(store, now); err != nil {
		return zero, err
	}
	if err := store.ensureWritableLocked(); err != nil {
		return zero, err
	}
	if !temporaryScopedGrantCoreCurrentWithFloorLocked(store, custody, currentTime, clockSample.floor, clockSample.epoch) || !temporaryScopedNativeCurrent(custody.Witness) ||
		now < resolved.ResolvedAtUnixMS || now >= resolved.SourceValidUntilUnixMS || ctx.Err() != nil {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	target := custody.Request.Scoped.Target
	slot := runtimeTemporaryTargetSlotRevision(store.state.RuntimeTemporaryTargetRoutes, store.version.Lineage, req.Context.ProfileID, target)
	if slot != req.ExpectedSlotRevision {
		return zero, ErrRuntimeTemporaryTargetRouteConflict
	}
	value := cloneRuntimeTemporaryTargetScopedContext(*resolved.Scoped)
	if custody.ComparisonFacts != nil {
		proof := *custody.ComparisonFacts
		if !temporaryScopedComparisonCurrent(custody.Comparison) || !temporaryScopedComparisonValid(proof, value, req.ComparisonReference, req.SelectedCandidateReference, now) {
			return zero, ErrRuntimeTemporaryTargetRouteObservation
		}
		value.VerifiedAddresses = []routing.TemporaryTargetVerifiedAddress{{Address: proof.DestinationIP, VerificationIdentitySHA256: proof.IdentitySHA256,
			VerifiedAtUnixMS: proof.VerifiedAtUnixMS, ValidUntilUnixMS: proof.ValidUntilUnixMS}}
	}
	result := RuntimeTemporaryTargetRoutePreview{ProfileID: req.Context.ProfileID, SourceStateVersion: resolved.SourceStateVersion,
		SlotRevision: slot, DurationSeconds: uint32(lifetime / 1000), AppliesToNewConnections: true, Scoped: &value}
	if routes := store.state.RuntimeTemporaryTargetRoutes; routes != nil {
		for _, item := range routes.Records {
			if item.State == RuntimeTemporaryTargetActive && temporaryStoredProfileID(item) == req.Context.ProfileID && temporaryStoredTarget(item) == target {
				result.ReplacesRecordID, result.ReplacesRecordRevision = temporaryStoredRecordID(item), item.Revision
			}
		}
	}
	if req.SelectedCandidateReference == "" {
		return result, nil
	}
	for _, candidate := range value.Candidates {
		if candidate.CandidateReference == req.SelectedCandidateReference {
			selected := candidate
			value.SelectedCandidate = &selected
			break
		}
	}
	if value.SelectedCandidate == nil {
		return zero, routing.ErrNoCandidateScope
	}
	if result.ReplacesRecordID == "" && runtimeTemporaryTargetActiveCount(store.state.RuntimeTemporaryTargetRoutes) >= runtimeTemporaryTargetActiveLimit {
		return zero, ErrRuntimeTemporaryTargetRouteCapacity
	}
	for id, lease := range store.runtimeTemporaryTargetPreviews {
		if now >= lease.Preview.ValidUntilUnixMS {
			delete(store.runtimeTemporaryTargetPreviews, id)
		}
	}
	if len(store.runtimeTemporaryTargetPreviews) >= runtimeTemporaryTargetPreviewLimit {
		return zero, ErrRuntimeTemporaryTargetRouteCapacity
	}
	result.ValidUntilUnixMS = min(now+30_000, resolved.SourceValidUntilUnixMS)
	if custody.ComparisonFacts != nil {
		result.ValidUntilUnixMS = min(result.ValidUntilUnixMS, custody.ComparisonFacts.ValidUntilUnixMS)
	}
	completed := clock()
	if completed.Before(currentTime) || completed.UnixMilli() >= result.ValidUntilUnixMS || ctx.Err() != nil {
		return zero, ErrRuntimeTemporaryTargetRoutePreview
	}
	if err := runtimeTemporaryTargetClockLocked(store, completed.UnixMilli()); err != nil {
		return zero, err
	}
	id, err := freshRuntimeTemporaryTargetID("ttrp1:")
	if err != nil {
		return zero, err
	}
	result.PreviewID = id
	b, err := json.Marshal(result)
	if err != nil {
		return zero, err
	}
	result.PreviewSHA256 = "sha256:" + sha256Hex(b)
	retained := result
	copy := cloneRuntimeTemporaryTargetScopedContext(value)
	retained.Scoped = &copy
	if store.runtimeTemporaryTargetPreviews == nil {
		store.runtimeTemporaryTargetPreviews = map[string]runtimeTemporaryTargetPreviewLease{}
	}
	store.runtimeTemporaryTargetPreviews[id] = runtimeTemporaryTargetPreviewLease{Preview: retained, Request: custody.Request, CreatedAtUnixMS: completed.UnixMilli(), Scoped: custody}
	return result, nil
}

// The journal calls this again after the candidate business state is built,
// immediately before terminal persistence. It cannot refresh any custody or
// call Grant.Current while holding the same Core mutex.
func validateRuntimeTemporaryTargetFinalLeaseLocked(ctx context.Context, store *stateStore, lease runtimeTemporaryTargetPreviewLease, now time.Time, samples ...runtimeEnhancementControlClockSample) error {
	if len(samples) > 1 {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	if ctx.Err() != nil || now.UnixMilli() < lease.CreatedAtUnixMS || now.UnixMilli() >= lease.Preview.ValidUntilUnixMS {
		return ErrRuntimeTemporaryTargetRoutePreview
	}
	if lease.Scoped == nil {
		return nil
	}
	clockSample := runtimeEnhancementControlClockSample{at: now, floor: store.enhancementRuntimeClockUnixMS, epoch: runtimeEnhancementAuthorityClockEpochLocked(store)}
	if len(samples) == 1 {
		clockSample = samples[0]
	}
	if lease.Preview.Scoped == nil || clockSample.at != now || !temporaryScopedGrantCoreCurrentWithFloorLocked(store, lease.Scoped, now, clockSample.floor, clockSample.epoch) ||
		!temporaryScopedNativeCurrent(lease.Scoped.Witness) || !temporaryScopedFactsCurrentWithHistoryLocked(store, lease.Preview.Scoped.Grant,
		*lease.Request.Scoped, lease.Preview.Scoped.Source, now.UnixMilli(), lease.Scoped.ComparisonFacts != nil) {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	if lease.Scoped.ComparisonFacts != nil && (lease.Preview.Scoped.SelectedCandidate == nil || !temporaryScopedComparisonCurrent(lease.Scoped.Comparison) ||
		!temporaryScopedComparisonValid(*lease.Scoped.ComparisonFacts, *lease.Preview.Scoped, lease.Scoped.ComparisonFacts.ComparisonReference,
			lease.Preview.Scoped.SelectedCandidate.CandidateReference, now.UnixMilli())) {
		return ErrRuntimeTemporaryTargetRouteSource
	}
	return nil
}

func applyRuntimeTemporaryTargetScopedLocked(ctx context.Context, store *stateStore, state *stateFile, payload applyRuntimeTemporaryTargetMutationPayload,
	lease runtimeTemporaryTargetPreviewLease, now time.Time, samples ...runtimeEnhancementControlClockSample) (json.RawMessage, *mutationRejection, bool) {
	reject := func(err error) (json.RawMessage, *mutationRejection, bool) {
		return nil, &mutationRejection{code: "conflict", message: err.Error()}, true
	}
	if lease.Scoped == nil || lease.Preview.Scoped == nil || lease.Preview.Scoped.SelectedCandidate == nil || lease.Request.Scoped == nil ||
		lease.Preview.SelectedPath != nil || lease.Preview.ProfileID != payload.ProfileID || lease.Preview.PreviewSHA256 != payload.PreviewSHA256 || lease.Preview.SlotRevision != payload.ExpectedSlotRevision {
		return reject(ErrRuntimeTemporaryTargetRoutePreview)
	}
	if err := runtimeTemporaryTargetClockLocked(store, now.UnixMilli()); err != nil {
		return reject(err)
	}
	if err := validateRuntimeTemporaryTargetFinalLeaseLocked(ctx, store, lease, now, samples...); err != nil {
		return reject(err)
	}
	target := lease.Request.Scoped.Target
	if runtimeTemporaryTargetSlotRevision(state.RuntimeTemporaryTargetRoutes, store.version.Lineage, payload.ProfileID, target) != payload.ExpectedSlotRevision {
		return reject(ErrRuntimeTemporaryTargetRouteConflict)
	}
	value := cloneRuntimeTemporaryTargetRoutes(state.RuntimeTemporaryTargetRoutes)
	if value == nil {
		value = &runtimeTemporaryTargetRouteState{SchemaVersion: runtimeTemporaryTargetStateSchema, Epoch: 1, ClockUnixMS: now.UnixMilli(), Records: []RuntimeTemporaryTargetRouteStoredRecord{}}
	}
	for i, r := range value.Records {
		if r.State == RuntimeTemporaryTargetActive && temporaryStoredProfileID(r) == payload.ProfileID && temporaryStoredTarget(r) == target {
			if err := terminateRuntimeTemporaryTargetRecord(value, i, RuntimeTemporaryTargetRevoked, now.UnixMilli()); err != nil {
				return reject(err)
			}
		}
	}
	if runtimeTemporaryTargetActiveCount(value) >= runtimeTemporaryTargetActiveLimit {
		return reject(ErrRuntimeTemporaryTargetRouteCapacity)
	}
	revision, err := nextRuntimeTemporaryTargetEpoch(value)
	if err != nil {
		return reject(err)
	}
	id, err := freshRuntimeTemporaryTargetID("ttr1:")
	if err != nil {
		return reject(err)
	}
	lifetime, err := routing.TemporaryTargetRouteLifetimeMS(lease.Preview.DurationSeconds)
	if err != nil {
		return reject(err)
	}
	record := RuntimeTemporaryTargetScopedRecord{SchemaVersion: 1, RecordID: id, Revision: revision, ProfileID: payload.ProfileID,
		CreatedAtUnixMS: now.UnixMilli(), ExpiresAtUnixMS: now.UnixMilli() + lifetime, Source: cloneRuntimeTemporaryTargetScopedContext(*lease.Preview.Scoped)}
	// Retain only the reviewed selected branch in durable metadata. All other
	// candidates remain bounded private preparation, not a global durable pool.
	record.Source.Candidates = []RuntimeTemporaryTargetScopedCandidate{*record.Source.SelectedCandidate}
	record.Source.Source.Candidates = []RuntimeTemporaryTargetScopedCandidate{*record.Source.SelectedCandidate}
	record.IdentitySHA256 = temporaryScopedRecordDigest(record)
	stored := RuntimeTemporaryTargetRouteStoredRecord{Scoped: &record, Revision: revision, State: RuntimeTemporaryTargetActive, ChangedAtUnixMS: now.UnixMilli()}
	value.Records = append(value.Records, stored)
	value.ClockUnixMS = now.UnixMilli()
	pruneRuntimeTemporaryTargetHistory(value)
	state.RuntimeTemporaryTargetRoutes = value
	return runtimeTemporaryTargetMutationResultBytes(state, store.version.Lineage, stored)
}
