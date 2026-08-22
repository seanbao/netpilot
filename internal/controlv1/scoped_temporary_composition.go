package controlv1

import (
	"context"
	"time"
)

// Installation is an independent, bounded side effect after an authenticated
// Core transaction/read. A transient native failure cannot turn a committed
// MutationRef into a retryable business write or manufacture active status.
// Recovery queries retry only this trusted composition, not the transaction.
func (e *Executor) refreshScopedTemporaryTargets(parent context.Context, profileID string) {
	if e == nil || e.Service == nil || e.RefreshScopedTemporaryTargets == nil || parent == nil || parent.Err() != nil {
		return
	}
	defer func() { _ = recover() }()
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	_ = e.RefreshScopedTemporaryTargets(ctx, e.Service, profileID)
}

func (e *Executor) refreshScopedPersistentRepairs(parent context.Context, profileID string) {
	if e == nil || e.Service == nil || e.RefreshScopedPersistentRepairs == nil || parent == nil || parent.Err() != nil {
		return
	}
	defer func() { _ = recover() }()
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	_ = e.RefreshScopedPersistentRepairs(ctx, e.Service, profileID)
}
