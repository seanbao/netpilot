package appservice

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// These tests exercise storage transactions, not Native observation authenticity
// or routing permission. Profiles use the public constructors, diagnostic and
// observation reports use the established trusted-producer test port, and the
// change-history fixture calls the production history builder without creating
// a grant, actor, transfer lease or learned decision.
func TestPendingHistoryCombinationSQLitePartitionsReceiptsAndReopen(t *testing.T) {
	directory := t.TempDir()
	svc, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	store := svc.stateStore()
	profiles := pendingCombinationProfiles(t, svc)
	pendingCombinationSeed(t, svc, profiles)
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	baseline := stateSnapshotForTest(store)
	pendingCombinationStage(t, svc, profiles)
	want := runtimeHistoryFromState(stateSnapshotForTest(store).state)
	beforeVersion := storeVersionForPendingCombination(store)
	assertPendingCombinationSQL(t, store, runtimeHistoryFromState(baseline.state), beforeVersion)

	now := time.Now()
	request := mutationRequestForTest(t, now, 961001, CoreMutationRenameProfile, model.RenameProfileRequest{
		ProfileID: profiles[0], SourceName: "combined-committed.yaml",
		Owner: profileCatalogMutationOwnerForTest(t, svc, profiles[0]),
	})
	outcome := executeMutationForTest(t, svc, request, now)
	if outcome.State != MutationStateCommitted || outcome.DurabilityUncertain || outcome.StateVersion.Lineage != beforeVersion.Lineage || outcome.StateVersion.Generation != beforeVersion.Generation+2 {
		t.Fatalf("real reservation + terminal commit = %#v, predecessor %#v", outcome, beforeVersion)
	}
	assertPendingCombinationInstalled(t, store)
	assertPendingCombinationSQL(t, store, want, outcome.StateVersion)
	assertPendingCombinationReceipt(t, svc, request, outcome)

	// The terminal business transaction captures the actual reservation commit
	// as its recovery predecessor. That predecessor already contains the whole
	// pending history delta and the durable reservation, not a made-up receipt.
	recovery, err := store.coreState.LoadRecovery()
	if err != nil {
		t.Fatal(err)
	}
	reserved := recovery.state.MutationJournal[request.LogicalID]
	if recovery.checkpoint.version.Generation != beforeVersion.Generation+1 || recovery.checkpoint.version.Lineage != beforeVersion.Lineage || reserved.State != MutationStateReserved || reserved.ReservationVersion != recovery.checkpoint.version || recovery.state.Profiles[profiles[0]].Profile.SourceName != baseline.state.Profiles[profiles[0]].Profile.SourceName {
		t.Fatal("combined terminal commit did not retain the exact reserved recovery predecessor")
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	svc, err = Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	store = svc.stateStore()
	assertPendingCombinationSQL(t, store, want, outcome.StateVersion)
	assertPendingCombinationReceipt(t, svc, request, outcome)
	if store.state.Profiles[profiles[0]].Profile.SourceName != "combined-committed.yaml" || len(store.state.Profiles) != 2 {
		t.Fatal("reopen lost the renamed profile or the independent second profile")
	}
	replay := executeMutationForTest(t, svc, request, now.Add(time.Second))
	if replay.State != MutationStateCommitted || replay.StateVersion != outcome.StateVersion || !reflect.DeepEqual(replay.Result, outcome.Result) {
		t.Fatal("replay duplicated or changed the committed public mutation", replay)
	}
	assertPendingCombinationSQL(t, store, want, outcome.StateVersion)

	second := mutationRequestForTest(t, now.Add(2*time.Second), 961002, CoreMutationRenameProfile, model.RenameProfileRequest{
		ProfileID: profiles[1], SourceName: "independent-second-commit.yaml",
		Owner: profileCatalogMutationOwnerForTest(t, svc, profiles[1]),
	})
	secondOutcome := executeMutationForTest(t, svc, second, now.Add(2*time.Second))
	if secondOutcome.State != MutationStateCommitted || secondOutcome.StateVersion.Generation != outcome.StateVersion.Generation+2 {
		t.Fatal("second independent public mutation failed", secondOutcome)
	}
	assertPendingCombinationSQL(t, store, want, secondOutcome.StateVersion)
	assertPendingCombinationReceipt(t, svc, second, secondOutcome)
	var receiptCount int
	if err := store.coreState.history.db.QueryRow("SELECT count(*) FROM core_mutation_journal").Scan(&receiptCount); err != nil || receiptCount != 2 {
		t.Fatalf("actual receipt rows = %d, error %v, want exactly two", receiptCount, err)
	}
}

func TestPendingHistoryCombinationMissingBaselineFailsClosed(t *testing.T) {
	svc, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	store := svc.stateStore()
	profiles := pendingCombinationProfiles(t, svc)
	pendingCombinationSeed(t, svc, profiles)
	before := stateSnapshotForTest(store)
	store.mu.Lock()
	version, baseline, timer := store.version, store.runtimeSaveBaseline, store.runtimeSaveTimer
	store.runtimeSaveBaseline = nil // Corrupt only the deferred-batch invariant.
	store.mu.Unlock()
	defer func() {
		store.mu.Lock()
		if store.runtimeSavePending && store.runtimeSaveBaseline == nil {
			store.runtimeSaveBaseline = baseline
		}
		store.mu.Unlock()
	}()
	_, err = svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "must-not-install.yaml", Content: transactionProfileContent(t),
	})
	if err == nil || !strings.Contains(err.Error(), "pending runtime batch has no durable baseline") {
		t.Fatalf("missing-baseline mutation error = %v", err)
	}
	assertStoreStateForTest(t, store, before)
	store.mu.Lock()
	protected := store.version == version && store.runtimeSavePending && store.runtimeSaveBaseline == nil && store.runtimeSaveTimer == timer && !store.durabilityUncertain
	store.runtimeSaveBaseline = baseline
	store.mu.Unlock()
	if !protected || baseline == nil || timer == nil {
		t.Fatal("missing baseline changed the version, caller state or pending timer")
	}
	assertPendingCombinationSQL(t, store, runtimeHistoryFromState(*baseline), version)
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertPendingCombinationInstalled(t, store)
	flushed := storeVersionForPendingCombination(store)
	if flushed.Lineage != version.Lineage || flushed.Generation != version.Generation+1 {
		t.Fatal("restored original batch did not flush exactly one version")
	}
	assertPendingCombinationSQL(t, store, runtimeHistoryFromState(before.state), flushed)
}

