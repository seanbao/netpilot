package controlv1

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/redaction"
	"google.golang.org/protobuf/proto"
)

const (
	maxRequestBytes                = 64 * 1024
	maxResponseBytes               = 2 * 1024 * 1024
	maxDeadlineAhead               = 120 * time.Second
	defaultObservationLimit        = 100
	defaultMetricSampleLimit       = 100
	defaultChangeHistoryLimit      = 50
	maxObservationLimit            = 200
	maxMetricSampleLimit           = 200
	maxChangeHistoryLimit          = 50
	maxArtifactWarnings            = 1024
	maxArtifactRuntimeRules        = 2048
	maxArtifactMetadataText        = 2048
	responseEncodingFailureMessage = "Core control response could not be encoded within its transport limit"
	// Invalid correlation metadata has no trustworthy completion clock. Use a
	// positive deterministic sentinel; valid metadata always retains its time.
	failClosedCompletedUnixMS int64 = 1
)

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

var configHashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

var contentSHA256Pattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type Executor struct {
	Service *appservice.Service
	Now     func() time.Time
	// RuntimeCatalogReader is installed only by trusted in-process composition.
	// No control envelope can supply native catalog bytes or select this port.
	RuntimeCatalogReader  appservice.RuntimeCatalogReader
	TemporaryTargetReader appservice.RuntimeTemporaryTargetRouteAuthorityReader
	// BeforeScopedEnhancementCatalogAdmission flushes in-process native outcomes
	// before replacing a retained catalog reference. No request selects this
	// port, supplies outcomes or receives an execution capability.
	BeforeScopedEnhancementCatalogAdmission func(context.Context, *appservice.Service) error
	// RefreshScopedEnhancements is a trusted, in-process composition hook. It
	// runs only after OP133 has validated the actual native catalog and canonical
	// snapshot. Opaque Core leases never cross the protobuf/JNI boundary, and no
	// envelope can select this hook or provide its authority.
	RefreshScopedEnhancements func(context.Context, *appservice.Service, appservice.RuntimeEnhancementExecutionCollectionRequest, appservice.RuntimeRoutePlanSnapshotResult) error
	// RefreshScopedTemporaryTargets composes actual opaque installation outside
	// the Core mutex. A committed directive is not an installation receipt; a
	// failed refresh leaves it pending and never changes its durable outcome.
	// Only trusted in-process composition can set this hook.
	RefreshScopedTemporaryTargets func(context.Context, *appservice.Service, string) error
	// Independently committed persistent repairs use their own actual opaque
	// native installation. Callback failure never rewrites a durable receipt.
	RefreshScopedPersistentRepairs func(context.Context, *appservice.Service, string) error
	// GetProfileDetail is a deterministic test seam for OP130 projection and
	// transport-limit failures. Production executors leave it nil.
	GetProfileDetail func(
		context.Context,
		model.GetProfileDetailRequest,
	) (*model.ProfileDetail, error)
	// ReconcileExpiredDecisionCaches is a deterministic test seam. Production
	// executors leave it nil and always use the Service's Core-owned clock.
	ReconcileExpiredDecisionCaches func(
		context.Context,
		model.ReconcileExpiredDecisionCachesRequest,
	) (*model.ReconcileExpiredDecisionCachesResult, error)
}

func NewExecutor(service *appservice.Service) *Executor {
	return &Executor{Service: service, Now: time.Now}
}

func DefaultExecutor() *Executor {
	return NewExecutor(appservice.DefaultService())
}

