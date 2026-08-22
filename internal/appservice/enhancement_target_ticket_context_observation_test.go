package appservice

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

type ticketObservedCountingContext struct {
	context.Context
	errors, deadlines atomic.Int32
}

func (c *ticketObservedCountingContext) Err() error { c.errors.Add(1); return c.Context.Err() }
func (c *ticketObservedCountingContext) Deadline() (time.Time, bool) {
	c.deadlines.Add(1)
	return c.Context.Deadline()
}

func TestTicketContextObservationCapturesOriginalErrorOnceAndSeparatesCancellation(t *testing.T) {
	for _, mode := range []string{"cancelled", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			f := newSelectionFixture(t)
			_, ticket := f.prepare(t)
			var parent context.Context
			if mode == "cancelled" {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				parent = ctx
			} else {
				ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				defer cancel()
				parent = ctx
			}
			run := func(observe bool) (bool, string, runtimeTicketContextObservation, int32, int32) {
				counted := &ticketObservedCountingContext{Context: parent}
				var observation runtimeTicketContextObservation
				reason := ""
				var current bool
				if observe {
					current = ticket.currentWithContextReasonAndObservation(counted, &reason, &observation)
				} else {
					current = ticket.currentWithContextReason(counted, &reason)
				}
				return current, reason, observation, counted.errors.Load(), counted.deadlines.Load()
			}
			old, oldReason, _, oldErrors, oldDeadlines := run(false)
			current, reason, observed, errors, deadlines := run(true)
			if old || current || oldReason != reason || reason != "ticket_context_input" || oldErrors != 1 || errors != 1 {
				t.Fatal("original Err predicate was repeated or changed", old, current, oldReason, reason, oldErrors, errors)
			}
			if mode == "cancelled" {
				if observed.errorCode != "cancelled" || observed.deadlineKnown || !observed.deadline.IsZero() || !observed.observedAt.IsZero() || deadlines != oldDeadlines {
					t.Fatal("cancellation was mislabeled/sampled as deadline", observed, deadlines, oldDeadlines)
				}
			} else {
				deadline, _ := parent.Deadline()
				if observed.errorCode != "deadline_exceeded" || !observed.deadlineKnown || observed.deadline != deadline || observed.observedAt.Before(observed.deadline) || deadlines != oldDeadlines+1 {
					t.Fatal("same original context deadline observation missing", observed, deadline, deadlines, oldDeadlines)
				}
			}
			if ticket.private.retired.Load() || !ticket.Current() {
				t.Fatal("temporary context failure retired original ticket")
			}
		})
	}
}

func TestTicketContextObservationPreservesLaterBoundedClockAfterFalse(t *testing.T) {
	type fact struct {
		current, ticketRetired, leaseRetired bool
		clockCalls                           int
		sourceCalls                          int64
	}
	for _, mode := range []string{"cancelled", "deadline"} {
		t.Run(mode, func(t *testing.T) {
			run := func(observe bool) (fact, string, runtimeTicketContextObservation, time.Time) {
				f := newSelectionFixture(t)
				_, ticket := f.prepare(t)
				parent, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
				defer cancel()
				parentDeadline, _ := parent.Deadline()
				originalClock := f.learner.private.clock
				clockCalls := 0
				f.learner.private.clock = func() time.Time {
					clockCalls++
					if clockCalls == 2 {
						if mode == "cancelled" {
							cancel()
						} else {
							<-parent.Done()
						}
					}
					return originalClock()
				}
				calls := f.reader.sourceCalls.Load()
				var current bool
				reason := ""
				var observed runtimeTicketContextObservation
				if observe {
					current, reason, observed.errorCode, observed.deadlineKnown, observed.deadline, observed.observedAt = ticket.CurrentWithContextObservationFor(parent, ticket)
				} else {
					current = ticket.CurrentWithContextFor(parent, ticket)
				}
				out := fact{current, ticket.private.retired.Load(), f.lease.private.retired.Load(), clockCalls, int64(f.reader.sourceCalls.Load() - calls)}
				f.learner.private.clock = originalClock
				if !ticket.Current() {
					t.Fatal("temporary original context false retired ticket")
				}
				return out, reason, observed, parentDeadline
			}
			old, _, _, _ := run(false)
			current, reason, observed, parentDeadline := run(true)
			if !reflect.DeepEqual(old, current) || current.current || current.ticketRetired || current.leaseRetired || current.clockCalls != 3 {
				t.Fatal("false current skipped original later deadline/clock work", old, current, reason)
			}
			if reason != "ticket_after_context_view_or_comparison" {
				t.Fatal("wrong original combined post-check branch", reason)
			}
			if mode == "cancelled" {
				if observed.errorCode != "cancelled" || observed.deadlineKnown || !observed.observedAt.IsZero() {
					t.Fatal("caller cancellation was promoted to expiry", observed)
				}
			} else if observed.errorCode != "deadline_exceeded" || !observed.deadlineKnown || !observed.deadline.Before(parentDeadline) || observed.observedAt.Before(observed.deadline) {
				t.Fatal("Core child deadline was replaced by parent50ms or sampled after return", observed, parentDeadline)
			}
		})
	}
}

func TestTicketContextObservationDoesNotInferNestedLeaseFailure(t *testing.T) {
	f := newSelectionFixture(t)
	_, ticket := f.prepare(t)
	f.reader.sourceErr = context.DeadlineExceeded // Native-reader busy sentinel; context itself is live.
	parent, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	current, reason, errorCode, known, deadline, observed := ticket.CurrentWithContextObservationFor(parent, ticket)
	if current || reason != "ticket_lease_current" || errorCode != "" || known || !deadline.IsZero() || !observed.IsZero() {
		t.Fatal("nested unknown false was promoted to actual ticket context expiry", current, reason, errorCode, known, deadline, observed)
	}
	f.reader.sourceErr = nil
	if !ticket.Current() {
		t.Fatal("nested busy sentinel retired original ticket")
	}
}
