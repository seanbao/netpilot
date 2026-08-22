package appservice

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/rulerepair"
)

// These tests prove real Core/SQLite transactions with a trusted Native-source
// fixture. They do not claim socket, Android VPN, or physical device evidence.
func TestProfileScopedRepairBackupRestoreRetiresConsentAndPreservesSQLiteData(t *testing.T) {
	for _, mode := range []string{"same_profile", "new_profile", "disabled", "revoked", "old_backup"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			svc, req, port := persistentScopedFixtureWithStore(t, store)
			t.Cleanup(func() { _ = svc.Close() })
			preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
			if err != nil {
				t.Fatal(err)
			}
			yes := true
			if out := persistentScopedApply(t, svc, preview, &yes, false, false, 99101); out.State != MutationStateCommitted {
				t.Fatal(out)
			}
			read, err := svc.ReadRuntimePersistentRepairs(t.Context(), req.Context.ProfileID)
			if err != nil || len(read.Records) != 1 {
				t.Fatal(err, read)
			}
			original := read.Records[0]
			originalYAML := store.state.Profiles[read.ProfileID].Content
			lease, err := svc.PrepareRuntimePersistentRepairScopedExecution(t.Context(), RuntimePersistentRepairScopedExecutionRequest{ProfileID: read.ProfileID, RecordID: original.RecordID(), ExpectedRecordRevision: original.Revision, ExpectedRecordSHA256: original.RecordSHA256(), ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: req.Context.Scoped.CatalogIdentitySHA256}, port)
			if err != nil || !lease.Current() {
				t.Fatal("original scoped execution not established", err)
			}
			if mode == "disabled" {
				no := false
				command := mutationRequestForTest(t, time.Now(), 99102, CoreMutationSetRuntimePersistentRepairEnabled, setRuntimePersistentRepairEnabledPayload{Enabled: &no, ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision, ExpectedRecordRevision: original.Revision, ExpectedRecordSHA256: original.RecordSHA256(), ProfileID: read.ProfileID, RecordID: original.RecordID()})
				if out := executeMutationForTest(t, svc, command, time.Now()); out.State != MutationStateCommitted {
					t.Fatal(out)
				}
			}
			body := currentBackupForTest(t, svc, read.ProfileID)
			backup, err := decodePortableProfileBackup(body)
			if err != nil || backup.Version != 4 || len(backup.ScopedRepairInputs) != 1 || len(backup.RepairInputs) != 0 {
				t.Fatal("scoped backup omitted or downcast", err, backup)
			}
			input := backup.ScopedRepairInputs[0]
			if !reflect.DeepEqual(input.Recipe, original.Scoped.Reviewed.Recipe) || !reflect.DeepEqual(input.Scope, original.Scoped.Reviewed.Scope) || input.Target != original.Scoped.Reviewed.Evidence.Target {
				t.Fatal("portable input lost exact recipe/scope/target")
			}
			if mode == "disabled" && input.PreviousState != RuntimePersistentRepairDisabled {
				t.Fatal("disabled setting lost")
			}
			for _, forbidden := range []string{original.RecordID(), "comparison_reference", "manual_authorization_reference", "source_binding_sha256", "capture_reference", "scoped_recent_uses", "execution_status", "review_until_unix_ms", "explicit_persistent_review_confirm"} {
				if bytes.Contains(body, []byte(forbidden)) {
					t.Fatalf("portable backup exported authority or evidence: %s", forbidden)
				}
			}
			if mode == "revoked" {
				command := mutationRequestForTest(t, time.Now(), 99103, CoreMutationRevokeRuntimePersistentRepair, revokeRuntimePersistentRepairPayload{ExpectedCollectionRevision: read.CollectionRevision, ExpectedRecordRevision: original.Revision, ExpectedRecordSHA256: original.RecordSHA256(), ProfileID: read.ProfileID, RecordID: original.RecordID()})
				if out := executeMutationForTest(t, svc, command, time.Now()); out.State != MutationStateCommitted {
					t.Fatal(out)
				}
				revokedBackup, err := decodePortableProfileBackup(currentBackupForTest(t, svc, read.ProfileID))
				if err != nil || len(revokedBackup.ScopedRepairInputs) != 0 {
					t.Fatal("revoked consent exported", err)
				}
			}
			if mode == "old_backup" {
				backup.Version, backup.ScopedRepairInputs = 3, nil
				body, err = encodePortableProfileBackup(backup)
				if err != nil {
					t.Fatal(err)
				}
			}
			id := read.ProfileID
			owner := &id
			if mode == "new_profile" {
				owner = nil
			}
			now := time.Now()
			command := repairBackupCommand(t, svc, body, owner, now, 99104)
			out := executeMutationForTest(t, svc, command, now)
			if out.State != MutationStateCommitted {
				t.Fatal(out)
			}
			restoredID := mutationResultProfileIDForTest(t, out)
			after, err := svc.ReadRuntimePersistentRepairs(t.Context(), restoredID)
			if err != nil || len(after.RestoredScopedInputs) != len(backup.ScopedRepairInputs) || len(after.RestoredInputs) != 0 || store.state.Profiles[restoredID].Content != originalYAML {
				t.Fatal("restore lost editing input/YAML", err, after)
			}
			if mode == "new_profile" {
				if len(after.Records) != 0 || store.state.RuntimePersistentRepairs.Records[0].State != RuntimePersistentRepairEnabled {
					t.Fatal("new-profile restore transferred or revoked unrelated authority")
				}
			} else {
				want := RuntimePersistentRepairNeedsReview
				if mode == "revoked" {
					want = RuntimePersistentRepairRevoked
				}
				if len(after.Records) != 1 || after.Records[0].State != want || !reflect.DeepEqual(after.Records[0].Scoped, original.Scoped) || after.Records[0].RecordSHA256() != original.RecordSHA256() || lease.Current() {
					t.Fatal("restore retained permission or rewrote independent record", after)
				}
			}
			if mode != "old_backup" {
				reexport, err := decodePortableProfileBackup(currentBackupForTest(t, svc, restoredID))
				if err != nil || len(reexport.ScopedRepairInputs) != 1 || !reflect.DeepEqual(reexport.ScopedRepairInputs[0], input) {
					t.Fatal("restore/re-export duplicated or changed input", err)
				}
			}
			before := cloneStateFile(store.state)
			version := store.version
			command.ProfileContentLease = nil
			replay := executeMutationForTest(t, svc, command, time.Now())
			if !replay.Replayed || !bytes.Equal(out.Result, replay.Result) || version != store.version || !reflect.DeepEqual(before, store.state) {
				t.Fatal("restore replay changed independent consent or input revision")
			}
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			if !reflect.DeepEqual(before.RuntimePersistentRepairs, reopened.stateStore().state.RuntimePersistentRepairs) || !reflect.DeepEqual(before.Profiles[restoredID].RepairInputs, reopened.stateStore().state.Profiles[restoredID].RepairInputs) {
				t.Fatal("SQLite reopen lost immutable history or inert input")
			}
			query, err := reopened.QueryCoreMutation(t.Context(), CoreMutationQueryRequest{LogicalID: command.LogicalID})
			if err != nil || query.State != MutationStateCommitted || !bytes.Equal(out.Result, query.Result) {
				t.Fatal("restore receipt lost across restart", err)
			}
		})
	}
}

