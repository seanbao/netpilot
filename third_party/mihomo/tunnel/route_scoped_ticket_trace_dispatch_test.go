package tunnel

import (
	"context"
	"reflect"
	"testing"
)

// These arbitrary ticket facets are refusing models. No actor, capture or
// native authority is created; an optional trace must never replace Current.
type ticketTraceContextOwner struct{ trace *[]string }

func (p *ticketTraceContextOwner) Current() bool {
	*p.trace = append(*p.trace, "original-current")
	return false
}
func (p *ticketTraceContextOwner) CurrentWithContextFor(_ context.Context, original interface{ Current() bool }) bool {
	if original != p {
		return original.Current()
	}
	*p.trace = append(*p.trace, "original-context")
	return false
}
func (p *ticketTraceContextOwner) CurrentWithContextAndReasonFor(context.Context, interface{ Current() bool }) (bool, string) {
	*p.trace = append(*p.trace, "unexpected-trace")
	return true, "ticket_final_context"
}

type ticketTracePromotedOverride struct{ *ticketTraceContextOwner }

func (p *ticketTracePromotedOverride) Current() bool {
	*p.trace = append(*p.trace, "override-current")
	return false
}

type ticketTraceOnly struct{ trace *[]string }

func (p *ticketTraceOnly) Current() bool {
	*p.trace = append(*p.trace, "original-current")
	return false
}
func (p *ticketTraceOnly) CurrentWithContextAndReasonFor(context.Context, interface{ Current() bool }) (bool, string) {
	*p.trace = append(*p.trace, "unexpected-trace-only")
	return true, "ticket_final_context"
}
func TestScopedApplyTicketTraceRejectsGenericAndPromotedFacets(t *testing.T) {
	for _, kind := range []string{"contextual", "promoted-override", "trace-only", "unbounded", "cancelled"} {
		t.Run(kind, func(t *testing.T) {
			run := func(observe bool) (bool, []string, string) {
				var trace []string
				owner := &ticketTraceContextOwner{&trace}
				var ticket RouteScopedTCPSelectionTicket = owner
				if kind == "promoted-override" {
					ticket = &ticketTracePromotedOverride{owner}
				}
				if kind == "trace-only" {
					ticket = &ticketTraceOnly{&trace}
				}
				ctx, cancel := context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)
				defer cancel()
				if kind == "unbounded" {
					ctx = context.Background()
				}
				if kind == "cancelled" {
					cancel()
				}
				var diagnostic *routeScopedCurrentDiagnostic
				if observe {
					diagnostic = &routeScopedCurrentDiagnostic{preserveImmediatePermitCurrent: true}
				}
				result := routeScopedSelectionTicketCurrentWithContextDiagnostic(ctx, ticket, diagnostic)
				stage := ""
				if diagnostic != nil {
					stage = diagnostic.ticketStage
				}
				return result, trace, stage
			}
			expected, calls, _ := run(false)
			actual, observed, stage := run(true)
			if expected || actual || stage != "" || !reflect.DeepEqual(calls, observed) {
				t.Fatal("new ticket trace changed original refusing call", kind, expected, actual, calls, observed, stage)
			}
			want := []string{"original-context"}
			if kind == "promoted-override" {
				want = []string{"override-current"}
			}
			if kind == "unbounded" || kind == "trace-only" {
				want = []string{"original-current"}
			}
			if kind == "cancelled" {
				want = nil
			}
			if !reflect.DeepEqual(observed, want) {
				t.Fatal("unexpected original dispatch", kind, observed, want)
			}
		})
	}
}
