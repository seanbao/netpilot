package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// Private custody is retained from one actual ordinary occurrence. The public
// reference and detached facts never supply metadata, UID, rule or adapters.
type nativeTemporaryScopedPreparation struct {
	grant    *appservice.RuntimeEnhancementExecutionLease
	observed *nativeObservedTargetMatch
	attempt  *tunnel.RouteObservedTCPAttempt
	native   *routeNativeInspectionSession
	permit   *nativeTemporaryScopedPermit
	branches map[string]*tunnel.RouteScopedExecution
	facts    appservice.RuntimeTemporaryTargetScopedPreparedFacts
	// Only completed private diagnostic custody can prepare an independent
	// execution lease after the original observation's allocation deadline.
	comparison *nativeTemporaryScopedComparison
	committed  *nativeTemporaryScopedCommittedSource
}

func (p *nativeTemporaryScopedPreparation) grantCurrent() bool {
	return p != nil && p.grant != nil && p.grant.Current()
}

// Separate from the prepared witness: the two Facts interfaces have different
// types. Binding execution later consumes the original opaque Core lease once.
type nativeTemporaryScopedPermit struct {
	prepared *nativeTemporaryScopedPreparation
	binding  appservice.RuntimeEnhancementBinding
	facts    tunnel.RouteScopedPermitFacts
	choice   atomic.Pointer[nativeTemporaryScopedChoice]
	holder   atomic.Pointer[nativeTemporaryScopedHolder]
}

// One immutable association, built from Core's detached record on the
// control lane. Do not clone the full review history for every adapter,
// fixed-address check, receipt and logical occurrence.
type nativeTemporaryScopedChoice struct {
	lease            *appservice.RuntimeTemporaryTargetScopedExecutionLease
	candidate        appservice.RuntimeTemporaryTargetScopedCandidate
	verified         string
	address          netip.Addr
	recordID, digest string
	revision         uint64
}

func (p *nativeTemporaryScopedPermit) bind(lease *appservice.RuntimeTemporaryTargetScopedExecutionLease, r *appservice.RuntimeTemporaryTargetScopedRecord) bool {
	if p == nil || lease == nil || r == nil || r.Source.SelectedCandidate == nil || len(r.Source.VerifiedAddresses) > 1 {
		return false
	}
	if old := p.choice.Load(); old != nil {
		return old.lease == lease
	}
	c := &nativeTemporaryScopedChoice{lease: lease, candidate: *r.Source.SelectedCandidate, recordID: r.RecordID, digest: r.IdentitySHA256, revision: r.Revision}
	if len(r.Source.VerifiedAddresses) == 1 {
		c.verified = r.Source.VerifiedAddresses[0].Address
		ip, err := netip.ParseAddr(c.verified)
		if err != nil {
			return false
		}
		c.address = ip
	}
	return p.choice.CompareAndSwap(nil, c)
}

func (p *nativeTemporaryScopedPermit) executionLease() *appservice.RuntimeTemporaryTargetScopedExecutionLease {
	if c := p.choice.Load(); c != nil {
		return c.lease
	}
	return nil
}

// A bounded control-lane reference table for explicit manual diagnostics. It
// never reconstructs private actors from references or extends their lifetime.
var nativeTemporaryScopedPreparations = make(map[string]*nativeTemporaryScopedPreparation)

// The diagnostic caller already holds operations. Validation requiring that
// lock runs only after releasing it, never recursively beneath this lookup.
func lookupNativeTemporaryScopedPreparation(reference string) *nativeTemporaryScopedPreparation {
	return nativeTemporaryScopedPreparations[reference]
}

