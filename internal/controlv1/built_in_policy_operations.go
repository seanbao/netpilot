package controlv1

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

const (
	maxBuiltInPolicyResponseBytes = 64 * 1024
	maxBuiltInPolicyCount         = 32
	maxBuiltInPolicyIssueCount    = 16
	maxRoutingPolicyKeyBytes      = 128
)

var (
	builtInPolicyIDPattern  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	routingPolicyKeyPattern = regexp.MustCompile(`^[a-z0-9_.-]{1,128}$`)
)

func (e *Executor) executeListBuiltInPolicies(
	ctx context.Context,
	request *contractv1.ListBuiltInPoliciesRequest,
) (*contractv1.ExecuteResponse, error) {
	if request == nil || strings.TrimSpace(request.GetProfileId()) == "" ||
		request.GetProfileId() != strings.TrimSpace(request.GetProfileId()) ||
		len(request.GetProfileId()) > 256 {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "built-in policy profile_id is invalid",
			field:   "list_built_in_policies.profile_id",
		}
	}
	if !contentSHA256Pattern.MatchString(request.GetExpectedProfileContentSha256()) {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "built-in policy expected_profile_content_sha256 is invalid",
			field:   "list_built_in_policies.expected_profile_content_sha256",
		}
	}
	var minimum *model.StateVersion
	if request.GetMinimumStateVersion() != nil {
		parsed, err := modelStateVersion(request.GetMinimumStateVersion())
		if err != nil {
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "built-in policy minimum_state_version is invalid",
				field:   "list_built_in_policies.minimum_state_version",
			}
		}
		minimum = &parsed
	}
	catalog, err := e.Service.ListBuiltInPolicies(ctx, model.ListBuiltInPoliciesRequest{
		ProfileID:                    request.GetProfileId(),
		ExpectedProfileContentSHA256: request.GetExpectedProfileContentSha256(),
		MinimumStateVersion:          minimum,
	})
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_CANCELLED, message: "built-in policy read was cancelled", retryable: true}
		case errors.Is(err, context.DeadlineExceeded):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, message: "built-in policy read exceeded its deadline", retryable: true}
		case errors.Is(err, appservice.ErrProfileNotFound):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_NOT_FOUND, message: "built-in policy profile was not found", field: "list_built_in_policies.profile_id"}
		case errors.Is(err, appservice.ErrProfileContentHashMismatch):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "built-in policy Profile content changed; refresh and retry", retryable: true, field: "list_built_in_policies.expected_profile_content_sha256"}
		case errors.Is(err, appservice.ErrBuiltInPolicyMinimumStateVersion):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "built-in policy snapshot does not cover the requested Core version", retryable: true, field: "list_built_in_policies.minimum_state_version"}
		case errors.Is(err, appservice.ErrBuiltInPolicyCatalogInconsistent):
			return nil, executionError{code: contractv1.ErrorCode_ERROR_CODE_INTERNAL, message: "built-in policy catalog is internally inconsistent", field: "list_built_in_policies"}
		default:
			return nil, err
		}
	}
	mapped, err := builtInPolicyCatalogMessage(catalog)
	if err != nil {
		return nil, fmt.Errorf("map built-in policy catalog: %w", err)
	}
	if size := proto.Size(mapped); size <= 0 || size >= maxBuiltInPolicyResponseBytes {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "built-in policy catalog exceeds its response budget",
			field:   "list_built_in_policies",
		}
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ListBuiltInPolicies{ListBuiltInPolicies: mapped},
	}, nil
}

func builtInPolicyCatalogMessage(
	catalog *model.BuiltInPolicyCatalog,
) (*contractv1.ListBuiltInPoliciesResponse, error) {
	if catalog == nil || strings.TrimSpace(catalog.ProfileID) == "" ||
		catalog.ProfileID != strings.TrimSpace(catalog.ProfileID) ||
		len(catalog.ProfileID) > 256 ||
		!contentSHA256Pattern.MatchString(catalog.ProfileContentSHA256) ||
		!contentSHA256Pattern.MatchString(catalog.CatalogSHA256) ||
		len(catalog.Policies) == 0 || len(catalog.Policies) > maxBuiltInPolicyCount {
		return nil, errors.New("built-in policy catalog identity or size is invalid")
	}
	version, err := stateVersionMessage(catalog.StateVersion)
	if err != nil {
		return nil, fmt.Errorf("built-in policy catalog state version: %w", err)
	}
	response := &contractv1.ListBuiltInPoliciesResponse{
		ProfileId:            catalog.ProfileID,
		ProfileContentSha256: catalog.ProfileContentSHA256,
		StateVersion:         version,
		CatalogSha256:        catalog.CatalogSHA256,
		Policies:             make([]*contractv1.BuiltInPolicyResolution, 0, len(catalog.Policies)),
	}
	seenRefs := make(map[model.BuiltInPolicyRef]struct{}, len(catalog.Policies))
	seenOrders := make(map[uint32]struct{}, len(catalog.Policies))
	var previousOrder uint32
	for index, resolution := range catalog.Policies {
		if _, exists := seenRefs[resolution.Ref]; exists {
			return nil, fmt.Errorf("built-in policy resolution %d repeats ref", index)
		}
		if _, exists := seenOrders[resolution.DisplayOrder]; exists ||
			resolution.DisplayOrder == 0 || resolution.DisplayOrder <= previousOrder {
			return nil, fmt.Errorf("built-in policy resolution %d has unstable order", index)
		}
		seenRefs[resolution.Ref] = struct{}{}
		seenOrders[resolution.DisplayOrder] = struct{}{}
		previousOrder = resolution.DisplayOrder
		mapped, mapErr := builtInPolicyResolutionMessage(resolution, catalog.ProfileID)
		if mapErr != nil {
			return nil, fmt.Errorf("built-in policy resolution %d: %w", index, mapErr)
		}
		response.Policies = append(response.Policies, mapped)
	}
	return response, nil
}

