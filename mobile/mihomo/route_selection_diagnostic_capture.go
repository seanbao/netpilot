package mihomo

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

const (
	routeSelectionCaptureLifetime = 60 * time.Second
	routeSelectionCaptureMaxRows  = 128
	routeSelectionCaptureMaxJSON  = 64 * 1024
	// Reserve space for the descriptor and all bounded counters. Per-row
	// reservations conservatively bound JSON; callbacks never encode JSON.
	routeSelectionCaptureRowBytes = routeSelectionCaptureMaxJSON - 4096
)

var errRouteSelectionDiagnosticCapture = errors.New("route selection diagnostic capture unavailable")

type routeSelectionCapturedRow struct {
	Sequence                 uint64               `json:"sequence"`
	ReviewValidationObserved bool                 `json:"review_validation_observed"`
	ReviewValidationPhase    string               `json:"review_validation_phase"`
	ReviewValidationStage    string               `json:"review_validation_stage"`
	ReviewValidationAccepted bool                 `json:"review_validation_accepted"`
	ConnectionClosedKnown    bool                 `json:"connection_closed_known"`
	ConnectionClosed         bool                 `json:"connection_closed"`
	ObservationAdmittedKnown bool                 `json:"observation_admitted_known"`
	ObservationAdmitted      bool                 `json:"observation_admitted"`
	TerminalCapturedKnown    bool                 `json:"terminal_captured_known"`
	TerminalCaptured         bool                 `json:"terminal_captured"`
	TerminalPendingKnown     bool                 `json:"terminal_pending_known"`
	TerminalPending          bool                 `json:"terminal_pending"`
	TerminalClaimedKnown     bool                 `json:"terminal_claimed_known"`
	TerminalClaimed          bool                 `json:"terminal_claimed"`
	StageAcceptedKnown       bool                 `json:"stage_accepted_known"`
	StageAccepted            bool                 `json:"stage_accepted"`
	EventKind                string               `json:"event_kind"`
	OutcomeStage             string               `json:"outcome_stage"`
	RankBasis                string               `json:"rank_basis"`
	RankCandidateSHA256      string               `json:"rank_candidate_sha256"`
	CandidateSHA256          string               `json:"candidate_sha256"`
	CandidateDirect          bool                 `json:"candidate_direct"`
	CandidateDirectionKnown  bool                 `json:"candidate_direction_known"`
	AttemptCount             uint32               `json:"attempt_count"`
	AdapterInvoked           bool                 `json:"adapter_invoked"`
	AdapterInvokedKnown      bool                 `json:"adapter_invoked_known"`
	ReturnedConnection       bool                 `json:"returned_connection"`
	ErrorCode                string               `json:"error_code"`
	AdapterErrorCode         string               `json:"adapter_error_code"`
	AdapterErrorKnown        bool                 `json:"adapter_error_known"`
	GuardCurrentKnown        bool                 `json:"guard_current_known"`
	GuardCurrent             bool                 `json:"guard_current"`
	GuardStage               string               `json:"guard_stage"`
	GuardPermitStage         string               `json:"guard_permit_stage"`
	Reason                   string               `json:"reason"`
	PlanReason               string               `json:"plan_reason"`
	PlanStage                string               `json:"plan_stage"`
	ApplyStage               string               `json:"apply_stage"`
	SelectorScoped           bool                 `json:"selector_scoped"`
	MetadataScoped           bool                 `json:"metadata_scoped"`
	OriginalRetained         bool                 `json:"original_retained"`
	RuleFingerprint          string               `json:"rule_fingerprint"`
	RuleIndex                uint32               `json:"rule_index"`
	Network                  string               `json:"network"`
	SourcePort               uint16               `json:"source_port"`
	DestinationPort          uint16               `json:"destination_port"`
	Source                   ruleauthority.Source `json:"source"`
	StartedUnixNS            int64                `json:"started_unix_ns"`
	FinishedUnixNS           int64                `json:"finished_unix_ns"`
	ElapsedNS                int64                `json:"elapsed_ns"`
	SourceMatchesBegin       bool                 `json:"source_matches_begin"`
	OwnerSameAtObservation   bool                 `json:"owner_same_at_observation"`
	FieldsOmitted            bool                 `json:"fields_omitted"`
}

