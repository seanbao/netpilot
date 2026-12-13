package mihomo

import (
	"encoding/json"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

func routeSelectionCaptureFixture(t *testing.T) (*routeAuthorityOwner, ruleauthority.Source) {
	t.Helper()
	catalogReadFixture(t, 1) // Existing owned host lifecycle, real publication.
	priorOwner := currentRouteAuthorityOwner.Load()
	t.Cleanup(func() { currentRouteAuthorityOwner.Store(priorOwner) })
	ownerEpoch := "rm1:" + strings.Repeat("e", 32) + ":1"
	if _, err := BindRouteAuthorityOwnerJSON(ownerEpoch, dnsLoadedArtifactSHA256); err != nil {
		t.Fatal("actual owner setup", err)
	}
	owner := currentRouteAuthorityOwner.Load()
	routeSelectionCaptures.Lock()
	oldCurrent, oldPrevious := routeSelectionCaptures.current, routeSelectionCaptures.previous
	routeSelectionCaptures.current, routeSelectionCaptures.previous = nil, nil
	routeSelectionCaptures.Unlock()
	t.Cleanup(func() {
		routeSelectionCaptures.Lock()
		defer routeSelectionCaptures.Unlock()
		for _, s := range []*routeSelectionDiagnosticCapture{routeSelectionCaptures.current, routeSelectionCaptures.previous} {
			if s != nil {
				s.close(1)
			}
		}
		routeSelectionCaptures.current, routeSelectionCaptures.previous = oldCurrent, oldPrevious
	})
	return owner, ruleauthority.Read().Source()
}

func TestRouteSelectionDiagnosticCaptureEncodedRowReservationIsConservative(t *testing.T) {
	// A JSON-size unit oracle only, not a fabricated execution/custody witness.
	hash := "sha256:" + strings.Repeat("a", 64)
	row := routeSelectionCapturedRow{Sequence: math.MaxUint64, EventKind: "scoped_whole_dial_return", OutcomeStage: strings.Repeat("x", 64),
		RankBasis: "transfer_baseline_collecting", RankCandidateSHA256: hash, CandidateSHA256: hash,
		AttemptCount: math.MaxUint32, Reason: strings.Repeat("x", 64), PlanReason: strings.Repeat("x", 64), PlanStage: strings.Repeat("x", 64), ApplyStage: strings.Repeat("x", 64),
		GuardStage: strings.Repeat("x", 64), GuardPermitStage: strings.Repeat("x", 64),
		RuleFingerprint: hash, RuleIndex: math.MaxUint32, SourcePort: math.MaxUint16, DestinationPort: math.MaxUint16, Network: "tcp",
		Source:        ruleauthority.Source{NativeEpoch: math.MaxUint64, RuleRevision: hash, ProxyRevision: hash},
		StartedUnixNS: math.MinInt64, FinishedUnixNS: math.MinInt64, ElapsedNS: math.MinInt64,
		ErrorCode: "scoped_execution_revoked"}
	encoded, err := json.Marshal(row)
	if err != nil || uint64(len(encoded)) > routeSelectionCaptureRowUpperBytes(row) {
		t.Fatal("diagnostic row JSON exceeded its conservative reservation", len(encoded), routeSelectionCaptureRowUpperBytes(row), err)
	}
	// Every slot budget includes the same reservation; the independent 4KiB
	// envelope margin and final hardguard remain in force.
	maxRowsByBytes := routeSelectionCaptureRowBytes / routeSelectionCaptureRowUpperBytes(row)
	if maxRowsByBytes*uint64(len(encoded)) > routeSelectionCaptureRowBytes {
		t.Fatal("projected rows exceed the unchanged finite capture byte budget")
	}
}

func TestRouteSelectionDiagnosticCaptureDialProjectionKeepsFactsAndRedactsUnknowns(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	event.EventKind, event.RankBasis = "scoped_attempt_return", "highest_weighted_score"
	event.OutcomeStage = "actor_post_adapter_guard_declined"
	event.RankCandidateSHA256, event.CandidateSHA256 = "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	event.CandidateDirectionKnown, event.CandidateDirect = true, true
	event.AttemptCount, event.AdapterInvoked, event.ReturnedConnection = 1, true, false
	event.AdapterInvokedKnown = true
	event.ErrorCode, event.GuardCurrentKnown, event.GuardCurrent = "scoped_execution_revoked", true, false
	event.AdapterErrorCode, event.AdapterErrorKnown = "proxy_connect_rejected", true
	s.observe(event) // Projection-unit input, not an actual adapter/guard witness.
	bad := event
	bad.EventKind, bad.OutcomeStage, bad.RankBasis, bad.ErrorCode = "private_event", "credential_secret", "private_rank", "https://user:password@private/"
	bad.AdapterErrorCode = "private_adapter_error"
	bad.RankCandidateSHA256, bad.CandidateSHA256 = "private-node-name", "private-domain.example"
	s.observe(bad)
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 2 || read.Rows[0].FieldsOmitted || !read.Rows[0].CandidateDirectionKnown || !read.Rows[0].CandidateDirect ||
		read.Rows[0].AttemptCount != 1 || !read.Rows[0].AdapterInvoked || read.Rows[0].ReturnedConnection ||
		!read.Rows[0].GuardCurrentKnown || read.Rows[0].GuardCurrent || read.Rows[0].RankBasis != "highest_weighted_score" ||
		read.Rows[0].ErrorCode != "scoped_execution_revoked" || read.Rows[0].RankCandidateSHA256 != event.RankCandidateSHA256 ||
		read.Rows[0].AdapterErrorCode != "proxy_connect_rejected" || !read.Rows[0].AdapterErrorKnown ||
		!read.Rows[1].FieldsOmitted || read.SnapshotQuiescent || read.Complete || read.CallbacksJoined {
		t.Fatal("dial facts changed, omitted authority treated as true, or redaction lost", read)
	}
	for _, secret := range []string{"private_event", "credential_secret", "private_rank", "user:password", "private_adapter_error", "private-node-name", "private-domain.example"} {
		if strings.Contains(encoded, secret) {
			t.Fatal("private diagnostic field escaped closed projection")
		}
	}
}

func TestRouteSelectionDiagnosticCaptureKeepsAllClosedDialErrorKinds(t *testing.T) {
	for _, value := range []string{"", "native_authority_changed", "native_authority_unknown", "native_authority_capacity", "native_branch_unsupported",
		"context_cancelled", "context_deadline", "unspecified", "scoped_execution_revoked", "transfer_path_changed", "returned_connection", "attempt_budget", "cancelled", "deadline",
		"connection_refused", "network_unreachable", "permission_denied", "connection_reset", "end_of_stream", "unsupported", "proxy_connect_rejected",
		"dns_timeout", "dns_failure", "timeout", "other"} {
		omitted := false
		if got := routeSelectionCaptureError(value, &omitted); got != value || omitted {
			t.Fatal("safe native dial classification discarded", value, got, omitted)
		}
	}
}

// Detached projection only, not fabricated candidate or Current authority.
func TestRouteSelectionDiagnosticCaptureSelectGuardProjectionIsClosed(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	event.EventKind = "scoped_select_return"
	event.GuardStage, event.GuardPermitStage = "execution_permit_initial", "scoped_current_operations_busy"
	event.StageAcceptedKnown, event.StageAccepted = true, false
	event.GuardCurrentKnown, event.GuardCurrent = false, false
	s.observe(event)
	bad := event
	bad.GuardStage, bad.GuardPermitStage = "private_password_guard", "https://user:secret@private/"
	s.observe(bad)
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	if err != nil {
		t.Fatal(err)
	}
	var projection struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal([]byte(encoded), &projection); err != nil || len(projection.Rows) != 2 {
		t.Fatal("actual bounded projection missing", err)
	}
	good, redacted := projection.Rows[0], projection.Rows[1]
	if good["event_kind"] != "scoped_select_return" || good["guard_stage"] != event.GuardStage ||
		good["guard_permit_stage"] != event.GuardPermitStage || good["stage_accepted_known"] != true ||
		good["stage_accepted"] != false || good["guard_current_known"] != false || good["fields_omitted"] != false {
		t.Fatal("candidate predicate projection lost closed facts or invented Current", good)
	}
	if redacted["guard_stage"] != "unspecified" || redacted["guard_permit_stage"] != "unspecified" || redacted["fields_omitted"] != true ||
		strings.Contains(encoded, "private_password_guard") || strings.Contains(encoded, "user:secret") {
		t.Fatal("arbitrary guard detail escaped closed projection")
	}
}

func TestRouteSelectionDiagnosticCaptureSelectStageMembershipAndBounds(t *testing.T) {
	for _, stage := range []string{"select_occurrence", "select_prepare", "select_rule", "select_target", "select_network", "select_resolve",
		"select_actor", "select_qualified", "select_panic", "select_context", "select_active", "select_metadata", "select_resolution",
		"select_local", "select_root", "select_source", "unspecified"} {
		omitted := false
		if got := routeSelectionCaptureOutcomeStage(stage, &omitted); got != stage || omitted {
			t.Fatal("actual candidate stage lost from existing bounded capture", stage, got)
		}
	}
	for _, stage := range []string{"prepare_panic", "prepare_network", "prepare_udp_observer", "prepare_capture", "prepare_permit",
		"prepare_root_index", "prepare_root_scope", "prepare_root_identity", "prepare_baseline_chain", "prepare_candidate_index",
		"prepare_candidate_root", "prepare_candidate_member", "prepare_candidate_override", "prepare_candidate_chain",
		"prepare_baseline_resolve", "prepare_candidate_resolve", "prepare_direct_tfo", "prepare_direction", "prepare_member_index"} {
		omitted := false
		if got := routeSelectionCaptureGuardStage(stage, &omitted); got != stage || omitted {
			t.Fatal("actual preparation guard lost from closed projection", stage, got)
		}
	}
	for _, stage := range []string{"prepare_permit/private-token", "scoped_current_private_secret", "scoped_cohort_current_not_a_real_code"} {
		for _, project := range []func(string, *bool) string{routeSelectionCaptureGuardStage, routeSelectionCapturePermitStage} {
			omitted := false
			if project(stage, &omitted) != "unspecified" || !omitted {
				t.Fatal("prefix or arbitrary text became a closed guard stage")
			}
		}
	}
}

func TestRouteSelectionDiagnosticCaptureKeepsRetainedBaselineRankBasis(t *testing.T) {
	omitted := false
	if got := routeSelectionCaptureRankBasis("transfer_baseline_retained", &omitted); got != "transfer_baseline_retained" || omitted {
		t.Fatal("retained baseline Rank basis was removed from closed diagnostic projection", got, omitted)
	}
	omitted = false
	if got := routeSelectionCaptureRankBasis("private_retention_basis", &omitted); got != "" || !omitted {
		t.Fatal("unknown Rank basis escaped closed diagnostic projection", got, omitted)
	}
}

func TestRouteSelectionDiagnosticCaptureExactCurrentStageIsNotAuthority(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	event.EventKind = "selection_return"
	event.Reason, event.PlanReason, event.PlanStage = "scoped_source_check_declined", "scoped_source_check_declined", "scoped_current_operations_busy"
	s.observe(event) // Detached projection unit only; no actual Current assertion.
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 1 || read.Rows[0].PlanStage != "scoped_current_operations_busy" || read.Rows[0].FieldsOmitted ||
		read.Rows[0].SelectorScoped || read.Rows[0].GuardCurrentKnown || read.Rows[0].ReviewValidationObserved || !read.Rows[0].OriginalRetained {
		t.Fatal("closed exact rejection stage changed or became an authority claim", read)
	}
}

func TestRouteSelectionDiagnosticCaptureExactCohortStageKeepsSourceDecline(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	event.EventKind = "selection_return"
	event.Reason, event.PlanReason, event.PlanStage = "scoped_source_check_declined", "scoped_source_check_declined", "scoped_cohort_current_store_busy"
	s.observe(event) // Detached closed-code model, not an actual lock diagnosis.
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 1 || read.Rows[0].PlanStage != "scoped_cohort_current_store_busy" || read.Rows[0].FieldsOmitted ||
		read.Rows[0].SelectorScoped || read.Rows[0].GuardCurrentKnown || !read.Rows[0].OriginalRetained {
		t.Fatal("Core cohort rejection became authority or lost exact local stage", read)
	}
}

func TestRouteSelectionDiagnosticCaptureSuccessfulSelectionKeepsColdReadStage(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	for _, c := range []struct{ stage, reason string }{
		{"scoped_learning_read_resumed_passive_health", "confirmed_scoped_native_rank"},
		{"scoped_learning_read_entry_missing", "confirmed_scoped_native_rank"},
		{"scoped_learning_read_native_unauthenticated_raw_load", "confirmed_scoped_native_rank"},
		{"scoped_learning_read_native_unauthenticated_uncertain_persist", "confirmed_scoped_native_rank"},
		{"scoped_learning_read_native_unauthenticated_postpersist_flow_withdraw", "confirmed_scoped_native_rank"},
		{"", "confirmed_temporary_scoped_native_branch"},
		{"", "confirmed_persistent_scoped_native_recipe"},
	} {
		encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
		begin := decodeSelectionCapture(t, encoded, err)
		s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
		event := selectionCaptureModelEvent(s)
		event.EventKind, event.Reason, event.PlanReason = "selection_return", "scoped_single_primary_selected", c.reason
		event.PlanStage, event.RankBasis = c.stage, "original_rule_preferred"
		event.SelectorScoped, event.MetadataScoped, event.OriginalRetained = true, true, false
		s.observe(event) // Projection model only; no original Read or ticket minted.
		encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
		read := decodeSelectionCapture(t, encoded, err)
		if len(read.Rows) != 1 || read.Rows[0].FieldsOmitted || read.Rows[0].PlanStage != c.stage || read.Rows[0].PlanReason != c.reason ||
			read.Rows[0].RankBasis != "original_rule_preferred" || !read.Rows[0].SelectorScoped || !read.Rows[0].MetadataScoped || read.Rows[0].OriginalRetained {
			t.Fatal("bounded plan reason or cold read outcome lost behind successful scoped selection", c, read)
		}
	}
}

func TestRouteSelectionDiagnosticCaptureApplyStageKeepsReadIndependentAndRedactsUnknowns(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	event.EventKind, event.Reason = "selection_return", "scoped_selection_declined"
	event.PlanReason, event.PlanStage = "confirmed_scoped_native_rank", "scoped_learning_read_entry_missing"
	event.ApplyStage = "scoped_apply_primary_ticket"
	event.SelectorScoped, event.OriginalRetained = true, true
	s.observe(event) // Detached projection model, not a real ticket/Current witness.
	bad := event
	bad.ApplyStage = "https://user:secret@private/path"
	s.observe(bad)
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 2 || read.Rows[0].FieldsOmitted || read.Rows[0].ApplyStage != event.ApplyStage ||
		read.Rows[0].PlanStage != event.PlanStage || !read.Rows[0].OriginalRetained || read.Rows[0].MetadataScoped ||
		!read.Rows[1].FieldsOmitted || read.Rows[1].ApplyStage != "" || read.Complete || read.CallbacksJoined {
		t.Fatal("apply result lost/read overwritten/redaction or authority boundary changed", read)
	}
}

func TestRouteSelectionDiagnosticCaptureTerminalStateUnknownIsNotACK(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	event.EventKind, event.OutcomeStage = "scoped_observation_return", "mobile_terminal_claimed"
	event.ConnectionClosedKnown, event.ConnectionClosed = true, true
	event.TerminalCapturedKnown, event.TerminalCaptured = true, true
	event.TerminalClaimedKnown, event.TerminalClaimed = true, true
	event.StageAcceptedKnown, event.StageAccepted = true, true
	s.observe(event) // Projection model only, not a real Close/claim/ACK receipt.
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 1 || read.Rows[0].FieldsOmitted || !read.Rows[0].ConnectionClosedKnown || !read.Rows[0].ConnectionClosed ||
		!read.Rows[0].TerminalCapturedKnown || !read.Rows[0].TerminalCaptured || !read.Rows[0].TerminalClaimedKnown || !read.Rows[0].TerminalClaimed ||
		read.Rows[0].ObservationAdmittedKnown || read.Rows[0].ObservationAdmitted || read.Rows[0].TerminalPendingKnown || read.Complete || read.CallbacksJoined {
		t.Fatal("raw terminal claim became unobserved admission/ACK/complete proof", read)
	}
}

func TestRouteSelectionDiagnosticCaptureFirstIngestReturnKeepsClosedFactsAndRedactsUnknownError(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	event.EventKind, event.OutcomeStage = "scoped_observation_return", "mobile_terminal_ingest_first_return"
	event.ErrorCode = "core_learning_unavailable"
	event.ConnectionClosedKnown, event.ConnectionClosed = true, true
	event.TerminalPendingKnown, event.TerminalPending = true, true
	event.StageAcceptedKnown, event.StageAccepted = true, false
	s.observe(event) // Projection model only; not an actual Ingest/ACK receipt.
	bad := event
	bad.ErrorCode = "https://user:secret@private/path"
	s.observe(bad)
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 2 || read.Rows[0].FieldsOmitted || read.Rows[0].OutcomeStage != event.OutcomeStage ||
		read.Rows[0].ErrorCode != event.ErrorCode || !read.Rows[0].StageAcceptedKnown || read.Rows[0].StageAccepted ||
		read.Rows[0].StartedUnixNS != event.StartedUnixNS || read.Rows[0].FinishedUnixNS != event.FinishedUnixNS ||
		!read.Rows[1].FieldsOmitted || read.Rows[1].ErrorCode != "" || read.Complete || read.CallbacksJoined {
		t.Fatal("first ingest return lost closed facts/redaction or invented ACK/completeness", read)
	}
}

func TestRouteSelectionDiagnosticCaptureReviewProjectionIsBoundedAndOwnerScoped(t *testing.T) {
	owner, source := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	now := time.Now().UnixNano()
	// Projection-only input. Actual validator/phase/consent semantics are tested
	// separately through the existing Core review/journal fixtures.
	event := appservice.EnhancementGrantReviewDiagnosticResult{Phase: "execution", Stage: "catalog_capture_changed", Accepted: false,
		Publication: appservice.RuntimeCatalogPublication{OwnerEpoch: owner.OwnerEpoch, ArtifactSHA256: owner.ArtifactSHA256,
			NativeEpoch: source.NativeEpoch, RuleRevision: source.RuleRevision, ProxyRevision: source.ProxyRevision},
		RuleFingerprint: "sha256:" + strings.Repeat("a", 64), StartedUnixNS: now, FinishedUnixNS: now + 1}
	s.observeReviewValidation(event)
	foreign := event
	foreign.Publication.OwnerEpoch = "foreign-private-owner"
	s.observeReviewValidation(foreign)
	bad := event
	bad.Phase, bad.Stage, bad.RuleFingerprint = "private-phase", "https://user:password@private/", "private-rule-payload"
	s.observeReviewValidation(bad)
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 2 || read.FilteredCount != 1 || !read.Rows[0].ReviewValidationObserved || read.Rows[0].ReviewValidationAccepted ||
		read.Rows[0].ReviewValidationPhase != "execution" || read.Rows[0].ReviewValidationStage != "catalog_capture_changed" ||
		read.Rows[0].FieldsOmitted || !read.Rows[0].SourceMatchesBegin || !read.Rows[0].OwnerSameAtObservation ||
		read.Rows[0].SelectorScoped || read.Rows[0].GuardCurrentKnown || read.Rows[0].AdapterInvokedKnown ||
		!read.Rows[1].FieldsOmitted || read.SnapshotQuiescent || read.Complete || read.CallbacksJoined {
		t.Fatal("Core decision copy forged native allocation or lost source/privacy bounds", read)
	}
	for _, private := range []string{"foreign-private-owner", "private-phase", "user:password", "private-rule-payload"} {
		if strings.Contains(encoded, private) {
			t.Fatal("private review field escaped the memory projection")
		}
	}
}

func decodeSelectionCapture(t *testing.T, encoded string, err error) routeSelectionCaptureReport {
	t.Helper()
	if err != nil || len(encoded) > routeSelectionCaptureMaxJSON {
		t.Fatal("bounded diagnostic JSON", err, len(encoded))
	}
	var report routeSelectionCaptureReport
	if err := json.Unmarshal([]byte(encoded), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func selectionCaptureModelEvent(s *routeSelectionDiagnosticCapture) tunnel.RouteSelectionDiagnosticResult {
	now := time.Now().UnixNano()
	return tunnel.RouteSelectionDiagnosticResult{Reason: "scoped_selection_declined", PlanReason: "scoped_source_check_declined",
		PlanStage: "scoped_budget_exhausted", RuleFingerprint: "sha256:" + strings.Repeat("a", 64), RuleIndex: 7,
		Network: "tcp", DestinationPort: 443, SourcePort: 41234, Source: s.source,
		StartedUnixNS: now, FinishedUnixNS: now + 1, OriginalRetained: true}
}

func TestRouteSelectionDiagnosticCaptureActualSetupInvalidTokenAndDetachedRows(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	for _, args := range [][2]string{{"invalid", owner.ArtifactSHA256}, {owner.OwnerEpoch, "bad"}, {owner.OwnerEpoch, "sha256:" + strings.Repeat("0", 64)}} {
		if _, err := BeginRouteSelectionDiagnosticCaptureJSON(args[0], args[1]); err == nil {
			t.Fatal("invalid owner/artifact admitted diagnostic capture")
		}
	}
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	if begin.Closed || begin.Complete || begin.ReceivedCount != 0 || begin.MaxRows != 128 || begin.ExpiresUnixNS-begin.IssuedUnixNS != int64(60*time.Second) {
		t.Fatal("default/running observation falsely complete", begin)
	}
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	s.observe(event) // Projection-unit input only; not a request/native proof.
	event.Reason, event.SourcePort = "password_secret", 1
	encoded, err = ReadRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 1 || read.Rows[0].SourcePort != 41234 || read.Rows[0].Reason != "scoped_selection_declined" || !read.Rows[0].SourceMatchesBegin || !read.Rows[0].OwnerSameAtObservation || read.Complete {
		t.Fatal("detached original result not retained", read)
	}
	read.Rows[0].Reason = "mutated_client_copy"
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	ended := decodeSelectionCapture(t, encoded, err)
	if !ended.Closed || !ended.SnapshotQuiescent || ended.Complete || ended.CallbacksJoined || !ended.ObserverReleased || !ended.TimerReleased || ended.CloseReason != "ended" || ended.Rows[0].Reason != "scoped_selection_declined" {
		t.Fatal("End did not retire exact observation", ended)
	}
	for _, token := range []string{"", "rsdc1:" + strings.Repeat("0", 32), begin.CaptureToken + "extra"} {
		if _, err := ReadRouteSelectionDiagnosticCaptureJSON(token); err == nil {
			t.Fatal("unknown capture readable")
		}
		if _, err := EndRouteSelectionDiagnosticCaptureJSON(token); err == nil {
			t.Fatal("unknown End altered registration")
		}
	}
}

func TestRouteSelectionDiagnosticCaptureKeepsSourceAndRuleDifferencesWithoutAuthorityClaims(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	event := selectionCaptureModelEvent(s)
	event.Source.NativeEpoch++ // Different captured source; unit projection only.
	event.RuleFingerprint = "sha256:" + strings.Repeat("b", 64)
	s.observe(event)
	// A real owner clear, not a fabricated allocator/source check in callback.
	ClearRouteAuthorityOwner(owner.OwnerEpoch)
	s.observe(selectionCaptureModelEvent(s))
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) != 2 || read.Rows[0].SourceMatchesBegin || !read.Rows[0].OwnerSameAtObservation || !read.Rows[1].SourceMatchesBegin || read.Rows[1].OwnerSameAtObservation || read.FilteredCount != 0 {
		t.Fatal("source/owner differences hidden or represented as authority", read)
	}
}

func TestRouteSelectionDiagnosticCaptureBoundsRedactsAndDoesNotFakeComplete(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	bad := selectionCaptureModelEvent(s)
	bad.Reason, bad.PlanReason, bad.PlanStage = "password_secret", "https://user:secret@private/path", strings.Repeat("x", 10000)
	bad.RuleFingerprint, bad.Source.RuleRevision, bad.Network = "private-domain.example", "token-secret", "private-network"
	s.observe(bad)
	event := selectionCaptureModelEvent(s)
	event.StartedUnixNS = s.issued.UnixNano() - 1
	s.observe(event)
	event = selectionCaptureModelEvent(s)
	event.FinishedUnixNS = event.StartedUnixNS - 1
	s.observe(event)
	for i := 0; i < routeSelectionCaptureMaxRows+20; i++ {
		s.observe(selectionCaptureModelEvent(s))
	}
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	read := decodeSelectionCapture(t, encoded, err)
	if len(read.Rows) > 128 || read.DroppedCount == 0 || read.FilteredCount != 2 || read.Complete || !read.ObserverReleased || !read.TimerReleased || !read.Rows[0].FieldsOmitted {
		t.Fatal("bounded/lost diagnostic falsely complete", read)
	}
	for _, secret := range []string{"password_secret", "user:secret", "private-domain", "token-secret", "private-network", strings.Repeat("x", 100)} {
		if strings.Contains(encoded, secret) {
			t.Fatal("private or unbounded field escaped safe projection")
		}
	}
	if read.ReceivedCount != read.CompletedCallbackCount || read.ReceivedCount != read.RetainedCount+read.DroppedCount+read.FilteredCount || read.CallbacksInFlight != 0 {
		t.Fatal("loss accounting inconsistent", read)
	}
}

func TestRouteSelectionDiagnosticCaptureStaleEndAndExpiryReleaseOnlyOwnedObserver(t *testing.T) {
	owner, source := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	first := decodeSelectionCapture(t, encoded, err)
	encoded, err = BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	second := decodeSelectionCapture(t, encoded, err)
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(first.CaptureToken)
	old := decodeSelectionCapture(t, encoded, err)
	current := findRouteSelectionDiagnosticCapture(second.CaptureToken)
	if !old.Closed || old.CloseReason != "superseded" || !old.ObserverReleased || !old.TimerReleased || current.closed.Load() {
		t.Fatal("stale End removed or mislabeled successor")
	}
	// Short-lived projection-unit fixture runs the identical timer path. The
	// exported Begin's fixed 60s budget above is not shortened or overridden.
	now := time.Now()
	s := &routeSelectionDiagnosticCapture{token: "rsdc1:" + strings.Repeat("c", 32), owner: owner, source: source,
		issued: now, deadline: now.Add(10 * time.Millisecond), done: make(chan struct{}), timerDone: make(chan struct{})}
	s.start()
	select {
	case <-s.timerDone:
	case <-time.After(time.Second):
		t.Fatal("actual timer resources not released")
	}
	encoded, err = s.encode()
	expired := decodeSelectionCapture(t, encoded, err)
	if !expired.Closed || expired.CloseReason != "expired" || !expired.ObserverReleased || !expired.TimerReleased || !expired.SnapshotQuiescent || expired.Complete || expired.CallbacksJoined {
		t.Fatal("expiry falsely retained observer/timer", expired)
	}
	if current.closed.Load() {
		t.Fatal("short owned observer expiry closed previous registration")
	}
	current.close(1)
}

func TestRouteSelectionDiagnosticCaptureConcurrentCallbacksAndUnknownCleanupAreHonest(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	var workers sync.WaitGroup
	for i := 0; i < 8; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := 0; j < 30; j++ {
				s.observe(selectionCaptureModelEvent(s))
			}
		}()
	}
	workers.Wait()
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	ended := decodeSelectionCapture(t, encoded, err)
	if ended.ReceivedCount != 240 || ended.CompletedCallbackCount != 240 || ended.RetainedCount > 128 || ended.DroppedCount == 0 || ended.Complete || ended.CallbacksInFlight != 0 {
		t.Fatal("concurrent bounded accounting changed or falsely complete", ended)
	}
	// Explicit model unknown: no hidden assertion that End joins callbacks.
	s.inFlight.Add(1)
	encoded, err = s.encode()
	unknown := decodeSelectionCapture(t, encoded, err)
	s.inFlight.Add(-1)
	if unknown.Complete || unknown.SnapshotQuiescent || unknown.CallbacksJoined || unknown.CallbacksInFlight != 1 {
		t.Fatal("unknown callback cleanup represented as complete")
	}
}

