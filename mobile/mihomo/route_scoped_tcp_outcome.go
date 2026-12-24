package mihomo

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

const MaxScopedEnhancementTCPOutcomeQueue = 256
const MaxScopedEnhancementTCPOutcomeDrain = 64

// Closed TCP observation custody only, anchored to the original actual Close.
// This does not extend admission, permissions, samples, trials or ordinary errors.
const ScopedEnhancementClosedTerminalRetention = 2 * time.Second

var scopedTCPOutcomeQueue = struct {
	mu          sync.Mutex
	rows        []*ScopedEnhancementTCPOutcome
	udpRows     []*ScopedEnhancementUDPOutcome
	udpPending  map[*tunnel.RouteScopedUDPAssociation]*scopedEnhancementUDPRetention
	retirements []*scopedEnhancementChainRetirement
	wake        chan struct{}
	dropped     atomic.Uint64
}{wake: make(chan struct{}, 1)}

// Caller holds mu. UDP shares the existing bounded control queue; enabling
// another protocol does not double retained outcomes or add a second worker.
func scopedEnhancementOutcomeQueueLengthLocked() int {
	return len(scopedTCPOutcomeQueue.rows) + len(scopedTCPOutcomeQueue.udpRows) + len(scopedTCPOutcomeQueue.udpPending) + len(scopedTCPOutcomeQueue.retirements)
}

// Admission reserves one bounded slot for each real native/Core flow. Close
// publishes into the native flow's private atomic slot, so a full ordinary
// event queue or contended source reader cannot lose its terminal observation.
var scopedTCPTerminalSlots [MaxScopedEnhancementTCPOutcomeQueue]atomic.Pointer[scopedEnhancementEstablishedFlow]

// Scheduling hint only. Refilling a just-acknowledged low slot must not
// starve a waiting terminal at the other end of the fixed array.
var scopedTCPDrainStart atomic.Uint32

// This pointer is minted only from native actor custody. The fields contain
// no payload/URL, permission or install protocol. Serialized facts and a
// literal witness cannot attest that a real leaf/socket was attempted.
type ScopedEnhancementTCPOutcome struct {
	retained             *scopedEnhancementEstablishedFlow
	session              *ScopedEnhancementExecution
	native               *tunnel.RouteScopedTCPOutcome
	facts                appservice.RuntimeEnhancementTargetOutcome
	committedObservation atomic.Bool
}

// This scalar acknowledges only Core's exact durable ordinary failure row.
// It performs no Current check, IO, clock sampling or authority renewal.
func (o *ScopedEnhancementTCPOutcome) AcknowledgeCommittedTargetObservation() {
	if o != nil && o.native != nil && o.facts.Kind == "adapter_error" && o.facts.Flow == nil && o.facts.Trial == nil {
		o.committedObservation.Store(true)
	}
}

func (o *ScopedEnhancementTCPOutcome) TargetObservationPending() bool {
	return o != nil && o.native != nil && o.facts.Kind == "adapter_error" && o.facts.Flow == nil && o.facts.Trial == nil &&
		!o.committedObservation.Load() && !o.session.observationSourceRetired(currentRouteAuthorityOwner.Load())
}

func (*ScopedEnhancementTCPOutcome) MarshalJSON() ([]byte, error) {
	return nil, ErrScopedEnhancementUnavailable
}
func (*ScopedEnhancementTCPOutcome) UnmarshalJSON([]byte) error {
	return ErrScopedEnhancementUnavailable
}
func (o *ScopedEnhancementTCPOutcome) Lease() *appservice.RuntimeEnhancementExecutionLease {
	if o == nil || o.session == nil {
		return nil
	}
	return o.session.lease
}
func (o *ScopedEnhancementTCPOutcome) Current() bool {
	if o != nil && o.facts.Flow != nil {
		if o.facts.Kind == "transport_closed" && !o.TerminalObservationPending() {
			return false
		}
		return o.native != nil && o.native.EstablishedFlow() != nil && o.native.Current() && o.facts.Flow.Current() &&
			o.session != nil && o.native.Facts().Permit == o.session.facts
	}
	return o != nil && o.session != nil && o.native != nil && o.native.Current() && o.session.Current() &&
		o.native.Facts().Permit == o.session.facts && o.facts.Query.DNSContextID == o.session.dns.source.DNSContextID
}

// The control consumer may wait only on explicitly busy source locks. A
// wrapper's denial still belongs to the wrapper and a closing flow keeps
// its original delivery deadline on both sides of the check.
func (o *ScopedEnhancementTCPOutcome) CurrentForLearning(ctx context.Context, original appservice.RuntimeEnhancementTargetOutcomeWitness) bool {
	if ctx == nil || ctx.Err() != nil || original == nil {
		return false
	}
	if _, bounded := ctx.Deadline(); !bounded || original != o {
		return original.Current()
	}
	if o == nil || o.session == nil || o.native == nil {
		return false
	}
	if o.facts.Flow != nil {
		closed := o.facts.Kind == "transport_closed"
		return (!closed || o.TerminalObservationPending()) && o.native.EstablishedFlow() != nil &&
			o.native.CurrentForLearning(ctx) && o.facts.Flow.CurrentWithContext(ctx) &&
			o.native.Facts().Permit == o.session.facts && (!closed || o.TerminalObservationPending()) && ctx.Err() == nil
	}
	if !o.native.CurrentForLearning(ctx) {
		return false
	}
	current, _ := o.session.CurrentWithContextFor(ctx, o.session)
	return current && o.native.Facts().Permit == o.session.facts &&
		o.facts.Query.DNSContextID == o.session.dns.source.DNSContextID && ctx.Err() == nil
}

// TargetTCPSelectionTicket identifies the original native attempt's selection.
// An established flow can outlive its dial permission. Returning its original
// ticket does not renew that permission or reconstruct it from a route label.
func (o *ScopedEnhancementTCPOutcome) TargetTCPSelectionTicket() *appservice.RuntimeEnhancementTargetSelectionTicket {
	if o == nil || o.native == nil {
		return nil
	}
	ticket, _ := o.native.SelectionTicket().(*appservice.RuntimeEnhancementTargetSelectionTicket)
	return ticket
}

func (o *ScopedEnhancementTCPOutcome) TargetTCPResponseTimeout() (time.Duration, bool) {
	if o == nil || o.facts.Flow == nil || !o.Current() {
		return 0, false
	}
	return o.native.TargetTCPResponseTimeout()
}

func (o *ScopedEnhancementTCPOutcome) TargetTCPConnectTiming() (appservice.RuntimeEnhancementTargetConnectTiming, bool) {
	if o == nil || o.native == nil || o.facts.Kind != "target_tcp_connected" || !o.Current() {
		return appservice.RuntimeEnhancementTargetConnectTiming{}, false
	}
	elapsed, valid := o.native.TargetTCPConnectElapsed()
	facts := o.native.Facts()
	return appservice.RuntimeEnhancementTargetConnectTiming{AttemptID: facts.AttemptID, CandidateIdentity: facts.CandidateIdentity, Elapsed: elapsed,
		StartedAtUnixMS: facts.StartedAtUnixMS, FinishedAtUnixMS: facts.ObservedAtUnixMS}, valid
}

