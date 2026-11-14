package appservice

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestPendingRuntimeBaselineIsolatesBusinessTransactions(t *testing.T) {
	directory := t.TempDir()
	svc, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	store := svc.stateStore()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	now := time.Now()
	request := mutationRequestForTest(t, now, 970001, CoreMutationRenameProfile, model.RenameProfileRequest{
		ProfileID: profile.ID, SourceName: "committed.yaml", Owner: profileCatalogMutationOwnerForTest(t, svc, profile.ID),
	})
	receipt := executeMutationForTest(t, svc, request, now)
	if receipt.State != MutationStateCommitted {
		t.Fatalf("seed journal: %v", receipt.State)
	}
	committed := stateSnapshotForTest(store)
	pendingCombinationObservation(t, svc, profile.ID, "deferred", 19)
	pending := stateSnapshotForTest(store)
	func() {
		store.mu.Lock()
		defer store.mu.Unlock()
		checkShared := func() {
			t.Helper()
			b := store.runtimeSaveBaseline
			if b == nil || !store.runtimeSaveBaselineSharedBusiness ||
				!sameMapHeader(b.Profiles, store.state.Profiles) || !sameMapHeader(b.MutationJournal, store.state.MutationJournal) ||
				!reflect.DeepEqual(*b, committed.state) {
				t.Fatal("pending baseline does not share the intact committed business state")
			}
		}
		checkShared()
		if err := store.mutateAndSaveIfChangedLocked(func() bool {
			// A no-op can replace a map by an equivalent value.
			store.state.Profiles = cloneStateMap(store.state.Profiles)
			return false
		}); err != nil {
			t.Fatal(err)
		}
		checkShared()
		changeBusiness := func() {
			store.state.Profiles[profile.ID].Profile.SourceName = "rejected.yaml"
			store.state.MutationJournal[request.LogicalID].Payload[0] = '!'
			delete(store.state.MutationJournal, request.LogicalID)
			if store.runtimeSaveBaselineSharedBusiness || !reflect.DeepEqual(*store.runtimeSaveBaseline, committed.state) {
				t.Fatal("business mutation reached the pending rollback baseline")
			}
		}
		rejected := errors.New("rejected candidate")
		if err := store.mutateAndSaveErrLocked(func() error {
			changeBusiness()
			return rejected
		}); !errors.Is(err, rejected) {
			t.Fatalf("candidate error = %v", err)
		}
		checkShared()
		if err := store.mutateAndSaveIfChangedLocked(func() bool {
			changeBusiness()
			store.state.MutationJournalGeneration = 0 // SQLite must reject this write.
			return true
		}); err == nil || persistenceWasInstalled(err) {
			t.Fatalf("expected pre-install failure, got %v", err)
		}
		checkShared()
	}()
	assertStoreStateForTest(t, store, pending)
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	flushed := stateSnapshotForTest(store)
	if flushed.stateVersion.Generation != committed.stateVersion.Generation+1 || !reflect.DeepEqual(flushed.state, pending.state) {
		t.Fatal("flush did not commit exactly the pending telemetry")
	}

	// An invalid telemetry row forces a second batch to roll back at flush.
	func() {
		store.mu.Lock()
		defer store.mu.Unlock()
		if store.runtimeSaveBaselineSharedBusiness {
			t.Fatal("installed batch retained the sharing flag")
		}
		store.lastRuntimeSaveAt = time.Now()
		if err := store.mutateAndSaveRuntimeLocked(func() {
			store.state.Observations[profile.ID] = []model.RuntimeObservation{{ID: "missing-profile"}}
		}); err != nil {
			t.Fatal(err)
		}
		if err := store.flushPendingRuntimeSaveLocked(); err == nil || persistenceWasInstalled(err) || store.runtimeSaveBaselineSharedBusiness {
			t.Fatalf("invalid telemetry rollback: %v, shared=%t", err, store.runtimeSaveBaselineSharedBusiness)
		}
	}()
	assertStoreStateForTest(t, store, flushed)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	assertPendingCombinationSQL(t, reopened.stateStore(), runtimeHistoryFromState(flushed.state), flushed.stateVersion)
	assertPendingCombinationReceipt(t, reopened, request, receipt)
	if got := reopened.stateStore().state.Profiles[profile.ID].Profile.SourceName; got != "committed.yaml" {
		t.Fatalf("persisted profile name = %q", got)
	}
}