func TestRouteSelectionDiagnosticCaptureFinalSetupRejectsActualOwnerOrPublicationChange(t *testing.T) {
	for _, change := range []string{"owner", "publication"} {
		t.Run(change, func(t *testing.T) {
			owner, source := routeSelectionCaptureFixture(t)
			encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
			first := decodeSelectionCapture(t, encoded, err)
			now := time.Now()
			next := &routeSelectionDiagnosticCapture{token: "rsdc1:" + strings.Repeat("f", 32), owner: owner, source: source,
				issued: now, deadline: now.Add(routeSelectionCaptureLifetime), done: make(chan struct{}), timerDone: make(chan struct{})}
			if change == "owner" {
				ClearRouteAuthorityOwner(owner.OwnerEpoch)
			} else {
				// Actual table re-publication, not a fabricated ruleauthority.Source.
				tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
			}
			if err := installRouteSelectionDiagnosticCapture(next); err == nil {
				t.Fatal("stale setup installed after actual owner/publication change")
			}
			if current := findRouteSelectionDiagnosticCapture(first.CaptureToken); current == nil || current.closed.Load() || routeSelectionCaptures.current != current || next.restore != nil || next.timer.Load() != nil {
				t.Fatal("rejected final setup retired prior capture or registered resources")
			}
		})
	}
}

