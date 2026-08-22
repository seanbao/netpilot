package appservice

import (
	"reflect"
	"testing"
	"time"
)

type runtimeScopedCurrentReaderForTest interface {
	CurrentReadStatus() RuntimeScopedCurrentStatus
	Current() bool
}

// Reuse the real public review/apply and trusted binding fixture. The status
// tests do not substitute Current or reconstruct a lease from metadata.
func runtimeScopedCurrentPersistentFixture(t *testing.T) (*Service, RuntimePersistentRepairPreviewRequest, *RuntimePersistentRepairScopedExecutionLease, *RuntimePersistentRepairScopedExecutionCollection) {
	t.Helper()
	svc, req, port := persistentScopedFixture(t)
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	if applied := persistentScopedApply(t, svc, preview, &yes, false, false, 941001); applied.State != MutationStateCommitted {
		t.Fatal("actual public persistent apply", applied)
	}
	read, err := svc.ReadRuntimePersistentRepairs(t.Context(), req.Context.ProfileID)
	if err != nil || len(read.Records) != 1 {
		t.Fatal("actual persistent record", err)
	}
	r := read.Records[0]
	lease, err := svc.PrepareRuntimePersistentRepairScopedExecution(t.Context(), RuntimePersistentRepairScopedExecutionRequest{
		ProfileID: read.ProfileID, RecordID: r.RecordID(), ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.RecordSHA256(),
		ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision,
		ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256}, port)
	if err != nil || lease == nil {
		t.Fatal("actual opaque persistent lease", err)
	}
	collection, err := svc.PrepareRuntimePersistentRepairScopedCollection(t.Context(), RuntimePersistentRepairScopedExecutionCollectionRequest{
		ProfileID: read.ProfileID, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion,
		CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256, ExpectedCollectionRevision: read.CollectionRevision,
		PreparedLeases: []*RuntimePersistentRepairScopedExecutionLease{lease}})
	if err != nil || collection == nil || !lease.Current() || !collection.Current() {
		t.Fatal("actual opaque complete persistent collection", err)
	}
	return svc, req, lease, collection
}

func TestRuntimeScopedCurrentStoreBusyPreservesOriginalAuthority(t *testing.T) {
	busyRead := func(t *testing.T, store *stateStore, reader runtimeScopedCurrentReaderForTest) {
		t.Helper()
		store.mu.Lock()
		defer store.mu.Unlock()
		type result struct {
			status  RuntimeScopedCurrentStatus
			current bool
		}
		done := make(chan result, 1)
		go func() { done <- result{reader.CurrentReadStatus(), reader.Current()} }()
		select {
		case got := <-done:
			if got.status != RuntimeScopedCurrentStoreBusy || got.current {
				t.Fatal("held real Core mutex did not report only fail-closed StoreBusy", got)
			}
		case <-time.After(time.Second):
			t.Fatal("current read blocked on the real occupied Core mutex")
		}
	}
	t.Run("temporary_lease", func(t *testing.T) {
		svc, req, port, _ := temporaryScopedFixture(t, nil)
		_, use := temporaryScopedUseFixture(t, svc, req, port)
		lease := use.execution
		before, deadline, grant := lease.Record(), lease.ValidUntilUnixMS(), lease.Grant().Binding()
		state := cloneStateFile(svc.stateStore().state)
		busyRead(t, svc.stateStore(), lease)
		if lease.private.retired.Load() || lease.ValidUntilUnixMS() != deadline || !reflect.DeepEqual(lease.Record(), before) {
			t.Fatal("store contention retired or rewrote the original temporary lease")
		}
		if lease.CurrentReadStatus() != RuntimeScopedCurrentReady || !lease.Current() || lease.ValidUntilUnixMS() != deadline ||
			!reflect.DeepEqual(lease.Record(), before) || !reflect.DeepEqual(lease.Grant().Binding(), grant) || !reflect.DeepEqual(svc.stateStore().state, state) {
			t.Fatal("unlock did not recover only the original current temporary authority/deadline")
		}
	})
	t.Run("persistent_lease_and_collection", func(t *testing.T) {
		svc, _, lease, collection := runtimeScopedCurrentPersistentFixture(t)
		before, deadline, binding := lease.Record(), lease.ValidUntilUnixMS(), collection.Binding()
		state := cloneStateFile(svc.stateStore().state)
		busyRead(t, svc.stateStore(), lease)
		busyRead(t, svc.stateStore(), collection)
		if lease.private.retired.Load() || collection.private.retired.Load() {
			t.Fatal("store contention retired original persistent custody")
		}
		if lease.CurrentReadStatus() != RuntimeScopedCurrentReady || collection.CurrentReadStatus() != RuntimeScopedCurrentReady ||
			!lease.Current() || !collection.Current() || lease.ValidUntilUnixMS() != deadline ||
			!reflect.DeepEqual(lease.Record(), before) || !reflect.DeepEqual(collection.Binding(), binding) || !reflect.DeepEqual(svc.stateStore().state, state) {
			t.Fatal("unlock renewed, rewrote or lost original persistent authority")
		}
	})
}

