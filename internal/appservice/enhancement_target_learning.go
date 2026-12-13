package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

var ErrRuntimeEnhancementTargetLearning = errors.New("enhancement learning: current native scoped evidence is unavailable")

const maxRuntimeEnhancementTargetPairs = 256

// Query is detached native metadata, never evidence or authority. The trusted
// mobile reader supplies the actual synchronous occurrence, current DNS and
// retained branch IDs; strings from diagnostic events cannot create facts.
type RuntimeEnhancementTargetQuery struct {
	AutomaticGroupSHA256                                      string                       `json:",omitempty"`
	CandidateWindow                                           uint16                       `json:",omitempty"`
	SpeedDestination                                          RuntimeSpeedPriorDestination `json:"-"`
	RuleProviderSemanticSHA256                                string
	Target                                                    routing.TargetDescriptor
	DNSContextID, RuleSpace, RuleFingerprint, OriginalAdapter string
	BindingOrdinal                                            uint32
	Candidates                                                []routing.ScopedNativeRankCandidate
	OriginalCandidateIdentity                                 string
}

type RuntimeEnhancementTargetOutcome struct {
	Query                                         RuntimeEnhancementTargetQuery
	CandidateIdentity, AttemptID, Kind, ErrorKind string
	StartedAtUnixMS, ObservedAtUnixMS, ElapsedMS  int64
	UploadBytes, DownloadBytes                    uint64
	CloseFailed                                   bool
	ClosedBulkProgress                            bool
	AdapterChain                                  []string
	OriginAddress                                 string `json:"-"`
	RequestedAddress                              string
	DestinationIsFakeIP                           bool
	StartedUnixNS, ObservedUnixNS                 int64
	Windows                                       []RuntimeEnhancementTransferWindow
	Flow                                          *RuntimeEnhancementTargetFlow
	Trial                                         *RuntimeEnhancementTransferTrial
	Selection                                     *RuntimeEnhancementTargetSelectionFacts
	NativeChain                                   RuntimeEnhancementTargetNativeChainCustody
}

type RuntimeEnhancementTransferWindow = model.RuntimeTransferWindow

// Only the trusted composition wraps a private native outcome, not a JSON
// event. Current must authenticate the retained actual actor/occurrence/leaf,
// exact source/owner/DNS/network and this exact Lease. Core independently
// verifies that lease against its complete current confirmed cohort.
type RuntimeEnhancementTargetOutcomeWitness interface {
	Current() bool
	Lease() *RuntimeEnhancementExecutionLease
	Facts() RuntimeEnhancementTargetOutcome
}

// Optional trusted private receipt facet, not a DTO or serialized duration.
// The Native implementation independently authenticates the actual DIRECT
// winning socket and its original actor/attempt before returning this timing.
type RuntimeEnhancementTargetConnectTimingWitness interface {
	TargetTCPConnectTiming() (RuntimeEnhancementTargetConnectTiming, bool)
}

type RuntimeEnhancementTargetConnectTiming struct {
	AttemptID, CandidateIdentity      string
	Elapsed                           time.Duration
	StartedAtUnixMS, FinishedAtUnixMS int64
}

type RuntimeEnhancementTargetHealth struct {
	Health                             []routing.ScopedNativeRankHealth
	ObservedAtUnixMS, ValidUntilUnixMS int64
	TransferComparison                 *routing.TargetTransferComparison
	TransferTrialPreference            *routing.TransferTrialPreference
	TransferCollectionPreference       *routing.TransferCollectionPreference
	Trial                              *RuntimeEnhancementTransferTrial
	ComparisonIdentitySHA256           string
	ChainGuard                         *RuntimeEnhancementTransferChainGuard
}

type RuntimeEnhancementTargetIngestResult struct{ Accepted, Ignored int }

// Settlement is a delivery ACK, never source/lease/execution authority. Only
// an exact ordinary failed-attempt event retained by the committed bounded
// ledger may acknowledge its original opaque carrier.
type runtimeEnhancementNonFlowSettlement struct {
	witness RuntimeEnhancementTargetOutcomeWitness
	key     runtimeEnhancementLearningKey
	event   routing.TargetObservation
	facts   RuntimeEnhancementTargetOutcome
	prior   bool
}

func scopedNonFlowEventRetained(entry runtimeEnhancementTargetLearningEntry, event routing.TargetObservation, facts RuntimeEnhancementTargetOutcome) bool {
	if !entry.nativeAuthenticated || facts.Kind != "adapter_error" || facts.Flow != nil || facts.Trial != nil {
		return false
	}
	found := false
	for _, record := range entry.snapshot.Records {
		for _, retained := range record.Events {
			admission := retained.CoreAdmission
			retained.CoreAdmission = routing.TargetColdAdmission{}
			if retained == event && admission.TargetEpoch == record.TargetEpoch && admission.TargetEpoch != 0 &&
				admission.SourcePlanIdentitySHA256 == event.PlanIdentitySHA256 && admission.SourcePlanGeneration == event.PlanGeneration {
				found = true
			}
		}
	}
	if !found {
		return false
	}
	if facts.Query.Target.Identity.Protocol == routing.TargetUDP {
		attempt, ok := lookupScopedDatagramAttempt(entry, facts.AttemptID)
		return ok && attempt.Stage == "adapter_error" && attempt.CandidateIdentity == facts.CandidateIdentity &&
			attempt.StartedAtUnixMS == facts.StartedAtUnixMS && attempt.ObservedAtUnixMS == facts.ObservedAtUnixMS
	}
	if facts.Selection != nil && validScopedSelection(*facts.Selection) {
		for _, adoption := range entry.adoptions {
			if adoption.AttemptID == facts.AttemptID && adoption.Stage == facts.Kind && adoption.CandidateIdentity == facts.CandidateIdentity &&
				adoption.ObservedAtUnixMS == facts.ObservedAtUnixMS && adoption.Selection == *facts.Selection &&
				adoption.UploadBytes == facts.UploadBytes && adoption.DownloadBytes == facts.DownloadBytes && slices.Equal(adoption.AdapterChain, facts.AdapterChain) {
				return true
			}
		}
		return false
	}
	return true
}

func acknowledgeScopedNonFlowSettlement(view *runtimeEnhancementTargetLearningView, rows []runtimeEnhancementNonFlowSettlement) {
	if view == nil {
		return
	}
	for _, row := range rows {
		if row.prior && (!enhancementLearningWitnessCurrent(row.witness) || !row.witness.Lease().Current()) {
			continue
		}
		if !scopedNonFlowEventRetained(view.entries[row.key], row.event, row.facts) {
			continue
		}
		if ack, ok := row.witness.(interface{ AcknowledgeCommittedTargetObservation() }); ok {
			// A faulty private callback cannot undo the already committed view.
			// Its original carrier stays pending; exact durable redelivery does
			// not rewrite evidence, refresh samples or create a new transaction.
			func() {
				defer func() { _ = recover() }()
				ack.AcknowledgeCommittedTargetObservation()
			}()
		}
	}
}

// This process-local reader owns no execution permission and cannot be
// serialized. Durable history has no private native custody. Revalidated
// startup consent may separately project only original passive health after
// matching current trusted branch semantics; it never authenticates the raw entry.
type RuntimeEnhancementTargetLearner struct {
	private *runtimeEnhancementTargetLearner
}

type runtimeEnhancementTargetLearner struct {
	core         *sqliteCoreStateStore
	collection   *RuntimeEnhancementExecutionCollection
	cache        *runtimeEnhancementTargetLearningStore
	keys         map[*RuntimeEnhancementExecutionLease]runtimeEnhancementLearningScopeKey
	clock        func() time.Time
	profile      routing.ProfileIdentity
	generation   uint64
	network      routing.NetworkContext
	policySHA256 string
}

type runtimeEnhancementLearningScopeKey struct {
	ProfileID, ContentSHA256, ConfigurationRevision, Lineage   string
	RecordID, RecordSHA256, ScopeSHA256, CatalogIdentitySHA256 string
	CollectionEpoch, SlotEpoch                                 uint64
	Publication                                                RuntimeCatalogPublication
	Network                                                    routing.NetworkContext
}

type runtimeEnhancementLearningKey struct {
	AutomaticGroupSHA256                                      string `json:",omitempty"`
	CandidateWindow                                           uint16 `json:",omitempty"`
	RuleProviderSemanticSHA256                                string `json:",omitempty"`
	Scope                                                     runtimeEnhancementLearningScopeKey
	DNSContextID, RuleSpace, RuleFingerprint, OriginalAdapter string
	BindingOrdinal                                            uint32
	Target                                                    routing.TargetIdentity
}

type runtimeEnhancementTargetLearningEntry struct {
	fallbackConnect            *scopedFallbackConnect
	shortBudget                *runtimeShortExplorationBudget
	shortOffer                 *runtimeShortExplorationOffer
	automaticGroupCurrent      func(context.Context) bool // Original non-refreshing native group versions; never restored.
	candidates                 []routing.ScopedNativeRankCandidate
	paths                      []routing.BoundPathRef
	snapshot                   routing.TargetEvidenceSnapshot
	lastUsed                   int64
	order                      string
	nativeAuthenticated        bool                               // Never persisted; raw storage/JSON cannot mint health.
	nativeAuthenticationOrigin string                             // Closed private diagnostic only; never persisted or authority.
	passiveQualification       *runtimeScopedPassiveQualification // Durable fact qualification, never receipt/trial custody.
	completedPassive           *runtimeCompletedPassiveHealth     // Sealed only by an exact durable terminal; never loaded from JSON.
	lastTLSHelloRace           *RuntimeEnhancementTLSHelloRace
	udpTransfer                *udpTransferLedger
	transfer                   *runtimeScopedTransferState
	transferAuthenticated      bool                             // Never revived from durable samples by one new flow.
	trial                      *RuntimeEnhancementTransferTrial // Never persisted or reconstructed.
	adoptions                  []RuntimeEnhancementTargetTransferAdoption
	speedCohort                string
	speedSamples               map[string]speedPriorSampleWitness         // Only original authenticated flow receipts, never restored.
	chainCaptures              map[string]runtimeScopedNativeChainCapture // Never persisted; names cannot mint native custody.
	chainFence                 *runtimeScopedTransferChainFence           // Shared fail-safe across immutable view copies.
	comparisonFence            *runtimeScopedComparisonWriteFence         // Failed writes withdraw RAM views without restoring trial credit.
	comparisonEpoch            uint64                                     // Epoch sealed only by this entry's successful decisive transaction.
	proxySetups                []runtimeScopedProxySetup                  // Bounded private ACK observations, never restored from raw storage.
	responseStarts             []runtimeScopedResponseStart               // Original private I/O receipts, never restored from raw storage.
	datagramAttempts           []RuntimeEnhancementDatagramAttempt        // Detached accepted UDP diagnostics, never execution custody.
	datagramAttemptsTruncated  bool
}

// Snapshot the inputs that could make a cold selection warm or put a trial
// in progress. A publication during inspection or either attempt withdraws
// the race without refreshing its original Rank decision.
type scopedTLSRaceLearning struct {
	priors   *speedPriorView
	transfer *runtimeScopedTransferState
	trial    *RuntimeEnhancementTransferTrial
}

func (p *runtimeEnhancementTargetLearner) tlsRaceLearning(key runtimeEnhancementLearningKey) (state scopedTLSRaceLearning) {
	if p.core != nil {
		state.priors = p.core.priors.view.Load()
	}
	if view := p.cache.view.Load(); view != nil {
		entry := view.entries[key]
		state.transfer, state.trial = entry.transfer, entry.trial
	}
	return
}

type runtimeCompletedPassiveHealth struct {
	explorationStreams map[string]RuntimeEnhancementTargetNativeChainMetadata // RAM only, indexed by settled stream digest.
	responseStarts     []runtimeScopedResponseStart
	snapshot           routing.TargetEvidenceSnapshot
	adoptions          []RuntimeEnhancementTargetTransferAdoption
	chainCaptures      map[string]runtimeScopedNativeChainCapture
	chainFence         *runtimeScopedTransferChainFence
	checkpoint         *runtimeCompletedTransferCheckpoint
}

