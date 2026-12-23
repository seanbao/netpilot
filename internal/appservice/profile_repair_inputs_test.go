package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

func repairBackupCommand(t *testing.T, svc *Service, body []byte, profileID *string, now time.Time, nonce int) CoreMutationExecuteRequest {
	t.Helper()
	lease := stageLifecycleBody(t, svc, body, now, fmt.Sprintf("repair-restore-%d", nonce))
	command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ProfileID: profileID, ContentDescriptor: &lease.Descriptor}
	if profileID != nil {
		lifecycle := lifecycleForTest(t, svc, *profileID)
		command.ExpectedConfigurationRevision = lifecycle.ConfigurationRevision
		command.ExpectedRepairStateRevision = lifecycle.RepairStateRevision
	}
	before, version := cloneStateFile(svc.stateStore().state), svc.stateStore().version
	preview, err := svc.PreviewProfileUpdate(context.Background(), command, &lease, now)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, svc.stateStore().state) || version != svc.stateStore().version {
		t.Fatal("restore preview changed actual state")
	}
	backup, err := decodePortableProfileBackup(body)
	if err != nil || (len(backup.RepairInputs) != 0 && !reflect.DeepEqual(preview.Warnings, []string{"restored_repairs_require_verification"})) {
		t.Fatal("restore preview did not require a fresh verification", preview.Warnings, err)
	}
	request := mutationRequestForTest(t, now, nonce, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	return request
}

func TestProfileRepairBackupPortableDataAndSQLiteRestore(t *testing.T) {
	currentProfileRepairBackupModes(t)
}

func TestProfileRepairInputsDeleteReplayRestoreABAAndYAMLUpdate(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, _, _ := persistentProjectionFixture(t, store)
	defer f.svc.Close()
	backup := currentBackupForTest(t, f.svc, f.request.ProfileID)
	f.now++
	out := executeMutationForTest(t, f.svc, repairBackupCommand(t, f.svc, backup, nil, time.UnixMilli(f.now), 22010), time.UnixMilli(f.now))
	if out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	id := mutationResultProfileIDForTest(t, out)
	read, err := f.svc.readRuntimePersistentRepairs(context.Background(), id, func() time.Time { return time.UnixMilli(f.now) })
	if err != nil || len(read.RestoredInputs) != 1 {
		t.Fatal(read, err)
	}
	retained := store.state.Profiles[id].RepairInputs.Items[0]
	// Returned data is not writable state, and deletion is not a configuration
	// edit that could invalidate unrelated existing native permissions.
	read.RestoredInputs[0].Scope.Domains[0] = "edited.example"
	if store.state.Profiles[id].RepairInputs.Items[0].Scope.Domains[0] == "edited.example" {
		t.Fatal("read aliases durable input")
	}
	p := DeleteProfileRepairInputRequest{ProfileID: id, InputSHA256: retained.IdentitySHA256, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedInputsRevision: read.RestoredInputsRevision}
	command := mutationRequestForTest(t, time.UnixMilli(f.now), 22011, CoreMutationDeleteProfileRepairInput, p)
	beforeNative := cloneRuntimePersistentRepairs(store.state.RuntimePersistentRepairs)
	out = executeMutationForTest(t, f.svc, command, time.UnixMilli(f.now))
	if out.State != MutationStateCommitted || len(store.state.Profiles[id].RepairInputs.Items) != 0 || !reflect.DeepEqual(beforeNative, store.state.RuntimePersistentRepairs) || lifecycleForTest(t, f.svc, id).ConfigurationRevision != p.ExpectedConfigurationRevision {
		t.Fatal("input deletion changed execution or configuration", out)
	}
	f.now++
	restore := repairBackupCommand(t, f.svc, backup, &id, time.UnixMilli(f.now), 22012)
	if out = executeMutationForTest(t, f.svc, restore, time.UnixMilli(f.now)); out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	before, version := cloneStateFile(store.state), store.version
	replayed := executeMutationForTest(t, f.svc, command, time.UnixMilli(f.now))
	if !replayed.Replayed || version != store.version || !reflect.DeepEqual(before, store.state) {
		t.Fatal("old deletion replay removed new restoration")
	}
	stale := executeMutationForTest(t, f.svc, mutationRequestForTest(t, time.UnixMilli(f.now), 22013, CoreMutationDeleteProfileRepairInput, p), time.UnixMilli(f.now))
	if stale.State != MutationStateRejectedTerminal || len(store.state.Profiles[id].RepairInputs.Items) != 1 {
		t.Fatal("same-content ABA accepted an old delete", stale)
	}
	hash := store.state.Profiles[id].ContentRef.ContentSHA256
	content := store.state.Profiles[id].Content + "\n# subscription replacement\n"
	if _, err = f.svc.SaveProfile(context.Background(), model.ImportProfileRequest{ProfileID: &id, ExpectedProfileContentSHA256: &hash, SourceName: "updated.yaml", Content: content}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(store.state.Profiles[id].RepairInputs, before.Profiles[id].RepairInputs) {
		t.Fatal("YAML update lost restored editing data")
	}
	body := currentBackupForTest(t, f.svc, id)
	b, err := decodePortableProfileBackup(body)
	if err != nil || len(b.RepairInputs) != 1 || !reflect.DeepEqual(b.RepairInputs[0], retained) {
		t.Fatal("re-export lost pending configuration", err)
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(reopened)
	defer svc.Close()
	if len(reopened.state.Profiles[id].RepairInputs.Items) != 1 {
		t.Fatal("restored inputs not durable")
	}
	queried, err := svc.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: command.LogicalID}, time.UnixMilli(f.now+1))
	if err != nil || queried.State != MutationStateCommitted {
		t.Fatal("deletion receipt did not survive restart", queried, err)
	}
}