func builtInPolicyResolutionMessage(
	resolution model.BuiltInPolicyResolution,
	profileID string,
) (*contractv1.BuiltInPolicyResolution, error) {
	ref, err := builtInPolicyRefMessage(resolution.Ref)
	if err != nil {
		return nil, err
	}
	for name, value := range map[string]string{
		"display_name_key": resolution.DisplayNameKey,
		"description_key":  resolution.DescriptionKey,
		"icon_key":         resolution.IconKey,
	} {
		if len(value) == 0 || len(value) > maxRoutingPolicyKeyBytes || !routingPolicyKeyPattern.MatchString(value) {
			return nil, fmt.Errorf("%s is invalid", name)
		}
	}
	compatibility, err := routingPolicyCompatibilityValue(resolution.Compatibility)
	if err != nil {
		return nil, err
	}
	if len(resolution.Issues) > maxBuiltInPolicyIssueCount ||
		(resolution.Resolved == nil) == (len(resolution.Issues) == 0) {
		return nil, errors.New("resolution bundle/issues presence is invalid")
	}
	mapped := &contractv1.BuiltInPolicyResolution{
		Ref:                        ref,
		DisplayNameKey:             resolution.DisplayNameKey,
		DescriptionKey:             resolution.DescriptionKey,
		IconKey:                    resolution.IconKey,
		DisplayOrder:               resolution.DisplayOrder,
		Compatibility:              compatibility,
		RequiresProxyPathSelection: resolution.RequiresProxyPathSelection,
	}
	if resolution.Resolved != nil {
		mapped.Resolved, err = routingPolicyBundleMessage(*resolution.Resolved, profileID)
		if err != nil {
			return nil, err
		}
	}
	for index, issue := range resolution.Issues {
		mappedIssue, mapErr := routingPolicyIssueMessage(issue)
		if mapErr != nil {
			return nil, fmt.Errorf("issues[%d]: %w", index, mapErr)
		}
		mapped.Issues = append(mapped.Issues, mappedIssue)
	}
	return mapped, nil
}

func builtInPolicyRefMessage(ref model.BuiltInPolicyRef) (*contractv1.BuiltInPolicyRef, error) {
	if !builtInPolicyIDPattern.MatchString(ref.ID) || ref.Version == 0 || ref.Version > 1<<31-1 {
		return nil, errors.New("built-in policy ref is invalid")
	}
	return &contractv1.BuiltInPolicyRef{Id: ref.ID, Version: ref.Version}, nil
}