// RAM-only credit from exact durably settled flows, never from stored history.
// The original opaque trial may accompany its sealed baseline; its native
// allowance and one-way suspension/fences are never copied or reconstructed.
type runtimeCompletedTransferCheckpoint struct {
	trialIssued     bool                                // Same-cohort no-reissue marker, never execution credit.
	pending         *runtimeCompletedTransferCheckpoint // Dependency-only original capability; never published.
	trial           *RuntimeEnhancementTransferTrial
	transfer        runtimeScopedTransferState
	candidates      []routing.ScopedNativeRankCandidate
	paths           []routing.BoundPathRef
	chainCaptures   map[string]runtimeScopedNativeChainCapture
	chainFence      *runtimeScopedTransferChainFence
	comparisonFence *runtimeScopedComparisonWriteFence
	comparisonEpoch uint64
}

const (
	nativeAuthenticationRawLoad                 = "raw_load"
	nativeAuthenticationUncertainPersist        = "uncertain_persist"
	nativeAuthenticationPostPersistFlowWithdraw = "postpersist_flow_withdraw"
)

type runtimeEnhancementTargetLearningView struct {
	entries                    map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry
	observedAt, discardThrough int64
	barriers                   []runtimeEnhancementTargetClearBarrier
}

type runtimeEnhancementTargetLearningStore struct {
	mu                 sync.Mutex // Async control lane only; a socket/read never takes this lock.
	view               atomic.Pointer[runtimeEnhancementTargetLearningView]
	savedAuthenticated map[string]map[runtimeEnhancementLearningKey]bool
	flowsMu            sync.Mutex // Bounded memory-only admission; never a persistence lock.
	flows              map[*RuntimeEnhancementTargetFlow]bool
	flowTombstones     map[runtimeScopedFlowReplayKey]runtimeScopedFlowTombstone
	flowAdmissionFloor int64                                       // Original native start nanoseconds; not an evidence/DNS deadline.
	selection          atomic.Pointer[runtimeScopedSelectionStore] // Memory-only actual adoption; never serialized/restored.
}

func (RuntimeEnhancementTargetLearner) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTargetLearner) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}

