package appservice

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/rulerepair"
)

func persistentToggleCommand(t *testing.T, f temporaryTargetAuthorityFixture, nonce int, enabled bool) CoreMutationExecuteRequest {
	t.Helper()
	r := f.readPersistent(t)
	item := r.Records[0]
	return mutationRequestForTest(t, time.UnixMilli(f.now), nonce, CoreMutationSetRuntimePersistentRepairEnabled,
		setRuntimePersistentRepairEnabledPayload{Enabled: &enabled, ProfileID: r.ProfileID, RecordID: item.Record.ID,
			ExpectedCollectionRevision: r.CollectionRevision, ExpectedConfigurationRevision: r.ConfigurationRevision,
			ExpectedRecordRevision: item.Revision, ExpectedRecordSHA256: item.Record.IdentitySHA256})
}

func TestPersistentRepairToggleSQLiteReopenPreservesScopePriorityAndExactReplay(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := currentPersistent(t, store)
	f.apply(t, 21100)
	original := f.read(t).Records[0]
	old := f.execution(t)
	var commands []CoreMutationExecuteRequest
	for i, enabled := range []bool{false, true} {
		q, o := f.change(t, 21101+i, &enabled)
		commands = append(commands, q)
		if o.State != MutationStateCommitted || o.PersistentRepair == nil {
			t.Fatal(o)
		}
		before, version := cloneStateFile(store.state), store.version
		replay := f.execute(t, q)
		if !replay.Replayed || !reflect.DeepEqual(o.PersistentRepair, replay.PersistentRepair) || version != store.version || !reflect.DeepEqual(before, store.state) {
			t.Fatal("toggle replay changed immutable data")
		}
		item := f.read(t).Records[0]
		if !reflect.DeepEqual(item.Scoped, original.Scoped) || item.SavedRevision() != original.SavedRevision() || item.Revision != original.Revision+uint64(i)+1 {
			t.Fatal("toggle rewrote exact scope/saved priority", item)
		}
	}
	if old.Current() {
		t.Fatal("old allocation resurrected after disable/enable")
	}
	if !f.execution(t).Current() {
		t.Fatal("enabled durable record cannot prepare fresh actor")
	}
	want, version := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs), store.version
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(reopened)
	defer svc.Close()
	if !reflect.DeepEqual(want, reopened.state.RuntimePersistentRepairs) || version != reopened.version || len(reopened.runtimePersistentRepairIssued) != 0 {
		t.Fatal("restart lost exact durable directive or restored actor")
	}
	for _, q := range commands {
		out, err := svc.QueryCoreMutation(t.Context(), CoreMutationQueryRequest{LogicalID: q.LogicalID})
		if err != nil || out.State != MutationStateCommitted || out.PersistentRepair == nil {
			t.Fatal("durable toggle journal lost", out, err)
		}
	}
}
func TestPersistentRepairToggleConflictRetirementAndWriteFailure(t *testing.T) {
	for _, failure := range []string{"stale_record", "stale_collection", "wrong_configuration", "needs_review", "revoked", "disk"} {
		t.Run(failure, func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f := currentPersistent(t, store)
			defer f.svc.Close()
			f.apply(t, 21110)
			no := false
			if _, o := f.change(t, 21111, &no); o.State != MutationStateCommitted {
				t.Fatal(o)
			}
			if failure == "needs_review" {
				f.port.bindingErr = rulerepair.ErrPersistentRepairNeedsReview
				if err := f.rebind(t); err != nil {
					t.Fatal(err)
				}
			}
			if failure == "revoked" {
				if _, o := f.change(t, 21112, nil); o.State != MutationStateCommitted {
					t.Fatal(o)
				}
			}
			r := f.read(t)
			item := r.Records[0]
			yes := true
			p := setRuntimePersistentRepairEnabledPayload{Enabled: &yes, ProfileID: r.ProfileID, RecordID: item.RecordID(), ExpectedConfigurationRevision: r.ConfigurationRevision, ExpectedCollectionRevision: r.CollectionRevision, ExpectedRecordRevision: item.Revision, ExpectedRecordSHA256: item.RecordSHA256()}
			switch failure {
			case "stale_record":
				p.ExpectedRecordRevision--
			case "stale_collection":
				p.ExpectedCollectionRevision = "sha256:" + strings.Repeat("f", 64)
			case "wrong_configuration":
				p.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("f", 64)
			case "disk":
				if _, err := store.coreState.history.db.Exec("CREATE TRIGGER fail_toggle BEFORE UPDATE ON core_business_state WHEN instr(NEW.payload, '\"state\":\"enabled\"') > 0 BEGIN SELECT RAISE(ABORT, 'controlled toggle failure'); END"); err != nil {
					t.Fatal(err)
				}
			}
			before := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
			q := mutationRequestForTest(t, time.Now(), 21113, CoreMutationSetRuntimePersistentRepairEnabled, p)
			o, err := f.svc.ExecuteCoreMutation(t.Context(), q)
			if err == nil && o.State == MutationStateCommitted || !reflect.DeepEqual(before, store.state.RuntimePersistentRepairs) {
				t.Fatal("invalid/failed toggle changed persistent record", o, err)
			}
			loaded, err := store.coreState.Load()
			if err != nil || !reflect.DeepEqual(before, loaded.state.RuntimePersistentRepairs) {
				t.Fatal("rejected toggle changed SQLite", err)
			}
		})
	}
}
func TestPersistentRepairDisabledProviderABARequiresReview(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 21120)
	no := false
	if _, o := f.change(t, 21121, &no); o.State != MutationStateCommitted {
		t.Fatal(o)
	}
	original := f.read(t).Records[0].Scoped
	f.readmit(t, func(p *RuntimeCatalogPublication) {
		p.NativeEpoch += 2
		p.RuleRevision = "sha256:" + strings.Repeat("9", 64)
	})
	if err := f.rebind(t); err != nil {
		t.Fatal(err)
	}
	if item := f.read(t).Records[0]; item.State != RuntimePersistentRepairNeedsReview || !reflect.DeepEqual(item.Scoped, original) {
		t.Fatal("disabled ignored source ABA or destroyed provenance")
	}
	yes := true
	if _, o := f.change(t, 21122, &yes); o.State != MutationStateRejectedTerminal {
		t.Fatal("review-required record enabled", o)
	}
	if len(f.execution(t).Leases()) != 0 {
		t.Fatal("disabled provider ABA minted actor")
	}
}
func TestPersistentRepairResumeCannotUseAnEarlierNativeActivationReceipt(t *testing.T) {
	f := currentPersistent(t, nil)
	f.apply(t, 21130)
	old := f.execution(t)
	id := f.read(t).Records[0].RecordID()
	w := &currentPersistentInstallation{collection: old, current: true}
	if f.status(t, w).ExecutionStatuses[id].State != "confirmed_active" {
		t.Fatal("original current installation failed")
	}
	for i, enabled := range []bool{false, true} {
		if _, o := f.change(t, 21131+i, &enabled); o.State != MutationStateCommitted {
			t.Fatal(o)
		}
	}
	if s := f.status(t, w).ExecutionStatuses[id]; s.State == "confirmed_active" {
		t.Fatal("old native activation falsely confirmed resume", s)
	}
	fresh := f.execution(t)
	w.collection = fresh
	if f.status(t, w).ExecutionStatuses[id].State != "confirmed_active" || old.Current() || fresh.Leases()[0].ActivationRevision() <= old.Leases()[0].ActivationRevision() {
		t.Fatal("fresh activation not joined or old one revived")
	}
}
