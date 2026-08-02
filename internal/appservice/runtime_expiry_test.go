package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestReconcileExpiredDecisionCachesCommitsRemovalAndNextDeadline(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	now := time.Unix(1_700_000_000, 0)
	seedExpiryStateForTest(t, store, profile.ID, now.Unix())
	before := stateVersionForExpiryTest(store)

	result, err := svc.reconcileExpiredDecisionCachesAt(
		context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: profile.ID},
		now,
	)
	if err != nil {
		t.Fatalf("reconcile expiry: %v", err)
	}
	if !result.Changed || result.ExpiredDecisionCount != 1 {
		t.Fatalf("expiry result = %#v, want one changed decision", result)
	}
	if result.CommittedUnixSeconds != now.Unix() {
		t.Fatalf("expiry committed time = %d, want %d", result.CommittedUnixSeconds, now.Unix())
	}
	if result.CommittedStateVersion.Lineage != before.Lineage ||
		result.CommittedStateVersion.Generation != before.Generation+1 {
		t.Fatalf("expiry StateVersion = %#v, want successor of %#v", result.CommittedStateVersion, before)
	}
	if result.NextDecisionExpiryUnixSeconds != now.Unix()+60 {
		t.Fatalf("next expiry = %d, want %d", result.NextDecisionExpiryUnixSeconds, now.Unix()+60)
	}

	assertExpiryStateForTest(t, store, profile.ID, now.Unix())
	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload file store: %v", err)
	}
	assertExpiryStateForTest(t, reloaded, profile.ID, now.Unix())
	if got := stateVersionForExpiryTest(reloaded); got != result.CommittedStateVersion {
		t.Fatalf("reloaded StateVersion = %#v, want %#v", got, result.CommittedStateVersion)
	}

	replayed, err := newServiceWithStore(reloaded).reconcileExpiredDecisionCachesAt(
		context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: profile.ID},
		now,
	)
	if err != nil {
		t.Fatalf("replay expiry: %v", err)
	}
	if replayed.Changed || replayed.ExpiredDecisionCount != 0 ||
		replayed.CommittedStateVersion != result.CommittedStateVersion ||
		replayed.CommittedUnixSeconds != 0 {
		t.Fatalf("expiry replay = %#v, want unchanged version", replayed)
	}
}

func TestFilterMetricSamplesForDecisionCachesRemovesAllNormalizedExpiredMatches(t *testing.T) {
	samples := []model.MetricSample{
		{MatchKind: "domain", MatchValue: " expired.example ", FailureReason: "first"},
		{MatchKind: "DOMAIN-SUFFIX", MatchValue: "example.org", FailureReason: "second"},
		{MatchKind: "DOMAIN", MatchValue: "future.example", FailureReason: "retained"},
	}
	caches := []model.DecisionCache{
		{MatchKind: " DOMAIN ", MatchValue: "expired.example"},
		{MatchKind: "domain-suffix", MatchValue: " example.org "},
		{MatchKind: "DOMAIN", MatchValue: "expired.example"},
	}

	filtered := filterMetricSamplesForDecisionCaches(samples, caches)
	if len(filtered) != 1 || filtered[0].FailureReason != "retained" {
		t.Fatalf("filtered metric samples = %#v, want only retained sample", filtered)
	}
	if filtered[0].MatchValue != "future.example" {
		t.Fatalf("retained metric sample was mutated: %#v", filtered[0])
	}
}

func TestFilterMetricSamplesForDecisionCachesWithoutExpiredCachesKeepsSlice(t *testing.T) {
	samples := []model.MetricSample{{MatchKind: "DOMAIN", MatchValue: "kept.example"}}
	filtered := filterMetricSamplesForDecisionCaches(samples, nil)
	if len(filtered) != 1 || &filtered[0] != &samples[0] {
		t.Fatalf("unchanged metric samples = %#v, want original slice", filtered)
	}
}

