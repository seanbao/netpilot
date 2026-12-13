package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/sing/common"
	"github.com/metacubex/sing/common/buf"
	"github.com/metacubex/sing/common/network"
)

// Facts describe only what a native scoped actor actually observed. An
// adapter-return event does not attest a completed TCP/TLS/HTTP handshake;
// byte/close events never attest application completion or useful content.
type RouteScopedTCPOutcomeFacts struct {
	Permit                        RouteScopedPermitFacts
	Resolution                    RouteResolution
	BindingOrdinal                uint32
	CandidateIdentity             string
	AttemptID                     string
	Kind, ErrorKind               string
	StartedAtUnixMS               int64
	ObservedAtUnixMS              int64
	ElapsedMS                     int64
	UploadBytes                   uint64
	DownloadBytes                 uint64
	CloseFailed                   bool
	ClosedBulkProgress            bool
	StartedUnixNS, ObservedUnixNS int64
	AdapterChain                  []string
	OriginAddress                 string `json:"-"`
	RequestedAddress              string
	DestinationIsFakeIP           bool
	Windows                       []RouteScopedTCPTransferWindow
	Selection                     RouteScopedTCPSelectionFacts
	Candidates                    []RouteScopedCandidateFact
}

// Rank intent is frozen on the existing private synchronous selection. The
// native dial loop supplies the actual lane; neither fact grants permission or
// claims an application completed successfully.
type RouteScopedTCPSelectionFacts struct {
	RankBasis, RankSelectedCandidateIdentity, SelectedCandidateIdentity string
	ActualAttemptLane, ComparisonIdentitySHA256, TrialIdentitySHA256    string
}

func (p *routeScopedProxy) selectionObservation() RouteScopedTCPSelectionFacts {
	f := p.selectionFacts
	f.SelectedCandidateIdentity = p.execution.candidateIdentity
	f.ActualAttemptLane = p.attemptLane
	if receipt := p.helloReceipt; receipt != nil {
		// Only this admitted actor gets the winning receipt, before its flow
		// is promoted. Do not attribute an overlapping winner to the primary
		// the ranker originally offered, or imply overlap on a serial win.
		if receipt.winner != f.SelectedCandidateIdentity || receipt.ticket != p.selectionTicket ||
			receipt.attemptID != fmt.Sprintf("native-scoped-tcp-v1:%d", p.attemptID.Load()) {
			return RouteScopedTCPSelectionFacts{}
		}
		switch {
		case receipt.Hedged():
			f.ActualAttemptLane = "tls_hello_race"
		case f.SelectedCandidateIdentity == f.RankSelectedCandidateIdentity:
			f.ActualAttemptLane = "rank_selected"
		default:
			f.ActualAttemptLane = "ordered_prebusiness_fallback"
		}
	}
	if f.SelectedCandidateIdentity != f.RankSelectedCandidateIdentity || f.ActualAttemptLane != "rank_selected" {
		f.ComparisonIdentitySHA256 = ""
	}
	if f.ActualAttemptLane != "trial_candidate" && f.ActualAttemptLane != "trial_restore_baseline" {
		f.TrialIdentitySHA256 = ""
	}
	return f
}

type RouteScopedTCPTransferWindow struct {
	Sequence, StartedUnixNS, ObservedUnixNS, ElapsedNS                     int64
	UploadStartBytes, UploadEndBytes, DownloadStartBytes, DownloadEndBytes int64
	Terminal                                                               bool
}

// The native actor is the only constructor. Copying exported Facts, reading
// metadata, or decoding JSON cannot fabricate actual-attempt custody. Claim
// lets a trusted queue accept an event once; it is not routing permission.
type RouteScopedTCPOutcome struct {
	shortExchangeElapsed time.Duration
	responseTimeout      time.Duration
	actor                *routeScopedProxy
	metadata             *C.Metadata
	facts                RouteScopedTCPOutcomeFacts
	claimed              atomic.Bool
	flow                 *RouteScopedTCPFlow
}

var routeScopedTCPAttemptSequence atomic.Uint64

func (*RouteScopedTCPOutcome) MarshalJSON() ([]byte, error) { return nil, errRouteNativeBindingJSON }
func (*RouteScopedTCPOutcome) UnmarshalJSON([]byte) error   { return errRouteNativeBindingJSON }

func (o *RouteScopedTCPOutcome) Facts() RouteScopedTCPOutcomeFacts {
	if o == nil {
		return RouteScopedTCPOutcomeFacts{}
	}
	facts := o.facts
	facts.AdapterChain = append([]string(nil), facts.AdapterChain...)
	facts.Windows = append([]RouteScopedTCPTransferWindow(nil), facts.Windows...)
	facts.Candidates = append([]RouteScopedCandidateFact(nil), facts.Candidates...)
	return facts
}

func (o *RouteScopedTCPOutcome) ObservationCustody() RouteScopedObservationCustody {
	if o == nil || o.actor == nil {
		return nil
	}
	return o.actor.observationCustody
}

func (f *RouteScopedTCPFlow) ObservationCustody() RouteScopedObservationCustody {
	if f == nil || f.actor == nil {
		return nil
	}
	return f.actor.observationCustody
}

func (o *RouteScopedTCPOutcome) EstablishedFlow() *RouteScopedTCPFlow {
	if o == nil {
		return nil
	}
	return o.flow
}

func (o *RouteScopedTCPOutcome) TrialPermit() RouteScopedTCPTrialPermit {
	if o == nil || o.actor == nil {
		return nil
	}
	return o.actor.trial
}

// Only a normal DIRECT socket's privately bound dialer receipt can provide
// this timing. Exported Kind/ElapsedMS fields, a proxy relay connection, or an
// established stream duration cannot construct the receipt behind this read.
func (o *RouteScopedTCPOutcome) TargetTCPConnectElapsed() (time.Duration, bool) {
	if o == nil || o.actor == nil || o.facts.Kind != "target_tcp_connected" || !o.Current() {
		return 0, false
	}
	r := o.actor.directConnect.Load()
	if r == nil || !r.BoundTo(o.actor, o.actor.attemptID.Load()) || len(o.actor.branch) == 0 ||
		o.actor.branch[len(o.actor.branch)-1].Type() != C.Direct || r.Elapsed() < 0 || r.Elapsed() > 120*time.Second ||
		o.facts.StartedAtUnixMS != r.StartedAtUnixMS() || o.facts.ObservedAtUnixMS != r.FinishedAtUnixMS() {
		return 0, false
	}
	return r.Elapsed(), true
}