func (o *ScopedEnhancementTCPOutcome) ProxySetupTiming() (appservice.RuntimeEnhancementProxySetupTiming, bool) {
	if o == nil || o.native == nil || o.facts.Kind != "adapter_return" && o.facts.Kind != "transport_progress" && o.facts.Kind != "transport_closed" || !o.Current() {
		return appservice.RuntimeEnhancementProxySetupTiming{}, false
	}
	protocol, requested, elapsed, started, finished, valid := o.native.ProxySetupElapsed()
	return appservice.RuntimeEnhancementProxySetupTiming{AttemptID: o.facts.AttemptID, CandidateIdentity: o.facts.CandidateIdentity,
		Protocol: protocol, RequestedAddress: requested, Elapsed: elapsed, StartedAtUnixMS: started, FinishedAtUnixMS: finished}, valid
}

// Optional actual I/O receipt, distinct from DIRECT target establishment and
// proxy command ACK. The native actor owns the once-only original times.
func (o *ScopedEnhancementTCPOutcome) ResponseStartTiming() (appservice.RuntimeEnhancementResponseStartTiming, bool) {
	if o == nil || o.native == nil || o.facts.Flow == nil || !o.Current() {
		return appservice.RuntimeEnhancementResponseStartTiming{}, false
	}
	elapsed, started, finished, valid := o.native.ResponseStartWaiting()
	var exchange time.Duration
	if valid && o.facts.Kind == "transport_closed" {
		exchange, _ = o.native.ShortExchangeWaiting()
	}
	return appservice.RuntimeEnhancementResponseStartTiming{AttemptID: o.facts.AttemptID, CandidateIdentity: o.facts.CandidateIdentity,
		Elapsed: elapsed, InitialDataElapsed: o.native.InitialDataWaiting(), PayloadElapsed: o.native.PayloadWaiting(), ShortExchangeElapsed: exchange, StartedAtUnixMS: started, FinishedAtUnixMS: finished}, valid
}

// TargetTCPSmallBurst is deliberately separate from ShortExchangeElapsed.
// A short-lived encrypted burst cannot attest how many streams were in use.
func (o *ScopedEnhancementTCPOutcome) TargetTCPSmallBurst() (time.Duration, uint32, bool) {
	if o == nil || o.native == nil || o.facts.Kind != "transport_closed" || o.facts.Flow == nil || !o.Current() {
		return 0, 0, false
	}
	return o.native.SmallBurstWaiting()
}

// The deadline belongs to the actual native Close, never to dequeue/retry or
// capture renewal. This scalar does not attest source, health or permission.
func (o *ScopedEnhancementTCPOutcome) TerminalObservationRetryUntilUnixMS() int64 {
	if o == nil || o.native == nil || o.facts.Flow == nil || o.facts.Kind != "transport_closed" {
		return 0
	}
	f := o.native.EstablishedFlow()
	if f == nil || f.TerminalOutcome() != o.native || f.ClosedAtUnixMS() <= 0 {
		return 0
	}
	return f.ClosedAtUnixMS() + ScopedEnhancementClosedTerminalRetention.Milliseconds()
}

func (o *ScopedEnhancementTCPOutcome) TerminalObservationPending() bool {
	until := o.TerminalObservationRetryUntilUnixMS()
	return until > 0 && o.native.EstablishedFlow().ClosedObservationWithin(ScopedEnhancementClosedTerminalRetention) &&
		!o.facts.Flow.TerminalSettled() && !o.session.observationSourceRetired(currentRouteAuthorityOwner.Load())
}

// RetryUnconfirmedTerminal runs only after the controller offered the real
// receipt to Core. A permanently rejected Close must not occupy the writer
// for the rest of the two-second retry period. It is never acknowledged.
// A transient failure keeps exactly the same slot, source and retry limit.
func (o *ScopedEnhancementTCPOutcome) RetryUnconfirmedTerminal() bool {
	if !o.TerminalObservationPending() {
		if o != nil && o.retained != nil && !o.retained.acknowledged.Load() {
			o.RetireFinishedTerminal()
		}
		return false
	}
	r := o.retained
	if r == nil || r.native != o.native.EstablishedFlow() || r.flow != o.facts.Flow || r.session != o.session ||
		r.slot < 0 || r.slot >= len(scopedTCPTerminalSlots) {
		return true
	}
	reason := r.flow.TerminalRejection()
	if reason == appservice.RuntimeTerminalUnconfirmed {
		return true
	}
	if scopedTCPTerminalSlots[r.slot].CompareAndSwap(r, nil) && !r.flow.TerminalSettled() {
		observedRoutes.recordTerminalRejection(reason)
	}
	return false
}

// Diagnostic opt-in only: no Current/claim or deadline validation is performed.
// With the observer off the controller does not sample extra diagnostic clocks.
func (o *ScopedEnhancementTCPOutcome) TargetIngestDiagnosticEnabled() bool {
	return o != nil && o.native != nil && o.facts.Kind == "transport_closed" && o.facts.Flow != nil &&
		o.native.EstablishedFlow() != nil && tunnel.RouteScopedObservationDiagnosticsEnabled()
}

// Copies the first original Controller/Core return, not every retry. The
// aggregate nil error is deliberately NOT a per-row ACK: only the exact
// process-local Flow.TerminalSettled scalar supplies StageAccepted below.
func (o *ScopedEnhancementTCPOutcome) ObserveTargetIngestFirstReturn(startedUnixNS, finishedUnixNS int64, err error) {
	if !o.TargetIngestDiagnosticEnabled() || startedUnixNS <= 0 || finishedUnixNS < startedUnixNS {
		return
	}
	code := ""
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		code = "context_cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		code = "context_deadline"
	case errors.Is(err, appservice.ErrRuntimeEnhancementTargetLearning):
		code = "core_learning_unavailable"
	default:
		code = "other"
	}
	flow := o.native.EstablishedFlow()
	closed := flow.ClosedAtUnixMS()
	settled := o.facts.Flow.TerminalSettled()
	flow.PublishObservationDiagnosticOnce(tunnel.ObservationMobileTerminalIngestFirstReturn, tunnel.RouteScopedObservationState{
		StartedUnixNS: startedUnixNS, FinishedUnixNS: finishedUnixNS, ErrorCode: code,
		ConnectionClosedKnown: true, ConnectionClosed: closed > 0,
		TerminalPendingKnown: true, TerminalPending: !settled && flow.ClosedObservationWithin(ScopedEnhancementClosedTerminalRetention) &&
			finishedUnixNS/1_000_000 < closed+ScopedEnhancementClosedTerminalRetention.Milliseconds(),
		StageAcceptedKnown: true, StageAccepted: settled})
}

