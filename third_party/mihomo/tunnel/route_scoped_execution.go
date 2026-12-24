package tunnel

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/transportstats"
	"github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
)

// Implemented only by the trusted composition layer retaining Core's opaque
// confirmed lease and the current native/owner/DNS session. Facts are bounded
// bindings, not a replacement for that live lease. JSON facts cannot mint a
// selection: Select additionally requires the native synchronous occurrence.
type RouteScopedExecutionPermit interface {
	Current() bool
	Facts() RouteScopedPermitFacts
}

// Optional trusted-composition facet: the diagnostic call replaces exactly
// one Current call and returns that same check, never a second validation.
type routeScopedPermitDiagnostic interface {
	CurrentWithReasonFor(RouteScopedExecutionPermit) (bool, string)
}

// Optional opaque composition facet for pre-business source reads only. The
// supplied context is the caller's existing validation budget, never renewed.
type routeScopedPermitContextCurrent interface {
	CurrentWithContextFor(context.Context, RouteScopedExecutionPermit) (bool, string)
}

// This optional observer facet returns the same context check and a detached
// Core lease branch. It is used only where the original context facet exists.
type routeScopedPermitContextTrace interface {
	CurrentWithContextTraceFor(context.Context, RouteScopedExecutionPermit) (bool, string, string)
}

type routeScopedCurrentDiagnostic struct {
	nativeRefusal                                  routeScopedDeadlineObservation
	stage, permitStage, leaseStage, ticketStage    string
	ticketContextError                             string
	ticketDeadlineKnown                            bool
	ticketDeadline, ticketObservedAt               time.Time
	collectionContextPoint, collectionContextError string
	collectionDeadlineKnown                        bool
	collectionDeadline, collectionObservedAt       time.Time
	permitCurrentKnown, permitCurrent              bool // Last original permit Current return, not whole qualification.
	// Apply tracing must not opt a generic permit into an optional diagnostic
	// facet that the original bounded guard would not have called.
	preserveImmediatePermitCurrent bool
}

// An additional root must come from the same opaque committed permit, not a
// global name lookup. Native calls this facet with its retained actual facts
// both at preparation and before allocation. Absence grants no cross-root use.
type RouteScopedCandidateRootPermit interface {
	AllowsRouteScopedCandidateRoot(RouteScopedNativeRootIdentity) bool
}

// Only a separately verified MATCH,DIRECT backup may choose a first edge
// on an additional root. Root-only permits retain the live group choice.
type routeScopedBackupMemberPermit interface {
	AllowsRouteScopedBackupMembers(RouteScopedNativeRootIdentity) bool
}

type RouteScopedTargetPermit interface{ MatchesRouteScopedTarget(RouteResolution) bool }

type RouteScopedNativeRootIdentity struct {
	Name, Kind, RuntimeIdentity, SemanticSHA256, MemberSetSHA256 string
}

type RouteScopedCanonicalTarget struct {
	Kind, Value      string
	Port             uint16
	Protocol, Family string
}

type RouteScopedPermitFacts struct {
	RecordID                                                                     string
	RecordRevision                                                               uint64
	RecordSHA256, ScopeSHA256, ConfigurationRevision, OwnerEpoch, ArtifactSHA256 string
	Source                                                                       ruleauthority.Source
	ScopeKind                                                                    string
	OriginalRootName, OriginalRootRuntimeIdentity, OriginalRootSemanticSHA256    string
	ScopeBindingOrdinal                                                          uint32
	RuleSpace, RuleFingerprint, OriginalAdapter                                  string
	WithinOriginalGroup, DirectToProxy, ProxyToDirect, Hedge                     bool
	Target                                                                       RouteScopedCanonicalTarget
	ValidUntilUnixMS                                                             int64
}

type RouteScopedExecutionRequest struct {
	RootObjectID, RootMemberObjectID string
	CandidateRootObjectID            string
	Network                          C.NetWork
	AddressFamily                    string
}

const MaxRouteScopedBranchNodes = 8

// One Native occurrence shares this hard ceiling across selection and apply.
// Child checks inherit the remaining deadline; transport lifetime is separate.
const MaxRouteScopedValidationDuration = 50 * time.Millisecond

func scopedBoundedSourceCheck(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	_, bounded := ctx.Deadline()
	return bounded
}

// One original guard owns this budget. Nested permit/ticket/source checks
// borrow its remainder; it is never attached to a dial or retained on an actor.
func scopedSourceCheckContext(parent context.Context) (context.Context, context.CancelFunc) {
	if !scopedBoundedSourceCheck(parent) {
		return parent, func() {}
	}
	return scopedValidationContext(parent)
}

// Validation is synchronous. The owner of the earlier deadline already
// cancels it. Do not allocate and register another child for each adapter
// along this path. No returned context escapes into the transport.
func scopedValidationContext(parent context.Context) (context.Context, context.CancelFunc) {
	// A TCP adapter check is downstream of the completed selection. It
	// already owns a finite, earlier-of-attempt-and-transport deadline.
	if _, assigned := parent.(routeScopedTCPGuard); assigned {
		return parent, func() {}
	}
	if until, bounded := parent.Deadline(); bounded && time.Until(until) <= MaxRouteScopedValidationDuration {
		return parent, func() {}
	}
	return context.WithTimeout(parent, MaxRouteScopedValidationDuration)
}

type RouteScopedExecution struct {
	permit                  RouteScopedExecutionPermit
	facts                   RouteScopedPermitFacts
	baseline, candidate     *RouteNativeExecutionBinding
	root                    C.Proxy
	candidateRoot           C.Proxy
	candidateRootIsGroup    bool
	candidateRootFacts      RouteScopedNativeRootIdentity
	candidateIdentity       string
	candidateSemanticSHA256 string
	direction               string
	original                bool
	request                 RouteScopedExecutionRequest
	capture                 *RouteNativeInspection
	chain, baselineChain    *RouteScopedNativeChainCustody
	retired                 atomic.Bool
}

// No exported fields, names, serialized receipts or public override flags can
// construct this process-local selection. It binds one actual flow occurrence.
type RouteScopedSelection struct {
	actor      *routeScopedProxy
	occurrence *routeNativeRuleContext
	consumed   atomic.Bool
	sequence   []*RouteScopedSelection
	trial      *RouteScopedSelection
}

// Caller-local timing copied into optional diagnostics; never a capability.
type routeScopedApplyTiming struct {
	refusal              routeScopedDeadlineObservation
	admittedAt, deadline time.Time
	guardKnown           bool
	guard                routeScopedCurrentDiagnostic // Last original actor guard, never rechecked.
}

// Deadline expiry is synchronous even if the context timer's notification is
// delayed. This checks the Native occurrence's original deadline, never a new one.
type routeScopedDeadlineObservation struct {
	point, errorCode     string
	deadlineKnown        bool
	deadline, observedAt time.Time
}

// Observe the error returned by this original predicate, without a second Err.
func observedRouteScopedContextErr(ctx context.Context, point string, observation *routeScopedDeadlineObservation) error {
	err := ctx.Err()
	if observation != nil && err != nil {
		observation.point, observation.errorCode = point, "context_error"
		if err == context.Canceled {
			observation.errorCode = "cancelled"
		}
		if err == context.DeadlineExceeded {
			observation.errorCode = "deadline_exceeded"
			deadline, known := ctx.Deadline()
			observation.deadlineKnown = known
			if known {
				observation.deadline = deadline
			}
			observation.observedAt = time.Now()
		}
	}
	return err
}

func scopedApplyAdmissionTime(ctx context.Context) (at, deadline time.Time, accepted bool) {
	return scopedApplyAdmissionTimeObserved(ctx, nil)
}

func scopedApplyAdmissionTimeObserved(ctx context.Context, observation *routeScopedDeadlineObservation) (at, deadline time.Time, accepted bool) {
	if ctx == nil || observedRouteScopedContextErr(ctx, "final_admission_context", observation) != nil {
		return time.Time{}, time.Time{}, false
	}
	deadline, known := ctx.Deadline()
	if !known {
		return time.Time{}, time.Time{}, false
	}
	at = time.Now()
	accepted = at.Before(deadline)
	if !accepted && observation != nil {
		*observation = routeScopedDeadlineObservation{point: "final_admission_clock", errorCode: "deadline_reached", deadlineKnown: true, deadline: deadline, observedAt: at}
	}
	return at, deadline, accepted
}

func (*RouteScopedExecution) MarshalJSON() ([]byte, error) { return nil, errRouteNativeBindingJSON }
func (*RouteScopedSelection) MarshalJSON() ([]byte, error) { return nil, errRouteNativeBindingJSON }

func scopedPermitCurrent(p RouteScopedExecutionPermit, facts RouteScopedPermitFacts) (ok bool) {
	return scopedPermitCurrentWithDiagnostic(p, facts, nil)
}

func scopedPermitCurrentWithDiagnostic(p RouteScopedExecutionPermit, facts RouteScopedPermitFacts, diagnostic *routeScopedCurrentDiagnostic) (ok bool) {
	return scopedPermitCurrentWithContext(nil, p, facts, diagnostic)
}

func scopedPermitCurrentWithContextForCheck(ctx context.Context, p RouteScopedExecutionPermit, facts RouteScopedPermitFacts, diagnostic *routeScopedCurrentDiagnostic) bool {
	if scopedBoundedSourceCheck(ctx) {
		return scopedPermitCurrentWithContext(ctx, p, facts, diagnostic)
	}
	return scopedPermitCurrentWithDiagnostic(p, facts, diagnostic)
}

