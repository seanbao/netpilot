package tunnel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
)

// RouteSelectionDiagnosticResult is a detached observation of the actual
// selector/apply return. It contains no adapter, matching context or authority.
type RouteSelectionDiagnosticResult struct {
	EventKind                                     string
	OutcomeStage                                  string
	RankBasis                                     string
	RankCandidateSHA256                           string
	CandidateSHA256                               string
	CandidateDirect                               bool
	CandidateDirectionKnown                       bool
	AttemptCount                                  uint32
	AdapterInvoked                                bool
	AdapterInvokedKnown                           bool
	ReturnedConnection                            bool
	ErrorCode                                     string
	AdapterErrorCode                              string
	AdapterErrorKnown                             bool
	GuardCurrentKnown                             bool
	GuardCurrent                                  bool
	GuardStage, GuardPermitStage                  string
	ConnectionClosedKnown, ConnectionClosed       bool
	ObservationAdmittedKnown, ObservationAdmitted bool
	TerminalCapturedKnown, TerminalCaptured       bool
	TerminalPendingKnown, TerminalPending         bool
	TerminalClaimedKnown, TerminalClaimed         bool
	StageAcceptedKnown, StageAccepted             bool
	Reason, PlanReason, PlanStage, ApplyStage     string
	SelectorScoped, MetadataScoped                bool
	OriginalRetained                              bool
	RuleFingerprint, Network                      string
	RuleIndex                                     uint32
	DestinationPort                               uint16
	SourcePort                                    uint16
	Source                                        ruleauthority.Source
	StartedUnixNS, FinishedUnixNS                 int64
	// Original successful apply decision, separate from deferred return timing.
	AdmissionTimingKnown, AdmissionWithinDeadline bool
	AdmissionUnixNS, ValidationDeadlineUnixNS     int64
	AdmissionElapsedNS, ValidationRemainingNS     int64
	// In-process debug observer only; these are not external JSON fields.
	ApplyNativeRefusalPoint, ApplyNativeContextError             string    `json:"-"`
	ApplyNativeDeadlineKnown                                     bool      `json:"-"`
	ApplyNativeDeadlineUnixNS, ApplyNativeObservedUnixNS         int64     `json:"-"`
	ApplyNativeDeadline, ApplyNativeObservedAt                   time.Time `json:"-"`
	ApplyGuardKnown                                              bool      `json:"-"`
	ApplyGuardStage                                              string    `json:"-"`
	ApplyGuardPermitStage                                        string    `json:"-"`
	ApplyGuardLeaseStage                                         string    `json:"-"`
	ApplyGuardTicketStage                                        string    `json:"-"`
	ApplyTicketContextError                                      string    `json:"-"`
	ApplyTicketDeadlineKnown                                     bool      `json:"-"`
	ApplyTicketDeadlineUnixNS, ApplyTicketObservedUnixNS         int64     `json:"-"`
	ApplyTicketDeadline, ApplyTicketObservedAt                   time.Time `json:"-"`
	ApplyCollectionContextPoint, ApplyCollectionContextError     string    `json:"-"`
	ApplyCollectionDeadlineKnown                                 bool      `json:"-"`
	ApplyCollectionDeadlineUnixNS, ApplyCollectionObservedUnixNS int64     `json:"-"`
	ApplyCollectionDeadline, ApplyCollectionObservedAt           time.Time `json:"-"`
}

type routeSelectionDiagnosticObserver struct {
	observe  func(RouteSelectionDiagnosticResult)
	previous *routeSelectionDiagnosticObserver
	retired  atomic.Bool
}

var installedSelectionDiagnosticObserver atomic.Pointer[routeSelectionDiagnosticObserver]

// RouteScopedObservationDiagnosticsEnabled reads only the optional observer
// registration. It samples no clock and performs no authority validation.
func RouteScopedObservationDiagnosticsEnabled() bool {
	observer := installedSelectionDiagnosticObserver.Load()
	return observer != nil && observer.observe != nil && !observer.retired.Load()
}

// Detached results only. These scalars describe the original observation
// path's return; none attests current authority or application completion.
type RouteScopedObservationState struct {
	ConnectionClosedKnown, ConnectionClosed       bool
	ObservationAdmittedKnown, ObservationAdmitted bool
	TerminalCapturedKnown, TerminalCaptured       bool
	TerminalPendingKnown, TerminalPending         bool
	TerminalClaimedKnown, TerminalClaimed         bool
	StageAcceptedKnown, StageAccepted             bool
	StartedUnixNS, FinishedUnixNS                 int64
	ErrorCode                                     string
}

type RouteScopedObservationStage uint8

const (
	ObservationNativeFlowInitialGuardDeclined RouteScopedObservationStage = iota
	ObservationNativeFlowAdmitted
	ObservationNativeFlowRetryRetained
	ObservationNativeFlowRetryDeclined
	ObservationNativeFlowAdmissionExpired
	ObservationNativeFlowAdmissionBusy
	ObservationNativeFlowObserverMissing
	ObservationNativeFlowActorDeclined
	ObservationNativeFlowNativeDeclined
	ObservationNativeFlowObserverDeclined
	ObservationNativeCloseNoFlow
	ObservationNativeCloseAdmissionDeclined
	ObservationNativeCloseWindowBusy
	ObservationNativeCloseReturn
	ObservationNativeTerminalAlreadyCaptured
	ObservationNativeTerminalClockDeclined
	ObservationNativeTerminalCountersDeclined
	ObservationNativeTerminalObserverMissing
	ObservationNativeTerminalCASDeclined
	ObservationNativeTerminalDispatched
	ObservationMobileFlowSessionDeclined
	ObservationMobileFlowNativeDeclined
	ObservationMobileFlowHealthMissing
	ObservationMobileFlowPermitDeclined
	ObservationMobileFlowLaneMissing
	ObservationMobileFlowQueryDeclined
	ObservationMobileFlowLockBusy
	ObservationMobileFlowCapacityFull
	ObservationMobileFlowSlotFull
	ObservationMobileFlowCoreDeclined
	ObservationMobileCoreFlowAdmitted
	ObservationMobileTerminalSettled
	ObservationMobileTerminalExpired
	ObservationMobileTerminalClaimDeclined
	ObservationMobileTerminalClaimed
	ObservationMobileOutcomeGuardDeclined
	ObservationMobileOutcomeQueueBusy
	ObservationMobileOutcomeQueueFull
	ObservationMobileOutcomeEnqueued
	ObservationMobileTerminalIngestFirstReturn
)

