package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestSaveProfileCreateUsesInjectedOpaqueIdentityAndPreservesRawContent(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	ids := []string{
		"profile_000102030405060708090a0b0c0d0e0f",
		"profile_101112131415161718191a1b1c1d1e1f",
	}
	generated := 0
	svc := newServiceWithStoreAndProfileIDGenerator(newMemoryStore(), func() (string, error) {
		if generated >= len(ids) {
			return "", errors.New("unexpected profile ID request")
		}
		id := ids[generated]
		generated++
		return id, nil
	})
	raw := "\n" + string(content) + "\n"

	first, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "  first.yaml  ",
		Content:    raw,
	})
	if err != nil {
		t.Fatalf("save first profile: %v", err)
	}
	second, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "second.yaml",
		Content:    raw,
	})
	if err != nil {
		t.Fatalf("save second profile: %v", err)
	}
	if first.ID != ids[0] || second.ID != ids[1] || first.ID == second.ID {
		t.Fatalf("created profile IDs = %q, %q; want injected opaque IDs", first.ID, second.ID)
	}
	if first.SourceName != "first.yaml" {
		t.Fatalf("first source name = %q, want normalized name", first.SourceName)
	}
	digest := sha256.Sum256([]byte(raw))
	wantHash := hex.EncodeToString(digest[:8])
	if first.ConfigHash != wantHash || second.ConfigHash != wantHash {
		t.Fatalf("raw-content hashes = %q, %q; want %q", first.ConfigHash, second.ConfigHash, wantHash)
	}

	list, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles: %v", err)
	}
	if len(list.Profiles) != 2 || list.ActiveProfileID != second.ID {
		t.Fatalf("created profile list = %#v", list)
	}
	for _, summary := range list.Profiles {
		snapshot, readErr := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
			ProfileID:             summary.ID,
			ExpectedContentSHA256: summary.ContentSHA256,
		})
		if readErr != nil {
			t.Fatalf("read stored content for %q: %v", summary.ID, readErr)
		}
		if snapshot.Content != raw {
			t.Fatalf("stored content for %q was normalized: %q", summary.ID, snapshot.Content)
		}
	}
	if generated != 2 {
		t.Fatalf("profile ID generator calls = %d, want 2", generated)
	}
}

func TestSaveProfileUpdatePreservesIdentityCountAndActiveProfile(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	ids := []string{
		"profile_202122232425262728292a2b2c2d2e2f",
		"profile_303132333435363738393a3b3c3d3e3f",
	}
	generated := 0
	svc := newServiceWithStoreAndProfileIDGenerator(newMemoryStore(), func() (string, error) {
		id := ids[generated]
		generated++
		return id, nil
	})
	first, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "first.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save first profile: %v", err)
	}
	second, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "second.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save second profile: %v", err)
	}
	updatedContent := string(content) + "\n# identity-preserving update\n"
	updated, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:                    &first.ID,
		SourceName:                   "first-updated.yaml",
		Content:                      updatedContent,
		ExpectedProfileContentSHA256: &first.ContentSHA256,
	})
	if err != nil {
		t.Fatalf("update first profile: %v", err)
	}
	if updated.ID != first.ID {
		t.Fatalf("updated profile ID = %q, want %q", updated.ID, first.ID)
	}
	sameContent, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:                    &first.ID,
		SourceName:                   "first-updated.yaml",
		Content:                      updatedContent,
		ExpectedProfileContentSHA256: &updated.ContentSHA256,
	})
	if err != nil {
		t.Fatalf("same-content update: %v", err)
	}
	if sameContent.ID != first.ID {
		t.Fatalf("same-content update ID = %q, want %q", sameContent.ID, first.ID)
	}

	list, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list updated profiles: %v", err)
	}
	if len(list.Profiles) != 2 || list.ActiveProfileID != second.ID {
		t.Fatalf("updated profile list count/active = %d/%q, want 2/%q", len(list.Profiles), list.ActiveProfileID, second.ID)
	}
	if generated != 2 {
		t.Fatalf("update consumed a new profile ID: generator calls = %d, want 2", generated)
	}
}

