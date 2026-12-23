package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// ScopedSetupWindow covers selection validation and the outer dial deadline.
// A plan must be usable for the entire setup, including any TLS race. The
// traffic itself has no extra timeout and an old lease is never extended.
const ScopedSetupWindow = max(C.DefaultTCPTimeout, C.DefaultUDPTimeout) + tunnel.MaxRouteScopedValidationDuration

var ErrScopedEnhancementUnavailable = errors.New("scoped enhancement: current committed native execution is unavailable")

// This input is trusted in-process planning context, not consent. Candidate
// identities and permissions are derived exclusively from the opaque Core
// lease and the retained actual native capture. No JSON installer exists.
type ScopedEnhancementPlanningContext struct {
	Profile    routing.ProfileIdentity
	Generation uint64
	Behavior   routing.CanonicalPolicySpec
	Network    routing.NetworkContext
	Health     *ScopedEnhancementLearnerHealthHandle
	// Host-only fixture readers use this private lane. No interface appears in
	// exported struct fields or mobile-visible function signatures: gobind
	// otherwise emits a private interface class without its declaration.
	health scopedEnhancementHealthReader
}

type ScopedEnhancementCandidate struct {
	automaticGroupVersion string
	CandidateWindow       uint16
	Identity              string
	Direction             string
	Original              bool
	SemanticSHA256        string
}

type ScopedEnhancementHealthSnapshot struct {
	Health                             []routing.ScopedNativeRankHealth
	ObservedAtUnixMS, ValidUntilUnixMS int64
	TransferComparison                 *routing.TargetTransferComparison
	TransferTrialPreference            *routing.TransferTrialPreference
	TransferCollectionPreference       *routing.TransferCollectionPreference
	Trial                              *appservice.RuntimeEnhancementTransferTrial
	ComparisonIdentitySHA256           string
	ChainGuard                         *appservice.RuntimeEnhancementTransferChainGuard
}

// Implementations must return promptly using current, actual-target evidence
// only. They must not read disk, probe, perform I/O, or substitute proxy names
// for the supplied capture-local identities. Rank independently validates
// evidence context, time, identity and hard health filters. This interface
// grants no execution authority and is not an external control surface.
type scopedEnhancementHealthReader interface {
	ReadScopedEnhancementHealth(*appservice.RuntimeEnhancementExecutionLease, tunnel.RouteResolution, []ScopedEnhancementCandidate, string, int64) (ScopedEnhancementHealthSnapshot, bool)
}

type scopedEnhancementBranch struct {
	info            ScopedEnhancementCandidate
	execution       *tunnel.RouteScopedExecution
	inOriginalGroup bool
}

type scopedEnhancementNetwork struct {
	branches          []scopedEnhancementBranch
	windows           [][]scopedEnhancementBranch
	original          string
	boundedProjection bool
}

// Private retained references, not exported Binding metadata, are the join
// between normal public Confirm and each real native pre-allocation guard.
type ScopedEnhancementExecution struct {
	lease                             *appservice.RuntimeEnhancementExecutionLease
	collection                        *appservice.RuntimeEnhancementExecutionCollection
	installation                      *scopedEnhancementExecutionCollection
	binding                           appservice.RuntimeEnhancementBinding
	facts                             tunnel.RouteScopedPermitFacts
	scopeRuleIndex                    uint32
	native                            *routeNativeInspectionSession
	dns                               *dnsCaptureState
	dnsNetworkContextID, dnsContextID string
	owner                             *routeAuthorityOwner
	context                           ScopedEnhancementPlanningContext
	networks                          map[string]scopedEnhancementNetwork
	created, deadline                 time.Time
	lastUnixMS                        atomic.Int64
	retired                           atomic.Bool
	lastTLSHelloRace                  atomic.Pointer[tunnel.RouteScopedTLSHelloReceipt]
	chainMu                           sync.RWMutex
	chainGuards                       map[routing.TargetIdentity]scopedEnhancementRetainedChainGuard
}

type installedScopedEnhancementSet struct {
	sessions   []*ScopedEnhancementExecution
	collection *scopedEnhancementExecutionCollection
}

var installedScopedEnhancements atomic.Pointer[installedScopedEnhancementSet]
var scopedEnhancementInstallMu sync.Mutex

// Prepare does not issue consent or refresh expired leases. It supports only
// the native consumer's current retained Selector/URLTest/Fallback/leaf lanes. Candidate roots
// must be retained by the same committed lease. Exact TARGET execution also
// binds the actual reviewed first match. Automatic choices are resolved at each
// occurrence. LoadBalance and named-dialer execution remain unsupported.
// Scoped UDP uses a separate target-bound association lane; the ordinary
// source-keyed native UDP table remains untouched.
func PrepareScopedEnhancementExecution(ctx context.Context, lease *appservice.RuntimeEnhancementExecutionLease, planning ScopedEnhancementPlanningContext) (*ScopedEnhancementExecution, error) {
	return prepareScopedEnhancementExecution(ctx, lease, planning, nil)
}

// A collection shares one bounded immutable object projection while preparing
// its independent branches. It is never retained as execution authority.
type scopedEnhancementNativeProjection struct {
	core                *appservice.RuntimeEnhancementExecutionCollection
	native              *routeNativeInspectionSession
	objects             map[string]tunnel.RouteNativeObject
	roots               []tunnel.RouteNativeRoot
	dnsNetworkContextID string
	dnsContextID        string
}