func (s *Service) PrepareRuntimeEnhancementTargetLearning(ctx context.Context, c *RuntimeEnhancementExecutionCollection) (*RuntimeEnhancementTargetLearner, error) {
	if ctx == nil || ctx.Err() != nil || c == nil || c.private == nil || !c.Current() {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	p := c.private
	if p.store != s.stateStore() {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	policyID, err := routing.CanonicalPolicySHA256(p.planning.Behavior)
	if err != nil {
		return nil, err
	}
	if !p.store.mu.TryLock() {
		return nil, context.DeadlineExceeded
	}
	if p.store.scopedEnhancementLearning == nil {
		p.store.scopedEnhancementLearning = newRuntimeEnhancementTargetLearningStore(p.store.state.RuntimeScopedTargetCache)
	}
	core := p.store.coreState
	cache := p.store.scopedEnhancementLearning
	p.store.mu.Unlock()
	l := &runtimeEnhancementTargetLearner{core: core, collection: c, cache: cache, keys: make(map[*RuntimeEnhancementExecutionLease]runtimeEnhancementLearningScopeKey), clock: p.clock,
		profile: p.planning.Profile, generation: p.planning.Generation, network: p.planning.Network, policySHA256: policyID}
	for _, lease := range p.leases {
		b, lp := lease.private.binding, lease.private
		l.keys[lease] = runtimeEnhancementLearningScopeKey{ProfileID: b.ProfileID, ContentSHA256: b.ProfileContentSHA256, ConfigurationRevision: b.ConfigurationRevision,
			Lineage: lp.version.Lineage, RecordID: b.RecordID, RecordSHA256: b.RecordSHA256, ScopeSHA256: b.ScopeSHA256, CatalogIdentitySHA256: b.CatalogIdentitySHA256,
			CollectionEpoch: lp.collectionEpoch, SlotEpoch: lp.slotEpoch, Publication: b.Publication, Network: l.network}
	}
	if ctx.Err() != nil || !c.Current() {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	return &RuntimeEnhancementTargetLearner{private: l}, nil
}

func (l *RuntimeEnhancementTargetLearner) Current() bool {
	return l != nil && l.private != nil && l.private.collection.Current()
}

func (l *RuntimeEnhancementTargetLearner) currentWithContext(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil || l == nil || l.private == nil {
		return false
	}
	if _, bounded := ctx.Deadline(); !bounded {
		return l.Current()
	}
	current, _ := l.private.collection.CurrentWithContext(ctx)
	return current
}

func (p *runtimeEnhancementTargetLearner) key(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, now int64) (runtimeEnhancementLearningKey, bool) {
	scope, ok := p.keys[lease]
	if !ok || lease == nil || lease.private == nil || routing.ValidateTargetIdentity(q.Target.Identity) != nil ||
		!runtimeCatalogBoundedText(q.DNSContextID, 256) || !runtimeCatalogBoundedText(q.RuleSpace, 256) || !validConfigurationRevision(q.RuleFingerprint) ||
		!runtimeCatalogBoundedText(q.OriginalAdapter, 256) || len(q.Candidates) == 0 || len(q.Candidates) > routing.MaxRoutePlanCandidates || q.CandidateWindow > routing.MaxPolicyPaths {
		return runtimeEnhancementLearningKey{}, false
	}
	b := lease.private.binding
	if q.AutomaticGroupSHA256 != "" && !validConfigurationRevision(q.AutomaticGroupSHA256) || q.RuleProviderSemanticSHA256 != "" && !validConfigurationRevision(q.RuleProviderSemanticSHA256) {
		return runtimeEnhancementLearningKey{}, false
	}
	name := ""
	if b.Scope.Group != nil {
		name = b.Scope.Group.Name
	}
	if rule := enhancementScopeRule(b.Scope); rule != nil {
		name = rule.OriginalAdapter
		if q.RuleSpace != rule.RuleSpace || q.RuleFingerprint != rule.RuleFingerprint || q.BindingOrdinal != rule.BindingOrdinal ||
			q.RuleProviderSemanticSHA256 != rule.RuleProviderSemanticSHA256 {
			return runtimeEnhancementLearningKey{}, false
		}
	}
	if b.Scope.Kind == "target" {
		target, valid := enhancementScopeTarget(b.Scope)
		if !valid || target != q.Target.Identity {
			return runtimeEnhancementLearningKey{}, false
		}
	}
	if name == "" || q.OriginalAdapter != name || q.Target.DNSValidUntilUnixMS < 0 || q.Target.DNSValidUntilUnixMS != 0 && q.Target.DNSValidUntilUnixMS <= now {
		return runtimeEnhancementLearningKey{}, false
	}
	return runtimeEnhancementLearningKey{AutomaticGroupSHA256: q.AutomaticGroupSHA256, CandidateWindow: q.CandidateWindow, RuleProviderSemanticSHA256: q.RuleProviderSemanticSHA256, Scope: scope, DNSContextID: q.DNSContextID, RuleSpace: q.RuleSpace, RuleFingerprint: q.RuleFingerprint,
		OriginalAdapter: q.OriginalAdapter, BindingOrdinal: q.BindingOrdinal, Target: q.Target.Identity}, true
}

// CandidateWindow chooses which authorized group members to qualify for this
// target's next flow. A success keeps its window and a window with only fresh
// failures yields to an untried one. Rank still validates the complete chosen
// set, permission and live chain before any socket is allocated.
func (l *RuntimeEnhancementTargetLearner) CandidateWindow(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, count int, automaticGroupForWindow func(uint16) string) uint16 {
	if l == nil || l.private == nil || count <= 0 || count > routing.MaxPolicyPaths {
		return 1
	}
	p := l.private
	view := p.cache.view.Load()
	now := p.clock().UnixMilli()
	key, ok := p.key(lease, q, now)
	if !ok || view == nil || view.observedAt > now {
		return 1
	}
	var unknown uint16
	oldest := int64(math.MaxInt64)
	firstRetry := uint16(1)
	for window := uint16(1); int(window) <= count; window++ {
		key.CandidateWindow = window
		if automaticGroupForWindow != nil {
			key.AutomaticGroupSHA256 = automaticGroupForWindow(window)
		}
		entry := view.entries[key]
		healthy, failure := entry.candidateWindowEvidence(q, now)
		if healthy {
			if latest := p.cache.view.Load(); latest != view && (latest == nil || !selectionViewAllowsIssued(latest, key, view.observedAt)) {
				return 1
			}
			return window
		}
		if failure == 0 && unknown == 0 {
			unknown = window
		}
		if failure < oldest {
			oldest, firstRetry = failure, window
		}
	}
	if unknown != 0 {
		return unknown
	}
	return firstRetry
}

// Keep a group with a live usable path. Failure-only windows need only the
// last actual failure to order retries, including single UDP setup failures.
func (entry runtimeEnhancementTargetLearningEntry) candidateWindowEvidence(q RuntimeEnhancementTargetQuery, now int64) (bool, int64) {
	if !entry.nativeAuthenticated || len(entry.candidates) != len(entry.paths) || len(entry.candidates) > routing.MaxRoutePlanCandidates {
		return false, 0
	}
	var current [routing.MaxRoutePlanCandidates]bool
	for i, candidate := range entry.candidates {
		if scopedTransferCandidateChainWithdrawn(entry, candidate.Identity) {
			continue
		}
		capture, found := entry.chainCaptures[candidate.Identity]
		current[i] = !found || scopedNativeChainCaptureCurrent(capture)
	}
	var latestFailure int64
	var hasSuccess bool
	for _, record := range entry.snapshot.Records {
		if record.Key.Target != q.Target.Identity || record.Key.VerificationID != "" {
			continue
		}
		i := slices.Index(entry.paths, record.Key.Path)
		if i < 0 || !current[i] {
			continue
		}
		for _, event := range record.Events {
			if event.ValidUntilUnixMS <= now || event.ObservedAtUnixMS > now {
				continue
			}
			switch event.Outcome {
			case routing.TargetEvidenceSuccess:
				hasSuccess = true
			case routing.TargetEvidenceFailure:
				if event.FailureCode != routing.TargetFailureZeroDownloadStall {
					latestFailure = max(latestFailure, event.ObservedAtUnixMS)
				}
			}
		}
	}
	if !hasSuccess {
		return false, latestFailure
	}
	evidence, err := runtimeEnhancementTargetEvidenceAt(entry.snapshot, now)
	if err != nil {
		return false, 0
	}
	health := entry.passiveRankHealth(routing.PathHealthSnapshot{ContextID: evidence.Scope.NetworkContextID}, evidence, q.Target.Identity, q.OriginalCandidateIdentity, now)
	for _, row := range health.Paths {
		if row.State != routing.PathHealthHealthy {
			continue
		}
		i := slices.Index(entry.paths, row.Path)
		if i >= 0 && current[i] {
			return true, 0
		}
	}
	return false, latestFailure
}

// Read is bounded pure memory. The supplied native time is only an upper/lower
// sanity hint; the independently retained Core clock determines freshness.
// Reads and new read captures never alter raw sample times or expiry.
func (l *RuntimeEnhancementTargetLearner) Read(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, nativeNow int64) (RuntimeEnhancementTargetHealth, bool) {
	return l.readWithReason(lease, q, nativeNow, nil)
}

// RecordedTCPStallFallback verifies a retained failure from the exact attempt
// and the current Rank input. A generic monitor observation cannot grant a retry.
func (l *RuntimeEnhancementTargetLearner) RecordedTCPStallFallback(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, candidate, attempt string, now int64) bool {
	if !l.Current() || q.Target.Identity.Protocol != routing.TargetTCP {
		return false
	}
	view := l.private.cache.view.Load()
	health, ok := l.Read(lease, q, now)
	if !ok || view == nil || view != l.private.cache.view.Load() {
		return false
	}
	var stalled, alternate bool
	for _, row := range health.Health {
		if row.Identity == candidate {
			stalled = row.Health.State == routing.PathHealthUnhealthy && row.Health.CircuitOpenUntilUnixMS > now
		} else if row.Health.State == routing.PathHealthHealthy {
			alternate = true
		}
	}
	if !stalled || !alternate {
		return false
	}
	key, ok := l.private.key(lease, q, now)
	if !ok {
		return false
	}
	entry, found := view.entries[key]
	if !found || !entry.nativeAuthenticated {
		return false
	}
	index := slices.IndexFunc(entry.candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == candidate })
	if index < 0 || index >= len(entry.paths) {
		return false
	}
	for _, record := range entry.snapshot.Records {
		if record.Key.Path != entry.paths[index] {
			continue
		}
		if record.Key.Target != q.Target.Identity || record.Key.Level != routing.TargetEvidenceBidirectional {
			continue
		}
		for _, event := range record.Events {
			// Transfer events suffix AttemptID with the window sequence.
			// RequestID is the exact original socket attempt from the monitor.
			if event.RequestID == attempt && event.FailureCode == routing.TargetFailureTCPResponseTimeout &&
				event.ObservedAtUnixMS == record.Summary.LastObservedUnixMS && event.ValidUntilUnixMS > now {
				return view == l.private.cache.view.Load() && l.Current()
			}
		}
	}
	return false
}

// readWithReason optionally copies the reason from this original read into a
// caller-local diagnostic. It adds no freshness checks and owns no authority;
// in particular a reason cannot substitute for a current lease or native flow.
func (l *RuntimeEnhancementTargetLearner) readWithReason(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, nativeNow int64, reason *string) (RuntimeEnhancementTargetHealth, bool) {
	return l.readWithContextReason(context.Background(), lease, q, nativeNow, reason)
}

func (l *RuntimeEnhancementTargetLearner) readWithContextReason(ctx context.Context, lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, nativeNow int64, reason *string) (RuntimeEnhancementTargetHealth, bool) {
	setReason := func(value string) {
		if reason != nil {
			*reason = value
		}
	}
	if !l.currentWithContext(ctx) {
		setReason("learner_current")
		return RuntimeEnhancementTargetHealth{}, false
	}
	p := l.private
	view := p.cache.view.Load()
	now := p.clock().UnixMilli()
	if nativeNow <= 0 || nativeNow > now || now-nativeNow > 1000 {
		setReason("native_time")
		return RuntimeEnhancementTargetHealth{}, false
	}
	key, ok := p.key(lease, q, now)
	if !ok {
		setReason("key_invalid")
		return RuntimeEnhancementTargetHealth{}, false
	}
	if view == nil {
		setReason("view_missing")
		return RuntimeEnhancementTargetHealth{}, false
	}
	if now < view.observedAt {
		setReason("view_time")
		return RuntimeEnhancementTargetHealth{}, false
	}
	stillCurrent := func() bool {
		if !l.currentWithContext(ctx) {
			return false
		}
		latest := p.cache.view.Load()
		return latest == view || latest != nil && selectionViewAllowsIssued(latest, key, view.observedAt)
	}
	entry, ok := view.entries[key]
	if !ok || !entry.nativeAuthenticated {
		if resumed, valid := p.resumedPassiveHealth(lease, key, q, view, now); valid {
			if !stillCurrent() {
				setReason("final_current")
				return RuntimeEnhancementTargetHealth{}, false
			}
			setReason("resumed_passive_health")
			return resumed, true
		}
	}
	if !ok {
		setReason("entry_missing")
		return RuntimeEnhancementTargetHealth{}, false
	}
	if !entry.nativeAuthenticated {
		switch entry.nativeAuthenticationOrigin {
		case nativeAuthenticationRawLoad, nativeAuthenticationUncertainPersist, nativeAuthenticationPostPersistFlowWithdraw:
			setReason("native_unauthenticated_" + entry.nativeAuthenticationOrigin)
		default:
			setReason("native_unauthenticated")
		}
		return RuntimeEnhancementTargetHealth{}, false
	}
	if entry.automaticGroupCurrent != nil && !entry.automaticGroupCurrent(ctx) {
		setReason("health_chain_not_current")
		return RuntimeEnhancementTargetHealth{}, false
	}
	if !sameEnhancementLearningCandidates(q.Candidates, entry.candidates) {
		setReason("candidates_changed")
		return RuntimeEnhancementTargetHealth{}, false
	}
	evidence, err := runtimeEnhancementTargetEvidenceAt(entry.snapshot, now)
	if err != nil {
		setReason("evidence_declined")
		return RuntimeEnhancementTargetHealth{}, false
	}
	base := routing.PathHealthSnapshot{ContextID: p.network.OpaqueID, Paths: []routing.PathHealth{}}
	projected := entry.passiveRankHealth(base, evidence, q.Target.Identity, q.OriginalCandidateIdentity, now)
	result := RuntimeEnhancementTargetHealth{ObservedAtUnixMS: entry.snapshot.ObservedAtUnixMS, ValidUntilUnixMS: projected.ValidUntilUnixMS}
	var chainWithdrawn, chainNotCurrent bool
	for _, row := range projected.Paths {
		for i, path := range entry.paths {
			if row.Path == path {
				if scopedTransferCandidateChainWithdrawn(entry, entry.candidates[i].Identity) {
					chainWithdrawn = true
					continue
				}
				if capture, exists := entry.chainCaptures[entry.candidates[i].Identity]; exists && !scopedNativeChainCaptureCurrentWithContext(ctx, capture) {
					chainNotCurrent = true
					continue
				}
				row.Path = routing.BoundPathRef{}
				result.Health = append(result.Health, routing.ScopedNativeRankHealth{Identity: entry.candidates[i].Identity, Health: row})
				break
			}
		}
	}
	projectScopedProxySetup(entry, key.Target, now, &result)
	projectScopedResponseStart(entry, key.Target, now, &result)
	p.projectScopedTransferWithContext(ctx, entry, now, &result)
	if entry.udpTransfer != nil && scopedTransferControlEnabled(p.collection.private.store, key.Scope.ProfileID, key.Target) && scopedComparisonWriteCurrent(entry) && scopedTransferNativeChainCustodyCurrentWithContext(ctx, entry) {
		if c := scopedEntryComparison(entry, key, now); c != nil {
			result.TransferComparison = c
			result.ComparisonIdentitySHA256 = scopedTransferComparisonIdentity(key, runtimeTransferDecision{}, c)
			if result.ValidUntilUnixMS <= now {
				result.ValidUntilUnixMS = c.ValidUntilUnixMS
				result.ObservedAtUnixMS = c.ObservedAtUnixMS
			}
		}
	}
	if entry.transfer != nil && result.TransferComparison != nil {
		decision, _ := scopedTransferSelectedComparison(entry.transfer, now)
		result.ComparisonIdentitySHA256 = scopedTransferComparisonIdentity(key, decision, result.TransferComparison)
	}
	result.ChainGuard = p.scopedTransferChainGuard(key, lease, entry, result.ComparisonIdentitySHA256)
	if len(result.Health) == 0 && result.TransferComparison == nil && result.TransferTrialPreference == nil && result.TransferCollectionPreference == nil {
		switch {
		case chainWithdrawn && !chainNotCurrent:
			setReason("health_chain_withdrawn")
		case chainNotCurrent && !chainWithdrawn:
			setReason("health_chain_not_current")
		default:
			setReason("health_empty")
		}
		return RuntimeEnhancementTargetHealth{}, false
	}
	if result.ValidUntilUnixMS <= now {
		setReason("health_expired")
		return RuntimeEnhancementTargetHealth{}, false
	}
	if !stillCurrent() {
		setReason("final_current")
		return RuntimeEnhancementTargetHealth{}, false
	}
	setReason("accepted")
	return result, true
}

// Summaries are time-dependent: expiry of an old unknown observation must not
// hide newer live dial failures (or extend an old success). Reduce a detached
// copy with the existing reducer and no new events. Neither durable history,
// original sample deadlines nor private native custody changes on a read.
func runtimeEnhancementTargetEvidenceAt(snapshot routing.TargetEvidenceSnapshot, now int64) (routing.TargetEvidenceSnapshot, error) {
	return routing.ReduceTargetEvidence(routing.ReduceTargetEvidenceInput{Previous: snapshot, Scope: snapshot.Scope, ScopeEpoch: snapshot.ScopeEpoch, NowUnixMS: now})
}

func sameEnhancementLearningCandidates(a, b []routing.ScopedNativeRankCandidate) bool {
	if len(a) != len(b) {
		return false
	}
	for _, candidate := range a {
		count := 0
		for _, other := range b {
			if candidate == other {
				count++
			}
		}
		if count != 1 {
			return false
		}
	}
	return true
}

// A closed client can leave an inconclusive original dial and real two-way
// handshake bytes on the fallback. Keep both facts, but require a conclusive
// outcome on the original before those bytes alone can displace it.
func (entry runtimeEnhancementTargetLearningEntry) passiveRankHealth(base routing.PathHealthSnapshot, evidence routing.TargetEvidenceSnapshot, target routing.TargetIdentity, original string, now int64) routing.PathHealthSnapshot {
	health := runtimeEnhancementTargetRankHealth(base, evidence, target, now)
	if target.Protocol != routing.TargetTCP || original == "" {
		return health
	}
	for i, candidate := range entry.candidates {
		if candidate.Identity != original {
			continue
		}
		inconclusive := false
		for _, record := range evidence.Records {
			if record.Key.Target != target || record.Key.Path != entry.paths[i] || record.Key.VerificationID != "" {
				continue
			}
			summary := record.Summary
			if summary.SuccessCount > 0 || summary.FailureCount > 0 {
				return health
			}
			if record.Key.Level == routing.TargetEvidenceDial && (summary.UnknownCount > 0 || summary.CancelledCount > 0) {
				inconclusive = true
			}
		}
		// The fallback may close before the original dial receipt is committed.
		// Its connect timing and handshake bytes still describe just one socket.
		health.Paths = slices.DeleteFunc(health.Paths, func(row routing.PathHealth) bool {
			return row.State == routing.PathHealthHealthy &&
				(inconclusive || entry.onlyUnconfirmedFallback(evidence, row.Path, target, original, now))
		})
		break
	}
	return health
}

// A DIRECT connect can arrive before the adapter return. Keep the last such
// fallback identity in RAM without inventing a return or a second observation.
type scopedFallbackConnect struct {
	attempt, candidate, original string
}

func coldFallback(s RuntimeEnhancementTargetSelectionFacts) bool {
	return s.ActualAttemptLane == "ordered_prebusiness_fallback" && s.RankBasis == string(routing.RoutePlanReasonOriginalPreferred)
}

// Only DIRECT can publish target TCP connect timing ahead of its adapter
// return. Keep independent proxy fallback observations eligible for ranking.
// It cannot establish a failure on the selected path or supply positive health.
func (entry runtimeEnhancementTargetLearningEntry) onlyUnconfirmedFallback(evidence routing.TargetEvidenceSnapshot, path routing.BoundPathRef, target routing.TargetIdentity, original string, now int64) bool {
	i := slices.Index(entry.paths, path)
	if i < 0 || i >= len(entry.candidates) || entry.candidates[i].Direction != "direct" {
		return false
	}
	candidate := entry.candidates[i].Identity
	if candidate == original || entry.fallbackConnect == nil && len(entry.adoptions) == 0 {
		return false
	}
	var socket string
	for _, record := range evidence.Records {
		if record.Key.Path != path || record.Key.Target != target || record.Key.VerificationID != "" {
			continue
		}
		for _, event := range record.Events {
			if event.Outcome != routing.TargetEvidenceSuccess || event.ValidUntilUnixMS <= now || event.ObservedAtUnixMS > now {
				continue
			}
			// Connect timing uses a distinct request suffix. Progress windows
			// instead suffix the attempt, retaining the socket as their request.
			id := event.RequestID
			if record.Key.Level == routing.TargetEvidenceDial {
				id = event.AttemptID
			}
			if id == "" || socket != "" && socket != id {
				return false
			}
			socket = id
		}
	}
	if socket == "" {
		return false
	}
	if timing := entry.fallbackConnect; timing != nil && *timing == (scopedFallbackConnect{socket, candidate, original}) {
		return true
	}
	return slices.ContainsFunc(entry.adoptions, func(a RuntimeEnhancementTargetTransferAdoption) bool {
		return a.AttemptID == socket && a.CandidateIdentity == candidate && coldFallback(a.Selection) && a.Selection.SelectedCandidateIdentity == original
	})
}

// Adapter return is only a prior, not proof of a completed remote handshake.
// Ordinary scoped adapter returns therefore need actual two-way bytes for
// availability. Independently authenticated normal DIRECT connect receipts
// may separately prove that target's TCP establishment and connect timing.
// Keep the original bidirectional records untouched and project only their availability
// into existing Rank; connection lifetime is never connect latency or HTTP/TLS
// success. Existing concrete dial failures still supply scoped cooldowns.
func runtimeEnhancementTargetRankHealth(base routing.PathHealthSnapshot, evidence routing.TargetEvidenceSnapshot, target routing.TargetIdentity, now int64) routing.PathHealthSnapshot {
	// A newer UDP path cooldown must survive a reply from a held socket.
	// UDP availability comes from the matched bidirectional rows below.
	result := runtimeTargetRankHealthAtLevel(base, evidence, target, routing.TargetEvidenceDial, now, target.Protocol == routing.TargetTCP)
	for _, record := range evidence.Records {
		if record.Key.Target != target || record.Key.Level != routing.TargetEvidenceBidirectional || record.Key.VerificationID != "" {
			continue
		}
		summary := targetRankSummary(record, now)
		softFailure := target.Protocol == routing.TargetTCP && summary.State == routing.TargetEvidenceDegraded
		stallCooldown := target.Protocol == routing.TargetTCP && summary.State == routing.TargetEvidenceCooling
		if summary.State != routing.TargetEvidenceAvailable && !softFailure && !stallCooldown {
			continue
		}
		if summary.ValidUntilUnixMS <= now || summary.LastObservedUnixMS > now {
			continue
		}
		index := -1
		for i, row := range result.Paths {
			if row.Path == record.Key.Path {
				index = i
				break
			}
		}
		if index < 0 {
			result.Paths = append(result.Paths, routing.PathHealth{Path: record.Key.Path, ContextID: base.ContextID})
			index = len(result.Paths) - 1
		}
		value := &result.Paths[index]
		// An already-established flow can close after newer connection
		// refusals. Its two-way bytes prove that old flow, not new-connect
		// recovery; the existing dial cooldown remains a hard Rank filter.
		if value.State == routing.PathHealthQuarantined || value.State == routing.PathHealthUnhealthy ||
			value.LastObservedUnixMS > summary.LastObservedUnixMS ||
			value.State == routing.PathHealthDegraded && value.LastObservedUnixMS == summary.LastObservedUnixMS && !stallCooldown {
			continue
		}
		var connections map[string]struct{}
		var latestStart int64
		if summary.State == routing.TargetEvidenceAvailable {
			// Each progress window and close carries its original connection
			// identity. They describe the same reachability observation.
			connections = make(map[string]struct{}, len(record.Events))
			for _, event := range record.Events {
				if event.Outcome == routing.TargetEvidenceSuccess && event.ValidUntilUnixMS > now {
					connections[event.RequestID] = struct{}{}
					latestStart = max(latestStart, event.StartedAtUnixMS)
				}
			}
		}
		if value.State == routing.PathHealthDegraded && summary.State == routing.TargetEvidenceAvailable && latestStart <= value.LastObservedUnixMS {
			// Bytes on a connection opened before the refusal cannot prove a
			// later connection can open, even if the old flow closes afterward.
			continue
		}
		if result.ValidUntilUnixMS == 0 || summary.ValidUntilUnixMS < result.ValidUntilUnixMS {
			result.ValidUntilUnixMS = summary.ValidUntilUnixMS
		}
		value.LastObservedUnixMS = summary.LastObservedUnixMS
		if softFailure || stallCooldown {
			value.State = routing.PathHealthDegraded
			value.ConsecutiveFailures = summary.ConsecutiveFailures
			// A fresh failure supplies a fallback preference, without a
			// measured availability rate or an open circuit on its own.
			value.EvidenceCount, value.AvailabilityConfidenceBPS = 0, 0
			if stallCooldown {
				value.State, value.CircuitOpenUntilUnixMS = routing.PathHealthUnhealthy, summary.CooldownUntilUnixMS
				value.EvidenceCount = uint32(summary.FailureCount)
			}
			continue
		}
		value.State = routing.PathHealthHealthy
		value.EvidenceCount = uint32(len(connections))
		value.AvailabilityConfidenceBPS = summary.ConfidenceBPS
		value.CircuitOpenUntilUnixMS, value.ConsecutiveFailures = 0, 0
		// A close frame proves only two-way bytes. It must not erase an
		// independently admitted real DIRECT connect measurement, nor invent
		// one from stream duration when that measurement is absent.
	}
	if target.Protocol == routing.TargetUDP {
		return result
	}
	for _, record := range evidence.Records {
		if record.Key.Target != target || record.Key.Level != routing.TargetEvidenceDial || record.Key.VerificationID != "" ||
			record.Summary.State != routing.TargetEvidenceAvailable || record.Summary.ValidUntilUnixMS <= now || record.Summary.LastObservedUnixMS > now {
			continue
		}
		for i := range result.Paths {
			value := &result.Paths[i]
			if value.Path != record.Key.Path || value.State == routing.PathHealthUnhealthy || value.State == routing.PathHealthQuarantined {
				continue
			}
			value.ConnectLatencyP50MS = record.Summary.LatencyP50MS
			value.ConnectLatencyP95MS = 0 // No independently computed tail statistic.
		}
	}
	return result
}

func enhancementLearningWitnessCurrent(w RuntimeEnhancementTargetOutcomeWitness) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if w == nil || reflect.ValueOf(w).Kind() == reflect.Pointer && reflect.ValueOf(w).IsNil() {
		return false
	}
	return w.Current()
}

// Ingest runs only on the bounded asynchronous control lane. It persists inert
// raw facts before publishing authenticated RAM and advances Core generation,
// not editable configuration or consent epochs. A native
// guard cancellation, local no-attempt or invalid receipt creates no target
// failure. The immutable view is published only after final live fences.
func (l *RuntimeEnhancementTargetLearner) Ingest(ctx context.Context, witnesses []RuntimeEnhancementTargetOutcomeWitness) (RuntimeEnhancementTargetIngestResult, error) {
	result := RuntimeEnhancementTargetIngestResult{}
	if ctx == nil || ctx.Err() != nil || l == nil || l.private == nil || len(witnesses) > 64 {
		return result, ErrRuntimeEnhancementTargetLearning
	}
	ctx, cancel := context.WithTimeout(ctx, runtimeEnhancementCollectionBudget)
	defer cancel()
	p := l.private
	if !l.Current() {
		knownFlow := false
		for _, w := range witnesses {
			if enhancementLearningWitnessCurrent(w) && w.Facts().Flow != nil {
				knownFlow = true
				break
			}
		}
		if !knownFlow {
			return result, ErrRuntimeEnhancementTargetLearning
		}
	}
	if !p.cache.mu.TryLock() {
		return result, context.DeadlineExceeded
	}
	defer p.cache.mu.Unlock()
	now := p.clock().UnixMilli()
	previous := p.cache.view.Load()
	changedFlowKeys := make(map[runtimeEnhancementLearningKey]struct{})
	acceptedWitnesses := []RuntimeEnhancementTargetOutcomeWitness{}
	qualificationEvents := make(map[runtimeEnhancementLearningKey]map[routing.TargetObservation]bool)
	settledNonFlows := []runtimeEnhancementNonFlowSettlement{}
	type datagramSettlement struct {
		w     RuntimeEnhancementTargetOutcomeWitness
		exact RuntimeEnhancementTargetDatagramExchange
		chain []string
		key   runtimeEnhancementLearningKey
	}
	var settledDatagrams []datagramSettlement
	var udpChanges []RuntimeEnhancementTargetOutcomeWitness
	stagedFlows := map[*RuntimeEnhancementTargetFlow]*runtimeTargetTransferStream{}
	stagedShort := map[*runtimeScopedTransferFlow]*runtimeShortExplorationOffer{}
	next := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}, observedAt: now}
	if previous != nil {
		if now < previous.observedAt {
			return result, ErrRuntimeEnhancementTargetLearning
		}
		next.discardThrough = previous.discardThrough
		next.barriers = append([]runtimeEnhancementTargetClearBarrier{}, previous.barriers...)
		p.cache.compactClearBarriers(next, now)
		for key, entry := range previous.entries {
			next.entries[key] = entry
		}
	}
	for _, w := range witnesses {
		if ctx.Err() != nil {
			suspendScopedTransferWithdrawals(previous, next)
			return RuntimeEnhancementTargetIngestResult{}, ErrRuntimeEnhancementTargetLearning
		}
		if !enhancementLearningWitnessCurrent(w) {
			result.Ignored++
			continue
		}
		lease, facts := w.Lease(), w.Facts()
		if facts.Flow != nil {
			flow := facts.Flow
			if flow.private == nil || flow.private.lease != lease || flow.private.learner.cache != p.cache || !flow.Current() {
				result.Ignored++
				continue
			}
			key := flow.private.key
			entry, exists := next.entries[key]
			if !exists {
				var err error
				entry, err = flow.private.learner.newEntry(key, facts.Query, flow.private.facts.ObservedAtUnixMS)
				if err != nil {
					result.Ignored++
					continue
				}
				// The opaque handle was admitted from the real returned adapter
				// while its execution/DNS window was current. Retain that original
				// unknown dial prior, never a renewed health fact, when the first
				// queued passive window arrives after the read capture expires.
				opened := cloneScopedTransferFacts(flow.private.facts)
				opened.Kind = "adapter_return"
				event, seedErr := flow.private.learner.observation(lease, opened, entry, opened.ObservedAtUnixMS)
				if seedErr != nil {
					result.Ignored++
					continue
				}
				entry.snapshot, seedErr = routing.AdmitColdTargetEvidence(routing.ColdTargetEvidenceInput{Previous: entry.snapshot, Scope: entry.snapshot.Scope, ScopeEpoch: entry.snapshot.ScopeEpoch,
					Target: key.Target, SourcePlanIdentitySHA256: event.PlanIdentitySHA256, SourcePlanGeneration: event.PlanGeneration, MinimumPlanGeneration: 1, NowUnixMS: opened.ObservedAtUnixMS, Events: []routing.TargetObservation{event}})
				if seedErr != nil {
					result.Ignored++
					continue
				}
			}
			base := stagedFlows[flow]
			if base == nil {
				base = &flow.private.stream
			}
			stream := cloneScopedTransferStream(base)
			updated, accepted := flow.private.learner.transferOutcome(entry, facts, now, stream, w)
			if !accepted || !enhancementLearningWitnessCurrent(w) {
				result.Ignored++
				continue
			}
			updated.nativeAuthenticated, updated.lastUsed = true, now
			updated.nativeAuthenticationOrigin = ""
			if timing, valid := scopedProxySetupTiming(w, facts); valid {
				updated = retainScopedProxySetup(updated, timing, lease, facts.Query, now)
			}
			if timing, valid := scopedResponseStartTiming(w, facts); valid {
				updated = retainScopedResponseStart(updated, timing, lease, facts.Query, now)
			}
			updated = retainTLSHelloRace(updated, key, w, facts, now)
			updated.adoptions = scopedTransferAdoptions(updated.adoptions, facts)
			stagedFlows[flow] = stream
			if stream.Progress.Terminal {
				updated = flow.private.learner.stageShortExploration(updated, flow.private, facts, now)
				if updated.shortOffer != nil && updated.shortOffer != entry.shortOffer {
					stagedShort[flow.private] = updated.shortOffer
				}
				collectPassiveQualificationEvents(qualificationEvents, key, updated.snapshot, facts.AttemptID)
			}
			next.entries[key] = updated
			changedFlowKeys[key] = struct{}{}
			result.Accepted++
			acceptedWitnesses = append(acceptedWitnesses, w)
			continue
		}
		if !l.Current() {
			result.Ignored++
			continue
		}
		key, ok := p.key(lease, facts.Query, now)
		protocol := facts.Query.Target.Identity.Protocol
		var datagram RuntimeEnhancementTargetDatagramExchange
		datagramValid := false
		udpSetupFailure := false
		if protocol == routing.TargetUDP {
			datagram, datagramValid = scopedDatagramExchange(w, facts)
			udpSetupFailure = scopedDatagramSetupFailure(w, facts)
		}
		if !ok || protocol != routing.TargetTCP && protocol != routing.TargetUDP || protocol == routing.TargetUDP && !datagramValid && !udpSetupFailure ||
			protocol != routing.TargetUDP && (facts.Kind == "datagram_bidirectional" || facts.Kind == routing.TargetFailureQUICInitialTimeout) ||
			facts.StartedAtUnixMS < lease.private.binding.IssuedAtUnixMS || facts.ObservedAtUnixMS < facts.StartedAtUnixMS || facts.ObservedAtUnixMS > now ||
			facts.ObservedAtUnixMS >= lease.private.binding.ValidUntilUnixMS || facts.ObservedAtUnixMS <= next.discardThrough || facts.ElapsedMS < 0 || facts.ElapsedMS > 120000 {
			result.Ignored++
			continue
		}
		if runtimeEnhancementTargetCleared(next, key, facts.StartedAtUnixMS) {
			result.Ignored++
			continue
		}
		entry, found := next.entries[key]
		if !found {
			var err error
			entry, err = p.newEntry(key, facts.Query, now)
			if err != nil {
				result.Ignored++
				continue
			}
		}
		if facts.Trial != nil && facts.Kind == "adapter_error" {
			if updated, stopped := p.stopScopedTransferDial(entry, facts, now); stopped {
				entry = updated
			}
		}
		if !sameEnhancementLearningCandidates(facts.Query.Candidates, entry.candidates) {
			result.Ignored++
			continue
		}
		var established *establishedDatagram
		verifiedTimeout := false
		if datagramValid {
			if facts.Kind == routing.TargetFailureQUICInitialTimeout {
				_, verifiedTimeout = l.datagramTicket(ctx, w, facts)
			} else {
				established, _ = l.AdmitEstablishedDatagram(ctx, w)
			}
			retained, exact := scopedDatagramAttemptRetained(entry, datagram, facts.AdapterChain)
			if retained || scopedDatagramObservationRetained(entry, facts) {
				if retained && exact && established != nil && len(established.windows) > 0 {
					if updated, changed := applyDatagramTransfer(next, entry, key, facts, established, now); changed {
						udpChanges = append(udpChanges, w)
						updated.lastUsed = now
						next.entries[key] = updated
						changedFlowKeys[key] = struct{}{}
						result.Accepted++
						acceptedWitnesses = append(acceptedWitnesses, w)
						settledDatagrams = append(settledDatagrams, datagramSettlement{w, datagram, slices.Clone(facts.AdapterChain), key})
						continue
					}
				}
				// Only a previously durable exact diagnostic can ACK a duplicate.
				// A duplicate of a newly staged row in this batch waits for the
				// original transaction's post-commit settlement below.
				if retained && exact && previous != nil {
					durable := previous.entries[key]
					found, same := scopedDatagramAttemptRetained(durable, datagram, facts.AdapterChain)
					if found && same && durable.nativeAuthenticated && scopedDatagramExactCurrent(w, datagram, facts.AdapterChain) {
						settleScopedDatagramExchange(w, datagram)
					}
				}
				result.Ignored++
				continue
			}
		}
		event, err := p.observation(lease, facts, entry, now)
		if facts.Kind == "target_tcp_connected" {
			if timed, ok := w.(RuntimeEnhancementTargetConnectTimingWitness); ok {
				if timing, confirmed := timed.TargetTCPConnectTiming(); confirmed && timing.AttemptID == facts.AttemptID && timing.CandidateIdentity == facts.CandidateIdentity &&
					timing.StartedAtUnixMS == facts.StartedAtUnixMS && timing.FinishedAtUnixMS == facts.ObservedAtUnixMS &&
					timing.Elapsed >= 0 && timing.Elapsed <= 120*time.Second {
					timingFacts := facts
					timingFacts.Kind, timingFacts.ElapsedMS = "adapter_return", 0
					event, err = p.observation(lease, timingFacts, entry, now)
					if err == nil {
						// One physical attempt emits both actual TCP timing
						// and a separate lazy adapter-return fact. Keep the
						// original AttemptID, but do not collide their request
						// identities or turn UNKNOWN into another success.
						event.RequestID = facts.AttemptID + ":target_tcp_connected"
						event.Outcome, event.ConfidenceBPS = routing.TargetEvidenceSuccess, 10000
						event.LatencyMS = uint32(max(int64(1), timing.Elapsed.Milliseconds()))
					}
				}
			}
		}
		if err != nil || !enhancementLearningWitnessCurrent(w) || !retainScopedBodyHealth(entry.snapshot, event, now) {
			result.Ignored++
			continue
		}
		_, canSettle := w.(interface{ AcknowledgeCommittedTargetObservation() })
		ordinaryFailure := canSettle && facts.Kind == "adapter_error" && facts.Flow == nil && facts.Trial == nil
		if ordinaryFailure && previous != nil && scopedNonFlowEventRetained(previous.entries[key], event, facts) {
			settledNonFlows = append(settledNonFlows, runtimeEnhancementNonFlowSettlement{witness: w, key: key, event: event, facts: facts, prior: true})
			result.Ignored++
			continue
		}
		if udpSetupFailure {
			if _, found := lookupScopedDatagramAttempt(entry, facts.AttemptID); found || scopedDatagramObservationRetained(entry, facts) {
				result.Ignored++
				continue
			}
		}
		updated, err := routing.AdmitColdTargetEvidence(routing.ColdTargetEvidenceInput{Previous: entry.snapshot, Scope: entry.snapshot.Scope, ScopeEpoch: entry.snapshot.ScopeEpoch,
			Target: key.Target, SourcePlanIdentitySHA256: event.PlanIdentitySHA256, SourcePlanGeneration: event.PlanGeneration, MinimumPlanGeneration: 1, NowUnixMS: now, Events: []routing.TargetObservation{event}})
		if err != nil {
			result.Ignored++
			continue
		}
		if protocol == routing.TargetUDP && !scopedDatagramObservationRetained(runtimeEnhancementTargetLearningEntry{candidates: entry.candidates, paths: entry.paths, snapshot: updated}, facts) {
			// The canonical bounded reducer can decline a late older event
			// when its target/path history is full. Do not persist an orphan
			// diagnostic or ACK a receipt that was not retained by that ledger.
			result.Ignored++
			continue
		}
		entry.snapshot, entry.lastUsed = updated, now
		entry.nativeAuthenticated = true
		entry.nativeAuthenticationOrigin = ""
		if timing, valid := scopedProxySetupTiming(w, facts); valid {
			entry = retainScopedProxySetup(entry, timing, lease, facts.Query, now)
		}
		if timing, valid := scopedResponseStartTiming(w, facts); valid {
			entry = retainScopedResponseStart(entry, timing, lease, facts.Query, now)
		}
		if protocol == routing.TargetTCP {
			entry = retainTLSHelloRace(entry, key, w, facts, now)
			if facts.Kind == "target_tcp_connected" && facts.Selection != nil && coldFallback(*facts.Selection) {
				entry.fallbackConnect = &scopedFallbackConnect{facts.AttemptID, facts.CandidateIdentity, facts.Selection.SelectedCandidateIdentity}
			}
			entry.adoptions = scopedTransferAdoptions(entry.adoptions, facts)
		} else if udpSetupFailure {
			entry = retainScopedDatagramAttempt(entry, RuntimeEnhancementDatagramAttempt{
				AttemptID: facts.AttemptID, CandidateIdentity: facts.CandidateIdentity, Stage: "adapter_error",
				StartedAtUnixMS: facts.StartedAtUnixMS, ObservedAtUnixMS: facts.ObservedAtUnixMS, ValidUntilUnixMS: event.ValidUntilUnixMS,
			})
		} else {
			entry = retainScopedDatagramAttempt(entry, scopedDatagramAttemptFromExchange(datagram, event.ValidUntilUnixMS, facts.AdapterChain))
			if established != nil || verifiedTimeout {
				var changed bool
				if entry, changed = applyDatagramTransfer(next, entry, key, facts, established, now); changed {
					udpChanges = append(udpChanges, w)
					changedFlowKeys[key] = struct{}{}
				}
			}
		}
		next.entries[key] = entry
		result.Accepted++
		acceptedWitnesses = append(acceptedWitnesses, w)
		if ordinaryFailure {
			collectPassiveQualificationEvent(qualificationEvents, key, entry.snapshot, event)
			settledNonFlows = append(settledNonFlows, runtimeEnhancementNonFlowSettlement{witness: w, key: key, event: event, facts: facts})
		}
		if datagramValid {
			collectPassiveQualificationEvent(qualificationEvents, key, entry.snapshot, event)
			settledDatagrams = append(settledDatagrams, datagramSettlement{w, datagram, slices.Clone(facts.AdapterChain), key})
		}
	}
	pruneEnhancementLearningView(next, now)
	if result.Accepted == 0 {
		if ctx.Err() == nil {
			acknowledgeScopedNonFlowSettlement(previous, settledNonFlows)
		}
		return result, nil
	}
	if ctx.Err() != nil {
		suspendScopedTransferWithdrawals(previous, next)
		return RuntimeEnhancementTargetIngestResult{}, ErrRuntimeEnhancementTargetLearning
	}
	for _, w := range acceptedWitnesses {
		if !enhancementLearningWitnessCurrent(w) || w.Facts().Flow == nil && !w.Lease().Current() {
			suspendScopedTransferWithdrawals(previous, next)
			return RuntimeEnhancementTargetIngestResult{}, ErrRuntimeEnhancementTargetLearning
		}
	}
	for _, ack := range settledDatagrams {
		if !scopedDatagramExactCurrent(ack.w, ack.exact, ack.chain) {
			return RuntimeEnhancementTargetIngestResult{}, ErrRuntimeEnhancementTargetLearning
		}
	}
	for _, w := range udpChanges {
		if _, current := l.datagramTicket(ctx, w, w.Facts()); !current {
			suspendScopedTransferWithdrawals(previous, next)
			return RuntimeEnhancementTargetIngestResult{}, ErrRuntimeEnhancementTargetLearning
		}
	}
	if err := persistRuntimeEnhancementTargetLearningView(ctx, p.collection.private.store, p.cache, next); err != nil {
		suspendScopedTransferWithdrawals(previous, next)
		return RuntimeEnhancementTargetIngestResult{}, err
	}
	finalWitnessesCurrent := func() bool {
		if ctx.Err() != nil {
			return false
		}
		for _, w := range acceptedWitnesses {
			if !enhancementLearningWitnessCurrent(w) || w.Facts().Flow == nil && !w.Lease().Current() || ctx.Err() != nil {
				return false
			}
		}
		for _, w := range udpChanges {
			// Publishing a retirement can legitimately invalidate its ranking ticket.
			// The original lease, native chain and exact pause control must still hold.
			t := w.(datagramTransferWitness).DatagramSelectionTicket()
			if !t.DatagramSamplingEnabled() || !scopedNativeChainCaptureCurrentWithContext(ctx, t.private.captures[w.Facts().CandidateIdentity]) {
				return false
			}
		}
		for _, ack := range settledDatagrams {
			if !scopedDatagramExactCurrent(ack.w, ack.exact, ack.chain) || ctx.Err() != nil {
				return false
			}
		}
		return ctx.Err() == nil
	}
	withdraw := func() {
		suspendScopedTransferWithdrawals(previous, next)
		withdrawn := scopedIngestWithdrawnView(previous, next, changedFlowKeys)
		// Only this terminal may retry its unpublished, already debited offer.
		// The withdrawn budget pointer also fences intervening writes or reloads.
		for flow, offer := range stagedShort {
			flow.shortRetry = &runtimeShortExplorationRetry{offer: offer, budget: withdrawn.entries[flow.key].shortBudget}
		}
		p.cache.view.CompareAndSwap(previous, withdrawn)
	}
	if !finalWitnessesCurrent() {
		withdraw()
		return RuntimeEnhancementTargetIngestResult{}, ErrRuntimeEnhancementTargetLearning
	}
	qualified, err := p.persistPassiveQualifications(ctx, next, qualificationEvents, p.clock().UnixMilli())
	if err != nil {
		withdraw()
		return RuntimeEnhancementTargetIngestResult{}, err
	}
	// Qualification durably records facts validated at the preceding source
	// fence; it grants no cursor ACK or live capability. Its SQLite commit must
	// not acknowledge a native cursor across that I/O boundary. On source/budget
	// loss, retain historical qualification but keep live RAM withdrawn and the
	// original carrier retryable. Future passive reuse still requires separately
	// revalidated consent and matching trusted stable scope/branch semantics.
	if qualified && !finalWitnessesCurrent() || ctx.Err() != nil {
		withdraw()
		return RuntimeEnhancementTargetIngestResult{}, ErrRuntimeEnhancementTargetLearning
	}
	// Only a durable transaction AND all final original-source checks above can
	// publish a comparison again. This does not unsuspend the original trial.
	for key, entry := range next.entries {
		if previous == nil {
			continue
		}
		old, existed := previous.entries[key]
		if existed && entry.udpTransfer != nil && entry.comparisonFence != nil && !scopedComparisonWriteCurrent(entry) {
			for _, path := range entry.udpTransfer.Paths {
				prior := old.udpTransfer.path(path.Identity)
				if path.RetiredAtUnixMS > 0 && (prior == nil || path.RetiredAtUnixMS > prior.RetiredAtUnixMS) {
					entry.comparisonEpoch = entry.comparisonFence.epoch.Load()
					next.entries[key] = entry
					break
				}
			}
		}
		if entry.comparisonFence != nil && entry.transfer != nil && existed && old.transfer != nil &&
			(old.transfer.Decision.ReviewContinuation == nil && entry.transfer.Decision.RetiredAtUnixMS != old.transfer.Decision.RetiredAtUnixMS ||
				entry.transfer.Decision.ReviewContinuation != nil && (old.transfer.Decision.ReviewContinuation == nil ||
					entry.transfer.Decision.ReviewContinuation.Generation > old.transfer.Decision.ReviewContinuation.Generation)) {
			entry.comparisonEpoch = entry.comparisonFence.epoch.Load()
			next.entries[key] = entry
		}
	}
	if wrote, err := p.persistConfirmedSpeedPriors(ctx, next, changedFlowKeys); err != nil || wrote && !finalWitnessesCurrent() {
		withdraw()
		if err != nil {
			return RuntimeEnhancementTargetIngestResult{}, err
		}
		return RuntimeEnhancementTargetIngestResult{}, ErrRuntimeEnhancementTargetLearning
	}
	for flow, stream := range stagedFlows {
		flow.private.stream = *stream
		if stream.Progress.Terminal {
			// Only the durable acknowledgment AND final authenticated source
			// checks above can retire custody. A failed write keeps the original
			// handle/cursor available for retry; this never closes its socket.
			flow.private.shortRetry = nil
			retireDurableScopedTransferFlow(p.cache, flow, now)
			key := flow.private.key
			entry := next.entries[key]
			entry.completedPassive = sealCompletedPassiveHealth(entry, flow.private.facts.AttemptID, flow, now)
			next.entries[key] = entry
		}
	}
	for _, witness := range acceptedWitnesses {
		facts := witness.Facts()
		if facts.Flow != nil || facts.Kind != "adapter_error" ||
			facts.ErrorKind != "connection_refused" && facts.ErrorKind != "proxy_connect_rejected" &&
				facts.ErrorKind != "dial_timeout" && !scopedTCPTransportFailure(facts.ErrorKind) {
			continue
		}
		if key, valid := p.key(witness.Lease(), facts.Query, now); valid {
			entry := next.entries[key]
			entry.completedPassive = sealCompletedPassiveHealth(entry, facts.AttemptID, nil, now)
			next.entries[key] = entry
		}
	}
	p.cache.view.Store(next)
	acknowledgeScopedNonFlowSettlement(next, settledNonFlows)
	for _, ack := range settledDatagrams {
		// A larger legal input batch can truncate earlier staged diagnostics.
		// Settlement still requires the exact original receipt to survive in
		// the committed bounded sidecar; valid-but-unretained is not ACK.
		found, exact := scopedDatagramAttemptRetained(next.entries[ack.key], ack.exact, ack.chain)
		if found && exact {
			settleScopedDatagramExchange(ack.w, ack.exact)
		}
	}
	return result, nil
}