func TestRouteSelectionDiagnosticCaptureLatePreinvokeObservationCannotClaimJoined(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
	begin := decodeSelectionCapture(t, encoded, err)
	s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
	value := selectionCaptureModelEvent(s)
	encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	ended := decodeSelectionCapture(t, encoded, err)
	if !ended.SnapshotQuiescent || ended.Complete || ended.CallbacksJoined {
		t.Fatal("balanced snapshot was confused with producer join", ended)
	}
	// Model the existing producer paused after its retired check and before
	// invocation: End cannot join that gap. A late call is filtered and counted,
	// and the immutable row set cannot grow or become authority.
	s.observe(value)
	encoded, err = ReadRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
	late := decodeSelectionCapture(t, encoded, err)
	if late.ReceivedCount != 1 || late.CompletedCallbackCount != 1 || late.FilteredCount != 1 || len(late.Rows) != 0 || late.Complete || late.CallbacksJoined || late.SnapshotQuiescent {
		t.Fatal("late pre-invoke callback hidden by End completeness", late)
	}
}

func TestRouteSelectionDiagnosticCaptureUntimedClosedStagesRemainUnknown(t *testing.T) {
	owner, _ := routeSelectionCaptureFixture(t)
	cases := [][2]string{{"scoped_pre_relay_guard_return", "pre_relay_before_handshake"}, {"scoped_pre_relay_guard_return", "pre_relay_after_handshake"}, {"scoped_trial_prepare_return", "trial_prepare_accepted"}, {"scoped_trial_prepare_return", "trial_prepare_candidate_not_current"}, {"scoped_trial_dial_gate_return", "trial_gate_reserve_declined"}, {"scoped_trial_dial_gate_return", "trial_gate_candidate_activated"}}
	for _, item := range cases {
		t.Run(item[1], func(t *testing.T) {
			encoded, err := BeginRouteSelectionDiagnosticCaptureJSON(owner.OwnerEpoch, owner.ArtifactSHA256)
			begin := decodeSelectionCapture(t, encoded, err)
			s := findRouteSelectionDiagnosticCapture(begin.CaptureToken)
			event := selectionCaptureModelEvent(s)
			event.EventKind, event.OutcomeStage = item[0], item[1]
			event.StartedUnixNS, event.FinishedUnixNS = 0, 0
			event.StageAcceptedKnown = true
			event.GuardCurrentKnown = true
			event.GuardCurrent = false
			s.observe(event)
			bad := event
			bad.OutcomeStage += "_private-secret"
			s.observe(bad)
			bad = event
			bad.EventKind = "selection_return"
			s.observe(bad)
			bad = event
			bad.FinishedUnixNS = 1
			s.observe(bad)
			bad = event
			bad.StartedUnixNS = 1
			s.observe(bad)
			bad = event
			bad.SourcePort = 0
			s.observe(bad)
			bad = event
			bad.Source.NativeEpoch++
			s.observe(bad)
			bad = event
			bad.Source.RuleRevision = "private-secret"
			s.observe(bad)
			bad = event
			bad.RuleFingerprint = "private-secret"
			s.observe(bad)
			bad = event
			bad.Network = "udp"
			s.observe(bad)
			currentRouteAuthorityOwner.Store(nil)
			s.observe(event)
			currentRouteAuthorityOwner.Store(owner)
			encoded, err = EndRouteSelectionDiagnosticCaptureJSON(begin.CaptureToken)
			end := decodeSelectionCapture(t, encoded, err)
			if len(end.Rows) != 1 || end.FilteredCount != 10 || end.DroppedCount != 0 {
				t.Fatal("untimed exception widened beyond exact closed source/event shape", end)
			}
			row := end.Rows[0]
			if row.EventKind != item[0] || row.OutcomeStage != item[1] || row.StartedUnixNS != 0 || row.FinishedUnixNS != 0 || row.ElapsedNS != 0 || !row.FieldsOmitted || !row.SourceMatchesBegin || !row.OwnerSameAtObservation || !row.GuardCurrentKnown || row.GuardCurrent || end.SnapshotQuiescent || end.CallbacksJoined || end.Complete {
				t.Fatal("unsampled clock fabricated timing/authority/complete", row, end)
			}
			if strings.Contains(encoded, "private-secret") {
				t.Fatal("unknown source or outcome leaked")
			}
			s.observe(event)
			if s.filtered.Load() != end.FilteredCount+1 {
				t.Fatal("untimed closed event bypassed capture close")
			}
		})
	}
}

