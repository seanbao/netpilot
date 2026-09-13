package appservice

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestSQLiteRuntimeHistoryRoundTripUsesPrivateIndexedDatabase(t *testing.T) {
	service, profileID, version, owner, now := runtimeObservationPageFixture(t)
	_ = service
	reference := mustRuntimeHistoryReferenceForTest(t)
	snapshot := runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{
		profileID: {
			Observations: []model.RuntimeObservation{runtimeObservationPageRecord(
				owner,
				model.RuntimeEvidenceProducerConnectionMonitor,
				1,
				"sqlite-observation",
				now.Unix(),
			)},
			MetricSamples: []model.MetricSample{runtimeMetricPageRecord(
				owner,
				model.RuntimeEvidenceProducerAutomaticProbe,
				"ap1:44444444444444444444444444444444",
				1,
				"sqlite-metric",
				now.Unix(),
			)},
			MetricSampleRetentionSaturated: true,
			RuntimeChanges: []model.RuntimeChange{{
				ID:        "sqlite-change",
				ProfileID: profileID,
				Kind:      "test",
				Action:    "append",
				Summary:   "sqlite round trip",
				CreatedAt: now.Unix(),
			}},
			RuntimeChangeRetentionSaturated: true,
			RuntimeChangeSequence:           7,
		},
	}}

	directory := t.TempDir()
	store, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatalf("open runtime history: %v", err)
	}
	if err := store.Initialize(reference, snapshot, version); err != nil {
		t.Fatalf("initialize runtime history: %v", err)
	}
	assertRuntimeHistoryIndexesForTest(t, store)
	info, err := os.Stat(filepath.Join(directory, runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatalf("stat runtime history: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("runtime history mode = %o, want 600", got)
	}
	loaded, loadedVersion, err := store.Load(reference)
	if err != nil {
		t.Fatalf("load runtime history: %v", err)
	}
	if loadedVersion != version || !reflect.DeepEqual(loaded, snapshot) {
		t.Fatalf("loaded runtime history = %#v at %#v, want %#v at %#v", loaded, loadedVersion, snapshot, version)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close runtime history: %v", err)
	}

	reopened, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatalf("reopen runtime history: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	loaded, loadedVersion, err = reopened.Load(reference)
	if err != nil {
		t.Fatalf("reload runtime history: %v", err)
	}
	if loadedVersion != version || !reflect.DeepEqual(loaded, snapshot) {
		t.Fatalf("reloaded runtime history = %#v at %#v, want %#v at %#v", loaded, loadedVersion, snapshot, version)
	}
}

func TestSQLiteRuntimeHistoryCommitIsTransactional(t *testing.T) {
	_, profileID, version, owner, now := runtimeObservationPageFixture(t)
	reference := mustRuntimeHistoryReferenceForTest(t)
	initial := runtimeHistoryProfile{
		Observations: []model.RuntimeObservation{runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerConnectionMonitor,
			1,
			"initial-observation",
			now.Unix(),
		)},
	}
	store, err := newSQLiteRuntimeHistoryStore(t.TempDir())
	if err != nil {
		t.Fatalf("open runtime history: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Initialize(
		reference,
		runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{profileID: initial}},
		version,
	); err != nil {
		t.Fatalf("initialize runtime history: %v", err)
	}

	duplicate := runtimeObservationPageRecord(
		owner,
		model.RuntimeEvidenceProducerConnectionMonitor,
		2,
		"duplicate-observation",
		now.Unix()+1,
	)
	invalid := runtimeHistoryProfile{Observations: []model.RuntimeObservation{duplicate, duplicate}}
	nextVersion := version
	nextVersion.Generation++
	if err := store.Commit(
		reference,
		runtimeHistoryDelta{Profiles: map[string]*runtimeHistoryProfile{profileID: &invalid}},
		nextVersion,
	); err == nil {
		t.Fatal("duplicate identity commit unexpectedly succeeded")
	}
	loaded, loadedVersion, err := store.Load(reference)
	if err != nil {
		t.Fatalf("load after failed commit: %v", err)
	}
	want := runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{profileID: initial}}
	if loadedVersion != version || !reflect.DeepEqual(loaded, want) {
		t.Fatalf("failed commit changed runtime history = %#v at %#v", loaded, loadedVersion)
	}

	replacement := runtimeHistoryProfile{
		Observations: []model.RuntimeObservation{runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerConnectionMonitor,
			3,
			"replacement-observation",
			now.Unix()+2,
		)},
	}
	if err := store.Commit(
		reference,
		runtimeHistoryDelta{Profiles: map[string]*runtimeHistoryProfile{profileID: &replacement}},
		nextVersion,
	); err != nil {
		t.Fatalf("commit replacement: %v", err)
	}
	finalVersion := nextVersion
	finalVersion.Generation++
	if err := store.Commit(
		reference,
		runtimeHistoryDelta{Profiles: map[string]*runtimeHistoryProfile{profileID: nil}},
		finalVersion,
	); err != nil {
		t.Fatalf("commit deletion: %v", err)
	}
	loaded, loadedVersion, err = store.Load(reference)
	if err != nil {
		t.Fatalf("load deletion: %v", err)
	}
	if loadedVersion != finalVersion || len(loaded.Profiles) != 0 {
		t.Fatalf("deleted runtime history = %#v at %#v", loaded, loadedVersion)
	}
}

