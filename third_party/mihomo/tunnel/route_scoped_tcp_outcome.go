package tunnel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/common/transportstats"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/quic-go"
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
	ClosedDownloadActivity        bool `json:"-"`
	ClosedPromptDelivery          bool `json:"-"`
	TLSReplyExcluded              bool `json:"-"`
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
	transport            transportstats.Sample
	terminalReason       string
	shortExchangeElapsed time.Duration
	smallBurstWait       time.Duration
	smallBurstBand       uint32
	postHelloWait        time.Duration
	postHelloReply       bool
	initialDataWait      time.Duration
	payloadWait          time.Duration
	responseTimeout      time.Duration
	quietWait            time.Duration
	unansweredHello      bool
	unansweredFetch      bool
	peerFinishedResponse bool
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
	if o == nil || o.facts.TLSReplyExcluded || o.flow == nil || o.actor == nil || o.facts.Kind != "transport_progress" && o.facts.Kind != "transport_closed" || !o.Current() {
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

// InitialDataWaiting is the elapsed time from the original dial until a
// real read crossed 64 KiB downstream. The receipt freezes it at emission,
// so an older window can never acquire information from a later read.
func (o *RouteScopedTCPOutcome) InitialDataWaiting() time.Duration {
	if o == nil || o.initialDataWait <= 0 || o.facts.DownloadBytes < initialResponseBytes {
		return 0
	}
	return o.initialDataWait
}

// PayloadWaiting uses the same dial clock as InitialDataWaiting. A later
// read must reach the second boundary. Idle time before Close, one large
// read, and another stream's counters cannot supply this measurement.
func (o *RouteScopedTCPOutcome) PayloadWaiting() time.Duration {
	if o == nil || o.payloadWait <= o.initialDataWait || o.initialDataWait <= 0 ||
		o.facts.DownloadBytes < payloadResponseBytes || o.facts.CloseFailed {
		return 0
	}
	return o.payloadWait
}

// TargetTCPPeerFinishedResponse preserves an observed first response
// when the peer had ended both halves before local Close. Only the exact
// terminal may use this fact to consider another natural connection.
func (o *RouteScopedTCPOutcome) TargetTCPPeerFinishedResponse() bool {
	return o != nil && o.peerFinishedResponse && o.facts.Kind == "transport_closed" && o.facts.CloseFailed &&
		o.flow != nil && o.flow.TerminalOutcome() == o && o.facts.UploadBytes > 0 && o.facts.DownloadBytes > 0 && o.Current()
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

// TargetTCPQuietWait is a weak observation, never a timeout. No payload,
// timer or additional I/O is needed to measure the first blocked read.
func (o *RouteScopedTCPOutcome) TargetTCPQuietWait() (time.Duration, bool) {
	return o.terminalQuietWait(false)
}

// This is only a hint that the application was awaiting a reply. Expose
// neither the method nor any request bytes. A partial write, an additional
// flight, an ambiguous close or any returned byte removes this hint.
func (o *RouteScopedTCPOutcome) TargetTCPUnansweredFetch() bool {
	if o == nil || !o.unansweredFetch {
		return false
	}
	_, ok := o.terminalQuietWait(false)
	return ok
}

// TargetTCPHelloPeerStop is an observation about this exact terminal only.
// It cannot authorize replay and is not a dial failure or a timeout.
func (o *RouteScopedTCPOutcome) TargetTCPHelloPeerStop() bool {
	if o == nil || !o.unansweredHello {
		return false
	}
	_, ok := o.terminalQuietWait(false)
	return ok
}

// TargetTCPPeerQuietWait is separate from an ordinary successful close.
// The original failed Close remains visible and cannot qualify a timeout,
// throughput measurement or successful exchange.
func (o *RouteScopedTCPOutcome) TargetTCPPeerQuietWait() (time.Duration, bool) {
	return o.terminalQuietWait(true)
}

func (o *RouteScopedTCPOutcome) terminalQuietWait(peerStopped bool) (time.Duration, bool) {
	if o == nil || o.quietWait <= 0 || o.responseTimeout != 0 || o.flow == nil ||
		o.flow.TerminalOutcome() != o || o.facts.Kind != "transport_closed" ||
		o.facts.CloseFailed != peerStopped || o.facts.DownloadBytes != 0 || o.facts.UploadBytes == 0 || !o.Current() {
		return 0, false
	}
	return o.quietWait, true
}

func (f *RouteScopedTCPFlow) TrialPermit() RouteScopedTCPTrialPermit {
	if f == nil || f.actor == nil {
		return nil
	}
	return f.actor.trial
}

func (o *RouteScopedTCPOutcome) Current() bool {
	return o.CurrentForLearning(context.Background())
}

// CurrentForLearning lets the asynchronous consumer pass its existing,
// bounded source-check budget. No actor is created, touched or reissued.
// Producers and ordinary Current calls retain the one-shot permit checks.
func (o *RouteScopedTCPOutcome) CurrentForLearning(ctx context.Context) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	if o != nil && o.flow != nil {
		return o.flow.NativeCurrent() && o.actor == o.flow.actor && o.facts.AttemptID == o.flow.facts.AttemptID && ctx.Err() == nil
	}
	return o != nil && o.actor != nil && o.metadata != nil && o.actor.leafInvoked.Load() && o.actor.attemptID.Load() != 0 &&
		o.facts.AttemptID == fmt.Sprintf("native-scoped-tcp-v1:%d", o.actor.attemptID.Load()) &&
		o.facts.Permit == o.actor.execution.facts && o.facts.CandidateIdentity == o.actor.execution.candidateIdentity &&
		o.actor.currentWithSourceBudget(ctx, o.metadata, nil, nil, scopedBoundedSourceCheck(ctx))
}

// FirstComparisonProgress identifies the one window that can be the
// only response on an open comparison socket. It grants no credit: the
// original claim, flow, owner and Core admission are checked independently.
func (o *RouteScopedTCPOutcome) FirstComparisonProgress() bool {
	if o == nil || o.facts.TLSReplyExcluded || o.flow == nil || !(o.flow.quietComparison || o.flow.reportColdWinner) ||
		o.facts.Kind != "transport_progress" || len(o.facts.Windows) != 1 ||
		o.facts.UploadBytes == 0 || o.facts.DownloadBytes == 0 || o.facts.CloseFailed {
		return false
	}
	w := o.facts.Windows[0]
	return w.Sequence == 1 && !w.Terminal && o.flow.responseWaiting.Load() != nil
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
	dialStarted       time.Time
	responseConn      atomic.Pointer[routeScopedTCPConn]
	responseWaiting   atomic.Pointer[routeScopedResponseWaiting]
	retired           atomic.Bool
	closedAtUnixMS    atomic.Int64
	closedAtMonotonic atomic.Pointer[time.Time]
	terminal          atomic.Pointer[RouteScopedTCPOutcome]
	admitted          atomic.Bool
	// Immutable observation hints. Neither permits an extra dial or a replay.
	quietComparison             bool
	backgroundEligible          bool
	backgroundNameConfirmed     atomic.Bool
	openingThrough              time.Duration
	measureAfter                time.Duration
	preferBlock                 bool
	reportColdWinner            bool
	observationDiagnosticStages atomic.Uint64
	admissionMu                 sync.Mutex
	slotFull                    atomic.Bool
	slotRetryAfter              time.Duration // guarded by admissionMu
	slotRetryMilestone          uint8         // guarded by admissionMu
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
	return closedObservationWithin(*closed, time.Now(), retention)
}

func closedObservationWithin(closed, now time.Time, retention time.Duration) bool {
	if elapsed := now.Sub(closed); elapsed < 0 || elapsed >= retention {
		return false
	}
	wallElapsed := now.UnixNano() - closed.UnixNano()
	if wallElapsed < 0 || time.Duration(wallElapsed) >= retention {
		return false
	}
	// The worker publishes Close.UnixMilli() + retention.Milliseconds().
	// Honor that exclusive boundary too, even when Close was near the end
	// of its millisecond. Finer durations keep their original precision.
	return retention%time.Millisecond != 0 || now.UnixMilli()-closed.UnixMilli() < retention.Milliseconds()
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
	if err := e.validateObservationChains(ctx); err != nil {
		if errors.Is(err, ErrRouteAuthorityChanged) || errors.Is(err, ErrRouteNativeBranchUnsupported) {
			f.retired.Store(true)
		}
		return false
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
	// Only the original Core ticket may request an earlier observation.
	// An ordinary fallback must not inherit its predecessor's instruction.
	sel := flow.facts.Selection
	primary := sel.ActualAttemptLane == "rank_selected" && sel.RankSelectedCandidateIdentity == flow.facts.CandidateIdentity
	if (primary || sel.ActualAttemptLane == "tls_hello_race" || sel.ActualAttemptLane == "tcp_connect_race") && isRouteScopedCoreTicket(p.selectionTicket) {
		fixed := requestedAddress != "" && requestedAddress == p.resolution.literalOrigin
		mapped := p.resolution.DestinationIsFakeIP && p.resolution.HostSource == "fake_ip" && p.resolution.HostConfidence == "current_mapping"
		if primary && p.helloReceipt == nil && (fixed || mapped) && p.resolution.Host != "" {
			if ticket, ok := p.selectionTicket.(interface{ BackgroundHandshakeEnabled() bool }); ok {
				flow.backgroundEligible = ticket.BackgroundHandshakeEnabled()
			}
		}
		if ticket, ok := p.selectionTicket.(interface{ DirectOpeningWindow(string) time.Duration }); ok && primary && p.helloReceipt == nil {
			if limit := ticket.DirectOpeningWindow(flow.facts.CandidateIdentity); limit > 0 && !dialStarted.IsZero() && !now.Before(dialStarted) {
				flow.openingThrough = limit - now.Sub(dialStarted)
			}
		}
		if primary && sel.RankBasis == "short_connection_exploration" {
			if ticket, ok := p.selectionTicket.(interface{ QuietComparison() bool }); ok {
				flow.quietComparison = ticket.QuietComparison()
			}
		}
		if ticket, ok := p.selectionTicket.(interface{ ResponseObservation() (time.Duration, bool) }); ok {
			flow.measureAfter, flow.preferBlock = ticket.ResponseObservation()
			// A small first response on an open stream may be the last I/O
			// for minutes. After an actual overlapping challenger win, the
			// first post-handoff two-way exchange can establish availability
			// before EOF. Never infer it from the handshake itself.
			flow.reportColdWinner = flow.measureAfter > 0 && (sel.ActualAttemptLane == "tls_hello_race" || sel.ActualAttemptLane == "tcp_connect_race") &&
				sel.RankBasis == "original_rule_preferred" && sel.RankSelectedCandidateIdentity != "" &&
				sel.RankSelectedCandidateIdentity != sel.SelectedCandidateIdentity
			flow.preferBlock = flow.preferBlock || !primary
		}
	}
	flow.facts.Candidates = append([]RouteScopedCandidateFact(nil), p.candidateFacts...)
	if p.current(context.Background(), m) && flow.NativeCurrent() && observer.AdmitRouteScopedTCPFlow(flow) {
		flow.admitted.Store(true)
		flow.publishAdmissionDiagnostic(ObservationNativeFlowAdmitted, true)
		return flow
	}
	if retry, ok := observer.(routeScopedTCPFlowRetryObserver); ok && retry.RetryRouteScopedTCPFlowObservation() {
		// Only the sole returned socket reaches this point. The original
		// 500 ms observation opportunity must not crowd out new dials.
		if t, ok := p.selectionTicket.(interface{ RetainForObservationOnly() }); ok && isRouteScopedCoreTicket(p.selectionTicket) {
			t.RetainForObservationOnly()
		}
		flow.publishAdmissionDiagnostic(ObservationNativeFlowRetryRetained, false)
		return flow
	}
	flow.publishAdmissionDiagnostic(ObservationNativeFlowRetryDeclined, false)
	return nil
}

// NoteObservationSlotFull is a backpressure hint from the original
// observer, independent of diagnostics. It never authorizes admission.
func (f *RouteScopedTCPFlow) NoteObservationSlotFull() { f.slotFull.Store(true) }

// Called under admissionMu on a still-unobserved connection. After an
// actual full registry, avoid rescanning on every small read/write in the
// same learning turn. No timer, socket operation or retry after 500 ms.
// The first write, first reply, each measured block and Close get a chance
// even if the observer has only just missed a slot.
func (c *routeScopedTCPConn) slotRetryDue(age time.Duration) bool {
	f := c.flow
	if !f.slotFull.Load() || c.terminalPending.Load() != nil {
		return true
	}
	const (
		sent uint8 = 1 << iota
		firstReply
		initialBlock
		payloadBlock
	)
	var milestone uint8
	if c.upload.Load() != 0 {
		milestone = sent
	}
	switch down := c.download.Load(); {
	case down >= payloadResponseBytes:
		milestone |= payloadBlock
	case down >= initialResponseBytes:
		milestone |= initialBlock
	case down != 0:
		milestone |= firstReply
	}
	if age < f.slotRetryAfter && milestone == f.slotRetryMilestone {
		return false
	}
	f.slotRetryAfter = age + 4*time.Millisecond
	f.slotRetryMilestone = milestone
	return true
}

func (c *routeScopedTCPConn) tryObservationAdmission() bool {
	f := c.flow
	if f == nil {
		return false
	}
	if f.admitted.Load() {
		return true
	}
	age := time.Since(f.started)
	if age >= 500*time.Millisecond {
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
	if !c.slotRetryDue(age) {
		return false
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
	// A direct attempt can have a real target DNS result even when no
	// socket reached the peer. Retain that branch as neutral evidence. DNS
	// for a proxy's own endpoint and local protection failures have no
	// target attribution; neither can terminate a transfer trial as failed.
	if preDialFailure(err) && (kind != "adapter_error" || p.execution.direction != "direct" ||
		p.trial != nil || localSocketRejection(err)) {
		return
	}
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
	case "dns_failure", "dns_timeout":
		return cause
	case "deadline", "timeout":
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
	writeStoppedAfterDown atomic.Bool
	meter                 *transportstats.Stream
	beforeClose           sync.Once
	finalTransport        transportstats.Sample
	strictEOF             atomic.Bool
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
	windowThrough                atomic.Int64 // monotonic offset from flow.started, updated only by the window owner
	windowAt                     time.Time
	windowUpload, windowDownload uint64
	windowSequence               int64
	windowTail                   [8]RouteScopedTCPTransferWindow
	windowTailCount              int
	terminalPending              atomic.Pointer[routeScopedTerminalObservation]
	bulkFirst                    atomic.Pointer[routeScopedBulkCrossing]
	bulkSpanned                  atomic.Bool
	bulkActive                   atomic.Bool
	peerEOF                      atomic.Bool
	ioFailure                    atomic.Uint32
	proxyRefusalStream           atomic.Uint64 // the first response's stream ID + 1
	localReadClosed              atomic.Bool
	ongoingWrites                atomic.Int32
	releaseTrial                 func()
	deferredControls             []*routeScopedProxy
	firstBusinessOnce            sync.Once
	firstBusinessAdmitted        bool
	responseWriteOnce            atomic.Bool
	responseReadOnce             atomic.Bool
	openingAlert                 atomic.Uint32
	responseWrite                atomic.Pointer[routeScopedResponseWrite]
	quietRejected                atomic.Bool
	helloStop                    atomic.Uint32
	responseTimeout              atomic.Int64
	firstReadAt                  atomic.Int64
	firstReadEnd                 atomic.Int64
	shortExchange                atomic.Pointer[scopedShortExchange]
	smallBurst                   atomic.Pointer[scopedSmallBurst]
	tlsPhases                    atomic.Pointer[scopedTLSPhases]
	postHelloEnd                 atomic.Pointer[scopedPostHelloEnd]
	openingEnded                 atomic.Int64  // write half-close offset, only when both counters still match
	openingTotals                atomic.Uint64 // bounded upload/download pair, frozen together on a real read
	initialDataElapsed           atomic.Int64
	payloadElapsed               atomic.Int64
	initialDataReported          atomic.Bool
}

const (
	scopedIOLocalReadStop uint32 = iota + 1
	scopedIOFailed
)

// Closing our side can wake a blocked reader after the complete opening
// was already observed. Keep that interruption for all transfer metrics.
// Only the exact byte checkpoint may survive it. A genuine fault wins in
// either order, including when a concurrent write fails during shutdown.
func (c *routeScopedTCPConn) recordReadFailure(n int, err error) {
	if n == 0 && c.localReadClosed.Load() {
		if op, ok := err.(*net.OpError); ok && op.Op == "read" {
			err = op.Err
		}
		// A joined or unrelated error must not hide a reset or timeout.
		if err == net.ErrClosed {
			c.ioFailure.CompareAndSwap(0, scopedIOLocalReadStop)
			return
		}
	}
	c.ioFailure.Store(scopedIOFailed)
}

func (c *routeScopedTCPConn) transferIOFailed() bool {
	return c.ioFailure.Load() != 0
}

// The consumer can only schedule I/O once the adapter has returned. The
// measured interval itself still includes the entire original dial.
const responseStartPromptLimit = 500 * time.Millisecond

type routeScopedResponseWrite struct {
	conn       *routeScopedTCPConn
	finished   time.Time
	helloBytes uint64
	bytes      uint64
	fetch      bool
	// Optional contiguous writes in the same prompt opening burst. They
	// cannot extend a TLS proof or alter first response measurements.
	continuationBytes atomic.Uint64
	continuationEnd   atomic.Int64
}

// Read and Write on a relay are independent. The peer can see a complete
// ClientHello and reply before Write returns. The low bits retain only a
// matching prefix length. The writer advances the phase once, the reader
// advances the prefix, and whichever finishes last counts the alert.
const (
	alertWriting = uint32(scopedFatalAlertSize + 1)
	alertWritten = 2 * alertWriting
)

func (c *routeScopedTCPConn) finishOpeningAlertWrite(ok bool) {
	if !ok {
		c.openingAlert.Store(0)
		return
	}
	if c.openingAlert.Add(alertWritten-alertWriting) == alertWritten+scopedFatalAlertSize {
		reviews.tcpRelayFatalAlert.Add(1)
	}
}

func (c *routeScopedTCPConn) observeOpeningAlert(offset uint32, data []byte) {
	for {
		state := c.openingAlert.Load()
		if state != alertWriting+offset && state != alertWritten+offset {
			return
		}
		next := state - offset + scopedFatalAlertPrefix(offset, data)
		if c.openingAlert.CompareAndSwap(state, next) {
			if next == alertWritten+scopedFatalAlertSize {
				reviews.tcpRelayFatalAlert.Add(1)
			}
			return
		}
	}
}

// While a possible alert is split across reads, no progress window
// may publish success. A mismatched prefix or failed write clears the
// provisional exclusion. This never supplies a first-response timing.
func (c *routeScopedTCPConn) excludeTLSReply() bool {
	return c.openingAlert.Load()%alertWriting != 0
}

// Only recognize a single small, complete HTTP/1 GET or HEAD header block
// in the first write. No read-ahead, reassembly, URI or header value parsing.
// The bit never grants replay, a route, or a negative health observation.
func singleFetchWrite(b []byte) bool {
	if len(b) > 4096 || !bytes.HasPrefix(b, []byte("GET /")) && !bytes.HasPrefix(b, []byte("HEAD /")) ||
		!bytes.HasSuffix(b, []byte("\r\n\r\n")) {
		return false
	}
	line, headers, ok := bytes.Cut(b[:len(b)-2], []byte("\r\n"))
	if !ok || !bytes.HasSuffix(line, []byte(" HTTP/1.1")) && !bytes.HasSuffix(line, []byte(" HTTP/1.0")) {
		return false
	}
	_, target, _ := bytes.Cut(line[:len(line)-len(" HTTP/1.1")], []byte(" "))
	if len(target) == 0 || bytes.IndexAny(target, " \t\r\n") >= 0 {
		return false
	}
	// A complete header can still announce a later body or a protocol
	// upgrade. Skip these even for GET. Do not interpret header values.
	for len(headers) != 0 {
		var header []byte
		header, headers, ok = bytes.Cut(headers, []byte("\r\n"))
		name, _, colon := bytes.Cut(header, []byte(":"))
		if !ok || !colon || len(name) == 0 || bytes.IndexAny(name, " \t") >= 0 ||
			bytes.IndexAny(header, "\r\n") >= 0 || bytes.EqualFold(name, []byte("Content-Length")) ||
			bytes.EqualFold(name, []byte("Transfer-Encoding")) || bytes.EqualFold(name, []byte("Upgrade")) ||
			bytes.EqualFold(name, []byte("Expect")) {
			return false
		}
	}
	return true
}

type routeScopedResponseWaiting struct {
	flow              *RouteScopedTCPFlow
	actor             *routeScopedProxy
	conn              *routeScopedTCPConn
	attempt           uint64
	started, finished time.Time
	// A later positive read must follow another completed write to
	// qualify a small exchange. No payload or extra timer is retained.
	firstReadUpload, firstReadBytes uint64
}

func (c *routeScopedTCPConn) ownsResponseObservation() bool {
	return c.ownsCommittedStream() && c.actor.helloReceipt == nil
}

// A TLS winner already handed the first server flight to the client.
// Its promoted socket may measure later reads but cannot claim that
// the relay observed another first byte.
func (c *routeScopedTCPConn) ownsCommittedStream() bool {
	return c != nil && c.flow != nil && c.actor != nil && c.flow.actor == c.actor &&
		c.flow.responseConn.Load() == c && !c.flow.dialStarted.IsZero()
}

// Offsets use the flow's monotonic clock. Zero means no observation. Stop
// at the first read completion or local shutdown, before Close can block.
func (c *routeScopedTCPConn) endFirstRead() {
	if c.firstReadAt.Load() != 0 && c.firstReadEnd.Load() == 0 {
		c.firstReadEnd.CompareAndSwap(0, int64(time.Since(c.flow.started))+1)
	}
}

// TCP boundaries need not coincide with application writes. A split start
// is eligible for weak exploration only if every write was complete,
// serialized and prompt. Store counts and times, never application bytes.
func (c *routeScopedTCPConn) extendQuietWrite(n int, total uint64, finished time.Time) {
	w := c.responseWrite.Load()
	if w == nil || w.conn != c || n <= 0 || total > 4096 || c.download.Load() != 0 ||
		c.firstReadEnd.Load() != 0 || c.quietRejected.Load() {
		return
	}
	previous := w.continuationBytes.Load()
	if previous == 0 {
		previous = w.bytes
	}
	offset := finished.Sub(c.flow.started)
	if total != previous+uint64(n) || offset > responseStartPromptLimit || finished.Before(w.finished) {
		return
	}
	w.continuationEnd.Store(int64(offset) + 1)
	w.continuationBytes.Store(total)
}

// A QUIC peer may finish its response with FIN and stop reading our
// request with STOP_SENDING(0). Close then returns an error on the send
// half. Trust only the typed cause on this exact stream after a clean
// peer EOF or a complete Hysteria2 refusal on the same stream. Both
// observations are weak and preserve the failed Close. A reset, local
// cancellation or an arbitrary I/O error cannot substitute for either.
func (c *routeScopedTCPConn) peerFinishedQUICStream() bool {
	refused := c.proxyRefusalStream.Load()
	switch {
	case c.transferIOFailed() != (refused != 0) || refused != 0 && (c.quietRejected.Load() || c.peerEOF.Load()):
		reviews.closeTransportIO.Add(1)
		return false
	case refused == 0 && !c.peerEOF.Load():
		reviews.closeNoPeerEOF.Add(1)
		return false
	case c.ongoingWrites.Load() != 0:
		reviews.closeUnfinishedWrite.Add(1)
		return false
	}
	stream, ok := common.Cast[interface {
		StreamID() quic.StreamID
		Context() context.Context
	}](c.Conn)
	if !ok {
		reviews.closeNonQUIC.Add(1)
		return false
	}
	ctx := stream.Context()
	if ctx == nil {
		reviews.closeUnconfirmedStream.Add(1)
		return false
	}
	cause, ok := context.Cause(ctx).(*quic.StreamError)
	if !ok || cause == nil || !cause.Remote || cause.StreamID != stream.StreamID() || refused != 0 && uint64(stream.StreamID())+1 != refused {
		reviews.closeUnconfirmedStream.Add(1)
		return false
	}
	if cause.ErrorCode != 0 {
		reviews.closePeerReset.Add(1)
		return false
	}
	if refused != 0 {
		reviews.closeProxyRefusal.Add(1)
	}
	return true
}

func (c *routeScopedTCPConn) quietReadWait(up uint64) time.Duration {
	return c.firstResponseWait(up, c.firstReadEnd.Load())
}

// PendingOpeningWait reads a live overlap, not a completed latency sample.
// A tunnel acknowledgement is not an origin response. Only an actual blocked
// read after a complete small write can inform another natural connection.
// The original connection and its terminal accounting remain untouched.
func (f *RouteScopedTCPFlow) PendingOpeningWait(fetchOnly bool) time.Duration {
	if f == nil || !f.admitted.Load() || f.retired.Load() || f.closedAtMonotonic.Load() != nil || f.terminal.Load() != nil {
		return 0
	}
	c := f.responseConn.Load()
	if c == nil || c.flow != f || !c.ownsResponseObservation() || c.firstReadEnd.Load() != 0 {
		return 0
	}
	w := c.responseWrite.Load()
	if w == nil || w.helloBytes != 0 || w.finished.Before(f.started) {
		return 0
	}
	up := c.upload.Load()
	if fetchOnly && (!w.fetch || w.bytes != up) {
		return 0
	}
	blocked := c.firstResponseWait(up, int64(time.Since(f.started))+1)
	if c.ongoingWrites.Load() != 0 || c.upload.Load() != up || c.download.Load() != 0 ||
		c.localReadClosed.Load() || c.peerEOF.Load() || c.transferIOFailed() || c.firstReadEnd.Load() != 0 ||
		c.quietRejected.Load() || f.responseWaiting.Load() != nil || f.closedAtMonotonic.Load() != nil || f.retired.Load() {
		return 0
	}
	return blocked
}

func (c *routeScopedTCPConn) firstResponseWait(up uint64, end int64) time.Duration {
	start := c.firstReadAt.Load()
	w := c.responseWrite.Load()
	if start <= 0 || end <= start || w == nil || w.conn != c || c.quietRejected.Load() ||
		up == 0 || up > 4096 || c.ongoingWrites.Load() != 0 || !c.ownsResponseObservation() {
		return 0
	}
	written := int64(w.finished.Sub(c.flow.started)) + 1
	if w.bytes != up {
		if w.continuationBytes.Load() != up {
			return 0
		}
		last := w.continuationEnd.Load()
		if last < written {
			return 0
		}
		written = last
	}
	if written > start {
		start = written
	}
	if end <= start {
		return 0
	}
	return time.Duration(end - start)
}

const (
	helloLocalWriteEnd = 1
	helloPeerReadEnd   = 2
)

// Only an exact EOF or a TCP read reset on the original socket can end
// the first flight. A joined error, caller deadline, local half-close or
// additional write is inconclusive. The existing ClientHello parser has
// already excluded early data, private extensions and trailing records.
func (c *routeScopedTCPConn) observeHelloPeerStop(err error) {
	write := c.responseWrite.Load()
	if write == nil || write.conn != c || write.helloBytes == 0 || write.helloBytes != c.upload.Load() ||
		c.ongoingWrites.Load() != 0 || c.download.Load() != 0 || c.localReadClosed.Load() || c.quietRejected.Load() {
		return
	}
	if err != io.EOF {
		if op, ok := err.(*net.OpError); ok {
			if op.Op != "read" || (op.Net != "tcp" && op.Net != "tcp4" && op.Net != "tcp6") {
				return
			}
			err = op.Err
		}
		if call, ok := err.(*os.SyscallError); ok && call.Syscall == "read" {
			err = call.Err
		}
		if err != syscall.ECONNRESET {
			return
		}
	}
	c.helloStop.CompareAndSwap(0, helloPeerReadEnd)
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
		// A fast reply can beat publication of the write proof. Preserve
		// only the diagnostic read time, never a responseWaiting receipt.
		if m := c.tlsPhases.Load(); m != nil && c.canCountTLSPhases() {
			d := c.flow.started.Sub(c.flow.dialStarted) + time.Duration(c.firstReadEnd.Load()-1)
			if d >= m.writeStart {
				m.observe(tlsFirst, d)
			}
		}
		return
	}
	c.recordReplyStart(finished, uint64(n))
}

func (c *routeScopedTCPConn) recordResponseWaiting(finished time.Time) {
	c.recordReplyStart(finished, 0)
}

func (c *routeScopedTCPConn) recordReplyStart(finished time.Time, firstReadBytes uint64) {
	// Claim the immutable receipt only for this wrapper's original flow, actor,
	// attempt and requested target. Public outcome fields cannot construct it.
	r := &routeScopedResponseWaiting{flow: c.flow, actor: c.actor, conn: c, attempt: c.actor.attemptID.Load(),
		started: c.flow.dialStarted, finished: finished}
	if firstReadBytes > 0 && c.flow.openingThrough > 0 && c.ongoingWrites.Load() == 0 && c.download.Load() == 0 {
		r.firstReadUpload = c.upload.Load()
		r.firstReadBytes = firstReadBytes
	}
	if c.flow.responseWaiting.CompareAndSwap(nil, r) {
		if m := c.tlsPhases.Load(); m != nil && c.canCountTLSPhases() {
			m.observe(tlsFirst, r.finished.Sub(r.started))
		}
	}
}

// Check only fixed byte milestones. A burst followed by a long idle Close
// cannot create elapsed wire progress between two independent byte crossings.
type routeScopedBulkCrossing struct {
	at    time.Time
	bytes uint64
}

const (
	initialResponseBytes = 64 << 10
	payloadResponseBytes = 512 << 10
)

func (c *routeScopedTCPConn) observeBulkRead(n int, total uint64) {
	// Observe a fixed amount, not a rate inferred from a burst or idle close.
	// Only the read crossing the boundary consults the clock.
	// Ordinary short comparisons still carry the time on their normal
	// terminal. Eligibility for early reporting is checked separately.
	before := total - uint64(n)
	initial := before < initialResponseBytes && total >= initialResponseBytes
	payload := before >= initialResponseBytes && before < payloadResponseBytes && total >= payloadResponseBytes
	if c.flow != nil && (initial || payload) && c.upload.Load() <= 256<<10 {
		if r := c.flow.responseWaiting.Load(); r != nil && r.conn == c && r.flow == c.flow && r.actor == c.actor && c.ownsCommittedStream() && !c.transferIOFailed() {
			d := time.Since(r.started)
			if d > 0 && d <= 30*time.Second && d <= r.finished.Sub(r.started)+3*time.Second {
				if initial {
					c.initialDataElapsed.Store(int64(d))
				} else if first := time.Duration(c.initialDataElapsed.Load()); first > 0 && d > first {
					c.payloadElapsed.Store(int64(d))
				}
			}
		}
	}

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
	if total >= first.bytes && total-first.bytes >= 4*step {
		// A download can finish before the first full second of body
		// reads. Keep the short-lived activity signal separate from
		// the one-second requirement for a real transfer sample.
		d := now.Sub(first.at)
		if d >= 250*time.Millisecond {
			c.bulkActive.Store(true)
		}
		if d >= time.Second {
			c.bulkSpanned.Store(true)
		}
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

// Eligible sockets can sit idle after a reply. Observe on that read,
// without a timer. Once the target has a recent 64 KiB sample, wait for
// that boundary instead of splitting at both the handshake and body.
func (c *routeScopedTCPConn) firstComparisonReply() bool {
	if c.flow.reportColdWinner {
		// The promoted wrapper starts with zero bytes. Its timing receipt
		// belongs to the original winner, never a second first-byte sample.
		return c.upload.Load() > 0 && c.download.Load() > 0 && c.ownsCommittedStream() &&
			c.flow.responseWaiting.Load() != nil && !c.transferIOFailed() && !c.localReadClosed.Load()
	}
	if !c.flow.quietComparison && (c.flow.measureAfter <= 0 || c.flow.preferBlock) {
		return false
	}
	r := c.flow.responseWaiting.Load()
	return r != nil && !c.excludeTLSReply() && (c.flow.quietComparison || r.finished.Sub(r.started) > c.flow.measureAfter) &&
		c.ownsResponseObservation() && !c.transferIOFailed() && !c.localReadClosed.Load() &&
		c.upload.Load() > 0 && c.download.Load() > 0
}

func (c *routeScopedTCPConn) initialBlockReady() bool {
	return c.flow.measureAfter > 0 && !c.initialDataReported.Load() && time.Duration(c.initialDataElapsed.Load()) > c.flow.measureAfter &&
		c.ownsCommittedStream() && !c.transferIOFailed() && !c.localReadClosed.Load()
}

const (
	openingMinRead  = 8 << 10
	openingMaxBytes = 256 << 10
)

// With small reads a single reply might be just a handshake, split
// across any number of reads. Require another write after the first read
// and a subsequent reply before the same opening cutoff. This only vetoes
// a speculative comparison. It cannot assert application success.
func (c *routeScopedTCPConn) openingVolume(up, down uint64) bool {
	if down >= openingMinRead {
		return true
	}
	r := c.flow.responseWaiting.Load()
	return down > 0 && r != nil && r.flow == c.flow && r.conn == c && r.actor == c.actor &&
		r.firstReadBytes > 0 && down > r.firstReadBytes && r.firstReadUpload > 0 && up > r.firstReadUpload && !c.quietRejected.Load()
}

// The opening cutoff includes the dial. Only a positive read may
// checkpoint both byte counts. Later sends, reads and concurrent changes
// invalidate that checkpoint by construction. This is never a rate sample.
func (c *routeScopedTCPConn) openingComplete(up, down uint64) bool {
	return c.flow.openingThrough > 0 && up > 0 && up <= openingMaxBytes && down > 0 && down <= openingMaxBytes &&
		c.openingTotals.Load() == (up<<32|down) && c.ioFailure.Load() != scopedIOFailed && c.ongoingWrites.Load() == 0 && c.openingVolume(up, down)
}

// A peer may send a small closing record in response to CloseWrite.
// Never guess its contents. Require an exact checkpoint at the half-close
// and bound the remaining read to 1% of the qualified exchange.
func (c *routeScopedTCPConn) noteOpeningEnd() {
	if c.flow == nil || c.flow.openingThrough <= 0 {
		return
	}
	down := c.download.Load()
	if c.openingComplete(c.upload.Load(), down) {
		c.openingEnded.CompareAndSwap(0, int64(time.Since(c.flow.started)))
	}
}

func (c *routeScopedTCPConn) promptDelivery(closed time.Time, up, down uint64) bool {
	if c.flow.openingThrough <= 0 || down == 0 || down > openingMaxBytes {
		return false
	}
	if c.openingComplete(up, down) {
		return true
	}
	end := time.Duration(c.openingEnded.Load())
	if end <= 0 {
		return false
	}
	at := c.flow.started.Add(end)
	initial := uint64(uint32(c.openingTotals.Load()))
	return initial > 0 && down > initial && down-initial <= initial/100 &&
		!closed.Before(at) && closed.Sub(at) <= responseStartPromptLimit && c.openingComplete(up, initial)
}

// All other nonterminal windows still need a full second of actual I/O.
// No extra timer, snapshot polling, synthetic duration or socket lock.
func (c *routeScopedTCPConn) observeProgress(terminal bool, closeFailed bool, readThrough uint64) {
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
	admitted := c.tryObservationAdmission()
	state.ObservationAdmittedKnown, state.ObservationAdmitted = true, admitted
	if !admitted {
		stage = ObservationNativeCloseAdmissionDeclined
		return
	}
	// Uploads and downloads share the emitted window, not a lock per
	// chunk. The owner rechecks its clock after admission. A pending Close
	// always bypasses this hint, including when another I/O goroutine helps.
	if !terminal && c.terminalPending.Load() == nil {
		through := c.windowThrough.Load()
		// Snapshot bytes before the time check. Late reads and writes
		// cannot extend this window, even if Close arrives much later.
		var up uint64
		if readThrough > 0 && readThrough <= openingMaxBytes && c.flow.openingThrough > 0 {
			up = c.upload.Load()
		}
		elapsed := time.Since(c.flow.started)
		if up > 0 && up <= openingMaxBytes && elapsed >= 0 && elapsed <= c.flow.openingThrough &&
			c.openingVolume(up, readThrough) && c.ongoingWrites.Load() == 0 {
			c.openingTotals.Store(up<<32 | readThrough)
		}
		if elapsed-time.Duration(through) < time.Second && (through != 0 || !c.firstComparisonReply()) && !c.initialBlockReady() &&
			(readThrough != 0 || !c.postHelloEnd.Load().pendingWindow()) {
			return
		}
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
		// Both Close and a verified upload FIN publish before trying the
		// lock. If either lost to this owner, finish its handoff. A
		// terminal always wins and no further progress can follow it.
		if c.flow.terminal.Load() != nil || c.terminalPending.Load() == nil && !c.postHelloEnd.Load().pendingWindow() || !c.windowMu.TryLock() {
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
	if c.flow.terminal.Load() != nil {
		stage = ObservationNativeTerminalAlreadyCaptured
		state.TerminalCapturedKnown, state.TerminalCaptured = true, true
		return
	}
	now := time.Now()
	if c.windowAt.IsZero() {
		c.windowAt = c.flow.started
	}
	elapsed := now.Sub(c.windowAt)
	up, down := c.upload.Load(), c.download.Load()
	end := c.postHelloEnd.Load()
	waiting := !terminal && end.takeWindow(now, up, down) && !c.transferIOFailed() && !c.localReadClosed.Load() && !c.peerEOF.Load()
	if elapsed <= 0 || (!terminal && !waiting && elapsed < time.Second && (c.windowSequence != 0 || !c.firstComparisonReply()) && !c.initialBlockReady()) {
		stage = ObservationNativeTerminalClockDeclined
		return
	}
	if up > math.MaxInt64 || down > math.MaxInt64 || up < c.windowUpload || down < c.windowDownload || c.windowSequence == math.MaxInt64 {
		stage = ObservationNativeTerminalCountersDeclined
		return
	}
	c.windowSequence++
	window := RouteScopedTCPTransferWindow{Sequence: c.windowSequence, StartedUnixNS: c.windowAt.UnixNano(),
		ObservedUnixNS: now.UnixNano(), ElapsedNS: elapsed.Nanoseconds(), UploadStartBytes: int64(c.windowUpload), UploadEndBytes: int64(up),
		DownloadStartBytes: int64(c.windowDownload), DownloadEndBytes: int64(down), Terminal: terminal}
	c.windowAt, c.windowUpload, c.windowDownload = now, up, down
	if c.flow.measureAfter > 0 && (down >= initialResponseBytes || elapsed >= time.Second) {
		// A full window has already started. Do not interrupt a sustained transfer.
		c.initialDataReported.Store(true)
	}
	c.windowThrough.Store(int64(now.Sub(c.flow.started)))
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
	cleanEOF := terminal && !closeFailed && c.peerEOF.Load() && c.ongoingWrites.Load() == 0 && !c.transferIOFailed()
	facts.ClosedBulkProgress = cleanEOF && c.bulkSpanned.Load()
	facts.ClosedDownloadActivity = cleanEOF && c.bulkActive.Load()
	facts.TLSReplyExcluded = down > 0 && c.excludeTLSReply()
	facts.ClosedPromptDelivery = terminal && !closeFailed && !facts.TLSReplyExcluded && c.promptDelivery(now, up, down)
	facts.Windows = []RouteScopedTCPTransferWindow{window}
	o := &RouteScopedTCPOutcome{actor: c.actor, metadata: c.flow.metadata, flow: c.flow, facts: facts}
	if terminal {
		o.transport, o.terminalReason = c.finalTransport, c.terminalClass(facts)
	} else if up > 0 && down > 0 && elapsed >= time.Second && !c.localReadClosed.Load() {
		o.transport = c.meter.Sample(now)
	}
	if down >= initialResponseBytes && !c.transferIOFailed() {
		if d := time.Duration(c.initialDataElapsed.Load()); d > 0 && d <= now.Sub(c.flow.dialStarted) {
			o.initialDataWait = d
			// Piggyback only on an existing clean terminal. This phase cannot
			// trigger another early window or compete with a sustained transfer.
			if terminal && !closeFailed && down >= payloadResponseBytes {
				if later := time.Duration(c.payloadElapsed.Load()); later > d && later <= now.Sub(c.flow.dialStarted) {
					o.payloadWait = later
				}
			}
		}
	}
	if terminal {
		if !closeFailed && !facts.TLSReplyExcluded && down < initialResponseBytes {
			o.smallBurstWait, o.smallBurstBand = c.captureSmallBurst(now, up, down)
		}
		// A bidirectional reply and a quiet wait serve different purposes.
		// Never turn either into clean-close or completed-download evidence.
		if closeFailed && up > 0 && down > 0 && up <= 256<<10 && down <= 256<<10 && c.peerEOF.Load() &&
			!c.transferIOFailed() && !c.quietRejected.Load() && c.ownsResponseObservation() && c.flow.responseWaiting.Load() != nil {
			o.peerFinishedResponse = c.peerFinishedQUICStream()
		}
		if down == 0 && up > 0 && up <= 4096 && (!closeFailed || c.peerFinishedQUICStream()) {
			o.quietWait = c.quietReadWait(up)
			if o.quietWait > 0 && !closeFailed {
				w := c.responseWrite.Load()
				o.unansweredHello = w != nil && w.helloBytes == up && c.helloStop.Load() == helloPeerReadEnd
				o.unansweredFetch = w != nil && w.fetch && w.bytes == up
			}
			if closeFailed && o.quietWait <= 0 {
				reviews.closePeerNoWait.Add(1)
			}
		}
		if write := c.responseWrite.Load(); write != nil && write.helloBytes == up && down == 0 &&
			!closeFailed && !c.peerEOF.Load() && c.ongoingWrites.Load() == 0 {
			o.responseTimeout = time.Duration(c.responseTimeout.Load())
		}
		if !closeFailed && c.shortExchange.Load() != nil {
			o.shortExchangeElapsed, o.postHelloReply = c.captureShortExchange(now, facts.Selection.RankBasis == "short_connection_exploration")
			if end != nil && end.blocked >= 4*time.Second && end.matches(now, up, down) && !c.transferIOFailed() {
				o.postHelloWait = end.blocked
			}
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
			if o.postHelloWait > 0 {
				reviews.tcpPostHelloWait.Add(1)
			}
			observer.ObserveRouteScopedTCPFlowOutcome(o)
		} else {
			stage = ObservationNativeTerminalCASDeclined
		}
	} else if o.Current() {
		if waiting {
			o.postHelloWait = end.blocked
			reviews.tcpPostHelloPending.Add(1)
		}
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
	firstRead := !c.responseReadOnce.Load() && c.ownsResponseObservation() && c.responseReadOnce.CompareAndSwap(false, true)
	var readStarted time.Time
	if firstRead {
		readStarted = time.Now()
		c.firstReadAt.Store(int64(readStarted.Sub(c.flow.started)) + 1)
	}
	x := c.shortExchange.Load()
	var exchangeRead time.Time
	if x != nil {
		exchangeRead = x.begin(&x.reading)
		if !exchangeRead.IsZero() && c.flow != nil {
			x.readSince.Store(int64(exchangeRead.Sub(c.flow.started)) + 1)
		}
	}
	// A local consumer paused between reads must not charge that time to
	// the remote path. Only time the bounded first burst, never bulk I/O.
	burstRead := exchangeRead
	reading := c.smallBurst.Load()
	if reading != nil {
		if !reading.reading.CompareAndSwap(false, true) {
			c.smallBurst.Store(nil)
			reading = nil
		} else if burstRead.IsZero() {
			burstRead = time.Now()
		}
	}
	n, err := c.Conn.Read(b)
	if n > 0 && (err == nil || errors.Is(err, io.EOF)) {
		if m := c.tlsPhases.Load(); m != nil {
			m.followup(c)
		}
	}
	if firstRead {
		c.endFirstRead()
	}
	if n > 0 {
		if offset := c.download.Load(); offset < scopedFatalAlertSize && (offset != 0 || firstRead && b[0] == 21) {
			c.observeOpeningAlert(uint32(offset), b[:n])
		}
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
	if x != nil && (n > 0 || err != nil && !errors.Is(err, io.EOF)) {
		c.postHelloEnd.Load().cancel()
	}
	if err != nil {
		// AnyTLS uses net.ErrClosed for both session loss and a peer FIN.
		// Observe only its explicit, immutable FIN receipt. Preserve the
		// original return to the relay, including real write failures.
		remoteFIN := err == net.ErrClosed && n == 0 && !c.localReadClosed.Load() && c.anyTLSPeerFIN()
		if errors.Is(err, io.EOF) || remoteFIN {
			if !c.localReadClosed.Load() {
				c.strictEOF.Store(err == io.EOF || remoteFIN)
				c.peerEOF.Store(true)
			}
		} else {
			c.recordReadFailure(n, err)
			if firstRead && n == 0 && !c.localReadClosed.Load() {
				if refusal, ok := err.(interface{ Hysteria2RefusalStream() quic.StreamID }); ok &&
					routeNativeConcrete(err, "github.com/metacubex/mihomo/adapter/outbound", "hysteria2Refusal") {
					c.proxyRefusalStream.Store(uint64(refusal.Hysteria2RefusalStream()) + 1)
				}
			} else if !c.localReadClosed.Load() {
				c.quietRejected.Store(true)
			}
		}
	}
	if firstRead {
		if n == 0 && err != nil {
			c.observeHelloPeerStop(err)
			c.captureResponseTimeout(readStarted, time.Now(), err)
		} else {
			c.captureResponseWaiting(readStarted, time.Now(), n)
		}
	}
	if n > 0 {
		total := c.download.Add(uint64(n))
		if m := c.tlsPhases.Load(); m != nil {
			m.crossing(c, uint64(n), total)
		}
		if burst := c.smallBurst.Load(); burst != nil {
			burst.observe(c, b[:n], total, burstRead, false)
		}
		c.observeBulkRead(n, total)
		c.observeAdapterReturn()
		c.observeProgress(false, false, total)
	}
	if reading != nil {
		reading.reading.Store(false)
	}
	return n, err
}

func (c *routeScopedTCPConn) Write(b []byte) (int, error) {
	var fence routeScopedTCPFirstWriteFence
	if c.actor != nil && c.actor.execution != nil {
		fence, _ = c.actor.execution.permit.(routeScopedTCPFirstWriteFence)
	}
	if fence != nil && fence.RequiresRouteScopedFirstWriteFence() && len(b) != 0 {
		c.firstBusinessOnce.Do(func() { c.firstBusinessAdmitted = c.admitted() })
		if !c.firstBusinessAdmitted {
			return 0, C.ErrScopedExecutionRevoked
		}
	}
	firstWrite := len(b) != 0 && !c.responseWriteOnce.Load() && c.ownsResponseObservation() && c.responseWriteOnce.CompareAndSwap(false, true)
	var helloBytes uint64
	var offered *tlsHelloOffer
	confirmedName := false
	if firstWrite {
		var host string
		if c.flow.backgroundEligible {
			host = c.flow.facts.Resolution.Host
		}
		if offer := singleRecordClientHelloForName(b, host); offer != nil {
			offered = offer
			confirmedName = offer.matchesObservedName && offer.psks == 0
			helloBytes = uint64(len(b))
			if smallBurstOffer(offer) {
				c.smallBurst.Store(&scopedSmallBurst{offer: offer, up: helloBytes, h2: offer.protocols["h2"]})
			}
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
	if c.ongoingWrites.Add(1) != 1 {
		c.quietRejected.Store(true)
	}
	var staged *scopedTLSPhases
	if offered != nil {
		c.openingAlert.Store(alertWriting)
		staged = c.stageTLSPhases(offered, 0)
	}
	hadReply := c.download.Load() != 0
	n, err := c.Conn.Write(b)
	// An encrypted record after a positive reply could be more business
	// data or shutdown. Report the ordering without guessing its contents.
	if hadReply && len(b) > 0 && n == 0 && err != nil {
		c.writeStoppedAfterDown.Store(true)
	}
	if staged != nil {
		if err == nil && n == len(b) && c.ownsCommittedStream() && !c.flow.retired.Load() && !c.localReadClosed.Load() {
			staged.commit()
		} else {
			c.tlsPhases.CompareAndSwap(staged, nil)
		}
	} else if err == nil && n > 0 && n == len(b) && offered == nil {
		if m := c.tlsPhases.Load(); m != nil {
			m.upload(c)
		}
	}
	if helloBytes != 0 {
		c.finishOpeningAlertWrite(err == nil && n == len(b))
	}
	if err != nil || n != len(b) {
		c.ioFailure.Store(scopedIOFailed)
		c.quietRejected.Store(true)
	}
	if !exchangeWrite.IsZero() {
		x.finishWrite(exchangeWrite, time.Now(), b[:n], err, c.flow.responseWaiting.Load())
		if x.rejected.Load() || c.upload.Load()+uint64(n) > 256<<10 {
			c.shortExchange.CompareAndSwap(x, nil)
		}
	}
	if x != nil && (n > 0 || err != nil) {
		c.postHelloEnd.Load().cancel()
	}
	if firstWrite && err == nil && n == len(b) && n > 0 {
		finished := time.Now()
		if !finished.Before(c.flow.started) && finished.Sub(c.flow.started) <= responseStartPromptLimit && c.download.Load() == 0 {
			if confirmedName {
				c.flow.backgroundNameConfirmed.Store(true)
			}
			c.responseWrite.Store(&routeScopedResponseWrite{conn: c, finished: finished, helloBytes: helloBytes, bytes: uint64(n), fetch: helloBytes == 0 && singleFetchWrite(b)})
		}
	}
	if n > 0 {
		total := c.upload.Add(uint64(n))
		if burst := c.smallBurst.Load(); burst != nil && !firstWrite {
			burst.observe(c, b[:n], total, time.Time{}, true)
		}
		if !firstWrite && total <= 4096 && c.flow != nil && c.download.Load() == 0 {
			c.extendQuietWrite(n, total, time.Now())
		}
	}
	c.ongoingWrites.Add(-1)
	if n > 0 {
		c.observeAdapterReturn()
		c.observeProgress(false, false, 0)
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
	if c.download.Load() == 0 {
		c.helloStop.CompareAndSwap(0, helloLocalWriteEnd)
	}
	c.noteOpeningEnd()
	c.observePostHelloEnd()
	if closer, ok := common.Cast[network.WriteCloser](c.Conn); ok {
		err := closer.CloseWrite()
		c.publishPostHelloEnd(err)
		return err
	}
	return c.Close()
}
func (c *routeScopedTCPConn) CloseRead() error {
	c.postHelloEnd.Load().cancel()
	c.endFirstRead()
	c.localReadClosed.Store(true)
	if closer, ok := common.Cast[interface{ CloseRead() error }](c.Conn); ok {
		return closer.CloseRead()
	}
	return c.Close()
}
func (c *routeScopedTCPConn) Close() error {
	c.endFirstRead()
	c.localReadClosed.Store(true)
	c.captureTransport()
	err := c.Conn.Close()
	c.once.Do(func() {
		if err != nil || c.transferIOFailed() {
			c.postHelloEnd.Load().cancel()
		}
		c.observeAdapterReturn()
		if c.flow != nil {
			closed := time.Now()
			c.flow.closedAtMonotonic.Store(&closed)
			c.flow.closedAtUnixMS.Store(closed.UnixMilli())
		}
		c.observeProgress(true, err != nil, 0)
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
