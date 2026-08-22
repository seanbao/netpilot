package appservice

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Real public Core constructors and SQLite transactions with a trusted source
// port. No fixture metadata authenticates a Native actor, socket or device.
type currentProfileRepairInputsFixture struct {
	svc      *Service
	req      RuntimePersistentRepairPreviewRequest
	port     *persistentScopedTestPort
	now      int64
	original RuntimePersistentRepairStoredRecord
	lease    *RuntimePersistentRepairScopedExecutionLease
	cohort   *RuntimePersistentRepairScopedExecutionCollection
}

func currentProfileRepairInputsActive(t *testing.T, store *stateStore) *currentProfileRepairInputsFixture {
	t.Helper()
	svc, req, port := persistentScopedFixtureWithStore(t, store)
	f := &currentProfileRepairInputsFixture{svc: svc, req: req, port: port}
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil || preview.Scoped == nil {
		t.Fatal("current public scoped preview missing", preview, err)
	}
	yes := true
	if out := persistentScopedApply(t, svc, preview, &yes, false, false, 22000); out.State != MutationStateCommitted {
		t.Fatal("independent current durable apply did not commit", out)
	}
	f.now = time.Now().UnixMilli()
	read := f.read(t)
	if len(read.Records) != 1 || read.Records[0].Scoped == nil {
		t.Fatal("current independently saved repair missing", read)
	}
	f.original = persistentScopedClone(read.Records[0])
	f.lease, f.cohort = f.prepare(t, read)
	return f
}

func (f *currentProfileRepairInputsFixture) read(t *testing.T) RuntimePersistentRepairReadResult {
	t.Helper()
	read, err := f.svc.readRuntimePersistentRepairs(t.Context(), f.req.Context.ProfileID, func() time.Time { return time.UnixMilli(f.now) })
	if err != nil {
		t.Fatal(err)
	}
	return read
}
func (f *currentProfileRepairInputsFixture) prepare(t *testing.T, read RuntimePersistentRepairReadResult) (*RuntimePersistentRepairScopedExecutionLease, *RuntimePersistentRepairScopedExecutionCollection) {
	t.Helper()
	r := read.Records[0]
	lease, err := f.svc.PrepareRuntimePersistentRepairScopedExecution(t.Context(), RuntimePersistentRepairScopedExecutionRequest{
		ProfileID: read.ProfileID, RecordID: r.RecordID(), ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.RecordSHA256(),
		ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision,
		ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: f.req.Context.Scoped.CatalogIdentitySHA256}, f.port)
	if err != nil || lease == nil || !lease.Current() {
		t.Fatal("current actual opaque lease missing", err)
	}
	cohort, err := f.svc.PrepareRuntimePersistentRepairScopedCollection(t.Context(), RuntimePersistentRepairScopedExecutionCollectionRequest{
		ProfileID: read.ProfileID, ExpectedCollectionRevision: read.CollectionRevision, ExpectedConfigurationRevision: read.ConfigurationRevision,
		ExpectedStateVersion: read.SourceStateVersion, CatalogIdentitySHA256: f.req.Context.Scoped.CatalogIdentitySHA256,
		PreparedLeases: []*RuntimePersistentRepairScopedExecutionLease{lease}})
	if err != nil || cohort == nil || !cohort.Current() || len(cohort.private.leases) != 1 {
		t.Fatal("complete current opaque cohort missing", err)
	}
	return lease, cohort
}
func (f *currentProfileRepairInputsFixture) toggle(t *testing.T, enabled bool, nonce int) {
	t.Helper()
	read := f.read(t)
	r := read.Records[0]
	command := mutationRequestForTest(t, time.UnixMilli(f.now), nonce, CoreMutationSetRuntimePersistentRepairEnabled,
		setRuntimePersistentRepairEnabledPayload{ProfileID: read.ProfileID, RecordID: r.RecordID(), ExpectedRecordRevision: r.Revision,
			ExpectedRecordSHA256: r.RecordSHA256(), ExpectedCollectionRevision: read.CollectionRevision,
			ExpectedConfigurationRevision: read.ConfigurationRevision, Enabled: &enabled})
	if out := executeMutationForTest(t, f.svc, command, time.UnixMilli(f.now)); out.State != MutationStateCommitted {
		t.Fatal("current toggle did not commit", out)
	}
}

