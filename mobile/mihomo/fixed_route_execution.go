package mihomo

import (
	"errors"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/rules"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

type nativeFixedRouteOperation struct {
	record routing.FixedRouteOperation
	rule   C.Rule
}

// Fixed instructions are an ordered, independently bound program. They are
// not imported rules, catalog rows, target evidence or automatic scope grants.
type nativeFixedRouteOperationCollection struct {
	raw      routing.FixedRouteOperationCollection
	owner    *routeAuthorityOwner
	entries  []nativeFixedRouteOperation
	deadline time.Time
	clock    atomic.Int64
	revoked  atomic.Bool
}

func prepareInstalledFixedRouteOperations(snapshot routing.RoutePlanSnapshot, ownerEpoch string, nowMS int64, steadyStarted time.Time) (*nativeFixedRouteOperationCollection, error) {
	if snapshot.CatalogExecution == nil || snapshot.CatalogExecution.FixedRouteOperations == nil {
		return nil, nil
	}
	raw := *snapshot.CatalogExecution.FixedRouteOperations
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || !owner.currentLocked() || owner.OwnerEpoch != ownerEpoch || raw.Source != snapshot.CatalogExecution.Source ||
		raw.Source.OwnerEpoch != ownerEpoch || raw.Source.ArtifactSHA256 != owner.ArtifactSHA256 || raw.CatalogIdentitySHA256 != snapshot.CatalogExecution.CatalogIdentitySHA256 ||
		raw.Network.OpaqueID != snapshot.NetworkContextID || raw.Network.Generation != snapshot.NetworkGeneration || raw.Network.AndroidNetworkGeneration != snapshot.AndroidNetworkGeneration || raw.Network.DNSEpoch != snapshot.DNSEpoch {
		return nil, ErrRoutePlanSnapshotOwner
	}
	deadlineMS := min(raw.ValidUntilUnixMS, routePlanSnapshotValidUntil(snapshot))
	if nowMS <= 0 || deadlineMS <= nowMS || deadlineMS-nowMS > int64(time.Duration(1<<63-1)/time.Millisecond) {
		return nil, ErrRoutePlanSnapshotStale
	}
	next := &nativeFixedRouteOperationCollection{raw: raw, owner: owner, deadline: steadyStarted.Add(time.Duration(deadlineMS-nowMS) * time.Millisecond)}
	next.clock.Store(nowMS)
	for _, entry := range raw.Entries {
		// The canonical collection bounds the kinds to the existing overlay
		// language. Native parses the actual predicates; Core never matches them.
		switch entry.MatchKey.Kind {
		case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR", "IP-CIDR6", "MATCH":
		default:
			return nil, errors.New("fixed route operation has unsupported native rule kind")
		}
		adapter := routePlanPathTag(entry.Path)
		if tunnel.Proxies()[adapter] == nil {
			return nil, errors.New("fixed route operation native outlet is unavailable")
		}
		rule, err := rules.ParseRule(entry.MatchKey.Kind, entry.MatchKey.Value, adapter, nil, nil)
		if err != nil || rule == nil {
			return nil, errors.New("fixed route operation native predicate is invalid")
		}
		next.entries = append(next.entries, nativeFixedRouteOperation{record: entry, rule: rule})
	}
	if !time.Now().Before(next.deadline) {
		return nil, ErrRoutePlanSnapshotStale
	}
	return next, nil
}

func (c *nativeFixedRouteOperationCollection) ownerCurrent() bool {
	if c == nil || c.owner == nil || currentRouteAuthorityOwner.Load() != c.owner || !state.mu.TryRLock() {
		return false
	}
	current := state.initialized && state.configLoaded && state.tun == c.owner.tun
	state.mu.RUnlock()
	return current
}

func (c *nativeFixedRouteOperationCollection) current(now time.Time) bool {
	if c == nil || c.revoked.Load() {
		return false
	}
	if !now.Before(c.deadline) || now.UnixMilli() >= c.raw.ValidUntilUnixMS {
		c.revoked.Store(true)
		return false
	}
	if !c.ownerCurrent() ||
		!ruleauthority.IsCurrent(ruleauthority.Source{NativeEpoch: c.raw.Source.NativeEpoch, RuleRevision: c.raw.Source.RuleRevision, ProxyRevision: c.raw.Source.ProxyRevision}) {
		return false
	}
	// An accepted deadline cannot gain elapsed validity from a wall-clock step
	// backwards, including an idempotent install of the same snapshot.
	for {
		floor := c.clock.Load()
		if now.UnixMilli() < floor {
			c.revoked.Store(true)
			return false
		}
		if c.clock.CompareAndSwap(floor, now.UnixMilli()) {
			return true
		}
	}
}

func selectInstalledFixedRouteOperation(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution, nowMS int64) (tunnel.RouteResolutionSelection, bool) {
	var zero tunnel.RouteResolutionSelection
	if installed == nil || installed.catalog == nil || nowMS <= 0 {
		return zero, false
	}
	c := installed.fixed
	if c == nil || !c.current(time.Now()) || installedRoutePlanSnapshot.Load() != installed || resolution.Mode != "rule" ||
		(resolution.Kind != tunnel.RouteResolutionConcreteRule && resolution.Kind != tunnel.RouteResolutionProfileFallback && resolution.Kind != tunnel.RouteResolutionUnmatched) ||
		resolution.AuthoritySource != installed.catalog.source || resolution.MatchedAdapterDisposition != "route" || routeCatalogLocalDestination(resolution) || nowMS >= c.raw.ValidUntilUnixMS {
		return zero, false
	}
	for index, operation := range c.entries {
		matched, adapter, valid := resolution.MatchNativeRule(operation.rule)
		if !valid {
			return zero, false
		}
		if !matched {
			continue
		}
		if adapter != routePlanPathTag(operation.record.Path) || !c.current(time.Now()) || installedRoutePlanSnapshot.Load() != installed {
			return zero, false
		}
		admission := &nativeFixedRouteAdmission{collection: c, installed: installed, index: index, resolution: resolution}
		return tunnel.RouteResolutionSelection{SelectionKind: "fixed_rule", FixedRecordID: operation.record.RecordID,
			FixedExecutionIdentitySHA256: c.raw.IdentitySHA256, FixedOperationIdentitySHA256: operation.record.IdentitySHA256, FixedAdmission: admission,
			ValidUntilUnixMS: min(c.raw.ValidUntilUnixMS, routePlanSnapshotValidUntil(installed.snapshot)), CatalogIdentitySHA256: c.raw.CatalogIdentitySHA256,
			RuleSpace: resolution.RuleSpace, RuleIndex: resolution.RuleIndex, RuleIndexKnown: resolution.RuleIndexKnown,
			NativeEpoch: resolution.AuthoritySource.NativeEpoch, RuleRevision: resolution.AuthoritySource.RuleRevision, ProxyRevision: resolution.AuthoritySource.ProxyRevision,
			DiagnosticReason: "fixed_route_operation", OwnerEpoch: installed.ownerEpoch, Adapter: adapter, Enforce: true,
			PlanIdentitySHA256: operation.record.IdentitySHA256, SnapshotGeneration: installed.snapshot.Generation}, true
	}
	return zero, false
}

type nativeFixedRouteAdmission struct {
	collection *nativeFixedRouteOperationCollection
	installed  *installedRoutePlanSnapshotState
	index      int
	resolution tunnel.RouteResolution
}

func (g *nativeFixedRouteAdmission) Allows(m *C.Metadata, candidate string) bool {
	if g == nil || m == nil || g.collection == nil || g.installed == nil || g.index < 0 || g.index >= len(g.collection.entries) ||
		installedRoutePlanSnapshot.Load() != g.installed || g.installed.fixed != g.collection || !g.collection.current(time.Now()) {
		return false
	}
	c, resolution := g.collection, g.resolution
	operation := c.entries[g.index].record
	if candidate != routePlanPathTag(operation.Path) || m.RouteSelectionKind != "fixed_rule" || m.RouteFixedAdmission == nil ||
		m.RouteFixedRecordID != operation.RecordID || m.RouteFixedExecutionIdentitySHA256 != c.raw.IdentitySHA256 || m.RouteFixedOperationIdentitySHA256 != operation.IdentitySHA256 ||
		m.RoutePlanIdentity != operation.IdentitySHA256 || m.RoutePlanGeneration != g.installed.snapshot.Generation || !m.RoutePlanEnforced ||
		m.RouteOwnerEpoch != c.raw.Source.OwnerEpoch || m.RouteCatalogIdentitySHA256 != c.raw.CatalogIdentitySHA256 || m.RouteTemplateIdentitySHA256 != "" ||
		m.RouteTargetScopeIdentity != "" || m.RouteTargetScopeEpoch != 0 || m.RouteTargetEpoch != 0 ||
		m.RouteAuthorityEpoch != c.raw.Source.NativeEpoch || m.RouteAuthorityRuleRevision != c.raw.Source.RuleRevision || m.RouteAuthorityProxyRevision != c.raw.Source.ProxyRevision ||
		m.RouteOriginalAdapter != resolution.OriginalAdapter || m.RouteResolutionKind != string(resolution.Kind) || m.RouteResolutionMode != "rule" ||
		m.RouteRuleSpace != resolution.RuleSpace || m.RouteRuleIndexKnown != resolution.RuleIndexKnown || resolution.RuleIndexKnown && m.RouteRuleIndex != resolution.RuleIndex || m.RouteRuleFingerprint != resolution.RuleFingerprint ||
		m.DstPort != resolution.DestinationPort || m.NetWork.String() != resolution.Network {
		return false
	}
	target := m.RouteTargetIdentity()
	if target.Host != resolution.Host || target.HostSource != resolution.HostSource || target.HostConfidence != resolution.HostConfidence ||
		target.OriginalIP != resolution.OriginalDestinationIP || target.DestinationIsFakeIP != resolution.DestinationIsFakeIP || target.DNSValidUntilUnixMS != resolution.DNSValidUntilUnixMS {
		return false
	}
	return installedRoutePlanSnapshot.Load() == g.installed && c.ownerCurrent() && ruleauthority.IsCurrent(g.installed.catalog.source)
}
