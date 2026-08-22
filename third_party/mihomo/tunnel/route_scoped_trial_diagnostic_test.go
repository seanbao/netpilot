package tunnel

import (
	"context"
	"reflect"
	"strings"
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

type trialDiagnosticPermit struct {
	trace *[]string
	live  bool
}

func (p *trialDiagnosticPermit) Current() bool {
	*p.trace = append(*p.trace, "trial-current")
	return p.live
}
func (p *trialDiagnosticPermit) BaselineIdentity() string {
	*p.trace = append(*p.trace, "baseline-id")
	return "baseline"
}
func (p *trialDiagnosticPermit) CandidateIdentity() string {
	*p.trace = append(*p.trace, "candidate-id")
	return "candidate"
}
func (p *trialDiagnosticPermit) DialTimeoutMS() uint32 {
	*p.trace = append(*p.trace, "timeout")
	return 1000
}
func (p *trialDiagnosticPermit) Reserve() (func(), bool) {
	*p.trace = append(*p.trace, "reserve")
	return nil, false
}
func (p *trialDiagnosticPermit) Retire() { *p.trace = append(*p.trace, "retire") }

// Exact pre-observability predicate and mutation, independent of the new stages.
func trialPrepareOriginalOracle(ctx context.Context, baseline, candidate *RouteScopedSelection, permit RouteScopedTCPTrialPermit) *RouteScopedSelection {
	if ctx == nil || ctx.Err() != nil || baseline == nil || candidate == nil || baseline == candidate || permit == nil || !permit.Current() ||
		baseline.actor == nil || candidate.actor == nil || baseline.occurrence == nil || baseline.occurrence != candidate.occurrence ||
		!baseline.occurrence.active.Load() || baseline.consumed.Load() || candidate.consumed.Load() || candidate.trial != nil ||
		baseline.actor.execution.candidateIdentity != permit.BaselineIdentity() || candidate.actor.execution.candidateIdentity != permit.CandidateIdentity() ||
		!sameScopedPermit(baseline.actor.execution.permit, candidate.actor.execution.permit) || baseline.actor.resolution != candidate.actor.resolution ||
		!candidate.actor.current(ctx, candidate.occurrence.metadata) || permit.DialTimeoutMS() < 100 || permit.DialTimeoutMS() > 5000 {
		return nil
	}
	remaining := make([]*RouteScopedSelection, 0, len(baseline.sequence))
	for _, v := range baseline.sequence {
		if v != candidate {
			remaining = append(remaining, v)
		}
	}
	baseline.sequence, baseline.trial = remaining, candidate
	candidate.actor.trial = permit
	return baseline
}

func TestScopedTrialPrepareDiagnosticOriginalNegativeShortCircuitParity(t *testing.T) {
	cases := []string{"context_missing", "context_done", "baseline_missing", "candidate_missing", "same_selection", "permit_missing", "permit_not_current", "baseline_actor_missing", "candidate_actor_missing", "occurrence_missing", "occurrence_mismatch", "occurrence_inactive", "baseline_consumed", "candidate_consumed", "candidate_has_trial", "baseline_identity_mismatch", "candidate_identity_mismatch", "permit_mismatch", "resolution_mismatch", "candidate_not_current"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			run := func(original, enabled, panicObserver bool) (bool, []string, RouteSelectionDiagnosticResult, int) {
				var trace []string
				permit := &trialDiagnosticPermit{trace: &trace, live: true}
				executionPermit := &scopedApplyNegativePermit{trace: &trace}
				n := &routeNativeRuleContext{metadata: &C.Metadata{Host: "negative.invalid"}}
				n.active.Store(true)
				b := &RouteScopedSelection{actor: &routeScopedProxy{execution: &RouteScopedExecution{candidateIdentity: "baseline", permit: executionPermit}}, occurrence: n}
				c := &RouteScopedSelection{actor: &routeScopedProxy{execution: &RouteScopedExecution{candidateIdentity: "candidate", permit: executionPermit}}, occurrence: n}
				ctx := context.Background()
				var arg RouteScopedTCPTrialPermit = permit
				switch name {
				case "context_missing":
					ctx = nil
				case "context_done":
					var cancel context.CancelFunc
					ctx, cancel = context.WithCancel(ctx)
					cancel()
				case "baseline_missing":
					b = nil
				case "candidate_missing":
					c = nil
				case "same_selection":
					c = b
				case "permit_missing":
					arg = nil
				case "permit_not_current":
					permit.live = false
				case "baseline_actor_missing":
					b.actor = nil
				case "candidate_actor_missing":
					c.actor = nil
				case "occurrence_missing":
					b.occurrence = nil
				case "occurrence_mismatch":
					c.occurrence = &routeNativeRuleContext{}
				case "occurrence_inactive":
					n.active.Store(false)
				case "baseline_consumed":
					b.consumed.Store(true)
				case "candidate_consumed":
					c.consumed.Store(true)
				case "candidate_has_trial":
					c.trial = &RouteScopedSelection{}
				case "baseline_identity_mismatch":
					b.actor.execution.candidateIdentity = "other"
				case "candidate_identity_mismatch":
					c.actor.execution.candidateIdentity = "other"
				case "permit_mismatch":
					c.actor.execution.permit = &scopedApplyNegativePermit{trace: &trace}
				case "resolution_mismatch":
					c.actor.resolution.Mode = "other"
				}
				previous := installedSelectionDiagnosticObserver.Swap(nil)
				defer installedSelectionDiagnosticObserver.Store(previous)
				var captured RouteSelectionDiagnosticResult
				calls := 0
				if enabled {
					restore := SetRouteSelectionDiagnosticObserver(func(v RouteSelectionDiagnosticResult) {
						calls++
						captured = v
						if panicObserver {
							panic("observer-only private sentinel")
						}
					})
					defer restore()
				}
				var result *RouteScopedSelection
				if original {
					result = trialPrepareOriginalOracle(ctx, b, c, arg)
				} else {
					result = PrepareRouteScopedTCPTrial(ctx, b, c, arg)
				}
				return result != nil, trace, captured, calls
			}
			want, trace, _, _ := run(true, false, false)
			for _, enabled := range []bool{false, true} {
				for _, panics := range []bool{false, true} {
					got, calls, row, n := run(false, enabled, panics)
					if want || got != want || !reflect.DeepEqual(calls, trace) {
						t.Fatal("trial diagnostics changed original rejection or ordered method calls", enabled, panics, calls, trace)
					}
					if enabled && (n != 1 || row.EventKind != "scoped_trial_prepare_return" || row.OutcomeStage != "trial_prepare_"+name || !row.StageAcceptedKnown || row.StageAccepted || row.StartedUnixNS != 0 || row.FinishedUnixNS != 0) {
						t.Fatal("wrong closed original rejection", name, row, n)
					}
					if enabled && name != "candidate_not_current" && row.GuardCurrentKnown {
						t.Fatal("trial.Current was mislabeled as actor guard", row)
					}
					if !enabled && n != 0 {
						t.Fatal("disabled observer invoked")
					}
				}
			}
		})
	}
}

