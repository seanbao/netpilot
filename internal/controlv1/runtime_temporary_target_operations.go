package controlv1

import (
	"context"
	"errors"
	"fmt"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

func (e *Executor) executeReadRuntimeTemporaryTargetRoute(ctx context.Context, request *contractv1.ReadRuntimeTemporaryTargetRouteRequest) (*contractv1.ExecuteResponse, error) {
	const prefix = "read_runtime_temporary_target_route"
	req := appservice.RuntimeTemporaryTargetRouteReadRequest{}
	switch selector := request.GetSelector().(type) {
	case *contractv1.ReadRuntimeTemporaryTargetRouteRequest_TargetSlot:
		if selector.TargetSlot == nil {
			return nil, invalidRuntimeHostArgument("target slot is missing", prefix)
		}
		target, err := modelRuntimeTargetIdentity(selector.TargetSlot.Target)
		if err != nil {
			return nil, invalidRuntimeHostArgument("target identity is invalid", prefix+".target_slot.target")
		}
		req.ProfileID, req.Target = selector.TargetSlot.ProfileId, &target
	case *contractv1.ReadRuntimeTemporaryTargetRouteRequest_Record:
		if selector.Record == nil || selector.Record.RecordId == "" {
			return nil, invalidRuntimeHostArgument("record identity is missing", prefix+".record")
		}
		req.ProfileID, req.RecordID = selector.Record.ProfileId, selector.Record.RecordId
	case *contractv1.ReadRuntimeTemporaryTargetRouteRequest_ProfileId:
		req.ProfileID = selector.ProfileId
	default:
		return nil, invalidRuntimeHostArgument("one selector is required", prefix)
	}
	if e.RefreshScopedTemporaryTargets != nil {
		// Validate the profile and reconcile actual expiry before invoking any
		// trusted installation work. The hook re-reads and authenticates its own
		// full cohort; this detached read is never passed as its authority.
		if _, err := e.Service.ReadRuntimeTemporaryTargetRoute(ctx, req); err != nil {
			return nil, temporaryTargetExecutionError(err, prefix)
		}
		e.refreshScopedTemporaryTargets(ctx, req.ProfileID)
	}
	var value appservice.RuntimeTemporaryTargetRouteReadResult
	var err error
	if reader, ok := e.TemporaryTargetReader.(appservice.RuntimeTemporaryTargetScopedExecutionReader); ok {
		value, err = e.Service.ReadRuntimeScopedTemporaryTargetRouteWithExecution(ctx, req, reader)
	} else {
		reader, _ := e.TemporaryTargetReader.(appservice.RuntimeTemporaryTargetExecutionReader)
		value, err = e.Service.ReadRuntimeTemporaryTargetRouteWithExecution(ctx, req, reader)
	}
	if err != nil {
		return nil, temporaryTargetExecutionError(err, prefix)
	}
	version, err := stateVersionMessage(value.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	response := &contractv1.ReadRuntimeTemporaryTargetRouteResponse{ProfileId: value.ProfileID, SourceStateVersion: version,
		ConfigurationRevision: value.ConfigurationRevision, SlotRevision: value.SlotRevision, TemporaryRoutesEpoch: value.Epoch, ObservedAtUnixMs: value.ObservedAtUnixMS, Complete: value.Complete}
	for _, stored := range value.Records {
		id := temporaryStoredRecordIdentity(stored)
		record, err := runtimeTemporaryTargetRecordMessage(stored, value.RecordSlotRevisions[id], value.ObservedAtUnixMS)
		if err != nil {
			return nil, err
		}
		record.ExecutionStatus = runtimeTemporaryTargetExecutionMessage(value.ExecutionStatuses[id])
		response.Records = append(response.Records, record)
	}
	if req.Target != nil && len(value.Records) == 0 {
		if value.EmptySlotExecutionStatus != nil {
			response.EmptySlotExecutionStatus = runtimeTemporaryTargetExecutionMessage(*value.EmptySlotExecutionStatus)
		}
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ReadRuntimeTemporaryTargetRoute{ReadRuntimeTemporaryTargetRoute: response}}, nil
}

func (e *Executor) executePreviewRuntimeTemporaryTargetRoute(ctx context.Context, request *contractv1.PreviewRuntimeTemporaryTargetRouteRequest) (*contractv1.ExecuteResponse, error) {
	const prefix = "preview_runtime_temporary_target_route"
	if request == nil {
		return nil, invalidRuntimeHostArgument("request is required", prefix)
	}
	if request.Scoped != nil || request.ComparisonReference != "" {
		return e.executePreviewRuntimeScopedTemporaryTargetRoute(ctx, request)
	}
	// Legacy observation epochs and a global PathRef never prove the freshly
	// confirmed scope permission required by this version. History can still be
	// read/revoked, but cannot create another compatible execution directive.
	return nil, invalidRuntimeHostArgument("a current scoped authorization reference is required", prefix+".scoped")
}

func (e *Executor) executePreviewRuntimeScopedTemporaryTargetRoute(ctx context.Context, request *contractv1.PreviewRuntimeTemporaryTargetRouteRequest) (*contractv1.ExecuteResponse, error) {
	const prefix = "preview_runtime_temporary_target_route.scoped"
	if request.Observation != nil || request.SelectedPath != nil || request.VerifiedComparisonIdentitySha256 != "" {
		return nil, invalidRuntimeHostArgument("scoped context cannot borrow legacy observation, path or comparison", prefix)
	}
	current := appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: request.ProfileId,
		ExpectedConfigurationRevision: request.ExpectedConfigurationRevision}
	if ref := request.Scoped; ref != nil {
		version, err := modelStateVersion(ref.ExpectedStateVersion)
		if err != nil {
			return nil, invalidRuntimeHostArgument("expected state version is invalid", prefix+".expected_state_version")
		}
		target, err := modelRuntimeTargetIdentity(ref.Target)
		if err != nil {
			return nil, invalidRuntimeHostArgument("observed target is invalid", prefix+".target")
		}
		current.Scoped = &appservice.RuntimeTemporaryTargetScopedContextReference{ExpectedStateVersion: version,
			CatalogIdentitySHA256: ref.CatalogIdentitySha256, ObservationReference: ref.ObservationReference, Target: target,
			GrantRecordID: ref.GrantRecordId, GrantRecordRevision: ref.GrantRecordRevision,
			GrantRecordSHA256: ref.GrantRecordSha256, GrantSlotRevision: ref.GrantSlotRevision}
	}
	reader, _ := e.TemporaryTargetReader.(appservice.RuntimeTemporaryTargetScopedPrepareReader)
	value, err := e.Service.PreviewRuntimeScopedTemporaryTargetRoute(ctx, appservice.RuntimeTemporaryTargetRoutePreviewRequest{
		Context:              current,
		ExpectedSlotRevision: request.ExpectedSlotRevision, SelectedCandidateReference: request.SelectedCandidateReference,
		ComparisonReference: request.ComparisonReference, DurationSeconds: request.DurationSeconds}, reader)
	if err != nil {
		return nil, temporaryTargetExecutionError(err, prefix)
	}
	sourceVersion, err := stateVersionMessage(value.SourceStateVersion)
	if err != nil {
		return nil, err
	}
	response := &contractv1.PreviewRuntimeTemporaryTargetRouteResponse{ProfileId: value.ProfileID, SourceStateVersion: sourceVersion,
		SlotRevision: value.SlotRevision, DurationSeconds: value.DurationSeconds, PreviewId: value.PreviewID,
		PreviewSha256: value.PreviewSHA256, PreviewValidUntilUnixMs: value.ValidUntilUnixMS,
		ReplacesRecordId: value.ReplacesRecordID, ReplacesRecordRevision: value.ReplacesRecordRevision,
		AppliesToNewConnections: value.AppliesToNewConnections, Scoped: runtimeTemporaryTargetScopedContextMessage(value.Scoped)}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: response}}, nil
}

