package appservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// Real isolated SQLite transactions, not a retrospective claim about a phone.
// The original deadline, predecessor and both recovery boundaries are observed.
func TestCoreMutationExpirySQLiteExactDeletionAndRecoveryKeepBusinessRoots(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := newServiceWithStore(store)
	t.Cleanup(func() { _ = svc.Close() })
	base := mutationTestNow
	cutoff := base.Add(mutationMaxRecoveryHorizon)
	times := []time.Time{base, base.Add(time.Second), cutoff.Add(-time.Second)}
	requests := make([]CoreMutationExecuteRequest, 3)
	profiles := make([]string, 3)
	for i, at := range times {
		requests[i] = mutationRequestWithTimesForTest(t, at, at.Add(time.Hour), 930001+i, CoreMutationSaveProfile, model.ImportProfileRequest{
			SourceName: []string{"gc-original.yaml", "gc-next.yaml", "gc-live.yaml"}[i], Content: mutationProfileContent(t),
		})
		out := executeMutationForTest(t, svc, requests[i], at)
		if out.State != MutationStateCommitted || !out.Terminal {
			t.Fatal("normal public save did not commit", out)
		}
		profiles[i] = mutationResultProfileIDForTest(t, out)
	}
	before := cloneStateFile(store.state)
	beforeVersion := store.version
	business, err := encodeCoreBusinessState(before)
	if err != nil {
		t.Fatal(err)
	}
	db := store.coreState.history.db
	beforeRecovery, err := readCoreStateRecoveryMetadata(db)
	if err != nil {
		t.Fatal(err)
	}
	assertRecord := func(index int) {
		t.Helper()
		actual, _, err := readCoreMutationRecord(db, requests[index].LogicalID, store.version.Generation)
		if err != nil || !reflect.DeepEqual(actual, before.MutationJournal[requests[index].LogicalID]) {
			t.Fatal("full immutable/terminal predecessor changed", index, err)
		}
	}
	assertBusiness := func() {
		t.Helper()
		actual, err := encodeCoreBusinessState(store.state)
		if err != nil || !bytes.Equal(actual, business) {
			t.Fatal("receipt GC changed business/authority/profile roots", err)
		}
		for _, id := range profiles {
			profile := store.state.Profiles[id].Profile
			content, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
				ProfileID: id, ExpectedContentSHA256: profile.ContentSHA256,
			})
			if err != nil || sha256.Sum256([]byte(content.Content)) != sha256.Sum256([]byte(mutationProfileContent(t))) {
				t.Fatal("receipt/pin cleanup lost a live profile blob", err)
			}
		}
	}
	query := func(index int, at time.Time) {
		t.Helper()
		out, err := svc.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: requests[index].LogicalID}, at)
		if err != nil || out.State != MutationStateExpired || !out.Terminal {
			t.Fatal("original expired handle query changed semantics", out, err)
		}
	}
	query(0, cutoff.Add(-time.Millisecond))
	if store.version != beforeVersion || len(store.state.MutationJournal) != 3 {
		t.Fatal("receipt removed before its unchanged horizon")
	}
	for i := range requests {
		assertRecord(i)
	}
	query(0, cutoff)
	if store.version.Lineage != beforeVersion.Lineage || store.version.Generation != beforeVersion.Generation+1 || len(store.state.MutationJournal) != 2 {
		t.Fatal("first actual deletion transaction version/set invalid")
	}
	if _, _, err := readCoreMutationRecord(db, requests[0].LogicalID, store.version.Generation); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("expired predecessor remained current", err)
	}
	for _, i := range []int{1, 2} {
		assertRecord(i)
	}
	var historyCount int
	if err := db.QueryRow("SELECT count(*) FROM core_mutation_journal_history WHERE logical_id = ?", requests[0].LogicalID).Scan(&historyCount); err != nil || historyCount != 1 {
		t.Fatal("first delete did not preserve the exact recovery predecessor", historyCount, err)
	}
	recovery, err := readCoreStateRecoveryMetadata(db)
	if err != nil || !reflect.DeepEqual(recovery, beforeRecovery) {
		t.Fatal("journal-only GC changed its existing business recovery checkpoint", err)
	}
	assertBusiness()
	firstVersion := store.version
	query(1, cutoff.Add(time.Second))
	if store.version.Generation != firstVersion.Generation+1 || len(store.state.MutationJournal) != 1 {
		t.Fatal("second actual deletion transaction version/set invalid")
	}
	if err := db.QueryRow("SELECT count(*) FROM core_mutation_journal_history WHERE logical_id = ?", requests[0].LogicalID).Scan(&historyCount); err != nil || historyCount != 1 {
		t.Fatal("second journal-only GC lost an existing recovery predecessor", historyCount, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM core_mutation_journal_history WHERE logical_id = ?", requests[1].LogicalID).Scan(&historyCount); err != nil || historyCount != 1 {
		t.Fatal("second deletion lost its own recoverable predecessor", historyCount, err)
	}
	recovery, err = readCoreStateRecoveryMetadata(db)
	if err != nil || !reflect.DeepEqual(recovery, beforeRecovery) {
		t.Fatal("second journal-only GC changed business recovery checkpoint", err)
	}
	assertRecord(2)
	assertBusiness()
	secondJournalVersion := store.version
	// A subsequent real business commit, not another receipt-only query, owns
	// replacement of the recovery checkpoint and obsolete predecessor removal.
	nextAt := cutoff.Add(2 * time.Second)
	next := mutationRequestWithTimesForTest(t, nextAt, nextAt.Add(time.Hour), 930004, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "gc-owned-next-business.yaml", Content: mutationProfileContent(t),
	})
	nextResult := executeMutationForTest(t, svc, next, nextAt)
	if nextResult.State != MutationStateCommitted || !nextResult.Terminal {
		t.Fatal("next actual business transaction did not commit", nextResult)
	}
	for i := 0; i < 2; i++ {
		if err := db.QueryRow("SELECT count(*) FROM core_mutation_journal_history WHERE logical_id = ?", requests[i].LogicalID).Scan(&historyCount); err != nil || historyCount != 0 {
			t.Fatal("business checkpoint did not evict exact obsolete recovery identity", i, historyCount, err)
		}
	}
	recovery, err = readCoreStateRecoveryMetadata(db)
	if err != nil || recovery.version.Lineage != beforeVersion.Lineage || recovery.version.Generation != store.version.Generation-1 || !bytes.Equal(recovery.businessPayload, business) {
		t.Fatal("business checkpoint lacked exact original business predecessor", err)
	}
	for _, id := range profiles {
		if !reflect.DeepEqual(store.state.Profiles[id], before.Profiles[id]) {
			t.Fatal("next owned save modified an original profile/history root")
		}
	}
	assertRecord(2)
	afterBusiness, err := encodeCoreBusinessState(store.state)
	if err != nil {
		t.Fatal(err)
	}
	stable := store.version
	for i := 0; i < 2; i++ {
		out, err := svc.executeCoreMutationAt(context.Background(), requests[i], cutoff.Add(2*time.Second))
		if err != nil || out.State != MutationStateExpired || !out.Terminal || store.version != stable {
			t.Fatal("expired replay reexecuted or recreated authority/business", out, err)
		}
	}
	actualBusiness, err := encodeCoreBusinessState(store.state)
	if err != nil || !bytes.Equal(actualBusiness, afterBusiness) {
		t.Fatal("expired replay changed the subsequently committed business state", err)
	}
	t.Logf("isolated_gc first_gc_generation=%d second_gc_generation=%d business_commit_generation=%d recovery_generation=%d original_receipt_hash=%x in_horizon_retained=true business_sha256=%x", firstVersion.Generation, secondJournalVersion.Generation, store.version.Generation, recovery.version.Generation,
		sha256.Sum256(before.MutationJournal[requests[0].LogicalID].Result), sha256.Sum256(business))
}
