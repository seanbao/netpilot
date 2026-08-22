package netpilot

import (
	"context"

	"github.com/seanbao/netpilot/internal/controlv1"
)

// ExecuteCoreControlV1 is the platform-neutral binary control-plane boundary.
// Android and future desktop hosts forward protobuf envelopes without rebuilding
// Core DTOs in platform code.
func ExecuteCoreControlV1(input []byte) []byte {
	executor := controlv1.DefaultExecutor()
	executor.RuntimeCatalogReader = newNativeRuntimeCatalogReader()
	executor.TemporaryTargetReader = newNativeTemporaryTargetReader()
	executor.BeforeScopedEnhancementCatalogAdmission = productionScopedEnhancements.flush
	executor.RefreshScopedEnhancements = productionScopedEnhancements.refresh
	executor.RefreshScopedTemporaryTargets = productionTemporaryTargets.refresh
	executor.RefreshScopedPersistentRepairs = productionPersistentRepairs.refresh
	return executor.Execute(context.Background(), input)
}