func temporaryTargetExecutionError(err error, field string) error {
	switch {
	case errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteConflict), errors.Is(err, appservice.ErrRuntimeTemporaryTargetRoutePreview):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "temporary route changed or preview expired; review again", field: field}
	case errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource), errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteObservation):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "temporary route requires a current observed target and native routing context", field: field}
	case errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteCapacity):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "temporary route capacity is exhausted", field: field}
	default:
		return runtimeTargetExecutionError(err, field)
	}
}

func temporaryTargetMutationResponse(ref *contractv1.MutationRef, outcome *appservice.CoreMutationOutcome, profileID string) (*contractv1.ExecuteResponse, error) {
	if outcome.TemporaryTargetRoute == nil || outcome.TemporaryTargetRoute.ProfileID != profileID {
		return nil, fmt.Errorf("Core temporary mutation result is missing or mismatched")
	}
	receipt, err := mutationReceipt(ref, outcome)
	if err != nil {
		return nil, err
	}
	result := &contractv1.RuntimeTemporaryTargetRouteMutationResponse{ProfileId: profileID, Mutation: receipt, Result: runtimeTemporaryTargetMutationMessage(outcome.TemporaryTargetRoute)}
	if ref.Operation == contractv1.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE {
		return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_ApplyRuntimeTemporaryTargetRoute{ApplyRuntimeTemporaryTargetRoute: result}}, nil
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_RevokeRuntimeTemporaryTargetRoute{RevokeRuntimeTemporaryTargetRoute: result}}, nil
}