func routingPolicyBundleMessage(
	bundle model.RoutingPolicyBundle,
	profileID string,
) (*contractv1.RoutingPolicyBundle, error) {
	if bundle.ProfileID != profileID ||
		!contentSHA256Pattern.MatchString(bundle.ResolvedProfileContentSHA256) ||
		len(bundle.Issues) > maxBuiltInPolicyIssueCount {
		return nil, errors.New("routing-policy bundle identity or presence is invalid")
	}
	mode, err := routingPolicyModeValue(bundle.Mode)
	if err != nil {
		return nil, err
	}
	compatibility, err := routingPolicyCompatibilityValue(bundle.Compatibility)
	if err != nil {
		return nil, err
	}
	migration, err := routingPolicyMigrationStateValue(bundle.MigrationState)
	if err != nil {
		return nil, err
	}
	policy, err := runtimePolicyMessage(bundle.RuntimePolicy, profileID)
	if err != nil {
		return nil, err
	}
	legacyMigration := bundle.Mode == model.RoutingPolicyModeCustom &&
		bundle.BuiltIn == nil && bundle.DynamicRulesEnabled == nil &&
		bundle.PolicySHA256 == "" &&
		bundle.Compatibility == model.RoutingPolicyCompatibilityMigrationRequired &&
		bundle.MigrationState == model.RoutingPolicyMigrationLegacyHostPreferenceNeeded
	if !legacyMigration && (bundle.DynamicRulesEnabled == nil ||
		!contentSHA256Pattern.MatchString(bundle.PolicySHA256)) {
		return nil, errors.New("authoritative routing-policy bundle hash or dynamic-rules presence is invalid")
	}
	mapped := &contractv1.RoutingPolicyBundle{
		ProfileId:                    profileID,
		Mode:                         mode,
		RuntimePolicy:                policy,
		PolicySha256:                 bundle.PolicySHA256,
		ResolvedProfileContentSha256: bundle.ResolvedProfileContentSHA256,
		Compatibility:                compatibility,
		MigrationState:               migration,
	}
	if bundle.DynamicRulesEnabled != nil {
		dynamicRulesEnabled := *bundle.DynamicRulesEnabled
		mapped.DynamicRulesEnabled = &dynamicRulesEnabled
	}
	if mode == contractv1.RoutingPolicyMode_ROUTING_POLICY_MODE_BUILT_IN {
		if bundle.BuiltIn == nil {
			return nil, errors.New("built-in routing-policy bundle has no ref")
		}
		mapped.BuiltIn, err = builtInPolicyRefMessage(*bundle.BuiltIn)
		if err != nil {
			return nil, err
		}
	} else if bundle.BuiltIn != nil {
		return nil, errors.New("custom routing-policy bundle has a built-in ref")
	}
	for index, issue := range bundle.Issues {
		mappedIssue, mapErr := routingPolicyIssueMessage(issue)
		if mapErr != nil {
			return nil, fmt.Errorf("bundle issues[%d]: %w", index, mapErr)
		}
		mapped.Issues = append(mapped.Issues, mappedIssue)
	}
	if compatibility == contractv1.RoutingPolicyCompatibility_ROUTING_POLICY_COMPATIBILITY_APPLICABLE && len(mapped.Issues) != 0 {
		return nil, errors.New("applicable routing-policy bundle has issues")
	}
	return mapped, nil
}

func routingPolicyIssueMessage(issue model.RoutingPolicyIssue) (*contractv1.RoutingPolicyIssue, error) {
	if len(issue.Code) == 0 || len(issue.Code) > maxRoutingPolicyKeyBytes ||
		!routingPolicyKeyPattern.MatchString(issue.Code) ||
		len(issue.MessageKey) == 0 || len(issue.MessageKey) > maxRoutingPolicyKeyBytes ||
		!routingPolicyKeyPattern.MatchString(issue.MessageKey) ||
		len(issue.Field) > maxRoutingPolicyKeyBytes ||
		(issue.Field != "" && !routingPolicyKeyPattern.MatchString(issue.Field)) {
		return nil, errors.New("routing-policy issue key is invalid")
	}
	mapped := &contractv1.RoutingPolicyIssue{
		Code: issue.Code, MessageKey: issue.MessageKey, Field: issue.Field,
	}
	if issue.Path != nil {
		path, err := runtimePathMessage(*issue.Path)
		if err != nil {
			return nil, err
		}
		mapped.Path = path
	}
	return mapped, nil
}

func routingPolicyEvidenceMessage(
	evidence *model.RoutingPolicyEvidence,
) (*contractv1.RoutingPolicyEvidence, error) {
	if evidence == nil {
		return nil, nil
	}
	if !contentSHA256Pattern.MatchString(evidence.PolicySHA256) ||
		!contentSHA256Pattern.MatchString(evidence.ProfileContentSHA256) ||
		evidence.DynamicRulesEnabled == nil {
		return nil, errors.New("routing-policy evidence identity or presence is invalid")
	}
	mode, err := routingPolicyModeValue(evidence.Mode)
	if err != nil {
		return nil, err
	}
	dynamicRulesEnabled := *evidence.DynamicRulesEnabled
	mapped := &contractv1.RoutingPolicyEvidence{
		PolicySha256:         evidence.PolicySHA256,
		Mode:                 mode,
		DynamicRulesEnabled:  &dynamicRulesEnabled,
		ProfileContentSha256: evidence.ProfileContentSHA256,
	}
	if evidence.Mode == model.RoutingPolicyModeBuiltIn {
		if evidence.BuiltIn == nil {
			return nil, errors.New("built-in routing-policy evidence has no ref")
		}
		mapped.BuiltIn, err = builtInPolicyRefMessage(*evidence.BuiltIn)
		if err != nil {
			return nil, err
		}
	} else if evidence.BuiltIn != nil {
		return nil, errors.New("custom routing-policy evidence has a built-in ref")
	}
	return mapped, nil
}