func TestRuntimeBaselineAllocationsIndependentOfBusinessSize(t *testing.T) {
	allocations := func(profiles, receipts int) float64 {
		state := emptyState()
		state.Observations["runtime"] = []model.RuntimeObservation{{ID: "one"}}
		state.MetricSamples["runtime"] = []model.MetricSample{{ID: "sample"}}
		for i := range profiles {
			id := fmt.Sprint(i)
			state.Profiles[id] = storedProfile{Profile: &model.Profile{ID: id, Rules: []model.RouteRule{{Kind: "MATCH"}}}}
		}
		for i := range receipts {
			state.MutationJournal[fmt.Sprint(i)] = storedMutationRecord{Payload: []byte("{}")}
		}
		var clone stateFile
		allocs := testing.AllocsPerRun(50, func() { clone = cloneStateFileForRuntimeMutation(state) })
		if !sameMapHeader(clone.Profiles, state.Profiles) || !sameMapHeader(clone.MutationJournal, state.MutationJournal) ||
			sameMapHeader(clone.Observations, state.Observations) || sameMapHeader(clone.MetricSamples, state.MetricSamples) {
			t.Fatal("incorrect ownership of runtime or business maps")
		}
		return allocs
	}
	small, large := allocations(1, 1), allocations(256, 4096)
	t.Logf("1 profile / 1 receipt: %.0f allocs/clone; 256 profiles / 4096 receipts: %.0f allocs/clone", small, large)
	if large != small {
		t.Fatal("profile or journal size changed runtime baseline allocations")
	}
}

func TestMetricLearningReadsUnnormalizedBusinessState(t *testing.T) {
	svc := New()
	profile := saveTransactionProfileForTest(t, svc, transactionProfileContent(t))
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	store.state.RuntimePolicy[profile.ID] = model.RuntimePolicy{Enabled: true}
	store.state.RuleOverlays[profile.ID] = []model.RuleOverlay{{Kind: "domain", Value: "sample.example"}}
	before := cloneStateFile(store.state)
	// The learning path needs defaults even when reading a legacy projection.
	svc.rebuildDecisionCachesLockedAt(store, profile.ID, 1000)
	if !reflect.DeepEqual(store.state.RuntimePolicy, before.RuntimePolicy) ||
		!reflect.DeepEqual(store.state.RuleOverlays, before.RuleOverlays) {
		t.Fatal("telemetry wrote normalized policy or overlays back to desired state")
	}
}

