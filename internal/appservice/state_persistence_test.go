package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

const statePersistenceTestLineage = "s1:0123456789abcdef0123456789abcdef"

type versionSevenStoredProfileForTest struct {
	Profile        *model.Profile        `json:"profile"`
	Content        string                `json:"content"`
	UpdatedAt      int64                 `json:"updated_at"`
	CompileSummary *model.CompileSummary `json:"compile_summary,omitempty"`
}

type versionSevenStateForTest struct {
	LastProfileID             string                                      `json:"last_profile_id,omitempty"`
	Profiles                  map[string]versionSevenStoredProfileForTest `json:"profiles,omitempty"`
	MutationJournalGeneration uint64                                      `json:"mutation_journal_generation"`
}

type currentStoredProfileWithCompileSummaryForTest struct {
	Profile        *model.Profile                 `json:"profile"`
	ContentRef     model.ProfileContentDescriptor `json:"content_ref"`
	UpdatedAt      int64                          `json:"updated_at"`
	CompileSummary *model.CompileSummary          `json:"compile_summary"`
}

type currentStateWithCompileSummaryForTest struct {
	Profiles                  map[string]currentStoredProfileWithCompileSummaryForTest `json:"profiles"`
	MutationJournalGeneration uint64                                                   `json:"mutation_journal_generation"`
}

func versionSevenCompileSummarySnapshotForTest(t *testing.T) []byte {
	t.Helper()
	content, err := json.Marshal(struct {
		SchemaVersion int                      `json:"schema_version"`
		Lineage       string                   `json:"lineage"`
		Generation    uint64                   `json:"generation"`
		State         versionSevenStateForTest `json:"state"`
	}{
		SchemaVersion: runtimePaginationStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		State: versionSevenStateForTest{
			LastProfileID: "profile-v7-summary",
			Profiles: map[string]versionSevenStoredProfileForTest{
				"profile-v7-summary": {
					Profile: &model.Profile{
						ID:         "profile-v7-summary",
						SourceName: "version-seven.yaml",
						Engine:     "mihomo",
					},
					Content:   "proxies: []\n",
					UpdatedAt: 1_700_000_000,
					CompileSummary: &model.CompileSummary{
						Target:      "mihomo",
						ConfigHash:  "stale-v7-summary",
						GeneratedAt: 1_699_999_999,
					},
				},
			},
			MutationJournalGeneration: 1,
		},
	})
	if err != nil {
		t.Fatalf("marshal version-seven compile summary snapshot: %v", err)
	}
	return append(content, '\n')
}

func TestStatePersistenceMigratesVersionSevenCompileSummaryExactlyOnce(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	versionSeven := versionSevenCompileSummarySnapshotForTest(t)
	if err := os.WriteFile(statePath, versionSeven, 0o600); err != nil {
		t.Fatalf("write version-seven snapshot: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate version-seven snapshot: %v", err)
	}
	if store.version.Lineage != statePersistenceTestLineage || store.version.Generation != 10 {
		t.Fatalf("migrated version = %#v, want same lineage generation 10", store.version)
	}
	listed := listProfilesLocked(store)
	if len(listed.Profiles) != 1 {
		t.Fatalf("migrated profile list = %#v", listed.Profiles)
	}
	wantSize, wantHash := profileContentMetadata("proxies: []\n")
	if summary := listed.Profiles[0]; summary.ContentSizeBytes != wantSize || summary.ContentSHA256 != wantHash {
		t.Fatalf(
			"migrated profile content descriptor = %#v, want size %d hash %q",
			summary,
			wantSize,
			wantHash,
		)
	}
	loaded := loadPersistedCoreStateForTest(t, store)
	if loaded.version != store.version {
		t.Fatalf("persisted Core version = %#v, want %#v", loaded.version, store.version)
	}
	businessPayload, err := encodeCoreBusinessState(loaded.state)
	if err != nil {
		t.Fatalf("encode migrated Core business state: %v", err)
	}
	if bytes.Contains(businessPayload, []byte(`"compile_summary"`)) {
		t.Fatalf("migrated Core state retained compile_summary: %s", businessPayload)
	}
	persisted := loaded.state.Profiles["profile-v7-summary"].Profile
	if persisted == nil ||
		persisted.ContentSizeBytes != wantSize ||
		persisted.ContentSHA256 != wantHash {
		t.Fatalf(
			"persisted migrated content descriptor = %#v, want size %d hash %q",
			persisted,
			wantSize,
			wantHash,
		)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload migrated snapshot: %v", err)
	}
	if reloaded.version != store.version {
		t.Fatalf("second load version = %#v, want %#v", reloaded.version, store.version)
	}
	assertCoreStateTombstoneForTest(t, dataDir, reloaded)
}

func TestStatePersistenceMigratedVersionSevenContentHashCanFenceUpdate(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	if err := os.WriteFile(
		statePath,
		versionSevenCompileSummarySnapshotForTest(t),
		0o600,
	); err != nil {
		t.Fatalf("write version-seven snapshot: %v", err)
	}
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate version-seven snapshot: %v", err)
	}
	service := newServiceWithStore(store)
	listed, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list migrated profile: %v", err)
	}
	if len(listed.Profiles) != 1 {
		t.Fatalf("migrated profile list = %#v", listed)
	}
	summary := listed.Profiles[0]
	if !validCanonicalProfileContentSHA256(summary.ContentSHA256) {
		t.Fatalf("migrated profile content hash = %q", summary.ContentSHA256)
	}
	updatedContent, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read update fixture: %v", err)
	}
	updated, err := service.SaveProfile(
		context.Background(),
		model.ImportProfileRequest{
			ProfileID:                    &summary.ID,
			SourceName:                   "version-seven-updated.yaml",
			Content:                      string(updatedContent),
			ExpectedProfileContentSHA256: &summary.ContentSHA256,
		},
	)
	if err != nil {
		t.Fatalf("update migrated profile with projected content fence: %v", err)
	}
	if updated.ID != summary.ID ||
		updated.ContentSHA256 == summary.ContentSHA256 {
		t.Fatalf("updated migrated profile = %#v, previous %#v", updated, summary)
	}
}

func TestStatePersistenceRejectsCompileSummaryInCurrentSchema(t *testing.T) {
	content := "proxies: []\n"
	descriptor := profileContentDescriptor(content)
	profile := &model.Profile{
		ID:               "profile-current-summary",
		SourceName:       "current-summary.yaml",
		Engine:           "mihomo",
		ContentSizeBytes: descriptor.ContentSizeBytes,
		ContentSHA256:    descriptor.ContentSHA256,
	}
	current, marshalErr := json.Marshal(struct {
		SchemaVersion  int                                   `json:"schema_version"`
		Lineage        string                                `json:"lineage"`
		Generation     uint64                                `json:"generation"`
		RuntimeHistory runtimeHistoryReference               `json:"runtime_history"`
		State          currentStateWithCompileSummaryForTest `json:"state"`
	}{
		SchemaVersion: currentStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		RuntimeHistory: runtimeHistoryReference{
			SchemaVersion: runtimeHistoryStorageSchema,
			DatabaseID:    "runtime_history_11111111111111111111111111111111",
		},
		State: currentStateWithCompileSummaryForTest{
			Profiles: map[string]currentStoredProfileWithCompileSummaryForTest{
				profile.ID: {
					Profile:    profile,
					ContentRef: descriptor,
					CompileSummary: &model.CompileSummary{
						Target:     "mihomo",
						ConfigHash: "must-be-rejected",
					},
				},
			},
			MutationJournalGeneration: 1,
		},
	})
	if marshalErr != nil {
		t.Fatalf("marshal current schema compile summary: %v", marshalErr)
	}
	_, _, _, err := decodeStateSnapshot(current)
	if err == nil || !strings.Contains(err.Error(), `unknown field "compile_summary"`) {
		t.Fatalf("decode current schema compile_summary error = %v", err)
	}
}

func TestStatePersistenceVersionSevenCompileSummaryDecodeIsStrict(t *testing.T) {
	versionSeven := versionSevenCompileSummarySnapshotForTest(t)
	versionSeven = bytes.Replace(
		versionSeven,
		[]byte(`"target":"mihomo"`),
		[]byte(`"target":"mihomo","unexpected":true`),
		1,
	)
	_, _, _, err := decodeStateSnapshot(versionSeven)
	if err == nil || !strings.Contains(err.Error(), `unknown field "unexpected"`) {
		t.Fatalf("decode version-seven unknown compile summary field error = %v", err)
	}
}