func TestSQLiteRuntimeHistoryAppendAndEvictionAreIncremental(t *testing.T) {
	_, profileID, version, owner, now := runtimeObservationPageFixture(t)
	reference := mustRuntimeHistoryReferenceForTest(t)
	const retainedRecords = 64
	initial := runtimeHistoryProfile{Observations: make([]model.RuntimeObservation, retainedRecords)}
	for index := range initial.Observations {
		initial.Observations[index] = runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerConnectionMonitor,
			index+1,
			"incremental-observation",
			now.Unix()+int64(index),
		)
	}
	store, err := newSQLiteRuntimeHistoryStore(t.TempDir())
	if err != nil {
		t.Fatalf("open runtime history: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Initialize(
		reference,
		runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{profileID: initial}},
		version,
	); err != nil {
		t.Fatalf("initialize runtime history: %v", err)
	}
	var changesBefore int64
	if err := store.db.QueryRow("SELECT total_changes()").Scan(&changesBefore); err != nil {
		t.Fatalf("read initial SQLite change count: %v", err)
	}

	replacement := runtimeHistoryProfile{
		Observations: append(
			append([]model.RuntimeObservation(nil), initial.Observations[1:]...),
			runtimeObservationPageRecord(
				owner,
				model.RuntimeEvidenceProducerConnectionMonitor,
				retainedRecords+1,
				"incremental-observation",
				now.Unix()+retainedRecords,
			),
		),
	}
	nextVersion := version
	nextVersion.Generation++
	if err := store.Commit(
		reference,
		runtimeHistoryDelta{Profiles: map[string]*runtimeHistoryProfile{profileID: &replacement}},
		nextVersion,
	); err != nil {
		t.Fatalf("commit incremental runtime history: %v", err)
	}
	var changesAfter int64
	if err := store.db.QueryRow("SELECT total_changes()").Scan(&changesAfter); err != nil {
		t.Fatalf("read final SQLite change count: %v", err)
	}
	if changed := changesAfter - changesBefore; changed > 8 {
		t.Fatalf("incremental append+eviction changed %d rows, want at most 8", changed)
	}
	loaded, loadedVersion, err := store.Load(reference)
	if err != nil {
		t.Fatalf("load incremental runtime history: %v", err)
	}
	want := runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{profileID: replacement}}
	if loadedVersion != nextVersion || !reflect.DeepEqual(loaded, want) {
		t.Fatalf("incremental runtime history = %#v at %#v, want %#v at %#v", loaded, loadedVersion, want, nextVersion)
	}
}

