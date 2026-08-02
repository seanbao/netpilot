package controlv1

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

const (
	maxCoreDataDirBytes = 4096
	maxRedactTextBytes  = 32 * 1024
)

func (e *Executor) executeInitializeCore(
	ctx context.Context,
	request *contractv1.InitializeCoreRequest,
) (*contractv1.ExecuteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, lifecycleExecutionError(err, "initialize_core.data_dir")
	}
	dataDir := request.GetDataDir()
	if !validCoreDataDir(dataDir) {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "Core data_dir must be a clean absolute path within the supported length",
			field:   "initialize_core.data_dir",
		}
	}
	if err := appservice.ReplaceDefaultStore(dataDir); err != nil {
		return nil, lifecycleExecutionError(err, "initialize_core.data_dir")
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_InitializeCore{
		InitializeCore: &contractv1.CoreLifecycleResponse{State: contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_INITIALIZED},
	}}, nil
}

func (e *Executor) executeFlushCore(
	ctx context.Context,
	_ *contractv1.FlushCoreRequest,
) (*contractv1.ExecuteResponse, error) {
	if err := e.Service.Flush(ctx); err != nil {
		return nil, lifecycleExecutionError(err, "flush_core")
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_FlushCore{
		FlushCore: &contractv1.CoreLifecycleResponse{State: contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_FLUSHED},
	}}, nil
}

func (e *Executor) executeCloseCore(
	ctx context.Context,
	_ *contractv1.CloseCoreRequest,
) (*contractv1.ExecuteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, lifecycleExecutionError(err, "close_core")
	}
	if err := e.Service.Close(); err != nil {
		return nil, lifecycleExecutionError(err, "close_core")
	}
	return &contractv1.ExecuteResponse{Result: &contractv1.ExecuteResponse_CloseCore{
		CloseCore: &contractv1.CoreLifecycleResponse{State: contractv1.CoreLifecycleState_CORE_LIFECYCLE_STATE_CLOSED},
	}}, nil
}

func (e *Executor) executeRedactText(
	ctx context.Context,
	request *contractv1.RedactTextRequest,
) (*contractv1.ExecuteResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, lifecycleExecutionError(err, "redact_text.text")
	}
	text := request.GetText()
	if !utf8.ValidString(text) || len(text) > maxRedactTextBytes {
		return nil, executionError{
			code:    contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			message: "redaction text exceeds the supported UTF-8 request size",
			field:   "redact_text.text",
		}
	}
	redacted := e.Service.RedactText(ctx, text)
	if !utf8.ValidString(redacted) || len(redacted) > maxRedactTextBytes {
		return nil, fmt.Errorf("Core redaction response exceeds its binary contract limit")
	}
	return &contractv1.ExecuteResponse{
		Result: &contractv1.ExecuteResponse_RedactText{
			RedactText: &contractv1.RedactTextResponse{Text: redacted},
		},
	}, nil
}

func validCoreDataDir(dataDir string) bool {
	if dataDir == "" || len(dataDir) > maxCoreDataDirBytes || !utf8.ValidString(dataDir) ||
		strings.TrimSpace(dataDir) != dataDir || !filepath.IsAbs(dataDir) || filepath.Clean(dataDir) != dataDir {
		return false
	}
	for _, value := range dataDir {
		if unicode.IsControl(value) {
			return false
		}
	}
	return true
}

func lifecycleExecutionError(err error, field string) error {
	switch {
	case errors.Is(err, context.Canceled):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_CANCELLED, message: "Core lifecycle request was cancelled", retryable: true, field: field}
	case errors.Is(err, context.DeadlineExceeded):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, message: "Core lifecycle request exceeded its deadline", retryable: true, field: field}
	case errors.Is(err, appservice.ErrServiceClosed):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION, message: "Core state service is closed", field: field}
	case errors.Is(err, appservice.ErrServiceReinitializing):
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, message: "Core state service is being reinitialized", retryable: true, field: field}
	default:
		return executionError{code: contractv1.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED, message: "Core lifecycle persistence failed", retryable: true, field: field}
	}
}
