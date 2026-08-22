package controlv1

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
)

func (e *Executor) executePutProfileContent(
	ctx context.Context,
	request *contractv1.PutProfileContentRequest,
	now time.Time,
) (*contractv1.ExecuteResponse, error) {
	if request == nil || request.GetAction() == nil {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content staging action is required",
			field:   "put_profile_content.action",
		}
	}
	var (
		result *model.PutProfileContentResult
		err    error
	)
	switch action := request.GetAction().(type) {
	case *contractv1.PutProfileContentRequest_Begin:
		lease, mapErr := modelProfileContentLease(action.Begin.GetLease())
		if mapErr != nil {
			return nil, mapErr
		}
		result, err = e.Service.BeginProfileContent(ctx, lease, now)
	case *contractv1.PutProfileContentRequest_Append:
		appendRequest := action.Append
		if appendRequest == nil || appendRequest.OffsetBytes == nil ||
			appendRequest.Chunk == nil || appendRequest.ChunkSha256 == nil {
			return nil, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "profile content append requires offset, chunk, and chunk_sha256",
				field:   "put_profile_content.append",
			}
		}
		lease, mapErr := modelProfileContentLease(appendRequest.GetLease())
		if mapErr != nil {
			return nil, mapErr
		}
		result, err = e.Service.AppendProfileContent(
			ctx,
			lease,
			appendRequest.GetOffsetBytes(),
			appendRequest.GetChunk(),
			appendRequest.GetChunkSha256(),
			now,
		)
	case *contractv1.PutProfileContentRequest_Query:
		lease, mapErr := modelProfileContentLease(action.Query.GetLease())
		if mapErr != nil {
			return nil, mapErr
		}
		result, err = e.Service.QueryProfileContent(ctx, lease, now)
	case *contractv1.PutProfileContentRequest_Finalize:
		lease, mapErr := modelProfileContentLease(action.Finalize.GetLease())
		if mapErr != nil {
			return nil, mapErr
		}
		result, err = e.Service.FinalizeProfileContent(ctx, lease, now)
	case *contractv1.PutProfileContentRequest_Release:
		lease, mapErr := modelProfileContentLease(action.Release.GetLease())
		if mapErr != nil {
			return nil, mapErr
		}
		result, err = e.Service.ReleaseProfileContent(ctx, lease, now)
	default:
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content staging action is unsupported",
			field:   "put_profile_content.action",
		}
	}
	if err != nil {
		return nil, profileContentExecutionError(err)
	}
	mapped, err := putProfileContentResponse(result)
	if err != nil {
		return nil, err
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_PutProfileContent{PutProfileContent: mapped},
	}, nil
}

func modelProfileContentDescriptor(
	message *contractv1.ProfileContentDescriptor,
) (model.ProfileContentDescriptor, error) {
	if message == nil || message.ContentSizeBytes == nil || message.ContentSha256 == nil {
		return model.ProfileContentDescriptor{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content descriptor requires size and hash",
			field:   "content_descriptor",
		}
	}
	descriptor := model.ProfileContentDescriptor{
		ContentSizeBytes: message.GetContentSizeBytes(),
		ContentSHA256:    message.GetContentSha256(),
	}
	if descriptor.ContentSizeBytes == 0 ||
		descriptor.ContentSizeBytes > appservice.MaxProfileTransferBytes ||
		!contentSHA256Pattern.MatchString(descriptor.ContentSHA256) {
		return model.ProfileContentDescriptor{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content descriptor is invalid",
			field:   "content_descriptor",
		}
	}
	return descriptor, nil
}

