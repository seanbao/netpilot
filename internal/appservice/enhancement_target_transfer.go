package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// A private native actor supplies this only while its real returned socket is
// still within normal execution admission. NativeCurrent subsequently checks
// retained source, owner, network and exact actual branch, not a read token TTL.
type RuntimeEnhancementTargetFlowAdmissionWitness interface {
	NativeCurrent() bool
	Lease() *RuntimeEnhancementExecutionLease
	Facts() RuntimeEnhancementTargetOutcome
}

type RuntimeEnhancementTargetFlow struct{ private *runtimeScopedTransferFlow }
type runtimeScopedFlowReplayKey struct {
	Key       runtimeEnhancementLearningKey
	AttemptID string
}
type runtimeScopedTransferFlow struct {
	shortRetry            *runtimeShortExplorationRetry
	automaticGroupCurrent func(context.Context) bool
	learner               *runtimeEnhancementTargetLearner
	native                RuntimeEnhancementTargetFlowAdmissionWitness
	lease                 *RuntimeEnhancementExecutionLease
	key                   runtimeEnhancementLearningKey
	facts                 RuntimeEnhancementTargetOutcome
	stream                runtimeTargetTransferStream
	positiveUntil         int64
	trial                 *RuntimeEnhancementTransferTrial
	retired               atomic.Bool
}

// Serialized decisions and issuance are inert history. Neither this state nor
// a deserialized trial can recreate the separately retained process capability.
type runtimeScopedTransferState struct {
	ExplorationSchemaVersion uint32                                 `json:"exploration_schema_version,omitempty"`
	ExplorationUntilUnixMS   int64                                  `json:"exploration_until_unix_ms,omitempty"`
	CompletedRounds          []runtimeScopedTransferCompletedRound  `json:"completed_rounds,omitempty"`
	Decision                 runtimeTransferDecision                `json:"decision"`
	OpaqueIdentitySHA256     string                                 `json:"opaque_identity_sha256,omitempty"`
	DialStoppedAtUnixMS      int64                                  `json:"dial_stopped_at_unix_ms,omitempty"`
	DialStopAttemptID        string                                 `json:"dial_stop_attempt_id,omitempty"`
	DialStopKind             string                                 `json:"dial_stop_kind,omitempty"`
	ChainRetirements         []runtimeScopedTransferChainRetirement `json:"chain_retirements,omitempty"`
	IdentityChangedBy        *runtimeTransferReviewSample           `json:"identity_changed_by,omitempty"`
}

type runtimeScopedTransferCompletedRound struct {
	Decision             runtimeTransferDecision `json:"decision"`
	OpaqueIdentitySHA256 string                  `json:"opaque_identity_sha256"`
	ExpiredIncomplete    bool                    `json:"expired_incomplete,omitempty"`
}

// Process-local observation fail-safe, shared by immutable RAM views but never
// serialized or reconstructed from history. Trial suspension is independent
// and permanent; a later durable comparison cannot issue that old allowance.
type runtimeScopedComparisonWriteFence struct{ epoch atomic.Uint64 }

func (f *runtimeScopedComparisonWriteFence) withdraw() {
	for epoch := f.epoch.Load(); epoch != math.MaxUint64; epoch = f.epoch.Load() {
		if f.epoch.CompareAndSwap(epoch, epoch+1) {
			return
		}
	}
}

func scopedComparisonWriteCurrent(entry runtimeEnhancementTargetLearningEntry) bool {
	return entry.comparisonFence == nil || entry.comparisonEpoch != math.MaxUint64 && entry.comparisonEpoch == entry.comparisonFence.epoch.Load()
}

type RuntimeEnhancementTransferTrial struct{ private *runtimeScopedTransferTrial }
type runtimeScopedTransferTrial struct {
	cache     *runtimeEnhancementTargetLearningStore
	key       runtimeEnhancementLearningKey
	lease     *RuntimeEnhancementExecutionLease
	metadata  RuntimeEnhancementTransferTrialMetadata
	suspended atomic.Bool // Failed decisive write must not leave the old advantage executable.
}
type RuntimeEnhancementTransferTrialMetadata struct {
	IdentitySHA256, BaselineIdentity, CandidateIdentity        string
	IssuedAtUnixMS, ValidUntilUnixMS                           int64
	ExplorationUntilUnixMS                                     int64 `json:"-"` // Read-only settlement horizon, never a dial deadline.
	MaxNewConnections, MaxConcurrentConnections, DialTimeoutMS uint32
}

func (RuntimeEnhancementTargetFlow) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTargetFlow) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}
func (RuntimeEnhancementTransferTrial) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTransferTrial) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}
func (t *RuntimeEnhancementTransferTrial) Metadata() RuntimeEnhancementTransferTrialMetadata {
	if t == nil || t.private == nil {
		return RuntimeEnhancementTransferTrialMetadata{}
	}
	return t.private.metadata
}

func scopedFlowWitnessCurrent(w RuntimeEnhancementTargetFlowAdmissionWitness) (ok bool) {
	return scopedFlowWitnessCurrentWithContext(context.Background(), w)
}

func scopedFlowWitnessCurrentWithContext(ctx context.Context, w RuntimeEnhancementTargetFlowAdmissionWitness) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return w != nil && scopedNativeCurrentWithContext(ctx, w)
}

func (f *RuntimeEnhancementTargetFlow) Current() bool {
	return f.CurrentWithContext(context.Background())
}

// Only the asynchronous learner supplies a bounded source-check budget.
// This validates the original observation, never another allocation.
func (f *RuntimeEnhancementTargetFlow) CurrentWithContext(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil || f == nil || f.private == nil || f.private.retired.Load() {
		return false
	}
	p := f.private
	if !scopedFlowWitnessCurrentWithContext(ctx, p.native) || !p.lease.ObservationCurrentWithContext(ctx) {
		return false
	}
	// Sample the existing view before the clock. A simultaneous forward
	// publication must not appear to be a clock rollback. Re-read after
	// sampling solely for clear and eviction barriers, which must win.
	view := p.learner.cache.view.Load()
	now := p.learner.clock().UnixMilli()
	deadline := p.positiveUntil
	if p.trial != nil {
		deadline = max(deadline, p.trial.Metadata().ValidUntilUnixMS)
	}
	if now < p.facts.StartedAtUnixMS || now >= deadline {
		return false
	}
	return (view == nil || now >= view.observedAt) && p.replayBarrier() == RuntimeTerminalUnconfirmed && ctx.Err() == nil && !p.retired.Load()
}

// RuntimeTerminalRejection describes only irreversible barriers to retrying a
// previously unacknowledged Close. Zero means unknown, not permission or ACK.
type RuntimeTerminalRejection uint8

const (
	RuntimeTerminalUnconfirmed RuntimeTerminalRejection = iota
	RuntimeTerminalCleared
	RuntimeTerminalEvicted
	RuntimeTerminalRevoked
	RuntimeTerminalWindowElapsed
)

// TerminalRejection must not use !Current(): a contended source can recover.
// Check only permanent retirement, replay barriers and the original immutable
// observation horizon. No new admission, timer, registry or writer is needed.
func (f *RuntimeEnhancementTargetFlow) TerminalRejection() RuntimeTerminalRejection {
	if f == nil || f.private == nil || f.TerminalSettled() {
		return RuntimeTerminalUnconfirmed
	}
	p := f.private
	if p.lease != nil && p.lease.private != nil && p.lease.private.observationRetired.Load() {
		return RuntimeTerminalRevoked
	}
	if p.learner == nil || p.learner.cache == nil || p.facts.StartedAtUnixMS <= 0 {
		return RuntimeTerminalUnconfirmed
	}
	if reason := p.replayBarrier(); reason != RuntimeTerminalUnconfirmed {
		return reason
	}
	if until := max(p.positiveUntil, scopedFlowTrialDeadline(f)); until > 0 && p.learner.clock != nil && p.learner.clock().UnixMilli() >= until {
		return RuntimeTerminalWindowElapsed
	}
	return RuntimeTerminalUnconfirmed
}

