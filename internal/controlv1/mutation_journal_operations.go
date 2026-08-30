package controlv1

import (
	"context"
	"fmt"
	"strings"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

const maxMutationListPageSize = 256

func (e *Executor) executeQueryMutation(
	ctx context.Context,
	request *contractv1.QueryMutationRequest,
) (*contractv1.ExecuteResponse, error) {
	if request == nil || request.GetRef() == nil {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "mutation query requires MutationRef", field: "query_mutation.ref"}
	}
	ref := request.GetRef()
	outcome, err := e.Service.QueryCoreMutation(ctx, appservice.CoreMutationQueryRequest{LogicalID: ref.GetLogicalId()})
	if err != nil {
		return nil, mutationAPIExecutionError(err)
	}
	// A query is a recovery command only for the exact durable MutationRef.
	// Validate before Resume: rejecting a forged ref afterwards would be too
	// late to prevent it from executing the reserved business transaction.
	if err := validateMutationOutcomeIdentity(ref, outcome, true); err != nil {
		return nil, err
	}
	if outcome.State == appservice.MutationStateReserved || outcome.State == appservice.MutationStateRunning {
		outcome, err = e.Service.ResumeCoreMutation(ctx, appservice.CoreMutationResumeRequest{LogicalID: ref.GetLogicalId()})
		if err != nil {
			return nil, mutationAPIExecutionError(err)
		}
	}
	if err := validateMutationOutcomeIdentity(ref, outcome, true); err != nil {
		return nil, err
	}
	if outcome.DurabilityUncertain {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED, message: "Core mutation durability is uncertain", retryable: true}
	}
	receipt, err := mutationOutcomeReceipt(ref, outcome)
	if err != nil {
		return nil, err
	}
	result := &contractv1.QueryMutationResponse{Receipt: receipt, TargetClear: runtimeTargetClearResultMessage(outcome.TargetClear), TemporaryTargetRoute: runtimeTemporaryTargetMutationMessage(outcome.TemporaryTargetRoute), PersistentRepair: runtimePersistentRepairMutationMessage(outcome.PersistentRepair), EnhancementGrant: enhancementGrantMutationMessage(outcome.EnhancementGrant)}
	expectsTransferControl := ref.GetOperation() == contractv1.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED && outcome.State == appservice.MutationStateCommitted
	if (outcome.TargetTransferControl != nil) != expectsTransferControl {
		return nil, fmt.Errorf("Core mutation query transfer-control result presence differs from operation/state")
	}
	if expectsTransferControl {
		mapped, err := targetTransferControlResultMessage(outcome.TargetTransferControl)
		if err != nil {
			return nil, err
		}
		result.TargetTransferControl = mapped
	}
	expectsSelectorSelection := ref.GetOperation() == contractv1.Operation_OPERATION_SET_SELECTOR_GROUP_SELECTION && outcome.State == appservice.MutationStateCommitted
	if (outcome.SelectorGroupSelection != nil) != expectsSelectorSelection {
		return nil, fmt.Errorf("Core mutation query selector result presence differs from operation/state")
	}
	if outcome.State == appservice.MutationStateCommitted {
		if ref.Operation == contractv1.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE || ref.Operation == contractv1.Operation_OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE {
			cacheResult, decodeErr := enhancementTargetCacheMutationMessage(outcome.Result)
			if decodeErr != nil {
				return nil, decodeErr
			}
			result.EnhancementTargetCache = cacheResult
			result.CommittedProfileId = stringPointer(cacheResult.ProfileId)
		} else if outcome.EnhancementGrant != nil {
			result.CommittedProfileId = stringPointer(outcome.EnhancementGrant.ProfileID)
		} else if outcome.PersistentRepair != nil {
			result.CommittedProfileId = stringPointer(outcome.PersistentRepair.ProfileID)
			e.refreshScopedPersistentRepairs(ctx, outcome.PersistentRepair.ProfileID)
		} else if outcome.TemporaryTargetRoute != nil {
			result.CommittedProfileId = stringPointer(outcome.TemporaryTargetRoute.ProfileID)
			e.refreshScopedTemporaryTargets(ctx, outcome.TemporaryTargetRoute.ProfileID)
		} else if ref.GetOperation() != contractv1.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY {
			profileID, decodeErr := compactMutationProfileID(outcome.Result)
			if decodeErr != nil {
				return nil, fmt.Errorf("decode committed mutation profile identity: %w", decodeErr)
			}
			result.CommittedProfileId = &profileID
		}
	} else if outcome.State == appservice.MutationStateRejectedTerminal {
		result.TerminalError = &contractv1.StructuredError{
			Code:      mutationErrorCode(outcome.ErrorCode),
			Origin:    contractv1.ErrorOrigin_ERROR_ORIGIN_CORE,
			Message:   redactedMessage(outcome.Error, "Core mutation was rejected"),
			Retryable: false,
		}
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_QueryMutation{QueryMutation: result},
	}, nil
}