// A failed final receipt fence cannot authenticate this batch's new facts.
// Keep already published private snapshots unchanged, including an earlier
// accepted receipt for the same target. Committed new facts remain diagnostic
// in Store state; they do not enter this authenticated read view. The caller
// CAS must not overwrite an intervening view or global durability withdrawal.
func scopedIngestWithdrawnView(previous, next *runtimeEnhancementTargetLearningView, changedFlowKeys map[runtimeEnhancementLearningKey]struct{}) *runtimeEnhancementTargetLearningView {
	inert := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(next)).view.Load()
	for key := range changedFlowKeys {
		if entry, retained := inert.entries[key]; retained {
			entry.nativeAuthenticationOrigin = nativeAuthenticationPostPersistFlowWithdraw
			inert.entries[key] = entry
		}
	}
	if previous != nil {
		for key, entry := range previous.entries {
			if _, retained := inert.entries[key]; !retained {
				continue // Preserve pruning/clear boundaries; never revive a removed key.
			}
			if _, activeFlowChanged := changedFlowKeys[key]; activeFlowChanged {
				if passive := entry.completedPassive; passive != nil {
					withdrawn := inert.entries[key]
					snapshot := passive.snapshot
					snapshot.Records = nil
					for _, record := range next.entries[key].snapshot.Records {
						events := []routing.TargetObservation{}
						for _, event := range record.Events {
							if slices.ContainsFunc(passive.snapshot.Records, func(prior routing.TargetEvidenceRecord) bool {
								return prior.Key == record.Key && prior.TargetEpoch == record.TargetEpoch && slices.Contains(prior.Events, event)
							}) {
								events = append(events, event)
							}
						}
						if len(events) != 0 {
							record.Events = events
							snapshot.Records = append(snapshot.Records, record)
						}
					}
					if len(snapshot.Records) == 0 {
						continue
					} // Do not restore evicted/cleared facts.
					withdrawn.snapshot, withdrawn.adoptions = snapshot, passive.adoptions
					withdrawn.responseStarts = sealedResponseStarts(passive.responseStarts, next.entries[key].responseStarts, nil, next.observedAt)
					withdrawn.automaticGroupCurrent = entry.automaticGroupCurrent
					withdrawn.chainCaptures, withdrawn.chainFence = passive.chainCaptures, passive.chainFence
					withdrawn.nativeAuthenticated, withdrawn.nativeAuthenticationOrigin = true, ""
					sealed := *passive
					sealed.checkpoint = intersectCompletedTransferCheckpoint(passive.checkpoint, next.entries[key], next.observedAt)
					rememberCompletedPendingTrial(sealed.checkpoint, entry, next.entries[key], next.observedAt)
					if entry.trial == nil {
						// This exact Ingest may first create the capability in its
						// terminal stage. Keep it pending, never authenticated raw.
						rememberCompletedPendingTrial(sealed.checkpoint, next.entries[key], next.entries[key], next.observedAt)
					}
					if checkpoint := sealed.checkpoint; checkpoint != nil {
						withdrawn.transfer = &checkpoint.transfer
						withdrawn.trial = checkpoint.trial
						withdrawn.transferAuthenticated = true
						withdrawn.chainCaptures = make(map[string]runtimeScopedNativeChainCapture, len(passive.chainCaptures)+len(checkpoint.chainCaptures))
						for candidate, capture := range passive.chainCaptures {
							withdrawn.chainCaptures[candidate] = capture
						}
						for candidate, capture := range checkpoint.chainCaptures {
							withdrawn.chainCaptures[candidate] = capture
						}
						withdrawn.chainFence = checkpoint.chainFence
						withdrawn.comparisonFence, withdrawn.comparisonEpoch = checkpoint.comparisonFence, checkpoint.comparisonEpoch
					} else if unchangedSettledExploration(key, entry, next.entries[key], next.observedAt) {
						withdrawn.transfer, withdrawn.trial, withdrawn.transferAuthenticated = entry.transfer, entry.trial, true
						withdrawn.chainCaptures, withdrawn.chainFence = entry.chainCaptures, entry.chainFence
						withdrawn.comparisonFence, withdrawn.comparisonEpoch = entry.comparisonFence, entry.comparisonEpoch
					}
					withdrawn.completedPassive = &sealed
					inert.entries[key] = withdrawn
				}
				continue // This batch's running windows never enter the sealed checkpoint.
			}
			inert.entries[key] = entry
		}
	}
	return inert
}

