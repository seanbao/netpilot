package tunnel

import (
	"context"
	"time"
)

// The pre-existing generic/promoted permit rejection oracle must not call a
// contradictory new collection facet. No actor or permission is created here.
func (p *rootCoreTraceContextOverride) CurrentWithContextCollectionTraceFor(context.Context, RouteScopedExecutionPermit) (bool, string, string, string, string, bool, time.Time, time.Time) {
	*p.trace = append(*p.trace, "unexpected-collection-causal-facet")
	return true, "", "", "validator_error", "deadline_exceeded", true, time.Time{}, time.Time{}
}
func (p *rootCoreTraceWithoutContext) CurrentWithContextCollectionTraceFor(context.Context, RouteScopedExecutionPermit) (bool, string, string, string, string, bool, time.Time, time.Time) {
	*p.trace = append(*p.trace, "unexpected-collection-causal-only-facet")
	return true, "", "", "validator_error", "deadline_exceeded", true, time.Time{}, time.Time{}
}