func modelProfileContentLease(
	message *contractv1.ProfileContentLease,
) (model.ProfileContentLease, error) {
	if message == nil ||
		message.OpaqueToken == nil ||
		message.Descriptor_ == nil ||
		message.CreatedUnixMs == nil ||
		message.ExpiresUnixMs == nil {
		return model.ProfileContentLease{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content lease is incomplete",
			field:   "profile_content_lease",
		}
	}
	descriptor, err := modelProfileContentDescriptor(message.GetDescriptor_())
	if err != nil {
		return model.ProfileContentLease{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content lease descriptor is invalid",
			field:   "profile_content_lease.descriptor",
		}
	}
	token := message.GetOpaqueToken()
	if token == "" || token != strings.TrimSpace(token) || len(token) > 256 || !utf8.ValidString(token) {
		return model.ProfileContentLease{}, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content lease token is invalid",
			field:   "profile_content_lease.opaque_token",
		}
	}
	for _, value := range token {
		if unicode.IsControl(value) {
			return model.ProfileContentLease{}, executionError{
				code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				message: "profile content lease token is invalid",
				field:   "profile_content_lease.opaque_token",
			}
		}
	}
	return model.ProfileContentLease{
		OpaqueToken:   token,
		Descriptor:    descriptor,
		CreatedUnixMS: message.GetCreatedUnixMs(),
		ExpiresUnixMS: message.GetExpiresUnixMs(),
	}, nil
}

func putProfileContentResponse(
	result *model.PutProfileContentResult,
) (*contractv1.PutProfileContentResponse, error) {
	if result == nil {
		return nil, errors.New("Core returned an empty profile content staging result")
	}
	state := contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_UNSPECIFIED
	switch result.State {
	case model.PutProfileContentUploading:
		state = contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_UPLOADING
	case model.PutProfileContentComplete:
		state = contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_COMPLETE
	case model.PutProfileContentReleased:
		state = contractv1.PutProfileContentState_PUT_PROFILE_CONTENT_STATE_RELEASED
	default:
		return nil, errors.New("Core returned an invalid profile content staging state")
	}
	lease := contractProfileContentLease(result.Lease)
	received := result.BytesReceived
	replayed := result.Replayed
	return &contractv1.PutProfileContentResponse{
		Lease:         lease,
		State:         &state,
		BytesReceived: &received,
		Replayed:      &replayed,
	}, nil
}

func contractProfileContentLease(lease model.ProfileContentLease) *contractv1.ProfileContentLease {
	size := lease.Descriptor.ContentSizeBytes
	hash := lease.Descriptor.ContentSHA256
	token := lease.OpaqueToken
	created := lease.CreatedUnixMS
	expires := lease.ExpiresUnixMS
	return &contractv1.ProfileContentLease{
		OpaqueToken: &token,
		Descriptor_: &contractv1.ProfileContentDescriptor{
			ContentSizeBytes: &size,
			ContentSha256:    &hash,
		},
		CreatedUnixMs: &created,
		ExpiresUnixMs: &expires,
	}
}

func profileContentExecutionError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
			message:   "profile content operation was cancelled",
			retryable: true,
		}
	case errors.Is(err, context.DeadlineExceeded):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
			message:   "profile content operation exceeded its deadline",
			retryable: true,
		}
	case errors.Is(err, appservice.ErrProfileContentStageInvalid):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "profile content staging request is invalid",
			field:   "put_profile_content",
		}
	case errors.Is(err, appservice.ErrProfileContentStageConflict):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			message: "profile content staging state conflicts with the request",
			field:   "put_profile_content",
		}
	case errors.Is(err, appservice.ErrProfileContentStageNotFound):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_NOT_FOUND,
			message: "profile content stage was not found",
			field:   "profile_content_lease",
		}
	case errors.Is(err, appservice.ErrProfileContentStageExpired):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "profile content lease expired",
			field:   "profile_content_lease.expires_unix_ms",
		}
	case errors.Is(err, appservice.ErrProfileContentStageCapacity):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			message:   "profile content staging capacity is exhausted",
			retryable: true,
		}
	case errors.Is(err, appservice.ErrProfileContentStagePersistence):
		return executionError{
			code:      contractv1.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED,
			message:   "profile content staging persistence failed",
			retryable: true,
		}
	case errors.Is(err, appservice.ErrServiceClosed),
		errors.Is(err, appservice.ErrServiceReinitializing):
		return executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			message: "profile content staging is unavailable while Core is not open",
			field:   "put_profile_content",
		}
	default:
		return err
	}
}