func TestRuntimeScopedCurrentUnavailableRejectsRevokedAndExpiredAuthority(t *testing.T) {
	for _, reason := range []string{"revoked", "expired"} {
		t.Run("temporary_"+reason, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			applied, use := temporaryScopedUseFixture(t, svc, req, port)
			lease := use.execution
			before, deadline := lease.Record(), lease.ValidUntilUnixMS()
			if lease.CurrentReadStatus() != RuntimeScopedCurrentReady {
				t.Fatal("missing original positive temporary authority")
			}
			originalClock := lease.private.clock
			if reason == "revoked" {
				if out := temporaryScopedRevoke(t, svc, req, *applied.TemporaryTargetRoute, 941002); out.State != MutationStateCommitted {
					t.Fatal("actual public temporary revoke", out)
				}
			} else {
				// Existing trusted Core clock seam: sample the ORIGINAL deadline,
				// without editing issuance, Native facts, stored record or TTL.
				lease.private.clock = func() time.Time { return time.UnixMilli(deadline) }
			}
			if lease.CurrentReadStatus() != RuntimeScopedCurrentUnavailable || lease.Current() || !lease.private.retired.Load() {
				t.Fatal("revoked/expired temporary authority became Busy/Ready or avoided original retirement")
			}
			// Known retirement dominates an independently occupied store mutex.
			func() {
				svc.stateStore().mu.Lock()
				defer svc.stateStore().mu.Unlock()
				if lease.CurrentReadStatus() != RuntimeScopedCurrentUnavailable || lease.Current() {
					t.Fatal("retired temporary lease was misreported as store contention")
				}
			}()
			lease.private.clock = originalClock
			if lease.CurrentReadStatus() != RuntimeScopedCurrentUnavailable || lease.Current() || lease.ValidUntilUnixMS() != deadline || !reflect.DeepEqual(lease.Record(), before) {
				t.Fatal("old temporary opaque authority revived or extended after unavailability")
			}
		})

		t.Run("persistent_"+reason, func(t *testing.T) {
			svc, req, lease, collection := runtimeScopedCurrentPersistentFixture(t)
			before, deadline, binding := lease.Record(), lease.ValidUntilUnixMS(), collection.Binding()
			if lease.CurrentReadStatus() != RuntimeScopedCurrentReady || collection.CurrentReadStatus() != RuntimeScopedCurrentReady {
				t.Fatal("missing original positive persistent authority")
			}
			originalLeaseClock, originalCollectionClock := lease.private.clock, collection.private.clock
			if reason == "revoked" {
				read, err := svc.ReadRuntimePersistentRepairs(t.Context(), req.Context.ProfileID)
				if err != nil || len(read.Records) != 1 {
					t.Fatal(err)
				}
				r := read.Records[0]
				command := mutationRequestForTest(t, time.Now(), 941003, CoreMutationRevokeRuntimePersistentRepair,
					revokeRuntimePersistentRepairPayload{ExpectedCollectionRevision: read.CollectionRevision, ExpectedRecordRevision: r.Revision,
						ExpectedRecordSHA256: r.RecordSHA256(), ProfileID: read.ProfileID, RecordID: r.RecordID()})
				if out, err := svc.ExecuteCoreMutation(t.Context(), command); err != nil || out.State != MutationStateCommitted {
					t.Fatal("actual public persistent revoke", err, out)
				}
			} else {
				lease.private.clock = func() time.Time { return time.UnixMilli(deadline) }
				collection.private.clock = lease.private.clock
			}
			// Check the original lease retirement first, then the complete cohort.
			// The collection keeps its original no-extra-retirement behavior.
			if lease.CurrentReadStatus() != RuntimeScopedCurrentUnavailable || !lease.private.retired.Load() ||
				collection.CurrentReadStatus() != RuntimeScopedCurrentUnavailable || lease.Current() || collection.Current() {
				t.Fatal("revoked/expired persistent custody reported Busy/Ready")
			}
			// Revoke/expiry really retired this opaque lease above; an occupied
			// store cannot downgrade that known denial into retryable Busy.
			func() {
				svc.stateStore().mu.Lock()
				defer svc.stateStore().mu.Unlock()
				if lease.CurrentReadStatus() != RuntimeScopedCurrentUnavailable || lease.Current() {
					t.Fatal("retired persistent lease became Busy while the real store mutex was held")
				}
			}()
			lease.private.clock, collection.private.clock = originalLeaseClock, originalCollectionClock
			if lease.CurrentReadStatus() != RuntimeScopedCurrentUnavailable || collection.CurrentReadStatus() != RuntimeScopedCurrentUnavailable ||
				lease.Current() || collection.Current() || lease.ValidUntilUnixMS() != deadline ||
				!reflect.DeepEqual(lease.Record(), before) || !reflect.DeepEqual(collection.Binding(), binding) {
				t.Fatal("old persistent opaque custody revived or original permission/deadline changed")
			}
		})
	}
}