func TestSQLiteRuntimeHistoryRestrictsExistingDatabaseBeforeOpen(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, runtimeHistoryDatabaseName)
	if err := os.WriteFile(path, nil, 0o666); err != nil {
		t.Fatalf("write permissive database: %v", err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatalf("chmod permissive database: %v", err)
	}
	store, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatalf("open existing runtime history: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat runtime history: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("existing runtime history mode = %o, want 600", got)
	}
}

func TestSQLiteRuntimeHistoryPendingReconcilesAgainstBusinessVersion(t *testing.T) {
	_, profileID, version, owner, now := runtimeObservationPageFixture(t)
	reference := mustRuntimeHistoryReferenceForTest(t)
	store, err := newSQLiteRuntimeHistoryStore(t.TempDir())
	if err != nil {
		t.Fatalf("open runtime history: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Initialize(reference, runtimeHistorySnapshot{}, version); err != nil {
		t.Fatalf("initialize runtime history: %v", err)
	}
	profile := runtimeHistoryProfile{Observations: []model.RuntimeObservation{runtimeObservationPageRecord(
		owner,
		model.RuntimeEvidenceProducerConnectionMonitor,
		1,
		"pending-observation",
		now.Unix(),
	)}}
	delta := runtimeHistoryDelta{Profiles: map[string]*runtimeHistoryProfile{profileID: &profile}}
	target := version
	target.Generation++
	if err := store.Prepare(reference, delta, target); err != nil {
		t.Fatalf("prepare runtime history: %v", err)
	}
	loaded, loadedVersion, err := store.Load(reference)
	if err != nil {
		t.Fatalf("load before reconciliation: %v", err)
	}
	if loadedVersion != version || len(loaded.Profiles) != 0 {
		t.Fatalf("pending delta became visible early: %#v at %#v", loaded, loadedVersion)
	}
	if err := store.ReconcilePending(reference, version); err != nil {
		t.Fatalf("discard uncommitted pending delta: %v", err)
	}
	if _, err := store.readPendingMetadata(); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("pending metadata after discard error = %v", err)
	}

	if err := store.Prepare(reference, delta, target); err != nil {
		t.Fatalf("prepare committed runtime history: %v", err)
	}
	if err := store.ReconcilePending(reference, target); err != nil {
		t.Fatalf("promote committed pending delta: %v", err)
	}
	loaded, loadedVersion, err = store.Load(reference)
	if err != nil {
		t.Fatalf("load promoted runtime history: %v", err)
	}
	want := runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{profileID: profile}}
	if loadedVersion != target || !reflect.DeepEqual(loaded, want) {
		t.Fatalf("promoted runtime history = %#v at %#v, want %#v at %#v", loaded, loadedVersion, want, target)
	}
}