// Execute validates and executes the Core-owned subset of a control.v1 binary
// envelope. Platform hosts forward bytes and remain ignorant of Core DTOs.
func (e *Executor) Execute(ctx context.Context, input []byte) []byte {
	now := time.Now()
	if e != nil && e.Now != nil {
		now = e.Now()
	}
	if e == nil || e.Service == nil {
		return marshalBounded(errorEnvelope(nil, now, "invalid-request", contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, "Core control executor is not configured", false, ""))
	}
	if len(input) == 0 || len(input) > maxRequestBytes {
		return marshalBounded(errorEnvelope(nil, now, "invalid-request", contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "Core control request size is invalid", false, "request"))
	}
	request := &contractv1.RequestEnvelope{}
	if hasConflictingOneofWire(input, request.ProtoReflect().Descriptor()) {
		return marshalBounded(errorEnvelope(nil, now, "invalid-request", contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "Core control request contains conflicting oneof fields", false, "request"))
	}
	if err := proto.Unmarshal(input, request); err != nil || containsUnknownFields(request.ProtoReflect()) {
		return marshalBounded(errorEnvelope(nil, now, "invalid-request", contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "Core control request is not a known RequestEnvelope", false, "request"))
	}
	requestID := request.GetRequestId()
	if !requestIDPattern.MatchString(requestID) {
		requestID = "invalid-request"
	}
	if failure := validateEnvelope(request, now); failure != nil {
		return marshalBounded(errorEnvelope(request, now, requestID, failure.code, failure.message, failure.retryable, failure.field))
	}
	if err := ctx.Err(); err != nil {
		return marshalBounded(errorEnvelope(request, now, requestID, contractv1.ErrorCode_ERROR_CODE_CANCELLED, "Core control request was cancelled", true, ""))
	}

	execute := request.GetExecute()
	var response *contractv1.ExecuteResponse
	var err error
	if initializeRequest := execute.GetInitializeCore(); initializeRequest != nil {
		response, err = e.executeInitializeCore(ctx, initializeRequest)
	} else if flushRequest := execute.GetFlushCore(); flushRequest != nil {
		response, err = e.executeFlushCore(ctx, flushRequest)
	} else if closeRequest := execute.GetCloseCore(); closeRequest != nil {
		response, err = e.executeCloseCore(ctx, closeRequest)
	} else if redactRequest := execute.GetRedactText(); redactRequest != nil {
		response, err = e.executeRedactText(ctx, redactRequest)
	} else if putRequest := execute.GetPutProfileContent(); putRequest != nil {
		response, err = e.executePutProfileContent(ctx, putRequest, now)
	} else if importRequest := execute.GetImportProfile(); importRequest != nil {
		response, err = e.executeImportProfile(ctx, importRequest, request.GetProfileContentLease(), now)
	} else if listRequest := execute.GetListProfiles(); listRequest != nil {
		response, err = e.executeListProfiles(ctx, listRequest, now)
	} else if contentRequest := execute.GetGetProfileContent(); contentRequest != nil {
		response, err = e.executeGetProfileContent(ctx, contentRequest)
	} else if detailRequest := execute.GetGetProfileDetail(); detailRequest != nil {
		response, err = e.executeGetProfileDetail(ctx, detailRequest)
	} else if lifecycleRequest := execute.GetGetProfileLifecycle(); lifecycleRequest != nil {
		response, err = e.executeGetProfileLifecycle(ctx, lifecycleRequest)
	} else if revisionRequest := execute.GetGetProfileRevision(); revisionRequest != nil {
		response, err = e.executeGetProfileRevision(ctx, revisionRequest)
	} else if updatePreviewRequest := execute.GetPreviewProfileUpdate(); updatePreviewRequest != nil {
		response, err = e.executePreviewProfileUpdate(ctx, updatePreviewRequest, request.GetProfileContentLease(), now)
	} else if scopeRequest := execute.GetGetAppVpnScope(); scopeRequest != nil {
		response, err = e.executeGetAppVpnScope(ctx, scopeRequest)
	} else if policyCatalogRequest := execute.GetListBuiltInPolicies(); policyCatalogRequest != nil {
		response, err = e.executeListBuiltInPolicies(ctx, policyCatalogRequest)
	} else if runtimeRequest := execute.GetGetRuntimeConfig(); runtimeRequest != nil {
		response, err = e.executeRuntimeConfig(ctx, runtimeRequest)
	} else if observationRequest := execute.GetListRuntimeObservations(); observationRequest != nil {
		response, err = e.executeListRuntimeObservations(
			ctx,
			observationRequest,
			now,
		)
	} else if metricRequest := execute.GetListRuntimeMetricSamples(); metricRequest != nil {
		response, err = e.executeListRuntimeMetricSamples(
			ctx,
			metricRequest,
			now,
		)
	} else if changeRequest := execute.GetListRuntimeChanges(); changeRequest != nil {
		response, err = e.executeListRuntimeChanges(
			ctx,
			changeRequest,
			now,
		)
	} else if reportRequest := execute.GetReportMetricSamples(); reportRequest != nil {
		response, err = e.executeReportMetricSamples(ctx, reportRequest)
	} else if reportRequest := execute.GetReportRuntimeObservations(); reportRequest != nil {
		response, err = e.executeReportRuntimeObservations(ctx, reportRequest)
	} else if readRequest := execute.GetReadRuntimeTargetEvidence(); readRequest != nil {
		response, err = e.executeReadRuntimeTargetEvidence(ctx, readRequest, now)
	} else if readRequest := execute.GetReadRuntimePersistentRepairs(); readRequest != nil {
		response, err = e.executeReadRuntimePersistentRepairs(ctx, readRequest)
	} else if readRequest := execute.GetReadProfileRepairInputs(); readRequest != nil {
		response, err = e.executeReadProfileRepairInputs(ctx, readRequest)
	} else if choices := execute.GetReadEnhancementGrantChoices(); choices != nil {
		response, err = e.executeReadEnhancementGrantChoices(ctx, choices, now)
	} else if preview := execute.GetPreviewEnhancementGrant(); preview != nil {
		response, err = e.executePreviewEnhancementGrant(ctx, preview)
	} else if read := execute.GetReadEnhancementGrants(); read != nil {
		response, err = e.executeReadEnhancementGrants(ctx, read)
	} else if read := execute.GetReadRuntimeEnhancementTargetCache(); read != nil {
		response, err = e.executeReadRuntimeEnhancementTargetCache(ctx, read, now)
	} else if previewRequest := execute.GetPreviewRuntimePersistentRepair(); previewRequest != nil {
		response, err = e.executePreviewRuntimePersistentRepair(ctx, previewRequest)
	} else if readRequest := execute.GetReadRuntimeTemporaryTargetRoute(); readRequest != nil {
		response, err = e.executeReadRuntimeTemporaryTargetRoute(ctx, readRequest)
	} else if previewRequest := execute.GetPreviewRuntimeTemporaryTargetRoute(); previewRequest != nil {
		response, err = e.executePreviewRuntimeTemporaryTargetRoute(ctx, previewRequest)
	} else if dnsRequest := execute.GetReportRuntimeDnsEvidence(); dnsRequest != nil {
		response, err = e.executeReportRuntimeDNSEvidence(ctx, dnsRequest, now)
	} else if dnsRead := execute.GetReadRuntimeDnsEvidence(); dnsRead != nil {
		response, err = e.executeReadRuntimeDNSEvidence(ctx, dnsRead, now)
	} else if reportRequest := execute.GetReportRuntimeTargetEvidence(); reportRequest != nil {
		response, err = e.executeReportRuntimeTargetEvidence(ctx, reportRequest, now)
	} else if planRequest := execute.GetPlanRuntimePaths(); planRequest != nil {
		response, err = e.executePlanRuntimePaths(ctx, planRequest, now)
	} else if snapshotRequest := execute.GetBuildRoutePlanSnapshot(); snapshotRequest != nil {
		response, err = e.executeBuildRoutePlanSnapshot(ctx, snapshotRequest, now)
	} else if artifactRequest := execute.GetPrepareTunnelArtifact(); artifactRequest != nil {
		response, err = e.executePrepareTunnelArtifact(ctx, artifactRequest)
	} else if previewRequest := execute.GetPreviewProfileArtifact(); previewRequest != nil {
		response, err = e.executePreviewProfileArtifact(
			ctx,
			previewRequest,
			request.GetProfileContentLease(),
			now,
		)
	} else if expiryRequest := execute.GetReconcileExpiredDecisionCaches(); expiryRequest != nil {
		response, err = e.executeReconcileExpiredDecisionCaches(ctx, expiryRequest)
	} else if queryRequest := execute.GetQueryMutation(); queryRequest != nil {
		response, err = e.executeQueryMutation(ctx, queryRequest)
	} else if listRequest := execute.GetListMutations(); listRequest != nil {
		response, err = e.executeListMutations(ctx, listRequest)
	} else {
		response, err = e.executeMutation(ctx, request.GetMutationRef(), request.GetProfileContentLease(), execute)
	}
	completedAt := time.Now()
	if e.Now != nil {
		completedAt = e.Now()
	}
	if completedAt.Before(now) {
		return marshalBounded(errorEnvelope(request, now, requestID, contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			"completion clock changed; query the original mutation reference before retrying", true, "completed_unix_ms"))
	}
	if err != nil {
		failure := classifyExecutionError(err)
		return marshalBounded(errorEnvelope(request, completedAt, requestID, failure.code, failure.message, failure.retryable, failure.field))
	}
	completed := completedAt.UnixMilli()
	if preview := response.GetPreviewRuntimeTemporaryTargetRoute(); preview != nil && preview.Scoped != nil &&
		(completed >= preview.Scoped.ValidUntilUnixMs || preview.PreviewValidUntilUnixMs != 0 && completed >= preview.PreviewValidUntilUnixMs) {
		return marshalBounded(errorEnvelope(request, completedAt, requestID, contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			"scoped temporary preview expired before response completion; review again", false, "preview_runtime_temporary_target_route.scoped"))
	}
	protocolVersion := contractv1.ProtocolVersion
	schemaFingerprint := contractv1.SchemaFingerprint
	result := &contractv1.ResponseEnvelope{
		ProtocolVersion:   &protocolVersion,
		SchemaFingerprint: &schemaFingerprint,
		RequestId:         stringPointer(requestID),
		CompletedUnixMs:   &completed,
		TraceContext:      cloneTraceContext(request.GetTraceContext()),
		Response:          &contractv1.ResponseEnvelope_Execute{Execute: response},
	}
	if response.GetGetProfileDetail() != nil && proto.Size(result) > maxResponseBytes {
		return marshalBounded(
			errorEnvelope(
				request,
				now,
				requestID,
				contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
				"profile detail exceeds the OP130 response limit",
				false,
				"get_profile_detail.profile_id",
			),
		)
	}
	return marshalBounded(result)
}

