package appservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreStateTombstoneRejectsMissingDatabaseWithoutRecreatingIt(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	tombstonePath := filepath.Join(dataDir, stateFileName)
	tombstoneBefore, err := os.ReadFile(tombstonePath)
	if err != nil {
		t.Fatalf("read Core state tombstone: %v", err)
	}
	databasePath := filepath.Join(dataDir, runtimeHistoryDatabaseName)
	if err := newServiceWithStore(store).Close(); err != nil {
		t.Fatalf("close Core store: %v", err)
	}
	if err := os.Remove(databasePath); err != nil {
		t.Fatalf("remove Core database fixture: %v", err)
	}

	if _, err := newFileStore(dataDir); err == nil ||
		!strings.Contains(err.Error(), "database is missing after schema-13 installation") {
		t.Fatalf("missing Core database error = %v", err)
	}
	if _, err := os.Stat(databasePath); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("failed-open path recreated Core database: %v", err)
	}
	assertFileContentForTest(t, tombstonePath, tombstoneBefore)
}

func TestCoreStateTombstoneRejectsDatabaseIdentitySwap(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	if err := newServiceWithStore(store).Close(); err != nil {
		t.Fatalf("close Core store: %v", err)
	}
	forged := coreStateTombstone{
		SchemaVersion: coreStateSQLiteStorageSchema,
		Storage:       coreStateTombstoneStorage,
		DatabaseID:    "runtime_history_33333333333333333333333333333333",
	}
	raw, err := json.Marshal(forged)
	if err != nil {
		t.Fatalf("encode forged Core tombstone: %v", err)
	}
	if err := atomicWriteFile(
		filepath.Join(dataDir, stateFileName),
		append(raw, '\n'),
		0o600,
	); err != nil {
		t.Fatalf("install forged Core tombstone: %v", err)
	}

	if _, err := newFileStore(dataDir); err == nil ||
		!strings.Contains(err.Error(), "tombstone names a different database") {
		t.Fatalf("Core database identity swap error = %v", err)
	}
}

func TestInspectCoreStateTombstoneClassifiesWitnessInputs(t *testing.T) {
	validDatabaseID := "runtime_history_33333333333333333333333333333333"
	for _, tc := range []struct {
		name      string
		raw       string
		wantNil   bool
		wantError string
	}{
		{name: "empty", raw: "", wantNil: true},
		{name: "invalid json", raw: "{", wantNil: true},
		{name: "missing schema", raw: `{"storage":"core_sqlite"}`, wantNil: true},
		{name: "legacy schema", raw: `{"schema_version":11}`, wantNil: true},
		{name: "schema 12 migration witness", raw: `{"schema_version":12}`, wantNil: true},
		{name: "future schema", raw: fmt.Sprintf(`{"schema_version":%d}`, coreStateSQLiteStorageSchema+1), wantError: "unsupported future schema"},
		{
			name:      "unknown field",
			raw:       `{"schema_version":13,"storage":"core_sqlite","database_id":"` + validDatabaseID + `","extra":true}`,
			wantError: "not a valid Core state tombstone",
		},
		{
			name:      "wrong storage",
			raw:       `{"schema_version":13,"storage":"json","database_id":"` + validDatabaseID + `"}`,
			wantError: "storage is invalid",
		},
		{
			name:      "invalid database identity",
			raw:       `{"schema_version":13,"storage":"core_sqlite","database_id":"invalid"}`,
			wantError: "runtime history",
		},
		{
			name: "valid",
			raw:  `{"schema_version":13,"storage":"core_sqlite","database_id":"` + validDatabaseID + `"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dataDir, stateFileName), []byte(tc.raw), 0o644); err != nil {
				t.Fatalf("write witness fixture: %v", err)
			}
			got, err := inspectCoreStateTombstone(dataDir)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("inspect error = %v, want %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("inspect witness: %v", err)
			}
			if tc.wantNil {
				if got != nil {
					t.Fatalf("legacy input classified as witness: %#v", got)
				}
				return
			}
			if got == nil || got.DatabaseID != validDatabaseID {
				t.Fatalf("valid witness = %#v", got)
			}
			info, err := os.Stat(filepath.Join(dataDir, stateFileName))
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("secured witness mode = %v error %v", info, err)
			}
		})
	}
}

func TestCoreStateTombstoneRejectsNonRegularWitnessAndPreviousDirectory(t *testing.T) {
	t.Run("witness symlink", func(t *testing.T) {
		dataDir := t.TempDir()
		target := filepath.Join(dataDir, "target")
		if err := os.WriteFile(target, []byte(`{"schema_version":12}`), 0o600); err != nil {
			t.Fatalf("write symlink target: %v", err)
		}
		if err := os.Symlink(target, filepath.Join(dataDir, stateFileName)); err != nil {
			t.Fatalf("create witness symlink: %v", err)
		}
		if _, err := inspectCoreStateTombstone(dataDir); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("symlink witness error = %v", err)
		}
	})

	t.Run("previous directory", func(t *testing.T) {
		dataDir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dataDir, stateFileName)+".prev", 0o700); err != nil {
			t.Fatalf("create previous directory: %v", err)
		}
		if err := ensureCoreStateTombstone(dataDir, mustRuntimeHistoryReferenceForTest(t), nil); err == nil ||
			!strings.Contains(err.Error(), "previous snapshot is a directory") {
			t.Fatalf("previous directory error = %v", err)
		}
	})
}