func (*nativeTemporaryScopedPreparation) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (*nativeTemporaryScopedPreparation) UnmarshalJSON([]byte) error {
	return appservice.ErrRuntimeTemporaryTargetRouteSource
}
func (p *nativeTemporaryScopedPreparation) Grant() *appservice.RuntimeEnhancementExecutionLease {
	if p == nil {
		return nil
	}
	return p.grant
}
func (p *nativeTemporaryScopedPreparation) Facts() appservice.RuntimeTemporaryTargetScopedPreparedFacts {
	if p == nil {
		return appservice.RuntimeTemporaryTargetScopedPreparedFacts{}
	}
	f := p.facts
	f.Rule.Dependencies = append([]routing.RouteCatalogDependency{}, f.Rule.Dependencies...)
	f.Candidates = append([]appservice.RuntimeTemporaryTargetScopedCandidate(nil), f.Candidates...)
	for i := range f.Candidates {
		f.Candidates[i].NativeChain.AdapterChain = append([]string(nil), f.Candidates[i].NativeChain.AdapterChain...)
		f.Candidates[i].NativeChain.Generations = append([]appservice.RuntimeEnhancementNativeChainGeneration(nil), f.Candidates[i].NativeChain.Generations...)
	}
	return f
}

// This reader may run beneath Core's mutex. No Core callback, choice refresh,
// resolver, clock-floor mutation or new preparation occurs here.
func (p *nativeTemporaryScopedPreparation) NativeCurrent() bool {
	if p == nil || p.observed == nil || p.attempt == nil || p.native == nil || p.grant == nil ||
		p.facts.IssuedAtUnixMS <= 0 || time.Now().UnixMilli() < p.facts.IssuedAtUnixMS || time.Now().UnixMilli() >= p.facts.ValidUntilUnixMS ||
		!p.nativeSourceCurrent() {
		return false
	}
	if p.comparison != nil {
		current := false
		if p.committed == nil {
			current = p.comparison.NativeCurrent()
		} else if operations.TryRLock() {
			current = p.committed.proof == p.comparison && nativeTemporaryScopedCommittedSources[p.committed.id] == p.committed &&
				time.Now().UnixMilli() < p.committed.expires && p.comparison.sourceCurrentLocked(time.Now().UnixMilli())
			operations.RUnlock()
		}
		if !current || p.comparison.manual.prepared.observed != p.observed || p.comparison.manual.prepared.attempt != p.attempt {
			return false
		}
	} else if !p.observed.native.SettledTCPChainCurrent(p.attempt) {
		return false
	}
	for _, branch := range p.branches {
		if branch == nil || !branch.NativeCurrent() {
			return false
		}
	}
	return true
}

func (p *nativeTemporaryScopedPreparation) nativeSourceCurrent() bool {
	if p != nil && p.permit != nil {
		if lease := p.permit.executionLease(); lease != nil {
			if h := installedTemporaryScopedHolder.Load(); h != nil && h.installed.Load() && !h.retired.Load() && h.owns(p.permit, lease) {
				// Metadata replacement is not source replacement. This actor
				// still expires at its own original <=30s deadline above.
				return p.native != nil && !p.native.revoked.Load() && !time.Now().Before(p.native.created) && time.Now().Before(p.native.deadline) && p.nativePhysicalSourceCurrent(false)
			}
		}
	}
	return p.nativePhysicalSourceCurrent(true)
}

// Established receipt custody follows the original physical source, not the
// lifetime/replacement of a metadata read capture. It grants no new socket.
func (p *nativeTemporaryScopedPreparation) nativeAllocatedSourceCurrent() bool {
	return p.nativePhysicalSourceCurrent(false)
}

func (p *nativeTemporaryScopedPreparation) nativePhysicalSourceCurrent(preparation bool) bool {
	if p == nil || p.permit == nil || p.native == nil || p.observed == nil || p.observed.owner == nil || p.observed.dns == nil || p.observed.dns.revoked.Load() ||
		!ruleauthority.IsCurrent(p.permit.facts.Source) || !operations.TryRLock() {
		return false
	}
	defer operations.RUnlock()
	owner, dns := p.observed.owner, p.observed.dns
	if owner != currentRouteAuthorityOwner.Load() || dns != dnsCapture || dns.revoked.Load() ||
		owner.RuntimeToken != dnsRuntimeToken || owner.ArtifactSHA256 != dnsLoadedArtifactSHA256 ||
		owner.OwnerEpoch != p.permit.facts.OwnerEpoch || owner.ArtifactSHA256 != p.permit.facts.ArtifactSHA256 ||
		preparation && (p.native != currentRouteNativeInspection || p.native.revoked.Load() || p.native.catalog != currentRouteAuthorityRead) ||
		p.native.owner != owner || p.native.header.Source != p.permit.facts.Source {
		return false
	}
	if !state.mu.TryRLock() {
		return false
	}
	valid := state.initialized && state.configLoaded && state.tun == owner.tun
	state.mu.RUnlock()
	return valid
}