func (o *ScopedEnhancementTCPOutcome) Facts() appservice.RuntimeEnhancementTargetOutcome {
	if o == nil {
		return appservice.RuntimeEnhancementTargetOutcome{}
	}
	copy := o.facts
	copy.Query.Candidates = append([]routing.ScopedNativeRankCandidate{}, o.facts.Query.Candidates...)
	copy.AdapterChain = append([]string(nil), o.facts.AdapterChain...)
	copy.Windows = append([]appservice.RuntimeEnhancementTransferWindow(nil), o.facts.Windows...)
	if o.facts.Selection != nil {
		selection := *o.facts.Selection
		copy.Selection = &selection
	}
	return copy
}

// ObserveTerminalDeferral tracks exact closed carriers in a contended batch.
// The same retained carrier can be retried several times before settlement.
func (o *ScopedEnhancementTCPOutcome) ObserveTerminalDeferral() {
	if o == nil || o.facts.Kind != "transport_closed" || o.facts.Flow == nil || o.native == nil {
		return
	}
	if r := o.retained; r != nil && r.native == o.native.EstablishedFlow() && r.flow == o.facts.Flow && r.session == o.session &&
		!r.flow.TerminalSettled() && r.deferred.CompareAndSwap(false, true) {
		observedRoutes.terminalDeferred.Add(1)
	}
}

// Successful terminal persistence is a distinct scalar acknowledgement. A
// stale Current(), expired lease or dropped callback is never a commit ACK.
func (o *ScopedEnhancementTCPOutcome) AcknowledgeSettledTargetOutcome() {
	if o == nil || o.session == nil || o.native == nil || o.native.EstablishedFlow() == nil || o.facts.Kind != "transport_closed" ||
		o.facts.Flow == nil || !o.facts.Flow.TerminalSettled() {
		return
	}
	// The same raw terminal can be retried or its slot reclaimed after Core
	// publishes settlement. Count it once and release only the original slot.
	if r := o.retained; r != nil && r.native == o.native.EstablishedFlow() && r.flow == o.facts.Flow && r.session == o.session &&
		r.acknowledged.CompareAndSwap(false, true) {
		observedRoutes.terminalSettled.Add(1)
		if r.deferred.Load() {
			observedRoutes.terminalRecovered.Add(1)
		}
		observedRoutes.recordQuiet(o.TargetTCPSelectionTicket(), o.facts)
		releaseScopedTCPTerminalSlot(r)
		backgroundChecks.schedule(o)
	}
	// Core's published terminal ACK is already proven above. Resource-map
	// reclamation is independent: it cannot erase this true confirmation.
	// No validation, claim or authority is added; repeat ACK stays once-only.
	o.native.EstablishedFlow().PublishObservationDiagnosticOnce(tunnel.ObservationMobileTerminalSettled, tunnel.RouteScopedObservationState{
		ConnectionClosedKnown: true, ConnectionClosed: o.native.EstablishedFlow().ClosedAtUnixMS() > 0,
		ObservationAdmittedKnown: true, ObservationAdmitted: true, StageAcceptedKnown: true, StageAccepted: true})
}

// The actual socket invokes this optional permit observer. Claim and every
// live check occur outside queue locking. Contention/full queues drop bounded
// telemetry rather than blocking data plane or granting synthetic authority.
func (s *ScopedEnhancementExecution) ObserveRouteScopedTCPOutcome(native *tunnel.RouteScopedTCPOutcome) {
	if s == nil || native == nil || !native.Current() || !s.Current() {
		return
	}
	f := native.Facts()
	if f.Permit != s.facts || f.Resolution.Network != "tcp" {
		return
	}
	lane, ok := s.networks[f.Resolution.Network]
	if !ok {
		return
	}
	infos := make([]ScopedEnhancementCandidate, 0, len(lane.branches))
	found := false
	for _, branch := range lane.branches {
		infos = append(infos, branch.info)
		if branch.info.Identity == f.CandidateIdentity {
			found = true
		}
	}
	if len(f.Candidates) != 0 {
		infos, found = scopedEnhancementActualCandidateInfos(f.Candidates, f.CandidateIdentity)
	}
	if !found {
		return
	}
	query, ok := scopedEnhancementTargetQuery(f.Resolution, infos, s.dns.source.DNSContextID, f.ObservedAtUnixMS)
	if !ok || query.BindingOrdinal != f.BindingOrdinal {
		return
	}
	var delivery *tunnel.RouteScopedTCPDeliveryClaim
	if f.Kind == "adapter_error" && native.EstablishedFlow() == nil && native.TrialPermit() == nil {
		delivery = native.PrepareDeliveryClaim() // Original second Native Current.
		if delivery == nil {
			return
		}
	} else if !native.Claim() {
		return
	}
	o := &ScopedEnhancementTCPOutcome{session: s, native: native, facts: appservice.RuntimeEnhancementTargetOutcome{
		Query: query, CandidateIdentity: f.CandidateIdentity, AttemptID: f.AttemptID, Kind: f.Kind, ErrorKind: f.ErrorKind,
		StartedAtUnixMS: f.StartedAtUnixMS, ObservedAtUnixMS: f.ObservedAtUnixMS, ElapsedMS: f.ElapsedMS,
		UploadBytes: f.UploadBytes, DownloadBytes: f.DownloadBytes, CloseFailed: f.CloseFailed, ClosedBulkProgress: f.ClosedBulkProgress, ClosedDownloadActivity: f.ClosedDownloadActivity,
		ClosedPromptDelivery: f.ClosedPromptDelivery, TLSReplyExcluded: f.TLSReplyExcluded, AdapterChain: append([]string(nil), f.AdapterChain...),
		OriginAddress: f.OriginAddress, RequestedAddress: f.RequestedAddress, DestinationIsFakeIP: f.DestinationIsFakeIP}}
	if chain, ok := native.ObservationCustody().(*scopedEnhancementNativeChainCustody); ok && chain.session == s {
		o.facts.NativeChain = chain
	}
	if trial, ok := native.TrialPermit().(*scopedEnhancementTransferTrialAdmission); ok {
		o.facts.Trial = trial.trial
	}
	o.facts.Selection = scopedEnhancementSelectionFacts(f.Selection)
	enqueueScopedEnhancementTCPOutcome(o, delivery)
}

