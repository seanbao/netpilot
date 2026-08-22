package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

var mutationTestNow = time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC)

func TestCoreMutationJournalPristineListUsesEmptyArray(t *testing.T) {
	list, err := New().listCoreMutationsAt(
		context.Background(),
		CoreMutationListRequest{},
		mutationTestNow,
	)
	if err != nil {
		t.Fatalf("list pristine mutation journal: %v", err)
	}
	if list.Mutations == nil || len(list.Mutations) != 0 {
		t.Fatalf("pristine mutations = %#v, want non-nil empty list", list.Mutations)
	}
	wantFloor := mutationTestNow.Add(-mutationMaxRecoveryHorizon).UnixMilli()
	if list.DedupeFloorUnixMS != wantFloor || list.SnapshotVersion.Generation != initialMutationJournalGeneration+1 {
		t.Fatalf(
			"pristine recovery metadata = floor %d generation %d",
			list.DedupeFloorUnixMS,
			list.SnapshotVersion.Generation,
		)
	}
	encoded, err := json.Marshal(list)
	if err != nil {
		t.Fatalf("marshal pristine mutation list: %v", err)
	}
	if !strings.Contains(string(encoded), `"mutations":[]`) {
		t.Fatalf("pristine mutation JSON = %s, want empty array", encoded)
	}
}

func TestCoreMutationJournalExecutesReplaysAndConflicts(t *testing.T) {
	svc := New()
	content := mutationProfileContent(t)
	save := mutationRequestForTest(t, mutationTestNow, 1, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "journal.yaml",
		Content:    content,
	})

	first := executeMutationForTest(t, svc, save, mutationTestNow)
	if first.State != MutationStateCommitted || first.Terminal == false || first.Replayed || first.StateVersion.Generation != 3 {
		t.Fatalf("first outcome = %#v", first)
	}
	savedProfileID := mutationResultProfileIDForTest(t, first)
	store := svc.stateStore()
	store.mu.Lock()
	_, savedProfileExists := store.state.Profiles[savedProfileID]
	if store.version.Generation != 3 || store.state.MutationJournalGeneration != 3 || len(store.state.MutationJournal) != 1 || len(store.state.Profiles) != 1 || !savedProfileExists {
		t.Fatalf("first transaction state = generation %d journal %d profiles %d", store.version.Generation, len(store.state.MutationJournal), len(store.state.Profiles))
	}
	storedPayload := string(store.state.MutationJournal[save.LogicalID].Payload)
	store.mu.Unlock()
	if !strings.Contains(storedPayload, "journal.yaml") {
		t.Fatalf("journal did not retain the exact canonical payload: %s", storedPayload)
	}

	replayed := executeMutationForTest(t, svc, save, mutationTestNow.Add(time.Second))
	if !replayed.Replayed || replayed.StateVersion.Generation != first.StateVersion.Generation || !reflect.DeepEqual(replayed.Result, first.Result) {
		t.Fatalf("replayed outcome = %#v, want original %#v", replayed, first)
	}
	if got := storeGenerationForTest(store); got != 3 {
		t.Fatalf("replay advanced generation to %d", got)
	}
	store.mu.Lock()
	journalGeneration := store.state.MutationJournalGeneration
	store.mu.Unlock()
	if journalGeneration != 3 {
		t.Fatalf("replay advanced mutation journal generation to %d, want 3", journalGeneration)
	}

	query, err := svc.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: save.LogicalID}, mutationTestNow.Add(2*time.Second))
	if err != nil || query.State != MutationStateCommitted || !reflect.DeepEqual(query.Result, first.Result) {
		t.Fatalf("query = %#v error %v", query, err)
	}

	conflict := mutationRequestForTest(t, mutationTestNow, 2, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "different.yaml",
		Content:    content,
	})
	conflict.LogicalID = save.LogicalID
	conflict.CreatedUnixMS = save.CreatedUnixMS
	conflict.ExpiresUnixMS = save.ExpiresUnixMS
	if _, err := svc.executeCoreMutationAt(context.Background(), conflict, mutationTestNow.Add(3*time.Second)); err == nil || !strings.Contains(err.Error(), "mutation conflict") {
		t.Fatalf("conflicting execute error = %v", err)
	}
	if got := storeGenerationForTest(store); got != 3 {
		t.Fatalf("conflict advanced generation to %d", got)
	}
	if savedProfileID == "" {
		t.Fatal("save mutation omitted its profile ID")
	}
}

func TestCoreMutationProfileUpdateClearsChangedConfigEvidenceAndLiveObservations(t *testing.T) {
	svc := New()
	content := mutationProfileContent(t)
	create := mutationRequestForTest(t, mutationTestNow, 800, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "created.yaml",
		Content:    content,
	})
	created := executeMutationForTest(t, svc, create, mutationTestNow)
	profileID := mutationResultProfileIDForTest(t, created)
	store := svc.stateStore()
	overlay := model.RuleOverlay{ID: "rule-keep", ProfileID: profileID, Name: "keep", Enabled: true}
	store.mu.Lock()
	stored := store.state.Profiles[profileID]
	policy := store.state.RuntimePolicy[profileID]
	store.state.RuleOverlays[profileID] = []model.RuleOverlay{overlay}
	store.state.DecisionCache[profileID] = []model.DecisionCache{{ID: "cache-stale"}}
	store.state.Observations[profileID] = []model.RuntimeObservation{{ID: "observation-stale"}}
	store.state.MetricSamples[profileID] = []model.MetricSample{{ID: "metric-stale"}}
	store.state.RuntimeChanges[profileID] = []model.RuntimeChange{{ID: "change-stale"}}
	store.liveRuntimeObservationsLocked(profileID)["connection-stale"] = processRuntimeObservation{
		observation: model.RuntimeObservation{ID: "connection-stale"},
		seenAt:      1,
	}
	expectedContentSHA256 := stored.Profile.ContentSHA256
	store.mu.Unlock()

	update := mutationRequestForTest(t, mutationTestNow, 801, CoreMutationSaveProfile, model.ImportProfileRequest{
		ProfileID:                    &profileID,
		SourceName:                   "updated.yaml",
		Content:                      content + "\n# changed through journal\n",
		ExpectedProfileContentSHA256: &expectedContentSHA256,
	})
	updated := executeMutationForTest(t, svc, update, mutationTestNow.Add(time.Second))
	if updated.State != MutationStateCommitted ||
		mutationResultProfileIDForTest(t, updated) != profileID {
		t.Fatalf("profile update outcome = %#v", updated)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.state.DecisionCache[profileID]) != 0 ||
		len(store.state.Observations[profileID]) != 0 ||
		len(store.state.MetricSamples[profileID]) != 0 ||
		len(store.state.RuntimeChanges[profileID]) != 0 {
		t.Fatal("journal profile update retained stale derived state")
	}
	if !reflect.DeepEqual(store.state.RuntimePolicy[profileID], policy) ||
		!reflect.DeepEqual(store.state.RuleOverlays[profileID], []model.RuleOverlay{overlay}) {
		t.Fatal("journal profile update discarded explicit RuntimePolicy or RuleOverlays")
	}
	if _, exists := store.liveObservations[profileID]; exists {
		t.Fatal("journal profile update retained process-local live observations")
	}
}

func TestCoreMutationJournalRejectsNonCanonicalFingerprintWithoutReservation(t *testing.T) {
	svc := New()
	request := mutationRequestForTest(t, mutationTestNow, 3, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "fingerprint.yaml",
		Content:    mutationProfileContent(t),
	})
	request.PayloadFingerprint = "sha256:" + strings.Repeat("0", 64)

	if _, err := svc.executeCoreMutationAt(context.Background(), request, mutationTestNow); err == nil ||
		!strings.Contains(err.Error(), "payload_fingerprint does not match") {
		t.Fatalf("non-canonical fingerprint error = %v", err)
	}
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.version.Generation != 1 || len(store.state.MutationJournal) != 0 || len(store.state.Profiles) != 0 {
		t.Fatalf(
			"non-canonical fingerprint changed state: generation=%d journal=%d profiles=%d",
			store.version.Generation,
			len(store.state.MutationJournal),
			len(store.state.Profiles),
		)
	}
}

func TestProfileMutationPayloadsRejectNonCanonicalSourceNames(t *testing.T) {
	tests := []struct {
		name      string
		operation CoreMutationOperation
		payload   any
	}{
		{
			name:      "save control character",
			operation: CoreMutationSaveProfile,
			payload: model.ImportProfileRequest{
				SourceName: "poisoned\nprofile.yaml",
				Content:    mutationProfileContent(t),
			},
		},
		{
			name:      "rename control character",
			operation: CoreMutationRenameProfile,
			payload: model.RenameProfileRequest{
				ProfileID:  "profile_000102030405060708090a0b0c0d0e0f",
				SourceName: "poisoned\x00profile.yaml",
			},
		},
		{
			name:      "rename padded",
			operation: CoreMutationRenameProfile,
			payload: model.RenameProfileRequest{
				ProfileID:  "profile_000102030405060708090a0b0c0d0e0f",
				SourceName: " renamed.yaml ",
			},
		},
		{
			name:      "save oversized",
			operation: CoreMutationSaveProfile,
			payload: model.ImportProfileRequest{
				SourceName: strings.Repeat("s", 513),
				Content:    mutationProfileContent(t),
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw, err := json.Marshal(test.payload)
			if err != nil {
				t.Fatalf("marshal mutation payload: %v", err)
			}
			if canonical, _, err := canonicalCoreMutationPayload(
				test.operation,
				raw,
			); err == nil {
				t.Fatalf("non-canonical source name produced payload %s", canonical)
			}
		})
	}
}

