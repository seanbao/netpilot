package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestProfileContentMetadataUsesExactRawUTF8Bytes(t *testing.T) {
	fixture, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	raw := "\n" + string(fixture) + "\n# 中文 exact trailing bytes\r\n"
	wantHash := canonicalProfileContentSHA256(raw)

	svc := New()
	imported, err := svc.ImportProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "raw.yaml",
		Content:    raw,
	})
	if err != nil {
		t.Fatalf("import profile: %v", err)
	}
	if imported.ContentSizeBytes != uint64(len([]byte(raw))) ||
		imported.ContentSHA256 != wantHash {
		t.Fatalf(
			"import metadata = %d/%q, want %d/%q",
			imported.ContentSizeBytes,
			imported.ContentSHA256,
			len([]byte(raw)),
			wantHash,
		)
	}

	saved, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "raw.yaml",
		Content:    raw,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	if saved.ContentSizeBytes != uint64(len([]byte(raw))) ||
		saved.ContentSHA256 != wantHash {
		t.Fatalf("save metadata = %#v", saved)
	}

	listed, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles: %v", err)
	}
	if len(listed.Profiles) != 1 {
		t.Fatalf("profile list = %#v", listed)
	}
	summary := listed.Profiles[0]
	if summary.ContentSizeBytes != uint64(len([]byte(raw))) ||
		summary.ContentSHA256 != wantHash {
		t.Fatalf("list metadata = %#v", summary)
	}
}

func TestProfileContentStringDigestMatchesBytesAcrossChunkAndUTF8Boundary(t *testing.T) {
	raw := strings.Repeat("a", 32*1024-1) + "界" + strings.Repeat("b", 32*1024+7)
	got := canonicalProfileContentStringSHA256(raw)
	want := canonicalProfileContentBytesSHA256([]byte(raw))
	if got != want {
		t.Fatalf("chunked string digest = %q, want byte digest %q", got, want)
	}
	if size, digest := profileContentMetadata(raw); size != uint64(len(raw)) || digest != want {
		t.Fatalf("profile metadata = %d/%q, want %d/%q", size, digest, len(raw), want)
	}
}

func TestGetProfileContentReturnsExactSingleSnapshotWithoutMutation(t *testing.T) {
	fixture, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	raw := "\n" + string(fixture) + "\n# preserve eof whitespace\n\n"

	svc := New()
	saved, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "exact.yaml",
		Content:    raw,
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	before, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list before read: %v", err)
	}
	got, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
		ProfileID:             saved.ID,
		ExpectedContentSHA256: saved.ContentSHA256,
	})
	if err != nil {
		t.Fatalf("get profile content: %v", err)
	}
	if got.ProfileID != saved.ID ||
		got.Content != raw ||
		got.ContentSHA256 != saved.ContentSHA256 ||
		got.ContentSizeBytes != uint64(len([]byte(raw))) ||
		got.StateVersion != before.StateVersion {
		t.Fatalf("content snapshot = %#v, want exact raw bytes and version %#v", got, before.StateVersion)
	}
	after, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list after read: %v", err)
	}
	if after.StateVersion != before.StateVersion {
		t.Fatalf("OP124 advanced state version: before=%#v after=%#v", before.StateVersion, after.StateVersion)
	}
}

