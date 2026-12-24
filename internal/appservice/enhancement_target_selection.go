package appservice

import (
	"context"
	"math"
	"reflect"
	"slices"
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
	// Native-only facts of the first packet. No payload or connection IDs.
	QUICInitial     string `json:"-"`
	QUICAddress     string `json:"-"`
	Query           RuntimeEnhancementTargetQuery
	CandidateChains []RuntimeEnhancementTargetSelectionCandidate
}

// An admitted native catalog indexes actual rule outputs by ordinal. A grant
// on a group may cover both explicit rules and the final MATCH using it.
func (c *runtimeCatalogAccepted) matchedProfileFallback(q RuntimeEnhancementTargetQuery) bool {
	r := c.matchedRouteOccurrence(q)
	return r != nil && r.ResolutionKind == routing.RuleResolutionProfileFallback
}

// A MATCH comparison can shorten an already-authorized hedge. Derive the
// direction from the original native branch, never from a previous winner.
func (b *RuntimeEnhancementBinding) permitsFallbackComparison(q RuntimeEnhancementTargetQuery) bool {
	for _, original := range q.Candidates {
		if original.Identity != q.OriginalCandidateIdentity {
			continue
		}
		switch original.Direction {
		case "proxy":
			return b.Permissions.ProxyToDirect != nil && *b.Permissions.ProxyToDirect
		case "direct":
			return q.OriginalAdapter == "DIRECT" && b.directBackupSet(q)
		}
	}
	return false
}

func (e *runtimeEnhancementTargetLearningEntry) recentTLSRace(now int64) bool {
	at := slices.Max(e.tlsComparedAt[:])
	if r := e.lastTLSHelloRace; r != nil {
		at = max(at, r.ObservedAtUnixMS)
	}
	return at > 0 && at <= now && now-at < shortSlowRetryMS
}

// Hold an active transfer path through the same availability and policy
// checks as baseline collection. Never substitute it for a trial, a speed
// comparison, a new chain generation or a different authorization window.
func (e *runtimeEnhancementTargetLearningEntry) activeBulkPath(now int64, q RuntimeEnhancementTargetQuery, captures map[string]runtimeScopedNativeChainCapture) (routing.BoundPathRef, int64, bool) {
	a := e.bulkActivity
	if a != nil && e.nativeAuthenticated && a.at <= now && now < a.until &&
		scopedComparisonWriteCurrent(*e) && !scopedTransferChainWithdrawn(*e) &&
		sameEnhancementLearningCandidates(q.Candidates, e.candidates) &&
		sameScopedSelectionChainMetadata(a.chain, captures[a.candidate].metadata) {
		for i, c := range e.candidates {
			if c.Identity == a.candidate && i < len(e.paths) {
				return e.paths[i], a.until, true
			}
		}
	}
	return routing.BoundPathRef{}, 0, false
}

func canRaceBackup(c runtimeScopedNativeChainCapture) bool {
	hint, ok := c.custody.(interface{ SupportsScopedTLSHelloRace() bool })
	return ok && hint.SupportsScopedTLSHelloRace()
}

// Two independent losses by an otherwise unmeasured DIRECT release the
// early comparison slot. A cancelled handshake supplies no failure or
// latency sample. The ordinary order resumes when the losing evidence expires.
func (e *runtimeEnhancementTargetLearningEntry) groupComparisonDue(now int64) bool {
	for i, c := range e.candidates {
		if c.Direction == "direct" && e.tlsRepeatLoss&(1<<uint(i)) != 0 && e.lostCoverageRace(i, 0, now) {
			return true
		}
	}
	return false
}