// A separately measured, actually acknowledged proxy command. This cannot
// supply target TCP connect, availability or business completion facts.
func (o *RouteScopedTCPOutcome) ProxySetupElapsed() (protocol, requested string, elapsed time.Duration, started, finished int64, valid bool) {
	if o == nil || o.actor == nil || o.facts.Kind != "adapter_return" && o.facts.Kind != "transport_progress" && o.facts.Kind != "transport_closed" || !o.Current() {
		return
	}
	bound := o.actor.proxySetup.Load()
	if bound == nil {
		return
	}
	r := bound.receipt
	if !C.IsActualScopedProxySetupReceipt(r) || r == nil || !r.BoundTo(o.actor, o.actor.attemptID.Load()) || r.Elapsed() <= 0 || r.Elapsed() > 120*time.Second ||
		o.actor.attemptStartedAtUnixMS.Load() <= 0 || r.StartedAtUnixMS() < o.actor.attemptStartedAtUnixMS.Load() || r.FinishedAtUnixMS() > o.facts.ObservedAtUnixMS {
		return
	}
	return r.Protocol(), r.RequestedAddress(), r.Elapsed(), r.StartedAtUnixMS(), r.FinishedAtUnixMS(), true
}

// ResponseStartWaiting is only client-observed original-dial-to-first-positive
// downstream waiting, including consumer scheduling. It does not attest TCP,
// TLS, HTTP, useful content, response causality or application success. Only
// an original private flow's progress/close can carry this one-shot measurement.
func (o *RouteScopedTCPOutcome) ResponseStartWaiting() (elapsed time.Duration, startedUnixMS, finishedUnixMS int64, valid bool) {
	if o == nil || o.flow == nil || o.actor == nil || o.facts.Kind != "transport_progress" && o.facts.Kind != "transport_closed" || !o.Current() {
		return
	}
	f := o.flow
	r := f.responseWaiting.Load()
	if r == nil || r.flow != f || r.actor != o.actor || r.conn == nil || f.responseConn.Load() != r.conn ||
		r.conn.flow != f || r.conn.actor != o.actor || o.metadata != f.metadata || r.attempt == 0 || r.attempt != o.actor.attemptID.Load() ||
		o.facts.CandidateIdentity != f.facts.CandidateIdentity || o.facts.Permit != f.facts.Permit ||
		!o.actor.matchesMetadata(r.conn.metadata) || r.started.IsZero() || !r.started.Equal(f.dialStarted) || r.finished.Before(r.started) ||
		r.finished.UnixMilli() > o.facts.ObservedAtUnixMS || r.finished.Sub(r.started) > 120*time.Second {
		return
	}
	return r.finished.Sub(r.started), r.started.UnixMilli(), r.finished.UnixMilli(), true
}

// TargetTCPResponseTimeout can be read only from the original terminal
// receipt. The observation adds no deadlines, probes or payload retention.
func (o *RouteScopedTCPOutcome) TargetTCPResponseTimeout() (time.Duration, bool) {
	if o == nil || o.responseTimeout <= 0 || o.flow == nil || o.flow.TerminalOutcome() != o ||
		o.facts.Kind != "transport_closed" || o.facts.CloseFailed || o.facts.DownloadBytes != 0 ||
		o.facts.UploadBytes == 0 || !o.Current() {
		return 0, false
	}
	return o.responseTimeout, true
}

func (f *RouteScopedTCPFlow) TrialPermit() RouteScopedTCPTrialPermit {
	if f == nil || f.actor == nil {
		return nil
	}
	return f.actor.trial
}

func (o *RouteScopedTCPOutcome) Current() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if o != nil && o.flow != nil {
		return o.flow.NativeCurrent() && o.actor == o.flow.actor && o.facts.AttemptID == o.flow.facts.AttemptID
	}
	return o != nil && o.actor != nil && o.metadata != nil && o.actor.leafInvoked.Load() && o.actor.attemptID.Load() != 0 &&
		o.facts.AttemptID == fmt.Sprintf("native-scoped-tcp-v1:%d", o.actor.attemptID.Load()) &&
		o.facts.Permit == o.actor.execution.facts && o.facts.CandidateIdentity == o.actor.execution.candidateIdentity &&
		o.actor.current(context.Background(), o.metadata)
}

func (o *RouteScopedTCPOutcome) Claim() bool {
	return o != nil && o.Current() && o.claimed.CompareAndSwap(false, true)
}

// This opaque token reserves no queue, authority or execution right. It is
// prepared only from an original current ordinary failed-attempt receipt, so
// the consumer can take the irreversible delivery CAS after queue reservation
// without running Current, a clock or a callback under its queue mutex.
type RouteScopedTCPDeliveryClaim struct {
	outcome  *RouteScopedTCPOutcome
	actor    *routeScopedProxy
	metadata *C.Metadata
	attempt  uint64
	identity string
}

func (RouteScopedTCPDeliveryClaim) MarshalJSON() ([]byte, error) {
	return nil, errRouteNativeBindingJSON
}
func (*RouteScopedTCPDeliveryClaim) UnmarshalJSON([]byte) error { return errRouteNativeBindingJSON }

func (o *RouteScopedTCPOutcome) PrepareDeliveryClaim() *RouteScopedTCPDeliveryClaim {
	if o == nil || !o.Current() || o.flow != nil || o.facts.Kind != "adapter_error" || o.actor == nil || o.actor.trial != nil || o.claimed.Load() {
		return nil
	}
	return &RouteScopedTCPDeliveryClaim{outcome: o, actor: o.actor, metadata: o.metadata,
		attempt: o.actor.attemptID.Load(), identity: o.facts.AttemptID}
}

