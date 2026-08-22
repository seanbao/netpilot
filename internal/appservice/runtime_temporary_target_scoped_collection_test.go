package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

func temporaryScopedCollectionRequest(t *testing.T, svc *Service, req RuntimeTemporaryTargetRouteContextRequest, leases ...*RuntimeTemporaryTargetScopedExecutionLease) RuntimeTemporaryTargetScopedExecutionCollectionRequest {
	t.Helper()
	read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID})
	if err != nil {
		t.Fatal(err)
	}
	return RuntimeTemporaryTargetScopedExecutionCollectionRequest{ProfileID: req.ProfileID, ExpectedStateVersion: read.SourceStateVersion,
		ExpectedConfigurationRevision: read.ConfigurationRevision, CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256,
		ExpectedCollectionEpoch: read.Epoch, PreparedLeases: leases}
}

func TestScopedTemporaryCollectionAuthenticatesEmptyFullAndDetachedMetadata(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	empty, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req))
	if err != nil || !empty.Current() || len(empty.Leases()) != 0 || empty.Binding().CollectionEpoch != 1 {
		t.Fatal("actual current empty collection not issued", empty, err)
	}
	before := cloneStateFile(svc.stateStore().state)
	if _, err := json.Marshal(empty); !errors.Is(err, ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal("collection became JSON authority", err)
	}
	if (&RuntimeTemporaryTargetScopedExecutionCollection{}).Current() {
		t.Fatal("literal collection acquired authority")
	}
	var forged RuntimeTemporaryTargetScopedExecutionCollection
	if err := json.Unmarshal([]byte(`{}`), &forged); !errors.Is(err, ErrRuntimeTemporaryTargetRouteSource) || forged.Current() {
		t.Fatal("JSON reconstructed custody", err)
	}
	if !reflect.DeepEqual(before, svc.stateStore().state) {
		t.Fatal("empty current check changed durable state")
	}
	_, use := temporaryScopedUseFixture(t, svc, req, port)
	if empty.Current() {
		t.Fatal("old empty collection survived an actual apply")
	}
	request := temporaryScopedCollectionRequest(t, svc, req, use.execution)
	full, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), request)
	if err != nil || !full.Current() || len(full.Leases()) != 1 || full.Leases()[0] != use.execution {
		t.Fatal("full exact opaque cohort lost custody", full, err)
	}
	request.PreparedLeases[0] = nil
	detached := full.Leases()
	detached[0] = nil
	binding := full.Binding()
	binding.CollectionEpoch++
	if !full.Current() || full.Leases()[0] != use.execution || binding.CollectionEpoch == full.Binding().CollectionEpoch {
		t.Fatal("caller mutated private collection through detached values")
	}
	if result, err := svc.ReportRuntimeScopedTemporaryTargetUses(context.Background(), req.ProfileID, []RuntimeTemporaryTargetScopedUseWitness{use}); err != nil || result.AcceptedCount != 1 || !full.Current() {
		t.Fatal("ordinary current use telemetry revoked unchanged installation cohort", result, err)
	}
}

func TestScopedTemporaryCollectionTwoTargetsRequireCompleteOpaqueCohort(t *testing.T) {
	svc, req, firstPort, _ := temporaryScopedFixture(t, nil)
	_, firstUse := temporaryScopedUseFixture(t, svc, req, firstPort)
	secondReq := temporaryScopedCurrentRequest(svc, req)
	secondReq.Scoped.Target.Port++
	secondPort := temporaryScopedCopyPort(firstPort)
	secondPort.facts.Target.Identity = secondReq.Scoped.Target
	preview := temporaryScopedPreview(t, svc, secondReq, secondPort, 900)
	_, applied := temporaryScopedApply(t, svc, preview, 899221)
	if applied.State != MutationStateCommitted {
		t.Fatal(applied)
	}
	second, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, secondReq, applied), secondPort)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req, firstUse.execution)); err == nil || c != nil {
		t.Fatal("a valid subset omitted another active target", c, err)
	}
	c, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req, second, firstUse.execution))
	if err != nil || !c.Current() || len(c.Leases()) != 2 || firstUse.execution.Record().Source.Source.Target.Identity == second.Record().Source.Source.Target.Identity {
		t.Fatal("two independent targets could not install together", c, err)
	}
}