func TestStateTransactionRollsBackSynchronousServiceMutations(t *testing.T) {
	content := transactionProfileContent(t)

	t.Run("create", func(t *testing.T) {
		svc, store, backend := newTransactionalServiceForTest()
		before := stateSnapshotForTest(store)
		backend.failNext(errors.New("injected create failure"))

		if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "create.yaml", Content: content}); err == nil {
			t.Fatal("SaveProfile error = nil, want injected commit failure")
		}
		assertStoreStateForTest(t, store, before)
	})

	t.Run("nested update", func(t *testing.T) {
		svc, store, backend := newTransactionalServiceForTest()
		profile := saveTransactionProfileForTest(t, svc, content)
		before := stateSnapshotForTest(store)
		backend.failNext(errors.New("injected update failure"))

		if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
			ProfileID:  profile.ID,
			SourceName: "renamed.yaml",
		}); err == nil {
			t.Fatal("RenameProfile error = nil, want injected commit failure")
		}
		assertStoreStateForTest(t, store, before)
	})

	t.Run("delete", func(t *testing.T) {
		svc, store, backend := newTransactionalServiceForTest()
		profile := saveTransactionProfileForTest(t, svc, content)
		store.mu.Lock()
		store.state.RuleOverlays[profile.ID] = []model.RuleOverlay{{
			ID:             "rule-one",
			ProfileID:      profile.ID,
			Enabled:        true,
			Kind:           "DOMAIN",
			Value:          "delete.example",
			CandidatePaths: []model.PathRef{{Type: "direct"}},
		}}
		store.state.Observations[profile.ID] = storedRuntimeObservationsForTest(profile.ID, store.versionLocked(), []model.RuntimeObservation{{
			ID:      "observation-one",
			Chain:   []string{"proxy-a", "proxy-b"},
			Host:    "delete.example",
			Suspect: true,
		}})
		store.state.RuntimeChanges[profile.ID] = []model.RuntimeChange{{
			ID:                    "change-one",
			ProfileID:             profile.ID,
			PreviousRuntimePolicy: &model.RuntimePolicy{CandidatePaths: []model.PathRef{{Type: "direct"}}},
			PreviousRuleOverlay:   &model.RuleOverlay{FixedPath: &model.PathRef{Type: "direct"}},
		}}
		store.state.RuntimeChangeSequence[profile.ID] = 1
		if err := store.saveLocked(); err != nil {
			store.mu.Unlock()
			t.Fatalf("seed delete state: %v", err)
		}
		store.mu.Unlock()
		before := stateSnapshotForTest(store)
		backend.failNext(errors.New("injected delete failure"))

		if _, err := svc.deleteProfileDirectForTest(context.Background(), model.ProfileIDRequest{ProfileID: profile.ID}); err == nil {
			t.Fatal("DeleteProfile error = nil, want injected commit failure")
		}
		assertStoreStateForTest(t, store, before)
	})
}

func TestStateTransactionKeepsInstalledSnapshotOnUncertainCommit(t *testing.T) {
	content := transactionProfileContent(t)
	svc, store, backend := newTransactionalServiceForTest()
	backend.failNext(&snapshotCommitError{err: errors.New("injected directory sync failure")})

	_, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "uncertain.yaml",
		Content:    content,
	})
	if err == nil || !snapshotWasReplaced(err) {
		t.Fatalf("SaveProfile error = %v, want replaced-but-uncertain error", err)
	}

	store.mu.Lock()
	stored := len(store.state.Profiles) == 1
	generation := store.version.Generation
	committed := append([]byte(nil), store.committedSnapshot...)
	pending := store.runtimeSavePending
	baseline := store.runtimeSaveBaseline
	store.mu.Unlock()
	if !stored || generation != 2 {
		t.Fatalf("installed in-memory state = stored %t generation %d, want true/2", stored, generation)
	}
	if pending || baseline != nil {
		t.Fatalf("installed save retained runtime batch metadata: pending=%t baseline=%v", pending, baseline != nil)
	}
	if got := backend.currentSnapshot(); !reflect.DeepEqual(got, committed) {
		t.Fatalf("backend current and committed snapshot differ after uncertain commit")
	}
}

func TestRuntimeConfigProjectionDoesNotConsumePersistenceFailure(t *testing.T) {
	content := transactionProfileContent(t)
	svc, store, backend := newTransactionalServiceForTest()
	profile := saveTransactionProfileForTest(t, svc, content)

	store.mu.Lock()
	store.state.RuntimePolicy[profile.ID] = model.RuntimePolicy{
		ProfileID:       profile.ID,
		Enabled:         true,
		CandidatePaths:  []model.PathRef{{Type: " group ", Name: " SELECT "}},
		Strategy:        " ",
		ProbeExpected:   " ",
		CacheTTLSeconds: -1,
	}
	if err := store.saveLocked(); err != nil {
		store.mu.Unlock()
		t.Fatalf("seed unnormalized runtime policy: %v", err)
	}
	store.mu.Unlock()
	before := stateSnapshotForTest(store)
	backend.failNext(errors.New("injected persistence failure"))

	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatalf("RuntimeConfig projection: %v", err)
	}
	if config.RuntimePolicy.Strategy != defaultStrategy ||
		config.RuntimePolicy.CacheTTLSeconds != defaultCacheTTLSeconds {
		t.Fatalf("RuntimeConfig did not normalize its returned projection: %#v", config.RuntimePolicy)
	}
	assertStoreStateForTest(t, store, before)

	// A read must not touch the snapshot backend. The injected failure therefore
	// remains pending and is consumed by the next real transaction.
	if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
		ProfileID:  profile.ID,
		SourceName: "must-not-commit.yaml",
	}); err == nil || !strings.Contains(err.Error(), "injected persistence failure") {
		t.Fatalf("RenameProfile error = %v, want injected persistence failure", err)
	}
	assertStoreStateForTest(t, store, before)
}