func TestReconcileExpiredDecisionCachesAbsorbsPendingRuntimeBatchFirst(t *testing.T) {
	svc, store, _ := newTransactionalServiceForTest()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	now := time.Unix(1_700_000_000, 0)
	seedExpiryStateForTest(t, store, profile.ID, now.Unix())
	before := stateVersionForExpiryTest(store)

	store.mu.Lock()
	store.lastRuntimeSaveAt = time.Now()
	provenanceVersion := store.versionLocked()
	err := store.mutateAndSaveRuntimeLocked(func() {
		store.state.Observations[profile.ID] = append(
			store.state.Observations[profile.ID],
			storedRuntimeObservationsForTest(
				profile.ID,
				provenanceVersion,
				[]model.RuntimeObservation{{ID: "pending-before-expiry"}},
			)...,
		)
	})
	pending := store.runtimeSavePending
	store.mu.Unlock()
	if err != nil || !pending {
		t.Fatalf("schedule pending batch = pending %t error %v", pending, err)
	}

	result, err := svc.reconcileExpiredDecisionCachesAt(
		context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: profile.ID},
		now,
	)
	if err != nil {
		t.Fatalf("reconcile after pending batch: %v", err)
	}
	if !result.Changed || result.CommittedStateVersion.Generation != before.Generation+2 {
		t.Fatalf("pending+expiry result = %#v, want two committed generations after %#v", result, before)
	}
	store.mu.Lock()
	deferred := store.runtimeSavePending || store.runtimeSaveBaseline != nil
	observations := cloneRuntimeObservations(store.state.Observations[profile.ID])
	store.mu.Unlock()
	if deferred || len(observations) != 1 || observations[0].ID != "pending-before-expiry" {
		t.Fatalf("absorbed pending state = deferred %t observations %#v", deferred, observations)
	}
}

func TestReconcileExpiredDecisionCachesStopsAfterPendingFlushRollback(t *testing.T) {
	svc, store, _ := newTransactionalServiceForTest()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	now := time.Unix(1_700_000_000, 0)
	seedExpiryStateForTest(t, store, profile.ID, now.Unix())
	history := installFaultRuntimeHistoryStoreForTest(store)
	committedBeforePending := stateSnapshotForTest(store)

	store.mu.Lock()
	store.lastRuntimeSaveAt = time.Now()
	provenanceVersion := store.versionLocked()
	err := store.mutateAndSaveRuntimeLocked(func() {
		store.state.Observations[profile.ID] = append(
			store.state.Observations[profile.ID],
			storedRuntimeObservationsForTest(
				profile.ID,
				provenanceVersion,
				[]model.RuntimeObservation{{ID: "pending-flush-failure"}},
			)...,
		)
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("schedule pending batch: %v", err)
	}
	assertRuntimeBatchPendingForTest(t, store)
	history.failNextCommit(errors.New("injected pending expiry flush failure"))

	result, err := svc.reconcileExpiredDecisionCachesAt(
		context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: profile.ID},
		now,
	)
	if result != nil || err == nil ||
		!errors.Is(err, ErrDecisionCacheExpiryPersistence) ||
		!strings.Contains(err.Error(), "injected pending expiry flush failure") {
		t.Fatalf("pending flush expiry = result %#v error %v", result, err)
	}
	assertStoreStateForTest(t, store, committedBeforePending)
	store.mu.Lock()
	deferred := store.runtimeSavePending || store.runtimeSaveBaseline != nil || store.runtimeSaveTimer != nil
	store.mu.Unlock()
	if deferred {
		t.Fatal("failed pending flush left deferred batch metadata installed")
	}
}

func TestReconcileExpiredDecisionCachesRollsBackPreInstallFailure(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	now := time.Unix(1_700_000_000, 0)
	seedExpiryStateForTest(t, store, profile.ID, now.Unix())
	beforeState := stateSnapshotForTest(store)
	beforeVersion := stateVersionForExpiryTest(store)
	backend.failNext(errors.New("injected expiry persistence failure"))

	result, err := svc.reconcileExpiredDecisionCachesAt(
		context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: profile.ID},
		now,
	)
	if result != nil || err == nil ||
		!errors.Is(err, ErrDecisionCacheExpiryPersistence) ||
		!strings.Contains(err.Error(), "injected expiry persistence failure") {
		t.Fatalf("expiry failure = result %#v error %v", result, err)
	}
	assertStoreStateForTest(t, store, beforeState)
	if got := stateVersionForExpiryTest(store); got != beforeVersion {
		t.Fatalf("failed expiry StateVersion = %#v, want %#v", got, beforeVersion)
	}
}

