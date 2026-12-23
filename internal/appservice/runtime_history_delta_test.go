package appservice

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
	"github.com/seanbao/netpilot/internal/model"
)

func TestSQLiteCoreObservationDeltaKeepsOrderAndRollsBackExactPredecessor(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, plan := runtimeTargetTestService(t, store)
	profileID := plan.ProfileID
	_, _, _, owner, now := runtimeObservationPageFixture(t)
	owner.ProfileID = profileID
	owner.TunnelArtifact.SourceStateVersion = store.versionLocked()
	previous := runtimeObservationPageRecords(owner, now, maxObservations)
	save := func(rows []model.RuntimeObservation) error {
		store.mu.Lock()
		defer store.mu.Unlock()
		return store.mutateAndSaveLocked(func() { store.state.Observations[profileID] = rows })
	}
	if err := save(previous); err != nil {
		t.Fatal(err)
	}
	beforeVersion := store.versionLocked()
	next := append(cloneStateSlice(previous[1:10]), previous[11:]...)
	next[5].UploadBytes += 17
	appended := previous[0]
	appended.ID = "new-terminal"
	moved := previous[10]
	moved.DownloadBytes += 19
	next = append(next, appended, moved)
	db := store.coreState.history.db
	if _, err := db.Exec(`
CREATE TRIGGER fail_observation_delta BEFORE INSERT ON runtime_history_observations
WHEN new.item_id = 'page-observation-0010'
BEGIN SELECT RAISE(ABORT, 'injected observation write'); END`); err != nil {
		t.Fatal(err)
	}
	if err := save(next); err == nil {
		t.Fatal("partial history write was committed")
	}
	assertCoreObservationHistory(t, store, profileID, beforeVersion, previous)
	if _, err := db.Exec("DROP TRIGGER fail_observation_delta"); err != nil {
		t.Fatal(err)
	}
	var rowWrites, payloadReads, tailReads int
	setObservationSQLiteTrace(t, db, func(statement string) {
		if !strings.Contains(statement, "runtime_history_observations") {
			return
		}
		switch {
		case strings.HasPrefix(statement, "SELECT") && strings.Contains(statement, "payload"):
			payloadReads++
		case strings.HasPrefix(statement, "SELECT") && strings.Contains(statement, "ORDER BY ordinal DESC LIMIT 1"):
			tailReads++
		case strings.HasPrefix(statement, "INSERT"), strings.HasPrefix(statement, "UPDATE"), strings.HasPrefix(statement, "DELETE"):
			rowWrites++
		}
	})
	if err := save(next); err != nil {
		t.Fatal(err)
	}
	setObservationSQLiteTrace(t, db, nil)
	if rowWrites != 5 || payloadReads != 0 || tailReads != 1 {
		t.Fatalf("observation reconciliation issued %d writes, %d payload reads, %d tail reads", rowWrites, payloadReads, tailReads)
	}
	committed := beforeVersion
	committed.Generation++
	assertCoreObservationHistory(t, store, profileID, committed, next)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = newServiceWithStore(reopened).Close() })
	assertCoreObservationHistory(t, reopened, profileID, committed, next)
}

func assertCoreObservationHistory(t *testing.T, store *stateStore, profileID string, version model.StateVersion, observations []model.RuntimeObservation) {
	t.Helper()
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.version != version || store.versionLocked() != version ||
		!reflect.DeepEqual(loaded.state.Observations[profileID], observations) ||
		!reflect.DeepEqual(store.state.Observations[profileID], observations) {
		t.Fatalf("observation state differs at version %v (want %v)", loaded.version, version)
	}
}