// Called only after final fences for a durably settled flow or exact typed
// non-flow failure. Neither raw history nor another active stream can mint it.
func sealCompletedPassiveHealth(entry runtimeEnhancementTargetLearningEntry, attemptID string, flow *RuntimeEnhancementTargetFlow, now int64) *runtimeCompletedPassiveHealth {
	completedFlow := flow != nil
	priorEvents := map[routing.TargetObservation]bool{}
	if old := entry.completedPassive; old != nil {
		for _, record := range old.snapshot.Records {
			for _, event := range record.Events {
				priorEvents[event] = true
			}
		}
	}
	snapshot := entry.snapshot
	snapshot.Paths, snapshot.Leases = slices.Clone(snapshot.Paths), slices.Clone(snapshot.Leases)
	snapshot.Records = nil
	for _, record := range entry.snapshot.Records {
		events := make([]routing.TargetObservation, 0, len(record.Events))
		for _, event := range record.Events {
			if priorEvents[event] || completedFlow && (event.RequestID == attemptID || event.RequestID == attemptID+":target_tcp_connected") ||
				!completedFlow && event.RequestID == attemptID && event.AttemptID == attemptID && event.Outcome == routing.TargetEvidenceFailure {
				events = append(events, event)
			}
		}
		if len(events) != 0 {
			record.Events = events
			snapshot.Records = append(snapshot.Records, record)
		}
	}
	adoptions := []RuntimeEnhancementTargetTransferAdoption{}
	for _, adoption := range entry.adoptions {
		// The two callers have separately proved either the exact durable
		// flow terminal or typed non-flow failure. Preserve only that mode's
		// terminal adoption alongside its sealed passive event.
		if adoption.AttemptID == attemptID && (completedFlow && adoption.Stage == "transport_closed" || !completedFlow && adoption.Stage == "adapter_error") {
			adoptions = append(adoptions, adoption)
		} else if old := entry.completedPassive; old != nil && slices.ContainsFunc(old.adoptions, func(prior RuntimeEnhancementTargetTransferAdoption) bool {
			return reflect.DeepEqual(prior, adoption)
		}) {
			adoptions = append(adoptions, adoption)
		}
	}
	chains := map[string]runtimeScopedNativeChainCapture{}
	for candidate, capture := range entry.chainCaptures {
		for index, identity := range entry.candidates {
			if identity.Identity != candidate {
				continue
			}
			if slices.ContainsFunc(snapshot.Records, func(record routing.TargetEvidenceRecord) bool {
				return record.Key.Path == entry.paths[index] && len(record.Events) != 0
			}) {
				chains[candidate] = capture
			}
		}
	}
	var previousStarts []runtimeScopedResponseStart
	if entry.completedPassive != nil {
		previousStarts = entry.completedPassive.responseStarts
	}
	return &runtimeCompletedPassiveHealth{snapshot: snapshot, adoptions: adoptions,
		explorationStreams: sealedExplorationStreams(entry, flow, now),
		responseStarts:     sealedResponseStarts(previousStarts, entry.responseStarts, flow, now),
		chainCaptures:      chains, chainFence: entry.chainFence, checkpoint: sealCompletedTransferCheckpoint(entry, flow, now)}
}

