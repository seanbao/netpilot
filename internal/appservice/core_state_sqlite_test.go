package appservice

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestCoreBusinessStateEqualKeepsStorageSemantics(t *testing.T) {
	var zero stateFile
	for name, other := range map[string]stateFile{
		"routing":      {RoutingPolicy: map[string]model.RoutingPolicyBundle{}},
		"overlays":     {RuleOverlays: map[string][]model.RuleOverlay{}},
		"vpn scopes":   {AppVpnScopes: map[string]model.AppVpnScope{}},
		"decisions":    {DecisionCache: map[string][]model.DecisionCache{}},
		"grants":       {EnhancementGrants: &model.EnhancementGrantCollection{}},
		"target cache": {RuntimeScopedTargetCache: &runtimeEnhancementTargetCacheState{}},
	} {
		if coreBusinessStateEqual(zero, other) || coreBusinessStateEqual(other, zero) {
			t.Fatalf("%s lost the difference between nil and present", name)
		}
	}
	// Profiles compare their persisted entries. An absent and empty catalog
	// both contain zero entries, and hydrated Content is outside the projection.
	if !coreBusinessStateEqual(zero, stateFile{Profiles: map[string]storedProfile{}}) {
		t.Fatal("empty profile catalog changed the business projection")
	}
	source := emptyState()
	source.Profiles["id"] = storedProfile{Profile: &model.Profile{ID: "id"}, Content: "hydrated"}
	source.RoutingPolicyAuthority.AdoptedCoreStateVersion = &model.StateVersion{Generation: 1}
	other := cloneStateFile(source)
	entry := other.Profiles["id"]
	entry.Content = ""
	other.Profiles["id"] = entry
	if !coreBusinessStateEqual(source, source) || !coreBusinessStateEqual(source, other) {
		t.Fatal("identical business projections compared unequal")
	}
	other.Profiles["id"].Profile.SourceName = "changed"
	if coreBusinessStateEqual(source, other) {
		t.Fatal("a detached profile edit was missed")
	}
}

func TestSQLiteRuntimeCommitKeepsPredecessorRoutingMapsReadOnly(t *testing.T) {
	service, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	id := saveTransactionProfileForTest(t, service, transactionProfileContent(t)).ID
	store := service.stateStore()
	before := store.state
	want := cloneStateFile(before)
	policyPath := &before.RuntimePolicy[id].CandidatePaths[0]
	routingPath := &before.RoutingPolicy[id].RuntimePolicy.CandidatePaths[0]
	checkBefore := func() {
		t.Helper()
		if &before.RuntimePolicy[id].CandidatePaths[0] != policyPath ||
			&before.RoutingPolicy[id].RuntimePolicy.CandidatePaths[0] != routingPath ||
			!reflect.DeepEqual(before, want) {
			t.Fatal("SQLite rewrote its predecessor's routing projection")
		}
	}
	for _, editPolicy := range []bool{false, true} {
		after := cloneStateFileForRuntimeMutation(before)
		if editPolicy {
			after.RuntimePolicy = cloneStateMap(before.RuntimePolicy)
			policy := after.RuntimePolicy[id]
			policy.Enabled = !policy.Enabled
			after.RuntimePolicy[id] = policy
		}
		after.MutationJournalGeneration = 0
		target := store.version
		target.Generation++
		err := store.coreState.Commit(store.runtimeHistoryRef, before, after, store.version, target)
		if err == nil || !strings.Contains(err.Error(), "mutation journal generation is invalid") {
			t.Fatalf("expected candidate validation failure, got %v", err)
		}
		checkBefore()
	}
	if _, err := encodeCoreBusinessState(before); err != nil {
		t.Fatal(err)
	}
	checkBefore()
}

