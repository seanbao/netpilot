package tunnel

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

var errRouteScopedTCPAttemptBudget = errors.New("scoped TCP internal pre-business attempt budget exhausted")
var errRouteScopedTCPReturnedConnection = errors.New("scoped TCP adapter already returned a connection; retry forbidden")

// A socket deadline can fire before the Go timer publishes ctx.Err().
// Only an earlier, privately bounded dial can expire independently of
// the caller. Neither expiry nor a timeout grants a fallback by itself.
func (a *scopedTCPLeafAttempt) budgetExpired(ctx context.Context, err error) bool {
	if a.parent == nil || a.parent.Err() != nil || errors.Is(err, C.ErrTransferPathChanged) ||
		errors.Is(err, C.ErrScopedExecutionRevoked) || errors.Is(err, errRouteScopedTCPReturnedConnection) {
		return false
	}
	end, bounded := a.parent.Deadline()
	dial, limited := ctx.Deadline()
	now := time.Now()
	if !bounded || !limited || !dial.Before(end) || now.Before(dial) || !now.Before(end) {
		return false
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause == errRouteScopedTCPAttemptBudget
	}
	// In the gap before the callback, require the transport's timeout.
	switch routeAttemptFailureKind(err) {
	case "deadline", "timeout", "dns_timeout":
		return true
	}
	return false
}

const (
	MaxRouteScopedTCPAttempts   = 3
	RouteScopedTCPAttemptBudget = 2 * time.Second
	RouteScopedTCPOverallBudget = 6 * time.Second
	scopedTLSOpeningDelay       = 10 * time.Millisecond
)

// Implemented by the trusted composition's private holder of Core's opaque
// trial. Metadata/JSON cannot implement native authority: every trial still
// joins an unconsumed actual synchronous occurrence and qualified actor.
type RouteScopedTCPTrialPermit interface {
	Current() bool
	CandidateIdentity() string
	BaselineIdentity() string
	DialTimeoutMS() uint32
	Reserve() (func(), bool)
	Retire()
}

func routeScopedTrialCurrent(ctx context.Context, permit RouteScopedTCPTrialPermit) bool {
	if scopedBoundedSourceCheck(ctx) {
		if current, ok := permit.(interface {
			CurrentWithContextFor(context.Context, interface{ Current() bool }) bool
		}); ok {
			return current.CurrentWithContextFor(ctx, permit) && ctx.Err() == nil
		}
	}
	return permit.Current()
}

func routeScopedTrialReserve(ctx context.Context, permit RouteScopedTCPTrialPermit) (func(), bool) {
	if scopedBoundedSourceCheck(ctx) {
		if current, ok := permit.(interface {
			ReserveWithContextFor(context.Context, interface{ Reserve() (func(), bool) }) (func(), bool)
		}); ok {
			return current.ReserveWithContextFor(ctx, permit)
		}
	}
	return permit.Reserve()
}

type RouteScopedTCPSuccessorTrialPermit interface {
	RouteScopedTCPTrialPermit
	FallbackIdentity() string
}

// The measured baseline remains the original actor on the real occurrence.
// The separately bound ordinary winner handles a declined budget or failure.
func PrepareRouteScopedTCPSuccessorTrial(ctx context.Context, fallback, baseline, candidate *RouteScopedSelection, permit RouteScopedTCPSuccessorTrialPermit) *RouteScopedSelection {
	if ctx == nil || ctx.Err() != nil || fallback == nil || baseline == nil || candidate == nil || permit == nil || fallback == baseline || fallback == candidate ||
		fallback.actor == nil || baseline.actor == nil || fallback.actor.execution == nil || baseline.actor.execution == nil || fallback.consumed.Load() || fallback.trial != nil ||
		fallback.occurrence == nil || fallback.occurrence != baseline.occurrence || fallback.actor.resolution != baseline.actor.resolution ||
		!sameScopedPermit(fallback.actor.execution.permit, baseline.actor.execution.permit) || permit.FallbackIdentity() != fallback.actor.execution.candidateIdentity {
		return nil
	}
	return observeRouteScopedTCPTrial(ctx, fallback, baseline, candidate, permit)
}