func currentProfileRepairBackupModes(t *testing.T) {
	for _, mode := range []string{"new_profile", "same_configuration", "revoked_before_restore", "disabled", "version_1"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			f := currentProfileRepairInputsActive(t, store)
			defer f.svc.Close()
			original := f.original
			initialEpoch := f.cohort.private.binding.Epoch
			originalYAML := store.state.Profiles[f.req.Context.ProfileID].Content
			f.now += 2
			if mode == "disabled" {
				f.toggle(t, false, 22041)
			}
			body := currentBackupForTest(t, f.svc, f.req.Context.ProfileID)
			backup, err := decodePortableProfileBackup(body)
			if err != nil || backup.Version != 4 || len(backup.ScopedRepairInputs) != 1 || len(backup.RepairInputs) != 0 {
				t.Fatal("current portable input missing or downcast", backup, err)
			}
			input := backup.ScopedRepairInputs[0]
			if input.Target != original.Scoped.Reviewed.Evidence.Target || !reflect.DeepEqual(input.Recipe, original.Scoped.Reviewed.Recipe) || !reflect.DeepEqual(input.Scope, original.Scoped.Reviewed.Scope) {
				t.Fatal("portable target/recipe/scope changed")
			}
			if mode == "disabled" && input.PreviousState != RuntimePersistentRepairDisabled {
				t.Fatal("disabled state lost")
			}
			for _, field := range []string{original.RecordID(), "comparison_identity", "comparison_reference", "failure_identity", "source_binding_sha256", "native_binding", "execution_status", "recent_uses", "review_until_unix_ms", "manual_authorization_reference", "explicit_persistent_review_confirm"} {
				if bytes.Contains(body, []byte(field)) {
					t.Fatal("portable backup leaked authority/evidence", field)
				}
			}
			if raw, _ := json.Marshal(input); func() bool { _, err := rulerepair.DecodePersistentRepairRecord(raw); return err == nil }() {
				t.Fatal("portable editing data accepted as execution record")
			}
			if mode == "revoked_before_restore" {
				read := f.read(t)
				r := read.Records[0]
				command := mutationRequestForTest(t, time.UnixMilli(f.now), 22001, CoreMutationRevokeRuntimePersistentRepair,
					revokeRuntimePersistentRepairPayload{ProfileID: read.ProfileID, RecordID: r.RecordID(), ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.RecordSHA256(), ExpectedCollectionRevision: read.CollectionRevision})
				if out := executeMutationForTest(t, f.svc, command, time.UnixMilli(f.now)); out.State != MutationStateCommitted {
					t.Fatal(out)
				}
				without, err := decodePortableProfileBackup(currentBackupForTest(t, f.svc, read.ProfileID))
				if err != nil || len(without.ScopedRepairInputs) != 0 {
					t.Fatal("revoked repair re-exported", err)
				}
			}
			if mode == "version_1" {
				backup.Version, backup.ScopedRepairInputs = 1, nil
				// A genuine v1 backup predates both typed recipes and explicit
				// enhancement editing inputs. Do not relabel newer fields as v1.
				backup.EnhancementInputs = nil
				body, err = encodePortableProfileBackup(backup)
				if err != nil {
					t.Fatal(err)
				}
			}
			id := f.req.Context.ProfileID
			owner := &id
			if mode == "new_profile" {
				owner = nil
			}
			f.now++
			request := repairBackupCommand(t, f.svc, body, owner, time.UnixMilli(f.now), 22002)
			out := executeMutationForTest(t, f.svc, request, time.UnixMilli(f.now))
			if out.State != MutationStateCommitted {
				t.Fatal(out)
			}
			restoredID := mutationResultProfileIDForTest(t, out)
			if mode == "new_profile" && restoredID == id {
				t.Fatal("new restore reused profile")
			}
			read, err := f.svc.readRuntimePersistentRepairs(t.Context(), restoredID, func() time.Time { return time.UnixMilli(f.now) })
			if err != nil || len(read.RestoredScopedInputs) != len(backup.ScopedRepairInputs) || len(read.RestoredInputs) != 0 || !validConfigurationRevision(read.RestoredInputsRevision) || store.state.Profiles[restoredID].Content != originalYAML {
				t.Fatal("restore lost exact input, revision or YAML", read, err)
			}
			if mode == "new_profile" {
				if len(read.Records) != 0 || store.state.RuntimePersistentRepairs.Records[0].State != RuntimePersistentRepairEnabled || !reflect.DeepEqual(store.state.RuntimePersistentRepairs.Records[0].Scoped, original.Scoped) || !f.lease.Current() || !f.cohort.Current() {
					t.Fatal("cross-profile restore changed existing consent/data/current opaque cohort")
				}
			} else {
				want := RuntimePersistentRepairNeedsReview
				if mode == "revoked_before_restore" {
					want = RuntimePersistentRepairRevoked
				}
				if len(read.Records) != 1 || read.Records[0].State != want || !reflect.DeepEqual(read.Records[0].Scoped, original.Scoped) || read.Records[0].RecordSHA256() != original.RecordSHA256() || f.lease.Current() || f.cohort.Current() {
					t.Fatal("restore revived permission or rewrote immutable original record", read.Records)
				}
				if want == RuntimePersistentRepairNeedsReview && (read.Records[0].ChangedAtUnixMS != f.now || read.Epoch <= initialEpoch) {
					t.Fatal("restore lost real retirement time/epoch")
				}
			}
			if mode != "version_1" {
				reexport, err := decodePortableProfileBackup(currentBackupForTest(t, f.svc, restoredID))
				if err != nil || len(reexport.ScopedRepairInputs) != 1 || !reflect.DeepEqual(reexport.ScopedRepairInputs[0], input) {
					t.Fatal("restore/re-export duplicated or changed inert editing data", err)
				}
			}
			request.ProfileContentLease = nil
			before, version := cloneStateFile(store.state), store.version
			replay := executeMutationForTest(t, f.svc, request, time.UnixMilli(f.now+2))
			if !replay.Replayed || !bytes.Equal(out.Result, replay.Result) || version != store.version || !reflect.DeepEqual(before, store.state) {
				t.Fatal("restore replay replaced inputs or permission")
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
			if !reflect.DeepEqual(before.Profiles[restoredID].RepairInputs, reopened.state.Profiles[restoredID].RepairInputs) || !reflect.DeepEqual(before.RuntimePersistentRepairs, reopened.state.RuntimePersistentRepairs) || reopened.state.Profiles[restoredID].Content != originalYAML || f.lease.Current() || f.cohort.Current() {
				t.Fatal("SQLite reopen lost user state/history or revived private execution")
			}
			queried, err := svc.queryCoreMutationAt(t.Context(), CoreMutationQueryRequest{LogicalID: request.LogicalID}, time.UnixMilli(f.now+3))
			if err != nil || queried.State != MutationStateCommitted || !bytes.Equal(out.Result, queried.Result) {
				t.Fatal("restore receipt not durable", queried, err)
			}
		})
	}
}

