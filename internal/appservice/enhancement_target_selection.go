package appservice

import (
	"context"
	"math"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// CandidateIdentity describes an actually qualified branch; NativeChain is
// its independently retained native custody, including genuine zero-edge
// DIRECT/leaf actors. Neither field alone creates execution authority.
type RuntimeEnhancementTargetSelectionCandidate struct {
	CandidateIdentity string
	NativeChain       RuntimeEnhancementTargetNativeChainCustody
}

type RuntimeEnhancementTargetSelectionAdmissionFacts struct {
	Query           RuntimeEnhancementTargetQuery
	CandidateChains []RuntimeEnhancementTargetSelectionCandidate
}

// An admitted native catalog indexes actual rule outputs by ordinal. A grant
// on a group may cover both explicit rules and the final MATCH using it.
func (c *runtimeCatalogAccepted) matchedProfileFallback(q RuntimeEnhancementTargetQuery) bool {
	r := c.matchedRouteOccurrence(q)
	return r != nil && r.ResolutionKind == routing.RuleResolutionProfileFallback
}

func (c *runtimeCatalogAccepted) matchedRouteOccurrence(q RuntimeEnhancementTargetQuery) *RuntimeCatalogNativeRule {
	if c == nil || uint64(q.BindingOrdinal) >= uint64(len(c.NativeRules)) {
		return nil
	}
	r := &c.NativeRules[q.BindingOrdinal]
	if r.Disabled || r.Disposition != routing.RouteCatalogRoute || r.BindingOrdinal != q.BindingOrdinal || r.RuleFingerprint != q.RuleFingerprint ||
		r.RuleSpace != q.RuleSpace || r.OriginalAdapter != q.OriginalAdapter {
		return nil
	}
	return r
}

// The trusted Native owner retains the exact synchronous occurrence and full
// qualified actor set. No JSON/UI command can implement this private join.
type RuntimeEnhancementTargetSelectionAdmissionWitness interface {
	NativeCurrent() bool
	Lease() *RuntimeEnhancementExecutionLease
	Facts() RuntimeEnhancementTargetSelectionAdmissionFacts
}

// A returned normal native actor joins the ORIGINAL preallocation ticket and
// the ORIGINAL Core established-flow admission. Rank intent/DTO fields,
// diagnostic jobs, temporary permits and transfer trial candidates cannot
// substitute for this custody.
type RuntimeEnhancementTargetSelectionAdoptionWitness interface {
	NativeCurrent() bool
	Ticket() *RuntimeEnhancementTargetSelectionTicket
	Flow() *RuntimeEnhancementTargetFlow
}

type RuntimeEnhancementTargetSelectionTicket struct {
	private *runtimeScopedSelectionTicket
}

type runtimeScopedSelectionTicket struct {
	shortOffer      *runtimeShortExplorationOffer
	raceLearning    scopedTLSRaceLearning
	raceCandidates  atomic.Uint32 // Length of the immutable ranked prefix claimed by Native, zero until claimed.
	speedView       *speedPriorView
	speedKeys       []speedPriorKey
	learner         *runtimeEnhancementTargetLearner
	store           *runtimeScopedSelectionStore
	admission       RuntimeEnhancementTargetSelectionAdmissionWitness
	lease           *RuntimeEnhancementExecutionLease
	key             runtimeEnhancementLearningKey
	facts           RuntimeEnhancementTargetSelectionAdmissionFacts
	captures        map[string]runtimeScopedNativeChainCapture
	ranked          routing.ScopedNativeRankResult
	health          RuntimeEnhancementTargetHealth
	healthReadStage string // Detached observation of the original Read, not authority.
	issued          int64
	until           int64
	consumed        atomic.Bool
	retired         atomic.Bool
	comparisonFence *runtimeScopedComparisonWriteFence
	comparisonEpoch uint64
}

type runtimeScopedSelectionPrior struct {
	ticket   *runtimeScopedSelectionTicket
	adoption RuntimeEnhancementTargetSelectionAdoptionWitness
	flow     *RuntimeEnhancementTargetFlow
	plan     routing.RoutePlan
	actual   string
	attempt  string
	issued   int64
	until    int64
	capture  runtimeScopedNativeChainCapture
	retired  atomic.Bool
}

type runtimeScopedSelectionStore struct {
	mu      sync.Mutex
	tickets map[*RuntimeEnhancementTargetSelectionTicket]bool
	priors  map[runtimeEnhancementLearningKey]*runtimeScopedSelectionPrior
	clock   int64
}

func (p *runtimeEnhancementTargetLearner) selectionStore() *runtimeScopedSelectionStore {
	if existing := p.cache.selection.Load(); existing != nil {
		return existing
	}
	fresh := &runtimeScopedSelectionStore{tickets: map[*RuntimeEnhancementTargetSelectionTicket]bool{}, priors: map[runtimeEnhancementLearningKey]*runtimeScopedSelectionPrior{}}
	if p.cache.selection.CompareAndSwap(nil, fresh) {
		return fresh
	}
	return p.cache.selection.Load()
}

func selectionAdmissionCurrent(w RuntimeEnhancementTargetSelectionAdmissionWitness) (current bool) {
	return selectionAdmissionCurrentWithContext(context.Background(), w)
}

func selectionAdmissionCurrentWithContext(ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness) (current bool) {
	return selectionAdmissionCurrentWithContextObservation(ctx, w, nil)
}

func selectionAdmissionCurrentWithContextObservation(ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness, observation *runtimeTicketContextObservation) (current bool) {
	defer func() {
		if recover() != nil {
			current = false
		}
	}()
	return w != nil && reflect.ValueOf(w).Kind() == reflect.Pointer && !reflect.ValueOf(w).IsNil() && scopedNativeCurrentWithContextObservation(ctx, w, observation)
}

func selectionAdoptionCurrent(w RuntimeEnhancementTargetSelectionAdoptionWitness) (current bool) {
	defer func() {
		if recover() != nil {
			current = false
		}
	}()
	return w != nil && reflect.ValueOf(w).Kind() == reflect.Pointer && !reflect.ValueOf(w).IsNil() && w.NativeCurrent()
}

func cloneSelectionAdmission(f RuntimeEnhancementTargetSelectionAdmissionFacts) RuntimeEnhancementTargetSelectionAdmissionFacts {
	f.Query.Candidates = slices.Clone(f.Query.Candidates)
	f.CandidateChains = slices.Clone(f.CandidateChains)
	return f
}

func cloneSelectionPlan(p routing.RoutePlan) routing.RoutePlan {
	p.OrderedCandidates = slices.Clone(p.OrderedCandidates)
	if p.Secondary != nil {
		secondary := *p.Secondary
		p.Secondary = &secondary
	}
	return p
}

func cloneSelectionHealth(h RuntimeEnhancementTargetHealth) RuntimeEnhancementTargetHealth {
	h.Health = slices.Clone(h.Health)
	if h.TransferComparison != nil {
		v := *h.TransferComparison
		h.TransferComparison = &v
	}
	if h.TransferTrialPreference != nil {
		v := *h.TransferTrialPreference
		h.TransferTrialPreference = &v
	}
	if h.TransferCollectionPreference != nil {
		v := *h.TransferCollectionPreference
		h.TransferCollectionPreference = &v
	}
	return h
}

func selectionViewCurrentAt(view *runtimeEnhancementTargetLearningView, key runtimeEnhancementLearningKey, issued, now int64) bool {
	return (view == nil || now >= view.observedAt) && selectionViewAllowsIssued(view, key, issued)
}

func selectionViewAllowsIssued(view *runtimeEnhancementTargetLearningView, key runtimeEnhancementLearningKey, issued int64) bool {
	return view == nil || issued > view.discardThrough && !runtimeEnhancementTargetCleared(view, key, issued)
}

func (s *runtimeScopedSelectionStore) prune(now int64) bool {
	if now < s.clock {
		for ticket := range s.tickets {
			ticket.private.retired.Store(true)
		}
		for _, prior := range s.priors {
			prior.retired.Store(true)
		}
		clear(s.tickets)
		clear(s.priors)
		return false
	}
	s.clock = now
	for ticket := range s.tickets {
		if ticket.private.retired.Load() || now >= ticket.private.until || ticket.private.consumed.Load() {
			delete(s.tickets, ticket)
		}
	}
	for key, prior := range s.priors {
		if prior.retired.Load() || now >= prior.until {
			prior.retired.Store(true)
			delete(s.priors, key)
		}
	}
	return true
}

func (RuntimeEnhancementTargetSelectionTicket) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTargetSelectionTicket) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}

