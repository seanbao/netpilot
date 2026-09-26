//go:build (linux && !android) || windows

package netpilot

import "github.com/seanbao/netpilot/internal/controlv1"

// DesktopExecutor supplies the same trusted native ports to a cancellable
// desktop request. OP100 may have replaced the process-owned Service.
func DesktopExecutor() *controlv1.Executor {
	e := controlv1.DefaultExecutor()
	e.RuntimeCatalogReader = newNativeRuntimeCatalogReader()
	e.TemporaryTargetReader = newNativeTemporaryTargetReader()
	e.BeforeScopedEnhancementCatalogAdmission = productionScopedEnhancements.flush
	e.RefreshScopedEnhancements = productionScopedEnhancements.refresh
	e.RefreshScopedTemporaryTargets = productionTemporaryTargets.refresh
	e.RefreshScopedPersistentRepairs = productionPersistentRepairs.refresh
	return e
}