func (e *Executor) executePrepareTunnelArtifact(
	ctx context.Context,
	request *contractv1.PrepareTunnelArtifactRequest,
) (*contractv1.ExecuteResponse, error) {
	profileID := strings.TrimSpace(request.GetProfileId())
	if profileID == "" || profileID != request.GetProfileId() || len(profileID) > 256 {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "tunnel artifact profile_id is invalid",
			field:   "prepare_tunnel_artifact.profile_id",
		}
	}
	minimum, err := modelStateVersion(request.GetMinimumStateVersion())
	if err != nil {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "tunnel artifact minimum_state_version is invalid",
			field:   "prepare_tunnel_artifact.minimum_state_version",
		}
	}
	if request.GetTarget() != contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "tunnel artifact target is unsupported",
			field:   "prepare_tunnel_artifact.target",
		}
	}
	hostExecutionCapability, err := modelTunnelArtifactHostExecutionCapability(
		request.GetHostExecutionCapability(),
	)
	if err != nil {
		return nil, err
	}

	var smartRouting *bool
	if request.SmartRouting != nil {
		value := request.GetSmartRouting()
		smartRouting = &value
	}
	expectedPolicySHA256 := request.GetExpectedPolicySha256()
	if expectedPolicySHA256 != "" && !contentSHA256Pattern.MatchString(expectedPolicySHA256) {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "tunnel artifact expected_policy_sha256 is invalid",
			field:   "prepare_tunnel_artifact.expected_policy_sha256",
		}
	}
	if smartRouting != nil && expectedPolicySHA256 != "" {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "tunnel artifact requires exactly one legacy or authoritative policy fence",
			field:   "prepare_tunnel_artifact.expected_policy_sha256",
		}
	}
	if smartRouting == nil && expectedPolicySHA256 == "" {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "tunnel artifact requires a policy fence",
			field:   "prepare_tunnel_artifact.smart_routing",
		}
	}
	var clashAPI *model.ClashAPI
	if request.GetClashApi() != nil {
		clashAPI = &model.ClashAPI{
			Enabled:            request.GetClashApi().GetEnabled(),
			ExternalController: request.GetClashApi().GetExternalController(),
			Secret:             request.GetClashApi().GetSecret(),
		}
	}
	result, err := e.Service.PrepareTunnelArtifact(ctx, model.PrepareTunnelArtifactRequest{
		ProfileID:               profileID,
		MinimumStateVersion:     minimum,
		Target:                  model.TunnelArtifactTargetMihomo,
		SmartRouting:            smartRouting,
		ExpectedPolicySHA256:    expectedPolicySHA256,
		ClashAPI:                clashAPI,
		HostExecutionCapability: hostExecutionCapability,
	})
	if err != nil {
		if classified, ok := classifyPrepareTunnelArtifactError(err); ok {
			return nil, classified
		}
		return nil, err
	}
	if result == nil || result.ProfileID != profileID || result.Target != model.TunnelArtifactTargetMihomo ||
		!contentSHA256Pattern.MatchString(result.ProfileContentSHA256) || !contentSHA256Pattern.MatchString(result.ConfigurationRevision) ||
		!result.SourceStateVersion.Covers(minimum) || result.ConfigYAML == "" || !configHashPattern.MatchString(result.ConfigHash) ||
		result.ValidUntilUnixSeconds < 0 || !result.HostExecutionCapability.Equal(hostExecutionCapability) ||
		result.ExecutionSummary == nil {
		return nil, fmt.Errorf("Core returned an invalid tunnel artifact projection")
	}
	hostExecutionMessage, err := tunnelArtifactHostExecutionCapabilityMessage(result.HostExecutionCapability)
	if err != nil {
		return nil, err
	}
	if !proto.Equal(hostExecutionMessage, request.GetHostExecutionCapability()) {
		return nil, fmt.Errorf("Core returned a tunnel artifact for a different host execution capability")
	}
	sourceVersion, err := stateVersionMessage(result.SourceStateVersion)
	if err != nil {
		return nil, fmt.Errorf("map tunnel artifact source version: %w", err)
	}
	warnings := make([]string, 0, len(result.Warnings))
	if len(result.Warnings) > maxArtifactWarnings {
		return nil, fmt.Errorf("Core returned too many tunnel artifact warnings")
	}
	for index, warning := range result.Warnings {
		if strings.TrimSpace(warning) == "" || len(warning) > maxArtifactMetadataText {
			return nil, fmt.Errorf("Core returned invalid tunnel artifact warning %d", index)
		}
		warnings = append(warnings, warning)
	}
	rules := make([]*contractv1.CompiledRuntimeRule, 0, len(result.RuntimeRulesApplied))
	if len(result.RuntimeRulesApplied) > maxArtifactRuntimeRules {
		return nil, fmt.Errorf("Core returned too many applied runtime rules")
	}
	for index, rule := range result.RuntimeRulesApplied {
		mapped, mapErr := compiledRuntimeRuleMessage(rule)
		if mapErr != nil {
			return nil, fmt.Errorf("map applied runtime rule %d: %w", index, mapErr)
		}
		rules = append(rules, mapped)
	}
	executionSummary, err := tunnelArtifactExecutionSummaryMessage(result.ExecutionSummary)
	if err != nil {
		return nil, fmt.Errorf("map tunnel artifact execution summary: %w", err)
	}
	policyEvidence, err := routingPolicyEvidenceMessage(result.RoutingPolicyEvidence)
	if err != nil {
		return nil, fmt.Errorf("map tunnel artifact routing-policy evidence: %w", err)
	}
	if expectedPolicySHA256 != "" {
		if policyEvidence == nil || policyEvidence.GetPolicySha256() != expectedPolicySHA256 {
			return nil, fmt.Errorf("Core returned a tunnel artifact for a different routing policy")
		}
	} else if policyEvidence != nil {
		return nil, fmt.Errorf("legacy tunnel artifact unexpectedly returned authoritative routing-policy evidence")
	}
	appScope, err := appVpnScopeToProto(result.AppScope)
	if err != nil {
		return nil, err
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_PrepareTunnelArtifact{
			PrepareTunnelArtifact: &contractv1.PrepareTunnelArtifactResponse{
				ProfileId:               result.ProfileID,
				SourceStateVersion:      sourceVersion,
				ProfileContentSha256:    result.ProfileContentSHA256,
				ConfigurationRevision:   result.ConfigurationRevision,
				Target:                  contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO,
				ConfigYaml:              result.ConfigYAML,
				ConfigHash:              result.ConfigHash,
				Warnings:                warnings,
				RuntimeRulesApplied:     rules,
				ValidUntilUnixSeconds:   result.ValidUntilUnixSeconds,
				HostExecutionCapability: hostExecutionMessage,
				ExecutionSummary:        executionSummary,
				RoutingPolicyEvidence:   policyEvidence,
				AppScope:                appScope,
			},
		},
	}, nil
}

func (e *Executor) executeReconcileExpiredDecisionCaches(
	ctx context.Context,
	request *contractv1.ReconcileExpiredDecisionCachesRequest,
) (*contractv1.ExecuteResponse, error) {
	profileID := strings.TrimSpace(request.GetProfileId())
	if profileID == "" || profileID != request.GetProfileId() || len(profileID) > 256 {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "decision-cache expiry profile_id is invalid",
			field:   "reconcile_expired_decision_caches.profile_id",
		}
	}
	reconcile := e.Service.ReconcileExpiredDecisionCaches
	if e.ReconcileExpiredDecisionCaches != nil {
		reconcile = e.ReconcileExpiredDecisionCaches
	}
	result, err := reconcile(ctx, model.ReconcileExpiredDecisionCachesRequest{ProfileID: profileID})
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
				message:   "decision-cache expiry reconciliation was cancelled",
				retryable: true,
			}
		case errors.Is(err, context.DeadlineExceeded):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
				message:   "decision-cache expiry reconciliation exceeded its deadline",
				retryable: true,
			}
		case errors.Is(err, appservice.ErrProfileNotFound):
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_NOT_FOUND,
				message: "decision-cache expiry profile was not found",
				field:   "reconcile_expired_decision_caches.profile_id",
			}
		case errors.Is(err, appservice.ErrDecisionCacheExpiryPersistence):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED,
				message:   "Core could not durably reconcile decision-cache expiry",
				retryable: true,
			}
		default:
			return nil, err
		}
	}
	if result == nil || result.ProfileID != profileID {
		return nil, fmt.Errorf("Core returned decision-cache expiry evidence for another profile")
	}
	if result.ExpiredDecisionCount < 0 ||
		uint64(result.ExpiredDecisionCount) > uint64(^uint32(0)) ||
		result.CommittedUnixSeconds < 0 ||
		result.Changed != (result.ExpiredDecisionCount > 0) ||
		result.Changed != (result.CommittedUnixSeconds > 0) ||
		result.NextDecisionExpiryUnixSeconds < 0 ||
		(result.NextDecisionExpiryUnixSeconds > 0 &&
			result.CommittedUnixSeconds > 0 &&
			result.NextDecisionExpiryUnixSeconds <= result.CommittedUnixSeconds) {
		return nil, fmt.Errorf("Core returned inconsistent decision-cache expiry evidence")
	}
	stateVersion, err := stateVersionMessage(result.CommittedStateVersion)
	if err != nil {
		return nil, fmt.Errorf("map decision-cache expiry state version: %w", err)
	}
	mapped := &contractv1.ReconcileExpiredDecisionCachesResponse{
		ProfileId:            result.ProfileID,
		Changed:              result.Changed,
		ExpiredDecisionCount: uint32(result.ExpiredDecisionCount),
		StateVersion:         stateVersion,
	}
	if result.CommittedUnixSeconds > 0 {
		mapped.CommittedUnixSeconds = &result.CommittedUnixSeconds
	}
	if result.NextDecisionExpiryUnixSeconds > 0 {
		mapped.NextDecisionExpiryUnixSeconds = &result.NextDecisionExpiryUnixSeconds
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ReconcileExpiredDecisionCaches{
			ReconcileExpiredDecisionCaches: mapped,
		},
	}, nil
}

