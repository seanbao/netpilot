package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
)

func TestLegacyProfileSourceNameRepairIsDeterministicBoundedUTF8(t *testing.T) {
	for name, testCase := range map[string]struct {
		input string
		want  string
	}{
		"padded":  {input: "  legacy.yaml\t", want: "legacy.yaml"},
		"control": {input: "legacy\x00name.yaml", want: "legacy_name.yaml"},
		"empty":   {input: " \r\n\t", want: "inline"},
		"invalid": {input: string([]byte{'a', 0xff, 'b'}), want: "a\ufffdb"},
	} {
		t.Run(name, func(t *testing.T) {
			first := migrateLegacyProfileSourceName(testCase.input)
			second := migrateLegacyProfileSourceName(testCase.input)
			if first != testCase.want || second != first {
				t.Fatalf("repair = %q then %q, want stable %q", first, second, testCase.want)
			}
			if err := validateCanonicalProfileSourceName(first); err != nil {
				t.Fatalf("repaired source_name %q is not canonical: %v", first, err)
			}
		})
	}

	overlong := strings.Repeat("界", maxProfileSourceNameBytes)
	repaired := migrateLegacyProfileSourceName(overlong)
	if len(repaired) > maxProfileSourceNameBytes || !utf8.ValidString(repaired) ||
		!strings.HasSuffix(repaired, "~"+legacyProfileSourceNameDigest(overlong)) {
		t.Fatalf("overlong repair is not bounded UTF-8 with digest: bytes=%d value=%q", len(repaired), repaired)
	}
	if repaired != migrateLegacyProfileSourceName(overlong) {
		t.Fatal("overlong repair is not deterministic")
	}
}

func TestStatePersistenceMigratesPoisonedVersionSevenProfileForOP105AndOP130(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	snapshot := bytes.Replace(
		versionSevenCompileSummarySnapshotForTest(t),
		[]byte("version-seven.yaml"),
		[]byte("  version-seven.yaml  "),
		1,
	)
	if err := os.WriteFile(statePath, snapshot, 0o600); err != nil {
		t.Fatalf("write poisoned version-seven snapshot: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate poisoned version-seven snapshot: %v", err)
	}
	service := newServiceWithStore(store)
	listed, err := service.ListProfiles(context.Background())
	if err != nil || len(listed.Profiles) != 1 {
		t.Fatalf("OP105 migrated catalogue = %#v, err=%v", listed, err)
	}
	summary := listed.Profiles[0]
	if summary.SourceName != "version-seven.yaml" {
		t.Fatalf("OP105 migrated source_name = %q", summary.SourceName)
	}
	detail, err := service.GetProfileDetail(context.Background(), model.GetProfileDetailRequest{
		ProfileID:             summary.ID,
		ExpectedContentSHA256: summary.ContentSHA256,
		MinimumStateVersion:   &listed.StateVersion,
	})
	if err != nil || detail.Profile.SourceName != summary.SourceName {
		t.Fatalf("OP130 migrated detail = %#v, err=%v", detail, err)
	}
	persisted := loadPersistedCoreStateForTest(t, store)
	if persisted.version != store.version ||
		persisted.state.Profiles[summary.ID].Profile.SourceName != summary.SourceName {
		t.Fatalf("persisted migrated authority = %#v", persisted)
	}
	assertCoreStateTombstoneForTest(t, dataDir, store)

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload migrated version-seven snapshot: %v", err)
	}
	if reloaded.version != store.version ||
		reloaded.state.Profiles[summary.ID].Profile.SourceName != summary.SourceName {
		t.Fatalf("reloaded migrated authority = version %#v state %#v", reloaded.version, reloaded.state.Profiles[summary.ID])
	}
}