func TestProfileScopedRepairInputsPagingDeleteABAAndCombinedBudget(t *testing.T) {
	svc, req, port := persistentScopedFixture(t)
	defer svc.Close()
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	if out := persistentScopedApply(t, svc, preview, &yes, false, false, 99201); out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	body := currentBackupForTest(t, svc, req.Context.ProfileID)
	now := time.Now()
	command := repairBackupCommand(t, svc, body, nil, now, 99202)
	out := executeMutationForTest(t, svc, command, now)
	if out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	id := mutationResultProfileIDForTest(t, out)
	page, err := svc.ReadProfileRepairInputs(t.Context(), ReadProfileRepairInputsRequest{ProfileID: id, Limit: 8})
	if err != nil || !page.Complete || page.TotalCount != 1 || len(page.Inputs) != 0 || len(page.ScopedInputs) != 1 {
		t.Fatal("scoped page count/order lost", err, page)
	}
	retained := persistentScopedClone(page.ScopedInputs[0])
	page.ScopedInputs[0].Recipe.FirstMember.Name = "tampered"
	if svc.stateStore().state.Profiles[id].RepairInputs.ScopedItems[0].Recipe.FirstMember.Name == "tampered" {
		t.Fatal("public editing input aliases durable recipe")
	}
	deleteCommand := mutationRequestForTest(t, time.Now(), 99203, CoreMutationDeleteProfileRepairInput, DeleteProfileRepairInputRequest{ProfileID: id, InputSHA256: retained.IdentitySHA256, ExpectedInputsRevision: page.InputsRevision, ExpectedConfigurationRevision: page.ConfigurationRevision})
	before := cloneRuntimePersistentRepairs(svc.stateStore().state.RuntimePersistentRepairs)
	if out := executeMutationForTest(t, svc, deleteCommand, time.Now()); out.State != MutationStateCommitted || lenProfileRepairInputs(svc.stateStore().state.Profiles[id].RepairInputs) != 0 || !reflect.DeepEqual(before, svc.stateStore().state.RuntimePersistentRepairs) {
		t.Fatal("deletion changed consent or failed to delete tagged input", out)
	}
	now = time.Now()
	if out := executeMutationForTest(t, svc, repairBackupCommand(t, svc, body, &id, now, 99204), now); out.State != MutationStateCommitted {
		t.Fatal(out)
	}
	version := svc.stateStore().version
	if out := executeMutationForTest(t, svc, deleteCommand, time.Now()); !out.Replayed || version != svc.stateStore().version || lenProfileRepairInputs(svc.stateStore().state.Profiles[id].RepairInputs) != 1 {
		t.Fatal("old delete replay removed restored identical input", out)
	}
	stale := mutationRequestForTest(t, time.Now(), 99205, CoreMutationDeleteProfileRepairInput, DeleteProfileRepairInputRequest{ProfileID: id, InputSHA256: retained.IdentitySHA256, ExpectedInputsRevision: page.InputsRevision, ExpectedConfigurationRevision: page.ConfigurationRevision})
	if out := executeMutationForTest(t, svc, stale, time.Now()); out.State != MutationStateRejectedTerminal {
		t.Fatal("same-content restore ABA accepted stale delete", out)
	}
	backup, err := decodePortableProfileBackup(body)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old_version", "duplicate", "tampered_recipe", "authority_field", "combined_capacity"} {
		t.Run(name, func(t *testing.T) {
			bad := persistentScopedClone(backup)
			switch name {
			case "old_version":
				bad.Version = 3
			case "duplicate":
				bad.ScopedRepairInputs = append(bad.ScopedRepairInputs, bad.ScopedRepairInputs[0])
			case "tampered_recipe":
				bad.ScopedRepairInputs[0].Recipe.FirstMember.Name = "other"
			case "combined_capacity":
				bad.RepairInputs = make([]rulerepair.PersistentRepairInput, maxProfileRepairInputs)
			}
			encoded, err := json.Marshal(bad)
			if err != nil {
				t.Fatal(err)
			}
			if name == "authority_field" {
				encoded = []byte(strings.Replace(string(encoded), `"scoped_repair_inputs":[{`, `"scoped_repair_inputs":[{"permission":true,`, 1))
			}
			if _, err := decodePortableProfileBackup(encoded); err == nil {
				t.Fatal("invalid/authoritative portable input accepted")
			}
		})
	}
	// Mixed pages retain a single common revision and one eight-entry budget.
	state := cloneStateFile(svc.stateStore().state)
	profile := state.Profiles[id]
	legacy := make([]rulerepair.PersistentRepairInput, 7)
	for i := range legacy {
		target := retained.Target
		target.Identity.Port = uint16(450 + i)
		scope, _ := rulerepair.ExactPersistentRepairScope(target)
		legacy[i], err = rulerepair.NewPersistentRepairInput(target, scope, "DIRECT", RuntimePersistentRepairNeedsReview)
		if err != nil {
			t.Fatal(err)
		}
	}
	profile.RepairInputs.Items = legacy
	profile.RepairInputs.ScopedItems = append(profile.RepairInputs.ScopedItems, persistentScopedClone(retained))
	profile.RepairInputs.ScopedItems[1].Target.Identity.Port++
	profile.RepairInputs.ScopedItems[1].IdentitySHA256 = rulerepair.ScopedPersistentRepairInputIdentity(profile.RepairInputs.ScopedItems[1])
	state.Profiles[id] = profile
	svc.stateStore().mu.Lock()
	err = svc.stateStore().mutateAndSaveLocked(func() { svc.stateStore().state = state })
	svc.stateStore().mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.ReadProfileRepairInputs(t.Context(), ReadProfileRepairInputsRequest{ProfileID: id, Limit: 8})
	if err != nil || first.Complete || first.TotalCount != 9 || len(first.Inputs) != 7 || len(first.ScopedInputs) != 1 {
		t.Fatal("mixed first page exceeded shared budget", err, first)
	}
	second, err := svc.ReadProfileRepairInputs(t.Context(), ReadProfileRepairInputsRequest{ProfileID: id, Limit: 8, Offset: 8, ExpectedConfigurationRevision: first.ConfigurationRevision, ExpectedInputsRevision: first.InputsRevision})
	if err != nil || !second.Complete || len(second.Inputs) != 0 || len(second.ScopedInputs) != 1 {
		t.Fatal("mixed continuation lost scoped input", err, second)
	}
}