func PrepareRouteScopedTCPTrial(ctx context.Context, baseline, candidate *RouteScopedSelection, permit RouteScopedTCPTrialPermit) *RouteScopedSelection {
	return observeRouteScopedTCPTrial(ctx, baseline, baseline, candidate, permit)
}
func observeRouteScopedTCPTrial(ctx context.Context, fallback, baseline, candidate *RouteScopedSelection, permit RouteScopedTCPTrialPermit) *RouteScopedSelection {
	observer := installedSelectionDiagnosticObserver.Load()
	if observer == nil || observer.observe == nil || observer.retired.Load() {
		return prepareRouteScopedTCPTrialForFallback(ctx, fallback, baseline, candidate, permit, nil)
	}
	var diagnostic routeScopedTrialDiagnostic
	prepared := prepareRouteScopedTCPTrialForFallback(ctx, fallback, baseline, candidate, permit, &diagnostic)
	observer.publishScopedTrialPrepare(fallback, candidate, diagnostic)
	return prepared
}

// The ordered cases below are the original short-circuit predicate. Recording
// a result never rechecks a permit, candidate, context or timeout getter.
func prepareRouteScopedTCPTrialForFallback(ctx context.Context, fallback, baseline, candidate *RouteScopedSelection, permit RouteScopedTCPTrialPermit, diagnostic *routeScopedTrialDiagnostic) *RouteScopedSelection {
	declined := func(stage string) *RouteScopedSelection {
		if diagnostic != nil {
			diagnostic.stage = stage
		}
		return nil
	}
	switch {
	case ctx == nil:
		return declined("trial_prepare_context_missing")
	case ctx.Err() != nil:
		return declined("trial_prepare_context_done")
	case baseline == nil:
		return declined("trial_prepare_baseline_missing")
	case candidate == nil:
		return declined("trial_prepare_candidate_missing")
	case baseline == candidate:
		return declined("trial_prepare_same_selection")
	case permit == nil:
		return declined("trial_prepare_permit_missing")
	case !routeScopedTrialCurrent(ctx, permit):
		return declined("trial_prepare_permit_not_current")
	case baseline.actor == nil:
		return declined("trial_prepare_baseline_actor_missing")
	case candidate.actor == nil:
		return declined("trial_prepare_candidate_actor_missing")
	case baseline.occurrence == nil:
		return declined("trial_prepare_occurrence_missing")
	case baseline.occurrence != candidate.occurrence:
		return declined("trial_prepare_occurrence_mismatch")
	case !baseline.occurrence.active.Load():
		return declined("trial_prepare_occurrence_inactive")
	case baseline.consumed.Load():
		return declined("trial_prepare_baseline_consumed")
	case candidate.consumed.Load():
		return declined("trial_prepare_candidate_consumed")
	case candidate.trial != nil:
		return declined("trial_prepare_candidate_has_trial")
	case baseline.actor.execution.candidateIdentity != permit.BaselineIdentity():
		return declined("trial_prepare_baseline_identity_mismatch")
	case candidate.actor.execution.candidateIdentity != permit.CandidateIdentity():
		return declined("trial_prepare_candidate_identity_mismatch")
	case !sameScopedPermit(baseline.actor.execution.permit, candidate.actor.execution.permit):
		return declined("trial_prepare_permit_mismatch")
	case baseline.actor.resolution != candidate.actor.resolution:
		return declined("trial_prepare_resolution_mismatch")
	case !routeScopedTrialCandidateCurrent(candidate.actor, ctx, candidate.occurrence.metadata, diagnostic):
		return declined("trial_prepare_candidate_not_current")
	case permit.DialTimeoutMS() < 100:
		return declined("trial_prepare_timeout_below_min")
	case permit.DialTimeoutMS() > 5000:
		return declined("trial_prepare_timeout_above_max")
	}
	remaining := make([]*RouteScopedSelection, 0, len(fallback.sequence))
	for _, next := range fallback.sequence {
		if next != candidate {
			remaining = append(remaining, next)
		}
	}
	fallback.sequence, fallback.trial = remaining, candidate
	candidate.actor.trial = permit
	if diagnostic != nil {
		diagnostic.stage, diagnostic.accepted = "trial_prepare_accepted", true
	}
	return fallback
}