type routeSelectionCaptureReport struct {
	SchemaVersion          uint32                      `json:"schema_version"`
	CaptureToken           string                      `json:"capture_token"`
	OwnerEpoch             string                      `json:"owner_epoch"`
	ArtifactSHA256         string                      `json:"artifact_sha256"`
	BeginSource            ruleauthority.Source        `json:"begin_source"`
	IssuedUnixNS           int64                       `json:"issued_unix_ns"`
	ExpiresUnixNS          int64                       `json:"expires_unix_ns"`
	MaxRows                uint32                      `json:"max_rows"`
	MaxJSONBytes           uint32                      `json:"max_json_bytes"`
	ReceivedCount          uint64                      `json:"received_count"`
	CompletedCallbackCount uint64                      `json:"completed_callback_count"`
	RetainedCount          uint64                      `json:"retained_count"`
	DroppedCount           uint64                      `json:"dropped_count"`
	FilteredCount          uint64                      `json:"filtered_count"`
	CallbacksInFlight      int64                       `json:"callbacks_in_flight"`
	Closed                 bool                        `json:"closed"`
	CloseReason            string                      `json:"close_reason"`
	ObserverReleased       bool                        `json:"observer_released"`
	TimerReleased          bool                        `json:"timer_released"`
	SnapshotQuiescent      bool                        `json:"snapshot_quiescent"`
	CallbacksJoined        bool                        `json:"callbacks_joined"`
	Complete               bool                        `json:"complete"`
	Rows                   []routeSelectionCapturedRow `json:"rows"`
}

type routeSelectionDiagnosticCapture struct {
	token                     string
	owner                     *routeAuthorityOwner
	source                    ruleauthority.Source
	issued, deadline          time.Time
	rows                      [routeSelectionCaptureMaxRows]atomic.Pointer[routeSelectionCapturedRow]
	next, received, completed atomic.Uint64
	dropped, filtered, bytes  atomic.Uint64
	inFlight                  atomic.Int64
	closed, observerReleased  atomic.Bool
	timerReleased             atomic.Bool
	closeReason               atomic.Uint32
	closeOnce                 sync.Once
	restore                   func()
	timer                     atomic.Pointer[time.Timer]
	timerReleaseOnce          sync.Once
	timerDone                 chan struct{}
	done                      chan struct{}
}

// At most the current and immediately preceding bounded capture are readable.
// Control-plane serialization never occurs in the observer callback.
var routeSelectionCaptures = struct {
	sync.Mutex
	current, previous *routeSelectionDiagnosticCapture
}{}