// A zero/literal/serialized token cannot pass. This is a delivery CAS only;
// Core still independently validates the original source, lease and evidence.
func (c *RouteScopedTCPDeliveryClaim) ClaimQueuedFor(outcome *RouteScopedTCPOutcome) bool {
	if c == nil || c.outcome == nil || c.actor == nil || c.metadata == nil || c.attempt == 0 || c.actor.execution == nil {
		return false
	}
	o := c.outcome
	return o == outcome && o.actor == c.actor && o.metadata == c.metadata && o.flow == nil && o.facts.Kind == "adapter_error" &&
		c.actor.trial == nil && c.actor.leafInvoked.Load() && c.actor.attemptID.Load() == c.attempt &&
		o.facts.AttemptID == c.identity && o.facts.Permit == c.actor.execution.facts && o.facts.CandidateIdentity == c.actor.execution.candidateIdentity &&
		o.claimed.CompareAndSwap(false, true)
}

// ClaimTerminalObservation claims only a genuine closed socket's private raw
// receipt. It performs no source/lease validation and grants no permission;
// the control consumer must independently validate Current before persistence.
func (o *RouteScopedTCPOutcome) ClaimTerminalObservation() bool {
	return o != nil && o.flow != nil && o.flow.actor != nil && o.actor == o.flow.actor && o.metadata == o.flow.metadata &&
		o.flow.terminal.Load() == o && o.facts.Kind == "transport_closed" &&
		o.facts.AttemptID == o.flow.facts.AttemptID && o.facts.Permit == o.flow.facts.Permit && o.claimed.CompareAndSwap(false, true)
}

// Optional trusted in-process consumer. The caller contains panic and the
// implementation must be bounded/nonblocking, with no Core writes or I/O.
type routeScopedTCPOutcomeObserver interface {
	ObserveRouteScopedTCPOutcome(*RouteScopedTCPOutcome)
}

// Opt-in trusted composition. Observation admission is bounded memory-only;
// ordinary enhancement can retry its exact original private flow on early
// actual I/O while the original execution source/lease remains current. No
// literal/JSON object can acquire the native flow's private actor custody.
type routeScopedTCPFlowObserver interface {
	RetainRouteScopedTCPPrebusinessOutcomes() bool
	AdmitRouteScopedTCPFlow(*RouteScopedTCPFlow) bool
	ObserveRouteScopedTCPFlowOutcome(*RouteScopedTCPOutcome)
}

// Ordinary enhancement may retry only its original observation adoption on
// actual early I/O. No socket/attempt/grant/credit or evidence time is renewed.
type routeScopedTCPFlowRetryObserver interface{ RetryRouteScopedTCPFlowObservation() bool }

// Temporary directives fence the last point before business bytes. Established
// streams keep flowing after that one admission; maintenance never replays I/O.
type routeScopedTCPFirstWriteFence interface {
	RequiresRouteScopedFirstWriteFence() bool
}

type RouteScopedTCPFlow struct {
	actor    *routeScopedProxy
	metadata *C.Metadata
	facts    RouteScopedTCPOutcomeFacts
	started  time.Time
	// started remains the original adapter-return/window clock. Never rebase
	// transfer windows or admission retry to the separate original dial clock.
	dialStarted                 time.Time
	responseConn                atomic.Pointer[routeScopedTCPConn]
	responseWaiting             atomic.Pointer[routeScopedResponseWaiting]
	retired                     atomic.Bool
	closedAtUnixMS              atomic.Int64
	closedAtMonotonic           atomic.Pointer[time.Time]
	terminal                    atomic.Pointer[RouteScopedTCPOutcome]
	admitted                    atomic.Bool
	observationDiagnosticStages atomic.Uint64
	admissionMu                 sync.Mutex
}

// The mobile admission path may run again only under its original 500ms
// observation budget. Diagnostics retain each fixed stage once, including an
// initial failure followed by actual recovery, not a row per business byte.
func (f *RouteScopedTCPFlow) PublishAdmissionDiagnostic(stage RouteScopedObservationStage, state RouteScopedObservationState) {
	f.PublishObservationDiagnosticOnce(stage, state)
}

func (f *RouteScopedTCPFlow) publishAdmissionDiagnostic(stage RouteScopedObservationStage, admitted bool) {
	f.PublishObservationDiagnosticOnce(stage, RouteScopedObservationState{ObservationAdmittedKnown: true, ObservationAdmitted: admitted,
		StageAcceptedKnown: true, StageAccepted: admitted})
}

// Terminal draining may inspect the same original slot repeatedly. Emit a
// finite stage once, without changing the original claim/expiry decisions.
func (f *RouteScopedTCPFlow) PublishObservationDiagnosticOnce(stage RouteScopedObservationStage, state RouteScopedObservationState) {
	if installedSelectionDiagnosticObserver.Load() == nil || f == nil || stage >= 64 {
		return
	}
	bit := uint64(1) << stage
	for {
		prior := f.observationDiagnosticStages.Load()
		if prior&bit != 0 {
			return
		}
		if f.observationDiagnosticStages.CompareAndSwap(prior, prior|bit) {
			f.PublishObservationDiagnostic(stage, state)
			return
		}
	}
}

// TerminalOutcome is an immutable raw observation, not an execution or health
// capability. Only the native Close/window handoff can populate this pointer.
func (f *RouteScopedTCPFlow) TerminalOutcome() *RouteScopedTCPOutcome {
	if f == nil {
		return nil
	}
	return f.terminal.Load()
}

func (f *RouteScopedTCPFlow) ClosedAtUnixMS() int64 {
	if f == nil {
		return 0
	}
	return f.closedAtUnixMS.Load()
}

// Closed observation custody only. The immutable anchor is published solely
// after this original connection's Close; no caller can rebase its retry time.
// This pure read never validates a permit/source, claims an event or grants
// execution. Monotonic expiry bounds resources even if the wall clock rolls back;
// wall-clock reversal or a forward jump beyond the same bound fails closed.
func (f *RouteScopedTCPFlow) ClosedObservationWithin(retention time.Duration) bool {
	if f == nil || retention <= 0 {
		return false
	}
	closed := f.closedAtMonotonic.Load()
	closedUnixMS := f.closedAtUnixMS.Load()
	if closed == nil || closedUnixMS <= 0 || closed.UnixMilli() != closedUnixMS {
		return false
	}
	now := time.Now()
	elapsed := now.Sub(*closed)
	wallElapsed := now.UnixNano() - closed.UnixNano()
	return elapsed >= 0 && elapsed < retention && wallElapsed >= 0 && time.Duration(wallElapsed) < retention
}