func enqueueScopedEnhancementTCPOutcome(o *ScopedEnhancementTCPOutcome, delivery *tunnel.RouteScopedTCPDeliveryClaim) {
	stage := tunnel.ObservationMobileOutcomeEnqueued
	accepted := false
	defer func() {
		if o != nil && o.native != nil {
			o.native.EstablishedFlow().PublishObservationDiagnostic(stage, tunnel.RouteScopedObservationState{StageAcceptedKnown: true, StageAccepted: accepted})
		}
	}()
	if !o.Current() {
		stage = tunnel.ObservationMobileOutcomeGuardDeclined
		scopedTCPOutcomeQueue.dropped.Add(1)
		return
	}
	if !scopedTCPOutcomeQueue.mu.TryLock() {
		stage = tunnel.ObservationMobileOutcomeQueueBusy
		scopedTCPOutcomeQueue.dropped.Add(1)
		return
	}
	if scopedEnhancementOutcomeQueueLengthLocked() >= MaxScopedEnhancementTCPOutcomeQueue {
		stage = tunnel.ObservationMobileOutcomeQueueFull
		scopedTCPOutcomeQueue.mu.Unlock()
		scopedTCPOutcomeQueue.dropped.Add(1)
		return
	}
	if delivery != nil {
		if o.facts.Kind != "adapter_error" || o.facts.Flow != nil || o.facts.Trial != nil {
			scopedTCPOutcomeQueue.mu.Unlock()
			return
		}
		// Grow only bounded storage before the irreversible CAS. No allocation,
		// callback, IO, Current or clock lies between a won claim and slot write.
		n := len(scopedTCPOutcomeQueue.rows)
		if n == cap(scopedTCPOutcomeQueue.rows) {
			capacity := min(MaxScopedEnhancementTCPOutcomeQueue, max(8, max(n+1, cap(scopedTCPOutcomeQueue.rows)*2)))
			rows := make([]*ScopedEnhancementTCPOutcome, n, capacity)
			copy(rows, scopedTCPOutcomeQueue.rows)
			scopedTCPOutcomeQueue.rows = rows
		}
		if !delivery.ClaimQueuedFor(o.native) {
			scopedTCPOutcomeQueue.mu.Unlock()
			return // Replay/claim loser is not another dropped occurrence.
		}
		scopedTCPOutcomeQueue.rows = scopedTCPOutcomeQueue.rows[:n+1]
		scopedTCPOutcomeQueue.rows[n] = o
	} else {
		scopedTCPOutcomeQueue.rows = append(scopedTCPOutcomeQueue.rows, o)
	}
	scopedTCPOutcomeQueue.mu.Unlock()
	accepted = true
	select {
	case scopedTCPOutcomeQueue.wake <- struct{}{}:
	default:
	}
}

type scopedEnhancementFlowAdmission struct {
	session *ScopedEnhancementExecution
	native  *tunnel.RouteScopedTCPFlow
	facts   appservice.RuntimeEnhancementTargetOutcome
}

type scopedEnhancementEstablishedFlow struct {
	// At most one early response per existing reserved slot. Close can
	// supersede it with the original contiguous windows. No socket waits
	// for space in the ordinary sample queue.
	firstReply   atomic.Pointer[tunnel.RouteScopedTCPOutcome]
	acknowledged atomic.Bool
	deferred     atomic.Bool // Diagnostic only. Does not affect claims or retention.
	flow         *appservice.RuntimeEnhancementTargetFlow
	facts        appservice.RuntimeEnhancementTargetOutcome
	session      *ScopedEnhancementExecution
	native       *tunnel.RouteScopedTCPFlow
	slot         int
}

func releaseScopedTCPTerminalSlot(r *scopedEnhancementEstablishedFlow) {
	if r != nil && r.slot >= 0 && r.slot < len(scopedTCPTerminalSlots) {
		scopedTCPTerminalSlots[r.slot].CompareAndSwap(r, nil)
	}
}

// RetireFinishedTerminal lets the consumer release its original slot even
// when the final check ran out of time and no further traffic wakes a drain.
// Only a closed, exact native receipt can retire a slot. This never grants
// an ACK, moves the Close deadline or requests another observation.
func (o *ScopedEnhancementTCPOutcome) RetireFinishedTerminal() bool {
	if o == nil || o.facts.Kind != "transport_closed" || o.native == nil {
		return false
	}
	r := o.retained
	if r == nil || r.native == nil || r.native != o.native.EstablishedFlow() || r.native.TerminalOutcome() != o.native ||
		r.flow == nil || r.flow != o.facts.Flow || r.session != o.session || r.slot < 0 || r.slot >= len(scopedTCPTerminalSlots) {
		return false
	}
	closed := r.native.ClosedAtUnixMS()
	return closed > 0 && r.retireTerminal(closed)
}

// A physical handoff can withdraw DNS custody without replacing the TUN
// or owner. The old capture is never reactivated. Missing information, a
// busy source lock or an ordinary planning refresh proves no such thing.
// Sample owner only after acquiring the row or holding its queue lock.
func (s *ScopedEnhancementExecution) observationSourceRetired(owner *routeAuthorityOwner) bool {
	return s != nil && (s.owner != nil && s.owner != owner || s.dns != nil && s.dns.revoked.Load())
}

// Drain and consumer retirement share the same owner, timing and counting
// rules. Only the CAS winner can account for an unconfirmed observation.
func (retained *scopedEnhancementEstablishedFlow) retireTerminal(closed int64) bool {
	// Read the owner after the retained slot. An earlier snapshot could
	// mistake a concurrently published successor's slot for a retired one.
	owner := currentRouteAuthorityOwner.Load()
	// Stop/replacement or handoff withdrew this exact source. Release
	// only an already closed slot; never close an active old stream or
	// turn source withdrawal into a durable terminal acknowledgement.
	if retained.session.observationSourceRetired(owner) {
		if closed > 0 {
			scopedTCPTerminalSlots[retained.slot].CompareAndSwap(retained, nil)
		} else if retained.firstReply.Load() != nil {
			// The old socket may stay open. Its undeliverable reply must
			// not occupy the next owner's drain budget or keep waking it.
			retained.firstReply.Store(nil)
		}
		return true
	}
	settled := retained.flow.TerminalSettled()
	if settled || closed > 0 && (retained.flow.ClosedOutsideLearningWindow(closed) ||
		!retained.native.ClosedObservationWithin(ScopedEnhancementClosedTerminalRetention)) {
		if scopedTCPTerminalSlots[retained.slot].CompareAndSwap(retained, nil) && !settled && !retained.flow.TerminalSettled() {
			// Count at the one successful expired-slot removal. Owner
			// retirement above is separate from this close deadline.
			recordUnsettledScopedClose(retained)
		}
		stage := tunnel.ObservationMobileTerminalExpired
		if settled {
			stage = tunnel.ObservationMobileTerminalSettled
		}
		retained.native.PublishObservationDiagnosticOnce(stage, tunnel.RouteScopedObservationState{
			ConnectionClosedKnown: true, ConnectionClosed: closed > 0, ObservationAdmittedKnown: true, ObservationAdmitted: true})
		return true
	}
	return false
}

// Progress needs the exact original handle only for a sampled window.
// The bounded terminal array is the sole registry. No second session map
// or lock can drop a concurrent admission, and no packet lookup is added.
func scopedTCPFlowFor(s *ScopedEnhancementExecution, f *tunnel.RouteScopedTCPFlow) *scopedEnhancementEstablishedFlow {
	for i := range scopedTCPTerminalSlots {
		r := scopedTCPTerminalSlots[i].Load()
		if r != nil && r.native == f && r.session == s && r.flow != nil {
			return r
		}
	}
	return nil
}

