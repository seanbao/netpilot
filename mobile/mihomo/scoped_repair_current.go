package mihomo

import (
	"context"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Independent repair checks have the same ceiling as native validation.
// Nested callers always keep the earlier deadline. Neither holder refresh
// nor store contention starts a new window for the original request.
func currentScopedRepair(parent context.Context, until int64, check func(context.Context) bool) bool {
	if parent == nil || parent.Err() != nil {
		return false
	}
	now := time.Now()
	deadline := now.Add(tunnel.MaxRouteScopedValidationDuration)
	if end := time.UnixMilli(until); end.Before(deadline) {
		deadline = end
	}
	ctx := parent
	if outer, ok := parent.Deadline(); ok && !outer.After(deadline) {
		deadline = outer
	} else {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(parent, deadline)
		defer cancel()
	}
	return now.Before(deadline) && check(ctx) && ctx.Err() == nil && time.Now().Before(deadline)
}

// A control-plane installation read must be complete. A superseded lease
// can be excluded, but failing to read any lease leaves membership unknown.
// Never present a partial list as a fresh installation, or wait on a writer.
func currentRepairLeases[T interface {
	CurrentReadStatus() appservice.RuntimeScopedCurrentStatus
}](leases []T) ([]T, error) {
	var current []T
	for _, l := range leases {
		switch l.CurrentReadStatus() {
		case appservice.RuntimeScopedCurrentReady:
			current = append(current, l)
		case appservice.RuntimeScopedCurrentUnavailable:
			continue
		case appservice.RuntimeScopedCurrentStoreBusy:
			return nil, appservice.ErrRuntimeEnhancementControlBusy
		default:
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
	}
	return current, nil
}