func TestStatePersistenceLegacyPaginationMigrationRejectsSmuggledMarkers(t *testing.T) {
	legacy := emptyState()
	legacy.MetricSampleRetentionSaturated["forged-profile"] = true
	legacy.RuntimeChangeRetentionSaturated["forged-profile"] = true
	legacy.RuntimeChangeSequence["forged-profile"] = 99
	snapshot := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: runtimeEvidenceProvenanceStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		State:         legacy,
	})

	migrated, version, rewrite, err := decodeStateSnapshot(snapshot)
	if err != nil {
		t.Fatalf("decode pre-pagination snapshot: %v", err)
	}
	if !rewrite {
		t.Fatal("pre-pagination snapshot did not request a rewrite")
	}
	if version != (model.StateVersion{
		Lineage:    statePersistenceTestLineage,
		Generation: 9,
	}) {
		t.Fatalf("pre-pagination version = %#v", version)
	}
	if len(migrated.MetricSampleRetentionSaturated) != 0 ||
		len(migrated.RuntimeChangeRetentionSaturated) != 0 ||
		len(migrated.RuntimeChangeSequence) != 0 {
		t.Fatalf(
			"pre-pagination snapshot retained forged markers: metrics=%#v changes=%#v sequence=%#v",
			migrated.MetricSampleRetentionSaturated,
			migrated.RuntimeChangeRetentionSaturated,
			migrated.RuntimeChangeSequence,
		)
	}
}

func TestStatePersistenceRoundTrip(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}

	saveStateForTest(t, store, "profile-one")
	first, err := store.coreState.Load()
	if err != nil {
		t.Fatalf("load first Core state: %v", err)
	}
	firstVersion := first.version
	if firstVersion.Generation != 2 {
		t.Fatalf("first Core generation = %d, want 2", firstVersion.Generation)
	}
	if err := firstVersion.Validate(); err != nil {
		t.Fatalf("first persisted state version = %#v: %v", firstVersion, err)
	}
	if first.state.LastProfileID != "profile-one" {
		t.Fatalf("first last_profile_id = %q, want profile-one", first.state.LastProfileID)
	}
	if first.state.MutationJournalGeneration != 1 {
		t.Fatalf("first mutation journal generation = %d, want 1", first.state.MutationJournalGeneration)
	}

	saveStateForTest(t, store, "profile-two")
	second, err := store.coreState.Load()
	if err != nil {
		t.Fatalf("load second Core state: %v", err)
	}
	if second.version.Lineage != firstVersion.Lineage || second.version.Generation != 3 || second.state.LastProfileID != "profile-two" {
		t.Fatalf("second Core state = generation %d, profile %q", second.version.Generation, second.state.LastProfileID)
	}
	if second.state.MutationJournalGeneration != first.state.MutationJournalGeneration {
		t.Fatalf("unrelated state save advanced mutation journal generation from %d to %d", first.state.MutationJournalGeneration, second.state.MutationJournalGeneration)
	}
	previous, err := store.coreState.LoadRecovery()
	if err != nil {
		t.Fatalf("load Core recovery predecessor: %v", err)
	}
	if previous.checkpoint.version != firstVersion || previous.state.LastProfileID != "profile-one" {
		t.Fatalf("Core recovery predecessor = generation %d, profile %q", previous.checkpoint.version.Generation, previous.state.LastProfileID)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload file store: %v", err)
	}
	if reloaded.version.Lineage != firstVersion.Lineage || reloaded.version.Generation != 3 || reloaded.state.LastProfileID != "profile-two" || reloaded.state.MutationJournalGeneration != 1 {
		t.Fatalf("reloaded state = version %#v, profile %q", reloaded.version, reloaded.state.LastProfileID)
	}
}

func TestStatePersistenceMigratesLegacyV0(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	legacy := []byte("{\"last_profile_id\":\"legacy-profile\"}\n")
	if err := os.WriteFile(statePath, legacy, 0o644); err != nil {
		t.Fatalf("write legacy state: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate legacy state: %v", err)
	}
	if store.version.Generation != 1 || store.state.LastProfileID != "legacy-profile" || store.state.MutationJournalGeneration != 1 {
		t.Fatalf("migrated state = generation %d, profile %q", store.version.Generation, store.state.LastProfileID)
	}
	migrated := loadPersistedCoreStateForTest(t, store)
	if migrated.version != store.version || migrated.state.LastProfileID != "legacy-profile" {
		t.Fatalf("migrated Core state = %#v", migrated)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)
}

func TestStatePersistenceMigratesVersionOneToJournalSchema(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	versionOne := []byte(`{"schema_version":1,"generation":7,"state":{"last_profile_id":"version-one"}}` + "\n")
	if err := os.WriteFile(statePath, versionOne, 0o600); err != nil {
		t.Fatalf("write version-one state: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate version-one state: %v", err)
	}
	if store.version.Generation != 8 || store.state.LastProfileID != "version-one" || store.state.MutationJournal == nil || store.state.MutationJournalGeneration != 7 {
		t.Fatalf("migrated state = generation %d profile %q journal nil %t", store.version.Generation, store.state.LastProfileID, store.state.MutationJournal == nil)
	}
	migrated := loadPersistedCoreStateForTest(t, store)
	if migrated.version != store.version || migrated.state.LastProfileID != "version-one" ||
		migrated.state.MutationJournalGeneration != 7 {
		t.Fatalf("migrated Core state = %#v", migrated)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)
}

func TestStatePersistenceMigratesVersionTwoMutationJournalGeneration(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	versionTwo := []byte(`{"schema_version":2,"generation":11,"state":{"last_profile_id":"version-two","mutation_journal":{}}}` + "\n")
	if err := os.WriteFile(statePath, versionTwo, 0o600); err != nil {
		t.Fatalf("write version-two state: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate version-two state: %v", err)
	}
	if store.version.Generation != 12 || store.state.MutationJournalGeneration != 11 || store.state.LastProfileID != "version-two" {
		t.Fatalf(
			"migrated state = generation %d journal generation %d profile %q",
			store.version.Generation,
			store.state.MutationJournalGeneration,
			store.state.LastProfileID,
		)
	}
	migrated := loadPersistedCoreStateForTest(t, store)
	if migrated.version != store.version || migrated.state.MutationJournalGeneration != 11 ||
		migrated.state.LastProfileID != "version-two" {
		t.Fatalf("migrated Core state = %#v", migrated)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)
}