func TestSQLiteRuntimeHistoryIdentityResetKeepsPublishedDatabaseUntilPromotion(t *testing.T) {
	_, profileID, version, owner, now := runtimeObservationPageFixture(t)
	oldReference := mustRuntimeHistoryReferenceForTest(t)
	oldSnapshot := runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{
		profileID: {Observations: []model.RuntimeObservation{runtimeObservationPageRecord(
			owner,
			model.RuntimeEvidenceProducerConnectionMonitor,
			1,
			"old-identity-observation",
			now.Unix(),
		)}},
	}}
	store, err := newSQLiteRuntimeHistoryStore(t.TempDir())
	if err != nil {
		t.Fatalf("open runtime history: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Initialize(oldReference, oldSnapshot, version); err != nil {
		t.Fatalf("initialize old runtime history identity: %v", err)
	}

	newReference := mustRuntimeHistoryReferenceForTest(t)
	newVersion := mustNewStateVersion()
	if err := store.PrepareReset(newReference, runtimeHistorySnapshot{}, newVersion); err != nil {
		t.Fatalf("prepare runtime history identity reset: %v", err)
	}
	loaded, loadedVersion, err := store.Load(oldReference)
	if err != nil || loadedVersion != version || !reflect.DeepEqual(loaded, oldSnapshot) {
		t.Fatalf("published history changed before reset promotion: %#v at %#v error %v", loaded, loadedVersion, err)
	}
	if _, _, err := store.Load(newReference); !errors.Is(err, errRuntimeHistoryIdentity) {
		t.Fatalf("unpublished identity load error = %v, want identity mismatch", err)
	}
	if err := store.ReconcilePending(oldReference, version); err != nil {
		t.Fatalf("discard unpublished identity reset: %v", err)
	}
	loaded, loadedVersion, err = store.Load(oldReference)
	if err != nil || loadedVersion != version || !reflect.DeepEqual(loaded, oldSnapshot) {
		t.Fatalf("discarded reset changed published history: %#v at %#v error %v", loaded, loadedVersion, err)
	}

	if err := store.PrepareReset(newReference, runtimeHistorySnapshot{}, newVersion); err != nil {
		t.Fatalf("prepare committed identity reset: %v", err)
	}
	if err := store.ReconcilePending(newReference, newVersion); err != nil {
		t.Fatalf("promote committed identity reset: %v", err)
	}
	loaded, loadedVersion, err = store.Load(newReference)
	if err != nil || loadedVersion != newVersion || len(loaded.Profiles) != 0 {
		t.Fatalf("promoted reset history = %#v at %#v error %v", loaded, loadedVersion, err)
	}
	if _, _, err := store.Load(oldReference); !errors.Is(err, errRuntimeHistoryIdentity) {
		t.Fatalf("retired identity load error = %v, want identity mismatch", err)
	}
}

func TestSQLiteRuntimeHistoryMigratesPendingResetSchema(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, runtimeHistoryDatabaseName)
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open schema-one fixture: %v", err)
	}
	if _, err := db.Exec(`
CREATE TABLE runtime_history_pending_meta (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    database_id TEXT NOT NULL,
    storage_schema INTEGER NOT NULL,
    lineage TEXT NOT NULL,
    generation INTEGER NOT NULL CHECK (generation > 0)
);
PRAGMA user_version = 1;`); err != nil {
		_ = db.Close()
		t.Fatalf("create schema-one fixture: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close schema-one fixture: %v", err)
	}

	store, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatalf("migrate schema-one runtime history: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	var schemaVersion int
	if err := store.db.QueryRow("PRAGMA user_version").Scan(&schemaVersion); err != nil {
		t.Fatalf("read migrated schema version: %v", err)
	}
	if schemaVersion != runtimeHistoryDatabaseSchemaVersion {
		t.Fatalf("migrated schema version = %d, want %d", schemaVersion, runtimeHistoryDatabaseSchemaVersion)
	}
	rows, err := store.db.Query("PRAGMA table_info(runtime_history_pending_meta)")
	if err != nil {
		t.Fatalf("inspect migrated pending metadata: %v", err)
	}
	defer rows.Close()
	foundReset := false
	for rows.Next() {
		var ordinal int
		var name string
		var dataType string
		var notNull int
		var defaultValue any
		var primaryKey int
		if err := rows.Scan(&ordinal, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan migrated pending metadata: %v", err)
		}
		foundReset = foundReset || name == "replace_database"
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate migrated pending metadata: %v", err)
	}
	if !foundReset {
		t.Fatal("migrated pending metadata omitted replace_database")
	}
}

