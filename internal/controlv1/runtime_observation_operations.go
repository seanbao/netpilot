package controlv1

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

var (
	runtimeObservationSnapshotIDPattern = regexp.MustCompile(
		`^ros1_[A-Za-z0-9_-]{32}$`,
	)
	runtimeObservationPageTokenPattern = regexp.MustCompile(
		`^roc1_[A-Za-z0-9_-]{32}$`,
	)
)

func (e *Executor) executeListRuntimeObservations(
	ctx context.Context,
	request *contractv1.ListRuntimeObservationsRequest,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	modelRequest, err := modelRuntimeObservationPageRequest(request)
	if err != nil {
		return nil, err
	}
	page, err := e.Service.ListRuntimeObservationPage(ctx, modelRequest, now)
	if err != nil {
		return nil, runtimeObservationPageExecutionError(err)
	}
	mapped, err := runtimeObservationPageMessage(page)
	if err != nil {
		return nil, fmt.Errorf("map runtime observation page: %w", err)
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_ListRuntimeObservations{
			ListRuntimeObservations: mapped,
		},
	}, nil
}

func modelRuntimeObservationPageRequest(
	request *contractv1.ListRuntimeObservationsRequest,
) (model.RuntimeObservationPageRequest, error) {
	if request == nil {
		return model.RuntimeObservationPageRequest{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime observation page selector is required",
			field:   "list_runtime_observations.page",
		}
	}
	switch page := request.GetPage().(type) {
	case *contractv1.ListRuntimeObservationsRequest_Start:
		if page.Start == nil {
			return model.RuntimeObservationPageRequest{}, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "runtime observation first-page selector is required",
				field:   "list_runtime_observations.start",
			}
		}
		if page.Start.GetPageSize() >
			appservice.MaxRuntimeObservationPageSize {
			return model.RuntimeObservationPageRequest{}, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "runtime observation page_size exceeds the supported maximum",
				field:   "list_runtime_observations.start.page_size",
			}
		}
		owner, err := modelRuntimeEvidenceOwner(
			page.Start.GetOwner(),
			"list_runtime_observations.start.owner",
		)
		if err != nil {
			return model.RuntimeObservationPageRequest{}, err
		}
		var minimum *model.StateVersion
		if page.Start.GetMinimumStateVersion() != nil {
			parsed, err := modelStateVersion(
				page.Start.GetMinimumStateVersion(),
			)
			if err != nil {
				return model.RuntimeObservationPageRequest{}, executionError{
					code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
					message: "runtime observation minimum_state_version is invalid",
					field: "list_runtime_observations.start." +
						"minimum_state_version",
				}
			}
			minimum = &parsed
		}
		return model.RuntimeObservationPageRequest{
			Owner:               &owner,
			PageSize:            page.Start.GetPageSize(),
			MinimumStateVersion: minimum,
		}, nil
	case *contractv1.ListRuntimeObservationsRequest_PageToken:
		if !runtimeObservationPageTokenPattern.MatchString(page.PageToken) ||
			len(page.PageToken) >
				appservice.MaxRuntimeObservationPageTokenBytes {
			return model.RuntimeObservationPageRequest{}, executionError{
				code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
				message:   "runtime observation continuation is no longer valid; restart from the first page",
				retryable: true,
				field:     "list_runtime_observations.page_token",
			}
		}
		return model.RuntimeObservationPageRequest{
			PageToken: page.PageToken,
		}, nil
	default:
		return model.RuntimeObservationPageRequest{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime observation page selector is required",
			field:   "list_runtime_observations.page",
		}
	}
}