func TestStatePersistenceMigratesVersionThreeMutationVersionsToNewLineage(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	request := mutationRequestForTest(t, mutationTestNow, 902, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "version-three.yaml",
		Content:    mutationProfileContent(t),
	})
	canonical, _, err := canonicalCoreMutationPayload(request.Operation, request.Payload)
	if err != nil {
		t.Fatalf("canonical mutation payload: %v", err)
	}
	terminalRequest := mutationRequestForTest(t, mutationTestNow, 905, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "version-three-terminal.yaml",
		Content:    mutationProfileContent(t),
	})
	terminalCanonical, _, err := canonicalCoreMutationPayload(terminalRequest.Operation, terminalRequest.Payload)
	if err != nil {
		t.Fatalf("canonical terminal mutation payload: %v", err)
	}
	terminalResult := json.RawMessage(`{"profile_id":"legacy-terminal-profile"}`)
	legacyState := legacyStateFile{
		MutationJournalGeneration: 7,
		MutationJournal: map[string]legacyStoredMutationRecord{
			request.LogicalID: {
				Operation:          request.Operation,
				Fingerprint:        request.PayloadFingerprint,
				PayloadSHA256:      request.PayloadSHA256,
				Payload:            canonical,
				State:              MutationStateReserved,
				CreatedUnixMS:      request.CreatedUnixMS,
				ExpiresUnixMS:      request.ExpiresUnixMS,
				DedupeUntilUnixMS:  dedupeUntil(request.CreatedUnixMS),
				ReservedGeneration: 6,
			},
			terminalRequest.LogicalID: {
				Operation:          terminalRequest.Operation,
				Fingerprint:        terminalRequest.PayloadFingerprint,
				PayloadSHA256:      terminalRequest.PayloadSHA256,
				Payload:            terminalCanonical,
				State:              MutationStateCommitted,
				CreatedUnixMS:      terminalRequest.CreatedUnixMS,
				ExpiresUnixMS:      terminalRequest.ExpiresUnixMS,
				DedupeUntilUnixMS:  dedupeUntil(terminalRequest.CreatedUnixMS),
				ReservedGeneration: 6,
				StateGeneration:    7,
				CompletedUnixMS:    mutationTestNow.Add(time.Second).UnixMilli(),
				Result:             terminalResult,
				ResultSHA256:       sha256Hex(terminalResult),
			},
		},
	}
	encoded, err := json.Marshal(struct {
		SchemaVersion int             `json:"schema_version"`
		Generation    uint64          `json:"generation"`
		State         legacyStateFile `json:"state"`
	}{
		SchemaVersion: mutationJournalGenerationStateSchema,
		Generation:    8,
		State:         legacyState,
	})
	if err != nil {
		t.Fatalf("marshal version-three state: %v", err)
	}
	legacySnapshot := append(encoded, '\n')
	if err := os.WriteFile(statePath, legacySnapshot, 0o600); err != nil {
		t.Fatalf("write version-three state: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate version-three state: %v", err)
	}
	if err := store.version.Validate(); err != nil || store.version.Generation != 9 {
		t.Fatalf("migrated state version = %#v error %v, want valid generation 9", store.version, err)
	}
	record := store.state.MutationJournal[request.LogicalID]
	if record.ReservationVersion.Lineage != store.version.Lineage || record.ReservationVersion.Generation != 6 || !record.TerminalVersion.IsZero() {
		t.Fatalf("migrated mutation versions = reservation %#v terminal %#v, state %#v", record.ReservationVersion, record.TerminalVersion, store.version)
	}
	terminalRecord := store.state.MutationJournal[terminalRequest.LogicalID]
	if terminalRecord.ReservationVersion != (model.StateVersion{Lineage: store.version.Lineage, Generation: 6}) ||
		terminalRecord.TerminalVersion != (model.StateVersion{Lineage: store.version.Lineage, Generation: 7}) {
		t.Fatalf("migrated terminal versions = reservation %#v terminal %#v, state %#v", terminalRecord.ReservationVersion, terminalRecord.TerminalVersion, store.version)
	}
	persisted := loadPersistedCoreStateForTest(t, store)
	if persisted.version != store.version ||
		persisted.state.MutationJournal[terminalRequest.LogicalID].TerminalVersion != terminalRecord.TerminalVersion {
		t.Fatalf("persisted migrated Core state = %#v", persisted)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)
	terminalOutcome, err := newServiceWithStore(store).queryCoreMutationAt(
		context.Background(),
		CoreMutationQueryRequest{LogicalID: terminalRequest.LogicalID},
		mutationTestNow.Add(2*time.Second),
	)
	if err != nil || terminalOutcome.State != MutationStateCommitted ||
		terminalOutcome.StateVersion != terminalRecord.TerminalVersion {
		t.Fatalf("migrated terminal outcome = %#v error %v", terminalOutcome, err)
	}
}

func TestStatePersistenceMigratesRuntimeEvidenceProvenanceEpoch(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	const profileID = "profile-learning-epoch"
	const changeID = "change-old-learning-cache"
	oldCache := model.DecisionCache{
		ID:           "cache-old-direct-probe",
		ProfileID:    profileID,
		MatchKind:    "DOMAIN",
		MatchValue:   "www.cloudflare.com",
		SelectedPath: model.PathRef{Type: "node", Name: "stale-proxy"},
		Strategy:     "balanced",
		ExpiresAt:    mutationTestNow.Add(24 * time.Hour).Unix(),
	}
	oldState := emptyState()
	oldState.LastProfileID = profileID
	oldState.Profiles[profileID] = storedProfile{
		Profile:   &model.Profile{ID: profileID, SourceName: "preserved.yaml", Engine: "mihomo"},
		Content:   "preserved-content",
		UpdatedAt: mutationTestNow.Unix(),
	}
	oldState.RuntimePolicy[profileID] = model.RuntimePolicy{
		ProfileID:       profileID,
		Enabled:         true,
		CandidatePaths:  []model.PathRef{{Type: "direct"}, {Type: "node", Name: "stale-proxy"}},
		Strategy:        "balanced",
		CacheTTLSeconds: defaultCacheTTLSeconds,
	}
	oldState.RuleOverlays[profileID] = []model.RuleOverlay{{
		ID:        "rule-preserved",
		ProfileID: profileID,
		Enabled:   true,
		Kind:      "DOMAIN",
		Value:     "preserved.example",
		FixedPath: &model.PathRef{Type: "direct"},
	}}
	oldState.Observations[profileID] = []model.RuntimeObservation{{
		ID:          "observation-preserved",
		ProfileID:   profileID,
		State:       "closed",
		Destination: "preserved.example:443",
	}}
	oldState.DecisionCache[profileID] = []model.DecisionCache{oldCache}
	oldState.DecisionCache["profile-with-evidence-only"] = []model.DecisionCache{{ID: "cache-other-profile"}}
	oldState.MetricSamples[profileID] = []model.MetricSample{{
		ID:         "sample-old-direct-probe",
		ProfileID:  profileID,
		MatchKind:  "DOMAIN",
		MatchValue: "www.cloudflare.com",
		Path:       model.PathRef{Type: "direct"},
		Success:    false,
	}}
	oldState.MetricSamples["profile-with-evidence-only"] = []model.MetricSample{{ID: "sample-other-profile"}}
	oldState.RuntimeChanges[profileID] = []model.RuntimeChange{{
		ID:                    changeID,
		ProfileID:             profileID,
		Kind:                  "decision_cache",
		Action:                "clear_match",
		MatchKind:             oldCache.MatchKind,
		MatchValue:            oldCache.MatchValue,
		Summary:               "preserved-history",
		RollbackAction:        "restore_cache",
		PreviousDecisionCache: &oldCache,
		PreviousMetricSamples: cloneStateSlice(oldState.MetricSamples[profileID]),
		CreatedAt:             mutationTestNow.Unix(),
	}}
	oldSnapshot := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: learningEvidenceEpochStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    12,
		State:         oldState,
	})
	if err := os.WriteFile(statePath, oldSnapshot, 0o600); err != nil {
		t.Fatalf("write old learning-evidence snapshot: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate old learning evidence: %v", err)
	}
	if store.version.Generation != 13 {
		t.Fatalf("migrated generation = %d, want 13", store.version.Generation)
	}
	if len(store.state.DecisionCache) != 0 || len(store.state.MetricSamples) != 0 {
		t.Fatalf("old learning evidence survived migration: cache=%#v samples=%#v", store.state.DecisionCache, store.state.MetricSamples)
	}
	stored := store.state.Profiles[profileID]
	if store.state.LastProfileID != profileID || stored.Profile == nil || stored.Profile.SourceName != "preserved.yaml" || stored.Content != "preserved-content" {
		t.Fatalf("profile state was not preserved: last=%q profile=%#v", store.state.LastProfileID, stored)
	}
	if policy := store.state.RuntimePolicy[profileID]; policy.Strategy != "balanced" || len(policy.CandidatePaths) != 2 {
		t.Fatalf("runtime policy was not preserved: %#v", policy)
	}
	if rules := store.state.RuleOverlays[profileID]; len(rules) != 1 || rules[0].ID != "rule-preserved" {
		t.Fatalf("rule overlays were not preserved: %#v", rules)
	}
	if observations := store.state.Observations[profileID]; len(observations) != 0 {
		t.Fatalf("pre-provenance observations survived migration: %#v", observations)
	}
	changes := store.state.RuntimeChanges[profileID]
	if len(changes) != 1 || changes[0].ID != changeID || changes[0].Summary != "preserved-history" {
		t.Fatalf("runtime change history was not preserved: %#v", changes)
	}
	if changes[0].PreviousDecisionCache != nil || len(changes[0].PreviousMetricSamples) != 0 || changes[0].RollbackAction != "learn_again" {
		t.Fatalf("old rollback learning evidence survived migration: %#v", changes[0])
	}

	persisted := loadPersistedCoreStateForTest(t, store)
	if persisted.version != store.version || len(persisted.state.Observations) != 0 ||
		len(persisted.state.DecisionCache) != 0 || len(persisted.state.MetricSamples) != 0 {
		t.Fatalf("persisted learning-evidence Core migration = %#v", persisted)
	}
	history, _, err := store.runtimeHistory.Load(persisted.state.RuntimeHistoryRef)
	if err != nil {
		t.Fatalf("load migrated runtime history: %v", err)
	}
	if history.Profiles[profileID].RuntimeChanges[0].PreviousDecisionCache != nil {
		t.Fatalf("persisted migration retained old learning evidence: %#v", history)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)

	restoreRequest := mutationRequestForTest(t, mutationTestNow, 906, CoreMutationRestoreDecisionCache, restoreDecisionCacheMutationPayload{
		ProfileID:       profileID,
		RuntimeChangeID: changeID,
	})
	outcome := executeMutationForTest(t, newServiceWithStore(store), restoreRequest, mutationTestNow)
	if outcome.State != MutationStateRejectedTerminal || outcome.ErrorCode != "failed_precondition" {
		t.Fatalf("restore from migrated learning epoch = %#v, want failed_precondition", outcome)
	}
	if len(store.state.DecisionCache) != 0 || len(store.state.MetricSamples) != 0 {
		t.Fatalf("rejected old rollback recreated learning evidence: cache=%#v samples=%#v", store.state.DecisionCache, store.state.MetricSamples)
	}
}

