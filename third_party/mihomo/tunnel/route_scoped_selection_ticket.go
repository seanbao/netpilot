package tunnel

import (
	"context"
	"time"
)

// An optional trusted composition facet containing the original opaque Core
// decision ticket. This is not a display receipt or a source/permission grant.
// It fences only new allocations, not established transport observation/I/O.
type RouteScopedTCPSelectionTicket interface{ Current() bool }

func routeScopedSelectionTicketCurrent(ticket RouteScopedTCPSelectionTicket) (ok bool) {
	return routeScopedSelectionTicketCurrentWithContext(nil, ticket)
}

func routeScopedSelectionTicketCurrentWithContext(ctx context.Context, ticket RouteScopedTCPSelectionTicket) (ok bool) {
	return routeScopedSelectionTicketCurrentWithContextDiagnostic(ctx, ticket, nil)
}

func routeScopedSelectionTicketCurrentWithContextDiagnostic(ctx context.Context, ticket RouteScopedTCPSelectionTicket, diagnostic *routeScopedCurrentDiagnostic) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if ticket == nil {
		return true
	}
	if ctx != nil {
		if ctx.Err() != nil {
			return false
		}
		if _, bounded := ctx.Deadline(); bounded {
			if contextual, ok := ticket.(interface {
				CurrentWithContextFor(context.Context, interface{ Current() bool }) bool
			}); ok {
				if diagnostic != nil && diagnostic.preserveImmediatePermitCurrent && routeNativeConcrete(ticket, "github.com/seanbao/netpilot/internal/appservice", "RuntimeEnhancementTargetSelectionTicket") {
					if observed, ok := ticket.(interface {
						CurrentWithContextObservationFor(context.Context, interface{ Current() bool }) (bool, string, string, bool, time.Time, time.Time)
					}); ok {
						current, stage, errorCode, deadlineKnown, deadline, observedAt := observed.CurrentWithContextObservationFor(ctx, ticket)
						diagnostic.ticketStage = routeSelectionDiagnosticTicketStage(stage)
						diagnostic.ticketContextError = routeSelectionDiagnosticTicketContextError(errorCode)
						diagnostic.ticketDeadlineKnown, diagnostic.ticketDeadline, diagnostic.ticketObservedAt = deadlineKnown, deadline, observedAt
						return current && ctx.Err() == nil
					}
					if traced, ok := ticket.(interface {
						CurrentWithContextAndReasonFor(context.Context, interface{ Current() bool }) (bool, string)
					}); ok {
						current, stage := traced.CurrentWithContextAndReasonFor(ctx, ticket)
						diagnostic.ticketStage = routeSelectionDiagnosticTicketStage(stage)
						return current && ctx.Err() == nil
					}
				}
				return contextual.CurrentWithContextFor(ctx, ticket) && ctx.Err() == nil
			}
		}
	}
	return ticket.Current()
}

// Pure Native-only qualification for the exact still-active rule occurrence.
// Core may call this while holding its own mutex; no permit/ticket Core check.
func (s *RouteScopedSelection) NativeAdmissionCurrent() bool {
	return s != nil && s.occurrence != nil && s.occurrence.active.Load() && !s.consumed.Load() && s.NativeSourceCurrent()
}

func (s *RouteScopedSelection) NativeAdmissionCurrentWithContext(ctx context.Context) bool {
	return s != nil && s.occurrence != nil && s.occurrence.active.Load() && !s.consumed.Load() && s.NativeSourceCurrentWithContext(ctx)
}

// The ticket retains the ORIGINAL qualified actor after the synchronous
// selection is consumed. Source custody continues to be checked before real
// allocation, without pretending the rule-match occurrence is still active.
func (s *RouteScopedSelection) NativeSourceCurrent() bool {
	ctx, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
	defer cancel()
	return s.NativeSourceCurrentWithContext(ctx)
}

// The explicit facet borrows this guard's remaining deadline. Never retain a
// selector child (which is cancelled after apply) as a transport context.
func (s *RouteScopedSelection) NativeSourceCurrentWithContext(ctx context.Context) bool {
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	if s == nil || s.actor == nil || s.actor.execution == nil || s.occurrence == nil ||
		!s.actor.matchesMetadata(s.occurrence.metadata) || s.actor.execution.chain == nil ||
		!s.actor.execution.chain.NativeCurrentContext(ctx) || s.actor.execution.baselineChain == nil || !s.actor.execution.baselineChain.NativeCurrentContext(ctx) {
		return false
	}
	return s.actor.execution.ReadObservationSource(ctx) == nil
}

// Bind the same original ticket to every already-qualified sequence/trial
// actor. No metadata/name lookup can create an actor or replace its occurrence.
func BindRouteScopedTCPSelectionTicket(ctx context.Context, selection *RouteScopedSelection, ticket RouteScopedTCPSelectionTicket) bool {
	if ctx == nil || ctx.Err() != nil || selection == nil || ticket == nil || !routeScopedSelectionTicketCurrentWithContext(ctx, ticket) {
		return false
	}
	all := append([]*RouteScopedSelection{selection}, selection.sequence...)
	if selection.trial != nil {
		all = append(all, selection.trial)
	}
	for _, s := range all {
		if !s.NativeAdmissionCurrentWithContext(ctx) || s.occurrence != selection.occurrence || s.actor.selectionTicket != nil ||
			!sameScopedPermit(s.actor.execution.permit, selection.actor.execution.permit) {
			return false
		}
	}
	if ctx.Err() != nil || !routeScopedSelectionTicketCurrentWithContext(ctx, ticket) {
		return false
	}
	for _, s := range all {
		s.actor.selectionTicket = ticket
	}
	return true
}

func (f *RouteScopedTCPFlow) SelectionTicket() RouteScopedTCPSelectionTicket {
	if f == nil || f.actor == nil {
		return nil
	}
	return f.actor.selectionTicket
}
func (o *RouteScopedTCPOutcome) SelectionTicket() RouteScopedTCPSelectionTicket {
	if o == nil || o.actor == nil {
		return nil
	}
	return o.actor.selectionTicket
}