func TestStatePersistenceMigratesPoisonedVersionEightProfileExactlyOnce(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	original := strings.Repeat("界", maxProfileSourceNameBytes) + "\x00.yaml"
	content := "proxies: []\n"
	state := emptyState()
	state.Profiles["profile-v8-source"] = storedProfileForSourceNameMigrationTest(
		"profile-v8-source",
		original,
		content,
	)
	snapshot := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: profileCompileSummaryRetirementStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		State:         state,
	})
	if err := os.WriteFile(statePath, snapshot, 0o600); err != nil {
		t.Fatalf("write poisoned version-eight snapshot: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate poisoned version-eight snapshot: %v", err)
	}
	want := migrateLegacyProfileSourceName(original)
	got := store.state.Profiles["profile-v8-source"].Profile.SourceName
	if got != want || len(got) > maxProfileSourceNameBytes || !utf8.ValidString(got) {
		t.Fatalf("migrated version-eight source_name = %q, want %q", got, want)
	}
	firstRewrite, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read migrated version-eight snapshot: %v", err)
	}
	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload migrated version-eight snapshot: %v", err)
	}
	secondLoad, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read reloaded version-eight snapshot: %v", err)
	}
	if reloaded.version != store.version || !bytes.Equal(secondLoad, firstRewrite) {
		t.Fatalf("second load rewrote schema-nine snapshot: versions %#v / %#v", store.version, reloaded.version)
	}
}

func TestStatePersistenceMigratesAndReplaysLegacyOP104AndOP107SourceNames(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	content := mutationProfileContent(t)
	size, hash := profileContentMetadata(content)
	descriptor := model.ProfileContentDescriptor{
		ContentSizeBytes: size,
		ContentSHA256:    hash,
	}
	saveID, saveRecord := legacyProfileSourceMutationRecordForTest(
		t,
		CoreMutationSaveProfile,
		model.SaveProfileMutationRequest{
			SourceName:        "  legacy-save.yaml  ",
			ContentDescriptor: descriptor,
		},
		920,
	)
	renameID, renameRecord := legacyProfileSourceMutationRecordForTest(
		t,
		CoreMutationRenameProfile,
		model.RenameProfileRequest{
			ProfileID:  "profile-to-rename",
			SourceName: "legacy\x00rename.yaml",
		},
		921,
	)
	state := emptyState()
	state.MutationJournalGeneration = 7
	state.MutationJournal[saveID] = saveRecord
	state.MutationJournal[renameID] = renameRecord
	state.Profiles["profile-to-rename"] = storedProfileForSourceNameMigrationTest(
		"profile-to-rename",
		"before-rename.yaml",
		"proxies: []\n",
	)
	snapshot := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: profileCompileSummaryRetirementStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		State:         state,
	})
	if err := os.WriteFile(statePath, snapshot, 0o600); err != nil {
		t.Fatalf("write legacy profile mutation snapshot: %v", err)
	}
	staging, err := newFileProfileContentStagingStore(dataDir)
	if err != nil {
		t.Fatalf("open profile content staging: %v", err)
	}
	if err := staging.pinMutation(saveID, descriptor, nil, []byte(content), mutationTestNow); err != nil {
		t.Fatalf("pin legacy OP104 body: %v", err)
	}

	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("migrate legacy OP104/OP107 snapshot: %v", err)
	}
	if got := store.state.MutationJournal[saveID]; got.MigratedProfileSourceName != "legacy-save.yaml" ||
		got.Fingerprint != saveRecord.Fingerprint ||
		got.PayloadSHA256 != saveRecord.PayloadSHA256 ||
		!bytes.Contains(got.Payload, []byte(`"source_name":"  legacy-save.yaml  "`)) {
		t.Fatalf("migrated OP104 identity = %#v", got)
	}
	if got := store.state.MutationJournal[renameID]; got.MigratedProfileSourceName != "legacy_rename.yaml" ||
		got.Fingerprint != renameRecord.Fingerprint ||
		got.PayloadSHA256 != renameRecord.PayloadSHA256 {
		t.Fatalf("migrated OP107 identity = %#v", got)
	}
	migratedGeneration := store.state.MutationJournalGeneration
	if migratedGeneration != 8 {
		t.Fatalf("migrated journal generation = %d, want one advance to 8", migratedGeneration)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload migrated OP104/OP107 snapshot: %v", err)
	}
	if reloaded.state.MutationJournalGeneration != migratedGeneration {
		t.Fatalf("second load advanced journal generation %d -> %d", migratedGeneration, reloaded.state.MutationJournalGeneration)
	}
	service := newServiceWithStore(reloaded)
	saveOutcome, err := service.resumeCoreMutationAt(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: saveID},
		mutationTestNow,
	)
	if err != nil || saveOutcome.State != MutationStateCommitted ||
		saveOutcome.Fingerprint != saveRecord.Fingerprint {
		t.Fatalf("resume migrated OP104 = %#v, err=%v", saveOutcome, err)
	}
	renameOutcome, err := service.resumeCoreMutationAt(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: renameID},
		mutationTestNow,
	)
	if err != nil ||
		renameOutcome.State != MutationStateRejectedTerminal ||
		renameOutcome.ErrorCode != "conflict" ||
		renameOutcome.Fingerprint != renameRecord.Fingerprint {
		t.Fatalf("resume migrated OP107 = %#v, err=%v", renameOutcome, err)
	}

	savedProfileID := mutationResultProfileIDForTest(t, saveOutcome)
	listed, err := service.ListProfiles(context.Background())
	if err != nil || len(listed.Profiles) != 2 {
		t.Fatalf("OP105 after migrated replay = %#v, err=%v", listed, err)
	}
	wantSources := map[string]string{
		savedProfileID:      "legacy-save.yaml",
		"profile-to-rename": "before-rename.yaml",
	}
	for _, summary := range listed.Profiles {
		if summary.SourceName != wantSources[summary.ID] {
			t.Fatalf("OP105 replayed source_name for %q = %q", summary.ID, summary.SourceName)
		}
		detail, detailErr := service.GetProfileDetail(context.Background(), model.GetProfileDetailRequest{
			ProfileID:             summary.ID,
			ExpectedContentSHA256: summary.ContentSHA256,
			MinimumStateVersion:   &listed.StateVersion,
		})
		if detailErr != nil || detail.Profile.SourceName != summary.SourceName {
			t.Fatalf("OP130 replayed detail for %q = %#v, err=%v", summary.ID, detail, detailErr)
		}
	}
	replayed, err := service.resumeCoreMutationAt(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: saveID},
		mutationTestNow,
	)
	if err != nil || !replayed.Replayed || replayed.Fingerprint != saveRecord.Fingerprint {
		t.Fatalf("terminal replay of migrated OP104 = %#v, err=%v", replayed, err)
	}
}