func TestCoreMutationJournalCommitsEveryProfileOperationAtomically(t *testing.T) {
	svc := New()
	content := mutationProfileContent(t)
	save := mutationRequestForTest(t, mutationTestNow, 10, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "atomic.yaml",
		Content:    content,
	})
	savedOutcome := executeMutationForTest(t, svc, save, mutationTestNow)
	savedProfileID := mutationResultProfileIDForTest(t, savedOutcome)

	activate := mutationRequestForTest(t, mutationTestNow, 11, CoreMutationActivateProfile, model.ProfileIDRequest{ProfileID: savedProfileID})
	activated := executeMutationForTest(t, svc, activate, mutationTestNow.Add(time.Second))
	rename := mutationRequestForTest(t, mutationTestNow, 12, CoreMutationRenameProfile, model.RenameProfileRequest{
		ProfileID:  savedProfileID,
		SourceName: "renamed.yaml",
		Owner:      profileCatalogMutationOwnerForTest(t, svc, savedProfileID),
	})
	renamed := executeMutationForTest(t, svc, rename, mutationTestNow.Add(2*time.Second))
	deleteRequest := mutationRequestForTest(t, mutationTestNow, 13, CoreMutationDeleteProfile, model.DeleteProfileRequest{
		ProfileID: savedProfileID,
		Owner:     profileCatalogMutationOwnerForTest(t, svc, savedProfileID),
	})
	deleted := executeMutationForTest(t, svc, deleteRequest, mutationTestNow.Add(3*time.Second))

	if activated.StateVersion.Generation != 5 || renamed.StateVersion.Generation != 7 || deleted.StateVersion.Generation != 9 {
		t.Fatalf("terminal generations = activate %d rename %d delete %d", activated.StateVersion.Generation, renamed.StateVersion.Generation, deleted.StateVersion.Generation)
	}
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.version.Generation != 9 || len(store.state.MutationJournal) != 4 || len(store.state.Profiles) != 0 {
		t.Fatalf("final state = generation %d journal %d profiles %d", store.version.Generation, len(store.state.MutationJournal), len(store.state.Profiles))
	}
	for _, request := range []CoreMutationExecuteRequest{save, activate, rename, deleteRequest} {
		record := store.state.MutationJournal[request.LogicalID]
		if record.State != MutationStateCommitted || record.TerminalVersion.Generation == 0 {
			t.Fatalf("record %s = %#v", request.Operation, record)
		}
	}
}

func TestCoreMutationPublicRecoveryAPIAndErrorClassification(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Millisecond)
	svc := New()
	request := mutationRequestForTest(t, base, 14, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "public-recovery.yaml",
		Content:    mutationProfileContent(t),
	})
	committed, err := svc.ExecuteCoreMutation(context.Background(), request)
	if err != nil {
		t.Fatalf("execute public Core mutation: %v", err)
	}
	queried, err := svc.QueryCoreMutation(
		context.Background(),
		CoreMutationQueryRequest{LogicalID: request.LogicalID},
	)
	if err != nil {
		t.Fatalf("query public Core mutation: %v", err)
	}
	resumed, err := svc.ResumeCoreMutation(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: request.LogicalID},
	)
	if err != nil {
		t.Fatalf("resume public Core mutation: %v", err)
	}
	if queried.State != MutationStateCommitted || !resumed.Replayed ||
		!reflect.DeepEqual(queried.Result, committed.Result) ||
		!reflect.DeepEqual(resumed.Result, committed.Result) {
		t.Fatalf("public recovery outcomes = query %#v resume %#v commit %#v", queried, resumed, committed)
	}

	cause := errors.New("durable write failed")
	classified := newMutationAPIError("persistence_failed", "mutation_journal", true, cause)
	info, ok := ClassifyMutationError(classified)
	if !ok || info.Code != "persistence_failed" || info.Field != "mutation_journal" || !info.Retryable {
		t.Fatalf("classified mutation error = %#v, %t", info, ok)
	}
	if !errors.Is(classified, cause) {
		t.Fatal("classified mutation error does not unwrap its cause")
	}
	if _, ok := ClassifyMutationError(cause); ok {
		t.Fatal("plain error was classified as a mutation API error")
	}
}

func TestCoreMutationJournalReplaysTerminalRejection(t *testing.T) {
	svc := New()
	request := mutationRequestForTest(t, mutationTestNow, 20, CoreMutationDeleteProfile, model.ProfileIDRequest{ProfileID: "missing-profile"})
	first := executeMutationForTest(t, svc, request, mutationTestNow)
	second := executeMutationForTest(t, svc, request, mutationTestNow.Add(time.Second))
	if first.State != MutationStateRejectedTerminal || first.ErrorCode != "conflict" || !first.Terminal {
		t.Fatalf("first rejection = %#v", first)
	}
	if second.State != MutationStateRejectedTerminal || !second.Replayed || second.Error != first.Error {
		t.Fatalf("replayed rejection = %#v", second)
	}
	if got := storeGenerationForTest(svc.stateStore()); got != 3 {
		t.Fatalf("rejected replay generation = %d, want 3", got)
	}
}

func TestCoreMutationJournalSurvivesReloadAndDoesNotExposePayload(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	content := mutationProfileContent(t)
	request := mutationRequestForTest(t, mutationTestNow, 30, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "reload.yaml",
		Content:    content,
	})
	first := executeMutationForTest(t, svc, request, mutationTestNow)
	statePath := filepath.Join(dataDir, runtimeHistoryDatabaseName)
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatalf("stat Core database: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("Core database mode = %v, want 0600", info.Mode().Perm())
	}
	var persistedPayload []byte
	if err := store.coreState.history.db.QueryRow(
		"SELECT payload FROM core_mutation_journal WHERE logical_id = ?",
		request.LogicalID,
	).Scan(&persistedPayload); err != nil || !bytesContain(persistedPayload, []byte("reload.yaml")) {
		t.Fatalf("Core database omitted exact private payload: error %v", err)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload file store: %v", err)
	}
	reloadedService := newServiceWithStore(reloaded)
	replay := executeMutationForTest(t, reloadedService, request, mutationTestNow.Add(time.Second))
	if !replay.Replayed || !reflect.DeepEqual(replay.Result, first.Result) || reloaded.version.Generation != 3 {
		t.Fatalf("reloaded replay = %#v generation %d", replay, reloaded.version.Generation)
	}
	query, err := reloadedService.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: request.LogicalID}, mutationTestNow.Add(time.Second))
	if err != nil {
		t.Fatalf("query reloaded mutation: %v", err)
	}
	list, err := reloadedService.listCoreMutationsAt(context.Background(), CoreMutationListRequest{}, mutationTestNow.Add(time.Second))
	if err != nil {
		t.Fatalf("list reloaded mutations: %v", err)
	}
	public, err := json.Marshal([]any{query, list})
	if err != nil || strings.Contains(string(public), "fake-password") || strings.Contains(string(public), "00000000-0000-4000-8000-000000000000") {
		t.Fatalf("public journal views exposed exact payload: %s error %v", public, err)
	}
}

func TestCoreMutationJournalRecoversReservationAfterTerminalCommitFailure(t *testing.T) {
	backend := &nthFaultSnapshotBackend{failAt: 2, failErr: errors.New("injected terminal commit failure")}
	store := newTestStoreWithBackend(backend)
	svc := newServiceWithStore(store)
	request := mutationRequestForTest(t, mutationTestNow, 40, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "recover.yaml",
		Content:    mutationProfileContent(t),
	})

	first := executeMutationForTest(t, svc, request, mutationTestNow)
	if first.State != MutationStateReserved || first.ErrorCode != "persistence_failed" || first.Terminal {
		t.Fatalf("failed terminal outcome = %#v", first)
	}
	store.mu.Lock()
	if store.version.Generation != 2 || len(store.state.Profiles) != 0 || store.state.MutationJournal[request.LogicalID].State != MutationStateReserved {
		t.Fatalf("rollback state = generation %d profiles %d record %#v", store.version.Generation, len(store.state.Profiles), store.state.MutationJournal[request.LogicalID])
	}
	store.mu.Unlock()

	reloaded := newTestStoreWithBackend(backend)
	reloaded.profileContentBlobs = store.profileContentBlobs
	reloaded.runtimeHistory = store.runtimeHistory
	if err := reloaded.load(); err != nil {
		t.Fatalf("reload reserved journal: %v", err)
	}
	// This journal-only fault backend has no filesystem data directory. Share
	// the private pin owner so the test models the production file-backed pin
	// that survives a process restart.
	reloaded.profileContentStaging = store.profileContentStaging
	resumed, err := newServiceWithStore(reloaded).resumeCoreMutationAt(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: request.LogicalID},
		mutationTestNow.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("resume persisted reservation without caller payload: %v", err)
	}
	if resumed.State != MutationStateCommitted || resumed.Replayed || resumed.StateVersion.Generation != 3 {
		t.Fatalf("resumed outcome = %#v", resumed)
	}
	reloaded.mu.Lock()
	defer reloaded.mu.Unlock()
	if len(reloaded.state.Profiles) != 1 || reloaded.state.MutationJournal[request.LogicalID].State != MutationStateCommitted {
		t.Fatalf("resumed durable state = profiles %d record %#v", len(reloaded.state.Profiles), reloaded.state.MutationJournal[request.LogicalID])
	}
}

