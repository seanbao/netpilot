package appservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "github.com/ncruces/go-sqlite3/driver"
	"github.com/seanbao/netpilot/internal/model"
)

const (
	runtimeHistoryBusyTimeout      = "PRAGMA busy_timeout = 10000"
	runtimeHistoryDatabasePageSize = 4096
	maxRuntimeHistoryDatabaseBytes = 128 * 1024 * 1024
	// D3 co-locates runtime history, the current Core projection, and one exact
	// recovery predecessor. The physical cap therefore reserves two former
	// 128 MiB snapshot budgets plus the existing 128 MiB history budget, with
	// bounded headroom for SQLite pages and the two receipt indexes. Each
	// logical partition keeps its own stricter admission check.
	maxCoreStateDatabaseOverheadBytes    = 32 * 1024 * 1024
	maxCoreStateDatabaseBytes            = 2*maxStateSnapshotBytes + maxRuntimeHistoryDatabaseBytes + maxCoreStateDatabaseOverheadBytes
	maxRuntimeHistoryRecordPayloadBytes  = 1024 * 1024
	maxRuntimeHistoryProfilePayloadBytes = 32 * 1024 * 1024
	runtimeHistoryDatabaseSchemaVersion  = 10
)

// Physical predecessor with the complete v4/v5 GC migration committed.
const coreGCWitnessDatabaseSchemaVersion = 6
const speedPriorDatabaseSchemaVersion = 7
const targetEvidenceDatabaseSchemaVersion = 8
const interactionDatabaseSchemaVersion = 9

type sqliteRuntimeHistoryStore struct {
	openingWriter sync.Mutex // Single optional writer. Close drains it before releasing the database.
	path          string
	db            *sql.DB
}

type sqliteQueryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type runtimeHistoryDatabaseMetadata struct {
	reference runtimeHistoryReference
	version   model.StateVersion
}

type runtimeHistoryPendingMetadata struct {
	reference runtimeHistoryReference
	version   model.StateVersion
	reset     bool
}