func (*RouteScopedTCPFlow) MarshalJSON() ([]byte, error) { return nil, errRouteNativeBindingJSON }
func (*RouteScopedTCPFlow) UnmarshalJSON([]byte) error   { return errRouteNativeBindingJSON }
func (f *RouteScopedTCPFlow) Facts() RouteScopedTCPOutcomeFacts {
	if f == nil {
		return RouteScopedTCPOutcomeFacts{}
	}
	facts := f.facts
	facts.AdapterChain = append([]string(nil), facts.AdapterChain...)
	facts.Candidates = append([]RouteScopedCandidateFact(nil), facts.Candidates...)
	return facts
}

// Observation only. This never makes an expired actor eligible for allocation,
// never extends DNS/target permission, and never closes an existing stream.
func (f *RouteScopedTCPFlow) NativeCurrent() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if f == nil || f.retired.Load() || f.actor == nil || f.metadata == nil || !f.actor.leafInvoked.Load() ||
		f.actor.execution == nil || f.facts.Permit != f.actor.execution.facts ||
		f.facts.AttemptID != fmt.Sprintf("native-scoped-tcp-v1:%d", f.actor.attemptID.Load()) ||
		f.facts.CandidateIdentity != f.actor.execution.candidateIdentity || !f.actor.matchesMetadata(f.metadata) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
	defer cancel()
	e := f.actor.execution
	// Observation preserves the original allocation facts after metadata
	// expiry, but changed actual group selection cannot feed old learning.
	if !e.chain.NativeCurrent() || !e.baselineChain.NativeCurrent() {
		return false
	}
	if !scopedSmallBinding(e.baseline) || !scopedSmallBinding(e.candidate) {
		f.retired.Store(true)
		return false
	}
	for _, binding := range []*RouteNativeExecutionBinding{e.baseline, e.candidate} {
		if _, err := binding.resolveEstablished(ctx); err != nil {
			if errors.Is(err, ErrRouteAuthorityChanged) || errors.Is(err, ErrRouteNativeBranchUnsupported) {
				f.retired.Store(true)
			}
			return false
		}
	}
	return ctx.Err() == nil && !f.retired.Load()
}

func newRouteScopedTCPFlow(p *routeScopedProxy, m *C.Metadata, conn C.Conn, dialStarted time.Time) *RouteScopedTCPFlow {
	observer, ok := p.execution.permit.(routeScopedTCPFlowObserver)
	if !ok || conn == nil || !p.leafInvoked.Load() {
		return nil
	}
	binding, ok := LookupRouteAuthorityBinding(p.resolution)
	if !ok {
		return nil
	}
	now := time.Now()
	requestedAddress := ""
	if m.DstIP.IsValid() {
		requestedAddress = m.DstIP.Unmap().String()
	}
	flow := &RouteScopedTCPFlow{actor: p, metadata: m.Clone(), started: now, dialStarted: dialStarted, facts: RouteScopedTCPOutcomeFacts{
		Permit: p.execution.facts, Resolution: p.resolution, BindingOrdinal: binding.BindingOrdinal,
		CandidateIdentity: p.execution.candidateIdentity, AttemptID: fmt.Sprintf("native-scoped-tcp-v1:%d", p.attemptID.Load()),
		Kind: "transport_opened", StartedAtUnixMS: dialStarted.UnixMilli(), ObservedAtUnixMS: now.UnixMilli(),
		StartedUnixNS: now.UnixNano(), ObservedUnixNS: now.UnixNano(), ElapsedMS: now.Sub(dialStarted).Milliseconds(),
		AdapterChain: append([]string(nil), conn.Chains()...), RequestedAddress: requestedAddress, DestinationIsFakeIP: m.RouteTargetIdentity().DestinationIsFakeIP}}
	if p.helloReceipt != nil {
		flow.facts.ElapsedMS = p.helloReceipt.DialDuration().Milliseconds()
	}
	if !flow.facts.DestinationIsFakeIP && requestedAddress != "" && m.Host == "" && p.resolution.literalOrigin == requestedAddress {
		flow.facts.OriginAddress = requestedAddress
	}
	flow.facts.Selection = p.selectionObservation()
	flow.facts.Candidates = append([]RouteScopedCandidateFact(nil), p.candidateFacts...)
	if p.current(context.Background(), m) && flow.NativeCurrent() && observer.AdmitRouteScopedTCPFlow(flow) {
		flow.admitted.Store(true)
		flow.publishAdmissionDiagnostic(ObservationNativeFlowAdmitted, true)
		return flow
	}
	if retry, ok := observer.(routeScopedTCPFlowRetryObserver); ok && retry.RetryRouteScopedTCPFlowObservation() {
		flow.publishAdmissionDiagnostic(ObservationNativeFlowRetryRetained, false)
		return flow
	}
	flow.publishAdmissionDiagnostic(ObservationNativeFlowRetryDeclined, false)
	return nil
}

func (f *RouteScopedTCPFlow) tryObservationAdmission() bool {
	if f == nil {
		return false
	}
	if f.admitted.Load() {
		return true
	}
	if time.Since(f.started) >= 500*time.Millisecond {
		f.publishAdmissionDiagnostic(ObservationNativeFlowAdmissionExpired, false)
		return false
	}
	if !f.admissionMu.TryLock() {
		f.publishAdmissionDiagnostic(ObservationNativeFlowAdmissionBusy, false)
		return false
	}
	defer f.admissionMu.Unlock()
	if f.admitted.Load() {
		return true
	}
	observer, ok := f.actor.execution.permit.(routeScopedTCPFlowObserver)
	if !ok {
		f.publishAdmissionDiagnostic(ObservationNativeFlowObserverMissing, false)
		return false
	}
	if !f.actor.current(context.Background(), f.metadata) {
		f.publishAdmissionDiagnostic(ObservationNativeFlowActorDeclined, false)
		return false
	}
	if !f.NativeCurrent() {
		f.publishAdmissionDiagnostic(ObservationNativeFlowNativeDeclined, false)
		return false
	}
	if !observer.AdmitRouteScopedTCPFlow(f) {
		f.publishAdmissionDiagnostic(ObservationNativeFlowObserverDeclined, false)
		return false
	}
	f.admitted.Store(true)
	f.publishAdmissionDiagnostic(ObservationNativeFlowAdmitted, true)
	return true
}