func TestCoreMutationProfileCatalogOwnerMismatchRejectsDurablyWithoutBusinessChange(t *testing.T) {
	operations := []struct {
		name      string
		operation CoreMutationOperation
		payload   func(string, *model.ProfileCatalogMutationOwner) any
	}{
		{
			name:      "rename",
			operation: CoreMutationRenameProfile,
			payload: func(profileID string, owner *model.ProfileCatalogMutationOwner) any {
				return model.RenameProfileRequest{
					ProfileID:  profileID,
					SourceName: "must-not-be-renamed.yaml",
					Owner:      owner,
				}
			},
		},
		{
			name:      "delete",
			operation: CoreMutationDeleteProfile,
			payload: func(profileID string, owner *model.ProfileCatalogMutationOwner) any {
				return model.DeleteProfileRequest{
					ProfileID: profileID,
					Owner:     owner,
				}
			},
		},
	}
	mismatches := []struct {
		name   string
		mutate func(*model.ProfileCatalogMutationOwner)
	}{
		{
			name: "lineage",
			mutate: func(owner *model.ProfileCatalogMutationOwner) {
				if owner.CatalogStateVersion.Lineage != "s1:"+strings.Repeat("f", 32) {
					owner.CatalogStateVersion.Lineage = "s1:" + strings.Repeat("f", 32)
				} else {
					owner.CatalogStateVersion.Lineage = "s1:" + strings.Repeat("e", 32)
				}
			},
		},
		{
			name: "version",
			mutate: func(owner *model.ProfileCatalogMutationOwner) {
				owner.CatalogStateVersion.Generation++
			},
		},
		{
			name: "active_profile",
			mutate: func(owner *model.ProfileCatalogMutationOwner) {
				owner.CatalogActiveProfileID = "profile_other"
				owner.Summary.Active = false
			},
		},
		{
			name: "summary",
			mutate: func(owner *model.ProfileCatalogMutationOwner) {
				owner.Summary.SourceName = "stale-summary.yaml"
			},
		},
	}

	for operationIndex, operation := range operations {
		for mismatchIndex, mismatch := range mismatches {
			t.Run(operation.name+"/"+mismatch.name, func(t *testing.T) {
				backend := &nthFaultSnapshotBackend{}
				store := newTestStoreWithBackend(backend)
				svc := newServiceWithStore(store)
				save := mutationRequestForTest(
					t,
					mutationTestNow,
					6000+operationIndex*100+mismatchIndex*10,
					CoreMutationSaveProfile,
					model.ImportProfileRequest{
						SourceName: "owner-cas.yaml",
						Content:    mutationProfileContent(t),
					},
				)
				saved := executeMutationForTest(t, svc, save, mutationTestNow)
				profileID := mutationResultProfileIDForTest(t, saved)
				owner := profileCatalogMutationOwnerForTest(t, svc, profileID)
				mismatch.mutate(owner)
				before, err := svc.ListProfiles(context.Background())
				if err != nil {
					t.Fatalf("list profiles before stale mutation: %v", err)
				}
				request := mutationRequestForTest(
					t,
					mutationTestNow.Add(time.Second),
					6001+operationIndex*100+mismatchIndex*10,
					operation.operation,
					operation.payload(profileID, owner),
				)

				rejected := executeMutationForTest(
					t,
					svc,
					request,
					mutationTestNow.Add(time.Second),
				)
				if rejected.State != MutationStateRejectedTerminal ||
					!rejected.Terminal ||
					rejected.Replayed ||
					rejected.ErrorCode != "conflict" ||
					rejected.Error != errProfileCatalogMutationConflict.Error() {
					t.Fatalf("stale owner outcome = %#v", rejected)
				}
				after, err := svc.ListProfiles(context.Background())
				if err != nil {
					t.Fatalf("list profiles after stale mutation: %v", err)
				}
				if after.ActiveProfileID != before.ActiveProfileID ||
					!reflect.DeepEqual(after.Profiles, before.Profiles) {
					t.Fatalf(
						"stale owner changed profile business state: before=%#v after=%#v",
						before,
						after,
					)
				}

				store.mu.Lock()
				record := cloneStoredMutationRecord(store.state.MutationJournal[request.LogicalID])
				generation := store.version.Generation
				journalGeneration := store.state.MutationJournalGeneration
				store.mu.Unlock()
				if record.State != MutationStateRejectedTerminal ||
					record.ErrorCode != "conflict" ||
					record.Error != errProfileCatalogMutationConflict.Error() ||
					record.TerminalVersion != rejected.StateVersion {
					t.Fatalf("durable stale owner record = %#v", record)
				}

				durableStore := reloadMutationStoreForTest(t, backend, store)
				durableService := newServiceWithStore(durableStore)
				if durableStore.version.Generation != generation ||
					durableStore.state.MutationJournalGeneration != journalGeneration {
					t.Fatalf(
						"reloaded stale owner generations = state %d journal %d, want %d/%d",
						durableStore.version.Generation,
						durableStore.state.MutationJournalGeneration,
						generation,
						journalGeneration,
					)
				}
				replayed := executeMutationForTest(
					t,
					durableService,
					request,
					mutationTestNow.Add(2*time.Second),
				)
				if replayed.State != MutationStateRejectedTerminal ||
					!replayed.Terminal ||
					!replayed.Replayed ||
					replayed.ErrorCode != rejected.ErrorCode ||
					replayed.Error != rejected.Error ||
					replayed.StateVersion != rejected.StateVersion {
					t.Fatalf("replayed stale owner outcome = %#v, want %#v", replayed, rejected)
				}
				durableStore.mu.Lock()
				replayGeneration := durableStore.version.Generation
				replayJournalGeneration := durableStore.state.MutationJournalGeneration
				durableStore.mu.Unlock()
				if replayGeneration != generation ||
					replayJournalGeneration != journalGeneration {
					t.Fatalf(
						"stale owner replay advanced generations: state %d -> %d, journal %d -> %d",
						generation,
						replayGeneration,
						journalGeneration,
						replayJournalGeneration,
					)
				}
			})
		}
	}
}

func TestCoreMutationProfileCatalogOwnerRecoveryAfterTerminalCommitFailure(t *testing.T) {
	operations := []struct {
		name      string
		operation CoreMutationOperation
		payload   func(string, *model.ProfileCatalogMutationOwner) any
		assert    func(*testing.T, *model.ProfileList, string, bool)
	}{
		{
			name:      "rename",
			operation: CoreMutationRenameProfile,
			payload: func(profileID string, owner *model.ProfileCatalogMutationOwner) any {
				return model.RenameProfileRequest{
					ProfileID:  profileID,
					SourceName: "recovered-rename.yaml",
					Owner:      owner,
				}
			},
			assert: func(t *testing.T, catalog *model.ProfileList, profileID string, applied bool) {
				t.Helper()
				if len(catalog.Profiles) != 1 || catalog.Profiles[0].ID != profileID {
					t.Fatalf("rename recovery catalog = %#v", catalog)
				}
				wantSourceName := "owner-recovery.yaml"
				if applied {
					wantSourceName = "recovered-rename.yaml"
				}
				if catalog.Profiles[0].SourceName != wantSourceName {
					t.Fatalf(
						"rename recovery source_name = %q, want %q",
						catalog.Profiles[0].SourceName,
						wantSourceName,
					)
				}
			},
		},
		{
			name:      "delete",
			operation: CoreMutationDeleteProfile,
			payload: func(profileID string, owner *model.ProfileCatalogMutationOwner) any {
				return model.DeleteProfileRequest{
					ProfileID: profileID,
					Owner:     owner,
				}
			},
			assert: func(t *testing.T, catalog *model.ProfileList, profileID string, applied bool) {
				t.Helper()
				if applied {
					if len(catalog.Profiles) != 0 || catalog.ActiveProfileID != "" {
						t.Fatalf("delete recovery retained profile %q: %#v", profileID, catalog)
					}
					return
				}
				if len(catalog.Profiles) != 1 ||
					catalog.Profiles[0].ID != profileID ||
					catalog.Profiles[0].SourceName != "owner-recovery.yaml" {
					t.Fatalf("rejected delete recovery changed catalog: %#v", catalog)
				}
			},
		},
	}
	recoveryModes := []struct {
		name         string
		advanceState bool
	}{
		{name: "current_equals_reservation"},
		{name: "state_advanced_after_reservation", advanceState: true},
	}

	for operationIndex, operation := range operations {
		for modeIndex, mode := range recoveryModes {
			t.Run(operation.name+"/"+mode.name, func(t *testing.T) {
				backend := &nthFaultSnapshotBackend{}
				store := newTestStoreWithBackend(backend)
				svc := newServiceWithStore(store)
				save := mutationRequestForTest(
					t,
					mutationTestNow,
					7000+operationIndex*100+modeIndex*10,
					CoreMutationSaveProfile,
					model.ImportProfileRequest{
						SourceName: "owner-recovery.yaml",
						Content:    mutationProfileContent(t),
					},
				)
				saved := executeMutationForTest(t, svc, save, mutationTestNow)
				profileID := mutationResultProfileIDForTest(t, saved)
				owner := profileCatalogMutationOwnerForTest(t, svc, profileID)
				request := mutationRequestForTest(
					t,
					mutationTestNow.Add(time.Second),
					7001+operationIndex*100+modeIndex*10,
					operation.operation,
					operation.payload(profileID, owner),
				)
				failNthSnapshotCommitAfterForTest(
					backend,
					2,
					errors.New("injected owner-aware terminal commit failure"),
				)

				first := executeMutationForTest(
					t,
					svc,
					request,
					mutationTestNow.Add(time.Second),
				)
				if first.State != MutationStateReserved ||
					first.Terminal ||
					first.ErrorCode != "persistence_failed" {
					t.Fatalf("owner-aware failed terminal outcome = %#v", first)
				}
				reservationVersion := first.StateVersion
				store.mu.Lock()
				reservedRecord := cloneStoredMutationRecord(
					store.state.MutationJournal[request.LogicalID],
				)
				store.mu.Unlock()
				if reservedRecord.State != MutationStateReserved ||
					reservedRecord.ReservationVersion != reservationVersion {
					t.Fatalf("owner-aware reservation = %#v", reservedRecord)
				}

				reloaded := reloadMutationStoreForTest(t, backend, store)
				reloadedService := newServiceWithStore(reloaded)
				if reloaded.version != reservationVersion {
					t.Fatalf(
						"reloaded version = %#v, want reservation %#v",
						reloaded.version,
						reservationVersion,
					)
				}
				if mode.advanceState {
					advance := mutationRequestForTest(
						t,
						mutationTestNow.Add(2*time.Second),
						7002+operationIndex*100+modeIndex*10,
						CoreMutationActivateProfile,
						model.ProfileIDRequest{ProfileID: profileID},
					)
					advanced := executeMutationForTest(
						t,
						reloadedService,
						advance,
						mutationTestNow.Add(2*time.Second),
					)
					if advanced.State != MutationStateCommitted ||
						advanced.StateVersion.Generation != reservationVersion.Generation+2 {
						t.Fatalf("intervening state advance = %#v", advanced)
					}
				}
				beforeResume, err := reloadedService.ListProfiles(context.Background())
				if err != nil {
					t.Fatalf("list profiles before resume: %v", err)
				}

				resumed, err := reloadedService.resumeCoreMutationAt(
					context.Background(),
					CoreMutationResumeRequest{LogicalID: request.LogicalID},
					mutationTestNow.Add(3*time.Second),
				)
				if err != nil {
					t.Fatalf("resume owner-aware reservation: %v", err)
				}
				if mode.advanceState {
					if resumed.State != MutationStateRejectedTerminal ||
						!resumed.Terminal ||
						resumed.Replayed ||
						resumed.ErrorCode != "conflict" ||
						resumed.Error != errProfileCatalogMutationConflict.Error() {
						t.Fatalf("advanced owner-aware resume = %#v", resumed)
					}
				} else if resumed.State != MutationStateCommitted ||
					!resumed.Terminal ||
					resumed.Replayed ||
					resumed.ErrorCode != "" {
					t.Fatalf("owner-aware resume = %#v", resumed)
				}
				afterResume, err := reloadedService.ListProfiles(context.Background())
				if err != nil {
					t.Fatalf("list profiles after resume: %v", err)
				}
				if mode.advanceState {
					if afterResume.ActiveProfileID != beforeResume.ActiveProfileID ||
						!reflect.DeepEqual(afterResume.Profiles, beforeResume.Profiles) {
						t.Fatalf(
							"conflicted resume changed profile business state: before=%#v after=%#v",
							beforeResume,
							afterResume,
						)
					}
					operation.assert(t, afterResume, profileID, false)
				} else {
					operation.assert(t, afterResume, profileID, true)
				}

				durableStore := reloadMutationStoreForTest(t, backend, reloaded)
				durableService := newServiceWithStore(durableStore)
				durableGeneration := durableStore.version.Generation
				replayed, err := durableService.resumeCoreMutationAt(
					context.Background(),
					CoreMutationResumeRequest{LogicalID: request.LogicalID},
					mutationTestNow.Add(4*time.Second),
				)
				if err != nil {
					t.Fatalf("replay durable owner-aware terminal: %v", err)
				}
				if !replayed.Replayed ||
					replayed.State != resumed.State ||
					replayed.ErrorCode != resumed.ErrorCode ||
					replayed.Error != resumed.Error ||
					replayed.StateVersion != resumed.StateVersion ||
					durableStore.version.Generation != durableGeneration {
					t.Fatalf(
						"durable owner-aware replay = %#v generation %d -> %d, want %#v",
						replayed,
						durableGeneration,
						durableStore.version.Generation,
						resumed,
					)
				}
			})
		}
	}
}