func (e *Executor) executeListMutations(
	ctx context.Context,
	request *contractv1.ListMutationsRequest,
) (*contractv1.ExecuteResponse, error) {
	if request == nil || request.GetPageSize() > maxMutationListPageSize {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "mutation list page size exceeds capacity", field: "list_mutations.page_size"}
	}
	seen := make(map[contractv1.MutationState]struct{}, len(request.GetStates()))
	states := make([]string, 0, len(request.GetStates()))
	for _, state := range request.GetStates() {
		if _, duplicate := seen[state]; duplicate {
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "mutation list states must be distinct", field: "list_mutations.states"}
		}
		seen[state] = struct{}{}
		mapped, ok := mutationStateCoreName(state)
		if !ok {
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "mutation list state is unsupported", field: "list_mutations.states"}
		}
		states = append(states, mapped)
	}
	listed, err := e.Service.ListCoreMutations(ctx, appservice.CoreMutationListRequest{
		States: states, PageSize: int(request.GetPageSize()), PageToken: request.GetPageToken(),
	})
	if err != nil {
		return nil, mutationAPIExecutionError(err)
	}
	if listed == nil || len(listed.Mutations) > maxMutationListPageSize || listed.SnapshotUnixMS <= 0 || listed.DedupeFloorUnixMS <= 0 {
		return nil, fmt.Errorf("Core returned invalid mutation list metadata")
	}
	snapshot, err := stateVersionMessage(listed.SnapshotVersion)
	if err != nil {
		return nil, fmt.Errorf("map mutation list StateVersion: %w", err)
	}
	result := &contractv1.ListMutationsResponse{
		NextPageToken:     listed.NextPageToken,
		DedupeFloorUnixMs: listed.DedupeFloorUnixMS,
		SnapshotVersion:   snapshot,
		SnapshotUnixMs:    listed.SnapshotUnixMS,
	}
	for index := range listed.Mutations {
		item := &listed.Mutations[index]
		ref, mapErr := mutationListItemRef(item)
		if mapErr != nil {
			return nil, fmt.Errorf("map mutation list item %d: %w", index, mapErr)
		}
		outcome := &appservice.CoreMutationOutcome{
			LogicalID: item.LogicalID, Operation: item.Operation, Fingerprint: item.Fingerprint,
			PayloadSHA256: item.PayloadSHA256, State: item.State, CreatedUnixMS: item.CreatedUnixMS,
			ExpiresUnixMS: item.ExpiresUnixMS, CompletedUnixMS: item.CompletedUnixMS,
			StateVersion: item.StateVersion, Terminal: item.Terminal,
		}
		if mapErr = validateMutationOutcomeIdentity(ref, outcome, false); mapErr != nil {
			return nil, fmt.Errorf("validate mutation list item %d: %w", index, mapErr)
		}
		receipt, mapErr := mutationOutcomeReceipt(ref, outcome)
		if mapErr != nil {
			return nil, fmt.Errorf("map mutation list item %d receipt: %w", index, mapErr)
		}
		result.Mutations = append(result.Mutations, receipt)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ListMutations{ListMutations: result},
	}, nil
}