func TestReconcileExpiredDecisionCachesReportsInstalledUncertainCommit(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	now := time.Unix(1_700_000_000, 0)
	seedExpiryStateForTest(t, store, profile.ID, now.Unix())
	before := stateVersionForExpiryTest(store)
	backend.failNext(&snapshotCommitError{err: errors.New("injected expiry directory sync failure")})

	result, err := svc.reconcileExpiredDecisionCachesAt(
		context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: profile.ID},
		now,
	)
	if result != nil || err == nil ||
		!errors.Is(err, ErrDecisionCacheExpiryPersistence) || !snapshotWasReplaced(err) {
		t.Fatalf("uncertain expiry = result %#v error %v", result, err)
	}
	assertExpiryStateForTest(t, store, profile.ID, now.Unix())
	installed := stateVersionForExpiryTest(store)
	if installed.Generation != before.Generation+1 {
		t.Fatalf("installed uncertain version = %#v, want successor of %#v", installed, before)
	}

	retry, err := svc.reconcileExpiredDecisionCachesAt(
		context.Background(),
		model.ReconcileExpiredDecisionCachesRequest{ProfileID: profile.ID},
		now,
	)
	if err != nil {
		t.Fatalf("retry uncertain expiry: %v", err)
	}
	if retry.Changed || retry.ExpiredDecisionCount != 0 ||
		retry.CommittedStateVersion.Generation != installed.Generation+1 {
		t.Fatalf("repaired uncertain retry = %#v, installed %#v", retry, installed)
	}
}

func seedExpiryStateForTest(t *testing.T, store *stateStore, profileID string, nowUnixSeconds int64) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	version := store.versionLocked()
	err := store.mutateAndSaveLocked(func() {
		store.state.DecisionCache[profileID] = []model.DecisionCache{
			{
				ID:           "cache-expired",
				ProfileID:    profileID,
				MatchKind:    "DOMAIN",
				MatchValue:   "expired.example",
				SelectedPath: model.PathRef{Type: "direct"},
				Strategy:     "balanced",
				ExpiresAt:    nowUnixSeconds,
			},
			{
				ID:           "cache-future",
				ProfileID:    profileID,
				MatchKind:    "DOMAIN",
				MatchValue:   "future.example",
				SelectedPath: model.PathRef{Type: "direct"},
				Strategy:     "balanced",
				ExpiresAt:    nowUnixSeconds + 60,
			},
		}
		store.state.MetricSamples[profileID] = storedMetricSamplesForTest(profileID, version, []model.MetricSample{
			{ProfileID: profileID, MatchKind: "DOMAIN", MatchValue: "expired.example", Path: model.PathRef{Type: "direct"}, Success: true},
			{ProfileID: profileID, MatchKind: "DOMAIN", MatchValue: "future.example", Path: model.PathRef{Type: "direct"}, Success: true},
		})
	})
	if err != nil {
		t.Fatalf("seed expiry state: %v", err)
	}
}

func assertExpiryStateForTest(t *testing.T, store *stateStore, profileID string, nowUnixSeconds int64) {
	t.Helper()
	store.mu.Lock()
	caches := cloneDecisionCaches(store.state.DecisionCache[profileID])
	samples := cloneMetricSamples(store.state.MetricSamples[profileID])
	changes := cloneRuntimeChanges(store.state.RuntimeChanges[profileID])
	store.mu.Unlock()
	if len(caches) != 1 || caches[0].ID != "cache-future" {
		t.Fatalf("retained expiry caches = %#v", caches)
	}
	wantSamples := storedMetricSamplesForTest(profileID, stateVersionForExpiryTest(store), []model.MetricSample{{
		ID:         "test-state-metric-2",
		ProfileID:  profileID,
		MatchKind:  "DOMAIN",
		MatchValue: "future.example",
		Path:       model.PathRef{Type: "direct"},
		Success:    true,
	}})
	if !reflect.DeepEqual(samples, wantSamples) {
		t.Fatalf("retained expiry samples = %#v, want %#v", samples, wantSamples)
	}
	if len(changes) != 1 || changes[0].Action != "expire" ||
		changes[0].TargetID != "cache-expired" || changes[0].CreatedAt != nowUnixSeconds {
		t.Fatalf("expiry history = %#v", changes)
	}
}

func stateVersionForExpiryTest(store *stateStore) model.StateVersion {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.versionLocked()
}
