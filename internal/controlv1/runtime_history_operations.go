package controlv1

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

var (
	runtimeMetricSampleSnapshotIDPattern = regexp.MustCompile(
		`^rms1_[A-Za-z0-9_-]{32}$`,
	)
	runtimeMetricSamplePageTokenPattern = regexp.MustCompile(
		`^rmc1_[A-Za-z0-9_-]{32}$`,
	)
	runtimeChangeSnapshotIDPattern = regexp.MustCompile(
		`^rcs1_[A-Za-z0-9_-]{32}$`,
	)
	runtimeChangePageTokenPattern = regexp.MustCompile(
		`^rcc1_[A-Za-z0-9_-]{32}$`,
	)
)

func (e *Executor) executeListRuntimeMetricSamples(
	ctx context.Context,
	request *contractv1.ListRuntimeMetricSamplesRequest,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	modelRequest, err := modelRuntimeMetricSamplePageRequest(request)
	if err != nil {
		return nil, err
	}
	page, err := e.Service.ListRuntimeMetricSamplePage(ctx, modelRequest, now)
	if err != nil {
		return nil, runtimeMetricSamplePageExecutionError(err)
	}
	mapped, err := runtimeMetricSamplePageMessage(page)
	if err != nil {
		return nil, fmt.Errorf("map runtime metric sample page: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ListRuntimeMetricSamples{
			ListRuntimeMetricSamples: mapped,
		},
	}, nil
}

func (e *Executor) executeListRuntimeChanges(
	ctx context.Context,
	request *contractv1.ListRuntimeChangesRequest,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	modelRequest, err := modelRuntimeChangePageRequest(request)
	if err != nil {
		return nil, err
	}
	page, err := e.Service.ListRuntimeChangePage(ctx, modelRequest, now)
	if err != nil {
		return nil, runtimeChangePageExecutionError(err)
	}
	mapped, err := runtimeChangePageMessage(page)
	if err != nil {
		return nil, fmt.Errorf("map runtime change page: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ListRuntimeChanges{
			ListRuntimeChanges: mapped,
		},
	}, nil
}

func modelRuntimeMetricSamplePageRequest(
	request *contractv1.ListRuntimeMetricSamplesRequest,
) (model.RuntimeMetricSamplePageRequest, error) {
	if request == nil {
		return model.RuntimeMetricSamplePageRequest{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime metric sample page selector is required",
			field:   "list_runtime_metric_samples.page",
		}
	}
	switch page := request.GetPage().(type) {
	case *contractv1.ListRuntimeMetricSamplesRequest_Start:
		if page.Start == nil {
			return model.RuntimeMetricSamplePageRequest{}, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "runtime metric sample first-page selector is required",
				field:   "list_runtime_metric_samples.start",
			}
		}
		if page.Start.GetPageSize() > appservice.MaxRuntimeMetricSamplePageSize {
			return model.RuntimeMetricSamplePageRequest{}, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "runtime metric sample page_size exceeds the supported maximum",
				field:   "list_runtime_metric_samples.start.page_size",
			}
		}
		owner, err := modelRuntimeEvidenceOwner(
			page.Start.GetOwner(),
			"list_runtime_metric_samples.start.owner",
		)
		if err != nil {
			return model.RuntimeMetricSamplePageRequest{}, err
		}
		minimum, err := optionalRuntimePageMinimumStateVersion(
			page.Start.GetMinimumStateVersion(),
			"list_runtime_metric_samples.start.minimum_state_version",
			"runtime metric sample minimum_state_version is invalid",
		)
		if err != nil {
			return model.RuntimeMetricSamplePageRequest{}, err
		}
		return model.RuntimeMetricSamplePageRequest{
			Owner:               &owner,
			PageSize:            page.Start.GetPageSize(),
			MinimumStateVersion: minimum,
		}, nil
	case *contractv1.ListRuntimeMetricSamplesRequest_PageToken:
		if !runtimeMetricSamplePageTokenPattern.MatchString(page.PageToken) ||
			len(page.PageToken) > appservice.MaxRuntimeMetricSamplePageTokenBytes {
			return model.RuntimeMetricSamplePageRequest{}, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
				message:   "runtime metric sample continuation is no longer valid; restart from the first page",
				retryable: true,
				field:     "list_runtime_metric_samples.page_token",
			}
		}
		return model.RuntimeMetricSamplePageRequest{
			PageToken: page.PageToken,
		}, nil
	default:
		return model.RuntimeMetricSamplePageRequest{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime metric sample page selector is required",
			field:   "list_runtime_metric_samples.page",
		}
	}
}

