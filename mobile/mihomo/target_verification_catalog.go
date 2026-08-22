package mihomo

import (
	"net/netip"
	"strings"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// Manual checks need only an existing issued authority identity and its exact
// candidate permission. They never manufacture a MATCH RoutePlan or feed their
// diagnostic outcomes into automatic target learning.
type manualTargetCandidateAuthority struct {
	ConstraintClass    routing.RuleConstraintClass
	PlanIdentitySHA256 string
	TargetEpoch        uint64
}

func manualCatalogSourceCurrent(installed *installedRoutePlanSnapshotState) bool {
	operations.Lock()
	defer operations.Unlock()
	return manualCatalogSourceCurrentLocked(installed)
}

func manualCatalogSourceCurrentLocked(installed *installedRoutePlanSnapshotState) bool {
	if installed == nil {
		return false
	}
	if installed.catalog == nil {
		return true
	}
	owner := currentRouteAuthorityOwner.Load()
	if owner == nil || owner.OwnerEpoch != installed.ownerEpoch || !owner.currentLocked() {
		return false
	}
	catalog, err := tunnel.CurrentRouteAuthorityCatalog()
	return err == nil && catalog.Source() == installed.catalog.source
}

func authorizeManualCatalogCandidates(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution, target routing.TargetIdentity, names []string) (manualTargetCandidateAuthority, bool) {
	deny := manualTargetCandidateAuthority{}
	now := time.Now().UnixMilli()
	if !manualCatalogSourceCurrent(installed) || resolution.AuthoritySource != installed.catalog.source || resolution.MatchedAdapterDisposition != "route" || len(names) == 0 || routePlanSnapshotValidUntil(installed.snapshot) <= now {
		return deny, false
	}
	row, ok := tunnel.LookupRouteAuthorityBinding(resolution)
	if !ok || row.Disposition != "route" {
		return deny, false
	}
	// Private/local services retain their actual rule outlet. Manual comparison
	// is not permission to explore arbitrary external candidates for them.
	if manualCatalogLocalTarget(resolution) {
		for _, name := range names {
			if !sameRoutePlanAdapter(name, resolution.OriginalAdapter) {
				return deny, false
			}
		}
	}
	if installed.catalog.excluded[catalogExecutionRowKey(row.RuleSpace, row.RuleIndex, row.RuleFingerprint, row.OriginalAdapter)] {
		return authorizeManualLegacyCandidates(installed, resolution, target, names)
	}
	template, ok := installed.catalog.templates[row.OriginalAdapter]
	if !ok || template.ValidUntilUnixMS <= now || !sameRoutePlanAdapter(routePlanPathTag(template.OriginalPath), resolution.OriginalAdapter) {
		return deny, false
	}
	allowed := make(map[string]bool, len(template.Candidates))
	for _, path := range template.Candidates {
		allowed[routePlanPathTag(path)] = true
	}
	for _, path := range template.ForbiddenPaths {
		delete(allowed, routePlanPathTag(path))
	}
	for _, name := range names {
		if !allowed[name] {
			return deny, false
		}
	}
	class := routing.RuleConstraintAdaptive
	if row.ResolutionKind == tunnel.RouteResolutionProfileFallback {
		class = routing.RuleConstraintFallback
	}
	authority := manualTargetCandidateAuthority{ConstraintClass: class, PlanIdentitySHA256: template.IdentitySHA256}
	if key, err := catalogExecutionHotKey(row.RuleSpace, row.RuleIndex, row.RuleFingerprint, row.OriginalAdapter, target); err == nil {
		if hot, exists := installed.catalog.hot[key]; exists && hot.Plan.ValidUntilUnixMS > now {
			authority.PlanIdentitySHA256, authority.TargetEpoch = hot.PlanIdentitySHA256, hot.Binding.TargetEpoch
		}
	}
	return authority, true
}

func manualCatalogLocalTarget(resolution tunnel.RouteResolution) bool {
	localIP := func(value string) bool {
		address, err := netip.ParseAddr(value)
		return err == nil && (!address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast())
	}
	host := strings.TrimSuffix(strings.ToLower(resolution.Host), ".")
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "local" || strings.HasSuffix(host, ".local") ||
		localIP(resolution.DestinationIP) || !resolution.DestinationIsFakeIP && localIP(resolution.OriginalDestinationIP)
}
