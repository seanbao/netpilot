package controlv1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

const (
	maxProfileCount            = 256
	maxProfileItems            = 4096
	maxProfileRuleItems        = model.MaxProfileRuleItems
	maxProfileIDBytes          = 256
	maxProfileSourceName       = 512
	maxProfileEngineBytes      = 128
	maxProfileConfigHashBytes  = 512
	maxProfileContentReadBytes = appservice.MaxProfileContentBytes
)

func (e *Executor) executeImportProfile(
	ctx context.Context,
	request *contractv1.ImportProfileRequest,
	leaseMessage *contractv1.ProfileContentLease,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	if request == nil || strings.TrimSpace(request.GetSourceName()) == "" ||
		request.GetSourceName() != strings.TrimSpace(request.GetSourceName()) ||
		len(request.GetSourceName()) > maxProfileSourceName {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile source name is invalid",
			field:   "import_profile.source_name",
		}
	}
	descriptor, err := modelProfileContentDescriptor(request.GetContentDescriptor())
	if err != nil {
		return nil, err
	}
	lease, err := modelProfileContentLease(leaseMessage)
	if err != nil {
		return nil, err
	}
	if lease.Descriptor != descriptor {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message: "profile content lease descriptor does not match import request",
			field:   "profile_content_lease.descriptor",
		}
	}
	content, err := e.Service.ResolveProfileContent(ctx, lease, now)
	if err != nil {
		return nil, profileContentExecutionError(err)
	}
	profile, err := e.Service.ImportProfile(ctx, model.ImportProfileRequest{
		SourceName: request.GetSourceName(),
		Content:    string(content),
	})
	if err != nil {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "profile content could not be imported",
			field:   "import_profile.content_descriptor",
		}
	}
	mapped, err := profileMessage(profile)
	if err != nil {
		return nil, fmt.Errorf("map imported profile: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ImportProfile{
			ImportProfile: &contractv1.ImportProfileResponse{Profile: mapped},
		},
	}, nil
}

func (e *Executor) executeListProfiles(
	ctx context.Context,
	request *contractv1.ListProfilesRequest,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	if request == nil {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile catalogue request is missing",
			field:   "list_profiles",
		}
	}
	if request.GetPageSize() > maxProfileCount {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile catalogue page_size exceeds the supported maximum",
			field:   "list_profiles.page_size",
		}
	}
	var minimum *model.StateVersion
	if request.GetMinimumStateVersion() != nil {
		parsed, err := modelStateVersion(request.GetMinimumStateVersion())
		if err != nil {
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "profile catalogue minimum_state_version is invalid",
				field:   "list_profiles.minimum_state_version",
			}
		}
		minimum = &parsed
	}
	profiles, err := e.Service.ListProfileCatalogPage(
		ctx,
		model.ProfileCatalogPageRequest{
			PageSize:            request.GetPageSize(),
			PageToken:           request.GetPageToken(),
			MinimumStateVersion: minimum,
		},
		now,
	)
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
				message:   "profile catalogue read was cancelled",
				retryable: true,
			}
		case errors.Is(err, context.DeadlineExceeded):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
				message:   "profile catalogue read exceeded its deadline",
				retryable: true,
			}
		case errors.Is(err, appservice.ErrProfileCatalogPageSize):
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "profile catalogue page_size exceeds the supported maximum",
				field:   "list_profiles.page_size",
			}
		case errors.Is(err, appservice.ErrProfileCatalogPageToken):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
				message:   "profile catalogue continuation expired or is no longer valid; restart from the first page",
				retryable: true,
				field:     "list_profiles.page_token",
			}
		case errors.Is(err, appservice.ErrProfileCatalogMinimumStateVersion):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
				message:   "profile catalogue does not cover the requested state version; refresh from the first page",
				retryable: true,
				field:     "list_profiles.minimum_state_version",
			}
		case errors.Is(err, appservice.ErrProfileCatalogSnapshotCapacity):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
				message:   "profile catalogue snapshot capacity is temporarily unavailable",
				retryable: true,
				field:     "list_profiles.page_size",
			}
		default:
			return nil, err
		}
	}
	mapped, err := profileListMessage(profiles)
	if err != nil {
		return nil, fmt.Errorf("map profile list: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ListProfiles{ListProfiles: mapped},
	}, nil
}