func currentProfileRepairRestoreToggleABA(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := currentProfileRepairInputsActive(t, store)
	defer f.svc.Close()
	body := currentBackupForTest(t, f.svc, f.req.Context.ProfileID)
	f.now++
	id := f.req.Context.ProfileID
	prepared := repairBackupCommand(t, f.svc, body, &id, time.UnixMilli(f.now), 22030)
	for i, enabled := range []bool{false, true} {
		f.now++
		f.toggle(t, enabled, 22031+i)
		if f.lease.Current() || f.cohort.Current() {
			t.Fatal("old opaque permission survived toggle ABA")
		}
	}
	read := f.read(t)
	if read.Records[0].State != RuntimePersistentRepairEnabled || !reflect.DeepEqual(read.Records[0].Scoped, f.original.Scoped) {
		t.Fatal("true current disable/enable lost saved record")
	}
	_, fresh := f.prepare(t, read)
	if !fresh.Current() {
		t.Fatal("current explicit re-enable lacked fresh opaque cohort")
	}
	before, version := cloneStateFile(store.state), store.version
	var prior, after []byte
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&prior); err != nil {
		t.Fatal(err)
	}
	out := executeMutationForTest(t, f.svc, prepared, time.UnixMilli(f.now))
	if out.State != MutationStateRejectedTerminal || !coreBusinessStateEqual(before, store.state) || !fresh.Current() {
		t.Fatal("pre-ABA restore overwrote newer current repair", out)
	}
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(prior, after) || store.version.Generation <= version.Generation {
		t.Fatal("rejected ABA changed business bytes or lost actual rejection receipt")
	}
}

