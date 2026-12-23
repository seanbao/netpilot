package appservice

import (
	"bytes"
	"context"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

type transferRetirementTestReader struct {
	RuntimeCatalogReader
	receipts []routing.RouteTransferPathRetirement
}

func (r *transferRetirementTestReader) ReadRuntimeTransferPathRetirements(context.Context, RuntimeCatalogPublication) ([]routing.RouteTransferPathRetirement, error) {
	return r.receipts, nil
}

func TestTransferPathRetirementPersistsAndReadsWithoutNewTrial(t *testing.T) {
	currentScopedPathRetirementPersistsAndReads(t)
}

func TestTransferPathSchema22And23MigrationIsAtomicAndPreservesPayload(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := newOldSchema21StorageCohort(t, store)
	defer svc.Close()
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before, after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	for _, priorSchema := range []int{22, 23} {
		for _, fail := range []bool{true, false} {
			preparePreEnhancementMigrationFixture(t, db)
			if _, err := db.Exec("UPDATE core_state_meta SET state_schema=? WHERE singleton=1", priorSchema); err != nil {
				t.Fatal(err)
			}
			if fail {
				if _, err := db.Exec("CREATE TRIGGER fail_path_migration BEFORE UPDATE ON core_state_meta BEGIN SELECT RAISE(ABORT,'injected migration failure'); END"); err != nil {
					t.Fatal(err)
				}
			}
			loaded, err := store.coreState.Load()
			if fail && err == nil || !fail && err != nil {
				t.Fatal("migration outcome", err)
			}
			var schema int
			if err := db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton=1").Scan(&schema); err != nil {
				t.Fatal(err)
			}
			want := coreStateSQLiteStorageSchema
			if fail {
				want = priorSchema
			}
			if schema != want {
				t.Fatal("migration was not atomic", schema)
			}
			if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
				t.Fatal(err)
			}
			if fail && !bytes.Equal(before, after) || !fail && (!bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.version != store.versionLocked()) {
				t.Fatal("migration rewrote payload or lineage")
			}
			if fail {
				if _, err := db.Exec("DROP TRIGGER fail_path_migration"); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