func classifyPrepareTunnelArtifactError(err error) (executionError, bool) {
	switch {
	case errors.Is(err, context.Canceled):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CANCELLED, message: "tunnel artifact preparation was cancelled", retryable: true}, true
	case errors.Is(err, context.DeadlineExceeded):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, message: "tunnel artifact preparation exceeded its deadline", retryable: true}, true
	case errors.Is(err, appservice.ErrProfileNotFound):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_NOT_FOUND, message: "tunnel artifact profile was not found", field: "prepare_tunnel_artifact.profile_id"}, true
	case errors.Is(err, appservice.ErrPrepareTunnelArtifactLineageMismatch):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "Core state lineage changed; refresh authoritative state before preparing the tunnel artifact", field: "prepare_tunnel_artifact.minimum_state_version"}, true
	case errors.Is(err, appservice.ErrPrepareTunnelArtifactMinimumTooNew):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "Core has not reached the requested state version", retryable: true, field: "prepare_tunnel_artifact.minimum_state_version"}, true
	case errors.Is(err, appservice.ErrPrepareTunnelArtifactCacheExpired):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "Core decision-cache expiry must be reconciled before preparing the tunnel artifact", retryable: true, field: "prepare_tunnel_artifact.profile_id"}, true
	case errors.Is(err, appservice.ErrTunnelArtifactPolicyFenceInvalid):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "tunnel artifact routing-policy fence is invalid", field: "prepare_tunnel_artifact.expected_policy_sha256"}, true
	case errors.Is(err, appservice.ErrTunnelArtifactPolicyConflict):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "routing policy changed; refresh the authoritative bundle and retry", retryable: true, field: "prepare_tunnel_artifact.expected_policy_sha256"}, true
	case errors.Is(err, appservice.ErrTunnelArtifactPolicyNotApplicable):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "routing policy is not applicable to the current Profile", field: "prepare_tunnel_artifact.expected_policy_sha256"}, true
	case errors.Is(err, appservice.ErrTunnelArtifactOwnerRuleUnsupported):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message:   "the profile uses PROCESS/UID or unauditable classical rules, but this Host cannot resolve connection owners; remove those rules before starting VPN",
			retryable: false,
			field:     "prepare_tunnel_artifact.profile_id",
		}, true
	case errors.Is(err, appservice.ErrPrepareTunnelArtifactCompile):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "the committed profile snapshot cannot be compiled into a tunnel artifact"}, true
	default:
		return executionError{}, false
	}
}

func compiledRuntimeRuleMessage(rule model.CompiledRuntimeRule) (*contractv1.CompiledRuntimeRule, error) {
	for name, value := range map[string]string{
		"source":     rule.Source,
		"match_kind": rule.MatchKind,
	} {
		if strings.TrimSpace(value) == "" || strings.TrimSpace(value) != value || len(value) > maxArtifactMetadataText {
			return nil, fmt.Errorf("%s is invalid", name)
		}
	}
	for name, value := range map[string]string{
		"source_id":   rule.SourceID,
		"match_value": rule.MatchValue,
		"reason":      rule.Reason,
	} {
		if strings.TrimSpace(value) != value || len(value) > maxArtifactMetadataText {
			return nil, fmt.Errorf("%s is invalid", name)
		}
	}
	path, err := runtimePathMessage(rule.Path)
	if err != nil {
		return nil, fmt.Errorf("path: %w", err)
	}
	return &contractv1.CompiledRuntimeRule{
		Source:     rule.Source,
		SourceId:   rule.SourceID,
		MatchKind:  rule.MatchKind,
		MatchValue: rule.MatchValue,
		Path:       path,
		Reason:     rule.Reason,
	}, nil
}

func (e *Executor) executeRuntimeConfig(
	ctx context.Context,
	request *contractv1.RuntimeConfigRequest,
) (*contractv1.ExecuteResponse, error) {
	profileID := strings.TrimSpace(request.GetProfileId())
	if profileID == "" || profileID != request.GetProfileId() || len(profileID) > 256 {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime config profile_id is invalid", field: "get_runtime_config.profile_id"}
	}
	observationLimit, err := boundedRuntimeLimit(request.GetObservationLimit(), defaultObservationLimit, maxObservationLimit, "get_runtime_config.observation_limit")
	if err != nil {
		return nil, err
	}
	metricLimit, err := boundedRuntimeLimit(request.GetMetricSampleLimit(), defaultMetricSampleLimit, maxMetricSampleLimit, "get_runtime_config.metric_sample_limit")
	if err != nil {
		return nil, err
	}
	changeLimit, err := boundedRuntimeLimit(request.GetChangeHistoryLimit(), defaultChangeHistoryLimit, maxChangeHistoryLimit, "get_runtime_config.change_history_limit")
	if err != nil {
		return nil, err
	}
	config, err := e.Service.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{
		ProfileID:           profileID,
		MaxObservations:     observationLimit,
		MaxMetricSamples:    metricLimit,
		MaxChangeHistory:    changeLimit,
		ProfileIdentityOnly: true,
	})
	if err != nil {
		if errors.Is(err, appservice.ErrProfileNotFound) {
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_NOT_FOUND, message: "runtime profile was not found", field: "get_runtime_config.profile_id"}
		}
		return nil, err
	}
	mapped, err := runtimeConfigResponse(config)
	if err != nil {
		return nil, fmt.Errorf("map runtime config: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_GetRuntimeConfig{GetRuntimeConfig: mapped},
	}, nil
}