func modelRuntimeEvidenceOwner(
	owner *contractv1.RuntimeEvidenceOwner,
	field string,
) (model.RuntimeEvidenceOwner, error) {
	if owner == nil ||
		strings.TrimSpace(owner.GetProfileId()) == "" ||
		owner.GetProfileId() != strings.TrimSpace(owner.GetProfileId()) ||
		len(owner.GetProfileId()) > 256 ||
		containsControlRune(owner.GetProfileId()) {
		return model.RuntimeEvidenceOwner{}, invalidRuntimeObservationOwner(
			"runtime observation owner profile is invalid",
			field+".profile_id",
		)
	}
	session := owner.GetTunnelSession()
	sessionRef := session.GetRef()
	if session == nil ||
		sessionRef == nil ||
		!runtimeEvidenceSessionPattern.MatchString(sessionRef.GetOpaqueId()) ||
		strings.Trim(sessionRef.GetOpaqueId(), "0") == "" ||
		sessionRef.GetGeneration() == 0 ||
		session.GetRevision() == 0 ||
		session.GetUpdatedUnixMs() <= 0 {
		return model.RuntimeEvidenceOwner{}, invalidRuntimeObservationOwner(
			"runtime observation owner session is invalid",
			field+".tunnel_session",
		)
	}
	artifact := owner.GetTunnelArtifact()
	if artifact == nil ||
		artifact.SmartRouting == nil ||
		!validEvidencePolicy(artifact.GetRoutingPolicySha256()) ||
		!runtimeEvidenceSHA256Pattern.MatchString(
			artifact.GetConfigSha256(),
		) {
		return model.RuntimeEvidenceOwner{}, invalidRuntimeObservationOwner(
			"runtime observation owner artifact is invalid",
			field+".tunnel_artifact",
		)
	}
	sourceStateVersion, err := modelStateVersion(
		artifact.GetSourceStateVersion(),
	)
	if err != nil {
		return model.RuntimeEvidenceOwner{}, invalidRuntimeObservationOwner(
			"runtime observation owner source state version is invalid",
			field+".tunnel_artifact.source_state_version",
		)
	}
	return model.RuntimeEvidenceOwner{
		ProfileID: owner.GetProfileId(),
		TunnelSession: model.RuntimeEvidenceTunnelSession{
			OpaqueID:      sessionRef.GetOpaqueId(),
			Generation:    sessionRef.GetGeneration(),
			Revision:      session.GetRevision(),
			UpdatedUnixMS: session.GetUpdatedUnixMs(),
		},
		TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{
			ConfigSHA256:        artifact.GetConfigSha256(),
			SourceStateVersion:  sourceStateVersion,
			SmartRouting:        artifact.GetSmartRouting(),
			RoutingPolicySHA256: artifact.GetRoutingPolicySha256(),
		},
	}, nil
}

func invalidRuntimeObservationOwner(
	message string,
	field string,
) executionError {
	return executionError{
		code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		message: message,
		field:   field,
	}
}

func containsControlRune(value string) bool {
	for _, character := range value {
		if unicode.IsControl(character) {
			return true
		}
	}
	return false
}

func runtimeObservationPageExecutionError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
			message:   "runtime observation read was cancelled",
			retryable: true,
		}
	case errors.Is(err, context.DeadlineExceeded):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
			message:   "runtime observation read exceeded its deadline",
			retryable: true,
		}
	case errors.Is(err, appservice.ErrProfileNotFound):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_NOT_FOUND,
			message: "runtime observation profile was not found",
			field:   "list_runtime_observations.start.owner.profile_id",
		}
	case errors.Is(err, appservice.ErrRuntimeObservationPageRequest):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime observation page selector is invalid",
			field:   "list_runtime_observations.page",
		}
	case errors.Is(err, appservice.ErrRuntimeObservationPageSize):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime observation page_size exceeds the supported maximum",
			field:   "list_runtime_observations.start.page_size",
		}
	case errors.Is(err, appservice.ErrRuntimeObservationOwner):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "runtime observation owner is invalid",
			field:   "list_runtime_observations.start.owner",
		}
	case errors.Is(
		err,
		appservice.ErrRuntimeObservationOwnerStateVersion,
	):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message:   "runtime observation owner is outside the current Core state; refresh the tunnel owner and retry",
			retryable: true,
			field: "list_runtime_observations.start.owner." +
				"tunnel_artifact.source_state_version",
		}
	case errors.Is(
		err,
		appservice.ErrRuntimeObservationMinimumStateVersion,
	):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message:   "runtime observation snapshot does not cover the requested Core state; restart from the first page",
			retryable: true,
			field: "list_runtime_observations.start." +
				"minimum_state_version",
		}
	case errors.Is(err, appservice.ErrRuntimeObservationPageToken):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message:   "runtime observation continuation expired or is no longer valid; restart from the first page",
			retryable: true,
			field:     "list_runtime_observations.page_token",
		}
	case errors.Is(
		err,
		appservice.ErrRuntimeObservationSnapshotCapacity,
	):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			message:   "runtime observation snapshot capacity is temporarily unavailable",
			retryable: true,
			field:     "list_runtime_observations.start.page_size",
		}
	case errors.Is(
		err,
		appservice.ErrRuntimeObservationSnapshotTooLarge,
	):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "runtime observation snapshot exceeds the supported retention bound",
			field:   "list_runtime_observations.start.owner",
		}
	default:
		return err
	}
}