// BeginRouteSelectionDiagnosticCaptureJSON registers optional post-return,
// memory-only observation for this actual owner/artifact. It grants no route,
// learning, probe or execution authority and never installs a selector. Owner
// validity and the stable structural source are checked once at setup only.
// There is no default observer. Call End, or the original 60s timer retires it.
func BeginRouteSelectionDiagnosticCaptureJSON(expectedOwnerEpoch, expectedArtifactSHA256 string) (string, error) {
	if !validRouteObservationOwnerEpoch(expectedOwnerEpoch) || !routeSelectionCaptureSHA(expectedArtifactSHA256) {
		return "", errRouteSelectionDiagnosticCapture
	}
	operations.Lock()
	owner := currentRouteAuthorityOwner.Load()
	valid := owner != nil && owner.OwnerEpoch == expectedOwnerEpoch && owner.ArtifactSHA256 == expectedArtifactSHA256 && owner.currentLocked()
	source := ruleauthority.Read().Source()
	operations.Unlock()
	if !valid || source.NativeEpoch == 0 || !routeSelectionCaptureSHA(source.RuleRevision) || !routeSelectionCaptureSHA(source.ProxyRevision) {
		return "", errRouteSelectionDiagnosticCapture
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	now := time.Now()
	s := &routeSelectionDiagnosticCapture{token: "rsdc1:" + hex.EncodeToString(nonce[:]), owner: owner, source: source,
		issued: now, deadline: now.Add(routeSelectionCaptureLifetime), done: make(chan struct{}), timerDone: make(chan struct{})}
	if err := installRouteSelectionDiagnosticCapture(s); err != nil {
		return "", err
	}
	return s.encode()
}

func installRouteSelectionDiagnosticCapture(s *routeSelectionDiagnosticCapture) error {
	// Setup's final consistency point precedes publication of the diagnostic
	// registration. Preserve operations -> capture registry order. This is not
	// a callback validation or a routing authority/read issued to a caller.
	operations.Lock()
	defer operations.Unlock()
	if currentRouteAuthorityOwner.Load() != s.owner || !s.owner.currentLocked() || ruleauthority.Read().Source() != s.source || !time.Now().Before(s.deadline) {
		return errRouteSelectionDiagnosticCapture
	}
	routeSelectionCaptures.Lock()
	defer routeSelectionCaptures.Unlock()
	if prior := routeSelectionCaptures.current; prior != nil {
		prior.close(3)
	}
	s.start()
	routeSelectionCaptures.previous, routeSelectionCaptures.current = routeSelectionCaptures.current, s
	return nil
}

// ReadRouteSelectionDiagnosticCaptureJSON copies detached immutable rows. A
// running capture is deliberately incomplete; an in-flight, dropped or filtered
// observation cannot be represented as a complete resource/evidence receipt.
// End retires an observer but cannot join a producer paused before invocation;
// callbacks_joined and complete therefore remain false, even when the current
// snapshot is balanced/quiescent. This diagnostic is not lifecycle proof.
func ReadRouteSelectionDiagnosticCaptureJSON(captureToken string) (string, error) {
	s := findRouteSelectionDiagnosticCapture(captureToken)
	if s == nil {
		return "", errRouteSelectionDiagnosticCapture
	}
	if !time.Now().Before(s.deadline) {
		s.close(2)
	}
	return s.encode()
}

// EndRouteSelectionDiagnosticCaptureJSON retires only this exact registration.
// An old End cannot remove a successor observer. It does not wait in routing
// callbacks; callbacks_in_flight remains an honest cleanup boundary if nonzero.
func EndRouteSelectionDiagnosticCaptureJSON(captureToken string) (string, error) {
	s := findRouteSelectionDiagnosticCapture(captureToken)
	if s == nil {
		return "", errRouteSelectionDiagnosticCapture
	}
	s.close(1)
	return s.encode()
}

func findRouteSelectionDiagnosticCapture(token string) *routeSelectionDiagnosticCapture {
	if len(token) != len("rsdc1:")+32 || !strings.HasPrefix(token, "rsdc1:") {
		return nil
	}
	routeSelectionCaptures.Lock()
	defer routeSelectionCaptures.Unlock()
	for _, s := range []*routeSelectionDiagnosticCapture{routeSelectionCaptures.current, routeSelectionCaptures.previous} {
		if s != nil && s.token == token {
			return s
		}
	}
	return nil
}

func (s *routeSelectionDiagnosticCapture) start() {
	restoreNative := tunnel.SetRouteSelectionDiagnosticObserver(s.observe)
	restoreReview := appservice.SetEnhancementGrantReviewDiagnosticObserver(s.observeReviewValidation)
	s.restore = func() { restoreReview(); restoreNative() }
	s.timer.Store(time.AfterFunc(time.Until(s.deadline), func() {
		defer s.releaseTimer()
		s.close(2)
	}))
}

func (s *routeSelectionDiagnosticCapture) releaseTimer() {
	s.timerReleaseOnce.Do(func() {
		s.timerReleased.Store(true)
		close(s.timerDone)
	})
}

func (s *routeSelectionDiagnosticCapture) close(reason uint32) {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		s.closeReason.Store(reason)
		if s.restore != nil {
			s.restore()
		}
		s.observerReleased.Store(true)
		if timer := s.timer.Load(); timer != nil && timer.Stop() {
			s.releaseTimer()
		}
		close(s.done)
	})
}

