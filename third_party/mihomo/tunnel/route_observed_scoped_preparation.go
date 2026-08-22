package tunnel

import (
	"context"
	"slices"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// Pure private actor-custody proof. Display names and the public Original flag
// cannot substitute for the identical retained baseline branch and positive
// native generations. This never calls a Core-backed permit or selects again.
func observedScopedOriginalActorSource(m *RouteObservedTargetMatch, actor *routeScopedProxy) bool {
	if m == nil || actor == nil || actor.execution == nil || actor.Proxy != m.root || actor.resolution != m.resolution {
		return false
	}
	e := actor.execution
	if !e.original || e.root != m.root || e.candidateRoot != m.root || e.capture == nil || e.capture.source != m.resolution.AuthoritySource ||
		e.chain == nil || e.baselineChain == nil || !e.chain.NativeCurrent() || !e.baselineChain.NativeCurrent() ||
		!slices.Equal(e.chain.branch, e.baselineChain.branch) || !slices.Equal(e.chain.edges, e.baselineChain.edges) || len(e.chain.branch) == 0 || e.chain.branch[0] != m.root {
		return false
	}
	for _, edge := range e.chain.edges {
		if edge.original != edge.child || edge.generation == 0 || edge.objectIdentity == "" || edge.childIdentity == "" {
			return false
		}
	}
	branch := e.baselineChain.branch
	if len(branch) > 1 && m.root.Type() == C.Selector {
		branch = branch[1:]
	}
	return len(branch) != 0 && actor.entry == branch[0] && slices.Equal(actor.branch, branch)
}

// Preparation only. The original private Metadata/rule/root/UID/subrule are
// retained by this actual ordinary match; no synthetic metadata is resolved.
// No dial selection can be consumed outside a future real synchronous match.
func (m *RouteObservedTargetMatch) PrepareScopedExecution(ctx context.Context, permit RouteScopedExecutionPermit, capture *RouteNativeInspection, request RouteScopedExecutionRequest) (*RouteScopedExecution, error) {
	if m == nil || ctx == nil || ctx.Err() != nil || !m.NativeCurrent() || permit == nil || capture == nil || capture.source != m.resolution.AuthoritySource {
		return nil, ErrRouteAuthorityChanged
	}
	actual := m.SettledTCPAttempt()
	if actual == nil || !actual.NativeCurrent() || !actual.NativeChainCurrent() {
		return nil, ErrRouteAuthorityUnknown
	}
	facts := permit.Facts()
	if facts.ScopeKind != "group" && (facts.ScopeBindingOrdinal != m.binding.BindingOrdinal || facts.RuleSpace != m.resolution.RuleSpace || facts.RuleFingerprint != m.resolution.RuleFingerprint || facts.OriginalAdapter != m.resolution.OriginalAdapter) {
		return nil, ErrRouteNativeBranchUnsupported
	}
	if facts.ScopeKind == "target" {
		target, ok := permit.(RouteScopedTargetPermit)
		if !ok || !target.MatchesRouteScopedTarget(m.resolution) {
			return nil, ErrRouteNativeBranchUnsupported
		}
	}
	v := routeNativeBranchValidator{capture: capture}
	index, err := v.index(request.RootObjectID)
	if err != nil || capture.retained[index] != m.root {
		return nil, ErrRouteNativeBranchUnsupported
	}
	e, err := PrepareRouteScopedExecution(ctx, permit, capture, request)
	if err != nil {
		return nil, err
	}
	original, current := actual.NativeChainMetadata(), e.baselineChain.Metadata()
	if !slices.Equal(original.AdapterChain, current.AdapterChain) || !slices.Equal(original.Generations, current.Generations) || !actual.NativeCurrent() || !actual.NativeChainCurrent() || ctx.Err() != nil {
		return nil, ErrRouteAuthorityChanged
	}
	return e, nil
}

// A pure native-only preparation read suitable beneath Core's mutex. Core
// separately validates its original opaque grant/slot. This never calls the
// permit, refreshes a native choice, touches a provider or mutates a clock.
func (e *RouteScopedExecution) NativeCurrent() bool {
	return e != nil && e.capture != nil && !e.retired.Load() && time.Now().UnixMilli() < e.facts.ValidUntilUnixMS &&
		e.chain != nil && e.baselineChain != nil && e.chain.NativeCurrent() && e.baselineChain.NativeCurrent()
}

// Metadata of the exact retained prepared branch, never a display-name lookup.
func (e *RouteScopedExecution) NativeChainMetadata() RouteScopedNativeChainMetadata {
	if e == nil || e.chain == nil {
		return RouteScopedNativeChainMetadata{}
	}
	return e.chain.Metadata()
}