func modelRuntimeChangePageRequest(
	request *contractv1.ListRuntimeChangesRequest,
) (model.RuntimeChangePageRequest, error) {
	if request == nil {
		return model.RuntimeChangePageRequest{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime change page selector is required",
			field:   "list_runtime_changes.page",
		}
	}
	switch page := request.GetPage().(type) {
	case *contractv1.ListRuntimeChangesRequest_Start:
		if page.Start == nil {
			return model.RuntimeChangePageRequest{}, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "runtime change first-page selector is required",
				field:   "list_runtime_changes.start",
			}
		}
		profileID := page.Start.GetProfileId()
		if strings.TrimSpace(profileID) == "" ||
			strings.TrimSpace(profileID) != profileID ||
			len(profileID) > 256 ||
			containsControlRune(profileID) {
			return model.RuntimeChangePageRequest{}, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "runtime change profile is invalid",
				field:   "list_runtime_changes.start.profile_id",
			}
		}
		if page.Start.GetPageSize() > appservice.MaxRuntimeChangePageSize {
			return model.RuntimeChangePageRequest{}, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "runtime change page_size exceeds the supported maximum",
				field:   "list_runtime_changes.start.page_size",
			}
		}
		minimum, err := optionalRuntimePageMinimumStateVersion(
			page.Start.GetMinimumStateVersion(),
			"list_runtime_changes.start.minimum_state_version",
			"runtime change minimum_state_version is invalid",
		)
		if err != nil {
			return model.RuntimeChangePageRequest{}, err
		}
		return model.RuntimeChangePageRequest{
			ProfileID:           profileID,
			PageSize:            page.Start.GetPageSize(),
			MinimumStateVersion: minimum,
		}, nil
	case *contractv1.ListRuntimeChangesRequest_PageToken:
		if !runtimeChangePageTokenPattern.MatchString(page.PageToken) ||
			len(page.PageToken) > appservice.MaxRuntimeChangePageTokenBytes {
			return model.RuntimeChangePageRequest{}, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
				message:   "runtime change continuation is no longer valid; restart from the first page",
				retryable: true,
				field:     "list_runtime_changes.page_token",
			}
		}
		return model.RuntimeChangePageRequest{PageToken: page.PageToken}, nil
	default:
		return model.RuntimeChangePageRequest{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime change page selector is required",
			field:   "list_runtime_changes.page",
		}
	}
}

func optionalRuntimePageMinimumStateVersion(
	value *contractv1.StateVersion,
	field string,
	message string,
) (*model.StateVersion, error) {
	if value == nil {
		return nil, nil
	}
	parsed, err := modelStateVersion(value)
	if err != nil {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: message,
			field:   field,
		}
	}
	return &parsed, nil
}