func (p *nativeTemporaryScopedPermit) Facts() tunnel.RouteScopedPermitFacts {
	if p == nil {
		return tunnel.RouteScopedPermitFacts{}
	}
	return p.facts
}
func (p *nativeTemporaryScopedPermit) Current() bool {
	return p.current(context.Background())
}

func (p *nativeTemporaryScopedPermit) CurrentWithContextFor(ctx context.Context, original tunnel.RouteScopedExecutionPermit) (bool, string) {
	if ctx == nil || ctx.Err() != nil || original == nil {
		return false, "unspecified"
	}
	if original != p {
		return original.Current() && ctx.Err() == nil, "unspecified"
	}
	return p.current(ctx), "unspecified"
}

func (p *nativeTemporaryScopedPermit) current(ctx context.Context) bool {
	if p == nil || p.prepared == nil || ctx == nil || ctx.Err() != nil {
		return false
	}
	execution := p.executionLease()
	if execution == nil {
		// Only an uninstalled diagnostic preparation consults the grant.
		return currentScopedRepair(ctx, p.facts.ValidUntilUnixMS, func(ctx context.Context) bool {
			return p.prepared.NativeCurrent() && p.prepared.grant != nil &&
				p.prepared.grant.CurrentWithContext(ctx) && p.choice.Load() == nil
		})
	}
	// A temporary repair uses its own exact target slot. Unrelated changes
	// in the cohort do not revoke this target, and a new holder cannot be
	// substituted after waiting for a concurrent state commit.
	h := installedTemporaryScopedHolder.Load()
	if h == nil || !h.owns(p, execution) || execution.NativePreparation() != p.prepared {
		return false
	}
	return currentScopedRepair(ctx, execution.ValidUntilUnixMS(), func(ctx context.Context) bool {
		return h.nativeCurrent() && execution.CurrentForAllocation(ctx) && h.nativeCurrent() &&
			p.executionLease() == execution
	})
}

func (p *nativeTemporaryScopedPermit) AllowsRouteScopedCandidateRoot(root tunnel.RouteScopedNativeRootIdentity) bool {
	if p == nil || root.Name == p.facts.OriginalRootName {
		return false
	}
	allowed := root.Name == "DIRECT" && p.facts.ProxyToDirect
	for _, group := range p.binding.Permissions.OtherGroups {
		allowed = allowed || group.Name == root.Name && group.SemanticSHA256 == root.SemanticSHA256 && group.MemberSetSHA256 == root.MemberSetSHA256
	}
	if !allowed {
		return false
	}
	for _, retained := range p.binding.Roots {
		if retained.Name == root.Name && retained.Kind == root.Kind && retained.RuntimeIdentity == root.RuntimeIdentity &&
			retained.SemanticSHA256 == root.SemanticSHA256 && retained.MemberSetSHA256 == root.MemberSetSHA256 {
			return true
		}
	}
	return false
}
func (p *nativeTemporaryScopedPermit) MatchesRouteScopedTarget(r tunnel.RouteResolution) bool {
	// The actor always verifies the original permit around native admission.
	// Matching only joins the target and current address. Starting an independent
	// authorization check here would discard that same caller's deadline.
	if p == nil || p.prepared == nil {
		return false
	}
	t, err := routeResolutionTarget(r, time.Now().UnixMilli())
	if err != nil || t.Identity != p.prepared.facts.Target.Identity {
		return false
	}
	if p.prepared.comparison != nil {
		// Historical verification of an address is not a current DNS lease.
		// This executes only on a future actual native first match.
		proof := p.prepared.comparison.facts
		return r.DestinationIP == proof.DestinationIP && scopedNativeDestinationCurrent(t, r, time.Now().UnixMilli())
	}
	return true
}