func newSQLiteRuntimeHistoryStore(dataDir string) (*sqliteRuntimeHistoryStore, error) {
	path := filepath.Join(dataDir, runtimeHistoryDatabaseName)
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("runtime history: database must be a regular file")
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return nil, fmt.Errorf("runtime history: chmod database: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("runtime history: inspect database: %w", err)
	} else {
		// SQLite otherwise creates the database according to the process umask,
		// leaving a window in which private telemetry may be more permissive than
		// the final chmod. Claim the path atomically with its final mode first.
		file, createErr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if createErr != nil {
			return nil, fmt.Errorf("runtime history: create private database: %w", createErr)
		}
		if closeErr := file.Close(); closeErr != nil {
			return nil, fmt.Errorf("runtime history: close new database: %w", closeErr)
		}
	}

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, fmt.Errorf("runtime history: open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	store := &sqliteRuntimeHistoryStore{path: path, db: db}
	if err := store.initializeConnection(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := syncDirectory(dataDir); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("runtime history: sync database directory: %w", err)
	}
	return store, nil
}

func (store *sqliteRuntimeHistoryStore) initializeConnection() error {
	if err := store.db.Ping(); err != nil {
		return fmt.Errorf("runtime history: ping database: %w", err)
	}
	var schemaVersion int
	if err := store.db.QueryRow("PRAGMA user_version").Scan(&schemaVersion); err != nil {
		return fmt.Errorf("runtime history: read schema version: %w", err)
	}
	if schemaVersion < 0 || schemaVersion > runtimeHistoryDatabaseSchemaVersion {
		return fmt.Errorf(
			"runtime history: unsupported database schema %d",
			schemaVersion,
		)
	}
	// Version 5 extends observation JSON; version 6 adds exact Core GC witnesses.
	// Validate the previous layout before any pragma/write; migration must not
	// silently repair missing predecessor objects or rewrite business payloads.
	if schemaVersion >= 4 {
		if err := validateRuntimeHistorySQLiteSchema(store.db); err != nil {
			return err
		}
	}
	pragmas := []string{
		runtimeHistoryBusyTimeout,
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = DELETE",
		"PRAGMA synchronous = FULL",
		"PRAGMA temp_store = MEMORY",
		fmt.Sprintf("PRAGMA page_size = %d", runtimeHistoryDatabasePageSize),
		fmt.Sprintf(
			"PRAGMA max_page_count = %d",
			maxCoreStateDatabaseBytes/runtimeHistoryDatabasePageSize,
		),
	}
	for _, pragma := range pragmas {
		if _, err := store.db.Exec(pragma); err != nil {
			return fmt.Errorf("runtime history: configure database: %w", err)
		}
	}
	var integrity string
	if err := store.db.QueryRow("PRAGMA quick_check(1)").Scan(&integrity); err != nil {
		return fmt.Errorf("runtime history: check database: %w", err)
	}
	if integrity != "ok" {
		return fmt.Errorf("runtime history: database integrity check failed: %s", integrity)
	}
	// Only a new or explicitly older database may receive CREATE IF NOT EXISTS
	// migrations. A current/future database with missing objects is corruption,
	// not an invitation for an older binary to mutate or silently repair it.
	if schemaVersion < 4 {
		if _, err := store.db.Exec(runtimeHistorySQLiteSchema); err != nil {
			return fmt.Errorf("runtime history: initialize schema: %w", err)
		}
	}
	if schemaVersion == 1 {
		tx, err := store.beginWrite()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`
ALTER TABLE runtime_history_pending_meta
ADD COLUMN replace_database INTEGER NOT NULL DEFAULT 0
CHECK (replace_database IN (0, 1))`); err != nil {
			return fmt.Errorf("runtime history: migrate pending reset marker: %w", err)
		}
		if _, err := tx.Exec(
			"PRAGMA user_version = 2",
		); err != nil {
			return fmt.Errorf("runtime history: migrate schema version: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("runtime history: commit schema migration: %w", err)
		}
		schemaVersion = 2
	}
	if schemaVersion == 2 {
		tx, err := store.beginWrite()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(
			fmt.Sprintf("PRAGMA user_version = %d", coreGCWitnessDatabaseSchemaVersion),
		); err != nil {
			return fmt.Errorf("runtime history: migrate core-state schema version: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("runtime history: commit core-state schema migration: %w", err)
		}
		schemaVersion = coreGCWitnessDatabaseSchemaVersion
	} else if schemaVersion == 3 {
		tx, err := store.beginWrite()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`
ALTER TABLE core_mutation_journal
ADD COLUMN installed_generation INTEGER NOT NULL DEFAULT 1
CHECK (installed_generation > 0)`); err != nil {
			return fmt.Errorf("runtime history: migrate mutation installation witness: %w", err)
		}
		if _, err := tx.Exec(
			fmt.Sprintf("PRAGMA user_version = %d", coreGCWitnessDatabaseSchemaVersion),
		); err != nil {
			return fmt.Errorf("runtime history: migrate recovery schema version: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("runtime history: commit recovery schema migration: %w", err)
		}
		schemaVersion = coreGCWitnessDatabaseSchemaVersion
	} else if schemaVersion == 4 || schemaVersion == 5 {
		tx, err := store.beginWrite()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(coreMutationGCWitnessSchema); err != nil {
			return fmt.Errorf("runtime history: add Core GC witness table: %w", err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", coreGCWitnessDatabaseSchemaVersion)); err != nil {
			return fmt.Errorf("runtime history: migrate Core GC witness schema: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("runtime history: commit transfer payload migration: %w", err)
		}
		schemaVersion = coreGCWitnessDatabaseSchemaVersion
	} else if schemaVersion == 0 {
		if _, err := store.db.Exec(
			fmt.Sprintf("PRAGMA user_version = %d", coreGCWitnessDatabaseSchemaVersion),
		); err != nil {
			return fmt.Errorf("runtime history: write schema version: %w", err)
		}
		schemaVersion = coreGCWitnessDatabaseSchemaVersion
	}
	if schemaVersion == coreGCWitnessDatabaseSchemaVersion || schemaVersion == speedPriorDatabaseSchemaVersion || schemaVersion == targetEvidenceDatabaseSchemaVersion || schemaVersion == interactionDatabaseSchemaVersion {
		tx, err := store.beginWrite()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var logical int
		err = tx.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton = 1").Scan(&logical)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if logical > coreStateSQLiteStorageSchema {
			return fmt.Errorf("core state: unsupported future storage schema %d", logical)
		}
		// Load owns both projections of an installed predecessor. It must be
		// able to roll back the physical upgrade if either projection fails.
		if errors.Is(err, sql.ErrNoRows) || logical == coreStateSQLiteStorageSchema {
			if err := upgradeCoreTables(tx, schemaVersion); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	} else if schemaVersion != runtimeHistoryDatabaseSchemaVersion {
		return fmt.Errorf(
			"runtime history: unsupported database schema %d",
			schemaVersion,
		)
	}
	return validateRuntimeHistorySQLiteSchema(store.db)
}

// Upgrade the physical layout in the same transaction as both logical
// projections. An interrupted installation must still open in the prior binary.
func upgradeCoreTables(tx *sql.Tx, physical int) error {
	if physical == coreGCWitnessDatabaseSchemaVersion {
		if err := createSpeedPriorSchema(tx); err != nil {
			return err
		}
	}
	if physical == runtimeHistoryDatabaseSchemaVersion {
		return nil
	}
	if physical != coreGCWitnessDatabaseSchemaVersion && physical != speedPriorDatabaseSchemaVersion && physical != targetEvidenceDatabaseSchemaVersion && physical != interactionDatabaseSchemaVersion {
		return errors.New("core state: unexpected physical predecessor")
	}
	if physical < targetEvidenceDatabaseSchemaVersion {
		ddl := strings.Replace(targetEvidenceSchema, "CREATE TABLE ", "CREATE TABLE IF NOT EXISTS ", 1)
		if _, err := tx.Exec(ddl); err != nil {
			return err
		}
	}
	if err := validateTargetEvidenceSchema(tx); err != nil {
		return err
	}
	if err := createOpeningSchema(tx); err != nil {
		return err
	}
	if err := createInteractionSchema(tx); err != nil {
		return err
	}
	_, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", runtimeHistoryDatabaseSchemaVersion))
	return err
}

func validateRuntimeHistorySQLiteSchema(db *sql.DB) error {
	for _, table := range []string{
		"runtime_history_meta",
		"runtime_history_profiles",
		"runtime_history_observations",
		"runtime_history_metric_samples",
		"runtime_history_changes",
		"runtime_history_pending_meta",
		"runtime_history_pending_profiles",
		"core_state_meta",
		"core_business_state",
		"core_mutation_journal",
		"core_state_recovery",
		"core_mutation_journal_history",
	} {
		if err := requireSQLiteSchemaObject(db, "table", table); err != nil {
			return err
		}
	}
	for _, index := range []string{
		"runtime_history_observations_profile_time_idx",
		"runtime_history_observations_owner_time_idx",
		"runtime_history_metric_profile_time_idx",
		"runtime_history_metric_owner_time_idx",
		"runtime_history_changes_profile_time_idx",
		"core_mutation_journal_created_idx",
		"core_mutation_journal_state_created_idx",
	} {
		if err := requireSQLiteSchemaObject(db, "index", index); err != nil {
			return err
		}
	}
	for table, columns := range map[string][]string{
		"runtime_history_pending_meta": {"replace_database"},
		"core_state_meta": {
			"state_schema",
			"mutation_journal_generation",
			"mutation_dedupe_floor_unix_ms",
		},
		"core_business_state": {"payload"},
		"core_mutation_journal": {
			"installed_generation",
		},
		"core_state_recovery": {
			"business_payload",
			"mutation_journal_generation",
		},
		"core_mutation_journal_history": {
			"installed_generation",
			"superseded_generation",
		},
	} {
		if err := requireSQLiteTableColumns(db, table, columns); err != nil {
			return err
		}
	}
	var physicalVersion int
	if err := db.QueryRow("PRAGMA user_version").Scan(&physicalVersion); err != nil {
		return err
	}
	if physicalVersion >= 10 {
		if err := validateOpeningSchema(db); err != nil {
			return err
		}
	}
	if physicalVersion >= interactionDatabaseSchemaVersion {
		if err := validateInteractionSchema(db); err != nil {
			return err
		}
	}
	if physicalVersion >= targetEvidenceDatabaseSchemaVersion {
		if err := validateTargetEvidenceSchema(db); err != nil {
			return err
		}
	}
	if physicalVersion >= speedPriorDatabaseSchemaVersion {
		if err := validateSpeedPriorSchema(db); err != nil {
			return err
		}
	}
	if physicalVersion >= 6 {
		if err := requireSQLiteSchemaObject(db, "table", "core_mutation_gc_witnesses"); err != nil {
			return err
		}
		if err := requireSQLiteTableColumns(db, "core_mutation_gc_witnesses", []string{"event_id", "format_version", "recorded_unix_ms", "retain_until_unix_ms", "lineage", "predecessor_generation", "candidate_generation", "payload_bytes", "payload_sha256", "payload"}); err != nil {
			return err
		}
	}
	return nil
}

func requireSQLiteSchemaObject(db *sql.DB, objectType string, name string) error {
	var count int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = ? AND name = ?",
		objectType,
		name,
	).Scan(&count); err != nil {
		return fmt.Errorf("runtime history: inspect %s %s: %w", objectType, name, err)
	}
	if count != 1 {
		return fmt.Errorf("runtime history: required %s %s is missing", objectType, name)
	}
	return nil
}

func requireSQLiteTableColumns(db *sql.DB, table string, required []string) error {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return fmt.Errorf("runtime history: inspect table %s: %w", table, err)
	}
	defer rows.Close()
	found := make(map[string]struct{})
	for rows.Next() {
		var ordinal int
		var name string
		var dataType string
		var notNull int
		var defaultValue any
		var primaryKey int
		if err := rows.Scan(
			&ordinal,
			&name,
			&dataType,
			&notNull,
			&defaultValue,
			&primaryKey,
		); err != nil {
			return fmt.Errorf("runtime history: scan table %s: %w", table, err)
		}
		found[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("runtime history: iterate table %s: %w", table, err)
	}
	for _, column := range required {
		if _, ok := found[column]; !ok {
			return fmt.Errorf("runtime history: table %s is missing column %s", table, column)
		}
	}
	return nil
}

const runtimeHistorySQLiteSchema = `
CREATE TABLE IF NOT EXISTS runtime_history_meta (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    database_id TEXT NOT NULL,
    storage_schema INTEGER NOT NULL,
    lineage TEXT NOT NULL,
    generation INTEGER NOT NULL CHECK (generation > 0)
);
CREATE TABLE IF NOT EXISTS runtime_history_profiles (
    profile_id TEXT PRIMARY KEY,
    metric_retention_saturated INTEGER NOT NULL CHECK (metric_retention_saturated IN (0, 1)),
    change_retention_saturated INTEGER NOT NULL CHECK (change_retention_saturated IN (0, 1)),
    change_sequence INTEGER NOT NULL CHECK (change_sequence >= 0)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS runtime_history_observations (
    record_key TEXT PRIMARY KEY,
    profile_id TEXT NOT NULL REFERENCES runtime_history_profiles(profile_id) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL CHECK (ordinal >= 0),
    item_id TEXT NOT NULL,
    owner_key TEXT NOT NULL,
    observed_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    payload BLOB NOT NULL,
    UNIQUE (profile_id, ordinal)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS runtime_history_observations_profile_time_idx
    ON runtime_history_observations(profile_id, observed_at DESC, created_at DESC, item_id);
CREATE INDEX IF NOT EXISTS runtime_history_observations_owner_time_idx
    ON runtime_history_observations(profile_id, owner_key, observed_at DESC, created_at DESC);
CREATE TABLE IF NOT EXISTS runtime_history_metric_samples (
    record_key TEXT PRIMARY KEY,
    profile_id TEXT NOT NULL REFERENCES runtime_history_profiles(profile_id) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL CHECK (ordinal >= 0),
    item_id TEXT NOT NULL,
    owner_key TEXT NOT NULL,
    recorded_at INTEGER NOT NULL,
    payload BLOB NOT NULL,
    UNIQUE (profile_id, ordinal)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS runtime_history_metric_profile_time_idx
    ON runtime_history_metric_samples(profile_id, recorded_at DESC, item_id);
CREATE INDEX IF NOT EXISTS runtime_history_metric_owner_time_idx
    ON runtime_history_metric_samples(profile_id, owner_key, recorded_at DESC);
CREATE TABLE IF NOT EXISTS runtime_history_changes (
    profile_id TEXT NOT NULL REFERENCES runtime_history_profiles(profile_id) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL CHECK (ordinal >= 0),
    change_id TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    payload BLOB NOT NULL,
    PRIMARY KEY (profile_id, ordinal),
    UNIQUE (profile_id, change_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS runtime_history_changes_profile_time_idx
    ON runtime_history_changes(profile_id, created_at DESC, change_id);
CREATE TABLE IF NOT EXISTS runtime_history_pending_meta (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    database_id TEXT NOT NULL,
    storage_schema INTEGER NOT NULL,
    lineage TEXT NOT NULL,
    generation INTEGER NOT NULL CHECK (generation > 0),
    replace_database INTEGER NOT NULL CHECK (replace_database IN (0, 1))
);
CREATE TABLE IF NOT EXISTS runtime_history_pending_profiles (
    profile_id TEXT PRIMARY KEY,
    deleted INTEGER NOT NULL CHECK (deleted IN (0, 1)),
    payload BLOB NOT NULL
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS core_state_meta (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    state_schema INTEGER NOT NULL,
    database_id TEXT NOT NULL,
    storage_schema INTEGER NOT NULL,
    lineage TEXT NOT NULL,
    generation INTEGER NOT NULL CHECK (generation > 0),
    mutation_journal_generation INTEGER NOT NULL CHECK (mutation_journal_generation > 0),
    mutation_dedupe_floor_unix_ms INTEGER NOT NULL CHECK (mutation_dedupe_floor_unix_ms >= 0)
);
CREATE TABLE IF NOT EXISTS core_business_state (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    payload BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS core_mutation_journal (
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
    migrated_profile_source_name TEXT NOT NULL,
    installed_generation INTEGER NOT NULL CHECK (installed_generation > 0)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS core_mutation_journal_created_idx
    ON core_mutation_journal(created_unix_ms DESC, logical_id ASC);
CREATE INDEX IF NOT EXISTS core_mutation_journal_state_created_idx
    ON core_mutation_journal(state, created_unix_ms DESC, logical_id ASC);
CREATE TABLE IF NOT EXISTS core_state_recovery (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    lineage TEXT NOT NULL,
    generation INTEGER NOT NULL CHECK (generation > 0),
    mutation_journal_generation INTEGER NOT NULL CHECK (mutation_journal_generation > 0),
    mutation_dedupe_floor_unix_ms INTEGER NOT NULL CHECK (mutation_dedupe_floor_unix_ms >= 0),
    business_payload BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS core_mutation_journal_history (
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
    migrated_profile_source_name TEXT NOT NULL,
    installed_generation INTEGER NOT NULL CHECK (installed_generation > 0),
    superseded_generation INTEGER NOT NULL CHECK (superseded_generation > installed_generation)
) WITHOUT ROWID;
` + coreMutationGCWitnessSchema

func (store *sqliteRuntimeHistoryStore) Initialize(
	reference runtimeHistoryReference,
	snapshot runtimeHistorySnapshot,
	version model.StateVersion,
) error {
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := version.ValidateCommitted(); err != nil {
		return fmt.Errorf("runtime history: initialize version: %w", err)
	}
	metadata, err := store.readMetadata()
	if err == nil {
		if metadata.reference != reference {
			return errRuntimeHistoryIdentity
		}
		return store.Reset(reference, snapshot, version)
	}
	if !errors.Is(err, errRuntimeHistoryUninitialized) {
		return err
	}
	return store.Reset(reference, snapshot, version)
}

func (store *sqliteRuntimeHistoryStore) ReconcilePending(
	reference runtimeHistoryReference,
	businessVersion model.StateVersion,
) error {
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := businessVersion.ValidateCommitted(); err != nil {
		return fmt.Errorf("runtime history: business version: %w", err)
	}
	pending, err := store.readPendingMetadata()
	if errors.Is(err, sql.ErrNoRows) {
		metadata, metadataErr := store.readMetadata()
		if metadataErr != nil {
			return metadataErr
		}
		if metadata.reference != reference {
			return errRuntimeHistoryIdentity
		}
		return nil
	}
	if err != nil {
		return err
	}
	if pending.reference == reference &&
		pending.version.Lineage == businessVersion.Lineage &&
		pending.version.Generation <= businessVersion.Generation {
		return store.Promote(reference, pending.version)
	}
	return store.DiscardPending(pending.reference)
}

func (store *sqliteRuntimeHistoryStore) Load(
	reference runtimeHistoryReference,
) (runtimeHistorySnapshot, model.StateVersion, error) {
	metadata, err := readRuntimeHistoryMetadata(store.db)
	if err != nil {
		return runtimeHistorySnapshot{}, model.StateVersion{}, err
	}
	if metadata.reference != reference {
		return runtimeHistorySnapshot{}, model.StateVersion{}, errRuntimeHistoryIdentity
	}
	snapshot, err := loadRuntimeHistorySnapshot(store.db)
	if err != nil {
		return runtimeHistorySnapshot{}, model.StateVersion{}, err
	}
	return snapshot, metadata.version, nil
}

func loadRuntimeHistorySnapshot(queryer sqliteQueryer) (runtimeHistorySnapshot, error) {
	profiles := make(map[string]runtimeHistoryProfile)
	rows, err := queryer.Query(`
SELECT profile_id, metric_retention_saturated, change_retention_saturated, change_sequence
FROM runtime_history_profiles
ORDER BY profile_id`)
	if err != nil {
		return runtimeHistorySnapshot{}, fmt.Errorf("runtime history: list profiles: %w", err)
	}
	for rows.Next() {
		var profileID string
		var metricSaturated bool
		var changeSaturated bool
		var changeSequence int64
		if err := rows.Scan(&profileID, &metricSaturated, &changeSaturated, &changeSequence); err != nil {
			_ = rows.Close()
			return runtimeHistorySnapshot{}, fmt.Errorf("runtime history: scan profile: %w", err)
		}
		if changeSequence < 0 {
			_ = rows.Close()
			return runtimeHistorySnapshot{}, fmt.Errorf("runtime history: negative change sequence")
		}
		profiles[profileID] = runtimeHistoryProfile{
			MetricSampleRetentionSaturated:  metricSaturated,
			RuntimeChangeRetentionSaturated: changeSaturated,
			RuntimeChangeSequence:           uint64(changeSequence),
		}
	}
	if err := rows.Close(); err != nil {
		return runtimeHistorySnapshot{}, fmt.Errorf("runtime history: close profile rows: %w", err)
	}
	if err := rows.Err(); err != nil {
		return runtimeHistorySnapshot{}, fmt.Errorf("runtime history: iterate profiles: %w", err)
	}
	if err := loadRuntimeHistoryObservationRows(queryer, profiles); err != nil {
		return runtimeHistorySnapshot{}, err
	}
	if err := loadRuntimeHistoryMetricRows(queryer, profiles); err != nil {
		return runtimeHistorySnapshot{}, err
	}
	if err := loadRuntimeHistoryChangeRows(queryer, profiles); err != nil {
		return runtimeHistorySnapshot{}, err
	}
	return runtimeHistorySnapshot{Profiles: profiles}, nil
}

func (store *sqliteRuntimeHistoryStore) Commit(
	reference runtimeHistoryReference,
	delta runtimeHistoryDelta,
	version model.StateVersion,
) error {
	if err := store.validateCommit(reference, version); err != nil {
		return err
	}
	tx, err := store.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := applyRuntimeHistoryDelta(tx, delta); err != nil {
		return err
	}
	if err := writeRuntimeHistoryMetadata(tx, reference, version); err != nil {
		return err
	}
	if err := clearRuntimeHistoryPending(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return &runtimeHistoryTransactionError{operation: "commit delta", err: err}
	}
	if err := store.validateDatabaseSize(); err != nil {
		return &runtimeHistoryTransactionError{operation: "commit delta validation", err: err}
	}
	return nil
}

func (store *sqliteRuntimeHistoryStore) Prepare(
	reference runtimeHistoryReference,
	delta runtimeHistoryDelta,
	version model.StateVersion,
) error {
	if err := store.validateCommit(reference, version); err != nil {
		return err
	}
	return store.preparePending(reference, delta, version, false)
}

func (store *sqliteRuntimeHistoryStore) PrepareReset(
	reference runtimeHistoryReference,
	snapshot runtimeHistorySnapshot,
	version model.StateVersion,
) error {
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := version.ValidateCommitted(); err != nil {
		return fmt.Errorf("runtime history: reset target version: %w", err)
	}
	if _, err := store.readPendingMetadata(); err == nil {
		return errRuntimeHistoryPending
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return store.preparePending(
		reference,
		fullRuntimeHistoryDelta(snapshot),
		version,
		true,
	)
}

func (store *sqliteRuntimeHistoryStore) preparePending(
	reference runtimeHistoryReference,
	delta runtimeHistoryDelta,
	version model.StateVersion,
	reset bool,
) error {
	tx, err := store.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := clearRuntimeHistoryPending(tx); err != nil {
		return err
	}
	for _, profileID := range sortedRuntimeHistoryProfileIDs(delta.Profiles) {
		profile := delta.Profiles[profileID]
		deleted := profile == nil
		payload := []byte("{}")
		if profile != nil {
			var err error
			payload, err = json.Marshal(profile)
			if err != nil {
				return fmt.Errorf("runtime history: encode pending profile %q: %w", profileID, err)
			}
			if len(payload) > maxRuntimeHistoryProfilePayloadBytes {
				return fmt.Errorf("runtime history: pending profile %q exceeds capacity", profileID)
			}
		}
		if _, err := tx.Exec(`
INSERT INTO runtime_history_pending_profiles(profile_id, deleted, payload)
VALUES (?, ?, ?)`, profileID, deleted, payload); err != nil {
			return fmt.Errorf("runtime history: stage profile %q: %w", profileID, err)
		}
	}
	if _, err := tx.Exec(`
INSERT INTO runtime_history_pending_meta(
    singleton, database_id, storage_schema, lineage, generation, replace_database
)
VALUES (1, ?, ?, ?, ?, ?)`,
		reference.DatabaseID,
		reference.SchemaVersion,
		version.Lineage,
		version.Generation,
		reset,
	); err != nil {
		return fmt.Errorf("runtime history: stage metadata: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return &runtimeHistoryTransactionError{operation: "prepare delta", err: err}
	}
	if err := store.validateDatabaseSize(); err != nil {
		return &runtimeHistoryTransactionError{operation: "prepare delta validation", err: err}
	}
	return nil
}

func (store *sqliteRuntimeHistoryStore) Promote(
	reference runtimeHistoryReference,
	version model.StateVersion,
) error {
	pending, delta, err := store.loadPendingDelta()
	if err != nil {
		return err
	}
	if pending.reference != reference || pending.version != version {
		return errRuntimeHistoryPending
	}
	tx, err := store.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if pending.reset {
		if err := clearRuntimeHistoryCurrent(tx); err != nil {
			return err
		}
	}
	if err := applyRuntimeHistoryDelta(tx, delta); err != nil {
		return err
	}
	if err := writeRuntimeHistoryMetadata(tx, reference, version); err != nil {
		return err
	}
	if err := clearRuntimeHistoryPending(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return &runtimeHistoryTransactionError{operation: "promote pending delta", err: err}
	}
	if err := store.validateDatabaseSize(); err != nil {
		return &runtimeHistoryTransactionError{operation: "promote pending delta validation", err: err}
	}
	return nil
}

func (store *sqliteRuntimeHistoryStore) DiscardPending(
	reference runtimeHistoryReference,
) error {
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	identityMatches := false
	if metadata, err := store.readMetadata(); err == nil {
		identityMatches = metadata.reference == reference
	} else if !errors.Is(err, errRuntimeHistoryUninitialized) {
		return err
	}
	if pending, err := store.readPendingMetadata(); err == nil {
		identityMatches = identityMatches || pending.reference == reference
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !identityMatches {
		return errRuntimeHistoryIdentity
	}
	tx, err := store.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := clearRuntimeHistoryPending(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return &runtimeHistoryTransactionError{operation: "discard pending delta", err: err}
	}
	return nil
}

func (store *sqliteRuntimeHistoryStore) Reset(
	reference runtimeHistoryReference,
	snapshot runtimeHistorySnapshot,
	version model.StateVersion,
) error {
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := version.ValidateCommitted(); err != nil {
		return fmt.Errorf("runtime history: reset version: %w", err)
	}
	tx, err := store.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := clearRuntimeHistoryPending(tx); err != nil {
		return err
	}
	if err := clearRuntimeHistoryCurrent(tx); err != nil {
		return err
	}
	if err := applyRuntimeHistoryDelta(tx, fullRuntimeHistoryDelta(snapshot)); err != nil {
		return err
	}
	if err := writeRuntimeHistoryMetadata(tx, reference, version); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return &runtimeHistoryTransactionError{operation: "reset database", err: err}
	}
	if err := store.validateDatabaseSize(); err != nil {
		return &runtimeHistoryTransactionError{operation: "reset database validation", err: err}
	}
	return nil
}

func (store *sqliteRuntimeHistoryStore) Close() error {
	if store == nil || store.db == nil {
		return nil
	}
	store.openingWriter.Lock()
	defer store.openingWriter.Unlock()
	if err := store.db.Close(); err != nil {
		return fmt.Errorf("runtime history: close database: %w", err)
	}
	return nil
}

func (store *sqliteRuntimeHistoryStore) validateCommit(
	reference runtimeHistoryReference,
	version model.StateVersion,
) error {
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := version.ValidateCommitted(); err != nil {
		return fmt.Errorf("runtime history: target version: %w", err)
	}
	metadata, err := store.readMetadata()
	if err != nil {
		return err
	}
	if metadata.reference != reference {
		return errRuntimeHistoryIdentity
	}
	if metadata.version.Lineage != version.Lineage ||
		metadata.version.Generation >= version.Generation {
		return fmt.Errorf("runtime history: target version is not a successor")
	}
	if _, err := store.readPendingMetadata(); err == nil {
		return errRuntimeHistoryPending
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

func (store *sqliteRuntimeHistoryStore) readMetadata() (runtimeHistoryDatabaseMetadata, error) {
	return readRuntimeHistoryMetadata(store.db)
}

func readRuntimeHistoryMetadata(queryer sqliteQueryer) (runtimeHistoryDatabaseMetadata, error) {
	var metadata runtimeHistoryDatabaseMetadata
	err := queryer.QueryRow(`
SELECT database_id, storage_schema, lineage, generation
FROM runtime_history_meta
WHERE singleton = 1`).Scan(
		&metadata.reference.DatabaseID,
		&metadata.reference.SchemaVersion,
		&metadata.version.Lineage,
		&metadata.version.Generation,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return runtimeHistoryDatabaseMetadata{}, errRuntimeHistoryUninitialized
	}
	if err != nil {
		return runtimeHistoryDatabaseMetadata{}, fmt.Errorf("runtime history: read metadata: %w", err)
	}
	if err := validateRuntimeHistoryReference(metadata.reference); err != nil {
		return runtimeHistoryDatabaseMetadata{}, err
	}
	if err := metadata.version.ValidateCommitted(); err != nil {
		return runtimeHistoryDatabaseMetadata{}, fmt.Errorf("runtime history: metadata version: %w", err)
	}
	return metadata, nil
}

func (store *sqliteRuntimeHistoryStore) readPendingMetadata() (runtimeHistoryPendingMetadata, error) {
	var metadata runtimeHistoryPendingMetadata
	err := store.db.QueryRow(`
SELECT database_id, storage_schema, lineage, generation, replace_database
FROM runtime_history_pending_meta
WHERE singleton = 1`).Scan(
		&metadata.reference.DatabaseID,
		&metadata.reference.SchemaVersion,
		&metadata.version.Lineage,
		&metadata.version.Generation,
		&metadata.reset,
	)
	if err != nil {
		return runtimeHistoryPendingMetadata{}, err
	}
	if err := validateRuntimeHistoryReference(metadata.reference); err != nil {
		return runtimeHistoryPendingMetadata{}, err
	}
	if err := metadata.version.ValidateCommitted(); err != nil {
		return runtimeHistoryPendingMetadata{}, fmt.Errorf("runtime history: pending version: %w", err)
	}
	return metadata, nil
}

func (store *sqliteRuntimeHistoryStore) loadPendingDelta() (
	runtimeHistoryPendingMetadata,
	runtimeHistoryDelta,
	error,
) {
	metadata, err := store.readPendingMetadata()
	if err != nil {
		return runtimeHistoryPendingMetadata{}, runtimeHistoryDelta{}, err
	}
	profiles := make(map[string]*runtimeHistoryProfile)
	rows, err := store.db.Query(`
SELECT profile_id, deleted, payload
FROM runtime_history_pending_profiles
ORDER BY profile_id`)
	if err != nil {
		return runtimeHistoryPendingMetadata{}, runtimeHistoryDelta{}, fmt.Errorf("runtime history: list pending profiles: %w", err)
	}
	for rows.Next() {
		var profileID string
		var deleted bool
		var payload []byte
		if err := rows.Scan(&profileID, &deleted, &payload); err != nil {
			_ = rows.Close()
			return runtimeHistoryPendingMetadata{}, runtimeHistoryDelta{}, fmt.Errorf("runtime history: scan pending profile: %w", err)
		}
		if len(payload) > maxRuntimeHistoryProfilePayloadBytes {
			_ = rows.Close()
			return runtimeHistoryPendingMetadata{}, runtimeHistoryDelta{}, fmt.Errorf("runtime history: pending profile exceeds capacity")
		}
		if deleted {
			profiles[profileID] = nil
			continue
		}
		var profile runtimeHistoryProfile
		if err := decodeStrictJSON(payload, &profile); err != nil {
			_ = rows.Close()
			return runtimeHistoryPendingMetadata{}, runtimeHistoryDelta{}, fmt.Errorf("runtime history: decode pending profile %q: %w", profileID, err)
		}
		profiles[profileID] = &profile
	}
	if err := rows.Close(); err != nil {
		return runtimeHistoryPendingMetadata{}, runtimeHistoryDelta{}, fmt.Errorf("runtime history: close pending rows: %w", err)
	}
	if err := rows.Err(); err != nil {
		return runtimeHistoryPendingMetadata{}, runtimeHistoryDelta{}, fmt.Errorf("runtime history: iterate pending profiles: %w", err)
	}
	return metadata, runtimeHistoryDelta{Profiles: profiles}, nil
}

func (store *sqliteRuntimeHistoryStore) beginWrite() (*sql.Tx, error) {
	tx, err := store.db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, fmt.Errorf("runtime history: begin transaction: %w", err)
	}
	return tx, nil
}

func writeRuntimeHistoryMetadata(
	tx *sql.Tx,
	reference runtimeHistoryReference,
	version model.StateVersion,
) error {
	if _, err := tx.Exec(`
INSERT INTO runtime_history_meta(singleton, database_id, storage_schema, lineage, generation)
VALUES (1, ?, ?, ?, ?)
ON CONFLICT(singleton) DO UPDATE SET
    database_id = excluded.database_id,
    storage_schema = excluded.storage_schema,
    lineage = excluded.lineage,
    generation = excluded.generation`,
		reference.DatabaseID,
		reference.SchemaVersion,
		version.Lineage,
		version.Generation,
	); err != nil {
		return fmt.Errorf("runtime history: write metadata: %w", err)
	}
	return nil
}

func clearRuntimeHistoryPending(tx *sql.Tx) error {
	if _, err := tx.Exec("DELETE FROM runtime_history_pending_profiles"); err != nil {
		return fmt.Errorf("runtime history: clear pending profiles: %w", err)
	}
	if _, err := tx.Exec("DELETE FROM runtime_history_pending_meta"); err != nil {
		return fmt.Errorf("runtime history: clear pending metadata: %w", err)
	}
	return nil
}

func clearRuntimeHistoryCurrent(tx *sql.Tx) error {
	for _, table := range []string{
		"runtime_history_observations",
		"runtime_history_metric_samples",
		"runtime_history_changes",
		"runtime_history_profiles",
		"runtime_history_meta",
	} {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return fmt.Errorf("runtime history: clear %s: %w", table, err)
		}
	}
	return nil
}

func applyRuntimeHistoryDelta(tx *sql.Tx, delta runtimeHistoryDelta) error {
	for _, profileID := range sortedRuntimeHistoryProfileIDs(delta.Profiles) {
		profile := delta.Profiles[profileID]
		if profile == nil {
			if _, err := tx.Exec(
				"DELETE FROM runtime_history_profiles WHERE profile_id = ?",
				profileID,
			); err != nil {
				return fmt.Errorf("runtime history: delete profile %q: %w", profileID, err)
			}
			continue
		}
		changedFields := runtimeHistoryAllFieldsChanged
		if fields, ok := delta.ChangedFields[profileID]; ok {
			changedFields = fields
		}
		previousObservations, exactBaseline := delta.ObservationBaselines[profileID]
		if err := upsertRuntimeHistoryProfile(
			tx,
			profileID,
			*profile,
			changedFields,
			previousObservations,
			exactBaseline,
		); err != nil {
			return err
		}
	}
	return nil
}

func upsertRuntimeHistoryProfile(
	tx *sql.Tx,
	profileID string,
	profile runtimeHistoryProfile,
	changedFields runtimeHistoryProfileFields,
	previousObservations []model.RuntimeObservation,
	exactBaseline bool,
) error {
	if len(profile.Observations) > maxObservations ||
		len(profile.MetricSamples) > maxMetricSamples ||
		len(profile.RuntimeChanges) > maxRuntimeChanges ||
		profile.RuntimeChangeSequence > uint64(maxRuntimeHistoryOrdinal) {
		return fmt.Errorf("runtime history: profile %q exceeds capacity", profileID)
	}
	if _, err := tx.Exec(`
INSERT INTO runtime_history_profiles(
    profile_id,
    metric_retention_saturated,
    change_retention_saturated,
    change_sequence
) VALUES (?, ?, ?, ?)
ON CONFLICT(profile_id) DO UPDATE SET
    metric_retention_saturated = excluded.metric_retention_saturated,
    change_retention_saturated = excluded.change_retention_saturated,
    change_sequence = excluded.change_sequence
WHERE runtime_history_profiles.metric_retention_saturated <> excluded.metric_retention_saturated
   OR runtime_history_profiles.change_retention_saturated <> excluded.change_retention_saturated
   OR runtime_history_profiles.change_sequence <> excluded.change_sequence`,
		profileID,
		profile.MetricSampleRetentionSaturated,
		profile.RuntimeChangeRetentionSaturated,
		profile.RuntimeChangeSequence,
	); err != nil {
		return fmt.Errorf("runtime history: upsert profile %q: %w", profileID, err)
	}

	if exactBaseline {
		if err := syncSQLiteRuntimeObservationDelta(tx, profileID, previousObservations, profile.Observations); err != nil {
			return err
		}
	} else if changedFields&runtimeHistoryObservationsChanged != 0 {
		observations, err := sqliteRuntimeObservationRecords(profileID, profile.Observations)
		if err != nil {
			return err
		}
		if err := syncSQLiteRuntimeHistoryRecords(
			tx,
			runtimeHistoryObservationRecord,
			profileID,
			observations,
		); err != nil {
			return err
		}
	}
	if changedFields&runtimeHistoryMetricsChanged != 0 {
		metrics, err := sqliteRuntimeMetricRecords(profileID, profile.MetricSamples)
		if err != nil {
			return err
		}
		if err := syncSQLiteRuntimeHistoryRecords(
			tx,
			runtimeHistoryMetricRecord,
			profileID,
			metrics,
		); err != nil {
			return err
		}
	}
	if changedFields&runtimeHistoryChangesChanged != 0 {
		changes, err := sqliteRuntimeChangeRecords(profileID, profile.RuntimeChanges)
		if err != nil {
			return err
		}
		return syncSQLiteRuntimeHistoryRecords(
			tx,
			runtimeHistoryChangeRecord,
			profileID,
			changes,
		)
	}
	return nil
}

const maxRuntimeHistoryOrdinal = int64(1<<63 - 1)

type runtimeHistorySQLiteRecordKind uint8

const (
	runtimeHistoryObservationRecord runtimeHistorySQLiteRecordKind = iota
	runtimeHistoryMetricRecord
	runtimeHistoryChangeRecord
)

type runtimeHistorySQLiteRecord struct {
	key           string
	itemID        string
	ownerKey      string
	primaryTime   int64
	secondaryTime int64
	payload       []byte
}

type storedRuntimeHistorySQLiteRecord struct {
	ordinal int64
	payload []byte
}

func sqliteRuntimeObservationRecords(
	profileID string,
	observations []model.RuntimeObservation,
) ([]runtimeHistorySQLiteRecord, error) {
	records := make([]runtimeHistorySQLiteRecord, 0, len(observations))
	for index, observation := range observations {
		record, err := sqliteRuntimeObservationRecord(profileID, observation)
		if err != nil {
			return nil, fmt.Errorf("runtime history: observation %q[%d]: %w", profileID, index, err)
		}
		records = append(records, record)
	}
	return records, nil
}

func sqliteRuntimeObservationRecord(profileID string, observation model.RuntimeObservation) (runtimeHistorySQLiteRecord, error) {
	if err := model.ValidateRuntimeTransfer(observation); err != nil {
		return runtimeHistorySQLiteRecord{}, fmt.Errorf("invalid transfer: %w", err)
	}
	payload, err := marshalRuntimeHistoryRecord(observation)
	if err != nil {
		return runtimeHistorySQLiteRecord{}, err
	}
	return runtimeHistorySQLiteRecord{
		key:           sqliteRuntimeObservationKey(profileID, observation),
		itemID:        observation.ID,
		ownerKey:      runtimeHistoryOwnerKey(observation.Provenance),
		primaryTime:   observation.ObservedAt,
		secondaryTime: observation.CreatedAt,
		payload:       payload,
	}, nil
}

func sqliteRuntimeObservationKey(profileID string, observation model.RuntimeObservation) string {
	return runtimeHistoryRecordKey(profileID + "\x00" + runtimeEvidenceIdentityKey(observation.Provenance, observation.ID))
}

type sqliteRuntimeObservationDelta struct {
	remove, update []int
	appendFrom     int
}

func planSQLiteRuntimeObservationDelta(previous, next []model.RuntimeObservation) (sqliteRuntimeObservationDelta, error) {
	var identities observationIdentities
	indices := make(map[observationKey]int, max(len(previous), len(next)))
	for i := range previous {
		identity := identities.key(&previous[i])
		if _, duplicate := indices[identity]; duplicate {
			return sqliteRuntimeObservationDelta{}, errors.New("duplicate predecessor observation identity")
		}
		indices[identity] = i
	}
	plan := sqliteRuntimeObservationDelta{appendFrom: len(next)}
	retained := make([]bool, len(previous))
	lastRetained := -1
	for i := range next {
		identity := identities.key(&next[i])
		index, exists := indices[identity]
		if exists && index < 0 {
			return sqliteRuntimeObservationDelta{}, errors.New("duplicate observation identity")
		}
		// Even a row in the appended suffix must be unique.
		indices[identity] = -1
		if i >= plan.appendFrom {
			continue
		}
		if !exists || index <= lastRetained {
			plan.appendFrom = i
			continue
		}
		lastRetained = index
		retained[index] = true
		if !sameRuntimeObservation(&previous[index], &next[i]) {
			plan.update = append(plan.update, i)
		}
	}
	for i, keep := range retained {
		if !keep {
			plan.remove = append(plan.remove, i)
		}
	}
	return plan, nil
}

// Each reconciliation writes one profile and one table, using at most
// three statements. Prepare each on first use and share it only for this
// batch. Bursts of closes otherwise parse the same SQL once per record
// while holding the state writer.
type sqliteHistoryBatch struct {
	tx        *sql.Tx
	removeSQL string
	kind      runtimeHistorySQLiteRecordKind
	profileID string
	prepared  map[string]*sql.Stmt
}

func (b *sqliteHistoryBatch) exec(query string, args ...any) (sql.Result, error) {
	stmt := b.prepared[query]
	if stmt == nil {
		var err error
		stmt, err = b.tx.Prepare(query)
		if err != nil {
			return nil, err
		}
		if b.prepared == nil {
			b.prepared = make(map[string]*sql.Stmt, 3)
		}
		b.prepared[query] = stmt
	}
	return stmt.Exec(args...)
}

func (b *sqliteHistoryBatch) close() {
	for _, stmt := range b.prepared {
		_ = stmt.Close()
	}
}

func (b *sqliteHistoryBatch) remove(key string) (sql.Result, error) {
	if b.removeSQL == "" {
		table, column := sqliteRuntimeHistoryTable(b.kind)
		b.removeSQL = fmt.Sprintf("DELETE FROM %s WHERE profile_id = ? AND %s = ?", table, column)
	}
	return b.exec(b.removeSQL, b.profileID, key)
}

// The metadata CAS has already verified this committed predecessor. Keep the
// ordered prefix at its existing sparse ordinals and append the changed tail.
// No retained payload needs to be read from SQLite to compare it.
func syncSQLiteRuntimeObservationDelta(tx *sql.Tx, profileID string, previous, next []model.RuntimeObservation) error {
	plan, err := planSQLiteRuntimeObservationDelta(previous, next)
	if err != nil {
		return fmt.Errorf("runtime history: observations %q: %w", profileID, err)
	}
	lastOrdinal := int64(-1)
	if appends := len(next) - plan.appendFrom; appends != 0 {
		err := tx.QueryRow(`SELECT COALESCE((
    SELECT ordinal FROM runtime_history_observations WHERE profile_id = ? ORDER BY ordinal DESC LIMIT 1
), -1)`, profileID).Scan(&lastOrdinal)
		if err != nil {
			return fmt.Errorf("runtime history: observation tail %q: %w", profileID, err)
		}
		if lastOrdinal > maxRuntimeHistoryOrdinal-int64(appends) {
			records, err := sqliteRuntimeObservationRecords(profileID, next)
			if err != nil {
				return err
			}
			return syncSQLiteRuntimeHistoryRecords(tx, runtimeHistoryObservationRecord, profileID, records)
		}
	}
	batch := sqliteHistoryBatch{tx: tx, kind: runtimeHistoryObservationRecord, profileID: profileID}
	defer batch.close()
	for _, index := range plan.remove {
		result, err := batch.remove(sqliteRuntimeObservationKey(profileID, previous[index]))
		if err != nil {
			return fmt.Errorf("runtime history: delete observation for %q: %w", profileID, err)
		}
		if rows, err := result.RowsAffected(); err != nil || rows != 1 {
			return fmt.Errorf("runtime history: delete observation for %q: affected %d rows: %v", profileID, rows, err)
		}
	}
	for _, index := range plan.update {
		record, err := sqliteRuntimeObservationRecord(profileID, next[index])
		if err != nil {
			return err
		}
		if err := batch.update(record); err != nil {
			return err
		}
	}
	for _, observation := range next[plan.appendFrom:] {
		record, err := sqliteRuntimeObservationRecord(profileID, observation)
		if err != nil {
			return err
		}
		lastOrdinal++
		if err := batch.insert(lastOrdinal, record); err != nil {
			return err
		}
	}
	return nil
}

func sqliteRuntimeMetricRecords(
	profileID string,
	samples []model.MetricSample,
) ([]runtimeHistorySQLiteRecord, error) {
	records := make([]runtimeHistorySQLiteRecord, 0, len(samples))
	for index, sample := range samples {
		payload, err := marshalRuntimeHistoryRecord(sample)
		if err != nil {
			return nil, fmt.Errorf("runtime history: encode metric sample %q[%d]: %w", profileID, index, err)
		}
		records = append(records, runtimeHistorySQLiteRecord{
			key: runtimeHistoryRecordKey(
				profileID + "\x00" + runtimeEvidenceIdentityKey(sample.Provenance, sample.ID),
			),
			itemID:      sample.ID,
			ownerKey:    runtimeHistoryOwnerKey(sample.Provenance),
			primaryTime: sample.RecordedAt,
			payload:     payload,
		})
	}
	return records, nil
}

func sqliteRuntimeChangeRecords(
	profileID string,
	changes []model.RuntimeChange,
) ([]runtimeHistorySQLiteRecord, error) {
	records := make([]runtimeHistorySQLiteRecord, 0, len(changes))
	for index, change := range changes {
		payload, err := marshalRuntimeHistoryRecord(change)
		if err != nil {
			return nil, fmt.Errorf("runtime history: encode change %q[%d]: %w", profileID, index, err)
		}
		if change.ID == "" {
			return nil, fmt.Errorf("runtime history: change %q[%d] identity is empty", profileID, index)
		}
		records = append(records, runtimeHistorySQLiteRecord{
			key:         change.ID,
			primaryTime: change.CreatedAt,
			payload:     payload,
		})
	}
	return records, nil
}

func syncSQLiteRuntimeHistoryRecords(
	tx *sql.Tx,
	kind runtimeHistorySQLiteRecordKind,
	profileID string,
	records []runtimeHistorySQLiteRecord,
) error {
	table, keyColumn := sqliteRuntimeHistoryTable(kind)
	existing, err := loadStoredSQLiteRuntimeHistoryRecords(tx, table, keyColumn, profileID)
	if err != nil {
		return err
	}
	wanted := make(map[string]struct{}, len(records))
	incremental := true
	sawNew := false
	lastRetainedOrdinal := int64(-1)
	newRecords := 0
	for index, record := range records {
		if record.key == "" {
			return fmt.Errorf("runtime history: %s %q[%d] identity is empty", table, profileID, index)
		}
		if _, duplicate := wanted[record.key]; duplicate {
			return fmt.Errorf("runtime history: %s %q contains duplicate identity", table, profileID)
		}
		wanted[record.key] = struct{}{}
		stored, retained := existing[record.key]
		if !retained {
			sawNew = true
			newRecords++
			continue
		}
		// Stable retained records keep their sparse ordinal. Appends and head
		// evictions therefore touch only the changed rows. An insertion in the
		// middle or a reorder falls back to a bounded full collection rebalance.
		if sawNew || stored.ordinal <= lastRetainedOrdinal {
			incremental = false
		}
		lastRetainedOrdinal = stored.ordinal
	}
	if lastRetainedOrdinal > maxRuntimeHistoryOrdinal-int64(newRecords) {
		incremental = false
	}
	batch := sqliteHistoryBatch{tx: tx, kind: kind, profileID: profileID}
	defer batch.close()
	if !incremental {
		if _, err := tx.Exec(
			fmt.Sprintf("DELETE FROM %s WHERE profile_id = ?", table),
			profileID,
		); err != nil {
			return fmt.Errorf("runtime history: rebalance %s %q: %w", table, profileID, err)
		}
		for index, record := range records {
			if err := batch.insert(int64(index), record); err != nil {
				return err
			}
		}
		return nil
	}

	for key := range existing {
		if _, retained := wanted[key]; retained {
			continue
		}
		if _, err := batch.remove(key); err != nil {
			return fmt.Errorf("runtime history: delete stale %s record for %q: %w", table, profileID, err)
		}
	}
	nextOrdinal := lastRetainedOrdinal + 1
	for _, record := range records {
		stored, retained := existing[record.key]
		if retained {
			if bytes.Equal(stored.payload, record.payload) {
				continue
			}
			if err := batch.update(record); err != nil {
				return err
			}
			continue
		}
		if err := batch.insert(nextOrdinal, record); err != nil {
			return err
		}
		nextOrdinal++
	}
	return nil
}

func sqliteRuntimeHistoryTable(
	kind runtimeHistorySQLiteRecordKind,
) (table string, keyColumn string) {
	switch kind {
	case runtimeHistoryObservationRecord:
		return "runtime_history_observations", "record_key"
	case runtimeHistoryMetricRecord:
		return "runtime_history_metric_samples", "record_key"
	case runtimeHistoryChangeRecord:
		return "runtime_history_changes", "change_id"
	default:
		panic("unknown runtime history SQLite record kind")
	}
}

func loadStoredSQLiteRuntimeHistoryRecords(
	tx *sql.Tx,
	table string,
	keyColumn string,
	profileID string,
) (map[string]storedRuntimeHistorySQLiteRecord, error) {
	rows, err := tx.Query(
		fmt.Sprintf(
			"SELECT %s, ordinal, payload FROM %s WHERE profile_id = ? ORDER BY ordinal",
			keyColumn,
			table,
		),
		profileID,
	)
	if err != nil {
		return nil, fmt.Errorf("runtime history: inspect %s records for %q: %w", table, profileID, err)
	}
	defer rows.Close()
	records := make(map[string]storedRuntimeHistorySQLiteRecord)
	for rows.Next() {
		var key string
		var record storedRuntimeHistorySQLiteRecord
		if err := rows.Scan(&key, &record.ordinal, &record.payload); err != nil {
			return nil, fmt.Errorf("runtime history: scan %s record for %q: %w", table, profileID, err)
		}
		records[key] = record
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("runtime history: iterate %s records for %q: %w", table, profileID, err)
	}
	return records, nil
}

func (b *sqliteHistoryBatch) insert(ordinal int64, record runtimeHistorySQLiteRecord) error {
	var err error
	switch b.kind {
	case runtimeHistoryObservationRecord:
		_, err = b.exec(`
INSERT INTO runtime_history_observations(
    record_key, profile_id, ordinal, item_id, owner_key, observed_at, created_at, payload
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			record.key,
			b.profileID,
			ordinal,
			record.itemID,
			record.ownerKey,
			record.primaryTime,
			record.secondaryTime,
			record.payload,
		)
	case runtimeHistoryMetricRecord:
		_, err = b.exec(`
INSERT INTO runtime_history_metric_samples(
    record_key, profile_id, ordinal, item_id, owner_key, recorded_at, payload
) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			record.key,
			b.profileID,
			ordinal,
			record.itemID,
			record.ownerKey,
			record.primaryTime,
			record.payload,
		)
	case runtimeHistoryChangeRecord:
		_, err = b.exec(`
INSERT INTO runtime_history_changes(profile_id, ordinal, change_id, created_at, payload)
VALUES (?, ?, ?, ?, ?)`,
			b.profileID,
			ordinal,
			record.key,
			record.primaryTime,
			record.payload,
		)
	default:
		panic("unknown runtime history SQLite record kind")
	}
	if err != nil {
		table, _ := sqliteRuntimeHistoryTable(b.kind)
		return fmt.Errorf("runtime history: insert %s record for %q: %w", table, b.profileID, err)
	}
	return nil
}

func (b *sqliteHistoryBatch) update(record runtimeHistorySQLiteRecord) error {
	var result sql.Result
	var err error
	switch b.kind {
	case runtimeHistoryObservationRecord:
		result, err = b.exec(`
UPDATE runtime_history_observations
SET item_id = ?, owner_key = ?, observed_at = ?, created_at = ?, payload = ?
WHERE profile_id = ? AND record_key = ?`,
			record.itemID,
			record.ownerKey,
			record.primaryTime,
			record.secondaryTime,
			record.payload,
			b.profileID,
			record.key,
		)
	case runtimeHistoryMetricRecord:
		result, err = b.exec(`
UPDATE runtime_history_metric_samples
SET item_id = ?, owner_key = ?, recorded_at = ?, payload = ?
WHERE profile_id = ? AND record_key = ?`,
			record.itemID,
			record.ownerKey,
			record.primaryTime,
			record.payload,
			b.profileID,
			record.key,
		)
	case runtimeHistoryChangeRecord:
		result, err = b.exec(`
UPDATE runtime_history_changes
SET created_at = ?, payload = ?
WHERE profile_id = ? AND change_id = ?`,
			record.primaryTime,
			record.payload,
			b.profileID,
			record.key,
		)
	default:
		panic("unknown runtime history SQLite record kind")
	}
	table, _ := sqliteRuntimeHistoryTable(b.kind)
	if err != nil {
		return fmt.Errorf("runtime history: update %s record for %q: %w", table, b.profileID, err)
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		return fmt.Errorf("runtime history: update %s record for %q: affected %d rows: %v", table, b.profileID, rows, err)
	}
	return nil
}

func marshalRuntimeHistoryRecord(value any) ([]byte, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(payload) > maxRuntimeHistoryRecordPayloadBytes {
		return nil, fmt.Errorf("record exceeds capacity")
	}
	return payload, nil
}

func runtimeHistoryRecordKey(identity string) string {
	digest := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(digest[:])
}

func runtimeHistoryOwnerKey(provenance *model.RuntimeEvidenceProvenance) string {
	if provenance == nil {
		return runtimeHistoryRecordKey("unscoped")
	}
	return runtimeHistoryRecordKey(strings.Join([]string{
		provenance.ProfileID,
		provenance.TunnelSession.OpaqueID,
		fmt.Sprint(provenance.TunnelSession.Generation),
		fmt.Sprint(provenance.TunnelSession.Revision),
		fmt.Sprint(provenance.TunnelSession.UpdatedUnixMS),
		runtimeEvidenceArtifactKey(provenance.TunnelArtifact),
		provenance.TunnelArtifact.SourceStateVersion.Lineage,
		fmt.Sprint(provenance.TunnelArtifact.SourceStateVersion.Generation),
		fmt.Sprint(provenance.TunnelArtifact.SmartRouting),
	}, "\x00"))
}

func loadRuntimeHistoryObservationRows(
	queryer sqliteQueryer,
	profiles map[string]runtimeHistoryProfile,
) error {
	rows, err := queryer.Query(`
SELECT profile_id, payload
FROM runtime_history_observations
ORDER BY profile_id, ordinal`)
	if err != nil {
		return fmt.Errorf("runtime history: list observations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var profileID string
		var payload []byte
		if err := rows.Scan(&profileID, &payload); err != nil {
			return fmt.Errorf("runtime history: scan observation: %w", err)
		}
		profile, exists := profiles[profileID]
		if !exists {
			return fmt.Errorf("runtime history: observation references missing profile %q", profileID)
		}
		var observation model.RuntimeObservation
		if err := decodeRuntimeHistoryRecord(payload, &observation); err != nil {
			return fmt.Errorf("runtime history: decode observation: %w", err)
		}
		if err := model.ValidateRuntimeTransfer(observation); err != nil {
			return fmt.Errorf("runtime history: invalid observation transfer: %w", err)
		}
		profile.Observations = append(profile.Observations, observation)
		profiles[profileID] = profile
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("runtime history: iterate observations: %w", err)
	}
	return nil
}

func loadRuntimeHistoryMetricRows(
	queryer sqliteQueryer,
	profiles map[string]runtimeHistoryProfile,
) error {
	rows, err := queryer.Query(`
SELECT profile_id, payload
FROM runtime_history_metric_samples
ORDER BY profile_id, ordinal`)
	if err != nil {
		return fmt.Errorf("runtime history: list metric samples: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var profileID string
		var payload []byte
		if err := rows.Scan(&profileID, &payload); err != nil {
			return fmt.Errorf("runtime history: scan metric sample: %w", err)
		}
		profile, exists := profiles[profileID]
		if !exists {
			return fmt.Errorf("runtime history: metric sample references missing profile %q", profileID)
		}
		var sample model.MetricSample
		if err := decodeRuntimeHistoryRecord(payload, &sample); err != nil {
			return fmt.Errorf("runtime history: decode metric sample: %w", err)
		}
		profile.MetricSamples = append(profile.MetricSamples, sample)
		profiles[profileID] = profile
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("runtime history: iterate metric samples: %w", err)
	}
	return nil
}

func loadRuntimeHistoryChangeRows(
	queryer sqliteQueryer,
	profiles map[string]runtimeHistoryProfile,
) error {
	rows, err := queryer.Query(`
SELECT profile_id, payload
FROM runtime_history_changes
ORDER BY profile_id, ordinal`)
	if err != nil {
		return fmt.Errorf("runtime history: list changes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var profileID string
		var payload []byte
		if err := rows.Scan(&profileID, &payload); err != nil {
			return fmt.Errorf("runtime history: scan change: %w", err)
		}
		profile, exists := profiles[profileID]
		if !exists {
			return fmt.Errorf("runtime history: change references missing profile %q", profileID)
		}
		var change model.RuntimeChange
		if err := decodeRuntimeHistoryRecord(payload, &change); err != nil {
			return fmt.Errorf("runtime history: decode change: %w", err)
		}
		profile.RuntimeChanges = append(profile.RuntimeChanges, change)
		profiles[profileID] = profile
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("runtime history: iterate changes: %w", err)
	}
	return nil
}

func decodeRuntimeHistoryRecord(payload []byte, target any) error {
	if len(payload) == 0 || len(payload) > maxRuntimeHistoryRecordPayloadBytes {
		return fmt.Errorf("record payload size is invalid")
	}
	return decodeStrictJSON(payload, target)
}

func (store *sqliteRuntimeHistoryStore) validateDatabaseSize() error {
	info, err := os.Stat(store.path)
	if err != nil {
		return fmt.Errorf("runtime history: stat database: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxCoreStateDatabaseBytes {
		return fmt.Errorf("core state: database exceeds capacity")
	}
	return nil
}