func TestStateTransactionDeferredRuntimeFailureRestoresBatchBaseline(t *testing.T) {
	content := transactionProfileContent(t)
	svc, store, _ := newTransactionalServiceForTest()
	profile := saveTransactionProfileForTest(t, svc, content)
	history := installFaultRuntimeHistoryStoreForTest(store)
	before := stateSnapshotForTest(store)
	history.failNextCommit(errors.New("injected deferred failure"))

	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:      "deferred-one",
			Host:    "deferred.example",
			Suspect: true,
			Reason:  "transaction evidence",
		}},
	}); err != nil {
		t.Fatalf("schedule runtime observation: %v", err)
	}
	assertRuntimeBatchPendingForTest(t, store)
	flushRuntimeBatchForTest(store)

	assertStoreStateForTest(t, store, before)
	store.mu.Lock()
	deferredErr := store.runtimeSaveErr
	pending := store.runtimeSavePending
	baseline := store.runtimeSaveBaseline
	store.mu.Unlock()
	if deferredErr == nil || !strings.Contains(deferredErr.Error(), "injected deferred failure") {
		t.Fatalf("runtimeSaveErr = %v, want deferred commit failure", deferredErr)
	}
	if pending || baseline != nil {
		t.Fatalf("failed runtime batch was not cleared: pending=%t baseline=%v", pending, baseline != nil)
	}

	if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
		ProfileID:  profile.ID,
		SourceName: "must-not-apply.yaml",
	}); err == nil || !strings.Contains(err.Error(), "injected deferred failure") {
		t.Fatalf("next synchronous mutation error = %v, want deferred failure", err)
	}
	assertStoreStateForTest(t, store, before)
	if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
		ProfileID:  profile.ID,
		SourceName: "retry.yaml",
	}); err != nil {
		t.Fatalf("retry synchronous mutation: %v", err)
	}
}

func TestStateTransactionDeferredUncertainCommitKeepsInstalledBatch(t *testing.T) {
	content := transactionProfileContent(t)
	svc, store, _ := newTransactionalServiceForTest()
	profile := saveTransactionProfileForTest(t, svc, content)
	history := installFaultRuntimeHistoryStoreForTest(store)
	initialGeneration := storeGenerationForTest(store)
	history.failNextCommit(&runtimeHistoryTransactionError{
		operation: "injected commit",
		err:       errors.New("injected deferred SQLite commit failure"),
	})

	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:      "installed-one",
			Host:    "installed.example",
			Suspect: true,
			Reason:  "transaction evidence",
		}},
	}); err != nil {
		t.Fatalf("schedule runtime observation: %v", err)
	}
	flushRuntimeBatchForTest(store)
	installed := stateSnapshotForTest(store)
	if got := observationHosts(installed.state.Observations[profile.ID]); !reflect.DeepEqual(got, []string{"installed.example"}) {
		t.Fatalf("installed observations = %#v, want installed.example", got)
	}
	if installed.stateVersion.Generation != initialGeneration+1 {
		t.Fatalf("generation after uncertain runtime commit = %d, want %d", installed.stateVersion.Generation, initialGeneration+1)
	}
	store.mu.Lock()
	deferredErr := store.runtimeSaveErr
	store.mu.Unlock()
	if deferredErr == nil || !persistenceWasInstalled(deferredErr) {
		t.Fatalf("runtimeSaveErr = %v, want installed-or-uncertain error", deferredErr)
	}

	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profile.ID,
		Observations: []model.RuntimeObservation{{
			ID:      "must-not-apply",
			Host:    "next.example",
			Suspect: true,
			Reason:  "transaction evidence",
		}},
	}); err == nil || !persistenceWasInstalled(err) {
		t.Fatalf("next runtime report error = %v, want prior uncertain commit error", err)
	}
	assertStoreStateForTest(t, store, installed)
}