func (p *runtimeScopedTransferFlow) replayBarrier() RuntimeTerminalRejection {
	if view := p.learner.cache.view.Load(); view != nil {
		if runtimeEnhancementTargetCleared(view, p.key, p.facts.StartedAtUnixMS) {
			return RuntimeTerminalCleared
		}
		if !view.allowsAfterEviction(p.key, p.facts.StartedAtUnixMS, p) {
			return RuntimeTerminalEvicted
		}
	}
	return RuntimeTerminalUnconfirmed
}

// ClosedOutsideLearningWindow is a one-way rejection for a terminal that
// could never pass observeScopedTransfer. Use the immutable original DNS /
// trial fence and the actual Close time, never the later dequeue clock.
// False conveys no admission, settlement or permission to learn.
func (f *RuntimeEnhancementTargetFlow) ClosedOutsideLearningWindow(closedAtUnixMS int64) bool {
	if f == nil || f.private == nil || closedAtUnixMS <= 0 {
		return false
	}
	until := max(f.private.positiveUntil, scopedFlowTrialDeadline(f))
	return until > 0 && closedAtUnixMS >= until
}

// TerminalSettled reports only the successful durable terminal acknowledgment
// of this exact process-local flow. It is a pure read, not execution authority
// or proof of application success. Current=false (expiry, source loss, clear or
// cancellation) never substitutes for this acknowledgment. No native resource,
// body, quota or deadline is changed, and a nil/literal/JSON value cannot mint it.
func (f *RuntimeEnhancementTargetFlow) TerminalSettled() bool {
	return f != nil && f.private != nil && f.private.retired.Load()
}

func (t *RuntimeEnhancementTransferTrial) Current() bool {
	return t.CurrentWithContext(context.Background())
}

func (t *RuntimeEnhancementTransferTrial) CurrentWithContext(ctx context.Context) bool {
	return ctx != nil && ctx.Err() == nil && t != nil && t.private != nil && !t.private.suspended.Load() && t.observationCurrentWithContext(ctx) &&
		scopedTransferControlEnabled(t.private.lease.private.store, t.private.key.Scope.ProfileID, t.private.key.Target)
}

func (t *RuntimeEnhancementTransferTrial) observationCurrent() bool {
	return t.observationCurrentWithContext(context.Background())
}

func (t *RuntimeEnhancementTransferTrial) observationCurrentWithContext(ctx context.Context) bool {
	if t == nil || t.private == nil || !t.private.lease.ObservationCurrentWithContext(ctx) {
		return false
	}
	p := t.private
	view := p.cache.view.Load()
	now := p.lease.private.clock().UnixMilli()
	if view == nil || now < view.observedAt || now < p.metadata.IssuedAtUnixMS || now >= p.metadata.ValidUntilUnixMS {
		return false
	}
	latest := p.cache.view.Load()
	if latest == nil {
		return false
	}
	e, ok := latest.entries[p.key]
	return ok && e.nativeAuthenticated && e.transferAuthenticated && e.trial == t && (p.key.AutomaticGroupSHA256 == "" || e.automaticGroupCurrent != nil && e.automaticGroupCurrent(ctx)) && e.transfer != nil && e.transfer.Decision.Trial != nil &&
		e.transfer.OpaqueIdentitySHA256 == p.metadata.IdentitySHA256 && scopedTransferTrialUnstopped(e.transfer)
}

func scopedTransferTrialUnstopped(v *runtimeScopedTransferState) bool {
	return v != nil && v.IdentityChangedBy == nil && len(v.ChainRetirements) == 0 && v.DialStoppedAtUnixMS == 0 && v.Decision.TrialStoppedBy == nil && v.Decision.PathInvalidatedBy == nil && v.Decision.CohortInvalidatedBy == nil && v.Decision.RetiredAtUnixMS == 0
}