func TestCoreMutationProfileCatalogPendingOwnerDefersQueryAndListCleanup(t *testing.T) {
	operations := []struct {
		name      string
		operation CoreMutationOperation
		payload   func(string, *model.ProfileCatalogMutationOwner) any
	}{
		{
			name:      "rename",
			operation: CoreMutationRenameProfile,
			payload: func(profileID string, owner *model.ProfileCatalogMutationOwner) any {
				return model.RenameProfileRequest{
					ProfileID:  profileID,
					SourceName: "cleanup-safe-rename.yaml",
					Owner:      owner,
				}
			},
		},
		{
			name:      "delete",
			operation: CoreMutationDeleteProfile,
			payload: func(profileID string, owner *model.ProfileCatalogMutationOwner) any {
				return model.DeleteProfileRequest{
					ProfileID: profileID,
					Owner:     owner,
				}
			},
		},
	}

	for operationIndex, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			backend := &nthFaultSnapshotBackend{}
			store := newTestStoreWithBackend(backend)
			svc := newServiceWithStore(store)
			oldRequest := mutationRequestForTest(
				t,
				mutationTestNow,
				8000+operationIndex*100,
				CoreMutationSaveProfile,
				model.ImportProfileRequest{
					SourceName: "cleanup-owner.yaml",
					Content:    mutationProfileContent(t),
				},
			)
			saved := executeMutationForTest(t, svc, oldRequest, mutationTestNow)
			profileID := mutationResultProfileIDForTest(t, saved)
			owner := profileCatalogMutationOwnerForTest(t, svc, profileID)
			cleanupBoundary := time.UnixMilli(dedupeUntil(oldRequest.CreatedUnixMS))
			reserveAt := cleanupBoundary.Add(-time.Second)
			pendingRequest := mutationRequestForTest(
				t,
				reserveAt,
				8001+operationIndex*100,
				operation.operation,
				operation.payload(profileID, owner),
			)
			failNthSnapshotCommitAfterForTest(
				backend,
				2,
				errors.New("leave owner-aware reservation across cleanup boundary"),
			)
			pending := executeMutationForTest(t, svc, pendingRequest, reserveAt)
			if pending.State != MutationStateReserved ||
				pending.Terminal ||
				pending.ErrorCode != "persistence_failed" {
				t.Fatalf("owner-aware cleanup reservation = %#v", pending)
			}
			cleanupAt := cleanupBoundary.Add(time.Millisecond)
			store.mu.Lock()
			cleanupCandidate := cloneStateFile(store.state)
			versionBeforeReads := store.version
			journalGenerationBeforeReads := store.state.MutationJournalGeneration
			store.mu.Unlock()
			if cleaned, _ := cleanupMutationJournal(
				&cleanupCandidate,
				cleanupAt.UnixMilli(),
			); !cleaned {
				t.Fatal("cleanup precondition failed: no receipt was eligible")
			}
			if _, exists := cleanupCandidate.MutationJournal[oldRequest.LogicalID]; exists {
				t.Fatal("cleanup precondition failed: old receipt was not removable")
			}

			queried, err := svc.queryCoreMutationAt(
				context.Background(),
				CoreMutationQueryRequest{LogicalID: oldRequest.LogicalID},
				cleanupAt,
			)
			if err != nil || queried.LogicalID != oldRequest.LogicalID || !queried.Terminal {
				t.Fatalf("query across deferred cleanup = %#v error %v", queried, err)
			}
			store.mu.Lock()
			versionAfterQuery := store.version
			journalGenerationAfterQuery := store.state.MutationJournalGeneration
			_, oldExistsAfterQuery := store.state.MutationJournal[oldRequest.LogicalID]
			store.mu.Unlock()
			if versionAfterQuery != versionBeforeReads ||
				journalGenerationAfterQuery != journalGenerationBeforeReads ||
				!oldExistsAfterQuery {
				t.Fatalf(
					"query advanced cleanup state: version %#v -> %#v, journal %d -> %d, old receipt retained=%t",
					versionBeforeReads,
					versionAfterQuery,
					journalGenerationBeforeReads,
					journalGenerationAfterQuery,
					oldExistsAfterQuery,
				)
			}

			listed, err := svc.listCoreMutationsAt(
				context.Background(),
				CoreMutationListRequest{},
				cleanupAt,
			)
			if err != nil {
				t.Fatalf("list across deferred cleanup: %v", err)
			}
			if listed.SnapshotVersion != versionBeforeReads {
				t.Fatalf(
					"deferred-cleanup list snapshot = %#v, want %#v",
					listed.SnapshotVersion,
					versionBeforeReads,
				)
			}
			store.mu.Lock()
			versionAfterList := store.version
			journalGenerationAfterList := store.state.MutationJournalGeneration
			pendingRecord := cloneStoredMutationRecord(
				store.state.MutationJournal[pendingRequest.LogicalID],
			)
			_, oldExistsAfterList := store.state.MutationJournal[oldRequest.LogicalID]
			store.mu.Unlock()
			if versionAfterList != versionBeforeReads ||
				journalGenerationAfterList != journalGenerationBeforeReads ||
				!oldExistsAfterList ||
				pendingRecord.State != MutationStateReserved {
				t.Fatalf(
					"list advanced cleanup state: version %#v -> %#v, journal %d -> %d, old receipt retained=%t pending=%#v",
					versionBeforeReads,
					versionAfterList,
					journalGenerationBeforeReads,
					journalGenerationAfterList,
					oldExistsAfterList,
					pendingRecord,
				)
			}

			resumed, err := svc.resumeCoreMutationAt(
				context.Background(),
				CoreMutationResumeRequest{LogicalID: pendingRequest.LogicalID},
				cleanupAt.Add(time.Second),
			)
			if err != nil {
				t.Fatalf("resume after deferred query/list cleanup: %v", err)
			}
			if resumed.State != MutationStateCommitted ||
				!resumed.Terminal ||
				resumed.Replayed ||
				resumed.ErrorCode != "" {
				t.Fatalf("resume after deferred query/list cleanup = %#v", resumed)
			}
			catalog, err := svc.ListProfiles(context.Background())
			if err != nil {
				t.Fatalf("list profiles after deferred cleanup resume: %v", err)
			}
			switch operation.operation {
			case CoreMutationRenameProfile:
				if len(catalog.Profiles) != 1 ||
					catalog.Profiles[0].ID != profileID ||
					catalog.Profiles[0].SourceName != "cleanup-safe-rename.yaml" {
					t.Fatalf("deferred cleanup rename result = %#v", catalog)
				}
			case CoreMutationDeleteProfile:
				if len(catalog.Profiles) != 0 || catalog.ActiveProfileID != "" {
					t.Fatalf("deferred cleanup delete result = %#v", catalog)
				}
			}
		})
	}
}

