package controlv1

import (
	"context"
	"errors"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

func profileLifecycleError(err error) error {
	if err == nil {
		return nil
	}
	code := contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT
	var target interface {
		error
		FieldLocation() string
	}
	if errors.As(err, &target) {
		return executionError{code: code, message: err.Error(), field: "profile_lifecycle." + target.FieldLocation()}
	}
	if errors.Is(err, appservice.ErrProfileConfigurationChanged) || errors.Is(err, appservice.ErrProfileRepairInputsChanged) {
		code = contractv1.ErrorCode_ERROR_CODE_CONFLICT
	}
	if errors.Is(err, appservice.ErrProfileNotFound) {
		code = contractv1.ErrorCode_ERROR_CODE_NOT_FOUND
	}
	return executionError{code: code, message: err.Error(), field: "profile_lifecycle"}
}

func (e *Executor) executeGetProfileLifecycle(ctx context.Context, request *contractv1.GetProfileLifecycleRequest) (*contractv1.ExecuteResponse, error) {
	result, err := e.Service.GetProfileLifecycle(ctx, request.GetProfileId())
	if err != nil {
		return nil, profileLifecycleError(err)
	}
	mapped := &contractv1.GetProfileLifecycleResponse{ProfileId: result.ProfileID, ConfigurationRevision: result.ConfigurationRevision, RepairStateRevision: result.RepairStateRevision}
	for _, revision := range result.Revisions {
		mapped.Revisions = append(mapped.Revisions, &contractv1.ProfileRevisionSummary{
			RevisionId: revision.RevisionID, SourceName: revision.SourceName, ContentSha256: revision.ContentSHA256,
			SavedUnixSeconds: revision.SavedUnixSeconds, NodeCount: revision.NodeCount, RuleCount: revision.RuleCount,
		})
	}
	if metadata := result.Subscription; metadata != nil {
		mapped.Subscription = &contractv1.ProfileSubscriptionMetadata{
			Url: metadata.URL, DisplayUrl: metadata.DisplayURL, UrlSha256: metadata.URLSHA256,
			LastAppliedUnixSeconds: metadata.LastAppliedUnixSeconds, LastContentSha256: metadata.LastContentSHA256,
			SourceId: metadata.EffectiveSourceID(), TrustedLanHttps: metadata.TrustedLANHTTPS,
		}
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_GetProfileLifecycle{GetProfileLifecycle: mapped}}, nil
}

func (e *Executor) executeGetProfileRevision(ctx context.Context, request *contractv1.GetProfileRevisionRequest) (*contractv1.ExecuteResponse, error) {
	result, err := e.Service.GetProfileRevision(ctx, model.GetProfileRevisionRequest{ProfileID: request.GetProfileId(), RevisionID: request.GetRevisionId(),
		ExpectedConfigurationRevision: request.GetExpectedConfigurationRevision(), OffsetBytes: request.GetOffsetBytes(), MaxChunkBytes: request.GetMaxChunkBytes()})
	if err != nil {
		return nil, profileLifecycleError(err)
	}
	size, hash := result.BackupDescriptor.ContentSizeBytes, result.BackupDescriptor.ContentSHA256
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_GetProfileRevision{GetProfileRevision: &contractv1.GetProfileRevisionResponse{
		BackupDescriptor: &contractv1.ProfileContentDescriptor{ContentSizeBytes: &size, ContentSha256: &hash}, OffsetBytes: result.OffsetBytes, Chunk: result.Chunk, Complete: result.Complete,
	}}}, nil
}

func profileUpdateCommandModel(request *contractv1.ProfileUpdateCommand) (model.ProfileUpdateCommand, error) {
	if request == nil {
		return model.ProfileUpdateCommand{}, errors.New("profile update command is required")
	}
	command := model.ProfileUpdateCommand{ProfileID: request.ProfileId, ExpectedConfigurationRevision: request.GetExpectedConfigurationRevision(),
		ExpectedRepairStateRevision:  request.GetExpectedRepairStateRevision(),
		ExpectedSubscriptionSourceID: request.GetExpectedSubscriptionSourceId(),
		NewSubscriptionURL:           request.GetNewSubscriptionUrl(), NewSubscriptionTrustedLANHTTPS: request.GetNewSubscriptionTrustedLanHttps(),
		Kind: model.ProfileUpdateKind(request.GetKind().String()), SourceName: request.GetSourceName(), RevisionID: request.GetRevisionId(), SubscriptionURLSHA256: request.GetSubscriptionUrlSha256()}
	if request.GetContentDescriptor() != nil {
		descriptor, err := modelProfileContentDescriptor(request.GetContentDescriptor())
		if err != nil {
			return command, err
		}
		command.ContentDescriptor = &descriptor
	}
	return command, nil
}

