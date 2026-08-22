package tunnel_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

// Trusted permit orchestration only; the positive branch still uses the real
// captured Native branches, synchronous occurrence and actual local SOCKS dial.
type scopedTrialDiagnosticPermitSpy struct {
	baseline, candidate string
	timeout             uint32
	trace               []string
	gate                bool
	mode                string
	live                bool
	execution           *scopedTestPermit
	releases            int
}

func (p *scopedTrialDiagnosticPermitSpy) Current() bool {
	p.trace = append(p.trace, "current")
	if p.gate && p.mode == "candidate_false" {
		p.execution.live.Store(false)
	}
	return p.live
}
func (p *scopedTrialDiagnosticPermitSpy) BaselineIdentity() string {
	p.trace = append(p.trace, "baseline")
	return p.baseline
}
func (p *scopedTrialDiagnosticPermitSpy) CandidateIdentity() string {
	p.trace = append(p.trace, "candidate")
	return p.candidate
}
func (p *scopedTrialDiagnosticPermitSpy) DialTimeoutMS() uint32 {
	p.trace = append(p.trace, "timeout")
	return p.timeout
}
func (p *scopedTrialDiagnosticPermitSpy) Reserve() (func(), bool) {
	p.trace = append(p.trace, "reserve")
	if p.mode == "reserve_false" {
		return nil, false
	}
	if p.mode == "post_permit_false" {
		p.live = false
	}
	if p.mode == "post_candidate_false" {
		p.execution.live.Store(false)
	}
	if p.mode == "nil_release" {
		return nil, true
	}
	return func() { p.trace = append(p.trace, "release"); p.releases++ }, true
}
func (p *scopedTrialDiagnosticPermitSpy) Retire() { p.trace = append(p.trace, "retire") }

