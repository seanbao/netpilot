package appservice

import (
	"context"
	"encoding/json"
	"reflect"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

type runtimePersistentRepairScopedPreviewLease struct {
	Custody    *runtimeTemporaryTargetScopedPreviewLease
	Comparison RuntimeTemporaryTargetScopedComparisonWitness
	Source     RuntimePersistentRepairScopedSourceWitness
	Facts      rulerepair.ScopedPersistentRepairSourceFacts
	Reviewed   rulerepair.ScopedPersistentRepairPreview
}

func persistentScopedNativeCurrent(w interface{ NativeCurrent() bool }) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return w != nil && w.NativeCurrent()
}
func persistentScopedClone[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}
func persistentScopedPermissions(v *RuntimePersistentRepairScopedPermissionIntent) (r rulerepair.ScopedPersistentRepairPermissions, ok bool) {
	if v == nil || v.WithinOriginalGroup == nil || v.AllowSelectedOtherRoot == nil || v.DirectToProxy == nil || v.ProxyToDirect == nil {
		return r, false
	}
	return rulerepair.ScopedPersistentRepairPermissions{WithinOriginalGroup: *v.WithinOriginalGroup, AllowSelectedOtherRoot: *v.AllowSelectedOtherRoot, DirectToProxy: *v.DirectToProxy, ProxyToDirect: *v.ProxyToDirect}, true
}
func persistentScopedRule(r RuntimeCatalogNativeRule) rulerepair.ScopedPersistentRuleAnchor {
	return rulerepair.ScopedPersistentRuleAnchor{BindingOrdinal: r.BindingOrdinal, RuleSpace: r.RuleSpace, RuleIndex: r.RuleIndex, RuleFingerprint: r.RuleFingerprint, ResolutionKind: r.ResolutionKind, OriginalAdapter: r.OriginalAdapter, Disposition: string(r.Disposition)}
}
func persistentScopedEvidence(v RuntimeTemporaryTargetScopedComparisonFacts) rulerepair.ScopedPersistentRepairEvidence {
	return rulerepair.ScopedPersistentRepairEvidence{IdentitySHA256: v.IdentitySHA256, ComparisonReference: v.ComparisonReference, ManualAuthorizationReference: v.ManualAuthorizationReference, ObservationReference: v.ObservationReference, AttemptReference: v.AttemptReference, OriginalCandidateReference: v.OriginalCandidateReference, SelectedCandidateReference: v.SelectedCandidateReference, Target: rulerepair.Target{Identity: v.Target, Address: v.DestinationIP}, Original: v.Original, Selected: v.Selected, HTTP: v.HTTP, VerifiedAtUnixMS: v.VerifiedAtUnixMS, ValidUntilUnixMS: v.ValidUntilUnixMS}
}