func routeSelectionDiagnosticObservationStage(stage RouteScopedObservationStage) string {
	stages := [...]string{
		"native_flow_initial_guard_declined", "native_flow_admitted", "native_flow_retry_retained", "native_flow_retry_declined",
		"native_flow_admission_expired", "native_flow_admission_busy", "native_flow_observer_missing", "native_flow_actor_declined", "native_flow_native_declined", "native_flow_observer_declined",
		"native_close_no_flow", "native_close_admission_declined", "native_close_window_busy", "native_close_return",
		"native_terminal_already_captured", "native_terminal_clock_declined", "native_terminal_counters_declined", "native_terminal_observer_missing", "native_terminal_cas_declined", "native_terminal_dispatched",
		"mobile_flow_session_declined", "mobile_flow_native_declined", "mobile_flow_health_missing", "mobile_flow_permit_declined", "mobile_flow_lane_missing", "mobile_flow_query_declined", "mobile_flow_lock_busy", "mobile_flow_capacity_full", "mobile_flow_slot_full", "mobile_flow_core_declined", "mobile_core_flow_admitted",
		"mobile_terminal_settled", "mobile_terminal_expired", "mobile_terminal_claim_declined", "mobile_terminal_claimed",
		"mobile_outcome_guard_declined", "mobile_outcome_queue_busy", "mobile_outcome_queue_full", "mobile_outcome_enqueued",
		"mobile_terminal_ingest_first_return",
	}
	if int(stage) >= len(stages) {
		return "unspecified"
	}
	return stages[stage]
}

// PublishObservationDiagnostic uses only the flow's already captured scalars.
// It neither validates nor claims the flow. The optional callback must remain
// bounded, memory-only and nonblocking, just like selection diagnostics.
func (f *RouteScopedTCPFlow) PublishObservationDiagnostic(stage RouteScopedObservationStage, state RouteScopedObservationState) {
	observer := installedSelectionDiagnosticObserver.Load()
	if observer == nil || observer.observe == nil || observer.retired.Load() || f == nil {
		return
	}
	observer.publishScopedObservation(f.metadata, f.actor, f.facts.Resolution, f.facts.CandidateIdentity, stage, state)
}

func (observer *routeSelectionDiagnosticObserver) publishScopedObservation(metadata *C.Metadata, actor *routeScopedProxy, resolution RouteResolution, candidate string, stage RouteScopedObservationStage, state RouteScopedObservationState) {
	if observer == nil || observer.observe == nil || observer.retired.Load() {
		return
	}
	defer func() { _ = recover() }()
	now := time.Now().UnixNano()
	result := RouteSelectionDiagnosticResult{
		EventKind: "scoped_observation_return", OutcomeStage: routeSelectionDiagnosticObservationStage(stage),
		RuleFingerprint: resolution.RuleFingerprint, RuleIndex: resolution.RuleIndex,
		Network: resolution.Network, DestinationPort: resolution.DestinationPort, Source: resolution.AuthoritySource,
		CandidateSHA256: routeSelectionDiagnosticCandidateHash(candidate), SelectorScoped: actor != nil,
		StartedUnixNS: now, FinishedUnixNS: now,
		ConnectionClosedKnown: state.ConnectionClosedKnown, ConnectionClosed: state.ConnectionClosed,
		ObservationAdmittedKnown: state.ObservationAdmittedKnown, ObservationAdmitted: state.ObservationAdmitted,
		TerminalCapturedKnown: state.TerminalCapturedKnown, TerminalCaptured: state.TerminalCaptured,
		TerminalPendingKnown: state.TerminalPendingKnown, TerminalPending: state.TerminalPending,
		TerminalClaimedKnown: state.TerminalClaimedKnown, TerminalClaimed: state.TerminalClaimed,
		StageAcceptedKnown: state.StageAcceptedKnown, StageAccepted: state.StageAccepted,
	}
	if stage == ObservationMobileTerminalIngestFirstReturn {
		if state.StartedUnixNS > 0 && state.FinishedUnixNS >= state.StartedUnixNS {
			result.StartedUnixNS, result.FinishedUnixNS = state.StartedUnixNS, state.FinishedUnixNS
		}
		switch state.ErrorCode {
		case "", "context_cancelled", "context_deadline", "core_learning_unavailable", "other":
			result.ErrorCode = state.ErrorCode
		default:
			result.ErrorCode = "other"
		}
	}
	if metadata != nil {
		result.SourcePort, result.DestinationPort = metadata.SrcPort, metadata.DstPort
		result.MetadataScoped = metadata.RouteScopedExecution != nil
	}
	if actor != nil {
		routeSelectionDiagnosticRank(&result, actor)
	}
	observer.observe(result)
}

// SetRouteSelectionDiagnosticObserver installs optional bounded, memory-only
// diagnostics. The returned function restores the prior observer only while
// this exact registration still owns the slot. Observers must not do I/O or
// call Current, rematch, reserve, apply, or change any routing state.
func SetRouteSelectionDiagnosticObserver(observe func(RouteSelectionDiagnosticResult)) func() {
	next := &routeSelectionDiagnosticObserver{observe: observe}
	for {
		next.previous = installedSelectionDiagnosticObserver.Load()
		if installedSelectionDiagnosticObserver.CompareAndSwap(next.previous, next) {
			break
		}
	}
	return func() {
		next.retired.Store(true)
		previous := next.previous
		for previous != nil && previous.retired.Load() {
			previous = previous.previous
		}
		installedSelectionDiagnosticObserver.CompareAndSwap(next, previous)
		// A predecessor may retire between the scan and restoring CAS. Prune
		// only retired installed heads, never a live successor registration.
		for {
			head := installedSelectionDiagnosticObserver.Load()
			if head == nil || !head.retired.Load() {
				return
			}
			previous = head.previous
			for previous != nil && previous.retired.Load() {
				previous = previous.previous
			}
			installedSelectionDiagnosticObserver.CompareAndSwap(head, previous)
		}
	}
}

func (observer *routeSelectionDiagnosticObserver) publish(metadata *C.Metadata, resolution RouteResolution, selection RouteResolutionSelection, reason string, selected, original C.Proxy, started time.Time) {
	observer.publishWithApplyStage(metadata, resolution, selection, reason, "", selected, original, started)
}

func (observer *routeSelectionDiagnosticObserver) publishWithApplyStage(metadata *C.Metadata, resolution RouteResolution, selection RouteResolutionSelection, reason, applyStage string, selected, original C.Proxy, started time.Time) {
	observer.publishWithApplyTiming(metadata, resolution, selection, reason, applyStage, selected, original, started, nil)
}

