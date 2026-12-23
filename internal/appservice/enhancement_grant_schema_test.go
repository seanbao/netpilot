package appservice

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Older migration fixtures must model the pre-enhancement business shape, not
// merely relabel a schema28 payload as an old schema. This removes only absent
// old-version metadata; populated grant records are never discarded by a test.
func preEnhancementMigrationProjection(t *testing.T, db *sql.DB, payload []byte) []byte {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	return preEnhancementInlineProjection(t, tx, payload)
}

func preEnhancementInlineProjection(t *testing.T, tx *sql.Tx, payload []byte) []byte {
	t.Helper()
	var disk sqliteBusinessProjection
	if err := json.Unmarshal(payload, &disk); err != nil {
		t.Fatal(err)
	}
	var projection coreBusinessStateFileV13
	var err error
	if disk.Index != nil {
		// Reconstitute exactly the inline bytes named by the current or
		// recovery header. Some tests run this preparation twice.
		projection, err = decodeSQLiteBusiness(tx, payload)
	} else {
		projection, err = decodeCoreBusinessStateV13(payload)
	}
	if err != nil {
		t.Fatal(err)
	}
	if projection.EnhancementGrants != nil && len(projection.EnhancementGrants.Slots) != 0 {
		t.Fatal("old-schema fixture would discard desired records")
	}
	projection.EnhancementGrants = nil
	encoded, err := encodeCoreBusinessStateV13(projection)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func preparePreEnhancementMigrationFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var payload []byte
	if err := tx.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("UPDATE core_business_state SET payload=? WHERE singleton=1", preEnhancementInlineProjection(t, tx, payload)); err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow("SELECT business_payload FROM core_state_recovery WHERE singleton=1").Scan(&payload)
	if err == nil {
		if _, err := tx.Exec("UPDATE core_state_recovery SET business_payload=? WHERE singleton=1", preEnhancementInlineProjection(t, tx, payload)); err != nil {
			t.Fatal(err)
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if _, err := tx.Exec("DELETE FROM core_target_evidence"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// A typed schema27 SQLite fixture, not an old APK/retained-device receipt. All
// current business fields, recovery checkpoint and journal rows are real SQLite
// rows; only the new field/schema are removed to exercise the upgrade boundary.
func enhancementSchema27Fixture(t *testing.T) (string, stateFile, coreStateDatabaseMetadata, []byte, []byte) {
	t.Helper()
	s, id, dir := enhancementFixtureService(t, true)
	store := s.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() { stored := store.state.Profiles[id]; stored.UpdatedAt++; store.state.Profiles[id] = stored })
	if err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	before := cloneStateFile(store.state)
	meta, err := readCoreStateMetadata(store.runtimeHistory.(*sqliteRuntimeHistoryStore).db)
	if err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	recovery, err := readCoreStateRecoveryMetadata(store.runtimeHistory.(*sqliteRuntimeHistoryStore).db)
	if err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	store.mu.Unlock()
	currentProjection := coreBusinessStateV13FromState(before)
	currentProjection.EnhancementGrants = nil
	current, err := encodeCoreBusinessStateV13(currentProjection)
	if err != nil {
		t.Fatal(err)
	}
	recoveryProjection, err := decodeCoreBusinessStateV13(recovery.businessPayload)
	if err != nil {
		t.Fatal(err)
	}
	recoveryProjection.EnhancementGrants = nil
	previous, err := encodeCoreBusinessStateV13(recoveryProjection)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE core_business_state SET payload=? WHERE singleton=1", current); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("UPDATE core_state_recovery SET business_payload=? WHERE singleton=1", previous); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("UPDATE core_state_meta SET state_schema=27 WHERE singleton=1"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	tombstone := coreStateTombstone{SchemaVersion: 27, Storage: coreStateTombstoneStorage, DatabaseID: meta.reference.DatabaseID}
	b, _ := json.Marshal(tombstone)
	if err := atomicWriteFile(filepath.Join(dir, stateFileName), append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, before, meta, current, previous
}

func readEnhancementSchemaRows(t *testing.T, dir string) (int, []byte, []byte) {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var schema int
	var current, previous []byte
	if err := db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton=1").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&current); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT business_payload FROM core_state_recovery WHERE singleton=1").Scan(&previous); err != nil {
		t.Fatal(err)
	}
	return schema, current, previous
}

func TestEnhancementGrantSchema27CurrentRecoveryMigrationIsAtomicAndIdempotent(t *testing.T) {
	dir, before, meta, oldCurrent, oldRecovery := enhancementSchema27Fixture(t)
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.version != meta.version || loaded.state.RuntimeHistoryRef != meta.reference || loaded.state.MutationJournalGeneration != before.MutationJournalGeneration || !reflect.DeepEqual(loaded.state.MutationJournal, before.MutationJournal) {
		t.Fatal("migration changed database/version/receipt boundary")
	}
	projection := coreBusinessStateV13FromState(loaded.state)
	grants := projection.EnhancementGrants
	projection.EnhancementGrants = nil
	body, err := encodeCoreBusinessStateV13(projection)
	if err != nil || !bytes.Equal(body, oldCurrent) {
		t.Fatal("migration rewrote previous business data")
	}
	if grants == nil || grants.Epoch != 1 || len(grants.Slots) != 0 || len(grants.Migration) != len(before.Profiles) {
		t.Fatal("migration manufactured grant records or omitted pending review")
	}
	for _, m := range grants.Migration {
		if m.State != "pending_review" {
			t.Fatal("legacy policy adopted as grant")
		}
	}
	if err := newServiceWithStore(loaded).Close(); err != nil {
		t.Fatal(err)
	}
	schema, current, previous := readEnhancementSchemaRows(t, dir)
	if schema != coreStateSQLiteStorageSchema {
		t.Fatal("schema not upgraded")
	}
	p, err := decodeCoreBusinessState(previous)
	if err != nil {
		t.Fatal(err)
	}
	p.EnhancementGrants = nil
	body, err = encodeCoreBusinessStateV13(p)
	if err != nil || !bytes.Equal(body, oldRecovery) {
		t.Fatal("recovery migration rewrote previous business data")
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := newServiceWithStore(reopened).Close(); err != nil {
		t.Fatal(err)
	}
	schema2, current2, previous2 := readEnhancementSchemaRows(t, dir)
	if schema2 != schema || !bytes.Equal(current, current2) || !bytes.Equal(previous, previous2) {
		t.Fatal("second open changed migration bytes or epochs")
	}
	witness, err := inspectCoreStateTombstone(dir)
	if err != nil || witness.SchemaVersion != coreStateSQLiteStorageSchema {
		t.Fatal("one-way witness not upgraded")
	}
}

func TestEnhancementGrantEverySupportedSQLitePredecessorAddsOnlyPendingMetadata(t *testing.T) {
	for schema := 12; schema <= 27; schema++ {
		t.Run(fmt.Sprint(schema), func(t *testing.T) {
			// Structural old-format rows, not an old APK/device retention claim.
			dir, before, meta, current, recovery := enhancementSchema27Fixture(t)
			db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
			if err != nil {
				t.Fatal(err)
			}
			if schema == 12 {
				toV12 := func(payload []byte) []byte {
					projection, err := decodeCoreBusinessStateV13(payload)
					if err != nil {
						t.Fatal(err)
					}
					state := stateFromCoreBusinessStateV13(projection, meta)
					body, err := json.Marshal(coreBusinessStateFromState(state))
					if err != nil {
						t.Fatal(err)
					}
					return body
				}
				if _, err := db.Exec("UPDATE core_business_state SET payload=? WHERE singleton=1", toV12(current)); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec("UPDATE core_state_recovery SET business_payload=? WHERE singleton=1", toV12(recovery)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.Exec("UPDATE core_state_meta SET state_schema=? WHERE singleton=1", schema); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			loaded, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer newServiceWithStore(loaded).Close()
			oldProfiles, err := json.Marshal(before.Profiles)
			if err != nil {
				t.Fatal(err)
			}
			newProfiles, err := json.Marshal(loaded.state.Profiles)
			if err != nil || loaded.version != meta.version || !bytes.Equal(oldProfiles, newProfiles) {
				t.Fatal("migration changed lineage or persisted profile fields", err)
			}
			// Hydrated history bodies may be absent in the original write-side
			// seed. Persisted backup references above and raw YAML must be exact.
			for id, profile := range before.Profiles {
				if profile.Content != loaded.state.Profiles[id].Content {
					t.Fatal("migration changed hydrated YAML")
				}
			}
			for _, payload := range func() [][]byte {
				_, now, checkpoint := readEnhancementSchemaRows(t, dir)
				return [][]byte{now, checkpoint}
			}() {
				projection, err := decodeCoreBusinessStateV13(payload)
				if err != nil || projection.EnhancementGrants == nil || projection.EnhancementGrants.Epoch != 1 || len(projection.EnhancementGrants.Slots) != 0 {
					t.Fatal("migration invented records or omitted metadata", err)
				}
				for id := range projection.Profiles {
					if projection.EnhancementGrants.Migration[id].State != "pending_review" {
						t.Fatal("legacy intent treated as a current review")
					}
				}
			}
		})
	}
}

func TestEnhancementGrantSchemaMigrationFailureRollsBackBothRowsAndMetadata(t *testing.T) {
	for _, scenario := range []string{"metadata_failure", "malformed_recovery", "semantic_recovery", "late_runtime_identity_failure"} {
		t.Run(scenario, func(t *testing.T) {
			dir, _, _, current, previous := enhancementSchema27Fixture(t)
			db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
			if err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "metadata_failure":
				_, err = db.Exec(fmt.Sprintf("CREATE TRIGGER fail_enhancement_upgrade BEFORE UPDATE OF state_schema ON core_state_meta WHEN NEW.state_schema=%d BEGIN SELECT RAISE(ABORT,'forced upgrade rollback'); END", coreStateSQLiteStorageSchema))
			case "malformed_recovery":
				previous = []byte(`{"corrupt":true}`)
				_, err = db.Exec("UPDATE core_state_recovery SET business_payload=? WHERE singleton=1", previous)
			case "semantic_recovery":
				business, decodeErr := decodeCoreBusinessStateV13(previous)
				if decodeErr != nil {
					t.Fatal(decodeErr)
				}
				for id, stored := range business.Profiles {
					stored.ContentRef.ContentSHA256 = "sha256:malformed-content-reference"
					business.Profiles[id] = stored
					break
				}
				previous, err = json.Marshal(business)
				if err == nil {
					_, err = db.Exec("UPDATE core_state_recovery SET business_payload=? WHERE singleton=1", previous)
				}
			case "late_runtime_identity_failure":
				_, err = db.Exec("UPDATE runtime_history_meta SET database_id='foreign-database' WHERE singleton=1")
			}
			if err != nil {
				db.Close()
				t.Fatal(err)
			}
			db.Close()
			if opened, err := newFileStore(dir); err == nil {
				newServiceWithStore(opened).Close()
				t.Fatal("failed upgrade opened")
			}
			schema, c, p := readEnhancementSchemaRows(t, dir)
			if schema != 27 || !bytes.Equal(c, current) || !bytes.Equal(p, previous) {
				t.Fatal("failed upgrade partially installed schema/current/recovery")
			}
		})
	}
}

func TestEnhancementGrantSchema28MissingNullFutureAndDuplicateMetadataFailClosed(t *testing.T) {
	for _, scenario := range []string{"missing", "null", "future", "duplicate", "pre27_smuggling"} {
		t.Run(scenario, func(t *testing.T) {
			dir, _, _, oldCurrent, _ := enhancementSchema27Fixture(t)
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := newServiceWithStore(store).Close(); err != nil {
				t.Fatal(err)
			}
			_, current, _ := readEnhancementSchemaRows(t, dir)
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(current, &fields)
			schema := 28
			switch scenario {
			case "missing":
				delete(fields, "enhancement_grants")
			case "null":
				fields["enhancement_grants"] = json.RawMessage("null")
			case "future":
				fields["enhancement_grants"] = json.RawMessage(`{"schema_version":2,"epoch":1,"clock_unix_ms":0,"migration":{},"slots":[]}`)
			case "duplicate":
			case "pre27_smuggling":
				schema = 27
				_ = json.Unmarshal(oldCurrent, &fields)
				fields["enhancement_grants"] = json.RawMessage("null")
			}
			corrupt, _ := json.Marshal(fields)
			if scenario == "duplicate" {
				corrupt = append(append([]byte(nil), current[:len(current)-1]...), []byte(`,"enhancement_grants":null}`)...)
			}
			db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("UPDATE core_business_state SET payload=? WHERE singleton=1", corrupt); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("UPDATE core_state_meta SET state_schema=? WHERE singleton=1", schema); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("DELETE FROM core_state_recovery"); err != nil {
				t.Fatal(err)
			}
			db.Close()
			if opened, err := newFileStore(dir); err == nil {
				newServiceWithStore(opened).Close()
				t.Fatal("bad collection silently materialized or activated")
			}
		})
	}
}

func TestEnhancementTargetCacheSchema28MigrationPreservesExactGrantAndUserBytes(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, q, _, now := enhancementExecutionFixture(t, store)
	_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 863050)
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		stored := store.state.Profiles[q.ProfileID]
		stored.UpdatedAt++
		store.state.Profiles[q.ProfileID] = stored
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	wantGrants := cloneEnhancementGrants(store.state.EnhancementGrants)
	wantVersion := store.versionLocked()
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	_, current, recovery := readEnhancementSchemaRows(t, dir)
	db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema=28 WHERE singleton=1"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	if reopened.versionLocked() != wantVersion || !reflect.DeepEqual(wantGrants, reopened.state.EnhancementGrants) || len(reopened.enhancementGrantCommitted) != 0 || reopened.state.RuntimeScopedTargetCache != nil {
		t.Fatal("schema28 data retention changed original desired records/version or created authority/cache")
	}
	if outcome.EnhancementGrant.RecordID != reopened.state.EnhancementGrants.Slots[0].Record.ID {
		t.Fatal("normal confirmed record identity lost during schema addon")
	}
	if err := fresh.Close(); err != nil {
		t.Fatal(err)
	}
	schema, after, previous := readEnhancementSchemaRows(t, dir)
	if schema != coreStateSQLiteStorageSchema || !bytes.Equal(current, after) || !bytes.Equal(recovery, previous) {
		t.Fatal("schema28 migration rewrote exact current/recovery user projections")
	}
}

func TestEnhancementGrantSQLiteRecoverySuspendsAndPreservesOriginalRecord(t *testing.T) {
	s, id, dir := enhancementFixtureService(t, true)
	r := seedEnhancementStorageFixture(t, s, id)
	store := s.stateStore()
	oldLineage := store.version.Lineage
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() { stored := store.state.Profiles[id]; stored.UpdatedAt++; store.state.Profiles[id] = stored })
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_business_state SET payload=? WHERE singleton=1", []byte(`{"broken":true}`)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	recovered, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(recovered).Close()
	if recovered.version.Lineage == oldLineage || recovered.version.Generation != 1 {
		t.Fatal("recovery did not fork lineage")
	}
	slot := recovered.state.EnhancementGrants.Slots[0]
	if slot.State != "needs_review" || !reflect.DeepEqual(*slot.Record, r) ||
		len(recovered.enhancementGrantResume) != 0 || len(recovered.enhancementGrantCommitted) != 0 {
		t.Fatal("recovery reactivated or rewrote original provenance")
	}
	if _, err := os.Stat(filepath.Join(dir, runtimeHistoryDatabaseName)); err != nil {
		t.Fatal(err)
	}
}
