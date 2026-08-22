package appservice

import (
	"context"
	"reflect"
	"testing"
)

// Uses the existing issued Core selection fixture. Its native reader remains
// a unit fixture; this is parity/recovery evidence, not actual network proof.
func TestScopedTicketBranchTraceCancellationRecoveryAndOriginalCallParity(t *testing.T) {
	type fact struct {
		current, ticketRetired, leaseRetired, recovered bool
		sourceCalls                                     int64
	}
	for _, mode := range []string{"ready", "cancel-before", "cancel-in-validator", "validator-busy", "source-mismatch", "ticket-expired"} {
		t.Run(mode, func(t *testing.T) {
			run := func(observe bool) (fact, string) {
				f := newSelectionFixture(t)
				_, ticket := f.prepare(t)
				parent, cancel := context.WithCancel(context.Background())
				defer cancel()
				reason := ""
				calls := f.reader.sourceCalls.Load()
				switch mode {
				case "cancel-before":
					cancel()
				case "cancel-in-validator":
					f.reader.onSource = func(context.Context) { cancel() }
				case "validator-busy":
					f.reader.sourceErr = context.DeadlineExceeded
				case "source-mismatch":
					f.reader.sourceErr = ErrRuntimeCatalogSource
				case "ticket-expired":
					f.clock.Store(ticket.private.until)
				}
				var current bool
				if observe {
					current, reason = ticket.CurrentWithContextAndReason(parent)
				} else {
					current = ticket.CurrentWithContext(parent)
				}
				out := fact{current: current, ticketRetired: ticket.private.retired.Load(), leaseRetired: f.lease.private.retired.Load(), sourceCalls: int64(f.reader.sourceCalls.Load() - calls)}
				f.reader.onSource = nil
				f.reader.sourceErr = nil
				out.recovered = ticket.Current()
				return out, reason
			}
			expected, _ := run(false)
			actual, reason := run(true)
			if !reflect.DeepEqual(actual, expected) {
				t.Fatal("ticket branch observation changed original calls/retirement/recovery", mode, expected, actual, reason)
			}
			if mode == "ready" {
				if !actual.current || reason != "" {
					t.Fatal("ready original ticket changed", actual, reason)
				}
			} else if actual.current || reason == "" {
				t.Fatal("original declining ticket lacks branch", actual, reason)
			}
			if mode == "cancel-before" && reason != "ticket_context_input" {
				t.Fatal("wrong original initial context branch", reason)
			}
			if mode == "ticket-expired" && reason != "ticket_initial_window_or_view" {
				t.Fatal("wrong original ticket window branch", reason)
			}
			if mode == "cancel-before" || mode == "cancel-in-validator" || mode == "validator-busy" {
				if actual.ticketRetired || actual.leaseRetired || !actual.recovered {
					t.Fatal("transient cancellation/busy retired original ticket", mode, actual, reason)
				}
			}
		})
	}
}