func (observer *routeSelectionDiagnosticObserver) publishWithApplyTiming(metadata *C.Metadata, resolution RouteResolution, selection RouteResolutionSelection, reason, applyStage string, selected, original C.Proxy, started time.Time, timing *routeScopedApplyTiming) {
	if observer == nil || observer.observe == nil || observer.retired.Load() {
		return
	}
	sourcePort := uint16(0)
	if metadata != nil {
		sourcePort = metadata.SrcPort
	}
	result := RouteSelectionDiagnosticResult{
		EventKind: "selection_return",
		Reason:    routeSelectionDiagnosticCode(reason), PlanReason: routeSelectionDiagnosticCode(selection.DiagnosticReason),
		PlanStage: routeSelectionDiagnosticCode(selection.DiagnosticStage), ApplyStage: routeSelectionDiagnosticApplyStage(applyStage),
		SelectorScoped: selection.ScopedExecution != nil, MetadataScoped: metadata != nil && metadata.RouteScopedExecution != nil,
		OriginalRetained: selected == original, RuleFingerprint: resolution.RuleFingerprint, RuleIndex: resolution.RuleIndex,
		Network: resolution.Network, DestinationPort: resolution.DestinationPort, SourcePort: sourcePort, Source: resolution.AuthoritySource,
		StartedUnixNS: started.UnixNano(), FinishedUnixNS: time.Now().UnixNano(),
	}
	if timing != nil && timing.guardKnown {
		result.ApplyGuardKnown = true
		result.ApplyGuardStage = routeSelectionDiagnosticGuardStage(timing.guard.stage)
		result.ApplyGuardPermitStage = routeSelectionDiagnosticPermitStage(timing.guard.permitStage)
		result.ApplyGuardLeaseStage = routeSelectionDiagnosticLeaseStage(timing.guard.leaseStage)
		result.ApplyGuardTicketStage = routeSelectionDiagnosticTicketStage(timing.guard.ticketStage)
		result.ApplyTicketContextError = routeSelectionDiagnosticTicketContextError(timing.guard.ticketContextError)
		result.ApplyTicketDeadlineKnown = timing.guard.ticketDeadlineKnown
		result.ApplyTicketDeadline, result.ApplyTicketObservedAt = timing.guard.ticketDeadline, timing.guard.ticketObservedAt
		if result.ApplyTicketDeadlineKnown {
			result.ApplyTicketDeadlineUnixNS = result.ApplyTicketDeadline.UnixNano()
		}
		if !result.ApplyTicketObservedAt.IsZero() {
			result.ApplyTicketObservedUnixNS = result.ApplyTicketObservedAt.UnixNano()
		}
		result.ApplyCollectionContextPoint = routeSelectionDiagnosticCollectionPoint(timing.guard.collectionContextPoint)
		result.ApplyCollectionContextError = routeSelectionDiagnosticTicketContextError(timing.guard.collectionContextError)
		result.ApplyCollectionDeadlineKnown = timing.guard.collectionDeadlineKnown
		result.ApplyCollectionDeadline, result.ApplyCollectionObservedAt = timing.guard.collectionDeadline, timing.guard.collectionObservedAt
		if result.ApplyCollectionDeadlineKnown {
			result.ApplyCollectionDeadlineUnixNS = result.ApplyCollectionDeadline.UnixNano()
		}
		if !result.ApplyCollectionObservedAt.IsZero() {
			result.ApplyCollectionObservedUnixNS = result.ApplyCollectionObservedAt.UnixNano()
		}
	}
	if timing != nil {
		observation := timing.refusal
		if observation.errorCode == "" {
			observation = timing.guard.nativeRefusal
		}
		result.ApplyNativeRefusalPoint = routeSelectionDiagnosticNativeRefusalPoint(observation.point)
		result.ApplyNativeContextError = routeSelectionDiagnosticNativeContextError(observation.errorCode)
		result.ApplyNativeDeadlineKnown = observation.deadlineKnown
		result.ApplyNativeDeadline, result.ApplyNativeObservedAt = observation.deadline, observation.observedAt
		if result.ApplyNativeDeadlineKnown {
			result.ApplyNativeDeadlineUnixNS = result.ApplyNativeDeadline.UnixNano()
		}
		if !result.ApplyNativeObservedAt.IsZero() {
			result.ApplyNativeObservedUnixNS = result.ApplyNativeObservedAt.UnixNano()
		}
	}
	if timing != nil && !timing.admittedAt.IsZero() && !timing.deadline.IsZero() {
		result.AdmissionTimingKnown = true
		result.AdmissionWithinDeadline = timing.admittedAt.Before(timing.deadline)
		result.AdmissionUnixNS, result.ValidationDeadlineUnixNS = timing.admittedAt.UnixNano(), timing.deadline.UnixNano()
		result.AdmissionElapsedNS = timing.admittedAt.Sub(started).Nanoseconds()
		result.ValidationRemainingNS = timing.deadline.Sub(timing.admittedAt).Nanoseconds()
	}
	if selection.ScopedExecution != nil {
		routeSelectionDiagnosticRank(&result, selection.ScopedExecution.actor)
	}
	observer.observe(result)
}

// Closed literals only; this mapper cannot echo metadata, names, errors or a
// capability reference. It formats nothing and invokes no authority guard.
func routeSelectionDiagnosticApplyStage(stage string) string {
	switch stage {
	case "", "scoped_apply_primary_identity", "scoped_apply_primary_context_metadata", "scoped_apply_primary_ticket", "scoped_apply_primary_execution", "scoped_apply_primary_target",
		"scoped_apply_sequence_identity", "scoped_apply_sequence_context_metadata", "scoped_apply_sequence_ticket", "scoped_apply_sequence_execution", "scoped_apply_sequence_target",
		"scoped_apply_trial_identity", "scoped_apply_trial_context_metadata", "scoped_apply_trial_ticket", "scoped_apply_trial_execution", "scoped_apply_trial_target",
		"scoped_apply_trial_permit", "scoped_apply_primary_consume", "scoped_apply_sequence_consume", "scoped_apply_trial_consume", "scoped_apply_applied":
		return stage
	default:
		return "unspecified"
	}
}

