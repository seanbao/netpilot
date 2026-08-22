package appservice

import (
	"context"
	"testing"
	"time"
)

// These are refusing context-method unit models, with no lease or actor.
type chainContextObservationOwner struct {
	calls int
	wait  bool
	value bool
}

func (w *chainContextObservationOwner) NativeCurrent() bool {
	w.calls++
	return false
}

func (w *chainContextObservationOwner) NativeCurrentWithContextFor(ctx context.Context, _ interface{ NativeCurrent() bool }) bool {
	w.calls++
	if w.wait {
		<-ctx.Done()
	}
	return w.value
}

type countedChainObservationContext struct {
	context.Context
	errors int
}

func (c *countedChainObservationContext) Err() error {
	c.errors++
	return c.Context.Err()
}

func TestChainContextObservationPreservesRefusalAndUnknownShortCircuit(t *testing.T) {
	for _, mode := range []string{"cancelled-before-call", "deadline-after-true", "unknown-false-after-deadline"} {
		t.Run(mode, func(t *testing.T) {
			run := func(observe bool) (bool, int, int, runtimeTicketContextObservation, time.Time) {
				parent, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
				defer cancel()
				deadline, _ := parent.Deadline()
				if mode == "cancelled-before-call" {
					cancel()
				}
				counted := &countedChainObservationContext{Context: parent}
				owner := &chainContextObservationOwner{wait: true, value: mode == "deadline-after-true"}
				var output runtimeTicketContextObservation
				var observation *runtimeTicketContextObservation
				if observe {
					observation = &output
				}
				accepted := scopedNativeCurrentWithContextObservation(counted, owner, observation)
				return accepted, owner.calls, counted.errors, output, deadline
			}
			original, calls, errors, _, _ := run(false)
			observed, observedCalls, observedErrors, output, deadline := run(true)
			if original || observed || calls != observedCalls || errors != observedErrors {
				t.Fatal("observing altered the original refusing call sequence", calls, observedCalls, errors, observedErrors)
			}
			switch mode {
			case "cancelled-before-call":
				if output.errorCode != "cancelled" || output.deadlineKnown || !output.observedAt.IsZero() || calls != 0 || errors != 1 {
					t.Fatal("cancelled entry acquired a deadline or a custody call", output)
				}
			case "deadline-after-true":
				if output.errorCode != "deadline_exceeded" || !output.deadlineKnown || output.deadline != deadline || output.observedAt.Before(deadline) || calls != 1 || errors != 2 {
					t.Fatal("the actual original second Err was not copied", output, calls, errors)
				}
			case "unknown-false-after-deadline":
				if output.errorCode != "" || output.deadlineKnown || !output.observedAt.IsZero() || calls != 1 || errors != 1 {
					t.Fatal("a failed inner method was rechecked and relabelled as expiry", output, calls, errors)
				}
			}
		})
	}
}