func TestCoreMutationJournalReloadNormalizesRunningToRecoverableReservation(t *testing.T) {
	backend := &nthFaultSnapshotBackend{failAt: 2, failErr: errors.New("leave a durable reservation")}
	store := newTestStoreWithBackend(backend)
	svc := newServiceWithStore(store)
	request := mutationRequestForTest(t, mutationTestNow, 45, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "running-recovery.yaml",
		Content:    mutationProfileContent(t),
	})
	first := executeMutationForTest(t, svc, request, mutationTestNow)
	if first.State != MutationStateReserved {
		t.Fatalf("precondition outcome = %#v", first)
	}

	backend.mu.Lock()
	var envelope stateEnvelope
	if err := json.Unmarshal(backend.current, &envelope); err != nil {
		backend.mu.Unlock()
		t.Fatalf("decode reserved snapshot: %v", err)
	}
	record := envelope.State.MutationJournal[request.LogicalID]
	record.State = MutationStateRunning
	envelope.State.MutationJournal[request.LogicalID] = record
	encoded, err := json.Marshal(envelope)
	if err != nil {
		backend.mu.Unlock()
		t.Fatalf("encode running snapshot: %v", err)
	}
	backend.current = append(encoded, '\n')
	backend.mu.Unlock()

	reloaded := newTestStoreWithBackend(backend)
	reloaded.profileContentBlobs = store.profileContentBlobs
	reloaded.runtimeHistory = store.runtimeHistory
	if err := reloaded.load(); err != nil {
		t.Fatalf("reload running snapshot: %v", err)
	}
	reloaded.profileContentStaging = store.profileContentStaging
	if got := reloaded.state.MutationJournal[request.LogicalID].State; got != MutationStateReserved {
		t.Fatalf("reloaded running state = %q, want recoverable reserved", got)
	}
	reloadedService := newServiceWithStore(reloaded)
	pending, err := reloadedService.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:   []string{MutationStateReserved, MutationStateRunning, MutationStateUnknown},
		PageSize: 10,
	}, mutationTestNow.Add(time.Second))
	if err != nil || len(pending.Mutations) != 1 || pending.Mutations[0].LogicalID != request.LogicalID || pending.Mutations[0].Terminal {
		t.Fatalf("pending list = %#v error %v", pending, err)
	}
	resumed, err := reloadedService.resumeCoreMutationAt(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: request.LogicalID},
		mutationTestNow.Add(2*time.Second),
	)
	if err != nil {
		t.Fatalf("resume normalized running mutation: %v", err)
	}
	if resumed.State != MutationStateCommitted || resumed.StateVersion.Generation != 4 {
		t.Fatalf("running recovery outcome = %#v", resumed)
	}
}

func TestCoreMutationJournalNormalReservationFailureLeavesNoIntent(t *testing.T) {
	svc, store, backend := newTransactionalServiceForTest()
	backend.failNext(errors.New("injected reservation failure"))
	request := mutationRequestForTest(t, mutationTestNow, 50, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "reservation.yaml",
		Content:    mutationProfileContent(t),
	})
	if _, err := svc.executeCoreMutationAt(context.Background(), request, mutationTestNow); err == nil || !strings.Contains(err.Error(), "injected reservation failure") {
		t.Fatalf("reservation failure error = %v", err)
	}
	store.mu.Lock()
	if store.version.Generation != 1 || len(store.state.MutationJournal) != 0 || len(store.state.Profiles) != 0 {
		t.Fatalf("failed reservation state = generation %d journal %d profiles %d", store.version.Generation, len(store.state.MutationJournal), len(store.state.Profiles))
	}
	store.mu.Unlock()
	completed := executeMutationForTest(t, svc, request, mutationTestNow.Add(time.Second))
	if completed.State != MutationStateCommitted {
		t.Fatalf("retry after reservation failure = %#v", completed)
	}
}

func TestCoreMutationJournalTracksInstalledButDurabilityUncertainTerminalCommit(t *testing.T) {
	backend := &nthFaultSnapshotBackend{
		failAt:  2,
		failErr: &snapshotCommitError{err: errors.New("injected directory sync failure")},
	}
	store := newTestStoreWithBackend(backend)
	svc := newServiceWithStore(store)
	request := mutationRequestForTest(t, mutationTestNow, 55, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "uncertain.yaml",
		Content:    mutationProfileContent(t),
	})
	outcome := executeMutationForTest(t, svc, request, mutationTestNow)
	if outcome.State != MutationStateCommitted || !outcome.DurabilityUncertain || outcome.StateVersion.Generation != 3 {
		t.Fatalf("uncertain terminal outcome = %#v", outcome)
	}
	store.mu.Lock()
	if store.version.Generation != 3 || len(store.state.Profiles) != 1 || store.state.MutationJournal[request.LogicalID].State != MutationStateCommitted {
		t.Fatalf("uncertain installed state = generation %d profiles %d record %#v", store.version.Generation, len(store.state.Profiles), store.state.MutationJournal[request.LogicalID])
	}
	store.mu.Unlock()
	store.profileContentStaging.mu.Lock()
	_, pinRetained := store.profileContentStaging.pins[profileContentIdentity(request.LogicalID)]
	store.profileContentStaging.mu.Unlock()
	if !pinRetained {
		t.Fatal("durability-uncertain terminal released its recovery pin before repair")
	}
	replay := executeMutationForTest(t, svc, request, mutationTestNow.Add(time.Second))
	if !replay.Replayed || replay.State != MutationStateCommitted || replay.DurabilityUncertain || storeGenerationForTest(store) != 4 {
		t.Fatalf("same-process repaired terminal replay = %#v generation %d", replay, storeGenerationForTest(store))
	}
	store.profileContentStaging.mu.Lock()
	_, pinRetained = store.profileContentStaging.pins[profileContentIdentity(request.LogicalID)]
	store.profileContentStaging.mu.Unlock()
	if pinRetained {
		t.Fatal("durability repair retained a terminal mutation pin")
	}
	reloaded := newTestStoreWithBackend(backend)
	reloaded.profileContentBlobs = store.profileContentBlobs
	reloaded.runtimeHistory = store.runtimeHistory
	if err := reloaded.load(); err != nil {
		t.Fatalf("reload uncertain installed terminal: %v", err)
	}
	reloadedReplay := executeMutationForTest(t, newServiceWithStore(reloaded), request, mutationTestNow.Add(2*time.Second))
	if !reloadedReplay.Replayed || reloadedReplay.State != MutationStateCommitted || reloaded.version.Generation != 4 {
		t.Fatalf("reloaded terminal replay = %#v generation %d", reloadedReplay, reloaded.version.Generation)
	}
}

func TestCoreMutationJournalCleanupRetainsExpiredReservationAndRecoveryPin(t *testing.T) {
	backend := &nthFaultSnapshotBackend{
		failAt:  2,
		failErr: errors.New("injected terminal commit failure"),
	}
	store := newTestStoreWithBackend(backend)
	svc := newServiceWithStore(store)
	request := mutationRequestForTest(t, mutationTestNow, 56, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "cleanup-pin.yaml",
		Content:    mutationProfileContent(t),
	})
	first := executeMutationForTest(t, svc, request, mutationTestNow)
	if first.State != MutationStateReserved || first.ErrorCode != "persistence_failed" {
		t.Fatalf("reserved mutation outcome = %#v", first)
	}
	store.profileContentStaging.mu.Lock()
	_, pinExists := store.profileContentStaging.pins[profileContentIdentity(request.LogicalID)]
	store.profileContentStaging.mu.Unlock()
	if !pinExists {
		t.Fatal("reserved mutation did not retain its recovery pin")
	}

	cleanupAt := time.UnixMilli(dedupeUntil(request.CreatedUnixMS) + 1)
	cleaned, err := svc.queryCoreMutationAt(
		context.Background(),
		CoreMutationQueryRequest{LogicalID: request.LogicalID},
		cleanupAt,
	)
	if err != nil || cleaned.State != MutationStateExpired {
		t.Fatalf("cleaned mutation = %#v error %v", cleaned, err)
	}
	store.mu.Lock()
	record, recordExists := store.state.MutationJournal[request.LogicalID]
	store.mu.Unlock()
	if recordExists && record.State != MutationStateReserved {
		t.Fatal("expiry rewrote the unresolved reservation")
	}
	store.profileContentStaging.mu.Lock()
	_, pinExists = store.profileContentStaging.pins[profileContentIdentity(request.LogicalID)]
	store.profileContentStaging.mu.Unlock()
	if !recordExists || !pinExists {
		t.Fatalf("expiry discarded unresolved record/pin = %t/%t", recordExists, pinExists)
	}
}

func TestCoreMutationJournalRetainsMoreThanLegacySixtyFourEntriesAndPaginates(t *testing.T) {
	svc := New()
	content := mutationProfileContent(t)
	requests := make([]CoreMutationExecuteRequest, 65)
	for index := range requests {
		requests[index] = mutationRequestForTest(t, mutationTestNow, 100+index, CoreMutationSaveProfile, model.ImportProfileRequest{
			SourceName: fmt.Sprintf("bulk-%02d.yaml", index),
			Content:    content,
		})
		outcome := executeMutationForTest(t, svc, requests[index], mutationTestNow.Add(time.Duration(index)*time.Millisecond))
		if outcome.State != MutationStateCommitted {
			t.Fatalf("bulk mutation %d = %#v", index, outcome)
		}
	}
	store := svc.stateStore()
	if got := storeGenerationForTest(store); got != 131 {
		t.Fatalf("bulk generation = %d, want 131", got)
	}
	replay := executeMutationForTest(t, svc, requests[0], mutationTestNow.Add(time.Minute))
	if !replay.Replayed || storeGenerationForTest(store) != 131 {
		t.Fatalf("oldest replay = %#v generation %d", replay, storeGenerationForTest(store))
	}

	seen := map[string]bool{}
	token := ""
	for {
		page, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
			States:    []string{MutationStateCommitted},
			PageSize:  17,
			PageToken: token,
		}, mutationTestNow.Add(time.Minute))
		if err != nil {
			t.Fatalf("list page: %v", err)
		}
		for _, item := range page.Mutations {
			if seen[item.LogicalID] {
				t.Fatalf("duplicate paged logical ID %q", item.LogicalID)
			}
			seen[item.LogicalID] = true
		}
		if page.NextPageToken == "" {
			break
		}
		token = page.NextPageToken
	}
	if len(seen) != 65 {
		t.Fatalf("paged mutation count = %d, want 65", len(seen))
	}
}