// Preserve original, still-retained samples from independently settled sockets.
// A failed transaction cannot promote first I/O from another open socket,
// refresh a deadline, or reconstruct an original native chain.
func sealedResponseStarts(previous, retained []runtimeScopedResponseStart, completed *RuntimeEnhancementTargetFlow, now int64) []runtimeScopedResponseStart {
	if len(retained) == 0 || len(previous) == 0 && completed == nil {
		return nil
	}
	type sampleKey struct {
		attempt, candidate string
		observed           int64
	}
	old := make(map[sampleKey]runtimeScopedResponseStart, len(previous))
	for _, s := range previous {
		old[sampleKey{s.AttemptID, s.CandidateIdentity, s.ObservedAtUnixMS}] = s
	}
	var result []runtimeScopedResponseStart
	for _, s := range retained {
		if s.ValidUntilUnixMS <= now {
			continue
		}
		if completed != nil && s.AttemptID == completed.private.facts.AttemptID && s.CandidateIdentity == completed.private.facts.CandidateIdentity {
			result = append(result, s)
			continue
		}
		if prior, ok := old[sampleKey{s.AttemptID, s.CandidateIdentity, s.ObservedAtUnixMS}]; ok && prior.ValidUntilUnixMS > now {
			result = append(result, prior)
		}
	}
	return result
}