// Only a successful slot removal may count an unconfirmed close. Separate
// long-lived connections outside the original observation horizon from
// eligible records that could not be delivered within the retry budget.
func recordUnsettledScopedClose(r *scopedEnhancementEstablishedFlow) {
	if r.flow.ClosedOutsideLearningWindow(r.native.ClosedAtUnixMS()) {
		observedRoutes.terminalOutsideWindow.Add(1)
	} else {
		observedRoutes.terminalExpired.Add(1)
	}
}

// Reserve before Core admission. Empty reservations cannot be drained.
// A successful exchange publishes a fully initialized immutable carrier.
func reserveScopedTCPFlow(s *ScopedEnhancementExecution, f *tunnel.RouteScopedTCPFlow) *scopedEnhancementEstablishedFlow {
	r := &scopedEnhancementEstablishedFlow{native: f, session: s}
	for i := range scopedTCPTerminalSlots {
		slot := &scopedTCPTerminalSlots[i]
		prior := slot.Load()
		if prior != nil && (prior.flow == nil || !prior.flow.TerminalSettled() &&
			(prior.native.ClosedAtUnixMS() <= 0 || prior.native.ClosedObservationWithin(ScopedEnhancementClosedTerminalRetention))) {
			continue
		}
		r.slot = i
		if slot.CompareAndSwap(prior, r) {
			if prior != nil && !prior.flow.TerminalSettled() {
				recordUnsettledScopedClose(prior)
			}
			return r
		}
	}
	return nil
}

func (w *scopedEnhancementFlowAdmission) NativeCurrent() bool {
	return w != nil && w.session != nil && w.native != nil && w.native.NativeCurrent() && w.session.observationNativeCurrent() &&
		w.native.Facts().Permit == w.session.facts
}

func (w *scopedEnhancementFlowAdmission) NativeCurrentWithContextFor(ctx context.Context, original interface{ NativeCurrent() bool }) bool {
	if ctx == nil || ctx.Err() != nil || original == nil {
		return false
	}
	if _, bounded := ctx.Deadline(); !bounded || original != w {
		return original.NativeCurrent()
	}
	return w != nil && w.session != nil && w.native != nil && w.native.NativeCurrent() &&
		w.session.observationNativeCurrentWithContext(ctx) && w.native.Facts().Permit == w.session.facts && ctx.Err() == nil
}

// This is a denial-only observation of the originally qualified automatic
// groups. The closure retains their bounded branches, never the flow/socket.
func (w *scopedEnhancementFlowAdmission) AutomaticGroupCurrent() func(context.Context) bool {
	q := w.facts.Query
	lane := w.session.networks[string(q.Target.Identity.Protocol)]
	branches := lane.branches
	if q.CandidateWindow != 0 {
		if int(q.CandidateWindow) > len(lane.windows) {
			return nil
		}
		branches = lane.windows[q.CandidateWindow-1]
	}
	digest := q.AutomaticGroupSHA256
	return func(ctx context.Context) bool {
		return ctx != nil && ctx.Err() == nil && digest != "" && scopedWindowAutomaticGroupDigest(ctx, branches) == digest
	}
}

func (w *scopedEnhancementFlowAdmission) Lease() *appservice.RuntimeEnhancementExecutionLease {
	if w == nil || w.session == nil {
		return nil
	}
	return w.session.lease
}
func (w *scopedEnhancementFlowAdmission) Facts() appservice.RuntimeEnhancementTargetOutcome {
	if w == nil {
		return appservice.RuntimeEnhancementTargetOutcome{}
	}
	f := w.facts
	f.Query.Candidates = append([]routing.ScopedNativeRankCandidate(nil), f.Query.Candidates...)
	f.AdapterChain = append([]string(nil), f.AdapterChain...)
	if w.facts.Selection != nil {
		selection := *w.facts.Selection
		f.Selection = &selection
	}
	return f
}

func (s *ScopedEnhancementExecution) observationNativeCurrent() bool {
	current, _ := s.observationNativeCurrentOnce(context.Background())
	return current
}

// Pure native custody only: never re-enter a Core lease while Core holds its
// own lock. Only the two known native lock-busy returns may await this caller.
func (s *ScopedEnhancementExecution) observationNativeCurrentWithContext(ctx context.Context) bool {
	for attempt := 0; ; attempt++ {
		current, busy := s.observationNativeCurrentOnce(ctx)
		if !busy || ctx == nil {
			return current
		}
		if _, bounded := ctx.Deadline(); !bounded {
			return current
		}
		if yieldForNativeSource(ctx, attempt) != nil {
			return false
		}
	}
}

func (s *ScopedEnhancementExecution) observationNativeCurrentOnce(ctx context.Context) (bool, bool) {
	if ctx == nil || ctx.Err() != nil || s == nil || s.owner == nil || s.dns == nil || s.dns.revoked.Load() || !ruleauthority.IsCurrent(s.facts.Source) {
		return false, false
	}
	if !operations.TryRLock() {
		return false, true
	}
	owner, dns := currentRouteAuthorityOwner.Load(), dnsCapture
	valid := owner == s.owner && dns == s.dns && dns != nil && !dns.revoked.Load() && owner.RuntimeToken == dnsRuntimeToken &&
		owner.ArtifactSHA256 == dnsLoadedArtifactSHA256 && owner.OwnerEpoch == s.facts.OwnerEpoch && owner.ArtifactSHA256 == s.facts.ArtifactSHA256 &&
		dns.source.NetworkContextID == s.dnsNetworkContextID && dns.source.DNSContextID == s.dnsContextID &&
		dns.source.AndroidNetworkGeneration == s.context.Network.AndroidNetworkGeneration && dns.source.NetworkGeneration == s.context.Network.Generation && dns.source.DNSEpoch == s.context.Network.DNSEpoch
	if valid && !state.mu.TryRLock() {
		operations.RUnlock()
		return false, true
	}
	if valid {
		valid = state.initialized && state.configLoaded && state.tun == owner.tun
		state.mu.RUnlock()
	}
	operations.RUnlock()
	return valid && ctx.Err() == nil, false
}