// Current is a bounded pure preallocation fence; it prepares no source,
// performs no socket operation and renews no original ticket deadline.
func (t *RuntimeEnhancementTargetSelectionTicket) Current() bool {
	return t.currentWithContext(context.Background())
}

// Context is borrowed only for this original check, never retained by a ticket.
// Core's ceiling and the caller's earlier deadline cover all subchecks together.
func (t *RuntimeEnhancementTargetSelectionTicket) CurrentWithContext(parent context.Context) bool {
	ctx, cancel := scopedSelectionCheckContext(parent)
	defer cancel()
	return t.currentWithContext(ctx)
}

// CurrentWithContextAndReason copies only the first branch of this same
// original check. It creates no ticket, renewal or deadline-cause proof.
func (t *RuntimeEnhancementTargetSelectionTicket) CurrentWithContextAndReason(parent context.Context) (bool, string) {
	ctx, cancel := scopedSelectionCheckContext(parent)
	defer cancel()
	reason := ""
	current := t.currentWithContextReason(ctx, &reason)
	return current, reason
}

// Only the exact Native ticket observer may request this detached branch.
// Preserve the original contextual facet's parent check and wrapper override.
func (t *RuntimeEnhancementTargetSelectionTicket) CurrentWithContextAndReasonFor(ctx context.Context, original interface{ Current() bool }) (bool, string) {
	if ctx == nil || ctx.Err() != nil {
		return false, "ticket_original_parent_context"
	}
	if original != t {
		return original.Current(), ""
	}
	return t.CurrentWithContextAndReason(ctx)
}

func (t *RuntimeEnhancementTargetSelectionTicket) CurrentWithContextFor(ctx context.Context, original interface{ Current() bool }) bool {
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	if original != t {
		return original.Current()
	}
	return t.CurrentWithContext(ctx)
}

func scopedSelectionCheckContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent != nil {
		if _, bounded := parent.Deadline(); bounded {
			return context.WithTimeout(RuntimeEnhancementExecutionSourceWaitContext(parent), runtimeEnhancementExecutionCheckBudget)
		}
	}
	return parent, func() {}
}

func (t *RuntimeEnhancementTargetSelectionTicket) currentWithContext(ctx context.Context) bool {
	return t.currentWithContextReason(ctx, nil)
}

func (t *RuntimeEnhancementTargetSelectionTicket) currentWithContextReason(ctx context.Context, reason *string) bool {
	return t.currentWithContextReasonAndObservation(ctx, reason, nil)
}