func TestSaveProfileUpdateUsesAuthoritativeContentReferenceFence(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	legacy, err := svc.ImportProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "legacy.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("import legacy profile: %v", err)
	}
	if !strings.HasPrefix(legacy.ID, "profile_") || len(legacy.ID) != len("profile_")+16 {
		t.Fatalf("legacy profile ID = %q, want profile_<16hex>", legacy.ID)
	}
	store := svc.stateStore()
	store.mu.Lock()
	legacyStoredProfile := cloneProfile(legacy)
	legacyStoredProfile.ContentSizeBytes = 0
	legacyStoredProfile.ContentSHA256 = ""
	store.state.Profiles[legacy.ID] = storedProfile{
		Profile:    legacyStoredProfile,
		ContentRef: profileContentDescriptor(string(content)),
		Content:    string(content),
		UpdatedAt:  1,
	}
	store.state.LastProfileID = legacy.ID
	store.mu.Unlock()

	updated, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:                    &legacy.ID,
		SourceName:                   "legacy-updated.yaml",
		Content:                      string(content) + "\n# legacy stable identity\n",
		ExpectedProfileContentSHA256: &legacy.ContentSHA256,
	})
	if err != nil {
		t.Fatalf("update legacy profile: %v", err)
	}
	if updated.ID != legacy.ID {
		t.Fatalf("updated legacy ID = %q, want %q", updated.ID, legacy.ID)
	}
	unknown := "profile_ffffffffffffffffffffffffffffffff"
	if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:  &unknown,
		SourceName: "unknown.yaml",
		Content:    string(content),
	}); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("unknown profile update error = %v, want ErrProfileNotFound", err)
	}
}

func TestSaveProfileChangedConfigClearsDerivedStateAndPreservesUserConfiguration(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "derived-state.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store := svc.stateStore()
	overlay := model.RuleOverlay{
		ID:        "rule-keep",
		ProfileID: profile.ID,
		Name:      "keep user rule",
		Enabled:   true,
	}
	store.mu.Lock()
	policy := store.state.RuntimePolicy[profile.ID]
	store.state.RuleOverlays[profile.ID] = []model.RuleOverlay{overlay}
	store.state.DecisionCache[profile.ID] = []model.DecisionCache{{ID: "cache-stale"}}
	store.state.Observations[profile.ID] = []model.RuntimeObservation{{ID: "observation-stale"}}
	store.state.MetricSamples[profile.ID] = []model.MetricSample{{ID: "metric-stale"}}
	store.state.RuntimeChanges[profile.ID] = []model.RuntimeChange{{ID: "change-stale"}}
	store.liveRuntimeObservationsLocked(profile.ID)["connection-stale"] = processRuntimeObservation{
		observation: model.RuntimeObservation{ID: "connection-stale"},
		seenAt:      1,
	}
	store.mu.Unlock()

	updatedContent := string(content) + "\n# changed config hash\n"
	if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:                    &profile.ID,
		SourceName:                   "derived-state-updated.yaml",
		Content:                      updatedContent,
		ExpectedProfileContentSHA256: &profile.ContentSHA256,
	}); err != nil {
		t.Fatalf("update profile: %v", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.state.DecisionCache[profile.ID]) != 0 ||
		len(store.state.Observations[profile.ID]) != 0 ||
		len(store.state.MetricSamples[profile.ID]) != 0 ||
		len(store.state.RuntimeChanges[profile.ID]) != 0 {
		t.Fatalf(
			"changed config retained derived state: cache=%d observations=%d metrics=%d changes=%d",
			len(store.state.DecisionCache[profile.ID]),
			len(store.state.Observations[profile.ID]),
			len(store.state.MetricSamples[profile.ID]),
			len(store.state.RuntimeChanges[profile.ID]),
		)
	}
	if !reflect.DeepEqual(store.state.RuntimePolicy[profile.ID], policy) ||
		!reflect.DeepEqual(store.state.RuleOverlays[profile.ID], []model.RuleOverlay{overlay}) {
		t.Fatal("changed config discarded explicit RuntimePolicy or RuleOverlays")
	}
	if _, exists := store.liveObservations[profile.ID]; exists {
		t.Fatal("successful explicit update retained process-local live observations")
	}
}