func TestSQLiteSpeedPriorMigrationRetainsPopulatedCore(t *testing.T) {
	for _, phase := range []string{"physical-6", "retained-31", "interrupted-7", "rollback-at-metadata", "pre30-current", "pre30-recovery", "future"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			svc, grant, _, now := enhancementExecutionFixture(t, store)
			_, granted := enhancementRuntimeTestConfirm(t, svc, grant, now, 931001)
			profile := saveTunnelArtifactProfile(t, svc, selectorProfileYAML)
			revision := runtimeConfigForMutationTest(t, svc, profile.ID).ConfigurationRevision
			var command CoreMutationExecuteRequest
			var receipt *CoreMutationOutcome
			for i, selection := range []selectorGroupSelect{{GroupName: "Z", MemberName: "REJECT"}, {GroupName: "A", MemberName: "DIRECT"}} {
				control := uint64(i)
				command = mutationRequestForTest(t, now, 931002+i, CoreMutationSetSelectorGroupSelection, setSelectorGroupSelectionPayload{
					ProfileID: profile.ID, ExpectedConfigurationRevision: revision, ExpectedControlRevision: &control, Select: &selection,
				})
				receipt = executeMutationForTest(t, svc, command, now)
				if receipt.State != MutationStateCommitted {
					t.Fatal(receipt)
				}
			}
			before := cloneStateFile(store.state)
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			_, current, recovery := readEnhancementSchemaRows(t, dir)
			if !bytes.Contains(current, []byte(`"selector_overrides"`)) || !bytes.Contains(recovery, []byte(`"selector_overrides"`)) {
				t.Fatal("both retained projections require actual selector overrides")
			}
			witness, err := inspectCoreStateTombstone(dir)
			if err != nil || witness == nil {
				t.Fatal("missing installation witness", err)
			}
			witness.SchemaVersion = 30
			if phase == "retained-31" {
				witness.SchemaVersion = 31
			}
			raw, err := json.Marshal(witness)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, stateFileName), raw, 0600); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			schema := 30
			switch phase {
			case "pre30-current", "pre30-recovery":
				schema = 29
			case "retained-31":
				schema = 31
			case "future":
				schema = coreStateSQLiteStorageSchema + 1
			}
			// interrupted-7 models an already split store written by the older upgrader.
			if phase != "retained-31" && phase != "interrupted-7" {
				if _, err = db.Exec("DROP TABLE core_speed_prior; PRAGMA user_version=6"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = db.Exec("UPDATE core_state_meta SET state_schema=?", schema); err != nil {
				t.Fatal(err)
			}
			if phase == "pre30-recovery" {
				projected, err := decodeCoreBusinessState(current)
				if err != nil {
					t.Fatal(err)
				}
				p := projected.Profiles[profile.ID]
				p.SelectorOverrides = nil
				projected.Profiles[profile.ID] = p
				current, err = encodeCoreBusinessStateV13(projected)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec("UPDATE core_business_state SET payload=?", current); err != nil {
					t.Fatal(err)
				}
			}
			if phase == "rollback-at-metadata" {
				physical, err := newSQLiteRuntimeHistoryStore(dir)
				if err != nil {
					t.Fatal(err)
				}
				if err := physical.Close(); err != nil {
					t.Fatal(err)
				}
				assertPredecessor := func() {
					t.Helper()
					var version, priors int
					if err := db.QueryRow("SELECT user_version,(SELECT count(*) FROM sqlite_master WHERE name='core_speed_prior') FROM pragma_user_version").Scan(&version, &priors); err != nil || version != 6 || priors != 0 {
						t.Fatal("schema-30 binary cannot reopen its predecessor", version, priors, err)
					}
					got, cur, rec := readEnhancementSchemaRows(t, dir)
					if got != 30 || !bytes.Equal(cur, current) || !bytes.Equal(rec, recovery) {
						t.Fatal("interruption changed schema-30 projections")
					}
				}
				assertPredecessor()
				// Abort the logical version write after the DDL and both projection writes.
				if _, err := db.Exec("CREATE TRIGGER interrupt_upgrade BEFORE UPDATE OF state_schema ON core_state_meta BEGIN SELECT RAISE(ABORT,'interrupted upgrade'); END"); err != nil {
					t.Fatal(err)
				}
				if _, err := newFileStore(dir); err == nil || !strings.Contains(err.Error(), "interrupted upgrade") {
					t.Fatalf("missing injected interruption: %v", err)
				}
				assertPredecessor()
				if _, err := db.Exec("DROP TRIGGER interrupt_upgrade"); err != nil {
					t.Fatal(err)
				}
			}
			loaded, err := newFileStore(dir)
			if schema != 30 && schema != 31 {
				want := "pre30 projection cannot declare selector overrides"
				if phase == "future" {
					want = "future storage schema"
					var physical, installed int
					if e := db.QueryRow("SELECT user_version,(SELECT count(*) FROM sqlite_master WHERE name='core_speed_prior') FROM pragma_user_version").Scan(&physical, &installed); e != nil || physical != 6 || installed != 0 {
						t.Fatal("changed a future logical owner's physical database", physical, installed, e)
					}
				}
				gotSchema, gotCurrent, gotRecovery := readEnhancementSchemaRows(t, dir)
				if err == nil || !strings.Contains(err.Error(), want) || gotSchema != schema || !bytes.Equal(current, gotCurrent) || !bytes.Equal(recovery, gotRecovery) {
					t.Fatal("rejected logical migration changed authority", gotSchema, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			reopened := newServiceWithStore(loaded)
			defer reopened.Close()
			gotSchema, gotCurrent, gotRecovery := readEnhancementSchemaRows(t, dir)
			var physical, history int
			if err := db.QueryRow("SELECT user_version,storage_schema FROM pragma_user_version,runtime_history_meta").Scan(&physical, &history); err != nil {
				t.Fatal(err)
			}
			if gotSchema != coreStateSQLiteStorageSchema || physical != runtimeHistoryDatabaseSchemaVersion || history != 1 || !bytes.Equal(current, gotCurrent) || !bytes.Equal(recovery, gotRecovery) ||
				loaded.version != receipt.StateVersion || !reflect.DeepEqual(loaded.state.MutationJournal, before.MutationJournal) ||
				!reflect.DeepEqual(loaded.state.EnhancementGrants, before.EnhancementGrants) || granted.EnhancementGrant == nil ||
				len(loaded.enhancementGrantCommitted) != 0 || loaded.state.Profiles[profile.ID].Content != selectorProfileYAML {
				t.Fatal("migration changed the journal, current/recovery business state, blob or desired grants")
			}
			after, err := inspectCoreStateTombstone(dir)
			if err != nil || after.DatabaseID != witness.DatabaseID || after.SchemaVersion != coreStateSQLiteStorageSchema {
				t.Fatal("installation witness", after, err)
			}
			previous, err := loaded.coreState.LoadRecovery()
			if err != nil || previous.state.Profiles[profile.ID].SelectorOverrides.Revision != 1 || loaded.state.Profiles[profile.ID].SelectorOverrides.Revision != 2 {
				t.Fatal("selector overrides did not survive in both generations", err)
			}
			want := *receipt
			want.Replayed = true
			if got := executeMutationForTest(t, reopened, command, now); !reflect.DeepEqual(got, &want) {
				t.Fatal("replayed selector receipt changed")
			}
		})
	}
}

func TestSQLiteCoreRecoveryReconstructsCheckpointMutationJournal(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	requestA := mutationRequestForTest(
		t,
		mutationTestNow,
		91_001,
		CoreMutationDeleteProfile,
		model.ProfileIDRequest{ProfileID: "missing-recovery-a"},
	)
	requestC := mutationRequestForTest(
		t,
		mutationTestNow.Add(time.Second),
		91_002,
		CoreMutationDeleteProfile,
		model.ProfileIDRequest{ProfileID: "missing-recovery-c"},
	)
	for _, request := range []CoreMutationExecuteRequest{requestA, requestC} {
		outcome := executeMutationForTest(t, service, request, mutationTestNow.Add(2*time.Second))
		if outcome.State != MutationStateRejectedTerminal {
			t.Fatalf("seed mutation %q = %#v", request.LogicalID, outcome)
		}
	}
	store.mu.Lock()
	wantA := cloneStoredMutationRecord(store.state.MutationJournal[requestA.LogicalID])
	wantC := cloneStoredMutationRecord(store.state.MutationJournal[requestC.LogicalID])
	checkpointVersion := store.version
	store.mu.Unlock()

	// A business write captures both terminal receipts as the exact recovery
	// predecessor. All following changes are journal-only and must not move it.
	saveStateForTest(t, store, "recovery-checkpoint")

	rewriteJournalForRecoveryTest(t, store, func(state *stateFile) {
		record := state.MutationJournal[requestA.LogicalID]
		record.Error = "changed after checkpoint"
		state.MutationJournal[requestA.LogicalID] = record
	})
	rewriteJournalForRecoveryTest(t, store, func(state *stateFile) {
		delete(state.MutationJournal, requestA.LogicalID)
	})
	rewriteJournalForRecoveryTest(t, store, func(state *stateFile) {
		record := state.MutationJournal[requestC.LogicalID]
		record.Error = "also changed after checkpoint"
		state.MutationJournal[requestC.LogicalID] = record
	})
	requestB := mutationRequestForTest(
		t,
		mutationTestNow.Add(3*time.Second),
		91_003,
		CoreMutationDeleteProfile,
		model.ProfileIDRequest{ProfileID: "missing-recovery-b"},
	)
	if outcome := executeMutationForTest(
		t,
		service,
		requestB,
		mutationTestNow.Add(4*time.Second),
	); outcome.State != MutationStateRejectedTerminal {
		t.Fatalf("post-checkpoint mutation = %#v", outcome)
	}

	recovery, err := store.coreState.LoadRecovery()
	if err != nil {
		t.Fatalf("load recovery checkpoint: %v", err)
	}
	if recovery.checkpoint.version != checkpointVersion ||
		recovery.state.LastProfileID != "" {
		t.Fatalf(
			"recovery checkpoint = version %#v state %q, want %#v",
			recovery.checkpoint.version,
			recovery.state.LastProfileID,
			checkpointVersion,
		)
	}
	if got := recovery.state.MutationJournal[requestA.LogicalID]; !reflect.DeepEqual(got, wantA) {
		t.Fatalf("deleted receipt at checkpoint = %#v, want %#v", got, wantA)
	}
	if got := recovery.state.MutationJournal[requestC.LogicalID]; !reflect.DeepEqual(got, wantC) {
		t.Fatalf("updated receipt at checkpoint = %#v, want %#v", got, wantC)
	}
	if _, exists := recovery.state.MutationJournal[requestB.LogicalID]; exists {
		t.Fatal("post-checkpoint receipt leaked into recovery journal")
	}
	if _, err := service.QueryCoreMutation(
		context.Background(),
		CoreMutationQueryRequest{LogicalID: requestB.LogicalID},
	); err != nil {
		t.Fatalf("current post-checkpoint receipt disappeared: %v", err)
	}
}

func rewriteJournalForRecoveryTest(
	t *testing.T,
	store *stateStore,
	rewrite func(*stateFile),
) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	candidate := cloneStateFile(store.state)
	rewrite(&candidate)
	// This recovery fixture removes terminal rows through the same expiry-floor
	// boundary as production GC; it must not fabricate a deletion without it.
	for id, record := range store.state.MutationJournal {
		if _, retained := candidate.MutationJournal[id]; !retained && record.CreatedUnixMS > candidate.MutationDedupeFloorUnixMS {
			candidate.MutationDedupeFloorUnixMS = record.CreatedUnixMS
		}
	}
	if err := saveMutationJournalCandidateLocked(store, candidate); err != nil {
		t.Fatalf("rewrite mutation journal: %v", err)
	}
}