func TestCoreMutationJournalCapacityFailsClosedForNewIDs(t *testing.T) {
	store := newMemoryStore()
	store.mutationJournalEntryLimit = 2
	svc := newServiceWithStore(store)
	content := mutationProfileContent(t)
	for index := 0; index < 2; index++ {
		request := mutationRequestForTest(t, mutationTestNow, 200+index, CoreMutationSaveProfile, model.ImportProfileRequest{
			SourceName: fmt.Sprintf("capacity-%d.yaml", index),
			Content:    content,
		})
		executeMutationForTest(t, svc, request, mutationTestNow)
	}
	third := mutationRequestForTest(t, mutationTestNow, 203, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "capacity-rejected.yaml",
		Content:    content,
	})
	if _, err := svc.executeCoreMutationAt(context.Background(), third, mutationTestNow); err == nil || !strings.Contains(err.Error(), "capacity exhausted") {
		t.Fatalf("capacity error = %v", err)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.version.Generation != 5 || len(store.state.MutationJournal) != 2 {
		t.Fatalf("capacity state = generation %d journal %d", store.version.Generation, len(store.state.MutationJournal))
	}
	if _, exists := store.state.MutationJournal[third.LogicalID]; exists {
		t.Fatal("capacity-rejected logical ID was reserved")
	}
}

func TestCoreMutationJournalExpiresOnlyAfterDedupeHorizonAndPersistsFloor(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	createdAt := mutationTestNow.Add(-time.Minute)
	expiresAt := createdAt.Add(time.Hour)
	request := mutationRequestWithTimesForTest(t, createdAt, expiresAt, 300, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "expiry.yaml",
		Content:    mutationProfileContent(t),
	})
	executeMutationForTest(t, svc, request, mutationTestNow)

	expired, err := svc.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: request.LogicalID}, expiresAt.Add(time.Millisecond))
	if err != nil || expired.State != MutationStateExpired {
		t.Fatalf("expired query = %#v error %v", expired, err)
	}
	store.mu.Lock()
	_, retained := store.state.MutationJournal[request.LogicalID]
	store.mu.Unlock()
	if !retained {
		t.Fatal("expired handle tombstone was removed before the dedupe horizon")
	}
	store.mu.Lock()
	journalGenerationBeforeCleanup := store.state.MutationJournalGeneration
	store.mu.Unlock()

	afterHorizon := createdAt.Add(mutationMaxRecoveryHorizon).Add(time.Millisecond)
	cleaned, err := svc.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: request.LogicalID}, afterHorizon)
	if err != nil || cleaned.State != MutationStateExpired {
		t.Fatalf("cleaned query = %#v error %v", cleaned, err)
	}
	store.mu.Lock()
	_, retained = store.state.MutationJournal[request.LogicalID]
	floor := store.state.MutationDedupeFloorUnixMS
	generation := store.version.Generation
	journalGeneration := store.state.MutationJournalGeneration
	store.mu.Unlock()
	if retained || floor < request.CreatedUnixMS {
		t.Fatalf("cleanup state = retained %t floor %d, want removed and >= %d", retained, floor, request.CreatedUnixMS)
	}
	if journalGeneration != journalGenerationBeforeCleanup+1 {
		t.Fatalf("cleanup mutation journal generation = %d, want %d", journalGeneration, journalGenerationBeforeCleanup+1)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload dedupe floor: %v", err)
	}
	if reloaded.state.MutationDedupeFloorUnixMS != floor || reloaded.state.MutationJournalGeneration != journalGeneration {
		t.Fatalf(
			"reloaded journal state = floor %d generation %d, want %d/%d",
			reloaded.state.MutationDedupeFloorUnixMS,
			reloaded.state.MutationJournalGeneration,
			floor,
			journalGeneration,
		)
	}
	rolledBackClock := createdAt.Add(30 * time.Minute)
	retry := executeMutationForTest(t, newServiceWithStore(reloaded), request, rolledBackClock)
	if retry.State != MutationStateExpired || reloaded.version.Generation != generation {
		t.Fatalf("clock-rollback retry = %#v generation %d, want expired/%d", retry, reloaded.version.Generation, generation)
	}
}

func TestCoreMutationJournalConcurrentSameIntentExecutesOnce(t *testing.T) {
	svc := New()
	request := mutationRequestForTest(t, mutationTestNow, 400, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "concurrent.yaml",
		Content:    mutationProfileContent(t),
	})
	const callers = 32
	outcomes := make(chan *CoreMutationOutcome, callers)
	errorsFound := make(chan error, callers)
	var group sync.WaitGroup
	for index := 0; index < callers; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			outcome, err := svc.executeCoreMutationAt(context.Background(), request, mutationTestNow)
			if err != nil {
				errorsFound <- err
				return
			}
			outcomes <- outcome
		}()
	}
	group.Wait()
	close(outcomes)
	close(errorsFound)
	for err := range errorsFound {
		t.Fatalf("concurrent execute: %v", err)
	}
	firstCount := 0
	for outcome := range outcomes {
		if outcome.State != MutationStateCommitted {
			t.Fatalf("concurrent outcome = %#v", outcome)
		}
		if !outcome.Replayed {
			firstCount++
		}
	}
	if firstCount != 1 {
		t.Fatalf("non-replayed outcomes = %d, want 1", firstCount)
	}
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.version.Generation != 3 || len(store.state.MutationJournal) != 1 || len(store.state.Profiles) != 1 {
		t.Fatalf("concurrent state = generation %d journal %d profiles %d", store.version.Generation, len(store.state.MutationJournal), len(store.state.Profiles))
	}
}

func TestCoreMutationJournalRechecksExpiryBeforeExecutionAndTerminalCommit(t *testing.T) {
	for _, tc := range []struct {
		name       string
		expireCall int
	}{
		{name: "after reservation before business", expireCall: 3},
		{name: "after business candidate before commit", expireCall: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := New()
			created := mutationTestNow.Add(-time.Minute)
			expires := mutationTestNow.Add(time.Minute)
			request := mutationRequestWithTimesForTest(t, created, expires, 500+tc.expireCall, CoreMutationSaveProfile, model.ImportProfileRequest{
				SourceName: "expiry-race.yaml",
				Content:    mutationProfileContent(t),
			})
			calls := 0
			clock := func() time.Time {
				calls++
				if calls >= tc.expireCall {
					return expires
				}
				return mutationTestNow
			}
			outcome, err := svc.executeCoreMutationWithClock(context.Background(), request, clock)
			if err != nil {
				t.Fatalf("execute across expiry: %v", err)
			}
			if outcome.State != MutationStateExpired || !outcome.Terminal || outcome.StateVersion.Generation != 3 || outcome.CompletedUnixMS != expires.UnixMilli() {
				t.Fatalf("expiry-race outcome = %#v", outcome)
			}
			store := svc.stateStore()
			store.mu.Lock()
			defer store.mu.Unlock()
			record := store.state.MutationJournal[request.LogicalID]
			if len(store.state.Profiles) != 0 || record.State != MutationStateRejectedTerminal || record.ErrorCode != "expired" || len(record.Result) != 0 {
				t.Fatalf("expiry-race durable state = profiles %d record %#v", len(store.state.Profiles), record)
			}
		})
	}
}

func TestCoreMutationTerminalResultsAreMinimalOperationBoundProfileIDs(t *testing.T) {
	svc := New()
	firstContent := mutationProfileContent(t)
	secondContent := strings.Replace(firstContent, "example.invalid", "second.example.invalid", 1)
	firstSave := mutationRequestForTest(t, mutationTestNow, 520, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "secret-first.yaml",
		Content:    firstContent,
	})
	secondSave := mutationRequestForTest(t, mutationTestNow, 521, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "secret-second.yaml",
		Content:    secondContent,
	})
	firstSaved := executeMutationForTest(t, svc, firstSave, mutationTestNow)
	secondSaved := executeMutationForTest(t, svc, secondSave, mutationTestNow)
	firstProfileID := mutationResultProfileIDForTest(t, firstSaved)
	secondProfileID := mutationResultProfileIDForTest(t, secondSaved)
	activate := mutationRequestForTest(t, mutationTestNow, 522, CoreMutationActivateProfile, model.ProfileIDRequest{ProfileID: firstProfileID})
	activateOutcome := executeMutationForTest(t, svc, activate, mutationTestNow.Add(time.Second))
	rename := mutationRequestForTest(t, mutationTestNow, 523, CoreMutationRenameProfile, model.RenameProfileRequest{
		ProfileID:  firstProfileID,
		SourceName: "safe-name.yaml",
		Owner:      profileCatalogMutationOwnerForTest(t, svc, firstProfileID),
	})
	renameOutcome := executeMutationForTest(t, svc, rename, mutationTestNow.Add(2*time.Second))
	deleteRequest := mutationRequestForTest(t, mutationTestNow, 524, CoreMutationDeleteProfile, model.DeleteProfileRequest{
		ProfileID: firstProfileID,
		Owner:     profileCatalogMutationOwnerForTest(t, svc, firstProfileID),
	})
	deleteOutcome := executeMutationForTest(t, svc, deleteRequest, mutationTestNow.Add(3*time.Second))
	operations := []struct {
		request CoreMutationExecuteRequest
		outcome *CoreMutationOutcome
	}{
		{activate, activateOutcome},
		{rename, renameOutcome},
		{deleteRequest, deleteOutcome},
	}
	for _, operation := range operations {
		request := operation.request
		outcome := operation.outcome
		if profileID := mutationResultProfileIDForTest(t, outcome); profileID != firstProfileID {
			t.Fatalf("%s terminal profile ID = %q, want %q", request.Operation, profileID, firstProfileID)
		}
		queried, err := svc.queryCoreMutationAt(context.Background(), CoreMutationQueryRequest{LogicalID: request.LogicalID}, mutationTestNow.Add(time.Minute))
		if err != nil || !reflect.DeepEqual(queried.Result, outcome.Result) {
			t.Fatalf("query minimal %s = %#v error %v", request.Operation, queried, err)
		}
		store := svc.stateStore()
		store.mu.Lock()
		record := store.state.MutationJournal[request.LogicalID]
		store.mu.Unlock()
		if record.Operation != request.Operation || !reflect.DeepEqual(record.Result, outcome.Result) {
			t.Fatalf("stored %s operation/result = %q/%s", request.Operation, record.Operation, record.Result)
		}
	}
	if secondProfileID == "" {
		t.Fatal("second profile setup failed")
	}
}