func TestProfileRepairInputRestoreFailureIsAtomicAndSchema18Migration(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, _, _ := persistentProjectionFixture(t, store)
	defer f.svc.Close()
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var prior, after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&prior); err != nil {
		t.Fatal(err)
	}
	version, journal := store.version, cloneStateFile(store.state).MutationJournal
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema=18 WHERE singleton=1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	var schema int
	if err := db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton=1").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if schema != coreStateSQLiteStorageSchema || !bytes.Equal(prior, preEnhancementMigrationProjection(t, db, after)) || loaded.version != version || !reflect.DeepEqual(loaded.state.MutationJournal, journal) {
		t.Fatal("schema migration rewrote old state or receipts")
	}
	if err := store.loadInstalledCoreState(store.coreState); err != nil {
		t.Fatal(err)
	}
	prior = append([]byte(nil), after...)
	body := currentBackupForTest(t, f.svc, f.request.ProfileID)
	f.now++
	command := repairBackupCommand(t, f.svc, body, &f.request.ProfileID, time.UnixMilli(f.now), 22020)
	before := cloneStateFile(store.state)
	if _, err := db.Exec(`CREATE TRIGGER fail_repair_restore BEFORE UPDATE ON core_business_state WHEN instr(NEW.payload, '"repair_inputs"') > 0 BEGIN SELECT RAISE(ABORT, 'controlled repair restore failure'); END`); err != nil {
		t.Fatal(err)
	}
	out, err := f.svc.executeCoreMutationWithClock(context.Background(), command, func() time.Time { return time.UnixMilli(f.now) })
	if err == nil && out.State == MutationStateCommitted {
		t.Fatal("controlled disk failure committed restore")
	}
	loaded, err = store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	// A direct SQLite Load has not hydrated profile/YAML/history blobs. Check
	// its exact persisted projection, plus actual in-memory business state.
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(prior, after) || !coreBusinessStateEqual(before, store.state) || !reflect.DeepEqual(before.RuntimePersistentRepairs, loaded.state.RuntimePersistentRepairs) {
		t.Fatal("failed restore changed YAML, inputs or native permissions")
	}
}

