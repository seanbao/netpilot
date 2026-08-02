package appservice

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

func TestListBuiltInPoliciesResolvesOneImmutableExactProfileSnapshot(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	service := New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "catalog.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	before, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list before catalog: %v", err)
	}

	listed, err := service.ListBuiltInPolicies(context.Background(), model.ListBuiltInPoliciesRequest{
		ProfileID:                    profile.ID,
		ExpectedProfileContentSHA256: profile.ContentSHA256,
		MinimumStateVersion:          &before.StateVersion,
	})
	if err != nil {
		t.Fatalf("list built-in policies: %v", err)
	}
	if listed.ProfileID != profile.ID || listed.ProfileContentSHA256 != profile.ContentSHA256 ||
		listed.StateVersion != before.StateVersion || listed.CatalogSHA256 != policycatalog.CatalogSHA256() ||
		len(listed.Policies) != 6 {
		t.Fatalf("catalog = %#v", listed)
	}
	for index, resolution := range listed.Policies {
		if resolution.Ref.ID == "" || resolution.Ref.Version != policycatalog.CurrentBuiltInPolicyModelVersion ||
			resolution.DisplayOrder != uint32(index+1) || resolution.Compatibility == "" {
			t.Fatalf("catalog resolution %d = %#v", index, resolution)
		}
	}
	after, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list after catalog: %v", err)
	}
	if after.StateVersion != before.StateVersion {
		t.Fatalf("pure catalog read advanced version from %#v to %#v", before.StateVersion, after.StateVersion)
	}

	original := model.CloneRoutingPolicyBundle(*listed.Policies[0].Resolved)
	listed.Policies[0].Resolved.RuntimePolicy.CandidatePaths[0].Type = "caller-mutated"
	repeated, err := service.ListBuiltInPolicies(context.Background(), model.ListBuiltInPoliciesRequest{
		ProfileID:                    profile.ID,
		ExpectedProfileContentSHA256: profile.ContentSHA256,
	})
	if err != nil {
		t.Fatalf("repeat list built-in policies: %v", err)
	}
	if !reflect.DeepEqual(*repeated.Policies[0].Resolved, original) {
		t.Fatalf("caller mutation escaped into catalog: %#v", repeated.Policies[0])
	}
}

func TestListBuiltInPoliciesRejectsInvalidAndStaleSnapshotFences(t *testing.T) {
	service := New()
	validHash := "sha256:" + strings.Repeat("1", 64)
	validVersion := model.StateVersion{Lineage: "s1:" + strings.Repeat("1", 32), Generation: 1}
	for name, request := range map[string]model.ListBuiltInPoliciesRequest{
		"blank profile":   {ExpectedProfileContentSHA256: validHash},
		"trimmed profile": {ProfileID: " profile", ExpectedProfileContentSHA256: validHash},
		"long profile":    {ProfileID: strings.Repeat("p", 257), ExpectedProfileContentSHA256: validHash},
		"invalid hash":    {ProfileID: "profile", ExpectedProfileContentSHA256: "invalid"},
		"invalid minimum": {ProfileID: "profile", ExpectedProfileContentSHA256: validHash, MinimumStateVersion: &model.StateVersion{Lineage: "bad", Generation: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := service.ListBuiltInPolicies(context.Background(), request); err == nil {
				t.Fatal("invalid request succeeded")
			}
		})
	}
	if _, err := service.ListBuiltInPolicies(context.Background(), model.ListBuiltInPoliciesRequest{
		ProfileID: "missing", ExpectedProfileContentSHA256: validHash,
	}); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("missing profile error = %v", err)
	}

	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "catalog.yaml", Content: string(content)})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	if _, err := service.ListBuiltInPolicies(context.Background(), model.ListBuiltInPoliciesRequest{
		ProfileID: profile.ID, ExpectedProfileContentSHA256: validHash,
	}); !errors.Is(err, ErrProfileContentHashMismatch) {
		t.Fatalf("stale content error = %v", err)
	}
	if _, err := service.ListBuiltInPolicies(context.Background(), model.ListBuiltInPoliciesRequest{
		ProfileID: profile.ID, ExpectedProfileContentSHA256: profile.ContentSHA256, MinimumStateVersion: &validVersion,
	}); !errors.Is(err, ErrBuiltInPolicyMinimumStateVersion) {
		t.Fatalf("stale version error = %v", err)
	}
}