func (e *Executor) executeMutation(
	ctx context.Context,
	ref *contractv1.MutationRef,
	profileContentLease *contractv1.ProfileContentLease,
	request *contractv1.ExecuteRequest,
) (*contractv1.ExecuteResponse, error) {
	operation, protoOperation, payload, profileID, err := typedMutationRequest(request)
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "Core mutation requires MutationRef", field: "mutation_ref"}
	}
	if ref.GetOperation() != protoOperation {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "MutationRef operation does not match the typed Core command", field: "mutation_ref.operation"}
	}
	canonical, err := CanonicalMutationPayload(payload)
	if err != nil {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "Core mutation payload cannot be canonicalized", field: "execute"}
	}
	digest := sha256.Sum256(canonical)
	payloadSHA := hex.EncodeToString(digest[:])
	if ref.GetPayloadFingerprint() != "sha256:"+payloadSHA {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "MutationRef fingerprint does not match the typed Core command", field: "mutation_ref.payload_fingerprint"}
	}
	var lease *model.ProfileContentLease
	if profileContentLease != nil {
		mapped, mapErr := modelProfileContentLease(profileContentLease)
		if mapErr != nil {
			return nil, mapErr
		}
		lease = &mapped
	}
	outcome, err := e.Service.ExecuteCoreMutation(ctx, appservice.CoreMutationExecuteRequest{
		LogicalID:           ref.GetLogicalId(),
		Operation:           operation,
		PayloadFingerprint:  ref.GetPayloadFingerprint(),
		PayloadSHA256:       payloadSHA,
		CreatedUnixMS:       ref.GetCreatedUnixMs(),
		ExpiresUnixMS:       ref.GetExpiresUnixMs(),
		Payload:             canonical,
		ProfileContentLease: lease,
	})
	if err != nil {
		return nil, mutationAPIExecutionError(err)
	}
	if outcome.DurabilityUncertain {
		return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED, message: "Core installed the mutation but storage durability is uncertain", retryable: true}
	}
	if outcome.State == appservice.MutationStateRejectedTerminal {
		return nil, executionError{code: mutationErrorCode(outcome.ErrorCode), message: redactedMessage(outcome.Error, "Core mutation was rejected")}
	}
	if outcome.State != appservice.MutationStateCommitted {
		code := contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE
		if outcome.State == appservice.MutationStateExpired {
			code = contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED
		}
		return nil, executionError{code: code, message: "Core mutation has no committed terminal outcome", retryable: outcome.State != appservice.MutationStateExpired}
	}
	if protoOperation == contractv1.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY {
		adoption, decodeErr := appservice.DecodeRoutingPolicyAdoptionResult(outcome.Result)
		if decodeErr != nil {
			return nil, fmt.Errorf("decode routing-policy adoption result: %w", decodeErr)
		}
		receipt, receiptErr := mutationReceipt(ref, outcome)
		if receiptErr != nil {
			return nil, receiptErr
		}
		return &contractv1.ExecuteResponse{
			Result: &contractv1.ExecuteResponse_AdoptLegacyRoutingPolicyAuthority{
				AdoptLegacyRoutingPolicyAuthority: &contractv1.AdoptLegacyRoutingPolicyAuthorityResponse{
					Mutation:              receipt,
					AdoptionWitnessSha256: adoption.AdoptionWitnessSHA256,
				},
			},
		}, nil
	}
	if protoOperation == contractv1.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR || protoOperation == contractv1.Operation_OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR || protoOperation == contractv1.Operation_OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED {
		e.refreshScopedPersistentRepairs(ctx, profileID)
		return persistentRepairMutationResponse(ref, outcome, profileID)
	}
	if protoOperation == contractv1.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE || protoOperation == contractv1.Operation_OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE {
		e.refreshScopedTemporaryTargets(ctx, profileID)
		return temporaryTargetMutationResponse(ref, outcome, profileID)
	}
	if protoOperation == contractv1.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT || protoOperation == contractv1.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT {
		return enhancementGrantMutationResponse(ref, outcome, profileID)
	}
	if protoOperation == contractv1.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE || protoOperation == contractv1.Operation_OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE {
		return enhancementTargetCacheMutationResponse(ref, outcome, profileID)
	}
	if protoOperation == contractv1.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED {
		return targetTransferControlMutationResponse(ref, outcome, profileID)
	}
	if protoOperation == contractv1.Operation_OPERATION_SET_SELECTOR_GROUP_SELECTION {
		return selectorGroupSelectionMutationResponse(ref, outcome, request.GetSetSelectorGroupSelection())
	}
	committedProfileID, err := compactMutationProfileID(outcome.Result)
	if err != nil {
		return nil, fmt.Errorf("decode compact mutation result: %w", err)
	}
	if profileID != "" && committedProfileID != profileID {
		return nil, fmt.Errorf("Core mutation result profile_id does not match the typed request")
	}
	receipt, err := mutationReceipt(ref, outcome)
	if err != nil {
		return nil, err
	}
	mutation := &contractv1.RuntimeMutationResponse{ProfileId: committedProfileID, Mutation: receipt}
	response := &contractv1.ExecuteResponse{}
	switch protoOperation {
	case contractv1.Operation_OPERATION_DELETE_PROFILE_REPAIR_INPUT:
		response.Result = &contractv1.ExecuteResponse_DeleteProfileRepairInput{DeleteProfileRepairInput: mutation}
	case contractv1.Operation_OPERATION_APPLY_PROFILE_UPDATE:
		response.Result = &contractv1.ExecuteResponse_ApplyProfileUpdate{ApplyProfileUpdate: mutation}
	case contractv1.Operation_OPERATION_UPDATE_PROFILE_SUBSCRIPTION:
		response.Result = &contractv1.ExecuteResponse_UpdateProfileSubscription{UpdateProfileSubscription: mutation}
	case contractv1.Operation_OPERATION_UPDATE_APP_VPN_SCOPE:
		response.Result = &contractv1.ExecuteResponse_UpdateAppVpnScope{UpdateAppVpnScope: mutation}
	case contractv1.Operation_OPERATION_SAVE_PROFILE:
		response.Result = &contractv1.ExecuteResponse_SaveProfile{SaveProfile: &contractv1.SaveProfileResponse{
			ProfileId: committedProfileID,
			Mutation:  receipt,
		}}
	case contractv1.Operation_OPERATION_ACTIVATE_PROFILE:
		response.Result = &contractv1.ExecuteResponse_ActivateProfile{ActivateProfile: &contractv1.ActivateProfileResponse{
			ProfileId: committedProfileID,
			Mutation:  receipt,
		}}
	case contractv1.Operation_OPERATION_RENAME_PROFILE:
		response.Result = &contractv1.ExecuteResponse_RenameProfile{RenameProfile: &contractv1.RenameProfileResponse{
			ProfileId: committedProfileID,
			Mutation:  receipt,
		}}
	case contractv1.Operation_OPERATION_DELETE_PROFILE:
		response.Result = &contractv1.ExecuteResponse_DeleteProfile{DeleteProfile: &contractv1.DeleteProfileResponse{
			ProfileId: committedProfileID,
			Mutation:  receipt,
		}}
	case contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY:
		response.Result = &contractv1.ExecuteResponse_UpsertRuntimePolicy{UpsertRuntimePolicy: mutation}
	case contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY:
		response.Result = &contractv1.ExecuteResponse_UpsertRuleOverlay{UpsertRuleOverlay: mutation}
	case contractv1.Operation_OPERATION_DELETE_RULE_OVERLAY:
		response.Result = &contractv1.ExecuteResponse_DeleteRuleOverlay{DeleteRuleOverlay: mutation}
	case contractv1.Operation_OPERATION_CLEAR_DECISION_CACHE:
		response.Result = &contractv1.ExecuteResponse_ClearDecisionCache{ClearDecisionCache: mutation}
	case contractv1.Operation_OPERATION_RESTORE_DECISION_CACHE:
		response.Result = &contractv1.ExecuteResponse_RestoreDecisionCache{RestoreDecisionCache: mutation}
	case contractv1.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE:
		if outcome.TargetClear == nil {
			return nil, fmt.Errorf("Core target clear result is missing")
		}
		response.Result = &contractv1.ExecuteResponse_ClearRuntimeTargetEvidence{ClearRuntimeTargetEvidence: &contractv1.ClearRuntimeTargetEvidenceResponse{ProfileId: committedProfileID, Mutation: receipt, Result: runtimeTargetClearResultMessage(outcome.TargetClear)}}
	case contractv1.Operation_OPERATION_CLEAR_RUNTIME_DIAGNOSTICS:
		response.Result = &contractv1.ExecuteResponse_ClearRuntimeDiagnostics{ClearRuntimeDiagnostics: mutation}
	default:
		return nil, fmt.Errorf("unsupported committed runtime operation %s", protoOperation)
	}
	return response, nil
}