func TestScopedTrialDiagnosticActualPrepareAndGateCallParity(t *testing.T) {
	modes := []struct{ name, prepare, gate string }{
		{"accepted", "trial_prepare_accepted", "trial_gate_candidate_activated"},
		{"nil_release", "trial_prepare_accepted", "trial_gate_candidate_activated"},
		{"timeout_low", "trial_prepare_timeout_below_min", "trial_gate_candidate_absent"},
		{"timeout_high", "trial_prepare_timeout_above_max", "trial_gate_candidate_absent"},
		{"permit_false", "trial_prepare_accepted", "trial_gate_permit_not_current"},
		{"candidate_false", "trial_prepare_accepted", "trial_gate_candidate_not_current"},
		{"reserve_false", "trial_prepare_accepted", "trial_gate_reserve_declined"},
		{"post_permit_false", "trial_prepare_accepted", "trial_gate_post_reserve_permit_not_current"},
		{"post_candidate_false", "trial_prepare_accepted", "trial_gate_post_reserve_candidate_not_current"},
	}
	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			type result struct {
				trace                                 []string
				gotConnection                         bool
				baselineHits, candidateHits, releases int
			}
			var original result
			for _, enabled := range []bool{false, true} {
				t.Run(map[bool]string{false: "disabled", true: "enabled"}[enabled], func(t *testing.T) {
					scopedTestConfig(t)
					basePort, baseHits, _ := scopedTestSocksPeer(t, nil)
					candidatePort, candidateHits, _ := scopedTestSocksPeer(t, nil)
					direct := adapter.NewProxy(outbound.NewDirect())
					base := scopedTestSocketLeaf(t, "diagnostic-baseline", basePort)
					candidate := scopedTestSocketLeaf(t, "diagnostic-candidate", candidatePort)
					_, group := nativeInspectionSelector(t, "root", "diagnostic-baseline", direct, []C.Proxy{base, candidate})
					UpdateProxies(map[string]C.Proxy{"root": group, "DIRECT": direct, "diagnostic-baseline": base, "diagnostic-candidate": candidate}, nil)
					UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
					capture, objects := nativeBindingCapture(t)
					root := nativeInspectionNamed(t, objects, "root")
					b := nativeInspectionNamed(t, objects, "diagnostic-baseline")
					c := nativeInspectionNamed(t, objects, "diagnostic-candidate")
					permission := &scopedTestPermit{facts: scopedTestFacts(capture, root)}
					permission.live.Store(true)
					prepare := func(member string) *RouteScopedExecution {
						e, err := PrepareRouteScopedExecution(context.Background(), permission, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member, Network: C.TCP, AddressFamily: "any"})
						if err != nil {
							t.Fatal(err)
						}
						return e
					}
					baseline, alternate := prepare(b.ObjectID), prepare(c.ObjectID)
					permit := &scopedTrialDiagnosticPermitSpy{baseline: root.RuntimeIdentity + "/" + b.RuntimeIdentity, candidate: root.RuntimeIdentity + "/" + c.RuntimeIdentity, timeout: 1000, live: true, mode: mode.name, execution: permission}
					if mode.name == "timeout_low" {
						permit.timeout = 99
					}
					if mode.name == "timeout_high" {
						permit.timeout = 5001
					}
					var rows []RouteSelectionDiagnosticResult
					if enabled {
						restore := SetRouteSelectionDiagnosticObserver(func(row RouteSelectionDiagnosticResult) { rows = append(rows, row) })
						defer restore()
					}
					SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
						first, second := baseline.Select(r), alternate.Select(r)
						if first == nil || second == nil {
							t.Fatal("real synchronous candidates missing")
						}
						if trial := PrepareRouteScopedTCPTrial(context.Background(), first, second, permit); trial != nil {
							first = trial
						}
						return RouteResolutionSelection{ScopedExecution: first}
					})
					metadata := scopedTestMetadata(C.TCP)
					metadata.SrcPort = 33091
					selected, err := ScopedExecutionTestResolve(metadata)
					if err != nil || metadata.RouteScopedExecution == nil {
						t.Fatal("real selection/apply failed", err)
					}
					permit.gate = true
					if mode.name == "permit_false" {
						permit.live = false
					}
					conn, err := ScopedExecutionTestTCP(context.Background(), selected, metadata)
					connected := conn != nil
					if conn != nil {
						_ = conn.Close()
					}
					negative := mode.name == "candidate_false" || mode.name == "post_candidate_false"
					if connected == negative || negative && err == nil {
						t.Fatal("trial gate changed real allocation boundary", mode.name, connected, err)
					}
					actual := result{append([]string(nil), permit.trace...), connected, int(baseHits.Load()), int(candidateHits.Load()), permit.releases}
					if !enabled {
						original = actual
					} else if !reflect.DeepEqual(actual, original) {
						t.Fatal("enabling diagnostics changed original permit/reserve/release order or sockets", actual, original)
					}
					if enabled {
						var prepared, gated []RouteSelectionDiagnosticResult
						for _, row := range rows {
							if row.EventKind == "scoped_trial_prepare_return" {
								prepared = append(prepared, row)
							}
							if row.EventKind == "scoped_trial_dial_gate_return" {
								gated = append(gated, row)
							}
						}
						if len(prepared) != 1 || len(gated) != 1 || prepared[0].OutcomeStage != mode.prepare || gated[0].OutcomeStage != mode.gate {
							t.Fatal("missing exact closed trial facts", prepared, gated)
						}
						if prepared[0].StageAccepted != (mode.prepare == "trial_prepare_accepted") || gated[0].StageAccepted != (mode.gate == "trial_gate_candidate_activated") || !prepared[0].StageAcceptedKnown || !gated[0].StageAcceptedKnown {
							t.Fatal("wrong known flags")
						}
						if prepared[0].StartedUnixNS != 0 || prepared[0].FinishedUnixNS != 0 || gated[0].StartedUnixNS != 0 || gated[0].FinishedUnixNS != 0 {
							t.Fatal("invented event clock")
						}
						if mode.name == "permit_false" && gated[0].GuardCurrentKnown {
							t.Fatal("trial.Current mislabeled as actor guard")
						}
						if (mode.name == "candidate_false" || mode.name == "post_candidate_false") && (!gated[0].GuardCurrentKnown || gated[0].GuardCurrent) {
							t.Fatal("original candidate guard result missing")
						}
					}
					if mode.name == "accepted" || mode.name == "nil_release" {
						if candidateHits.Load() != 1 || baseHits.Load() != 0 {
							t.Fatal("positive trial never dialed actual candidate")
						}
					}
					if mode.name == "post_permit_false" || mode.name == "post_candidate_false" {
						if permit.releases != 1 {
							t.Fatal("failed post-reservation guard lost exact release")
						}
					}
				})
			}
		})
	}
}
