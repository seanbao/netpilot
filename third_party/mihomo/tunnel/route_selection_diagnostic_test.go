package tunnel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/log"
)

func TestRouteSelectionDebugReasonsPreserveOriginalBoundary(t *testing.T) {
	previousProxies, previousProviders, previousLevel := Proxies(), Providers(), log.Level()
	ClearRouteResolutionSelector()
	t.Cleanup(func() {
		ClearRouteResolutionSelector()
		UpdateProxies(previousProxies, previousProviders)
		log.SetLevel(previousLevel)
	})
	original := &routeResolutionTestProxy{name: "AUTO", adapterType: C.Selector}
	direct := &routeResolutionTestProxy{name: "DIRECT", adapterType: C.Direct}
	UpdateProxies(map[string]C.Proxy{"AUTO": original, "DIRECT": direct}, nil)
	log.SetLevel(log.DEBUG)
	sub := log.Subscribe()
	defer log.UnSubscribe(sub)
	resolution := RouteResolution{Kind: RouteResolutionProfileFallback, Mode: "rule", RuleType: "Match", OriginalAdapter: "AUTO", Host: "alpha.business.run-nonce.targetlab.test", DestinationPort: 443, Network: "tcp"}
	base := RouteResolutionSelection{Adapter: "DIRECT", Enforce: true, SnapshotGeneration: 7, PlanIdentitySHA256: "sha256:" + strings.Repeat("a", 64), DiagnosticReason: "cold_fallback"}
	for _, tc := range []struct {
		name       string
		selector   RouteResolutionSelector
		wantReason string
		want       C.Proxy
	}{
		{"selector missing", nil, "selector_missing", original},
		{"snapshot missing", func(RouteResolution) RouteResolutionSelection {
			return RouteResolutionSelection{DiagnosticReason: "snapshot_missing"}
		}, "snapshot_missing", original},
		{"ungranted diagnostic decline", func(RouteResolution) RouteResolutionSelection {
			return RouteResolutionSelection{DiagnosticReason: "scope_grant_required"}
		}, "scope_grant_required", original},
		{"panic contained", func(RouteResolution) RouteResolutionSelection { panic("private exception") }, "selector_panic", original},
		{"invalid identity", func(RouteResolution) RouteResolutionSelection { v := base; v.PlanIdentitySHA256 = "bad"; return v }, "selection_identity_invalid", original},
		{"invalid scope", func(RouteResolution) RouteResolutionSelection { v := base; v.TargetScopeEpoch = 1; return v }, "selection_scope_invalid", original},
		{"missing adapter", func(RouteResolution) RouteResolutionSelection { v := base; v.Adapter = "MISSING"; return v }, "primary_adapter_missing", original},
		{"observation only", func(RouteResolution) RouteResolutionSelection { v := base; v.Enforce = false; return v }, "observe_only", original},
		{"enforced primary", func(RouteResolution) RouteResolutionSelection { return base }, "primary_selected", direct},
	} {
		t.Run(tc.name, func(t *testing.T) {
			SetRouteResolutionSelector(tc.selector)
			metadata := &C.Metadata{NetWork: C.TCP, SrcPort: 41504}
			if got := applyRouteResolutionSelection(metadata, original, resolution); got != tc.want {
				t.Fatalf("diagnostics changed selected adapter: %v", got)
			}
			select {
			case event := <-sub:
				if event.LogLevel != log.DEBUG || !strings.Contains(event.Payload, "[NetPilotRouteSelection] reason="+tc.wantReason+" ") ||
					!strings.Contains(event.Payload, `host="alpha.business.run-nonce.targetlab.test"`) ||
					!strings.Contains(event.Payload, "source_port=41504") || strings.Contains(event.Payload, "private exception") {
					t.Fatalf("wrong diagnostic: %#v", event)
				}
			case <-time.After(time.Second):
				t.Fatal("missing bounded selection diagnostic")
			}
		})
	}
}

type diagnosticPrivateError struct{}

func (diagnosticPrivateError) Error() string { panic("diagnostics must not read error text") }