func (s *ScopedEnhancementExecution) AdmitRouteScopedTCPFlow(native *tunnel.RouteScopedTCPFlow) bool {
	stage := tunnel.ObservationMobileFlowSessionDeclined
	admitted := false
	defer func() {
		native.PublishAdmissionDiagnostic(stage, tunnel.RouteScopedObservationState{ObservationAdmittedKnown: true, ObservationAdmitted: admitted,
			StageAcceptedKnown: true, StageAccepted: admitted})
	}()
	if s == nil || native == nil || !s.Current() {
		return false
	}
	if !native.NativeCurrent() {
		stage = tunnel.ObservationMobileFlowNativeDeclined
		return false
	}
	handle := s.context.Health
	if handle == nil {
		handle, _ = s.context.health.(*ScopedEnhancementLearnerHealthHandle)
	}
	if handle == nil || handle.learner == nil {
		stage = tunnel.ObservationMobileFlowHealthMissing
		return false
	}
	f := native.Facts()
	if f.Permit != s.facts {
		stage = tunnel.ObservationMobileFlowPermitDeclined
		return false
	}
	lane, ok := s.networks[f.Resolution.Network]
	if !ok {
		stage = tunnel.ObservationMobileFlowLaneMissing
		return false
	}
	infos := make([]ScopedEnhancementCandidate, 0, len(lane.branches))
	found := false
	for _, branch := range lane.branches {
		infos = append(infos, branch.info)
		found = found || branch.info.Identity == f.CandidateIdentity
	}
	if len(f.Candidates) != 0 {
		infos, found = scopedEnhancementActualCandidateInfos(f.Candidates, f.CandidateIdentity)
	}
	query, ok := scopedEnhancementTargetQuery(f.Resolution, infos, s.dns.source.DNSContextID, f.ObservedAtUnixMS)
	if !found || !ok || query.BindingOrdinal != f.BindingOrdinal {
		stage = tunnel.ObservationMobileFlowQueryDeclined
		return false
	}
	facts := appservice.RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: f.CandidateIdentity, AttemptID: f.AttemptID, Kind: f.Kind,
		StartedAtUnixMS: f.StartedAtUnixMS, ObservedAtUnixMS: f.ObservedAtUnixMS, StartedUnixNS: f.StartedUnixNS, ObservedUnixNS: f.ObservedUnixNS,
		ElapsedMS: f.ElapsedMS, AdapterChain: append([]string(nil), f.AdapterChain...), OriginAddress: f.OriginAddress, RequestedAddress: f.RequestedAddress, DestinationIsFakeIP: f.DestinationIsFakeIP}
	if chain, ok := native.ObservationCustody().(*scopedEnhancementNativeChainCustody); ok && chain.session == s {
		facts.NativeChain = chain
	}
	if trial, ok := native.TrialPermit().(*scopedEnhancementTransferTrialAdmission); ok {
		facts.Trial = trial.trial
	}
	facts.Selection = scopedEnhancementSelectionFacts(f.Selection)
	reservation := reserveScopedTCPFlow(s, native)
	if reservation == nil {
		native.NoteObservationSlotFull()
		observedRoutes.flowSlotMisses.Add(1)
		stage = tunnel.ObservationMobileFlowSlotFull
		return false
	}
	defer releaseScopedTCPTerminalSlot(reservation)
	flow, err := handle.learner.AdmitEstablishedFlow(&scopedEnhancementFlowAdmission{session: s, native: native, facts: facts})
	if err != nil || flow == nil {
		stage = tunnel.ObservationMobileFlowCoreDeclined
		return false
	}
	retained := &scopedEnhancementEstablishedFlow{flow: flow, facts: facts, session: s, native: native, slot: reservation.slot}
	if !scopedTCPTerminalSlots[reservation.slot].CompareAndSwap(reservation, retained) {
		stage = tunnel.ObservationMobileFlowSlotFull
		return false
	}
	stage, admitted = tunnel.ObservationMobileCoreFlowAdmitted, true
	if facts.Selection != nil {
		s.adoptSelection(native, flow)
	}
	return true
}

func (s *ScopedEnhancementExecution) RetainRouteScopedTCPPrebusinessOutcomes() bool {
	if s == nil {
		return false
	}
	handle := s.context.Health
	if handle == nil {
		handle, _ = s.context.health.(*ScopedEnhancementLearnerHealthHandle)
	}
	return handle != nil && handle.learner != nil
}

func (s *ScopedEnhancementExecution) RetryRouteScopedTCPFlowObservation() bool {
	return s.RetainRouteScopedTCPPrebusinessOutcomes()
}

func (s *ScopedEnhancementExecution) ObserveRouteScopedTCPFlowOutcome(native *tunnel.RouteScopedTCPOutcome) {
	if s == nil || native == nil || native.EstablishedFlow() == nil {
		return
	}
	flow := native.EstablishedFlow()
	if flow.TerminalOutcome() != native {
		retained := scopedTCPFlowFor(s, flow)
		if retained == nil {
			return
		}
		if !native.FirstComparisonProgress() {
			if retained.flow.Current() && native.Claim() {
				enqueueScopedEnhancementTCPOutcome(scopedEnhancementFlowOutcome(s, native, retained), nil)
			}
			return
		}
		// The native claim validates this exact producer. As on Close, leave
		// the potentially contended Core source read to the existing consumer.
		if !native.Claim() || !retained.firstReply.CompareAndSwap(nil, native) {
			return
		}
	}
	select {
	case scopedTCPOutcomeQueue.wake <- struct{}{}:
	default:
	}
}

func scopedEnhancementFlowOutcome(s *ScopedEnhancementExecution, native *tunnel.RouteScopedTCPOutcome, retained *scopedEnhancementEstablishedFlow) *ScopedEnhancementTCPOutcome {
	f := native.Facts()
	// Retain the exact query from opened admission. Never re-resolve a target
	// or consult a renewed/expired catalog while reporting an old stream.
	query := retained.facts.Query
	facts := appservice.RuntimeEnhancementTargetOutcome{Query: query, CandidateIdentity: f.CandidateIdentity, AttemptID: f.AttemptID, Kind: f.Kind,
		StartedAtUnixMS: f.StartedAtUnixMS, ObservedAtUnixMS: f.ObservedAtUnixMS, StartedUnixNS: f.StartedUnixNS, ObservedUnixNS: f.ObservedUnixNS, ElapsedMS: f.ElapsedMS,
		UploadBytes: f.UploadBytes, DownloadBytes: f.DownloadBytes, CloseFailed: f.CloseFailed, ClosedBulkProgress: f.ClosedBulkProgress, ClosedDownloadActivity: f.ClosedDownloadActivity,
		ClosedPromptDelivery: f.ClosedPromptDelivery, TLSReplyExcluded: f.TLSReplyExcluded, AdapterChain: append([]string(nil), f.AdapterChain...),
		OriginAddress: f.OriginAddress, RequestedAddress: f.RequestedAddress, DestinationIsFakeIP: f.DestinationIsFakeIP, Flow: retained.flow}
	facts.NativeChain = retained.facts.NativeChain
	for _, window := range f.Windows {
		facts.Windows = append(facts.Windows, appservice.RuntimeEnhancementTransferWindow{Sequence: window.Sequence,
			StartedUnixNS: window.StartedUnixNS, ObservedUnixNS: window.ObservedUnixNS, ElapsedNS: window.ElapsedNS, UploadStartBytes: window.UploadStartBytes,
			UploadEndBytes: window.UploadEndBytes, DownloadStartBytes: window.DownloadStartBytes, DownloadEndBytes: window.DownloadEndBytes, Terminal: window.Terminal})
	}
	if trial, ok := native.TrialPermit().(*scopedEnhancementTransferTrialAdmission); ok {
		facts.Trial = trial.trial
	}
	facts.Selection = scopedEnhancementSelectionFacts(f.Selection)
	return &ScopedEnhancementTCPOutcome{session: s, native: native, facts: facts, retained: retained}
}