func TestRouteSelectionDiagnosticCaptureTrialEnumsAreExactAndIndependentOfClock(t *testing.T) {
	stages := map[string][]string{
		"scoped_trial_prepare_return":   {"trial_prepare_context_missing", "trial_prepare_context_done", "trial_prepare_baseline_missing", "trial_prepare_candidate_missing", "trial_prepare_same_selection", "trial_prepare_permit_missing", "trial_prepare_permit_not_current", "trial_prepare_baseline_actor_missing", "trial_prepare_candidate_actor_missing", "trial_prepare_occurrence_missing", "trial_prepare_occurrence_mismatch", "trial_prepare_occurrence_inactive", "trial_prepare_baseline_consumed", "trial_prepare_candidate_consumed", "trial_prepare_candidate_has_trial", "trial_prepare_baseline_identity_mismatch", "trial_prepare_candidate_identity_mismatch", "trial_prepare_permit_mismatch", "trial_prepare_resolution_mismatch", "trial_prepare_candidate_not_current", "trial_prepare_timeout_below_min", "trial_prepare_timeout_above_max", "trial_prepare_accepted"},
		"scoped_trial_dial_gate_return": {"trial_gate_candidate_absent", "trial_gate_permit_absent", "trial_gate_permit_not_current", "trial_gate_candidate_not_current", "trial_gate_reserve_declined", "trial_gate_post_reserve_permit_not_current", "trial_gate_post_reserve_candidate_not_current", "trial_gate_candidate_activated"},
		"scoped_pre_relay_guard_return": {"pre_relay_before_handshake", "pre_relay_after_handshake"},
	}
	for event, values := range stages {
		for _, stage := range values {
			omitted := false
			if routeSelectionCaptureEvent(event, &omitted) != event || omitted || !routeSelectionCaptureUntimedStage(event, stage) || routeSelectionCaptureOutcomeStage(stage, &omitted) != stage || omitted {
				t.Fatal("closed trial stage lost", event, stage)
			}
			if routeSelectionCaptureUntimedStage(event, stage+"_private") || routeSelectionCaptureUntimedStage("selection_return", stage) {
				t.Fatal("closed event/stage exception became prefix or generic clock allowance")
			}
		}
	}
}

func TestShortExplorationMobileDiagnosticKeepsSeparateRankBasis(t *testing.T) {
	const basis = "short_connection_exploration"
	var omitted bool
	if routeSelectionCaptureRankBasis(basis, &omitted) != basis || omitted {
		t.Fatal("mobile capture dropped the actual short-connection rank basis")
	}
}
