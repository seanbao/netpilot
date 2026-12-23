package appservice

import (
	"context"
	"testing"
	"time"
)

// This test facet carries time only. The actual mobile adapter and Core still
// have to validate an issued lease for every admission.
type transportGuardClock struct {
	context.Context
	started time.Time
}

func (g transportGuardClock) RouteScopedTCPGuardStart() time.Time { return g.started }

func TestTransportGuardSharesOnlyOriginalBoundedWindow(t *testing.T) {
	now := time.Now()
	ctx, cancel := context.WithDeadline(t.Context(), now.Add(50*time.Millisecond))
	defer cancel()
	guard := transportGuardClock{ctx, now}
	expected := now.Add(runtimeEnhancementExecutionCheckBudget)
	if d, ok := RuntimeEnhancementSourceWaitDeadline(guard); !ok || d != expected {
		t.Fatal("unexpected wait deadline", d)
	}
	first, endFirst := scopedSelectionCheckContext(guard)
	second, endSecond := enhancementCheckContext(RuntimeEnhancementExecutionSourceWaitContext(first))
	endSecond()
	endFirst()
	if first != guard || second != guard || ctx.Err() != nil {
		t.Fatal("nested validation restarted or cancelled the shared window")
	}
	if d, ok := RuntimeEnhancementSourceWaitDeadline(second); !ok || d != expected {
		t.Fatal("nested validation moved the wait deadline")
	}
	cancel()
	if second.Err() != context.Canceled {
		t.Fatal("original cancellation lost")
	}

	// A long or missing deadline may never opt out of the ordinary cap.
	parent, stop := context.WithTimeout(t.Context(), 6*time.Second)
	defer stop()
	for _, c := range []context.Context{
		parent, transportGuardClock{parent, now},
		transportGuardClock{context.Background(), now},
		transportGuardClock{parent, time.Time{}},
		transportGuardClock{parent, now.Add(time.Hour)},
	} {
		if _, ok := RuntimeEnhancementSourceWaitDeadline(c); ok {
			t.Fatal("invalid window accepted")
		}
		child, release := enhancementCheckContext(c)
		d, bounded := child.Deadline()
		release()
		if !bounded || time.Until(d) > runtimeEnhancementExecutionCheckBudget {
			t.Fatal("ordinary cap lost")
		}
	}
}

func TestTransportGuardSpentWaitStillRequiresLiveAuthority(t *testing.T) {
	cohort, reader, _ := enhancementCollectionDiagnosticFixture(t)
	// Model a runnable verification that resumes after its lock wait allowance.
	// Do not schedule a delay that depends on the host's wall-clock load.
	started := time.Now().Add(-80 * time.Millisecond)
	deadline := started.Add(time.Second)
	ctx, cancel := context.WithDeadline(t.Context(), deadline)
	defer cancel()
	guard := transportGuardClock{ctx, started}
	reader.onSource = func(c context.Context) {
		if d, ok := c.Deadline(); !ok || d != deadline || RuntimeEnhancementExecutionSourceMayWait(c) {
			t.Fatal("late read acquired more wait time")
		}
	}
	count := reader.sourceCalls.Load()
	if current, why := cohort.CurrentWithContext(guard); !current {
		t.Fatal("live source rejected", why)
	}
	reader.sourceErr = errRuntimeEnhancementSourceBusy
	if current, why := cohort.CurrentWithContext(guard); current || why != "scoped_cohort_current_validator_busy" {
		t.Fatal("busy source admitted or mislabeled", why)
	}
	if reader.sourceCalls.Load() != count+2 {
		t.Fatal("missing source check or unexpected retry")
	}
	reader.sourceErr = nil
	reader.onSource = func(context.Context) { cancel() }
	if current, _ := cohort.CurrentWithContext(guard); current {
		t.Fatal("caller cancellation accepted")
	}
	reader.onSource = nil
	if !cohort.Current() {
		t.Fatal("busy/cancelled check retired the confirmed grant")
	}

	// A changed source remains terminal even if its data is later restored.
	next, stop := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer stop()
	reader.valid = false
	if current, _ := cohort.CurrentWithContext(transportGuardClock{next, time.Now()}); current {
		t.Fatal("lost source accepted")
	}
	reader.valid = true
	if cohort.Current() {
		t.Fatal("lost source revived")
	}
}

func TestTransportGuardNeverExtendsShortCallerDeadline(t *testing.T) {
	start := time.Now()
	earlier := start.Add(10 * time.Millisecond)
	ctx, cancel := context.WithDeadline(t.Context(), earlier)
	defer cancel()
	guard := transportGuardClock{ctx, start}
	if got, ok := RuntimeEnhancementSourceWaitDeadline(guard); !ok || got != earlier {
		t.Fatal(got)
	}
	parent, release := context.WithDeadline(t.Context(), start.Add(-time.Millisecond))
	defer release()
	spent := transportGuardClock{parent, start.Add(-5 * time.Millisecond)}
	if RuntimeEnhancementExecutionSourceMayWait(spent) {
		t.Fatal("spent deadline permits waiting")
	}
	fixture := newSelectionFixture(t)
	_, ticket := fixture.prepare(t)
	if ticket.CurrentWithContext(spent) {
		t.Fatal("expired caller could still allocate")
	}
	if !ticket.Current() {
		t.Fatal("local deadline invalidated the ticket")
	}
}