func routeScopedApplyActorStage(lane, reason string) string {
	switch lane {
	case "primary":
		switch reason {
		case "context_metadata":
			return "scoped_apply_primary_context_metadata"
		case "ticket":
			return "scoped_apply_primary_ticket"
		case "execution":
			return "scoped_apply_primary_execution"
		case "target":
			return "scoped_apply_primary_target"
		}
	case "sequence":
		switch reason {
		case "context_metadata":
			return "scoped_apply_sequence_context_metadata"
		case "ticket":
			return "scoped_apply_sequence_ticket"
		case "execution":
			return "scoped_apply_sequence_execution"
		case "target":
			return "scoped_apply_sequence_target"
		}
	case "trial":
		switch reason {
		case "context_metadata":
			return "scoped_apply_trial_context_metadata"
		case "ticket":
			return "scoped_apply_trial_ticket"
		case "execution":
			return "scoped_apply_trial_execution"
		case "target":
			return "scoped_apply_trial_target"
		}
	}
	return "unspecified"
}

// Post-return only. Diagnostics never ask Current, repeat a selector/dial,
// inspect proxy names, read error text, or change the original return values.
// No caller uses this helper unless an observer was present at call entry.
const (
	diagnosticScopedSelectOccurrence uint8 = iota
	diagnosticScopedSelectPrepare
	diagnosticScopedSelectRule
	diagnosticScopedSelectTarget
	diagnosticScopedSelectNetwork
	diagnosticScopedSelectResolve
	diagnosticScopedSelectActor
	diagnosticScopedSelectQualified
	diagnosticScopedSelectPanic
	diagnosticScopedSelectContext
	diagnosticScopedSelectActive
	diagnosticScopedSelectMetadata
	diagnosticScopedSelectResolution
	diagnosticScopedSelectLocal
	diagnosticScopedSelectRoot
	diagnosticScopedSelectSource
)

func routeSelectionDiagnosticSelectStage(stage uint8) string {
	stages := [...]string{"select_occurrence", "select_prepare", "select_rule", "select_target", "select_network", "select_resolve", "select_actor", "select_qualified", "select_panic", "select_context", "select_active", "select_metadata", "select_resolution", "select_local", "select_root", "select_source"}
	if int(stage) >= len(stages) {
		return "unspecified"
	}
	return stages[stage]
}

// The original candidate call has returned. No predicate is rerun here.
func (observer *routeSelectionDiagnosticObserver) publishScopedSelect(r RouteResolution, e *RouteScopedExecution, started time.Time, stage uint8, qualified bool, guard routeScopedCurrentDiagnostic, err error) {
	defer func() { _ = recover() }()
	if observer == nil || observer.observe == nil || observer.retired.Load() {
		return
	}
	result := RouteSelectionDiagnosticResult{EventKind: "scoped_select_return", OutcomeStage: routeSelectionDiagnosticSelectStage(stage),
		RuleFingerprint: r.RuleFingerprint, RuleIndex: r.RuleIndex, Network: r.Network, DestinationPort: r.DestinationPort, Source: r.AuthoritySource,
		StartedUnixNS: started.UnixNano(), FinishedUnixNS: time.Now().UnixNano(), StageAcceptedKnown: true, StageAccepted: qualified,
		SelectorScoped: qualified, GuardCurrentKnown: guard.permitCurrentKnown, GuardCurrent: guard.permitCurrent,
		ErrorCode: routeSelectionDiagnosticSelectError(err)}
	if guard.stage != "" || guard.permitCurrentKnown {
		result.GuardStage = routeSelectionDiagnosticGuardStage(guard.stage)
	}
	result.GuardPermitStage = routeSelectionDiagnosticPermitStage(guard.permitStage)
	if n := r.nativeRuleContext; n != nil && n.metadata != nil {
		result.SourcePort, result.DestinationPort = n.metadata.SrcPort, n.metadata.DstPort
		result.MetadataScoped = n.metadata.RouteScopedExecution != nil
	}
	if e != nil {
		result.CandidateSHA256 = routeSelectionDiagnosticCandidateHash(e.candidateIdentity)
		result.CandidateDirectionKnown = e.direction == "direct" || e.direction == "proxy"
		result.CandidateDirect = e.direction == "direct"
	}
	observer.observe(result)
}

func routeSelectionDiagnosticSelectError(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrRouteAuthorityChanged):
		return "native_authority_changed"
	case errors.Is(err, ErrRouteAuthorityUnknown):
		return "native_authority_unknown"
	case errors.Is(err, ErrRouteAuthorityCapacity):
		return "native_authority_capacity"
	case errors.Is(err, ErrRouteNativeBranchUnsupported):
		return "native_branch_unsupported"
	case errors.Is(err, C.ErrScopedExecutionRevoked):
		return "scoped_execution_revoked"
	case errors.Is(err, context.Canceled):
		return "context_cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context_deadline"
	default:
		return "unspecified"
	}
}

func (observer *routeSelectionDiagnosticObserver) publishScopedDial(kind string, metadata *C.Metadata, actor *routeScopedProxy, started time.Time, stage uint8, count uint32, adapterInvoked, adapterKnown, returned, currentKnown, current bool, err error, adapterErr error, adapterErrorKnown bool) {
	observer.publishScopedDialWithGuard(kind, metadata, actor, started, stage, count, adapterInvoked, adapterKnown, returned, currentKnown, current, err, adapterErr, adapterErrorKnown, nil)
}

func (observer *routeSelectionDiagnosticObserver) publishScopedDialWithGuard(kind string, metadata *C.Metadata, actor *routeScopedProxy, started time.Time, stage uint8, count uint32, adapterInvoked, adapterKnown, returned, currentKnown, current bool, err error, adapterErr error, adapterErrorKnown bool, guard *routeScopedCurrentDiagnostic) {
	defer func() { _ = recover() }()
	if observer == nil || observer.observe == nil || observer.retired.Load() {
		return
	}
	result := RouteSelectionDiagnosticResult{EventKind: kind, OutcomeStage: routeSelectionDiagnosticDialStage(stage), AttemptCount: count,
		AdapterInvoked: adapterInvoked, AdapterInvokedKnown: adapterKnown, ReturnedConnection: returned,
		GuardCurrentKnown: currentKnown, GuardCurrent: current, ErrorCode: routeSelectionDiagnosticDialError(err),
		StartedUnixNS: started.UnixNano(), FinishedUnixNS: time.Now().UnixNano()}
	if guard != nil {
		result.GuardStage = routeSelectionDiagnosticGuardStage(guard.stage)
		result.GuardPermitStage = routeSelectionDiagnosticPermitStage(guard.permitStage)
	}
	result.AdapterErrorKnown = adapterErrorKnown
	if adapterErrorKnown {
		result.AdapterErrorCode = routeSelectionDiagnosticDialError(adapterErr)
	}
	if metadata != nil {
		result.SourcePort, result.DestinationPort = metadata.SrcPort, metadata.DstPort
		result.MetadataScoped = metadata.RouteScopedExecution != nil
	}
	if actor != nil {
		result.SelectorScoped = true
		result.RuleFingerprint, result.RuleIndex, result.Network, result.Source = actor.resolution.RuleFingerprint, actor.resolution.RuleIndex, actor.resolution.Network, actor.resolution.AuthoritySource
		if metadata == nil {
			result.DestinationPort = actor.resolution.DestinationPort
		}
		routeSelectionDiagnosticRank(&result, actor)
	}
	observer.observe(result)
}