func TestPendingHistoryCombinationInstalledUncertainRecovery(t *testing.T) {
	t.Run("JSON replaced snapshot keeps combined history and repairs once", func(t *testing.T) {
		svc, store, backend := newTransactionalServiceForTest()
		t.Cleanup(func() { _ = svc.Close() })
		profiles := pendingCombinationProfiles(t, svc)
		pendingCombinationSeed(t, svc, profiles)
		want := runtimeHistoryFromState(stateSnapshotForTest(store).state)
		beforeVersion := storeVersionForPendingCombination(store)
		backend.failNext(&snapshotCommitError{err: errors.New("controlled installed directory-sync uncertainty")})
		_, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
			SourceName: "JSON-installed-uncertain.yaml", Content: transactionProfileContent(t),
		})
		if err == nil || !snapshotWasReplaced(err) || !persistenceWasInstalled(err) {
			t.Fatalf("JSON combined commit error = %v, want installed uncertainty", err)
		}
		installed := storeVersionForPendingCombination(store)
		if installed.Lineage != beforeVersion.Lineage || installed.Generation != beforeVersion.Generation+1 || !store.durabilityUncertain || len(store.state.Profiles) != 3 {
			t.Fatal("installed JSON business/history was rolled back or version not advanced")
		}
		assertPendingCombinationInstalled(t, store)
		assertPendingCombinationHistory(t, store, want, installed)
		snapshot, snapshotVersion, _, err := decodeStateSnapshot(backend.currentSnapshot())
		if err != nil || snapshotVersion != installed || len(snapshot.Profiles) != 3 || snapshot.RuntimeHistoryRef != store.runtimeHistoryRef {
			t.Fatalf("actual installed JSON reference/version = %#v, error %v", snapshotVersion, err)
		}
		if err := svc.Flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		repaired := storeVersionForPendingCombination(store)
		if store.durabilityUncertain || repaired.Generation != installed.Generation+1 {
			t.Fatal("JSON Flush did not perform exactly one explicit uncertainty repair")
		}
		// A business-only JSON durability repair installs a newer envelope, not
		// a new history delta. Keep the exact original history version instead
		// of claiming that the retained diagnostic evidence was renewed.
		assertPendingCombinationHistory(t, store, want, installed)
		snapshot, snapshotVersion, _, err = decodeStateSnapshot(backend.currentSnapshot())
		if err != nil || snapshotVersion != repaired || len(snapshot.Profiles) != 3 || snapshot.RuntimeHistoryRef != store.runtimeHistoryRef {
			t.Fatalf("repaired JSON envelope = %#v, error %v", snapshotVersion, err)
		}
		if err := svc.Flush(context.Background()); err != nil || storeVersionForPendingCombination(store) != repaired {
			t.Fatal("second JSON Flush duplicated the repaired commit", err)
		}
		assertPendingCombinationHistory(t, store, want, installed)
	})
	t.Run("SQLite committed transaction validation failure readback Flush and reopen", func(t *testing.T) {
		directory := t.TempDir()
		svc, err := Open(directory)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = svc.Close() })
		store := svc.stateStore()
		profiles := pendingCombinationProfiles(t, svc)
		pendingCombinationSeed(t, svc, profiles)
		want := runtimeHistoryFromState(stateSnapshotForTest(store).state)
		beforeVersion := storeVersionForPendingCombination(store)
		// Existing production failure point: COMMIT really succeeds, then the
		// database-file validation cannot stat its path. This is not a mocked
		// transaction, nor a claim to inject the SQLite COMMIT readback branch.
		history := store.coreState.history
		originalPath := history.path
		history.path = filepath.Join(t.TempDir(), "missing-after-commit.sqlite")
		defer func() { history.path = originalPath }()
		_, err = svc.SaveProfile(context.Background(), model.ImportProfileRequest{
			SourceName: "SQLite-installed-uncertain.yaml", Content: transactionProfileContent(t),
		})
		history.path = originalPath
		if err == nil || !coreStateTransactionMayHaveCommitted(err) || !persistenceWasInstalled(err) || !strings.Contains(err.Error(), "commit validation") {
			t.Fatalf("SQLite combined commit error = %v, want post-COMMIT uncertainty", err)
		}
		installed := storeVersionForPendingCombination(store)
		if installed.Lineage != beforeVersion.Lineage || installed.Generation != beforeVersion.Generation+1 || !store.durabilityUncertain || len(store.state.Profiles) != 3 {
			t.Fatal("installed SQLite state was rolled back or original version kept")
		}
		assertPendingCombinationInstalled(t, store)
		assertPendingCombinationSQL(t, store, want, installed)
		loaded, err := store.coreState.Load()
		if err != nil || loaded.version != installed || loaded.rewriteBaseline != nil || len(loaded.state.Profiles) != 3 {
			t.Fatalf("authoritative post-error SQLite readback = %#v, error %v", loaded.version, err)
		}
		if err := svc.Flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		repaired := storeVersionForPendingCombination(store)
		if store.durabilityUncertain || repaired.Generation != installed.Generation+1 {
			t.Fatal("SQLite Flush did not repair against the installed predecessor")
		}
		assertPendingCombinationSQL(t, store, want, repaired)
		if err := svc.Flush(context.Background()); err != nil || storeVersionForPendingCombination(store) != repaired {
			t.Fatal("second SQLite Flush duplicated history/version", err)
		}
		if err := svc.Close(); err != nil {
			t.Fatal(err)
		}
		svc, err = Open(directory)
		if err != nil {
			t.Fatal(err)
		}
		assertPendingCombinationSQL(t, svc.stateStore(), want, repaired)
		if len(svc.stateStore().state.Profiles) != 3 {
			t.Fatal("reopen lost the installed independent profile")
		}
	})
}