// Partial checkpoints cover only the original cohort and its first trial.
// Later rounds must pass unchangedSettledExploration in full. Reviews cannot
// be restored. The comparison and trial keep their separate original deadlines.
func completedTransferCheckpointState(state *runtimeScopedTransferState, trial *RuntimeEnhancementTransferTrial, now int64) bool {
	if state == nil || state.ExplorationSchemaVersion != 1 && state.ExplorationSchemaVersion != 2 || !scopedTransferTrialUnstopped(state) ||
		len(state.CompletedRounds) != 0 || state.DialStopAttemptID != "" || state.DialStopKind != "" {
		return false
	}
	d := state.Decision
	if len(d.Reviews) != 0 || d.ReviewInvalidatedBy != nil || d.ReviewContinuation != nil ||
		now < d.CreatedUnixMS || now >= d.ValidUntilUnixMS || d.BaselineTrialIdentitySHA256 != "" {
		return false
	}
	if trial == nil {
		return d.Trial == nil && d.Baseline == nil && state.OpaqueIdentitySHA256 == ""
	}
	if trial.private == nil || trial.private.suspended.Load() || d.Trial == nil || d.Baseline == nil {
		return false
	}
	m := trial.Metadata()
	return state.OpaqueIdentitySHA256 == m.IdentitySHA256 && now >= m.IssuedAtUnixMS &&
		(now < m.ValidUntilUnixMS || runtimeTransferDecisionComparison(d, now) != nil) &&
		d.Trial.IssuedAtUnixMS == m.IssuedAtUnixMS && d.Trial.ValidUntilUnixMS == m.ValidUntilUnixMS &&
		d.Trial.MaxNewConnections == m.MaxNewConnections && d.Trial.MaxConcurrentConnections == m.MaxConcurrentConnections &&
		d.Trial.DialTimeoutMS == m.DialTimeoutMS
}

func sameCompletedTransferCohort(a, b *runtimeScopedTransferState) bool {
	return a != nil && b != nil && a.ExplorationSchemaVersion == b.ExplorationSchemaVersion && a.ExplorationUntilUnixMS == b.ExplorationUntilUnixMS && reflect.DeepEqual(a.Decision.Binding, b.Decision.Binding) &&
		a.Decision.CreatedUnixMS == b.Decision.CreatedUnixMS && a.Decision.ValidUntilUnixMS == b.Decision.ValidUntilUnixMS &&
		a.Decision.RelearnAfterUnixMS == b.Decision.RelearnAfterUnixMS
}

// Retained raw metadata may veto/remove sealed credit; it cannot supply any.
// Withdrawal can retain the old sealed baseline while the original trial
// waits privately; it never attaches the trial to that incomplete baseline.
func intersectCompletedTransferCheckpoint(sealed *runtimeCompletedTransferCheckpoint, retained runtimeEnhancementTargetLearningEntry, now int64) *runtimeCompletedTransferCheckpoint {
	if sealed == nil || !completedTransferCheckpointState(&sealed.transfer, sealed.trial, now) ||
		!completedTransferCheckpointState(retained.transfer, retained.trial, now) || !sameCompletedTransferCohort(&sealed.transfer, retained.transfer) ||
		!sameEnhancementLearningCandidates(sealed.candidates, retained.candidates) || !slices.Equal(sealed.paths, retained.paths) ||
		sealed.chainFence == nil || sealed.chainFence != retained.chainFence || sealed.chainFence.retired.Load() != 0 ||
		sealed.comparisonFence == nil || sealed.comparisonFence != retained.comparisonFence || sealed.comparisonEpoch != retained.comparisonEpoch ||
		!scopedComparisonWriteCurrent(runtimeEnhancementTargetLearningEntry{comparisonFence: sealed.comparisonFence, comparisonEpoch: sealed.comparisonEpoch}) {
		return nil
	}
	if sealed.trial != retained.trial {
		if sealed.trial != nil || retained.trial == nil {
			return nil
		}
	} else if sealed.trial != nil && (sealed.transfer.OpaqueIdentitySHA256 != retained.transfer.OpaqueIdentitySHA256 ||
		!reflect.DeepEqual(sealed.transfer.Decision.Trial, retained.transfer.Decision.Trial) ||
		!reflect.DeepEqual(sealed.transfer.Decision.Baseline, retained.transfer.Decision.Baseline)) {
		return nil
	}
	result := *sealed
	if retained.trial != nil {
		result.trialIssued = true // A published/staged old trial can never be reissued from this baseline.
	}
	if pending := result.pending; pending != nil {
		if !completedTransferCheckpointState(&pending.transfer, pending.trial, now) ||
			pending.chainFence != retained.chainFence || pending.comparisonFence != retained.comparisonFence ||
			pending.comparisonEpoch != retained.comparisonEpoch || retained.trial != nil &&
			(pending.trial != retained.trial || !reflect.DeepEqual(pending.transfer.Decision.Trial, retained.transfer.Decision.Trial) ||
				pending.transfer.OpaqueIdentitySHA256 != retained.transfer.OpaqueIdentitySHA256) {
			result.pending = nil // Keep only the spent marker; never resurrect this capability.
		}
	}
	result.transfer.Decision.Samples = nil
	result.chainCaptures = map[string]runtimeScopedNativeChainCapture{}
	for _, sample := range sealed.transfer.Decision.Samples {
		if !slices.ContainsFunc(retained.transfer.Decision.Samples, func(raw runtimeTransferSample) bool { return reflect.DeepEqual(raw, sample) }) {
			continue
		}
		for index, path := range sealed.paths {
			if path != sample.Path || index >= len(sealed.candidates) {
				continue
			}
			candidate := sealed.candidates[index].Identity
			original, had := sealed.chainCaptures[candidate]
			current, has := retained.chainCaptures[candidate]
			if had != has || had && !sameScopedSelectionChainMetadata(original.metadata, current.metadata) {
				continue
			}
			copy := sample
			copy.AdapterChain = slices.Clone(sample.AdapterChain)
			result.transfer.Decision.Samples = append(result.transfer.Decision.Samples, copy)
			if had {
				result.chainCaptures[candidate] = original
			}
			break
		}
	}
	if !completedTransferCheckpointState(&result.transfer, result.trial, now) || len(result.transfer.Decision.Samples) == 0 || result.trial != nil &&
		runtimeTransferBaselineSampleCount(result.transfer.Decision, *result.transfer.Decision.Baseline, now) != defaultTransferSamplesPerPath {
		return nil // No trial survives loss of the sealed baseline that issued it.
	}
	return &result
}

func sealCompletedTransferCheckpoint(entry runtimeEnhancementTargetLearningEntry, flow *RuntimeEnhancementTargetFlow, now int64) *runtimeCompletedTransferCheckpoint {
	if !entry.nativeAuthenticated || !entry.transferAuthenticated ||
		!completedTransferCheckpointState(entry.transfer, entry.trial, now) || entry.chainFence == nil || entry.chainFence.retired.Load() != 0 ||
		entry.comparisonFence == nil || !scopedComparisonWriteCurrent(entry) {
		return nil
	}
	var sealed *runtimeCompletedTransferCheckpoint
	if entry.completedPassive != nil {
		sealed = intersectCompletedTransferCheckpoint(entry.completedPassive.checkpoint, entry, now)
	}
	if flow == nil || flow.private == nil || !flow.TerminalSettled() || !flow.private.stream.Progress.Terminal {
		return sealed // Non-flow failures cannot seal another stream's samples or trial.
	}
	if sealed == nil {
		d := entry.transfer.Decision
		sealed = &runtimeCompletedTransferCheckpoint{transfer: runtimeScopedTransferState{ExplorationSchemaVersion: entry.transfer.ExplorationSchemaVersion, ExplorationUntilUnixMS: entry.transfer.ExplorationUntilUnixMS,
			Decision: runtimeTransferDecision{Binding: d.Binding, CreatedUnixMS: d.CreatedUnixMS, ValidUntilUnixMS: d.ValidUntilUnixMS, RelearnAfterUnixMS: d.RelearnAfterUnixMS}},
			candidates: slices.Clone(entry.candidates), paths: slices.Clone(entry.paths), chainCaptures: map[string]runtimeScopedNativeChainCapture{},
			chainFence: entry.chainFence, comparisonFence: entry.comparisonFence, comparisonEpoch: entry.comparisonEpoch}
	}
	stream := transferStreamSHA256(flow.private.stream.Admission.Key)
	for _, sample := range entry.transfer.Decision.Samples {
		if sample.StreamSHA256 != stream ||
			flow.private.trial == nil && sample.TrialIdentitySHA256 != "" ||
			flow.private.trial != nil && (flow.private.trial != entry.trial || entry.transfer.Decision.Trial == nil || sample.TrialIdentitySHA256 != entry.transfer.Decision.Trial.IdentitySHA256) ||
			slices.ContainsFunc(sealed.transfer.Decision.Samples, func(old runtimeTransferSample) bool { return old.StreamSHA256 == stream }) {
			continue
		}
		candidate := flow.private.facts.CandidateIdentity
		original := flow.private.facts.NativeChain
		current, has := entry.chainCaptures[candidate]
		if original == nil && has {
			continue // A chain from a different active flow is not this terminal's receipt.
		}
		if original != nil {
			metadata, valid := completedTransferChainMetadata(original)
			if !has || !valid || !sameScopedSelectionChainMetadata(metadata, current.metadata) {
				continue
			}
			sealed.chainCaptures[candidate] = runtimeScopedNativeChainCapture{custody: original, metadata: metadata}
		}
		copy := sample
		copy.AdapterChain = slices.Clone(sample.AdapterChain)
		sealed.transfer.Decision.Samples = append(sealed.transfer.Decision.Samples, copy)
	}
	if len(sealed.transfer.Decision.Samples) == 0 {
		return nil
	}
	rememberCompletedPendingTrial(sealed, entry, entry, now)
	if entry.trial != nil && sealed.trial == nil &&
		runtimeTransferBaselineSampleCount(sealed.transfer.Decision, *entry.transfer.Decision.Baseline, now) == defaultTransferSamplesPerPath {
		// Capture only the existing process-local capability. Its immutable
		// descriptor is insufficient without every genuinely sealed baseline.
		sealed.trial, sealed.pending, sealed.trialIssued = entry.trial, nil, true
		sealed.transfer.OpaqueIdentitySHA256 = entry.transfer.OpaqueIdentitySHA256
		baseline, trial := *entry.transfer.Decision.Baseline, *entry.transfer.Decision.Trial
		sealed.transfer.Decision.Baseline, sealed.transfer.Decision.Trial = &baseline, &trial
	}
	if !completedTransferCheckpointState(&sealed.transfer, sealed.trial, now) {
		return nil
	}
	return sealed
}

// A previously published private trial may wait for its exact baseline
// dependencies to terminate. These samples describe dependencies, not credit.
func rememberCompletedPendingTrial(sealed *runtimeCompletedTransferCheckpoint, source, retained runtimeEnhancementTargetLearningEntry, now int64) {
	if sealed == nil || sealed.trial != nil || sealed.pending != nil || source.trial == nil || !source.nativeAuthenticated || !source.transferAuthenticated {
		return
	}
	sealed.trialIssued = true
	if !completedTransferCheckpointState(source.transfer, source.trial, now) || source.trial != retained.trial {
		return
	}
	pending := *sealed
	pending.pending, pending.trial = nil, source.trial
	pending.transfer = *cloneScopedTransferState(source.transfer)
	pending.transfer.Decision.Samples = nil
	for _, sample := range source.transfer.Decision.Samples {
		if sample.Path == *source.transfer.Decision.Baseline && sample.TrialIdentitySHA256 == "" {
			pending.transfer.Decision.Samples = append(pending.transfer.Decision.Samples, sample)
		}
	}
	pending.chainCaptures = source.chainCaptures
	sealed.pending = intersectCompletedTransferCheckpoint(&pending, retained, now)
}