func TestSQLiteCoreCommitRejectsJournalGenerationDrift(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatalf("load Core state: %v", err)
	}
	after := cloneStateFile(loaded.state)
	after.MutationDedupeFloorUnixMS = 1
	target := loaded.version
	target.Generation++
	err = store.coreState.Commit(
		loaded.state.RuntimeHistoryRef,
		loaded.state,
		after,
		loaded.version,
		target,
	)
	if err == nil || !strings.Contains(err.Error(), "generation does not match") {
		t.Fatalf("journal generation drift error = %v", err)
	}
	current, err := store.coreState.Load()
	if err != nil || current.version != loaded.version || current.state.MutationDedupeFloorUnixMS != 0 {
		t.Fatalf("rejected journal drift changed Core state: %#v error %v", current, err)
	}
}

func TestSQLiteCoreCommitRejectsBusinessPredecessorDrift(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatalf("load Core state: %v", err)
	}
	external := cloneStateFile(loaded.state)
	external.LastProfileID = "external-writer"
	externalPayload, err := encodeCoreBusinessState(external)
	if err != nil {
		t.Fatalf("encode external Core projection: %v", err)
	}
	if _, err := store.coreState.history.db.Exec(
		"UPDATE core_business_state SET payload = ? WHERE singleton = 1",
		externalPayload,
	); err != nil {
		t.Fatalf("install external Core projection: %v", err)
	}
	after := cloneStateFile(loaded.state)
	after.LastProfileID = "intended-writer"
	target := loaded.version
	target.Generation++
	err = store.coreState.Commit(
		loaded.state.RuntimeHistoryRef,
		loaded.state,
		after,
		loaded.version,
		target,
	)
	if err == nil || !strings.Contains(err.Error(), "business predecessor differs") {
		t.Fatalf("business predecessor drift error = %v", err)
	}
	metadata, err := readCoreStateMetadata(store.coreState.history.db)
	if err != nil || metadata.version != loaded.version {
		t.Fatalf("rejected business drift advanced metadata: %#v error %v", metadata, err)
	}
}