func TestSaveProfileSameConfigPreservesDurableDerivedStateAndClearsLiveObservations(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "same-config.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store := svc.stateStore()
	store.mu.Lock()
	store.state.DecisionCache[profile.ID] = []model.DecisionCache{{ID: "cache-current"}}
	store.state.Observations[profile.ID] = []model.RuntimeObservation{{ID: "observation-current"}}
	store.state.MetricSamples[profile.ID] = []model.MetricSample{{ID: "metric-current"}}
	store.state.RuntimeChanges[profile.ID] = []model.RuntimeChange{{ID: "change-current"}}
	store.liveRuntimeObservationsLocked(profile.ID)["connection-current"] = processRuntimeObservation{
		observation: model.RuntimeObservation{ID: "connection-current"},
		seenAt:      1,
	}
	store.mu.Unlock()

	if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID:                    &profile.ID,
		SourceName:                   "same-config-renamed.yaml",
		Content:                      string(content),
		ExpectedProfileContentSHA256: &profile.ContentSHA256,
	}); err != nil {
		t.Fatalf("same-config update: %v", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.state.DecisionCache[profile.ID]) != 1 ||
		len(store.state.Observations[profile.ID]) != 1 ||
		len(store.state.MetricSamples[profile.ID]) != 1 ||
		len(store.state.RuntimeChanges[profile.ID]) != 1 {
		t.Fatal("same-config update discarded durable derived state")
	}
	if _, exists := store.liveObservations[profile.ID]; exists {
		t.Fatal("same-config update retained process-local live observations")
	}
}

func TestImportProfileFile(t *testing.T) {
	profile, err := New().ImportProfileFile(context.Background(), "../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("import profile: %v", err)
	}
	if profile.Engine != "mihomo" {
		t.Fatalf("engine = %q, want mihomo", profile.Engine)
	}
	if len(profile.Nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(profile.Nodes))
	}
	if len(profile.ProxyGroups) != 2 {
		t.Fatalf("proxy groups = %d, want 2", len(profile.ProxyGroups))
	}
	if strings.Contains(profile.Nodes[0].DisplayName, "fake-password") {
		t.Fatalf("profile leaked password in display name")
	}
}

func TestImportAndSaveProfileNormalizeSourceNameAtCoreBoundary(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	imported, err := svc.ImportProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "  normalized.yaml  ",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("import profile: %v", err)
	}
	if imported.SourceName != "normalized.yaml" {
		t.Fatalf("imported source name = %q, want normalized.yaml", imported.SourceName)
	}
	saved, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "  normalized.yaml  ",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	if saved.SourceName != "normalized.yaml" {
		t.Fatalf("saved source name = %q, want normalized.yaml", saved.SourceName)
	}
	inline, err := svc.ImportProfile(context.Background(), model.ImportProfileRequest{
		SourceName: " \t ",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("import inline profile: %v", err)
	}
	if inline.SourceName != "inline" {
		t.Fatalf("inline source name = %q, want inline", inline.SourceName)
	}
}