func TestProfileRepairBackupRejectsMalformedAndOverCapacityInputs(t *testing.T) {
	f, _, _ := persistentProjectionFixture(t)
	defer f.svc.Close()
	body := currentBackupForTest(t, f.svc, f.request.ProfileID)
	for _, name := range []string{"version_1_with_inputs", "duplicate", "fake_verification", "digest", "scope", "target", "future_input", "capacity"} {
		t.Run(name, func(t *testing.T) {
			var value map[string]any
			if err := json.Unmarshal(body, &value); err != nil {
				t.Fatal(err)
			}
			items := value["repair_inputs"].([]any)
			input := items[0].(map[string]any)
			switch name {
			case "version_1_with_inputs":
				value["version"] = 1
			case "duplicate":
				value["repair_inputs"] = append(items, items[0])
			case "fake_verification":
				input["comparison_identity"] = "sha256:" + strings.Repeat("a", 64)
			case "digest":
				input["identity_sha256"] = "sha256:" + strings.Repeat("a", 64)
			case "scope":
				input["scope"].(map[string]any)["domains"] = []string{}
			case "target":
				input["target"].(map[string]any)["address"] = "127.0.0.1"
			case "future_input":
				input["schema_version"] = 2
			case "capacity":
				value["repair_inputs"] = make([]any, maxProfileRepairInputs+1)
			}
			encoded, _ := json.Marshal(value)
			if _, err := decodePortableProfileBackup(encoded); err == nil {
				t.Fatal("malformed repair backup accepted")
			}
		})
	}
	for name, malformed := range map[string][]byte{
		"duplicate field":   bytes.Replace(body, []byte(`"version":3`), []byte(`"version":1,"version":3`), 1),
		"nested duplicate":  bytes.Replace(body, []byte(`"previous_state":"enabled"`), []byte(`"previous_state":"disabled","previous_state":"enabled"`), 1),
		"trailing document": append(append([]byte{}, body...), []byte(` {}`)...),
		"depth":             []byte(strings.Repeat("[", 66) + "0" + strings.Repeat("]", 66)),
	} {
		t.Run(name, func(t *testing.T) {
			if bytes.Equal(body, malformed) {
				t.Fatal("negative fixture not modified")
			}
			if _, err := decodePortableProfileBackup(malformed); err == nil {
				t.Fatal("ambiguous JSON accepted")
			}
		})
	}
}