func scopedEnhancementSelectionFacts(f tunnel.RouteScopedTCPSelectionFacts) *appservice.RuntimeEnhancementTargetSelectionFacts {
	if f.RankBasis == "" {
		return nil
	}
	selected := f.RankSelectedCandidateIdentity
	if f.ActualAttemptLane == "tls_hello_race" || f.ActualAttemptLane == "tcp_connect_race" {
		selected = f.SelectedCandidateIdentity
	}
	return &appservice.RuntimeEnhancementTargetSelectionFacts{RankBasis: f.RankBasis, ActualAttemptLane: f.ActualAttemptLane,
		SelectedCandidateIdentity: selected, ComparisonIdentitySHA256: f.ComparisonIdentitySHA256, TrialIdentitySHA256: f.TrialIdentitySHA256}
}

// Wake is notification only; no caller can supply an outcome or authorize a
// drain result. The trusted controller owns one asynchronous control worker.
func ScopedEnhancementTCPOutcomeWake() <-chan struct{} { return scopedTCPOutcomeQueue.wake }

func DrainScopedEnhancementTCPOutcomes(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
	if limit <= 0 {
		return nil
	}
	limit = min(limit, MaxScopedEnhancementTCPOutcomeDrain)
	// Raw terminal custody survives producer contention and queue saturation.
	// Reserve drain capacity before ordinary samples so a slow consumer cannot
	// starve Close behind four full batches. Existing ordinary facts included
	// in this batch stay before terminal; missing older windows are never filled
	// and remain fail-closed under Core's original sequence/gap qualification.
	priority := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, 0, limit)
	var replies [MaxScopedEnhancementTCPOutcomeDrain]*scopedEnhancementEstablishedFlow
	nr := 0
	remaining := 0
	start := int(scopedTCPDrainStart.Load())
	var resume int
	for offset := range scopedTCPTerminalSlots {
		i := (start + offset) % len(scopedTCPTerminalSlots)
		retained := scopedTCPTerminalSlots[i].Load()
		if retained == nil || retained.flow == nil {
			continue
		}
		closed := retained.native.ClosedAtUnixMS()
		if retained.retireTerminal(closed) {
			continue
		}
		if len(priority) >= limit {
			remaining++
			break
		}
		terminal := retained.native.TerminalOutcome()
		if terminal == nil && closed == 0 && retained.firstReply.Load() != nil {
			if nr < limit {
				replies[nr] = retained
				nr++
			} else {
				remaining++
			}
		}
		if terminal != nil {
			claimed := terminal.ClaimTerminalObservation()
			stage := tunnel.ObservationMobileTerminalClaimDeclined
			if claimed {
				observedRoutes.terminalClaimed.Add(1)
				stage = tunnel.ObservationMobileTerminalClaimed
				priority = append(priority, scopedEnhancementFlowOutcome(retained.session, terminal, retained))
				resume = i + 1
			}
			retained.native.PublishObservationDiagnosticOnce(stage, tunnel.RouteScopedObservationState{
				ConnectionClosedKnown: true, ConnectionClosed: closed > 0, ObservationAdmittedKnown: true, ObservationAdmitted: true,
				TerminalCapturedKnown: true, TerminalCaptured: true, TerminalClaimedKnown: true, TerminalClaimed: claimed,
				StageAcceptedKnown: true, StageAccepted: claimed})
		}
	}
	// Prioritize terminal custody. Only still-open original slots can use
	// the remaining budget; a concurrent scan, Close, or owner change cannot
	// turn this hint into a second receipt. Core validates before ingestion.
	terminalCount := len(priority)
	for _, r := range replies[:nr] {
		if len(priority) == limit {
			remaining++
			break
		}
		if scopedTCPTerminalSlots[r.slot].Load() != r || r.session == nil || r.session.owner == nil || r.session.observationSourceRetired(currentRouteAuthorityOwner.Load()) {
			continue
		}
		if pending := r.firstReply.Swap(nil); pending != nil && r.native.ClosedAtUnixMS() == 0 {
			priority = append(priority, scopedEnhancementFlowOutcome(r.session, pending, r))
			resume = r.slot + 1
		}
	}
	// A concurrent drain may have moved ahead. The cursor never authorizes
	// delivery: every row still requires the original atomic claim.
	if remaining != 0 && len(priority) == limit {
		scopedTCPDrainStart.CompareAndSwap(uint32(start), uint32(resume%len(scopedTCPTerminalSlots)))
	} else if start != 0 && remaining == 0 {
		scopedTCPDrainStart.CompareAndSwap(uint32(start), 0)
	}
	scopedTCPOutcomeQueue.mu.Lock()
	// Producers cannot append a successor's row between this owner sample
	// and the bounded filtering pass while the queue mutex is held.
	owner := currentRouteAuthorityOwner.Load()
	// Ordinary facts from a verified retired owner cannot be handed to the
	// successor's learner. Missing/inert test carriers do not prove owner
	// loss; their existing Core authentication guards still reject them.
	// Early evidence precedes later ordinary windows. A first reply can
	// arrive between the slot scan and this queue read: leave any later
	// progress on that flow for the next drain rather than inventing a gap.
	rows := scopedTCPOutcomeQueue.rows
	result := make([]appservice.RuntimeEnhancementTargetOutcomeWitness, 0, min(limit, len(rows)+len(priority)))
	result = append(result, priority[terminalCount:]...)
	keep := rows[:0]
	for _, row := range rows {
		if row != nil && row.session.observationSourceRetired(owner) {
			continue
		}
		if len(result)+terminalCount >= limit || row != nil && row.facts.Kind == "transport_progress" &&
			row.retained != nil && row.retained.firstReply.Load() != nil && row.retained.native.ClosedAtUnixMS() == 0 {
			keep = append(keep, row)
			continue
		}
		result = append(result, row)
	}
	clear(rows[len(keep):])
	scopedTCPOutcomeQueue.rows = keep
	remaining += len(keep)
	scopedTCPOutcomeQueue.mu.Unlock()
	result = append(result, priority[:terminalCount]...)
	if remaining != 0 {
		select {
		case scopedTCPOutcomeQueue.wake <- struct{}{}:
		default:
		}
	}
	return result
}

// An opaque Go composition handle, not a mobile interface implementation.
// The private learner cannot be reconstructed from JNI/JSON or public facts.
// A concrete return type also avoids gobind emitting an incomplete proxy for
// a Go-only interface whose method arguments are native/Core private types.
type ScopedEnhancementLearnerHealthHandle struct {
	learner *appservice.RuntimeEnhancementTargetLearner
}

func (*ScopedEnhancementLearnerHealthHandle) MarshalJSON() ([]byte, error) {
	return nil, ErrScopedEnhancementUnavailable
}
func (*ScopedEnhancementLearnerHealthHandle) UnmarshalJSON([]byte) error {
	return ErrScopedEnhancementUnavailable
}

func ScopedEnhancementLearnerHealth(learner *appservice.RuntimeEnhancementTargetLearner) *ScopedEnhancementLearnerHealthHandle {
	if learner == nil {
		return nil
	}
	return &ScopedEnhancementLearnerHealthHandle{learner: learner}
}