func TestGetProfileContentRejectsInvalidUnknownStaleAndOversizedReads(t *testing.T) {
	fixture, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	saved, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "fenced.yaml",
		Content:    string(fixture),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}

	if _, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
		ProfileID:             saved.ID,
		ExpectedContentSHA256: "sha256:" + strings.Repeat("0", 64),
	}); !errors.Is(err, ErrProfileContentHashMismatch) {
		t.Fatalf("stale content fence error = %v, want ErrProfileContentHashMismatch", err)
	}
	if _, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
		ProfileID:             "profile_ffffffffffffffffffffffffffffffff",
		ExpectedContentSHA256: saved.ContentSHA256,
	}); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("unknown profile error = %v, want ErrProfileNotFound", err)
	}
	for _, req := range []model.GetProfileContentRequest{
		{ExpectedContentSHA256: saved.ContentSHA256},
		{ProfileID: " " + saved.ID, ExpectedContentSHA256: saved.ContentSHA256},
		{ProfileID: saved.ID},
		{ProfileID: saved.ID, ExpectedContentSHA256: strings.TrimPrefix(saved.ContentSHA256, "sha256:")},
		{ProfileID: saved.ID, ExpectedContentSHA256: "sha256:" + strings.Repeat("A", 64)},
	} {
		if _, err := svc.GetProfileContent(context.Background(), req); err == nil {
			t.Fatalf("invalid request %#v unexpectedly succeeded", req)
		}
	}

	oversizedID := "profile_eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	oversized := strings.Repeat("x", maxProfileContentReadBytes+1)
	exactID := "profile_dddddddddddddddddddddddddddddddd"
	exact := strings.Repeat("y", maxProfileContentReadBytes)
	store := svc.stateStore()
	store.mu.Lock()
	exactDescriptor := profileContentDescriptor(exact)
	exactProfile := &model.Profile{
		ID:         exactID,
		SourceName: "referenced-exact-limit.yaml",
		Engine:     "mihomo",
	}
	applyProfileContentMetadata(exactProfile, exact)
	store.state.Profiles[exactID] = storedProfile{
		Profile:    exactProfile,
		ContentRef: exactDescriptor,
		Content:    exact,
	}
	oversizedDescriptor := profileContentDescriptor(oversized)
	oversizedProfile := &model.Profile{
		ID:         oversizedID,
		SourceName: "referenced-oversized.yaml",
		Engine:     "mihomo",
	}
	applyProfileContentMetadata(oversizedProfile, oversized)
	store.state.Profiles[oversizedID] = storedProfile{
		Profile:    oversizedProfile,
		ContentRef: oversizedDescriptor,
		Content:    oversized,
	}
	store.mu.Unlock()
	if content, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
		ProfileID:             exactID,
		ExpectedContentSHA256: canonicalProfileContentSHA256(exact),
	}); err != nil || content.ContentSizeBytes != maxProfileContentReadBytes {
		t.Fatalf("exact-limit legacy content = %#v error=%v", content, err)
	}
	if _, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
		ProfileID:             oversizedID,
		ExpectedContentSHA256: "sha256:" + strings.Repeat("0", 64),
	}); !errors.Is(err, ErrProfileContentHashMismatch) {
		t.Fatalf("oversized stale content error = %v, want ErrProfileContentHashMismatch", err)
	}
	if _, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
		ProfileID:             oversizedID,
		ExpectedContentSHA256: canonicalProfileContentSHA256(oversized),
	}); !errors.Is(err, ErrProfileContentTooLarge) {
		t.Fatalf("oversized legacy content error = %v, want ErrProfileContentTooLarge", err)
	}
}

func TestListProfilesProjectsAuthoritativeContentReferenceWithoutWriting(t *testing.T) {
	const profileID = "profile_1111111111111111"
	raw := "  raw legacy bytes\r\n"
	svc := New()
	store := svc.stateStore()
	store.mu.Lock()
	beforeVersion := store.versionLocked()
	store.state.Profiles[profileID] = storedProfile{
		Profile: &model.Profile{
			ID:         profileID,
			SourceName: "legacy.yaml",
			Engine:     "mihomo",
		},
		ContentRef: profileContentDescriptor(raw),
		Content:    raw,
		UpdatedAt:  7,
	}
	store.state.LastProfileID = profileID
	store.mu.Unlock()

	listed, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list referenced profile: %v", err)
	}
	if len(listed.Profiles) != 1 {
		t.Fatalf("referenced profile list = %#v", listed)
	}
	projected := listed.Profiles[0]
	if projected.ContentSizeBytes != uint64(len([]byte(raw))) ||
		projected.ContentSHA256 != canonicalProfileContentSHA256(raw) {
		t.Fatalf("rebuilt metadata = %#v", projected)
	}
	if listed.StateVersion != beforeVersion {
		t.Fatalf("metadata rebuild advanced state version: before=%#v after=%#v", beforeVersion, listed.StateVersion)
	}
	store.mu.Lock()
	persisted := store.state.Profiles[profileID].Profile
	afterVersion := store.versionLocked()
	store.mu.Unlock()
	if persisted.ContentSizeBytes != 0 || persisted.ContentSHA256 != "" {
		t.Fatalf("read projection mutated persisted metadata: %#v", persisted)
	}
	if afterVersion != beforeVersion {
		t.Fatalf("read projection changed store version: before=%#v after=%#v", beforeVersion, afterVersion)
	}
}

func canonicalProfileContentSHA256(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "sha256:" + hex.EncodeToString(sum[:])
}