func (observer *routeSelectionDiagnosticObserver) publishScopedPreRelay(metadata *C.Metadata, actor *routeScopedProxy, afterHandshake bool, diagnostic routeScopedCurrentDiagnostic, err error) {
	defer func() { _ = recover() }() // A passive observer cannot alter the guard.
	if observer == nil || observer.observe == nil || observer.retired.Load() {
		return
	}
	stage := "pre_relay_before_handshake"
	if afterHandshake {
		stage = "pre_relay_after_handshake"
	}
	result := RouteSelectionDiagnosticResult{EventKind: "scoped_pre_relay_guard_return", OutcomeStage: stage,
		GuardCurrentKnown: true, GuardCurrent: err == nil, ErrorCode: routeSelectionDiagnosticDialError(err),
		GuardStage: routeSelectionDiagnosticGuardStage(diagnostic.stage), GuardPermitStage: routeSelectionDiagnosticPermitStage(diagnostic.permitStage)}
	if metadata != nil {
		result.SourcePort, result.DestinationPort = metadata.SrcPort, metadata.DstPort
		result.MetadataScoped = metadata.RouteScopedExecution != nil
	}
	if actor != nil {
		result.SelectorScoped = true
		result.RuleFingerprint, result.RuleIndex, result.Network, result.Source = actor.resolution.RuleFingerprint, actor.resolution.RuleIndex, actor.resolution.Network, actor.resolution.AuthoritySource
		routeSelectionDiagnosticRank(&result, actor)
	}
	observer.observe(result)
}

// These are detached results of checks already executed by the trial path.
// A trial permit's Current is not an actor guard. Only the last original
// candidate.current call may populate guardKnown/guardCurrent and guard.
type routeScopedTrialDiagnostic struct {
	stage                    string
	accepted                 bool
	guardKnown, guardCurrent bool
	guard                    routeScopedCurrentDiagnostic
}

func routeScopedTrialCandidateCurrent(actor *routeScopedProxy, ctx context.Context, metadata *C.Metadata, diagnostic *routeScopedTrialDiagnostic) bool {
	if diagnostic == nil {
		return actor.allocationCurrent(ctx, metadata)
	}
	diagnostic.guard = routeScopedCurrentDiagnostic{}
	diagnostic.guardKnown = true
	diagnostic.guardCurrent = actor.allocationCurrentWithDiagnostic(ctx, metadata, nil, &diagnostic.guard)
	return diagnostic.guardCurrent
}

func (observer *routeSelectionDiagnosticObserver) publishScopedTrialPrepare(baseline, candidate *RouteScopedSelection, diagnostic routeScopedTrialDiagnostic) {
	var metadata *C.Metadata
	var original, actualCandidate *routeScopedProxy
	if baseline != nil {
		original = baseline.actor
		if baseline.occurrence != nil {
			metadata = baseline.occurrence.metadata
		}
	}
	if candidate != nil {
		actualCandidate = candidate.actor
	}
	observer.publishScopedTrial("scoped_trial_prepare_return", metadata, original, actualCandidate, diagnostic)
}

func (observer *routeSelectionDiagnosticObserver) publishScopedTrial(kind string, metadata *C.Metadata, original, candidate *routeScopedProxy, diagnostic routeScopedTrialDiagnostic) {
	defer func() { _ = recover() }() // Observation must not change the original result.
	if observer == nil || observer.observe == nil || observer.retired.Load() {
		return
	}
	result := RouteSelectionDiagnosticResult{EventKind: kind, OutcomeStage: routeSelectionDiagnosticTrialStage(kind, diagnostic.stage),
		StageAcceptedKnown: true, StageAccepted: diagnostic.accepted,
		GuardCurrentKnown: diagnostic.guardKnown, GuardCurrent: diagnostic.guardCurrent}
	// No extra clock read on the routing path. Zero means the event's clock
	// was not sampled, not that it happened at a fabricated capture boundary.
	if diagnostic.guardKnown {
		result.GuardStage = routeSelectionDiagnosticGuardStage(diagnostic.guard.stage)
		result.GuardPermitStage = routeSelectionDiagnosticPermitStage(diagnostic.guard.permitStage)
	}
	if metadata != nil {
		result.SourcePort, result.DestinationPort = metadata.SrcPort, metadata.DstPort
		result.MetadataScoped = metadata.RouteScopedExecution != nil
	}
	if original != nil {
		result.SelectorScoped = true
		result.RuleFingerprint, result.RuleIndex, result.Network, result.Source = original.resolution.RuleFingerprint, original.resolution.RuleIndex, original.resolution.Network, original.resolution.AuthoritySource
		routeSelectionDiagnosticRank(&result, original)
	}
	// An absent candidate must not borrow the original actor's candidate facts.
	result.CandidateSHA256, result.CandidateDirectionKnown, result.CandidateDirect = "", false, false
	if candidate != nil && candidate.execution != nil {
		result.CandidateSHA256 = routeSelectionDiagnosticCandidateHash(candidate.execution.candidateIdentity)
		result.CandidateDirectionKnown = candidate.execution.direction == "direct" || candidate.execution.direction == "proxy"
		result.CandidateDirect = candidate.execution.direction == "direct"
	}
	observer.observe(result)
}