func TestScopedDialDiagnosticSafeProjectionAndClosedEnums(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, ""}, {diagnosticPrivateError{}, "other"},
		{C.ErrScopedExecutionRevoked, "scoped_execution_revoked"}, {C.ErrTransferPathChanged, "transfer_path_changed"},
		{errRouteScopedTCPReturnedConnection, "returned_connection"}, {errRouteScopedTCPAttemptBudget, "attempt_budget"},
		{context.Canceled, "cancelled"}, {context.DeadlineExceeded, "deadline"},
		{&C.HTTPConnectError{StatusCode: 502}, "proxy_connect_rejected"},
		{errors.Join(C.ErrScopedExecutionRevoked, diagnosticPrivateError{}), "scoped_execution_revoked"},
	} {
		if got := routeSelectionDiagnosticDialError(tc.err); got != tc.want {
			t.Fatal("closed typed dial error changed", got, tc.want)
		}
	}
	if got := routeSelectionDiagnosticCandidateHash("private-adapter-name/private-runtime-identity"); !routeNativeHash(got) || strings.Contains(got, "private") {
		t.Fatal("opaque candidate identity escaped safe hash projection", got)
	}
	valid := "sha256:" + strings.Repeat("a", 64)
	if routeSelectionDiagnosticCandidateHash(valid) != valid || routeSelectionDiagnosticCandidateHash("") != "" || routeSelectionDiagnosticCandidateHash(strings.Repeat("x", 4097)) != "" {
		t.Fatal("candidate identity hash bounds changed")
	}
	if routeSelectionDiagnosticRankBasis("original_rule_preferred") != "original_rule_preferred" || routeSelectionDiagnosticRankBasis("transfer_baseline_retained") != "transfer_baseline_retained" ||
		routeSelectionDiagnosticRankBasis("password_secret") != "unspecified" || routeSelectionDiagnosticDialStage(255) != "unspecified" {
		t.Fatal("raw code escaped diagnostic closed enums")
	}
	// Disabled observation must return before touching any actor/name/facts.
	var disabled *routeSelectionDiagnosticObserver
	disabled.publishScopedDial("scoped_attempt_return", nil, &routeScopedProxy{}, time.Time{}, 0, 0, false, false, false, false, false, diagnosticPrivateError{}, diagnosticPrivateError{}, true)
}