func TestCurrentSchemaRejectsInvalidProfileSourceNameAuthority(t *testing.T) {
	invalidProfileState := emptyState()
	invalidProfileState.Profiles["invalid-profile"] = storedProfileForSourceNameMigrationTest(
		"invalid-profile",
		"  poisoned.yaml  ",
		"proxies: []\n",
	)

	invalidJournalState := emptyState()
	invalidID, invalidRecord := legacyProfileSourceMutationRecordForTest(
		t,
		CoreMutationRenameProfile,
		model.RenameProfileRequest{ProfileID: "invalid-profile", SourceName: "  poisoned-rename.yaml  "},
		930,
	)
	invalidJournalState.MutationJournal[invalidID] = invalidRecord

	for name, state := range map[string]stateFile{
		"profile":                invalidProfileState,
		"journal without marker": invalidJournalState,
	} {
		t.Run(name, func(t *testing.T) {
			snapshot := marshalEnvelopeForTest(t, stateEnvelope{
				SchemaVersion: currentStateSchema,
				Lineage:       statePersistenceTestLineage,
				Generation:    9,
				State:         state,
			})
			if _, _, _, err := decodeStateSnapshot(snapshot); err == nil ||
				!strings.Contains(err.Error(), "source_name authority") {
				t.Fatalf("current schema decode error = %v", err)
			}
		})
	}

	forged := cloneStateFile(invalidJournalState)
	for logicalID, record := range forged.MutationJournal {
		record.MigratedProfileSourceName = "forged.yaml"
		forged.MutationJournal[logicalID] = record
	}
	snapshot := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: currentStateSchema,
		Lineage:       statePersistenceTestLineage,
		Generation:    9,
		State:         forged,
	})
	if _, _, _, err := decodeStateSnapshot(snapshot); err == nil ||
		!strings.Contains(err.Error(), "source_name authority") {
		t.Fatalf("forged current migration marker error = %v", err)
	}
}