func pendingCombinationProfiles(t *testing.T, svc *Service) []string {
	t.Helper()
	ids := make([]string, 2)
	for index := range ids {
		profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
			SourceName: fmt.Sprintf("combination-%d.yaml", index), Content: transactionProfileContent(t),
		})
		if err != nil {
			t.Fatal(err)
		}
		ids[index] = profile.ID
	}
	if ids[0] == ids[1] {
		t.Fatal("public creation did not make two independent profile identities")
	}
	return ids
}

func pendingCombinationSeed(t *testing.T, svc *Service, profiles []string) {
	t.Helper()
	for _, id := range profiles {
		pendingCombinationObservation(t, svc, id, "original-observation", 7)
		pendingCombinationMetric(t, svc, id, "original-metric")
		pendingCombinationRuntimeMutation(t, svc.stateStore(), func() {
			appendRuntimeChangeLockedAt(svc.stateStore(), id, model.RuntimeChange{Kind: "storage_fixture", Action: "append", Summary: "original retained change"}, time.Now().Unix())
		})
	}
}

func pendingCombinationStage(t *testing.T, svc *Service, profiles []string) {
	t.Helper()
	for _, id := range profiles {
		// Same owned ID is replaced, while a second ID is appended.
		pendingCombinationObservation(t, svc, id, "original-observation", 19)
		pendingCombinationObservation(t, svc, id, "appended-observation", 23)
		pendingCombinationMetric(t, svc, id, "appended-metric")
	}
	store := svc.stateStore()
	pendingCombinationRuntimeMutation(t, store, func() {
		// Storage-only deletions make the delta differ from both the caller's
		// RAM predecessor and an append-only snapshot. No permission is edited.
		store.state.MetricSamples[profiles[0]] = store.state.MetricSamples[profiles[0]][1:]
		store.state.Observations[profiles[1]] = store.state.Observations[profiles[1]][1:]
		for _, id := range profiles {
			appendRuntimeChangeLockedAt(store, id, model.RuntimeChange{Kind: "storage_fixture", Action: "append", Summary: "second retained change"}, time.Now().Unix())
		}
	})
	state := stateSnapshotForTest(store).state
	if len(state.Observations[profiles[0]]) != 2 || len(state.Observations[profiles[1]]) != 1 || len(state.MetricSamples[profiles[0]]) != 1 || len(state.MetricSamples[profiles[1]]) != 2 || len(state.RuntimeChanges[profiles[0]]) != 2 || len(state.RuntimeChanges[profiles[1]]) != 2 || state.Observations[profiles[0]][0].DownloadBytes != 19 {
		t.Fatal("pending append/replace/delete fixture did not contain the intended positive data")
	}
}