// observe only copies an already-returned event. Its atomics and fixed-size
// slots are nonblocking; it does no JSON encoding, I/O, lock, Current check,
// rematch, reservation, health injection or retry. Different actual sources and
// rules are retained, not filtered to a preconceived expected success. Owner
// equality is at observation time, not a claim about allocator-time ownership.
func (s *routeSelectionDiagnosticCapture) observe(value tunnel.RouteSelectionDiagnosticResult) {
	s.received.Add(1)
	s.inFlight.Add(1)
	defer func() { s.completed.Add(1); s.inFlight.Add(-1) }()
	untimed := routeSelectionCaptureUntimedStage(value.EventKind, value.OutcomeStage) && value.StartedUnixNS == 0 && value.FinishedUnixNS == 0
	if s.closed.Load() || !time.Now().Before(s.deadline) || !untimed && (value.StartedUnixNS < s.issued.UnixNano() || value.FinishedUnixNS < value.StartedUnixNS || value.FinishedUnixNS > s.deadline.UnixNano()) {
		s.filtered.Add(1)
		return
	}
	ownerSame := currentRouteAuthorityOwner.Load() == s.owner
	// Only exact closed stages may retain an unsampled clock, and only with
	// a complete actual source/socket correlation. No capture timestamp is
	// substituted for the absent event clock. Other malformed clocks fail closed.
	if untimed && (!ownerSame || value.Source != s.source || value.Source.NativeEpoch == 0 ||
		!routeSelectionCaptureSHA(value.Source.RuleRevision) || !routeSelectionCaptureSHA(value.Source.ProxyRevision) ||
		!routeSelectionCaptureSHA(value.RuleFingerprint) || value.Network != "tcp" || value.SourcePort == 0 || value.DestinationPort == 0) {
		s.filtered.Add(1)
		return
	}
	row := routeSelectionCapturedRow{Reason: routeSelectionCaptureCode(value.Reason), PlanReason: routeSelectionCaptureCode(value.PlanReason),
		PlanStage: routeSelectionCaptureCode(value.PlanStage), SelectorScoped: value.SelectorScoped, MetadataScoped: value.MetadataScoped,
		OriginalRetained: value.OriginalRetained, RuleIndex: value.RuleIndex, SourcePort: value.SourcePort, DestinationPort: value.DestinationPort,
		StartedUnixNS: value.StartedUnixNS, FinishedUnixNS: value.FinishedUnixNS, ElapsedNS: value.FinishedUnixNS - value.StartedUnixNS,
		SourceMatchesBegin: value.Source == s.source, OwnerSameAtObservation: ownerSame}
	row.FieldsOmitted = untimed || row.Reason != value.Reason || row.PlanReason != value.PlanReason || row.PlanStage != value.PlanStage
	row.EventKind = routeSelectionCaptureEvent(value.EventKind, &row.FieldsOmitted)
	row.OutcomeStage = routeSelectionCaptureOutcomeStage(value.OutcomeStage, &row.FieldsOmitted)
	row.ApplyStage = routeSelectionCaptureApplyStage(value.ApplyStage, &row.FieldsOmitted)
	row.RankBasis = routeSelectionCaptureRankBasis(value.RankBasis, &row.FieldsOmitted)
	row.ErrorCode = routeSelectionCaptureError(value.ErrorCode, &row.FieldsOmitted)
	row.AdapterErrorCode = routeSelectionCaptureError(value.AdapterErrorCode, &row.FieldsOmitted)
	row.AdapterErrorKnown = value.AdapterErrorKnown
	row.RankCandidateSHA256 = routeSelectionCaptureHash(value.RankCandidateSHA256, &row.FieldsOmitted)
	row.CandidateSHA256 = routeSelectionCaptureHash(value.CandidateSHA256, &row.FieldsOmitted)
	row.CandidateDirect, row.CandidateDirectionKnown = value.CandidateDirect, value.CandidateDirectionKnown
	row.AttemptCount, row.AdapterInvoked, row.ReturnedConnection = value.AttemptCount, value.AdapterInvoked, value.ReturnedConnection
	row.AdapterInvokedKnown = value.AdapterInvokedKnown
	row.GuardCurrentKnown, row.GuardCurrent = value.GuardCurrentKnown, value.GuardCurrent
	row.GuardStage = routeSelectionCaptureGuardStage(value.GuardStage, &row.FieldsOmitted)
	row.GuardPermitStage = routeSelectionCapturePermitStage(value.GuardPermitStage, &row.FieldsOmitted)
	row.ConnectionClosedKnown, row.ConnectionClosed = value.ConnectionClosedKnown, value.ConnectionClosed
	row.ObservationAdmittedKnown, row.ObservationAdmitted = value.ObservationAdmittedKnown, value.ObservationAdmitted
	row.TerminalCapturedKnown, row.TerminalCaptured = value.TerminalCapturedKnown, value.TerminalCaptured
	row.TerminalPendingKnown, row.TerminalPending = value.TerminalPendingKnown, value.TerminalPending
	row.TerminalClaimedKnown, row.TerminalClaimed = value.TerminalClaimedKnown, value.TerminalClaimed
	row.StageAcceptedKnown, row.StageAccepted = value.StageAcceptedKnown, value.StageAccepted
	row.RuleFingerprint = routeSelectionCaptureHash(value.RuleFingerprint, &row.FieldsOmitted)
	row.Source = ruleauthority.Source{NativeEpoch: value.Source.NativeEpoch,
		RuleRevision: routeSelectionCaptureHash(value.Source.RuleRevision, &row.FieldsOmitted), ProxyRevision: routeSelectionCaptureHash(value.Source.ProxyRevision, &row.FieldsOmitted)}
	switch value.Network {
	case "tcp", "udp", "":
		row.Network = value.Network
	default:
		row.FieldsOmitted = true
	}
	s.retainCapturedRow(row)
}