// Only an active synchronous native occurrence can combine already admitted
// branches. This does not resolve names, mint permission, probe, or retry
// business data. Ordering comes from the composition's single Rank pipeline.
func PrepareRouteScopedTCPSequence(ctx context.Context, ordered []*RouteScopedSelection) *RouteScopedSelection {
	if ctx == nil || ctx.Err() != nil || len(ordered) == 0 || len(ordered) > MaxRouteScopedTCPAttempts {
		return nil
	}
	first := ordered[0]
	if first == nil || first.actor == nil || first.occurrence == nil || !first.occurrence.active.Load() || first.consumed.Load() || len(first.sequence) != 0 {
		return nil
	}
	seen := map[string]bool{}
	for _, selection := range ordered {
		if selection == nil || selection.actor == nil || selection.occurrence != first.occurrence || selection.consumed.Load() ||
			len(selection.sequence) != 0 || selection.actor.Proxy != first.actor.Proxy || selection.actor.resolution != first.actor.resolution ||
			selection.actor.execution.facts != first.actor.execution.facts ||
			!sameScopedPermit(selection.actor.execution.permit, first.actor.execution.permit) ||
			!selection.actor.allocationCurrent(ctx, first.occurrence.metadata) || seen[selection.actor.execution.candidateIdentity] {
			return nil
		}
		seen[selection.actor.execution.candidateIdentity] = true
	}
	first.sequence = append([]*RouteScopedSelection{}, ordered[1:]...)
	return first
}

func sameScopedPermit(a, b RouteScopedExecutionPermit) bool {
	if a == nil || b == nil {
		return false
	}
	left, right := reflect.ValueOf(a), reflect.ValueOf(b)
	return left.Kind() == reflect.Pointer && right.Kind() == reflect.Pointer && left.Type() == right.Type() && left.Pointer() == right.Pointer()
}