func routeSelectionDiagnosticTrialStage(kind, stage string) string {
	if kind == "scoped_trial_prepare_return" {
		switch stage {
		case "trial_prepare_context_missing", "trial_prepare_context_done", "trial_prepare_baseline_missing", "trial_prepare_candidate_missing",
			"trial_prepare_same_selection", "trial_prepare_permit_missing", "trial_prepare_permit_not_current", "trial_prepare_baseline_actor_missing",
			"trial_prepare_candidate_actor_missing", "trial_prepare_occurrence_missing", "trial_prepare_occurrence_mismatch", "trial_prepare_occurrence_inactive",
			"trial_prepare_baseline_consumed", "trial_prepare_candidate_consumed", "trial_prepare_candidate_has_trial", "trial_prepare_baseline_identity_mismatch",
			"trial_prepare_candidate_identity_mismatch", "trial_prepare_permit_mismatch", "trial_prepare_resolution_mismatch", "trial_prepare_candidate_not_current",
			"trial_prepare_timeout_below_min", "trial_prepare_timeout_above_max", "trial_prepare_accepted":
			return stage
		}
	} else if kind == "scoped_trial_dial_gate_return" {
		switch stage {
		case "trial_gate_candidate_absent", "trial_gate_permit_absent", "trial_gate_permit_not_current", "trial_gate_candidate_not_current",
			"trial_gate_reserve_declined", "trial_gate_post_reserve_permit_not_current", "trial_gate_post_reserve_candidate_not_current", "trial_gate_candidate_activated":
			return stage
		}
	}
	return ""
}

func routeSelectionDiagnosticGuardStage(value string) string {
	switch value {
	case "":
		return "accepted"
	case "actor_identity", "proxy_context_metadata", "proxy_context_final", "proxy_ticket", "proxy_target", "execution_input", "execution_source",
		"execution_permit_initial", "execution_root", "execution_small_binding", "execution_baseline_chain", "execution_candidate_chain",
		"execution_baseline_resolve", "execution_candidate_resolve", "execution_permit_final", "execution_final_source", "execution_final_context", "execution_panic",
		"prepare_panic", "prepare_network", "prepare_udp_observer", "prepare_capture", "prepare_permit", "prepare_root_index", "prepare_root_scope", "prepare_root_identity",
		"prepare_baseline_chain", "prepare_candidate_index", "prepare_candidate_root", "prepare_candidate_member", "prepare_candidate_override", "prepare_candidate_chain",
		"prepare_baseline_resolve", "prepare_candidate_resolve", "prepare_direct_tfo", "prepare_direction", "prepare_member_index":
		return value
	default:
		return "unspecified"
	}
}

func routeSelectionDiagnosticPermitStage(value string) string {
	switch value {
	case "", "permit_missing", "permit_facts_mismatch", "permit_panic":
		return value
	}
	closed := routeSelectionDiagnosticCode(value)
	if strings.HasPrefix(closed, "scoped_current_") || strings.HasPrefix(closed, "scoped_cohort_current_") {
		return closed
	}
	return "unspecified"
}

func routeSelectionDiagnosticRank(result *RouteSelectionDiagnosticResult, actor *routeScopedProxy) {
	if actor == nil || actor.execution == nil {
		return
	}
	result.RankBasis = routeSelectionDiagnosticRankBasis(actor.selectionFacts.RankBasis)
	result.RankCandidateSHA256 = routeSelectionDiagnosticCandidateHash(actor.selectionFacts.RankSelectedCandidateIdentity)
	result.CandidateSHA256 = routeSelectionDiagnosticCandidateHash(actor.execution.candidateIdentity)
	result.CandidateDirectionKnown = actor.execution.direction == "direct" || actor.execution.direction == "proxy"
	result.CandidateDirect = actor.execution.direction == "direct"
}

