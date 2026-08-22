package appservice

import (
	"context"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Trusted Native test facet, not actual holder/socket proof. No Core re-entry
// occurs from the actual-absence callback while status holds its mutex.
type scopedAbsenceTestWitness struct {
	*temporaryScopedInstallationTestPort
	directory    *RuntimeTemporaryTargetScopedStateCollection
	actorTargets []routing.TargetIdentity
	calls        int
	onAbsent     func(int)
}

func (w *scopedAbsenceTestWitness) ReadRuntimeTemporaryTargetScopedExecution(context.Context, string) (RuntimeTemporaryTargetScopedInstallationWitness, error) {
	return w, nil
}
func (w *scopedAbsenceTestWitness) CanConfirmScopedTargetAbsent(target routing.TargetIdentity) bool {
	w.calls++
	if w.onAbsent != nil {
		w.onAbsent(w.calls)
	}
	if w.directory == nil {
		return false
	}
	for _, slot := range w.directory.Slots() {
		if slot.Target == target {
			return false
		}
	}
	for _, actor := range w.actorTargets {
		if actor == target {
			return false
		}
	}
	return true
}

func TestScopedTemporaryEmptyStatusRequiresFullDirectoryAndActualTargetAbsence(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	state, err := svc.PrepareRuntimeTemporaryTargetScopedStateCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req))
	if err != nil {
		t.Fatal(err)
	}
	b := state.Binding()
	base := &temporaryScopedInstallationTestPort{current: true, facts: RuntimeTemporaryTargetScopedInstallationFacts{ProfileID: b.ProfileID,
		ConfigurationRevision: b.ConfigurationRevision, CatalogIdentitySHA256: b.CatalogIdentitySHA256, Publication: b.Publication,
		InstallationReference: "trusted-native-empty:actual", CollectionEpoch: b.CollectionEpoch}}
	readReq := RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &req.Scoped.Target}
	read, err := svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, base)
	if err != nil || read.EmptySlotExecutionStatus == nil || read.EmptySlotExecutionStatus.State == "confirmed_inactive" {
		t.Fatal("Prepared/Installed empty subset alone falsely confirmed absence", read, err)
	}
	w := &scopedAbsenceTestWitness{temporaryScopedInstallationTestPort: base, directory: state}
	read, err = svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, w)
	if err != nil || read.EmptySlotExecutionStatus.State != "confirmed_inactive" || w.calls != 2 {
		t.Fatal("actual full absence was not reread", read, err, w.calls)
	}
	w.actorTargets = []routing.TargetIdentity{req.Scoped.Target}
	read, err = svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, w)
	if err != nil || read.EmptySlotExecutionStatus.State == "confirmed_inactive" {
		t.Fatal("actual actor survived but subset claimed empty", read, err)
	}
	w.actorTargets = nil
	w.calls = 0
	w.onAbsent = func(n int) {
		if n == 2 {
			w.actorTargets = []routing.TargetIdentity{req.Scoped.Target}
		}
	}
	read, err = svc.ReadRuntimeScopedTemporaryTargetRouteWithExecution(context.Background(), readReq, w)
	if err != nil || read.EmptySlotExecutionStatus.State == "confirmed_inactive" {
		t.Fatal("changed final absence survived reread", read, err)
	}
	// A current pending-only directory is not global empty even though no lease
	// can execute. Its independently authenticated target remains explicit.
	_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, temporaryScopedCurrentRequest(svc, req), port, 900), 899240)
	if applied.State != MutationStateCommitted {
		t.Fatal(applied)
	}
	pending, err := svc.PrepareRuntimeTemporaryTargetScopedStateCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req))
	if err != nil || len(pending.Leases()) != 0 || len(pending.Slots()) != 1 {
		t.Fatal(pending, err)
	}
	w.directory = pending
	w.onAbsent = nil
	w.actorTargets = nil
	if w.CanConfirmScopedTargetAbsent(req.Scoped.Target) {
		t.Fatal("pending directory became target/global empty ACK")
	}
}