func TestCoreMutationJournalRejectsNonMinimalCommittedResult(t *testing.T) {
	svc := New()
	request := mutationRequestForTest(t, mutationTestNow, 530, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "strict-result.yaml",
		Content:    mutationProfileContent(t),
	})
	executeMutationForTest(t, svc, request, mutationTestNow)
	store := svc.stateStore()
	store.mu.Lock()
	state := cloneStateFile(store.state)
	store.mu.Unlock()
	record := state.MutationJournal[request.LogicalID]
	record.Result = json.RawMessage(`{"profile_id":"profile-old","content":"must-not-persist"}`)
	record.ResultSHA256 = sha256Hex(record.Result)
	state.MutationJournal[request.LogicalID] = record

	if _, err := validateAndNormalizeMutationJournal(&state); err == nil || !strings.Contains(err.Error(), "result") {
		t.Fatalf("non-minimal committed result error = %v", err)
	}
}

func TestCoreMutationJournalReservesTerminalBudgetBeforeAdmission(t *testing.T) {
	store := newMemoryStore()
	svc := newServiceWithStore(store)
	content := mutationProfileContent(t)
	first := mutationRequestForTest(t, mutationTestNow, 540, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "budget-first.yaml",
		Content:    content,
	})
	executeMutationForTest(t, svc, first, mutationTestNow)
	store.mu.Lock()
	used := journalBytes(store.state.MutationJournal)
	store.mutationJournalBytesLimit = used + maxMutationResultBytes - 1
	store.mu.Unlock()
	second := mutationRequestForTest(t, mutationTestNow, 541, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "budget-second.yaml",
		Content:    content,
	})
	if _, err := svc.executeCoreMutationAt(context.Background(), second, mutationTestNow); err == nil || !strings.Contains(err.Error(), "capacity exhausted") {
		t.Fatalf("terminal-budget admission error = %v", err)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.state.MutationJournal[second.LogicalID]; exists {
		t.Fatal("mutation without terminal byte budget left a durable reservation")
	}
}

func TestCoreMutationListPageTokenBindsFilterAndSnapshot(t *testing.T) {
	svc := New()
	content := mutationProfileContent(t)
	for index := 0; index < 3; index++ {
		request := mutationRequestForTest(t, mutationTestNow, 560+index, CoreMutationSaveProfile, model.ImportProfileRequest{
			SourceName: fmt.Sprintf("page-%d.yaml", index),
			Content:    content,
		})
		executeMutationForTest(t, svc, request, mutationTestNow.Add(time.Duration(index)*time.Second))
	}
	first, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:   []string{MutationStateCommitted},
		PageSize: 1,
	}, mutationTestNow.Add(time.Minute))
	if err != nil || first.NextPageToken == "" || first.SnapshotVersion.Generation == 0 {
		t.Fatalf("first page = %#v error %v", first, err)
	}
	evicted, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:   []string{MutationStateOutcomeEvicted},
		PageSize: 10,
	}, mutationTestNow.Add(time.Minute))
	if err != nil || len(evicted.Mutations) != 0 || evicted.DedupeFloorUnixMS <= 0 {
		t.Fatalf("outcome-evicted filter = %#v error %v", evicted, err)
	}
	if _, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		PageSize:  1,
		PageToken: first.NextPageToken,
	}, mutationTestNow.Add(time.Minute)); err == nil || !strings.Contains(err.Error(), "different filter") {
		t.Fatalf("cross-filter page token error = %v", err)
	}
	newRequest := mutationRequestForTest(t, mutationTestNow, 570, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "page-new.yaml",
		Content:    content,
	})
	executeMutationForTest(t, svc, newRequest, mutationTestNow.Add(2*time.Minute))
	fresh, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:   []string{MutationStateCommitted},
		PageSize: 1,
	}, mutationTestNow.Add(3*time.Minute))
	if err != nil || fresh.SnapshotVersion.Generation <= first.SnapshotVersion.Generation {
		t.Fatalf("fresh snapshot after journal write = %#v error %v", fresh, err)
	}
	if _, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:    []string{MutationStateCommitted},
		PageSize:  1,
		PageToken: first.NextPageToken,
	}, mutationTestNow.Add(3*time.Minute)); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("stale snapshot page token error = %v", err)
	}
}

func TestCoreMutationListPageTokenStalesAfterRuntimeOnlyWrite(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	content := mutationProfileContent(t)
	profileID := ""
	for index := 0; index < 3; index++ {
		request := mutationRequestForTest(t, mutationTestNow, 580+index, CoreMutationSaveProfile, model.ImportProfileRequest{
			SourceName: fmt.Sprintf("runtime-page-%d.yaml", index),
			Content:    content,
		})
		outcome := executeMutationForTest(t, svc, request, mutationTestNow.Add(time.Duration(index)*time.Second))
		if index == 0 {
			profileID = mutationResultProfileIDForTest(t, outcome)
		}
	}
	first, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:   []string{MutationStateCommitted},
		PageSize: 1,
	}, mutationTestNow.Add(time.Minute))
	if err != nil || len(first.Mutations) != 1 || first.NextPageToken == "" {
		t.Fatalf("first page = %#v error %v", first, err)
	}
	store.mu.Lock()
	stateGenerationBefore := store.version.Generation
	stateVersionBefore := store.version
	journalGenerationBefore := store.state.MutationJournalGeneration
	store.mu.Unlock()
	if first.SnapshotVersion != stateVersionBefore {
		t.Fatalf("list snapshot version = %#v, want actual state version %#v", first.SnapshotVersion, stateVersionBefore)
	}
	if _, err := reportRuntimeObservationsForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profileID,
		Observations: []model.RuntimeObservation{{
			ID:          "runtime-page-observation",
			State:       "closed",
			Host:        "runtime.example",
			ObservedAt:  mutationTestNow.Unix(),
			ClosedAt:    mutationTestNow.Unix(),
			UploadBytes: 1,
			Suspect:     true,
			Reason:      "runtime write test evidence",
		}},
	}); err != nil {
		t.Fatalf("runtime-only write: %v", err)
	}
	if err := svc.Flush(context.Background()); err != nil {
		t.Fatalf("persist runtime-only write: %v", err)
	}
	store.mu.Lock()
	stateGenerationAfter := store.version.Generation
	journalGenerationAfter := store.state.MutationJournalGeneration
	store.mu.Unlock()
	if stateGenerationAfter <= stateGenerationBefore || journalGenerationAfter != journalGenerationBefore {
		t.Fatalf(
			"runtime write generations = state %d->%d journal %d->%d",
			stateGenerationBefore,
			stateGenerationAfter,
			journalGenerationBefore,
			journalGenerationAfter,
		)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("close service after runtime write: %v", err)
	}
	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload runtime-only write: %v", err)
	}
	if reloaded.state.MutationJournalGeneration != journalGenerationBefore {
		t.Fatalf("reloaded mutation journal generation = %d, want %d", reloaded.state.MutationJournalGeneration, journalGenerationBefore)
	}
	second, err := newServiceWithStore(reloaded).listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:    []string{MutationStateCommitted},
		PageSize:  1,
		PageToken: first.NextPageToken,
	}, mutationTestNow.Add(time.Minute+time.Second))
	info, classified := ClassifyMutationError(err)
	if second != nil || !classified || info.Code != "stale_page_token" || !info.Retryable {
		t.Fatalf("second page after runtime write = %#v error %v classification %#v/%t", second, err, info, classified)
	}
}

func TestCoreMutationListUsesTokenSnapshotTimeAcrossHandleExpiry(t *testing.T) {
	svc := New()
	created := mutationTestNow.Add(-time.Minute)
	expires := mutationTestNow.Add(2 * time.Minute)
	content := mutationProfileContent(t)
	for index := 0; index < 2; index++ {
		request := mutationRequestWithTimesForTest(t, created, expires, 700+index, CoreMutationSaveProfile, model.ImportProfileRequest{
			SourceName: fmt.Sprintf("snapshot-expiry-%d.yaml", index),
			Content:    content,
		})
		executeMutationForTest(t, svc, request, mutationTestNow.Add(time.Duration(index)*time.Second))
	}
	snapshotAt := expires.Add(-time.Second)
	first, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:   []string{MutationStateCommitted},
		PageSize: 1,
	}, snapshotAt)
	if err != nil || len(first.Mutations) != 1 || first.NextPageToken == "" || first.SnapshotUnixMS != snapshotAt.UnixMilli() {
		t.Fatalf("first snapshot page = %#v error %v", first, err)
	}
	second, err := svc.listCoreMutationsAt(context.Background(), CoreMutationListRequest{
		States:    []string{MutationStateCommitted},
		PageSize:  1,
		PageToken: first.NextPageToken,
	}, expires.Add(time.Second))
	if err != nil || len(second.Mutations) != 1 || second.Mutations[0].State != MutationStateCommitted || second.SnapshotUnixMS != first.SnapshotUnixMS {
		t.Fatalf("second page across expiry = %#v error %v", second, err)
	}
	if second.Mutations[0].LogicalID == first.Mutations[0].LogicalID {
		t.Fatalf("snapshot pagination repeated logical ID %q", second.Mutations[0].LogicalID)
	}
}