func scopedPermitCurrentWithContext(ctx context.Context, p RouteScopedExecutionPermit, facts RouteScopedPermitFacts, diagnostic *routeScopedCurrentDiagnostic) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
			if diagnostic != nil {
				diagnostic.permitStage = "permit_panic"
			}
		}
	}()
	if p == nil || reflect.ValueOf(p).Kind() == reflect.Pointer && reflect.ValueOf(p).IsNil() {
		if diagnostic != nil {
			diagnostic.permitStage = "permit_missing"
		}
		return false
	}
	current := func() bool {
		if ctx != nil {
			if observed, ok := p.(routeScopedPermitContextCurrent); ok {
				value, reason, leaseStage := false, "", ""
				if traced, ok := p.(routeScopedPermitContextTrace); ok && diagnostic != nil && diagnostic.preserveImmediatePermitCurrent && routeNativeConcrete(p, "github.com/seanbao/netpilot/mobile/mihomo", "ScopedEnhancementExecution") {
					if collection, ok := p.(interface {
						CurrentWithContextCollectionTraceFor(context.Context, RouteScopedExecutionPermit) (bool, string, string, string, string, bool, time.Time, time.Time)
					}); ok {
						var point, errorCode string
						var known bool
						var deadline, observedAt time.Time
						value, reason, leaseStage, point, errorCode, known, deadline, observedAt = collection.CurrentWithContextCollectionTraceFor(ctx, p)
						diagnostic.collectionContextPoint = routeSelectionDiagnosticCollectionPoint(point)
						diagnostic.collectionContextError = routeSelectionDiagnosticTicketContextError(errorCode)
						diagnostic.collectionDeadlineKnown, diagnostic.collectionDeadline, diagnostic.collectionObservedAt = known, deadline, observedAt
					} else {
						value, reason, leaseStage = traced.CurrentWithContextTraceFor(ctx, p)
					}
				} else {
					value, reason = observed.CurrentWithContextFor(ctx, p)
				}
				if diagnostic != nil {
					diagnostic.leaseStage = routeSelectionDiagnosticLeaseStage(leaseStage)
					diagnostic.permitCurrentKnown, diagnostic.permitCurrent = true, value
					if !value {
						diagnostic.permitStage = routeSelectionDiagnosticPermitStage(reason)
					}
				}
				return value
			}
		}
		if diagnostic != nil && !diagnostic.preserveImmediatePermitCurrent {
			if observed, ok := p.(routeScopedPermitDiagnostic); ok {
				value, reason := observed.CurrentWithReasonFor(p)
				diagnostic.permitCurrentKnown, diagnostic.permitCurrent = true, value
				if !value {
					diagnostic.permitStage = routeSelectionDiagnosticPermitStage(reason)
				}
				return value
			}
		}
		value := p.Current()
		if diagnostic != nil {
			diagnostic.permitCurrentKnown, diagnostic.permitCurrent = true, value
		}
		if !value && diagnostic != nil {
			diagnostic.permitStage = "unspecified"
		}
		return value
	}
	if !current() {
		return false
	}
	if p.Facts() != facts {
		if diagnostic != nil {
			diagnostic.permitStage = "permit_facts_mismatch"
		}
		return false
	}
	// These exact implementations only copy the immutable facts field.
	// Their Current separately checks the live lease, holder and source.
	// Keep bracketing foreign or promoted getters, which can run callbacks.
	return routeNativeConcrete(p, "github.com/seanbao/netpilot/mobile/mihomo",
		"ScopedEnhancementExecution", "nativeTemporaryScopedPermit", "nativePersistentScopedPermit") || current()
}

func scopedFactsValid(f RouteScopedPermitFacts) bool {
	if !routeNativeText(f.RecordID, false) || f.RecordRevision == 0 || !routeNativeHash(f.RecordSHA256) || !routeNativeHash(f.ScopeSHA256) ||
		!routeNativeText(f.ConfigurationRevision, false) || !routeNativeText(f.OwnerEpoch, false) || !routeNativeHash(f.ArtifactSHA256) ||
		!routeNativeText(f.OriginalRootName, false) || !routeNativeText(f.OriginalRootRuntimeIdentity, false) || !routeNativeHash(f.OriginalRootSemanticSHA256) ||
		f.ValidUntilUnixMS <= time.Now().UnixMilli() || f.ValidUntilUnixMS > time.Now().Add(30*time.Second).UnixMilli() {
		return false
	}
	switch f.ScopeKind {
	case "group":
		return f.Target == (RouteScopedCanonicalTarget{})
	case "rule":
		return f.Target == (RouteScopedCanonicalTarget{}) && routeNativeText(f.RuleSpace, false) && routeNativeHash(f.RuleFingerprint) && f.OriginalAdapter == f.OriginalRootName
	case "target":
		return f.Target.Kind != "" && f.Target.Value != "" && f.Target.Port != 0 && (f.Target.Protocol == "tcp" || f.Target.Protocol == "udp") &&
			(f.Target.Family == "any" || f.Target.Family == "ipv4" || f.Target.Family == "ipv6") &&
			routeNativeText(f.RuleSpace, false) && routeNativeHash(f.RuleFingerprint) && f.OriginalAdapter == f.OriginalRootName
	}
	return false
}

// Actual original Selector, URLTest, Fallback or leaf roots remain the baseline.
// A different candidate root additionally needs the same opaque permit's
// retained-root facet. Overriding a first edge requires permission for the
// original group or a separately authorized MATCH,DIRECT backup. Nested
// groups retain their native choices. Automatic manual pins, LoadBalance and
// named dialers remain unsupported.
func PrepareRouteScopedExecution(ctx context.Context, permit RouteScopedExecutionPermit, capture *RouteNativeInspection, request RouteScopedExecutionRequest) (execution *RouteScopedExecution, err error) {
	return prepareRouteScopedExecution(ctx, permit, capture, request, nil)
}

// The optional output observes these original checks; nil preserves the public lane.
func prepareRouteScopedExecution(ctx context.Context, permit RouteScopedExecutionPermit, capture *RouteNativeInspection, request RouteScopedExecutionRequest, diagnostic *routeScopedCurrentDiagnostic) (execution *RouteScopedExecution, err error) {
	mark := func(stage string) {
		if diagnostic != nil {
			diagnostic.stage = stage
		}
	}
	defer func() {
		if recover() != nil {
			execution, err = nil, ErrRouteNativeBranchUnsupported
			mark("prepare_panic")
		}
	}()
	mark("prepare_network")
	if request.Network != C.TCP && request.Network != C.UDP {
		return nil, ErrRouteNativeBranchUnsupported
	}
	if request.Network == C.UDP {
		mark("prepare_udp_observer")
		if _, ok := permit.(routeScopedUDPObserver); !ok {
			return nil, ErrRouteNativeBranchUnsupported
		}
	}
	mark("prepare_capture")
	if ctx == nil || ctx.Err() != nil || capture == nil || !capture.Current() || permit == nil {
		return nil, ErrRouteAuthorityChanged
	}
	facts := permit.Facts()
	mark("prepare_permit")
	if !scopedFactsValid(facts) || !scopedPermitCurrentWithContextForCheck(ctx, permit, facts, diagnostic) || facts.Source != capture.source || !ruleauthority.IsCurrent(facts.Source) {
		return nil, C.ErrScopedExecutionRevoked
	}
	v := routeNativeBranchValidator{capture: capture}
	mark("prepare_root_index")
	i, err := v.index(request.RootObjectID)
	if err != nil {
		return nil, err
	}
	root := capture.objects[i]
	mark("prepare_root_scope")
	if facts.ScopeKind == "group" && !root.IsGroup {
		return nil, ErrRouteNativeBranchUnsupported
	}
	mark("prepare_root_identity")
	if root.IsGroup && !scopedSmallGroup(capture.retained[i]) || root.Name != facts.OriginalRootName ||
		root.RuntimeIdentity != facts.OriginalRootRuntimeIdentity || root.SemanticSHA256 != facts.OriginalRootSemanticSHA256 {
		return nil, ErrRouteNativeBranchUnsupported
	}
	mark("prepare_baseline_chain")
	basePath, baselineChain, err := scopedNativeChainPath(ctx, capture, request.RootObjectID, "")
	if err != nil {
		return nil, ErrRouteNativeBranchUnsupported
	}
	candidateRootID := request.CandidateRootObjectID
	if candidateRootID == "" {
		candidateRootID = request.RootObjectID
	}
	mark("prepare_candidate_index")
	candidateIndex, err := v.index(candidateRootID)
	if err != nil {
		return nil, err
	}
	candidateRoot := capture.objects[candidateIndex]
	candidateRootFacts := scopedRootIdentity(candidateRoot)
	mark("prepare_candidate_root")
	if candidateRootID != request.RootObjectID && !scopedCandidateRootAllowed(permit, candidateRootFacts) {
		return nil, C.ErrScopedExecutionRevoked
	}
	member := request.RootMemberObjectID
	mark("prepare_candidate_member")
	if !candidateRoot.IsGroup && member != "" {
		return nil, ErrRouteNativeBranchUnsupported
	}
	mark("prepare_candidate_override")
	if candidateRootID == request.RootObjectID && len(basePath) != 0 && member != "" && member != basePath[0] && !facts.WithinOriginalGroup {
		return nil, C.ErrScopedExecutionRevoked
	}
	backupOverride := candidateRootID != request.RootObjectID && member != ""
	if backupOverride && !scopedBackupMembersAllowed(permit, facts, candidateRootFacts) {
		return nil, C.ErrScopedExecutionRevoked
	}
	mark("prepare_candidate_chain")
	// A request for the actual default has one binding, even for a nested
	// automatic group. Reading the same choice twice could mix generations
	// inside a single decision. Automatic groups still prepare anew for each
	// occurrence and recheck their live child and generation at every fence.
	baseRequest := RouteNativeBranchRequest{RootObjectID: request.RootObjectID, MemberPath: basePath, Network: request.Network, AddressFamily: request.AddressFamily}
	baseline := &RouteNativeExecutionBinding{capture: capture, request: baseRequest, retired: &atomic.Bool{}, scopedChain: baselineChain}
	baselineChain.binding = baseline
	candidatePath, chain, candidate := basePath, baselineChain, baseline
	if candidateRootID != request.RootObjectID || member != "" && (len(basePath) == 0 || member != basePath[0]) {
		candidatePath, chain, err = scopedNativeChainPath(ctx, capture, candidateRootID, member)
		if err != nil {
			return nil, err
		}
		candidateRequest := baseRequest
		candidateRequest.RootObjectID = candidateRootID
		candidateRequest.MemberPath = candidatePath
		candidate = &RouteNativeExecutionBinding{capture: capture, request: candidateRequest, retired: &atomic.Bool{}, scopedChain: chain}
		chain.binding = candidate
	}
	candidate.rootOverrideMember = member
	mark("prepare_baseline_resolve")
	b, err := baseline.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	mark("prepare_candidate_resolve")
	c := b
	if candidate != baseline {
		c, err = candidate.Resolve(ctx)
	}
	if err != nil || len(c.dependencies) != 0 || len(b.dependencies) != 0 {
		return nil, ErrRouteNativeBranchUnsupported
	}
	// Native TFO creates a Background-backed lazy socket after DialContext has
	// returned. That path cannot retain this slice's scope fence faithfully.
	// Reject only scoped Direct TFO, never modify the ordinary native option.
	mark("prepare_direct_tfo")
	if request.Network == C.TCP && c.facts.Direction == "direct" && c.leaf.ProxyInfo().TFO {
		return nil, ErrRouteNativeBranchUnsupported
	}
	mark("prepare_direction")
	if backupOverride && (b.facts.Direction != "direct" || c.facts.Direction != "proxy") {
		return nil, C.ErrScopedExecutionRevoked
	}
	if b.facts.Direction == "direct" && c.facts.Direction == "proxy" && !facts.DirectToProxy || b.facts.Direction == "proxy" && c.facts.Direction == "direct" && !facts.ProxyToDirect {
		return nil, C.ErrScopedExecutionRevoked
	}
	memberID := candidateRootID
	if len(candidatePath) != 0 {
		memberID = candidatePath[0]
	}
	if memberID == "" {
		memberID = candidateRootID
	}
	mark("prepare_member_index")
	memberIndex, err := v.index(memberID)
	if err != nil {
		return nil, err
	}
	semantic, err := scopedCandidateSemantic(capture, root, candidateRootID, candidatePath, c.leaf, request, c.facts.Direction)
	if err != nil {
		return nil, err
	}
	execution = &RouteScopedExecution{permit: permit, facts: facts, baseline: baseline, candidate: candidate, root: b.root,
		candidateRoot: c.root, candidateRootFacts: candidateRootFacts,
		candidateRootIsGroup:    candidateRoot.IsGroup,
		candidateIdentity:       candidateRoot.RuntimeIdentity + "/" + capture.objects[memberIndex].RuntimeIdentity,
		candidateSemanticSHA256: semantic,
		direction:               c.facts.Direction, original: candidateRootID == request.RootObjectID && (len(basePath) == 0 || len(candidatePath) != 0 && candidatePath[0] == basePath[0]),
		request: request, capture: capture, chain: chain, baselineChain: baselineChain}
	mark("")
	if !execution.currentWithSourceBudget(ctx, diagnostic, scopedBoundedSourceCheck(ctx)) {
		return nil, C.ErrScopedExecutionRevoked
	}
	return execution, nil
}