// This is a memory-only optional observation adoption, not permission. Missing
// custody is unknown; neither a full queue nor contention changes the socket.
func (l *RuntimeEnhancementTargetLearner) AdmitEstablishedFlow(w RuntimeEnhancementTargetFlowAdmissionWitness) (*RuntimeEnhancementTargetFlow, error) {
	if !l.Current() || !scopedFlowWitnessCurrent(w) {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	p := l.private
	facts, lease := w.Facts(), w.Lease()
	now := p.clock().UnixMilli()
	key, ok := p.key(lease, facts.Query, now)
	if !ok || !lease.Current() || facts.Kind != "transport_opened" || facts.Query.Target.Identity.Protocol != routing.TargetTCP ||
		facts.StartedAtUnixMS < lease.private.binding.IssuedAtUnixMS || facts.ObservedAtUnixMS < facts.StartedAtUnixMS || facts.ObservedAtUnixMS > now ||
		facts.StartedUnixNS <= 0 || facts.StartedUnixNS/1_000_000 != facts.ObservedAtUnixMS || facts.ObservedUnixNS != facts.StartedUnixNS ||
		!runtimeCatalogBoundedText(facts.AttemptID, 256) || len(facts.AdapterChain) == 0 || len(facts.AdapterChain) > 8 || len(facts.RequestedAddress) > 64 || len(facts.Windows) != 0 {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	for _, name := range facts.AdapterChain {
		if !runtimeCatalogBoundedText(name, 256) {
			return nil, ErrRuntimeEnhancementTargetLearning
		}
	}
	if facts.NativeChain != nil {
		capture, valid := scopedNativeChainCapture(facts.NativeChain)
		if !valid || !slices.Equal(capture.metadata.AdapterChain, facts.AdapterChain) {
			return nil, ErrRuntimeEnhancementTargetLearning
		}
	}
	path, ok := scopedTransferCandidatePath(p, facts.Query, facts.CandidateIdentity)
	if !ok {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	originalPath, ok := scopedTransferCandidatePath(p, facts.Query, facts.Query.OriginalCandidateIdentity)
	if !ok {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	until := facts.ObservedAtUnixMS + defaultTransferDecisionTTLMS
	if facts.Query.Target.DNSValidUntilUnixMS != 0 {
		until = min(until, facts.Query.Target.DNSValidUntilUnixMS)
	}
	var trialID string
	if facts.Trial != nil {
		m := facts.Trial.Metadata()
		view := p.cache.view.Load()
		if facts.Trial.private == nil || facts.Trial.private.cache != p.cache || facts.Trial.private.key != key || view == nil || m.CandidateIdentity != facts.CandidateIdentity {
			return nil, ErrRuntimeEnhancementTargetLearning
		}
		// Pin the immutable issuing entry before validating the trial. A target
		// clear may remove that entry immediately after Current returns.
		entry := view.entries[key]
		if entry.trial != facts.Trial || entry.transfer == nil || entry.transfer.Decision.Trial == nil || !facts.Trial.Current() {
			return nil, ErrRuntimeEnhancementTargetLearning
		}
		trialID = entry.transfer.Decision.Trial.IdentitySHA256
	}
	binding := scopedTransferBinding(key, originalPath)
	flow := &RuntimeEnhancementTargetFlow{private: &runtimeScopedTransferFlow{learner: p, native: w, lease: lease, key: key, facts: cloneScopedTransferFacts(facts), positiveUntil: until, trial: facts.Trial,
		stream: runtimeTargetTransferStream{Admission: runtimeTransferAdmission{Key: runtimeTransferKey{lease.private.binding.Publication.OwnerEpoch, facts.AttemptID},
			Scope:  routing.TargetEvidenceScope{Profile: p.profile, ConfigurationRevision: key.Scope.ConfigurationRevision, NetworkContextID: p.network.OpaqueID, DNSContextID: key.DNSContextID},
			Target: facts.Query.Target, Path: path, CatalogBinding: &binding, TrialIdentitySHA256: trialID, AdapterChain: slices.Clone(facts.AdapterChain), Host: facts.Query.Target.Identity.Value,
			DestinationIP: facts.RequestedAddress, DestinationIsFakeIP: facts.DestinationIsFakeIP, EndedUnixNS: facts.StartedUnixNS, ValidUntilUnixMS: until}}}}
	if key.AutomaticGroupSHA256 != "" {
		if observer, ok := w.(interface {
			AutomaticGroupCurrent() func(context.Context) bool
		}); ok {
			flow.private.automaticGroupCurrent = observer.AutomaticGroupCurrent()
		}
		if flow.private.automaticGroupCurrent == nil {
			return nil, ErrRuntimeEnhancementTargetLearning
		}
	}
	// Source callbacks may inspect a group or call back into Core. Run them
	// before the short replay check so unrelated flows never wait on them.
	if !scopedFlowWitnessCurrent(w) || !lease.Current() {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	deadline := max(until, scopedFlowTrialDeadline(flow))
	replayKey := runtimeScopedFlowReplayKey{Key: key, AttemptID: facts.AttemptID}
	checked := p.clock().UnixMilli()
	cache := p.cache
	if checked < now || checked >= deadline || !selectionViewAllowsIssued(cache.view.Load(), key, facts.StartedAtUnixMS) {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	if !cache.flowsMu.TryLock() {
		return nil, context.DeadlineExceeded
	}
	defer cache.flowsMu.Unlock()
	pruneScopedFlowTombstones(cache, checked)
	if facts.StartedUnixNS <= cache.flowAdmissionFloor {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	if _, retired := cache.flowTombstones[replayKey]; retired {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	if cache.nextFlowExpiry != 0 && checked >= cache.nextFlowExpiry {
		cache.nextFlowExpiry = 0
		for k, existing := range cache.flows {
			expires := max(existing.private.positiveUntil, scopedFlowTrialDeadline(existing))
			if existing.private.retired.Load() || checked >= expires {
				delete(cache.flows, k)
			} else if cache.nextFlowExpiry == 0 || expires < cache.nextFlowExpiry {
				cache.nextFlowExpiry = expires
			}
		}
	}
	if len(cache.flows) >= maxRuntimeTargetTransferStreams || cache.flows[replayKey] != nil ||
		!selectionViewAllowsIssued(cache.view.Load(), key, facts.StartedAtUnixMS) {
		return nil, ErrRuntimeEnhancementTargetLearning
	}
	if cache.flows == nil {
		cache.flows = make(map[runtimeScopedFlowReplayKey]*RuntimeEnhancementTargetFlow)
	}
	cache.flows[replayKey] = flow
	if cache.nextFlowExpiry == 0 || deadline < cache.nextFlowExpiry {
		cache.nextFlowExpiry = deadline
	}
	return flow, nil
}

func retireDurableScopedTransferFlow(cache *runtimeEnhancementTargetLearningStore, flow *RuntimeEnhancementTargetFlow, now int64) {
	cache.flowsMu.Lock()
	defer cache.flowsMu.Unlock()
	pruneScopedFlowTombstones(cache, now)
	p := flow.private
	key := runtimeScopedFlowReplayKey{Key: p.key, AttemptID: p.facts.AttemptID}
	deadline := max(p.positiveUntil, scopedFlowTrialDeadline(flow))
	if now < deadline && p.facts.StartedUnixNS > cache.flowAdmissionFloor {
		cache.retainFlowTombstone(key, p.facts.StartedUnixNS, deadline)
	}
	// Publish retirement under the same admission lock as the tombstone: a
	// concurrent re-admission cannot slip between release and replay custody.
	p.retired.Store(true)
	if cache.flows[key] == flow {
		delete(cache.flows, key)
	}
}

func scopedFlowTrialDeadline(f *RuntimeEnhancementTargetFlow) int64 {
	if f.private.trial != nil {
		return f.private.trial.Metadata().ValidUntilUnixMS
	}
	return 0
}
func cloneScopedTransferFacts(f RuntimeEnhancementTargetOutcome) RuntimeEnhancementTargetOutcome {
	f.Query.Candidates = slices.Clone(f.Query.Candidates)
	f.AdapterChain = slices.Clone(f.AdapterChain)
	f.Windows = slices.Clone(f.Windows)
	if f.Selection != nil {
		s := *f.Selection
		f.Selection = &s
	}
	return f
}
func scopedTransferCandidatePath(p *runtimeEnhancementTargetLearner, q RuntimeEnhancementTargetQuery, id string) (routing.BoundPathRef, bool) {
	for _, c := range q.Candidates {
		if c.Identity == id {
			path, e := routing.ScopedNativeCandidatePath(p.profile, p.generation, c)
			return path, e == nil
		}
	}
	return routing.BoundPathRef{}, false
}
func scopedTransferBinding(k runtimeEnhancementLearningKey, path routing.BoundPathRef) routing.RouteObservedBinding {
	ordinal := k.BindingOrdinal
	return routing.RouteObservedBinding{CatalogIdentitySHA256: k.Scope.CatalogIdentitySHA256, RuleSpace: k.RuleSpace, RuleIndex: &ordinal, RuleFingerprint: k.RuleFingerprint,
		OriginalPath: path, ScopeIdentitySHA256: k.Scope.ScopeSHA256, ScopeEpoch: k.Scope.SlotEpoch, TargetIdentity: k.Target, TargetEpoch: 1}
}
func scopedTransferLearning(e runtimeEnhancementTargetLearningEntry) *runtimeTargetLearningState {
	if e.transfer == nil {
		return nil
	}
	return &runtimeTargetLearningState{Snapshot: &e.snapshot, ObservedBindings: []routing.RouteObservedBinding{e.transfer.Decision.Binding}, TransferDecisions: []runtimeTransferDecision{e.transfer.Decision}}
}
func cloneScopedTransferState(v *runtimeScopedTransferState) *runtimeScopedTransferState {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	var c runtimeScopedTransferState
	if json.Unmarshal(b, &c) != nil {
		panic("scoped transfer clone")
	}
	return &c
}

func cloneScopedTransferStream(v *runtimeTargetTransferStream) *runtimeTargetTransferStream {
	c := *v
	if v.Last != nil {
		last := *v.Last
		last.Chain = slices.Clone(v.Last.Chain)
		last.Transfer = model.CloneRuntimeTransferObservation(v.Last.Transfer)
		last.Provenance = cloneRuntimeEvidenceProvenance(v.Last.Provenance)
		c.Last = &last
	}
	return &c
}

func suspendScopedTransferWithdrawals(previous, next *runtimeEnhancementTargetLearningView) {
	if previous == nil {
		return
	}
	for key, e := range next.entries {
		old, ok := previous.entries[key]
		if ok && old.udpTransfer != nil && e.udpTransfer != nil && old.comparisonFence != nil {
			for _, path := range e.udpTransfer.Paths {
				prior := old.udpTransfer.path(path.Identity)
				if path.RetiredAtUnixMS > 0 && (prior == nil || path.RetiredAtUnixMS > prior.RetiredAtUnixMS) {
					old.comparisonFence.withdraw()
					break
				}
			}
		}
		if ok && old.transfer != nil && e.transfer != nil && !scopedTransferTrialUnstopped(e.transfer) &&
			!reflect.DeepEqual(old.transfer, e.transfer) {
			if old.comparisonFence != nil {
				old.comparisonFence.withdraw()
			}
			if old.trial != nil {
				old.trial.private.suspended.Store(true)
			}
		}
	}
}

// The common transfer reducers operate on authenticated immutable windows.
// This scoped carrier never enters legacy RuntimeObservation history or creates
// a legacy winner event. Its target/chain/source comes solely from the handle.
func observeScopedTransfer(f *runtimeScopedTransferFlow, stream *runtimeTargetTransferStream, facts RuntimeEnhancementTargetOutcome, now int64) bool {
	if facts.Flow == nil || facts.Flow.private != f || facts.AttemptID != f.facts.AttemptID || facts.CandidateIdentity != f.facts.CandidateIdentity ||
		facts.Trial != f.trial || !sameScopedSelectionQuery(facts.Query, f.facts.Query) || !sameSelectionFacts(facts.Selection, f.facts.Selection) || !sameScopedNativeChainCustodyOrNil(facts.NativeChain, f.facts.NativeChain) || !slices.Equal(facts.AdapterChain, f.facts.AdapterChain) ||
		facts.OriginAddress != f.facts.OriginAddress || facts.RequestedAddress != f.facts.RequestedAddress || facts.DestinationIsFakeIP != f.facts.DestinationIsFakeIP || len(facts.Windows) == 0 || len(facts.Windows) > model.MaxRuntimeTransferWindows {
		return false
	}
	deadline := max(f.positiveUntil, scopedFlowTrialDeadline(facts.Flow))
	for i, w := range facts.Windows {
		if w.Sequence <= 0 || w.StartedUnixNS < f.facts.StartedUnixNS || w.ObservedUnixNS <= w.StartedUnixNS || w.ObservedUnixNS/1_000_000 > now || w.ObservedUnixNS/1_000_000 >= deadline ||
			w.ElapsedNS <= 0 || w.ElapsedNS > defaultTransferDecisionTTLMS*1_000_000 || w.UploadStartBytes < 0 || w.UploadEndBytes < w.UploadStartBytes || w.DownloadStartBytes < 0 || w.DownloadEndBytes < w.DownloadStartBytes ||
			w.Terminal && (facts.Kind != "transport_closed" || i != len(facts.Windows)-1) {
			return false
		}
		if i > 0 {
			p := facts.Windows[i-1]
			if w.Sequence != p.Sequence+1 || w.StartedUnixNS != p.ObservedUnixNS || w.UploadStartBytes != p.UploadEndBytes || w.DownloadStartBytes != p.DownloadEndBytes {
				return false
			}
		}
	}
	last := facts.Windows[len(facts.Windows)-1]
	o := model.RuntimeObservation{ProfileID: f.key.Scope.ProfileID, Network: "tcp", State: "active", Host: f.stream.Admission.Host, Destination: net.JoinHostPort(f.facts.RequestedAddress, strconv.Itoa(int(f.key.Target.Port))),
		Chain: slices.Clone(f.facts.AdapterChain), Outbound: f.facts.AdapterChain[len(f.facts.AdapterChain)-1], UploadBytes: last.UploadEndBytes, DownloadBytes: last.DownloadEndBytes,
		Transfer: &model.RuntimeTransferObservation{NativeOwnerEpoch: f.stream.Admission.Key.owner, AttemptID: f.facts.AttemptID, Windows: slices.Clone(facts.Windows)}}
	if facts.Kind == "transport_closed" {
		o.State = "closed"
	}
	if stream.Last != nil && runtimeTransferRegresses(*stream.Last, o) {
		return false
	}
	var previous []model.RuntimeTransferWindow
	if stream.Last != nil {
		previous = stream.Last.Transfer.Windows
		if previous[len(previous)-1].Sequence == last.Sequence {
			return false
		}
	}
	joined, valid := runtimeTransferWindowUnion(previous, facts.Windows)
	if !valid {
		return false
	}
	p := stream.Progress
	known := 0
	for i, w := range joined {
		// Preserve observed gaps/idle history even when the bounded terminal
		// carrier recovers a qualifying contiguous real suffix afterwards.
		if i == 0 && stream.Progress.Windows == 0 && w.Sequence != 1 || i > 0 && w.Sequence != joined[i-1].Sequence+1 {
			p.MissingWindows = true
		}
		if known < len(previous) && previous[known].Sequence == w.Sequence {
			known++
			continue
		}
		if len(previous) > 0 && w.Sequence <= previous[len(previous)-1].Sequence && !last.Terminal {
			return false // Earlier missing windows can only come from the native terminal tail.
		}
		up, down := w.UploadEndBytes-w.UploadStartBytes, w.DownloadEndBytes-w.DownloadStartBytes
		if p.Windows == math.MaxInt64 || up > math.MaxInt64-p.UploadBytes || down > math.MaxInt64-p.DownloadBytes || w.ElapsedNS > math.MaxInt64-p.ElapsedNS {
			return false
		}
		p.Windows++
		p.UploadBytes += up
		p.DownloadBytes += down
		p.ElapsedNS += w.ElapsedNS
		if down > 0 {
			p.DownloadWindows++
			p.DownloadProgressElapsedNS += w.ElapsedNS
		}
		if up == 0 && down == 0 {
			p.IdleWindows++
			p.IdleElapsedNS += w.ElapsedNS
		}
		if p.FirstObservedUnixNS == 0 || w.StartedUnixNS < p.FirstObservedUnixNS {
			p.FirstObservedUnixNS = w.StartedUnixNS
		}
	}
	p.LastObservedUnixNS, p.Terminal = last.ObservedUnixNS, last.Terminal
	if len(joined) > model.MaxRuntimeTransferWindows {
		joined = joined[len(joined)-model.MaxRuntimeTransferWindows:]
	}
	o.Transfer.Windows = joined
	stream.Last, stream.Progress = &o, p
	// Progress callbacks can carry one new window and terminal callbacks the
	// native actor's retained real tail. Count each immutable window once and
	// keep the existing eight-window bound for the unchanged common qualifier.
	return true
}

func (p *runtimeEnhancementTargetLearner) projectScopedTransfer(e runtimeEnhancementTargetLearningEntry, now int64, result *RuntimeEnhancementTargetHealth) {
	p.projectScopedTransferWithContext(context.Background(), e, now, result)
}

func (p *runtimeEnhancementTargetLearner) projectScopedTransferWithContext(ctx context.Context, e runtimeEnhancementTargetLearningEntry, now int64, result *RuntimeEnhancementTargetHealth) {
	if e.transfer == nil || !e.transferAuthenticated || scopedTransferChainWithdrawn(e) {
		return
	}
	if !scopedTransferControlEnabled(p.collection.private.store, p.profile.ID, e.transfer.Decision.Binding.TargetIdentity) {
		return
	}
	if !scopedTransferNativeChainCustodyCurrentWithContext(ctx, e) {
		return
	}
	if e.transfer.IdentityChangedBy != nil {
		return
	}
	value := scopedTransferLearning(e)
	item := e.transfer.Decision
	if !scopedComparisonWriteCurrent(e) ||
		e.trial != nil && e.trial.private.suspended.Load() && item.RetiredAtUnixMS == 0 {
		if item.Baseline != nil && now < item.ValidUntilUnixMS && runtimeTransferBaselineSampleCount(item, *item.Baseline, now) > 0 {
			match, err := routing.RoutePlanTargetMatchKey(item.Binding.TargetIdentity)
			if err == nil {
				result.TransferCollectionPreference = &routing.TransferCollectionPreference{MatchKey: match, Baseline: *item.Baseline, ValidUntilUnixMS: item.ValidUntilUnixMS, TrialEnded: true}
			}
		}
		if result.TransferCollectionPreference != nil && result.ValidUntilUnixMS <= now {
			result.ValidUntilUnixMS = item.ValidUntilUnixMS
			result.ObservedAtUnixMS = e.snapshot.ObservedAtUnixMS
		}
		return
	}
	if e.transfer.DialStoppedAtUnixMS == 0 {
		_, result.TransferComparison = scopedTransferSelectedComparison(e.transfer, now)
		if result.TransferComparison == nil {
			result.TransferTrialPreference = runtimeTransferPendingPreference(value, item.Binding, now)
		}
	}
	if result.TransferComparison == nil && result.TransferTrialPreference == nil {
		initial := scopedInitialBaseline(&item)
		result.TransferCollectionPreference = runtimeTransferCollectionFrom(value, item.Binding, now, initial)
		// Keep the same baseline through collection and issuance. Rank
		// still checks health and current authority on each connection.
		if pref := result.TransferCollectionPreference; pref != nil && item.Trial == nil && item.Baseline == nil {
			if e.shortCollectionDeadline(now) > now {
				result.TransferCollectionPreference = nil
			} else {
				pref.Baseline = initial
			}
		}
		if e.transfer.DialStoppedAtUnixMS != 0 && item.Baseline != nil && now < item.ValidUntilUnixMS && runtimeTransferBaselineSampleCount(item, *item.Baseline, now) > 0 {
			match, err := routing.RoutePlanTargetMatchKey(item.Binding.TargetIdentity)
			if err == nil {
				result.TransferCollectionPreference = &routing.TransferCollectionPreference{MatchKey: match, Baseline: *item.Baseline, ValidUntilUnixMS: item.ValidUntilUnixMS, TrialEnded: true}
			}
		}
	}
	if result.TransferComparison != nil || result.TransferTrialPreference != nil || result.TransferCollectionPreference != nil {
		if result.ValidUntilUnixMS <= now {
			result.ValidUntilUnixMS = item.ValidUntilUnixMS
			result.ObservedAtUnixMS = min(now, e.snapshot.ObservedAtUnixMS)
		}
		if e.trial != nil && e.trial.CurrentWithContext(ctx) && !(len(e.transfer.CompletedRounds) > 0 && runtimeTransferDecisionComparison(item, now) != nil) {
			result.Trial = e.trial
		}
	}
}

// A busy download can finish before the third full throughput window. Racing
// a new TLS handshake immediately afterwards can move the next segment to
// a fast-handshaking, slow-transferring relay. Give the active chain a short
// collection preference without substituting an incomplete transfer for a
// qualified measurement.
type scopedBulkActivity struct {
	candidate, attempt string
	chain              RuntimeEnhancementTargetNativeChainMetadata
	at, until          int64
}

func recentScopedBulk(stream *runtimeTargetTransferStream, facts RuntimeEnhancementTargetOutcome, now, until int64, chain runtimeScopedNativeChainCapture, qualified bool) *scopedBulkActivity {
	const holdMS = 10_000
	if facts.CloseFailed || facts.Trial != nil || chain.custody == nil || stream.Last == nil || stream.Last.Transfer == nil ||
		stream.Progress.MissingWindows || stream.Progress.UploadBytes <= 0 || stream.Progress.DownloadBytes < 4<<20 ||
		stream.Progress.UploadBytes >= stream.Progress.DownloadBytes || facts.ObservedAtUnixMS > now {
		return nil
	}
	windows := stream.Last.Transfer.Windows
	if len(windows) == 0 {
		return nil
	}
	last := windows[len(windows)-1]
	if last.ObservedUnixNS/1_000_000 > now {
		return nil
	}
	// A partial EOF must not extend (or erase) the last complete pair.
	if last.Terminal && last.ElapsedNS < int64(time.Second) {
		windows = windows[:len(windows)-1]
	}
	if len(windows) == 0 {
		return nil
	}
	at := windows[len(windows)-1].ObservedUnixNS / 1_000_000
	until = min(until, at+holdMS)
	if until <= now || !busyDownloadPair(windows) && !shortDownloadActivity(stream.Progress, facts, last, qualified) {
		return nil
	}
	return &scopedBulkActivity{candidate: facts.CandidateIdentity, attempt: facts.AttemptID, chain: chain.metadata, at: at, until: until}
}

// For fast bodies, the native reader can witness two actual byte crossings
// even though slow start and a partial EOF straddle the 1 s window boundaries.
// A clean EOF alone, a late close or one buffered burst cannot prove activity.
func shortDownloadActivity(p runtimeTargetTransferProgress, facts RuntimeEnhancementTargetOutcome, last model.RuntimeTransferWindow, qualified bool) bool {
	// Crossing the normal three-second boundary does not imply three
	// qualifying windows. Beyond that boundary require a full native
	// second of progress or qualifying windows from this very stream.
	active := facts.ClosedBulkProgress || facts.ClosedDownloadActivity && (qualified || p.ElapsedNS <= defaultTransferMinElapsedNS)
	return active && facts.Kind == "transport_closed" && p.IdleWindows == 0 &&
		p.Terminal && last.Terminal && p.ElapsedNS <= closedBulkMaxElapsedNS &&
		last.DownloadEndBytes > last.DownloadStartBytes &&
		uint64(last.DownloadEndBytes) == facts.DownloadBytes && uint64(last.UploadEndBytes) == facts.UploadBytes &&
		p.DownloadBytes == last.DownloadEndBytes && p.UploadBytes == last.UploadEndBytes
}

func busyDownloadPair(windows []model.RuntimeTransferWindow) bool {
	if len(windows) < 2 {
		return false
	}
	prev, last := windows[len(windows)-2], windows[len(windows)-1]
	if prev.Terminal || prev.Sequence+1 != last.Sequence || prev.ObservedUnixNS != last.StartedUnixNS ||
		prev.DownloadEndBytes != last.DownloadStartBytes || prev.UploadEndBytes != last.UploadStartBytes ||
		last.DownloadEndBytes-prev.DownloadStartBytes < 4<<20 {
		return false
	}
	for _, w := range windows[len(windows)-2:] {
		down := w.DownloadEndBytes - w.DownloadStartBytes
		if w.ElapsedNS < int64(time.Second) || w.ElapsedNS > 2*int64(time.Second) ||
			down < 1<<20 || w.UploadEndBytes-w.UploadStartBytes >= down {
			return false
		}
	}
	return true
}

// Validate the original flow only once, at the reduction boundary. A
// second one-shot Current here could discard the bounded native check as
// soon as another reader arrived. The producer and pre/post-commit
// ownership checks are independent and still required.
func (p *runtimeEnhancementTargetLearner) transferOutcome(checks *learningSourceChecks, e runtimeEnhancementTargetLearningEntry, facts RuntimeEnhancementTargetOutcome, now int64, stream *runtimeTargetTransferStream, witness RuntimeEnhancementTargetOutcomeWitness) (runtimeEnhancementTargetLearningEntry, bool) {
	f := facts.Flow
	if f == nil || f.private == nil || f.private.learner != p || !checks.check(f.CurrentWithContext) || !observeScopedTransfer(f.private, stream, facts, now) {
		return e, false
	}
	// A local upload FIN advances the authenticated window cursor only.
	// It is neither additional delivery nor a terminal. Any provisional
	// comparison is independently verified in scopedResponseStartTiming.
	if facts.Kind == "transport_progress" {
		if w, ok := witness.(interface{ PostHelloWaitWindow() bool }); ok && w.PostHelloWaitWindow() {
			return e, true
		}
	}
	flow := f.private
	if a := e.bulkActivity; a != nil && (now >= a.until || facts.CloseFailed && a.attempt == facts.AttemptID) {
		e.bulkActivity = nil
	}
	if flow.automaticGroupCurrent != nil {
		e.automaticGroupCurrent = flow.automaticGroupCurrent
	}
	e.transfer = cloneScopedTransferState(e.transfer)
	if e.transfer != nil && flow.trial != nil && flow.trial != e.trial {
		return e, true // Old established bodies keep running, never refill a new round.
	}
	if e.transfer != nil && flow.trial != nil {
		value := scopedTransferLearning(e)
		if _, stop := runtimeTransferTrialProgressStop(value, stream, now); stop != nil {
			e.transfer.Decision.TrialStoppedBy = stop
			return e, true
		}
	}
	// DNS is an independent original deadline. Retained trial custody after
	// DNS expiry can only stop the old allowance, never create positive facts.
	if now >= flow.positiveUntil {
		return e, true
	}
	var nativeChain runtimeScopedNativeChainCapture
	if facts.NativeChain != nil {
		var valid bool
		nativeChain, valid = scopedNativeChainCapture(facts.NativeChain)
		if !valid || !slices.Equal(nativeChain.metadata.AdapterChain, facts.AdapterChain) {
			// The established body keeps its original socket and raw windows.
			// Unknown/changed chain custody cannot qualify an old advantage.
			return e, true
		}
	}
	last := facts.Windows[len(facts.Windows)-1]
	e.observeShortAttempt(witness, facts)
	// The verified stream and any spent observation still advance. A TLS
	// rejection cannot prove a good response, a timeout or a bad path.
	if facts.TLSReplyExcluded {
		return e, true
	}
	// Established observations retain their original flow/DNS window. A later
	// window or EOF cannot restart it; the expired allocation permit is not the
	// lifetime of already authenticated passive bytes.
	healthUntil := min(flow.positiveUntil, scopedPassiveFactDeadline(last.ObservedUnixNS/1_000_000,
		e.snapshot.Limits.TTLMS, flow.facts.Query.Target.DNSValidUntilUnixMS))
	if healthUntil > now {
		timedOut := false
		if last.Terminal && flow.key.Target.Protocol == routing.TargetTCP && !facts.CloseFailed &&
			last.UploadEndBytes > 0 && last.DownloadEndBytes == 0 {
			if socket, ok := witness.(interface{ TargetTCPResponseTimeout() (time.Duration, bool) }); ok {
				wait, valid := socket.TargetTCPResponseTimeout()
				timedOut = valid && wait >= 5*time.Second && wait <= time.Duration(last.ObservedUnixNS-flow.facts.StartedUnixNS)
			}
		}
		outcome, code, confidence := scopedBidirectionalOutcome(uint64(last.UploadEndBytes), uint64(last.DownloadEndBytes), timedOut)
		// The authenticated stream cursor and the bounded availability
		// history are independent. A slow EOF may arrive behind a newer
		// burst on this path. Never rewrite its time or replace newer facts.
		superseded := false
		event := routing.TargetObservation{Key: routing.TargetEvidenceKey{Target: flow.key.Target, Path: flow.stream.Admission.Path, Level: routing.TargetEvidenceBidirectional}, Target: flow.facts.Query.Target,
			Scope: e.snapshot.Scope, ScopeEpoch: e.snapshot.ScopeEpoch, PlanGeneration: flow.learner.generation, PlanIdentitySHA256: flow.lease.private.binding.RecordSHA256,
			RequestID: flow.facts.AttemptID, AttemptID: flow.facts.AttemptID + ":" + strconv.FormatInt(last.Sequence, 10), ArtifactSHA256: flow.lease.private.binding.Publication.ArtifactSHA256,
			Source: routing.TargetEvidencePassive, Outcome: outcome, FailureCode: code, ConfidenceBPS: confidence, StartedAtUnixMS: flow.facts.StartedAtUnixMS, ObservedAtUnixMS: last.ObservedUnixNS / 1_000_000, ValidUntilUnixMS: healthUntil}
		if retainScopedBodyHealth(e.snapshot, event, now) {
			switch err := e.admitObservation(flow.key.Target, event, now); err {
			case nil:
			case routing.ErrTargetEvidenceSuperseded:
				// This single optional event was already compacted. Keep the
				// original terminal transaction and its final source checks.
				superseded = true
				learningCounts.compactedHealth.Add(1)
			default:
				return e, false
			}
		}
		if !superseded {
			if last.DownloadEndBytes > 0 {
				e = e.observeQuietReply(facts, witness, nativeChain, healthUntil, now)
			} else if timedOut {
				e = e.endQuietRun(facts.CandidateIdentity, facts.ObservedAtUnixMS)
			} else if last.Terminal && last.UploadEndBytes > 0 {
				e = p.observeQuietClose(e, flow, facts, witness, nativeChain, healthUntil, now)
			}
		}
	}
	sample, ok := qualifyRuntimeTransferSample(stream)
	if !ok && facts.ClosedBulkProgress {
		sample, ok = qualifyScopedClosedBulk(stream, facts)
	}
	// A lost final receipt can leave a diagnostic-only cohort behind.
	// Even a fully qualified stream cannot restore its authority. Retain
	// only the fresh activity of this live carrier on a successful retry;
	// never derive the hint from stored samples or issue another trial.
	if !ok || e.transfer != nil && !e.transferAuthenticated {
		if activity := recentScopedBulk(stream, facts, now, flow.positiveUntil, nativeChain, ok); activity != nil &&
			(e.bulkActivity == nil || activity.at > e.bulkActivity.at) {
			e.bulkActivity = activity
		}
	}
	if !ok {
		e.observeCollectionMiss(flow, facts, stream, healthUntil, now)
		return p.advanceScopedTransferExploration(e, flow.lease, now, flow.facts.Query.Target.DNSValidUntilUnixMS), true
	}
	e = rememberSpeedPriorSample(e, flow, sample, now)
	if e.completedPassive != nil && e.completedPassive.checkpoint != nil && e.completedPassive.checkpoint.trialIssued &&
		e.transfer != nil && e.transfer.Decision.Trial == nil && now < e.transfer.Decision.ValidUntilUnixMS &&
		sameCompletedTransferCohort(&e.completedPassive.checkpoint.transfer, e.transfer) {
		var resumed bool
		e, resumed = resumeCompletedPendingTrial(e, flow, stream, sample, now)
		if !resumed {
			return e, true // Pending/invalid old capability never permits a replacement trial.
		}
	}
	if e.transfer != nil && !e.transferAuthenticated && now < e.transfer.Decision.ValidUntilUnixMS {
		return e, true
	}
	if e.transfer == nil || now >= e.transfer.Decision.ValidUntilUnixMS {
		relearn := int64(0)
		if e.transfer != nil {
			relearn = e.transfer.Decision.ValidUntilUnixMS
		}
		if flow.facts.StartedUnixNS/1_000_000 <= relearn {
			return e, true
		}
		decisionUntil := now + defaultTransferDecisionTTLMS
		transfer := &runtimeScopedTransferState{ExplorationSchemaVersion: 1,
			Decision: runtimeTransferDecision{Binding: *flow.stream.Admission.CatalogBinding, CreatedUnixMS: now, ValidUntilUnixMS: decisionUntil, RelearnAfterUnixMS: relearn}}
		if len(e.paths) > 2 {
			// Multiple challengers share one fixed exploration limit. A single
			// challenger keeps its original trial and fresh per-flow DNS checks.
			head, available := readRuntimeEnhancementAuthority(flow.lease.private.store)
			if !available {
				return e, true
			}
			slot, found := head.slots[flow.key.Scope.RecordID]
			if !found || slot.recordIdentity != flow.key.Scope.RecordSHA256 {
				return e, true
			}
			until := decisionUntil
			if slot.expires > 0 {
				until = min(until, slot.expires)
			}
			if dnsUntil := flow.facts.Query.Target.DNSValidUntilUnixMS; dnsUntil > 0 {
				until = min(until, dnsUntil)
			}
			if until <= now {
				return e, true
			}
			transfer.ExplorationSchemaVersion = 2
			transfer.ExplorationUntilUnixMS = until
		}
		e.transfer = transfer
		e.transferAuthenticated = true
		e.chainFence, e.chainCaptures = &runtimeScopedTransferChainFence{}, nil
		e.comparisonFence = &runtimeScopedComparisonWriteFence{}
		e.comparisonEpoch = 0 // Independent new cohort, never reset the old shared fence.
	}
	if facts.NativeChain != nil {
		e = retainScopedNativeChainCapture(e, facts, nativeChain)
	}
	item := e.transfer.Decision
	if scopedCandidateContradicted(e.transfer) {
		return p.advanceScopedTransferExploration(e, flow.lease, now, flow.facts.Query.Target.DNSValidUntilUnixMS), true
	}
	if now >= item.ValidUntilUnixMS || flow.facts.StartedUnixNS/1_000_000 <= item.RelearnAfterUnixMS || scopedTransferChainWithdrawn(e) || e.transfer.IdentityChangedBy != nil || e.transfer.DialStoppedAtUnixMS != 0 || item.TrialStoppedBy != nil || item.PathInvalidatedBy != nil || item.CohortInvalidatedBy != nil {
		return e, true
	}
	if changed, ok := invalidateRuntimeTransferCohort(item, sample, flow.facts.StartedUnixNS, now); ok {
		e.transfer.Decision = changed
		return e, true
	}
	if item.RetiredAtUnixMS != 0 {
		changed, ok := invalidateRuntimeTransferReview(item, sample, flow.facts.StartedUnixNS)
		if !ok {
			changed, ok = continueRuntimeTransferReview(changed, sample, flow.facts.StartedUnixNS, now)
		}
		if ok {
			e.transfer.Decision = changed
		}
		return e, true
	}
	// Ordinary observations of this same exit cannot count toward the
	// three trial streams or occupy their bounded slots. Retain evidence of
	// mismatched identities, and never evict a marked trial observation.
	if flow.trial != nil && item.Trial != nil && sample.Path == item.Trial.Candidate &&
		sample.TrialIdentitySHA256 == item.Trial.IdentitySHA256 && runtimeTransferPathIdentityConsistent(item, sample.Path) {
		item.Samples = slices.DeleteFunc(item.Samples, func(s runtimeTransferSample) bool {
			return s.Path == sample.Path && s.TrialIdentitySHA256 == "" && sameRuntimeTransferPathIdentity(s, sample)
		})
	}
	replace, keep := runtimeTransferSampleSlot(item, sample, flow.facts.StartedUnixNS)
	if item.Trial == nil && item.Baseline == nil && replace < 0 &&
		(keep || slices.ContainsFunc(item.Samples, func(s runtimeTransferSample) bool {
			return s.StreamSHA256 == sample.StreamSHA256
		})) {
		e.observeCollectionDemand(sample)
	}
	if keep {
		if replace >= 0 {
			// The old full cohort and trial are immutable. A fresh qualified
			// changed path is separate withdrawal evidence, not a replacement
			// sample that silently keeps the old finite allowance executable.
			sample.AdapterChain = slices.Clone(sample.AdapterChain)
			e.transfer.IdentityChangedBy = &runtimeTransferReviewSample{AdmissionUnixNS: flow.facts.StartedUnixNS, Sample: sample}
			return e, true
		} else {
			item.Samples = append(slices.Clone(item.Samples), sample)
		}
	} else {
		if reviewed, changed := reviewRuntimeTransferDecision(item, sample, flow.facts.StartedUnixNS, now); changed {
			item = reviewed
		}
	}
	e.transfer.Decision = item
	if item.Trial == nil {
		e = p.issueScopedTransferTrial(e, flow.lease, now, flow.facts.Query.Target.DNSValidUntilUnixMS)
	} else {
		e = p.advanceScopedTransferExploration(e, flow.lease, now, flow.facts.Query.Target.DNSValidUntilUnixMS)
	}
	return e, true
}

func (p *runtimeEnhancementTargetLearner) issueScopedTransferTrial(e runtimeEnhancementTargetLearningEntry, lease *RuntimeEnhancementExecutionLease, now, dnsUntil int64) runtimeEnhancementTargetLearningEntry {
	item := e.transfer.Decision
	if e.completedPassive != nil && e.completedPassive.checkpoint != nil && e.completedPassive.checkpoint.trialIssued && item.Trial == nil &&
		sameCompletedTransferCohort(&e.completedPassive.checkpoint.transfer, e.transfer) {
		return e // Original pending or spent allowance cannot be reissued.
	}
	return p.allocateScopedTransferTrial(e, lease, now, dnsUntil)
}

// The initial cohort's completed-flow checkpoint guards first issuance above.
// A later allocation comes only from advanceScopedTransferExploration, after
// the previous native allowance has drained and its unique round is archived.
func (p *runtimeEnhancementTargetLearner) allocateScopedTransferTrial(e runtimeEnhancementTargetLearningEntry, lease *RuntimeEnhancementExecutionLease, now, dnsUntil int64) runtimeEnhancementTargetLearningEntry {
	item := e.transfer.Decision
	baseline := scopedInitialBaseline(&item)
	if item.Baseline != nil {
		baseline = *item.Baseline
	}
	if runtimeTransferBaselineSampleCount(item, baseline, now) != defaultTransferSamplesPerPath || !lease.Current() || len(e.paths) < 2 {
		return e
	}
	until := min(now+defaultTransferTrialTTLMS, item.ValidUntilUnixMS)
	if e.transfer.ExplorationSchemaVersion == 2 {
		until = min(until, e.transfer.ExplorationUntilUnixMS)
		if dnsUntil > 0 {
			until = min(until, dnsUntil)
		}
	} else if len(e.transfer.CompletedRounds) > 0 {
		until = min(until, e.transfer.CompletedRounds[0].Decision.Trial.ValidUntilUnixMS)
	}
	if now >= until {
		return e
	}
	if !scopedTransferControlEnabled(p.collection.private.store, p.profile.ID, item.Binding.TargetIdentity) {
		return e
	}
	health := runtimeEnhancementTargetRankHealth(routing.PathHealthSnapshot{ContextID: p.network.OpaqueID}, e.snapshot, item.Binding.TargetIdentity, now)
	ranker, err := p.candidateRanker(e.candidates, false)
	if err != nil {
		return e
	}
	match, err := routing.RoutePlanTargetMatchKey(item.Binding.TargetIdentity)
	if err != nil {
		return e
	}
	rankHealth := []routing.ScopedNativeRankHealth{}
	for _, row := range health.Paths {
		for i, path := range e.paths {
			if row.Path == path {
				row.Path = routing.BoundPathRef{}
				rankHealth = append(rankHealth, routing.ScopedNativeRankHealth{Identity: e.candidates[i].Identity, Health: row})
				break
			}
		}
	}
	ranked, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: p.network, MatchKey: match,
		Health: rankHealth, HealthObservedAtUnixMS: e.snapshot.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS,
		TransferCollectionPreference: &routing.TransferCollectionPreference{MatchKey: match, Baseline: baseline, ValidUntilUnixMS: item.ValidUntilUnixMS}})
	if err != nil || ranked.Plan.Primary != baseline {
		return e
	}
	for _, candidate := range scopedInitialChallengers(&item, baseline, ranked.Plan.OrderedCandidates) {
		if candidate == baseline || scopedTransferCandidateAlreadyTried(e.transfer, candidate) {
			continue
		}
		blocked := slices.ContainsFunc(health.Paths, func(h routing.PathHealth) bool {
			return h.Path == candidate && (h.State == routing.PathHealthUnhealthy || h.State == routing.PathHealthQuarantined || h.CircuitOpenUntilUnixMS > now)
		})
		if blocked {
			continue
		}
		plan := routing.RouteCatalogTargetPlan{Binding: item.Binding, Scope: routing.CandidateScope{Candidates: e.paths}, Constraint: routing.RuleConstraint{EnforcementMode: routing.RouteEnforcementEnforce, Class: routing.RuleConstraintAdaptive}, Plan: routing.RoutePlan{Primary: baseline, OrderedCandidates: e.paths}}
		trial, err := routing.BuildRouteTransferTrial(plan, candidate, now, until, defaultTransferSamplesPerPath, 1, 1000)
		if err != nil {
			continue
		}
		// Scope, record and network distinguish otherwise identical occurrences.
		// These are metadata; only the private capability may execute this trial.
		key := p.transferKeyForEntry(e)
		bound, _ := json.Marshal(key)
		digest := sha256.Sum256(append([]byte(trial.IdentitySHA256), bound...))
		e.transfer.OpaqueIdentitySHA256 = "sha256:" + hex.EncodeToString(digest[:])
		item.Baseline = &baseline
		item.Trial = &trial
		e.transfer.Decision = item
		m := RuntimeEnhancementTransferTrialMetadata{IdentitySHA256: e.transfer.OpaqueIdentitySHA256, IssuedAtUnixMS: trial.IssuedAtUnixMS, ValidUntilUnixMS: trial.ValidUntilUnixMS,
			ExplorationUntilUnixMS: e.transfer.ExplorationUntilUnixMS, MaxNewConnections: trial.MaxNewConnections, MaxConcurrentConnections: trial.MaxConcurrentConnections, DialTimeoutMS: trial.DialTimeoutMS}
		for i, path := range e.paths {
			if path == baseline {
				m.BaselineIdentity = e.candidates[i].Identity
			}
			if path == candidate {
				m.CandidateIdentity = e.candidates[i].Identity
			}
		}
		e.trial = &RuntimeEnhancementTransferTrial{private: &runtimeScopedTransferTrial{cache: p.cache, key: key, lease: lease, metadata: m}}
		return e
	}
	return e
}

func (p *runtimeEnhancementTargetLearner) transferKeyForEntry(e runtimeEnhancementTargetLearningEntry) runtimeEnhancementLearningKey {
	var key runtimeEnhancementLearningKey
	_ = json.Unmarshal([]byte(e.order), &key)
	return key
}

func validateScopedTransferState(e runtimeEnhancementTargetCacheStoredEntry) error {
	v := e.Transfer
	if v == nil {
		return nil
	}
	if e.Key.Target.Protocol != routing.TargetTCP {
		return ErrRuntimeEnhancementTargetLearning
	}
	item := v.Decision
	if !reflect.DeepEqual(item.Binding, scopedTransferBinding(e.Key, item.Binding.OriginalPath)) {
		return ErrRuntimeEnhancementTargetLearning
	}
	// Reuse the existing bounded qualified-window, immutable cohort, review and
	// stop validators. The scoped trial identity additionally binds exact scope.
	if item.Trial != nil {
		bound, _ := json.Marshal(e.Key)
		digest := sha256.Sum256(append([]byte(item.Trial.IdentitySHA256), bound...))
		if v.OpaqueIdentitySHA256 != "sha256:"+hex.EncodeToString(digest[:]) {
			return ErrRuntimeEnhancementTargetLearning
		}
	} else if v.OpaqueIdentitySHA256 != "" {
		return ErrRuntimeEnhancementTargetLearning
	}
	value := &runtimeTargetLearningState{Snapshot: &e.Snapshot, ObservedBindings: []routing.RouteObservedBinding{item.Binding}, TransferDecisions: []runtimeTransferDecision{item}}
	if err := validateRuntimeTransferDecisions(value); err != nil {
		return err
	}
	if err := validateScopedTransferExploration(e); err != nil {
		return err
	}
	if len(v.ChainRetirements) > routing.MaxRoutePlanCandidates {
		return ErrRuntimeEnhancementTargetLearning
	}
	if changed := v.IdentityChangedBy; changed != nil {
		s := changed.Sample
		replace, keep := runtimeTransferSampleSlot(item, s, changed.AdmissionUnixNS)
		if item.Trial == nil || item.Baseline == nil || replace < 0 || !keep || s.TrialIdentitySHA256 != "" || !validConfigurationRevision(s.StreamSHA256) ||
			changed.AdmissionUnixNS <= 0 || s.StartedUnixNS < changed.AdmissionUnixNS || s.ObservedUnixNS <= s.StartedUnixNS || s.ObservedUnixNS/1_000_000 >= item.ValidUntilUnixMS ||
			!validRuntimeTransferSampleDuration(s) || s.Windows < defaultTransferMinWindows || s.Windows > 8 || s.DownloadBytes < defaultTransferMinBytes || transferSampleRate(s) == 0 ||
			len(s.AdapterChain) == 0 || len(s.AdapterChain) > 8 || len(s.RequestedAddress) > 64 {
			return ErrRuntimeEnhancementTargetLearning
		}
		for _, name := range s.AdapterChain {
			if !runtimeCatalogBoundedText(name, 256) {
				return ErrRuntimeEnhancementTargetLearning
			}
		}
	}
	live := runtimeEnhancementTargetLearningEntry{candidates: e.Candidates, paths: e.Snapshot.Paths, transfer: v}
	seenRetirements := map[string]bool{}
	for _, retirement := range v.ChainRetirements {
		if seenRetirements[retirement.CandidateIdentity] || !scopedChainRetirementValid(retirement, live) {
			return ErrRuntimeEnhancementTargetLearning
		}
		seenRetirements[retirement.CandidateIdentity] = true
	}
	if v.DialStoppedAtUnixMS != 0 && (item.Trial == nil || v.DialStoppedAtUnixMS < item.Trial.IssuedAtUnixMS || v.DialStoppedAtUnixMS >= item.ValidUntilUnixMS || !runtimeCatalogBoundedText(v.DialStopAttemptID, 256) || v.DialStopKind != "dial_error" && v.DialStopKind != "connection_refused" && v.DialStopKind != "dial_timeout") {
		return ErrRuntimeEnhancementTargetLearning
	}
	return nil
}

func (p *runtimeEnhancementTargetLearner) stopScopedTransferDial(e runtimeEnhancementTargetLearningEntry, facts RuntimeEnhancementTargetOutcome, now int64) (runtimeEnhancementTargetLearningEntry, bool) {
	t := facts.Trial
	kind := facts.ErrorKind
	if scopedTCPTransportFailure(kind) {
		kind = "dial_error" // Retain the existing durable trial withdrawal code.
	}
	if t == nil || t.private == nil || t.private.cache != p.cache || t.private.key != p.transferKeyForEntry(e) || !t.observationCurrent() || !scopedTransferTrialUnstopped(e.transfer) ||
		facts.CandidateIdentity != t.Metadata().CandidateIdentity || facts.UploadBytes != 0 || facts.DownloadBytes != 0 ||
		kind != "connection_refused" && kind != "dial_error" && kind != "dial_timeout" {
		return e, false
	}
	e.transfer = cloneScopedTransferState(e.transfer)
	e.transfer.DialStoppedAtUnixMS, e.transfer.DialStopAttemptID, e.transfer.DialStopKind = now, facts.AttemptID, kind
	return e, true
}
