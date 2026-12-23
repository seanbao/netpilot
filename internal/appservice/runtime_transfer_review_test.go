package appservice

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func reviewedTransferReport(t *testing.T, svc *Service, req RuntimeCatalogPlanRequest, plans RuntimeCatalogPlanResult, row uint32, path routing.BoundPathRef, n, scale int, windowsFirst bool) model.RuntimeObservation {
	t.Helper()
	event := runtimeCatalogTestEvent(t, plans, row, plans.TargetPlans[0].Binding.TargetIdentity.Value, runtimeTargetPathName(path), strings.Repeat("d", 32)+fmt.Sprintf(":%d", n), "returned_connection", time.Now().UnixMilli())
	event.DestinationIP = "198.51.100.1"
	event.AdapterChain = []string{"DIRECT"}
	if path.Type != routing.PathTypeDirect {
		event.AdapterChain, event.ActualAdapter = []string{"node-a", "AUTO"}, "node-a"
	}
	admit := func() {
		time.Sleep(time.Until(time.Unix(0, event.ObservedUnixNS)))
		if r := runtimeCatalogTestReport(t, svc, req, time.Now().UnixMilli(), event); r.AcceptedCount != 1 {
			t.Fatal("review admission", r)
		}
	}
	if !windowsFirst {
		admit()
	}
	raw := catalogTransferRaw(event, req.ProfileID, 3)
	raw.Destination = event.DestinationIP + ":443"
	for i := range raw.Transfer.Windows {
		raw.Transfer.Windows[i].DownloadStartBytes *= int64(scale)
		raw.Transfer.Windows[i].DownloadEndBytes *= int64(scale)
	}
	raw.DownloadBytes *= int64(scale)
	time.Sleep(time.Until(time.Unix(0, raw.Transfer.Windows[2].ObservedUnixNS)) + 10*time.Millisecond)
	if windowsFirst {
		before := cloneRuntimeTargetLearning(svc.stateStore().state.RuntimeTargetLearning)
		reportTargetTransferFixture(t, svc, raw, false)
		if !reflect.DeepEqual(before.TransferDecisions, svc.stateStore().state.RuntimeTargetLearning.TransferDecisions) {
			t.Fatal("unadmitted raw review changed decision")
		}
		admit()
	}
	return raw
}

func TestTransferReviewConsecutiveRateReversalRetiresPreference(t *testing.T) {
	currentScopedReviewConsecutiveRateReversal(t)
}

func TestTransferReviewWriteFailureCannotReturnCachedPreference(t *testing.T) {
	currentScopedReviewWriteFailure(t)
}

func TestTransferReviewSchema21MigrationPreservesCohort(t *testing.T) {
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
	for _, fail := range []bool{true, false} {
		preparePreEnhancementMigrationFixture(t, db)
		if _, err := db.Exec("UPDATE core_state_meta SET state_schema=21 WHERE singleton=1"); err != nil {
			t.Fatal(err)
		}
		if fail {
			if _, err := db.Exec("CREATE TRIGGER fail_review_migration BEFORE UPDATE ON core_state_meta BEGIN SELECT RAISE(ABORT,'injected migration failure'); END"); err != nil {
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
			want = 21
		}
		if schema != want {
			t.Fatal("migration was not atomic", schema)
		}
		if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
			t.Fatal(err)
		}
		if fail && !bytes.Equal(before, after) || !fail && (!bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.version != store.versionLocked()) {
			t.Fatal("migration rewrote original cohort or lineage")
		}
		if fail {
			if _, err := db.Exec("DROP TRIGGER fail_review_migration"); err != nil {
				t.Fatal(err)
			}
		}
	}
}