func validateMutationOutcomeIdentity(
	ref *contractv1.MutationRef,
	outcome *appservice.CoreMutationOutcome,
	allowAbsent bool,
) error {
	if ref == nil || outcome == nil || outcome.LogicalID != ref.GetLogicalId() ||
		outcome.CreatedUnixMS != ref.GetCreatedUnixMs() || outcome.ExpiresUnixMS != ref.GetExpiresUnixMs() {
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "Core mutation identity does not match MutationRef", field: "mutation_ref"}
	}
	identityAbsent := outcome.Operation == "" && outcome.Fingerprint == "" && outcome.PayloadSHA256 == ""
	if identityAbsent && allowAbsent && (outcome.State == appservice.MutationStateNotFound || outcome.State == appservice.MutationStateExpired) {
		return nil
	}
	operation, ok := mutationOperationProto(outcome.Operation)
	if identityAbsent || !ok || operation != ref.GetOperation() || outcome.Fingerprint != ref.GetPayloadFingerprint() ||
		outcome.PayloadSHA256 != strings.TrimPrefix(ref.GetPayloadFingerprint(), "sha256:") {
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "Core mutation is bound to different durable content", field: "mutation_ref"}
	}
	return nil
}

func mutationListItemRef(item *appservice.CoreMutationListItem) (*contractv1.MutationRef, error) {
	if item == nil {
		return nil, fmt.Errorf("mutation item is missing")
	}
	operation, ok := mutationOperationProto(item.Operation)
	if !ok {
		return nil, fmt.Errorf("mutation operation %q is unsupported", item.Operation)
	}
	return &contractv1.MutationRef{
		LogicalId: item.LogicalID, Operation: operation, PayloadFingerprint: item.Fingerprint,
		CreatedUnixMs: item.CreatedUnixMS, ExpiresUnixMs: item.ExpiresUnixMS,
	}, nil
}

func mutationOutcomeReceipt(
	ref *contractv1.MutationRef,
	outcome *appservice.CoreMutationOutcome,
) (*contractv1.MutationReceipt, error) {
	state, ok := mutationStateProto(outcome.State)
	if !ok || outcome.Terminal != mutationStateTerminal(outcome.State) {
		return nil, fmt.Errorf("Core mutation state is inconsistent")
	}
	result := &contractv1.MutationReceipt{Ref: ref, State: state, TerminalUnixMs: outcome.CompletedUnixMS}
	if outcome.State == appservice.MutationStateExpired {
		result.TerminalUnixMs = ref.GetExpiresUnixMs()
	}
	if outcome.StateVersion.Lineage != "" || outcome.StateVersion.Generation != 0 {
		version, err := stateVersionMessage(outcome.StateVersion)
		if err != nil {
			return nil, fmt.Errorf("mutation receipt StateVersion: %w", err)
		}
		result.StateVersion = version
	}
	return result, nil
}