// Stable descriptive identity of this exact qualified branch. Native UUIDs
// remain the execution keys; this digest only permits a later trusted reader
// to compare passive evidence with an independently admitted current branch.
// Full object semantics include configuration, ordered members, settings and
// fallback/dialer dependencies. The actual path additionally distinguishes
// which nested selection and leaf produced this candidate.
func scopedCandidateSemantic(capture *RouteNativeInspection, original RouteNativeObject, rootID string, path []string, leaf C.Proxy, request RouteScopedExecutionRequest, direction string) (string, error) {
	if capture == nil || leaf == nil || !original.Complete || !routeNativeHash(original.SemanticSHA256) ||
		(direction != "direct" && direction != "proxy") || len(path) >= MaxRouteScopedBranchNodes {
		return "", ErrRouteNativeBranchUnsupported
	}
	type objectSemantic struct {
		Kind, SemanticSHA256, ConfigurationSHA256 string
	}
	branch := make([]objectSemantic, 0, len(path)+1)
	ids := append([]string{rootID}, path...)
	v := routeNativeBranchValidator{capture: capture}
	var previous RouteNativeObject
	for index, id := range ids {
		i, err := v.index(id)
		if err != nil {
			return "", err
		}
		row := capture.objects[i]
		if !row.Complete || !routeNativeHash(row.SemanticSHA256) ||
			row.ConfigurationSHA256 != "" && !routeNativeHash(row.ConfigurationSHA256) {
			return "", ErrRouteNativeBranchUnsupported
		}
		if index != 0 {
			member := false
			for _, child := range previous.EffectiveMembers {
				member = member || child == id
			}
			if !previous.IsGroup || !member {
				return "", ErrRouteNativeBranchUnsupported
			}
		}
		if index == len(ids)-1 && (row.IsGroup || !routeNativeHash(row.ConfigurationSHA256) || capture.retained[i] != leaf) {
			return "", ErrRouteNativeBranchUnsupported
		}
		branch = append(branch, objectSemantic{row.Kind, row.evidenceSemantic(), row.ConfigurationSHA256})
		previous = row
	}
	return routeNativeDigest(struct {
		Domain, OriginalRoot, CandidateRoot string
		Branch                              []objectSemantic
		Direction, Network, AddressFamily   string
	}{"netpilot-scoped-candidate-semantic-v1", original.evidenceSemantic(), branch[0].SemanticSHA256,
		branch, direction, request.Network.String(), request.AddressFamily}), nil
}

func scopedRootIdentity(row RouteNativeObject) RouteScopedNativeRootIdentity {
	return RouteScopedNativeRootIdentity{Name: row.Name, Kind: row.Kind, RuntimeIdentity: row.RuntimeIdentity,
		SemanticSHA256: row.SemanticSHA256, MemberSetSHA256: row.MemberSetSHA256}
}

func scopedCandidateRootAllowed(permit RouteScopedExecutionPermit, root RouteScopedNativeRootIdentity) (allowed bool) {
	defer func() {
		if recover() != nil {
			allowed = false
		}
	}()
	p, ok := permit.(RouteScopedCandidateRootPermit)
	return ok && p.AllowsRouteScopedCandidateRoot(root)
}

func scopedBackupMembersAllowed(permit RouteScopedExecutionPermit, facts RouteScopedPermitFacts, root RouteScopedNativeRootIdentity) bool {
	p, ok := permit.(routeScopedBackupMemberPermit)
	return ok && facts.ScopeKind == "rule" && facts.OriginalRootName == "DIRECT" && facts.DirectToProxy &&
		!facts.WithinOriginalGroup && root.MemberSetSHA256 != "" && p.AllowsRouteScopedBackupMembers(root)
}

func scopedNativePath(c *RouteNativeInspection, root, first string) ([]string, error) {
	v := routeNativeBranchValidator{capture: c}
	path := []string{}
	seen := map[string]bool{}
	id := root
	for depth := 0; depth < MaxRouteScopedBranchNodes; depth++ {
		i, err := v.index(id)
		if err != nil || seen[id] {
			return nil, ErrRouteNativeBranchUnsupported
		}
		seen[id] = true
		row := &c.objects[i]
		if !row.Complete || row.DialerObjectID != "" || row.DialerProxy != "" {
			return nil, ErrRouteNativeBranchUnsupported
		}
		if !row.IsGroup {
			return path, nil
		}
		if row.Kind != C.Selector.String() || row.SelectionMode != "selector" {
			return nil, ErrRouteNativeBranchUnsupported
		}
		if !scopedSmallGroup(c.retained[i]) {
			return nil, ErrRouteAuthorityCapacity
		}
		next, err := v.selected(row)
		if err != nil {
			return nil, err
		}
		if depth == 0 && first != "" {
			next = first
		}
		path = append(path, next)
		id = next
	}
	return nil, ErrRouteAuthorityCapacity
}

func (e *RouteScopedExecution) current(ctx context.Context) (ok bool) {
	return e.currentWithDiagnostic(ctx, nil)
}

func (e *RouteScopedExecution) currentWithDiagnostic(ctx context.Context, diagnostic *routeScopedCurrentDiagnostic) (ok bool) {
	return e.currentWithSourceBudget(ctx, diagnostic, false)
}

func (e *RouteScopedExecution) currentWithSourceBudget(ctx context.Context, diagnostic *routeScopedCurrentDiagnostic, waitSource bool) (ok bool) {
	waitSource = waitSource && scopedBoundedSourceCheck(ctx)
	declined := func(stage string) bool {
		if diagnostic != nil {
			diagnostic.stage = stage
		}
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
			if diagnostic != nil {
				diagnostic.stage = "execution_panic"
			}
		}
	}()
	if e == nil || e.retired.Load() || ctx == nil || ctx.Err() != nil {
		return declined("execution_input")
	}
	ctx, cancel := scopedValidationContext(ctx)
	defer cancel()
	permitCurrent := func() bool {
		if waitSource {
			return scopedPermitCurrentWithContext(ctx, e.permit, e.facts, diagnostic)
		}
		return scopedPermitCurrentWithDiagnostic(e.permit, e.facts, diagnostic)
	}
	if time.Now().UnixMilli() >= e.facts.ValidUntilUnixMS || !ruleauthority.IsCurrent(e.facts.Source) {
		e.retired.Store(true)
		return declined("execution_source")
	}
	if !permitCurrent() {
		return declined("execution_permit_initial")
	}
	if e.candidateRoot != e.root {
		if !scopedCandidateRootAllowed(e.permit, e.candidateRootFacts) ||
			e.candidate.rootOverrideMember != "" && !scopedBackupMembersAllowed(e.permit, e.facts, e.candidateRootFacts) {
			return declined("execution_root")
		}
	}
	if !scopedSmallBinding(e.baseline) || e.candidate != e.baseline && !scopedSmallBinding(e.candidate) {
		// This preflight reads actual bounded structure, not lease contention or
		// a caller deadline. A previously accepted branch becoming uninspectable
		// is a structural failure and cannot revive after restoring old fields.
		e.retired.Store(true)
		e.chain.retired.Store(true)
		e.baselineChain.retired.Store(true)
		return declined("execution_small_binding")
	}
	for index, chain := range []*RouteScopedNativeChainCustody{e.baselineChain, e.chain} {
		if index == 1 && e.chain == e.baselineChain {
			break
		}
		if current, changed := chain.checkAutomaticChoices(ctx, true); !current {
			if changed {
				chain.retired.Store(true)
				e.retired.Store(true)
			}
			if index == 0 {
				return declined("execution_baseline_chain")
			}
			return declined("execution_candidate_chain")
		}
	}
	if err := e.baseline.validateBranch(ctx, validateAdmission, nil, e.baselineChain); err != nil {
		if errors.Is(err, ErrRouteAuthorityChanged) {
			e.retired.Store(true)
			e.baselineChain.retired.Store(true)
		}
		return declined("execution_baseline_resolve")
	}
	if e.candidate != e.baseline || e.chain != e.baselineChain {
		if err := e.candidate.validateBranch(ctx, validateAdmission, nil, e.chain); err != nil {
			if errors.Is(err, ErrRouteAuthorityChanged) {
				e.retired.Store(true)
				e.chain.retired.Store(true)
			}
			return declined("execution_candidate_resolve")
		}
	}
	if !permitCurrent() {
		return declined("execution_permit_final")
	}
	if e.retired.Load() || e.baselineChain.retired.Load() || e.chain.retired.Load() || time.Now().UnixMilli() >= e.facts.ValidUntilUnixMS || !ruleauthority.IsCurrent(e.facts.Source) {
		return declined("execution_final_source")
	}
	if ctx.Err() != nil {
		return declined("execution_final_context")
	}
	return true
}