// This local copy describes only an error from an existing original Err call.
// Its independent timestamp is not a Core authority clock or an expiry lease.
type runtimeTicketContextObservation struct {
	errorCode            string
	deadlineKnown        bool
	deadline, observedAt time.Time
}

func observedRuntimeTicketContextErr(ctx context.Context, observation *runtimeTicketContextObservation) error {
	err := ctx.Err() // The original predicate, evaluated exactly once.
	if observation != nil && err != nil {
		observation.errorCode = "context_error"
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

// Apply-only Native tracing selects this method only for the exact Core type.
// Preserve the original CurrentWithContextFor parent check and child context.
func (t *RuntimeEnhancementTargetSelectionTicket) CurrentWithContextObservationFor(parent context.Context, original interface{ Current() bool }) (bool, string, string, bool, time.Time, time.Time) {
	var observation runtimeTicketContextObservation
	if parent == nil || observedRuntimeTicketContextErr(parent, &observation) != nil {
		return false, "ticket_original_parent_context", observation.errorCode, observation.deadlineKnown, observation.deadline, observation.observedAt
	}
	if original != t {
		return original.Current(), "", "", false, time.Time{}, time.Time{}
	}
	ctx, cancel := scopedSelectionCheckContext(parent)
	defer cancel()
	reason := ""
	current := t.currentWithContextReasonAndObservation(ctx, &reason, &observation)
	return current, reason, observation.errorCode, observation.deadlineKnown, observation.deadline, observation.observedAt
}

func (t *RuntimeEnhancementTargetSelectionTicket) currentWithContextReasonAndObservation(ctx context.Context, reason *string, observation *runtimeTicketContextObservation) bool {
	declined := func(stage string) bool {
		if reason != nil {
			*reason = stage
		}
		return false
	}
	if ctx == nil || observedRuntimeTicketContextErr(ctx, observation) != nil {
		return declined("ticket_context_input")
	}
	if t == nil || t.private == nil || t.private.retired.Load() {
		return declined("ticket_missing_or_retired")
	}
	p := t.private
	if !p.speedPriorCurrent() {
		return declined("ticket_speed_prior_current")
	}
	if p.health.TransferComparison != nil && (p.comparisonFence == nil || p.comparisonEpoch == math.MaxUint64 || p.comparisonEpoch != p.comparisonFence.epoch.Load()) {
		return declined("ticket_comparison_fence")
	}
	if (p.health.TransferComparison != nil || p.health.TransferTrialPreference != nil || p.health.TransferCollectionPreference != nil || p.health.Trial != nil) &&
		!scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target) {
		return declined("ticket_transfer_control")
	}
	// Pair an immutable view with a subsequent clock sample. A forward
	// publication after that sample is not evidence that the clock rolled
	// back, and must not permanently retire the original valid ticket.
	view := p.learner.cache.view.Load()
	now := p.learner.clock().UnixMilli()
	if p.shortOffer != nil {
		if view == nil || !scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target) {
			return declined("ticket_short_exploration_current")
		}
		entry := view.entries[p.key]
		if !entry.nativeAuthenticated || entry.shortOffer != p.shortOffer || entry.transfer != nil && now < entry.transfer.Decision.ValidUntilUnixMS {
			return declined("ticket_short_exploration_current")
		}
	}
	if !selectionComparisonCurrentWithContext(ctx, p, now) {
		return declined("ticket_comparison_current")
	}
	if now < p.issued || now >= p.until || !selectionViewCurrentAt(view, p.key, p.issued, now) {
		p.retired.Store(true)
		return declined("ticket_initial_window_or_view")
	}
	if !selectionAdmissionCurrentWithContextObservation(ctx, p.admission, observation) {
		return declined("ticket_admission_current")
	}
	if !selectionAdmissionMatches(p.admission.Facts(), p.facts) {
		return declined("ticket_admission_facts")
	}
	if !p.lease.CurrentWithContext(ctx) {
		return declined("ticket_lease_current")
	}
	for _, capture := range p.captures {
		if !scopedNativeChainCaptureCurrentWithContextObservation(ctx, capture, observation) {
			return declined("ticket_capture_current")
		}
	}
	view = p.learner.cache.view.Load()
	after := p.learner.clock().UnixMilli()
	current := observedRuntimeTicketContextErr(ctx, observation) == nil && after >= now && after < p.until && !p.retired.Load() &&
		selectionViewCurrentAt(view, p.key, p.issued, after) &&
		selectionComparisonCurrentWithContext(ctx, p, after) &&
		// A clear/discard published during the final clock/custody checks
		// still withdraws the original ticket; no later timestamp is needed
		// to validate these monotonic revocation fences.
		selectionViewAllowsIssued(p.learner.cache.view.Load(), p.key, p.issued) && p.speedPriorCurrent()
	if !current && reason != nil {
		*reason = "ticket_after_context_view_or_comparison"
	}
	if _, bounded := ctx.Deadline(); bounded {
		// The native-only contextual facets above may have awaited a source
		// lock. Recheck the original ticket clock after that wait, never renew it.
		final := p.learner.clock().UnixMilli()
		// The original bounded branch samples final even when current is false.
		if !current {
			return false
		}
		if observedRuntimeTicketContextErr(ctx, observation) != nil {
			return declined("ticket_final_context")
		}
		if final < after || final >= p.until {
			return declined("ticket_final_clock_window")
		}
		return true
	}
	return current
}