func TestMutationJournalCloneDoesNotAliasSensitivePayloadOrResult(t *testing.T) {
	state := emptyState()
	state.MutationJournal["id"] = storedMutationRecord{
		Payload: json.RawMessage(`{"secret":"payload"}`),
		Result:  json.RawMessage(`{"result":true}`),
	}
	clone := cloneStateFile(state)
	cloneRecord := clone.MutationJournal["id"]
	cloneRecord.Payload[2] = 'X'
	cloneRecord.Result[2] = 'Y'
	clone.MutationJournal["id"] = cloneRecord
	if bytesEqual(state.MutationJournal["id"].Payload, cloneRecord.Payload) || bytesEqual(state.MutationJournal["id"].Result, cloneRecord.Result) {
		t.Fatal("mutation journal clone aliases payload or result storage")
	}
}

func FuzzParseMutationLogicalID(f *testing.F) {
	f.Add("m1:1783670340000:1783756740000:00000000000000000000000000000001")
	f.Add("m1:0:1:00000000000000000000000000000001")
	f.Add("not-a-mutation-id")
	f.Fuzz(func(t *testing.T, logicalID string) {
		created, expires, err := parseMutationLogicalID(logicalID)
		if err != nil {
			return
		}
		if created <= 0 || expires <= created || expires-created > mutationMaxRecoveryHorizon.Milliseconds() {
			t.Fatalf("accepted invalid logical ID %q: created=%d expires=%d", logicalID, created, expires)
		}
		if dedupeUntil(created) <= created {
			t.Fatalf("dedupe horizon overflow for %q", logicalID)
		}
	})
}

func FuzzCanonicalCoreMutationPayload(f *testing.F) {
	f.Add("save_profile", []byte(`{"source_name":"fuzz.yaml","content":"rules: []"}`))
	f.Add("activate_profile", []byte(`{"profile_id":"profile-1"}`))
	f.Add("rename_profile", []byte(`{"profile_id":"profile-1","source_name":"renamed.yaml"}`))
	f.Add("delete_profile", []byte(`{"profile_id":"profile-1"}`))
	f.Add("unknown", []byte(`null`))
	f.Fuzz(func(t *testing.T, operation string, payload []byte) {
		canonical, _, err := canonicalCoreMutationPayload(CoreMutationOperation(operation), payload)
		if err != nil {
			return
		}
		if !json.Valid(canonical) || len(canonical) == 0 || len(canonical) > maxMutationPayloadBytes {
			t.Fatalf("invalid canonical payload for %q: %q", operation, canonical)
		}
		reencoded, _, err := canonicalCoreMutationPayload(CoreMutationOperation(operation), canonical)
		if err != nil || !reflect.DeepEqual(reencoded, canonical) {
			t.Fatalf("canonicalization is not idempotent: first=%q second=%q error=%v", canonical, reencoded, err)
		}
	})
}

func TestCanonicalSaveProfilePayloadReplacesLegacyBytesWithDescriptor(t *testing.T) {
	raw := json.RawMessage(`{"source_name":"legacy.yaml","content":"  rules: []\n"}`)
	canonical, payload, err := canonicalCoreMutationPayload(CoreMutationSaveProfile, raw)
	if err != nil {
		t.Fatalf("canonical legacy save payload: %v", err)
	}
	const want = `{"content_descriptor":{"content_sha256":"sha256:0b1cb7b83ea7821b3c01d4f2b2c1e5b15208b18b1ec5e551c4a8bd4184e3ba8a","content_size_bytes":12},"source_name":"legacy.yaml"}`
	if string(canonical) != want {
		t.Fatalf("canonical legacy save payload = %s, want %s", canonical, want)
	}
	typed, ok := payload.(model.SaveProfileMutationRequest)
	if !ok || typed.ProfileID != nil {
		t.Fatalf("legacy save payload identity presence = %#v", payload)
	}
	if strings.Contains(string(canonical), "rules") || typed.UnstagedContent == "" {
		t.Fatalf("legacy body was not isolated from canonical journal payload: %s %#v", canonical, typed)
	}
}

func executeMutationForTest(
	t *testing.T,
	svc *Service,
	request CoreMutationExecuteRequest,
	now time.Time,
) *CoreMutationOutcome {
	t.Helper()
	outcome, err := svc.executeCoreMutationAt(context.Background(), request, now)
	if err != nil {
		t.Fatalf("execute %s: %v", request.Operation, err)
	}
	return outcome
}

func mutationResultProfileIDForTest(t *testing.T, outcome *CoreMutationOutcome) string {
	t.Helper()
	if outcome == nil {
		t.Fatal("mutation outcome is nil")
	}
	var result map[string]any
	if err := json.Unmarshal(outcome.Result, &result); err != nil {
		t.Fatalf("decode mutation result %q: %v", outcome.Result, err)
	}
	if len(result) != 1 {
		t.Fatalf("mutation result fields = %#v, want only profile_id", result)
	}
	profileID, ok := result["profile_id"].(string)
	if !ok || profileID == "" {
		t.Fatalf("mutation result profile_id = %#v", result["profile_id"])
	}
	want, err := json.Marshal(map[string]string{"profile_id": profileID})
	if err != nil {
		t.Fatalf("encode expected mutation result: %v", err)
	}
	if !bytesEqual(outcome.Result, want) || len(outcome.Result) > maxMutationResultBytes || strings.Contains(string(outcome.Result), `"content"`) {
		t.Fatalf("mutation result is not minimal canonical JSON: %s", outcome.Result)
	}
	return profileID
}

func mutationRequestForTest(
	t *testing.T,
	now time.Time,
	nonce int,
	operation CoreMutationOperation,
	payload any,
) CoreMutationExecuteRequest {
	t.Helper()
	created := now.Add(-time.Minute)
	return mutationRequestWithTimesForTest(t, created, created.Add(24*time.Hour), nonce, operation, payload)
}

func profileCatalogMutationOwnerForTest(
	t *testing.T,
	svc *Service,
	profileID string,
) *model.ProfileCatalogMutationOwner {
	t.Helper()
	catalog, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profile catalog owner: %v", err)
	}
	for _, summary := range catalog.Profiles {
		if summary.ID != profileID {
			continue
		}
		return &model.ProfileCatalogMutationOwner{
			CatalogActiveProfileID: catalog.ActiveProfileID,
			CatalogStateVersion:    catalog.StateVersion,
			Summary:                model.ProfileCatalogMutationSummaryFrom(summary),
		}
	}
	t.Fatalf("profile catalog owner target %q is missing", profileID)
	return nil
}

func failNthSnapshotCommitAfterForTest(
	backend *nthFaultSnapshotBackend,
	commitsFromNow int,
	err error,
) {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	backend.failAt = backend.commits + commitsFromNow
	backend.failErr = err
}

func reloadMutationStoreForTest(
	t *testing.T,
	backend snapshotBackend,
	previous *stateStore,
) *stateStore {
	t.Helper()
	reloaded := newTestStoreWithBackend(backend)
	reloaded.profileContentBlobs = previous.profileContentBlobs
	reloaded.runtimeHistory = previous.runtimeHistory
	if err := reloaded.load(); err != nil {
		t.Fatalf("reload mutation store: %v", err)
	}
	return reloaded
}

func mutationRequestWithTimesForTest(
	t *testing.T,
	created time.Time,
	expires time.Time,
	nonce int,
	operation CoreMutationOperation,
	payload any,
) CoreMutationExecuteRequest {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal mutation payload: %v", err)
	}
	canonical, _, err := canonicalCoreMutationPayload(operation, raw)
	if err != nil {
		t.Fatalf("canonical mutation payload: %v", err)
	}
	createdMS := created.UnixMilli()
	expiresMS := expires.UnixMilli()
	return CoreMutationExecuteRequest{
		LogicalID:          fmt.Sprintf("m1:%d:%d:%032x", createdMS, expiresMS, nonce+1),
		Operation:          operation,
		PayloadFingerprint: "sha256:" + sha256Hex(canonical),
		PayloadSHA256:      sha256Hex(canonical),
		CreatedUnixMS:      createdMS,
		ExpiresUnixMS:      expiresMS,
		Payload:            raw,
	}
}

func mutationProfileContent(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read profile fixture: %v", err)
	}
	return string(content)
}

func bytesContain(value, fragment []byte) bool {
	return strings.Contains(string(value), string(fragment))
}

func bytesEqual(left, right []byte) bool {
	return reflect.DeepEqual(left, right)
}

type nthFaultSnapshotBackend struct {
	mu       sync.Mutex
	current  []byte
	previous []byte
	commits  int
	failAt   int
	failErr  error
}

func (b *nthFaultSnapshotBackend) ReadCurrent() ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.current == nil {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), b.current...), nil
}

func (b *nthFaultSnapshotBackend) ReadPrevious() ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.previous == nil {
		return nil, fs.ErrNotExist
	}
	return append([]byte(nil), b.previous...), nil
}

func (b *nthFaultSnapshotBackend) Commit(current, previous []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.commits++
	if b.commits == b.failAt {
		if snapshotWasReplaced(b.failErr) {
			b.current = append(b.current[:0], current...)
			b.previous = append(b.previous[:0], previous...)
		}
		return b.failErr
	}
	b.current = append(b.current[:0], current...)
	b.previous = append(b.previous[:0], previous...)
	return nil
}
