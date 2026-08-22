package runtimecatalog

import (
	"context"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Private typed callbacks from the trusted composition root. No JSON source,
// candidate name, serialized witness or caller boolean can implement a port.
type ScopedPersistentRepairNativePort struct {
	ReadSource     func(context.Context, appservice.RuntimePersistentRepairScopedSourceRequest) (appservice.RuntimePersistentRepairScopedSourceWitness, error)
	PrepareBinding func(context.Context, appservice.RuntimePersistentRepairScopedBindingRequest) (appservice.RuntimePersistentRepairScopedBindingWitness, error)
	ReadExecution  func(context.Context, string) (appservice.RuntimePersistentRepairScopedInstallationWitness, error)
}
type scopedPersistentRepairReader struct {
	appservice.RuntimeTemporaryTargetRouteAuthorityReader
	port ScopedPersistentRepairNativePort
}

func NewScopedPersistentRepairReader(base appservice.RuntimeTemporaryTargetRouteAuthorityReader, port ScopedPersistentRepairNativePort) appservice.RuntimeTemporaryTargetRouteAuthorityReader {
	return &scopedPersistentRepairReader{RuntimeTemporaryTargetRouteAuthorityReader: base, port: port}
}

func (r *scopedPersistentRepairReader) ReadRuntimeTargetComparison(ctx context.Context, q appservice.RuntimeTemporaryTargetRouteNativeAuthority, identity string) (routing.FixedAddressComparison, error) {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimeTargetComparisonReader)
	if !ok {
		return routing.FixedAddressComparison{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.ReadRuntimeTargetComparison(ctx, q, identity)
}
func (r *scopedPersistentRepairReader) ReadRuntimePersistentRepairSource(ctx context.Context, q appservice.RuntimeTemporaryTargetRouteNativeAuthority, identity string) (rulerepair.PersistentRepairSource, error) {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimePersistentRepairSourceReader)
	if !ok {
		return rulerepair.PersistentRepairSource{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.ReadRuntimePersistentRepairSource(ctx, q, identity)
}
func (r *scopedPersistentRepairReader) PrepareRuntimeTemporaryTargetScoped(ctx context.Context, q appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimeTemporaryTargetScopedPrepareReader)
	if !ok {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.PrepareRuntimeTemporaryTargetScoped(ctx, q)
}
func (r *scopedPersistentRepairReader) PrepareRuntimeTemporaryTargetScopedComparison(ctx context.Context, q appservice.RuntimeTemporaryTargetScopedComparisonPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if ctx == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimeTemporaryTargetScopedComparisonPrepareReader)
	if !ok {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	v, err := p.PrepareRuntimeTemporaryTargetScopedComparison(ctx, q)
	if cancelled := ctx.Err(); cancelled != nil {
		return nil, cancelled
	}
	if v == nil && err == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return v, err
}
func (r *scopedPersistentRepairReader) PrepareRuntimeTemporaryTargetScopedRecord(ctx context.Context, q appservice.RuntimeTemporaryTargetScopedRecordPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if ctx == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimeTemporaryTargetScopedRecordPrepareReader)
	if !ok {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	v, err := p.PrepareRuntimeTemporaryTargetScopedRecord(ctx, q)
	if cancelled := ctx.Err(); cancelled != nil {
		return nil, cancelled
	}
	if v == nil && err == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return v, err
}
func (r *scopedPersistentRepairReader) ReadRuntimeTemporaryTargetScopedComparison(ctx context.Context, reference string) (appservice.RuntimeTemporaryTargetScopedComparisonWitness, error) {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimeTemporaryTargetScopedComparisonReader)
	if !ok {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.ReadRuntimeTemporaryTargetScopedComparison(ctx, reference)
}
func (r *scopedPersistentRepairReader) ReadRuntimeTemporaryTargetScopedExecution(ctx context.Context, profile string) (appservice.RuntimeTemporaryTargetScopedInstallationWitness, error) {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimeTemporaryTargetScopedExecutionReader)
	if !ok {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.ReadRuntimeTemporaryTargetScopedExecution(ctx, profile)
}
func (r *scopedPersistentRepairReader) ReadRuntimePersistentRepairScopedSource(ctx context.Context, q appservice.RuntimePersistentRepairScopedSourceRequest) (appservice.RuntimePersistentRepairScopedSourceWitness, error) {
	if ctx == nil || ctx.Err() != nil || r.port.ReadSource == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return r.port.ReadSource(ctx, q)
}
func (r *scopedPersistentRepairReader) PrepareRuntimePersistentRepairScopedBinding(ctx context.Context, q appservice.RuntimePersistentRepairScopedBindingRequest) (appservice.RuntimePersistentRepairScopedBindingWitness, error) {
	if ctx == nil || ctx.Err() != nil || r.port.PrepareBinding == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return r.port.PrepareBinding(ctx, q)
}
func (r *scopedPersistentRepairReader) ReadRuntimePersistentRepairScopedExecution(ctx context.Context, profile string) (appservice.RuntimePersistentRepairScopedInstallationWitness, error) {
	if ctx == nil || ctx.Err() != nil || r.port.ReadExecution == nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return r.port.ReadExecution(ctx, profile)
}

// Existing persistent/temporary readers remain available for historical v1
// records; the new scoped source never falls back to these name/hash ports.
func (r *scopedPersistentRepairReader) ReadRuntimePersistentRepairExecution(ctx context.Context) (appservice.RuntimePersistentRepairExecutionPublication, error) {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimePersistentRepairExecutionReader)
	if !ok {
		return appservice.RuntimePersistentRepairExecutionPublication{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.ReadRuntimePersistentRepairExecution(ctx)
}
func (r *scopedPersistentRepairReader) ValidateRuntimePersistentRepairExecution(ctx context.Context, q appservice.RuntimePersistentRepairExecutionPublication) error {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimePersistentRepairExecutionReader)
	if !ok {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.ValidateRuntimePersistentRepairExecution(ctx, q)
}
func (r *scopedPersistentRepairReader) ReadRuntimeTemporaryTargetExecution(ctx context.Context) (appservice.RuntimeTemporaryTargetExecutionPublication, error) {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimeTemporaryTargetExecutionReader)
	if !ok {
		return appservice.RuntimeTemporaryTargetExecutionPublication{}, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.ReadRuntimeTemporaryTargetExecution(ctx)
}
func (r *scopedPersistentRepairReader) ValidateRuntimeTemporaryTargetExecution(ctx context.Context, q appservice.RuntimeTemporaryTargetExecutionPublication) error {
	p, ok := r.RuntimeTemporaryTargetRouteAuthorityReader.(appservice.RuntimeTemporaryTargetExecutionReader)
	if !ok {
		return appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return p.ValidateRuntimeTemporaryTargetExecution(ctx, q)
}