func selectionComparisonCurrent(p *runtimeScopedSelectionTicket, now int64) bool {
	return selectionComparisonCurrentWithContext(context.Background(), p, now)
}

func selectionComparisonCurrentWithContext(ctx context.Context, p *runtimeScopedSelectionTicket, now int64) bool {
	if p.health.TransferComparison == nil {
		return true
	}
	if p.comparisonFence == nil || p.comparisonEpoch == math.MaxUint64 || p.comparisonEpoch != p.comparisonFence.epoch.Load() {
		return false
	}
	view := p.learner.cache.view.Load()
	if view == nil {
		return false
	}
	e := view.entries[p.key]
	comparison := scopedEntryComparison(e, p.key, now)
	if p.key.Target.Protocol == routing.TargetUDP {
		return e.nativeAuthenticated && scopedComparisonWriteCurrent(e) && scopedTransferNativeChainCustodyCurrentWithContext(ctx, e) && reflect.DeepEqual(comparison, p.health.TransferComparison)
	}
	return e.transfer != nil && e.nativeAuthenticated && e.transferAuthenticated && e.transfer.IdentityChangedBy == nil &&
		!scopedTransferChainWithdrawn(e) && scopedTransferNativeChainCustodyCurrentWithContext(ctx, e) && scopedComparisonWriteCurrent(e) &&
		reflect.DeepEqual(comparison, p.health.TransferComparison)
}

// SuccessorTransferFallbackCurrent joins the measured baseline and challenger
// to this occurrence's independently ranked fallback. It neither issues a
// trial nor changes where an ordinary connection would go without credit.
func (t *RuntimeEnhancementTargetSelectionTicket) SuccessorTransferFallbackCurrent(ctx context.Context, trial *RuntimeEnhancementTransferTrial, fallback string) bool {
	if t == nil || t.private == nil || trial == nil || trial.private == nil || ctx == nil || ctx.Err() != nil {
		return false
	}
	p := t.private
	if p.health.Trial != trial || len(p.ranked.OrderedCandidateIdentities) < 3 || p.ranked.OrderedCandidateIdentities[0] != fallback || p.key != trial.private.key || p.learner.cache != trial.private.cache || p.retired.Load() {
		return false
	}
	m := trial.Metadata()
	if fallback == m.BaselineIdentity || fallback == m.CandidateIdentity || !slices.Contains(p.ranked.OrderedCandidateIdentities, m.BaselineIdentity) || !slices.Contains(p.ranked.OrderedCandidateIdentities, m.CandidateIdentity) {
		return false
	}
	view := p.learner.cache.view.Load()
	if view == nil {
		return false
	}
	e := view.entries[p.key]
	if e.trial != trial || !e.nativeAuthenticated || !e.transferAuthenticated || !scopedTransferTrialUnstopped(e.transfer) || e.transfer.ExplorationSchemaVersion != 2 || !slices.ContainsFunc(e.transfer.CompletedRounds, func(r runtimeScopedTransferCompletedRound) bool {
		return !r.ExpiredIncomplete && r.Decision.CohortInvalidatedBy == nil
	}) || !scopedComparisonWriteCurrent(e) ||
		len(e.candidates) != len(e.paths) || !sameEnhancementLearningCandidates(p.facts.Query.Candidates, e.candidates) {
		return false
	}
	now := p.learner.clock().UnixMilli()
	// BindRouteScopedTCPSelectionTicket installs and validates this same ticket
	// on the ordinary and trial actors. Native rechecks it at allocation before
	// each leaf call, including the original source and every captured chain.
	if now < p.issued || now >= p.until || !selectionViewCurrentAt(view, p.key, p.issued, now) || now < m.IssuedAtUnixMS || now >= min(m.ValidUntilUnixMS, e.transfer.ExplorationUntilUnixMS) {
		return false
	}
	projected := runtimeEnhancementTargetRankHealth(routing.PathHealthSnapshot{ContextID: p.learner.network.OpaqueID}, e.snapshot, p.key.Target, now)
	status := func(id string) routing.PathHealth {
		for i, c := range e.candidates {
			if c.Identity == id {
				for _, row := range projected.Paths {
					if row.Path == e.paths[i] {
						return row
					}
				}
				break
			}
		}
		return routing.PathHealth{}
	}
	return routing.TransferSuccessorAvailabilityAllows(status(fallback), status(m.BaselineIdentity), status(m.CandidateIdentity), p.learner.collection.private.planning.Behavior.MinimumHealthBPS, now)
}

// Health is a detached view of precisely the snapshot used by PrepareSelection.
// Its opaque trial/chain references retain their original independent guards.
func (t *RuntimeEnhancementTargetSelectionTicket) Health() RuntimeEnhancementTargetHealth {
	if t == nil || t.private == nil {
		return RuntimeEnhancementTargetHealth{}
	}
	return cloneSelectionHealth(t.private.health)
}

// HealthReadStage copies only the original cache-read decision recorded by
// PrepareSelection. It does not validate, refresh, read, or grant anything.
func (t *RuntimeEnhancementTargetSelectionTicket) HealthReadStage() string {
	if t == nil || t.private == nil {
		return ""
	}
	return t.private.healthReadStage
}

// PrepareSelection is the sole canonical Rank decision for this admission and
// issues a private ticket; it does not remember a selected path until a real
// returned actor is authenticated by AdoptSelection.
func (l *RuntimeEnhancementTargetLearner) PrepareSelection(ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket, error) {
	return l.prepareSelection(ctx, w, nil)
}