func setObservationSQLiteTrace(t *testing.T, db *sql.DB, onStatement func(string)) {
	t.Helper()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Raw(func(connection any) error {
		native := connection.(driver.Conn).Raw()
		if onStatement == nil {
			return native.Trace(0, nil)
		}
		return native.Trace(sqlite3.TRACE_STMT, func(_ sqlite3.TraceEvent, stmt, _ any) error {
			onStatement(strings.TrimSpace(stmt.(*sqlite3.Stmt).SQL()))
			return nil
		})
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteRuntimeObservationDeltaFallsBackAtOrdinalExhaustion(t *testing.T) {
	_, profileID, version, owner, now := runtimeObservationPageFixture(t)
	initial := runtimeObservationPageRecords(owner, now, 3)
	store, err := newSQLiteRuntimeHistoryStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	reference := mustRuntimeHistoryReferenceForTest(t)
	if err := store.Initialize(reference, observationTestSnapshot(profileID, initial), version); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE runtime_history_observations SET ordinal=? WHERE ordinal=2", maxRuntimeHistoryOrdinal); err != nil {
		t.Fatal(err)
	}
	next := runtimeObservationPageRecords(owner, now, 4)
	version.Generation++
	if err := store.Commit(reference, observationTestDelta(profileID, next, initial, true), version); err != nil {
		t.Fatal(err)
	}
	loaded, recoveredVersion, err := store.Load(reference)
	if err != nil || recoveredVersion != version || !reflect.DeepEqual(loaded, observationTestSnapshot(profileID, next)) {
		t.Fatalf("ordinal compaction lost observation or version: %v, %v", recoveredVersion, err)
	}
	var highest int
	if err := store.db.QueryRow("SELECT MAX(ordinal) FROM runtime_history_observations").Scan(&highest); err != nil || highest != 3 {
		t.Fatalf("compacted maximum ordinal = %d, %v", highest, err)
	}
}

func observationTestSnapshot(profileID string, rows []model.RuntimeObservation) runtimeHistorySnapshot {
	return runtimeHistorySnapshot{Profiles: map[string]runtimeHistoryProfile{
		profileID: {Observations: rows},
	}}
}

func observationTestDelta(profileID string, rows, previous []model.RuntimeObservation, indexed bool) runtimeHistoryDelta {
	delta := runtimeHistoryDelta{
		Profiles:      map[string]*runtimeHistoryProfile{profileID: {Observations: rows}},
		ChangedFields: map[string]runtimeHistoryProfileFields{profileID: runtimeHistoryObservationsChanged},
	}
	if indexed {
		delta.ObservationBaselines = map[string][]model.RuntimeObservation{profileID: previous}
	}
	return delta
}

func BenchmarkSQLiteRuntimeObservationReconcile1000(b *testing.B) {
	for _, indexed := range []bool{false, true} {
		name := "FullScanReorder"
		if indexed {
			name = "IndexedTailRelocation"
		}
		b.Run(name, func(b *testing.B) {
			const profileID = "bench-runtime-observations"
			version := model.StateVersion{Lineage: model.StateLineagePrefix + strings.Repeat("a", 32), Generation: 1}
			owner := model.RuntimeEvidenceOwner{
				ProfileID: profileID,
				TunnelSession: model.RuntimeEvidenceTunnelSession{
					OpaqueID: runtimeEvidenceSessionIDForTest, Generation: 1, Revision: 1, UpdatedUnixMS: 1_735_689_600_000,
				},
				TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{
					ConfigSHA256: runtimeEvidenceArtifactForTest, SourceStateVersion: version,
				},
			}
			before := runtimeObservationPageRecords(owner, time.Unix(1_735_689_600, 0), maxObservations)
			after := cloneStateSlice(before)
			after[500].DownloadBytes++
			after[998], after[999] = after[999], after[998]
			store, err := newSQLiteRuntimeHistoryStore(b.TempDir())
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = store.Close() })
			reference, err := newRuntimeHistoryReference()
			if err != nil {
				b.Fatal(err)
			}
			if err := store.Initialize(reference, observationTestSnapshot(profileID, before), version); err != nil {
				b.Fatal(err)
			}
			deltas := [...]runtimeHistoryDelta{
				observationTestDelta(profileID, after, before, indexed),
				observationTestDelta(profileID, before, after, indexed),
			}
			var changesBefore, changesAfter int64
			if err := store.db.QueryRow("SELECT total_changes()").Scan(&changesBefore); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				version.Generation++
				if err := store.Commit(reference, deltas[i%len(deltas)], version); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			if err := store.db.QueryRow("SELECT total_changes()").Scan(&changesAfter); err != nil {
				b.Fatal(err)
			}
			b.ReportMetric(float64(changesAfter-changesBefore)/float64(b.N), "SQLite-changes/op")
			payloadReads := 0.0
			if !indexed {
				payloadReads = maxObservations
			}
			b.ReportMetric(payloadReads, "payload-rows-read/op")
		})
	}
}

// The authorizer runs when SQLite compiles each statement. The number of
// preparations must not grow with a burst, nor can a later transaction use
// the preceding transaction's statements. Check both reconciliation paths.
func TestSQLiteObservationBatchPreparesOncePerOperation(t *testing.T) {
	_, profileID, version, owner, now := runtimeObservationPageFixture(t)
	all := runtimeObservationPageRecords(owner, now, 48)
	previous := all[:32]
	store, err := newSQLiteRuntimeHistoryStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ref := mustRuntimeHistoryReferenceForTest(t)
	if err := store.Initialize(ref, observationTestSnapshot(profileID, previous), version); err != nil {
		t.Fatal(err)
	}
	var inserts, updates, deletes int
	conn, err := store.db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	err = conn.Raw(func(c any) error {
		return c.(driver.Conn).Raw().SetAuthorizer(func(op sqlite3.AuthorizerActionCode, table, column, _, _ string) sqlite3.AuthorizerReturnCode {
			if table == "runtime_history_observations" {
				switch op {
				case sqlite3.AUTH_INSERT:
					inserts++
				case sqlite3.AUTH_UPDATE:
					if column == "payload" {
						updates++
					}
				case sqlite3.AUTH_DELETE:
					deletes++
				}
			}
			return sqlite3.AUTH_OK
		})
	})
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	for i, indexed := range []bool{true, false} {
		inserts, updates, deletes = 0, 0, 0
		next := cloneStateSlice(all[8*(i+1) : 8*(i+1)+32])
		for j := range next {
			next[j].DownloadBytes += int64(i + 1)
		}
		version.Generation++
		if err := store.Commit(ref, observationTestDelta(profileID, next, previous, indexed), version); err != nil {
			t.Fatal(err)
		}
		if inserts != 1 || updates != 1 || deletes != 1 {
			t.Errorf("indexed=%t prepared insert/update/delete = %d/%d/%d", indexed, inserts, updates, deletes)
		}
		loaded, got, err := store.Load(ref)
		if err != nil || got != version || !reflect.DeepEqual(loaded, observationTestSnapshot(profileID, next)) {
			t.Fatalf("indexed=%t history changed after batch, version=%v err=%v", indexed, got, err)
		}
		previous = next
	}
}