func (p *routeScopedProxy) observeTCPOutcome(m *C.Metadata, started time.Time, kind string, err error, up, down uint64, closeFailed bool) {
	defer func() { _ = recover() }()
	observer, ok := p.execution.permit.(routeScopedTCPOutcomeObserver)
	if !ok || !p.leafInvoked.Load() || !p.current(context.Background(), m) || started.IsZero() {
		return
	}
	now := time.Now()
	if now.Before(started) || now.UnixMilli() < started.UnixMilli() {
		return
	}
	binding, ok := LookupRouteAuthorityBinding(p.resolution)
	if !ok {
		return
	}
	errorKind := routeScopedTCPErrorKind(err)
	o := &RouteScopedTCPOutcome{actor: p, metadata: m.Clone(), facts: RouteScopedTCPOutcomeFacts{
		Permit: p.execution.facts, Resolution: p.resolution, BindingOrdinal: binding.BindingOrdinal,
		CandidateIdentity: p.execution.candidateIdentity, Kind: kind, ErrorKind: errorKind,
		AttemptID:       fmt.Sprintf("native-scoped-tcp-v1:%d", p.attemptID.Load()),
		StartedAtUnixMS: started.UnixMilli(), ObservedAtUnixMS: now.UnixMilli(), ElapsedMS: now.Sub(started).Milliseconds(),
		UploadBytes: up, DownloadBytes: down, CloseFailed: closeFailed}}
	if kind == "adapter_return" && p.helloReceipt != nil {
		o.facts.ElapsedMS = p.helloReceipt.DialDuration().Milliseconds()
	}
	o.facts.Selection = p.selectionObservation()
	o.facts.Candidates = append([]RouteScopedCandidateFact(nil), p.candidateFacts...)
	o.facts.AdapterChain = append([]string(nil), p.returnedChain...)
	if kind == "target_tcp_connected" {
		receipt := p.directConnect.Load()
		if receipt == nil || !receipt.BoundTo(p, p.attemptID.Load()) || receipt.FinishedAtUnixMS() <= 0 || receipt.FinishedAtUnixMS() > now.UnixMilli() {
			return
		}
		// Delayed first I/O publication cannot renew the original connect
		// observation/DNS/lease horizon or replace the measured interval.
		o.facts.StartedAtUnixMS = receipt.StartedAtUnixMS()
		o.facts.ObservedAtUnixMS = receipt.FinishedAtUnixMS()
		o.facts.ElapsedMS = receipt.Elapsed().Milliseconds()
	}
	if o.Current() {
		if p.deferControlOutcomes {
			p.controlOutcomes = append(p.controlOutcomes, o)
		} else {
			observer.ObserveRouteScopedTCPOutcome(o)
		}
	}
}

func routeScopedTCPErrorKind(err error) string {
	if err == nil {
		return ""
	}
	// Reuse the typed transport classifier. Display text and ordinary HTTP
	// responses cannot attest a CONNECT rejection; caller cancellation wins.
	cause := routeAttemptFailureKind(err)
	switch cause {
	case "cancelled", "connection_refused", "proxy_connect_rejected":
		return cause
	case "deadline", "timeout", "dns_timeout":
		return "dial_timeout"
	}
	if errors.Is(err, errRouteScopedTCPAttemptBudget) {
		return "dial_timeout"
	}
	if errors.Is(err, errScopedTLSHelloTransport) {
		return "hello_transport_error"
	}
	if cause == "network_unreachable" || cause == "connection_reset" {
		return cause
	}
	// This observer is attached to a TCP dial. A well-formed SOCKS5 CONNECT
	// refusal is evidence about this candidate and target, just like HTTP 502.
	if cause == "other" && errors.Is(err, socks5.ErrConnectionRefused) {
		return "proxy_connect_rejected"
	}
	if cause == "other" && (errors.Is(err, socks5.ErrNetworkUnreachable) || errors.Is(err, socks5.ErrHostUnreachable)) {
		return "network_unreachable"
	}
	return "dial_error"
}

func (p *routeScopedProxy) flushControlOutcomes() {
	observer, ok := p.execution.permit.(routeScopedTCPOutcomeObserver)
	if !ok {
		return
	}
	for _, outcome := range p.controlOutcomes {
		if outcome.Current() {
			observer.ObserveRouteScopedTCPOutcome(outcome)
		}
	}
	p.controlOutcomes = nil
}

// This wrapper observes actual adapter-bound bytes, not ciphertext meaning.
// It is deliberately not reader/writer replaceable: native copy optimisation
// must not silently bypass actual byte custody. Lease fences remain allocation
// and telemetry boundaries; they do not interrupt this established socket.
type routeScopedTCPConn struct {
	C.Conn
	actor                        *routeScopedProxy
	metadata                     *C.Metadata
	started                      time.Time
	upload, download             atomic.Uint64
	once                         sync.Once
	returnOnce                   sync.Once
	connectOnce                  sync.Once
	flow                         *RouteScopedTCPFlow
	windowMu                     sync.Mutex
	windowAt                     time.Time
	windowUpload, windowDownload uint64
	windowSequence               int64
	windowTail                   [8]RouteScopedTCPTransferWindow
	windowTailCount              int
	terminalPending              atomic.Pointer[routeScopedTerminalObservation]
	bulkFirst                    atomic.Pointer[routeScopedBulkCrossing]
	bulkSpanned                  atomic.Bool
	peerEOF                      atomic.Bool
	transferIOFailed             atomic.Bool
	localReadClosed              atomic.Bool
	ongoingWrites                atomic.Int32
	releaseTrial                 func()
	deferredControls             []*routeScopedProxy
	firstBusinessMu              sync.Mutex
	firstBusinessDone            bool
	firstBusinessAdmitted        bool
	responseWriteOnce            atomic.Bool
	responseReadOnce             atomic.Bool
	responseWrite                atomic.Pointer[routeScopedResponseWrite]
	responseTimeout              atomic.Int64
	shortExchange                atomic.Pointer[scopedShortExchange]
}

// The consumer can only schedule I/O once the adapter has returned. The
// measured interval itself still includes the entire original dial.
const responseStartPromptLimit = 500 * time.Millisecond

