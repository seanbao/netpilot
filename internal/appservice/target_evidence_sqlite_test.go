package appservice

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Generate both inline projections with the actual schema-32 codec and an
// independent installation witness. Include active and saved rows, one
// shared with the predecessor, so loss of either generation is visible.
func inlineEvidenceStore(t *testing.T) (string, stateFile, stateFile) {
	t.Helper()
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	defer svc.Close()
	for _, host := range []string{"first.example", "second.example", "third.example"} {
		q.Target.Identity.Value = host
		enhancementLearningIngest(t, l, lease, q, clock, "old:"+host, q.Candidates[1].Identity, "two_way", "")
	}
	previous := cloneStateFile(store.state)
	req := RuntimeEnhancementTargetCacheRequest{ProfileID: lease.Binding().ProfileID, Target: &q.Target.Identity, NowUnixMS: clock.Add(10)}
	if cleared, err := svc.ClearRuntimeEnhancementTargetCache(t.Context(), req); err != nil || cleared.AffectedTargets != 1 {
		t.Fatal(cleared, err)
	}
	current := cloneStateFile(store.state)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	old, err := encodeCoreBusinessState(previous)
	if err != nil {
		t.Fatal(err)
	}
	data, err := encodeCoreBusinessState(current)
	if err != nil {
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
	if _, err := tx.Exec("UPDATE core_business_state SET payload=?", data); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("UPDATE core_state_recovery SET business_payload=?", old); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("DROP TABLE core_target_evidence;UPDATE core_state_meta SET state_schema=32;PRAGMA user_version=7"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	witness := coreStateTombstone{SchemaVersion: 32, Storage: coreStateTombstoneStorage, DatabaseID: current.RuntimeHistoryRef.DatabaseID}
	b, _ := json.Marshal(witness)
	if err := os.WriteFile(filepath.Join(dir, stateFileName), b, 0600); err != nil {
		t.Fatal(err)
	}
	return dir, current, previous
}

func TestScopedEvidenceSQLiteUpgradeBothGenerationsAndRecovery(t *testing.T) {
	dir, current, previous := inlineEvidenceStore(t)
	db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int64
	if err := db.QueryRow("SELECT generation FROM core_state_meta").Scan(&version); err != nil {
		t.Fatal(err)
	}
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	defer svc.Close()
	if !reflect.DeepEqual(current.RuntimeScopedTargetCache, store.state.RuntimeScopedTargetCache) ||
		!reflect.DeepEqual(current.EnhancementGrants, store.state.EnhancementGrants) || !reflect.DeepEqual(current.MutationJournal, store.state.MutationJournal) ||
		store.version.Generation != uint64(version) || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("changed predecessor, version or live authorization")
	}
	recovery, err := store.coreState.LoadRecovery()
	if err != nil || !reflect.DeepEqual(previous.RuntimeScopedTargetCache, recovery.state.RuntimeScopedTargetCache) {
		t.Fatal("lost predecessor", err)
	}
	var n, logical, physical int
	if err := db.QueryRow("SELECT count(*),(SELECT state_schema FROM core_state_meta),(SELECT user_version FROM pragma_user_version) FROM core_target_evidence").Scan(&n, &logical, &physical); err != nil || n != 3 || logical != 33 || physical != runtimeHistoryDatabaseSchemaVersion {
		t.Fatal("shared rows or schema", n, logical, physical, err)
	}
	if w, err := inspectCoreStateTombstone(dir); err != nil || w.SchemaVersion != 33 {
		t.Fatal("installation witness", err)
	}
	saved := current.RuntimeScopedTargetCache.Saved
	got, err := svc.RestoreRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: saved.ProfileID, SnapshotID: saved.ID, NowUnixMS: current.RuntimeScopedTargetCache.ObservedAtUnixMS + 1})
	if err != nil || got.AffectedTargets != 1 {
		t.Fatal("undo after upgrade", err, got)
	}
	for _, e := range store.scopedEnhancementLearning.view.Load().entries {
		if e.nativeAuthenticated || e.transferAuthenticated || e.trial != nil || e.quiet != nil || e.shortOffer != nil {
			t.Fatal("reconstructed private authorization")
		}
	}
	loaded, err := store.coreState.Load()
	if err != nil || !reflect.DeepEqual(loaded.state.RuntimeScopedTargetCache, store.state.RuntimeScopedTargetCache) {
		t.Fatal("durable undo differs", err)
	}
}