func TestSQLiteRuntimeHistoryMigratesSchemaTwoToUnifiedCoreState(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, runtimeHistoryDatabaseName)
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open schema-two fixture: %v", err)
	}
	if _, err := db.Exec("PRAGMA user_version = 2"); err != nil {
		_ = db.Close()
		t.Fatalf("create schema-two fixture: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close schema-two fixture: %v", err)
	}

	store, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatalf("migrate schema-two runtime history: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	assertSQLiteSchemaVersionForTest(t, store.db, runtimeHistoryDatabaseSchemaVersion)
	for _, table := range []string{
		"core_state_meta",
		"core_business_state",
		"core_mutation_journal",
		"core_state_recovery",
		"core_mutation_journal_history",
	} {
		var count int
		if err := store.db.QueryRow(
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?",
			table,
		).Scan(&count); err != nil || count != 1 {
			t.Fatalf("migrated table %q count = %d error %v", table, count, err)
		}
	}
}

func TestSQLiteRuntimeHistoryMigratesSchemaThreeMutationWitness(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, runtimeHistoryDatabaseName)
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open schema-three fixture: %v", err)
	}
	if _, err := db.Exec(`
CREATE TABLE core_mutation_journal (
    logical_id TEXT PRIMARY KEY,
    operation TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    payload_sha256 TEXT NOT NULL,
    payload BLOB NOT NULL,
    state TEXT NOT NULL,
    created_unix_ms INTEGER NOT NULL,
    expires_unix_ms INTEGER NOT NULL,
    dedupe_until_unix_ms INTEGER NOT NULL,
    reservation_lineage TEXT NOT NULL,
    reservation_generation INTEGER NOT NULL CHECK (reservation_generation > 0),
    terminal_lineage TEXT NOT NULL,
    terminal_generation INTEGER NOT NULL CHECK (terminal_generation >= 0),
    completed_unix_ms INTEGER NOT NULL CHECK (completed_unix_ms >= 0),
    error_code TEXT NOT NULL,
    error_message TEXT NOT NULL,
    result BLOB NOT NULL,
    result_sha256 TEXT NOT NULL,
    migrated_profile_source_name TEXT NOT NULL
) WITHOUT ROWID;
INSERT INTO core_mutation_journal(
    logical_id, operation, fingerprint, payload_sha256, payload, state,
    created_unix_ms, expires_unix_ms, dedupe_until_unix_ms,
    reservation_lineage, reservation_generation,
    terminal_lineage, terminal_generation, completed_unix_ms,
    error_code, error_message, result, result_sha256,
    migrated_profile_source_name
) VALUES (
    'fixture', 'delete_profile', 'fingerprint', 'payload-hash', X'', 'reserved',
    1, 2, 3, 's1:0123456789abcdef0123456789abcdef', 1,
    '', 0, 0, '', '', X'', '', ''
);
PRAGMA user_version = 3;`); err != nil {
		_ = db.Close()
		t.Fatalf("create schema-three fixture: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close schema-three fixture: %v", err)
	}

	store, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatalf("migrate schema-three runtime history: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	assertSQLiteSchemaVersionForTest(t, store.db, runtimeHistoryDatabaseSchemaVersion)
	var installedGeneration int64
	if err := store.db.QueryRow(
		"SELECT installed_generation FROM core_mutation_journal WHERE logical_id = 'fixture'",
	).Scan(&installedGeneration); err != nil || installedGeneration != 1 {
		t.Fatalf("migrated installed generation = %d error %v", installedGeneration, err)
	}
}

func assertSQLiteSchemaVersionForTest(t *testing.T, db *sql.DB, want int) {
	t.Helper()
	var got int
	if err := db.QueryRow("PRAGMA user_version").Scan(&got); err != nil {
		t.Fatalf("read SQLite schema version: %v", err)
	}
	if got != want {
		t.Fatalf("SQLite schema version = %d, want %d", got, want)
	}
}