func pendingCombinationObservation(t *testing.T, svc *Service, id, observationID string, bytes int64) {
	t.Helper()
	now := time.Now().Unix()
	pendingCombinationObservationAt(t, svc, id, observationID, bytes, now)
}

func pendingCombinationObservationAt(t *testing.T, svc *Service, id, observationID string, bytes, now int64) {
	t.Helper()
	created := now
	for _, previous := range stateSnapshotForTest(svc.stateStore()).state.Observations[id] {
		if previous.ID == observationID {
			// Same owned occurrence: advancing a report cannot give it a new
			// birth time when Flush/SQLite work crosses a wall-clock second.
			created = previous.CreatedAt
			break
		}
	}
	result, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: id, Observations: []model.RuntimeObservation{{ID: observationID, State: "closed", Network: "tcp", Host: "history-combination.example", Destination: "192.0.2.3:443", Suspect: true, Reason: "controlled stored diagnostic", DownloadBytes: bytes, CreatedAt: created, ObservedAt: now, ClosedAt: now}},
	})
	if err != nil || result.AcceptedCount != 1 || result.IgnoredCount != 0 || result.DuplicateCount != 0 {
		t.Fatalf("public observation report = %#v, error %v", result, err)
	}
	pausePendingCombinationTimer(t, svc.stateStore())
}

func TestPendingHistoryCombinationOccurrenceBirthSurvivesControlledSecondBoundary(t *testing.T) {
	svc, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	profile := pendingCombinationProfiles(t, svc)[0]
	born := time.Now().Unix() - 2
	pendingCombinationObservationAt(t, svc, profile, "same-original-occurrence", 7, born)
	pendingCombinationObservationAt(t, svc, profile, "same-original-occurrence", 19, born+1)
	before := stateSnapshotForTest(svc.stateStore()).state.Observations[profile]
	if len(before) != 1 || before[0].CreatedAt != born || before[0].ObservedAt != born+1 || before[0].ClosedAt != born+1 || before[0].DownloadBytes != 19 {
		t.Fatal("controlled cross-second update lost original occurrence identity", before)
	}
	changed := before[0]
	changed.CreatedAt, changed.ObservedAt, changed.ClosedAt, changed.DownloadBytes = born+1, born+2, born+2, 23
	changed.Provenance = nil // Public reports authenticate the batch, not stored item provenance.
	result, err := reportRuntimeObservationsWithEvidenceForTest(svc, t.Context(), model.ReportRuntimeObservationRequest{ProfileID: profile, Observations: []model.RuntimeObservation{changed}})
	if err != nil || result.AcceptedCount != 0 || result.IgnoredCount != 1 || !reflect.DeepEqual(before, stateSnapshotForTest(svc.stateStore()).state.Observations[profile]) {
		t.Fatal("a changed birth time replaced the existing owned occurrence", result, err)
	}
}

