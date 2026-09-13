package appservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/seanbao/netpilot/internal/model"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func coreGCFixture(t *testing.T) (*stateStore, CoreMutationExecuteRequest, coreStateLoadResult, time.Time) {
	t.Helper()
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seedAt := time.Now().Add(-mutationMaxRecoveryHorizon - time.Hour)
	request := mutationRequestForTest(t, seedAt, 901001, CoreMutationDeleteProfile, model.ProfileIDRequest{ProfileID: "gc-missing-profile"})
	if result := executeMutationForTest(t, newServiceWithStore(store), request, seedAt); result.State != MutationStateRejectedTerminal {
		t.Fatalf("seed terminal state %s", result.State)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	return store, request, loaded, time.UnixMilli(dedupeUntil(request.CreatedUnixMS))
}
func coreGCCommit(t *testing.T, store *stateStore, loaded coreStateLoadResult, now time.Time) error {
	t.Helper()
	after := cloneStateFile(loaded.state)
	changed, _ := cleanupMutationJournal(&after, now.UnixMilli())
	if !changed {
		t.Fatal("no actual eligible cleanup")
	}
	after.MutationJournalGeneration++
	target := loaded.version
	target.Generation++
	store.coreState.gcClock = func() time.Time { return now }
	return store.coreState.Commit(loaded.state.RuntimeHistoryRef, loaded.state, after, loaded.version, target)
}
func coreGCEvents(t *testing.T, store *stateStore) []coreMutationGCEvent {
	t.Helper()
	rows, err := store.coreState.history.db.Query("SELECT payload FROM core_mutation_gc_witnesses ORDER BY event_id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var events []coreMutationGCEvent
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var event coreMutationGCEvent
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return events
}
func TestSQLiteCoreExpiredTerminalGCAtomicWitness(t *testing.T) {
	store, request, loaded, boundary := coreGCFixture(t)
	if err := coreGCCommit(t, store, loaded, boundary); err != nil {
		t.Fatal(err)
	}
	events := coreGCEvents(t, store)
	if len(events) != 1 || len(events[0].Rows) != 1 {
		t.Fatalf("witness events %#v", events)
	}
	event, row := events[0], events[0].Rows[0]
	if row.LogicalID != request.LogicalID || row.Operation != string(request.Operation) || row.State != MutationStateRejectedTerminal || row.DedupeUntilUnixMS != boundary.UnixMilli() || !row.ReceiptAbsentAfter || row.SourceTable != "core_mutation_journal" {
		t.Fatalf("exact actual expired receipt %#v", row)
	}
	if event.PredecessorGeneration != loaded.version.Generation || event.CandidateGeneration != loaded.version.Generation+1 || event.BeforeJournalGeneration != loaded.state.MutationJournalGeneration || event.AfterJournalGeneration != loaded.state.MutationJournalGeneration+1 || event.AfterFloor != request.CreatedUnixMS || event.RecordedUnixMS != boundary.UnixMilli() {
		t.Fatalf("actual transaction metadata %#v", event)
	}
	var count, schema, physical int
	db := store.coreState.history.db
	if err := db.QueryRow("SELECT count(*) FROM core_mutation_journal WHERE logical_id=?", request.LogicalID).Scan(&count); err != nil || count != 0 {
		t.Fatal("current receipt survived GC", err, count)
	}
	if err := db.QueryRow("SELECT state_schema FROM core_state_meta").Scan(&schema); err != nil || schema != coreStateSQLiteStorageSchema {
		t.Fatal("business schema changed", schema, err)
	}
	if err := db.QueryRow("PRAGMA user_version").Scan(&physical); err != nil || physical != runtimeHistoryDatabaseSchemaVersion {
		t.Fatal("physical GC schema", physical, err)
	}
}
func TestSQLiteCoreGCWitnessFailureRollsBackExactDeletion(t *testing.T) {
	store, request, loaded, boundary := coreGCFixture(t)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER reject_gc_witness BEFORE INSERT ON core_mutation_gc_witnesses BEGIN SELECT RAISE(ABORT,'test witness commit blocked'); END"); err != nil {
		t.Fatal(err)
	}
	if err := coreGCCommit(t, store, loaded, boundary); err == nil || !strings.Contains(err.Error(), "atomic witness") {
		t.Fatalf("missing witness must abort original deletion: %v", err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM core_mutation_journal WHERE logical_id=?", request.LogicalID).Scan(&count); err != nil || count != 1 {
		t.Fatal("receipt deletion escaped rollback", err, count)
	}
	meta, err := readCoreStateMetadata(db)
	if err != nil || meta.version != loaded.version || meta.mutationDedupeFloorUnixMS != loaded.state.MutationDedupeFloorUnixMS {
		t.Fatal("GC metadata escaped rollback", meta, err)
	}
	if len(coreGCEvents(t, store)) != 0 {
		t.Fatal("rolled-back witness appeared")
	}
}
func TestCoreGCExpiryNeverDeletesUnknownOrPending(t *testing.T) {
	store, request, loaded, boundary := coreGCFixture(t)
	_ = store
	for _, state := range []string{MutationStateReserved, MutationStateRunning, MutationStateUnknown} {
		candidate := cloneStateFile(loaded.state)
		record := candidate.MutationJournal[request.LogicalID]
		record.State = state
		candidate.MutationJournal[request.LogicalID] = record
		cleanupMutationJournal(&candidate, boundary.Add(time.Hour).UnixMilli())
		if _, exists := candidate.MutationJournal[request.LogicalID]; !exists {
			t.Fatalf("expiry erased %s owner", state)
		}
	}
	candidate := cloneStateFile(loaded.state)
	cleanupMutationJournal(&candidate, boundary.Add(-time.Millisecond).UnixMilli())
	if _, exists := candidate.MutationJournal[request.LogicalID]; !exists {
		t.Fatal("not-yet-expired terminal erased")
	}
	store.coreState.gcClock = func() time.Time { return boundary.Add(-time.Millisecond) }
	after := cloneStateFile(loaded.state)
	delete(after.MutationJournal, request.LogicalID)
	after.MutationDedupeFloorUnixMS = request.CreatedUnixMS
	after.MutationJournalGeneration++
	target := loaded.version
	target.Generation++
	err := store.coreState.Commit(loaded.state.RuntimeHistoryRef, loaded.state, after, loaded.version, target)
	if err == nil || !strings.Contains(err.Error(), "unexpired terminal") {
		t.Fatalf("unexpired final receipt deletion = %v", err)
	}
}
func TestSQLiteCoreHistoryLastReceiptGCNeedsItsOwnAtomicWitness(t *testing.T) {
	store, request, loaded, boundary := coreGCFixture(t)
	// A real business write captures the terminal row in its exact recovery predecessor.
	saveStateForTest(t, store, "gc-history-checkpoint")
	var err error
	loaded, err = store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}

	if err := coreGCCommit(t, store, loaded, boundary); err != nil {
		t.Fatal(err)
	}
	events := coreGCEvents(t, store)
	if len(events) != 1 || events[0].Rows[0].ReceiptAbsentAfter {
		t.Fatal("current DELETE must not claim the retained history copy vanished")
	}
	current, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	store.state = current.state
	store.version = current.version
	store.businessVersion = current.version
	now := time.Now()
	store.coreState.gcClock = func() time.Time { return now }
	create := mutationRequestForTest(t, now, 901002, CoreMutationSaveProfile, model.ImportProfileRequest{SourceName: "gc-history-next.yaml", Content: mutationProfileContent(t)})
	result := executeMutationForTest(t, newServiceWithStore(store), create, now)
	if result.State != MutationStateCommitted {
		t.Fatalf("actual next business commit %s: %s", result.State, result.Error)
	}
	found := false
	for _, event := range coreGCEvents(t, store) {
		for _, row := range event.Rows {
			if row.LogicalID == request.LogicalID && row.SourceTable == "core_mutation_journal_history" && row.ReceiptAbsentAfter {
				found = true
				if row.ReceiptSHA256 != events[0].Rows[0].ReceiptSHA256 || row.ImmutableSHA256 != events[0].Rows[0].ImmutableSHA256 {
					t.Fatal("history proof changed original protected bytes")
				}
			}
		}
	}
	if !found {
		t.Fatal("history DELETE has no exact final-copy witness")
	}
}
func TestSQLiteCoreGCMigrationAddsOnlyEmptyWitnessTable(t *testing.T) {
	store, _, _, _ := coreGCFixture(t)
	dir := store.coreState.history.path
	db := store.coreState.history.db
	var payload []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP TABLE core_mutation_gc_witnesses; PRAGMA user_version=5"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newSQLiteRuntimeHistoryStore(strings.TrimSuffix(dir, "/"+runtimeHistoryDatabaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var after []byte
	if err := reopened.db.QueryRow("SELECT payload FROM core_business_state").Scan(&after); err != nil || string(after) != string(payload) {
		t.Fatal("migration rewrote original business bytes", err)
	}
	var count int
	if err := reopened.db.QueryRow("SELECT count(*) FROM core_mutation_gc_witnesses").Scan(&count); err != nil || count != 0 {
		t.Fatal("migration manufactured old GC witnesses", err, count)
	}
	if _, err := reopened.db.Exec("DROP TABLE core_mutation_gc_witnesses"); err != nil {
		t.Fatal(err)
	}
	if err := reopened.initializeConnection(); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("current physical6 silently repaired: %v", err)
	}
}
func TestCoreMutationGCTypeDigestGolden(t *testing.T) {
	got, err := coreMutationGCRowDigest("golden", map[string]any{"a": nil, "b": int64(7), "c": "7", "d": []byte("7")})
	if err != nil {
		t.Fatal(err)
	}
	if got != "6e095228ac1335da80787b996fbea32ce80df489bdec17144619715ff2d6663f" {
		t.Fatalf("typed digest %s", got)
	}
	_, err = coreMutationGCRowDigest("golden", map[string]any{"a": errors.New("invalid")})
	if err == nil {
		t.Fatal("unsupported SQLite type accepted")
	}
}