func routingPolicyImpactMessage(
	impact *model.RoutingPolicyImpact,
) (*contractv1.RoutingPolicyImpact, error) {
	if impact == nil {
		return nil, nil
	}
	if !contentSHA256Pattern.MatchString(impact.OldProfileContentSHA256) ||
		!contentSHA256Pattern.MatchString(impact.NewProfileContentSHA256) ||
		!contentSHA256Pattern.MatchString(impact.OldPolicySHA256) ||
		(impact.NewPolicySHA256 != "" && !contentSHA256Pattern.MatchString(impact.NewPolicySHA256)) ||
		len(impact.Issues) > maxBuiltInPolicyIssueCount {
		return nil, errors.New("routing-policy impact identity or size is invalid")
	}
	compatibility, err := routingPolicyCompatibilityValue(impact.Compatibility)
	if err != nil {
		return nil, err
	}
	mapped := &contractv1.RoutingPolicyImpact{
		OldProfileContentSha256: impact.OldProfileContentSHA256,
		NewProfileContentSha256: impact.NewProfileContentSHA256,
		OldPolicySha256:         impact.OldPolicySHA256,
		NewPolicySha256:         impact.NewPolicySHA256,
		Compatibility:           compatibility,
		RequiresUserDecision:    impact.RequiresUserDecision,
	}
	for index, issue := range impact.Issues {
		mappedIssue, mapErr := routingPolicyIssueMessage(issue)
		if mapErr != nil {
			return nil, fmt.Errorf("impact issues[%d]: %w", index, mapErr)
		}
		mapped.Issues = append(mapped.Issues, mappedIssue)
	}
	if compatibility == contractv1.RoutingPolicyCompatibility_ROUTING_POLICY_COMPATIBILITY_APPLICABLE && len(mapped.Issues) != 0 {
		return nil, errors.New("applicable routing-policy impact has issues")
	}
	return mapped, nil
}

func routingPolicyModeValue(value model.RoutingPolicyMode) (contractv1.RoutingPolicyMode, error) {
	switch value {
	case model.RoutingPolicyModeBuiltIn:
		return contractv1.RoutingPolicyMode_ROUTING_POLICY_MODE_BUILT_IN, nil
	case model.RoutingPolicyModeCustom:
		return contractv1.RoutingPolicyMode_ROUTING_POLICY_MODE_CUSTOM, nil
	default:
		return contractv1.RoutingPolicyMode_ROUTING_POLICY_MODE_UNSPECIFIED, errors.New("routing-policy mode is invalid")
	}
}

func routingPolicyCompatibilityValue(value model.RoutingPolicyCompatibility) (contractv1.RoutingPolicyCompatibility, error) {
	switch value {
	case model.RoutingPolicyCompatibilityApplicable:
		return contractv1.RoutingPolicyCompatibility_ROUTING_POLICY_COMPATIBILITY_APPLICABLE, nil
	case model.RoutingPolicyCompatibilityNeedsPathSelection:
		return contractv1.RoutingPolicyCompatibility_ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION, nil
	case model.RoutingPolicyCompatibilityProfileChanged:
		return contractv1.RoutingPolicyCompatibility_ROUTING_POLICY_COMPATIBILITY_PROFILE_CHANGED, nil
	case model.RoutingPolicyCompatibilityTemplateUnavailable:
		return contractv1.RoutingPolicyCompatibility_ROUTING_POLICY_COMPATIBILITY_TEMPLATE_UNAVAILABLE, nil
	case model.RoutingPolicyCompatibilityMigrationRequired:
		return contractv1.RoutingPolicyCompatibility_ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED, nil
	default:
		return contractv1.RoutingPolicyCompatibility_ROUTING_POLICY_COMPATIBILITY_UNSPECIFIED, errors.New("routing-policy compatibility is invalid")
	}
}

func routingPolicyMigrationStateValue(value model.RoutingPolicyMigrationState) (contractv1.RoutingPolicyMigrationState, error) {
	switch value {
	case model.RoutingPolicyMigrationNotRequired:
		return contractv1.RoutingPolicyMigrationState_ROUTING_POLICY_MIGRATION_STATE_NOT_REQUIRED, nil
	case model.RoutingPolicyMigrationLegacyHostPreferenceNeeded:
		return contractv1.RoutingPolicyMigrationState_ROUTING_POLICY_MIGRATION_STATE_LEGACY_HOST_PREFERENCE_REQUIRED, nil
	case model.RoutingPolicyMigrationAdopted:
		return contractv1.RoutingPolicyMigrationState_ROUTING_POLICY_MIGRATION_STATE_ADOPTED, nil
	default:
		return contractv1.RoutingPolicyMigrationState_ROUTING_POLICY_MIGRATION_STATE_UNSPECIFIED, errors.New("routing-policy migration state is invalid")
	}
}