// ReadObservationSource inspects retained real branches without executing or
// invoking Current()/read-token clocks/retirement. It is a bounded source-only
// status facet, not a dial permit or a substitute for the allocation guards.
func (e *RouteScopedExecution) ReadObservationSource(ctx context.Context) error {
	if e == nil || ctx == nil || ctx.Err() != nil || !scopedSmallBinding(e.baseline) || e.candidate != e.baseline && !scopedSmallBinding(e.candidate) {
		return ErrRouteAuthorityUnknown
	}
	if err := e.baseline.validate(ctx, validateObservation, nil); err != nil {
		return err
	}
	if e.candidate != e.baseline {
		if err := e.candidate.validate(ctx, validateObservation, nil); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (e *RouteScopedExecution) observationChainsCurrent(ctx context.Context) bool {
	return e.validateObservationChains(ctx) == nil
}

// Each retained chain validates its own live binding and the exact child
// generations. TCP, UDP and ticket observations join the same pair once per
// check, without caching a result or invoking allocation/refresh callbacks.
func (e *RouteScopedExecution) validateObservationChains(ctx context.Context) error {
	if e == nil || e.capture == nil || ctx == nil || ctx.Err() != nil {
		return ErrRouteAuthorityUnknown
	}
	check := func(chain *RouteScopedNativeChainCustody, binding *RouteNativeExecutionBinding) error {
		if chain == nil || binding == nil || chain.binding != binding || binding.scopedChain != chain ||
			chain.capture != e.capture || binding.capture != e.capture {
			return ErrRouteAuthorityChanged
		}
		return chain.validateNativeCurrent(ctx)
	}
	if err := check(e.chain, e.candidate); err != nil {
		return err
	}
	if e.baseline != e.candidate || e.baselineChain != e.chain {
		if err := check(e.baselineChain, e.baseline); err != nil {
			return err
		}
	}
	if e.chain.retired.Load() || e.baselineChain.retired.Load() || !ruleauthority.IsCurrent(e.capture.source) {
		return ErrRouteAuthorityChanged
	}
	return ctx.Err()
}

func scopedSmallGroup(p C.Proxy) bool {
	if !routeNativeConcrete(p, "github.com/metacubex/mihomo/adapter", "Proxy") {
		return false
	}
	actual := p.Adapter()
	if !routeNativeConcrete(actual, "github.com/metacubex/mihomo/adapter/outboundgroup", "Selector", "URLTest", "Fallback") {
		return false
	}
	bounded, ok := actual.(interface{ RouteScopedExecutionSmallInputs() bool })
	return ok && bounded.RouteScopedExecutionSmallInputs()
}

func scopedSmallBinding(b *RouteNativeExecutionBinding) bool {
	if b == nil || b.capture == nil || len(b.request.MemberPath) >= MaxRouteScopedBranchNodes {
		return false
	}
	v := routeNativeBranchValidator{capture: b.capture}
	for node := 0; node <= len(b.request.MemberPath); node++ {
		id := b.request.RootObjectID
		if node != 0 {
			id = b.request.MemberPath[node-1]
		}
		i, err := v.index(id)
		if err != nil || b.capture.objects[i].IsGroup && !scopedSmallGroup(b.capture.retained[i]) {
			return false
		}
	}
	return true
}

func (e *RouteScopedExecution) Select(r RouteResolution) (selection *RouteScopedSelection) {
	return e.SelectContext(context.Background(), r)
}

// The trusted composition selector can propagate a whole-selector deadline
// across a small precomputed candidate set, rather than multiplying this
// lane's per-validation deadline by the number of candidate branches.
func (e *RouteScopedExecution) SelectContext(ctx context.Context, r RouteResolution) (selection *RouteScopedSelection) {
	observer := installedSelectionDiagnosticObserver.Load()
	var started time.Time
	var guard routeScopedCurrentDiagnostic
	var diagnostic *routeScopedCurrentDiagnostic
	var selectErr error
	if observer != nil && observer.observe != nil && !observer.retired.Load() {
		started, diagnostic = time.Now(), &guard
	}
	stage := diagnosticScopedSelectOccurrence
	defer func() {
		if recover() != nil {
			selection = nil
			stage = diagnosticScopedSelectPanic
		}
		if diagnostic != nil {
			observer.publishScopedSelect(r, e, started, stage, selection != nil, guard, selectErr)
		}
	}()
	n := r.nativeRuleContext
	plain := r
	plain.nativeRuleContext = nil
	stage = diagnosticScopedSelectContext
	if ctx == nil || ctx.Err() != nil {
		return nil
	}
	stage = diagnosticScopedSelectOccurrence
	if n == nil || n.network != C.TCP && n.network != C.UDP {
		return nil
	}
	stage = diagnosticScopedSelectActive
	if !n.active.Load() || n.metadata == nil {
		return nil
	}
	stage = diagnosticScopedSelectMetadata
	if plain != n.resolution || !n.matchesMetadata() {
		return nil
	}
	stage = diagnosticScopedSelectResolution
	if r.Mode != Rule.String() || r.MatchedAdapterDisposition != "route" || (r.Kind != RouteResolutionConcreteRule && r.Kind != RouteResolutionProfileFallback) {
		return nil
	}
	stage = diagnosticScopedSelectLocal
	if routeCatalogDialLocalDestination(n.metadata) {
		return nil
	}
	stage = diagnosticScopedSelectRoot
	if e == nil || e.root != n.original || r.OriginalAdapter != e.facts.OriginalRootName {
		return nil
	}
	stage = diagnosticScopedSelectSource
	if r.AuthoritySource != e.facts.Source {
		return nil
	}
	// Only automatic groups can choose another branch within this
	// publication. A selector has a sealed ordered default and generation.
	// Its template is immutable apart from monotonic retirement. Each
	// occurrence gets a new actor, ticket and consumption state, and must
	// rejoin the real branches and permit before leaving this method.
	stage = diagnosticScopedSelectPrepare
	if e.chain == nil || e.baselineChain == nil || !e.chain.fixedChoices || !e.baselineChain.fixedChoices {
		occurrence, err := prepareRouteScopedExecution(ctx, e.permit, e.capture, e.request, diagnostic)
		if err != nil || occurrence == nil || occurrence.facts != e.facts {
			selectErr = err
			return nil
		}
		e = occurrence
	} else {
		if e.retired.Load() || !e.capture.Current() || e.permit.Facts() != e.facts {
			return nil
		}
		now := time.Now()
		if now.UnixMilli() >= e.facts.ValidUntilUnixMS || now.Add(30*time.Second).UnixMilli() < e.facts.ValidUntilUnixMS {
			return nil
		}
		// A fixed group/rule on the exact mobile owner only reads the
		// immutable rule index and builds a local actor below. Its allocation
		// guard checks the permit both before and after live branch inspection.
		// Target matching, wrappers and other owners may invoke callbacks.
		if (e.facts.ScopeKind == "target" || !routeNativeConcrete(e.permit, "github.com/seanbao/netpilot/mobile/mihomo", "ScopedEnhancementExecution")) &&
			!scopedPermitCurrentWithContextForCheck(ctx, e.permit, e.facts, diagnostic) {
			return nil
		}
	}
	stage = diagnosticScopedSelectRule
	if e.facts.ScopeKind != "group" {
		binding, ok := LookupRouteAuthorityBinding(r)
		if !ok || binding.BindingOrdinal != e.facts.ScopeBindingOrdinal || r.RuleSpace != e.facts.RuleSpace ||
			r.RuleFingerprint != e.facts.RuleFingerprint || r.OriginalAdapter != e.facts.OriginalAdapter {
			return nil
		}
	}
	stage = diagnosticScopedSelectTarget
	if e.facts.ScopeKind == "target" {
		permit, ok := e.permit.(RouteScopedTargetPermit)
		if !ok || !permit.MatchesRouteScopedTarget(r) {
			return nil
		}
	}
	stage = diagnosticScopedSelectNetwork
	if n.network != e.candidate.request.Network {
		return nil
	}
	stage = diagnosticScopedSelectResolve
	// Branch identity, member order, provider publication, address family
	// and protocol are checked by the actor's allocation guard below. Its
	// traversal joins every element of this exact retained branch.
	branch := e.chain.branch
	if len(branch) == 0 || branch[0] != e.candidateRoot || len(branch) > MaxRouteScopedBranchNodes {
		return nil
	}
	dialBranch, entry, transport := branch, branch[0], branch[0]
	if len(branch) > 1 {
		transport = branch[1]
		// Never dispatch a method on a retained child before the guard
		// has checked its live wrapper against the sealed adapter.
		if len(e.chain.edges) != len(branch)-1 || e.chain.edges[0].group != branch[0] {
			return nil
		}
		if !e.chain.edges[0].automatic {
			dialBranch, entry = branch[1:], transport
		}
	}
	actor := &routeScopedProxy{Proxy: e.root, execution: e, entry: entry, transport: transport, branch: append([]C.Proxy{}, dialBranch...),
		target: n.target, port: n.port, network: n.network, resolution: plain}
	stage = diagnosticScopedSelectActor
	if !n.active.Load() || !n.matchesMetadata() || !actor.allocationCurrentWithDiagnostic(ctx, n.metadata, nil, diagnostic) {
		return nil
	}
	stage = diagnosticScopedSelectQualified
	return &RouteScopedSelection{actor: actor, occurrence: n}
}

func (s *RouteScopedSelection) apply(m *C.Metadata, original C.Proxy, r RouteResolution) *routeScopedProxy {
	return s.applyWithReason(m, original, r, nil)
}

// The optional local reason records the original apply decision. It is neither
// authority nor a second validation; ordinary callers retain the nil path.
func (s *RouteScopedSelection) applyWithReason(m *C.Metadata, original C.Proxy, r RouteResolution, reason *string) *routeScopedProxy {
	return s.applyWithTiming(m, original, r, reason, nil)
}

func (s *RouteScopedSelection) applyWithTiming(m *C.Metadata, original C.Proxy, r RouteResolution, reason *string, timing *routeScopedApplyTiming) *routeScopedProxy {
	var refusal *routeScopedDeadlineObservation
	if timing != nil {
		refusal = &timing.refusal
	}
	declined := func(stage string) *routeScopedProxy {
		if reason != nil {
			*reason = stage
		}
		return nil
	}
	if s == nil || s.actor == nil || s.occurrence == nil || s.occurrence != r.nativeRuleContext || s.actor.Proxy != original ||
		m != s.occurrence.metadata || s.actor.resolution != s.occurrence.resolution {
		return declined("scoped_apply_primary_identity")
	}
	// Borrow the Native caller's exact original selector/apply context. The
	// selector's internal children may be cancelled at return; this parent stays
	// owned by the synchronous Native caller until apply finishes. No new budget.
	applyCtx := s.occurrence.validation
	if applyCtx == nil || observedRouteScopedContextErr(applyCtx, "before_actor_guards", refusal) != nil {
		return declined("context")
	}
	var diagnostic *routeScopedCurrentDiagnostic
	if timing != nil {
		timing.guardKnown = true
		diagnostic = &timing.guard
	}
	// A real Core ticket covers the complete candidate set. After checking
	// each actor, rejoin that exact ticket once, immediately before consume.
	// No result survives this occurrence or applies to socket allocation.
	var shared RouteScopedTCPSelectionTicket
	if (len(s.sequence) != 0 || s.trial != nil) && scopedBoundedSourceCheck(applyCtx) && isRouteScopedCoreTicket(s.actor.selectionTicket) {
		shared = s.actor.selectionTicket
	}
	guardActor := func(p *routeScopedProxy, lane string) bool {
		if diagnostic != nil {
			*diagnostic = routeScopedCurrentDiagnostic{preserveImmediatePermitCurrent: true}
		}
		if p.checkCurrent(applyCtx, m, reason, diagnostic, true, shared) {
			return true
		}
		if reason != nil {
			*reason = routeScopedApplyActorStage(lane, *reason)
		}
		return false
	}
	if !guardActor(s.actor, "primary") {
		return nil
	}
	for _, next := range s.sequence {
		if next == nil || next.actor == nil || next.occurrence != s.occurrence || next.actor.Proxy != original ||
			next.actor.resolution != s.actor.resolution || next.consumed.Load() {
			return declined("scoped_apply_sequence_identity")
		}
		if !guardActor(next.actor, "sequence") {
			return nil
		}
	}
	if s.trial != nil {
		if s.trial.actor == nil || s.trial.occurrence != s.occurrence || s.trial.consumed.Load() {
			return declined("scoped_apply_trial_identity")
		}
		if !guardActor(s.trial.actor, "trial") {
			return nil
		}
		if s.trial.actor.trial == nil || !routeScopedTrialCurrent(applyCtx, s.trial.actor.trial) {
			return declined("scoped_apply_trial_permit")
		}
	}
	if shared != nil && !routeScopedSelectionTicketCurrentWithContextDiagnostic(applyCtx, shared, diagnostic) {
		if diagnostic != nil {
			diagnostic.stage = "proxy_ticket"
		}
		return declined("scoped_apply_primary_ticket")
	}
	if observedRouteScopedContextErr(applyCtx, "before_consume", refusal) != nil {
		return declined("context")
	}
	if !s.consumed.CompareAndSwap(false, true) {
		return declined("scoped_apply_primary_consume")
	}
	for _, next := range s.sequence {
		if !next.consumed.CompareAndSwap(false, true) {
			return declined("scoped_apply_sequence_consume")
		}
		s.actor.fallbacks = append(s.actor.fallbacks, next.actor)
	}
	if s.trial != nil {
		if !s.trial.consumed.CompareAndSwap(false, true) {
			return declined("scoped_apply_trial_consume")
		}
		s.actor.trialCandidate = s.trial.actor
	}
	// Consume is still once-only. An expired occurrence may not publish even
	// when its timer callback has not made Err() observable yet.
	admittedAt, deadline, accepted := scopedApplyAdmissionTimeObserved(applyCtx, refusal)
	if !accepted {
		return declined("context")
	}
	if timing != nil {
		timing.admittedAt, timing.deadline = admittedAt, deadline
	}
	clearRouteSelectionMetadata(m)
	m.RouteScopedExecution = s.actor
	if reason != nil {
		*reason = "scoped_apply_applied"
	}
	return s.actor
}

type routeScopedProxy struct {
	link                   transportstats.Slot
	C.Proxy                // Actual root identity; no clone or same-name global substitution.
	execution              *RouteScopedExecution
	entry                  C.Proxy
	transport              C.Proxy   // Selected first child; automatic root remains the actual dial entry.
	branch                 []C.Proxy // Actual ordered traversal excluding the authorized root.
	target                 C.RouteTargetIdentity
	port                   uint16
	network                C.NetWork
	resolution             RouteResolution
	leafInvoked            atomic.Bool
	attemptID              atomic.Uint64
	attemptStartedAtUnixMS atomic.Int64
	fallbacks              []*routeScopedProxy
	trial                  RouteScopedTCPTrialPermit
	trialCandidate         *routeScopedProxy
	deferControlOutcomes   bool
	controlOutcomes        []*RouteScopedTCPOutcome
	selectionFacts         RouteScopedTCPSelectionFacts
	attemptLane            string
	returnedChain          []string
	candidateFacts         []RouteScopedCandidateFact
	observationCustody     RouteScopedObservationCustody
	selectionTicket        RouteScopedTCPSelectionTicket
	helloReceipt           *RouteScopedTLSHelloReceipt
	directConnect          atomic.Pointer[dialer.TCPConnectReceipt]
	proxySetup             atomic.Pointer[routeScopedProxySetupReceipt]
	background             *backgroundTLSGuard // Only on a synthetic, one-use actor.
}

type routeScopedProxySetupReceipt struct{ receipt C.ScopedProxySetupReceipt }

func (p *routeScopedProxy) ObserveScopedProxySetup(ctx context.Context, m *C.Metadata, conn net.Conn, observed C.ScopedProxySetupReceipt) {
	if ctx == nil {
		return
	}
	if a, _ := ctx.Value(scopedTLSAttemptKey{}).(*scopedTLSAttempt); a != nil && (!a.connectOnly || a.actor != p || a.metadata != m) {
		return
	}
	receipt := observed
	if !C.IsActualScopedProxySetupReceipt(receipt) || receipt == nil || p == nil || ctx == nil || ctx.Err() != nil || !receipt.Matches(conn) || !p.leafInvoked.Load() || p.network != C.TCP ||
		len(p.branch) == 0 || !p.matchesMetadata(m) || p.attemptID.Load() == 0 || !p.current(ctx, m) || receipt.RequestedAddress() != m.RemoteAddress() {
		return
	}
	leaf := p.branch[len(p.branch)-1].Type()
	if leaf != C.Socks5 && leaf != C.Http || leaf == C.Socks5 && receipt.Protocol() != "socks5_connect" || leaf == C.Http && receipt.Protocol() != "http_connect" {
		return
	}
	if receipt.Bind(p, p.attemptID.Load(), conn) {
		p.proxySetup.CompareAndSwap(nil, &routeScopedProxySetupReceipt{receipt: receipt})
	}
}

func (p *routeScopedProxy) ObserveScopedDirectConnect(ctx context.Context, m *C.Metadata, conn net.Conn, receipt *dialer.TCPConnectReceipt) {
	if ctx == nil {
		return
	}
	if a, _ := ctx.Value(scopedTLSAttemptKey{}).(*scopedTLSAttempt); a != nil && (!a.connectOnly || a.actor != p || a.metadata != m) {
		return
	}
	if p == nil || receipt == nil || !receipt.Matches(conn) || !p.leafInvoked.Load() || p.network != C.TCP ||
		len(p.branch) == 0 || p.branch[len(p.branch)-1].Type() != C.Direct || !p.matchesMetadata(m) || p.attemptID.Load() == 0 ||
		!p.current(ctx, m) || receipt.Destination().Port() != m.DstPort {
		return
	}
	if fixed := routeScopedFixedDestination(p); fixed.IsValid() && receipt.Destination().Addr().Unmap() != fixed.Unmap() {
		return
	}
	if !receipt.Destination().Addr().IsGlobalUnicast() || receipt.Destination().Addr().IsPrivate() || receipt.Destination().Addr().IsLoopback() || receipt.Destination().Addr().IsLinkLocalUnicast() {
		return
	}
	if receipt.Bind(p, p.attemptID.Load(), conn) {
		p.directConnect.CompareAndSwap(nil, receipt)
	}
}

func (*routeScopedProxy) MarshalJSON() ([]byte, error) { return nil, errRouteNativeBindingJSON }

func (p *routeScopedProxy) current(ctx context.Context, m *C.Metadata) bool {
	return p.currentWithReason(ctx, m, nil)
}

func (p *routeScopedProxy) currentWithReason(ctx context.Context, m *C.Metadata, reason *string) bool {
	return p.currentWithDiagnostic(ctx, m, reason, nil)
}

func (p *routeScopedProxy) currentWithDiagnostic(ctx context.Context, m *C.Metadata, reason *string, diagnostic *routeScopedCurrentDiagnostic) bool {
	return p.currentWithSourceBudget(ctx, m, reason, diagnostic, false)
}

func (p *routeScopedProxy) allocationCurrent(ctx context.Context, m *C.Metadata) bool {
	return p.allocationCurrentWithDiagnostic(ctx, m, nil, nil)
}

// Only an already assigned TCP actor can share this guard across the
// synchronous execution and ticket reads. It cannot mint or renew a permit.
// Never attach the guard to the adapter context, the ticket or a live flow.
type routeScopedTCPGuard struct {
	context.Context
	started time.Time
}

func (g routeScopedTCPGuard) RouteScopedTCPGuardStart() time.Time { return g.started }

func (p *routeScopedProxy) allocationCurrentWithDiagnostic(ctx context.Context, m *C.Metadata, reason *string, diagnostic *routeScopedCurrentDiagnostic) bool {
	if p != nil && p.network == C.TCP && m != nil && m.RouteScopedExecution == p && ctx != nil {
		if until, bounded := ctx.Deadline(); bounded {
			started := time.Now()
			if !started.Before(until) {
				return false
			}
			if until.Sub(started) <= C.DefaultTCPTimeout {
				// Re-read the exact live actor under the original transport
				// deadline. A stalled process cannot extend this deadline or
				// turn the authority from a previous read into a permit.
				guard := routeScopedTCPGuard{Context: ctx, started: started}
				if !p.currentWithSourceBudget(guard, m, reason, diagnostic, true) {
					return false
				}
				now := time.Now()
				return now.Before(until) && now.UnixMilli() < p.execution.facts.ValidUntilUnixMS &&
					!p.execution.retired.Load() && ruleauthority.IsCurrent(p.execution.facts.Source) && ctx.Err() == nil
			}
		}
	}
	return p.currentWithSourceBudget(ctx, m, reason, diagnostic, true)
}

func (p *routeScopedProxy) currentWithSourceBudget(ctx context.Context, m *C.Metadata, reason *string, diagnostic *routeScopedCurrentDiagnostic, waitSource bool) bool {
	return p.checkCurrent(ctx, m, reason, diagnostic, waitSource, nil)
}

func (p *routeScopedProxy) checkCurrent(ctx context.Context, m *C.Metadata, reason *string, diagnostic *routeScopedCurrentDiagnostic, waitSource bool, shared RouteScopedTCPSelectionTicket) bool {
	waitSource = waitSource && scopedBoundedSourceCheck(ctx)
	if waitSource {
		var cancel context.CancelFunc
		ctx, cancel = scopedSourceCheckContext(ctx)
		defer cancel()
	}
	declined := func(stage string) bool {
		if reason != nil {
			*reason = stage
		}
		if diagnostic != nil && diagnostic.stage == "" {
			diagnostic.stage = "proxy_" + stage
		}
		return false
	}
	if ctx == nil || ctx.Err() != nil || !p.matchesMetadata(m) {
		return declined("context_metadata")
	}
	if g := p.background; g != nil && (m.DstIP != g.ip || m.Host != "" || !g.job.BackgroundCurrent(ctx)) {
		return declined("context_metadata")
	}
	// Ordinary Current, telemetry and terminal paths retain their immediate
	// ticket-first checks. Explicitly bounded allocation guards share one context
	// through execution and ticket checks; telemetry has no wait intent.
	if !waitSource && !p.leafInvoked.Load() && !routeScopedSelectionTicketCurrent(p.selectionTicket) {
		return declined("ticket")
	}
	if !p.execution.currentWithSourceBudget(ctx, diagnostic, waitSource) {
		return declined("execution")
	}
	if shared != nil {
		if !waitSource || p.leafInvoked.Load() || p.selectionTicket != shared {
			return declined("ticket")
		}
	} else if waitSource && !p.leafInvoked.Load() && !routeScopedSelectionTicketCurrentWithContextDiagnostic(ctx, p.selectionTicket, diagnostic) {
		return declined("ticket")
	}
	if p.execution.facts.ScopeKind == "target" {
		permit, ok := p.execution.permit.(RouteScopedTargetPermit)
		if !ok || !permit.MatchesRouteScopedTarget(p.resolution) {
			return declined("target")
		}
	}
	// Read the original final context predicate once. A false result must not
	// leave an empty diagnostic stage which the observer maps to accepted.
	var refusal *routeScopedDeadlineObservation
	if diagnostic != nil && diagnostic.preserveImmediatePermitCurrent {
		refusal = &diagnostic.nativeRefusal
	}
	finalErr := observedRouteScopedContextErr(ctx, "proxy_final_context", refusal)
	if finalErr != nil && diagnostic != nil && diagnostic.preserveImmediatePermitCurrent && diagnostic.stage == "" {
		diagnostic.stage = "proxy_context_final"
	}
	return finalErr == nil
}

func (p *routeScopedProxy) matchesMetadata(m *C.Metadata) bool {
	return p != nil && p.execution != nil && m != nil && m.RouteTargetIdentity() == p.target && m.DstPort == p.port && m.NetWork == p.network &&
		m.RouteResolutionKind == string(p.resolution.Kind) && m.RouteResolutionMode == p.resolution.Mode && m.RouteOriginalAdapter == p.resolution.OriginalAdapter &&
		m.RouteRuleFingerprint == p.resolution.RuleFingerprint && m.RouteRuleSpace == p.resolution.RuleSpace && m.RouteRuleIndex == p.resolution.RuleIndex && m.RouteRuleIndexKnown == p.resolution.RuleIndexKnown &&
		m.RouteMatchedAdapter == p.resolution.MatchedAdapter && m.RouteMatchedAdapterKind == p.resolution.MatchedAdapterKind && m.RouteMatchedAdapterDisposition == p.resolution.MatchedAdapterDisposition &&
		m.RouteAuthorityEpoch == p.execution.facts.Source.NativeEpoch && m.RouteAuthorityRuleRevision == p.execution.facts.Source.RuleRevision &&
		m.RouteAuthorityProxyRevision == p.execution.facts.Source.ProxyRevision && !routeCatalogDialLocalDestination(m)
}

// Preserve the actual selected candidate root's provider Touch once per
// attempt. Leaf roots have none. This is ordinary native lazy-health behavior,
// not an enhancement active probe or a new provider expansion.
// The caller just completed its allocation guard. Recheck after any
// external Touch. A leaf has nothing to touch, and an automatic group
// performs Touch itself inside its own guarded DialContext.
func (p *routeScopedProxy) touchRootAfterAdmission(ctx context.Context, m *C.Metadata) bool {
	if !p.execution.candidateRootIsGroup || p.entry == p.execution.candidateRoot {
		return ctx.Err() == nil
	}
	ctx, cancel := scopedSourceCheckContext(ctx)
	defer cancel()
	touch, ok := p.execution.candidateRoot.Adapter().(interface{ Touch() })
	if !ok {
		return false
	}
	touch.Touch()
	return p.allocationCurrent(ctx, m)
}

type routeScopedDepthKey struct{}

// Runtime transport queries describe the selected actual branch, not the
// original root's now-skipped first edge. Name/Type/root chain stay original.
func (p *routeScopedProxy) IsL3Protocol(m *C.Metadata) bool { return p.transport.IsL3Protocol(m) }
func (p *routeScopedProxy) SupportUDP() bool                { return p.transport.SupportUDP() }
func (p *routeScopedProxy) SupportUOT() bool                { return p.transport.SupportUOT() }
func (p *routeScopedProxy) ProxyInfo() C.ProxyInfo          { return p.transport.ProxyInfo() }

func (p *routeScopedProxy) CheckAdapter(ctx context.Context, m *C.Metadata, adapter C.ProxyAdapter, network C.NetWork) (context.Context, error) {
	depth, _ := ctx.Value(routeScopedDepthKey{}).(int)
	if !p.allocationCurrent(ctx, m) || network != p.network || depth < 0 || depth >= len(p.branch) || adapter != p.branch[depth] || m.RouteScopedExecution != p {
		return ctx, C.ErrScopedExecutionRevoked
	}
	if depth == len(p.branch)-1 {
		if race, _ := ctx.Value(scopedTLSAttemptKey{}).(*scopedTLSAttempt); race != nil && !race.authorized(ctx) {
			return ctx, C.ErrScopedExecutionRevoked
		}
		p.leafInvoked.Store(true)
	}
	return context.WithValue(ctx, routeScopedDepthKey{}, depth+1), nil
}

func (p *routeScopedProxy) AutomaticGroupChild(ctx context.Context, m *C.Metadata, group C.ProxyAdapter) (C.Proxy, error) {
	depth, _ := ctx.Value(routeScopedDepthKey{}).(int)
	if !p.allocationCurrent(ctx, m) || m.RouteScopedExecution != p || depth <= 0 || depth >= len(p.branch) || p.branch[depth-1].Adapter() != group {
		return nil, C.ErrScopedExecutionRevoked
	}
	for _, edge := range p.execution.chain.edges {
		if edge.group == p.branch[depth-1] && edge.child == p.branch[depth] {
			return edge.child, nil
		}
	}
	return nil, C.ErrScopedExecutionRevoked
}

func (p *routeScopedProxy) CheckDirectDestination(ctx context.Context, m *C.Metadata, destination netip.Addr, network C.NetWork) error {
	depth, _ := ctx.Value(routeScopedDepthKey{}).(int)
	if !p.allocationCurrent(ctx, m) || m.RouteScopedExecution != p || network != p.network || depth != len(p.branch) || len(p.branch) == 0 {
		return C.ErrScopedExecutionRevoked
	}
	leaf := p.branch[len(p.branch)-1]
	if leaf.Type() != C.Direct && leaf.Type() != C.Compatible {
		return C.ErrScopedExecutionRevoked
	}
	if race, _ := ctx.Value(scopedTLSAttemptKey{}).(*scopedTLSAttempt); race != nil && !race.authorized(ctx) {
		return C.ErrScopedExecutionRevoked
	}
	destination = destination.Unmap()
	if fixed := routeScopedFixedDestination(p); fixed.IsValid() && destination != fixed {
		return C.ErrScopedExecutionRevoked
	}
	if !destination.IsValid() || !destination.IsGlobalUnicast() || destination.IsPrivate() || destination.IsLoopback() || destination.IsLinkLocalUnicast() {
		// Count only the actual address guard, after the live permit,
		// chain and fixed-destination checks. One dial may check several
		// addresses. Never turn a local DNS answer into a node failure.
		if network == C.TCP {
			if destination.IsLoopback() {
				reviews.tcpDirectLoopbackBlocked.Add(1)
			} else {
				reviews.tcpDirectOtherAddressBlocked.Add(1)
			}
		}
		return C.ErrScopedExecutionRevoked
	}
	return nil
}

func (p *routeScopedProxy) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	var attempt scopedTCPLeafAttempt
	return attempt.dial(ctx, p, m, nil)
}

// The sequence and the actor used to validate the same cloned metadata,
// permit and ticket back-to-back. A single check at the actual actor entry
// also covers the finite attempt deadline. Its result is only for deciding
// how to finish this call; it never authorizes a later operation.
type scopedTCPLeafAttempt struct {
	parent             context.Context // Whole transaction, set only for an internally timed stage.
	admitted           bool
	failedBeforeReturn bool
}

// A speculative adapter return remains in the attempt's exclusive custody.
// Only the race coordinator may promote it after joining the other worker.
func (attempt *scopedTCPLeafAttempt) dial(ctx context.Context, p *routeScopedProxy, m *C.Metadata, race *scopedTLSAttempt) (result C.Conn, resultErr error) {
	observer := installedSelectionDiagnosticObserver.Load()
	diagnosticStage := diagnosticActorInitialGuard
	adapterInvoked, adapterReturned, currentKnown, currentAfterAdapter := false, false, false, false
	var diagnosticAdapterErr error
	adapterErrorKnown := false
	var postAdapterGuard *routeScopedCurrentDiagnostic
	diagnosticEnabled := observer != nil && observer.observe != nil && !observer.retired.Load()
	if diagnosticEnabled {
		diagnosticStarted := time.Now()
		defer func() {
			if attempt.parent != nil && race == nil && !attempt.admitted {
				return // the whole sequence reports this admission refusal
			}
			observer.publishScopedDialWithGuard("scoped_attempt_return", m, p, diagnosticStarted, diagnosticStage, 1, adapterInvoked, true, adapterReturned, currentKnown, currentAfterAdapter, resultErr, diagnosticAdapterErr, adapterErrorKnown, postAdapterGuard)
		}()
	}
	if p == nil || p.network != C.TCP || admitRouteScopedDial(ctx, m, p) != nil {
		return nil, C.ErrScopedExecutionRevoked
	}
	attempt.admitted = true
	ctx = C.WithScopedExecutionGuard(ctx, p)
	if race == nil && !p.touchRootAfterAdmission(ctx, m) {
		diagnosticStage = diagnosticActorTouchGuard
		return nil, C.ErrScopedExecutionRevoked
	}
	started := time.Now()
	if !p.attemptID.CompareAndSwap(0, routeScopedTCPAttemptSequence.Add(1)) {
		diagnosticStage = diagnosticActorReplayGuard
		return nil, C.ErrScopedExecutionRevoked
	}
	p.attemptStartedAtUnixMS.Store(started.UnixMilli())
	var actualMatchAttempt *RouteObservedTCPAttempt
	if race == nil {
		actualMatchAttempt = beginRouteObservedTCPAttempt(ctx, m, p)
	} else {
		if !race.authorized(ctx) {
			return nil, C.ErrScopedExecutionRevoked
		}
		ctx = context.WithValue(ctx, scopedTLSAttemptKey{}, race)
	}
	if actualMatchAttempt != nil {
		ctx = C.WithNativeRouteAdapterObserver(ctx, actualMatchAttempt)
		defer func() { actualMatchAttempt.settle(ctx, m, result, resultErr) }()
	}
	if race != nil && !race.beginDial(ctx) {
		return nil, C.ErrScopedExecutionRevoked
	}
	adapterInvoked = true
	m.UnderlayGeneration = statistic.UnderlayGeneration()
	conn, err := p.entry.DialContext(p.meterContext(ctx), m)
	if race != nil {
		race.dialFinished = time.Now()
		race.retain(conn)
	}
	diagnosticAdapterErr, adapterErrorKnown = err, true
	adapterReturned = conn != nil
	// Replace only this original check with its existing optional diagnostic
	// facet. The observer copies its result; it never repeats Current or grants
	// permission. No observer keeps the same nil-diagnostic path.
	if diagnosticEnabled {
		postAdapterGuard = &routeScopedCurrentDiagnostic{}
	}
	currentAfterAdapter = p.allocationCurrentWithDiagnostic(ctx, m, nil, postAdapterGuard)
	currentKnown = true
	if race != nil {
		if (!currentAfterAdapter || err != nil || ctx.Err() != nil) && attempt.budgetExpired(ctx, err) {
			if preDialFailure(err) {
				return nil, err
			}
			return nil, errRouteScopedTCPAttemptBudget
		}
		if !currentAfterAdapter || !race.authorized(ctx) {
			return nil, C.ErrScopedExecutionRevoked
		}
		if err != nil {
			return nil, err
		}
	} else if !currentAfterAdapter || ctx.Err() != nil {
		diagnosticStage = diagnosticActorPostAdapterGuard
		returned := conn != nil
		if conn != nil {
			_ = conn.Close()
		}
		// This deadline belongs to the finite pre-business attempt, not the
		// application/whole caller. No returned (including late) connection may
		// be retried. Verify live authority independently before proceeding.
		if !returned && p.leafInvoked.Load() && attempt.budgetExpired(ctx, err) && p.allocationCurrent(attempt.parent, m) {
			diagnosticStage = diagnosticActorInternalBudget
			if preDialFailure(err) {
				// Continue to an eligible fallback without scoring a node timeout.
				return nil, errors.Join(errRouteScopedTCPAttemptBudget, err)
			}
			p.observeTCPOutcome(m, started, "adapter_error", errRouteScopedTCPAttemptBudget, 0, 0, false)
			return nil, errRouteScopedTCPAttemptBudget
		}
		return nil, errors.Join(C.ErrScopedExecutionRevoked, ctx.Err())
	}
	if err != nil {
		diagnosticStage = diagnosticActorAdapterError
		if conn != nil {
			diagnosticStage = diagnosticActorReturnError
			p.returnedChain = append([]string(nil), conn.Chains()...)
			closeErr := conn.Close()
			p.observeTCPOutcome(m, started, "adapter_return_error", err, 0, 0, closeErr != nil)
			return nil, errors.Join(errRouteScopedTCPReturnedConnection, err, closeErr)
		}
		attempt.failedBeforeReturn = p.leafInvoked.Load() && !errors.Is(err, C.ErrTransferPathChanged) && !errors.Is(err, C.ErrScopedExecutionRevoked) && !errors.Is(err, context.Canceled)
		if attempt.failedBeforeReturn && ctx.Err() == nil {
			p.observeTCPOutcome(m, started, "adapter_error", err, 0, 0, false)
		}
		return nil, err
	}
	if conn == nil {
		diagnosticStage = diagnosticActorNoConnection
		return nil, errors.New("scoped adapter returned no connection")
	}
	if p.entry != p.execution.candidateRoot {
		conn.AppendToChains(p.execution.candidateRoot)
	}
	p.returnedChain = append([]string(nil), conn.Chains()...)
	diagnosticStage = diagnosticActorConnection
	if race != nil {
		return conn, nil
	}
	return p.promoteTCPLeaf(m, conn, started), nil
}

func (p *routeScopedProxy) promoteTCPLeaf(m *C.Metadata, conn C.Conn, started time.Time) *routeScopedTCPConn {
	flow := newRouteScopedTCPFlow(p, m, conn, started)
	if p.leafInvoked.Load() && flow == nil && !p.deferControlOutcomes {
		p.observeTCPOutcome(m, started, "adapter_return", nil, 0, 0, false)
	}
	wrapped := &routeScopedTCPConn{Conn: conn, actor: p, metadata: m.Clone(), started: started, flow: flow}
	if flow != nil {
		wrapped.meter = p.promotedMeter(conn)
		flow.responseConn.CompareAndSwap(nil, wrapped)
	} else {
		// This socket is already committed and has no observer to retry.
		p.completeSelection()
	}
	return wrapped
}

func (p *routeScopedProxy) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	return listenRouteScopedPacketSequence(ctx, p, m)
}