// Called under the ORIGINAL Core validation lock. This copies the decision
// already made; it never reads Core/native state, validates, marshals or grants.
func (s *routeSelectionDiagnosticCapture) observeReviewValidation(value appservice.EnhancementGrantReviewDiagnosticResult) {
	s.received.Add(1)
	s.inFlight.Add(1)
	defer func() { s.completed.Add(1); s.inFlight.Add(-1) }()
	if value.Publication.OwnerEpoch != s.owner.OwnerEpoch || value.Publication.ArtifactSHA256 != s.owner.ArtifactSHA256 ||
		s.closed.Load() || !time.Now().Before(s.deadline) || value.StartedUnixNS < s.issued.UnixNano() ||
		value.FinishedUnixNS < value.StartedUnixNS || value.FinishedUnixNS > s.deadline.UnixNano() {
		s.filtered.Add(1)
		return
	}
	actual := ruleauthority.Source{NativeEpoch: value.Publication.NativeEpoch, RuleRevision: value.Publication.RuleRevision, ProxyRevision: value.Publication.ProxyRevision}
	row := routeSelectionCapturedRow{EventKind: "enhancement_review_validation", ReviewValidationObserved: true, ReviewValidationAccepted: value.Accepted,
		StartedUnixNS: value.StartedUnixNS, FinishedUnixNS: value.FinishedUnixNS, ElapsedNS: value.FinishedUnixNS - value.StartedUnixNS,
		SourceMatchesBegin: actual == s.source, OwnerSameAtObservation: currentRouteAuthorityOwner.Load() == s.owner}
	row.ReviewValidationPhase = routeSelectionCaptureReviewPhase(value.Phase, &row.FieldsOmitted)
	row.ReviewValidationStage = routeSelectionCaptureReviewStage(value.Stage, &row.FieldsOmitted)
	row.RuleFingerprint = routeSelectionCaptureHash(value.RuleFingerprint, &row.FieldsOmitted)
	row.Source = ruleauthority.Source{NativeEpoch: actual.NativeEpoch, RuleRevision: routeSelectionCaptureHash(actual.RuleRevision, &row.FieldsOmitted),
		ProxyRevision: routeSelectionCaptureHash(actual.ProxyRevision, &row.FieldsOmitted)}
	s.retainCapturedRow(row)
}

func (s *routeSelectionDiagnosticCapture) retainCapturedRow(row routeSelectionCapturedRow) {
	// Every retained string is bounded ASCII and needs no JSON escaping. 3072
	// covers all keys, punctuation and maximal-width integers/booleans, plus the
	// exact retained string lengths; the control encoder checks the final bound.
	upperBytes := routeSelectionCaptureRowUpperBytes(row)
	index := s.next.Add(1) - 1
	if index >= routeSelectionCaptureMaxRows {
		s.dropped.Add(1)
		return
	}
	for {
		used := s.bytes.Load()
		if used+upperBytes > routeSelectionCaptureRowBytes {
			s.dropped.Add(1)
			return
		}
		if s.bytes.CompareAndSwap(used, used+upperBytes) {
			break
		}
	}
	row.Sequence = index + 1
	s.rows[index].Store(&row)
}

func routeSelectionCaptureRowUpperBytes(row routeSelectionCapturedRow) uint64 {
	return uint64(3072 + len(row.Reason) + len(row.PlanReason) + len(row.PlanStage) + len(row.ApplyStage) + len(row.GuardStage) + len(row.GuardPermitStage) + len(row.RuleFingerprint) + len(row.Network) +
		len(row.Source.RuleRevision) + len(row.Source.ProxyRevision) + len(row.EventKind) + len(row.OutcomeStage) + len(row.RankBasis) +
		len(row.RankCandidateSHA256) + len(row.CandidateSHA256) + len(row.ErrorCode) + len(row.AdapterErrorCode) +
		len(row.ReviewValidationPhase) + len(row.ReviewValidationStage))
}

func routeSelectionCaptureEvent(value string, omitted *bool) string {
	switch value {
	case "", "selection_return", "scoped_select_return", "scoped_attempt_return", "scoped_whole_dial_return", "enhancement_review_validation", "scoped_observation_return",
		"scoped_pre_relay_guard_return", "scoped_trial_prepare_return", "scoped_trial_dial_gate_return":
		return value
	}
	*omitted = true
	return ""
}