func TestStateTransactionMemoryStoreDoesNotSchedulePersistence(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	err := store.mutateAndSaveRuntimeLocked(func() {
		store.state.LastProfileID = "memory-profile"
	})
	state := store.state
	pending := store.runtimeSavePending
	timer := store.runtimeSaveTimer
	baseline := store.runtimeSaveBaseline
	store.mu.Unlock()

	if err != nil || state.LastProfileID != "memory-profile" {
		t.Fatalf("memory mutation = state %q error %v", state.LastProfileID, err)
	}
	if pending || timer != nil || baseline != nil {
		t.Fatalf("memory store scheduled persistence: pending=%t timer=%v baseline=%v", pending, timer != nil, baseline != nil)
	}
}

func TestCloneStateFileIsDeepAndPreservesEmptySlices(t *testing.T) {
	fixedPath := model.PathRef{Type: "direct"}
	state := emptyState()
	state.Profiles["profile"] = storedProfile{
		Profile: &model.Profile{
			ID: "profile",
			Nodes: []model.Node{{
				Tags:       []string{"tag"},
				Attributes: map[string]string{"key": "value"},
			}},
			ProxyGroups: []model.ProxyGroup{{Proxies: []string{"DIRECT"}}},
			Warnings:    make([]string, 0),
		},
	}
	state.RuntimePolicy["profile"] = model.RuntimePolicy{CandidatePaths: []model.PathRef{{Type: "direct"}}}
	state.RuleOverlays["profile"] = []model.RuleOverlay{{
		CandidatePaths: []model.PathRef{{Type: "direct"}},
		FixedPath:      &fixedPath,
	}}
	state.Observations["profile"] = []model.RuntimeObservation{{Chain: []string{"DIRECT"}}}
	state.RuntimeChanges["profile"] = []model.RuntimeChange{{
		PreviousRuntimePolicy: &model.RuntimePolicy{CandidatePaths: []model.PathRef{{Type: "direct"}}},
		PreviousRuleOverlay:   &model.RuleOverlay{CandidatePaths: []model.PathRef{{Type: "direct"}}, FixedPath: &fixedPath},
		PreviousDecisionCache: &model.DecisionCache{ID: "cache"},
		PreviousMetricSamples: []model.MetricSample{{MatchValue: "example.com"}},
	}}

	clone := cloneStateFile(state)
	state.Profiles["profile"].Profile.Nodes[0].Tags[0] = "changed"
	state.Profiles["profile"].Profile.Nodes[0].Attributes["key"] = "changed"
	state.Profiles["profile"].Profile.ProxyGroups[0].Proxies[0] = "changed"
	policy := state.RuntimePolicy["profile"]
	policy.CandidatePaths[0].Type = "changed"
	state.RuntimePolicy["profile"] = policy
	state.RuleOverlays["profile"][0].CandidatePaths[0].Type = "changed"
	state.RuleOverlays["profile"][0].FixedPath.Type = "changed"
	state.Observations["profile"][0].Chain[0] = "changed"
	state.RuntimeChanges["profile"][0].PreviousRuntimePolicy.CandidatePaths[0].Type = "changed"
	state.RuntimeChanges["profile"][0].PreviousRuleOverlay.FixedPath.Type = "changed"
	state.RuntimeChanges["profile"][0].PreviousDecisionCache.ID = "changed"
	state.RuntimeChanges["profile"][0].PreviousMetricSamples[0].MatchValue = "changed"

	stored := clone.Profiles["profile"]
	if stored.Profile.Nodes[0].Tags[0] != "tag" || stored.Profile.Nodes[0].Attributes["key"] != "value" ||
		stored.Profile.ProxyGroups[0].Proxies[0] != "DIRECT" {
		t.Fatalf("cloned profile shares mutable storage: %#v", stored)
	}
	if stored.Profile.Warnings == nil || len(stored.Profile.Warnings) != 0 {
		t.Fatalf("empty non-nil slice was not preserved: %#v", stored.Profile.Warnings)
	}
	if clone.RuntimePolicy["profile"].CandidatePaths[0].Type != "direct" ||
		clone.RuleOverlays["profile"][0].CandidatePaths[0].Type != "direct" ||
		clone.RuleOverlays["profile"][0].FixedPath.Type != "direct" ||
		clone.Observations["profile"][0].Chain[0] != "DIRECT" {
		t.Fatalf("cloned runtime state shares mutable storage: %#v", clone)
	}
	change := clone.RuntimeChanges["profile"][0]
	if change.PreviousRuntimePolicy.CandidatePaths[0].Type != "direct" ||
		change.PreviousRuleOverlay.FixedPath.Type != "direct" ||
		change.PreviousDecisionCache.ID != "cache" ||
		change.PreviousMetricSamples[0].MatchValue != "example.com" {
		t.Fatalf("cloned runtime change shares mutable storage: %#v", change)
	}
}