func typedMutationRequest(
	request *contractv1.ExecuteRequest,
) (appservice.CoreMutationOperation, contractv1.Operation, proto.Message, string, error) {
	if request == nil {
		return "", 0, nil, "", executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "execute request is missing", field: "execute"}
	}
	switch operation := request.GetOperation().(type) {
	case *contractv1.ExecuteRequest_SetSelectorGroupSelection:
		q := operation.SetSelectorGroupSelection
		if err := validateSelectorGroupSelection(q); err != nil {
			return "", 0, nil, "", err
		}
		return appservice.CoreMutationSetSelectorGroupSelection, contractv1.Operation_OPERATION_SET_SELECTOR_GROUP_SELECTION, q, q.ProfileId, nil
	case *contractv1.ExecuteRequest_SetRuntimeTargetTransferPaused:
		q := operation.SetRuntimeTargetTransferPaused
		if err := validateTargetTransferControl(q); err != nil {
			return "", 0, nil, "", err
		}
		return appservice.CoreMutationSetRuntimeTargetTransferPaused, contractv1.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED, q, q.ProfileId, nil
	case *contractv1.ExecuteRequest_ClearRuntimeEnhancementTargetCache:
		q := operation.ClearRuntimeEnhancementTargetCache
		if err := validateEnhancementTargetCacheClear(q); err != nil {
			return "", 0, nil, "", err
		}
		return appservice.CoreMutationClearEnhancementTargetCache, contractv1.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, q, q.ProfileId, nil
	case *contractv1.ExecuteRequest_RestoreRuntimeEnhancementTargetCache:
		q := operation.RestoreRuntimeEnhancementTargetCache
		if err := validateEnhancementTargetCacheRestore(q); err != nil {
			return "", 0, nil, "", err
		}
		return appservice.CoreMutationRestoreEnhancementTargetCache, contractv1.Operation_OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE, q, q.ProfileId, nil
	case *contractv1.ExecuteRequest_ConfirmEnhancementGrant:
		return appservice.CoreMutationConfirmEnhancementGrant, contractv1.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT, operation.ConfirmEnhancementGrant, operation.ConfirmEnhancementGrant.GetProfileId(), nil
	case *contractv1.ExecuteRequest_RevokeEnhancementGrant:
		return appservice.CoreMutationRevokeEnhancementGrant, contractv1.Operation_OPERATION_REVOKE_ENHANCEMENT_GRANT, operation.RevokeEnhancementGrant, operation.RevokeEnhancementGrant.GetProfileId(), nil
	case *contractv1.ExecuteRequest_DeleteProfileRepairInput:
		return appservice.CoreMutationDeleteProfileRepairInput, contractv1.Operation_OPERATION_DELETE_PROFILE_REPAIR_INPUT, operation.DeleteProfileRepairInput, operation.DeleteProfileRepairInput.GetProfileId(), nil
	case *contractv1.ExecuteRequest_ApplyProfileUpdate:
		return appservice.CoreMutationApplyProfileUpdate, contractv1.Operation_OPERATION_APPLY_PROFILE_UPDATE, operation.ApplyProfileUpdate, operation.ApplyProfileUpdate.GetCommand().GetProfileId(), nil
	case *contractv1.ExecuteRequest_UpdateProfileSubscription:
		return appservice.CoreMutationUpdateProfileSubscription, contractv1.Operation_OPERATION_UPDATE_PROFILE_SUBSCRIPTION, operation.UpdateProfileSubscription, operation.UpdateProfileSubscription.GetProfileId(), nil
	case *contractv1.ExecuteRequest_UpdateAppVpnScope:
		return appservice.CoreMutationUpdateAppVpnScope, contractv1.Operation_OPERATION_UPDATE_APP_VPN_SCOPE, operation.UpdateAppVpnScope, operation.UpdateAppVpnScope.GetProfileId(), nil
	case *contractv1.ExecuteRequest_SaveProfile:
		profileID := ""
		if operation.SaveProfile != nil && operation.SaveProfile.ProfileId != nil {
			profileID = operation.SaveProfile.GetProfileId()
		}
		return appservice.CoreMutationSaveProfile, contractv1.Operation_OPERATION_SAVE_PROFILE, operation.SaveProfile, profileID, nil
	case *contractv1.ExecuteRequest_ActivateProfile:
		return appservice.CoreMutationActivateProfile, contractv1.Operation_OPERATION_ACTIVATE_PROFILE, operation.ActivateProfile, operation.ActivateProfile.GetProfileId(), nil
	case *contractv1.ExecuteRequest_RenameProfile:
		return appservice.CoreMutationRenameProfile, contractv1.Operation_OPERATION_RENAME_PROFILE, operation.RenameProfile, operation.RenameProfile.GetProfileId(), nil
	case *contractv1.ExecuteRequest_DeleteProfile:
		return appservice.CoreMutationDeleteProfile, contractv1.Operation_OPERATION_DELETE_PROFILE, operation.DeleteProfile, operation.DeleteProfile.GetProfileId(), nil
	case *contractv1.ExecuteRequest_UpsertRuntimePolicy:
		return appservice.CoreMutationUpsertRuntimePolicy, contractv1.Operation_OPERATION_UPSERT_RUNTIME_POLICY, operation.UpsertRuntimePolicy, operation.UpsertRuntimePolicy.GetProfileId(), nil
	case *contractv1.ExecuteRequest_UpsertRuleOverlay:
		return appservice.CoreMutationUpsertRuleOverlay, contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY, operation.UpsertRuleOverlay, operation.UpsertRuleOverlay.GetProfileId(), nil
	case *contractv1.ExecuteRequest_DeleteRuleOverlay:
		return appservice.CoreMutationDeleteRuleOverlay, contractv1.Operation_OPERATION_DELETE_RULE_OVERLAY, operation.DeleteRuleOverlay, operation.DeleteRuleOverlay.GetProfileId(), nil
	case *contractv1.ExecuteRequest_ClearDecisionCache:
		return appservice.CoreMutationClearDecisionCache, contractv1.Operation_OPERATION_CLEAR_DECISION_CACHE, operation.ClearDecisionCache, operation.ClearDecisionCache.GetProfileId(), nil
	case *contractv1.ExecuteRequest_RestoreDecisionCache:
		return appservice.CoreMutationRestoreDecisionCache, contractv1.Operation_OPERATION_RESTORE_DECISION_CACHE, operation.RestoreDecisionCache, operation.RestoreDecisionCache.GetProfileId(), nil
	case *contractv1.ExecuteRequest_ClearRuntimeTargetEvidence:
		return appservice.CoreMutationClearRuntimeTargetEvidence, contractv1.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE, operation.ClearRuntimeTargetEvidence, operation.ClearRuntimeTargetEvidence.GetProfileId(), nil
	case *contractv1.ExecuteRequest_ApplyRuntimePersistentRepair:
		if operation.ApplyRuntimePersistentRepair == nil || operation.ApplyRuntimePersistentRepair.AcknowledgeExpandedScope == nil || operation.ApplyRuntimePersistentRepair.AcknowledgePriority == nil {
			return "", 0, nil, "", invalidRuntimeHostArgument("both reviewed acknowledgements must be explicit", "apply_runtime_persistent_repair")
		}
		return appservice.CoreMutationApplyRuntimePersistentRepair, contractv1.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR, operation.ApplyRuntimePersistentRepair, operation.ApplyRuntimePersistentRepair.GetProfileId(), nil
	case *contractv1.ExecuteRequest_RevokeRuntimePersistentRepair:
		return appservice.CoreMutationRevokeRuntimePersistentRepair, contractv1.Operation_OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR, operation.RevokeRuntimePersistentRepair, operation.RevokeRuntimePersistentRepair.GetProfileId(), nil
	case *contractv1.ExecuteRequest_SetRuntimePersistentRepairEnabled:
		return appservice.CoreMutationSetRuntimePersistentRepairEnabled, contractv1.Operation_OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED, operation.SetRuntimePersistentRepairEnabled, operation.SetRuntimePersistentRepairEnabled.GetProfileId(), nil
	case *contractv1.ExecuteRequest_ApplyRuntimeTemporaryTargetRoute:
		return appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, contractv1.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE, operation.ApplyRuntimeTemporaryTargetRoute, operation.ApplyRuntimeTemporaryTargetRoute.GetProfileId(), nil
	case *contractv1.ExecuteRequest_RevokeRuntimeTemporaryTargetRoute:
		return appservice.CoreMutationRevokeRuntimeTemporaryTargetRoute, contractv1.Operation_OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE, operation.RevokeRuntimeTemporaryTargetRoute, operation.RevokeRuntimeTemporaryTargetRoute.GetProfileId(), nil
	case *contractv1.ExecuteRequest_ClearRuntimeDiagnostics:
		return appservice.CoreMutationClearRuntimeDiagnostics, contractv1.Operation_OPERATION_CLEAR_RUNTIME_DIAGNOSTICS, operation.ClearRuntimeDiagnostics, operation.ClearRuntimeDiagnostics.GetProfileId(), nil
	case *contractv1.ExecuteRequest_AdoptLegacyRoutingPolicyAuthority:
		return appservice.CoreMutationAdoptLegacyRoutingPolicyAuthority, contractv1.Operation_OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY, operation.AdoptLegacyRoutingPolicyAuthority, "", nil
	default:
		return "", 0, nil, "", executionError{code: contractv1.ErrorCode_ERROR_CODE_UNSUPPORTED_OPERATION, message: "operation is not owned by the Core executor", field: "execute"}
	}
}