func currentProfileRepairInputBudget(t *testing.T) {
	svc, req, port := persistentScopedFixture(t)
	defer svc.Close()
	preview, err := svc.PreviewRuntimePersistentRepair(t.Context(), req, port)
	if err != nil || preview.Scoped == nil {
		t.Fatal("fresh current preview missing", err)
	}
	store := svc.stateStore()
	values := &storedProfileRepairInputs{Revision: 1}
	seed := rulerepair.ScopedPersistentRepairInput{SchemaVersion: 1, Target: preview.Scoped.Evidence.Target, Scope: persistentScopedClone(preview.Scoped.Scope), Recipe: persistentScopedClone(preview.Scoped.Recipe), PreviousState: "enabled"}
	for i := 0; i < maxProfileRepairInputs; i++ {
		target := seed.Target
		target.Identity.Port = uint16(1000 + i)
		scope, err := rulerepair.ExactPersistentRepairScope(target)
		if err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			// Historical named-path input is inert configuration, not an actor.
			v, err := rulerepair.NewPersistentRepairInput(target, scope, fmt.Sprintf("saved-path-%d", i), "enabled")
			if err != nil {
				t.Fatal(err)
			}
			values.Items = append(values.Items, v)
		} else {
			v := persistentScopedClone(seed)
			v.Target, v.Scope = target, scope
			v.IdentitySHA256 = rulerepair.ScopedPersistentRepairInputIdentity(v)
			if err := rulerepair.ValidateScopedPersistentRepairInput(v); err != nil {
				t.Fatal(err)
			}
			values.ScopedItems = append(values.ScopedItems, v)
		}
	}
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		profile := store.state.Profiles[req.Context.ProfileID]
		profile.RepairInputs = values
		store.state.Profiles[req.Context.ProfileID] = profile
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal("full mixed inert editing budget could not persist", err)
	}
	if lenProfileRepairInputs(store.state.Profiles[req.Context.ProfileID].RepairInputs) != maxProfileRepairInputs || len(values.Items) != 128 || len(values.ScopedItems) != 128 {
		t.Fatal("fixture did not exercise shared combined full budget")
	}
	before := cloneStateFile(store.state)
	yes := true
	now := time.Now()
	command := mutationRequestForTest(t, now, 22040, CoreMutationApplyRuntimePersistentRepair, applyRuntimePersistentRepairPayload{
		ProfileID: preview.ProfileID, PreviewID: preview.PreviewID, PreviewSHA256: preview.PreviewSHA256,
		ExpectedCollectionRevision: preview.CollectionRevision, AcknowledgePersistent: &yes})
	out, err := svc.executeCoreMutationWithClock(t.Context(), command, func() time.Time { return now })
	if err != nil || out.State != MutationStateRejectedTerminal || !strings.Contains(out.Error, "capacity") || !coreBusinessStateEqual(before, store.state) {
		t.Fatal("current public scoped Apply did not reject capacity atomically at transaction owner", out, err)
	}
}