func routeSelectionDiagnosticCandidateHash(identity string) string {
	if identity == "" || len(identity) > 4096 {
		return ""
	}
	if routeNativeHash(identity) {
		return identity
	}
	sum := sha256.Sum256([]byte("route-selection-diagnostic-candidate-v1\x00" + identity))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func routeSelectionDiagnosticRankBasis(value string) string {
	switch value {
	case "", "fixed_path", "only_eligible_path", "highest_weighted_score", "preference_tie_break", "previous_plan_hysteresis",
		"original_rule_preferred", "short_connection_exploration", "post_hello_reply_preferred", "interaction_history_preferred", "target_transfer_preferred", "transfer_consistency_preferred", "transfer_baseline_retained", "transfer_trial_collecting", "transfer_baseline_collecting", "transfer_trial_ended":
		return value
	default:
		return "unspecified"
	}
}

const (
	diagnosticActorInitialGuard uint8 = iota
	diagnosticActorTouchGuard
	diagnosticActorReplayGuard
	diagnosticActorPostAdapterGuard
	diagnosticActorInternalBudget
	diagnosticActorReturnError
	diagnosticActorAdapterError
	diagnosticActorNoConnection
	diagnosticActorConnection
	diagnosticWholeInitialAdmission
	diagnosticWholeSequenceCapacity
	diagnosticWholeFixedMetadata
	diagnosticWholeAttemptAdmission
	diagnosticWholeAttemptTerminal
	diagnosticWholeFinalAdmission
	diagnosticWholeTrialWrapper
	diagnosticWholeConnection
	diagnosticWholeReturnedError
	diagnosticWholeAttemptsExhausted
)

func routeSelectionDiagnosticDialStage(stage uint8) string {
	switch stage {
	case diagnosticActorInitialGuard:
		return "actor_initial_guard_declined"
	case diagnosticActorTouchGuard:
		return "actor_touch_guard_declined"
	case diagnosticActorReplayGuard:
		return "actor_attempt_replay_declined"
	case diagnosticActorPostAdapterGuard:
		return "actor_post_adapter_guard_declined"
	case diagnosticActorInternalBudget:
		return "actor_internal_attempt_budget"
	case diagnosticActorReturnError:
		return "actor_adapter_return_error"
	case diagnosticActorAdapterError:
		return "actor_adapter_error"
	case diagnosticActorNoConnection:
		return "actor_adapter_no_connection"
	case diagnosticActorConnection:
		return "actor_returned_connection"
	case diagnosticWholeInitialAdmission:
		return "whole_initial_admission_declined"
	case diagnosticWholeSequenceCapacity:
		return "whole_sequence_capacity_declined"
	case diagnosticWholeFixedMetadata:
		return "whole_fixed_metadata_declined"
	case diagnosticWholeAttemptAdmission:
		return "whole_attempt_admission_declined"
	case diagnosticWholeAttemptTerminal:
		return "whole_attempt_terminal"
	case diagnosticWholeFinalAdmission:
		return "whole_final_admission_declined"
	case diagnosticWholeTrialWrapper:
		return "whole_trial_wrapper_declined"
	case diagnosticWholeConnection:
		return "whole_returned_connection"
	case diagnosticWholeReturnedError:
		return "whole_returned_connection_error"
	case diagnosticWholeAttemptsExhausted:
		return "whole_attempts_exhausted"
	default:
		return "unspecified"
	}
}

func routeSelectionDiagnosticDialError(err error) string {
	switch {
	case errors.Is(err, errRouteScopedTCPReturnedConnection):
		return "returned_connection"
	case errors.Is(err, C.ErrScopedExecutionRevoked):
		return "scoped_execution_revoked"
	case errors.Is(err, C.ErrTransferPathChanged):
		return "transfer_path_changed"
	case errors.Is(err, errRouteScopedTCPAttemptBudget):
		return "attempt_budget"
	default:
		return routeAttemptFailureKind(err)
	}
}

// Debugln publishes an event even when its console output is disabled. Gate
// before formatting/publication so ordinary ERROR mode adds no log traffic.
func routeSelectionDiagnosticsEnabled() bool { return log.Level() == log.DEBUG }

func logRouteSelectionDiagnostic(metadata *C.Metadata, resolution RouteResolution, selection RouteResolutionSelection, reason string, selected C.Proxy) {
	if !routeSelectionDiagnosticsEnabled() {
		return
	}
	selectedName := ""
	if selected != nil {
		selectedName = selected.Name()
	}
	sourcePort := uint16(0)
	if metadata != nil {
		sourcePort = metadata.SrcPort
	}
	log.Debugln("[NetPilotRouteSelection] reason=%s plan_reason=%s kind=%s mode=%s rule_type=%s original_adapter=%q selected_adapter=%q host=%q destination_ip=%q destination_port=%d source_port=%d network=%s generation=%d target_scope_epoch=%d target_epoch=%d",
		routeSelectionDiagnosticCode(reason), routeSelectionDiagnosticCode(selection.DiagnosticReason),
		routeSelectionDiagnosticText(string(resolution.Kind), 32), routeSelectionDiagnosticText(resolution.Mode, 16),
		routeSelectionDiagnosticText(resolution.RuleType, 32), routeSelectionDiagnosticText(resolution.OriginalAdapter, 128),
		routeSelectionDiagnosticText(selectedName, 128), routeSelectionDiagnosticHost(resolution.Host),
		routeSelectionDiagnosticIP(resolution.DestinationIP), resolution.DestinationPort, sourcePort,
		routeSelectionDiagnosticText(resolution.Network, 16), selection.SnapshotGeneration, selection.TargetScopeEpoch, selection.TargetEpoch)
}

func routeSelectionDiagnosticCode(value string) string {
	switch value {
	case "scoped_target_prepare_context_missing", "scoped_target_prepare_context_done", "scoped_target_prepare_learner_current",
		"scoped_target_prepare_admission_current", "scoped_target_prepare_key_invalid", "scoped_target_prepare_lease_current",
		"scoped_target_prepare_candidate_chain_count", "scoped_target_prepare_original_candidate_missing", "scoped_target_prepare_chain_capture",
		"scoped_target_prepare_chain_candidate_missing", "scoped_target_prepare_chain_candidate_duplicate", "scoped_target_prepare_rank_prepare",
		"scoped_target_prepare_target_match_key", "scoped_target_prepare_comparison_view_missing", "scoped_target_prepare_comparison_transfer_missing",
		"scoped_target_prepare_comparison_fence_missing", "scoped_target_prepare_comparison_write_current", "scoped_target_prepare_comparison_changed",
		"scoped_target_prepare_store_busy", "scoped_target_prepare_store_prune", "scoped_target_prepare_store_capacity", "scoped_target_prepare_rank",
		"scoped_target_prepare_post_rank_context_done", "scoped_target_prepare_post_rank_admission_current", "scoped_target_prepare_post_rank_lease_current",
		"scoped_target_prepare_rank_expired", "scoped_target_prepare_setup_window", "scoped_target_prepare_ticket_current", "scoped_target_prepare_publish_store_busy",
		"scoped_target_prepare_publish_store_prune", "scoped_target_prepare_publish_store_capacity":
		return value
	case "scoped_cohort_current_nil", "scoped_cohort_current_retired", "scoped_cohort_current_store_nil", "scoped_cohort_current_clock_nil", "scoped_cohort_current_validator_nil",
		"scoped_cohort_current_store_busy", "scoped_cohort_current_authority_unavailable", "scoped_cohort_current_runtime_clock_rollback", "scoped_cohort_current_grant_clock_rollback", "scoped_cohort_current_before_issued",
		"scoped_cohort_current_deadline", "scoped_cohort_current_binding_deadline", "scoped_cohort_current_lifecycle", "scoped_cohort_current_durability",
		"scoped_cohort_current_collection_nil", "scoped_cohort_current_lineage", "scoped_cohort_current_generation", "scoped_cohort_current_collection_epoch",
		"scoped_cohort_current_lease_capacity", "scoped_cohort_current_slot_capacity", "scoped_cohort_current_committed_capacity", "scoped_cohort_current_catalog_pointer",
		"scoped_cohort_current_catalog_nil", "scoped_cohort_current_publication", "scoped_cohort_current_catalog_capture", "scoped_cohort_current_catalog_identity",
		"scoped_cohort_current_profile_missing", "scoped_cohort_current_profile_nil", "scoped_cohort_current_profile_hash", "scoped_cohort_current_profile_ref_hash",
		"scoped_cohort_current_lease_context", "scoped_cohort_current_lease_nil", "scoped_cohort_current_lease_private_nil", "scoped_cohort_current_lease_retired",
		"scoped_cohort_current_lease_core_current", "scoped_cohort_current_validator_context", "scoped_cohort_current_validator_busy", "scoped_cohort_current_validator_transient", "scoped_cohort_current_validator_source",
		"scoped_cohort_current_after_clock_rollback", "scoped_cohort_current_after_runtime_clock_rollback", "scoped_cohort_current_after_deadline",
		"scoped_cohort_current_after_binding_deadline", "scoped_cohort_current_final_context", "scoped_cohort_current_final_retired", "scoped_cohort_current_current":
		return value
	case "scoped_learning_read_resumed_passive_health", "scoped_learning_read_accepted", "scoped_learning_read_learner_current", "scoped_learning_read_native_time", "scoped_learning_read_key_invalid",
		"scoped_learning_read_view_missing", "scoped_learning_read_view_time", "scoped_learning_read_entry_missing", "scoped_learning_read_native_unauthenticated",
		"scoped_learning_read_native_unauthenticated_raw_load", "scoped_learning_read_native_unauthenticated_uncertain_persist", "scoped_learning_read_native_unauthenticated_postpersist_flow_withdraw",
		"scoped_learning_read_candidates_changed", "scoped_learning_read_evidence_declined", "scoped_learning_read_health_empty", "scoped_learning_read_health_expired",
		"scoped_learning_read_final_current", "scoped_learning_read_health_chain_withdrawn", "scoped_learning_read_health_chain_not_current":
		return value
	case "scoped_current_nil", "scoped_current_retired", "scoped_current_lease_missing", "scoped_current_dns_missing", "scoped_current_dns_revoked",
		"scoped_current_installation_inactive", "scoped_current_operations_busy", "scoped_current_clock_invalid", "scoped_current_native_identity",
		"scoped_current_dns_identity", "scoped_current_owner_identity", "scoped_current_native_missing", "scoped_current_native_revoked",
		"scoped_current_catalog_identity", "scoped_current_native_owner_identity", "scoped_current_capture_id", "scoped_current_catalog_capture_id",
		"scoped_current_header_source", "scoped_current_issued_at", "scoped_current_native_deadline", "scoped_current_owner_epoch", "scoped_current_artifact",
		"scoped_current_native_token", "scoped_current_dns_artifact", "scoped_current_dns_token", "scoped_current_native_inspection", "scoped_current_dns_revoked_locked",
		"scoped_current_state_busy", "scoped_current_state_uninitialized", "scoped_current_state_config_unloaded", "scoped_current_tun_identity",
		"scoped_current_cohort_declined", "scoped_current_lease_declined", "scoped_current_final_retired", "scoped_current_final_dns_revoked",
		"scoped_current_final_installation_inactive":
		return value
	case "scope_grant_required", "snapshot_missing", "snapshot_expired", "no_authorized_entry", "original_adapter_mismatch", "recommended_adapter_empty",
		"cold_fallback", "rule_entry", "target_entry", "selection_unavailable", "original_adapter_missing", "selector_missing",
		"selector_panic", "selection_identity_invalid", "selection_scope_invalid", "observe_only", "primary_adapter_missing", "primary_udp_unsupported",
		"primary_selected", "secondary_adapter_missing", "primary_and_secondary_selected":
		return value
	case "scoped_single_primary_selected", "scoped_selection_mixed_lane", "scoped_selection_declined",
		"confirmed_scoped_native_rank", "confirmed_scoped_native_udp_rank", "confirmed_temporary_scoped_native_branch", "confirmed_persistent_scoped_native_recipe",
		"scoped_selector_panic",
		"scoped_input_declined", "scoped_udp_lane_unavailable", "scoped_source_check_declined",
		"scoped_network_lane_declined", "scoped_candidate_check_declined", "scoped_candidate_set_declined",
		"scoped_rank_prepare_declined", "scoped_target_query_declined", "scoped_target_prepare_declined",
		"scoped_rank_result_declined", "scoped_sequence_declined", "scoped_selection_facts_declined",
		"scoped_ticket_bind_declined", "scoped_budget_exhausted", "scoped_check_cancelled", "scoped_declaration_conflict",
		"scoped_declaration_check_declined", "scoped_owner_check_declined", "scoped_owner_return_declined":
		return value
	default:
		return "unspecified"
	}
}

// Only already captured bounded metadata is used: no rematch, resolver lookup,
// rule payload, configuration, URL, or application bytes enter this diagnostic.
func routeSelectionDiagnosticText(value string, limit int) string {
	if len(value) > limit || strings.ContainsAny(value, "/\\@?#") || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "<omitted>"
	}
	return value
}

