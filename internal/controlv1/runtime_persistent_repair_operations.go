package controlv1

import (
	"context"
	"errors"
	"fmt"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

func persistentRepairScopeMessage(s rulerepair.PersistentRepairScope) *contractv1.RuntimePersistentRepairScope {
	return &contractv1.RuntimePersistentRepairScope{Domains: append([]string(nil), s.Domains...), DomainSuffixes: append([]string(nil), s.DomainSuffixes...), AddressPrefixes: append([]string(nil), s.AddressPrefixes...), AddressProviders: append([]string(nil), s.AddressProviders...)}
}
func persistentRepairReviewMessage(r rulerepair.PersistentRepairPreview) *contractv1.RuntimePersistentRepairReview {
	index := uint32(r.OriginalRuleIndex)
	return &contractv1.RuntimePersistentRepairReview{Scope: persistentRepairScopeMessage(r.Scope), VerifiedTarget: runtimeTargetIdentityMessage(r.Target.Identity), VerifiedAddress: r.Target.Address,
		ProfileId: r.ProfileID, ConfigurationRevision: r.ConfigurationRevision, SelectedPath: r.Path, OriginalRuleIndex: &index, OriginalRuleFingerprint: r.OriginalRuleFingerprint,
		SourceBindingSha256: r.SourceBindingSHA256, SourceProposalIdentity: r.SourceProposalIdentity, FailureIdentity: r.FailureIdentity, ComparisonIdentity: r.ComparisonIdentity, EvidenceKind: r.EvidenceKind, VerifiedLayer: r.VerifiedLayer,
		VerifiedAtUnixMs: r.VerifiedAtUnixMS, CreatedAtUnixMs: r.CreatedAtUnixMS, ReviewUntilUnixMs: r.ReviewUntilUnixMS, ScopeExpanded: r.ScopeExpanded, NewConnectionsOnly: r.NewConnectionsOnly, BusinessCompletion: r.BusinessCompletion, IdentitySha256: r.IdentitySHA256}
}
func persistentRepairStateMessage(s string) contractv1.RuntimePersistentRepairState {
	return map[string]contractv1.RuntimePersistentRepairState{
		appservice.RuntimePersistentRepairEnabled:     contractv1.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED,
		appservice.RuntimePersistentRepairDisabled:    contractv1.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED,
		appservice.RuntimePersistentRepairNeedsReview: contractv1.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_NEEDS_REVIEW,
		appservice.RuntimePersistentRepairRevoked:     contractv1.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED}[s]
}
func persistentRepairExecutionMessage(s appservice.RuntimePersistentRepairExecutionStatus) *contractv1.RuntimePersistentRepairExecutionStatus {
	return &contractv1.RuntimePersistentRepairExecutionStatus{State: s.State, ReasonCode: s.ReasonCode, ObservedAtUnixMs: s.ObservedAtUnixMS, SnapshotSha256: s.SnapshotSHA256, SnapshotGeneration: s.SnapshotGeneration,
		CollectionEpoch: s.CollectionEpoch, CollectionSha256: s.CollectionSHA256, OwnerEpoch: s.OwnerEpoch, RecordId: s.RecordID, RecordRevision: s.RecordRevision, RecordSha256: s.RecordSHA256, ExecutionSha256: s.ExecutionSHA256}
}
func (e *Executor) executeReadRuntimePersistentRepairs(ctx context.Context, request *contractv1.ReadRuntimePersistentRepairsRequest) (*contractv1.ExecuteResponse, error) {
	if request == nil || request.GetProfileId() == "" {
		return nil, invalidRuntimeHostArgument("profile is required", "read_runtime_persistent_repairs.profile_id")
	}
	if e.RefreshScopedPersistentRepairs != nil {
		if _, err := e.Service.ReadRuntimePersistentRepairs(ctx, request.GetProfileId()); err != nil {
			return nil, persistentRepairExecutionError(err, "read_runtime_persistent_repairs")
		}
		e.refreshScopedPersistentRepairs(ctx, request.GetProfileId())
	}
	var value appservice.RuntimePersistentRepairReadResult
	var err error
	if reader, ok := e.TemporaryTargetReader.(appservice.RuntimePersistentRepairScopedExecutionReader); ok {
		value, err = e.Service.ReadRuntimePersistentRepairsWithScopedExecution(ctx, request.GetProfileId(), reader)
	} else {
		reader, _ := e.TemporaryTargetReader.(appservice.RuntimePersistentRepairExecutionReader)
		value, err = e.Service.ReadRuntimePersistentRepairsWithExecution(ctx, request.GetProfileId(), reader)
	}
	if err != nil {
		return nil, persistentRepairExecutionError(err, "read_runtime_persistent_repairs")
	}
	version, err := stateVersionMessage(value.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	result := &contractv1.ReadRuntimePersistentRepairsResponse{ProfileId: value.ProfileID, SourceStateVersion: version, ConfigurationRevision: value.ConfigurationRevision, CollectionRevision: value.CollectionRevision, CollectionEpoch: value.Epoch, ObservedAtUnixMs: value.ObservedAtUnixMS, Complete: true}
	for _, stored := range value.Records {
		if stored.Scoped != nil {
			item := &contractv1.RuntimePersistentRepairRecord{RecordId: stored.RecordID(), RecordRevision: stored.Revision, RecordSha256: stored.RecordSHA256(), SavedRecordRevision: stored.SavedRevision(),
				SavedAtUnixMs: stored.SavedAtUnixMS(), ChangedAtUnixMs: stored.ChangedAtUnixMS, State: persistentRepairStateMessage(stored.State), Scoped: scopedPersistentRecordMessage(stored.Scoped), ExecutionStatus: persistentRepairExecutionMessage(value.ExecutionStatuses[stored.RecordID()])}
			for _, use := range stored.ScopedRecentUses {
				item.ScopedRecentUses = append(item.ScopedRecentUses, scopedPersistentUseMessage(use))
			}
			result.Records = append(result.Records, item)
			continue
		}
		r := stored.Record
		item := &contractv1.RuntimePersistentRepairRecord{RecordId: r.ID, RecordRevision: stored.Revision, RecordSha256: r.IdentitySHA256, SavedRecordRevision: r.Revision, SavedAtUnixMs: r.SavedAtUnixMS, ChangedAtUnixMs: stored.ChangedAtUnixMS, State: persistentRepairStateMessage(stored.State), Reviewed: persistentRepairReviewMessage(r.Reviewed), ExecutionStatus: persistentRepairExecutionMessage(value.ExecutionStatuses[r.ID])}
		for _, use := range stored.RecentUses {
			item.RecentUses = append(item.RecentUses, runtimeTargetEventMessage(use.Event))
		}
		result.Records = append(result.Records, item)
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ReadRuntimePersistentRepairs{ReadRuntimePersistentRepairs: result}}, nil
}
func (e *Executor) executePreviewRuntimePersistentRepair(ctx context.Context, request *contractv1.PreviewRuntimePersistentRepairRequest) (*contractv1.ExecuteResponse, error) {
	const field = "preview_runtime_persistent_repair"
	if request != nil && (request.Scoped != nil || request.ComparisonReference != "") {
		return e.executePreviewRuntimeScopedPersistentRepair(ctx, request)
	}
	// Current persistent consent is independently reviewed from the scoped
	// original Native source. Historical PathRef/observation DTOs cannot create
	// fresh execution authority, even after a new enhancement grant is confirmed.
	return nil, invalidRuntimeHostArgument("current scoped source and independent persistent review are required; historical path consent cannot be reused", field)
}

func (e *Executor) executePreviewRuntimeScopedPersistentRepair(ctx context.Context, request *contractv1.PreviewRuntimePersistentRepairRequest) (*contractv1.ExecuteResponse, error) {
	const field = "preview_runtime_persistent_repair.scoped"
	if request.Observation != nil || request.SelectedPath != nil || request.ComparisonIdentitySha256 != "" || request.PersistentPermissions == nil {
		return nil, invalidRuntimeHostArgument("scoped durable review cannot borrow legacy observation/path/comparison or implicit permissions", field)
	}
	current := appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: request.ProfileId,
		ExpectedConfigurationRevision: request.ExpectedConfigurationRevision}
	if ref := request.Scoped; ref != nil {
		version, err := modelStateVersion(ref.ExpectedStateVersion)
		if err != nil {
			return nil, invalidRuntimeHostArgument("expected source state is invalid", field)
		}
		target, err := modelRuntimeTargetIdentity(ref.Target)
		if err != nil {
			return nil, invalidRuntimeHostArgument("exact target is invalid", field)
		}
		current.Scoped = &appservice.RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: version, CatalogIdentitySHA256: ref.CatalogIdentitySha256,
			ObservationReference: ref.ObservationReference, Target: target, GrantRecordID: ref.GrantRecordId, GrantRecordRevision: ref.GrantRecordRevision,
			GrantRecordSHA256: ref.GrantRecordSha256, GrantSlotRevision: ref.GrantSlotRevision}
	}
	permissions := request.PersistentPermissions
	req := appservice.RuntimePersistentRepairPreviewRequest{Context: current,
		ExpectedCollectionRevision: request.ExpectedCollectionRevision, ComparisonReference: request.ComparisonReference, SelectedCandidateReference: request.SelectedCandidateReference,
		PersistentPermissions: &appservice.RuntimePersistentRepairScopedPermissionIntent{WithinOriginalGroup: permissions.WithinOriginalGroup, AllowSelectedOtherRoot: permissions.AllowSelectedOtherRoot, DirectToProxy: permissions.DirectToProxy, ProxyToDirect: permissions.ProxyToDirect}}
	if s := request.Scope; s != nil {
		req.Scope = &rulerepair.PersistentRepairScope{Domains: append([]string(nil), s.Domains...), DomainSuffixes: append([]string(nil), s.DomainSuffixes...), AddressPrefixes: append([]string(nil), s.AddressPrefixes...), AddressProviders: append([]string(nil), s.AddressProviders...)}
	}
	v, err := e.Service.PreviewRuntimePersistentRepair(ctx, req, e.TemporaryTargetReader)
	if err != nil {
		return nil, persistentRepairExecutionError(err, field)
	}
	state, err := stateVersionMessage(v.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	r := &contractv1.PreviewRuntimePersistentRepairResponse{ProfileId: v.ProfileID, SourceStateVersion: state, CollectionRevision: v.CollectionRevision, PreviewId: v.PreviewID, PreviewSha256: v.PreviewSHA256, ValidUntilUnixMs: v.ValidUntilUnixMS, Scoped: scopedPersistentReviewMessage(v.Scoped)}
	for _, p := range v.PotentialPriorityChanges {
		r.PotentialPriorityChanges = append(r.PotentialPriorityChanges, persistentRepairPriorityChangeMessage(p))
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_PreviewRuntimePersistentRepair{PreviewRuntimePersistentRepair: r}}, nil
}

func persistentRepairPriorityChangeMessage(p appservice.RuntimePersistentRepairPriorityReview) *contractv1.RuntimePersistentRepairPriorityChange {
	r := &contractv1.RuntimePersistentRepairPriorityChange{RecordId: p.RecordID, RecordRevision: p.Revision, RecordSha256: p.RecordSHA256}
	if p.Scoped != nil {
		r.Scope = persistentRepairScopeMessage(p.Scoped.Scope)
		r.Scoped = scopedPersistentReviewMessage(p.Scoped)
	} else {
		r.Scope = persistentRepairScopeMessage(p.Scope)
		r.SelectedPath = p.Path
	}
	return r
}
func persistentRepairExecutionError(err error, field string) error {
	switch {
	case errors.Is(err, appservice.ErrRuntimePersistentRepairConflict), errors.Is(err, appservice.ErrRuntimePersistentRepairPreview), errors.Is(err, rulerepair.ErrPersistentRepairNeedsReview):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "persistent repair changed or review expired; review again", field: field}
	case errors.Is(err, appservice.ErrRuntimePersistentRepairCapacity):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "persistent repair capacity is exhausted", field: field}
	case errors.Is(err, rulerepair.ErrInput):
		return invalidRuntimeHostArgument("persistent repair scope is invalid", field)
	case errors.Is(err, rulerepair.ErrEvidence), errors.Is(err, rulerepair.ErrFence), errors.Is(err, rulerepair.ErrDenied), errors.Is(err, rulerepair.ErrExpired):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "persistent repair needs current observed target and native comparison", field: field}
	default:
		return temporaryTargetExecutionError(err, field)
	}
}
func runtimePersistentRepairMutationMessage(value *appservice.RuntimePersistentRepairMutationResult) *contractv1.RuntimePersistentRepairMutationResult {
	if value == nil {
		return nil
	}
	return &contractv1.RuntimePersistentRepairMutationResult{ProfileId: value.ProfileID, RecordId: value.RecordID, RecordRevision: value.RecordRevision, RecordSha256: value.RecordSHA256, CollectionRevision: value.CollectionRevision, CollectionEpoch: value.Epoch, State: persistentRepairStateMessage(value.State)}
}
func persistentRepairMutationResponse(ref *contractv1.MutationRef, outcome *appservice.CoreMutationOutcome, profileID string) (*contractv1.ExecuteResponse, error) {
	if outcome.PersistentRepair == nil || outcome.PersistentRepair.ProfileID != profileID {
		return nil, fmt.Errorf("Core persistent repair receipt is missing or mismatched")
	}
	receipt, err := mutationReceipt(ref, outcome)
	if err != nil {
		return nil, err
	}
	result := &contractv1.RuntimePersistentRepairMutationResponse{ProfileId: profileID, Mutation: receipt, Result: runtimePersistentRepairMutationMessage(outcome.PersistentRepair)}
	if ref.Operation == contractv1.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR {
		return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ApplyRuntimePersistentRepair{ApplyRuntimePersistentRepair: result}}, nil
	}
	if ref.Operation == contractv1.Operation_OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED {
		return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_SetRuntimePersistentRepairEnabled{SetRuntimePersistentRepairEnabled: result}}, nil
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_RevokeRuntimePersistentRepair{RevokeRuntimePersistentRepair: result}}, nil
}