func TestStateTransactionAllHelpersConsumeDeferredErrorBeforeMutation(t *testing.T) {
	tests := []struct {
		name string
		run  func(*stateStore, *bool) error
	}{
		{
			name: "synchronous",
			run: func(store *stateStore, invoked *bool) error {
				return store.mutateAndSaveLocked(func() { *invoked = true })
			},
		},
		{
			name: "conditional",
			run: func(store *stateStore, invoked *bool) error {
				return store.mutateAndSaveIfChangedLocked(func() bool {
					*invoked = true
					return true
				})
			},
		},
		{
			name: "runtime",
			run: func(store *stateStore, invoked *bool) error {
				return store.mutateAndSaveRuntimeLocked(func() { *invoked = true })
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, store, _ := newTransactionalServiceForTest()
			store.mu.Lock()
			store.runtimeSaveErr = errors.New("deferred poison")
			invoked := false
			err := test.run(store, &invoked)
			remainingErr := store.runtimeSaveErr
			store.mu.Unlock()
			if err == nil || !strings.Contains(err.Error(), "deferred poison") {
				t.Fatalf("helper error = %v, want deferred poison", err)
			}
			if invoked {
				t.Fatal("mutation callback ran before deferred error was consumed")
			}
			if remainingErr != nil {
				t.Fatalf("runtimeSaveErr = %v, want consumed", remainingErr)
			}
		})
	}
}

func TestStateTransactionSynchronousSaveCoordinatesPendingRuntimeBatch(t *testing.T) {
	content := transactionProfileContent(t)

	t.Run("failed sync preserves pending batch", func(t *testing.T) {
		svc, store, backend := newTransactionalServiceForTest()
		profile := saveTransactionProfileForTest(t, svc, content)
		beforeBatch := stateSnapshotForTest(store)
		if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
			ProfileID: profile.ID,
			Observations: []model.RuntimeObservation{{
				ID:      "pending-one",
				Host:    "pending.example",
				Suspect: true,
				Reason:  "transaction evidence",
			}},
		}); err != nil {
			t.Fatalf("schedule runtime batch: %v", err)
		}
		pendingState := stateSnapshotForTest(store)
		backend.failNext(errors.New("injected synchronous failure"))

		if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
			ProfileID:  profile.ID,
			SourceName: "must-not-commit.yaml",
		}); err == nil || !strings.Contains(err.Error(), "injected synchronous failure") {
			t.Fatalf("RenameProfile error = %v, want injected failure", err)
		}
		assertStoreStateForTest(t, store, pendingState)
		store.mu.Lock()
		pending := store.runtimeSavePending
		baseline := store.runtimeSaveBaseline
		store.mu.Unlock()
		if !pending || baseline == nil || !reflect.DeepEqual(*baseline, beforeBatch.state) {
			t.Fatalf("pending batch metadata changed after sync failure: pending=%t baseline_matches=%t", pending, baseline != nil && reflect.DeepEqual(*baseline, beforeBatch.state))
		}

		flushRuntimeBatchForTest(store)
		store.mu.Lock()
		gotName := store.state.Profiles[profile.ID].Profile.SourceName
		gotHosts := observationHosts(store.state.Observations[profile.ID])
		store.mu.Unlock()
		if gotName != "transaction.yaml" || !reflect.DeepEqual(gotHosts, []string{"pending.example"}) {
			t.Fatalf("flushed pending state = name %q hosts %#v", gotName, gotHosts)
		}
	})

	t.Run("successful sync absorbs pending batch", func(t *testing.T) {
		svc, store, _ := newTransactionalServiceForTest()
		profile := saveTransactionProfileForTest(t, svc, content)
		if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
			ProfileID: profile.ID,
			Observations: []model.RuntimeObservation{{
				ID:      "pending-two",
				Host:    "absorbed.example",
				Suspect: true,
				Reason:  "transaction evidence",
			}},
		}); err != nil {
			t.Fatalf("schedule runtime batch: %v", err)
		}
		if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
			ProfileID:  profile.ID,
			SourceName: "absorbed.yaml",
		}); err != nil {
			t.Fatalf("commit synchronous mutation: %v", err)
		}

		store.mu.Lock()
		pending := store.runtimeSavePending
		timer := store.runtimeSaveTimer
		baseline := store.runtimeSaveBaseline
		gotName := store.state.Profiles[profile.ID].Profile.SourceName
		gotHosts := observationHosts(store.state.Observations[profile.ID])
		store.mu.Unlock()
		if pending || timer != nil || baseline != nil {
			t.Fatalf("successful sync left pending batch metadata: pending=%t timer=%v baseline=%v", pending, timer != nil, baseline != nil)
		}
		if gotName != "absorbed.yaml" || !reflect.DeepEqual(gotHosts, []string{"absorbed.example"}) {
			t.Fatalf("absorbed state = name %q hosts %#v", gotName, gotHosts)
		}
	})
}

