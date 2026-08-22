package tunnel

import (
	"context"
	"time"
)

// Extend the existing generic owner spy with a deliberately contradictory
// causal facet. Its existing generic/promoted/unbounded/cancelled rejection
// table must still execute only the original context/Current methods.
func (p *ticketTraceContextOwner) CurrentWithContextObservationFor(context.Context, interface{ Current() bool }) (bool, string, string, bool, time.Time, time.Time) {
	*p.trace = append(*p.trace, "unexpected-causal-ticket-facet")
	return true, "ticket_final_context", "deadline_exceeded", true, time.Time{}, time.Time{}
}
func (p *ticketTraceOnly) CurrentWithContextObservationFor(context.Context, interface{ Current() bool }) (bool, string, string, bool, time.Time, time.Time) {
	*p.trace = append(*p.trace, "unexpected-causal-ticket-only-facet")
	return true, "ticket_final_context", "deadline_exceeded", true, time.Time{}, time.Time{}
}