func TestSQLiteCoreCommitRejectsChangedReceiptPredecessor(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	request := mutationRequestForTest(
		t,
		mutationTestNow,
		91_101,
		CoreMutationDeleteProfile,
		model.ProfileIDRequest{ProfileID: "missing-predecessor"},
	)
	if outcome := executeMutationForTest(t, service, request, mutationTestNow); outcome.State != MutationStateRejectedTerminal {
		t.Fatalf("seed rejected receipt = %#v", outcome)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatalf("load Core state: %v", err)
	}
	if _, err := store.coreState.history.db.Exec(
		"UPDATE core_mutation_journal SET error_message = ? WHERE logical_id = ?",
		"external receipt change",
		request.LogicalID,
	); err != nil {
		t.Fatalf("install external receipt change: %v", err)
	}
	after := cloneStateFile(loaded.state)
	record := after.MutationJournal[request.LogicalID]
	record.Error = "intended receipt change"
	after.MutationJournal[request.LogicalID] = record
	after.MutationJournalGeneration++
	target := loaded.version
	target.Generation++
	err = store.coreState.Commit(
		loaded.state.RuntimeHistoryRef,
		loaded.state,
		after,
		loaded.version,
		target,
	)
	if err == nil || !strings.Contains(err.Error(), "predecessor differs") {
		t.Fatalf("receipt predecessor drift error = %v", err)
	}
	metadata, err := readCoreStateMetadata(store.coreState.history.db)
	if err != nil || metadata.version != loaded.version {
		t.Fatalf("rejected receipt drift advanced metadata: %#v error %v", metadata, err)
	}
}