// Native normalization has already checked the mapping/hostname provenance.
// DNS and leased hosts must still be current; explicit/sniffed/static hosts
// legitimately have no resolver lease. None borrows the historical proof TTL.
func scopedNativeDestinationCurrent(target routing.TargetDescriptor, r tunnel.RouteResolution, now int64) bool {
	if r.DestinationIsFakeIP || r.OriginalDestinationIP != "" && r.OriginalDestinationIP != r.DestinationIP ||
		r.HostSource == "dns" && r.DNSValidUntilUnixMS <= now || r.DNSValidUntilUnixMS > 0 && r.DNSValidUntilUnixMS <= now {
		return false
	}
	switch r.HostConfidence {
	case "expired", "conflicted", "missing", "unverified":
		return false
	}
	if _, public := routing.PublicTargetAddress(r.DestinationIP); !public || target.DNSValidUntilUnixMS < 0 ||
		target.DNSValidUntilUnixMS > 0 && target.DNSValidUntilUnixMS <= now {
		return false
	}
	switch target.Source {
	case routing.TargetSourceDNS:
		return target.DNSValidUntilUnixMS > now
	case routing.TargetSourceHosts, routing.TargetSourceExplicit, routing.TargetSourceSniffed, routing.TargetSourceIP:
		return true
	default:
		return false
	}
}

func nativeTemporaryScopedChain(m tunnel.RouteScopedNativeChainMetadata) appservice.RuntimeEnhancementTargetNativeChainMetadata {
	r := appservice.RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: append([]string(nil), m.AdapterChain...)}
	for _, g := range m.Generations {
		r.Generations = append(r.Generations, appservice.RuntimeEnhancementNativeChainGeneration{ObjectIdentity: g.ObjectIdentity, ChildIdentity: g.ChildIdentity, Generation: g.Generation})
	}
	return r
}
func temporaryScopedNativeReference(kind string, value any) string {
	encoded, _ := json.Marshal(value)
	sum := sha256.Sum256(append([]byte("netpilot/native-temporary-scoped/"+kind+"/v1\x00"), encoded...))
	return "native-temporary-" + kind + "-v1:" + hex.EncodeToString(sum[:])
}

// The only production prepare port. It joins an already settled real ordinary
// socket with the original opaque confirmed grant and its actual native roots.
func PrepareRuntimeTemporaryTargetScoped(ctx context.Context, request appservice.RuntimeTemporaryTargetScopedPrepareRequest) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	if ctx == nil || ctx.Err() != nil || request.Grant == nil || !request.Grant.Current() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	b := request.Grant.Binding()
	if b.Permissions.WithinOriginalGroup == nil || b.Permissions.DirectToProxy == nil || b.Permissions.ProxyToDirect == nil || !operations.TryRLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	observed, _ := nativeTargetMatchRetention.lookup(request.ObservationReference, "")
	parent, current := targetCaptureParentCurrent(ctx, b.CatalogCaptureID, b.CaptureID, b.Publication)
	attempt, settled := nativeObservedTargetSettlementLocked(observed)
	if !current || !settled || observed.target.Identity != request.Target {
		operations.RUnlock()
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	capture, err := nativeTargetCaptureLocked(ctx, appservice.RuntimeEnhancementTargetCaptureRequest{CatalogCaptureID: b.CatalogCaptureID, EnhancementCaptureID: b.CaptureID, Publication: b.Publication, ObservationReference: request.ObservationReference, Target: request.Target})
	operations.RUnlock()
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	actual := attempt.Facts()
	p := &nativeTemporaryScopedPreparation{grant: request.Grant, observed: observed, attempt: attempt, native: parent}
	p.facts = appservice.RuntimeTemporaryTargetScopedPreparedFacts{SchemaVersion: 1,
		CaptureReference:     temporaryScopedNativeReference("capture", []string{request.ObservationReference, b.RecordID, b.CaptureID}),
		ObservationReference: request.ObservationReference, Target: observed.target, Rule: capture.Rule, Publication: b.Publication,
		CatalogCaptureID: b.CatalogCaptureID, EnhancementCaptureID: b.CaptureID, NetworkContextID: observed.dns.source.NetworkContextID, DNSContextID: observed.dns.source.DNSContextID,
		IssuedAtUnixMS: now, ValidUntilUnixMS: min(capture.ValidUntilUnixMS, b.ValidUntilUnixMS), OriginalObservedAtUnixMS: observed.seen.UnixMilli(), ObservationValidUntilUnixMS: observed.deadline.UnixMilli(),
		Observation: appservice.RuntimeTemporaryTargetScopedObservation{AttemptReference: actual.AttemptReference, StartedAtUnixMS: actual.StartedAtUnixMS, SettledAtUnixMS: actual.SettledAtUnixMS, DialOutcome: actual.DialOutcome,
			OriginalDestinationIP: actual.OriginalDestinationIP, DestinationIP: actual.DestinationIP, DestinationIsFakeIP: actual.DestinationIsFakeIP}}
	return prepareNativeTemporaryScopedBranches(ctx, p, request.Target, request.CommittedCandidateReference)
}