func pendingCombinationMetric(t *testing.T, svc *Service, id, sampleID string) {
	t.Helper()
	result, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: id, Samples: []model.MetricSample{{ID: sampleID, MatchKind: "DOMAIN", MatchValue: "history-combination.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: 47}},
	}, time.Now())
	if err != nil || result.AcceptedCount != 1 || result.IgnoredCount != 0 || result.DuplicateCount != 0 {
		t.Fatalf("public diagnostic report = %#v, error %v", result, err)
	}
	pausePendingCombinationTimer(t, svc.stateStore())
}

func pendingCombinationRuntimeMutation(t *testing.T, store *stateStore, mutate func()) {
	t.Helper()
	store.mu.Lock()
	err := store.mutateAndSaveRuntimeLocked(mutate)
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	pausePendingCombinationTimer(t, store)
}

func pausePendingCombinationTimer(t *testing.T, store *stateStore) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	if !store.runtimeSavePending || store.runtimeSaveBaseline == nil || store.runtimeSaveTimer == nil {
		t.Fatal("report did not join a genuine deferred runtime batch")
	}
	// Keep the real timer's identity, but suspend its callback to test the
	// explicit synchronous commit/Flush boundary deterministically. The timer
	// race itself is covered by the existing lifecycle tests, not this fixture.
	store.runtimeSaveTimer.Stop()
}

func storeVersionForPendingCombination(store *stateStore) model.StateVersion {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.version
}

func assertPendingCombinationInstalled(t *testing.T, store *stateStore) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.runtimeSavePending || store.runtimeSaveBaseline != nil || store.runtimeSaveTimer != nil {
		t.Fatal("installed combined commit kept the original pending batch")
	}
	if len(store.enhancementGrantCommitted) != 0 || store.state.RuntimeScopedTargetCache != nil && len(store.state.RuntimeScopedTargetCache.Entries) != 0 {
		t.Fatal("storage/diagnostic fixture gained scoped execution or learning authority")
	}
	for _, entries := range store.state.DecisionCache {
		if len(entries) != 0 {
			t.Fatal("storage/diagnostic fixture gained learned decisions")
		}
	}
}

func assertPendingCombinationHistory(t *testing.T, store *stateStore, want runtimeHistorySnapshot, version model.StateVersion) {
	t.Helper()
	got, gotVersion, err := store.runtimeHistory.Load(store.runtimeHistoryRef)
	if err != nil || gotVersion != version || !reflect.DeepEqual(got, want) {
		t.Fatalf("persisted history/version differs: got %#v want %#v, equal %t, error %v", gotVersion, version, reflect.DeepEqual(got, want), err)
	}
}

func assertPendingCombinationSQL(t *testing.T, store *stateStore, want runtimeHistorySnapshot, version model.StateVersion) {
	t.Helper()
	assertPendingCombinationHistory(t, store, want, version)
	for id, profile := range want.Profiles {
		for _, partition := range []struct {
			table string
			count int
		}{{"runtime_history_observations", len(profile.Observations)}, {"runtime_history_metric_samples", len(profile.MetricSamples)}, {"runtime_history_changes", len(profile.RuntimeChanges)}} {
			var count int
			if err := store.coreState.history.db.QueryRow("SELECT count(*) FROM "+partition.table+" WHERE profile_id=?", id).Scan(&count); err != nil || count != partition.count {
				t.Fatalf("actual SQL %s[%s] = %d, want %d, error %v", partition.table, id, count, partition.count, err)
			}
		}
		var sequence uint64
		if err := store.coreState.history.db.QueryRow("SELECT change_sequence FROM runtime_history_profiles WHERE profile_id=?", id).Scan(&sequence); err != nil || sequence != profile.RuntimeChangeSequence {
			t.Fatalf("actual SQL change sequence = %d, want %d, error %v", sequence, profile.RuntimeChangeSequence, err)
		}
	}
	metadata, err := readCoreStateMetadata(store.coreState.history.db)
	if err != nil || metadata.version != version || metadata.reference != store.runtimeHistoryRef {
		t.Fatalf("SQL business/history boundary mismatch: %#v error %v", metadata.version, err)
	}
}

func assertPendingCombinationReceipt(t *testing.T, svc *Service, request CoreMutationExecuteRequest, want *CoreMutationOutcome) {
	t.Helper()
	got, err := svc.QueryCoreMutation(context.Background(), CoreMutationQueryRequest{LogicalID: request.LogicalID})
	if err != nil || got.State != MutationStateCommitted || got.StateVersion != want.StateVersion || !reflect.DeepEqual(got.Result, want.Result) || got.PayloadSHA256 != request.PayloadSHA256 {
		t.Fatalf("public durable receipt = %#v, error %v", got, err)
	}
}