func TestStatePersistenceRecoversPreviousRuntimeEvidenceProvenanceEpoch(t *testing.T) {
	for _, tc := range []struct {
		name           string
		corruptCurrent bool
	}{
		{name: "current_missing"},
		{name: "current_corrupt", corruptCurrent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dataDir := t.TempDir()
			statePath := filepath.Join(dataDir, stateFileName)
			const profileID = "profile-previous-learning-epoch"
			const changeID = "change-previous-learning-cache"
			oldCache := model.DecisionCache{
				ID:           "cache-previous-direct-probe",
				ProfileID:    profileID,
				MatchKind:    "DOMAIN",
				MatchValue:   "previous.example",
				SelectedPath: model.PathRef{Type: "node", Name: "stale-proxy"},
				Strategy:     "balanced",
				ExpiresAt:    mutationTestNow.Add(24 * time.Hour).Unix(),
			}
			oldSample := model.MetricSample{
				ID:            "sample-previous-direct-probe",
				ProfileID:     profileID,
				MatchKind:     "DOMAIN",
				MatchValue:    "previous.example",
				Path:          model.PathRef{Type: "direct"},
				Success:       false,
				FailureReason: "Resource not found",
			}
			oldState := emptyState()
			oldState.LastProfileID = profileID
			oldState.Profiles[profileID] = storedProfile{
				Profile:   &model.Profile{ID: profileID, SourceName: "previous.yaml", Engine: "mihomo"},
				Content:   "preserved-previous-content",
				UpdatedAt: mutationTestNow.Unix(),
			}
			oldState.RuntimePolicy[profileID] = model.RuntimePolicy{
				ProfileID:       profileID,
				Enabled:         true,
				CandidatePaths:  []model.PathRef{{Type: "direct"}, {Type: "node", Name: "stale-proxy"}},
				Strategy:        "balanced",
				CacheTTLSeconds: defaultCacheTTLSeconds,
			}
			oldState.RuleOverlays[profileID] = []model.RuleOverlay{{
				ID:        "rule-previous-preserved",
				ProfileID: profileID,
				Enabled:   true,
				Kind:      "DOMAIN",
				Value:     "rule.previous.example",
				FixedPath: &model.PathRef{Type: "direct"},
			}}
			oldState.Observations[profileID] = []model.RuntimeObservation{{
				ID:          "observation-previous-preserved",
				ProfileID:   profileID,
				State:       "closed",
				Destination: "rule.previous.example:443",
			}}
			oldState.DecisionCache[profileID] = []model.DecisionCache{oldCache}
			oldState.MetricSamples[profileID] = []model.MetricSample{oldSample}
			oldState.RuntimeChanges[profileID] = []model.RuntimeChange{{
				ID:                    changeID,
				ProfileID:             profileID,
				Kind:                  "decision_cache",
				Action:                "clear_match",
				Summary:               "preserved-previous-history",
				RollbackAction:        "restore_cache",
				PreviousDecisionCache: &oldCache,
				PreviousMetricSamples: []model.MetricSample{oldSample},
				CreatedAt:             mutationTestNow.Unix(),
			}}
			previousSnapshot := marshalEnvelopeForTest(t, stateEnvelope{
				SchemaVersion: learningEvidenceEpochStateSchema,
				Lineage:       statePersistenceTestLineage,
				Generation:    12,
				State:         oldState,
			})
			if err := os.WriteFile(statePath+".prev", previousSnapshot, 0o600); err != nil {
				t.Fatalf("write previous learning-evidence snapshot: %v", err)
			}
			if tc.corruptCurrent {
				if err := os.WriteFile(statePath, []byte("{corrupt-current\n"), 0o600); err != nil {
					t.Fatalf("write corrupt current snapshot: %v", err)
				}
			}

			store, err := newFileStore(dataDir)
			if err != nil {
				t.Fatalf("recover previous learning evidence: %v", err)
			}
			if store.version.Generation != 1 || store.version.Lineage == statePersistenceTestLineage {
				t.Fatalf("recovered version = %#v, want generation 1 under a fresh lineage", store.version)
			}
			if len(store.state.DecisionCache) != 0 || len(store.state.MetricSamples) != 0 {
				t.Fatalf("previous learning evidence survived recovery: cache=%#v samples=%#v", store.state.DecisionCache, store.state.MetricSamples)
			}
			stored := store.state.Profiles[profileID]
			if store.state.LastProfileID != profileID || stored.Profile == nil ||
				stored.Profile.SourceName != "previous.yaml" || stored.Content != "preserved-previous-content" {
				t.Fatalf("previous profile state was not preserved: last=%q profile=%#v", store.state.LastProfileID, stored)
			}
			if policy := store.state.RuntimePolicy[profileID]; policy.Strategy != "balanced" || len(policy.CandidatePaths) != 2 {
				t.Fatalf("previous runtime policy was not preserved: %#v", policy)
			}
			if rules := store.state.RuleOverlays[profileID]; len(rules) != 1 || rules[0].ID != "rule-previous-preserved" {
				t.Fatalf("previous rule overlays were not preserved: %#v", rules)
			}
			if observations := store.state.Observations[profileID]; len(observations) != 0 {
				t.Fatalf("previous pre-provenance observations survived recovery: %#v", observations)
			}
			changes := store.state.RuntimeChanges[profileID]
			if len(changes) != 1 || changes[0].ID != changeID || changes[0].Summary != "preserved-previous-history" {
				t.Fatalf("previous runtime history was not preserved: %#v", changes)
			}
			if changes[0].PreviousDecisionCache != nil || len(changes[0].PreviousMetricSamples) != 0 ||
				changes[0].RollbackAction != "learn_again" {
				t.Fatalf("previous rollback evidence survived recovery: %#v", changes[0])
			}

			repaired := loadPersistedCoreStateForTest(t, store)
			if repaired.version != store.version || len(repaired.state.Observations) != 0 ||
				len(repaired.state.DecisionCache) != 0 || len(repaired.state.MetricSamples) != 0 {
				t.Fatalf("repaired previous Core migration = %#v", repaired)
			}
			history, _, err := store.runtimeHistory.Load(repaired.state.RuntimeHistoryRef)
			if err != nil {
				t.Fatalf("load repaired runtime history: %v", err)
			}
			if history.Profiles[profileID].RuntimeChanges[0].PreviousDecisionCache != nil {
				t.Fatalf("repaired previous migration retained learning evidence: %#v", history)
			}
			assertCoreStateTombstoneForTest(t, dataDir, store)
		})
	}
}