// Use the native group order, not the snapshot's sorted identity hashes.
// Only an authenticated receipt counts as participation. Keep unsupported
// transports out of the handshake slot without removing their serial path.
func (e *runtimeEnhancementTargetLearningEntry) tlsChallengers(q RuntimeEnhancementTargetQuery, captures map[string]runtimeScopedNativeChainCapture, now int64, group []string) []string {
	return e.eligibleChallengers(q, captures, now, group, false)
}
func (e *runtimeEnhancementTargetLearningEntry) eligibleChallengers(q RuntimeEnhancementTargetQuery, captures map[string]runtimeScopedNativeChainCapture, now int64, group []string, headroom bool) []string {
	if len(q.Candidates) > len(e.tlsComparedAt) || !canRaceBackup(captures[q.OriginalCandidateIdentity]) {
		return nil
	}
	known := e.nativeAuthenticated && sameEnhancementLearningCandidates(q.Candidates, e.candidates)
	within := q.OriginalAdapter != "DIRECT"
	window := int64(shortSlowRetryMS)
	if within {
		if len(group) < 2 || !known || !headroom && !e.groupComparisonDue(now) || !scopedComparisonWriteCurrent(*e) || scopedTransferChainWithdrawn(*e) {
			return nil
		}
		// A member already compared in this five-minute window must not
		// crowd out a sibling on pages visited intermittently.
		window = defaultTransferDecisionTTLMS
	}
	var ids []string
	var confirm string
	var best uint32
	for _, c := range q.Candidates {
		if c.Direction != "proxy" || !canRaceBackup(captures[c.Identity]) {
			continue
		}
		if within && (c.Identity == q.OriginalCandidateIdentity || !slices.Contains(group, c.Identity)) {
			continue
		}
		if known {
			i := e.candidateIndex(c.Identity)
			if i < 0 || scopedTransferCandidateChainWithdrawn(*e, c.Identity) {
				continue
			}
			if seen := e.tlsComparedAt[i]; seen > 0 && now-seen < window {
				// A single win cannot form a latency prior. After coverage,
				// give the most promising winner a bounded chance to confirm.
				if within && (now < seen || now-seen >= shortSlowRetryMS || e.lostCoverageRace(i, 0, now)) {
					continue
				}
				if e.backupRounds[i] < shortExplorationSamples {
					samples := scopedResponseStartSamples(*e, c.Identity, now, true)
					if n := len(samples); n > 0 && n < shortExplorationSamples {
						wait := backupSampleWait(samples)
						if wait > 0 && (best == 0 || wait < best) {
							best, confirm = wait, c.Identity
						}
					}
				}
				continue
			}
		}
		ids = append(ids, c.Identity)
	}
	if confirm != "" {
		if headroom {
			ids = append([]string{confirm}, ids...)
		} else {
			ids = append(ids, confirm)
		}
	}
	return ids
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
	transport         *transportPredictions
	shadow            string
	shadowCounted     atomic.Bool
	historyRead       historyRead
	pacingCost        bool
	historyHold       string
	phase             string
	arrivalLead       bool
	challenges        []string
	quicWait          time.Duration
	recentDelivery    *firstDelivery
	confirmation      *networkAgreement
	paced             bool
	review            selectionReview
	opening           *tcpOpeningBatch
	openingPeer       *tcpOpeningBatch // published only to witness a concurrent original dial
	openingSignal     <-chan struct{}
	openingTrial      bool
	openingReview     string              // optional source of an accelerated, still single-use comparison
	openingWait       *scopedQuietHistory // Only the exact earlier unanswered fetch, never a lease.
	epoch             uint64
	slot              int
	preparing         atomic.Bool
	shortOffer        *runtimeShortExplorationOffer
	quicTurn          *quicComparisonTurn
	quicOrigin        *quicResponseOrigin
	quicPaired        bool
	observation       responseMeasurement
	refreshReply      bool
	raceLearning      scopedTLSRaceLearning
	raceCandidates    atomic.Uint32 // Length of the immutable ranked prefix claimed by Native, zero until claimed.
	speedView         *speedPriorView
	speedKeys         []speedPriorKey
	interaction       *interactionRow
	revisit           bool
	relatedHint       *relatedInteractionHint
	servicePrediction *siblingTimingProposal
	endpoint          *endpointPrediction
	siblingTiming     *siblingTimingProposal
	learner           *runtimeEnhancementTargetLearner
	store             *runtimeScopedSelectionStore
	admission         RuntimeEnhancementTargetSelectionAdmissionWitness
	lease             *RuntimeEnhancementExecutionLease
	key               runtimeEnhancementLearningKey
	facts             RuntimeEnhancementTargetSelectionAdmissionFacts
	captures          map[string]runtimeScopedNativeChainCapture
	ranked            routing.ScopedNativeRankResult
	health            RuntimeEnhancementTargetHealth
	healthReadStage   string // Detached observation of the original Read, not authority.
	issued            int64
	until             int64
	consumed          atomic.Bool
	retired           atomic.Bool
	observationOnly   atomic.Bool // committed TCP stream awaiting optional late adoption
	comparisonFence   *runtimeScopedComparisonWriteFence
	comparisonEpoch   uint64
}

type runtimeScopedSelectionPrior struct {
	ticket   *runtimeScopedSelectionTicket
	adoption RuntimeEnhancementTargetSelectionAdoptionWitness
	flow     *RuntimeEnhancementTargetFlow
	plan     routing.RoutePlan // Its own ValidUntilUnixMS bounds hysteresis.
	actual   string
	attempt  string
	issued   int64 // Earliest issue time for clears and response cuts.
	until    int64 // Deadline of this actual adoption, including a live read.
	capture  runtimeScopedNativeChainCapture
	retired  atomic.Bool
}

// A subsequent independent fetch may still be reading after the preceding
// plan expires. Its ticket covers only that new socket. Do not give the old
// plan a new deadline, or cut the new observation off at the old deadline.
func (p *runtimeScopedSelectionPrior) retainsPlan(now int64) bool {
	return p != nil && now < p.until && now < p.plan.ValidUntilUnixMS
}

func (p *runtimeEnhancementTargetLearner) selectionStore() *runtimeScopedSelectionStore {
	if existing := p.cache.selection.Load(); existing != nil {
		return existing
	}
	fresh := &runtimeScopedSelectionStore{}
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

// Repeat the cheap revocation checks after the last blocking validation.
// An ordinary reply on the same binding can refresh timing without
// invalidating an in-flight decision. A changed peer cannot.
func (p *runtimeScopedSelectionTicket) currentPublication(view *runtimeEnhancementTargetLearningView) bool {
	return selectionViewAllowsIssued(view, p.key, p.issued) &&
		(p.quicOrigin == nil || view != nil && view.entries[p.key].ownsQUICOrigin(p.quicOrigin)) &&
		(p.shortOffer == nil || !p.shortOffer.postHello || view != nil && view.entries[p.key].shortOffer == p.shortOffer && p.shortOffer.waits.active())
}

func (e runtimeEnhancementTargetLearningEntry) ownsQUICOrigin(origin *quicResponseOrigin) bool {
	return origin != nil && e.nativeAuthenticated && e.quic != nil && e.quic.quicResponseOrigin == origin && scopedComparisonWriteCurrent(e)
}

func selectionViewAllowsIssued(view *runtimeEnhancementTargetLearningView, key runtimeEnhancementLearningKey, issued int64) bool {
	return view == nil || view.allowsIssued(key, issued) && !runtimeEnhancementTargetCleared(view, key, issued)
}

func (RuntimeEnhancementTargetSelectionTicket) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTargetSelectionTicket) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}

