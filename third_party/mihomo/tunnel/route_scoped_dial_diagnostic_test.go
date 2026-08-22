package tunnel_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

// Real local CONNECT rejection / SOCKS setup and native scoped occurrence.
// Existing trusted permit fixture is not Core grant or Android authority proof.
func TestScopedDialDiagnosticActualReturnsFallbackAndRevocationRemainOriginal(t *testing.T) {
	for _, scenario := range []string{"success", "typed_502", "502_then_fallback", "502_then_revoked_fallback", "post_success_revoke", "initial_revoke", "observer_panic"} {
		t.Run(scenario, func(t *testing.T) {
			scopedTestConfig(t)
			var permit *scopedTestPermit
			port, hits, _ := scopedTestSocksPeer(t, func() {
				if scenario == "post_success_revoke" {
					permit.live.Store(false)
				}
			})
			direct := adapter.NewProxy(outbound.NewDirect())
			good := scopedTestSocketLeaf(t, "private-success-name", port)
			var bad C.Proxy
			var rejected <-chan error
			if scenario == "typed_502" || scenario == "502_then_fallback" || scenario == "502_then_revoked_fallback" {
				bad, rejected = scopedDiagnosticHTTP502(t)
			}
			members := []C.Proxy{direct, good}
			if bad != nil {
				members = append(members, bad)
			}
			rootSelector, rootProxy := nativeInspectionSelector(t, "private-root-name", "DIRECT", direct, members)
			UpdateProxies(map[string]C.Proxy{"private-root-name": rootProxy, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("private-root-name")}, nil, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal("actual original rule binding", err)
			}
			capture, rows := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, rows, "private-root-name")
			goodRow := nativeInspectionNamed(t, rows, "private-success-name")
			permit = &scopedTestPermit{facts: scopedTestFacts(capture, root)}
			permit.live.Store(true)
			if scenario == "502_then_revoked_fallback" {
				// Only this TEST-owned existing outcome port publishes an actual
				// selector change after the typed adapter-error fact. Diagnostic
				// callbacks remain read-only. This reaches the original next-actor
				// guard; an earlier permit withdrawal correctly terminates instead.
				permit.observer = func(outcome *RouteScopedTCPOutcome) {
					if outcome.Facts().Kind == "adapter_error" {
						rootSelector.ForceSet("private-success-name")
					}
				}
			}
			prepare := func(member string) *RouteScopedExecution {
				execution, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member, Network: C.TCP, AddressFamily: "any"})
				if err != nil {
					t.Fatal(err)
				}
				return execution
			}
			goodExecution := prepare(goodRow.ObjectID)
			var badExecution *RouteScopedExecution
			if bad != nil {
				badExecution = prepare(nativeInspectionNamed(t, rows, "private-rejected-name").ObjectID)
			}
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				first := goodExecution.Select(r)
				if badExecution != nil {
					first = badExecution.Select(r)
					if scenario == "502_then_fallback" || scenario == "502_then_revoked_fallback" {
						first = PrepareRouteScopedTCPSequence(context.Background(), []*RouteScopedSelection{first, goodExecution.Select(r)})
					}
				}
				if first == nil || !BindRouteScopedTCPSelectionFacts(context.Background(), first, RouteScopedTCPSelectionFacts{RankBasis: "original_rule_preferred", RankSelectedCandidateIdentity: first.CandidateIdentity()}) {
					t.Fatal("original scoped rank/sequence preparation failed")
				}
				return RouteResolutionSelection{ScopedExecution: first}
			})
			var observed []RouteSelectionDiagnosticResult
			restore := SetRouteSelectionDiagnosticObserver(func(value RouteSelectionDiagnosticResult) {
				if scenario == "observer_panic" {
					panic("private observer error must not alter original route")
				}
				observed = append(observed, value)
			})
			defer restore()
			metadata := scopedTestMetadata(C.TCP)
			metadata.SrcPort = 41234
			selected, err := ScopedExecutionTestResolve(metadata)
			if err != nil || selected == rootProxy || metadata.RouteScopedExecution == nil {
				t.Fatal("actual scoped selection lost", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if scenario == "initial_revoke" {
				// Exercise the original actor's early refusal directly: the whole
				// caller would correctly reject before this actor is invoked.
				permit.live.Store(false)
				conn, err := selected.DialContext(ctx, metadata)
				if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) || hits.Load() != 0 {
					t.Fatal("initially withdrawn actor allocated a connection", err, hits.Load())
				}
				attempts := 0
				for _, value := range observed {
					if value.EventKind == "scoped_trial_dial_gate_return" {
						t.Fatal("direct actor refusal invented an uninvoked whole-dial trial gate", value)
					}
					if value.EventKind != "scoped_attempt_return" {
						continue
					}
					attempts++
					if value.OutcomeStage != "actor_initial_guard_declined" || value.GuardCurrentKnown || value.GuardStage != "" || value.GuardPermitStage != "" ||
						value.AdapterInvoked || value.ReturnedConnection || value.ErrorCode != "scoped_execution_revoked" {
						t.Fatal("unexecuted post-adapter check minted a guard result", value)
					}
				}
				if attempts != 1 {
					t.Fatal("initial refusal did not retain one original actor return", attempts)
				}
				return
			}
			conn, err := ScopedExecutionTestTCP(ctx, selected, metadata)
			if scenario == "typed_502" {
				var rejection *C.HTTPConnectError
				if conn != nil || !errors.As(err, &rejection) || rejection.StatusCode != 502 || hits.Load() != 0 {
					t.Fatal("original typed CONNECT rejection changed", err, hits.Load())
				}
			} else if scenario == "502_then_revoked_fallback" {
				if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) || hits.Load() != 0 {
					t.Fatal("fallback admission after actual withdrawal allocated socket", err, hits.Load())
				}
			} else if scenario == "post_success_revoke" {
				if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) || hits.Load() != 1 {
					t.Fatal("original late connection refusal changed", err, hits.Load())
				}
			} else {
				if err != nil || conn == nil || hits.Load() != 1 {
					t.Fatal("actual original socket return changed", err, hits.Load())
				}
				_ = conn.Close()
			}
			if rejected != nil {
				select {
				case peerErr := <-rejected:
					if peerErr != nil {
						t.Fatal("actual CONNECT peer", peerErr)
					}
				case <-time.After(time.Second):
					t.Fatal("actual CONNECT reply missing")
				}
			}
			if scenario == "observer_panic" {
				return // Exact successful socket/one call above proves containment.
			}
			attempts := []RouteSelectionDiagnosticResult{}
			var whole, selection, trialGate RouteSelectionDiagnosticResult
			originalEvents, closeEvents, selectEvents, trialGateEvents := 0, 0, 0, 0
			for _, value := range observed {
				if value.EventKind == "scoped_select_return" {
					selectEvents++
					if value.SourcePort != 41234 || value.DestinationPort != 443 || value.RuleFingerprint == "" || value.Source != capture.Source() ||
						!value.StageAcceptedKnown || !value.StageAccepted || value.OutcomeStage != "select_qualified" ||
						!value.GuardCurrentKnown || !value.GuardCurrent || value.RankBasis != "" || value.RankCandidateSHA256 != "" ||
						len(value.CandidateSHA256) != 71 || !value.CandidateDirectionKnown || value.CandidateDirect ||
						value.AdapterInvokedKnown || value.ReturnedConnection || value.FinishedUnixNS < value.StartedUnixNS {
						t.Fatal("actual pre-Rank candidate return fabricated rank/dial or lost safe source", value)
					}
					continue
				}
				if value.EventKind == "scoped_trial_dial_gate_return" {
					trialGateEvents++
					trialGate = value
					// This fixture has no trial candidate. Its original whole-dial
					// gate reports that absence without borrowing the ranked actor's
					// candidate, executing a guard, or inventing a sampled clock.
					if value.SourcePort != 41234 || value.DestinationPort != 443 || value.RuleFingerprint == "" ||
						value.Source != capture.Source() || value.RuleIndex != 0 || value.Network != "tcp" ||
						!value.SelectorScoped || !value.MetadataScoped || value.RankBasis != "original_rule_preferred" ||
						!strings.HasPrefix(value.RankCandidateSHA256, "sha256:") || len(value.RankCandidateSHA256) != 71 ||
						value.OutcomeStage != "trial_gate_candidate_absent" || !value.StageAcceptedKnown || value.StageAccepted ||
						value.CandidateSHA256 != "" || value.CandidateDirectionKnown || value.CandidateDirect ||
						value.GuardCurrentKnown || value.GuardCurrent || value.GuardStage != "" || value.GuardPermitStage != "" ||
						value.StartedUnixNS != 0 || value.FinishedUnixNS != 0 || value.AttemptCount != 0 ||
						value.AdapterInvokedKnown || value.AdapterInvoked || value.ReturnedConnection || value.AdapterErrorKnown ||
						value.ErrorCode != "" || value.AdapterErrorCode != "" || value.OriginalRetained ||
						value.ConnectionClosedKnown || value.ConnectionClosed || value.ObservationAdmittedKnown || value.ObservationAdmitted ||
						value.TerminalCapturedKnown || value.TerminalCaptured || value.TerminalPendingKnown || value.TerminalPending ||
						value.TerminalClaimedKnown || value.TerminalClaimed || value.Reason != "" || value.PlanReason != "" ||
						value.PlanStage != "" || value.ApplyStage != "" {
						t.Fatal("candidate-absent trial gate lost source/rank or invented candidate/guard/dial facts", value)
					}
					continue
				}
				if value.SourcePort != 41234 || value.DestinationPort != 443 || value.RuleFingerprint == "" || value.Source != capture.Source() || value.RankBasis != "original_rule_preferred" || !strings.HasPrefix(value.RankCandidateSHA256, "sha256:") || len(value.RankCandidateSHA256) != 71 || len(value.CandidateSHA256) != 71 || !value.CandidateDirectionKnown || value.CandidateDirect || value.FinishedUnixNS < value.StartedUnixNS {
					t.Fatal("detached diagnostic lost actual safe source/rank fact", value)
				}
				switch value.EventKind {
				case "selection_return":
					originalEvents++
					selection = value
					if value.ApplyStage != "scoped_apply_applied" {
						t.Fatal("actual Native actor did not retain original successful apply decision", value.ApplyStage)
					}
				case "scoped_attempt_return":
					originalEvents++
					attempts = append(attempts, value)
				case "scoped_whole_dial_return":
					originalEvents++
					whole = value
				case "scoped_observation_return":
					closeEvents++
					if value.OutcomeStage != "native_close_no_flow" || !value.ConnectionClosedKnown || !value.ConnectionClosed ||
						value.ObservationAdmittedKnown || value.TerminalCapturedKnown || value.TerminalClaimedKnown || value.GuardCurrentKnown {
						t.Fatal("non-flow Close diagnostic invented admission/terminal/authority", value)
					}
				default:
					t.Fatal("unrecognized diagnostic event")
				}
			}
			wantAttempts := 1
			if scenario == "502_then_fallback" {
				wantAttempts = 2
			}
			wantSelects := 1
			if badExecution != nil {
				wantSelects++ // The original selector prepares good before bad.
			}
			if scenario == "502_then_fallback" || scenario == "502_then_revoked_fallback" {
				wantSelects++ // Original sequence also prepares the fallback.
			}
			if selectEvents != wantSelects {
				t.Fatal("candidate observer repeated/missed actual original Select calls", selectEvents, wantSelects)
			}
			if trialGateEvents != 1 || trialGate.RankCandidateSHA256 != selection.RankCandidateSHA256 {
				t.Fatal("whole dial repeated/missed its original trial gate or changed the original ranked candidate", trialGateEvents, trialGate, selection)
			}
			if originalEvents != wantAttempts+2 || len(attempts) != wantAttempts || selection.Reason != "scoped_single_primary_selected" || whole.AttemptCount != uint32(wantAttempts) || whole.AdapterInvokedKnown || whole.AdapterErrorKnown {
				t.Fatal("observer repeated/missed original calls or fabricated whole guards", observed)
			}
			// Only these successful returns reach the original whole-final
			// check. Its newly captured result is known, not a repeated Current.
			wantFinalGuard := scenario == "success" || scenario == "502_then_fallback"
			if whole.GuardCurrentKnown != wantFinalGuard || whole.GuardCurrent != wantFinalGuard || whole.GuardPermitStage != "" ||
				wantFinalGuard && whole.GuardStage != "accepted" || !wantFinalGuard && whole.GuardStage != "" {
				t.Fatal("whole-final diagnostic invented a check or missed its original return", whole, wantFinalGuard)
			}
			wantClose := 0
			if scenario == "success" || scenario == "502_then_fallback" {
				wantClose = 1
			}
			if closeEvents != wantClose {
				t.Fatal("new Close stage count changed original socket behavior", closeEvents, wantClose)
			}
			for _, attempt := range attempts {
				if attempt.AttemptCount != 1 || !attempt.AdapterInvokedKnown || !attempt.AdapterInvoked || !attempt.GuardCurrentKnown || !attempt.AdapterErrorKnown {
					t.Fatal("attempt count/actual adapter invocation lost", attempt)
				}
			}
			switch scenario {
			case "502_then_revoked_fallback":
				if whole.OutcomeStage != "whole_attempt_admission_declined" || whole.ErrorCode != "scoped_execution_revoked" || whole.CandidateSHA256 == selection.CandidateSHA256 || whole.RankCandidateSHA256 != selection.CandidateSHA256 || whole.AttemptCount != 1 || whole.ReturnedConnection || whole.GuardCurrentKnown || !attempts[0].GuardCurrent || attempts[0].OutcomeStage != "actor_adapter_error" || attempts[0].ErrorCode != "proxy_connect_rejected" {
					t.Fatal("whole rejection described returned primary instead of actual failed fallback", attempts, whole, selection)
				}
			case "typed_502":
				if attempts[0].OutcomeStage != "actor_adapter_error" || attempts[0].ErrorCode != "proxy_connect_rejected" || attempts[0].AdapterErrorCode != "proxy_connect_rejected" || !attempts[0].GuardCurrent || attempts[0].ReturnedConnection || whole.OutcomeStage != "whole_attempts_exhausted" || whole.ErrorCode != "proxy_connect_rejected" || whole.ReturnedConnection {
					t.Fatal("actual typed rejection mislabeled", attempts, whole)
				}
			case "post_success_revoke":
				if attempts[0].OutcomeStage != "actor_post_adapter_guard_declined" || attempts[0].ErrorCode != "scoped_execution_revoked" || attempts[0].AdapterErrorCode != "" || attempts[0].GuardCurrent || !attempts[0].ReturnedConnection || whole.ReturnedConnection || whole.ErrorCode != "scoped_execution_revoked" {
					t.Fatal("closed late adapter connection confused with returned whole conn", attempts, whole)
				}
				if attempts[0].GuardStage != "execution_permit_initial" || attempts[0].GuardPermitStage != "unspecified" {
					t.Fatal("original post-adapter permit decline lost its bounded predicate", attempts[0].GuardStage, attempts[0].GuardPermitStage)
				}
			case "502_then_fallback":
				if attempts[0].ErrorCode != "proxy_connect_rejected" || attempts[0].ReturnedConnection || !attempts[1].ReturnedConnection || attempts[1].ErrorCode != "" || attempts[0].CandidateSHA256 == attempts[1].CandidateSHA256 || attempts[1].RankCandidateSHA256 != attempts[0].CandidateSHA256 || whole.CandidateSHA256 != attempts[1].CandidateSHA256 || whole.OutcomeStage != "whole_returned_connection" || !whole.ReturnedConnection {
					t.Fatal("ordered real fallback diagnostic changed rank or attempt custody", attempts, whole)
				}
			default:
				if !attempts[0].ReturnedConnection || attempts[0].OutcomeStage != "actor_returned_connection" || attempts[0].ErrorCode != "" || !whole.ReturnedConnection || whole.OutcomeStage != "whole_returned_connection" {
					t.Fatal("original successful return mislabeled", attempts, whole)
				}
			}
		})
	}
}

func scopedDiagnosticHTTP502(t *testing.T) (C.Proxy, <-chan error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	peer := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			peer <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		request, err := http.ReadRequest(bufio.NewReader(conn))
		if err != nil || request.Method != http.MethodConnect {
			peer <- fmt.Errorf("declared CONNECT missing: %w", err)
			return
		}
		_, err = fmt.Fprint(conn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		peer <- err
	}()
	leaf, err := adapter.ParseProxy(map[string]any{"type": "http", "name": "private-rejected-name", "server": "127.0.0.1", "port": listener.Addr().(*net.TCPAddr).Port})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = leaf.Close() })
	return leaf, peer
}
