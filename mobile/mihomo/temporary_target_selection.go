package mihomo

import (
	"net/netip"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// TryRLock avoids waiting on a native lifecycle transition from the data path.
// DNS capture revocation independently fences runtime/DNS token replacement.
func (c *nativeTemporaryTargetCollection) ownerCurrent() bool {
	if c == nil || c.owner == nil || currentRouteAuthorityOwner.Load() != c.owner || !state.mu.TryRLock() {
		return false
	}
	current := state.initialized && state.configLoaded && state.tun == c.owner.tun
	state.mu.RUnlock()
	return current
}

func (c *nativeTemporaryTargetCollection) matchInput(authority routing.TemporaryTargetRouteAuthority, resolution tunnel.RouteResolution, now int64) (routing.TemporaryTargetRouteMatchInput, bool) {
	input := routing.TemporaryTargetRouteMatchInput{Authority: authority, NowUnixMS: now, OriginalDestinationIP: resolution.OriginalDestinationIP,
		OriginalDestinationIsFakeIP: resolution.DestinationIsFakeIP, Target: routing.TargetInput{Hostname: resolution.Host, DestinationIP: resolution.DestinationIP,
			Port: resolution.DestinationPort, Protocol: routing.TargetProtocol(resolution.Network), Family: routing.TargetFamilyAny,
			Source: routing.TargetSource(resolution.HostSource), Confidence: routing.TargetConfidence(resolution.HostConfidence),
			DNSValidUntilUnixMS: resolution.DNSValidUntilUnixMS, DestinationIsFakeIP: resolution.DestinationIsFakeIP, NowUnixMS: now}}
	actual, err := netip.ParseAddr(resolution.DestinationIP)
	if err != nil || actual.Zone() != "" {
		return input, false
	}
	input.Target.DestinationIP = actual.Unmap().String()
	input.ActualDestinationIsFakeIP = c.mapper != nil && c.mapper.IsFakeIP(actual.Unmap())
	if resolution.DestinationIsFakeIP {
		original, err := netip.ParseAddr(resolution.OriginalDestinationIP)
		provider, ok := c.mapper.(resolver.HostMappingEvidenceProvider)
		if err != nil || original.Zone() != "" || !ok || !c.mapper.IsFakeIP(original.Unmap()) {
			return input, false
		}
		current := provider.FindHostMappingByIP(original.Unmap())
		freshInput := input.Target
		freshInput.Hostname, freshInput.Source, freshInput.Confidence = current.Host, routing.TargetSource(current.Source), routing.TargetConfidence(current.Confidence)
		freshInput.DNSValidUntilUnixMS = current.DNSValidUntilUnixMS
		before, beforeErr := routing.NormalizeTarget(input.Target)
		fresh, freshErr := routing.NormalizeTarget(freshInput)
		if !current.DestinationIsFakeIP || beforeErr != nil || freshErr != nil || before.Identity != fresh.Identity {
			return input, false
		}
	}
	return input, true
}

func selectInstalledTemporaryTargetRoute(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution, row tunnel.RouteAuthorityRuleFacts, now int64) (tunnel.RouteResolutionSelection, bool) {
	var zero tunnel.RouteResolutionSelection
	c := installed.temporary
	if c == nil || !c.ownerCurrent() || installedRoutePlanSnapshot.Load() != installed || installed.snapshot.CatalogExecution.EnforcementMode != routing.RouteEnforcementEnforce {
		return zero, false
	}
	authority, exists := c.authorities[catalogExecutionRowKey(row.RuleSpace, row.RuleIndex, row.RuleFingerprint, row.OriginalAdapter)]
	if !exists || authority.Rule.ResolutionKind != routing.RuleResolutionKind(resolution.Kind) {
		return zero, false
	}
	input, ok := c.matchInput(authority, resolution, now)
	if !ok {
		return zero, false
	}
	saved, ok := c.selectRoute(input, time.Now())
	if !ok {
		return zero, false
	}
	execution := saved.execution
	guard := &nativeTemporaryTargetAdmission{saved: saved, epoch: c.prepared.Epoch(), generation: installed.snapshot.Generation, resolution: resolution}
	selection := tunnel.RouteResolutionSelection{SelectionKind: "temporary", TemporaryRecordID: execution.RecordID(), TemporaryRecordRevision: execution.RecordRevision(),
		TemporaryExecutionSHA256: execution.IdentitySHA256(), TemporaryRoutesEpoch: guard.epoch, TemporaryAdmission: guard,
		ValidUntilUnixMS: execution.ValidUntilUnixMS(), CatalogIdentitySHA256: c.identity, RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true,
		NativeEpoch: resolution.AuthoritySource.NativeEpoch, RuleRevision: resolution.AuthoritySource.RuleRevision, ProxyRevision: resolution.AuthoritySource.ProxyRevision,
		DiagnosticReason: "temporary_target_route", OwnerEpoch: installed.ownerEpoch, Adapter: routePlanPathTag(execution.SelectedPath()), Enforce: true,
		PlanIdentitySHA256: execution.IdentitySHA256(), SnapshotGeneration: installed.snapshot.Generation}
	return selection, true
}

type nativeTemporaryTargetAdmission struct {
	saved      nativeTemporaryTargetHandle
	epoch      uint64
	generation uint64
	resolution tunnel.RouteResolution
}

func (g *nativeTemporaryTargetAdmission) Allows(m *C.Metadata, candidate string) bool {
	if g == nil || m == nil || candidate != routePlanPathTag(g.saved.execution.SelectedPath()) || m.RouteSelectionKind != "temporary" ||
		m.RouteTemporaryRecordID != g.saved.execution.RecordID() || m.RouteTemporaryRecordRevision != g.saved.execution.RecordRevision() ||
		m.RouteTemporaryExecutionSHA256 != g.saved.execution.IdentitySHA256() || m.RouteTemporaryRoutesEpoch != g.epoch || m.RoutePlanIdentity != g.saved.execution.IdentitySHA256() || m.RoutePlanGeneration != g.generation {
		return false
	}
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil || installed.catalog == nil || installed.temporary == nil || !installed.temporary.ownerCurrent() {
		return false
	}
	c := installed.temporary
	authority := g.saved.execution.Authority()
	if installed.ownerEpoch != authority.Source.OwnerEpoch || installed.snapshot.CatalogExecution.EnforcementMode != routing.RouteEnforcementEnforce ||
		m.RouteOwnerEpoch != authority.Source.OwnerEpoch || m.RouteCatalogIdentitySHA256 != authority.CatalogIdentitySHA256 || m.RouteTemplateIdentitySHA256 != "" ||
		m.RouteTargetScopeIdentity != "" || m.RouteTargetScopeEpoch != 0 || m.RouteTargetEpoch != 0 ||
		m.RouteAuthorityEpoch != authority.Source.NativeEpoch || m.RouteAuthorityRuleRevision != authority.Source.RuleRevision || m.RouteAuthorityProxyRevision != authority.Source.ProxyRevision ||
		m.RouteRuleSpace != authority.Rule.RuleSpace || m.RouteRuleIndex != authority.Rule.RuleIndex || !m.RouteRuleIndexKnown || m.RouteRuleFingerprint != authority.Rule.RuleFingerprint ||
		m.RouteOriginalAdapter != routePlanPathTag(authority.Rule.OriginalPath) || m.RouteResolutionKind != string(authority.Rule.ResolutionKind) || m.RouteResolutionMode != "rule" {
		return false
	}
	resolution := g.resolution
	target := m.RouteTargetIdentity()
	resolution.Host, resolution.HostSource, resolution.HostConfidence = target.Host, target.HostSource, target.HostConfidence
	resolution.DNSValidUntilUnixMS, resolution.OriginalDestinationIP, resolution.DestinationIsFakeIP = target.DNSValidUntilUnixMS, target.OriginalIP, target.DestinationIsFakeIP
	resolution.DestinationPort, resolution.Network = m.DstPort, m.NetWork.String()
	resolution.DestinationIP = ""
	if m.DstIP.IsValid() {
		resolution.DestinationIP = m.DstIP.Unmap().String()
	}
	if row, ok := tunnel.LookupRouteAuthorityBinding(resolution); !ok || row.Disposition != "route" {
		return false
	}
	if installed.catalog.excluded[catalogExecutionRowKey(resolution.RuleSpace, resolution.RuleIndex, resolution.RuleFingerprint, resolution.OriginalAdapter)] {
		return false
	}
	now := time.Now()
	input, ok := c.matchInput(authority, resolution, now.UnixMilli())
	return ok && c.allows(g.saved, input, now) && installedRoutePlanSnapshot.Load() == installed && c.ownerCurrent() && !c.capture.revoked.Load() && ruleauthority.IsCurrent(installed.catalog.source)
}