// Current validates the original source and deadline for both selection
// and retained observations. A new allocation also requires SelectionPending.
// Neither check performs socket I/O or renews the original deadline.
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
			return enhancementCheckContext(RuntimeEnhancementExecutionSourceWaitContext(parent))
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
	if t == nil || t.private == nil || t.private.retired.Load() || !t.private.registryCurrent() {
		return declined("ticket_missing_or_retired")
	}
	p := t.private
	if !p.historyCurrent() {
		return declined("ticket_speed_prior_current")
	}
	if p.health.TransferComparison != nil && (p.comparisonFence == nil || p.comparisonEpoch == math.MaxUint64 || p.comparisonEpoch != p.comparisonFence.epoch.Load()) {
		return declined("ticket_comparison_fence")
	}
	if (p.openingTrial || p.quicOrigin != nil || p.health.TransferComparison != nil || p.health.TransferTrialPreference != nil || p.health.TransferCollectionPreference != nil || p.health.Trial != nil) &&
		!scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target) {
		return declined("ticket_transfer_control")
	}
	// Pair an immutable view with a subsequent clock sample. A forward
	// publication after that sample is not evidence that the clock rolled
	// back, and must not permanently retire the original valid ticket.
	view := p.learner.cache.view.Load()
	now := p.learner.clock().UnixMilli()
	if p.quicOrigin != nil {
		if view == nil {
			return declined("ticket_comparison_view")
		}
		entry := view.entries[p.key]
		if !entry.quic.current(p) || !entry.ownsQUICOrigin(p.quicOrigin) {
			return declined("ticket_comparison_changed")
		}
	}
	if p.shortOffer != nil {
		if view == nil || !scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target) {
			return declined("ticket_short_exploration_current")
		}
		entry := view.entries[p.key]
		if !entry.nativeAuthenticated || entry.shortOffer != p.shortOffer || p.shortOffer.until > entry.shortCollectionDeadline(now) {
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
	current := observedRuntimeTicketContextErr(ctx, observation) == nil && after >= now && after < p.until && !p.retired.Load() && p.registryCurrent() &&
		selectionViewCurrentAt(view, p.key, p.issued, after) &&
		selectionComparisonCurrentWithContext(ctx, p, after) &&
		// A clear/discard published during the final clock/custody checks
		// still withdraws the original ticket; no later timestamp is needed
		// to validate these monotonic revocation fences.
		p.currentPublication(p.learner.cache.view.Load()) && p.historyCurrent()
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

// RouteSelectionEligibility is a display-only projection of the sealed
// decision. Admission includes authorized branches that Rank can subsequently
// remove. Use the entire eligible window, not just the first three attempts.
// The same snapshot explains a missing IP family even after a network change.
func (t *RuntimeEnhancementTargetSelectionTicket) RouteSelectionEligibility() (count int, direct bool, missingFamily uint8) {
	if t == nil || t.private == nil || t.private.learner == nil {
		return 0, false, 0
	}
	p := t.private
	plan := &p.ranked.Plan
	count = len(plan.OrderedCandidates)
	if count == 0 || count > routing.MaxRoutePlanCandidates || count != int(plan.EligibleCandidateCount) {
		return 0, false, 0
	}
	for i := range plan.OrderedCandidates {
		if plan.OrderedCandidates[i].Type == routing.PathTypeDirect {
			return count, true, 0
		}
	}
	for _, c := range p.facts.Query.Candidates {
		if c.Direction != "direct" {
			continue
		}
		switch p.key.Target.Family {
		case routing.TargetFamilyIPv4:
			if !p.learner.network.IPv4Available {
				missingFamily = 4
			}
		case routing.TargetFamilyIPv6:
			if !p.learner.network.IPv6Available {
				missingFamily = 6
			}
		}
		break
	}
	return count, false, missingFamily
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
	return l.prepareSelection(ctx, w, nil, 0)
}

// PrepareSelectionWithReason copies a closed, non-sensitive decision label
// from the original PrepareSelection operation into this caller's return. It
// executes that operation once, performs no diagnostic revalidation, and
// grants no authority. The returned ticket retains all original live guards.
func (l *RuntimeEnhancementTargetLearner) PrepareSelectionWithReason(ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket, string, error) {
	return l.PrepareSelectionForSetup(ctx, w, 0)
}

// PrepareSelectionForSetup reserves no extra time or permission. Native
// supplies its existing setup limit. A decision too short to cover that
// work is declined before the first dial, never renewed mid-handshake.
func (l *RuntimeEnhancementTargetLearner) PrepareSelectionForSetup(ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness, window time.Duration) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket, string, error) {
	reason := ""
	ranked, ticket, err := l.prepareSelection(ctx, w, &reason, window)
	return ranked, ticket, reason, err
}