func prepareScopedEnhancementExecution(ctx context.Context, lease *appservice.RuntimeEnhancementExecutionLease, planning ScopedEnhancementPlanningContext, projection *scopedEnhancementNativeProjection) (*ScopedEnhancementExecution, error) {
	if ctx == nil || ctx.Err() != nil || lease == nil {
		return nil, ErrScopedEnhancementUnavailable
	}
	// A collection has already joined all these exact leases to one
	// publication. Its final check follows preparation of the entire set.
	// Standalone sessions still need their own before and after checks.
	inCollection := projection != nil
	if inCollection {
		if !projection.core.ContainsLease(lease) {
			return nil, ErrScopedEnhancementUnavailable
		}
	} else if ok, reason := lease.CurrentWithContextAndReason(context.Background()); !ok {
		if reason == "lease_validator_busy" && ctx.Err() == nil {
			return nil, errScopedControlBusy
		}
		return nil, ErrScopedEnhancementUnavailable
	}
	b := lease.Binding()
	if b.ProfileID != planning.Profile.ID || b.ProfileContentSHA256 != planning.Profile.ContentSHA256 ||
		planning.Network.ProfileContentSHA256 != b.ProfileContentSHA256 || planning.Generation == 0 ||
		b.Scope.Kind != "group" && b.Scope.Kind != "rule" && b.Scope.Kind != "target" ||
		b.Permissions.WithinOriginalGroup == nil || b.Permissions.DirectToProxy == nil || b.Permissions.ProxyToDirect == nil {
		return nil, ErrScopedEnhancementUnavailable
	}
	name := ""
	if b.Scope.Kind == "group" && b.Scope.Group != nil {
		name = b.Scope.Group.Name
	}
	if b.Scope.Kind == "rule" && b.Scope.Rule != nil {
		name = b.Scope.Rule.OriginalAdapter
	}
	if b.Scope.Kind == "target" && b.Scope.Target != nil {
		name = b.Scope.Target.Rule.OriginalAdapter
	}
	var root appservice.RuntimeEnhancementRootBinding
	for _, candidate := range b.Roots {
		if candidate.Name == name {
			root = candidate
			break
		}
	}
	if root.Name == "" {
		return nil, ErrScopedEnhancementUnavailable
	}
	now := time.Now()
	s := &ScopedEnhancementExecution{lease: lease, binding: b, context: planning, created: now,
		deadline: now.Add(time.Duration(b.ValidUntilUnixMS-now.UnixMilli()) * time.Millisecond), networks: make(map[string]scopedEnhancementNetwork)}
	s.facts = tunnel.RouteScopedPermitFacts{RecordID: b.RecordID, RecordRevision: b.RecordRevision, RecordSHA256: b.RecordSHA256,
		ScopeSHA256: b.ScopeSHA256, ConfigurationRevision: b.ConfigurationRevision, OwnerEpoch: b.Publication.OwnerEpoch,
		ArtifactSHA256: b.Publication.ArtifactSHA256, ScopeKind: b.Scope.Kind, OriginalRootName: root.Name,
		OriginalRootRuntimeIdentity: root.RuntimeIdentity, OriginalRootSemanticSHA256: root.SemanticSHA256,
		WithinOriginalGroup: *b.Permissions.WithinOriginalGroup, DirectToProxy: *b.Permissions.DirectToProxy,
		ProxyToDirect: *b.Permissions.ProxyToDirect, Hedge: b.Permissions.Hedge != nil && *b.Permissions.Hedge, ValidUntilUnixMS: b.ValidUntilUnixMS}
	if b.Scope.Rule != nil {
		s.facts.ScopeBindingOrdinal, s.facts.RuleSpace = b.Scope.Rule.BindingOrdinal, b.Scope.Rule.RuleSpace
		s.facts.RuleFingerprint, s.facts.OriginalAdapter = b.Scope.Rule.RuleFingerprint, b.Scope.Rule.OriginalAdapter
	}
	if b.Scope.Target != nil {
		t := b.Scope.Target
		s.facts.ScopeBindingOrdinal, s.facts.RuleSpace = t.Rule.BindingOrdinal, t.Rule.RuleSpace
		s.facts.RuleFingerprint, s.facts.OriginalAdapter = t.Rule.RuleFingerprint, t.Rule.OriginalAdapter
		s.facts.Target = tunnel.RouteScopedCanonicalTarget{Kind: t.Kind, Value: t.Value, Port: t.Port, Protocol: t.Protocol, Family: t.Family}
	}
	// Never call Core Current while holding operations: its trusted source facet
	// also needs this lock. Native binding preparation happens outside it too.
	if !operations.TryRLock() {
		return nil, errScopedControlBusy
	}
	s.native, s.dns, s.owner = currentRouteNativeInspection, dnsCapture, currentRouteAuthorityOwner.Load()
	dnsNetworkContextID := planning.Network.OpaqueID
	dnsContextID := ""
	if projection != nil {
		dnsNetworkContextID, dnsContextID = projection.dnsNetworkContextID, projection.dnsContextID
	}
	valid := s.native != nil && s.dns != nil && s.owner != nil && !s.dns.revoked.Load() &&
		s.native.header.CaptureID == b.CaptureID && s.native.header.CatalogCaptureID == b.CatalogCaptureID &&
		s.native.header.OwnerEpoch == b.Publication.OwnerEpoch && s.native.header.LoadedArtifactSHA256 == b.Publication.ArtifactSHA256 &&
		s.native.header.Source.NativeEpoch == b.Publication.NativeEpoch && s.native.header.Source.RuleRevision == b.Publication.RuleRevision &&
		s.native.header.Source.ProxyRevision == b.Publication.ProxyRevision && s.native.header.IssuedAtUnixMS == b.IssuedAtUnixMS &&
		b.ValidUntilUnixMS <= s.native.header.ValidUntilUnixMS && s.native.owner == s.owner && s.native.currentLocked() &&
		s.dns.source.CaptureID != "" && s.dns.source.OwnerEpoch == b.Publication.OwnerEpoch && s.dns.source.ArtifactSHA256 == b.Publication.ArtifactSHA256 &&
		s.dns.source.NetworkContextID == dnsNetworkContextID && (dnsContextID == "" || s.dns.source.DNSContextID == dnsContextID) &&
		s.dns.source.AndroidNetworkGeneration == planning.Network.AndroidNetworkGeneration &&
		s.dns.source.NetworkGeneration == planning.Network.Generation && s.dns.source.DNSEpoch == planning.Network.DNSEpoch
	if valid {
		s.facts.Source = s.native.header.Source
		s.dnsNetworkContextID, s.dnsContextID = s.dns.source.NetworkContextID, s.dns.source.DNSContextID
	}
	operations.RUnlock()
	if !valid {
		return nil, ErrScopedEnhancementUnavailable
	}
	// Retain the exact rule occurrence for arbitration. Looking it up anew
	// while choosing an owner could turn a temporary catalog failure into
	// permission to use the whole group. Native admission still checks the
	// live binding and ordinal independently before dialing.
	if b.Scope.Kind == "rule" || b.Scope.Kind == "target" {
		rows, err := s.native.catalog.catalog.Page(int(s.facts.ScopeBindingOrdinal), 1)
		if err != nil || len(rows) != 1 || rows[0].RuleSpace != s.facts.RuleSpace || rows[0].RuleFingerprint != s.facts.RuleFingerprint || rows[0].OriginalAdapter != s.facts.OriginalAdapter {
			return nil, ErrScopedEnhancementUnavailable
		}
		s.scopeRuleIndex = rows[0].RuleIndex
	}
	if projection == nil {
		var err error
		projection, err = projectScopedEnhancementNative(ctx, s.native)
		if err != nil {
			return nil, err
		}
	} else if projection.native != s.native {
		return nil, ErrScopedEnhancementUnavailable
	}
	objects, roots := projection.objects, projection.roots
	var err error
	var actual tunnel.RouteNativeObject
	for _, r := range roots {
		if r.Name == root.Name {
			actual = objects[r.ObjectID]
			break
		}
	}
	if actual.Kind != root.Kind || actual.RuntimeIdentity != root.RuntimeIdentity || actual.SemanticSHA256 != root.SemanticSHA256 ||
		actual.MemberSetSHA256 != root.MemberSetSHA256 || !actual.Complete ||
		actual.IsGroup && (actual.SelectionMode != "selector" && actual.SelectionMode != "native_auto" || len(actual.EffectiveMembers) == 0 || len(actual.EffectiveMembers) > routing.MaxPolicyPaths) {
		return nil, ErrScopedEnhancementUnavailable
	}
	original := actual.ObjectID
	if actual.IsGroup {
		original = scopedEnhancementSelectedMember(actual, objects)
	}
	if original == "" {
		return nil, ErrScopedEnhancementUnavailable
	}
	for _, network := range []C.NetWork{C.TCP, C.UDP} {
		if network == C.UDP && s.selectionLearner() == nil {
			continue
		}
		if s.facts.ScopeKind == "target" && s.facts.Target.Protocol != network.String() {
			continue
		}
		lane := scopedEnhancementNetwork{}
		var candidates []routing.ScopedNativeRankCandidate
		seenDirectLeaves := make(map[string]bool)
		type candidateBranch struct {
			root     tunnel.RouteNativeObject
			member   string
			priority int
		}
		branches := []candidateBranch{}
		members := actual.EffectiveMembers
		if !actual.IsGroup {
			members = []string{actual.ObjectID}
		}
		if !s.facts.WithinOriginalGroup && actual.IsGroup {
			branches = append(branches, candidateBranch{root: actual})
		} else {
			for _, member := range members {
				branches = append(branches, candidateBranch{root: actual, member: member})
			}
		}
		for _, retained := range b.Roots {
			if retained.Name == root.Name {
				continue
			}
			var other tunnel.RouteNativeObject
			for _, r := range roots {
				if r.Name == retained.Name {
					other = objects[r.ObjectID]
					break
				}
			}
			identity := tunnel.RouteScopedNativeRootIdentity{Name: other.Name, Kind: other.Kind, RuntimeIdentity: other.RuntimeIdentity,
				SemanticSHA256: other.SemanticSHA256, MemberSetSHA256: other.MemberSetSHA256}
			if !s.AllowsRouteScopedCandidateRoot(identity) {
				continue
			}
			member := other.ObjectID
			if other.IsGroup {
				member = scopedEnhancementSelectedMember(other, objects)
				if s.AllowsRouteScopedBackupMembers(identity) {
					// Prefer the current member for a cold first attempt. Each
					// sibling is a separate branch, never a selector mutation.
					if !other.Complete || member == "" || len(other.EffectiveMembers) > routing.MaxPolicyPaths ||
						(other.SelectionMode != "selector" && other.SelectionMode != "native_auto") {
						continue
					}
					branches = append(branches, candidateBranch{root: other, member: member})
					for _, sibling := range other.EffectiveMembers {
						if sibling != member {
							branches = append(branches, candidateBranch{root: other, member: sibling})
						}
					}
					continue
				}
				// Ordinary cross-root consent retains the group's live choice.
				branches = append(branches, candidateBranch{root: other})
				continue
			}
			if member != "" {
				branches = append(branches, candidateBranch{root: other, member: member})
			}
		}
		if len(branches) > routing.MaxRoutePlanCandidates {
			// Reserve the actual native baseline even when an automatic group
			// changes to a child outside this bounded set between connections.
			// Cover the permitted directions and named roots before using the
			// remaining slots in native member order. Every branch, including
			// DIRECT, must still pass the same native qualification below.
			lane.boundedProjection = true
			for i := range branches {
				b := &branches[i]
				direction, _ := scopedEnhancementBranchDirection(b.member, objects, 0)
				switch {
				case direction == "direct":
					b.priority = 1
				case b.root.ObjectID != actual.ObjectID:
					b.priority = 2
				default:
					b.priority = 3
				}
			}
			slices.SortStableFunc(branches, func(a, b candidateBranch) int { return a.priority - b.priority })
			branches = append([]candidateBranch{{root: actual}}, branches...)
		}
		for _, branch := range branches {
			member := branch.member
			first := member
			if !branch.root.IsGroup {
				first = ""
			}
			exec, err := tunnel.PrepareRouteScopedExecution(ctx, s, s.native.inspection, tunnel.RouteScopedExecutionRequest{
				RootObjectID: actual.ObjectID, CandidateRootObjectID: branch.root.ObjectID, RootMemberObjectID: first, Network: network, AddressFamily: "any"})
			if err != nil {
				continue
			} // Unsupported branches never become candidates.
			if lane.boundedProjection && exec.Original() && lane.original != "" {
				continue // The unpinned baseline and its current explicit child.
			}
			direction := exec.Direction()
			if direction == "direct" {
				// The same retained Direct adapter can appear both inside an
				// explicitly allowed group and as its separately allowed root.
				// It has one physical leaf; do not create duplicate native keys
				// for the canonical one-DIRECT Rank path. Never deduplicate proxy
				// roots or unrelated direct leaf objects by display name.
				leaf := exec.LeafIdentity()
				if leaf == "" || seenDirectLeaves[leaf] {
					continue
				}
				seenDirectLeaves[leaf] = true
			}
			identity := exec.CandidateIdentity()
			info := ScopedEnhancementCandidate{Identity: identity, Direction: direction, Original: exec.Original(), SemanticSHA256: exec.CandidateSemanticSHA256()}
			lane.branches = append(lane.branches, scopedEnhancementBranch{info: info, execution: exec,
				inOriginalGroup: actual.IsGroup && branch.root.ObjectID == actual.ObjectID})
			candidates = append(candidates, routing.ScopedNativeRankCandidate{Identity: identity, Direction: direction, SemanticSHA256: info.SemanticSHA256})
			if info.Original {
				lane.original = identity
			}
		}
		if lane.original == "" {
			continue
		} // Cold baseline must be representable.
		_, err = routing.PrepareScopedNativeRank(planning.Profile, planning.Generation, planning.Behavior, candidates)
		if err != nil {
			return nil, err
		}
		if len(lane.branches) > routing.MaxRoutePlanCandidates {
			// Each window keeps the current native baseline and the authorized
			// DIRECT alternative. Qualify only as many branches on the hot path
			// as native can actually try. Retain every remaining proxy for a
			// later window instead of permanently truncating the group.
			fixed := 1
			if lane.branches[1].info.Direction == "direct" {
				fixed++
			}
			attempts := tunnel.MaxRouteScopedTCPAttempts
			if network == C.UDP {
				attempts = tunnel.MaxRouteScopedUDPAttempts
			}
			for batch := range slices.Chunk(lane.branches[fixed:], attempts-fixed) {
				window := append(slices.Clone(lane.branches[:fixed]), batch...)
				lane.windows = append(lane.windows, window)
			}
			lane.branches = lane.windows[0]
		}
		s.networks[network.String()] = lane
	}
	if len(s.networks) == 0 || ctx.Err() != nil || !inCollection && !s.Current() {
		return nil, ErrScopedEnhancementUnavailable
	}
	return s, nil
}