// Attach read-only Rank metadata only to an existing unconsumed actual match
// and all its already qualified actors. No JSON/name lookup or new selection
// can be made through this method; data plane facts are minted only on I/O.
func BindRouteScopedTCPSelectionFacts(ctx context.Context, selection *RouteScopedSelection, facts RouteScopedTCPSelectionFacts) bool {
	if ctx == nil || ctx.Err() != nil || selection == nil || selection.actor == nil || selection.occurrence == nil ||
		!selection.occurrence.active.Load() || selection.consumed.Load() || facts.RankBasis == "" || len(facts.RankBasis) > 128 ||
		facts.RankSelectedCandidateIdentity != selection.actor.execution.candidateIdentity || facts.ActualAttemptLane != "" || facts.SelectedCandidateIdentity != "" {
		return false
	}
	for _, identity := range []string{facts.ComparisonIdentitySHA256, facts.TrialIdentitySHA256} {
		if identity == "" {
			continue
		}
		if len(identity) != 71 || identity[:7] != "sha256:" {
			return false
		}
		for _, c := range identity[7:] {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	all := append([]*RouteScopedSelection{selection}, selection.sequence...)
	if selection.trial != nil {
		all = append(all, selection.trial)
	}
	for _, s := range all {
		if s == nil || s.actor == nil || s.occurrence != selection.occurrence || s.consumed.Load() || s.actor.selectionFacts.RankBasis != "" {
			return false
		}
	}
	for _, s := range all {
		s.actor.selectionFacts = facts
	}
	return true
}

type RouteScopedTLSHelloCandidate struct {
	Identity string
	Custody  RouteScopedObservationCustody
}

// Only the holder of the actual grant can consume the Core ticket for this
// ordered prefix. The returned closure borrows each caller's budget.
type scopedTLSRaceIssuer interface {
	ClaimRouteScopedTLSHelloRace(context.Context, RouteScopedTCPSelectionTicket, []RouteScopedTLSHelloCandidate) (time.Duration, func(context.Context) bool, string)
}

func claimScopedTLSHelloRace(ctx context.Context, primary *routeScopedProxy) (*scopedTLSRace, string) {
	switch {
	case primary == nil || primary.execution == nil || primary.network != C.TCP || primary.selectionTicket == nil || primary.observationCustody == nil:
		return nil, ""
	case primary.trialCandidate != nil || primary.trial != nil:
		return nil, "transfer_active"
	case !primary.execution.facts.Hedge:
		return nil, "disabled"
	case len(primary.fallbacks) == 0:
		return nil, "no_standby"
	case !tlsRaceLeafSupported(primary):
		return nil, "unsupported_path"
	}
	issuer, ok := primary.execution.permit.(scopedTLSRaceIssuer)
	if !ok {
		return nil, ""
	}
	actors := []*routeScopedProxy{primary}
	for _, next := range primary.fallbacks {
		if len(actors) == MaxRouteScopedTCPAttempts || next == nil || next.network != C.TCP || next.selectionTicket != primary.selectionTicket || next.observationCustody == nil ||
			next.execution.facts != primary.execution.facts || !sameScopedPermit(primary.execution.permit, next.execution.permit) ||
			next.resolution != primary.resolution || !tlsRaceLeafSupported(next) {
			break
		}
		if slices.ContainsFunc(actors, func(a *routeScopedProxy) bool {
			return a.execution.candidateIdentity == next.execution.candidateIdentity || a.branch[len(a.branch)-1] == next.branch[len(next.branch)-1]
		}) {
			break
		}
		actors = append(actors, next)
	}
	if len(actors) < 2 {
		return nil, "no_standby"
	}
	candidates := make([]RouteScopedTLSHelloCandidate, len(actors))
	for i, a := range actors {
		candidates[i] = RouteScopedTLSHelloCandidate{a.execution.candidateIdentity, a.observationCustody}
	}
	delay, current, why := issuer.ClaimRouteScopedTLSHelloRace(ctx, primary.selectionTicket, candidates)
	// Core can reserve a 10 ms offset for a cold, scoped direction comparison.
	// No other sub-50 ms value or non-scoped policy is admitted here.
	if current == nil || delay != scopedTLSOpeningDelay && delay < 50*time.Millisecond || delay > 2*time.Second {
		return nil, why
	}
	return &scopedTLSRace{actors: actors, stagger: delay, current: current}, ""
}

// Group traversal stays on its guarded native path. Only a reviewed concrete
// transport can supply a cancellable independent stream for this transaction.
func tlsRaceLeafSupported(p *routeScopedProxy) bool {
	return p.trial == nil && tlsRaceBranchSupported(p.branch)
}

// SupportsScopedTLSHelloRace is a planning hint for an already-qualified
// branch. Claim still checks the live actors, grant, order and shared ticket.
func (c *RouteScopedNativeChainCustody) SupportsScopedTLSHelloRace() bool {
	return c != nil && tlsRaceBranchSupported(c.branch)
}

func tlsRaceBranchSupported(branch []C.Proxy) bool {
	if len(branch) == 0 {
		return false
	}
	for _, hop := range branch[:len(branch)-1] {
		if !scopedSmallGroup(hop) {
			return false
		}
	}
	leaf := branch[len(branch)-1]
	const pkg = "github.com/metacubex/mihomo/adapter/outbound"
	actual := leaf.Adapter()
	reviewed, ok := actual.(interface{ SupportsScopedTLSHelloRace() bool })
	return ok && (routeNativeConcrete(actual, pkg, "Direct") || routeNativeConcrete(actual, pkg, "autoCloseProxyAdapter")) && reviewed.SupportsScopedTLSHelloRace()
}