func TestRouteSelectionErrorLevelDoesNotPublishOrReadProxyIdentity(t *testing.T) {
	previous := log.Level()
	log.SetLevel(log.ERROR)
	defer log.SetLevel(previous)
	sub := log.Subscribe()
	defer log.UnSubscribe(sub)
	logRouteSelectionDiagnostic(nil, RouteResolution{}, RouteResolutionSelection{}, "selector_missing", diagnosticPanicProxy{})
	// Debugln normally still publishes events at ERROR. A sentinel proves our
	// helper published none, without relying on a timing-based absence check.
	log.Debugln("route-selection-test-sentinel")
	select {
	case event := <-sub:
		if event.Payload != "route-selection-test-sentinel" {
			t.Fatalf("ERROR mode emitted diagnostic: %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("missing sentinel")
	}
}

type diagnosticPanicProxy struct{ C.Proxy }

func (diagnosticPanicProxy) Name() string { panic("identity must not be read outside DEBUG") }

func TestRouteSelectionDiagnosticIdentityIsBoundedAndCannotLogCredentials(t *testing.T) {
	previous := log.Level()
	log.SetLevel(log.DEBUG)
	defer log.SetLevel(previous)
	sub := log.Subscribe()
	defer log.UnSubscribe(sub)
	logRouteSelectionDiagnostic(nil, RouteResolution{Host: "user:secret@example.test/path", DestinationIP: "192.0.2.1%private-zone", OriginalAdapter: "https://name:password@host", RuleType: strings.Repeat("x", 5000), Kind: "bad\nkind"}, RouteResolutionSelection{DiagnosticReason: "raw-private-error"}, "raw-private-error", nil)
	select {
	case event := <-sub:
		if len(event.Payload) > 2048 || strings.Contains(event.Payload, "secret") || strings.Contains(event.Payload, "password") || strings.Contains(event.Payload, "private-zone") || strings.Contains(event.Payload, "raw-private-error") || strings.Contains(event.Payload, "\n") {
			t.Fatalf("unbounded or sensitive diagnostic: %q", event.Payload)
		}
		if !strings.Contains(event.Payload, "reason=unspecified") || !strings.Contains(event.Payload, `host="<omitted>"`) {
			t.Fatalf("missing redaction: %q", event.Payload)
		}
	case <-time.After(time.Second):
		t.Fatal("missing diagnostic")
	}
	if got := routeSelectionDiagnosticIP("2001:db8::1"); got != "2001:db8::1" {
		t.Fatalf("lost IPv6 identity: %s", got)
	}
}

func TestScopedRouteSelectionDiagnosticCodesRemainInertAndClosed(t *testing.T) {
	for _, code := range []string{
		"scope_grant_required",
		"scoped_source_check_declined", "scoped_candidate_check_declined",
		"scoped_target_prepare_declined", "scoped_budget_exhausted",
		"scoped_selection_declined", "confirmed_scoped_native_rank",
		"confirmed_temporary_scoped_native_branch", "confirmed_persistent_scoped_native_recipe",
		"scoped_learning_read_resumed_passive_health", "scoped_learning_read_accepted", "scoped_learning_read_learner_current", "scoped_learning_read_native_time", "scoped_learning_read_key_invalid",
		"scoped_learning_read_view_missing", "scoped_learning_read_view_time", "scoped_learning_read_entry_missing", "scoped_learning_read_native_unauthenticated",
		"scoped_learning_read_native_unauthenticated_raw_load", "scoped_learning_read_native_unauthenticated_uncertain_persist", "scoped_learning_read_native_unauthenticated_postpersist_flow_withdraw",
		"scoped_learning_read_candidates_changed", "scoped_learning_read_evidence_declined", "scoped_learning_read_health_empty", "scoped_learning_read_health_expired",
		"scoped_learning_read_final_current", "scoped_learning_read_health_chain_withdrawn", "scoped_learning_read_health_chain_not_current",
		"scoped_cohort_current_store_busy", "scoped_cohort_current_catalog_pointer", "scoped_cohort_current_lease_core_current", "scoped_cohort_current_validator_source",
	} {
		if got := routeSelectionDiagnosticCode(code); got != code {
			t.Fatalf("actual bounded scoped stage lost: %q", got)
		}
	}
	for _, raw := range []string{"scope_grant_required/password", "scoped_source_check_declined/password", "scoped_raw_private_error", "scoped_source_check_declined\nsecret"} {
		if got := routeSelectionDiagnosticCode(raw); got != "unspecified" {
			t.Fatalf("arbitrary diagnostic escaped allowlist: %q", got)
		}
	}
}

func TestScopedSelectReturnProjectionIsClosedAndPassive(t *testing.T) {
	if routeSelectionDiagnosticSelectStage(255) != "unspecified" || routeSelectionDiagnosticGuardStage("prepare_capture/password") != "unspecified" {
		t.Fatal("unknown/private candidate stage escaped closed projection")
	}
	for _, stage := range []string{"prepare_panic", "prepare_network", "prepare_udp_observer", "prepare_capture", "prepare_permit", "prepare_root_index", "prepare_root_scope", "prepare_root_identity", "prepare_baseline_chain", "prepare_candidate_index", "prepare_candidate_root", "prepare_candidate_member", "prepare_candidate_override", "prepare_candidate_chain", "prepare_baseline_resolve", "prepare_candidate_resolve", "prepare_direct_tfo", "prepare_direction", "prepare_member_index"} {
		if routeSelectionDiagnosticGuardStage(stage) != stage {
			t.Fatal("original prepare stage omitted", stage)
		}
	}
	var captured RouteSelectionDiagnosticResult
	observer := &routeSelectionDiagnosticObserver{observe: func(row RouteSelectionDiagnosticResult) { captured = row; panic("private observer payload") }}
	observer.publishScopedSelect(RouteResolution{RuleFingerprint: "actual-fingerprint", Network: "tcp", DestinationPort: 443},
		&RouteScopedExecution{candidateIdentity: "private-name/private-id", direction: "proxy"}, time.Now(), diagnosticScopedSelectOccurrence, false, routeScopedCurrentDiagnostic{}, nil)
	if captured.EventKind != "scoped_select_return" || !captured.StageAcceptedKnown || captured.StageAccepted || captured.GuardCurrentKnown || captured.GuardStage != "" ||
		captured.ReturnedConnection || captured.AdapterInvokedKnown || !routeNativeHash(captured.CandidateSHA256) || strings.Contains(captured.CandidateSHA256, "private") {
		t.Fatal("detached candidate projection fabricated authority or leaked identity", captured)
	}
	if routeSelectionDiagnosticSelectError(ErrRouteAuthorityChanged) != "native_authority_changed" || routeSelectionDiagnosticSelectError(ErrRouteNativeBranchUnsupported) != "native_branch_unsupported" {
		t.Fatal("original typed prepare error was discarded")
	}
	if routeSelectionDiagnosticSelectError(errors.New("user:password@private/error")) != "unspecified" {
		t.Fatal("unknown candidate error escaped closed projection")
	}
}

func TestShortExplorationDiagnosticKeepsSeparateRankBasis(t *testing.T) {
	const basis = "short_connection_exploration"
	if routeSelectionDiagnosticRankBasis(basis) != basis || routeSelectionDiagnosticRankBasis("unreviewed-new-label") != "unspecified" {
		t.Fatal("short connection selection lost its bounded native diagnostic reason")
	}
}