func TestScopedTemporaryCollectionRejectsOmittedDuplicateForgedAndForeignLeases(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	_, use := temporaryScopedUseFixture(t, svc, req, port)
	foreignSvc, foreignReq, foreignPort, _ := temporaryScopedFixture(t, nil)
	_, foreignUse := temporaryScopedUseFixture(t, foreignSvc, foreignReq, foreignPort)
	for _, name := range []string{"missing", "duplicate", "literal", "foreign", "wrong_epoch", "wrong_version", "wrong_catalog", "wrong_profile"} {
		t.Run(name, func(t *testing.T) {
			q := temporaryScopedCollectionRequest(t, svc, req, use.execution)
			switch name {
			case "missing":
				q.PreparedLeases = nil
			case "duplicate":
				q.PreparedLeases = append(q.PreparedLeases, use.execution)
			case "literal":
				q.PreparedLeases[0] = &RuntimeTemporaryTargetScopedExecutionLease{}
			case "foreign":
				q.PreparedLeases[0] = foreignUse.execution
			case "wrong_epoch":
				q.ExpectedCollectionEpoch++
			case "wrong_version":
				q.ExpectedStateVersion.Generation++
			case "wrong_catalog":
				q.CatalogIdentitySHA256 = "sha256:" + sha256Hex([]byte("other catalog"))
			case "wrong_profile":
				q.ProfileID = "other-profile"
			}
			if collection, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), q); err == nil || collection != nil {
				t.Fatal("incomplete/forged cohort gained installation authority", collection, err)
			}
		})
	}
}

func TestScopedTemporaryCollectionPublicRevokeIssuesOnlyNewEmptyAuthority(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	applied, use := temporaryScopedUseFixture(t, svc, req, port)
	full, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req, use.execution))
	if err != nil || !full.Current() {
		t.Fatal(full, err)
	}
	revoked := temporaryScopedRevoke(t, svc, req, *applied.TemporaryTargetRoute, 899210)
	if revoked.State != MutationStateCommitted || full.Current() {
		t.Fatal("public revoke failed to fence installed cohort", revoked)
	}
	empty, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req))
	if err != nil || !empty.Current() || empty.Binding().CollectionEpoch != revoked.TemporaryTargetRoute.Epoch {
		t.Fatal("fresh Core absence did not issue exact empty epoch", empty, err)
	}
	if old, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req, use.execution)); err == nil || old != nil {
		t.Fatal("old retired lease could be reinstalled", old, err)
	}
	// A genuinely fresh public apply invalidates the empty ACK; it cannot make
	// the previously revoked collection current even if the candidate is equal.
	req = temporaryScopedCurrentRequest(svc, req)
	_, reapplied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, temporaryScopedCopyPort(port), 900), 899211)
	if reapplied.State != MutationStateCommitted || empty.Current() || full.Current() {
		t.Fatal("apply/revoke ABA revived an old installation authority", reapplied)
	}
}

func TestScopedTemporaryCollectionTransientContentionIsNotRetirement(t *testing.T) {
	svc, req, _, reader := temporaryScopedFixture(t, nil)
	c, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req))
	if err != nil {
		t.Fatal(err)
	}
	svc.stateStore().mu.Lock()
	if c.Current() {
		t.Fatal("contended Core lock reported current")
	}
	svc.stateStore().mu.Unlock()
	if !c.Current() {
		t.Fatal("contention permanently consumed authority")
	}
	reader.sourceErr = context.DeadlineExceeded
	if c.Current() {
		t.Fatal("unknown native source reported current")
	}
	reader.sourceErr = nil
	if !c.Current() || !reader.bounded.Load() {
		t.Fatal("bounded native contention consumed otherwise-current authority")
	}
	reader.sourceErr = ErrRuntimeCatalogSource
	if c.Current() {
		t.Fatal("actual source mismatch reported current")
	}
	reader.sourceErr = nil
	if c.Current() {
		t.Fatal("native source ABA revived consumed authority")
	}
}

func TestScopedTemporaryCollectionFinalCancellationDeadlineAndClockFence(t *testing.T) {
	for _, name := range []string{"cancelled_before", "cancelled_final", "expired_final", "clock_rollback_final"} {
		t.Run(name, func(t *testing.T) {
			svc, req, _, reader := temporaryScopedFixture(t, nil)
			q := temporaryScopedCollectionRequest(t, svc, req)
			at := time.Now()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if name == "cancelled_before" {
				cancel()
			}
			reader.onSource = func(context.Context) {
				switch name {
				case "cancelled_final":
					cancel()
				case "expired_final":
					at = time.UnixMilli(reader.graph.ValidUntilUnixMS)
				case "clock_rollback_final":
					at = at.Add(-time.Millisecond)
				}
			}
			if c, err := svc.prepareRuntimeTemporaryTargetScopedCollection(ctx, q, func() time.Time { return at }); err == nil || c != nil {
				t.Fatal("final fence issued a false installation authority", c, err)
			}
		})
	}
}