type routeScopedResponseWrite struct {
	conn       *routeScopedTCPConn
	finished   time.Time
	helloBytes uint64
}
type routeScopedResponseWaiting struct {
	flow              *RouteScopedTCPFlow
	actor             *routeScopedProxy
	conn              *routeScopedTCPConn
	attempt           uint64
	started, finished time.Time
}

func (c *routeScopedTCPConn) ownsResponseObservation() bool {
	return c != nil && c.flow != nil && c.actor != nil && c.flow.actor == c.actor && c.actor.helloReceipt == nil &&
		c.flow.responseConn.Load() == c && !c.flow.dialStarted.IsZero()
}

// One-way streams, local cancellation, caller deadlines and peer EOF are
// inconclusive. Time only the overlap of a blocked first read and the wait
// after one completely written TLS ClientHello. The transport must have
// independently reported a kernel timeout, not just a Timeout() boolean.
func (c *routeScopedTCPConn) captureResponseTimeout(readStarted, finished time.Time, err error) {
	if !errors.Is(err, syscall.ETIMEDOUT) || errors.Is(err, os.ErrDeadlineExceeded) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) ||
		c.localReadClosed.Load() || !c.ownsResponseObservation() {
		return
	}
	write := c.responseWrite.Load()
	if write == nil || write.conn != c || write.helloBytes == 0 || write.helloBytes != c.upload.Load() ||
		c.download.Load() != 0 || c.ongoingWrites.Load() != 0 {
		return
	}
	if readStarted.Before(write.finished) {
		readStarted = write.finished
	}
	if wait := finished.Sub(readStarted); wait > 0 {
		c.responseTimeout.Store(int64(wait))
	}
}

// No backfill: a first Read which races before an independently published
// successful Write proof remains unknown even if an upload finishes later.
func (c *routeScopedTCPConn) captureResponseWaiting(readStarted, finished time.Time, n int) {
	if n <= 0 || !c.ownsResponseObservation() || readStarted.Before(c.flow.dialStarted) ||
		readStarted.Before(c.flow.started) || readStarted.Sub(c.flow.started) > responseStartPromptLimit || finished.Before(readStarted) ||
		finished.Sub(c.flow.dialStarted) > 120*time.Second || c.download.Load() != 0 {
		return
	}
	write := c.responseWrite.Load()
	if write == nil || write.conn != c || write.finished.After(finished) {
		return
	}
	c.recordResponseWaiting(finished)
}

func (c *routeScopedTCPConn) recordResponseWaiting(finished time.Time) {
	// Claim the immutable receipt only for this wrapper's original flow, actor,
	// attempt and requested target. Public outcome fields cannot construct it.
	r := &routeScopedResponseWaiting{flow: c.flow, actor: c.actor, conn: c, attempt: c.actor.attemptID.Load(),
		started: c.flow.dialStarted, finished: finished}
	c.flow.responseWaiting.CompareAndSwap(nil, r)
}

// Check only fixed byte milestones. A burst followed by a long idle Close
// cannot create elapsed wire progress between two independent byte crossings.
type routeScopedBulkCrossing struct {
	at    time.Time
	bytes uint64
}

func (c *routeScopedTCPConn) observeBulkRead(n int, total uint64) {
	const step = 1 << 20
	if c.flow == nil || total/step == (total-uint64(n))/step || c.bulkSpanned.Load() {
		return
	}
	now := time.Now()
	first := c.bulkFirst.Load()
	if first == nil {
		c.bulkFirst.CompareAndSwap(nil, &routeScopedBulkCrossing{at: now, bytes: total})
		return
	}
	if total >= first.bytes && total-first.bytes >= 4*step && now.Sub(first.at) >= time.Second {
		c.bulkSpanned.Store(true)
	}
}

type routeScopedTerminalObservation struct{ closeFailed bool }

// Returning a socket is still an unknown prior. Publishing it before the last
// relay guard could let the worker's cache write contend with this very dial.
// For opted-in flows publish only after actual first I/O, or terminal Close;
// passive windows require successful original flow observation admission.
func (c *routeScopedTCPConn) observeAdapterReturn() {
	c.connectOnce.Do(func() {
		if receipt := c.actor.directConnect.Load(); receipt != nil && receipt.BoundTo(c.actor, c.actor.attemptID.Load()) {
			c.actor.observeTCPOutcome(c.metadata, c.started, "target_tcp_connected", nil, 0, 0, false)
		}
	})
	if c.flow == nil && len(c.deferredControls) == 0 {
		return
	}
	c.returnOnce.Do(func() {
		for _, actor := range c.deferredControls {
			actor.flushControlOutcomes()
		}
		c.actor.deferControlOutcomes = false
		c.actor.observeTCPOutcome(c.metadata, c.started, "adapter_return", nil, 0, 0, false)
	})
}

// At most one window is emitted per actual I/O/close event and only after a
// real >=1s elapsed interval; a close can additionally report its exact remainder.
// There is no ticker, no polling, and no synthetic fill for missing intervals.
func (c *routeScopedTCPConn) observeProgress(terminal bool, closeFailed bool) {
	stage := ObservationNativeCloseReturn
	state := RouteScopedObservationState{ConnectionClosedKnown: terminal, ConnectionClosed: terminal}
	if terminal && installedSelectionDiagnosticObserver.Load() != nil {
		defer func() {
			if c.flow != nil {
				c.flow.PublishObservationDiagnostic(stage, state)
			} else if c.actor != nil {
				candidate := ""
				if c.actor.execution != nil {
					candidate = c.actor.execution.candidateIdentity
				}
				installedSelectionDiagnosticObserver.Load().publishScopedObservation(c.metadata, c.actor, c.actor.resolution, candidate, stage, state)
			}
		}()
	}
	if terminal {
		pending := c.terminalPending.CompareAndSwap(nil, &routeScopedTerminalObservation{closeFailed: closeFailed})
		state.TerminalPendingKnown, state.TerminalPending = pending, pending
	}
	if c.flow == nil {
		stage = ObservationNativeCloseNoFlow
		return
	}
	admitted := c.flow.tryObservationAdmission()
	state.ObservationAdmittedKnown, state.ObservationAdmitted = true, admitted
	if !admitted {
		stage = ObservationNativeCloseAdmissionDeclined
		return
	}
	if !c.windowMu.TryLock() {
		stage = ObservationNativeCloseWindowBusy
		return
	}
	locked := true
	defer func() {
		if locked {
			c.windowMu.Unlock()
		}
	}()
	for {
		if pending := c.terminalPending.Swap(nil); pending != nil {
			state.TerminalPendingKnown, state.TerminalPending = true, false
			c.observeProgressLocked(true, pending.closeFailed)
		} else {
			c.observeProgressLocked(false, false)
		}
		c.windowMu.Unlock()
		locked = false
		// Close publishes before trying the lock. Either it acquires the idle
		// lock itself or the existing I/O owner cooperatively finishes its raw
		// terminal fact. The post-unlock check closes the handoff race.
		if c.terminalPending.Load() == nil || c.flow.terminal.Load() != nil || !c.windowMu.TryLock() {
			return
		}
		locked = true
	}
}