func TestScopedTrialDiagnosticPublisherClosesStringsAndDoesNotInventCandidateOrTime(t *testing.T) {
	var got RouteSelectionDiagnosticResult
	observer := &routeSelectionDiagnosticObserver{observe: func(v RouteSelectionDiagnosticResult) { got = v }}
	observer.publishScopedTrial("scoped_trial_dial_gate_return", nil, nil, nil, routeScopedTrialDiagnostic{stage: "https://private:secret@host/", accepted: false})
	if got.OutcomeStage != "" || got.GuardCurrentKnown || got.CandidateSHA256 != "" || got.CandidateDirectionKnown || got.StartedUnixNS != 0 || got.FinishedUnixNS != 0 {
		t.Fatal("invented or leaked trial observation", got)
	}
	for _, kind := range []string{"scoped_trial_prepare_return", "scoped_trial_dial_gate_return"} {
		if routeSelectionDiagnosticTrialStage(kind, "trial_gate_candidate_activated_extra") != "" {
			t.Fatal("prefix-approved future stage")
		}
	}
	if strings.Contains(got.OutcomeStage, "secret") {
		t.Fatal("private sentinel leaked")
	}
}

func trialDialOriginalOracle(ctx context.Context, m *C.Metadata, p *routeScopedProxy) (active bool) {
	if candidate := p.trialCandidate; candidate != nil && candidate.trial != nil && candidate.trial.Current() && candidate.current(ctx, m) {
		if release, ok := candidate.trial.Reserve(); ok {
			if !candidate.trial.Current() || !candidate.current(ctx, m) {
				release()
			} else {
				return true
			}
		}
	}
	return false
}
func TestScopedTrialDialDiagnosticOriginalNegativeShortCircuitParity(t *testing.T) {
	for _, name := range []string{"candidate_absent", "permit_absent", "permit_not_current", "candidate_not_current"} {
		t.Run(name, func(t *testing.T) {
			run := func(original, enabled bool) (bool, []string, routeScopedTrialDiagnostic) {
				var trace []string
				p := &routeScopedProxy{trialCandidate: &routeScopedProxy{}}
				p.trialCandidate.trial = &trialDiagnosticPermit{trace: &trace, live: name != "permit_not_current"}
				if name == "candidate_absent" {
					p.trialCandidate = nil
				} else if name == "permit_absent" {
					p.trialCandidate.trial = nil
				}
				var diagnostic routeScopedTrialDiagnostic
				var d *routeScopedTrialDiagnostic
				if enabled {
					d = &diagnostic
				}
				var active bool
				if original {
					active = trialDialOriginalOracle(context.Background(), &C.Metadata{}, p)
				} else {
					_, _, active = prepareRouteScopedTCPTrialDial(context.Background(), &C.Metadata{}, p, d)
				}
				return active, trace, diagnostic
			}
			want, trace, _ := run(true, false)
			for _, enabled := range []bool{false, true} {
				got, calls, d := run(false, enabled)
				if got || got != want || !reflect.DeepEqual(calls, trace) {
					t.Fatal("dial diagnostic changed original rejection/calls", got, calls, trace)
				}
				if enabled && (d.stage != "trial_gate_"+name || d.accepted) {
					t.Fatal("wrong original gate stage", d)
				}
				if enabled && name != "candidate_not_current" && d.guardKnown {
					t.Fatal("permit result relabeled actor guard")
				}
			}
		})
	}
}
