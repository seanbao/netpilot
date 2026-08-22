package appservice

import (
	"reflect"
	"testing"
	"time"
)

func TestCurrentPersistentPublicLegacyPreviewCannotCreateFreshConsent(t *testing.T) {
	f, reader, request := persistentRepairFixture(t, nil)
	before := cloneStateFile(f.svc.stateStore().state)
	if _, err := f.svc.PreviewRuntimePersistentRepair(t.Context(), request, reader); err == nil {
		t.Fatal("old observation/path/hash supplied current persistent consent")
	}
	if !reflect.DeepEqual(before, f.svc.stateStore().state) {
		t.Fatal("legacy refusal reset/mutated user data")
	}
}

func TestCurrentPersistentRetainedLegacyPreviewCannotApply(t *testing.T) {
	f, reader, request := persistentRepairFixture(t, nil)
	preview := persistentPreview(t, f, reader, request)
	before := cloneStateFile(f.svc.stateStore().state)
	out := executeMutationForTest(t, f.svc, persistentApplyCommand(t, f, preview, 917210, false, false), time.UnixMilli(f.now))
	if out.State != MutationStateRejectedTerminal || out.PersistentRepair != nil || f.svc.stateStore().state.RuntimePersistentRepairs != nil {
		t.Fatal("retained V1 preview acquired new persistent consent", out)
	}
	after := f.svc.stateStore().state
	if !reflect.DeepEqual(before.Profiles, after.Profiles) || !reflect.DeepEqual(before.RuleOverlays, after.RuleOverlays) || !reflect.DeepEqual(before.RuntimeTargetLearning, after.RuntimeTargetLearning) {
		t.Fatal("legacy Apply refusal rewrote unrelated user data")
	}
}

func TestCurrentPersistentLegacyEnableCannotCreateForwardConsent(t *testing.T) {
	f, _, _ := persistentProjectionFixture(t)
	before := cloneRuntimePersistentRepairs(f.svc.stateStore().state.RuntimePersistentRepairs).Records[0]
	f.now++
	if out := executeMutationForTest(t, f.svc, persistentToggleCommand(t, f, 917220, false), time.UnixMilli(f.now)); out.State != MutationStateCommitted {
		t.Fatal("historical record could not be disabled", out)
	}
	f.now++
	out := executeMutationForTest(t, f.svc, persistentToggleCommand(t, f, 917221, true), time.UnixMilli(f.now))
	item := f.svc.stateStore().state.RuntimePersistentRepairs.Records[0]
	if out.State != MutationStateRejectedTerminal || item.State != RuntimePersistentRepairDisabled || !reflect.DeepEqual(item.Record, before.Record) {
		t.Fatal("historical toggle acquired forward consent or lost provenance", out, item)
	}
}

// Pure bounded-history reducer test; these rows are not execution evidence.
func TestScopedPersistentMixedHistoricalUseBudget(t *testing.T) {
	v := &runtimePersistentRepairState{Records: make([]RuntimePersistentRepairStoredRecord, 10)}
	for i := range v.Records {
		for j := 0; j < 8; j++ {
			if i < 5 {
				v.Records[i].RecentUses = append(v.Records[i].RecentUses, RuntimePersistentRepairUse{Event: RuntimeTargetEvent{ObservedUnixNS: int64(i*8+j+1) * 1_000_000}})
			} else {
				v.Records[i].ScopedRecentUses = append(v.Records[i].ScopedRecentUses, RuntimePersistentRepairScopedUseFacts{EndedAtUnixMS: int64(i*8 + j + 1)})
			}
		}
	}
	pruneScopedPersistentUses(v)
	total, oldest := 0, int64(81)
	for _, r := range v.Records {
		total += len(r.RecentUses) + len(r.ScopedRecentUses)
		for _, u := range r.RecentUses {
			oldest = min(oldest, u.Event.ObservedUnixNS/1_000_000)
		}
		for _, u := range r.ScopedRecentUses {
			oldest = min(oldest, u.EndedAtUnixMS)
		}
	}
	if total != runtimePersistentRepairRecentLimit || oldest != 17 || len(v.Records[9].ScopedRecentUses) != 8 {
		t.Fatal("combined history budget did not retain newest genuine row positions", total, oldest)
	}
}

func TestCurrentPersistentLegacyProjectionRetiresPermissionButPreservesRecord(t *testing.T) {
	f, _, _ := persistentProjectionFixture(t, nil)
	store := f.svc.stateStore()
	before := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	record := before.Records[0].Record
	issued := temporaryProjectionBuild(t, f, f.now+1)
	projection := issued.BaselineSnapshot.CatalogExecution.PersistentTargetRoutes
	if projection == nil || len(projection.Entries) != 0 {
		t.Fatal("legacy named projection still emitted actor", projection)
	}
	item := store.state.RuntimePersistentRepairs.Records[0]
	if item.State != RuntimePersistentRepairNeedsReview || !reflect.DeepEqual(item.Record, record) || item.RecordSHA256() != record.IdentitySHA256 || item.RecordID() != record.ID {
		t.Fatal("legacy retirement destroyed original user provenance", item)
	}
}