func admitRouteScopedDial(ctx context.Context, m *C.Metadata, candidate C.Proxy) error {
	p, ok := candidate.(*routeScopedProxy)
	if !ok || m == nil || m.RouteScopedExecution != p || !p.allocationCurrent(ctx, m) {
		return C.ErrScopedExecutionRevoked
	}
	return nil
}

// Replaces only one original whole-final admission when its existing observer
// is enabled. Nil retains the original helper and original ordered checks.
func admitRouteScopedDialWithDiagnostic(ctx context.Context, m *C.Metadata, candidate C.Proxy, diagnostic *routeScopedCurrentDiagnostic) error {
	if diagnostic == nil {
		return admitRouteScopedDial(ctx, m, candidate)
	}
	p, ok := candidate.(*routeScopedProxy)
	if !ok || m == nil || m.RouteScopedExecution != p {
		diagnostic.stage = "actor_identity"
		return C.ErrScopedExecutionRevoked
	}
	if !p.allocationCurrentWithDiagnostic(ctx, m, nil, diagnostic) {
		return C.ErrScopedExecutionRevoked
	}
	return nil
}

// Only the two outer pre-relay guards opt in. All results are caller-local
// copies of the original check; a disabled observer takes the original path.
func admitRouteScopedPreRelay(ctx context.Context, m *C.Metadata, candidate C.Proxy, afterHandshake bool) error {
	observer := installedSelectionDiagnosticObserver.Load()
	var diagnostic routeScopedCurrentDiagnostic
	var observed *routeScopedCurrentDiagnostic
	if observer != nil && observer.observe != nil && !observer.retired.Load() {
		observed = &diagnostic
	}
	p, ok := candidate.(*routeScopedProxy)
	var err error
	if !ok || m == nil || m.RouteScopedExecution != p {
		diagnostic.stage, err = "actor_identity", C.ErrScopedExecutionRevoked
	} else if !p.allocationCurrentWithDiagnostic(ctx, m, nil, observed) {
		err = C.ErrScopedExecutionRevoked
	}
	if observed != nil {
		observer.publishScopedPreRelay(m, p, afterHandshake, diagnostic, err)
	}
	return err
}