func routeSelectionCaptureGuardStage(value string, omitted *bool) string {
	switch value {
	case "", "accepted", "unspecified", "actor_identity", "proxy_context_metadata", "proxy_ticket", "proxy_target",
		"execution_input", "execution_source", "execution_permit_initial", "execution_root", "execution_small_binding",
		"execution_baseline_chain", "execution_candidate_chain", "execution_baseline_resolve", "execution_candidate_resolve",
		"execution_permit_final", "execution_final_source", "execution_final_context", "execution_panic",
		"prepare_panic", "prepare_network", "prepare_udp_observer", "prepare_capture", "prepare_permit", "prepare_root_index",
		"prepare_root_scope", "prepare_root_identity", "prepare_baseline_chain", "prepare_candidate_index", "prepare_candidate_root",
		"prepare_candidate_member", "prepare_candidate_override", "prepare_candidate_chain", "prepare_baseline_resolve",
		"prepare_candidate_resolve", "prepare_direct_tfo", "prepare_direction", "prepare_member_index":
		return value
	}
	*omitted = true
	return "unspecified"
}

func routeSelectionCapturePermitStage(value string, omitted *bool) string {
	switch value {
	case "", "unspecified", "permit_missing", "permit_facts_mismatch", "permit_panic":
		return value
	}
	closed := routeSelectionCaptureCode(value)
	if closed == value && (strings.HasPrefix(closed, "scoped_current_") || strings.HasPrefix(closed, "scoped_cohort_current_")) {
		return closed // Membership in the closed code list, not prefix alone.
	}
	*omitted = true
	return "unspecified"
}

func routeSelectionCaptureReviewPhase(value string, omitted *bool) string {
	switch value {
	case "validation", "preview", "execution", "terminal_commit":
		return value
	}
	*omitted = true
	return ""
}

func routeSelectionCaptureReviewStage(value string, omitted *bool) string {
	switch value {
	case "accepted", "review_absent", "retained_review_changed", "review_time_invalid", "review_clock_rollback", "grant_state_absent", "grant_clock_rollback",
		"lineage_changed", "review_digest_changed", "scope_digest_changed", "scope_changed", "permissions_changed", "scope_unsupported", "group_lookup_declined",
		"group_native_rule_present", "group_binding_changed", "rule_lookup_declined", "rule_native_rule_absent", "rule_binding_changed", "native_rule_changed",
		"target_validation_declined", "target_capture_unexpected", "other_group_lookup_declined", "other_group_binding_changed", "configuration_lookup_declined",
		"configuration_changed", "collection_changed", "slot_changed", "catalog_absent", "catalog_capture_changed", "catalog_publication_changed", "context_before_source",
		"reader_absent", "route_catalog_validation_declined", "enhancement_reader_absent", "capture_binding_validation_declined", "capture_validation_declined", "context_after_source":
		return value
	}
	*omitted = true
	return ""
}

func routeSelectionCaptureRankBasis(value string, omitted *bool) string {
	switch value {
	case "", "unspecified", "fixed_path", "only_eligible_path", "highest_weighted_score", "preference_tie_break", "previous_plan_hysteresis", "original_rule_preferred",
		"short_connection_exploration", "post_hello_reply_preferred", "interaction_history_preferred", "target_transfer_preferred", "transfer_consistency_preferred", "transfer_baseline_retained", "transfer_trial_collecting", "transfer_baseline_collecting", "transfer_trial_ended":
		return value
	}
	*omitted = true
	return ""
}

func routeSelectionCaptureError(value string, omitted *bool) string {
	switch value {
	case "", "native_authority_changed", "native_authority_unknown", "native_authority_capacity", "native_branch_unsupported",
		"context_cancelled", "context_deadline", "core_learning_unavailable", "unspecified", "scoped_execution_revoked", "transfer_path_changed", "returned_connection", "attempt_budget", "cancelled", "deadline", "connection_refused",
		"network_unreachable", "permission_denied", "connection_reset", "end_of_stream", "unsupported", "proxy_connect_rejected", "dns_timeout", "dns_failure", "timeout", "other":
		return value
	}
	*omitted = true
	return ""
}

func routeSelectionCaptureApplyStage(value string, omitted *bool) string {
	switch value {
	case "", "scoped_apply_primary_identity", "scoped_apply_primary_context_metadata", "scoped_apply_primary_ticket",
		"scoped_apply_primary_execution", "scoped_apply_primary_target", "scoped_apply_sequence_identity",
		"scoped_apply_sequence_context_metadata", "scoped_apply_sequence_ticket", "scoped_apply_sequence_execution",
		"scoped_apply_sequence_target", "scoped_apply_trial_identity", "scoped_apply_trial_context_metadata",
		"scoped_apply_trial_ticket", "scoped_apply_trial_execution", "scoped_apply_trial_target", "scoped_apply_trial_permit",
		"scoped_apply_primary_consume", "scoped_apply_sequence_consume", "scoped_apply_trial_consume", "scoped_apply_applied":
		return value
	}
	*omitted = true
	return ""
}