// Called only under windowMu after the original observation guards pass.
// A rejected window keeps its original sequence gap: only a genuinely observed
// contiguous suffix may accompany Close. This is bounded raw custody, not a
// sample, source renewal or permission to replay an old observation.
func (c *routeScopedTCPConn) retainObservedWindow(window RouteScopedTCPTransferWindow) {
	if c.windowTailCount > 0 {
		last := c.windowTail[c.windowTailCount-1]
		if last.Terminal || last.Sequence == math.MaxInt64 || window.Sequence != last.Sequence+1 ||
			window.StartedUnixNS != last.ObservedUnixNS || window.UploadStartBytes != last.UploadEndBytes ||
			window.DownloadStartBytes != last.DownloadEndBytes {
			c.windowTailCount = 0
		}
	}
	if c.windowTailCount == len(c.windowTail) {
		copy(c.windowTail[:], c.windowTail[1:])
		c.windowTailCount--
	}
	c.windowTail[c.windowTailCount] = window
	c.windowTailCount++
}

func (c *routeScopedTCPConn) observeProgressLocked(terminal bool, closeFailed bool) {
	stage := ObservationNativeTerminalDispatched
	state := RouteScopedObservationState{ConnectionClosedKnown: terminal, ConnectionClosed: terminal,
		ObservationAdmittedKnown: terminal, ObservationAdmitted: terminal}
	if terminal && installedSelectionDiagnosticObserver.Load() != nil {
		defer func() { c.flow.PublishObservationDiagnostic(stage, state) }()
	}
	if terminal && c.flow.terminal.Load() != nil {
		stage = ObservationNativeTerminalAlreadyCaptured
		state.TerminalCapturedKnown, state.TerminalCaptured = true, true
		return
	}
	now := time.Now()
	if c.windowAt.IsZero() {
		c.windowAt = c.flow.started
	}
	elapsed := now.Sub(c.windowAt)
	if elapsed <= 0 || !terminal && elapsed < time.Second {
		stage = ObservationNativeTerminalClockDeclined
		return
	}
	up, down := c.upload.Load(), c.download.Load()
	if up > math.MaxInt64 || down > math.MaxInt64 || up < c.windowUpload || down < c.windowDownload || c.windowSequence == math.MaxInt64 {
		stage = ObservationNativeTerminalCountersDeclined
		return
	}
	c.windowSequence++
	window := RouteScopedTCPTransferWindow{Sequence: c.windowSequence, StartedUnixNS: c.windowAt.UnixNano(),
		ObservedUnixNS: now.UnixNano(), ElapsedNS: elapsed.Nanoseconds(), UploadStartBytes: int64(c.windowUpload), UploadEndBytes: int64(up),
		DownloadStartBytes: int64(c.windowDownload), DownloadEndBytes: int64(down), Terminal: terminal}
	c.windowAt, c.windowUpload, c.windowDownload = now, up, down
	if !terminal && !c.flow.NativeCurrent() {
		return
	}
	observer, ok := c.actor.execution.permit.(routeScopedTCPFlowObserver)
	if !ok {
		stage = ObservationNativeTerminalObserverMissing
		return
	}
	facts := c.flow.Facts()
	facts.Kind = "transport_progress"
	if terminal {
		facts.Kind = "transport_closed"
	}
	facts.ObservedAtUnixMS, facts.ObservedUnixNS = now.UnixMilli(), now.UnixNano()
	facts.ElapsedMS = now.Sub(c.flow.started).Milliseconds()
	facts.UploadBytes, facts.DownloadBytes, facts.CloseFailed = up, down, closeFailed
	facts.ClosedBulkProgress = terminal && !closeFailed && c.peerEOF.Load() && c.ongoingWrites.Load() == 0 && !c.transferIOFailed.Load() && c.bulkSpanned.Load()
	facts.Windows = []RouteScopedTCPTransferWindow{window}
	o := &RouteScopedTCPOutcome{actor: c.actor, metadata: c.flow.metadata, flow: c.flow, facts: facts}
	if terminal {
		if write := c.responseWrite.Load(); write != nil && write.helloBytes == up && down == 0 &&
			!closeFailed && !c.peerEOF.Load() && c.ongoingWrites.Load() == 0 {
			o.responseTimeout = time.Duration(c.responseTimeout.Load())
		}
		if !closeFailed && c.shortExchange.Load() != nil {
			o.shortExchangeElapsed = c.captureShortExchangeWaiting(now)
		}
		c.retainObservedWindow(window)
		// Normal progress still carries one new window. Close retains at most
		// eight original guarded windows so notification loss cannot erase
		// already-observed facts; the receiver still authenticates every field
		// and the original flow/deadline. Never expose the mutable buffer.
		o.facts.Windows = append([]RouteScopedTCPTransferWindow(nil), c.windowTail[:c.windowTailCount]...)
		captured := c.flow.terminal.CompareAndSwap(nil, o)
		// A failed CAS describes this operation, not absence of a terminal
		// captured concurrently by the original cooperative handoff.
		state.TerminalCapturedKnown, state.TerminalCaptured = captured, captured
		state.StageAcceptedKnown, state.StageAccepted = true, captured
		if captured {
			observer.ObserveRouteScopedTCPFlowOutcome(o)
		} else {
			stage = ObservationNativeTerminalCASDeclined
		}
	} else if o.Current() {
		c.retainObservedWindow(window)
		observer.ObserveRouteScopedTCPFlowOutcome(o)
	}
}

