package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// This exercises Core's existing confirmed-grant fixture. It is a Core unit
// check; it does not establish Native consent, sockets, or device acceptance.
func TestRuntimeEnhancementLeaseReasonPreservesCurrentAndCancellationRecovery(t *testing.T) {
	svc, q, _, now := enhancementExecutionFixture(t, nil)
	enhancementRuntimeTestConfirm(t, svc, q, now, 862901)
	current := now.Add(3 * time.Millisecond)
	cohort := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return current })
	lease := cohort.Leases()[0]
	before := lease.Binding()
	if !lease.CurrentWithContext(context.Background()) {
		t.Fatal("original Core current check failed")
	}
	if ok, reason := lease.CurrentWithContextAndReason(context.Background()); !ok || reason != "" {
		t.Fatal("observing an accepted original Core check changed it", ok, reason)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if lease.CurrentWithContext(cancelled) {
		t.Fatal("original check accepted a cancelled parent")
	}
	if ok, reason := lease.CurrentWithContextAndReason(cancelled); ok || reason != "lease_parent_context" {
		t.Fatal("cancelled original check was not identified", ok, reason)
	}
	if lease.private.retired.Load() || !reflect.DeepEqual(lease.Binding(), before) {
		t.Fatal("observing cancellation changed the original lease")
	}
	if !lease.CurrentWithContext(context.Background()) {
		t.Fatal("the same original lease did not recover after caller cancellation")
	}
}

func TestRuntimeEnhancementLeaseReasonPreservesInputShortCircuit(t *testing.T) {
	var lease *RuntimeEnhancementExecutionLease
	if ok, reason := lease.CurrentWithContextAndReason(nil); ok || reason != "lease_parent_context" {
		t.Fatal("nil parent order changed", ok, reason)
	}
	if ok, reason := lease.CurrentWithContextAndReason(context.Background()); ok || reason != "lease_missing" {
		t.Fatal("nil lease was not refused", ok, reason)
	}
}
