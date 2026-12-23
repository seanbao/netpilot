package tunnel

import (
	"context"
	"time"

	C "github.com/metacubex/mihomo/constant"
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
	if pending, ok := ticket.(interface{ SelectionPending() bool }); ok && isRouteScopedCoreTicket(ticket) && !pending.SelectionPending() {
		return false
	}
	if ctx != nil {
		if ctx.Err() != nil {
			return false
		}
		if _, bounded := ctx.Deadline(); bounded {
			if contextual, ok := ticket.(interface {
				CurrentWithContextFor(context.Context, interface{ Current() bool }) bool
			}); ok {
				if diagnostic != nil && diagnostic.preserveImmediatePermitCurrent && isRouteScopedCoreTicket(ticket) {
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
	return s != nil && s.actor != nil && s.actor.execution != nil && s.occurrence != nil &&
		s.actor.matchesMetadata(s.occurrence.metadata) && s.actor.execution.observationChainsCurrent(ctx)
}

func isRouteScopedCoreTicket(ticket RouteScopedTCPSelectionTicket) bool {
	return routeNativeConcrete(ticket, "github.com/seanbao/netpilot/internal/appservice", "RuntimeEnhancementTargetSelectionTicket")
}

// Abandon only an exact Core reservation. The concrete method is a
// nonblocking CAS. Never dispatch to an embedded/foreign ticket.
func (p *routeScopedProxy) discardPendingSelection() {
	if p == nil {
		return
	}
	if t, ok := p.selectionTicket.(interface{ DiscardPendingSelection() }); ok && isRouteScopedCoreTicket(p.selectionTicket) {
		t.DiscardPendingSelection()
	}
}

// This path is limited to the pre-dial handoff. Never refund a
// comparison after an adapter has had the opportunity to send.
func (p *routeScopedProxy) discardUnstartedSelection() {
	if p != nil && p.network == C.UDP {
		if t, ok := p.selectionTicket.(interface{ DiscardUnstartedSelection() }); ok && isRouteScopedCoreTicket(p.selectionTicket) {
			t.DiscardUnstartedSelection()
			return
		}
	}
	p.discardPendingSelection()
}

// An actual socket can still need the original ticket to validate UDP
// windows or a TCP trial. Only consume its allocation. The exact Core
// implementation is a nonblocking CAS, safe under the UDP association lock.
func (p *routeScopedProxy) completeSelection() {
	if p == nil {
		return
	}
	if t, ok := p.selectionTicket.(interface{ CompleteSelection() }); ok && isRouteScopedCoreTicket(p.selectionTicket) {
		t.CompleteSelection()
	}
}

func BindRouteScopedTCPSelectionTicket(ctx context.Context, selection *RouteScopedSelection, ticket RouteScopedTCPSelectionTicket) bool {
	return bindRouteScopedSelectionTicket(ctx, selection, ticket, C.TCP)
}

// Both transports bind one ticket to an already-qualified occurrence. Neither
// a failed join nor a late withdrawal may leave a partially bound sequence.
func bindRouteScopedSelectionTicket(ctx context.Context, first *RouteScopedSelection, ticket RouteScopedTCPSelectionTicket, network C.NetWork) bool {
	if ctx == nil || ctx.Err() != nil || first == nil || ticket == nil || first.occurrence == nil || first.occurrence.network != network ||
		!first.occurrence.active.Load() || first.actor == nil || first.actor.execution == nil || first.actor.selectionTicket != nil ||
		network == C.TCP && len(first.sequence) >= MaxRouteScopedTCPAttempts || network == C.UDP && (first.trial != nil || len(first.sequence) >= MaxRouteScopedUDPAttempts) {
		return false
	}
	// The original Core ticket itself joins every retained selection, lease
	// and capture. Validate it once after the native-only checks below. A
	// foreign ticket may perform work in Current. Keep both fences for it.
	if !isRouteScopedCoreTicket(ticket) && !routeScopedSelectionTicketCurrentWithContext(ctx, ticket) {
		return false
	}
	var choices [MaxRouteScopedTCPAttempts + 1]*RouteScopedSelection
	choices[0] = first
	all := append(choices[:1], first.sequence...)
	if first.trial != nil {
		all = append(all, first.trial)
	}
	for _, s := range all {
		if s == nil || s.occurrence != first.occurrence || s.actor == nil || s.actor.network != network ||
			network == C.UDP && s.trial != nil || s.actor.execution == nil || s.actor.selectionTicket != nil ||
			!sameScopedPermit(s.actor.execution.permit, first.actor.execution.permit) ||
			!s.NativeAdmissionCurrentWithContext(ctx) {
			return false
		}
	}
	if !routeScopedSelectionTicketCurrentWithContext(ctx, ticket) || ctx.Err() != nil || !first.occurrence.active.Load() {
		return false
	}
	for _, s := range all {
		if s.consumed.Load() || s.actor.selectionTicket != nil {
			return false
		}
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