func runtimeMetricSamplePageMessage(
	page *model.RuntimeMetricSamplePage,
) (*contractv1.ListRuntimeMetricSamplesResponse, error) {
	if page == nil {
		return nil, errors.New("runtime metric sample page is nil")
	}
	if page.SourceTotal < 0 ||
		page.MatchedTotal < 0 ||
		page.MatchedTotal > page.SourceTotal ||
		page.MatchedTotal < len(page.Samples) {
		return nil, errors.New("runtime metric sample page totals are invalid")
	}
	if !runtimeMetricSampleSnapshotIDPattern.MatchString(page.SnapshotID) ||
		page.SnapshotUnixMS <= 0 {
		return nil, errors.New("runtime metric sample snapshot identity is invalid")
	}
	if page.NextPageToken != "" &&
		(!runtimeMetricSamplePageTokenPattern.MatchString(page.NextPageToken) ||
			len(page.Samples) == 0 ||
			page.MatchedTotal <= len(page.Samples)) {
		return nil, errors.New("runtime metric sample continuation metadata is invalid")
	}
	owner, err := runtimeEvidenceOwnerMessage(page.Owner)
	if err != nil {
		return nil, fmt.Errorf("runtime metric sample owner: %w", err)
	}
	stateVersion, err := stateVersionMessage(page.StateVersion)
	if err != nil {
		return nil, fmt.Errorf("runtime metric sample state version: %w", err)
	}
	sourceTotal, err := nonnegativeUint32(page.SourceTotal, "source_total")
	if err != nil {
		return nil, err
	}
	matchedTotal, err := nonnegativeUint32(page.MatchedTotal, "matched_total")
	if err != nil {
		return nil, err
	}
	response := &contractv1.ListRuntimeMetricSamplesResponse{
		Owner:                    owner,
		SourceTotal:              sourceTotal,
		MatchedTotal:             matchedTotal,
		NextPageToken:            page.NextPageToken,
		StateVersion:             stateVersion,
		SnapshotId:               page.SnapshotID,
		SnapshotUnixMs:           page.SnapshotUnixMS,
		SourceRetentionSaturated: page.SourceRetentionSaturated,
	}
	for index, sample := range page.Samples {
		if !runtimeMetricSampleMatchesModelOwner(sample, page.Owner) {
			return nil, fmt.Errorf(
				"runtime metric sample %d does not match its page owner",
				index,
			)
		}
		mapped, err := metricSampleMessage(sample, page.Owner.ProfileID)
		if err != nil {
			return nil, fmt.Errorf("runtime metric sample %d: %w", index, err)
		}
		response.Samples = append(response.Samples, mapped)
	}
	return response, nil
}

func runtimeChangePageMessage(
	page *model.RuntimeChangePage,
) (*contractv1.ListRuntimeChangesResponse, error) {
	if page == nil {
		return nil, errors.New("runtime change page is nil")
	}
	if strings.TrimSpace(page.ProfileID) == "" ||
		strings.TrimSpace(page.ProfileID) != page.ProfileID ||
		page.SourceTotal < len(page.Changes) {
		return nil, errors.New("runtime change page metadata is invalid")
	}
	if !runtimeChangeSnapshotIDPattern.MatchString(page.SnapshotID) ||
		page.SnapshotUnixMS <= 0 {
		return nil, errors.New("runtime change snapshot identity is invalid")
	}
	if page.NextPageToken != "" &&
		(!runtimeChangePageTokenPattern.MatchString(page.NextPageToken) ||
			len(page.Changes) == 0 ||
			page.SourceTotal <= len(page.Changes)) {
		return nil, errors.New("runtime change continuation metadata is invalid")
	}
	stateVersion, err := stateVersionMessage(page.StateVersion)
	if err != nil {
		return nil, fmt.Errorf("runtime change state version: %w", err)
	}
	sourceTotal, err := nonnegativeUint32(page.SourceTotal, "source_total")
	if err != nil {
		return nil, err
	}
	response := &contractv1.ListRuntimeChangesResponse{
		ProfileId:                page.ProfileID,
		SourceTotal:              sourceTotal,
		NextPageToken:            page.NextPageToken,
		StateVersion:             stateVersion,
		SnapshotId:               page.SnapshotID,
		SnapshotUnixMs:           page.SnapshotUnixMS,
		SourceRetentionSaturated: page.SourceRetentionSaturated,
	}
	for index, change := range page.Changes {
		mapped, err := runtimeChangeMessage(change, page.ProfileID)
		if err != nil {
			return nil, fmt.Errorf("runtime change %d: %w", index, err)
		}
		response.Changes = append(response.Changes, mapped)
	}
	return response, nil
}

func runtimeMetricSampleMatchesModelOwner(
	sample model.MetricSample,
	owner model.RuntimeEvidenceOwner,
) bool {
	provenance := sample.Provenance
	return provenance != nil &&
		provenance.ProfileID == owner.ProfileID &&
		provenance.TunnelSession == owner.TunnelSession &&
		provenance.TunnelArtifact == owner.TunnelArtifact
}