type transactionalStoreSnapshot struct {
	state             stateFile
	stateVersion      model.StateVersion
	committedSnapshot []byte
}

func stateSnapshotForTest(store *stateStore) transactionalStoreSnapshot {
	store.mu.Lock()
	defer store.mu.Unlock()
	return transactionalStoreSnapshot{
		state:             cloneStateFile(store.state),
		stateVersion:      store.version,
		committedSnapshot: append([]byte(nil), store.committedSnapshot...),
	}
}

func assertStoreStateForTest(t *testing.T, store *stateStore, want transactionalStoreSnapshot) {
	t.Helper()
	got := stateSnapshotForTest(store)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("store state changed after failed transaction\n got: %#v\nwant: %#v", got, want)
	}
}

func assertRuntimeBatchPendingForTest(t *testing.T, store *stateStore) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	if !store.runtimeSavePending || store.runtimeSaveTimer == nil || store.runtimeSaveBaseline == nil {
		t.Fatalf("runtime batch metadata = pending %t timer %v baseline %v, want all present", store.runtimeSavePending, store.runtimeSaveTimer != nil, store.runtimeSaveBaseline != nil)
	}
}

func flushRuntimeBatchForTest(store *stateStore) {
	store.mu.Lock()
	if store.runtimeSaveTimer != nil {
		store.runtimeSaveTimer.Stop()
		store.runtimeSaveTimer = nil
	}
	store.mu.Unlock()
	store.flushRuntimeSave()
}

func storeGenerationForTest(store *stateStore) uint64 {
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.version.Generation
}

func newTransactionalServiceForTest() (*Service, *stateStore, *faultSnapshotBackend) {
	backend := &faultSnapshotBackend{}
	store := newTestStoreWithBackend(backend)
	return newServiceWithStore(store), store, backend
}

func newTestStoreWithBackend(backend snapshotBackend) *stateStore {
	return &stateStore{
		backend:               backend,
		state:                 emptyState(),
		version:               mustNewStateVersion(),
		profileContentStaging: newMemoryProfileContentStagingStore(),
		profileContentBlobs:   newMemoryProfileContentBlobStore(),
	}
}

func transactionProfileContent(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read profile fixture: %v", err)
	}
	return string(content)
}

func saveTransactionProfileForTest(t *testing.T, svc *Service, content string) *model.Profile {
	t.Helper()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "transaction.yaml",
		Content:    content,
	})
	if err != nil {
		t.Fatalf("save transaction profile: %v", err)
	}
	return profile
}

