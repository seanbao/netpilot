package mihomo

import (
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

type nativeTransferTrialAdmission struct {
	budget               *nativeTransferTrialBudget
	owner                *routeAuthorityOwner
	hotKey, planIdentity string
	generation           uint64
	resolution           tunnel.RouteResolution
	begun                atomic.Bool
	active               atomic.Bool
}

func (a *nativeTransferTrialAdmission) Begin(m *C.Metadata) C.TransferTrialReservation {
	var zero C.TransferTrialReservation
	if a == nil || !a.begun.CompareAndSwap(false, true) {
		return zero
	}
	installed, ok := a.current(m)
	if !ok {
		return zero
	}
	release, ok := a.budget.reserve(time.Now().UnixMilli())
	if !ok {
		return zero
	}
	if installedRoutePlanSnapshot.Load() != installed || currentRouteAuthorityOwner.Load() != a.owner || !ruleauthority.IsCurrent(installed.catalog.source) {
		release()
		return zero
	}
	a.active.Store(true)
	return C.TransferTrialReservation{IdentitySHA256: a.budget.trial.IdentitySHA256, Candidate: routePlanPathTag(a.budget.trial.Candidate), DialTimeoutMS: a.budget.trial.DialTimeoutMS,
		Retire:  a.budget.retire,
		Release: func() { a.active.Store(false); release() }}
}

func (a *nativeTransferTrialAdmission) Allows(m *C.Metadata, candidate string) bool {
	if a == nil || !a.active.Load() || candidate != routePlanPathTag(a.budget.trial.Candidate) {
		return false
	}
	_, ok := a.current(m)
	return ok && a.active.Load()
}

func (a *nativeTransferTrialAdmission) current(m *C.Metadata) (*installedRoutePlanSnapshotState, bool) {
	if a == nil || m == nil || m.NetWork != C.TCP ||
		!m.RoutePlanEnforced || m.RouteSelectionKind != "" || m.RoutePlanIdentity != a.planIdentity || m.RoutePlanGeneration != a.generation ||
		currentRouteAuthorityOwner.Load() != a.owner || !state.mu.TryRLock() {
		return nil, false
	}
	current := state.initialized && state.configLoaded && state.tun == a.owner.tun
	state.mu.RUnlock()
	installed := installedRoutePlanSnapshot.Load()
	if !current || installed == nil || installed.catalog == nil || installed.ownerEpoch != a.owner.OwnerEpoch ||
		installed.snapshot.CatalogExecution.EnforcementMode != routing.RouteEnforcementEnforce || !ruleauthority.IsCurrent(installed.catalog.source) {
		return nil, false
	}
	hot, exists := installed.catalog.hot[a.hotKey]
	if !exists || hot.TransferTrial == nil || hot.PlanIdentitySHA256 != a.planIdentity ||
		hot.TransferTrial.IdentitySHA256 != a.budget.trial.IdentitySHA256 || installed.catalog.trials[a.hotKey] != a.budget ||
		m.RouteOwnerEpoch != a.owner.OwnerEpoch || m.RouteCatalogIdentitySHA256 != hot.Binding.CatalogIdentitySHA256 ||
		m.RouteTargetScopeIdentity != hot.Binding.ScopeIdentitySHA256 || m.RouteTargetScopeEpoch != hot.Binding.ScopeEpoch || m.RouteTargetEpoch != hot.Binding.TargetEpoch ||
		m.RouteRuleSpace != hot.Binding.RuleSpace || !m.RouteRuleIndexKnown || m.RouteRuleIndex != *hot.Binding.RuleIndex || m.RouteRuleFingerprint != hot.Binding.RuleFingerprint ||
		m.RouteOriginalAdapter != routePlanPathTag(hot.Binding.OriginalPath) || m.RouteResolutionMode != "rule" ||
		m.RouteAuthorityEpoch != installed.catalog.source.NativeEpoch || m.RouteAuthorityRuleRevision != installed.catalog.source.RuleRevision || m.RouteAuthorityProxyRevision != installed.catalog.source.ProxyRevision {
		return nil, false
	}
	resolution := a.resolution
	target := m.RouteTargetIdentity()
	resolution.Host, resolution.HostSource, resolution.HostConfidence = target.Host, target.HostSource, target.HostConfidence
	resolution.DNSValidUntilUnixMS, resolution.OriginalDestinationIP, resolution.DestinationIsFakeIP = target.DNSValidUntilUnixMS, target.OriginalIP, target.DestinationIsFakeIP
	resolution.DestinationPort, resolution.Network = m.DstPort, m.NetWork.String()
	resolution.DestinationIP = ""
	if m.DstIP.IsValid() {
		resolution.DestinationIP = m.DstIP.Unmap().String()
	}
	now := time.Now().UnixMilli()
	verified, err := routeResolutionTarget(resolution, now)
	if err != nil || verified.Identity != hot.Binding.TargetIdentity || routeCatalogLocalDestination(resolution) ||
		now >= hot.Plan.ValidUntilUnixMS || now >= installed.snapshot.CatalogExecution.ValidUntilUnixMS || now >= m.RoutePlanValidUntilUnixMS {
		return nil, false
	}
	if row, ok := tunnel.LookupRouteAuthorityBinding(resolution); !ok || row.Disposition != "route" {
		return nil, false
	}
	if now >= a.budget.trial.ValidUntilUnixMS || m.RouteTemplateIdentitySHA256 != installed.catalog.templates[routePlanPathTag(hot.Binding.OriginalPath)].IdentitySHA256 ||
		m.RouteResolutionKind != string(resolution.Kind) {
		return nil, false
	}
	return installed, true
}