func (s *Service) previewRuntimeScopedPersistentRepair(ctx context.Context, req RuntimePersistentRepairPreviewRequest, reader RuntimeTemporaryTargetRouteAuthorityReader, clock func() time.Time) (RuntimePersistentRepairPreview, error) {
	var zero RuntimePersistentRepairPreview
	permissions, present := persistentScopedPermissions(req.PersistentPermissions)
	prepare, prepareOK := reader.(RuntimeTemporaryTargetScopedPrepareReader)
	_, compareOK := reader.(RuntimeTemporaryTargetScopedComparisonReader)
	sourcePort, sourceOK := reader.(RuntimePersistentRepairScopedSourceReader)
	if !present || !prepareOK || !compareOK || !sourceOK || !validConfigurationRevision(req.ExpectedCollectionRevision) || req.ComparisonIdentitySHA256 != "" || req.SelectedPath != (model.PathRef{}) || !runtimeCatalogBoundedText(req.ComparisonReference, 256) || !runtimeCatalogBoundedText(req.SelectedCandidateReference, 256) {
		return zero, ErrRuntimePersistentRepairPreview
	}
	resolved, custody, err := s.resolveRuntimeScopedTemporaryTargetComparison(ctx, req.Context, req.ComparisonReference, req.SelectedCandidateReference, prepare, clock)
	if err != nil {
		return zero, err
	}
	comparison := custody.Comparison
	if comparison == nil || !persistentScopedNativeCurrent(comparison) {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	evidence := persistentScopedClone(comparison.Facts())
	if !temporaryScopedComparisonValid(evidence, *resolved.Scoped, req.ComparisonReference, req.SelectedCandidateReference, clock().UnixMilli()) {
		return zero, ErrRuntimeTemporaryTargetRouteObservation
	}
	source, err := sourcePort.ReadRuntimePersistentRepairScopedSource(ctx, RuntimePersistentRepairScopedSourceRequest{Preparation: custody.Witness, Comparison: comparison, SelectedCandidateReference: req.SelectedCandidateReference})
	if err != nil || source == nil || source.Preparation() != custody.Witness || source.Comparison() != comparison || !persistentScopedNativeCurrent(source) {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	facts := persistentScopedClone(source.Facts())
	if _, err := rulerepair.ValidateScopedPersistentRepairSource(facts); err != nil {
		return zero, err
	}
	b := custody.Grant.Binding()
	if facts.ProfileID != b.ProfileID || facts.ConfigurationRevision != b.ConfigurationRevision || facts.ProfileContentSHA256 != b.ProfileContentSHA256 || facts.Rule != persistentScopedRule(resolved.Scoped.Source.Rule) || facts.ScopeSnapshot.ArtifactSHA256 != b.Publication.ArtifactSHA256 || facts.OriginalCandidateReference != resolved.Scoped.Source.OriginalCandidateReference || facts.SelectedCandidateReference != req.SelectedCandidateReference {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	clockSample := sampleRuntimeEnhancementControlClockLocked(store, clock)
	now := clockSample.at
	if err := runtimePersistentRepairClockLocked(store, now.UnixMilli()); err != nil {
		return zero, err
	}
	if err := store.ensureWritableLocked(); err != nil {
		return zero, err
	}
	if req.ExpectedCollectionRevision != runtimePersistentRepairRevision(store.state.RuntimePersistentRepairs, store.version.Lineage) {
		return zero, ErrRuntimePersistentRepairConflict
	}
	if !temporaryScopedGrantCoreCurrentWithFloorLocked(store, custody, now, clockSample.floor, clockSample.epoch) || !temporaryScopedNativeCurrent(custody.Witness) || !persistentScopedNativeCurrent(comparison) || !persistentScopedNativeCurrent(source) || ctx.Err() != nil {
		return zero, ErrRuntimeTemporaryTargetRouteSource
	}
	scope, err := rulerepair.ExactPersistentRepairScope(rulerepair.Target{Identity: evidence.Target, Address: evidence.DestinationIP})
	if err != nil {
		return zero, err
	}
	if req.Scope != nil {
		scope = *req.Scope
	}
	review, err := rulerepair.BuildScopedPersistentRepairPreview(facts, persistentScopedEvidence(evidence), scope, permissions, now.UnixMilli())
	if err != nil {
		return zero, err
	}
	result := RuntimePersistentRepairPreview{ProfileID: b.ProfileID, SourceStateVersion: store.versionLocked(), CollectionRevision: req.ExpectedCollectionRevision, Scoped: &review, ValidUntilUnixMS: min(review.ReviewUntilUnixMS, resolved.SourceValidUntilUnixMS), PotentialPriorityChanges: []RuntimePersistentRepairPriorityReview{}}
	active := 0
	if v := store.state.RuntimePersistentRepairs; v != nil {
		for _, item := range v.Records {
			if item.State != RuntimePersistentRepairRevoked {
				active++
			}
			if item.State != RuntimePersistentRepairEnabled || item.ProfileID() != b.ProfileID {
				continue
			}
			if item.Scoped != nil {
				r := item.Scoped.Reviewed
				if r.Rule.RuleSpace == review.Rule.RuleSpace && r.Rule.RuleIndex == review.Rule.RuleIndex && r.Rule.RuleFingerprint == review.Rule.RuleFingerprint {
					copy := r
					result.PotentialPriorityChanges = append(result.PotentialPriorityChanges, RuntimePersistentRepairPriorityReview{RecordID: item.RecordID(), Revision: item.Revision, RecordSHA256: item.RecordSHA256(), Scoped: &copy})
				}
			} else {
				r := item.Record.Reviewed
				if review.Rule.RuleSpace == "main" && uint32(r.OriginalRuleIndex) == review.Rule.RuleIndex && r.OriginalRuleFingerprint == review.Rule.RuleFingerprint {
					result.PotentialPriorityChanges = append(result.PotentialPriorityChanges, RuntimePersistentRepairPriorityReview{RecordID: item.RecordID(), Revision: item.Revision, RecordSHA256: item.RecordSHA256(), Scope: r.Scope, Path: r.Path})
				}
			}
		}
	}
	if active >= runtimePersistentRepairActiveLimit {
		return zero, ErrRuntimePersistentRepairCapacity
	}
	finished := clock()
	if finished.Before(now) || finished.UnixMilli() >= result.ValidUntilUnixMS || !persistentScopedNativeCurrent(source) || ctx.Err() != nil {
		return zero, ErrRuntimePersistentRepairPreview
	}
	for id, p := range store.runtimePersistentRepairPreviews {
		if finished.UnixMilli() >= p.Preview.ValidUntilUnixMS {
			delete(store.runtimePersistentRepairPreviews, id)
		}
	}
	if len(store.runtimePersistentRepairPreviews) >= runtimePersistentRepairPreviewLimit {
		return zero, ErrRuntimePersistentRepairCapacity
	}
	result.PreviewID, err = freshRuntimeTemporaryTargetID("prp1:")
	if err != nil {
		return zero, err
	}
	result.PreviewSHA256 = "sha256:" + sha256Hex(mustPersistentScopedJSON(result))
	result = persistentScopedClone(result)
	if store.runtimePersistentRepairPreviews == nil {
		store.runtimePersistentRepairPreviews = map[string]runtimePersistentRepairPreviewLease{}
	}
	store.runtimePersistentRepairPreviews[result.PreviewID] = runtimePersistentRepairPreviewLease{Preview: result, CreatedAtUnixMS: now.UnixMilli(), Scoped: &runtimePersistentRepairScopedPreviewLease{Custody: custody, Comparison: comparison, Source: source, Facts: facts, Reviewed: review}}
	return persistentScopedClone(result), nil
}
func mustPersistentScopedJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func (s *Service) applyRuntimeScopedPersistentRepairMutation(ctx context.Context, state *stateFile, p applyRuntimePersistentRepairPayload, retained runtimePersistentRepairPreviewLease, now time.Time, samples ...runtimeEnhancementControlClockSample) (json.RawMessage, *mutationRejection, bool) {
	reject := func(err error) (json.RawMessage, *mutationRejection, bool) {
		return nil, &mutationRejection{code: "conflict", message: err.Error()}, true
	}
	if len(samples) > 1 {
		return reject(ErrRuntimeTemporaryTargetRouteSource)
	}
	store := s.stateStore()
	lease := retained.Scoped
	if p.AcknowledgePersistent == nil || !*p.AcknowledgePersistent || lease == nil || retained.Preview.ProfileID != p.ProfileID || retained.Preview.PreviewSHA256 != p.PreviewSHA256 || retained.Preview.CollectionRevision != p.ExpectedCollectionRevision || now.UnixMilli() < retained.CreatedAtUnixMS || now.UnixMilli() >= retained.Preview.ValidUntilUnixMS || len(retained.Preview.PotentialPriorityChanges) > 0 && !p.AcknowledgePriority {
		return reject(ErrRuntimePersistentRepairPreview)
	}
	if err := runtimePersistentRepairClockLocked(store, now.UnixMilli()); err != nil {
		return reject(err)
	}
	clockSample := runtimeEnhancementControlClockSample{at: now, floor: store.enhancementRuntimeClockUnixMS, epoch: runtimeEnhancementAuthorityClockEpochLocked(store)}
	if len(samples) == 1 {
		clockSample = samples[0]
	}
	if clockSample.at != now || !temporaryScopedGrantCoreCurrentWithFloorLocked(store, lease.Custody, now, clockSample.floor, clockSample.epoch) || !temporaryScopedNativeCurrent(lease.Custody.Witness) || !persistentScopedNativeCurrent(lease.Comparison) || !persistentScopedNativeCurrent(lease.Source) || !reflect.DeepEqual(lease.Facts, persistentScopedClone(lease.Source.Facts())) || ctx.Err() != nil {
		return reject(ErrRuntimeTemporaryTargetRouteSource)
	}
	if p.ExpectedCollectionRevision != runtimePersistentRepairRevision(state.RuntimePersistentRepairs, store.version.Lineage) {
		return reject(ErrRuntimePersistentRepairConflict)
	}
	v := cloneRuntimePersistentRepairs(state.RuntimePersistentRepairs)
	if v == nil {
		v = &runtimePersistentRepairState{Epoch: 1}
	}
	revision, err := nextPersistentRepairEpoch(v)
	if err != nil {
		return reject(err)
	}
	id, err := freshRuntimeTemporaryTargetID("prr1:")
	if err != nil {
		return reject(err)
	}
	record, err := rulerepair.CommitScopedPersistentRepair(lease.Reviewed, id, revision, true, p.AcknowledgeExpandedScope, now.UnixMilli())
	if err != nil {
		return reject(err)
	}
	publication := lease.Custody.Grant.Binding().Publication
	if err := appendRuntimeScopedPersistentRepair(state, record, store.version.Lineage, p.ExpectedCollectionRevision, RuntimePersistentRepairNativeBinding{OwnerEpoch: publication.OwnerEpoch, RuleRevision: publication.RuleRevision, ProxyRevision: publication.ProxyRevision}); err != nil {
		return reject(err)
	}
	return runtimePersistentRepairResultBytes(state, store.version.Lineage, RuntimePersistentRepairStoredRecord{Scoped: &record, Revision: revision, State: RuntimePersistentRepairEnabled})
}