func TestSQLiteRuntimeHistoryRejectsFutureSchemaBeforeCreatingCurrentObjects(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, runtimeHistoryDatabaseName)
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open future-schema fixture: %v", err)
	}
	if _, err := db.Exec(fmt.Sprintf(`
CREATE TABLE future_owner (value TEXT NOT NULL);
PRAGMA user_version = %d;`, runtimeHistoryDatabaseSchemaVersion+1)); err != nil {
		_ = db.Close()
		t.Fatalf("create future-schema fixture: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close future-schema fixture: %v", err)
	}

	if _, err := newSQLiteRuntimeHistoryStore(directory); err == nil ||
		!strings.Contains(err.Error(), fmt.Sprintf("unsupported database schema %d", runtimeHistoryDatabaseSchemaVersion+1)) {
		t.Fatalf("future-schema open error = %v", err)
	}
	inspect, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("reopen future-schema fixture: %v", err)
	}
	defer inspect.Close()
	var currentObjects int
	if err := inspect.QueryRow(`
SELECT COUNT(*)
FROM sqlite_master
WHERE name IN ('runtime_history_meta', 'core_state_meta', 'core_speed_prior')`).Scan(&currentObjects); err != nil {
		t.Fatalf("inspect future-schema objects: %v", err)
	}
	if currentObjects != 0 {
		t.Fatalf("future-schema rejection created %d current objects", currentObjects)
	}
}

func TestSQLiteRuntimeHistorySpeedPriorSchemaValidationIsAtomic(t *testing.T) {
	for _, version := range []int{6, 7} {
		t.Run(fmt.Sprintf("physical-%d", version), func(t *testing.T) {
			dir := t.TempDir()
			store, err := newSQLiteRuntimeHistoryStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec(fmt.Sprintf("DROP INDEX core_speed_prior_target; DROP INDEX core_speed_prior_lru; CREATE INDEX core_speed_prior_lru ON core_speed_prior(observed_ms); PRAGMA user_version=%d", version)); err != nil {
				t.Fatal(err)
			}
			if opened, err := newSQLiteRuntimeHistoryStore(dir); err == nil {
				opened.Close()
				t.Fatal("invalid lookup or eviction index accepted")
			}
			var physical, repaired int
			if err := db.QueryRow("SELECT user_version,(SELECT count(*) FROM sqlite_master WHERE name='core_speed_prior_target') FROM pragma_user_version").Scan(&physical, &repaired); err != nil || physical != version || repaired != 0 {
				t.Fatal("failed validation partially repaired the schema", physical, repaired, err)
			}
		})
	}
}

func TestSQLiteRuntimeHistoryRejectsIncompleteCurrentSchemaWithoutRepair(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, runtimeHistoryDatabaseName)
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open incomplete-current fixture: %v", err)
	}
	if _, err := db.Exec("PRAGMA user_version = 4"); err != nil {
		_ = db.Close()
		t.Fatalf("create incomplete-current fixture: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close incomplete-current fixture: %v", err)
	}

	if _, err := newSQLiteRuntimeHistoryStore(directory); err == nil ||
		!strings.Contains(err.Error(), "required table runtime_history_meta is missing") {
		t.Fatalf("incomplete-current open error = %v", err)
	}
	inspect, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("reopen incomplete-current fixture: %v", err)
	}
	defer inspect.Close()
	var tableCount int
	if err := inspect.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'",
	).Scan(&tableCount); err != nil {
		t.Fatalf("inspect incomplete-current tables: %v", err)
	}
	if tableCount != 0 {
		t.Fatalf("incomplete current schema was silently repaired with %d tables", tableCount)
	}
}