func TestStatePersistenceLearningEpochCommittedRestoreReplayDoesNotRecreateEvidence(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "restore-replay.yaml",
		Content:    mutationProfileContent(t),
	})
	if err != nil {
		t.Fatalf("save restore replay profile: %v", err)
	}
	const matchValue = "restore-replay.example"
	seedRuntimeCacheForMutationTest(t, svc, profile.ID, matchValue)
	clearRequest := mutationRequestForTest(
		t,
		mutationTestNow,
		907,
		CoreMutationClearDecisionCache,
		clearDecisionCacheMutationPayload{
			ProfileID: profile.ID,
			Match: &decisionCacheMatchMutation{
				MatchKind:  "RUNTIME_MATCH_KIND_DOMAIN",
				MatchValue: matchValue,
			},
		},
	)
	clearOutcome := executeMutationForTest(t, svc, clearRequest, mutationTestNow)
	if clearOutcome.State != MutationStateCommitted || clearOutcome.Replayed {
		t.Fatalf("clear before restore replay migration = %#v", clearOutcome)
	}
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	clearChange := findRuntimeChange(config.ChangeHistory, "decision_cache", "clear_match")
	if clearChange.ID == "" || clearChange.PreviousDecisionCache == nil {
		t.Fatalf("clear before restore replay migration omitted rollback evidence: %#v", clearChange)
	}
	restoreRequest := mutationRequestForTest(
		t,
		mutationTestNow,
		908,
		CoreMutationRestoreDecisionCache,
		restoreDecisionCacheMutationPayload{
			ProfileID:       profile.ID,
			RuntimeChangeID: clearChange.ID,
		},
	)
	restoreOutcome := executeMutationForTest(t, svc, restoreRequest, mutationTestNow.Add(time.Second))
	if restoreOutcome.State != MutationStateCommitted || restoreOutcome.Replayed {
		t.Fatalf("restore before learning epoch migration = %#v", restoreOutcome)
	}
	if config = runtimeConfigForMutationTest(t, svc, profile.ID); len(config.DecisionCache) != 1 {
		t.Fatalf("committed restore did not recreate its pre-migration cache: %#v", config.DecisionCache)
	}

	store.mu.Lock()
	version := store.versionLocked()
	err = store.mutateAndSaveLocked(func() {
		store.state.MetricSamples[profile.ID] = storedMetricSamplesForTest(profile.ID, version, []model.MetricSample{{
			ID:            "sample-restore-replay-old-epoch",
			ProfileID:     profile.ID,
			MatchKind:     "DOMAIN",
			MatchValue:    matchValue,
			Path:          model.PathRef{Type: "direct"},
			Success:       false,
			FailureReason: "Resource not found",
			RecordedAt:    mutationTestNow.Unix(),
		}})
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("seed restored old-epoch metric sample: %v", err)
	}

	store.mu.Lock()
	oldEnvelope := stateEnvelope{
		SchemaVersion: currentStateSchema,
		Lineage:       store.version.Lineage,
		Generation:    store.version.Generation,
		State:         cloneStateFile(store.state),
	}
	store.mu.Unlock()
	if len(oldEnvelope.State.DecisionCache[profile.ID]) != 1 || len(oldEnvelope.State.MetricSamples[profile.ID]) != 1 {
		t.Fatalf("old restore replay snapshot omitted learning evidence: %#v", oldEnvelope.State)
	}
	oldEnvelope.SchemaVersion = stateLineageSchema
	oldSnapshot := marshalEnvelopeForTest(t, oldEnvelope)
	if _, _, _, decodeErr := decodeStateSnapshot(oldSnapshot); decodeErr != nil {
		t.Fatalf("decode pre-epoch committed restore snapshot: %v", decodeErr)
	}
	if err := os.WriteFile(statePath, oldSnapshot, 0o600); err != nil {
		t.Fatalf("write pre-epoch committed restore snapshot: %v", err)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("close Core store before legacy migration fixture: %v", err)
	}
	if err := os.Remove(filepath.Join(dataDir, runtimeHistoryDatabaseName)); err != nil {
		t.Fatalf("remove Core database from legacy migration fixture: %v", err)
	}

	migrated, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate committed restore snapshot: %v", err)
	}
	if migrated.version.Lineage != oldEnvelope.Lineage || migrated.version.Generation != oldEnvelope.Generation+1 {
		t.Fatalf("migrated committed restore version = %#v, want lineage %q generation %d", migrated.version, oldEnvelope.Lineage, oldEnvelope.Generation+1)
	}
	if len(migrated.state.DecisionCache) != 0 || len(migrated.state.MetricSamples) != 0 {
		t.Fatalf("committed restore evidence survived migration: cache=%#v samples=%#v", migrated.state.DecisionCache, migrated.state.MetricSamples)
	}
	changesBeforeReplay := len(migrated.state.RuntimeChanges[profile.ID])
	generationBeforeReplay := migrated.version.Generation
	replayed := executeMutationForTest(
		t,
		newServiceWithStore(migrated),
		restoreRequest,
		mutationTestNow.Add(2*time.Second),
	)
	if replayed.State != MutationStateCommitted || !replayed.Replayed || string(replayed.Result) != string(restoreOutcome.Result) {
		t.Fatalf("committed restore replay after migration = %#v, want replay of %#v", replayed, restoreOutcome)
	}
	if migrated.version.Generation != generationBeforeReplay {
		t.Fatalf("committed restore replay advanced generation from %d to %d", generationBeforeReplay, migrated.version.Generation)
	}
	if len(migrated.state.DecisionCache) != 0 || len(migrated.state.MetricSamples) != 0 {
		t.Fatalf("committed restore replay recreated learning evidence: cache=%#v samples=%#v", migrated.state.DecisionCache, migrated.state.MetricSamples)
	}
	if len(migrated.state.RuntimeChanges[profile.ID]) != changesBeforeReplay {
		t.Fatalf("committed restore replay appended runtime history: before=%d after=%d", changesBeforeReplay, len(migrated.state.RuntimeChanges[profile.ID]))
	}
}

func TestStatePersistenceCurrentLearningEvidenceSurvivesReload(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	svc := newServiceWithStore(store)
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "current-learning.yaml",
		Content:    mutationProfileContent(t),
	})
	if err != nil {
		t.Fatalf("save current learning profile: %v", err)
	}
	profileID := profile.ID
	cache := model.DecisionCache{
		ID:           "cache-current-learning",
		ProfileID:    profileID,
		MatchKind:    "DOMAIN",
		MatchValue:   "current.example",
		SelectedPath: model.PathRef{Type: "direct"},
	}
	store.mu.Lock()
	store.state.DecisionCache[profileID] = []model.DecisionCache{cache}
	store.state.MetricSamples[profileID] = storedMetricSamplesForTest(profileID, store.versionLocked(), []model.MetricSample{{
		ID:         "sample-current-learning",
		ProfileID:  profileID,
		MatchKind:  cache.MatchKind,
		MatchValue: cache.MatchValue,
		Path:       cache.SelectedPath,
		Success:    true,
	}})
	store.state.RuntimeChanges[profileID] = []model.RuntimeChange{{
		ID:                    "change-current-learning",
		ProfileID:             profileID,
		Kind:                  "decision_cache",
		Action:                "clear_match",
		RollbackAction:        "restore_cache",
		PreviousDecisionCache: &cache,
	}}
	store.state.RuntimeChangeSequence[profileID] = 1
	err = store.saveLocked()
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("save current learning evidence: %v", err)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload current learning evidence: %v", err)
	}
	if caches := reloaded.state.DecisionCache[profileID]; len(caches) != 1 || caches[0].ID != cache.ID {
		t.Fatalf("current decision cache was discarded: %#v", caches)
	}
	if samples := reloaded.state.MetricSamples[profileID]; len(samples) != 1 || samples[0].ID != "sample-current-learning" {
		t.Fatalf("current metric samples were discarded: %#v", samples)
	}
	changes := reloaded.state.RuntimeChanges[profileID]
	if len(changes) != 1 || changes[0].PreviousDecisionCache == nil || changes[0].PreviousDecisionCache.ID != cache.ID || changes[0].RollbackAction != "restore_cache" {
		t.Fatalf("current rollback snapshot was discarded: %#v", changes)
	}
}