func TestCurrentSchemaWriteRejectsInvalidProfileSourceNameAuthority(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	before, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read current snapshot: %v", err)
	}
	store.mu.Lock()
	store.state.Profiles["invalid-write"] = storedProfileForSourceNameMigrationTest(
		"invalid-write",
		"invalid\x00write.yaml",
		"proxies: []\n",
	)
	err = store.writeLocked()
	store.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "source_name authority") {
		t.Fatalf("invalid current write error = %v", err)
	}
	after, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read snapshot after rejected write: %v", err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("rejected current-schema write changed the durable snapshot")
	}
}

func TestCurrentSchemaWriteRejectsInvalidMutationSourceNameAuthority(t *testing.T) {
	dataDir := t.TempDir()
	statePath := filepath.Join(dataDir, stateFileName)
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	before, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read current snapshot: %v", err)
	}
	logicalID, record := legacyProfileSourceMutationRecordForTest(
		t,
		CoreMutationRenameProfile,
		model.RenameProfileRequest{
			ProfileID:  "missing-profile",
			SourceName: "  invalid-write.yaml  ",
		},
		940,
	)
	store.mu.Lock()
	store.state.MutationJournal[logicalID] = record
	err = store.writeLocked()
	store.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "source_name authority") {
		t.Fatalf("invalid current mutation write error = %v", err)
	}
	after, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read snapshot after rejected mutation write: %v", err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("rejected current-schema mutation write changed the durable snapshot")
	}
}

func storedProfileForSourceNameMigrationTest(id, sourceName, content string) storedProfile {
	size, hash := profileContentMetadata(content)
	return storedProfile{
		Profile: &model.Profile{
			ID:               id,
			SourceName:       sourceName,
			SourceType:       "file",
			Engine:           "mihomo",
			ImportedAt:       1_700_000_000,
			ContentSizeBytes: size,
			ContentSHA256:    hash,
		},
		ContentRef: model.ProfileContentDescriptor{
			ContentSizeBytes: size,
			ContentSHA256:    hash,
		},
		Content:   content,
		UpdatedAt: 1_700_000_001,
	}
}

func legacyProfileSourceMutationRecordForTest(
	t *testing.T,
	operation CoreMutationOperation,
	payload any,
	nonce int,
) (string, storedMutationRecord) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal legacy profile mutation payload: %v", err)
	}
	canonical, _, err := canonicalCoreMutationPayloadWithSourcePolicy(operation, raw, true)
	if err != nil {
		t.Fatalf("canonicalize legacy profile mutation payload: %v", err)
	}
	created := mutationTestNow.Add(-time.Minute).UnixMilli()
	expires := mutationTestNow.Add(24 * time.Hour).UnixMilli()
	logicalID := fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce+1)
	payloadHash := sha256Hex(canonical)
	return logicalID, storedMutationRecord{
		Operation:          operation,
		Fingerprint:        "sha256:" + payloadHash,
		PayloadSHA256:      payloadHash,
		Payload:            raw,
		State:              MutationStateReserved,
		CreatedUnixMS:      created,
		ExpiresUnixMS:      expires,
		DedupeUntilUnixMS:  dedupeUntil(created),
		ReservationVersion: model.StateVersion{Lineage: statePersistenceTestLineage, Generation: 8},
	}
}