func scopedAutomaticGroupDigest(versions []string) string {
	if len(versions) == 0 {
		return ""
	}
	// Native proxy UUIDs and monotonic decimal generations contain no NUL.
	slices.Sort(versions)
	sum := sha256.Sum256([]byte(strings.Join(slices.Compact(versions), "\x00")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func scopedWindowAutomaticGroupDigest(ctx context.Context, branches []scopedEnhancementBranch) string {
	var versions []string
	for _, branch := range branches {
		if v := branch.execution.ReadAutomaticGroupVersion(ctx); v != "" {
			versions = append(versions, v)
		}
	}
	return scopedAutomaticGroupDigest(versions)
}

func scopedCandidateAutomaticGroupDigest(candidates []ScopedEnhancementCandidate) string {
	var versions []string
	for _, c := range candidates {
		if c.automaticGroupVersion != "" {
			versions = append(versions, c.automaticGroupVersion)
		}
	}
	return scopedAutomaticGroupDigest(versions)
}

func (s *ScopedEnhancementExecution) targetQuery(r tunnel.RouteResolution, infos []ScopedEnhancementCandidate, now int64) (appservice.RuntimeEnhancementTargetQuery, bool) {
	if r.Network == C.UDP.String() {
		return scopedEnhancementUDPTargetQuery(r, infos, s.dns.source.DNSContextID, now)
	}
	return scopedEnhancementTargetQuery(r, infos, s.dns.source.DNSContextID, now)
}

func scopedEnhancementTerminalLeaf(id string, objects map[string]tunnel.RouteNativeObject, depth int) string {
	row, ok := objects[id]
	if !ok || !row.Complete || depth >= tunnel.MaxRouteScopedBranchNodes {
		return ""
	}
	if !row.IsGroup {
		return id
	}
	if row.SelectionMode != "selector" {
		return ""
	}
	return scopedEnhancementTerminalLeaf(scopedEnhancementSelectedMember(row, objects), objects, depth+1)
}

// This facet accepts only actual roots already retained by the opaque lease.
// Direction authorization alone never names an arbitrary proxy group.
func (s *ScopedEnhancementExecution) AllowsRouteScopedCandidateRoot(root tunnel.RouteScopedNativeRootIdentity) bool {
	if s == nil || root.Name == "" || root.Name == s.facts.OriginalRootName {
		return false
	}
	allowed := root.Name == "DIRECT" && s.facts.ProxyToDirect
	for _, group := range s.binding.Permissions.OtherGroups {
		if group.Name == root.Name && group.SemanticSHA256 == root.SemanticSHA256 && group.MemberSetSHA256 == root.MemberSetSHA256 {
			allowed = true
			break
		}
	}
	if !allowed {
		return false
	}
	for _, retained := range s.binding.Roots {
		if retained.Name == root.Name && retained.Kind == root.Kind && retained.RuntimeIdentity == root.RuntimeIdentity &&
			retained.SemanticSHA256 == root.SemanticSHA256 && retained.MemberSetSHA256 == root.MemberSetSHA256 {
			return true
		}
	}
	return false
}

// A single reviewed backup on a MATCH,DIRECT rule covers the first edge of
// that specific group. This does not extend original-group, target-only or
// nested group permissions. The tunnel verifies membership on the live chain.
func (s *ScopedEnhancementExecution) AllowsRouteScopedBackupMembers(root tunnel.RouteScopedNativeRootIdentity) bool {
	if s == nil || s.facts.ScopeKind != "rule" || s.facts.OriginalRootName != "DIRECT" || !s.facts.DirectToProxy ||
		s.facts.WithinOriginalGroup || len(s.binding.Permissions.OtherGroups) != 1 || root.MemberSetSHA256 == "" {
		return false
	}
	r := s.binding.Scope.Rule
	return r != nil && r.RuleSpace == "main" && strings.EqualFold(r.Kind, "MATCH") &&
		r.OriginalAdapterType == "direct" && r.OriginalAdapter == "DIRECT" && r.OriginalGroup == nil &&
		s.binding.Permissions.OtherGroups[0].Name == root.Name && s.AllowsRouteScopedCandidateRoot(root)
}

func projectScopedEnhancementNative(ctx context.Context, native *routeNativeInspectionSession) (*scopedEnhancementNativeProjection, error) {
	if ctx == nil || ctx.Err() != nil || native == nil || native.inspection == nil ||
		native.inspection.Len() > tunnel.MaxRouteNativeObjects {
		return nil, ErrScopedEnhancementUnavailable
	}
	p := &scopedEnhancementNativeProjection{native: native, objects: make(map[string]tunnel.RouteNativeObject, native.inspection.Len())}
	for offset := 0; offset < native.inspection.Len(); {
		if ctx.Err() != nil {
			return nil, ErrScopedEnhancementUnavailable
		}
		rows, err := native.inspection.Page(offset, tunnel.MaxRouteAuthorityPageSize)
		if err != nil || len(rows) == 0 {
			return nil, ErrScopedEnhancementUnavailable
		}
		for _, row := range rows {
			p.objects[row.ObjectID] = row
		}
		offset += len(rows)
	}
	var err error
	p.roots, err = native.inspection.Roots()
	if err != nil || ctx.Err() != nil {
		return nil, ErrScopedEnhancementUnavailable
	}
	return p, nil
}

func scopedEnhancementSelectedMember(group tunnel.RouteNativeObject, objects map[string]tunnel.RouteNativeObject) string {
	for _, id := range group.EffectiveMembers {
		if objects[id].Name == group.RawSelected {
			return id
		}
	}
	if len(group.EffectiveMembers) != 0 {
		return group.EffectiveMembers[0]
	}
	return ""
}

func scopedEnhancementBranchDirection(id string, objects map[string]tunnel.RouteNativeObject, depth int) (string, bool) {
	row, found := objects[id]
	if !found || depth > tunnel.MaxRouteNativeDepth || !row.Complete || row.DialerProxy != "" {
		return "", false
	}
	if !row.IsGroup {
		return row.Direction, row.Direction == "direct" || row.Direction == "proxy"
	}
	if row.SelectionMode != "selector" {
		return "", false
	}
	return scopedEnhancementBranchDirection(scopedEnhancementSelectedMember(row, objects), objects, depth+1)
}

func (s *ScopedEnhancementExecution) Facts() tunnel.RouteScopedPermitFacts {
	if s == nil {
		return tunnel.RouteScopedPermitFacts{}
	}
	return s.facts
}

func (s *ScopedEnhancementExecution) MatchesRouteScopedTarget(resolution tunnel.RouteResolution) bool {
	if s == nil || s.facts.ScopeKind != "target" || !s.Current() {
		return false
	}
	target, err := routeResolutionTarget(resolution, time.Now().UnixMilli())
	if err != nil {
		return false
	}
	i := target.Identity
	return s.facts.Target == (tunnel.RouteScopedCanonicalTarget{Kind: string(i.Kind), Value: i.Value, Port: i.Port, Protocol: string(i.Protocol), Family: string(i.Family)})
}

func (*ScopedEnhancementExecution) MarshalJSON() ([]byte, error) {
	return nil, ErrScopedEnhancementUnavailable
}
func (*ScopedEnhancementExecution) UnmarshalJSON([]byte) error {
	return ErrScopedEnhancementUnavailable
}

// Every scoped native TCP allocation and late success reuses this fence.
// Contention declines without retirement; a verified lifecycle/context change
// permanently retires the exact session even after an A-B-A replacement.
func (s *ScopedEnhancementExecution) Current() bool {
	return s.currentWithReason(nil)
}

// Diagnostic-only facet replaces one original Current invocation. It performs
// the same ordered check and exports only its already observed closed reason.
func (s *ScopedEnhancementExecution) CurrentWithReasonFor(original tunnel.RouteScopedExecutionPermit) (bool, string) {
	if original != s {
		// A wrapper may override Current while promoting this optional facet.
		// Its original override, not the embedded receiver, owns this check.
		return original.Current(), "unspecified"
	}
	reason := ""
	current := s.currentWithReason(&reason)
	return current, reason
}

// Only pre-business callers with an existing bounded context may await the
// two explicitly transient source-read guards. This does not create a ticket,
// renew a lease, execute an adapter, or change the immediate Current() facet.
func (s *ScopedEnhancementExecution) CurrentWithContextFor(ctx context.Context, original tunnel.RouteScopedExecutionPermit) (bool, string) {
	return s.currentWithContextForLeaseTrace(ctx, original, nil)
}

// Only an apply observer requests the already-evaluated Core lease branch.
func (s *ScopedEnhancementExecution) CurrentWithContextTraceFor(ctx context.Context, original tunnel.RouteScopedExecutionPermit) (bool, string, string) {
	leaseReason := ""
	current, reason := s.currentWithContextForLeaseTrace(ctx, original, &leaseReason)
	return current, reason, leaseReason
}

type scopedCollectionContextTrace struct {
	point, errorCode     string
	deadlineKnown        bool
	deadline, observedAt time.Time
}

// Detached apply trace only; old Current/trace methods retain nil observation.
func (s *ScopedEnhancementExecution) CurrentWithContextCollectionTraceFor(ctx context.Context, original tunnel.RouteScopedExecutionPermit) (bool, string, string, string, string, bool, time.Time, time.Time) {
	leaseReason := ""
	var collection scopedCollectionContextTrace
	current, reason := s.currentWithContextForValidationTrace(ctx, original, &leaseReason, &collection)
	return current, reason, leaseReason, collection.point, collection.errorCode, collection.deadlineKnown, collection.deadline, collection.observedAt
}

func (s *ScopedEnhancementExecution) currentWithContextForLeaseTrace(ctx context.Context, original tunnel.RouteScopedExecutionPermit, leaseReason *string) (bool, string) {
	return s.currentWithContextForValidationTrace(ctx, original, leaseReason, nil)
}

func (s *ScopedEnhancementExecution) currentWithContextForValidationTrace(ctx context.Context, original tunnel.RouteScopedExecutionPermit, leaseReason *string, collection *scopedCollectionContextTrace) (bool, string) {
	if original != s {
		return original.Current(), "unspecified"
	}
	lastBusy := ""
	for attempt := 0; ; attempt++ {
		if ctx == nil {
			return false, "scoped_current_context_done"
		}
		if err := ctx.Err(); err != nil {
			// This is only the last check actually observed, not a claim that
			// the source is still busy after the deadline. Explicit cancellation
			// remains cancellation and never borrows a prior busy observation.
			if err == context.DeadlineExceeded && lastBusy != "" {
				return false, lastBusy
			}
			return false, "scoped_current_context_done"
		}
		reason := ""
		current := s.checkCurrent(ctx, &reason, leaseReason, collection)
		if current || reason != "scoped_current_operations_busy" && reason != "scoped_current_state_busy" {
			return current, reason
		}
		lastBusy = reason
		if err := yieldForNativeSource(ctx, attempt); err != nil {
			if err == context.DeadlineExceeded {
				return false, lastBusy
			}
			return false, "scoped_current_context_done"
		}
	}
}

// The selector records only a failure observed by its own check.
func (s *ScopedEnhancementExecution) currentWithReason(reason *string) bool {
	return s.checkCurrent(nil, reason, nil, nil)
}

// Check mobile ownership before entering Core. No operations/state lock
// crosses a validator callback. The exact member and its siblings share one
// Core source, and Current rechecks every member after reading that source.
func (s *ScopedEnhancementExecution) checkCurrent(ctx context.Context, reason, leaseReason *string, collection *scopedCollectionContextTrace) bool {
	if !s.nativeCurrent(reason) {
		return false
	}
	if s.collection != nil {
		if !s.collection.ContainsLease(s.lease) {
			return declineScopedCurrent(reason, "scoped_current_lease_declined")
		}
		if ctx != nil {
			current, cohortReason := false, ""
			if collection != nil {
				current, cohortReason, collection.point, collection.errorCode, collection.deadlineKnown, collection.deadline, collection.observedAt = s.collection.CurrentWithContextAndObservation(ctx)
			} else {
				current, cohortReason = s.collection.CurrentWithContext(ctx)
			}
			if !current {
				return declineScopedCurrent(reason, cohortReason)
			}
		} else if reason == nil {
			if !s.collection.Current() {
				return false
			}
		} else {
			current, cohortReason := s.collection.CurrentWithReason()
			if !current {
				if cohortReason == "" {
					cohortReason = "scoped_current_cohort_declined"
				}
				return declineScopedCurrent(reason, cohortReason)
			}
		}
	} else {
		leaseCurrent := false
		if ctx != nil {
			if leaseReason != nil {
				leaseCurrent, *leaseReason = s.lease.CurrentWithContextAndReason(ctx)
			} else {
				leaseCurrent = s.lease.CurrentWithContext(ctx)
			}
		} else {
			leaseCurrent = s.lease.Current()
		}
		if !leaseCurrent {
			return declineScopedCurrent(reason, "scoped_current_lease_declined")
		}
	}
	if ctx != nil && ctx.Err() != nil {
		return declineScopedCurrent(reason, "scoped_current_context_done")
	}
	return s.finalCurrent(reason)
}

func (s *ScopedEnhancementExecution) finalCurrent(reason *string) bool {
	if s.retired.Load() {
		return declineScopedCurrent(reason, "scoped_current_final_retired")
	}
	if s.native.revoked.Load() {
		return declineScopedCurrent(reason, "scoped_current_native_revoked")
	}
	if s.dns.revoked.Load() {
		return declineScopedCurrent(reason, "scoped_current_final_dns_revoked")
	}
	if !scopedEnhancementInstallationCurrent(s.installation, time.Now().UnixMilli()) {
		return declineScopedCurrent(reason, "scoped_current_final_installation_inactive")
	}
	return true
}

// This is only the mobile half of the check. Both callers require the
// corresponding Core lease or entire collection to pass in the same call.
func (s *ScopedEnhancementExecution) nativeCurrent(reason *string) bool {
	if s == nil {
		return declineScopedCurrent(reason, "scoped_current_nil")
	}
	if s.retired.Load() {
		return declineScopedCurrent(reason, "scoped_current_retired")
	}
	if s.lease == nil {
		return declineScopedCurrent(reason, "scoped_current_lease_missing")
	}
	if s.dns == nil {
		return declineScopedCurrent(reason, "scoped_current_dns_missing")
	}
	if s.dns.revoked.Load() {
		return declineScopedCurrent(reason, "scoped_current_dns_revoked")
	}
	if !scopedEnhancementInstallationCurrent(s.installation, time.Now().UnixMilli()) {
		return declineScopedCurrent(reason, "scoped_current_installation_inactive")
	}
	if !operations.TryRLock() {
		return declineScopedCurrent(reason, "scoped_current_operations_busy")
	}
	// Sample the high-water mark before the clock. A concurrent reader
	// may finish with a later timestamp while this reader is preempted.
	floor := s.lastUnixMS.Load()
	now := time.Now()
	if now.Before(s.created) || !now.Before(s.deadline) || now.UnixMilli() < s.created.UnixMilli() || now.UnixMilli() >= s.binding.ValidUntilUnixMS || now.UnixMilli() < floor {
		operations.RUnlock()
		s.retired.Store(true)
		return declineScopedCurrent(reason, "scoped_current_clock_invalid")
	}
	native, dns, owner := currentRouteNativeInspection, dnsCapture, currentRouteAuthorityOwner.Load()
	if native != s.native && installedScopedEnhancementSessionLocked(s, now) {
		native = s.native
	}
	// Keep the original combined predicate's left-to-right short circuit. A
	// failed native/state fence still unlocks before retiring the exact actor.
	valid := false
	failed := ""
	switch {
	case native != s.native:
		failed = "scoped_current_native_identity"
	case dns != s.dns:
		failed = "scoped_current_dns_identity"
	case owner != s.owner:
		failed = "scoped_current_owner_identity"
	case native == nil:
		failed = "scoped_current_native_missing"
	case native.revoked.Load():
		failed = "scoped_current_native_revoked"
	case native.catalog != currentRouteAuthorityRead:
		failed = "scoped_current_catalog_identity"
	case native.owner != owner:
		failed = "scoped_current_native_owner_identity"
	case native.header.CaptureID != s.binding.CaptureID:
		failed = "scoped_current_capture_id"
	case native.header.CatalogCaptureID != s.binding.CatalogCaptureID:
		failed = "scoped_current_catalog_capture_id"
	case native.header.Source != s.facts.Source:
		failed = "scoped_current_header_source"
	case native.header.IssuedAtUnixMS != s.binding.IssuedAtUnixMS:
		failed = "scoped_current_issued_at"
	case s.binding.ValidUntilUnixMS > native.header.ValidUntilUnixMS:
		failed = "scoped_current_native_deadline"
	case native.header.OwnerEpoch != s.facts.OwnerEpoch:
		failed = "scoped_current_owner_epoch"
	case native.header.LoadedArtifactSHA256 != s.facts.ArtifactSHA256:
		failed = "scoped_current_artifact"
	case native.header.NativeRuntimeToken != s.owner.RuntimeToken:
		failed = "scoped_current_native_token"
	case dnsLoadedArtifactSHA256 != s.facts.ArtifactSHA256:
		failed = "scoped_current_dns_artifact"
	case dnsRuntimeToken != s.owner.RuntimeToken:
		failed = "scoped_current_dns_token"
	case !s.native.inspection.Current():
		failed = "scoped_current_native_inspection"
	case dns.revoked.Load():
		failed = "scoped_current_dns_revoked_locked"
	default:
		valid = true
	}
	if valid && !state.mu.TryRLock() {
		operations.RUnlock()
		return declineScopedCurrent(reason, "scoped_current_state_busy")
	}
	if valid {
		switch {
		case !state.initialized:
			valid, failed = false, "scoped_current_state_uninitialized"
		case !state.configLoaded:
			valid, failed = false, "scoped_current_state_config_unloaded"
		case state.tun != s.owner.tun:
			valid, failed = false, "scoped_current_tun_identity"
		}
		state.mu.RUnlock()
	}
	if valid {
		for floor < now.UnixMilli() && !s.lastUnixMS.CompareAndSwap(floor, now.UnixMilli()) {
			floor = s.lastUnixMS.Load()
		}
	}
	operations.RUnlock()
	if !valid {
		s.retired.Store(true)
		return declineScopedCurrent(reason, failed)
	}
	return true
}

func declineScopedCurrent(reason *string, value string) bool {
	if reason != nil {
		*reason = value
	}
	return false
}

func (s *ScopedEnhancementExecution) Select(resolution tunnel.RouteResolution) (selection tunnel.RouteResolutionSelection) {
	return s.SelectContext(context.Background(), resolution)
}

func (s *ScopedEnhancementExecution) SelectContext(parent context.Context, resolution tunnel.RouteResolution) (selection tunnel.RouteResolutionSelection) {
	var ticket *appservice.RuntimeEnhancementTargetSelectionTicket
	defer func() {
		if recover() != nil {
			selection = tunnel.RouteResolutionSelection{DiagnosticReason: "scoped_selector_panic"}
		}
		// Includes a concurrent renewal declining this handoff after Rank.
		if selection.ScopedExecution == nil {
			ticket.DiscardUnstartedSelection()
		}
	}()
	if parent == nil || parent.Err() != nil || resolution.Network != C.TCP.String() && resolution.Network != C.UDP.String() {
		return tunnel.RouteResolutionSelection{DiagnosticReason: "scoped_input_declined"}
	}
	// A scheduled replacement can start between checking the handoffs and
	// publishing the next holder. Keep new TCP requests on their original
	// matched path in that window instead of issuing a soon-retired actor.
	if resolution.Network == C.TCP.String() && s != nil && s.installation != nil {
		if s.installation.renewing.Load() != nil {
			return tunnel.RouteResolutionSelection{DiagnosticReason: "scoped_renewal_in_progress"}
		}
		defer func() {
			if selection.ScopedExecution != nil && s.installation.renewing.Load() != nil {
				selection = tunnel.RouteResolutionSelection{DiagnosticReason: "scoped_renewal_in_progress"}
			}
		}()
	}
	// UDP is enabled only with the genuine Core learner/ticket pipeline, not
	// a synthetic health reader or a TCP transfer trial/sequence.
	if resolution.Network == C.UDP.String() && (s.selectionLearner() == nil || !resolution.ScopedUDPAssociationLane()) {
		return tunnel.RouteResolutionSelection{DiagnosticReason: "scoped_udp_lane_unavailable"}
	}
	// Inherit the Native occurrence's remaining deadline, never renew it here.
	ctx, cancel := context.WithTimeout(parent, tunnel.MaxRouteScopedValidationDuration)
	defer cancel()
	// Explain only the checks already performed. This runs before cancel,
	// does not call Current again, and carries no execution permission.
	stage := "scoped_source_check_declined"
	currentReason := ""
	defer func() {
		if selection.ScopedExecution == nil && selection.DiagnosticReason == "" {
			selection.DiagnosticReason = scopedSelectionDeclineReason(ctx, stage)
		}
		if selection.ScopedExecution == nil {
			if selection.DiagnosticReason == "scoped_target_prepare_setup_window" {
				observedRoutes.setupWindowDeferred.Add(1)
			}
			selection.DiagnosticStage = stage
			if stage == "scoped_source_check_declined" && currentReason != "" {
				selection.DiagnosticStage = currentReason
			}
		}
	}()
	current, currentReason := s.CurrentWithContextFor(ctx, s)
	if !current || ctx.Err() != nil {
		return selection
	}
	stage = "scoped_network_lane_declined"
	lane, found := s.networks[resolution.Network]
	if !found {
		return selection
	}
	branches := lane.branches
	learner := s.selectionLearner()
	var window uint16
	if len(lane.windows) != 0 {
		window = 1
		if learner != nil {
			q, ok := s.targetQuery(resolution, []ScopedEnhancementCandidate{branches[0].info}, time.Now().UnixMilli())
			if !ok {
				return selection
			}
			window = learner.CandidateWindow(s.lease, q, len(lane.windows), func(i uint16) string {
				return scopedWindowAutomaticGroupDigest(ctx, lane.windows[i-1])
			})
		}
		branches = lane.windows[window-1]
	}
	qualified := make(map[string]*tunnel.RouteScopedSelection, len(branches))
	infos := make([]ScopedEnhancementCandidate, 0, len(branches))
	original := ""
	var originalGroup []string
	qualifiedSet := make([]*tunnel.RouteScopedSelection, 0, len(branches))
	stage = "scoped_candidate_check_declined"
	for _, branch := range branches {
		if ctx.Err() != nil {
			return selection
		}
		value := branch.execution.SelectContext(ctx, resolution)
		// A changed candidate is not silently removed from an old projection.
		// Decline the whole attempt and retain the real native baseline.
		if value == nil || ctx.Err() != nil {
			return selection
		}
		info := ScopedEnhancementCandidate{automaticGroupVersion: value.AutomaticGroupVersion(), CandidateWindow: window, Identity: value.CandidateIdentity(), Direction: value.Direction(), Original: value.Original(), SemanticSHA256: value.CandidateSemanticSHA256()}
		if previous := qualified[info.Identity]; previous != nil {
			if lane.boundedProjection && previous.Original() && info.Original &&
				previous.CandidateSemanticSHA256() == info.SemanticSHA256 {
				continue // The actual native baseline moved onto this retained child.
			}
			return selection
		}
		qualified[info.Identity] = value
		qualifiedSet = append(qualifiedSet, value)
		if chain := value.NativeChain(); chain != nil {
			if !value.BindObservationCustodyWithContext(ctx, &scopedEnhancementNativeChainCustody{session: s, native: chain}) {
				return selection
			}
		}
		infos = append(infos, info)
		if learner == nil && branch.inOriginalGroup {
			originalGroup = append(originalGroup, info.Identity)
		}
		if info.Original {
			original = info.Identity
		}
	}
	if original == "" {
		return selection
	}
	stage = "scoped_candidate_set_declined"
	if !tunnel.BindRouteScopedCandidateWindow(ctx, qualifiedSet, window) || !s.observeScopedChainTransitions(resolution, qualifiedSet, time.Now().UnixMilli()) {
		return selection
	}
	var ranker *routing.ScopedNativeRanker
	var err error
	if learner == nil {
		// The production Core learner prepares and validates its own sole Rank
		// from these same qualified identities. This local ranker is used only
		// by the health-reader lane; do not rebuild an unused graph per flow.
		stage = "scoped_rank_prepare_declined"
		candidates := make([]routing.ScopedNativeRankCandidate, 0, len(infos))
		for _, info := range infos {
			candidates = append(candidates, routing.ScopedNativeRankCandidate{Identity: info.Identity, Direction: info.Direction, SemanticSHA256: info.SemanticSHA256})
		}
		ranker, err = routing.PrepareScopedNativeRank(s.context.Profile, s.context.Generation, s.context.Behavior, candidates)
		if err != nil || ctx.Err() != nil {
			return selection
		}
	}
	now := time.Now().UnixMilli()
	var input routing.ScopedNativeRankInput
	if learner == nil {
		input = routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: s.binding.ValidUntilUnixMS, Network: s.context.Network,
			// MATCH here is a Rank-only control key. Actual occurrence, target,
			// protocol and port are independently sealed by native Select; this key
			// must never become a learning/cache identity or a match assertion.
			MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, ColdOriginalIdentity: original, OriginalGroup: originalGroup}
	}
	reader := s.context.health
	if reader == nil && s.context.Health != nil {
		reader = s.context.Health
	}
	var trial *appservice.RuntimeEnhancementTransferTrial
	var comparisonID string
	var ranked routing.ScopedNativeRankResult
	readDiagnosticStage := ""
	if learner != nil {
		stage = "scoped_target_query_declined"
		query, ok := s.targetQuery(resolution, infos, now)
		if !ok {
			return selection
		}
		w := &scopedEnhancementSelectionAdmission{session: s, selections: qualifiedSet,
			facts: appservice.RuntimeEnhancementTargetSelectionAdmissionFacts{Query: query}}
		if state := resolution.ScopedQUICInitial(); state != "" {
			w.facts.QUICInitial = state
			w.facts.QUICAddress = resolution.OriginalDestinationIP
			if w.facts.QUICAddress == "" {
				w.facts.QUICAddress = resolution.DestinationIP
			}
		}
		for _, value := range qualifiedSet {
			custody, ok := value.ObservationCustody().(*scopedEnhancementNativeChainCustody)
			if !ok || custody.session != s {
				return selection
			}
			w.facts.CandidateChains = append(w.facts.CandidateChains, appservice.RuntimeEnhancementTargetSelectionCandidate{
				CandidateIdentity: value.CandidateIdentity(), NativeChain: custody})
		}
		var prepareErr error
		var prepareReason string
		stage = "scoped_target_prepare_declined"
		ranked, ticket, prepareReason, prepareErr = learner.PrepareSelectionForSetup(ctx, w, ScopedSetupWindow)
		if prepareErr != nil || ticket == nil {
			if prepareReason == "store_capacity" {
				observedRoutes.selectionSlotDeclined.Add(1)
			}
			stage = scopedSelectionPrepareDeclineStage(prepareReason)
			return selection
		}
		health := ticket.Health()
		if readStage := ticket.HealthReadStage(); readStage != "" {
			readDiagnosticStage = "scoped_learning_read_" + readStage
		}
		trial, comparisonID = health.Trial, health.ComparisonIdentitySHA256
		if health.ChainGuard != nil {
			s.retainScopedChainGuard(resolution, health.ChainGuard, now)
		}
	} else if reader != nil {
		health, current := reader.ReadScopedEnhancementHealth(s.lease, resolution, infos, s.dns.source.DNSContextID, now)
		if current && health.ChainGuard != nil {
			s.retainScopedChainGuard(resolution, health.ChainGuard, now)
		}
		if current && (len(health.Health) != 0 || health.TransferComparison != nil || health.TransferTrialPreference != nil || health.TransferCollectionPreference != nil) {
			input.ColdOriginalIdentity = ""
			input.Health, input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = health.Health, health.ObservedAtUnixMS, health.ValidUntilUnixMS
			input.TransferComparison, input.TransferTrialPreference, input.TransferCollectionPreference = health.TransferComparison, health.TransferTrialPreference, health.TransferCollectionPreference
			trial = health.Trial
			comparisonID = health.ComparisonIdentitySHA256
			if target, err := routeResolutionTarget(resolution, now); err == nil {
				if match, err := routing.RoutePlanTargetMatchKey(target.Identity); err == nil {
					input.MatchKey = match
				}
			}
		}
	}
	if ctx.Err() != nil {
		return selection
	}
	stage = "scoped_rank_result_declined"
	if ticket == nil {
		ranked, err = ranker.Rank(input)
		// Readers without a Core ticket cannot rebuild a shorter history.
		// Keep the configured path before any speculative connection opens.
		if err == nil && ranked.Plan.ValidUntilUnixMS <= now+ScopedSetupWindow.Milliseconds() {
			stage = "scoped_target_prepare_setup_window"
			return selection
		}
	}
	if err != nil || ctx.Err() != nil || len(ranked.OrderedCandidateIdentities) == 0 {
		return selection
	}
	current, _ = s.CurrentWithContextFor(ctx, s)
	if !current || ctx.Err() != nil {
		return selection
	}
	if resolution.Network == C.UDP.String() {
		stage = "scoped_sequence_declined"
		ordered := make([]*tunnel.RouteScopedSelection, 0, tunnel.MaxRouteScopedUDPAttempts)
		for _, identity := range ranked.OrderedCandidateIdentities {
			if value := qualified[identity]; value != nil {
				ordered = append(ordered, value)
			} else {
				return selection
			}
			if len(ordered) == tunnel.MaxRouteScopedUDPAttempts {
				break
			}
		}
		selected := tunnel.PrepareRouteScopedUDPSequence(ctx, ordered)
		if selected == nil || ticket == nil || !tunnel.BindRankedRouteScopedUDPSelection(ctx, selected, ticket, string(ranked.Plan.ReasonCode)) {
			return selection
		}
		return tunnel.RouteResolutionSelection{ScopedExecution: selected, DiagnosticReason: "confirmed_scoped_native_udp_rank", DiagnosticStage: readDiagnosticStage}
	}
	stage = "scoped_sequence_declined"
	ordered := make([]*tunnel.RouteScopedSelection, 0, tunnel.MaxRouteScopedTCPAttempts)
	for _, identity := range ranked.OrderedCandidateIdentities {
		value := qualified[identity]
		if value == nil {
			return selection
		}
		ordered = append(ordered, value)
		if len(ordered) == tunnel.MaxRouteScopedTCPAttempts {
			break
		}
	}
	selected := tunnel.PrepareRouteScopedTCPSequence(ctx, ordered)
	if selected == nil || ctx.Err() != nil {
		return selection
	}
	if trial != nil {
		meta := trial.Metadata()
		fallback := ranked.OrderedCandidateIdentities[0]
		successor := fallback != meta.BaselineIdentity && fallback != meta.CandidateIdentity && ticket != nil && ticket.SuccessorTransferFallbackCurrent(ctx, trial, fallback)
		if fallback == meta.BaselineIdentity || successor {
			if target, err := routeResolutionTarget(resolution, now); err == nil {
				admission := prepareScopedEnhancementTransferTrialWithContext(ctx, s, trial, target.Identity)
				candidate := qualified[meta.CandidateIdentity]
				if admission != nil && candidate != nil {
					var bounded *tunnel.RouteScopedSelection
					if successor {
						admission.successorTicket, admission.fallbackIdentity = ticket, fallback
						bounded = tunnel.PrepareRouteScopedTCPSuccessorTrial(ctx, selected, qualified[meta.BaselineIdentity], candidate, admission)
					} else {
						bounded = tunnel.PrepareRouteScopedTCPTrial(ctx, selected, candidate, admission)
					}
					if bounded != nil {
						selected = bounded
					}
				}
			}
		}
	}
	observation := tunnel.RouteScopedTCPSelectionFacts{RankBasis: string(ranked.Plan.ReasonCode), RankSelectedCandidateIdentity: ranked.OrderedCandidateIdentities[0]}
	switch ranked.Plan.ReasonCode {
	case routing.RoutePlanReasonTargetTransfer, routing.RoutePlanReasonTransferConsistency, routing.RoutePlanReasonTransferBaselineRetained:
		observation.ComparisonIdentitySHA256 = comparisonID
	}
	if trial != nil {
		observation.TrialIdentitySHA256 = trial.Metadata().IdentitySHA256
	}
	stage = "scoped_selection_facts_declined"
	if !tunnel.BindRouteScopedTCPSelectionFacts(ctx, selected, observation) {
		return selection
	}
	stage = "scoped_ticket_bind_declined"
	if ticket != nil && !tunnel.BindRouteScopedTCPSelectionTicket(ctx, selected, ticket) {
		return selection
	}
	return tunnel.RouteResolutionSelection{ScopedExecution: selected, DiagnosticReason: "confirmed_scoped_native_rank", DiagnosticStage: readDiagnosticStage}
}

// Copy only the sole Core prepare operation's closed failure label. Success
// continues to use the ticket's original HealthReadStage; no diagnostic guard,
// cache read, retry, or authority check is performed here.
func scopedSelectionPrepareDeclineStage(reason string) string {
	switch reason {
	case "context_missing", "context_done", "learner_current", "admission_current", "key_invalid", "lease_current",
		"candidate_chain_count", "original_candidate_missing", "chain_capture", "chain_candidate_missing", "chain_candidate_duplicate",
		"rank_prepare", "target_match_key", "comparison_view_missing", "comparison_transfer_missing", "comparison_fence_missing",
		"comparison_write_current", "comparison_changed", "store_busy", "store_prune", "store_capacity", "rank",
		"post_rank_context_done", "post_rank_admission_current", "post_rank_lease_current", "rank_expired", "setup_window", "ticket_current",
		"publish_store_busy", "publish_store_prune", "publish_store_capacity":
		return "scoped_target_prepare_" + reason
	default:
		return "scoped_target_prepare_declined"
	}
}

func scopedSelectionDeclineReason(ctx context.Context, stage string) string {
	switch ctx.Err() {
	case context.Canceled:
		return "scoped_check_cancelled"
	case context.DeadlineExceeded:
		return "scoped_budget_exhausted"
	default:
		return stage
	}
}

func InstallScopedEnhancementExecution(ctx context.Context, lease *appservice.RuntimeEnhancementExecutionLease, planning ScopedEnhancementPlanningContext) error {
	s, err := PrepareScopedEnhancementExecution(ctx, lease, planning)
	if err != nil {
		return err
	}
	if !s.Current() {
		return ErrScopedEnhancementUnavailable
	}
	scopedEnhancementInstallMu.Lock()
	defer scopedEnhancementInstallMu.Unlock()
	next := &installedScopedEnhancementSet{sessions: []*ScopedEnhancementExecution{}}
	var replaced []*ScopedEnhancementExecution
	prior := installedScopedEnhancements.Load()
	if prior != nil {
		for _, old := range prior.sessions {
			if old.facts.RecordID == s.facts.RecordID {
				replaced = append(replaced, old)
				continue
			}
			if !old.retired.Load() {
				next.sessions = append(next.sessions, old)
			}
		}
	}
	if len(next.sessions) >= routing.MaxPolicyPaths {
		return ErrScopedEnhancementUnavailable
	}
	if !s.Current() {
		return ErrScopedEnhancementUnavailable
	}
	for _, old := range replaced {
		if !inheritScopedChainGuards(s, old) {
			return ErrScopedEnhancementUnavailable
		}
	}
	next.sessions = append(next.sessions, s)
	installedScopedEnhancements.Store(next)
	retireScopedEnhancementCollectionHandle(prior)
	for _, old := range replaced {
		old.retired.Store(true)
	}
	return nil
}

func ClearScopedEnhancementExecution(ownerEpoch string) {
	scopedEnhancementInstallMu.Lock()
	defer scopedEnhancementInstallMu.Unlock()
	if prior := installedScopedEnhancements.Load(); prior != nil {
		next := &installedScopedEnhancementSet{sessions: []*ScopedEnhancementExecution{}}
		for _, s := range prior.sessions {
			if s.facts.OwnerEpoch == ownerEpoch {
				s.retired.Store(true)
			} else {
				next.sessions = append(next.sessions, s)
			}
		}
		installedScopedEnhancements.Store(next)
		retireScopedEnhancementCollectionHandle(prior)
	}
}

func clearInstalledScopedEnhancements() {
	scopedEnhancementInstallMu.Lock()
	defer scopedEnhancementInstallMu.Unlock()
	if prior := installedScopedEnhancements.Swap(nil); prior != nil {
		retireScopedEnhancementCollectionHandle(prior)
		for _, s := range prior.sessions {
			s.retired.Store(true)
		}
	}
}

// Explicit original user actions retain priority. The optional scoped lane
// adds no names, shared templates, hedge, probe or global automatic flag.
// Bounded pre-business fallback uses only its retained individually-qualified
// same-occurrence/same-permit branches, never ordinary global fallback names.
// Decide which declaration owns this occurrence before any live capability
// checks. A failed Current/branch check on that owner always keeps the
// baseline. Never retry a broader scope, merge grants or infer precedence
// from installation order.
func SelectScopedEnhancementRoutePlan(resolution tunnel.RouteResolution) tunnel.RouteResolutionSelection {
	// Only a concurrent scheduled refresh can signal this handoff.
	// Read the route plan and all authority holders after the signal.
	awaitScopedTCPRenewal(resolution)
	baseline := selectInstalledRoutePlanBaseline(resolution)
	if baseline.Enforce || baseline.FixedRecordID != "" || baseline.TemporaryRecordID != "" || baseline.PersistentRecordID != "" {
		return baseline
	}
	var selected tunnel.RouteResolutionSelection
	// Native owns one bounded occurrence through selector and apply. Borrow
	// it rather than cancelling a new child before the returned selection applies.
	ctx := resolution.ScopedValidationContext()
	if ctx == nil {
		// A retained/literal receipt has no scoped occurrence to exhaust. Keep
		// its baseline diagnostic and authority fences without creating a budget.
		return baseline
	}
	if ctx.Err() != nil {
		baseline.DiagnosticReason = "scoped_budget_exhausted"
		return baseline
	}
	if temporary, declared := selectTemporaryTargetScopedRoute(ctx, resolution); declared {
		if temporary.ScopedExecution != nil {
			return temporary
		}
		return baseline
	}
	if persistent, declared := selectPersistentTargetScopedRoute(ctx, resolution); declared {
		if persistent.ScopedExecution != nil {
			return persistent
		}
		return baseline
	}
	if set := installedScopedEnhancements.Load(); set != nil {
		var owner *ScopedEnhancementExecution
		highest, conflict := 0, false
		for _, s := range set.sessions {
			if ctx.Err() != nil {
				baseline.DiagnosticReason = "scoped_budget_exhausted"
				baseline.DiagnosticStage = "scoped_declaration_check_declined"
				return baseline
			}
			if !s.scopedDeclarationMatches(resolution) {
				continue
			}
			switch level := s.binding.Scope.Specificity(); {
			case level > highest:
				owner, highest, conflict = s, level, false
			case level == highest:
				conflict = true
			}
		}
		if conflict {
			baseline.DiagnosticReason = "scoped_declaration_conflict"
			return baseline
		}
		if owner != nil {
			if ctx.Err() != nil {
				baseline.DiagnosticReason = "scoped_budget_exhausted"
				baseline.DiagnosticStage = "scoped_owner_check_declined"
				return baseline
			}
			selected = owner.SelectContext(ctx, resolution)
			if selected.ScopedExecution == nil && selected.DiagnosticReason != "" {
				baseline.DiagnosticReason = selected.DiagnosticReason
				baseline.DiagnosticStage = selected.DiagnosticStage
			}
		}
	}
	if ctx.Err() != nil {
		baseline.DiagnosticReason = "scoped_budget_exhausted"
		if baseline.DiagnosticStage == "" {
			baseline.DiagnosticStage = "scoped_owner_return_declined"
		}
		return baseline
	}
	if selected.ScopedExecution != nil {
		return selected
	}
	return baseline
}

func (s *ScopedEnhancementExecution) scopedDeclarationMatches(r tunnel.RouteResolution) bool {
	if s == nil || r.Mode != "rule" || r.MatchedAdapterDisposition != "route" || r.OriginalAdapter != s.facts.OriginalRootName {
		return false
	}
	switch s.facts.ScopeKind {
	case "group":
		return !s.retired.Load() && r.AuthoritySource == s.facts.Source
	case "rule", "target":
		// A retained rule or target still blocks broader scopes while
		// the source is stale. Only SelectContext can establish permission.
		if !r.RuleIndexKnown || r.RuleIndex != s.scopeRuleIndex || r.RuleSpace != s.facts.RuleSpace || r.RuleFingerprint != s.facts.RuleFingerprint || r.OriginalAdapter != s.facts.OriginalAdapter {
			return false
		}
		if s.facts.ScopeKind == "rule" {
			return true
		}
		// This normalization is a KEY FOR DENIAL ONLY. It cannot authorize a
		// host/DNS identity; SelectContext and every actual dial revalidate the
		// original observed provenance and deadline independently.
		target, err := routing.NormalizeTarget(routing.TargetInput{Hostname: r.Host, DestinationIP: r.DestinationIP, Port: r.DestinationPort,
			Protocol: routing.TargetProtocol(r.Network), Family: routing.TargetFamilyAny, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved, NowUnixMS: time.Now().UnixMilli()})
		if err != nil {
			return false
		}
		i := target.Identity
		return s.facts.Target == (tunnel.RouteScopedCanonicalTarget{Kind: string(i.Kind), Value: i.Value, Port: i.Port, Protocol: string(i.Protocol), Family: string(i.Family)})
	default:
		return false
	}
}

// The association's exact allocation ticket also owns its passive sampler.
func (s *ScopedEnhancementExecution) RouteScopedUDPSamplingControl(a *tunnel.RouteScopedUDPAssociation) func() bool {
	if s == nil || a == nil || a.Facts().Permit != s.facts {
		return nil
	}
	ticket, ok := a.SelectionTicket().(*appservice.RuntimeEnhancementTargetSelectionTicket)
	if !ok || !ticket.DatagramSamplingEnabled() {
		return nil
	}
	return ticket.DatagramSamplingEnabled
}