func TestStatePersistenceRejectsMissingOrZeroCurrentMutationJournalGeneration(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state string
	}{
		{name: "missing", state: `{}`},
		{name: "zero", state: `{"mutation_journal_generation":0}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content := []byte(fmt.Sprintf(
				`{"schema_version":%d,"lineage":%q,"generation":7,"runtime_history":{"schema_version":%d,"database_id":"runtime_history_11111111111111111111111111111111"},"state":%s}`,
				currentStateSchema,
				statePersistenceTestLineage,
				runtimeHistoryStorageSchema,
				tc.state,
			))
			if _, _, _, err := decodeStateSnapshot(content); err == nil || !strings.Contains(err.Error(), "mutation journal generation") {
				t.Fatalf("decode error = %v, want mutation journal generation rejection", err)
			}
		})
	}
}

func TestStatePersistenceReloadNormalizationAdvancesMutationJournalGeneration(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	request := mutationRequestForTest(t, mutationTestNow, 901, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "normalize-running.yaml",
		Content:    mutationProfileContent(t),
	})
	canonical, _, err := canonicalCoreMutationPayload(request.Operation, request.Payload)
	if err != nil {
		t.Fatalf("canonical mutation payload: %v", err)
	}
	state := emptyState()
	state.MutationJournalGeneration = 15
	state.MutationJournal[request.LogicalID] = storedMutationRecord{
		Operation:          request.Operation,
		Fingerprint:        request.PayloadFingerprint,
		PayloadSHA256:      request.PayloadSHA256,
		Payload:            canonical,
		State:              MutationStateRunning,
		CreatedUnixMS:      request.CreatedUnixMS,
		ExpiresUnixMS:      request.ExpiresUnixMS,
		DedupeUntilUnixMS:  dedupeUntil(request.CreatedUnixMS),
		ReservationVersion: model.StateVersion{Lineage: statePersistenceTestLineage, Generation: 8},
	}
	snapshot := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: profileContentReferenceStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		State:         state,
	})
	if err := os.WriteFile(statePath, snapshot, 0o600); err != nil {
		t.Fatalf("write running snapshot: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload running snapshot: %v", err)
	}
	record := store.state.MutationJournal[request.LogicalID]
	if store.version.Generation != 10 || store.state.MutationJournalGeneration != 16 || record.State != MutationStateReserved {
		t.Fatalf(
			"normalized state = generation %d journal generation %d record state %q",
			store.version.Generation,
			store.state.MutationJournalGeneration,
			record.State,
		)
	}
	persisted := loadPersistedCoreStateForTest(t, store)
	if persisted.state.MutationJournalGeneration != 16 ||
		persisted.state.MutationJournal[request.LogicalID].State != MutationStateReserved {
		t.Fatalf("persisted normalized Core state = %#v", persisted.state)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)
}

func TestStatePersistenceRejectsFutureVersionWithoutFallback(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	future := []byte(fmt.Sprintf("{\"schema_version\":%d,\"generation\":9,\"state\":{\"last_profile_id\":\"future\"}}\n", currentStateSchema+1))
	validPrevious := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: currentStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    8,
		State: stateFile{
			LastProfileID:             "previous",
			MutationJournalGeneration: 1,
		},
	})
	if err := os.WriteFile(statePath, future, 0o600); err != nil {
		t.Fatalf("write future state: %v", err)
	}
	if err := os.WriteFile(statePath+".prev", validPrevious, 0o600); err != nil {
		t.Fatalf("write previous state: %v", err)
	}

	_, err := newFileStore(dataDir)
	if !errors.Is(err, errFutureStateSchema) {
		t.Fatalf("new file store error = %v, want future schema error", err)
	}
	assertFileContentForTest(t, statePath, future)
	assertFileContentForTest(t, statePath+".prev", validPrevious)
}

func TestStatePersistenceRejectsInvalidCurrentLineageWithoutFallback(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	invalid := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: currentStateSchema,
		Lineage:       "s1:0123456789ABCDEF0123456789ABCDEF",
		Generation:    9,
		State:         emptyState(),
	})
	validPrevious := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: currentStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    8,
		State:         emptyState(),
	})
	if err := os.WriteFile(statePath, invalid, 0o600); err != nil {
		t.Fatalf("write invalid-lineage state: %v", err)
	}
	if err := os.WriteFile(statePath+".prev", validPrevious, 0o600); err != nil {
		t.Fatalf("write valid previous state: %v", err)
	}

	_, err := newFileStore(dataDir)
	if !errors.Is(err, model.ErrInvalidStateVersion) {
		t.Fatalf("new file store error = %v, want invalid state version", err)
	}
	assertFileContentForTest(t, statePath, invalid)
	assertFileContentForTest(t, statePath+".prev", validPrevious)
}

func TestStatePersistenceRecoversCorruptPrimaryFromPrevious(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	originalLineage := store.version.Lineage
	saveStateForTest(t, store, "known-good")
	saveStateForTest(t, store, "lost-current")
	if _, err := store.coreState.history.db.Exec(
		"UPDATE core_business_state SET payload = ? WHERE singleton = 1",
		[]byte("{corrupt-primary\n"),
	); err != nil {
		t.Fatalf("corrupt current Core projection: %v", err)
	}

	recovered, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("recover file store: %v", err)
	}
	if recovered.state.LastProfileID != "known-good" {
		t.Fatalf("recovered last_profile_id = %q, want known-good", recovered.state.LastProfileID)
	}
	if recovered.version.Generation != 1 || recovered.version.Lineage == originalLineage {
		t.Fatalf("repaired version = %#v, want generation 1 under a fresh lineage", recovered.version)
	}
	repaired, err := recovered.coreState.Load()
	if err != nil || repaired.state.LastProfileID != "known-good" || repaired.version != recovered.version {
		t.Fatalf("repaired Core state = %#v error %v", repaired, err)
	}
	if _, err := recovered.coreState.LoadRecovery(); !errors.Is(err, errCoreStateNoRecovery) {
		t.Fatalf("recovery reset retained stale predecessor: %v", err)
	}
}

func TestStatePersistenceRecoveryForkRetainsMutationReceiptLineage(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	oldLineage := store.version.Lineage
	request := mutationRequestForTest(t, mutationTestNow, 903, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "recovery-receipt.yaml",
		Content:    mutationProfileContent(t),
	})
	committed := executeMutationForTest(t, newServiceWithStore(store), request, mutationTestNow)
	if committed.State != MutationStateCommitted || committed.StateVersion.Lineage != oldLineage {
		t.Fatalf("committed mutation = %#v, want old lineage %q", committed, oldLineage)
	}
	// A later business commit makes the terminal receipt part of the exact Core
	// recovery predecessor; corrupt only its ordinary successor projection.
	saveStateForTest(t, store, "post-terminal-successor")
	if _, err := store.coreState.history.db.Exec(
		"UPDATE core_business_state SET payload = ? WHERE singleton = 1",
		[]byte("{lost-successor\n"),
	); err != nil {
		t.Fatalf("corrupt successor Core projection: %v", err)
	}

	recovered, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("recover terminal previous snapshot: %v", err)
	}
	if recovered.version.Lineage == oldLineage || recovered.version.Generation != 1 {
		t.Fatalf("recovery fork version = %#v, want fresh lineage generation 1", recovered.version)
	}
	record := recovered.state.MutationJournal[request.LogicalID]
	if record.ReservationVersion.Lineage != oldLineage || record.TerminalVersion.Lineage != oldLineage ||
		record.TerminalVersion != committed.StateVersion {
		t.Fatalf("recovered receipt versions = reservation %#v terminal %#v, want original receipt %#v", record.ReservationVersion, record.TerminalVersion, committed.StateVersion)
	}
	replayed := executeMutationForTest(t, newServiceWithStore(recovered), request, mutationTestNow.Add(time.Second))
	if !replayed.Replayed || replayed.StateVersion != recovered.version {
		t.Fatalf("recovered replay = %#v, want fresh witness %#v", replayed, recovered.version)
	}
	recoveredService := newServiceWithStore(recovered)
	queried, err := recoveredService.queryCoreMutationAt(
		context.Background(),
		CoreMutationQueryRequest{LogicalID: request.LogicalID},
		mutationTestNow.Add(time.Second),
	)
	if err != nil || queried.StateVersion != recovered.version {
		t.Fatalf("recovered query = %#v error %v, want fresh witness %#v", queried, err, recovered.version)
	}
	listed, err := recoveredService.listCoreMutationsAt(context.Background(), CoreMutationListRequest{}, mutationTestNow.Add(time.Second))
	if err != nil || len(listed.Mutations) != 1 || listed.SnapshotVersion != recovered.version || listed.Mutations[0].StateVersion != recovered.version {
		t.Fatalf("recovered list = %#v error %v, want fresh witness %#v", listed, err, recovered.version)
	}
	profileID := mutationResultProfileIDForTest(t, committed)
	artifact, err := recoveredService.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{
		ProfileID:               profileID,
		MinimumStateVersion:     replayed.StateVersion,
		Target:                  model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(),
		SmartRouting:            legacySmartRoutingForTunnelArtifactTest(),
	})
	if err != nil || artifact.SourceStateVersion != recovered.version || artifact.ConfigYAML == "" {
		t.Fatalf("prepare from recovered witness = %#v error %v", artifact, err)
	}
	if _, err := recovered.coreState.LoadRecovery(); !errors.Is(err, errCoreStateNoRecovery) {
		t.Fatalf("recovered Core state retained stale predecessor: %v", err)
	}
}

func TestStatePersistenceRecoveryDoesNotReattestLostCurrentOnlyMutation(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	request := mutationRequestForTest(t, mutationTestNow, 904, CoreMutationSaveProfile, model.ImportProfileRequest{
		SourceName: "lost-current-only.yaml",
		Content:    mutationProfileContent(t),
	})
	committed := executeMutationForTest(t, newServiceWithStore(store), request, mutationTestNow)
	if committed.State != MutationStateCommitted {
		t.Fatalf("current-only mutation = %#v", committed)
	}
	// The terminal transaction's predecessor contains only the durable
	// reservation. Losing the terminal business projection must never turn that
	// predecessor into a terminal attestation.
	if _, err := store.coreState.history.db.Exec(
		"UPDATE core_business_state SET payload = ? WHERE singleton = 1",
		[]byte("{lost-current-only\n"),
	); err != nil {
		t.Fatalf("corrupt current-only Core projection: %v", err)
	}

	recovered, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("recover pre-mutation previous snapshot: %v", err)
	}
	outcome, err := newServiceWithStore(recovered).queryCoreMutationAt(
		context.Background(),
		CoreMutationQueryRequest{LogicalID: request.LogicalID},
		mutationTestNow.Add(time.Second),
	)
	if err != nil || outcome.State != MutationStateReserved || outcome.Terminal ||
		outcome.StateVersion != recovered.version {
		t.Fatalf("lost current-only query = %#v error %v, want recovered reservation", outcome, err)
	}
}

func TestStatePersistenceRejectsWhenBothSnapshotsAreCorrupt(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	current := []byte("{corrupt-current\n")
	previous := []byte("null\n")
	if err := os.WriteFile(statePath, current, 0o600); err != nil {
		t.Fatalf("write corrupt current: %v", err)
	}
	if err := os.WriteFile(statePath+".prev", previous, 0o600); err != nil {
		t.Fatalf("write corrupt previous: %v", err)
	}

	_, err := newFileStore(dataDir)
	if err == nil || !strings.Contains(err.Error(), "no valid snapshot") {
		t.Fatalf("new file store error = %v, want both snapshots invalid", err)
	}
	assertFileContentForTest(t, statePath, current)
	assertFileContentForTest(t, statePath+".prev", previous)
}

func TestStatePersistenceRejectsSchemaLessEnvelopeInsteadOfDroppingNestedState(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	malformedEnvelope := []byte(`{"generation":9,"state":{"last_profile_id":"must-not-be-dropped"}}` + "\n")
	validPrevious := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: currentStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    8,
		State: stateFile{
			LastProfileID:             "recovered-previous",
			MutationJournalGeneration: 1,
		},
	})
	if err := os.WriteFile(statePath, malformedEnvelope, 0o600); err != nil {
		t.Fatalf("write schema-less envelope: %v", err)
	}
	if err := os.WriteFile(statePath+".prev", validPrevious, 0o600); err != nil {
		t.Fatalf("write valid previous: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("recover schema-less envelope: %v", err)
	}
	if store.state.LastProfileID != "recovered-previous" || store.version.Generation != 1 || store.version.Lineage == statePersistenceTestLineage {
		t.Fatalf("recovered state = profile %q generation %d", store.state.LastProfileID, store.version.Generation)
	}
	repaired := loadPersistedCoreStateForTest(t, store)
	if repaired.state.LastProfileID != "recovered-previous" || repaired.version != store.version {
		t.Fatalf("repaired Core state = profile %q version %#v", repaired.state.LastProfileID, repaired.version)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)
}

func TestStatePersistenceRejectsUnknownLegacyFieldsFailClosed(t *testing.T) {
	_, _, _, err := decodeStateSnapshot([]byte(`{"last_profile_id":"legacy","unexpected":"must-not-drop"}`))
	if err == nil || !strings.Contains(err.Error(), "unsupported field") {
		t.Fatalf("unknown legacy field error = %v", err)
	}
}

func TestStatePersistenceUsesPrivateFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file permissions are enforced by the Android/Linux backend")
	}
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	saveStateForTest(t, store, "first")
	saveStateForTest(t, store, "second")

	for _, path := range []string{
		statePath,
		filepath.Join(dataDir, runtimeHistoryDatabaseName),
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", filepath.Base(path), err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("%s permissions = %#o, want 0600", filepath.Base(path), got)
		}
	}
	if _, err := os.Stat(statePath + ".prev"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("schema-12 production write created legacy previous snapshot: %v", err)
	}
}

func TestStatePersistenceFailureDoesNotTruncateCurrent(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	store := newLegacyFileStoreForTest(dataDir)
	saveStateForTest(t, store, "durable")
	before, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read durable state: %v", err)
	}

	beforeVersion := store.version
	backend, ok := store.backend.(*fileSnapshotBackend)
	if !ok {
		t.Fatalf("backend type = %T, want *fileSnapshotBackend", store.backend)
	}
	backend.ops = &failNextTempSyncOperations{fileOperations: backend.ops, failNext: true}
	store.mu.Lock()
	store.state.LastProfileID = "must-not-replace-durable"
	err = store.saveLocked()
	store.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "injected temp sync failure") {
		t.Fatalf("save error = %v, want injected sync failure", err)
	}
	if store.version != beforeVersion {
		t.Fatalf("failed save published version %#v, want unchanged %#v", store.version, beforeVersion)
	}
	assertFileContentForTest(t, statePath, before)

	temps, err := filepath.Glob(filepath.Join(dataDir, "."+stateFileName+".tmp-*"))
	if err != nil {
		t.Fatalf("glob temp files: %v", err)
	}
	if len(temps) != 0 {
		t.Fatalf("temporary files were not cleaned up: %v", temps)
	}

	reloaded := readStateEnvelopeForTest(t, statePath)
	if reloaded.State.LastProfileID != "durable" {
		t.Fatalf("disk state after failed save = %q, want durable", reloaded.State.LastProfileID)
	}
}

func TestStatePersistenceTracksRenameWhenDirectorySyncFails(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	store := newLegacyFileStoreForTest(dataDir)
	saveStateForTest(t, store, "generation-one")

	backend, ok := store.backend.(*fileSnapshotBackend)
	if !ok {
		t.Fatalf("backend type = %T, want *fileSnapshotBackend", store.backend)
	}
	originalOperations := backend.ops
	backend.ops = &failDirectorySyncOperations{
		fileOperations: originalOperations,
		failAt:         2, // .prev sync succeeds; current rename then its directory sync fails.
	}
	store.mu.Lock()
	store.state.LastProfileID = "generation-two-uncertain"
	err := store.saveLocked()
	store.mu.Unlock()
	if err == nil || !snapshotWasReplaced(err) || !strings.Contains(err.Error(), "durability is uncertain") {
		t.Fatalf("save error = %v, want replaced-but-durability-uncertain error", err)
	}
	if store.version.Generation != 3 {
		t.Fatalf("in-memory generation after uncertain commit = %d, want 3", store.version.Generation)
	}
	uncertain := readStateEnvelopeForTest(t, statePath)
	if uncertain.Generation != 3 || uncertain.State.LastProfileID != "generation-two-uncertain" {
		t.Fatalf("uncertain current = generation %d, profile %q", uncertain.Generation, uncertain.State.LastProfileID)
	}

	backend.ops = originalOperations
	saveStateForTest(t, store, "generation-three")
	current := readStateEnvelopeForTest(t, statePath)
	if current.Generation != 4 || current.State.LastProfileID != "generation-three" {
		t.Fatalf("current after retry = generation %d, profile %q", current.Generation, current.State.LastProfileID)
	}
	previous := readStateEnvelopeForTest(t, statePath+".prev")
	if previous.Generation != 3 || previous.State.LastProfileID != "generation-two-uncertain" {
		t.Fatalf("previous after retry = generation %d, profile %q", previous.Generation, previous.State.LastProfileID)
	}
}

func FuzzDecodeStateSnapshot(f *testing.F) {
	f.Add([]byte("{}"))
	f.Add([]byte("null"))
	f.Add([]byte("{broken"))
	f.Add([]byte("{\"schema_version\":1,\"generation\":1,\"state\":{}}"))
	f.Add([]byte("{\"schema_version\":2,\"generation\":2,\"state\":{}}"))
	f.Add([]byte("{\"schema_version\":3,\"generation\":3,\"state\":{\"mutation_journal_generation\":1}}"))
	f.Fuzz(func(t *testing.T, content []byte) {
		state, _, _, err := decodeStateSnapshot(content)
		if err == nil {
			if state.Profiles == nil || state.RuntimePolicy == nil || state.RuntimeChanges == nil || state.MutationJournal == nil {
				t.Fatalf("valid decoded state has nil maps: %#v", state)
			}
		}
	})
}

type failNextTempSyncOperations struct {
	fileOperations
	failNext bool
}

func (o *failNextTempSyncOperations) CreateTemp(dir, pattern string) (atomicTempFile, error) {
	file, err := o.fileOperations.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	if !o.failNext {
		return file, nil
	}
	o.failNext = false
	return &syncFailingTempFile{atomicTempFile: file}, nil
}

type syncFailingTempFile struct {
	atomicTempFile
}

func (*syncFailingTempFile) Sync() error {
	return errors.New("injected temp sync failure")
}

type failDirectorySyncOperations struct {
	fileOperations
	opened int
	failAt int
}

func (o *failDirectorySyncOperations) Open(path string) (syncFile, error) {
	file, err := o.fileOperations.Open(path)
	if err != nil {
		return nil, err
	}
	o.opened++
	if o.opened != o.failAt {
		return file, nil
	}
	return &syncFailingFile{syncFile: file}, nil
}

type syncFailingFile struct {
	syncFile
}

func (*syncFailingFile) Sync() error {
	return errors.New("injected directory sync failure")
}

func saveStateForTest(t *testing.T, store *stateStore, lastProfileID string) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	store.state.LastProfileID = lastProfileID
	if err := store.saveLocked(); err != nil {
		t.Fatalf("save state %q: %v", lastProfileID, err)
	}
}

func newLegacyFileStoreForTest(dataDir string) *stateStore {
	version := mustNewStateVersion()
	return &stateStore{
		backend:               newFileSnapshotBackend(filepath.Join(dataDir, stateFileName)),
		runtimeHistory:        newMemoryRuntimeHistoryStore(),
		state:                 emptyState(),
		version:               version,
		businessVersion:       version,
		profileContentStaging: newMemoryProfileContentStagingStore(),
		profileContentBlobs:   newMemoryProfileContentBlobStore(),
	}
}

func readStateEnvelopeForTest(t *testing.T, path string) stateEnvelope {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}
	var envelope stateEnvelope
	if err := json.Unmarshal(content, &envelope); err != nil {
		t.Fatalf("decode %s: %v", filepath.Base(path), err)
	}
	return envelope
}

func loadPersistedCoreStateForTest(
	t *testing.T,
	store *stateStore,
) coreStateLoadResult {
	t.Helper()
	if store.coreState == nil {
		t.Fatal("test store has no Core SQLite authority")
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatalf("load persisted Core state: %v", err)
	}
	return loaded
}

func assertCoreStateTombstoneForTest(
	t *testing.T,
	dataDir string,
	store *stateStore,
) {
	t.Helper()
	tombstone, err := inspectCoreStateTombstone(dataDir)
	if err != nil {
		t.Fatalf("inspect Core state tombstone: %v", err)
	}
	if tombstone == nil || tombstone.SchemaVersion != coreStateSQLiteStorageSchema ||
		tombstone.Storage != coreStateTombstoneStorage ||
		tombstone.DatabaseID != store.runtimeHistoryRef.DatabaseID {
		t.Fatalf("Core state tombstone = %#v, database %#v", tombstone, store.runtimeHistoryRef)
	}
	if _, err := os.Stat(filepath.Join(dataDir, stateFileName) + ".prev"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("legacy previous snapshot was not retired: %v", err)
	}
}

func marshalEnvelopeForTest(t *testing.T, envelope stateEnvelope) []byte {
	t.Helper()
	var state any = envelope.State
	switch {
	case envelope.SchemaVersion >= stateLineageSchema &&
		envelope.SchemaVersion < profileCompileSummaryRetirementStateSchema:
		state = legacyProfileCompileSummaryStateForTest(envelope.State)
	case envelope.SchemaVersion >= profileCompileSummaryRetirementStateSchema &&
		envelope.SchemaVersion < profileContentReferenceStateSchema:
		state = legacyInlineProfileContentStateForTest(envelope.State)
	case envelope.SchemaVersion >= runtimeHistorySQLiteStateSchema:
		state = businessStateFromState(envelope.State)
	}
	var value any = struct {
		SchemaVersion int    `json:"schema_version"`
		Lineage       string `json:"lineage"`
		Generation    uint64 `json:"generation"`
		State         any    `json:"state"`
	}{
		SchemaVersion: envelope.SchemaVersion,
		Lineage:       envelope.Lineage,
		Generation:    envelope.Generation,
		State:         state,
	}
	if envelope.SchemaVersion >= runtimeHistorySQLiteStateSchema {
		reference := envelope.RuntimeHistory
		if reference == nil {
			reference = &runtimeHistoryReference{
				SchemaVersion: runtimeHistoryStorageSchema,
				DatabaseID:    "runtime_history_11111111111111111111111111111111",
			}
		}
		value = struct {
			SchemaVersion  int                      `json:"schema_version"`
			Lineage        string                   `json:"lineage"`
			Generation     uint64                   `json:"generation"`
			RuntimeHistory *runtimeHistoryReference `json:"runtime_history"`
			State          any                      `json:"state"`
		}{
			SchemaVersion:  envelope.SchemaVersion,
			Lineage:        envelope.Lineage,
			Generation:     envelope.Generation,
			RuntimeHistory: reference,
			State:          state,
		}
	}
	if envelope.SchemaVersion < stateLineageSchema {
		value = struct {
			SchemaVersion int    `json:"schema_version"`
			Generation    uint64 `json:"generation"`
			State         any    `json:"state"`
		}{
			SchemaVersion: envelope.SchemaVersion,
			Generation:    envelope.Generation,
			State:         state,
		}
	}
	content, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}
	return append(content, '\n')
}

func legacyProfileCompileSummaryStateForTest(
	state stateFile,
) legacyProfileCompileSummaryStateFile {
	profiles := make(map[string]legacyStoredProfile, len(state.Profiles))
	for profileID, stored := range state.Profiles {
		profiles[profileID] = legacyStoredProfile{
			Profile:   stored.Profile,
			Content:   stored.Content,
			UpdatedAt: stored.UpdatedAt,
		}
	}
	return legacyProfileCompileSummaryStateFile{
		LastProfileID:                   state.LastProfileID,
		Profiles:                        profiles,
		RuntimePolicy:                   state.RuntimePolicy,
		RuleOverlays:                    state.RuleOverlays,
		DecisionCache:                   state.DecisionCache,
		Observations:                    state.Observations,
		MetricSamples:                   state.MetricSamples,
		MetricSampleRetentionSaturated:  state.MetricSampleRetentionSaturated,
		RuntimeChanges:                  state.RuntimeChanges,
		RuntimeChangeRetentionSaturated: state.RuntimeChangeRetentionSaturated,
		RuntimeChangeSequence:           state.RuntimeChangeSequence,
		MutationJournalGeneration:       state.MutationJournalGeneration,
		MutationJournal:                 state.MutationJournal,
		MutationDedupeFloorUnixMS:       state.MutationDedupeFloorUnixMS,
	}
}

func legacyInlineProfileContentStateForTest(
	state stateFile,
) legacyInlineProfileContentStateFile {
	profiles := make(map[string]legacyInlineStoredProfile, len(state.Profiles))
	for profileID, stored := range state.Profiles {
		profiles[profileID] = legacyInlineStoredProfile{
			Profile:   stored.Profile,
			Content:   stored.Content,
			UpdatedAt: stored.UpdatedAt,
		}
	}
	return legacyInlineProfileContentStateFile{
		LastProfileID:                   state.LastProfileID,
		Profiles:                        profiles,
		RuntimePolicy:                   state.RuntimePolicy,
		RuleOverlays:                    state.RuleOverlays,
		DecisionCache:                   state.DecisionCache,
		Observations:                    state.Observations,
		MetricSamples:                   state.MetricSamples,
		MetricSampleRetentionSaturated:  state.MetricSampleRetentionSaturated,
		RuntimeChanges:                  state.RuntimeChanges,
		RuntimeChangeRetentionSaturated: state.RuntimeChangeRetentionSaturated,
		RuntimeChangeSequence:           state.RuntimeChangeSequence,
		MutationJournalGeneration:       state.MutationJournalGeneration,
		MutationJournal:                 state.MutationJournal,
		MutationDedupeFloorUnixMS:       state.MutationDedupeFloorUnixMS,
	}
}

func assertFileContentForTest(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s content changed: got %q, want %q", filepath.Base(path), got, want)
	}
}
