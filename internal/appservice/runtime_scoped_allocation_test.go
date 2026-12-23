package appservice

import (
	"context"
	"testing"
	"time"
)

// The control plane still reports a busy store immediately. A real allocation
// reads the last committed authority while a telemetry writer owns the store,
// but may never cross a policy transaction or substitute a new actor.
func exerciseScopedAllocationPublication(t *testing.T, store *stateStore, current func(context.Context) bool) {
	t.Helper()
	if current(nil) || current(context.Background()) {
		t.Fatal("admitted an unbounded call")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if !current(ctx) {
		t.Fatal("missing committed authorization")
	}
	func() {
		store.mu.Lock()
		defer store.mu.Unlock()
		if !current(ctx) {
			t.Fatal("a background store turn displaced an installed repair")
		}
		func() {
			writer := beginRuntimeEnhancementAuthorityMutationLocked(store)
			defer endRuntimeEnhancementAuthorityMutationLocked(store, writer)
			if current(ctx) {
				t.Fatal("admitted while the authority publication was changing")
			}
		}()
	}()
	if !current(ctx) {
		t.Fatal("a busy authority poisoned a valid retained lease")
	}
	expired, done := context.WithDeadline(t.Context(), time.Now().Add(-time.Millisecond))
	defer done()
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if current(expired) || current(cancelled) || !current(ctx) {
		t.Fatal("caller expiry or cancellation outlived its own attempt")
	}
}
func TestRuntimeScopedRepairAllocationBoundedOriginalCustody(t *testing.T) {
	t.Run("temporary", func(t *testing.T) {
		svc, req, port, _ := temporaryScopedFixture(t, nil)
		_, use := temporaryScopedUseFixture(t, svc, req, port)
		before := use.execution.ValidUntilUnixMS()
		exerciseScopedAllocationPublication(t, svc.stateStore(), use.execution.CurrentForAllocation)
		if use.execution.ValidUntilUnixMS() != before {
			t.Fatal("read renewed temporary deadline")
		}
	})
	t.Run("persistent", func(t *testing.T) {
		svc, _, lease, collection := runtimeScopedCurrentPersistentFixture(t)
		exerciseScopedAllocationPublication(t, svc.stateStore(), func(ctx context.Context) bool { return collection.CurrentForAllocation(ctx, lease) })
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		copy := *lease
		if collection.CurrentForAllocation(ctx, &copy) || collection.CurrentForAllocation(ctx, nil) {
			t.Fatal("nonmember lease admitted")
		}
		until := lease.ValidUntilUnixMS()
		original := lease.private.clock
		lease.private.clock = func() time.Time { return time.UnixMilli(until) }
		if collection.CurrentForAllocation(ctx, lease) {
			t.Fatal("late selected member admitted")
		}
		lease.private.clock = original
		if collection.CurrentForAllocation(ctx, lease) || lease.ValidUntilUnixMS() != until {
			t.Fatal("expired member revived")
		}
	})
}

// Use real committed revocations from inside the source check to exercise
// the window between validation of the initial slot and final publication.
func TestScopedRepairRevokedDuringNativeCheck(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	t.Run("temporary", func(t *testing.T) {
		svc, req, port, _ := temporaryScopedFixture(t, nil)
		applied, use := temporaryScopedUseFixture(t, svc, req, port)
		lease := use.execution
		if !lease.CurrentForAllocation(ctx) {
			t.Fatal("missing original authorization")
		}
		called := false
		port.onCurrent = func() {
			called = true
			port.onCurrent = nil
			if out := temporaryScopedRevoke(t, svc, req, *applied.TemporaryTargetRoute, 941101); out.State != MutationStateCommitted {
				t.Fatal(out)
			}
		}
		if lease.CurrentForAllocation(ctx) || !called || lease.CurrentForAllocation(ctx) {
			t.Fatal("accepted a revoked temporary repair")
		}
	})
	t.Run("persistent", func(t *testing.T) {
		svc, req, lease, collection := runtimeScopedCurrentPersistentFixture(t)
		read, err := svc.ReadRuntimePersistentRepairs(ctx, req.Context.ProfileID)
		if err != nil || len(read.Records) != 1 || !collection.CurrentForAllocation(ctx, lease) {
			t.Fatal("missing original repair", err)
		}
		row := read.Records[0]
		command := mutationRequestForTest(t, time.Now(), 941102, CoreMutationRevokeRuntimePersistentRepair, revokeRuntimePersistentRepairPayload{ExpectedCollectionRevision: read.CollectionRevision, ExpectedRecordRevision: row.Revision, ExpectedRecordSHA256: row.RecordSHA256(), ProfileID: read.ProfileID, RecordID: row.RecordID()})
		called := false
		lease.private.binding = &allocationTestBinding{lease.private.binding, func() {
			called = true
			if out, err := svc.ExecuteCoreMutation(ctx, command); err != nil || out.State != MutationStateCommitted {
				t.Fatal(err, out)
			}
		}}
		if collection.CurrentForAllocation(ctx, lease) || !called || collection.CurrentForAllocation(ctx, lease) {
			t.Fatal("accepted a revoked persistent repair")
		}
	})
}

type allocationTestBinding struct {
	RuntimePersistentRepairScopedBindingWitness
	before func()
}

func (w *allocationTestBinding) NativeCurrent() bool {
	if f := w.before; f != nil {
		w.before = nil
		f()
	}
	return w.RuntimePersistentRepairScopedBindingWitness.NativeCurrent()
}
