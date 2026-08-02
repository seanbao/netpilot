package controlv1

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

const previewProfileArtifactHostExecutionCapabilityField = "preview_profile_artifact.host_execution_capability"

func (e *Executor) executePreviewProfileArtifact(
	ctx context.Context,
	request *contractv1.PreviewProfileArtifactRequest,
	leaseMessage *contractv1.ProfileContentLease,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	if request == nil ||
		strings.TrimSpace(request.GetSourceName()) == "" ||
		request.GetSourceName() != strings.TrimSpace(request.GetSourceName()) ||
		len(request.GetSourceName()) > maxProfileSourceName {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview source name is invalid",
			field:   "preview_profile_artifact.source_name",
		}
	}
	descriptor, err := modelProfileContentDescriptor(request.GetContentDescriptor())
	if err != nil {
		return nil, previewProfileArtifactFieldError(err, "content_descriptor")
	}
	lease, err := modelProfileContentLease(leaseMessage)
	if err != nil {
		return nil, err
	}
	if lease.Descriptor != descriptor {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message: "profile content lease descriptor does not match artifact preview request",
			field:   "profile_content_lease.descriptor",
		}
	}
	baseProfileID, expectedBaseContentSHA256, err := previewProfileArtifactBase(request)
	if err != nil {
		return nil, err
	}
	minimum, err := modelStateVersion(request.GetMinimumStateVersion())
	if err != nil {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview minimum_state_version is invalid",
			field:   "preview_profile_artifact.minimum_state_version",
		}
	}
	if request.GetTarget() != contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview target is unsupported",
			field:   "preview_profile_artifact.target",
		}
	}
	expectedPolicySHA256 := request.GetExpectedPolicySha256()
	if expectedPolicySHA256 != "" && !contentSHA256Pattern.MatchString(expectedPolicySHA256) {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview expected_policy_sha256 is invalid",
			field:   "preview_profile_artifact.expected_policy_sha256",
		}
	}
	if request.SmartRouting != nil && expectedPolicySHA256 != "" {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview requires exactly one legacy or authoritative policy fence",
			field:   "preview_profile_artifact.expected_policy_sha256",
		}
	}
	if request.SmartRouting == nil && expectedPolicySHA256 == "" {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview requires a policy fence",
			field:   "preview_profile_artifact.smart_routing",
		}
	}
	hostExecutionCapability, err := modelTunnelArtifactHostExecutionCapability(
		request.GetHostExecutionCapability(),
	)
	if err != nil {
		return nil, rewriteExecutionField(
			err,
			tunnelArtifactHostExecutionCapabilityField,
			previewProfileArtifactHostExecutionCapabilityField,
		)
	}
	var smartRouting *bool
	if request.SmartRouting != nil {
		value := request.GetSmartRouting()
		smartRouting = &value
	}
	var clashAPI *model.ClashAPI
	if request.GetClashApi() != nil {
		clashAPI = &model.ClashAPI{
			Enabled:            request.GetClashApi().GetEnabled(),
			ExternalController: request.GetClashApi().GetExternalController(),
			Secret:             request.GetClashApi().GetSecret(),
		}
	}
	content, err := e.Service.ResolveProfileContent(ctx, lease, now)
	if err != nil {
		return nil, profileContentExecutionError(err)
	}
	result, err := e.Service.PreviewProfileArtifact(ctx, model.PreviewProfileArtifactRequest{
		SourceName:                       request.GetSourceName(),
		ContentDescriptor:                descriptor,
		Content:                          string(content),
		BaseProfileID:                    baseProfileID,
		ExpectedBaseProfileContentSHA256: expectedBaseContentSHA256,
		MinimumStateVersion:              minimum,
		Target:                           model.TunnelArtifactTargetMihomo,
		SmartRouting:                     smartRouting,
		ExpectedPolicySHA256:             expectedPolicySHA256,
		ClashAPI:                         clashAPI,
		HostExecutionCapability:          hostExecutionCapability,
	})
	if err != nil {
		if classified, ok := classifyPreviewProfileArtifactError(err); ok {
			return nil, classified
		}
		return nil, err
	}
	if result == nil ||
		result.ContentDescriptor != descriptor ||
		!equalOptionalString(result.BaseProfileID, baseProfileID) ||
		result.Target != model.TunnelArtifactTargetMihomo ||
		!result.SourceStateVersion.Covers(minimum) ||
		result.ConfigYAML == "" ||
		!configHashPattern.MatchString(result.ConfigHash) ||
		result.ValidUntilUnixSeconds < 0 ||
		!result.HostExecutionCapability.Equal(hostExecutionCapability) ||
		result.ExecutionSummary == nil {
		return nil, fmt.Errorf("Core returned an invalid profile artifact preview projection")
	}
	hostExecutionMessage, err := tunnelArtifactHostExecutionCapabilityMessage(
		result.HostExecutionCapability,
	)
	if err != nil {
		return nil, err
	}
	if !proto.Equal(hostExecutionMessage, request.GetHostExecutionCapability()) {
		return nil, fmt.Errorf(
			"Core returned a profile artifact preview for a different host execution capability",
		)
	}
	sourceVersion, err := stateVersionMessage(result.SourceStateVersion)
	if err != nil {
		return nil, fmt.Errorf("map profile artifact preview source version: %w", err)
	}
	warnings := make([]string, 0, len(result.Warnings))
	if len(result.Warnings) > maxArtifactWarnings {
		return nil, fmt.Errorf("Core returned too many profile artifact preview warnings")
	}
	for index, warning := range result.Warnings {
		if strings.TrimSpace(warning) == "" || len(warning) > maxArtifactMetadataText {
			return nil, fmt.Errorf(
				"Core returned invalid profile artifact preview warning %d",
				index,
			)
		}
		warnings = append(warnings, warning)
	}
	rules := make([]*contractv1.CompiledRuntimeRule, 0, len(result.RuntimeRulesApplied))
	if len(result.RuntimeRulesApplied) > maxArtifactRuntimeRules {
		return nil, fmt.Errorf("Core returned too many applied profile artifact preview rules")
	}
	for index, rule := range result.RuntimeRulesApplied {
		mapped, mapErr := compiledRuntimeRuleMessage(rule)
		if mapErr != nil {
			return nil, fmt.Errorf(
				"map applied profile artifact preview rule %d: %w",
				index,
				mapErr,
			)
		}
		rules = append(rules, mapped)
	}
	executionSummary, err := tunnelArtifactExecutionSummaryMessage(result.ExecutionSummary)
	if err != nil {
		return nil, fmt.Errorf("map profile artifact preview execution summary: %w", err)
	}
	policyEvidence, err := routingPolicyEvidenceMessage(result.RoutingPolicyEvidence)
	if err != nil {
		return nil, fmt.Errorf("map profile artifact preview routing-policy evidence: %w", err)
	}
	policyImpact, err := routingPolicyImpactMessage(result.RoutingPolicyImpact)
	if err != nil {
		return nil, fmt.Errorf("map profile artifact preview routing-policy impact: %w", err)
	}
	if expectedPolicySHA256 != "" {
		if policyEvidence == nil || policyImpact == nil ||
			policyEvidence.GetPolicySha256() != expectedPolicySHA256 {
			return nil, fmt.Errorf("Core returned a profile preview for a different routing policy")
		}
	} else if policyEvidence != nil || policyImpact != nil {
		return nil, fmt.Errorf("legacy profile preview unexpectedly returned authoritative routing-policy evidence")
	}
	size := result.ContentDescriptor.ContentSizeBytes
	hash := result.ContentDescriptor.ContentSHA256
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_PreviewProfileArtifact{
			PreviewProfileArtifact: &contractv1.PreviewProfileArtifactResponse{
				ContentDescriptor: &contractv1.ProfileContentDescriptor{
					ContentSizeBytes: &size,
					ContentSha256:    &hash,
				},
				BaseProfileId:           cloneOptionalString(result.BaseProfileID),
				SourceStateVersion:      sourceVersion,
				Target:                  contractv1.TunnelArtifactTarget_TUNNEL_ARTIFACT_TARGET_MIHOMO,
				ConfigYaml:              result.ConfigYAML,
				ConfigHash:              result.ConfigHash,
				Warnings:                warnings,
				RuntimeRulesApplied:     rules,
				ValidUntilUnixSeconds:   result.ValidUntilUnixSeconds,
				HostExecutionCapability: hostExecutionMessage,
				ExecutionSummary:        executionSummary,
				RoutingPolicyEvidence:   policyEvidence,
				RoutingPolicyImpact:     policyImpact,
			},
		},
	}, nil
}