func mutationOperationProto(operation appservice.CoreMutationOperation) (contractv1.Operation, bool) {
	switch operation {
	case appservice.CoreMutationSetSelectorGroupSelection:
		return contractv1.Operation_OPERATION_SET_SELECTOR_GROUP_SELECTION, true
	case appservice.CoreMutationSetRuntimeTargetTransferPaused:
		return contractv1.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED, true
	case appservice.CoreMutationClearEnhancementTargetCache:
		return contractv1.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, true
	case appservice.CoreMutationRestoreEnhancementTargetCache:
		return contractv1.Operation_OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE, true
	case appservice.CoreMutationConfirmEnhancementGrant:
		return contractv1.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT, true
	case appservice.CoreMutationRevokeEnhancementGrant:
		return contractv1.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT, true
	case appservice.CoreMutationApplyProfileUpdate:
		return contractv1.Operation_OPERATION_APPLY_PROFILE_UPDATE, true
	case appservice.CoreMutationUpdateProfileSubscription:
		return contractv1.Operation_OPERATION_UPDATE_PROFILE_SUBSCRIPTION, true
	case appservice.CoreMutationUpdateAppVpnScope:
		return contractv1.Operation_OPERATION_UPDATE_APP_VPN_SCOPE, true
	case appservice.CoreMutationSaveProfile:
		return contractv1.Operation_OPERATION_SAVE_PROFILE, true
	case appservice.CoreMutationActivateProfile:
		return contractv1.Operation_OPERATION_ACTIVATE_PROFILE, true
	case appservice.CoreMutationRenameProfile:
		return contractv1.Operation_OPERATION_RENAME_PROFILE, true
	case appservice.CoreMutationDeleteProfile:
		return contractv1.Operation_OPERATION_DELETE_PROFILE, true
	case appservice.CoreMutationUpsertRuntimePolicy:
		return contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY, true
	case appservice.CoreMutationUpsertRuleOverlay:
		return contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY, true
	case appservice.CoreMutationDeleteRuleOverlay:
		return contractv1.Operation_OPERATION_DELETE_RULE_OVERLAY, true
	case appservice.CoreMutationClearDecisionCache:
		return contractv1.Operation_OPERATION_CLEAR_DECISION_CACHE, true
	case appservice.CoreMutationRestoreDecisionCache:
		return contractv1.Operation_OPERATION_RESTORE_DECISION_CACHE, true
	case appservice.CoreMutationClearRuntimeTargetEvidence:
		return contractv1.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE, true
	case appservice.CoreMutationApplyRuntimePersistentRepair:
		return contractv1.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR, true
	case appservice.CoreMutationRevokeRuntimePersistentRepair:
		return contractv1.Operation_OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR, true
	case appservice.CoreMutationSetRuntimePersistentRepairEnabled:
		return contractv1.Operation_OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED, true
	case appservice.CoreMutationDeleteProfileRepairInput:
		return contractv1.Operation_OPERATION_DELETE_PROFILE_REPAIR_INPUT, true
	case appservice.CoreMutationApplyRuntimeTemporaryTargetRoute:
		return contractv1.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE, true
	case appservice.CoreMutationRevokeRuntimeTemporaryTargetRoute:
		return contractv1.Operation_OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE, true
	case appservice.CoreMutationClearRuntimeDiagnostics:
		return contractv1.Operation_OPERATION_CLEAR_RUNTIME_DIAGNOSTICS, true
	case appservice.CoreMutationAdoptLegacyRoutingPolicyAuthority:
		return contractv1.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY, true
	default:
		return contractv1.Operation_OPERATION_UNSPECIFIED, false
	}
}

func mutationStateProto(state string) (contractv1.MutationState, bool) {
	switch state {
	case appservice.MutationStateReserved:
		return contractv1.MutationState_MUTATION_STATE_RESERVED, true
	case appservice.MutationStateRunning:
		return contractv1.MutationState_MUTATION_STATE_RUNNING, true
	case appservice.MutationStateCommitted:
		return contractv1.MutationState_MUTATION_STATE_COMMITTED, true
	case appservice.MutationStateRejectedTerminal:
		return contractv1.MutationState_MUTATION_STATE_REJECTED_TERMINAL, true
	case appservice.MutationStateUnknown:
		return contractv1.MutationState_MUTATION_STATE_UNKNOWN, true
	case appservice.MutationStateOutcomeEvicted:
		return contractv1.MutationState_MUTATION_STATE_OUTCOME_EVICTED, true
	case appservice.MutationStateExpired:
		return contractv1.MutationState_MUTATION_STATE_EXPIRED, true
	case appservice.MutationStateNotFound:
		return contractv1.MutationState_MUTATION_STATE_NOT_FOUND, true
	default:
		return contractv1.MutationState_MUTATION_STATE_UNSPECIFIED, false
	}
}

func mutationStateCoreName(state contractv1.MutationState) (string, bool) {
	for _, candidate := range []string{
		appservice.MutationStateReserved, appservice.MutationStateRunning,
		appservice.MutationStateCommitted, appservice.MutationStateRejectedTerminal,
		appservice.MutationStateUnknown, appservice.MutationStateOutcomeEvicted,
		appservice.MutationStateExpired,
	} {
		mapped, _ := mutationStateProto(candidate)
		if mapped == state {
			return candidate, true
		}
	}
	return "", false
}

func mutationStateTerminal(state string) bool {
	switch state {
	case appservice.MutationStateCommitted, appservice.MutationStateRejectedTerminal,
		appservice.MutationStateOutcomeEvicted, appservice.MutationStateExpired:
		return true
	default:
		return false
	}
}
