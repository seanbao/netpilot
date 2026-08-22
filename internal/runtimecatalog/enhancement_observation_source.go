package runtimecatalog

import (
	"context"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Retained transport observation checks the actual native source, not a
// refreshed/reconstructed short-lived catalog token. This grants no execution.
func (r *nativeRuntimeCatalogReader) ValidateRuntimeEnhancementObservationSource(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
	if ctx == nil || ctx.Err() != nil || r == nil || r.port.ObservationSourceValidate == nil {
		return appservice.ErrRuntimeEnhancementExecution
	}
	return r.port.ObservationSourceValidate(ctx, ref)
}