func TestSQLiteCoreLoadRejectsReceiptPayloadDigestMismatch(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	request := mutationRequestForTest(
		t,
		mutationTestNow,
		91_201,
		CoreMutationDeleteProfile,
		model.ProfileIDRequest{ProfileID: "missing-digest"},
	)
	if outcome := executeMutationForTest(t, service, request, mutationTestNow); outcome.State != MutationStateRejectedTerminal {
		t.Fatalf("seed rejected receipt = %#v", outcome)
	}
	if _, err := store.coreState.history.db.Exec(
		"UPDATE core_mutation_journal SET payload = ? WHERE logical_id = ?",
		[]byte(`{"profile_id":"changed-digest"}`),
		request.LogicalID,
	); err != nil {
		t.Fatalf("corrupt receipt payload: %v", err)
	}
	if _, err := store.coreState.Load(); err == nil || !strings.Contains(err.Error(), "fingerprint mismatch") {
		t.Fatalf("receipt payload corruption error = %v", err)
	}
}

func TestSQLiteCoreReopenNormalizesInterruptedRunningReceipt(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	request := mutationRequestForTest(
		t,
		mutationTestNow,
		91_301,
		CoreMutationDeleteProfile,
		model.ProfileIDRequest{ProfileID: "missing-running"},
	)
	if outcome := executeMutationForTest(t, service, request, mutationTestNow); outcome.State != MutationStateRejectedTerminal {
		t.Fatalf("seed rejected receipt = %#v", outcome)
	}
	beforeVersion := store.version
	beforeJournalGeneration := store.state.MutationJournalGeneration
	if _, err := store.coreState.history.db.Exec(`
UPDATE core_mutation_journal
SET state = ?, terminal_lineage = '', terminal_generation = 0,
    completed_unix_ms = 0, error_code = '', error_message = '',
    result = X'', result_sha256 = ''
WHERE logical_id = ?`, MutationStateRunning, request.LogicalID); err != nil {
		t.Fatalf("install interrupted running receipt: %v", err)
	}
	if err := service.Close(); err != nil {
		t.Fatalf("close seeded store: %v", err)
	}

	reopened, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reopen Core state: %v", err)
	}
	t.Cleanup(func() { _ = newServiceWithStore(reopened).Close() })
	record := reopened.state.MutationJournal[request.LogicalID]
	if record.State != MutationStateReserved ||
		reopened.version.Generation != beforeVersion.Generation+1 ||
		reopened.state.MutationJournalGeneration != beforeJournalGeneration+1 {
		t.Fatalf(
			"normalized Core receipt = state %q version %#v journal generation %d",
			record.State,
			reopened.version,
			reopened.state.MutationJournalGeneration,
		)
	}
	persisted, err := reopened.coreState.Load()
	if err != nil {
		t.Fatalf("load normalized Core state: %v", err)
	}
	if persisted.rewriteBaseline != nil ||
		persisted.state.MutationJournal[request.LogicalID].State != MutationStateReserved ||
		persisted.version != reopened.version {
		t.Fatalf("persisted normalized Core state = %#v", persisted)
	}
}

