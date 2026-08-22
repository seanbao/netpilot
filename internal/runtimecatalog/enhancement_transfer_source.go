package runtimecatalog

import (
	"context"

	"github.com/seanbao/netpilot/internal/appservice"
)

// This optional pure native facet reads existing exact scoped custody only.
// A missing port or source error is unknown, not zero credit, and must never
// fall back to a catalog/JSON approximation or acquire/renew a trial.
func (r *nativeRuntimeCatalogReader) ReadRuntimeEnhancementTargetTransferCurrent(ctx context.Context, req appservice.RuntimeEnhancementTargetTransferCurrentRequest) (appservice.RuntimeEnhancementTargetTransferCurrentObservation, error) {
	if ctx == nil || ctx.Err() != nil || r == nil || r.port.TransferCurrentRead == nil {
		return appservice.RuntimeEnhancementTargetTransferCurrentObservation{}, appservice.ErrRuntimeCatalogSource
	}
	return r.port.TransferCurrentRead(ctx, req)
}