func validateEnvelope(request *contractv1.RequestEnvelope, now time.Time) *executionError {
	if request.ProtocolVersion == nil || request.GetProtocolVersion() != contractv1.ProtocolVersion {
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_PROTOCOL_MISMATCH, message: "control protocol version does not match Core", field: "protocol_version"}
	}
	if request.SchemaFingerprint == nil || request.GetSchemaFingerprint() != contractv1.SchemaFingerprint {
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_PROTOCOL_MISMATCH, message: "control schema fingerprint does not match Core", field: "schema_fingerprint"}
	}
	if request.RequestId == nil || !requestIDPattern.MatchString(request.GetRequestId()) {
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "request_id is invalid", field: "request_id"}
	}
	if request.DeadlineUnixMs == nil || request.GetDeadlineUnixMs() <= now.UnixMilli() || request.GetDeadlineUnixMs() > now.Add(maxDeadlineAhead).UnixMilli() {
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, message: "request deadline is missing, expired, or too far ahead", field: "deadline_unix_ms"}
	}
	if request.GetExecute() == nil || request.GetExecute().GetOperation() == nil {
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "Core control request has no execute operation", field: "execute"}
	}
	read := request.GetExecute().GetImportProfile() != nil ||
		request.GetExecute().GetPutProfileContent() != nil ||
		request.GetExecute().GetInitializeCore() != nil ||
		request.GetExecute().GetFlushCore() != nil ||
		request.GetExecute().GetCloseCore() != nil ||
		request.GetExecute().GetRedactText() != nil ||
		request.GetExecute().GetListProfiles() != nil ||
		request.GetExecute().GetGetProfileContent() != nil ||
		request.GetExecute().GetGetProfileDetail() != nil ||
		request.GetExecute().GetGetProfileLifecycle() != nil ||
		request.GetExecute().GetGetProfileRevision() != nil ||
		request.GetExecute().GetPreviewProfileUpdate() != nil ||
		request.GetExecute().GetGetAppVpnScope() != nil ||
		request.GetExecute().GetListBuiltInPolicies() != nil ||
		request.GetExecute().GetQueryMutation() != nil ||
		request.GetExecute().GetListMutations() != nil ||
		request.GetExecute().GetGetRuntimeConfig() != nil ||
		request.GetExecute().GetListRuntimeObservations() != nil ||
		request.GetExecute().GetListRuntimeMetricSamples() != nil ||
		request.GetExecute().GetListRuntimeChanges() != nil ||
		request.GetExecute().GetPrepareTunnelArtifact() != nil ||
		request.GetExecute().GetPreviewProfileArtifact() != nil ||
		request.GetExecute().GetReportMetricSamples() != nil ||
		request.GetExecute().GetReportRuntimeObservations() != nil ||
		request.GetExecute().GetReportRuntimeTargetEvidence() != nil ||
		request.GetExecute().GetReportRuntimeDnsEvidence() != nil ||
		request.GetExecute().GetReadRuntimeDnsEvidence() != nil ||
		request.GetExecute().GetReadRuntimeTargetEvidence() != nil ||
		request.GetExecute().GetReadRuntimePersistentRepairs() != nil ||
		request.GetExecute().GetReadProfileRepairInputs() != nil ||
		request.GetExecute().GetReadEnhancementGrantChoices() != nil ||
		request.GetExecute().GetPreviewEnhancementGrant() != nil ||
		request.GetExecute().GetReadEnhancementGrants() != nil ||
		request.GetExecute().GetReadRuntimeEnhancementTargetCache() != nil ||
		request.GetExecute().GetPreviewRuntimePersistentRepair() != nil ||
		request.GetExecute().GetReadRuntimeTemporaryTargetRoute() != nil ||
		request.GetExecute().GetPreviewRuntimeTemporaryTargetRoute() != nil ||
		request.GetExecute().GetPlanRuntimePaths() != nil ||
		request.GetExecute().GetBuildRoutePlanSnapshot() != nil
	maintenance := request.GetExecute().GetReconcileExpiredDecisionCaches() != nil
	if (read || maintenance) && request.GetMutationRef() != nil {
		message := "runtime read must not carry MutationRef"
		if maintenance {
			message = "Core maintenance request must not carry MutationRef"
		}
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: message, field: "mutation_ref"}
	}
	if !read && !maintenance && request.GetMutationRef() == nil {
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime mutation requires MutationRef", field: "mutation_ref"}
	}
	requiresProfileContentLease := request.GetExecute().GetImportProfile() != nil ||
		request.GetExecute().GetPreviewProfileArtifact() != nil
	acceptsProfileContentLease := requiresProfileContentLease ||
		request.GetExecute().GetPreviewProfileUpdate() != nil ||
		request.GetExecute().GetApplyProfileUpdate() != nil ||
		request.GetExecute().GetSaveProfile() != nil
	if requiresProfileContentLease && request.GetProfileContentLease() == nil {
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "profile content lease is required", field: "profile_content_lease"}
	}
	if !acceptsProfileContentLease && request.GetProfileContentLease() != nil {
		return &executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "profile content lease is forbidden for this operation", field: "profile_content_lease"}
	}
	return nil
}

func mutationReceipt(ref *contractv1.MutationRef, outcome *appservice.CoreMutationOutcome) (*contractv1.MutationReceipt, error) {
	state := contractv1.MutationState_MUTATION_STATE_UNSPECIFIED
	switch outcome.State {
	case appservice.MutationStateReserved:
		state = contractv1.MutationState_MUTATION_STATE_RESERVED
	case appservice.MutationStateRunning:
		state = contractv1.MutationState_MUTATION_STATE_RUNNING
	case appservice.MutationStateCommitted:
		state = contractv1.MutationState_MUTATION_STATE_COMMITTED
	case appservice.MutationStateRejectedTerminal:
		state = contractv1.MutationState_MUTATION_STATE_REJECTED_TERMINAL
	case appservice.MutationStateUnknown:
		state = contractv1.MutationState_MUTATION_STATE_UNKNOWN
	case appservice.MutationStateOutcomeEvicted:
		state = contractv1.MutationState_MUTATION_STATE_OUTCOME_EVICTED
	case appservice.MutationStateExpired:
		state = contractv1.MutationState_MUTATION_STATE_EXPIRED
	case appservice.MutationStateNotFound:
		state = contractv1.MutationState_MUTATION_STATE_NOT_FOUND
	}
	stateVersion, err := stateVersionMessage(outcome.StateVersion)
	if state == contractv1.MutationState_MUTATION_STATE_UNSPECIFIED || err != nil || outcome.CompletedUnixMS <= 0 {
		return nil, fmt.Errorf("Core returned an invalid terminal mutation receipt")
	}
	return &contractv1.MutationReceipt{
		Ref:            proto.Clone(ref).(*contractv1.MutationRef),
		State:          state,
		StateVersion:   stateVersion,
		TerminalUnixMs: outcome.CompletedUnixMS,
	}, nil
}