func TestSQLiteCoreGCRefusesExpiredUnknownCurrentDeletion(t *testing.T) {
	store, request, _, boundary := coreGCFixture(t)
	db := store.coreState.history.db
	if _, err := db.Exec("UPDATE core_mutation_journal SET state='unknown',terminal_lineage='',terminal_generation=0,completed_unix_ms=0,error_code='',error_message='',result=x'',result_sha256='' WHERE logical_id=?", request.LogicalID); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	after := cloneStateFile(loaded.state)
	delete(after.MutationJournal, request.LogicalID)
	after.MutationDedupeFloorUnixMS = request.CreatedUnixMS
	after.MutationJournalGeneration++
	target := loaded.version
	target.Generation++
	store.coreState.gcClock = func() time.Time { return boundary.Add(time.Hour) }
	if err := store.coreState.Commit(loaded.state.RuntimeHistoryRef, loaded.state, after, loaded.version, target); err == nil || !strings.Contains(err.Error(), "nonterminal current") {
		t.Fatalf("unknown expiry deletion: %v", err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM core_mutation_journal WHERE logical_id=?", request.LogicalID).Scan(&count); err != nil || count != 1 {
		t.Fatal("unknown current identity was erased", err, count)
	}
	if len(coreGCEvents(t, store)) != 0 {
		t.Fatal("unknown expiry manufactured a terminal witness")
	}
}
func coreGCIndependentPythonJoin(t *testing.T, store *stateStore, loaded coreStateLoadResult) {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("independent Python archive verifier unavailable")
	}
	dir := t.TempDir()
	before := filepath.Join(dir, "before.sqlite3")
	after := filepath.Join(dir, "after.sqlite3")
	if _, err := store.coreState.history.db.Exec("VACUUM INTO ?", before); err != nil {
		t.Fatal(err)
	}
	beforeMS := time.Now().UnixMilli()
	if err := coreGCCommit(t, store, loaded, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.coreState.history.db.Exec("VACUUM INTO ?", after); err != nil {
		t.Fatal(err)
	}
	script := `import sys,sqlite3,json
from scripts import android_upgrade_retention as U
from scripts import android_core_gc_witness as C

def projected(path,when):
 with sqlite3.connect('file:'+path+'?mode=ro',uri=True) as db:
  return {'captured_unix_ms':when,'core_history':U.core_history_projection(db),'core_gc':C.projection(db,lambda value:U.digest([U.sqlite_hash(value)]),lambda row:U.digest({key:U.sqlite_hash(row[key]) for key in U.CORE_RECEIPT_IDENTITY if key in row}))}
before=projected(sys.argv[1],int(sys.argv[3]));after=projected(sys.argv[2],int(sys.argv[4]))
covered=C.allowed_gc(before,after)
assert len(covered)==1 and sum(map(len,covered.values()))==1
assert not after['core_history']['core_mutation_journal']['rows']
print('actual_Go_SQLite_atomic_GC_independent_Python_exact_join=PASS')
`
	command := exec.Command(python, "-B", "-c", script, before, after, fmt.Sprint(beforeMS), fmt.Sprint(time.Now().UnixMilli()))
	command.Dir = filepath.Join("..", "..")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("independent actual SQLite GC join: %v %s", err, output)
	}
	t.Log(strings.TrimSpace(string(output)))
}

func TestSQLiteCoreGCActualWriterMatchesIndependentPythonArchiveVerifier(t *testing.T) {
	store, _, loaded, _ := coreGCFixture(t)
	coreGCIndependentPythonJoin(t, store, loaded)
}
func TestSQLiteCoreGCRecoveredLineagePreservesOriginalReceiptAndPythonProof(t *testing.T) {
	store, request, _, _ := coreGCFixture(t)
	saveStateForTest(t, store, "gc-before-explicit-recovery")
	recovery, err := store.coreState.LoadRecovery()
	if err != nil {
		t.Fatal(err)
	}
	target := mustNewStateVersion()
	if err := store.coreState.ResetFromRecovery(recovery.state, recovery.checkpoint, recovery.currentVersion, target); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	record := loaded.state.MutationJournal[request.LogicalID]
	if loaded.version.Generation != 1 || record.TerminalVersion.Lineage == loaded.version.Lineage || record.TerminalVersion.Generation <= loaded.version.Generation {
		t.Fatal("actual recovery did not retain the prior terminal version")
	}
	coreGCIndependentPythonJoin(t, store, loaded)
}