func (c *routeScopedTCPConn) admitted() bool {
	return c.actor != nil && c.actor.current(context.Background(), c.metadata)
}

func (c *routeScopedTCPConn) Read(b []byte) (int, error) {
	// Selection custody admitted this exact socket before application relay.
	// Maintenance/expiry fences future allocations and telemetry, not already
	// established application I/O. Do not truncate downloads during renewal.
	firstRead := c.ownsResponseObservation() && c.responseReadOnce.CompareAndSwap(false, true)
	var readStarted time.Time
	if firstRead {
		readStarted = time.Now()
	}
	x := c.shortExchange.Load()
	var exchangeRead time.Time
	if x != nil {
		exchangeRead = x.begin(&x.reading)
	}
	n, err := c.Conn.Read(b)
	if n > 0 {
		// A relay reader may already be blocked when the writer registers CH1.
		if observer := c.shortExchange.Load(); observer != nil {
			observer.observeServerHello(b[:n], exchangeRead, time.Now())
		}
	}
	if !exchangeRead.IsZero() {
		x.finishRead(exchangeRead, time.Now(), n, err, c.flow.responseWaiting.Load())
		if x.rejected.Load() || c.download.Load()+uint64(n) > 256<<10 {
			c.shortExchange.CompareAndSwap(x, nil)
		}
	}
	if err != nil {
		if errors.Is(err, io.EOF) {
			if !c.localReadClosed.Load() {
				c.peerEOF.Store(true)
			}
		} else {
			c.transferIOFailed.Store(true)
		}
	}
	if firstRead {
		if n == 0 && err != nil {
			c.captureResponseTimeout(readStarted, time.Now(), err)
		} else {
			c.captureResponseWaiting(readStarted, time.Now(), n)
		}
	}
	if n > 0 {
		c.observeBulkRead(n, c.download.Add(uint64(n)))
		c.observeAdapterReturn()
		c.observeProgress(false, false)
	}
	return n, err
}

func (c *routeScopedTCPConn) Write(b []byte) (int, error) {
	var fence routeScopedTCPFirstWriteFence
	if c.actor != nil && c.actor.execution != nil {
		fence, _ = c.actor.execution.permit.(routeScopedTCPFirstWriteFence)
	}
	if fence != nil && fence.RequiresRouteScopedFirstWriteFence() && len(b) != 0 {
		c.firstBusinessMu.Lock()
		if !c.firstBusinessDone {
			c.firstBusinessDone = true
			c.firstBusinessAdmitted = c.admitted()
		}
		admitted := c.firstBusinessAdmitted
		c.firstBusinessMu.Unlock()
		if !admitted {
			return 0, C.ErrScopedExecutionRevoked
		}
	}
	firstWrite := len(b) != 0 && c.ownsResponseObservation() && c.responseWriteOnce.CompareAndSwap(false, true)
	var helloBytes uint64
	if firstWrite {
		if offer := singleRecordClientHello(b); offer != nil {
			helloBytes = uint64(len(b))
			if singleStreamTLSOffer(*offer) {
				c.shortExchange.Store(&scopedShortExchange{offer: offer})
			}
		}
	}
	x := c.shortExchange.Load()
	var exchangeWrite time.Time
	if x != nil {
		exchangeWrite = x.begin(&x.writing)
	}
	c.ongoingWrites.Add(1)
	n, err := c.Conn.Write(b)
	if err != nil || n != len(b) {
		c.transferIOFailed.Store(true)
	}
	c.ongoingWrites.Add(-1)
	if !exchangeWrite.IsZero() {
		x.finishWrite(exchangeWrite, time.Now(), b[:n], err, c.flow.responseWaiting.Load())
		if x.rejected.Load() || c.upload.Load()+uint64(n) > 256<<10 {
			c.shortExchange.CompareAndSwap(x, nil)
		}
	}
	if firstWrite && err == nil && n == len(b) && n > 0 {
		finished := time.Now()
		if !finished.Before(c.flow.started) && finished.Sub(c.flow.started) <= responseStartPromptLimit && c.download.Load() == 0 {
			c.responseWrite.Store(&routeScopedResponseWrite{conn: c, finished: finished, helloBytes: helloBytes})
		}
	}
	if n > 0 {
		c.upload.Add(uint64(n))
		c.observeAdapterReturn()
		c.observeProgress(false, false)
	}
	return n, err
}

func (c *routeScopedTCPConn) ReadBuffer(b *buf.Buffer) error {
	n, err := c.Read(b.FreeBytes())
	b.Truncate(n)
	if n > 0 && err == io.EOF {
		return nil
	}
	return err
}

func (c *routeScopedTCPConn) WriteBuffer(b *buf.Buffer) error {
	defer b.Release()
	n, err := c.Write(b.Bytes())
	if err == nil && n != b.Len() {
		return io.ErrShortWrite
	}
	return err
}

func (c *routeScopedTCPConn) NeedHandshake() bool { return N.NeedHandshake(c.Conn) }
func (c *routeScopedTCPConn) CloseWrite() error {
	if closer, ok := common.Cast[network.WriteCloser](c.Conn); ok {
		return closer.CloseWrite()
	}
	return c.Close()
}
func (c *routeScopedTCPConn) CloseRead() error {
	c.localReadClosed.Store(true)
	if closer, ok := common.Cast[interface{ CloseRead() error }](c.Conn); ok {
		return closer.CloseRead()
	}
	return c.Close()
}
func (c *routeScopedTCPConn) Close() error {
	c.localReadClosed.Store(true)
	err := c.Conn.Close()
	c.once.Do(func() {
		c.observeAdapterReturn()
		if c.flow != nil {
			closed := time.Now()
			c.flow.closedAtMonotonic.Store(&closed)
			c.flow.closedAtUnixMS.Store(closed.UnixMilli())
		}
		c.observeProgress(true, err != nil)
		if c.releaseTrial != nil {
			c.releaseTrial()
		}
		if c.flow == nil && c.admitted() {
			c.actor.observeTCPOutcome(c.metadata, c.started, "transport_closed", nil,
				c.upload.Load(), c.download.Load(), err != nil)
		}
	})
	return err
}