func (e *Executor) executeGetProfileContent(
	ctx context.Context,
	request *contractv1.GetProfileContentRequest,
) (*contractv1.ExecuteResponse, error) {
	if request == nil ||
		strings.TrimSpace(request.GetProfileId()) == "" ||
		request.GetProfileId() != strings.TrimSpace(request.GetProfileId()) ||
		len(request.GetProfileId()) > 256 {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content profile_id is invalid",
			field:   "get_profile_content.profile_id",
		}
	}
	if !contentSHA256Pattern.MatchString(request.GetExpectedContentSha256()) {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content expected_content_sha256 is invalid",
			field:   "get_profile_content.expected_content_sha256",
		}
	}
	content, err := e.Service.GetProfileContent(ctx, model.GetProfileContentRequest{
		ProfileID:             request.GetProfileId(),
		ExpectedContentSHA256: request.GetExpectedContentSha256(),
	})
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
				message:   "profile content read was cancelled",
				retryable: true,
			}
		case errors.Is(err, context.DeadlineExceeded):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
				message:   "profile content read exceeded its deadline",
				retryable: true,
			}
		case errors.Is(err, appservice.ErrProfileNotFound):
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_NOT_FOUND,
				message: "profile content was not found",
				field:   "get_profile_content.profile_id",
			}
		case errors.Is(err, appservice.ErrProfileContentHashMismatch):
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_CONFLICT,
				message: "profile content changed after metadata was read",
				field:   "get_profile_content.expected_content_sha256",
			}
		case errors.Is(err, appservice.ErrProfileContentTooLarge):
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
				message: "profile content exceeds the OP124 read limit",
				field:   "get_profile_content.profile_id",
			}
		default:
			return nil, err
		}
	}
	if content == nil ||
		content.ProfileID != request.GetProfileId() ||
		content.ContentSHA256 != request.GetExpectedContentSha256() ||
		!contentSHA256Pattern.MatchString(content.ContentSHA256) ||
		content.ContentSizeBytes > maxProfileContentReadBytes ||
		content.ContentSizeBytes != uint64(len([]byte(content.Content))) ||
		content.ContentSHA256 != canonicalContentSHA256(content.Content) {
		return nil, fmt.Errorf("Core returned an inconsistent profile content snapshot")
	}
	version, err := stateVersionMessage(content.StateVersion)
	if err != nil {
		return nil, fmt.Errorf("map profile content state version: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_GetProfileContent{
			GetProfileContent: &contractv1.GetProfileContentResponse{
				ProfileId:        content.ProfileID,
				ContentSha256:    content.ContentSHA256,
				ContentSizeBytes: content.ContentSizeBytes,
				Content:          content.Content,
				StateVersion:     version,
			},
		},
	}, nil
}