func previewProfileArtifactBase(
	request *contractv1.PreviewProfileArtifactRequest,
) (*string, *string, error) {
	if (request.BaseProfileId == nil) !=
		(request.ExpectedBaseProfileContentSha256 == nil) {
		return nil, nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview base fields must be supplied together",
			field:   "preview_profile_artifact.base_profile_id",
		}
	}
	if request.BaseProfileId == nil {
		return nil, nil, nil
	}
	profileID := request.GetBaseProfileId()
	if strings.TrimSpace(profileID) == "" ||
		profileID != strings.TrimSpace(profileID) ||
		len(profileID) > 256 {
		return nil, nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview base_profile_id is invalid",
			field:   "preview_profile_artifact.base_profile_id",
		}
	}
	expected := request.GetExpectedBaseProfileContentSha256()
	if !contentSHA256Pattern.MatchString(expected) {
		return nil, nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview base content hash is invalid",
			field:   "preview_profile_artifact.expected_base_profile_content_sha256",
		}
	}
	return &profileID, &expected, nil
}

func classifyPreviewProfileArtifactError(err error) (executionError, bool) {
	switch {
	case errors.Is(err, context.Canceled):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
			message:   "profile artifact preview was cancelled",
			retryable: true,
		}, true
	case errors.Is(err, context.DeadlineExceeded):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
			message:   "profile artifact preview exceeded its deadline",
			retryable: true,
		}, true
	case errors.Is(err, appservice.ErrProfileNotFound):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_NOT_FOUND,
			message: "profile artifact preview base profile was not found",
			field:   "preview_profile_artifact.base_profile_id",
		}, true
	case errors.Is(err, appservice.ErrProfileContentHashMismatch):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message: "profile artifact preview base profile changed after it was read",
			field:   "preview_profile_artifact.expected_base_profile_content_sha256",
		}, true
	case errors.Is(err, appservice.ErrPrepareTunnelArtifactLineageMismatch):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "Core state lineage changed; refresh authoritative state before previewing the profile artifact",
			field:   "preview_profile_artifact.minimum_state_version",
		}, true
	case errors.Is(err, appservice.ErrPrepareTunnelArtifactMinimumTooNew):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			message:   "Core has not reached the requested state version",
			retryable: true,
			field:     "preview_profile_artifact.minimum_state_version",
		}, true
	case errors.Is(err, appservice.ErrPrepareTunnelArtifactCacheExpired):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message:   "Core decision-cache expiry must be reconciled before previewing the profile artifact",
			retryable: true,
			field:     "preview_profile_artifact.base_profile_id",
		}, true
	case errors.Is(err, appservice.ErrTunnelArtifactPolicyFenceInvalid):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile artifact preview routing-policy fence is invalid",
			field:   "preview_profile_artifact.expected_policy_sha256",
		}, true
	case errors.Is(err, appservice.ErrTunnelArtifactPolicyConflict):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message:   "routing policy changed; refresh the authoritative bundle and retry",
			retryable: true,
			field:     "preview_profile_artifact.expected_policy_sha256",
		}, true
	case errors.Is(err, appservice.ErrTunnelArtifactPolicyNotApplicable):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "routing policy is not applicable to the current Profile",
			field:   "preview_profile_artifact.expected_policy_sha256",
		}, true
	case errors.Is(err, appservice.ErrTunnelArtifactOwnerRuleUnsupported):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message:   "the draft uses PROCESS/UID or unauditable classical rules, but this Host cannot resolve connection owners; remove those rules before starting VPN",
			retryable: false,
			field:     "preview_profile_artifact.content_descriptor",
		}, true
	case errors.Is(err, appservice.ErrPreviewProfileArtifactCompile):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "the staged profile draft cannot be compiled into a Mihomo artifact",
			field:   "preview_profile_artifact.content_descriptor",
		}, true
	default:
		return executionError{}, false
	}
}

func rewriteExecutionField(err error, oldField string, newField string) error {
	var classified executionError
	if !errors.As(err, &classified) {
		return err
	}
	if strings.HasPrefix(classified.field, oldField) {
		classified.field = newField + strings.TrimPrefix(classified.field, oldField)
	}
	return classified
}

func previewProfileArtifactFieldError(err error, suffix string) error {
	var classified executionError
	if !errors.As(err, &classified) {
		return err
	}
	classified.field = "preview_profile_artifact." + suffix
	return classified
}

func equalOptionalString(first *string, second *string) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}

func cloneOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