func TestStateRuntimeHistoryIdentityResetRollsBackBeforeSnapshotPublication(t *testing.T) {
	oldReference := mustRuntimeHistoryReferenceForTest(t)
	oldVersion := mustNewStateVersion()
	history, err := newSQLiteRuntimeHistoryStore(t.TempDir())
	if err != nil {
		t.Fatalf("open runtime history: %v", err)
	}
	t.Cleanup(func() { _ = history.Close() })
	if err := history.Initialize(oldReference, runtimeHistorySnapshot{}, oldVersion); err != nil {
		t.Fatalf("initialize published runtime history: %v", err)
	}
	backend := &faultSnapshotBackend{nextErr: errors.New("injected identity publication failure")}
	store := &stateStore{
		backend:               backend,
		runtimeHistory:        history,
		state:                 emptyState(),
		version:               mustNewStateVersion(),
		businessVersion:       mustNewStateVersion(),
		profileContentBlobs:   newMemoryProfileContentBlobStore(),
		profileContentStaging: newMemoryProfileContentStagingStore(),
	}
	// Keep the recovery fork internally coherent while leaving its runtime
	// history reference empty so the next write must stage an identity reset.
	store.businessVersion = store.version
	if err := store.writeLocked(); err == nil || !strings.Contains(err.Error(), "identity publication failure") {
		t.Fatalf("identity publication error = %v", err)
	}
	if store.runtimeHistoryRef != (runtimeHistoryReference{}) ||
		store.state.RuntimeHistoryRef != (runtimeHistoryReference{}) {
		t.Fatalf("failed publication retained new identity: store %#v state %#v", store.runtimeHistoryRef, store.state.RuntimeHistoryRef)
	}
	if _, loadedVersion, err := history.Load(oldReference); err != nil || loadedVersion != oldVersion {
		t.Fatalf("failed publication replaced old database: version %#v error %v", loadedVersion, err)
	}
	if _, err := history.readPendingMetadata(); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("failed publication retained pending reset: %v", err)
	}
}

func TestSQLiteRuntimeHistoryRejectsIdentitySwapAndSymlink(t *testing.T) {
	_, _, version, _, _ := runtimeObservationPageFixture(t)
	reference := mustRuntimeHistoryReferenceForTest(t)
	directory := t.TempDir()
	store, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatalf("open runtime history: %v", err)
	}
	if err := store.Initialize(reference, runtimeHistorySnapshot{}, version); err != nil {
		t.Fatalf("initialize runtime history: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close runtime history: %v", err)
	}
	other := mustRuntimeHistoryReferenceForTest(t)
	reopened, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		t.Fatalf("reopen runtime history: %v", err)
	}
	if _, _, err := reopened.Load(other); !errors.Is(err, errRuntimeHistoryIdentity) {
		t.Fatalf("identity swap error = %v", err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatalf("close reopened runtime history: %v", err)
	}

	symlinkDirectory := t.TempDir()
	if err := os.Symlink(
		filepath.Join(directory, runtimeHistoryDatabaseName),
		filepath.Join(symlinkDirectory, runtimeHistoryDatabaseName),
	); err != nil {
		t.Fatalf("create runtime history symlink: %v", err)
	}
	if _, err := newSQLiteRuntimeHistoryStore(symlinkDirectory); err == nil {
		t.Fatal("symlink runtime history unexpectedly opened")
	}
}

func mustRuntimeHistoryReferenceForTest(t *testing.T) runtimeHistoryReference {
	t.Helper()
	reference, err := newRuntimeHistoryReference()
	if err != nil {
		t.Fatalf("create runtime history reference: %v", err)
	}
	return reference
}

func assertRuntimeHistoryIndexesForTest(t *testing.T, store *sqliteRuntimeHistoryStore) {
	t.Helper()
	want := map[string]bool{
		"runtime_history_observations_profile_time_idx": false,
		"runtime_history_observations_owner_time_idx":   false,
		"runtime_history_metric_profile_time_idx":       false,
		"runtime_history_metric_owner_time_idx":         false,
		"runtime_history_changes_profile_time_idx":      false,
	}
	rows, err := store.db.Query(`
SELECT name
FROM sqlite_schema
WHERE type = 'index' AND name LIKE 'runtime_history_%_idx'`)
	if err != nil {
		t.Fatalf("list runtime history indexes: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan runtime history index: %v", err)
		}
		if _, exists := want[name]; exists {
			want[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate runtime history indexes: %v", err)
	}
	for name, found := range want {
		if !found {
			t.Fatalf("runtime history index %q is missing", name)
		}
	}
}