func TestProfileSourceNameWritesCannotPoisonProfileCatalog(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	poisonedSourceName := "poisoned\nprofile.yaml"

	t.Run("import and save reject before persistence", func(t *testing.T) {
		svc := New()
		if _, err := svc.ImportProfile(context.Background(), model.ImportProfileRequest{
			SourceName: poisonedSourceName,
			Content:    string(content),
		}); err == nil {
			t.Fatal("ImportProfile accepted a source name containing a control character")
		}
		if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
			SourceName: poisonedSourceName,
			Content:    string(content),
		}); err == nil {
			t.Fatal("SaveProfile accepted a source name containing a control character")
		}
		page, err := svc.ListProfileCatalogPage(
			context.Background(),
			model.ProfileCatalogPageRequest{PageSize: 1},
			time.Unix(1_735_689_600, 0).UTC(),
		)
		if err != nil {
			t.Fatalf("OP105 after rejected save: %v", err)
		}
		if len(page.Profiles) != 0 {
			t.Fatalf("rejected save persisted profiles: %#v", page.Profiles)
		}
	})

	t.Run("rename rejects and preserves readable committed profile", func(t *testing.T) {
		svc := New()
		saved, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
			SourceName: "safe.yaml",
			Content:    string(content),
		})
		if err != nil {
			t.Fatalf("save safe profile: %v", err)
		}
		if _, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
			ProfileID:  saved.ID,
			SourceName: poisonedSourceName,
		}); err == nil {
			t.Fatal("RenameProfile accepted a source name containing a control character")
		}
		page, err := svc.ListProfileCatalogPage(
			context.Background(),
			model.ProfileCatalogPageRequest{PageSize: 1},
			time.Unix(1_735_689_600, 0).UTC(),
		)
		if err != nil {
			t.Fatalf("OP105 after rejected rename: %v", err)
		}
		if len(page.Profiles) != 1 ||
			page.Profiles[0].ID != saved.ID ||
			page.Profiles[0].SourceName != "safe.yaml" {
			t.Fatalf("catalogue after rejected rename = %#v", page)
		}
	})
}

func TestProfileListReportsCommittedGeneration(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	stores := []struct {
		name string
		new  func(*testing.T) *stateStore
	}{
		{name: "memory", new: func(*testing.T) *stateStore { return newMemoryStore() }},
		{name: "file", new: func(t *testing.T) *stateStore {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatalf("create file store: %v", err)
			}
			return store
		}},
	}
	for _, tc := range stores {
		t.Run(tc.name, func(t *testing.T) {
			svc := newServiceWithStore(tc.new(t))
			initial, err := svc.ListProfiles(context.Background())
			if err != nil {
				t.Fatalf("list initial profiles: %v", err)
			}
			if err := initial.StateVersion.Validate(); err != nil || initial.StateVersion.Generation != 1 {
				t.Fatalf("initial state version = %#v error %v, want valid generation 1", initial.StateVersion, err)
			}
			lineage := initial.StateVersion.Lineage
			profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
				SourceName: "generation.yaml",
				Content:    string(content),
			})
			if err != nil {
				t.Fatalf("save profile: %v", err)
			}
			afterSave, err := svc.ListProfiles(context.Background())
			if err != nil {
				t.Fatalf("list after save: %v", err)
			}
			if afterSave.StateVersion.Lineage != lineage || afterSave.StateVersion.Generation != 2 {
				t.Fatalf("state version after save = %#v, want lineage %q generation 2", afterSave.StateVersion, lineage)
			}
			deleted, err := svc.deleteProfileDirectForTest(
				context.Background(),
				model.ProfileIDRequest{ProfileID: profile.ID},
			)
			if err != nil {
				t.Fatalf("delete profile: %v", err)
			}
			if deleted.StateVersion.Lineage != lineage || deleted.StateVersion.Generation != 3 {
				t.Fatalf("delete response state version = %#v, want lineage %q generation 3", deleted.StateVersion, lineage)
			}
		})
	}
}