func runtimeObservationPageMessage(
	page *model.RuntimeObservationPage,
) (*contractv1.ListRuntimeObservationsResponse, error) {
	if page == nil {
		return nil, errors.New("runtime observation page is nil")
	}
	if page.SourceTotal < 0 ||
		page.MatchedTotal < 0 ||
		page.MatchedTotal > page.SourceTotal ||
		page.MatchedTotal < len(page.Observations) {
		return nil, errors.New("runtime observation page totals are invalid")
	}
	if !runtimeObservationSnapshotIDPattern.MatchString(page.SnapshotID) ||
		page.SnapshotUnixMS <= 0 {
		return nil, errors.New(
			"runtime observation snapshot identity is invalid",
		)
	}
	if page.NextPageToken != "" &&
		(!runtimeObservationPageTokenPattern.MatchString(
			page.NextPageToken,
		) ||
			len(page.Observations) == 0 ||
			page.MatchedTotal <= len(page.Observations)) {
		return nil, errors.New(
			"runtime observation continuation metadata is invalid",
		)
	}
	owner, err := runtimeEvidenceOwnerMessage(page.Owner)
	if err != nil {
		return nil, fmt.Errorf("runtime observation owner: %w", err)
	}
	stateVersion, err := stateVersionMessage(page.StateVersion)
	if err != nil {
		return nil, fmt.Errorf(
			"runtime observation state version: %w",
			err,
		)
	}
	sourceTotal, err := nonnegativeUint32(page.SourceTotal, "source_total")
	if err != nil {
		return nil, err
	}
	matchedTotal, err := nonnegativeUint32(
		page.MatchedTotal,
		"matched_total",
	)
	if err != nil {
		return nil, err
	}
	response := &contractv1.ListRuntimeObservationsResponse{
		Owner:                    owner,
		SourceTotal:              sourceTotal,
		MatchedTotal:             matchedTotal,
		NextPageToken:            page.NextPageToken,
		StateVersion:             stateVersion,
		SnapshotId:               page.SnapshotID,
		SnapshotUnixMs:           page.SnapshotUnixMS,
		SourceRetentionSaturated: page.SourceRetentionSaturated,
	}
	for index, observation := range page.Observations {
		if !runtimeObservationMatchesModelOwner(observation, page.Owner) {
			return nil, fmt.Errorf(
				"runtime observation %d does not match its page owner",
				index,
			)
		}
		mapped, err := runtimeObservationMessage(
			observation,
			page.Owner.ProfileID,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"runtime observation %d: %w",
				index,
				err,
			)
		}
		response.Observations = append(response.Observations, mapped)
	}
	return response, nil
}

func runtimeObservationMatchesModelOwner(
	observation model.RuntimeObservation,
	owner model.RuntimeEvidenceOwner,
) bool {
	provenance := observation.Provenance
	return provenance != nil &&
		provenance.ProfileID == owner.ProfileID &&
		provenance.TunnelSession == owner.TunnelSession &&
		provenance.TunnelArtifact == owner.TunnelArtifact
}
