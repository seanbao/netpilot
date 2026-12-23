package appservice

import (
	"context"
	"errors"
)

// ErrRuntimeEnhancementControlBusy identifies only contention on the trusted
// composition's control lane. It says nothing about source validity and never
// grants execution or extends an existing collection's authority or deadline.
var ErrRuntimeEnhancementControlBusy = errors.New("runtime enhancement: control lane is busy")

// A failed nonblocking source read has historically satisfied
// errors.Is(err, context.DeadlineExceeded). Preserve that contract, but
// distinguish actual contention from cancellation or a spent caller budget.
var errRuntimeEnhancementSourceBusy = errors.Join(ErrRuntimeEnhancementControlBusy, context.DeadlineExceeded)

func RuntimeEnhancementSourceContention(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errRuntimeEnhancementSourceBusy
}

// A native observation still owns its finite acknowledgement window. Catalog
// re-admission must wait for the original receipt to settle or expire.
var ErrRuntimeEnhancementObservationPending = errors.New("runtime enhancement: native observation awaiting acknowledgement")

type scopedSnapshotHookKey struct{}

// RuntimeEnhancementSnapshotHookContext lets only OP133's control hooks
// report an observed failed writer TryLock as retryable contention. It adds
// neither a wait nor a deadline, and grants no permission to use old facts.
func RuntimeEnhancementSnapshotHookContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, scopedSnapshotHookKey{}, true)
}

func scopedWriterContention(ctx context.Context) error {
	if hook, _ := ctx.Value(scopedSnapshotHookKey{}).(bool); hook {
		if err := ctx.Err(); err != nil {
			return err
		}
		return ErrRuntimeEnhancementControlBusy
	}
	return context.DeadlineExceeded
}
