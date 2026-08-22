package tunnel

import (
	"context"
	"reflect"
	"testing"
)

// An arbitrary or promoted trace method must never replace the original
// contextual check. These models are strictly refusing; no actor is created.
type rootCoreTraceContextOverride struct{ *applyTraceContextPermit }

func (p *rootCoreTraceContextOverride) CurrentWithContextTraceFor(context.Context, RouteScopedExecutionPermit) (bool, string, string) {
	*p.trace = append(*p.trace, "unexpected-trace-override")
	return true, "", "lease_final_context"
}

type rootCoreTraceWithoutContext struct{ *scopedApplyNegativePermit }

func (p *rootCoreTraceWithoutContext) CurrentWithContextTraceFor(context.Context, RouteScopedExecutionPermit) (bool, string, string) {
	*p.trace = append(*p.trace, "unexpected-trace-only")
	return true, "", "lease_final_context"
}

func TestScopedApplyCoreLeaseTraceDoesNotAdoptGenericOrPromotedFacets(t *testing.T) {
	for _, contextual := range []bool{false, true} {
		run := func(observe bool) (bool, []string) {
			var trace []string
			facts := RouteScopedPermitFacts{}
			base := &scopedApplyNegativePermit{trace: &trace, facts: facts}
			var permit RouteScopedExecutionPermit = &rootCoreTraceWithoutContext{base}
			if contextual {
				permit = &rootCoreTraceContextOverride{&applyTraceContextPermit{&applyTraceDiagnosticOnlyPermit{base}}}
			}
			ctx, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
			defer cancel()
			var diagnostic *routeScopedCurrentDiagnostic
			if observe {
				diagnostic = &routeScopedCurrentDiagnostic{preserveImmediatePermitCurrent: true}
			}
			return scopedPermitCurrentWithContext(ctx, permit, facts, diagnostic), trace
		}
		original, expected := run(false)
		observed, actual := run(true)
		want := []string{"permit"}
		if contextual {
			want = []string{"original-context-facet"}
		}
		if original || observed || !reflect.DeepEqual(actual, expected) || !reflect.DeepEqual(actual, want) {
			t.Fatal("observing Core lease trace changed the original refusing method", contextual, original, observed, expected, actual)
		}
	}
}
