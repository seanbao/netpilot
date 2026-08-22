package mihomo

import (
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// Plain checks verify only the outlet selected by actual native rule matching.
// Keep a group intact; comparisons require the independent scoped admission.
func selectManualRulePaths(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution, target routing.TargetIdentity) []string {
	original := []string{resolution.OriginalAdapter}
	if _, ok := authorizeManualTargetCandidates(installed, resolution, target, original); !ok {
		return nil
	}
	return original
}