func TestScopedEvidenceSQLiteUpgradeRollsBackTogether(t *testing.T) {
	for _, phase := range []string{"metadata", "recovery", "malformed"} {
		t.Run(phase, func(t *testing.T) {
			dir, _, _ := inlineEvidenceStore(t)
			db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			switch phase {
			case "metadata":
				_, err = db.Exec("CREATE TRIGGER abort_migration BEFORE UPDATE OF state_schema ON core_state_meta BEGIN SELECT RAISE(ABORT,'stop migration'); END")
			case "recovery":
				_, err = db.Exec("CREATE TRIGGER abort_recovery BEFORE UPDATE ON core_state_recovery BEGIN SELECT RAISE(ABORT,'stop recovery'); END")
			case "malformed":
				_, err = db.Exec("UPDATE core_state_recovery SET business_payload=x'7b7d'")
			}
			if err != nil {
				t.Fatal(err)
			}
			_, initial, old := readEnhancementSchemaRows(t, dir)
			if opened, err := newFileStore(dir); err == nil {
				newServiceWithStore(opened).Close()
				t.Fatal("accepted incomplete upgrade")
			}
			schema, got, prev := readEnhancementSchemaRows(t, dir)
			var physical, tables int
			if err := db.QueryRow("SELECT user_version,(SELECT count(*) FROM sqlite_master WHERE name='core_target_evidence') FROM pragma_user_version").Scan(&physical, &tables); err != nil {
				t.Fatal(err)
			}
			w, err := inspectCoreStateTombstone(dir)
			if err != nil || w.SchemaVersion != 32 || schema != 32 || physical != 7 || tables != 0 || !bytes.Equal(initial, got) || !bytes.Equal(old, prev) {
				t.Fatal("partially installed migration", err, schema, physical, tables)
			}
		})
	}
}

func TestScopedEvidenceSQLiteUpdatesOnlyDeltaAndRetainsOnePredecessor(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	defer svc.Close()
	for i := range 4 {
		q.Target.Identity.Value = fmt.Sprintf("stable-%d.example", i)
		enhancementLearningIngest(t, l, lease, q, clock, fmt.Sprintf("start:%d", i), q.Candidates[0].Identity, "two_way", "")
	}
	db := store.coreState.history.db
	if _, err := db.Exec(`CREATE TEMP TABLE writes(kind TEXT);
        CREATE TEMP TRIGGER see_inserts AFTER INSERT ON core_target_evidence BEGIN INSERT INTO writes VALUES ('i'); END;
        CREATE TEMP TRIGGER see_updates AFTER UPDATE ON core_target_evidence BEGIN INSERT INTO writes VALUES ('u'); END;
        CREATE TEMP TRIGGER see_deletes AFTER DELETE ON core_target_evidence BEGIN INSERT INTO writes VALUES ('d'); END;`); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		before := cloneScopedCacheState(store.state.RuntimeScopedTargetCache)
		enhancementLearningIngest(t, l, lease, q, clock, fmt.Sprintf("next:%d", i), q.Candidates[0].Identity, "two_way", "")
		var all, ins, del, updates int
		if err := db.QueryRow("SELECT (SELECT count(*) FROM core_target_evidence),SUM(kind='i'),SUM(kind='d'),SUM(kind='u') FROM writes").Scan(&all, &ins, &del, &updates); err != nil || all != 5 || ins != i+1 || del != i || updates != 0 {
			t.Fatal("rewrote unaffected entries or retained orphans", all, ins, del, updates, err)
		}
		old, err := store.coreState.LoadRecovery()
		if err != nil || !reflect.DeepEqual(old.state.RuntimeScopedTargetCache, before) {
			t.Fatal("incorrect recovery image", err)
		}
	}
}