func (h *ScopedEnhancementLearnerHealthHandle) ReadScopedEnhancementHealth(lease *appservice.RuntimeEnhancementExecutionLease, resolution tunnel.RouteResolution, candidates []ScopedEnhancementCandidate, dnsContextID string, now int64) (ScopedEnhancementHealthSnapshot, bool) {
	if h == nil || h.learner == nil {
		return ScopedEnhancementHealthSnapshot{}, false
	}
	query, ok := scopedEnhancementTargetQuery(resolution, candidates, dnsContextID, now)
	if !ok || now <= 0 || now > time.Now().UnixMilli() {
		return ScopedEnhancementHealthSnapshot{}, false
	}
	value, ok := h.learner.Read(lease, query, now)
	return ScopedEnhancementHealthSnapshot{Health: value.Health, ObservedAtUnixMS: value.ObservedAtUnixMS, ValidUntilUnixMS: value.ValidUntilUnixMS,
		TransferComparison: value.TransferComparison, TransferTrialPreference: value.TransferTrialPreference, TransferCollectionPreference: value.TransferCollectionPreference, Trial: value.Trial, ComparisonIdentitySHA256: value.ComparisonIdentitySHA256, ChainGuard: value.ChainGuard}, ok
}

// RecordedTCPStallFallback reads the same target, permit and qualified branches used by Rank.
func (s *ScopedEnhancementExecution) RecordedTCPStallFallback(resolution tunnel.RouteResolution, candidates []tunnel.RouteScopedCandidateFact, candidate, attempt string) bool {
	if !s.Current() || s.context.Health == nil || s.context.Health.learner == nil {
		return false
	}
	infos, found := scopedEnhancementActualCandidateInfos(candidates, candidate)
	now := time.Now().UnixMilli()
	query, ok := scopedEnhancementTargetQuery(resolution, infos, s.dnsContextID, now)
	return found && ok && s.context.Health.learner.RecordedTCPStallFallback(s.lease, query, candidate, attempt, now) && s.Current()
}

func scopedEnhancementActualCandidateInfos(facts []tunnel.RouteScopedCandidateFact, selected string) ([]ScopedEnhancementCandidate, bool) {
	infos := make([]ScopedEnhancementCandidate, 0, len(facts))
	found := false
	for _, f := range facts {
		infos = append(infos, ScopedEnhancementCandidate{automaticGroupVersion: f.AutomaticGroupVersion, CandidateWindow: f.CandidateWindow, Identity: f.Identity, Direction: f.Direction, Original: f.Original, SemanticSHA256: f.SemanticSHA256})
		found = found || f.Identity == selected
	}
	return infos, found
}

func scopedEnhancementTargetQuery(resolution tunnel.RouteResolution, candidates []ScopedEnhancementCandidate, dnsContextID string, now int64) (appservice.RuntimeEnhancementTargetQuery, bool) {
	if resolution.Network != "tcp" || dnsContextID == "" || len(candidates) == 0 || len(candidates) > routing.MaxRoutePlanCandidates {
		return appservice.RuntimeEnhancementTargetQuery{}, false
	}
	target, err := routeResolutionTarget(resolution, now)
	if err != nil {
		return appservice.RuntimeEnhancementTargetQuery{}, false
	}
	binding, ok := tunnel.LookupRouteAuthorityBinding(resolution)
	if !ok {
		return appservice.RuntimeEnhancementTargetQuery{}, false
	}
	query := appservice.RuntimeEnhancementTargetQuery{AutomaticGroupSHA256: scopedCandidateAutomaticGroupDigest(candidates), CandidateWindow: candidates[0].CandidateWindow, SpeedDestination: scopedSpeedPriorDestination(resolution, dnsContextID), Target: target, DNSContextID: dnsContextID,
		RuleSpace: resolution.RuleSpace, BindingOrdinal: binding.BindingOrdinal,
		RuleFingerprint: resolution.RuleFingerprint, OriginalAdapter: resolution.OriginalAdapter,
		RuleProviderSemanticSHA256: binding.RuleProviderSemanticSHA256,
		Candidates:                 make([]routing.ScopedNativeRankCandidate, 0, len(candidates))}
	for _, candidate := range candidates {
		query.Candidates = append(query.Candidates, routing.ScopedNativeRankCandidate{Identity: candidate.Identity, Direction: candidate.Direction, SemanticSHA256: candidate.SemanticSHA256})
		if candidate.Original {
			query.OriginalCandidateIdentity = candidate.Identity
		}
	}
	return query, true
}

// This bounded private observation never enters the legacy health/adoption queue.
func (s *ScopedEnhancementExecution) ObserveRouteScopedTLSHello(receipt *tunnel.RouteScopedTLSHelloReceipt) {
	if receipt.BelongsTo(s) {
		s.lastTLSHelloRace.Store(receipt)
	}
}

func (o *ScopedEnhancementTCPOutcome) TargetTLSHelloRace() (appservice.RuntimeEnhancementTLSHelloRace, *appservice.RuntimeEnhancementTargetSelectionTicket) {
	if o == nil || o.native == nil {
		return appservice.RuntimeEnhancementTLSHelloRace{}, nil
	}
	return o.helloObservation(o.native.TLSHelloReceipt(), false)
}

// A HelloRetryRequest proves that the pair raced. It cannot supply a
// completion time, health observation or winner preference.
func (o *ScopedEnhancementTCPOutcome) TargetTLSHelloRetry() (appservice.RuntimeEnhancementTLSHelloRace, *appservice.RuntimeEnhancementTargetSelectionTicket) {
	if o == nil || o.native == nil {
		return appservice.RuntimeEnhancementTLSHelloRace{}, nil
	}
	return o.helloObservation(o.native.TLSHelloParticipation(), true)
}

func (o *ScopedEnhancementTCPOutcome) helloObservation(r *tunnel.RouteScopedTLSHelloReceipt, retry bool) (appservice.RuntimeEnhancementTLSHelloRace, *appservice.RuntimeEnhancementTargetSelectionTicket) {
	if r == nil || !r.BelongsTo(o.session) || !o.Current() {
		return appservice.RuntimeEnhancementTLSHelloRace{}, nil
	}
	wait, normal := r.TLSHelloWait()
	t, ok := o.native.SelectionTicket().(*appservice.RuntimeEnhancementTargetSelectionTicket)
	if normal == retry || !ok || wait < 0 {
		return appservice.RuntimeEnhancementTLSHelloRace{}, nil
	}
	ids := r.CandidateIdentities()
	return appservice.RuntimeEnhancementTLSHelloRace{
		PrimaryCandidateIdentity: ids[0], SecondaryCandidateIdentity: ids[1],
		WinnerCandidateIdentity: r.WinnerIdentity(), WinnerAttemptID: r.AttemptID(),
		ClientHelloToServerHelloUS: uint64(wait.Microseconds()), ObservedAtUnixMS: r.CleanupAcknowledgedAt().UnixMilli(),
		UnansweredLeadMS:     r.UnansweredLead().Milliseconds(),
		PeerWaitLowerBoundMS: r.PeerWaitLowerBound().Milliseconds(),
	}, t
}