func TestMemoryTransactionsAdvanceGenerationAndProtectExhaustion(t *testing.T) {
	store := newMemoryStore()
	store.mu.Lock()
	defer store.mu.Unlock()

	if err := store.mutateAndSaveLocked(func() { store.state.LastProfileID = "first" }); err != nil {
		t.Fatalf("first mutation: %v", err)
	}
	if store.version.Generation != 2 {
		t.Fatalf("generation after mutation = %d, want 2", store.version.Generation)
	}
	if err := store.mutateAndSaveIfChangedLocked(func() bool { return false }); err != nil {
		t.Fatalf("no-op mutation: %v", err)
	}
	if store.version.Generation != 2 {
		t.Fatalf("generation after no-op = %d, want 2", store.version.Generation)
	}
	if err := store.mutateAndSaveIfChangedLocked(func() bool {
		store.state.LastProfileID = "second"
		return true
	}); err != nil {
		t.Fatalf("changed conditional mutation: %v", err)
	}
	if err := store.mutateAndSaveRuntimeLocked(func() { store.state.LastProfileID = "third" }); err != nil {
		t.Fatalf("runtime mutation: %v", err)
	}
	if store.version.Generation != 4 {
		t.Fatalf("generation after three changes = %d, want 4", store.version.Generation)
	}

	store.version.Generation = ^uint64(0)
	if err := store.mutateAndSaveLocked(func() { store.state.LastProfileID = "overflow" }); err == nil {
		t.Fatal("overflow mutation error = nil")
	}
	if store.state.LastProfileID != "third" {
		t.Fatalf("state after rejected overflow = %q, want third", store.state.LastProfileID)
	}
	if err := store.mutateAndSaveIfChangedLocked(func() bool { return false }); err != nil {
		t.Fatalf("no-op at exhausted generation: %v", err)
	}
	if err := store.mutateAndSaveIfChangedLocked(func() bool {
		store.state.LastProfileID = "overflow"
		return true
	}); err == nil {
		t.Fatal("conditional overflow mutation error = nil")
	}
	if store.state.LastProfileID != "third" {
		t.Fatalf("state after rejected conditional overflow = %q, want third", store.state.LastProfileID)
	}
}

type faultSnapshotBackend struct {
	mu       sync.Mutex
	current  []byte
	previous []byte
	nextErr  error
}

type faultRuntimeHistoryStore struct {
	runtimeHistoryStore
	mu      sync.Mutex
	nextErr error
}

func installFaultRuntimeHistoryStoreForTest(store *stateStore) *faultRuntimeHistoryStore {
	store.mu.Lock()
	defer store.mu.Unlock()
	fault := &faultRuntimeHistoryStore{runtimeHistoryStore: store.runtimeHistory}
	store.runtimeHistory = fault
	return fault
}

func (store *faultRuntimeHistoryStore) Commit(
	reference runtimeHistoryReference,
	delta runtimeHistoryDelta,
	version model.StateVersion,
) error {
	store.mu.Lock()
	err := store.nextErr
	store.nextErr = nil
	store.mu.Unlock()
	if err == nil {
		return store.runtimeHistoryStore.Commit(reference, delta, version)
	}
	if runtimeHistoryTransactionMayHaveCommitted(err) {
		if commitErr := store.runtimeHistoryStore.Commit(reference, delta, version); commitErr != nil {
			return errors.Join(err, commitErr)
		}
	}
	return err
}

func (store *faultRuntimeHistoryStore) failNextCommit(err error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.nextErr = err
}

func (b *faultSnapshotBackend) ReadCurrent() ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.current == nil {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), b.current...), nil
}

func (b *faultSnapshotBackend) ReadPrevious() ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.previous == nil {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), b.previous...), nil
}

func (b *faultSnapshotBackend) Commit(current, previous []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	err := b.nextErr
	b.nextErr = nil
	if err == nil || snapshotWasReplaced(err) {
		b.current = append(b.current[:0], current...)
		b.previous = append(b.previous[:0], previous...)
	}
	return err
}

func (b *faultSnapshotBackend) failNext(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.nextErr = err
}

func (b *faultSnapshotBackend) currentSnapshot() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.current...)
}
