package tunnel

import (
	"context"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

// The ordinary Current oracle retains the original immediate ticket-first
// order. The separate apply reference models the current occurrence-owned
// validation context and source-first boundary; it is not an old verbatim body.
// Invalid/retired executions are intentional negative models. Their permit
// always rejects, so neither reference can mint positive dial authority. Real
// positive sockets are covered by the genuine Mobile composition boundary.
func scopedApplyOriginalCurrent(p *routeScopedProxy, ctx context.Context, m *C.Metadata) bool {
	if ctx == nil || ctx.Err() != nil || !p.matchesMetadata(m) ||
		!p.leafInvoked.Load() && !routeScopedSelectionTicketCurrent(p.selectionTicket) || !p.execution.current(ctx) {
		return false
	}
	if p.execution.facts.ScopeKind == "target" {
		permit, ok := p.execution.permit.(RouteScopedTargetPermit)
		return ok && permit.MatchesRouteScopedTarget(p.resolution)
	}
	return true
}

// These negative permits have no contextual waiting facet. The independent
// model must stop at their real source rejection before consulting a ticket.
func scopedApplyReferenceSourceFirstCurrent(p *routeScopedProxy, ctx context.Context, m *C.Metadata) bool {
	if ctx == nil || ctx.Err() != nil || !p.matchesMetadata(m) || !p.execution.current(ctx) ||
		!p.leafInvoked.Load() && !routeScopedSelectionTicketCurrent(p.selectionTicket) {
		return false
	}
	if p.execution.facts.ScopeKind == "target" {
		permit, ok := p.execution.permit.(RouteScopedTargetPermit)
		return ok && permit.MatchesRouteScopedTarget(p.resolution)
	}
	return true
}

func scopedApplyReferenceBody(s *RouteScopedSelection, m *C.Metadata, original C.Proxy, r RouteResolution) *routeScopedProxy {
	if s == nil || s.actor == nil || s.occurrence == nil || s.occurrence != r.nativeRuleContext || s.actor.Proxy != original ||
		m != s.occurrence.metadata || s.actor.resolution != s.occurrence.resolution {
		return nil
	}
	// Borrow the one owner context; apply never grants a fresh25ms budget.
	ctx := s.occurrence.validation
	if ctx == nil || ctx.Err() != nil || !scopedApplyReferenceSourceFirstCurrent(s.actor, ctx, m) {
		return nil
	}
	for _, next := range s.sequence {
		if next == nil || next.actor == nil || next.occurrence != s.occurrence || next.actor.Proxy != original ||
			next.actor.resolution != s.actor.resolution || next.consumed.Load() || !scopedApplyReferenceSourceFirstCurrent(next.actor, ctx, m) {
			return nil
		}
	}
	if s.trial != nil && (s.trial.actor == nil || s.trial.occurrence != s.occurrence || s.trial.consumed.Load() ||
		!scopedApplyReferenceSourceFirstCurrent(s.trial.actor, ctx, m) || s.trial.actor.trial == nil || !s.trial.actor.trial.Current()) {
		return nil
	}
	if ctx.Err() != nil {
		return nil
	}
	if !s.consumed.CompareAndSwap(false, true) {
		return nil
	}
	for _, next := range s.sequence {
		if !next.consumed.CompareAndSwap(false, true) {
			return nil
		}
		s.actor.fallbacks = append(s.actor.fallbacks, next.actor)
	}
	if s.trial != nil {
		if !s.trial.consumed.CompareAndSwap(false, true) {
			return nil
		}
		s.actor.trialCandidate = s.trial.actor
	}
	clearRouteSelectionMetadata(m)
	m.RouteScopedExecution = s.actor
	return s.actor
}

type scopedApplyNegativeTicket struct {
	trace  *[]string
	ok     bool
	panics bool
}

func (t *scopedApplyNegativeTicket) Current() bool {
	*t.trace = append(*t.trace, "ticket")
	if t.panics {
		panic("negative model")
	}
	return t.ok
}

type scopedApplyNegativePermit struct {
	trace *[]string
	facts RouteScopedPermitFacts
}

func (p *scopedApplyNegativePermit) Current() bool {
	*p.trace = append(*p.trace, "permit")
	return false
}
func (p *scopedApplyNegativePermit) Facts() RouteScopedPermitFacts {
	*p.trace = append(*p.trace, "facts")
	return p.facts
}

func scopedApplyNegativeActor(trace *[]string) (*routeScopedProxy, *C.Metadata) {
	m := &C.Metadata{NetWork: C.TCP, Host: "negative.example", DstPort: 443, DstIP: netip.MustParseAddr("192.0.2.90")}
	e := &RouteScopedExecution{facts: RouteScopedPermitFacts{Source: ruleauthority.Read().Source(), ValidUntilUnixMS: time.Now().Add(time.Minute).UnixMilli()}}
	m.RouteAuthorityEpoch, m.RouteAuthorityRuleRevision, m.RouteAuthorityProxyRevision = e.facts.Source.NativeEpoch, e.facts.Source.RuleRevision, e.facts.Source.ProxyRevision
	e.permit = &scopedApplyNegativePermit{trace: trace, facts: e.facts}
	p := &routeScopedProxy{execution: e, target: m.RouteTargetIdentity(), port: m.DstPort, network: m.NetWork}
	return p, m
}

func TestScopedApplyCurrentDiagnosticOriginalBodyCallParity(t *testing.T) {
	for _, scenario := range []string{"nil-context", "cancelled-context", "metadata", "ticket-declined", "ticket-panic", "execution-retired", "permit-declined", "leaf-invoked"} {
		t.Run(scenario, func(t *testing.T) {
			run := func(original, collect bool) (bool, string, []string, bool) {
				var trace []string
				p, m := scopedApplyNegativeActor(&trace)
				ctx := context.Background()
				ticket := &scopedApplyNegativeTicket{trace: &trace, ok: true}
				p.selectionTicket = ticket
				switch scenario {
				case "nil-context":
					ctx = nil
				case "cancelled-context":
					var cancel context.CancelFunc
					ctx, cancel = context.WithCancel(ctx)
					cancel()
				case "metadata":
					m.DstPort++
				case "ticket-declined":
					ticket.ok = false
				case "ticket-panic":
					ticket.panics = true
				case "execution-retired":
					p.execution.retired.Store(true)
				case "leaf-invoked":
					p.leafInvoked.Store(true)
				}
				stage := ""
				var ok bool
				if original {
					ok = scopedApplyOriginalCurrent(p, ctx, m)
				} else if collect {
					ok = p.currentWithReason(ctx, m, &stage)
				} else {
					ok = p.current(ctx, m)
				}
				return ok, stage, trace, p.execution.retired.Load()
			}
			want, _, calls, retired := run(true, false)
			for _, collect := range []bool{false, true} {
				got, stage, observed, gotRetired := run(false, collect)
				if got != want || got || !reflect.DeepEqual(calls, observed) || gotRetired != retired {
					t.Fatal("diagnostic changed original negative result/calls/retirement", got, want, observed, calls, gotRetired, retired)
				}
				if collect {
					wantStage := "execution"
					if scenario == "nil-context" || scenario == "cancelled-context" || scenario == "metadata" {
						wantStage = "context_metadata"
					}
					if scenario == "ticket-declined" || scenario == "ticket-panic" {
						wantStage = "ticket"
					}
					if stage != wantStage {
						t.Fatal("wrong original decision stage", stage, wantStage)
					}
				}
			}
		})
	}
}

func TestScopedApplyDiagnosticOriginalBodyDeclineParity(t *testing.T) {
	for _, scenario := range []string{"nil", "actor", "occurrence", "occurrence-identity", "proxy", "metadata-pointer", "resolution", "source-denied-before-ticket", "execution", "nil-validation", "cancelled-validation"} {
		t.Run(scenario, func(t *testing.T) {
			run := func(original, collect bool) (bool, string, []string, bool, bool, bool) {
				var trace []string
				p, m := scopedApplyNegativeActor(&trace)
				proxy := &routeResolutionTestProxy{name: "negative-model", adapterType: C.Direct}
				p.Proxy = proxy
				// One test owner context represents this negative occurrence only; it
				// grants no authority because the source permit always returns false.
				validation, cancelValidation := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
				defer cancelValidation()
				n := &routeNativeRuleContext{validation: validation, metadata: m, resolution: p.resolution}
				s := &RouteScopedSelection{actor: p, occurrence: n}
				r := p.resolution
				r.nativeRuleContext = n
				ticket := &scopedApplyNegativeTicket{trace: &trace, ok: true}
				p.selectionTicket = ticket
				switch scenario {
				case "nil":
					s = nil
				case "actor":
					s.actor = nil
				case "occurrence":
					s.occurrence = nil
				case "occurrence-identity":
					r.nativeRuleContext = &routeNativeRuleContext{}
				case "proxy":
					p.Proxy = &routeResolutionTestProxy{}
				case "metadata-pointer":
					copied := *m
					m = &copied
				case "resolution":
					p.resolution.Mode = "different"
				case "source-denied-before-ticket":
					ticket.ok = false
				case "nil-validation":
					n.validation = nil
				case "cancelled-validation":
					cancelValidation()
				}
				stage := ""
				var got *routeScopedProxy
				if original {
					got = scopedApplyReferenceBody(s, m, proxy, r)
				} else if collect {
					got = s.applyWithReason(m, proxy, r, &stage)
				} else {
					got = s.apply(m, proxy, r)
				}
				consumed := s != nil && s.consumed.Load()
				return got != nil, stage, trace, consumed, m.RouteScopedExecution != nil, p.execution.retired.Load()
			}
			want, _, calls, consumed, metadata, retired := run(true, false)
			if (scenario == "source-denied-before-ticket" || scenario == "execution") && !reflect.DeepEqual(calls, []string{"permit"}) {
				t.Fatal("negative source-first reference did not stop before ticket", calls)
			}
			if (scenario == "nil-validation" || scenario == "cancelled-validation") && len(calls) != 0 {
				t.Fatal("invalid original context reached source or ticket", calls)
			}
			for _, collect := range []bool{false, true} {
				got, stage, observed, gotConsumed, gotMetadata, gotRetired := run(false, collect)
				if got != want || got || !reflect.DeepEqual(calls, observed) || gotConsumed != consumed || gotMetadata != metadata || gotRetired != retired {
					t.Fatal("apply diagnostic changed original negative state/calls", scenario, got, observed, calls)
				}
				if collect {
					wantStage := "scoped_apply_primary_identity"
					if scenario == "nil-validation" || scenario == "cancelled-validation" {
						wantStage = "context"
						if routeSelectionDiagnosticApplyStage(stage) != "unspecified" {
							t.Fatal("raw context decline gained an invented closed projection", stage)
						}
					}
					if scenario == "source-denied-before-ticket" || scenario == "execution" {
						wantStage = "scoped_apply_primary_execution"
					}
					if stage != wantStage {
						t.Fatal("wrong current apply reference decision", stage, wantStage)
					}
				}
			}
		})
	}
}

func TestScopedApplyDiagnosticClosedProjectionAndPlanStageIndependence(t *testing.T) {
	stages := []string{"scoped_apply_primary_identity", "scoped_apply_primary_context_metadata", "scoped_apply_primary_ticket", "scoped_apply_primary_execution", "scoped_apply_primary_target",
		"scoped_apply_sequence_identity", "scoped_apply_sequence_context_metadata", "scoped_apply_sequence_ticket", "scoped_apply_sequence_execution", "scoped_apply_sequence_target",
		"scoped_apply_trial_identity", "scoped_apply_trial_context_metadata", "scoped_apply_trial_ticket", "scoped_apply_trial_execution", "scoped_apply_trial_target",
		"scoped_apply_trial_permit", "scoped_apply_primary_consume", "scoped_apply_sequence_consume", "scoped_apply_trial_consume", "scoped_apply_applied"}
	for _, stage := range stages {
		if routeSelectionDiagnosticApplyStage(stage) != stage {
			t.Fatal("lost closed apply stage", stage)
		}
	}
	if routeSelectionDiagnosticApplyStage("password:raw-native-error") != "unspecified" {
		t.Fatal("apply diagnostic echoed untrusted text")
	}
	for _, lane := range []string{"primary", "sequence", "trial"} {
		for _, stage := range []string{"context_metadata", "ticket", "execution", "target"} {
			if got := routeScopedApplyActorStage(lane, stage); got != "scoped_apply_"+lane+"_"+stage {
				t.Fatal("closed lane mapping changed", got)
			}
		}
	}
	var observed RouteSelectionDiagnosticResult
	observer := &routeSelectionDiagnosticObserver{observe: func(r RouteSelectionDiagnosticResult) { observed = r }}
	observer.publishWithApplyStage(nil, RouteResolution{}, RouteResolutionSelection{DiagnosticStage: "scoped_learning_read_entry_missing"}, "scoped_selection_declined", "scoped_apply_primary_ticket", nil, nil, time.Now())
	if observed.ApplyStage != "scoped_apply_primary_ticket" || observed.PlanStage != "scoped_learning_read_entry_missing" {
		t.Fatal("apply stage overwrote original cache read stage", observed)
	}
}