func TestProfileRepairRestorePreviewFencesAndDeleteFailure(t *testing.T) {
	for _, change := range []string{"toggle_aba", "input_aba", "missing_fence", "delete_failure", "wrong_profile", "wrong_input", "budget"} {
		t.Run(change, func(t *testing.T) {
			if change == "toggle_aba" {
				currentProfileRepairRestoreToggleABA(t)
				return
			}
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f, _, _ := persistentProjectionFixture(t, store)
			defer f.svc.Close()
			body := currentBackupForTest(t, f.svc, f.request.ProfileID)
			f.now++
			prepared := repairBackupCommand(t, f.svc, body, &f.request.ProfileID, time.UnixMilli(f.now), 22030)
			if change == "missing_fence" {
				var payload model.ApplyProfileUpdateRequest
				if err := json.Unmarshal(prepared.Payload, &payload); err != nil {
					t.Fatal(err)
				}
				payload.Command.ExpectedRepairStateRevision = ""
				lease := prepared.ProfileContentLease
				prepared = mutationRequestForTest(t, time.UnixMilli(f.now), 22033, CoreMutationApplyProfileUpdate, payload)
				prepared.ProfileContentLease = lease
			} else {
				if out := executeMutationForTest(t, f.svc, prepared, time.UnixMilli(f.now)); out.State != MutationStateCommitted {
					t.Fatal(out)
				}
				f.now++
				prepared = repairBackupCommand(t, f.svc, body, &f.request.ProfileID, time.UnixMilli(f.now), 22034)
				read := f.readPersistent(t)
				deletion := DeleteProfileRepairInputRequest{ProfileID: read.ProfileID, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedInputsRevision: read.RestoredInputsRevision, InputSHA256: read.RestoredInputs[0].IdentitySHA256}
				switch change {
				case "delete_failure":
					if _, err := store.coreState.history.db.Exec(`CREATE TRIGGER fail_input_delete BEFORE UPDATE ON core_business_state WHEN instr(NEW.payload, '"items":[]') > 0 BEGIN SELECT RAISE(ABORT, 'controlled input deletion failure'); END`); err != nil {
						t.Fatal(err)
					}
				case "wrong_profile":
					deletion.ProfileID = "profile_missing"
				case "wrong_input":
					deletion.InputSHA256 = "sha256:" + strings.Repeat("f", 64)
				case "budget":
					b, err := decodePortableProfileBackup(body)
					if err != nil {
						t.Fatal(err)
					}
					seed := b.RepairInputs[0]
					b.RepairInputs = nil
					for i := 0; i < maxProfileRepairInputs; i++ {
						v, err := rulerepair.NewPersistentRepairInput(seed.Target, seed.Scope, fmt.Sprintf("review-path-%d", i), seed.PreviousState)
						if err != nil {
							t.Fatal(err)
						}
						b.RepairInputs = append(b.RepairInputs, v)
					}
					large, err := encodePortableProfileBackup(b)
					if err != nil {
						t.Fatal(err)
					}
					lease := stageLifecycleBody(t, f.svc, large, time.UnixMilli(f.now), "capacity-restore")
					command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}
					before := cloneStateFile(store.state)
					if _, err := f.svc.PreviewProfileUpdate(context.Background(), command, &lease, time.UnixMilli(f.now)); err == nil || !reflect.DeepEqual(before, store.state) {
						t.Fatal("capacity overflow silently truncated or mutated state")
					}
					return
				}
				before := cloneStateFile(store.state)
				var payloadBefore, payloadAfter []byte
				if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&payloadBefore); err != nil {
					t.Fatal(err)
				}
				out, err := f.svc.executeCoreMutationWithClock(context.Background(), mutationRequestForTest(t, time.UnixMilli(f.now), 22035, CoreMutationDeleteProfileRepairInput, deletion), func() time.Time { return time.UnixMilli(f.now) })
				if change != "input_aba" {
					if err == nil && out.State == MutationStateCommitted {
						t.Fatal("invalid deletion accepted")
					}
					if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&payloadAfter); err != nil {
						t.Fatal(err)
					}
					if !coreBusinessStateEqual(before, store.state) || !bytes.Equal(payloadBefore, payloadAfter) {
						t.Fatal("failed deletion changed data")
					}
					return
				}
				if err != nil || out.State != MutationStateCommitted {
					t.Fatal(out, err)
				}
				f.now++
				restore := repairBackupCommand(t, f.svc, body, &f.request.ProfileID, time.UnixMilli(f.now), 22036)
				if out := executeMutationForTest(t, f.svc, restore, time.UnixMilli(f.now)); out.State != MutationStateCommitted {
					t.Fatal(out)
				}
			}
			before := cloneStateFile(store.state)
			out := executeMutationForTest(t, f.svc, prepared, time.UnixMilli(f.now))
			if out.State != MutationStateRejectedTerminal || !coreBusinessStateEqual(before, store.state) {
				t.Fatal("stale restore overwrote newer repair state", out)
			}
		})
	}
}

func TestProfileRepairInputBudgetRejectsNewRepairBeforeStorageCommit(t *testing.T) {
	currentProfileRepairInputBudget(t)
}