// Scoped attempts never enter the legacy target learner or global-name lane.
// A sequence is sealed in the synchronous original match and contains only
// independently qualified same-permit actors. All fallback is pre-business:
// a returned connection (including early-handshake connections) ends selection.
func dialRouteScopedTCP(ctx context.Context, p C.Proxy, m *C.Metadata, startAt int) (result C.Conn, resultMetadata *C.Metadata, resultProxy C.Proxy, resultErr error) {
	observer := installedSelectionDiagnosticObserver.Load()
	diagnosticStage := diagnosticWholeInitialAdmission
	var diagnosticAttempts uint32
	var diagnosticActor *routeScopedProxy
	var finalGuard *routeScopedCurrentDiagnostic
	var finalGuardCurrent bool
	if observer != nil && observer.observe != nil && !observer.retired.Load() {
		diagnosticStarted := time.Now()
		defer func() {
			if diagnosticActor == nil {
				diagnosticActor, _ = resultProxy.(*routeScopedProxy)
			}
			observer.publishScopedDialWithGuard("scoped_whole_dial_return", resultMetadata, diagnosticActor, diagnosticStarted, diagnosticStage, diagnosticAttempts, false, false, result != nil, finalGuard != nil, finalGuardCurrent, resultErr, nil, false, finalGuard)
		}()
	}
	if err := admitRouteScopedDial(ctx, m, p); err != nil {
		return nil, m, p, err
	}
	primary := p.(*routeScopedProxy)
	diagnosticActor = primary
	actors := append([]*routeScopedProxy{primary}, primary.fallbacks...)
	if len(actors) > MaxRouteScopedTCPAttempts || startAt < 0 || startAt >= len(actors) || startAt != 0 && primary.trialCandidate != nil {
		diagnosticStage = diagnosticWholeSequenceCapacity
		return nil, m, p, C.ErrScopedExecutionRevoked
	}
	whole, cancel := context.WithTimeout(ctx, RouteScopedTCPOverallBudget)
	defer cancel()
	var trialDiagnostic routeScopedTrialDiagnostic
	var trialDiagnosticResult *routeScopedTrialDiagnostic
	if observer != nil && observer.observe != nil && !observer.retired.Load() {
		trialDiagnosticResult = &trialDiagnostic
	}
	trialCandidate, trialRelease, activateTrial := prepareRouteScopedTCPTrialDial(whole, m, primary, trialDiagnosticResult)
	if activateTrial {
		actors = append([]*routeScopedProxy{trialCandidate}, actors...)
		if len(actors) > MaxRouteScopedTCPAttempts {
			actors = actors[:MaxRouteScopedTCPAttempts]
		}
	}
	if trialDiagnosticResult != nil {
		observer.publishScopedTrial("scoped_trial_dial_gate_return", m, primary, primary.trialCandidate, trialDiagnostic)
	}
	defer func() {
		if trialRelease != nil {
			trialRelease()
		}
	}()
	actors = actors[startAt:]
	deferred := false
	if observer, ok := primary.execution.permit.(routeScopedTCPFlowObserver); ok {
		deferred = observer.RetainRouteScopedTCPPrebusinessOutcomes()
	}
	for _, actor := range actors {
		actor.deferControlOutcomes = deferred
	}
	handedOff := false
	defer func() {
		if deferred && !handedOff {
			for _, actor := range actors {
				actor.flushControlOutcomes()
			}
		}
	}()
	var failures []error
	trialFailed := false
	for _, actor := range actors {
		diagnosticActor = actor
		attempt := m.Clone()
		var fixedErr error
		attempt, fixedErr = routeScopedFixedDialMetadata(actor, attempt)
		if fixedErr != nil {
			diagnosticStage = diagnosticWholeFixedMetadata
			return nil, m, actor, fixedErr
		}
		attempt.RouteScopedExecution = actor
		budget := RouteScopedTCPAttemptBudget
		isTrial := trialRelease != nil && actor == primary.trialCandidate
		actor.attemptLane = "ordered_prebusiness_fallback"
		if actor == primary {
			actor.attemptLane = "rank_selected"
		}
		if isTrial {
			actor.attemptLane = "trial_candidate"
		} else if trialFailed && actor == primary && actor.execution.candidateIdentity == trialCandidate.trial.BaselineIdentity() {
			actor.attemptLane = "trial_restore_baseline"
		}
		if isTrial {
			budget = time.Duration(actor.trial.DialTimeoutMS()) * time.Millisecond
		}
		attemptCtx, stop := context.WithTimeoutCause(whole, budget, errRouteScopedTCPAttemptBudget)
		leaf := scopedTCPLeafAttempt{parent: whole}
		conn, err := leaf.dial(attemptCtx, actor, attempt, nil)
		if !leaf.admitted {
			stop()
			diagnosticStage = diagnosticWholeAttemptAdmission
			return nil, m, p, err
		}
		diagnosticAttempts++
		// The stage timer can also fire after the actor has validated an
		// ordinary adapter error. Observe one result at this boundary and
		// never reinterpret a returned socket or an admission refusal.
		attemptErr := attemptCtx.Err()
		expired := errors.Is(err, errRouteScopedTCPAttemptBudget) || (attemptErr != nil && leaf.failedBeforeReturn && leaf.budgetExpired(attemptCtx, err))
		if expired && conn == nil && whole.Err() == nil && ctx.Err() == nil && actor.allocationCurrent(whole, attempt) {
			stop()
			if isTrial {
				trialFailed = true
				actor.trial.Retire()
				trialRelease()
				trialRelease = nil
			}
			failures = append(failures, err)
			continue
		}
		if expired || attemptErr != nil || whole.Err() != nil || ctx.Err() != nil || errors.Is(err, C.ErrTransferPathChanged) || errors.Is(err, errRouteScopedTCPReturnedConnection) {
			diagnosticStage = diagnosticWholeAttemptTerminal
			stop()
			if conn != nil {
				_ = conn.Close()
			}
			// Preserve the caller-visible error chain, including cancellation
			// from stop(). The earlier snapshot only decides whether to retry.
			return nil, attempt, actor, errors.Join(err, attemptCtx.Err(), whole.Err(), ctx.Err())
		}
		if err == nil && conn != nil {
			if observer != nil && observer.observe != nil && !observer.retired.Load() {
				finalGuard = &routeScopedCurrentDiagnostic{}
			}
			guardErr := admitRouteScopedDialWithDiagnostic(whole, attempt, actor, finalGuard)
			finalGuardCurrent = guardErr == nil
			if guardErr != nil {
				diagnosticStage = diagnosticWholeFinalAdmission
				stop()
				_ = conn.Close()
				return nil, attempt, actor, guardErr
			}
			stop()
			if isTrial {
				wrapped, ok := conn.(*routeScopedTCPConn)
				if !ok {
					diagnosticStage = diagnosticWholeTrialWrapper
					_ = conn.Close()
					return nil, attempt, actor, C.ErrScopedExecutionRevoked
				}
				wrapped.releaseTrial, trialRelease = trialRelease, nil
			}
			if deferred {
				if wrapped, ok := conn.(*routeScopedTCPConn); ok {
					wrapped.deferredControls = actors
					handedOff = true
				}
			}
			diagnosticStage = diagnosticWholeConnection
			return conn, attempt, actor, nil
		}
		stop()
		if conn != nil {
			diagnosticStage = diagnosticWholeReturnedError
			_ = conn.Close()
			return nil, attempt, actor, err
		}
		if err == nil {
			err = errors.New("scoped adapter returned no connection")
		}
		if isTrial {
			trialFailed = true
			actor.trial.Retire()
			trialRelease()
			trialRelease = nil
		}
		failures = append(failures, err)
	}
	diagnosticStage = diagnosticWholeAttemptsExhausted
	return nil, m, p, errors.Join(failures...)
}