func TestSaveProfileEnforcesTypedListCapacityOnlyForNewProfiles(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	req := model.ImportProfileRequest{SourceName: "capacity.yaml", Content: string(content)}
	profile, err := svc.ImportProfile(context.Background(), req)
	if err != nil {
		t.Fatalf("import profile: %v", err)
	}
	store := svc.stateStore()
	store.mu.Lock()
	seedContent := string(content)
	seedDescriptor := profileContentDescriptor(seedContent)
	for index := 0; index < maxProfiles; index++ {
		id := fmt.Sprintf("seed-%03d", index)
		seedProfile := &model.Profile{ID: id, SourceName: id + ".yaml", Engine: "mihomo"}
		applyProfileContentMetadata(seedProfile, seedContent)
		store.state.Profiles[id] = storedProfile{
			Profile:    seedProfile,
			ContentRef: seedDescriptor,
			Content:    seedContent,
			UpdatedAt:  int64(index),
		}
	}
	store.mu.Unlock()

	if _, err := svc.SaveProfile(context.Background(), req); err == nil ||
		!strings.Contains(err.Error(), "profile limit 256 reached") {
		t.Fatalf("save 257th profile error = %v, want profile limit", err)
	}
	list, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles at capacity: %v", err)
	}
	if len(list.Profiles) != maxProfiles {
		t.Fatalf("profile count after rejected save = %d, want %d", len(list.Profiles), maxProfiles)
	}

	store.mu.Lock()
	delete(store.state.Profiles, "seed-000")
	store.state.Profiles[profile.ID] = storedProfile{
		Profile:    profile,
		ContentRef: profileContentDescriptor(string(content)),
		Content:    string(content),
		UpdatedAt:  1,
	}
	store.mu.Unlock()
	updateReq := req
	updateReq.ProfileID = &profile.ID
	updateReq.ExpectedProfileContentSHA256 = &profile.ContentSHA256
	if _, err := svc.SaveProfile(context.Background(), updateReq); err != nil {
		t.Fatalf("update existing profile at capacity: %v", err)
	}
	list, err = svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles after update: %v", err)
	}
	if len(list.Profiles) != maxProfiles {
		t.Fatalf("profile count after update = %d, want %d", len(list.Profiles), maxProfiles)
	}
}

func TestProfileResultsAreDeepCopiesSafeForConcurrentCallers(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	svc := New()
	saved, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "isolated.yaml",
		Content:    string(content),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	originalID := saved.ID
	saved.ID = "caller-mutated-save"
	if len(saved.Nodes) > 0 {
		saved.Nodes[0].DisplayName = "caller-mutated-node"
	}

	const iterations = 50
	errors := make(chan error, iterations*2)
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		for index := 0; index < iterations; index++ {
			list, listErr := svc.ListProfiles(context.Background())
			if listErr != nil {
				errors <- listErr
				continue
			}
			if len(list.Profiles) != 1 {
				errors <- fmt.Errorf("unexpected profile list: %#v", list)
				continue
			}
			list.Profiles[0].ID = "caller-mutated-list"
			list.Profiles[0].SourceName = "caller-mutated-list-name"
		}
	}()
	go func() {
		defer workers.Done()
		for index := 0; index < iterations; index++ {
			record, renameErr := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
				ProfileID:  originalID,
				SourceName: fmt.Sprintf("renamed-%02d.yaml", index),
			})
			if renameErr != nil {
				errors <- renameErr
				continue
			}
			record.Profile.SourceName = "caller-mutated-rename"
		}
	}()
	workers.Wait()
	close(errors)
	for workerErr := range errors {
		t.Errorf("concurrent profile operation: %v", workerErr)
	}

	list, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list final profiles: %v", err)
	}
	if len(list.Profiles) != 1 {
		t.Fatalf("final profile list = %#v", list)
	}
	summary := list.Profiles[0]
	if summary.ID != originalID {
		t.Fatalf("stored profile ID was mutated through a result: %q", summary.ID)
	}
	if summary.SourceName == "caller-mutated-rename" ||
		summary.SourceName == "caller-mutated-list-name" {
		t.Fatalf("stored source name was mutated through rename result")
	}
	detail, err := svc.GetProfileDetail(
		context.Background(),
		model.GetProfileDetailRequest{
			ProfileID:             summary.ID,
			ExpectedContentSHA256: summary.ContentSHA256,
			MinimumStateVersion:   &list.StateVersion,
		},
	)
	if err != nil {
		t.Fatalf("read final profile detail: %v", err)
	}
	if len(detail.Profile.Nodes) > 0 &&
		strings.Contains(detail.Profile.Nodes[0].DisplayName, "caller-mutated") {
		t.Fatalf("stored node was mutated through a result: %#v", detail.Profile.Nodes[0])
	}
}

