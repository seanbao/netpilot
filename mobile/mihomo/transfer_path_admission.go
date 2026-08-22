package mihomo

import (
	"errors"
	"slices"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

type nativeTransferPathFence struct {
	cohort, binding string
	created, until  int64
	deadline        time.Time
	retired         atomic.Pointer[routing.RouteTransferPathRetirement]
}

type nativeTransferPathBinding struct {
	guard routing.RouteTransferPathGuard
	fence *nativeTransferPathFence
}

func (r *nativeTransferTrialRegistry) registerGuard(g routing.RouteTransferPathGuard, now time.Time) (*nativeTransferPathBinding, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ms := now.UnixMilli()
	if ms < r.clock || ms < g.CreatedAtUnixMS || ms >= g.ValidUntilUnixMS {
		return nil, nil
	}
	r.clock = ms
	if r.guards == nil {
		r.guards = map[string]*nativeTransferPathFence{}
	}
	for id, f := range r.guards {
		if !now.Before(f.deadline) {
			delete(r.guards, id)
		}
	}
	f := r.guards[g.CohortIdentitySHA256]
	if f != nil && (f.binding != g.BindingIdentitySHA256 || f.created != g.CreatedAtUnixMS || f.until != g.ValidUntilUnixMS) {
		return nil, errors.New("conflicting transfer cohort identity")
	}
	if f == nil {
		if len(r.guards) >= maxNativeTransferTrialBudgets {
			return nil, nil
		}
		f = &nativeTransferPathFence{cohort: g.CohortIdentitySHA256, binding: g.BindingIdentitySHA256, created: g.CreatedAtUnixMS,
			until: g.ValidUntilUnixMS, deadline: now.Add(time.Duration(g.ValidUntilUnixMS-ms) * time.Millisecond)}
		r.guards[g.CohortIdentitySHA256] = f
	}
	return &nativeTransferPathBinding{guard: g, fence: f}, nil
}

func (b *nativeTransferPathBinding) live(now time.Time) bool {
	return b != nil && b.fence != nil && b.fence.retired.Load() == nil && now.Before(b.fence.deadline) &&
		now.UnixMilli() >= b.fence.created && now.UnixMilli() < b.fence.until
}

func (b *nativeTransferPathBinding) retire(path routing.BoundPathRef, observed []string, kind string) {
	b.fence.retired.CompareAndSwap(nil, &routing.RouteTransferPathRetirement{Guard: b.guard, Path: path,
		ObservedChain: slices.Clone(observed), ObservedAtUnixMS: time.Now().UnixMilli(), Kind: kind})
}

type nativeTransferPathAdmission struct {
	owner      *routeAuthorityOwner
	installed  *installedRoutePlanSnapshotState
	binding    *nativeTransferPathBinding
	hotKey     string
	resolution tunnel.RouteResolution
}

func (a *nativeTransferPathAdmission) current(m *C.Metadata) bool {
	if a == nil || m == nil || m.NetWork != C.TCP || !m.RoutePlanEnforced || m.RouteSelectionKind != "" ||
		a.installed.snapshot.CatalogExecution.EnforcementMode != routing.RouteEnforcementEnforce ||
		!a.binding.live(time.Now()) || currentRouteAuthorityOwner.Load() != a.owner || installedRoutePlanSnapshot.Load() != a.installed ||
		!ruleauthority.IsCurrent(a.installed.catalog.source) || !state.mu.TryRLock() {
		return false
	}
	active := state.initialized && state.configLoaded && state.tun == a.owner.tun
	state.mu.RUnlock()
	hot, ok := a.installed.catalog.hot[a.hotKey]
	if !active || !ok || m.RouteOwnerEpoch != a.owner.OwnerEpoch || m.RoutePlanIdentity != hot.PlanIdentitySHA256 ||
		m.RoutePlanGeneration != a.installed.snapshot.Generation || m.RouteCatalogIdentitySHA256 != hot.Binding.CatalogIdentitySHA256 ||
		m.RouteTargetScopeIdentity != hot.Binding.ScopeIdentitySHA256 || m.RouteTargetScopeEpoch != hot.Binding.ScopeEpoch || m.RouteTargetEpoch != hot.Binding.TargetEpoch ||
		m.RouteRuleSpace != hot.Binding.RuleSpace || !m.RouteRuleIndexKnown || m.RouteRuleIndex != *hot.Binding.RuleIndex || m.RouteRuleFingerprint != hot.Binding.RuleFingerprint ||
		m.RouteOriginalAdapter != routePlanPathTag(hot.Binding.OriginalPath) || m.RouteResolutionMode != "rule" ||
		m.RouteAuthorityEpoch != a.installed.catalog.source.NativeEpoch || m.RouteAuthorityRuleRevision != a.installed.catalog.source.RuleRevision || m.RouteAuthorityProxyRevision != a.installed.catalog.source.ProxyRevision {
		return false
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
	return err == nil && verified.Identity == hot.Binding.TargetIdentity && !routeCatalogLocalDestination(resolution) &&
		now < hot.Plan.ValidUntilUnixMS && now < a.installed.snapshot.CatalogExecution.ValidUntilUnixMS && now < m.RoutePlanValidUntilUnixMS
}

func (a *nativeTransferPathAdmission) Allows(m *C.Metadata) bool {
	return a.current(m) && a.checkOtherPaths(m, "")
}

func (a *nativeTransferPathAdmission) checkOtherPaths(m *C.Metadata, skip string) bool {
	for _, expected := range a.binding.guard.Paths {
		name := routePlanPathTag(expected.Path)
		if name == skip {
			continue
		}
		chain, ok := tunnel.RouteTransferPathChain(name, m)
		if !ok || !slices.Equal(chain, expected.AdapterChain) {
			a.binding.retire(expected.Path, chain, "unwrap")
			return false
		}
	}
	return a.binding.live(time.Now())
}

func (a *nativeTransferPathAdmission) CheckChain(m *C.Metadata, rootToLeaf []string, terminal bool) bool {
	if !a.current(m) || len(rootToLeaf) == 0 || len(rootToLeaf) > 8 {
		return false
	}
	matchedRoot := false
	for _, expected := range a.binding.guard.Paths {
		if routePlanPathTag(expected.Path) != rootToLeaf[0] {
			continue
		}
		matchedRoot = true
		matches := len(rootToLeaf) <= len(expected.AdapterChain)
		if terminal {
			matches = len(rootToLeaf) == len(expected.AdapterChain)
		}
		for i, name := range rootToLeaf {
			if i >= len(expected.AdapterChain) || name != expected.AdapterChain[len(expected.AdapterChain)-1-i] {
				matches = false
				break
			}
		}
		if !matches {
			observed := slices.Clone(rootToLeaf)
			slices.Reverse(observed)
			a.binding.retire(expected.Path, observed, "dial_traversal")
			return false
		}
	}
	if !matchedRoot {
		// Other paths remaining unchanged cannot admit a traversal whose root
		// was never part of this native-owned restriction.
		return false
	}
	// Do not peek the dialed group again: a round-robin group may already have
	// advanced, while the actual member held by this attempt remains correct.
	return !terminal || a.checkOtherPaths(m, rootToLeaf[0])
}
