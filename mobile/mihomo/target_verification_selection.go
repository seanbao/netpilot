package mihomo

import (
	"time"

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

// A fixed routing instruction has independent user authority. Planning
// candidates alone cannot authorize a diagnostic on another outlet. Compare
// only when both paths will dial the same public address.
func (job *targetVerificationJob) fixedQUICAlternate(matched *tunnel.ManualTargetMatch) (alternate tunnel.RouteResolutionSelection) {
	if job.installed.fixed == nil || manualCatalogLocalTarget(matched.Resolution) {
		return alternate
	}
	address := job.request.FixedDestinationIP
	if job.request.Target.Kind != routing.TargetDomain {
		address = job.request.Target.Value
	}
	if ip, ok := routing.PublicTargetAddress(address); !ok || job.isFakeIP(ip) {
		return alternate
	}
	matched.InspectUDPFixedRule(job.ctx, func(resolution tunnel.RouteResolution) {
		if selected, ok := selectInstalledFixedRouteOperation(job.installed, resolution, time.Now().UnixMilli()); ok &&
			!sameRoutePlanAdapter(selected.Adapter, resolution.OriginalAdapter) {
			alternate = selected
		}
	})
	return alternate
}
