package mihomo

import (
	"context"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
)

func TestScopedSelectionDiagnosticCancellationIsNotBudgetExpiry(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, finish := context.WithTimeout(context.Background(), -time.Second)
	defer finish()
	for _, tc := range []struct {
		ctx  context.Context
		want string
	}{{context.Background(), "scoped_source_check_declined"}, {cancelled, "scoped_check_cancelled"}, {expired, "scoped_budget_exhausted"}} {
		if got := scopedSelectionDeclineReason(tc.ctx, "scoped_source_check_declined"); got != tc.want {
			t.Fatal("inert diagnostic conflated source, cancellation and expiry", got, tc.want)
		}
	}
}

func TestScopedSelectionDiagnosticDeclineCannotMintAuthority(t *testing.T) {
	r := tunnel.RouteResolution{Network: "tcp"}
	for _, session := range []*ScopedEnhancementExecution{nil, {}} {
		selected := session.SelectContext(context.Background(), r)
		if selected.ScopedExecution != nil || selected.Enforce || selected.Adapter != "" || selected.SecondaryAdapter != "" || selected.DiagnosticReason != "scoped_source_check_declined" {
			t.Fatal("diagnostic created a selection from missing private custody", selected)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	selected := (*ScopedEnhancementExecution)(nil).SelectContext(ctx, r)
	if selected.ScopedExecution != nil || selected.Enforce || selected.DiagnosticReason != "scoped_input_declined" {
		t.Fatal("cancelled diagnostic changed admission", selected)
	}
}

func TestScopedSelectionDiagnosticUsesOriginalNonretiringBusyFence(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	lease := scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 50901)
	session, err := PrepareScopedEnhancementExecution(context.Background(), lease, planning)
	if err != nil || session == nil {
		t.Fatal("publicly confirmed native fixture unavailable", err)
	}
	operations.Lock()
	before := session.lastUnixMS.Load()
	ordinaryStarted := time.Now()
	plain := session.Current()
	reason := ""
	diagnostic := session.currentWithReason(nil, &reason)
	ordinaryElapsed := time.Since(ordinaryStarted)
	ordinaryRetired, ordinaryAfter := session.retired.Load(), session.lastUnixMS.Load()
	// A selector owns one existing validation budget, rather than changing the
	// ordinary Current facet or granting authority while a source read is busy.
	validation, finish := context.WithTimeout(context.Background(), tunnel.MaxRouteScopedValidationDuration)
	defer finish()
	deadline, _ := validation.Deadline()
	selected := session.SelectContext(validation, tunnel.RouteResolution{Network: "tcp"})
	deadlineError, completed := validation.Err(), time.Now()
	retired, after := session.retired.Load(), session.lastUnixMS.Load()
	operations.Unlock()
	if plain || diagnostic || reason != "scoped_current_operations_busy" || ordinaryRetired || ordinaryAfter != before || ordinaryElapsed >= tunnel.MaxRouteScopedValidationDuration {
		t.Fatal("ordinary busy Current ceased to be immediate and inert", plain, diagnostic, reason, ordinaryElapsed, ordinaryRetired, before, ordinaryAfter)
	}
	// A Done wake retains busy; the next-loop expiry check reports context_done.
	if selected.ScopedExecution != nil || selected.Enforce || selected.Adapter != "" || selected.SecondaryAdapter != "" ||
		selected.DiagnosticReason != "scoped_budget_exhausted" || (selected.DiagnosticStage != "scoped_current_operations_busy" && selected.DiagnosticStage != "scoped_current_context_done") ||
		deadlineError != context.DeadlineExceeded || completed.Before(deadline) || retired || before != after || !session.Current() {
		t.Fatal("held busy selector changed original budget/authority/retirement/clock", selected, deadlineError, retired, before, after)
	}
	t.Logf("ordinary Current=%s; selection used only original validation deadline", ordinaryElapsed)
}
