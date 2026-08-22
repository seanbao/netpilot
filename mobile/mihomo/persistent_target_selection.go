package mihomo

import (
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

func (c *nativePersistentTargetCollection) matches(entry nativePersistentTargetEntry, resolution tunnel.RouteResolution, now int64) bool {
	// Both kinds use the same current fake-IP provenance normalization. This
	// performs no DNS lookup and cannot extend a captured mapping's validity.
	normalizer := nativeTemporaryTargetCollection{mapper: c.mapper}
	input, ok := normalizer.matchInput(entry.execution.Authority, resolution, now)
	if !ok {
		return false
	}
	result, err := entry.matcher.Match(rulerepair.PersistentRepairMatchInput{RuleIndex: int(resolution.RuleIndex), RuleFingerprint: resolution.RuleFingerprint,
		OriginalPath: resolution.OriginalAdapter, Target: input.Target, ActualAddressIsFake: input.ActualDestinationIsFakeIP,
		Authority: rulerepair.RepairAuthority{Context: entry.context, CanOverrideConcreteRule: true, AllowedPaths: []string{routePlanPathTag(entry.execution.SelectedPath)}}})
	return err == nil && result == rulerepair.Matches
}

func selectInstalledPersistentTargetRoute(installed *installedRoutePlanSnapshotState, resolution tunnel.RouteResolution, row tunnel.RouteAuthorityRuleFacts, now int64) (tunnel.RouteResolutionSelection, bool) {
	var zero tunnel.RouteResolutionSelection
	c := installed.persistent
	steady := time.Now()
	if c == nil || !c.current(steady) || installedRoutePlanSnapshot.Load() != installed || installed.snapshot.CatalogExecution.EnforcementMode != routing.RouteEnforcementEnforce {
		return zero, false
	}
	for _, entry := range c.entries {
		e := entry.execution
		b := e.Authority.Rule
		if b.RuleSpace != row.RuleSpace || b.RuleIndex != row.RuleIndex || b.RuleFingerprint != row.RuleFingerprint || routePlanPathTag(b.OriginalPath) != row.OriginalAdapter || b.ResolutionKind != routing.RuleResolutionKind(resolution.Kind) || !c.matches(entry, resolution, now) {
			continue
		}
		deadline := steady.Add(time.Duration(e.ValidUntilUnixMS-now) * time.Millisecond)
		if c.deadline.Before(deadline) {
			deadline = c.deadline
		}
		guard := &nativePersistentTargetAdmission{saved: e, deadline: deadline, generation: installed.snapshot.Generation, epoch: c.raw.Epoch, resolution: resolution}
		return tunnel.RouteResolutionSelection{SelectionKind: "persistent", PersistentRecordID: e.RecordID, PersistentRecordRevision: e.RecordRevision, PersistentExecutionSHA256: e.IdentitySHA256,
			PersistentRoutesEpoch: c.raw.Epoch, PersistentAdmission: guard, ValidUntilUnixMS: e.ValidUntilUnixMS, CatalogIdentitySHA256: c.raw.CatalogIdentitySHA256,
			RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true, NativeEpoch: resolution.AuthoritySource.NativeEpoch, RuleRevision: resolution.AuthoritySource.RuleRevision, ProxyRevision: resolution.AuthoritySource.ProxyRevision,
			DiagnosticReason: "persistent_target_rule", OwnerEpoch: installed.ownerEpoch, Adapter: routePlanPathTag(e.SelectedPath), Enforce: true, PlanIdentitySHA256: e.IdentitySHA256, SnapshotGeneration: installed.snapshot.Generation}, true
	}
	return zero, false
}

type nativePersistentTargetAdmission struct {
	saved      routing.PersistentTargetRouteExecution
	deadline   time.Time
	generation uint64
	epoch      uint64
	resolution tunnel.RouteResolution
}

func (g *nativePersistentTargetAdmission) Allows(m *C.Metadata, candidate string) bool {
	if g == nil || m == nil || m.RouteSelectionKind != "persistent" || candidate != routePlanPathTag(g.saved.SelectedPath) ||
		m.RoutePersistentRecordID != g.saved.RecordID || m.RoutePersistentRecordRevision != g.saved.RecordRevision || m.RoutePersistentExecutionSHA256 != g.saved.IdentitySHA256 ||
		m.RoutePersistentRoutesEpoch != g.epoch || m.RoutePlanIdentity != g.saved.IdentitySHA256 || m.RoutePlanGeneration != g.generation {
		return false
	}
	installed := installedRoutePlanSnapshot.Load()
	if installed == nil || installed.catalog == nil || installed.persistent == nil || installed.snapshot.CatalogExecution.EnforcementMode != routing.RouteEnforcementEnforce {
		return false
	}
	c := installed.persistent
	now := time.Now()
	if !now.Before(g.deadline) || !c.current(now) {
		return false
	}
	index, exists := c.byID[g.saved.RecordID]
	if !exists {
		return false
	}
	entry := c.entries[index]
	e := entry.execution
	if e.RecordRevision != g.saved.RecordRevision || e.ActivationRevision != g.saved.ActivationRevision || e.RecordIdentitySHA256 != g.saved.RecordIdentitySHA256 || e.SourceBindingSHA256 != g.saved.SourceBindingSHA256 || e.Authority != g.saved.Authority || e.SelectedPath != g.saved.SelectedPath {
		return false
	}
	a := e.Authority
	if installed.ownerEpoch != a.Source.OwnerEpoch || m.RouteOwnerEpoch != a.Source.OwnerEpoch || m.RouteCatalogIdentitySHA256 != a.CatalogIdentitySHA256 ||
		m.RouteTemplateIdentitySHA256 != "" || m.RouteTargetScopeIdentity != "" || m.RouteTargetScopeEpoch != 0 || m.RouteTargetEpoch != 0 ||
		m.RouteAuthorityEpoch != a.Source.NativeEpoch || m.RouteAuthorityRuleRevision != a.Source.RuleRevision || m.RouteAuthorityProxyRevision != a.Source.ProxyRevision ||
		m.RouteRuleSpace != a.Rule.RuleSpace || m.RouteRuleIndex != a.Rule.RuleIndex || !m.RouteRuleIndexKnown || m.RouteRuleFingerprint != a.Rule.RuleFingerprint ||
		m.RouteOriginalAdapter != routePlanPathTag(a.Rule.OriginalPath) || m.RouteResolutionKind != string(a.Rule.ResolutionKind) || m.RouteResolutionMode != "rule" {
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
	row, ok := tunnel.LookupRouteAuthorityBinding(resolution)
	if !ok || row.Disposition != "route" {
		return false
	}
	if installed.catalog.excluded[catalogExecutionRowKey(resolution.RuleSpace, resolution.RuleIndex, resolution.RuleFingerprint, resolution.OriginalAdapter)] {
		return false
	}
	// Selection may precede a newer publication. A retained record must still
	// be the winning directive immediately before each business attempt; its
	// continued membership alone cannot outrank a new temporary choice or a
	// more recently reviewed matching rule. This never replays business bytes.
	if _, selected := selectInstalledTemporaryTargetRoute(installed, resolution, row, now.UnixMilli()); selected {
		return false
	}
	for _, higher := range c.entries[:index] {
		if c.matches(higher, resolution, now.UnixMilli()) {
			return false
		}
	}
	return c.matches(entry, resolution, now.UnixMilli()) && installedRoutePlanSnapshot.Load() == installed && c.current(time.Now())
}