func TestCoreStateValidationRejectsInvalidStorageBoundaries(t *testing.T) {
	reference := mustRuntimeHistoryReferenceForTest(t)
	version := model.StateVersion{Lineage: statePersistenceTestLineage, Generation: 2}
	state := emptyState()
	// A schema28 candidate explicitly owns empty, non-executable metadata;
	// missing metadata itself is covered by the fail-closed load tests.
	materializeEnhancementGrantState(&state)
	state.RuntimeHistoryRef = reference
	for _, mode := range []coreProfileContentValidation{
		coreProfileContentPersisted,
		coreProfileContentHydrated,
		coreProfileContentReferencesOnly,
	} {
		candidate := cloneStateFile(state)
		if err := validateCoreStateCandidate(&candidate, version, mode, false); err != nil {
			t.Fatalf("valid Core candidate mode %d: %v", mode, err)
		}
	}
	normalized := cloneStateFile(state)
	if err := validateCoreStateCandidate(&normalized, version, coreProfileContentReferencesOnly, true); err != nil {
		t.Fatalf("valid normalized Core candidate: %v", err)
	}

	for _, tc := range []struct {
		name   string
		mutate func(*stateFile, *model.StateVersion)
		mode   coreProfileContentValidation
		want   string
	}{
		{
			name: "version",
			mutate: func(_ *stateFile, version *model.StateVersion) {
				*version = model.StateVersion{}
			},
			mode: coreProfileContentPersisted,
			want: "state version",
		},
		{
			name: "reference",
			mutate: func(state *stateFile, _ *model.StateVersion) {
				state.RuntimeHistoryRef = runtimeHistoryReference{}
			},
			mode: coreProfileContentPersisted,
			want: "runtime history",
		},
		{
			name: "journal generation",
			mutate: func(state *stateFile, _ *model.StateVersion) {
				state.MutationJournalGeneration = 0
			},
			mode: coreProfileContentPersisted,
			want: "journal generation",
		},
		{
			name: "dedupe floor",
			mutate: func(state *stateFile, _ *model.StateVersion) {
				state.MutationDedupeFloorUnixMS = -1
			},
			mode: coreProfileContentPersisted,
			want: "dedupe floor",
		},
		{
			name:   "content mode",
			mutate: func(_ *stateFile, _ *model.StateVersion) {},
			mode:   coreProfileContentValidation(255),
			want:   "unsupported profile content",
		},
	} {
		t.Run("candidate "+tc.name, func(t *testing.T) {
			candidate := cloneStateFile(state)
			candidateVersion := version
			tc.mutate(&candidate, &candidateVersion)
			if err := validateCoreStateCandidate(&candidate, candidateVersion, tc.mode, false); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("candidate error = %v, want %q", err, tc.want)
			}
		})
	}

	if err := validateSQLiteVersion("fixture", model.StateVersion{}); err == nil || !strings.Contains(err.Error(), "fixture version") {
		t.Fatalf("zero SQLite version error = %v", err)
	}
	tooLarge := version
	tooLarge.Generation = maxSQLiteIntegerGeneration + 1
	if err := validateSQLiteVersion("fixture", tooLarge); err == nil || !strings.Contains(err.Error(), "integer range") {
		t.Fatalf("oversized SQLite version error = %v", err)
	}

	validMetadata := coreStateDatabaseMetadata{
		stateSchema:               coreStateSQLiteStorageSchema,
		reference:                 reference,
		version:                   version,
		mutationJournalGeneration: 1,
	}
	for _, tc := range []struct {
		name   string
		mutate func(*coreStateDatabaseMetadata)
		want   string
	}{
		{"schema", func(value *coreStateDatabaseMetadata) { value.stateSchema++ }, "unsupported storage schema"},
		{"reference", func(value *coreStateDatabaseMetadata) { value.reference = runtimeHistoryReference{} }, "runtime history"},
		{"version", func(value *coreStateDatabaseMetadata) { value.version = model.StateVersion{} }, "metadata version"},
		{"journal", func(value *coreStateDatabaseMetadata) { value.mutationJournalGeneration = 0 }, "journal boundary"},
		{"dedupe", func(value *coreStateDatabaseMetadata) { value.mutationDedupeFloorUnixMS = -1 }, "journal boundary"},
	} {
		t.Run("metadata "+tc.name, func(t *testing.T) {
			candidate := validMetadata
			tc.mutate(&candidate)
			if err := validateCoreStateMetadata(candidate); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("metadata error = %v, want %q", err, tc.want)
			}
		})
	}

	validRecovery := coreStateRecoveryMetadata{
		version:                   model.StateVersion{Lineage: version.Lineage, Generation: 1},
		mutationJournalGeneration: 1,
		businessPayload:           []byte(`{}`),
	}
	if err := validateCoreStateRecoveryMetadata(validRecovery, validMetadata); err != nil {
		t.Fatalf("valid recovery metadata: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*coreStateRecoveryMetadata)
		want   string
	}{
		{"version", func(value *coreStateRecoveryMetadata) { value.version = model.StateVersion{} }, "recovery version"},
		{"journal", func(value *coreStateRecoveryMetadata) { value.mutationJournalGeneration = 0 }, "journal boundary"},
		{"dedupe", func(value *coreStateRecoveryMetadata) { value.mutationDedupeFloorUnixMS = -1 }, "journal boundary"},
		{"lineage", func(value *coreStateRecoveryMetadata) { value.version.Lineage = "s1:11111111111111111111111111111111" }, "earlier generation"},
		{"generation", func(value *coreStateRecoveryMetadata) { value.version.Generation = version.Generation }, "earlier generation"},
		{"payload", func(value *coreStateRecoveryMetadata) { value.businessPayload = nil }, "business projection size"},
	} {
		t.Run("recovery "+tc.name, func(t *testing.T) {
			candidate := validRecovery
			tc.mutate(&candidate)
			if err := validateCoreStateRecoveryMetadata(candidate, validMetadata); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("recovery error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCoreStateStorageHelperContracts(t *testing.T) {
	cause := errors.New("commit cause")
	transactionErr := &coreStateTransactionError{operation: "fixture", err: cause}
	if !strings.Contains(transactionErr.Error(), "fixture transaction may be installed") ||
		!errors.Is(transactionErr, cause) ||
		!coreStateTransactionMayHaveCommitted(transactionErr) {
		t.Fatalf("transaction error contract = %v", transactionErr)
	}
	if got, want := coreStatePayloadSHA256([]byte("payload")), sha256Hex([]byte("payload")); got != want {
		t.Fatalf("Core payload digest = %q, want %q", got, want)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("nil runtime-history store did not panic")
		}
	}()
	_ = newSQLiteCoreStateStore(nil)
}

func TestSQLiteCoreInitializeRejectsNilOrOrphanedAndDuplicateState(t *testing.T) {
	history, err := newSQLiteRuntimeHistoryStore(t.TempDir())
	if err != nil {
		t.Fatalf("new runtime-history store: %v", err)
	}
	t.Cleanup(func() { _ = history.Close() })
	core := newSQLiteCoreStateStore(history)
	version := model.StateVersion{Lineage: statePersistenceTestLineage, Generation: 1}
	if err := core.Initialize(nil, version); err == nil || !strings.Contains(err.Error(), "state is nil") {
		t.Fatalf("nil initialize error = %v", err)
	}
	state := emptyState()
	state.RuntimeHistoryRef = mustRuntimeHistoryReferenceForTest(t)
	if _, err := history.db.Exec(
		"INSERT INTO core_business_state(singleton, payload) VALUES (1, X'7b7d')",
	); err != nil {
		t.Fatalf("seed orphaned Core row: %v", err)
	}
	if err := core.Initialize(&state, version); err == nil || !strings.Contains(err.Error(), "rows without metadata") {
		t.Fatalf("orphaned initialize error = %v", err)
	}
	if _, err := history.db.Exec("DELETE FROM core_business_state"); err != nil {
		t.Fatalf("clear orphaned Core row: %v", err)
	}
	if err := core.Initialize(&state, version); err != nil {
		t.Fatalf("initialize Core state: %v", err)
	}
	if err := core.Initialize(&state, version); err == nil || !strings.Contains(err.Error(), "already initialized") {
		t.Fatalf("duplicate initialize error = %v", err)
	}
}