// Called only with the original carrier's freshly qualified terminal. Existing
// sealed samples plus that exact terminal must cover every original dependency.
// The result stays staged until Ingest's durable write and final source fences.
func resumeCompletedPendingTrial(entry runtimeEnhancementTargetLearningEntry, flow *runtimeScopedTransferFlow, stream *runtimeTargetTransferStream, sample runtimeTransferSample, now int64) (runtimeEnhancementTargetLearningEntry, bool) {
	sealed := entry.completedPassive.checkpoint
	pending := sealed.pending
	if pending == nil || flow == nil || !stream.Progress.Terminal || flow.trial != nil {
		return entry, false
	}
	candidate := entry
	candidate.trial = pending.trial
	candidate.transfer = cloneScopedTransferState(&pending.transfer)
	candidate.transfer.Decision.Samples = slices.Clone(sealed.transfer.Decision.Samples)
	matched := false
	for _, dependency := range pending.transfer.Decision.Samples {
		if dependency.StreamSHA256 == sample.StreamSHA256 && dependency.Path == sample.Path &&
			dependency.TrialIdentitySHA256 == sample.TrialIdentitySHA256 && sameRuntimeTransferPathIdentity(dependency, sample) {
			// Its qualified prefix was captured from the same original private
			// flow. A longer terminal tail does not rewrite that prefix's rate.
			candidate.transfer.Decision.Samples = append(candidate.transfer.Decision.Samples, dependency)
			matched = true
			break
		}
	}
	if !matched {
		return entry, false
	}
	closed := intersectCompletedTransferCheckpoint(pending, candidate, now)
	if closed == nil || len(closed.transfer.Decision.Samples) != len(pending.transfer.Decision.Samples) {
		return entry, false
	}
	entry.transfer, entry.trial = candidate.transfer, closed.trial
	return entry, true
}

// Sealing follows persistence. A failed optional metadata read must not turn
// that completed transaction into a panic, a renewed Current check or credit.
func completedTransferChainMetadata(c RuntimeEnhancementTargetNativeChainCustody) (metadata RuntimeEnhancementTargetNativeChainMetadata, valid bool) {
	defer func() {
		if recover() != nil {
			valid = false
		}
	}()
	metadata = cloneScopedNativeChainMetadata(c.Metadata())
	return metadata, scopedNativeChainMetadataValid(metadata)
}

func (p *runtimeEnhancementTargetLearner) newEntry(key runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, now int64) (runtimeEnhancementTargetLearningEntry, error) {
	candidates := slices.Clone(q.Candidates)
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Identity < candidates[j].Identity })
	paths := make([]routing.BoundPathRef, 0, len(candidates))
	for _, candidate := range candidates {
		path, err := routing.ScopedNativeCandidatePath(p.profile, p.generation, candidate)
		if err != nil || slices.Contains(paths, path) {
			return runtimeEnhancementTargetLearningEntry{}, ErrRuntimeEnhancementTargetLearning
		}
		paths = append(paths, path)
	}
	encoded, err := json.Marshal(struct {
		Scope      runtimeEnhancementLearningScopeKey
		Candidates []routing.ScopedNativeRankCandidate
	}{key.Scope, candidates})
	if err != nil {
		return runtimeEnhancementTargetLearningEntry{}, err
	}
	hash := sha256.Sum256(encoded)
	scope := routing.TargetEvidenceScope{Profile: p.profile, ConfigurationRevision: key.Scope.ConfigurationRevision, PolicySHA256: p.policySHA256,
		PathGraphSHA256: "sha256:" + hex.EncodeToString(hash[:]), NetworkContextID: p.network.OpaqueID, DNSContextID: key.DNSContextID}
	limits := routing.DefaultTargetEvidenceLimits()
	limits.MaxEntries = routing.MaxRoutePlanCandidates
	snapshot, err := routing.NewTargetEvidenceSnapshot(scope, 1, paths, limits, now)
	keyBytes, keyErr := json.Marshal(key)
	if keyErr != nil {
		return runtimeEnhancementTargetLearningEntry{}, keyErr
	}
	return runtimeEnhancementTargetLearningEntry{candidates: candidates, paths: paths, snapshot: snapshot, lastUsed: now, order: string(keyBytes)}, err
}

// Byte counts do not describe the protocol's reply semantics. Only the
// original native flow can attest an independently observed read timeout.
func scopedBidirectionalOutcome(up, down uint64, timedOut bool) (routing.TargetEvidenceOutcome, string, uint16) {
	switch {
	case up > 0 && down > 0:
		return routing.TargetEvidenceSuccess, "", 8500
	case up > 0 && down == 0 && timedOut:
		return routing.TargetEvidenceFailure, routing.TargetFailureTCPResponseTimeout, 8500
	default:
		return routing.TargetEvidenceUnknown, "", 0
	}
}

// At capacity, bytes from a socket already open at a later dial failure
// cannot justify evicting that failure. The transfer cursor and terminal
// settlement are independent of this optional availability observation.
func retainScopedBodyHealth(snapshot routing.TargetEvidenceSnapshot, event routing.TargetObservation, now int64) bool {
	if event.Key.Level != routing.TargetEvidenceBidirectional || event.Key.Target.Protocol != routing.TargetTCP || event.Outcome == routing.TargetEvidenceFailure {
		return true
	}
	var count int
	var lastFailure, lastSuccess int64
	for _, record := range snapshot.Records {
		if record.Key.Path != event.Key.Path || record.Key.Target != event.Key.Target {
			continue
		}
		for _, retained := range record.Events {
			if retained.ValidUntilUnixMS <= now {
				continue
			}
			count++
			if record.Key.Level == routing.TargetEvidenceDial {
				switch retained.Outcome {
				case routing.TargetEvidenceFailure:
					lastFailure = max(lastFailure, retained.ObservedAtUnixMS)
				case routing.TargetEvidenceSuccess:
					lastSuccess = max(lastSuccess, retained.ObservedAtUnixMS)
				}
			}
		}
	}
	return count < int(snapshot.Limits.EventsPerEntry) || lastFailure <= lastSuccess || event.StartedAtUnixMS > lastFailure
}

func scopedTCPTransportFailure(kind string) bool {
	return kind == "hello_transport_error" || kind == "network_unreachable" || kind == "connection_reset"
}

func (p *runtimeEnhancementTargetLearner) observation(lease *RuntimeEnhancementExecutionLease, facts RuntimeEnhancementTargetOutcome, entry runtimeEnhancementTargetLearningEntry, now int64) (routing.TargetObservation, error) {
	index := -1
	for i, candidate := range entry.candidates {
		if candidate.Identity == facts.CandidateIdentity {
			index = i
			break
		}
	}
	if index < 0 {
		return routing.TargetObservation{}, ErrRuntimeEnhancementTargetLearning
	}
	level, outcome, code, confidence := routing.TargetEvidenceDial, routing.TargetEvidenceUnknown, "", uint16(0)
	switch facts.Kind {
	case "adapter_return":
		if facts.ErrorKind != "" {
			return routing.TargetObservation{}, ErrRuntimeEnhancementTargetLearning
		}
		// VLESS/SS and other adapters may return a lazy connection before the
		// remote handshake. Retain the unknown dial prior without promoting it.
	case "adapter_error":
		switch facts.ErrorKind {
		case "connection_refused":
			outcome, code, confidence = routing.TargetEvidenceFailure, "dial_refused", 10000
		case "proxy_connect_rejected":
			outcome, code, confidence = routing.TargetEvidenceFailure, "proxy_connect_rejected", 10000
		case "dial_timeout", "hello_transport_error", "network_unreachable", "connection_reset":
			if facts.ErrorKind == "hello_transport_error" && facts.Query.Target.Identity.Protocol != routing.TargetTCP {
				return routing.TargetObservation{}, ErrRuntimeEnhancementTargetLearning
			}
			outcome, code, confidence = routing.TargetEvidenceFailure, facts.ErrorKind, 10000
			if scopedTCPTransportFailure(code) {
				code = "dial_error" // a witnessed pre-business transport failure
			}
		case "dial_error":
			if facts.Query.Target.Identity.Protocol == routing.TargetUDP {
				outcome, code, confidence = routing.TargetEvidenceFailure, "dial_error", 10000
			}
		default:
			return routing.TargetObservation{}, ErrRuntimeEnhancementTargetLearning
		}
	case "transport_closed":
		level = routing.TargetEvidenceBidirectional
		outcome, code, confidence = scopedBidirectionalOutcome(facts.UploadBytes, facts.DownloadBytes, false)
	case "datagram_bidirectional":
		if facts.Query.Target.Identity.Protocol != routing.TargetUDP || facts.UploadBytes == 0 || facts.DownloadBytes == 0 {
			return routing.TargetObservation{}, ErrRuntimeEnhancementTargetLearning
		}
		// Private matched-peer custody was verified by Ingest. UDP exchange
		// proves only bidirectional availability, not TCP timing or QUIC/TLS.
		level, outcome, confidence = routing.TargetEvidenceBidirectional, routing.TargetEvidenceSuccess, 8500
		facts.ElapsedMS = 0
	case routing.TargetFailureQUICInitialTimeout:
		if facts.Query.Target.Identity.Protocol != routing.TargetUDP {
			return routing.TargetObservation{}, ErrRuntimeEnhancementTargetLearning
		}
		outcome, code, confidence = routing.TargetEvidenceFailure, routing.TargetFailureQUICInitialTimeout, 10000
		facts.ElapsedMS = 0
	default:
		return routing.TargetObservation{}, ErrRuntimeEnhancementTargetLearning
	}
	until := scopedPassiveFactDeadline(facts.ObservedAtUnixMS, entry.snapshot.Limits.TTLMS, facts.Query.Target.DNSValidUntilUnixMS)
	if until <= now {
		return routing.TargetObservation{}, ErrRuntimeEnhancementTargetLearning
	}
	// This is the confirmed scoped execution identity, not an assertion that a
	// shared/global RoutePlan was issued. Cold admission preserves native epoch
	// zero and original event times while recording a separate Core admission.
	return routing.TargetObservation{Key: routing.TargetEvidenceKey{Target: facts.Query.Target.Identity, Path: entry.paths[index], Level: level}, Target: facts.Query.Target,
		Scope: entry.snapshot.Scope, ScopeEpoch: entry.snapshot.ScopeEpoch, PlanGeneration: p.generation, PlanIdentitySHA256: lease.private.binding.RecordSHA256,
		RequestID: facts.AttemptID, AttemptID: facts.AttemptID, ArtifactSHA256: lease.private.binding.Publication.ArtifactSHA256, Source: routing.TargetEvidencePassive,
		Outcome: outcome, FailureCode: code, ConfidenceBPS: confidence, StartedAtUnixMS: facts.StartedAtUnixMS, ObservedAtUnixMS: facts.ObservedAtUnixMS, ValidUntilUnixMS: until, LatencyMS: uint32(facts.ElapsedMS)}, nil
}

// Admission separately authenticates the original lease and Native witness.
// A settled passive fact has its own fixed policy/DNS lifetime: refreshing a
// short execution/read permit neither expires it early nor moves its deadline.
// This helper never renews an existing fact or grants allocation authority.
func scopedPassiveFactDeadline(observed, ttl, dnsUntil int64) int64 {
	until := observed + ttl
	if observed <= 0 || ttl <= 0 || until <= observed {
		return 0
	}
	if dnsUntil != 0 {
		until = min(until, dnsUntil)
	}
	return until
}

func pruneEnhancementLearningView(view *runtimeEnhancementTargetLearningView, now int64) {
	count := func() int {
		total := 0
		for _, entry := range view.entries {
			seen := map[routing.BoundPathRef]bool{}
			for _, record := range entry.snapshot.Records {
				seen[record.Key.Path] = true
			}
			total += len(seen)
		}
		return total
	}
	for key, entry := range view.entries {
		entry.adoptions = scopedAdoptionsAt(entry.adoptions, now)
		entry.datagramAttempts = scopedDatagramAttemptsAt(entry.datagramAttempts, now)
		view.entries[key] = entry
		alive := now < entry.udpTransfer.until() || len(entry.adoptions) != 0 || len(entry.datagramAttempts) != 0 || entry.transfer != nil && now < entry.transfer.Decision.ValidUntilUnixMS+defaultTransferDecisionTTLMS
		for _, record := range entry.snapshot.Records {
			if record.Summary.ValidUntilUnixMS > now {
				alive = true
				break
			}
		}
		if !alive {
			delete(view.entries, key)
		}
	}
	for len(view.entries) > maxRuntimeEnhancementTargetPairs || count() > maxRuntimeEnhancementTargetPairs {
		var oldest runtimeEnhancementLearningKey
		at := int64(0)
		order := ""
		for key, entry := range view.entries {
			if at == 0 || entry.lastUsed < at || entry.lastUsed == at && entry.order < order {
				oldest, at, order = key, entry.lastUsed, entry.order
			}
		}
		delete(view.entries, oldest)
		view.discardThrough = max(view.discardThrough, now)
	}
}
