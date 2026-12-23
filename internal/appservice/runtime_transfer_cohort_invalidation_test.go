package appservice

import (
	"bytes"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func laterCohortProgress(raw model.RuntimeObservation, rate int64) model.RuntimeObservation {
	last := raw.Transfer.Windows[len(raw.Transfer.Windows)-1]
	raw.Transfer = model.CloneRuntimeTransferObservation(raw.Transfer)
	raw.Transfer.Windows = nil
	for i := int64(0); i < 3; i++ {
		raw.Transfer.Windows = append(raw.Transfer.Windows, model.RuntimeTransferWindow{
			Sequence: last.Sequence + i + 1, StartedUnixNS: last.ObservedUnixNS + i*1_000_000_000,
			ObservedUnixNS: last.ObservedUnixNS + (i+1)*1_000_000_000, ElapsedNS: 1_000_000_000,
			UploadStartBytes: last.UploadEndBytes, UploadEndBytes: last.UploadEndBytes,
			DownloadStartBytes: last.DownloadEndBytes + i*rate, DownloadEndBytes: last.DownloadEndBytes + (i+1)*rate,
		})
	}
	raw.DownloadBytes = raw.Transfer.Windows[2].DownloadEndBytes
	raw.ObservedAt = raw.Transfer.Windows[2].ObservedUnixNS / 1_000_000_000
	return raw
}

func reportLaterCohortProgress(t *testing.T, svc *Service, raw model.RuntimeObservation) {
	t.Helper()
	time.Sleep(time.Until(time.Unix(0, raw.Transfer.Windows[len(raw.Transfer.Windows)-1].ObservedUnixNS)) + 5*time.Millisecond)
	reportTargetTransferFixture(t, svc, raw, false)
}

func TestTransferCohortContraryProgressWithdrawsWithoutRewritingOrRestartRevival(t *testing.T) {
	currentScopedCohortContraryAndRestart(t)
}

func TestTransferCohortContradictionDuringCollectionAndWitnessValidation(t *testing.T) {
	currentScopedCohortCollectionWitness(t)
}

func TestTransferCohortIdleDoesNotWithdrawAndCommitFailureDoesNotPublish(t *testing.T) {
	currentScopedCohortIdleAndAtomicFailure(t)
}

func TestTransferCohortSchema26MigrationPreservesExactPayload(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, _, _, _, _ := catalogTransferSamples(t, store, 0, false, nil)
	defer svc.Close()
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before, after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema=26 WHERE singleton=1"); err != nil {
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
	if schema != coreStateSQLiteStorageSchema || !bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.version != store.versionLocked() {
		t.Fatal("migration altered payload or lineage")
	}
}

func TestTransferCohortContradictionWithdrawsAnIncompleteTrial(t *testing.T) {
	currentScopedCohortIncomplete(t)
}

func TestTransferCohortLateProgressCannotRenewExpiredAdmission(t *testing.T) {
	currentScopedCohortExpiredAdmission(t)
}