func routeSelectionCaptureOutcomeStage(value string, omitted *bool) string {
	if routeSelectionCaptureUntimedStage("scoped_pre_relay_guard_return", value) ||
		routeSelectionCaptureUntimedStage("scoped_trial_prepare_return", value) ||
		routeSelectionCaptureUntimedStage("scoped_trial_dial_gate_return", value) {
		return value
	}
	switch value {
	case "select_occurrence", "select_prepare", "select_rule", "select_target", "select_network", "select_resolve", "select_actor",
		"select_qualified", "select_panic", "select_context", "select_active", "select_metadata", "select_resolution", "select_local",
		"select_root", "select_source", "unspecified":
		return value
	case "native_flow_initial_guard_declined", "native_flow_admitted", "native_flow_retry_retained", "native_flow_retry_declined",
		"native_flow_admission_expired", "native_flow_admission_busy", "native_flow_observer_missing", "native_flow_actor_declined",
		"native_flow_native_declined", "native_flow_observer_declined", "native_close_no_flow", "native_close_admission_declined",
		"native_close_window_busy", "native_close_return", "native_terminal_already_captured", "native_terminal_clock_declined",
		"native_terminal_counters_declined", "native_terminal_observer_missing", "native_terminal_cas_declined", "native_terminal_dispatched",
		"mobile_flow_session_declined", "mobile_flow_native_declined", "mobile_flow_health_missing", "mobile_flow_permit_declined",
		"mobile_flow_lane_missing", "mobile_flow_query_declined", "mobile_flow_lock_busy", "mobile_flow_capacity_full", "mobile_flow_slot_full",
		"mobile_flow_core_declined", "mobile_core_flow_admitted", "mobile_terminal_settled", "mobile_terminal_expired", "mobile_terminal_claim_declined",
		"mobile_terminal_claimed", "mobile_outcome_guard_declined", "mobile_outcome_queue_busy", "mobile_outcome_queue_full", "mobile_outcome_enqueued", "mobile_terminal_ingest_first_return":
		return value
	case "", "actor_initial_guard_declined", "actor_touch_guard_declined", "actor_attempt_replay_declined", "actor_post_adapter_guard_declined",
		"actor_internal_attempt_budget", "actor_adapter_return_error", "actor_adapter_error", "actor_adapter_no_connection", "actor_returned_connection",
		"whole_initial_admission_declined", "whole_sequence_capacity_declined", "whole_fixed_metadata_declined", "whole_attempt_admission_declined",
		"whole_attempt_terminal", "whole_final_admission_declined", "whole_trial_wrapper_declined", "whole_returned_connection",
		"whole_returned_connection_error", "whole_attempts_exhausted":
		return value
	}
	*omitted = true
	return ""
}

// This finite event/stage pairing is also the sole zero-clock exception.
// Prefixes, unknown stages, mixed zero clocks and ordinary selection events
// cannot enter it. Unsampled clocks always remain omitted/unknown downstream.
func routeSelectionCaptureUntimedStage(event, stage string) bool {
	switch event {
	case "scoped_pre_relay_guard_return":
		return stage == "pre_relay_before_handshake" || stage == "pre_relay_after_handshake"
	case "scoped_trial_prepare_return":
		switch stage {
		case "trial_prepare_context_missing", "trial_prepare_context_done", "trial_prepare_baseline_missing", "trial_prepare_candidate_missing",
			"trial_prepare_same_selection", "trial_prepare_permit_missing", "trial_prepare_permit_not_current", "trial_prepare_baseline_actor_missing",
			"trial_prepare_candidate_actor_missing", "trial_prepare_occurrence_missing", "trial_prepare_occurrence_mismatch", "trial_prepare_occurrence_inactive",
			"trial_prepare_baseline_consumed", "trial_prepare_candidate_consumed", "trial_prepare_candidate_has_trial", "trial_prepare_baseline_identity_mismatch",
			"trial_prepare_candidate_identity_mismatch", "trial_prepare_permit_mismatch", "trial_prepare_resolution_mismatch", "trial_prepare_candidate_not_current",
			"trial_prepare_timeout_below_min", "trial_prepare_timeout_above_max", "trial_prepare_accepted":
			return true
		}
	case "scoped_trial_dial_gate_return":
		switch stage {
		case "trial_gate_candidate_absent", "trial_gate_permit_absent", "trial_gate_permit_not_current", "trial_gate_candidate_not_current",
			"trial_gate_reserve_declined", "trial_gate_post_reserve_permit_not_current", "trial_gate_post_reserve_candidate_not_current", "trial_gate_candidate_activated":
			return true
		}
	}
	return false
}

