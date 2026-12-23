package mihomo

import (
	"context"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Fresh runtime actors are private until the identical opaque Core lease is
// installed. The durable record is desired input, never native permission.
type nativePersistentScopedBinding struct {
	record     *rulerepair.ScopedPersistentRepairRecord
	native     *routeNativeInspectionSession
	owner      *routeAuthorityOwner
	dns        *dnsCaptureState
	projection *ruleRepairProjection
	matcher    *rulerepair.PreparedScopedPersistentRepairScope
	facts      appservice.RuntimePersistentRepairScopedBindingFacts
	permit     *nativePersistentScopedPermit
	actor      *tunnel.RouteScopedExecution
	deadline   time.Time
}
type nativePersistentScopedPermit struct {
	binding   *nativePersistentScopedBinding
	facts     tunnel.RouteScopedPermitFacts
	other     tunnel.RouteScopedNativeRootIdentity
	execution atomic.Pointer[appservice.RuntimePersistentRepairScopedExecutionLease]
}

// Established use receipts only require the original physical source.
// Allocation additionally requires a live preparation or installed binding.
// Join both identities in one read of the publication, never across a write.
func (b *nativePersistentScopedBinding) physicalCurrent() bool {
	return b.sourceCurrent(false)
}

func (b *nativePersistentScopedBinding) sourceCurrent(allocation bool) bool {
	if b == nil || b.owner == nil || b.dns == nil || b.native == nil || b.projection == nil ||
		!ruleauthority.IsCurrent(b.native.header.Source) || !b.native.inspection.Current() || !b.projection.native.Current() || !operations.TryRLock() {
		return false
	}
	defer operations.RUnlock()
	if b.dns.revoked.Load() || currentRouteAuthorityOwner.Load() != b.owner || dnsCapture != b.dns || b.native.owner != b.owner || b.owner.OwnerEpoch != b.facts.Publication.OwnerEpoch ||
		b.owner.ArtifactSHA256 != b.facts.Publication.ArtifactSHA256 || b.dns.source.OwnerEpoch != b.owner.OwnerEpoch || b.dns.source.ArtifactSHA256 != b.owner.ArtifactSHA256 || b.owner.RuntimeToken != dnsRuntimeToken || !state.mu.TryRLock() {
		return false
	}
	current := state.initialized && state.configLoaded && state.tun == b.owner.tun
	state.mu.RUnlock()
	if !current || !allocation {
		return current
	}
	installed := false
	if b.permit != nil {
		if lease := b.permit.execution.Load(); lease != nil {
			if h := installedPersistentScopedHolder.Load(); h != nil && h.installed.Load() && !h.retired.Load() && h.owns(b.permit, lease) {
				installed = true
			}
		}
	}
	return (installed || currentRouteNativeInspection == b.native) && !b.native.revoked.Load() && currentRouteAuthorityRead == b.native.catalog
}

func (b *nativePersistentScopedBinding) NativeCurrent() bool {
	now := time.Now()
	return b != nil && now.Before(b.deadline) && now.UnixMilli() >= b.facts.IssuedAtUnixMS && now.UnixMilli() < b.facts.ValidUntilUnixMS &&
		b.sourceCurrent(true) && (b.actor == nil || b.actor.NativeCurrent())
}
func (b *nativePersistentScopedBinding) Facts() appservice.RuntimePersistentRepairScopedBindingFacts {
	if b == nil {
		return appservice.RuntimePersistentRepairScopedBindingFacts{}
	}
	return persistentScopedDetached(b.facts)
}
func (*nativePersistentScopedBinding) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (p *nativePersistentScopedPermit) Facts() tunnel.RouteScopedPermitFacts {
	if p == nil {
		return tunnel.RouteScopedPermitFacts{}
	}
	return p.facts
}
func (p *nativePersistentScopedPermit) Current() bool {
	return p.current(context.Background())
}

func (p *nativePersistentScopedPermit) CurrentWithContextFor(ctx context.Context, original tunnel.RouteScopedExecutionPermit) (bool, string) {
	if ctx == nil || ctx.Err() != nil || original == nil {
		return false, "unspecified"
	}
	if original != p {
		return original.Current() && ctx.Err() == nil, "unspecified"
	}
	return p.current(ctx), "unspecified"
}

func (p *nativePersistentScopedPermit) current(ctx context.Context) bool {
	if p == nil || p.binding == nil || ctx == nil || ctx.Err() != nil {
		return false
	}
	lease := p.execution.Load()
	if lease == nil {
		// No socket can use a private binding while it is being prepared.
		return p.binding.NativeCurrent() && p.execution.Load() == nil && ctx.Err() == nil
	}
	h := installedPersistentScopedHolder.Load()
	if h == nil || h.core == nil || !h.owns(p, lease) || lease.NativeBinding() != p.binding {
		return false
	}
	return currentScopedRepair(ctx, lease.ValidUntilUnixMS(), func(ctx context.Context) bool {
		// The collection joins each actual binding, including this one.
		// A superseding holder cannot lend its permission to this actor.
		return h.sourceCurrent() && h.core.CurrentForAllocation(ctx, lease) && h.sourceCurrent() &&
			p.execution.Load() == lease
	})
}

func (p *nativePersistentScopedPermit) AllowsRouteScopedCandidateRoot(r tunnel.RouteScopedNativeRootIdentity) bool {
	return p != nil && p.binding != nil && p.binding.record.Reviewed.Permissions.AllowSelectedOtherRoot && r == p.other
}
func (p *nativePersistentScopedPermit) MatchesRouteScopedTarget(r tunnel.RouteResolution) bool {
	t, err := routeResolutionTarget(r, time.Now().UnixMilli())
	return err == nil && p != nil && p.binding != nil && scopedNativeDestinationCurrent(t, r, time.Now().UnixMilli()) &&
		p.binding.matcher.Match(t.Identity, r.DestinationIP, r.DestinationIsFakeIP) == rulerepair.Matches
}

func findPersistentScopedRole(objects map[string]tunnel.RouteNativeObject, role rulerepair.ScopedPersistentRouteRole, allowed []string) (tunnel.RouteNativeObject, bool) {
	var found tunnel.RouteNativeObject
	for _, id := range allowed {
		row, exists := objects[id]
		if !exists {
			continue
		}
		actual, ok := persistentScopedRole(row)
		if ok && reflect.DeepEqual(actual, role) {
			if found.ObjectID != "" {
				return tunnel.RouteNativeObject{}, false
			}
			found = row
		}
	}
	return found, found.ObjectID != ""
}

func PrepareRuntimePersistentRepairScopedBinding(ctx context.Context, req appservice.RuntimePersistentRepairScopedBindingRequest) (appservice.RuntimePersistentRepairScopedBindingWitness, error) {
	if ctx == nil || ctx.Err() != nil || req.Record == nil || rulerepair.ValidateScopedPersistentRepairRecord(*req.Record) != nil || req.ProfileID != req.Record.Reviewed.ProfileID || req.ConfigurationRevision != req.Record.Reviewed.ConfigurationRevision || !operations.TryRLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	// Persistent permission is independently committed. Its read-only native
	// inspection does not require the old enhancement grant to remain enabled.
	catalog := currentRouteAuthorityRead
	parentCurrent := catalog != nil && catalog.header.CaptureID == req.CatalogCaptureID && catalog.currentLocked()
	refresh := parentCurrent && (currentRouteNativeInspection == nil || currentRouteNativeInspection.catalog != catalog || !currentRouteNativeInspection.currentLocked())
	operations.RUnlock()
	if !parentCurrent {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	if refresh {
		if _, err := BeginRouteNativeInspectionReadJSON(req.CatalogCaptureID); err != nil {
			return nil, err
		}
	}
	if ctx.Err() != nil || !operations.TryRLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	native, owner, dns := currentRouteNativeInspection, currentRouteAuthorityOwner.Load(), dnsCapture
	valid := native != nil && owner != nil && dns != nil && !dns.revoked.Load() && native.header.CatalogCaptureID == req.CatalogCaptureID &&
		dns.source.OwnerEpoch == req.Publication.OwnerEpoch && dns.source.ArtifactSHA256 == req.Publication.ArtifactSHA256 &&
		native.header.OwnerEpoch == req.Publication.OwnerEpoch && native.header.LoadedArtifactSHA256 == req.Publication.ArtifactSHA256 && native.header.Source == (ruleauthority.Source{NativeEpoch: req.Publication.NativeEpoch, RuleRevision: req.Publication.RuleRevision, ProxyRevision: req.Publication.ProxyRevision}) && native.currentLocked()
	operations.RUnlock()
	if !valid {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	objects, err := projectScopedEnhancementNative(ctx, native)
	if err != nil {
		return nil, err
	}
	roots := make([]string, 0, len(objects.roots))
	for _, r := range objects.roots {
		roots = append(roots, r.ObjectID)
	}
	reviewed := req.Record.Reviewed
	original, ok := findPersistentScopedRole(objects.objects, reviewed.Recipe.OriginalRoot, roots)
	if !ok {
		return nil, rulerepair.ErrPersistentRepairNeedsReview
	}
	selected, ok := findPersistentScopedRole(objects.objects, reviewed.Recipe.SelectedRoot, roots)
	if !ok {
		return nil, rulerepair.ErrPersistentRepairNeedsReview
	}
	member := ""
	if reviewed.Recipe.Kind == rulerepair.ScopedPersistentOriginalGroupMember {
		row, ok := findPersistentScopedRole(objects.objects, *reviewed.Recipe.FirstMember, original.EffectiveMembers)
		if !ok {
			return nil, rulerepair.ErrPersistentRepairNeedsReview
		}
		member = row.ObjectID
	}
	rows, err := native.catalog.catalog.Page(int(reviewed.Rule.BindingOrdinal), 1)
	if err != nil || len(rows) != 1 || rows[0].RuleSpace != reviewed.Rule.RuleSpace || rows[0].RuleIndex != reviewed.Rule.RuleIndex || rows[0].RuleFingerprint != reviewed.Rule.RuleFingerprint || rows[0].OriginalAdapter != reviewed.Rule.OriginalAdapter || string(rows[0].ResolutionKind) != string(reviewed.Rule.ResolutionKind) || rows[0].Disposition != reviewed.Rule.Disposition {
		return nil, rulerepair.ErrPersistentRepairNeedsReview
	}
	projection, err := captureRuleRepairProjection(req.ProfileID, req.ConfigurationRevision, req.Publication.ArtifactSHA256)
	if err != nil {
		return nil, err
	}
	source := rulerepair.ScopedPersistentRepairSourceFacts{ProfileID: req.ProfileID, ProfileContentSHA256: reviewed.ProfileContentSHA256, ConfigurationRevision: req.ConfigurationRevision, Rule: reviewed.Rule, Recipe: reviewed.Recipe, ScopeSnapshot: projection.snapshot.Input()}
	if rulerepair.ScopedPersistentRepairSourceBinding(source) != reviewed.SourceBindingSHA256 {
		return nil, rulerepair.ErrPersistentRepairNeedsReview
	}
	matcher, err := rulerepair.PrepareScopedPersistentRepairScope(source.ScopeSnapshot, *req.Record)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	until := min(now.Add(30*time.Second).UnixMilli(), native.header.ValidUntilUnixMS)
	b := &nativePersistentScopedBinding{record: persistentScopedDetached(req.Record), native: native, owner: owner, dns: dns, projection: projection, matcher: matcher, deadline: now.Add(time.Duration(until-now.UnixMilli()) * time.Millisecond),
		facts: appservice.RuntimePersistentRepairScopedBindingFacts{ProfileID: req.ProfileID, ConfigurationRevision: req.ConfigurationRevision, SourceBindingSHA256: reviewed.SourceBindingSHA256, RecipeIdentitySHA256: reviewed.Recipe.IdentitySHA256, Rule: reviewed.Rule, Publication: req.Publication, NetworkContextID: dns.source.NetworkContextID, DNSContextID: dns.source.DNSContextID, IssuedAtUnixMS: now.UnixMilli(), ValidUntilUnixMS: until, ScopeSnapshot: source.ScopeSnapshot}}
	b.permit = &nativePersistentScopedPermit{binding: b, other: tunnel.RouteScopedNativeRootIdentity{Name: selected.Name, Kind: selected.Kind, RuntimeIdentity: selected.RuntimeIdentity, SemanticSHA256: selected.SemanticSHA256, MemberSetSHA256: selected.MemberSetSHA256},
		facts: tunnel.RouteScopedPermitFacts{RecordID: req.Record.ID, RecordRevision: req.Record.Revision, RecordSHA256: req.Record.IdentitySHA256, ScopeSHA256: reviewed.IdentitySHA256, ConfigurationRevision: req.ConfigurationRevision, OwnerEpoch: req.Publication.OwnerEpoch, ArtifactSHA256: req.Publication.ArtifactSHA256, Source: native.header.Source, ScopeKind: "rule", OriginalRootName: original.Name, OriginalRootRuntimeIdentity: original.RuntimeIdentity, OriginalRootSemanticSHA256: original.SemanticSHA256, ScopeBindingOrdinal: reviewed.Rule.BindingOrdinal, RuleSpace: reviewed.Rule.RuleSpace, RuleFingerprint: reviewed.Rule.RuleFingerprint, OriginalAdapter: reviewed.Rule.OriginalAdapter, WithinOriginalGroup: reviewed.Permissions.WithinOriginalGroup, DirectToProxy: reviewed.Permissions.DirectToProxy, ProxyToDirect: reviewed.Permissions.ProxyToDirect, ValidUntilUnixMS: until}}
	b.actor, err = tunnel.PrepareRouteScopedExecution(ctx, b.permit, native.inspection, tunnel.RouteScopedExecutionRequest{RootObjectID: original.ObjectID, CandidateRootObjectID: selected.ObjectID, RootMemberObjectID: member, Network: C.TCP, AddressFamily: string(reviewed.Evidence.Target.Identity.Family)})
	if err != nil || !b.NativeCurrent() || ctx.Err() != nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return b, nil
}

// Actual first match remains authoritative before this independently reviewed
// scope is considered. UID, inbound and subrule predicates stay native.
func persistentScopedResolutionRule(r tunnel.RouteResolution) rulerepair.ScopedPersistentRuleAnchor {
	row, ok := tunnel.LookupRouteAuthorityBinding(r)
	if !ok {
		return rulerepair.ScopedPersistentRuleAnchor{}
	}
	return rulerepair.ScopedPersistentRuleAnchor{BindingOrdinal: row.BindingOrdinal, RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleFingerprint: row.RuleFingerprint, ResolutionKind: routing.RuleResolutionKind(r.Kind), OriginalAdapter: row.OriginalAdapter, Disposition: row.Disposition}
}