func TestScopedTemporaryStateCollectionAuthenticatesAllPendingSlotsWithoutActorsOrEmptyClaim(t *testing.T) {
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 900), 899230)
	if applied.State != MutationStateCommitted {
		t.Fatal(applied)
	}
	q := temporaryScopedCollectionRequest(t, svc, req)
	if strict, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), q); err == nil || strict != nil {
		t.Fatal("strict old complete installer silently accepted pending subset")
	}
	state, err := svc.PrepareRuntimeTemporaryTargetScopedStateCollection(context.Background(), q)
	if err != nil || !state.Current() || len(state.Leases()) != 0 || len(state.Slots()) != 1 || state.Slots()[0].Prepared {
		t.Fatal("complete current pending directory minted actors or lost active slot", state, err)
	}
	slot := state.Slots()[0]
	if slot.RecordID != applied.TemporaryTargetRoute.RecordID || slot.Target != req.Scoped.Target || slot.SlotRevision != applied.TemporaryTargetRoute.SlotRevision ||
		slot.RecordSHA256 != applied.TemporaryTargetRoute.RecordSHA256 {
		t.Fatal("pending descriptor was reconstructed from an unrelated record", slot)
	}
	if _, err := json.Marshal(state); !errors.Is(err, ErrRuntimeTemporaryTargetRouteSource) || (&RuntimeTemporaryTargetScopedStateCollection{}).Current() {
		t.Fatal("state authority became serializable/reconstructible", err)
	}
	detached := state.Slots()
	detached[0].Prepared = true
	detached[0].RecordID = "caller-forged"
	if state.Slots()[0] != slot || !state.Current() {
		t.Fatal("detached directory mutated custody")
	}
	revoked := temporaryScopedRevoke(t, svc, req, *applied.TemporaryTargetRoute, 899231)
	if revoked.State != MutationStateCommitted || state.Current() {
		t.Fatal("revoke left old complete state current", revoked)
	}
	empty, err := svc.PrepareRuntimeTemporaryTargetScopedStateCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req))
	if err != nil || !empty.Current() || len(empty.Slots()) != 0 || len(empty.Leases()) != 0 || empty.Binding().CollectionEpoch != revoked.TemporaryTargetRoute.Epoch {
		t.Fatal("fresh actual absence did not produce empty directory", empty, err)
	}
}

func TestScopedTemporaryStateCollectionPendingTargetDoesNotEraseOtherOpaqueCapability(t *testing.T) {
	svc, req, aPort, _ := temporaryScopedFixture(t, nil)
	_, aUse := temporaryScopedUseFixture(t, svc, req, aPort)
	bReq := temporaryScopedCurrentRequest(svc, req)
	bReq.Scoped.Target.Port++
	bPort := temporaryScopedCopyPort(aPort)
	bPort.facts.Target.Identity = bReq.Scoped.Target
	_, bApplied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, bReq, bPort, 900), 899232)
	bExecution, err := svc.PrepareRuntimeScopedTemporaryTargetExecution(context.Background(), temporaryScopedExecutionRequest(svc, bReq, bApplied), bPort)
	if err != nil || !bExecution.Current() {
		t.Fatal("fresh B execution absent", err)
	}
	// A is still desired but has no fresh Native preparation. The Core-issued
	// state authenticates both slots, and publishes only B's actual capability.
	aPort.current = false
	q := temporaryScopedCollectionRequest(t, svc, req, bExecution)
	state, err := svc.PrepareRuntimeTemporaryTargetScopedStateCollection(context.Background(), q)
	if err != nil || !state.Current() || len(state.Slots()) != 2 || len(state.Leases()) != 1 || state.Leases()[0] != bExecution || !bExecution.Current() {
		t.Fatal("pending A blocked genuine B or synthesized A capability", state, err)
	}
	for _, slot := range state.Slots() {
		if slot.Prepared != (slot.RecordID == bApplied.TemporaryTargetRoute.RecordID) {
			t.Fatal("wrong per-slot preparation", slot)
		}
	}
	if aUse.execution.Current() {
		t.Fatal("unavailable A Native custody revived through state directory")
	}
	for _, leases := range [][]*RuntimeTemporaryTargetScopedExecutionLease{{{}}, {bExecution, bExecution}, {aUse.execution}, {aUse.execution, bExecution}} {
		q.PreparedLeases = leases
		if bad, err := svc.PrepareRuntimeTemporaryTargetScopedStateCollection(context.Background(), q); err == nil || bad != nil {
			t.Fatal("partial publication accepted forged/stale/duplicate actors", bad, err)
		}
	}
}