func (e *Executor) executePreviewProfileUpdate(ctx context.Context, request *contractv1.PreviewProfileUpdateRequest, attachment *contractv1.ProfileContentLease, now time.Time) (*contractv1.ExecuteResponse, error) {
	command, err := profileUpdateCommandModel(request.GetCommand())
	if err != nil {
		return nil, profileLifecycleError(err)
	}
	var lease *model.ProfileContentLease
	if attachment != nil {
		value, err := modelProfileContentLease(attachment)
		if err != nil {
			return nil, err
		}
		lease = &value
	}
	result, err := e.Service.PreviewProfileUpdate(ctx, command, lease, now)
	if err != nil {
		return nil, profileLifecycleError(err)
	}
	profile, err := profileMessage(result.Profile)
	if err != nil {
		return nil, err
	}
	currentSettings, err := profileUpdateSettingsSummaryMessage(result.CurrentSettings)
	if err != nil {
		return nil, err
	}
	candidateSettings, err := profileUpdateSettingsSummaryMessage(result.CandidateSettings)
	if err != nil {
		return nil, err
	}
	if candidateSettings == nil {
		return nil, errors.New("profile update candidate settings are unavailable")
	}
	overlaysChanged, scopeChanged := result.OverlayRulesChanged, result.AppScopeSelectionChanged
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_PreviewProfileUpdate{PreviewProfileUpdate: &contractv1.PreviewProfileUpdateResponse{
		Profile: profile, ExpectedConfigurationRevision: result.ExpectedConfigurationRevision, PreservesUserConfiguration: result.PreservesUserConfiguration,
		RestoredRuleCount: result.RestoredRuleCount, Warnings: result.Warnings,
		ExpectedRepairStateRevision: result.ExpectedRepairStateRevision, RestoredRepairInputCount: result.RestoredRepairInputCount,
		CurrentSettings: currentSettings, CandidateSettings: candidateSettings,
		OverlayRulesChanged: &overlaysChanged, AppScopeSelectionChanged: &scopeChanged,
	}}}, nil
}

func profileUpdateSettingsSummaryMessage(summary *model.ProfileUpdateSettingsSummary) (*contractv1.ProfileUpdateSettingsSummary, error) {
	if summary == nil {
		return nil, nil
	}
	policy, err := routingPolicyBundleMessage(summary.RoutingPolicy, summary.RoutingPolicy.ProfileID)
	if err != nil {
		return nil, err
	}
	mode := contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_UNSPECIFIED
	switch summary.AppScopeMode {
	case model.AppVpnScopeAll:
		if summary.AppScopePackageCount != 0 {
			return nil, errors.New("profile update all-app scope count is invalid")
		}
		mode = contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_ALL
	case model.AppVpnScopeInclude:
		if summary.AppScopePackageCount == 0 {
			return nil, errors.New("profile update include-app scope count is invalid")
		}
		mode = contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_INCLUDE
	case model.AppVpnScopeExclude:
		mode = contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_EXCLUDE
	default:
		return nil, errors.New("profile update app scope mode is invalid")
	}
	if summary.AppScopePackageCount > model.MaxAppVpnPackages {
		return nil, errors.New("profile update app scope count exceeds the limit")
	}
	return &contractv1.ProfileUpdateSettingsSummary{RoutingPolicy: policy,
		OverlayRuleCount: summary.OverlayRuleCount, AppScopeMode: mode,
		AppScopePackageCount: summary.AppScopePackageCount}, nil
}

func appVpnScopeToProto(scope model.AppVpnScope) (*contractv1.AppVpnScope, error) {
	canonical, err := scope.Canonical()
	if err != nil {
		return nil, err
	}
	mode := contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_ALL
	switch canonical.Mode {
	case model.AppVpnScopeInclude:
		mode = contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_INCLUDE
	case model.AppVpnScopeExclude:
		mode = contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_EXCLUDE
	}
	return &contractv1.AppVpnScope{Mode: mode, PackageNames: append([]string(nil), canonical.PackageNames...)}, nil
}

func (e *Executor) executeGetAppVpnScope(ctx context.Context, request *contractv1.GetAppVpnScopeRequest) (*contractv1.ExecuteResponse, error) {
	result, err := e.Service.GetAppVpnScope(ctx, request.GetProfileId())
	if err != nil {
		return nil, profileLifecycleError(err)
	}
	scope, err := appVpnScopeToProto(result.Scope)
	if err != nil {
		return nil, err
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_GetAppVpnScope{GetAppVpnScope: &contractv1.GetAppVpnScopeResponse{
		ProfileId: result.ProfileID, Scope: scope, ConfigurationRevision: result.ConfigurationRevision,
	}}}, nil
}