// PrepareSelectionWithReason copies a closed, non-sensitive decision label
// from the original PrepareSelection operation into this caller's return. It
// executes that operation once, performs no diagnostic revalidation, and
// grants no authority. The returned ticket retains all original live guards.
func (l *RuntimeEnhancementTargetLearner) PrepareSelectionWithReason(ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket, string, error) {
	reason := ""
	ranked, ticket, err := l.prepareSelection(ctx, w, &reason)
	return ranked, ticket, reason, err
}

func (l *RuntimeEnhancementTargetLearner) prepareSelection(ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness, reason *string) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket, error) {
	setReason := func(value string) {
		if reason != nil {
			*reason = value
		}
	}
	if ctx == nil {
		setReason("context_missing")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if ctx.Err() != nil {
		setReason("context_done")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	// An ordinary caller retains the original two explicit Err observations.
	// Only a genuinely bounded call lends its context to internal source checks.
	checkCtx := context.Background()
	var cancel context.CancelFunc = func() {}
	if _, bounded := ctx.Deadline(); bounded {
		checkCtx, cancel = scopedSelectionCheckContext(ctx)
		ctx = checkCtx
	}
	defer cancel()
	if !l.currentWithContext(checkCtx) {
		setReason("learner_current")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if !selectionAdmissionCurrentWithContext(checkCtx, w) {
		setReason("admission_current")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	p, lease, facts := l.private, w.Lease(), cloneSelectionAdmission(w.Facts())
	now := p.clock().UnixMilli()
	key, valid := p.key(lease, facts.Query, now)
	if !valid {
		setReason("key_invalid")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if !lease.CurrentWithContext(checkCtx) {
		setReason("lease_current")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if len(facts.CandidateChains) != len(facts.Query.Candidates) {
		setReason("candidate_chain_count")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if facts.Query.OriginalCandidateIdentity == "" {
		setReason("original_candidate_missing")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	captures := make(map[string]runtimeScopedNativeChainCapture, len(facts.CandidateChains))
	for _, candidate := range facts.CandidateChains {
		capture, ok := scopedNativeChainCaptureWithContext(checkCtx, candidate.NativeChain)
		found := false
		for _, row := range facts.Query.Candidates {
			found = found || row.Identity == candidate.CandidateIdentity
		}
		if !ok {
			setReason("chain_capture")
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		if !found {
			setReason("chain_candidate_missing")
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		if captures[candidate.CandidateIdentity].custody != nil {
			setReason("chain_candidate_duplicate")
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		captures[candidate.CandidateIdentity] = capture
	}
	behavior := p.collection.private.planning.Behavior
	prepareRank := routing.PrepareScopedNativeRank
	var raceLearning scopedTLSRaceLearning
	if key.Target.Protocol == "tcp" && lease.private.binding.allowsTLSHelloRace(behavior) {
		prepareRank = routing.PrepareScopedNativeTLSHelloRank
		raceLearning = p.tlsRaceLearning(key)
	}
	ranker, err := prepareRank(p.profile, p.generation, behavior, facts.Query.Candidates)
	if err != nil {
		setReason("rank_prepare")
		return routing.ScopedNativeRankResult{}, nil, err
	}
	match, err := routing.RoutePlanTargetMatchKey(facts.Query.Target.Identity)
	if err != nil {
		setReason("target_match_key")
		return routing.ScopedNativeRankResult{}, nil, err
	}
	healthReadStage := ""
	health, hot := l.readWithContextReason(checkCtx, lease, facts.Query, now, &healthReadStage)
	// A concurrent flow can settle between admission and the health read.
	// The read authenticated its observation against a later Core clock.
	// Rank that evidence at or after its timestamp, keeping the original
	// admission time for ticket revocation and the original expiry fences.
	issued := now
	if hot {
		now = max(now, health.ObservedAtUnixMS)
	}
	var comparisonFence *runtimeScopedComparisonWriteFence
	var comparisonEpoch uint64
	if health.TransferComparison != nil {
		view := p.cache.view.Load()
		if view == nil {
			setReason("comparison_view_missing")
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		entry := view.entries[key]
		// Join the exact read comparison to the same immutable authenticated
		// entry; a newer/failed write cannot lend its epoch to an older result.
		if entry.transfer == nil && entry.udpTransfer == nil {
			setReason("comparison_transfer_missing")
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		if entry.comparisonFence == nil {
			setReason("comparison_fence_missing")
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		if !scopedComparisonWriteCurrent(entry) {
			setReason("comparison_write_current")
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		comparison := scopedEntryComparison(entry, key, now)
		if !reflect.DeepEqual(comparison, health.TransferComparison) {
			setReason("comparison_changed")
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		comparisonFence, comparisonEpoch = entry.comparisonFence, entry.comparisonEpoch
	}
	input := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: lease.private.binding.ValidUntilUnixMS, Network: p.network, MatchKey: match,
		RequireIPv4: key.Target.Family == routing.TargetFamilyIPv4, RequireIPv6: key.Target.Family == routing.TargetFamilyIPv6}
	if allow := lease.private.binding.Permissions.ProxyToDirect; allow != nil && *allow && health.Trial == nil &&
		(raceLearning.trial == nil || now >= raceLearning.trial.Metadata().ValidUntilUnixMS) &&
		p.collection.private.catalog.matchedProfileFallback(facts.Query) &&
		scopedTransferControlEnabled(p.collection.private.store, key.Scope.ProfileID, key.Target) {
		input.ProfileFallbackProtocol = key.Target.Protocol
	}
	if original := captures[facts.Query.OriginalCandidateIdentity].metadata.Generations; len(original) > 0 {
		for _, candidate := range facts.Query.Candidates {
			chain := captures[candidate.Identity].metadata.Generations
			if len(chain) > 0 && chain[0].ObjectIdentity == original[0].ObjectIdentity {
				input.OriginalGroup = append(input.OriginalGroup, candidate.Identity)
			}
		}
	}
	if facts.Query.Target.DNSValidUntilUnixMS != 0 {
		input.ValidUntilUnixMS = min(input.ValidUntilUnixMS, facts.Query.Target.DNSValidUntilUnixMS)
	}
	if hot && (len(health.Health) > 0 || health.TransferComparison != nil || health.TransferTrialPreference != nil || health.TransferCollectionPreference != nil) {
		input.Health, input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = health.Health, health.ObservedAtUnixMS, health.ValidUntilUnixMS
		input.TransferComparison, input.TransferTrialPreference, input.TransferCollectionPreference = health.TransferComparison, health.TransferTrialPreference, health.TransferCollectionPreference
	} else {
		input.ColdOriginalIdentity = facts.Query.OriginalCandidateIdentity
	}
	store := p.selectionStore()
	if !store.mu.TryLock() {
		setReason("store_busy")
		return routing.ScopedNativeRankResult{}, nil, context.DeadlineExceeded
	}
	// Pruning orders all requests against one shared clock. Sample it under
	// the lock; this request's rank timestamp may predate another publisher.
	if !store.prune(p.clock().UnixMilli()) {
		store.mu.Unlock()
		setReason("store_prune")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if len(store.tickets) >= maxRuntimeEnhancementTargetPairs {
		store.mu.Unlock()
		setReason("store_capacity")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	prior := store.priors[key]
	store.mu.Unlock()
	if prior != nil && input.ColdOriginalIdentity == "" && input.TransferComparison == nil && input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil &&
		selectionPriorCurrent(prior, p, lease, key, facts.Query.Candidates, captures, now) {
		plan := cloneSelectionPlan(prior.plan)
		input.PreviousRoutePlan = &plan
	}
	var speed speedPriorMatch
	if health.Trial == nil && input.TransferTrialPreference == nil && (input.TransferComparison == nil && input.TransferCollectionPreference == nil || raceLearning.priors != nil) {
		speed = p.lookupSpeedPriors(lease, key, facts.Query, captures, now)
		input.SpeedPriors = speed.pairs
	}
	var short *runtimeShortExplorationOffer
	if hot && key.Target.Protocol == routing.TargetTCP && input.ColdOriginalIdentity == "" && input.TransferComparison == nil && input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil && len(input.SpeedPriors) == 0 {
		short = p.claimShortExploration(checkCtx, lease, key, facts.Query, input.OriginalGroup, health, now)
		if short != nil {
			input.ShortExplorationIdentity = short.candidate
		}
	}
	ranked, err := ranker.Rank(input)
	if err != nil {
		setReason("rank")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if ctx.Err() != nil {
		setReason("post_rank_context_done")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if !selectionAdmissionCurrentWithContext(checkCtx, w) {
		setReason("post_rank_admission_current")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if !lease.CurrentWithContext(checkCtx) {
		setReason("post_rank_lease_current")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if ranked.Plan.ReasonCode != routing.RoutePlanReasonShortExploration {
		short = nil
	}
	until := min(ranked.Plan.ValidUntilUnixMS, input.ValidUntilUnixMS)
	if short != nil {
		until = min(until, short.until)
	}
	if hot && health.ValidUntilUnixMS > 0 {
		until = min(until, health.ValidUntilUnixMS)
	}
	if until <= now {
		setReason("rank_expired")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	ranked.Plan.ValidUntilUnixMS = until
	var speedView *speedPriorView
	var speedKeys []speedPriorKey
	for _, index := range ranked.SpeedPriorPairs {
		speedView = speed.view
		speedKeys = append(speedKeys, speed.keys[index][:]...)
	}
	sealed := ranked
	sealed.Plan = cloneSelectionPlan(ranked.Plan)
	sealed.OrderedCandidateIdentities = slices.Clone(ranked.OrderedCandidateIdentities)
	sealed.SpeedPriorPairs = nil
	ticket := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{shortOffer: short, learner: p, store: store, admission: w, lease: lease, key: key,
		facts: facts, captures: captures, ranked: sealed, raceLearning: raceLearning, speedKeys: speedKeys, speedView: speedView,
		health: cloneSelectionHealth(health), healthReadStage: healthReadStage, issued: issued, until: until, comparisonFence: comparisonFence, comparisonEpoch: comparisonEpoch}}
	if !ticket.CurrentWithContext(checkCtx) {
		setReason("ticket_current")
		return routing.ScopedNativeRankResult{}, nil, context.DeadlineExceeded
	}
	if !store.mu.TryLock() {
		setReason("publish_store_busy")
		return routing.ScopedNativeRankResult{}, nil, context.DeadlineExceeded
	}
	defer store.mu.Unlock()
	if !store.prune(p.clock().UnixMilli()) {
		setReason("publish_store_prune")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if len(store.tickets) >= maxRuntimeEnhancementTargetPairs {
		setReason("publish_store_capacity")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	store.tickets[ticket] = true
	setReason("accepted")
	return ranked, ticket, nil
}

// ClaimTLSHelloRace consumes one private capability on the original ticket.
// Its closure can only revalidate this transaction. Nothing serializable
// (including the Rank plan or a copied chain description) can open a socket.
func (t *RuntimeEnhancementTargetSelectionTicket) ClaimTLSHelloRace(ctx context.Context, candidates []RuntimeEnhancementTargetSelectionCandidate) (time.Duration, func(context.Context) bool) {
	if t == nil || t.private == nil || ctx == nil {
		return 0, nil
	}
	p := t.private
	order := p.ranked.OrderedCandidateIdentities
	if p.key.Target.Protocol != "tcp" || !p.lease.private.binding.allowsTLSHelloRace(p.learner.collection.private.planning.Behavior) ||
		p.ranked.Plan.Secondary == nil || len(candidates) < 2 || len(candidates) > 3 || len(candidates) > len(order) ||
		!speedBranches(p.facts.Query, p.lease.private.binding.Permissions) {
		return 0, nil
	}
	for i, c := range candidates {
		if c.CandidateIdentity != order[i] || !sameScopedNativeChainCustody(p.captures[order[i]].custody, c.NativeChain) {
			return 0, nil
		}
		for _, earlier := range candidates[:i] {
			if sameScopedNativeChainCustody(earlier.NativeChain, c.NativeChain) {
				return 0, nil
			}
		}
	}
	// This only withholds the extra racing sockets. The ordered standby and
	// its original permission remain available if the primary actually fails.
	now := p.learner.clock().UnixMilli()
	if p.health.ObservedAtUnixMS <= now && now < p.health.ValidUntilUnixMS &&
		p.ranked.InitialTLSRaceHasShortExchangeLead(p.health.Health) {
		return 0, nil
	}
	current := func(ctx context.Context) bool {
		if !t.CurrentWithContext(ctx) || p.consumed.Load() {
			return false
		}
		now := p.learner.clock().UnixMilli()
		return now >= p.issued && now < p.until && !p.ranked.StrongL1(now) &&
			p.health.Trial == nil && p.health.TransferTrialPreference == nil &&
			(p.raceLearning.trial == nil || now >= p.raceLearning.trial.Metadata().ValidUntilUnixMS) &&
			p.learner.tlsRaceLearning(p.key) == p.raceLearning &&
			scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target)
	}
	if !current(ctx) || !p.raceCandidates.CompareAndSwap(0, uint32(len(candidates))) {
		return 0, nil
	}
	return time.Duration(p.ranked.Plan.HedgeDelayMS) * time.Millisecond, current
}

// AdoptSelection stores only bounded private normal-selection history, never
// business evidence, a new authority, a source renewal or a persisted prior.
func (l *RuntimeEnhancementTargetLearner) AdoptSelection(ctx context.Context, w RuntimeEnhancementTargetSelectionAdoptionWitness) (bool, error) {
	if ctx == nil || ctx.Err() != nil || !l.Current() || !selectionAdoptionCurrent(w) {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	ticket, flow := w.Ticket(), w.Flow()
	if ticket == nil || ticket.private == nil || flow == nil || flow.private == nil {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	t, f, p := ticket.private, flow.private, l.private
	view := p.cache.view.Load()
	facts := f.facts
	if t.shortOffer != nil || t.learner.cache != p.cache || f.learner.cache != p.cache || f.key != t.key || f.lease != t.lease || !ticket.Current() || !flow.Current() ||
		!sameScopedSelectionQuery(t.facts.Query, facts.Query) || facts.Selection == nil || !validScopedSelection(*facts.Selection) || facts.Trial != nil ||
		facts.Kind != "transport_opened" || facts.Selection.RankBasis != string(t.ranked.Plan.ReasonCode) ||
		facts.Selection.ActualAttemptLane != "rank_selected" && facts.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" ||
		facts.Selection.SelectedCandidateIdentity != t.ranked.OrderedCandidateIdentities[0] || facts.StartedAtUnixMS < t.issued || facts.ObservedAtUnixMS < t.issued ||
		t.health.TransferComparison != nil || t.health.TransferTrialPreference != nil || t.health.TransferCollectionPreference != nil ||
		facts.Selection.TrialIdentitySHA256 != "" || facts.Selection.ComparisonIdentitySHA256 != "" {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	index := slices.Index(t.ranked.OrderedCandidateIdentities, facts.CandidateIdentity)
	capture, ok := t.captures[facts.CandidateIdentity]
	if index < 0 || !ok || !sameScopedNativeChainCustodyOrNil(facts.NativeChain, capture.custody) || !slices.Equal(facts.AdapterChain, capture.metadata.AdapterChain) ||
		!scopedNativeChainCaptureCurrent(capture) {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	if facts.Selection.ActualAttemptLane == "rank_selected" && index != 0 || facts.Selection.ActualAttemptLane == "ordered_prebusiness_fallback" && index == 0 {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	plan := cloneSelectionPlan(t.ranked.Plan)
	actualPath, ok := scopedTransferCandidatePath(p, facts.Query, facts.CandidateIdentity)
	if !ok {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	// This is the authenticated actual adoption, not another Rank decision.
	// The canonical cold control key becomes its sealed exact business target.
	plan.MatchKey, _ = routing.RoutePlanTargetMatchKey(facts.Query.Target.Identity)
	plan.Primary = actualPath
	if index > 0 {
		copy(plan.OrderedCandidates[1:index+1], plan.OrderedCandidates[:index])
		plan.OrderedCandidates[0] = actualPath
	}
	if plan.Secondary != nil {
		if len(plan.OrderedCandidates) > 1 {
			secondary := plan.OrderedCandidates[1]
			plan.Secondary = &secondary
		} else {
			plan.Secondary = nil
		}
	}
	prior := &runtimeScopedSelectionPrior{ticket: t, adoption: w, flow: flow, plan: plan, actual: facts.CandidateIdentity, attempt: facts.AttemptID,
		issued: t.issued, until: t.until, capture: capture}
	store := t.store
	if !store.mu.TryLock() {
		return false, context.DeadlineExceeded
	}
	defer store.mu.Unlock()
	now := p.clock().UnixMilli()
	if !store.prune(now) || !store.tickets[ticket] || t.consumed.Load() || !selectionViewCurrentAt(view, t.key, t.issued, now) ||
		!selectionViewAllowsIssued(p.cache.view.Load(), t.key, t.issued) {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	if old := store.priors[t.key]; old != nil && old.until > now && old.actual == prior.actual &&
		selectionPriorCurrent(old, p, t.lease, t.key, t.facts.Query.Candidates, t.captures, now) {
		// Repeated actual use may strengthen health but cannot slide the original
		// selection window forward. Its first adoption remains the provenance.
		prior = old
	}
	if len(store.priors) >= maxRuntimeEnhancementTargetPairs && store.priors[t.key] == nil {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	if !selectionAdoptionCurrent(w) || !ticket.Current() || ctx.Err() != nil {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	t.consumed.Store(true)
	delete(store.tickets, ticket)
	store.priors[t.key] = prior
	view = p.cache.view.Load()
	finalNow := p.clock().UnixMilli()
	if finalNow < now || finalNow >= t.until || !selectionViewCurrentAt(view, t.key, t.issued, finalNow) ||
		!selectionAdoptionCurrent(w) || !ticket.Current() || ctx.Err() != nil || !selectionViewAllowsIssued(p.cache.view.Load(), t.key, t.issued) {
		prior.retired.Store(true)
		delete(store.priors, t.key)
		return false, ErrRuntimeEnhancementTargetLearning
	}
	if len(t.speedKeys) > 0 {
		p.core.usedSpeedPriors(t.speedView, t.speedKeys, finalNow)
	}
	return true, nil
}

func (t *runtimeScopedSelectionTicket) speedPriorCurrent() bool {
	return t.speedView == nil || t.learner.core.priors.view.Load() == t.speedView &&
		scopedTransferControlEnabled(t.learner.collection.private.store, t.key.Scope.ProfileID, t.key.Target)
}

// StrongL1 is private to the native selection lane. Revalidate the exact
// ticket, live controls, original expiry and branch set before each use.
func (t *RuntimeEnhancementTargetSelectionTicket) StrongL1() bool {
	return t != nil && t.Current() && t.private.ranked.StrongL1(t.private.learner.clock().UnixMilli())
}

func selectionPriorCurrent(prior *runtimeScopedSelectionPrior, p *runtimeEnhancementTargetLearner, lease *RuntimeEnhancementExecutionLease,
	key runtimeEnhancementLearningKey, candidates []routing.ScopedNativeRankCandidate, captures map[string]runtimeScopedNativeChainCapture, now int64) bool {
	if prior == nil {
		return false
	}
	// The caller's rank time predates this check. Validate the current view
	// against its own later clock sample without renewing the prior window.
	view := p.cache.view.Load()
	currentNow := p.clock().UnixMilli()
	if !prior.ticket.speedPriorCurrent() || prior.retired.Load() || prior.ticket.key != key || prior.ticket.learner.cache != p.cache || currentNow < prior.issued ||
		currentNow < now || currentNow >= prior.until || !selectionViewCurrentAt(view, key, prior.issued, currentNow) {
		prior.retired.Store(true)
		return false
	}
	if now < prior.issued {
		// A later request adopted this path after this caller sampled its
		// rank time. Leave that valid history for subsequent requests.
		return false
	}
	for id, old := range prior.ticket.captures {
		fresh, exists := captures[id]
		if !exists || !sameScopedSelectionChainMetadata(old.metadata, fresh.metadata) || selectionCaptureChanged(old) {
			prior.retired.Store(true)
			return false
		}
	}
	if !sameEnhancementLearningCandidates(candidates, prior.ticket.facts.Query.Candidates) || !lease.Current() ||
		!prior.flow.private.lease.ObservationCurrent() || !selectionAdoptionCurrent(prior.adoption) || !scopedNativeChainCaptureCurrent(prior.capture) {
		return false
	}
	for id, old := range prior.ticket.captures {
		fresh, exists := captures[id]
		if !exists || !scopedNativeChainCaptureCurrent(old) || !scopedNativeChainCaptureCurrent(fresh) || !sameScopedSelectionChainMetadata(old.metadata, fresh.metadata) {
			return false
		}
	}
	return selectionViewAllowsIssued(p.cache.view.Load(), key, prior.issued)
}

func selectionCaptureChanged(capture runtimeScopedNativeChainCapture) (changed bool) {
	defer func() {
		if recover() != nil {
			changed = true
		}
	}()
	return capture.custody == nil || !sameScopedSelectionChainMetadata(capture.metadata, capture.custody.Metadata())
}

func selectionAdmissionMatches(a, b RuntimeEnhancementTargetSelectionAdmissionFacts) bool {
	if !sameScopedSelectionQuery(a.Query, b.Query) || len(a.CandidateChains) != len(b.CandidateChains) {
		return false
	}
	for i, candidate := range a.CandidateChains {
		if candidate.CandidateIdentity != b.CandidateChains[i].CandidateIdentity || !sameScopedNativeChainCustody(candidate.NativeChain, b.CandidateChains[i].NativeChain) {
			return false
		}
	}
	return true
}