// This is the original ordered trial gate, including release on a failed
// post-reservation guard. No diagnostic asks Current or Reserve a second time.
func prepareRouteScopedTCPTrialDial(ctx context.Context, metadata *C.Metadata, primary *routeScopedProxy, diagnostic *routeScopedTrialDiagnostic) (*routeScopedProxy, func(), bool) {
	ctx, cancel := scopedSourceCheckContext(ctx)
	defer cancel()
	declined := func(stage string) (*routeScopedProxy, func(), bool) {
		if diagnostic != nil {
			diagnostic.stage = stage
		}
		return nil, nil, false
	}
	candidate := primary.trialCandidate
	if candidate == nil {
		return declined("trial_gate_candidate_absent")
	}
	if candidate.trial == nil {
		return declined("trial_gate_permit_absent")
	}
	if !routeScopedTrialCurrent(ctx, candidate.trial) {
		return declined("trial_gate_permit_not_current")
	}
	if !routeScopedTrialCandidateCurrent(candidate, ctx, metadata, diagnostic) {
		return declined("trial_gate_candidate_not_current")
	}
	release, ok := routeScopedTrialReserve(ctx, candidate.trial)
	if !ok {
		return declined("trial_gate_reserve_declined")
	}
	if !routeScopedTrialCurrent(ctx, candidate.trial) {
		release()
		return declined("trial_gate_post_reserve_permit_not_current")
	}
	if !routeScopedTrialCandidateCurrent(candidate, ctx, metadata, diagnostic) {
		release()
		return declined("trial_gate_post_reserve_candidate_not_current")
	}
	if diagnostic != nil {
		diagnostic.stage, diagnostic.accepted = "trial_gate_candidate_activated", true
	}
	return candidate, release, true
}
