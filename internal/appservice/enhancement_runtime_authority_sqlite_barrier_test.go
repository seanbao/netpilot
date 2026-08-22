package appservice

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// This blocks the actual production SQLite writer, not the Core mutex or a
// fabricated Current result. Public confirmation mints all opaque custody.
func TestRuntimeEnhancementAuthorityActualLearningSQLiteWriteDoesNotBlockCurrent(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	cohort := learner.private.collection
	if !lease.Current() || !cohort.Current() || !lease.ObservationCurrent() {
		t.Fatal("publicly confirmed original custody not current")
	}
	prior, available := readRuntimeEnhancementAuthority(store)
	if !available {
		t.Fatal("committed head absent")
	}
	sqlite := store.runtimeHistory.(*sqliteRuntimeHistoryStore)
	blocker, err := sql.Open("sqlite3", sqlite.path)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	blocker.SetMaxOpenConns(1)
	if _, err := blocker.Exec("BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { _, _ = blocker.Exec("ROLLBACK") }) }
	defer release()
	clock.Add(10)
	now := clock.Load()
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{
		Query: query, CandidateIdentity: query.Candidates[1].Identity, AttemptID: "sqlite-held-learning",
		Kind: "transport_closed", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now,
		ElapsedMS: 5, UploadBytes: 7, DownloadBytes: 11,
	}}
	done := make(chan struct{})
	defer func() {
		release()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("test-owned learning worker did not terminate after SQL release")
		}
	}()
	var result RuntimeEnhancementTargetIngestResult
	var ingestErr error
	go func() {
		result, ingestErr = learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
		close(done)
	}()
	// The real learner takes the Core lock before its SQL commit. The separate
	// SQLite reservation makes that phase remain observable, with no Core-lock
	// injection and no production callback or budget change.
	deadline := time.Now().Add(2 * time.Second)
	held := false
	for time.Now().Before(deadline) {
		if !store.mu.TryLock() {
			held = true
			break
		}
		store.mu.Unlock()
		select {
		case <-done:
			t.Fatal("learning ended before the real SQLite barrier", ingestErr)
		default:
		}
		time.Sleep(time.Millisecond)
	}
	if !held {
		t.Fatal("actual SQL persistence phase did not hold Core writer")
	}
	for i := 0; i < 8; i++ {
		if !lease.Current() || !cohort.Current() || !lease.ObservationCurrent() {
			t.Fatal("unrelated held SQLite learning write denied committed custody", i)
		}
	}
	head, available := readRuntimeEnhancementAuthority(store)
	if !available || !runtimeEnhancementAuthorityFactsEqual(prior, head) || lease.private.retired.Load() || cohort.private.retired.Load() {
		t.Fatal("pending learning minted or retired original authority")
	}
	release()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("original SQLite write did not finish after barrier release")
	}
	if ingestErr != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("original learning write failed or was replayed", result, ingestErr)
	}
	final, available := readRuntimeEnhancementAuthority(store)
	if !available || final.version.Generation <= prior.version.Generation || !runtimeEnhancementAuthorityFactsEqual(prior, final) || !lease.Current() || !cohort.Current() {
		t.Fatal("committed telemetry generation changed original grant authority")
	}
}

func TestRuntimeEnhancementAuthorityActualReservedRevokeSQLiteCommitDeniesPendingAndRetires(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, _, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	cohort := learner.private.collection
	record := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	now := time.UnixMilli(clock.Load())
	request := mutationRequestForTest(t, now, 862899, CoreMutationRevokeEnhancementGrant,
		revokeEnhancementGrantMutationPayload{
			ProfileID: record.Source.ProfileID, RecordID: record.ID,
			ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
			ExpectedCollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage),
			ExpectedSlotRevision:       enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, record.Source.ProfileID, enhancementGrantScopeSHA256(record.Scope)),
		})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var samples atomic.Int32
	reserved, err := svc.executeCoreMutationWithClock(ctx, request, func() time.Time {
		if samples.Add(1) == 3 {
			cancel() // Original post-reservation cancellation boundary.
		}
		return now
	})
	if err != nil || reserved == nil || reserved.State != MutationStateReserved || reserved.ErrorCode != "context_cancelled" || !cohort.Current() || !lease.Current() {
		t.Fatal("actual public reservation did not preserve old committed authority", reserved, err)
	}
	sqlite := store.runtimeHistory.(*sqliteRuntimeHistoryStore)
	blocker, err := sql.Open("sqlite3", sqlite.path)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	blocker.SetMaxOpenConns(1)
	if _, err := blocker.Exec("BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { _, _ = blocker.Exec("ROLLBACK") }) }
	defer release()
	done := make(chan struct{})
	defer func() {
		release()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("test-owned revoke worker failed to terminate")
		}
	}()
	var committed *CoreMutationOutcome
	var commitErr error
	go func() {
		committed, commitErr = svc.executeCoreMutationAt(context.Background(), request, now.Add(time.Millisecond))
		close(done)
	}()
	deadline := time.Now().Add(2 * time.Second)
	pending := false
	for time.Now().Before(deadline) {
		if store.runtimeAuthority.fence.Load()&1 == 1 {
			pending = true
			break
		}
		select {
		case <-done:
			t.Fatal("revoke ended before the real SQL barrier", committed, commitErr)
		default:
		}
		time.Sleep(time.Millisecond)
	}
	if !pending || cohort.Current() || lease.Current() || lease.ObservationCurrent() || cohort.private.retired.Load() || lease.private.retired.Load() {
		t.Fatal("actual pending authority write granted or permanently consumed old custody")
	}
	release()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("actual revoke commit did not finish")
	}
	if commitErr != nil || committed == nil || committed.State != MutationStateCommitted || cohort.Current() || lease.Current() || lease.ObservationCurrent() || len(store.enhancementGrantCommitted) != 0 {
		t.Fatal("actual terminal revoke revived old opaque authority", committed, commitErr)
	}
	// Replaying the exact original command is a receipt read, not fresh consent.
	replayed, err := svc.executeCoreMutationAt(context.Background(), request, now.Add(2*time.Millisecond))
	if err != nil || replayed == nil || !replayed.Replayed || cohort.Current() || lease.Current() {
		t.Fatal("terminal journal replay revived original execution", replayed, err)
	}
}