func TestScopedEvidenceSQLiteDamagedRowCannotCommitOrMintHealth(t *testing.T) {
	for _, damage := range []string{"missing", "payload", "missing-table"} {
		t.Run(damage, func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
			defer svc.Close()
			enhancementLearningIngest(t, l, lease, q, clock, "original", q.Candidates[0].Identity, "two_way", "")
			before, version := l.private.cache.view.Load(), store.version
			db := store.coreState.history.db
			query := map[string]string{"missing": "DELETE FROM core_target_evidence", "payload": "UPDATE core_target_evidence SET payload=x'7b7d'", "missing-table": "DROP TABLE core_target_evidence"}[damage]
			if _, err := db.Exec(query); err != nil {
				t.Fatal(err)
			}
			if _, err := store.coreState.Load(); err == nil {
				t.Fatal("opened a damaged index")
			}
			facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "damage:1")
			w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
			if _, err := l.IngestPending(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err == nil || w.acknowledgements != 0 || l.private.cache.view.Load() != before || store.version != version {
				t.Fatal("silently repaired or acknowledged damaged evidence", err, w.acknowledgements)
			}
		})
	}
}

func TestScopedEvidenceSQLiteRejectsForgedIndexShape(t *testing.T) {
	f := newSavedCloneTestFixture(t, true, false)
	tx, err := f.store.coreState.history.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var payload []byte
	if err := tx.QueryRow("SELECT payload FROM core_business_state").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var disk sqliteBusinessProjection
	if err := json.Unmarshal(payload, &disk); err != nil || disk.Index == nil || len(disk.Index.Saved) != 1 {
		t.Fatal("missing saved index", err)
	}
	key := disk.Index.Saved[0]
	for _, bad := range []string{"inline", "missing-index", "no-cache", "orphan-saved", "oversize", "invalid-digest"} {
		copy := disk
		c := *copy.RuntimeScopedTargetCache
		copy.RuntimeScopedTargetCache = &c
		idx := *disk.Index
		copy.Index = &idx
		switch bad {
		case "inline":
			c.Entries = []runtimeEnhancementTargetCacheStoredEntry{{}}
		case "missing-index":
			copy.Index = nil
		case "no-cache":
			copy.RuntimeScopedTargetCache = nil
		case "orphan-saved":
			c.Saved = nil
		case "oversize":
			idx.Active = make([]string, maxRuntimeEnhancementTargetPairs+1)
			for i := range idx.Active {
				idx.Active[i] = key
			}
		case "invalid-digest":
			idx.Saved = []string{strings.ToUpper(key)}
		}
		encoded, err := json.Marshal(copy)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decodeSQLiteBusiness(tx, encoded); err == nil {
			t.Fatal("forged projection accepted", bad)
		}
	}
}

func TestScopedEvidenceMemoRequiresEveryPersistedField(t *testing.T) {
	base := scopedCacheFullGraphFixture().Entries[0]
	row, err := encodeScopedEntry(&base)
	if err != nil || !row.matches(&base) {
		t.Fatal("initial row did not match its canonical value", err)
	}
	n := 0
	for _, kind := range []reflect.Kind{reflect.Bool, reflect.String, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Int64, reflect.Pointer, reflect.Slice} {
		for _, path := range scopedCachePaths(reflect.ValueOf(base), kind) {
			candidate := cloneScopedCacheEntry(base)
			x := scopedCacheAt(reflect.ValueOf(&candidate).Elem(), path)
			if kind == reflect.Pointer || kind == reflect.Slice {
				x.SetZero()
			} else {
				mutateScopedCacheLeaves(x)
			}
			if row.matches(&candidate) {
				t.Fatalf("field omitted from exact match: %v (%v)", path, kind)
			}
			n++
		}
	}
	if n < 100 {
		t.Fatal("incomplete stored-graph fixture", n)
	}
	mutateScopedCacheLeaves(reflect.ValueOf(&base))
	if row.matches(&base) || !row.matches(&scopedCacheFullGraphFixture().Entries[0]) {
		t.Fatal("row memo shared mutable slices with the transaction")
	}
}