func (s *routeSelectionDiagnosticCapture) encode() (string, error) {
	closed, inFlight := s.closed.Load(), s.inFlight.Load()
	rows := make([]routeSelectionCapturedRow, 0, routeSelectionCaptureMaxRows)
	omitted := false
	for i := range s.rows {
		if row := s.rows[i].Load(); row != nil {
			rows = append(rows, *row)
			omitted = omitted || row.FieldsOmitted
		}
	}
	observerReleased, timerReleased := s.observerReleased.Load(), s.timerReleased.Load()
	dropped, filtered := s.dropped.Load(), s.filtered.Load()
	received, completed := s.received.Load(), s.completed.Load()
	reason := ""
	switch s.closeReason.Load() {
	case 1:
		reason = "ended"
	case 2:
		reason = "expired"
	case 3:
		reason = "superseded"
	}
	report := routeSelectionCaptureReport{SchemaVersion: 1, CaptureToken: s.token, OwnerEpoch: s.owner.OwnerEpoch, ArtifactSHA256: s.owner.ArtifactSHA256,
		BeginSource: s.source, IssuedUnixNS: s.issued.UnixNano(), ExpiresUnixNS: s.deadline.UnixNano(), MaxRows: routeSelectionCaptureMaxRows, MaxJSONBytes: routeSelectionCaptureMaxJSON,
		ReceivedCount: received, CompletedCallbackCount: completed, RetainedCount: uint64(len(rows)), DroppedCount: dropped, FilteredCount: filtered,
		CallbacksInFlight: inFlight, Closed: closed, CloseReason: reason, ObserverReleased: observerReleased, TimerReleased: timerReleased,
		SnapshotQuiescent: closed && observerReleased && timerReleased && inFlight == 0 && s.inFlight.Load() == 0 && received == completed && completed == uint64(len(rows))+dropped+filtered && dropped == 0 && filtered == 0 && !omitted,
		CallbacksJoined:   false, Complete: false, Rows: rows}
	encoded, err := json.Marshal(report)
	if err != nil {
		return "", err
	}
	if len(encoded) > routeSelectionCaptureMaxJSON {
		return "", errRouteSelectionDiagnosticCapture
	}
	return string(encoded), nil
}

func routeSelectionCaptureSHA(value string) bool {
	if len(value) != 71 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	for _, c := range value[7:] {
		if c < '0' || c > '9' {
			if c < 'a' || c > 'f' {
				return false
			}
		}
	}
	return true
}

func routeSelectionCaptureHash(value string, omitted *bool) string {
	if value == "" || routeSelectionCaptureSHA(value) {
		return value
	}
	*omitted = true
	return ""
}

func routeSelectionCaptureCode(value string) string {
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
	case "", "unspecified", "snapshot_missing", "snapshot_expired", "no_authorized_entry", "original_adapter_mismatch", "recommended_adapter_empty",
		"cold_fallback", "rule_entry", "target_entry", "selection_unavailable", "original_adapter_missing", "selector_missing",
		"selector_panic", "selection_identity_invalid", "selection_scope_invalid", "observe_only", "primary_adapter_missing", "primary_udp_unsupported",
		"primary_selected", "secondary_adapter_missing", "primary_and_secondary_selected", "scoped_single_primary_selected", "scoped_selection_mixed_lane", "scoped_selection_declined",
		"confirmed_scoped_native_rank", "confirmed_scoped_native_udp_rank", "confirmed_temporary_scoped_native_branch", "confirmed_persistent_scoped_native_recipe",
		"scoped_selector_panic", "scoped_input_declined", "scoped_udp_lane_unavailable", "scoped_source_check_declined", "scoped_renewal_in_progress",
		"scoped_network_lane_declined", "scoped_candidate_check_declined", "scoped_candidate_set_declined", "scoped_rank_prepare_declined", "scoped_target_query_declined",
		"scoped_target_prepare_declined", "scoped_rank_result_declined", "scoped_sequence_declined", "scoped_selection_facts_declined", "scoped_ticket_bind_declined",
		"scoped_budget_exhausted", "scoped_check_cancelled", "scoped_declaration_conflict", "scoped_declaration_check_declined", "scoped_owner_check_declined", "scoped_owner_return_declined":
		return value
	}
	return "unspecified"
}