func (e *Executor) executeGetProfileDetail(
	ctx context.Context,
	request *contractv1.GetProfileDetailRequest,
) (*contractv1.ExecuteResponse, error) {
	if request == nil ||
		strings.TrimSpace(request.GetProfileId()) == "" ||
		request.GetProfileId() != strings.TrimSpace(request.GetProfileId()) ||
		len(request.GetProfileId()) > 256 {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile detail profile_id is invalid",
			field:   "get_profile_detail.profile_id",
		}
	}
	if !contentSHA256Pattern.MatchString(request.GetExpectedContentSha256()) {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile detail expected_content_sha256 is invalid",
			field:   "get_profile_detail.expected_content_sha256",
		}
	}
	var minimum *model.StateVersion
	if request.GetMinimumStateVersion() != nil {
		parsed, err := modelStateVersion(request.GetMinimumStateVersion())
		if err != nil {
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "profile detail minimum_state_version is invalid",
				field:   "get_profile_detail.minimum_state_version",
			}
		}
		minimum = &parsed
	}
	loader := e.Service.GetProfileDetail
	if e.GetProfileDetail != nil {
		loader = e.GetProfileDetail
	}
	detail, err := loader(ctx, model.GetProfileDetailRequest{
		ProfileID:             request.GetProfileId(),
		ExpectedContentSHA256: request.GetExpectedContentSha256(),
		MinimumStateVersion:   minimum,
	})
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
				message:   "profile detail read was cancelled",
				retryable: true,
			}
		case errors.Is(err, context.DeadlineExceeded):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
				message:   "profile detail read exceeded its deadline",
				retryable: true,
			}
		case errors.Is(err, appservice.ErrProfileNotFound):
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_NOT_FOUND,
				message: "profile detail was not found",
				field:   "get_profile_detail.profile_id",
			}
		case errors.Is(err, appservice.ErrProfileContentHashMismatch):
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_CONFLICT,
				message: "profile detail changed after metadata was read",
				field:   "get_profile_detail.expected_content_sha256",
			}
		case errors.Is(err, appservice.ErrProfileDetailMinimumStateVersion):
			return nil, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
				message:   "profile detail does not cover the requested state version",
				retryable: true,
				field:     "get_profile_detail.minimum_state_version",
			}
		default:
			return nil, err
		}
	}
	if detail == nil || detail.Profile == nil ||
		detail.Profile.ID != request.GetProfileId() ||
		detail.Profile.ContentSHA256 != request.GetExpectedContentSha256() ||
		detail.UpdatedAt < 0 ||
		minimum != nil && !detail.StateVersion.Covers(*minimum) {
		return nil, fmt.Errorf(
			"Core returned an inconsistent profile detail snapshot",
		)
	}
	profile, err := profileMessage(detail.Profile)
	if err != nil {
		return nil, fmt.Errorf("map profile detail: %w", err)
	}
	version, err := stateVersionMessage(detail.StateVersion)
	if err != nil {
		return nil, fmt.Errorf("map profile detail state version: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_GetProfileDetail{
			GetProfileDetail: &contractv1.GetProfileDetailResponse{
				Profile:            profile,
				UpdatedUnixSeconds: detail.UpdatedAt,
				StateVersion:       version,
			},
		},
	}, nil
}

func profileListMessage(source *model.ProfileCatalogPage) (*contractv1.ListProfilesResponse, error) {
	if source == nil || len(source.Profiles) > maxProfileCount {
		return nil, fmt.Errorf("profile list is missing or exceeds capacity")
	}
	version, err := stateVersionMessage(source.StateVersion)
	if err != nil {
		return nil, fmt.Errorf("state version: %w", err)
	}
	result := &contractv1.ListProfilesResponse{
		ActiveProfileId: source.ActiveProfileID,
		NextPageToken:   source.NextPageToken,
		StateVersion:    version,
	}
	for index := range source.Profiles {
		summary, mapErr := profileSummaryMessage(&source.Profiles[index])
		if mapErr != nil {
			return nil, fmt.Errorf("profile %d: %w", index, mapErr)
		}
		result.Profiles = append(result.Profiles, summary)
	}
	return result, nil
}

