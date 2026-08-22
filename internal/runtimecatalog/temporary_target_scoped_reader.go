package runtimecatalog

import (
	"context"

	"github.com/seanbao/netpilot/internal/appservice"
)

// These ports preserve the native producer's original opaque object. DTOs,
// current-looking labels and the legacy JSON adapter never recreate custody.
func (r *temporaryTargetReader) PrepareRuntimeTemporaryTargetScoped(ctx context.Context, req appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || r.port.PrepareScoped == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	v, err := r.port.PrepareScoped(ctx, req)
	if cancelled := ctx.Err(); cancelled != nil {
		return nil, cancelled
	}
	return v, err
}

// A completed comparison has a distinct producer. Never fall back to the old
// observed-reference preparation or recreate its private witness from facts.
func (r *temporaryTargetReader) PrepareRuntimeTemporaryTargetScopedComparison(ctx context.Context, req appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if ctx == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || r.port.PrepareComparison == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	v, err := r.port.PrepareComparison(ctx, req)
	if cancelled := ctx.Err(); cancelled != nil {
		return nil, cancelled
	}
	if v == nil && err == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return v, err
}

func (r *temporaryTargetReader) PrepareRuntimeTemporaryTargetScopedRecord(ctx context.Context, req appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if ctx == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || r.port.PrepareRecord == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	v, err := r.port.PrepareRecord(ctx, req)
	if cancelled := ctx.Err(); cancelled != nil {
		return nil, cancelled
	}
	if v == nil && err == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return v, err
}

func (r *temporaryTargetReader) ReadRuntimeTemporaryTargetScopedExecution(ctx context.Context, profile string) (appservice.RuntimeTemporaryTargetScopedInstallationWitness, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || r.port.ReadScopedExecution == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	v, err := r.port.ReadScopedExecution(ctx, profile)
	if cancelled := ctx.Err(); cancelled != nil {
		return nil, cancelled
	}
	return v, err
}

func (r *temporaryTargetReader) ReadRuntimeTemporaryTargetScopedComparison(ctx context.Context, reference string) (appservice.RuntimeTemporaryTargetScopedComparisonWitness, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil || r.port.ReadScopedComparison == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	v, err := r.port.ReadScopedComparison(ctx, reference)
	if cancelled := ctx.Err(); cancelled != nil {
		return nil, cancelled
	}
	return v, err
}

var (
	_ appservice.RuntimeTemporaryTargetScopedPrepareReader           = (*temporaryTargetReader)(nil)
	_ appservice.RuntimeTemporaryTargetScopedExecutionReader         = (*temporaryTargetReader)(nil)
	_ appservice.RuntimeTemporaryTargetScopedComparisonReader        = (*temporaryTargetReader)(nil)
	_ appservice.RuntimeTemporaryTargetScopedComparisonPrepareReader = (*temporaryTargetReader)(nil)
	_ appservice.RuntimeTemporaryTargetScopedRecordPrepareReader     = (*temporaryTargetReader)(nil)
)