func compactMutationProfileID(raw json.RawMessage) (string, error) {
	var result struct {
		ObservationOnly               bool    `json:"observation_only,omitempty"`
		ObservationSourceSHA256       string  `json:"observation_source_sha256,omitempty"`
		ProfileID                     string  `json:"profile_id"`
		SelectorControlRevision       *uint64 `json:"selector_control_revision,omitempty"`
		TargetClearEpoch              *uint64 `json:"target_clear_epoch,omitempty"`
		TargetTransferControlRevision *uint64 `json:"target_transfer_control_revision,omitempty"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return "", err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return "", errors.New("multiple JSON values are forbidden")
	}
	canonical, err := json.Marshal(result)
	if err != nil || !bytes.Equal(canonical, raw) || strings.TrimSpace(result.ProfileID) == "" || strings.TrimSpace(result.ProfileID) != result.ProfileID {
		return "", errors.New("mutation result is not a canonical profile identifier")
	}
	return result.ProfileID, nil
}

func boundedRuntimeLimit(value uint32, defaultValue int, maximum int, field string) (int, error) {
	if value == 0 {
		return defaultValue, nil
	}
	if value > uint32(maximum) {
		return 0, executionError{code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime query limit exceeds the supported maximum", field: field}
	}
	return int(value), nil
}

type executionError struct {
	code      contractv1.ErrorCode
	message   string
	retryable bool
	field     string
}

func (e executionError) Error() string { return e.message }

func classifyExecutionError(err error) executionError {
	var classified executionError
	if errors.As(err, &classified) {
		classified.message = redactedMessage(classified.message, "Core control request failed")
		return classified
	}
	if errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			message:   "Enhancement control lane is busy; read current state before retrying",
			retryable: true,
		}
	}
	return executionError{
		code:    contractv1.ErrorCode_ERROR_CODE_INTERNAL,
		message: redactedMessage(err.Error(), "Core control request failed"),
	}
}

func mutationAPIExecutionError(err error) error {
	info, ok := appservice.ClassifyMutationError(err)
	if !ok {
		return err
	}
	return executionError{
		code:      mutationErrorCode(info.Code),
		message:   redactedMessage(err.Error(), "Core mutation request failed"),
		retryable: info.Retryable,
		field:     info.Field,
	}
}

func mutationErrorCode(code string) contractv1.ErrorCode {
	switch code {
	case "invalid_argument", "invalid_payload":
		return contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	case "not_found":
		return contractv1.ErrorCode_ERROR_CODE_NOT_FOUND
	case "conflict":
		return contractv1.ErrorCode_ERROR_CODE_CONFLICT
	case "failed_precondition", "expired":
		return contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION
	case "capacity_exhausted", "unavailable":
		return contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE
	case "persistence_failed":
		return contractv1.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED
	default:
		return contractv1.ErrorCode_ERROR_CODE_INTERNAL
	}
}

func errorEnvelope(
	request *contractv1.RequestEnvelope,
	now time.Time,
	requestID string,
	code contractv1.ErrorCode,
	message string,
	retryable bool,
	field string,
) *contractv1.ResponseEnvelope {
	protocolVersion := contractv1.ProtocolVersion
	schemaFingerprint := contractv1.SchemaFingerprint
	completed := now.UnixMilli()
	structured := &contractv1.StructuredError{
		Code:      code,
		Origin:    contractv1.ErrorOrigin_ERROR_ORIGIN_CORE,
		Message:   redactedMessage(message, "Core control request failed"),
		Retryable: retryable,
	}
	if field != "" {
		structured.FieldViolations = []*contractv1.FieldViolation{{Field: field, Description: structured.Message}}
	}
	return &contractv1.ResponseEnvelope{
		ProtocolVersion:   &protocolVersion,
		SchemaFingerprint: &schemaFingerprint,
		RequestId:         stringPointer(requestID),
		CompletedUnixMs:   &completed,
		TraceContext:      cloneRequestTrace(request),
		Response:          &contractv1.ResponseEnvelope_Error{Error: structured},
	}
}

func marshalBounded(response *contractv1.ResponseEnvelope) []byte {
	options := proto.MarshalOptions{Deterministic: true}
	// Size the typed tree before allocating its wire image. A projection that is
	// already over the transport budget must go straight to the bounded error
	// envelope instead of briefly allocating an equally oversized byte slice.
	if validResponseEnvelopeForTransport(response) &&
		proto.Size(response) <= maxResponseBytes {
		encoded, err := options.Marshal(response)
		if err == nil && len(encoded) <= maxResponseBytes {
			return encoded
		}
	}

	fallback := responseEncodingFailureEnvelope(response)
	encoded, err := options.Marshal(fallback)
	if err == nil && len(encoded) > 0 && len(encoded) <= maxResponseBytes {
		return encoded
	}

	// A malformed or unbounded correlation context must never make the
	// transport fallback malformed or unbounded in turn.
	encoded, err = options.Marshal(responseEncodingFailureEnvelope(nil))
	if err != nil || len(encoded) == 0 || len(encoded) > maxResponseBytes {
		return nil
	}
	return encoded
}

func validResponseEnvelopeForTransport(response *contractv1.ResponseEnvelope) bool {
	if !validResponseCorrelation(response) || containsUnknownFields(response.ProtoReflect()) {
		return false
	}
	switch payload := response.Response.(type) {
	case *contractv1.ResponseEnvelope_Negotiate:
		return payload != nil && payload.Negotiate != nil
	case *contractv1.ResponseEnvelope_Execute:
		return payload != nil && payload.Execute != nil
	case *contractv1.ResponseEnvelope_Cancel:
		return payload != nil && payload.Cancel != nil
	case *contractv1.ResponseEnvelope_Error:
		return payload != nil && payload.Error != nil
	default:
		return false
	}
}

func validResponseCorrelation(response *contractv1.ResponseEnvelope) bool {
	if response == nil ||
		response.ProtocolVersion == nil ||
		response.GetProtocolVersion() != contractv1.ProtocolVersion ||
		response.SchemaFingerprint == nil ||
		response.GetSchemaFingerprint() != contractv1.SchemaFingerprint ||
		response.RequestId == nil ||
		!requestIDPattern.MatchString(response.GetRequestId()) ||
		response.CompletedUnixMs == nil ||
		response.GetCompletedUnixMs() <= 0 {
		return false
	}
	trace := response.GetTraceContext()
	if trace == nil {
		return true
	}
	if containsUnknownFields(trace.ProtoReflect()) {
		return false
	}
	encoded, err := (proto.MarshalOptions{Deterministic: true}).Marshal(trace)
	return err == nil && len(encoded) <= maxRequestBytes
}

func responseEncodingFailureEnvelope(response *contractv1.ResponseEnvelope) *contractv1.ResponseEnvelope {
	protocolVersion := contractv1.ProtocolVersion
	schemaFingerprint := contractv1.SchemaFingerprint
	requestID := "invalid-request"
	completed := failClosedCompletedUnixMS
	var trace *contractv1.TraceContext
	if validResponseCorrelation(response) {
		protocolVersion = response.GetProtocolVersion()
		schemaFingerprint = response.GetSchemaFingerprint()
		requestID = response.GetRequestId()
		completed = response.GetCompletedUnixMs()
		trace = cloneTraceContext(response.GetTraceContext())
	}
	return &contractv1.ResponseEnvelope{
		ProtocolVersion:   &protocolVersion,
		SchemaFingerprint: &schemaFingerprint,
		RequestId:         &requestID,
		CompletedUnixMs:   &completed,
		TraceContext:      trace,
		Response: &contractv1.ResponseEnvelope_Error{Error: &contractv1.StructuredError{
			Code:    contractv1.ErrorCode_ERROR_CODE_INTERNAL,
			Origin:  contractv1.ErrorOrigin_ERROR_ORIGIN_CORE,
			Message: responseEncodingFailureMessage,
		}},
	}
}

func cloneRequestTrace(request *contractv1.RequestEnvelope) *contractv1.TraceContext {
	if request == nil {
		return nil
	}
	return cloneTraceContext(request.GetTraceContext())
}

func cloneTraceContext(trace *contractv1.TraceContext) *contractv1.TraceContext {
	if trace == nil {
		return nil
	}
	return proto.Clone(trace).(*contractv1.TraceContext)
}

func redactedMessage(value string, fallback string) string {
	value = strings.TrimSpace(redaction.String(value))
	if value == "" {
		return fallback
	}
	return value
}

func stringPointer(value string) *string { return &value }