func profileSummaryMessage(
	source *model.ProfileSummary,
) (*contractv1.ProfileSummary, error) {
	if source == nil ||
		!validProfileSummaryText(source.ID, maxProfileIDBytes, false) ||
		!validProfileSummaryText(source.SourceName, maxProfileSourceName, false) ||
		!validProfileSummaryText(source.Engine, maxProfileEngineBytes, false) ||
		!validProfileSummaryText(source.ConfigHash, maxProfileConfigHashBytes, true) ||
		source.ImportedAt < 0 || source.UpdatedAt < 0 ||
		source.ContentSizeBytes == 0 ||
		source.ContentSizeBytes > maxProfileContentReadBytes ||
		!contentSHA256Pattern.MatchString(source.ContentSHA256) ||
		source.NodeCount > maxProfileItems ||
		source.ProxyGroupCount > maxProfileItems ||
		source.RuleCount > maxProfileRuleItems ||
		source.WarningCount > maxProfileItems {
		return nil, fmt.Errorf("profile summary is invalid")
	}
	return &contractv1.ProfileSummary{
		Id:                  source.ID,
		SourceName:          source.SourceName,
		Engine:              source.Engine,
		ConfigHash:          source.ConfigHash,
		ImportedUnixSeconds: source.ImportedAt,
		UpdatedUnixSeconds:  source.UpdatedAt,
		NodeCount:           source.NodeCount,
		ProxyGroupCount:     source.ProxyGroupCount,
		RuleCount:           source.RuleCount,
		WarningCount:        source.WarningCount,
		Active:              source.Active,
		ContentSizeBytes:    source.ContentSizeBytes,
		ContentSha256:       source.ContentSHA256,
	}, nil
}

// An empty config hash is valid for migrated pre-hash profiles. Non-empty
// values and all other authority strings must be canonical bounded UTF-8.
func validProfileSummaryText(value string, maxBytes int, allowEmpty bool) bool {
	if value == "" {
		return allowEmpty
	}
	if len(value) > maxBytes || !utf8.ValidString(value) ||
		strings.TrimSpace(value) != value {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return false
		}
	}
	return true
}

func profileMessage(source *model.Profile) (*contractv1.Profile, error) {
	if source == nil || strings.TrimSpace(source.ID) == "" ||
		strings.TrimSpace(source.SourceName) == "" || strings.TrimSpace(source.Engine) == "" ||
		!contentSHA256Pattern.MatchString(source.ContentSHA256) ||
		len(source.Nodes) > maxProfileItems || len(source.ProxyGroups) > maxProfileItems ||
		len(source.Rules) > maxProfileRuleItems || len(source.Warnings) > maxProfileItems {
		return nil, fmt.Errorf("profile projection is invalid")
	}
	result := &contractv1.Profile{
		Id:               source.ID,
		SourceName:       source.SourceName,
		ConfigHash:       source.ConfigHash,
		Engine:           source.Engine,
		ContentSizeBytes: source.ContentSizeBytes,
		ContentSha256:    source.ContentSHA256,
		Warnings:         append([]string(nil), source.Warnings...),
	}
	for _, node := range source.Nodes {
		if strings.TrimSpace(node.DisplayName) == "" || strings.TrimSpace(node.Type) == "" {
			return nil, fmt.Errorf("profile node projection is invalid")
		}
		result.Nodes = append(result.Nodes, &contractv1.ProfileNode{
			DisplayName:  node.DisplayName,
			Type:         node.Type,
			EndpointHash: node.EndpointHash,
		})
	}
	for _, group := range source.ProxyGroups {
		if strings.TrimSpace(group.Name) == "" || strings.TrimSpace(group.Type) == "" {
			return nil, fmt.Errorf("profile proxy-group projection is invalid")
		}
		result.ProxyGroups = append(result.ProxyGroups, &contractv1.ProfileProxyGroup{
			Name:            group.Name,
			Type:            group.Type,
			Proxies:         append([]string(nil), group.Proxies...),
			DefaultSelected: group.DefaultSelected,
		})
	}
	for _, rule := range source.Rules {
		result.Rules = append(result.Rules, &contractv1.ProfileRouteRule{
			Raw: rule.Raw, Kind: rule.Kind, Target: rule.Target, Policy: rule.Policy,
		})
	}
	return result, nil
}

func canonicalContentSHA256(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "sha256:" + hex.EncodeToString(sum[:])
}