func routeSelectionDiagnosticHost(value string) string {
	if strings.ContainsAny(value, ": \t\r\n") {
		return "<omitted>"
	}
	return routeSelectionDiagnosticText(value, 253)
}

func routeSelectionDiagnosticIP(value string) string {
	if value == "" {
		return ""
	}
	if len(value) > 64 {
		return "<omitted>"
	}
	address, err := netip.ParseAddr(value)
	if err != nil || address.Zone() != "" {
		return "<omitted>"
	}
	return address.String()
}

// Closed in-process branch labels; not a source/permission or expiry claim.
func routeSelectionDiagnosticLeaseStage(value string) string {
	switch value {
	case "":
		return ""
	case "lease_parent_context", "lease_missing", "lease_state_or_facet", "lease_initial_head_unavailable", "lease_initial_runtime_uncertainty", "lease_clock_incarnation", "lease_initial_generation", "lease_initial_clock_floor", "lease_initial_head_current", "lease_before_validator_context", "lease_validator_busy", "lease_validator_context_or_cancellation", "lease_validator_source", "lease_after_clock_rollback", "lease_latest_head_unavailable", "lease_latest_runtime_uncertainty", "lease_latest_generation", "lease_latest_head_current", "lease_publish_clock_or_generation", "lease_final_runtime_uncertainty", "lease_final_generation", "lease_final_head_unavailable", "lease_final_head_current", "lease_final_context", "lease_final_retired":
		return value
	default:
		return "unspecified"
	}
}

// Detached branch only. A context label does not prove deadline expiry.
func routeSelectionDiagnosticTicketStage(value string) string {
	switch value {
	case "":
		return ""
	case "ticket_original_parent_context", "ticket_context_input", "ticket_missing_or_retired", "ticket_comparison_fence", "ticket_short_exploration_current", "ticket_transfer_control", "ticket_comparison_current", "ticket_initial_window_or_view", "ticket_admission_current", "ticket_admission_facts", "ticket_lease_current", "ticket_capture_current", "ticket_after_context_view_or_comparison", "ticket_final_context", "ticket_final_clock_window":
		return value
	default:
		return "unspecified"
	}
}

func routeSelectionDiagnosticTicketContextError(value string) string {
	switch value {
	case "", "cancelled", "deadline_exceeded", "context_error":
		return value
	default:
		return "context_error"
	}
}

func routeSelectionDiagnosticCollectionPoint(value string) string {
	switch value {
	case "", "parent", "lease_loop", "validator_error", "final":
		return value
	default:
		return "unspecified"
	}
}

func routeSelectionDiagnosticNativeRefusalPoint(value string) string {
	switch value {
	case "", "before_actor_guards", "before_consume", "final_admission_context", "final_admission_clock", "proxy_final_context":
		return value
	default:
		return "unspecified"
	}
}
func routeSelectionDiagnosticNativeContextError(value string) string {
	if value == "deadline_reached" {
		return value
	}
	return routeSelectionDiagnosticTicketContextError(value)
}