func TestScopedEvidenceMemoNeverSkipsCollectionFences(t *testing.T) {
	f := newSavedCloneTestFixture(t, true, false)
	s := cloneStateFile(f.store.state)
	image := f.store.coreState.evidence.Load()
	if image == nil || len(image.saved) == 0 || !image.saved[0].matches(&s.RuntimeScopedTargetCache.Saved.Entries[0]) {
		t.Fatal("expected a committed saved entry")
	}
	if err := validateScopedCache(&s, matchTargetEvidence(image, &s)); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*stateFile){
		func(x *stateFile) { delete(x.Profiles, x.RuntimeScopedTargetCache.Saved.ProfileID) },
		func(x *stateFile) { x.RuntimeScopedTargetCache.Saved.ProfileID = "different" },
		func(x *stateFile) { x.RuntimeScopedTargetCache.ObservedAtUnixMS = 1 },
		func(x *stateFile) { a := x.RuntimeScopedTargetCache.Saved; a.Entries = append(a.Entries, a.Entries[0]) },
		func(x *stateFile) { x.RuntimeScopedTargetCache.Saved.Entries[0].Snapshot.Paths = nil },
		func(x *stateFile) {
			x.RuntimeScopedTargetCache.Saved.Entries[0].Snapshot.Records[0].Events[0].AttemptID = ""
		},
	} {
		x := cloneStateFile(s)
		mutate(&x)
		if validateScopedCache(&x, matchTargetEvidence(image, &x)) == nil || validateRuntimeEnhancementTargetCacheState(&x) == nil {
			t.Fatal("row reuse hid an invalid candidate")
		}
	}
}

func TestScopedIndexPreservesInlineBudget(t *testing.T) {
	// Independent of either codec's limit. A nearly full legacy database
	// must not lose budget just because its rows moved out of the header.
	entry := scopedCacheFullGraphFixture().Entries[0]
	sets := [][]runtimeEnhancementTargetCacheStoredEntry{
		nil, {}, {entry}, {entry, entry, entry},
	}
	for _, active := range sets {
		for _, saved := range sets {
			c := &runtimeEnhancementTargetCacheState{
				Entries: active, Saved: &runtimeEnhancementTargetCacheSaved{Entries: saved},
			}
			business := coreBusinessStateFileV13{RuntimeScopedTargetCache: c}
			inline, err := json.Marshal(business)
			if err != nil {
				t.Fatal(err)
			}
			idx := &sqliteEvidenceIndex{}
			referenced := 0
			encode := func(entries []runtimeEnhancementTargetCacheStoredEntry) []string {
				if entries == nil {
					return nil
				}
				keys := make([]string, len(entries))
				for i := range entries {
					row, err := encodeScopedEntry(&entries[i])
					if err != nil {
						t.Fatal(err)
					}
					referenced += len(row.payload)
					keys[i] = row.digest
				}
				return keys
			}
			idx.Active, idx.Saved = encode(active), encode(saved)
			c.Entries, c.Saved.Entries = nil, nil
			payload, err := json.Marshal(sqliteBusinessProjection{business, idx})
			if err != nil {
				t.Fatal(err)
			}
			if size := idx.logicalHeaderBytes(len(payload)) + referenced; size != len(inline) {
				t.Fatalf("inline=%d indexed logical=%d", len(inline), size)
			}
		}
	}
}

func TestScopedEvidenceRecoveryRechecksLinkedBytesBeforeReset(t *testing.T) {
	dir, _, _ := inlineEvidenceStore(t)
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(store).Close()
	recovery, err := store.coreState.LoadRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.hydrateProfileContentsLocked(&recovery.state); err != nil {
		t.Fatal(err)
	}
	migrateRuntimeEvidenceProvenanceEpoch(&recovery.state)
	if err := suspendEnhancementGrantsForRecovery(&recovery.state); err != nil {
		t.Fatal(err)
	}
	db := store.coreState.history.db
	if _, err := db.Exec("UPDATE core_target_evidence SET payload=x'7b7d'"); err != nil {
		t.Fatal(err)
	}
	if err := store.coreState.ResetFromRecovery(recovery.state, recovery.checkpoint, recovery.currentVersion, mustNewStateVersion()); err == nil ||
		!strings.Contains(err.Error(), "recovery evidence changed") {
		t.Fatal("reset accepted changed evidence, or failed for an unrelated reason", err)
	}
	if current, err := readCoreStateMetadata(db); err != nil || current.version != recovery.currentVersion {
		t.Fatal("reset changed the installed generation", err)
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM core_target_evidence WHERE payload=x'7b7d'").Scan(&n); err != nil || n != 3 {
		t.Fatal("silently repaired linked rows", n, err)
	}
}