func runtimeMetricSamplePageExecutionError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_CANCELLED, message: "runtime metric sample read was cancelled", retryable: true,
		}
	case errors.Is(err, context.DeadlineExceeded):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, message: "runtime metric sample read exceeded its deadline", retryable: true,
		}
	case errors.Is(err, appservice.ErrProfileNotFound):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_NOT_FOUND, message: "runtime metric sample profile was not found", field: "list_runtime_metric_samples.start.owner.profile_id",
		}
	case errors.Is(err, appservice.ErrRuntimeMetricSamplePageRequest):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime metric sample page selector is invalid", field: "list_runtime_metric_samples.page",
		}
	case errors.Is(err, appservice.ErrRuntimeMetricSamplePageSize):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime metric sample page_size exceeds the supported maximum", field: "list_runtime_metric_samples.start.page_size",
		}
	case errors.Is(err, appservice.ErrRuntimeMetricSampleOwner):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime metric sample owner is invalid", field: "list_runtime_metric_samples.start.owner",
		}
	case errors.Is(err, appservice.ErrRuntimeMetricSampleOwnerStateVersion):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "runtime metric sample owner is outside the current Core state; refresh the tunnel owner and retry", retryable: true, field: "list_runtime_metric_samples.start.owner.tunnel_artifact.source_state_version",
		}
	case errors.Is(err, appservice.ErrRuntimeMetricSampleMinimumStateVersion):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "runtime metric sample snapshot does not cover the requested Core state; restart from the first page", retryable: true, field: "list_runtime_metric_samples.start.minimum_state_version",
		}
	case errors.Is(err, appservice.ErrRuntimeMetricSamplePageToken):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "runtime metric sample continuation expired or is no longer valid; restart from the first page", retryable: true, field: "list_runtime_metric_samples.page_token",
		}
	case errors.Is(err, appservice.ErrRuntimeMetricSampleSnapshotCapacity):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "runtime metric sample snapshot capacity is temporarily unavailable", retryable: true, field: "list_runtime_metric_samples.start.page_size",
		}
	case errors.Is(err, appservice.ErrRuntimeMetricSampleSnapshotTooLarge):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "runtime metric sample snapshot exceeds the supported retention bound", field: "list_runtime_metric_samples.start.owner",
		}
	default:
		return err
	}
}

func runtimeChangePageExecutionError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_CANCELLED, message: "runtime change read was cancelled", retryable: true,
		}
	case errors.Is(err, context.DeadlineExceeded):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, message: "runtime change read exceeded its deadline", retryable: true,
		}
	case errors.Is(err, appservice.ErrProfileNotFound):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_NOT_FOUND, message: "runtime change profile was not found", field: "list_runtime_changes.start.profile_id",
		}
	case errors.Is(err, appservice.ErrRuntimeChangePageRequest):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime change page selector is invalid", field: "list_runtime_changes.page",
		}
	case errors.Is(err, appservice.ErrRuntimeChangePageSize):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, message: "runtime change page_size exceeds the supported maximum", field: "list_runtime_changes.start.page_size",
		}
	case errors.Is(err, appservice.ErrRuntimeChangeMinimumStateVersion):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "runtime change snapshot does not cover the requested Core state; restart from the first page", retryable: true, field: "list_runtime_changes.start.minimum_state_version",
		}
	case errors.Is(err, appservice.ErrRuntimeChangePageToken):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_CONFLICT, message: "runtime change continuation expired or is no longer valid; restart from the first page", retryable: true, field: "list_runtime_changes.page_token",
		}
	case errors.Is(err, appservice.ErrRuntimeChangeSnapshotCapacity):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "runtime change snapshot capacity is temporarily unavailable", retryable: true, field: "list_runtime_changes.start.page_size",
		}
	case errors.Is(err, appservice.ErrRuntimeChangeSnapshotTooLarge):
		return executionError{
			code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "runtime change snapshot exceeds the supported retention bound", field: "list_runtime_changes.start.profile_id",
		}
	default:
		return err
	}
}