func TestProfileManagementListsActivatesAndDeletesProfiles(t *testing.T) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	firstContent := string(content)
	secondContent := strings.ReplaceAll(firstContent, "demo-ss-1", "second-ss-node")
	svc := New()
	first, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "first.yaml",
		Content:    firstContent,
	})
	if err != nil {
		t.Fatalf("save first profile: %v", err)
	}
	second, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "second.yaml",
		Content:    secondContent,
	})
	if err != nil {
		t.Fatalf("save second profile: %v", err)
	}
	if first.ID == second.ID {
		t.Fatalf("profile IDs should differ")
	}

	list, err := svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles: %v", err)
	}
	if list.ActiveProfileID != second.ID {
		t.Fatalf("active profile = %q, want %q", list.ActiveProfileID, second.ID)
	}
	if len(list.Profiles) != 2 {
		t.Fatalf("profile count = %d, want 2", len(list.Profiles))
	}
	if !list.Profiles[0].Active || list.Profiles[0].ID != second.ID {
		t.Fatalf("latest profile should be active first entry: %#v", list.Profiles)
	}

	record, err := svc.ActivateProfile(context.Background(), model.ProfileIDRequest{ProfileID: first.ID})
	if err != nil {
		t.Fatalf("activate first profile: %v", err)
	}
	if !record.Active || record.Profile.ID != first.ID ||
		record.Profile.ContentSHA256 != canonicalProfileContentSHA256(firstContent) {
		t.Fatalf("activated record mismatch: %#v", record)
	}
	activatedContent, err := svc.GetProfileContent(context.Background(), model.GetProfileContentRequest{
		ProfileID:             first.ID,
		ExpectedContentSHA256: record.Profile.ContentSHA256,
	})
	if err != nil || !strings.Contains(activatedContent.Content, "demo-ss-1") {
		t.Fatalf("activated content mismatch: snapshot=%#v error=%v", activatedContent, err)
	}

	renamed, err := svc.renameProfileDirectForTest(context.Background(), model.RenameProfileRequest{
		ProfileID:  first.ID,
		SourceName: "renamed-first.yaml",
	})
	if err != nil {
		t.Fatalf("rename first profile: %v", err)
	}
	if !renamed.Active || renamed.Profile.ID != first.ID || renamed.Profile.SourceName != "renamed-first.yaml" {
		t.Fatalf("renamed record mismatch: %#v", renamed)
	}
	list, err = svc.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list profiles after rename: %v", err)
	}
	if list.ActiveProfileID != first.ID {
		t.Fatalf("active profile after rename = %q, want %q", list.ActiveProfileID, first.ID)
	}
	if list.Profiles[0].ID != first.ID || list.Profiles[0].SourceName != "renamed-first.yaml" {
		t.Fatalf("renamed profile should be active first entry: %#v", list.Profiles)
	}

	list, err = svc.deleteProfileDirectForTest(context.Background(), model.ProfileIDRequest{ProfileID: first.ID})
	if err != nil {
		t.Fatalf("delete first profile: %v", err)
	}
	if list.ActiveProfileID != second.ID {
		t.Fatalf("active profile after delete = %q, want %q", list.ActiveProfileID, second.ID)
	}
	if len(list.Profiles) != 1 || list.Profiles[0].ID != second.ID {
		t.Fatalf("remaining profiles mismatch: %#v", list.Profiles)
	}
}