func (l *RuntimeEnhancementTargetLearner) prepareSelection(ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness, reason *string, window time.Duration) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket, error) {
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
	// The original clock and all subsequent source/lease guards remain live.
	// Round up sub-millisecond budgets. Never use a projected time as now.
	through := now + window.Milliseconds()
	if window%time.Millisecond != 0 {
		through++
	}
	if window < 0 || through < now {
		setReason("setup_window")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	// Count only the first failed bound from this same decision. No extra
	// clock, DNS, custody read or ranking on the request path.
	if lease.private.binding.ValidUntilUnixMS <= through {
		learningCounts.setupLease.Add(1)
		setReason("setup_window")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if facts.Query.Target.DNSValidUntilUnixMS > 0 && facts.Query.Target.DNSValidUntilUnixMS <= through {
		learningCounts.setupDNS.Add(1)
		setReason("setup_window")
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
	parallel := key.Target.Protocol == routing.TargetTCP && lease.private.binding.allowsTLSHelloRace(p.collection.private.planning.Behavior)
	var raceLearning scopedTLSRaceLearning
	if parallel {
		raceLearning = p.tlsRaceLearning(key)
	}
	ranker, err := p.candidateRanker(facts.Query.Candidates, parallel)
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
	var source selectionEvidence
	health, hot := l.readTargetHealth(checkCtx, lease, facts.Query, now, through, &healthReadStage, &source)
	source.through = through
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
	if health.Trial == nil &&
		(raceLearning.trial == nil || now >= raceLearning.trial.Metadata().ValidUntilUnixMS) &&
		p.collection.private.catalog.matchedProfileFallback(facts.Query) &&
		lease.private.binding.permitsFallbackComparison(facts.Query) &&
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
		if input.ProfileFallbackProtocol == routing.TargetUDP && len(input.Health) >= 2 {
			input.UDPOriginalIdentity = facts.Query.OriginalCandidateIdentity
		}
	} else {
		input.ColdOriginalIdentity = facts.Query.OriginalCandidateIdentity
		input.QUICOpening = input.ProfileFallbackProtocol == routing.TargetUDP && knownQUICInitial(facts.QUICInitial)
		// The native projection puts the selected, UDP-capable backup first
		// when available. Keep that hint before Rank canonicalizes path IDs.
		if input.ProfileFallbackProtocol == routing.TargetUDP && facts.Query.OriginalAdapter == "DIRECT" {
			for _, candidate := range facts.Query.Candidates {
				if candidate.Direction == "proxy" {
					input.BackupChallengers = []string{candidate.Identity}
					break
				}
			}
			if input.QUICOpening && source.unseen && len(input.BackupChallengers) == 1 && len(facts.Query.Candidates) > 2 &&
				p.collection.private.planning.Behavior.PrefersInteraction() && p.collection.private.catalog.shortExplorationAllowed(lease, facts.Query) {
				view := p.cache.view.Load()
				if id, until := view.quicStandby(key, facts, captures, input.BackupChallengers[0], now, through); id != "" {
					input.BackupChallengers[0] = id
					input.ValidUntilUnixMS = min(input.ValidUntilUnixMS, until)
				}
			}
		}
	}
	store := p.selectionStore()
	epoch := store.epoch.Load()
	registryNow, ok := store.sample(p.clock)
	if !ok {
		setReason("store_prune")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	store.reclaim(registryNow)
	seal := &runtimeScopedSelectionTicket{learner: p, store: store, epoch: epoch, admission: w, lease: lease, key: key,
		facts: facts, captures: captures, raceLearning: raceLearning, healthReadStage: healthReadStage,
		issued: issued, comparisonFence: comparisonFence, comparisonEpoch: comparisonEpoch}
	ticket := &RuntimeEnhancementTargetSelectionTicket{private: seal}
	seal.preparing.Store(true)
	if !store.reserve(ticket, registryNow) {
		setReason("store_capacity")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	defer func() {
		if seal.preparing.Load() {
			seal.retired.Store(true)
			if store.release(ticket) {
				seal.releaseUnstartedQUIC()
			}
		}
	}()
	prior := store.prior(key)
	if prior.retainsPlan(now) && input.ColdOriginalIdentity == "" && input.TransferComparison == nil && input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil &&
		selectionPriorCurrent(prior, p, lease, key, facts.Query.Candidates, captures, now) {
		plan := cloneSelectionPlan(prior.plan)
		input.PreviousRoutePlan = &plan
	}
	if health.Trial == nil {
		source.adaptDeliveryPhase(seal, &input)
		if seal.phase != "" {
			health.Health = input.Health
		}
	}
	speed := seal.transferHistory(&input, health, source)
	input.SpeedPriors = speed.pairs
	if input.ProfileFallbackProtocol == routing.TargetTCP && input.ColdOriginalIdentity != "" && parallel &&
		(source.unseen || source.empty) && len(input.SpeedPriors) == 0 && input.PreviousRoutePlan == nil &&
		p.collection.private.planning.Behavior.PrefersInteraction() && p.collection.private.catalog.shortExplorationAllowed(lease, facts.Query) {
		// A truly unseen target has no entry in the health projection.
		// Read the same scoped store directly, keeping existing target-history
		// and bulk lookups independent.
		seal.forecastTransport(p.cache.view.Load(), now)
		seal.transport.through = through
	}
	ranked, measurement, err := seal.rankWithMeasurements(checkCtx, ranker, input, health, source)
	if len(input.ArrivalCosts) > 0 && !ranked.ArrivalApplied() {
		seal.phase = ""
	}
	if ranked.ArrivalApplied() && len(ranked.OrderedCandidateIdentities) >= 2 && ranked.Plan.Secondary != nil {
		ids := ranked.OrderedCandidateIdentities
		first, second := input.ArrivalCosts[ids[0]], input.ArrivalCosts[ids[1]]
		seal.arrivalLead = first > 0 && second > 0 && usefulConfirmation(first, second)
	}
	if ranked.Plan.ReasonCode != routing.RoutePlanReasonInteractionHistory {
		seal.interaction = nil
		if seal.endpoint != nil {
			seal.endpoint, seal.relatedHint = nil, nil
		}
	}
	// Own any reserved visit before the remaining publication checks.
	seal.quicTurn = measurement.quicTurn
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
	// A busy-body hint is added after the health read. Seal it on the
	// ticket only if Rank applied it, so pause still withdraws the choice
	// and AdoptSelection cannot remember it as an ordinary preference.
	if ranked.Plan.ReasonCode == routing.RoutePlanReasonTransferCollection && health.TransferCollectionPreference == nil {
		health.TransferCollectionPreference = measurement.collection
	}
	short := measurement.offer
	until := min(ranked.Plan.ValidUntilUnixMS, input.ValidUntilUnixMS)
	if s := seal.transport; s != nil && s.promoted != "" && len(ranked.OrderedCandidateIdentities) > 1 && ranked.OrderedCandidateIdentities[1] == s.promoted {
		until = min(until, s.find(s.promoted).until, s.find(s.displaced).until)
	}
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
	if until <= through {
		learningCounts.setupPlan.Add(1)
		setReason("setup_window")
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
	seal.shortOffer, seal.ranked, seal.health = short, sealed, cloneSelectionHealth(health)
	seal.review = seal.describeSelection(input, measurement)
	seal.observation = measurement.observation
	seal.quicOrigin, seal.quicPaired = measurement.quicOrigin, measurement.quicPaired
	if seal.observation != measureNone && short == nil && source.view != nil {
		e := source.view.entries[key]
		seal.refreshReply = e.deliveryAtRisk(key.Target, sealed.Plan.Primary, now) ||
			seal.observation == measureFirstReply && input.ProfileFallbackProtocol == routing.TargetTCP &&
				e.pacedReplyDue(sealed.OrderedCandidateIdentities[0], input.Health, now)
	}
	seal.speedKeys, seal.speedView, seal.until = speedKeys, speedView, until
	forecast, observing := seal.shadowForecast(now)
	if !ticket.CurrentWithContext(checkCtx) {
		setReason("ticket_current")
		return routing.ScopedNativeRankResult{}, nil, context.DeadlineExceeded
	}
	final, ok := store.sample(p.clock)
	if !ok {
		setReason("publish_store_prune")
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if final < issued || final >= until || seal.retired.Load() || !seal.registryCurrent() || checkCtx.Err() != nil ||
		!seal.currentPublication(p.cache.view.Load()) || !seal.transportOrderCurrent(p.cache.view.Load(), final) {
		setReason("ticket_current")
		return routing.ScopedNativeRankResult{}, nil, context.DeadlineExceeded
	}
	if observing {
		seal.publishShadow(forecast)
	}
	seal.publishTransport()
	seal.preparing.Store(false)
	funnel.issued(seal, input.ProfileFallbackProtocol)
	if seal.revisit && seal.interaction != nil {
		learningCounts.revisitRanked.Add(1)
	}
	store.trackTicket(until)
	setReason("accepted")
	return ranked, ticket, nil
}

// A past download cannot identify the purpose of a new connection. Decide
// which evidence is appropriate before looking up any historical speed. This
// also keeps the common interactive path off the throughput store's clock.
func (t *runtimeScopedSelectionTicket) transferHistory(in *routing.ScopedNativeRankInput, health RuntimeEnhancementTargetHealth, source selectionEvidence) speedPriorMatch {
	p := t.learner
	if p.core == nil || health.Trial != nil || in.TransferTrialPreference != nil {
		return speedPriorMatch{}
	}
	if in.TransferComparison != nil || in.TransferCollectionPreference != nil {
		if t.raceLearning.priors == nil {
			return speedPriorMatch{}
		}
	} else if in.ProfileFallbackProtocol == routing.TargetTCP && p.collection.private.planning.Behavior.PrefersInteraction() &&
		!source.bulkDemand(t.key, in.NowUnixMS) {
		return speedPriorMatch{}
	}
	return p.lookupSpeedPriors(t.lease, t.key, t.facts.Query, t.captures, in.NowUnixMS)
}

// Do not infer an ongoing large transfer from an old fast download. A live
// body or the latest verified large response still keeps the throughput lane.
func (s selectionEvidence) bulkDemand(key runtimeEnhancementLearningKey, now int64) bool {
	if s.view == nil || s.empty {
		return false
	}
	e := s.view.entries[key]
	if a := e.bulkActivity; a != nil && a.at <= now && now < a.until {
		return true
	}
	var last, block int64
	for i := range e.responseStarts {
		r := &e.responseStarts[i]
		if r.ObservedAtUnixMS <= now && now-r.ObservedAtUnixMS < responseComparisonTTLMS && r.ValidUntilUnixMS > s.through {
			last = max(last, r.ObservedAtUnixMS)
			if r.PayloadMS != 0 {
				block = max(block, r.ObservedAtUnixMS)
			}
		}
	}
	return block != 0 && block == last
}

// A learner owns one immutable profile, generation and canonical policy.
// Reuse only the pure graph projection for an identical ordered candidate
// set. No rule, destination, health, lease, socket or selected plan is cached.
// There is one bounded slot per permission mode. Concurrent misses may each
// build a valid projection rather than waiting on another target.
type scopedRankProjection struct {
	candidates []routing.ScopedNativeRankCandidate
	ranker     *routing.ScopedNativeRanker
}

func (p *runtimeEnhancementTargetLearner) candidateRanker(candidates []routing.ScopedNativeRankCandidate, parallel bool) (*routing.ScopedNativeRanker, error) {
	slot, build := &p.serialRank, routing.PrepareScopedNativeRank
	if parallel {
		slot, build = &p.parallelRank, routing.PrepareScopedNativeTLSHelloRank
	}
	prior := slot.Load()
	if prior != nil && slices.Equal(prior.candidates, candidates) {
		return prior.ranker, nil
	}
	r, err := build(p.profile, p.generation, p.collection.private.planning.Behavior, candidates)
	if err == nil && len(candidates) <= routing.MaxRoutePlanCandidates {
		slot.CompareAndSwap(prior, &scopedRankProjection{candidates: slices.Clone(candidates), ranker: r})
	}
	return r, err
}

// Measurement hints belong to one ranking invocation. Only the caller that
// validates and seals a ticket can publish its result. The offer's atomic
// claim is the sole arbitration shared by competing requests.
type selectionMeasurement struct {
	hold        string
	recovering  bool
	quicTurn    *quicComparisonTurn
	quicOrigin  *quicResponseOrigin
	quicPaired  bool
	offer       *runtimeShortExplorationOffer
	collection  *routing.TransferCollectionPreference
	observation responseMeasurement
}

// rankWithMeasurements is the single arbitration point for target comparisons.
// Normal ranking stays pure. Only an approved, eligible one-shot trial competes
// for a claim. Other callers keep their ordinary order and fallback permissions.
func (t *runtimeScopedSelectionTicket) rankWithMeasurements(ctx context.Context, ranker *routing.ScopedNativeRanker, in routing.ScopedNativeRankInput, health RuntimeEnhancementTargetHealth, source selectionEvidence) (routing.ScopedNativeRankResult, selectionMeasurement, error) {
	var measurement selectionMeasurement
	var e runtimeEnhancementTargetLearningEntry
	ordinary := func() (routing.ScopedNativeRankResult, selectionMeasurement, error) {
		if source.unseen || source.empty || source.restored {
			t.applyInteraction(&in, source.through)
		}
		// A DIRECT connect may reach the worker before its first byte.
		// Retain all health inputs while considering the same live request.
		cold := (source.unseen || source.empty || source.restored) && in.ColdOriginalIdentity != ""
		connected := t.facts.Query.OriginalAdapter == "DIRECT" && in.ColdOriginalIdentity == "" && len(in.Health) == 1 &&
			in.Health[0].Identity == t.facts.Query.OriginalCandidateIdentity && in.Health[0].Health.State == routing.PathHealthHealthy &&
			len(e.responseStarts) == 0 && len(e.adoptions) > 0 && e.shortOffer == nil && e.quiet == nil && e.transfer == nil &&
			in.TransferCollectionPreference == nil && len(in.SpeedPriors) == 0
		if in.ProfileFallbackProtocol == routing.TargetTCP && (connected || cold) {
			r, err := t.rankOpening(ctx, ranker, in, source.through)
			return r, measurement, err
		}
		r, err := ranker.Rank(in)
		if err == nil && e.shortOffer != nil && e.shortOffer.firstMeasurement {
			r = t.coldLead(ctx, r, ranker, in, source, &e)
		}
		return r, measurement, err
	}
	now, q, p := in.NowUnixMS, t.facts.Query, t.learner
	if in.ProfileFallbackProtocol == routing.TargetUDP && knownQUICInitial(t.facts.QUICInitial) &&
		source.view != nil && !source.empty && in.ColdOriginalIdentity == "" && health.Trial == nil &&
		in.TransferComparison == nil && in.TransferTrialPreference == nil && in.TransferCollectionPreference == nil {
		entry := source.view.entries[t.key]
		if w := entry.quic; w != nil && entry.nativeAuthenticated && scopedComparisonWriteCurrent(entry) &&
			w.current(t) && p.collection.private.catalog.shortExplorationAllowed(t.lease, q) {
			return w.rank(ctx, t, ranker, in, source)
		}
	}
	if t.key.Target.Protocol != routing.TargetTCP || health.Trial != nil || in.TransferComparison != nil ||
		in.TransferTrialPreference != nil || in.TransferCollectionPreference != nil ||
		t.raceLearning.trial != nil && now < t.raceLearning.trial.Metadata().ValidUntilUnixMS {
		return ordinary()
	}
	// Reuse this immutable ledger entry for both coverage and any
	// first-trial decision. Existing transfer and UDP decisions stay above.
	if source.view != nil {
		e = source.view.entries[t.key]
	}
	warm := source.view != nil && !source.empty && in.ColdOriginalIdentity == ""
	cold := source.empty && in.ProfileFallbackProtocol == routing.TargetTCP
	o := e.shortOffer
	if in.ProfileFallbackProtocol == routing.TargetTCP {
		measurement.hold = e.reviewAt(now, source.through)
	}
	canOffer := o != nil && o.until > source.through && (warm || cold && o.quiet != nil) && o.eligible(health, now)
	backup := in.ProfileFallbackProtocol == routing.TargetTCP && q.OriginalAdapter == "DIRECT" && len(q.Candidates) > 2 &&
		t.lease.private.binding.allowsTLSHelloRace(p.collection.private.planning.Behavior)
	bulk := warm && e.bulkActivity != nil && now < e.bulkActivity.until
	if !bulk && in.ProfileFallbackProtocol == routing.TargetTCP {
		measurement.observation = e.nextObservation(now)
	}
	if !bulk && !canOffer && warm && o != nil && o.postHello && in.ProfileFallbackProtocol == routing.TargetTCP {
		if hold := t.postHelloReply(&e, now, source.through); hold != nil {
			keep := in
			keep.ShortExplorationIdentity = hold.candidate
			keep.PostHelloAgainst = hold.source
			keep.ValidUntilUnixMS = min(keep.ValidUntilUnixMS, hold.until)
			ranked, err := ranker.Rank(keep)
			if err != nil {
				return ranked, measurement, err
			}
			if ranked.Plan.ReasonCode == routing.RoutePlanReasonPostHelloReply {
				measurement.offer = hold
				return ranked, measurement, nil
			}
		}
	}
	if warm && !bulk && !source.restored && !canOffer && e.recentDelivery != nil {
		if ranked, ok := t.rankFirstDelivery(ctx, ranker, in, &e, source.through); ok {
			return ranked, measurement, nil
		}
	}
	if !bulk && !canOffer && !backup {
		if warm && !source.restored && (e.tlsRepeatLoss != 0 || e.lastTLSHelloRace != nil) && in.ProfileFallbackProtocol == routing.TargetTCP &&
			q.OriginalAdapter != "DIRECT" && p.collection.private.planning.Behavior.PrefersInteraction() &&
			t.lease.private.binding.allowsTLSHelloRace(p.collection.private.planning.Behavior) &&
			t.lease.private.binding.allowsShortDirection("proxy") && p.collection.private.catalog.shortExplorationAllowed(t.lease, q) {
			headroom := len(in.SpeedPriors) == 0 && len(in.ArrivalCosts) == 0 && e.roomForDiscovery(q, now)
			in.BackupChallengers = t.orderChallengers(source.view, &e, e.eligibleChallengers(q, t.captures, now, in.OriginalGroup, headroom), now)
			if headroom && len(in.BackupChallengers) > 0 {
				t.challenges = in.BackupChallengers
				in.CompareGroupAfterCrossover = true
			}
		}
		return ordinary()
	}

	// Most proposals go through Rank once with all the evidence. A body
	// hint changes the kind of comparison and a quiet trial removes the
	// cold baseline. Before either change, check for an exact current
	// transfer decision in the original context. Weak or contradictory
	// pairs must not monopolize measurements for a different target.
	if (cold || bulk && !p.collection.private.planning.Behavior.PrefersInteraction()) && slices.ContainsFunc(in.SpeedPriors, func(v routing.SpeedPriorPair) bool { return v.Tier == routing.SpeedPriorTarget }) {
		ranked, err := ranker.Rank(in)
		if err != nil || ranked.StrongL1(now) {
			return ranked, measurement, err
		}
	}
	if bulk {
		if path, until, ok := e.activeBulkPath(now, q, t.captures); ok && until > source.through &&
			scopedTransferControlEnabled(p.collection.private.store, t.key.Scope.ProfileID, t.key.Target) {
			in.TransferCollectionPreference = &routing.TransferCollectionPreference{MatchKey: in.MatchKey, Baseline: path, ValidUntilUnixMS: until}
			measurement.collection = in.TransferCollectionPreference
			return ordinary()
		}
	}
	if canOffer {
		trial := in
		trial.ColdOriginalIdentity = ""
		trial.ShortExplorationIdentity = o.candidate
		if h := o.quiet; h != nil && q.OriginalAdapter == "DIRECT" && len(q.Candidates) > 2 && trial.ProfileFallbackProtocol == routing.TargetTCP {
			trial.QuietFallbackLast = []string{h.original}
			for _, member := range h.silent {
				trial.QuietFallbackLast = append(trial.QuietFallbackLast, member.id)
			}
		}
		// Bind demand-based discovery to the route that actually waited.
		// Initial coverage, explicit rechecks and handshake comparisons
		// retain their independent qualification rules.
		if !o.firstMeasurement && in.ProfileFallbackProtocol == routing.TargetTCP &&
			(o.measure == measureFirstReply || o.serial != nil && o.serial.cadence != measureNone) {
			trial.ShortExplorationSource = o.coverage.source
			if d := o.serial; d != nil && d.timeoutAt > 0 {
				trial.ShortExplorationSource = d.source
				trial.ShortTimeoutAtUnixMS = d.timeoutAt
			}
		}
		ranked, err := ranker.Rank(trial)
		if err != nil {
			return ranked, measurement, err
		}
		if ranked.Plan.ReasonCode == routing.RoutePlanReasonShortExploration {
			// Only this exact offer can be consumed. A new reply, competing
			// transfer or withdrawal published while Rank ran wins. Re-read
			// only on the measurement path, never for ordinary connections.
			if view := p.cache.view.Load(); view != nil {
				latest := view.entries[t.key]
				if ranked.Plan.ValidUntilUnixMS > source.through && latest.shortOffer == o && t.availableComparison(ctx, &in, health, cold, &latest) == o &&
					!o.deferMeasuredTrial(t, &latest, now) && t.claimShort(ctx, view, &latest, now) {
					if r := o.background.Load(); r != nil && !r.originalFaster && r.live(t, now) {
						learningCounts.backgroundSupported.Add(1)
					}
					measurement.offer = o
					return ranked, measurement, nil
				}
			}
		} else if !cold && !backup {
			return ranked, measurement, nil
		}
	}
	if backup && p.collection.private.catalog.shortExplorationAllowed(t.lease, q) {
		in.BackupChallengers = t.orderChallengers(source.view, &e, e.tlsChallengers(q, t.captures, now, nil), now)
	}
	return ordinary()
}

// ClaimTLSHelloRace consumes one private capability on the original ticket.
// Its closure can only revalidate this transaction. Nothing serializable
// (including the Rank plan or a copied chain description) can open a socket.
func (t *RuntimeEnhancementTargetSelectionTicket) ClaimTLSHelloRace(ctx context.Context, candidates []RuntimeEnhancementTargetSelectionCandidate) (time.Duration, func(context.Context) bool) {
	delay, current, _ := t.ClaimTLSHelloRaceWithReason(ctx, candidates)
	return delay, current
}

// ClaimTLSHelloRaceWithReason records the first applicable gate at the
// original claim, without re-reading mutable learning state for display.
// A failed identity or freshness check carries no explanatory assertion.
func (t *RuntimeEnhancementTargetSelectionTicket) ClaimTLSHelloRaceWithReason(ctx context.Context, candidates []RuntimeEnhancementTargetSelectionCandidate) (time.Duration, func(context.Context) bool, string) {
	if t == nil || t.private == nil || ctx == nil {
		return 0, nil, ""
	}
	p := t.private
	order := p.ranked.OrderedCandidateIdentities
	if p.key.Target.Protocol != "tcp" || !p.lease.private.binding.allowsTLSHelloRace(p.learner.collection.private.planning.Behavior) ||
		len(candidates) < 2 || len(candidates) > 3 || len(candidates) > len(order) ||
		!speedBranches(p.facts.Query, p.lease.private.binding.Permissions) {
		return 0, nil, ""
	}
	if p.ranked.Plan.Secondary == nil {
		return 0, nil, "serial_plan"
	}
	for i, c := range candidates {
		if c.CandidateIdentity != order[i] || !sameScopedNativeChainCustody(p.captures[order[i]].custody, c.NativeChain) {
			return 0, nil, ""
		}
		for _, earlier := range candidates[:i] {
			if sameScopedNativeChainCustody(earlier.NativeChain, c.NativeChain) {
				return 0, nil, ""
			}
		}
	}
	// This only withholds the extra racing sockets. The ordered standby and
	// its original permission remain available if the primary actually fails.
	now := p.learner.clock().UnixMilli()
	if p.ranked.Plan.ReasonCode == routing.RoutePlanReasonTransferCollection {
		return 0, nil, "transfer_active"
	}
	if p.health.ObservedAtUnixMS <= now && now < p.health.ValidUntilUnixMS &&
		(p.arrivalLead || p.ranked.InitialTLSRaceHasMeasuredLead(p.health.Health)) {
		return 0, nil, "measured_lead"
	}
	check := func(ctx context.Context) (bool, string) {
		if !t.CurrentWithContext(ctx) || p.consumed.Load() {
			return false, ""
		}
		now := p.learner.clock().UnixMilli()
		switch {
		case now < p.issued || now >= p.until:
			return false, ""
		case p.ranked.StrongL1(now):
			return false, "measured_lead"
		case p.health.Trial != nil || p.health.TransferTrialPreference != nil || p.health.TransferCollectionPreference != nil ||
			p.raceLearning.trial != nil && now < p.raceLearning.trial.Metadata().ValidUntilUnixMS:
			return false, "transfer_active"
		}
		return p.learner.tlsRaceLearning(p.key) == p.raceLearning &&
			scopedTransferControlEnabled(p.learner.collection.private.store, p.key.Scope.ProfileID, p.key.Target), ""
	}
	if ok, reason := check(ctx); !ok || !p.raceCandidates.CompareAndSwap(0, uint32(len(candidates))) {
		return 0, nil, reason
	}
	if slices.Contains(p.challenges, order[1]) && !p.claimComparison(now) {
		p.raceCandidates.Store(0)
		return 0, nil, "serial_plan"
	}
	current := func(ctx context.Context) bool {
		ok, _ := check(ctx)
		return ok
	}
	return time.Duration(p.ranked.Plan.HedgeDelayMS) * time.Millisecond, current, ""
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
	if t.shortOffer != nil || t.openingTrial || t.quicOrigin != nil || t.learner.cache != p.cache || f.learner.cache != p.cache || f.key != t.key || f.lease != t.lease || !ticket.Current() || !flow.Current() ||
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
	if cutoff := t.health.recheckAt; cutoff > 0 {
		plan.ValidUntilUnixMS = min(plan.ValidUntilUnixMS, cutoff)
	}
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
	// Detach the single-use ticket before inspecting the old path. No
	// native callback, chain walk or speed-prior update owns the shared
	// registry lock. Until the final commit, readers only see the old path.
	if !selectionAdoptionCurrent(w) || !ticket.Current() || ctx.Err() != nil {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	store := t.store
	now, valid := store.sample(p.clock)
	if !valid || t.consumed.Load() || t.preparing.Load() || !selectionViewCurrentAt(view, t.key, t.issued, now) ||
		!selectionViewAllowsIssued(p.cache.view.Load(), t.key, t.issued) || !store.release(ticket) {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	t.consumed.Store(true)
	old := store.prior(t.key)
	if old != nil && (old.retired.Load() || now >= old.until) {
		old = nil
	}

	if old.retainsPlan(now) && old.actual == prior.actual &&
		selectionPriorCurrent(old, p, t.lease, t.key, t.facts.Query.Candidates, t.captures, now) {
		// Keep the original hysteresis window. Only a new opening after a
		// verified silent fetch can replace its closed stream witness.
		if t.nextFetchOpening(old, view) {
			prior.issued, prior.plan = old.issued, old.plan
		} else {
			prior = old
		}
	}
	if !selectionAdoptionCurrent(w) || !ticket.Current() || ctx.Err() != nil {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	finalNow, valid := store.sample(p.clock)
	if !valid {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	if !store.mu.TryLock() {
		return false, context.DeadlineExceeded
	}
	// A competing adoption can have won while validating. Never overwrite
	// it or resurrect an evicted reference. Recheck the original deadlines
	// and clear fences at publication, without lending the prior new time.
	if old == nil {
		if existing := store.prior(t.key); existing != nil && existing.retired.Load() {
			store.nextExpiry = 0
		}
	}
	store.prunePriors(finalNow)
	if !t.registryCurrent() || store.prior(t.key) != old || prior.retired.Load() ||
		store.priorCount >= maxRuntimeEnhancementTargetPairs && old == nil ||
		finalNow < now || finalNow >= t.until || finalNow >= prior.until || t.retired.Load() ||
		!selectionViewCurrentAt(p.cache.view.Load(), t.key, t.issued, finalNow) || ctx.Err() != nil {
		store.mu.Unlock()
		return false, ErrRuntimeEnhancementTargetLearning
	}
	if old == nil {
		store.priorCount++
	}
	if old != prior {
		store.priors.Store(t.key, prior)
	}
	store.trackExpiry(prior.until)
	store.mu.Unlock()
	if len(t.speedKeys) > 0 {
		p.core.usedSpeedPriors(t.speedView, t.speedKeys, finalNow)
	}
	funnel.adopted(t, facts.Selection.ActualAttemptLane)
	return true, nil
}

func (t *runtimeScopedSelectionTicket) historyCurrent() bool {
	if prediction := t.endpoint; prediction != nil {
		now := t.learner.clock().UnixMilli()
		if now < t.issued || now >= prediction.until ||
			!prediction.current(t, t.learner.cache.view.Load(), now) {
			return false
		}
	}
	if d := t.recentDelivery; d != nil {
		v := t.learner.cache.view.Load()
		if v == nil {
			return false
		}
		e := v.entries[t.key]
		if confirmation := t.confirmation; confirmation != nil {
			now := t.learner.clock().UnixMilli()
			i := e.candidateIndex(d.against)
			if i < 0 || now < t.issued || now >= confirmation.until {
				return false
			}
			current, ok := t.networkAgreement(v, e.candidates[i], d, now, now)
			if !ok || current.proofs != confirmation.proofs {
				return false
			}
		}
		return e.recentDelivery == d && e.nativeAuthenticated && scopedComparisonWriteCurrent(e) && !scopedTransferChainWithdrawn(e) &&
			scopedTransferControlEnabled(t.learner.collection.private.store, t.key.Scope.ProfileID, t.key.Target)
	}
	if prediction := t.servicePrediction; prediction != nil {
		live := t.learner.cache.view.Load()
		now := t.learner.clock().UnixMilli()
		if now < t.issued || now >= prediction.until || !t.serviceCostAgrees(live, prediction, now) {
			return false
		}
		if _, _, ok := t.siblingSignals(live, prediction.proof.keys, prediction.original, prediction.winner, now, now); !ok {
			return false
		}
	}
	if h := t.relatedHint; h != nil {
		return h.current(t.learner.core.interactions.Load()) &&
			scopedTransferControlEnabled(t.learner.collection.private.store, t.key.Scope.ProfileID, t.key.Target)
	}
	if r := t.interaction; r != nil {
		view := t.learner.core.interactions.Load()
		if t.revisit {
			live := t.learner.cache.view.Load()
			return live != nil && live.revisits[r.key] != nil && &live.revisits[r.key].row == r &&
				view != nil && view.exact[r.key] == nil && scopedTransferControlEnabled(t.learner.collection.private.store, t.key.Scope.ProfileID, t.key.Target)
		}
		return view != nil && view.exact[r.key] == r &&
			scopedTransferControlEnabled(t.learner.collection.private.store, t.key.Scope.ProfileID, t.key.Target)
	}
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
	if !prior.ticket.registryCurrent() || !prior.ticket.historyCurrent() || prior.retired.Load() || prior.ticket.key != key || prior.ticket.learner.cache != p.cache || currentNow < prior.issued ||
		currentNow < now || currentNow >= prior.until || !selectionViewCurrentAt(view, key, prior.issued, currentNow) {
		prior.retired.Store(true)
		return false
	}
	if view != nil {
		entry := view.entries[key]
		if prior.issued < entry.responseCut(prior.actual) {
			return false
		}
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
	if a.QUICInitial != b.QUICInitial || a.QUICAddress != b.QUICAddress || !sameScopedSelectionQuery(a.Query, b.Query) || len(a.CandidateChains) != len(b.CandidateChains) {
		return false
	}
	for i, candidate := range a.CandidateChains {
		if candidate.CandidateIdentity != b.CandidateChains[i].CandidateIdentity || !sameScopedNativeChainCustody(candidate.NativeChain, b.CandidateChains[i].NativeChain) {
			return false
		}
	}
	return true
}
