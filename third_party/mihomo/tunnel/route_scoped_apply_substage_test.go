package tunnel

import (
	"context"
	"reflect"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

// The permit is the existing refusing negative oracle. This test cannot mint
// a valid selection and compares only original calls, state and diagnostic copy.
func TestScopedApplyGuardTraceOriginalBodyParity(t *testing.T) {
	type fact struct {
		trace                                 []string
		accepted, consumed, metadata, retired bool
	}
	run := func(reference, observe bool) (fact, routeScopedApplyTiming, string) {
		var trace []string
		actor, metadata := scopedApplyNegativeActor(&trace)
		proxy := &routeResolutionTestProxy{name: "negative-model", adapterType: C.Direct}
		actor.Proxy = proxy
		validation, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
		defer cancel()
		occurrence := &routeNativeRuleContext{validation: validation, metadata: metadata, resolution: actor.resolution}
		selected := &RouteScopedSelection{actor: actor, occurrence: occurrence}
		resolution := actor.resolution
		resolution.nativeRuleContext = occurrence
		actor.selectionTicket = &scopedApplyNegativeTicket{trace: &trace, ok: true}
		var actual *routeScopedProxy
		var timing routeScopedApplyTiming
		reason := ""
		if reference {
			actual = scopedApplyReferenceBody(selected, metadata, proxy, resolution)
		} else if observe {
			actual = selected.applyWithTiming(metadata, proxy, resolution, &reason, &timing)
		} else {
			actual = selected.applyWithTiming(metadata, proxy, resolution, &reason, nil)
		}
		return fact{trace, actual != nil, selected.consumed.Load(), metadata.RouteScopedExecution != nil, actor.execution.retired.Load()}, timing, reason
	}
	expected, _, _ := run(true, false)
	for _, enabled := range []bool{false, true} {
		actual, timing, reason := run(false, enabled)
		if !reflect.DeepEqual(actual, expected) || actual.accepted || !reflect.DeepEqual(actual.trace, []string{"permit"}) {
			t.Fatal("original apply calls/state changed", enabled, actual, expected)
		}
		if reason != "scoped_apply_primary_execution" {
			t.Fatal("original apply reason changed", reason)
		}
		if enabled {
			if !timing.guardKnown || timing.guard.stage != "execution_permit_initial" || timing.guard.permitStage != "unspecified" || !timing.guard.permitCurrentKnown || timing.guard.permitCurrent {
				t.Fatal("original refusing guard was not copied exactly", timing)
			}
			var copied RouteSelectionDiagnosticResult
			observer := &routeSelectionDiagnosticObserver{observe: func(row RouteSelectionDiagnosticResult) { copied = row }}
			observer.publishWithApplyTiming(nil, RouteResolution{}, RouteResolutionSelection{}, "scoped_selection_declined", reason, nil, nil, time.Time{}, &timing)
			if !copied.ApplyGuardKnown || copied.ApplyGuardStage != "execution_permit_initial" || copied.ApplyGuardPermitStage != "unspecified" {
				t.Fatal("detached guard stage not published exactly", copied)
			}
		} else if timing.guardKnown {
			t.Fatal("disabled trace acquired a guard")
		}
	}
}

// A promoted optional diagnostic facet must not replace the actual Current
// override of a generic permit merely because the apply observer is enabled.
type applyTraceDiagnosticOnlyPermit struct{ *scopedApplyNegativePermit }

func (p *applyTraceDiagnosticOnlyPermit) CurrentWithReasonFor(RouteScopedExecutionPermit) (bool, string) {
	*p.trace = append(*p.trace, "unexpected-diagnostic-facet")
	return false, "unspecified"
}

type applyTracePromotedOverridePermit struct {
	*applyTraceDiagnosticOnlyPermit
}

func (p *applyTracePromotedOverridePermit) Current() bool {
	*p.trace = append(*p.trace, "override-permit")
	return false
}

type applyTraceContextPermit struct {
	*applyTraceDiagnosticOnlyPermit
}

func (p *applyTraceContextPermit) CurrentWithContextFor(context.Context, RouteScopedExecutionPermit) (bool, string) {
	*p.trace = append(*p.trace, "original-context-facet")
	return false, "unspecified"
}

func TestScopedApplyGuardTracePreservesGenericAndContextPermitCalls(t *testing.T) {
	for _, kind := range []string{"immediate", "diagnostic-only", "promoted-override", "context-and-diagnostic"} {
		t.Run(kind, func(t *testing.T) {
			run := func(observe bool) ([]string, bool, bool, string) {
				var trace []string
				actor, metadata := scopedApplyNegativeActor(&trace)
				base := &scopedApplyNegativePermit{trace: &trace, facts: actor.execution.facts}
				diagnostic := &applyTraceDiagnosticOnlyPermit{base}
				switch kind {
				case "immediate":
					actor.execution.permit = base
				case "diagnostic-only":
					actor.execution.permit = diagnostic
				case "promoted-override":
					actor.execution.permit = &applyTracePromotedOverridePermit{diagnostic}
				case "context-and-diagnostic":
					actor.execution.permit = &applyTraceContextPermit{diagnostic}
				}
				proxy := &routeResolutionTestProxy{name: "negative-model", adapterType: C.Direct}
				actor.Proxy = proxy
				validation, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
				defer cancel()
				occurrence := &routeNativeRuleContext{validation: validation, metadata: metadata, resolution: actor.resolution}
				selected := &RouteScopedSelection{actor: actor, occurrence: occurrence}
				resolution := actor.resolution
				resolution.nativeRuleContext = occurrence
				var timing routeScopedApplyTiming
				var actual *routeScopedProxy
				if observe {
					reason := ""
					actual = selected.applyWithTiming(metadata, proxy, resolution, &reason, &timing)
				} else {
					actual = selected.apply(metadata, proxy, resolution)
				}
				return trace, actual != nil, selected.consumed.Load(), timing.guard.stage
			}
			expected, accepted, consumed, _ := run(false)
			actual, observedAccepted, observedConsumed, stage := run(true)
			if accepted || consumed || observedAccepted || observedConsumed || !reflect.DeepEqual(actual, expected) {
				t.Fatal("observer changed original permit calls or state", kind, expected, actual)
			}
			want := []string{"permit"}
			if kind == "promoted-override" {
				want = []string{"override-permit"}
			}
			if kind == "context-and-diagnostic" {
				want = []string{"original-context-facet"}
			}
			if !reflect.DeepEqual(actual, want) || stage != "execution_permit_initial" {
				t.Fatal("unexpected original refusing predicate", kind, actual, stage)
			}
		})
	}
}

func TestScopedApplyFinalContextStageIsAClosedObserverCode(t *testing.T) {
	if routeSelectionDiagnosticGuardStage("proxy_context_final") != "proxy_context_final" {
		t.Fatal("final original context failure mapped to accepted/unspecified")
	}
}

// This is only the local permit-call oracle, with no native binding, capture,
// ticket or route actor. True here cannot produce any executable authority.
type applyTraceFalseReasonBase struct {
	trace *[]string
	facts RouteScopedPermitFacts
}

func (p *applyTraceFalseReasonBase) Current() bool {
	*p.trace = append(*p.trace, "embedded-current-false")
	return false
}
func (p *applyTraceFalseReasonBase) Facts() RouteScopedPermitFacts {
	*p.trace = append(*p.trace, "facts")
	return p.facts
}
func (p *applyTraceFalseReasonBase) CurrentWithReasonFor(RouteScopedExecutionPermit) (bool, string) {
	*p.trace = append(*p.trace, "optional-reason-false")
	return false, "unspecified"
}

type applyTraceTrueCurrentOverride struct{ *applyTraceFalseReasonBase }

func (p *applyTraceTrueCurrentOverride) Current() bool {
	*p.trace = append(*p.trace, "original-current-override-true")
	return true
}
func TestScopedApplyTracePreservesTrueCurrentOverrideAgainstFalsePromotedReason(t *testing.T) {
	run := func(mode string) (bool, []string) {
		var trace []string
		facts := RouteScopedPermitFacts{}
		permit := &applyTraceTrueCurrentOverride{&applyTraceFalseReasonBase{trace: &trace, facts: facts}}
		ctx, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
		defer cancel()
		var diagnostic *routeScopedCurrentDiagnostic
		if mode != "disabled" {
			diagnostic = &routeScopedCurrentDiagnostic{preserveImmediatePermitCurrent: mode == "apply-trace"}
		}
		return scopedPermitCurrentWithContext(ctx, permit, facts, diagnostic), trace
	}
	expected, calls := run("disabled")
	actual, observed := run("apply-trace")
	if !expected || !actual || !reflect.DeepEqual(calls, observed) || !reflect.DeepEqual(observed, []string{"original-current-override-true", "facts", "original-current-override-true"}) {
		t.Fatal("apply trace replaced original true Current override", expected, actual, calls, observed)
	}
	legacy, legacyCalls := run("existing-diagnostic")
	if legacy || !reflect.DeepEqual(legacyCalls, []string{"optional-reason-false"}) {
		t.Fatal("existing optional diagnostic consumer behavior changed", legacy, legacyCalls)
	}
}