func prepareNativeTemporaryScopedBranches(ctx context.Context, p *nativeTemporaryScopedPreparation, target routing.TargetIdentity, committedCandidate string) (appservice.RuntimeTemporaryTargetScopedPreparedWitness, error) {
	b, observed, parent, attempt := p.grant.Binding(), p.observed, p.native, p.attempt
	now := time.Now().UnixMilli()
	var original appservice.RuntimeEnhancementRootBinding
	for _, root := range b.Roots {
		if root.Name == p.facts.Rule.OriginalAdapter {
			original = root
		}
	}
	if original.Name == "" {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	p.permit = &nativeTemporaryScopedPermit{prepared: p, binding: b, facts: tunnel.RouteScopedPermitFacts{RecordID: b.RecordID, RecordRevision: b.RecordRevision, RecordSHA256: b.RecordSHA256, ScopeSHA256: b.ScopeSHA256,
		ConfigurationRevision: b.ConfigurationRevision, OwnerEpoch: b.Publication.OwnerEpoch, ArtifactSHA256: b.Publication.ArtifactSHA256, Source: parent.header.Source, ScopeKind: b.Scope.Kind,
		OriginalRootName: original.Name, OriginalRootRuntimeIdentity: original.RuntimeIdentity, OriginalRootSemanticSHA256: original.SemanticSHA256,
		WithinOriginalGroup: *b.Permissions.WithinOriginalGroup, DirectToProxy: *b.Permissions.DirectToProxy, ProxyToDirect: *b.Permissions.ProxyToDirect, ValidUntilUnixMS: p.facts.ValidUntilUnixMS}}
	if b.Scope.Kind != "group" {
		p.permit.facts.ScopeBindingOrdinal, p.permit.facts.RuleSpace, p.permit.facts.RuleFingerprint, p.permit.facts.OriginalAdapter = p.facts.Rule.BindingOrdinal, p.facts.Rule.RuleSpace, p.facts.Rule.RuleFingerprint, p.facts.Rule.OriginalAdapter
	}
	if b.Scope.Kind == "target" {
		t := target
		p.permit.facts.Target = tunnel.RouteScopedCanonicalTarget{Kind: string(t.Kind), Value: t.Value, Port: t.Port, Protocol: string(t.Protocol), Family: string(t.Family)}
	}
	projection, err := projectScopedEnhancementNative(ctx, parent)
	if err != nil {
		return nil, err
	}
	var root tunnel.RouteNativeObject
	for _, r := range projection.roots {
		if r.Name == original.Name {
			root = projection.objects[r.ObjectID]
		}
	}
	if root.RuntimeIdentity != original.RuntimeIdentity || root.SemanticSHA256 != original.SemanticSHA256 || root.MemberSetSHA256 != original.MemberSetSHA256 {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	type branch struct {
		root   tunnel.RouteNativeObject
		member string
	}
	branches := []branch{{root: root}}
	if root.IsGroup && p.permit.facts.WithinOriginalGroup {
		for _, member := range root.EffectiveMembers {
			branches = append(branches, branch{root, member})
		}
	}
	for _, retained := range b.Roots {
		if retained.Name == original.Name {
			continue
		}
		for _, r := range projection.roots {
			other := projection.objects[r.ObjectID]
			if r.Name == retained.Name && p.permit.AllowsRouteScopedCandidateRoot(tunnel.RouteScopedNativeRootIdentity{Name: other.Name, Kind: other.Kind, RuntimeIdentity: other.RuntimeIdentity, SemanticSHA256: other.SemanticSHA256, MemberSetSHA256: other.MemberSetSHA256}) {
				branches = append(branches, branch{root: other})
			}
		}
	}
	// Build privately so each candidate checks its own source and permit. Publish
	// the complete set once, then validate every retained branch together.
	prepared := make(map[string]*tunnel.RouteScopedExecution, len(branches))
	for _, branch := range branches {
		request := tunnel.RouteScopedExecutionRequest{RootObjectID: root.ObjectID, CandidateRootObjectID: branch.root.ObjectID, RootMemberObjectID: branch.member, Network: C.TCP, AddressFamily: string(target.Family)}
		var e *tunnel.RouteScopedExecution
		var err error
		if p.comparison == nil {
			e, err = observed.native.PrepareScopedExecution(ctx, p.permit, parent.inspection, request)
		} else {
			// Only the authenticated completed proof retains the original private
			// occurrence. Current inspection and grant issue NEW short actors.
			e, err = tunnel.PrepareRouteScopedExecution(ctx, p.permit, parent.inspection, request)
		}
		if err != nil {
			continue
		}
		chain := nativeTemporaryScopedChain(e.NativeChainMetadata())
		if len(chain.AdapterChain) == 0 {
			continue
		}
		candidate := appservice.RuntimeTemporaryTargetScopedCandidate{Direction: e.Direction(), RootName: branch.root.Name, RootRuntimeIdentity: branch.root.RuntimeIdentity, LeafName: chain.AdapterChain[0], NativeChain: chain}
		candidate.CandidateReference = temporaryScopedNativeReference("branch", candidate)
		if committedCandidate != "" && !e.Original() && candidate.CandidateReference != committedCandidate {
			continue
		}
		if p.comparison != nil {
			matched := false
			for _, original := range p.comparison.manual.prepared.facts.Candidates {
				if (original.CandidateReference == p.comparison.facts.OriginalCandidateReference || original.CandidateReference == p.comparison.facts.SelectedCandidateReference) && reflect.DeepEqual(original, candidate) {
					matched = true
				}
			}
			if !matched {
				continue
			}
		}
		if prepared[candidate.CandidateReference] != nil {
			continue
		}
		if len(prepared) >= appservice.MaxTemporaryTargetReviewCandidates {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		prepared[candidate.CandidateReference] = e
		p.facts.Candidates = append(p.facts.Candidates, candidate)
		if e.Original() {
			p.facts.OriginalCandidateReference, p.facts.OriginalDirection = candidate.CandidateReference, candidate.Direction
		}
	}
	p.branches = prepared
	if p.facts.OriginalCandidateReference == "" || !p.NativeCurrent() || !p.grant.Current() || ctx.Err() != nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	// Exact actual settled traversal remains the baseline for this preparation.
	for _, candidate := range p.facts.Candidates {
		if candidate.CandidateReference == p.facts.OriginalCandidateReference && !reflect.DeepEqual(candidate.NativeChain, nativeTemporaryScopedChain(attempt.NativeChainMetadata())) {
			return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
		}
	}
	// Execution keeps these exact actors in the Core lease. The interactive
	// diagnostic registry must keep the full preparation shown in the review.
	if committedCandidate != "" {
		return p, nil
	}
	if !operations.TryLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	for reference, old := range nativeTemporaryScopedPreparations {
		if old == nil || now >= old.facts.ValidUntilUnixMS || old.observed.owner != currentRouteAuthorityOwner.Load() || old.observed.dns != dnsCapture {
			delete(nativeTemporaryScopedPreparations, reference)
		}
	}
	if len(nativeTemporaryScopedPreparations) >= maxNativeObservedTargetMatches && nativeTemporaryScopedPreparations[p.facts.CaptureReference] == nil {
		operations.Unlock()
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	nativeTemporaryScopedPreparations[p.facts.CaptureReference] = p
	operations.Unlock()
	return p, nil
}
