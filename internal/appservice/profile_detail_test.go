package appservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestGetProfileDetailCapturesOneActualContentSnapshotWithoutAdvancingVersion(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	service := New()
	saved, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "detail.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	before, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list before detail: %v", err)
	}
	store := service.stateStore()
	store.mu.Lock()
	stored := store.state.Profiles[saved.ID]
	stored.UpdatedAt = 1_735_689_550
	store.state.Profiles[saved.ID] = stored
	store.mu.Unlock()

	detail, err := service.GetProfileDetail(
		context.Background(),
		model.GetProfileDetailRequest{
			ProfileID:             saved.ID,
			ExpectedContentSHA256: saved.ContentSHA256,
			MinimumStateVersion:   &before.StateVersion,
		},
	)
	if err != nil {
		t.Fatalf("get profile detail: %v", err)
	}
	size, hash := profileContentMetadata(string(content))
	if detail == nil || detail.Profile == nil ||
		detail.Profile.ID != saved.ID ||
		detail.Profile.ContentSizeBytes != size ||
		detail.Profile.ContentSHA256 != hash ||
		detail.UpdatedAt != 1_735_689_550 ||
		detail.StateVersion != before.StateVersion {
		t.Fatalf("profile detail = %#v, want exact stored snapshot", detail)
	}
	after, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list after detail: %v", err)
	}
	if after.StateVersion != before.StateVersion {
		t.Fatalf("pure detail read advanced version from %#v to %#v", before.StateVersion, after.StateVersion)
	}

	detail.Profile.SourceName = "caller-mutated.yaml"
	repeated, err := service.GetProfileDetail(
		context.Background(),
		model.GetProfileDetailRequest{
			ProfileID:             saved.ID,
			ExpectedContentSHA256: saved.ContentSHA256,
		},
	)
	if err != nil {
		t.Fatalf("repeat profile detail: %v", err)
	}
	if repeated.Profile.SourceName != "detail.yaml" {
		t.Fatalf("caller mutation escaped into store: %#v", repeated.Profile)
	}
}

func TestGetProfileDetailRejectsInvalidFencesAndMissingProfiles(t *testing.T) {
	service := New()
	validHash := "sha256:" + strings.Repeat("1", 64)
	validMinimum := model.StateVersion{
		Lineage:    "s1:" + strings.Repeat("1", 32),
		Generation: 1,
	}
	for name, request := range map[string]model.GetProfileDetailRequest{
		"blank profile": {
			ExpectedContentSHA256: validHash,
		},
		"trimmed profile": {
			ProfileID:             " profile-detail",
			ExpectedContentSHA256: validHash,
		},
		"long profile": {
			ProfileID:             strings.Repeat("p", 257),
			ExpectedContentSHA256: validHash,
		},
		"invalid hash": {
			ProfileID:             "profile-detail",
			ExpectedContentSHA256: "SHA256:invalid",
		},
		"invalid minimum": {
			ProfileID:             "profile-detail",
			ExpectedContentSHA256: validHash,
			MinimumStateVersion: &model.StateVersion{
				Lineage:    "invalid",
				Generation: 1,
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := service.GetProfileDetail(context.Background(), request); err == nil {
				t.Fatal("invalid profile detail request unexpectedly succeeded")
			}
		})
	}

	if _, err := service.GetProfileDetail(
		context.Background(),
		model.GetProfileDetailRequest{
			ProfileID:             "missing-profile",
			ExpectedContentSHA256: validHash,
			MinimumStateVersion:   &validMinimum,
		},
	); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("missing profile detail error = %v, want ErrProfileNotFound", err)
	}
}

func TestGetProfileDetailRejectsStaleVersionAndInconsistentStoredDescriptor(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	service := New()
	saved, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "detail-fences.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	listed, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profile: %v", err)
	}

	if _, err := service.GetProfileDetail(
		context.Background(),
		model.GetProfileDetailRequest{
			ProfileID:             saved.ID,
			ExpectedContentSHA256: "sha256:" + strings.Repeat("f", 64),
		},
	); !errors.Is(err, ErrProfileContentHashMismatch) {
		t.Fatalf("stale profile detail error = %v, want hash mismatch", err)
	}

	otherLineage := listed.StateVersion
	otherLineage.Lineage = "s1:" + strings.Repeat("f", 32)
	tooNew := listed.StateVersion
	tooNew.Generation++
	for name, minimum := range map[string]model.StateVersion{
		"cross lineage": otherLineage,
		"too new":       tooNew,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := service.GetProfileDetail(
				context.Background(),
				model.GetProfileDetailRequest{
					ProfileID:             saved.ID,
					ExpectedContentSHA256: saved.ContentSHA256,
					MinimumStateVersion:   &minimum,
				},
			); !errors.Is(err, ErrProfileDetailMinimumStateVersion) {
				t.Fatalf("minimum StateVersion error = %v, want detail fence", err)
			}
		})
	}

	store := service.stateStore()
	store.mu.Lock()
	stored := store.state.Profiles[saved.ID]
	stored.Profile = cloneProfile(stored.Profile)
	stored.Profile.ContentSizeBytes++
	store.state.Profiles[saved.ID] = stored
	store.mu.Unlock()
	if _, err := service.GetProfileDetail(
		context.Background(),
		model.GetProfileDetailRequest{
			ProfileID:             saved.ID,
			ExpectedContentSHA256: saved.ContentSHA256,
		},
	); !errors.Is(err, ErrProfileDetailInconsistent) {
		t.Fatalf("inconsistent descriptor error = %v, want internal detail inconsistency", err)
	}
}

func TestGetProfileDetailHonorsCancellationAndDeadline(t *testing.T) {
	service := New()
	request := model.GetProfileDetailRequest{
		ProfileID:             "profile-detail",
		ExpectedContentSHA256: "sha256:" + strings.Repeat("1", 64),
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.GetProfileDetail(cancelled, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled detail error = %v, want context.Canceled", err)
	}
	deadline, cancelDeadline := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer cancelDeadline()
	if _, err := service.GetProfileDetail(deadline, request); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired detail error = %v, want context.DeadlineExceeded", err)
	}
}

func TestGetProfileDetailAcceptsVersionSevenProfileAfterDescriptorMigration(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dataDir, stateFileName),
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
	if err != nil || len(listed.Profiles) != 1 {
		t.Fatalf("list migrated profile = %#v, err=%v", listed, err)
	}
	summary := listed.Profiles[0]
	detail, err := service.GetProfileDetail(
		context.Background(),
		model.GetProfileDetailRequest{
			ProfileID:             summary.ID,
			ExpectedContentSHA256: summary.ContentSHA256,
			MinimumStateVersion:   &listed.StateVersion,
		},
	)
	if err != nil {
		t.Fatalf("read migrated profile detail: %v", err)
	}
	if detail.Profile.ContentSHA256 != summary.ContentSHA256 ||
		detail.Profile.ContentSizeBytes != summary.ContentSizeBytes ||
		detail.StateVersion != listed.StateVersion {
		t.Fatalf("migrated profile detail = %#v, listed=%#v", detail, summary)
	}
}
