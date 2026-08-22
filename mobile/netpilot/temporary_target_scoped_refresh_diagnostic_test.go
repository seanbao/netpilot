package netpilot

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

func TestTemporaryTargetScopedRefreshDiagnosticPreservesOriginalError(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()
	for _, original := range []error{context.DeadlineExceeded, context.Canceled, appservice.ErrRuntimeTemporaryTargetRouteSource} {
		err := temporaryTargetScopedRefreshFailure(ctx, "corePrepare", original)
		var diagnostic *temporaryTargetScopedRefreshStageError
		if !errors.As(err, &diagnostic) || !errors.Is(err, original) || errors.Unwrap(err) != original {
			t.Fatal("diagnostic changed the original error chain", err)
		}
		if diagnostic.stage != "corePrepare" || diagnostic.contextErr != nil || !diagnostic.deadlinePresent || !diagnostic.deadlineValid {
			t.Fatal("lower error was mistaken for expiry of the live context", err)
		}
	}
	if temporaryTargetScopedRefreshFailure(ctx, "completion", nil) != nil {
		t.Fatal("successful completion acquired a diagnostic error")
	}
}

func TestTemporaryTargetScopedRefreshDiagnosticFreezesFailureContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	err := temporaryTargetScopedRefreshFailure(ctx, "install", context.DeadlineExceeded)
	before := err.Error()
	cancel()
	var diagnostic *temporaryTargetScopedRefreshStageError
	if !errors.As(err, &diagnostic) || diagnostic.contextErr != nil || !diagnostic.deadlineValid || err.Error() != before {
		t.Fatal("later cancellation rewrote the original failure evidence", err)
	}
	canceled := temporaryTargetScopedRefreshFailure(ctx, "read", appservice.ErrRuntimeTemporaryTargetRouteSource)
	if !errors.As(canceled, &diagnostic) || diagnostic.contextErr != context.Canceled || !diagnostic.deadlineValid ||
		!errors.Is(canceled, appservice.ErrRuntimeTemporaryTargetRouteSource) || errors.Is(canceled, context.Canceled) {
		t.Fatal("context evidence replaced the actual source cause", canceled)
	}
	expired, finish := context.WithDeadline(t.Context(), time.Unix(1, 0))
	defer finish()
	ended := temporaryTargetScopedRefreshFailure(expired, "nativePrepare", context.DeadlineExceeded)
	if !errors.As(ended, &diagnostic) || diagnostic.contextErr != context.DeadlineExceeded || !diagnostic.deadlinePresent || diagnostic.deadlineValid {
		t.Fatal("original expired deadline was not captured", ended)
	}
	unbounded := temporaryTargetScopedRefreshFailure(context.Background(), "flush", context.DeadlineExceeded)
	if !errors.As(unbounded, &diagnostic) || diagnostic.deadlinePresent || diagnostic.deadlineValid {
		t.Fatal("diagnostic invented a deadline", unbounded)
	}
}

func TestTemporaryTargetScopedRefreshDiagnosticDoesNotExposeArbitraryText(t *testing.T) {
	err := temporaryTargetScopedRefreshFailure(context.Background(), "private request credential", errors.New("private lower error credential"))
	var diagnostic *temporaryTargetScopedRefreshStageError
	if !errors.As(err, &diagnostic) || diagnostic.stage != "unknown" || diagnostic.causeClass != "other" ||
		strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "credential") {
		t.Fatal("arbitrary input entered the safe diagnostic", err)
	}
}
