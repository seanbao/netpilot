package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func stageLifecycleBody(t *testing.T, service *Service, body []byte, now time.Time, token string) model.ProfileContentLease {
	t.Helper()
	lease := profileContentLeaseForTest(token, body, now)
	if _, err := service.BeginProfileContent(context.Background(), lease, now); err != nil {
		t.Fatal(err)
	}
	for offset := 0; offset < len(body); offset += MaxProfileContentChunkBytes {
		end := offset + MaxProfileContentChunkBytes
		if end > len(body) {
			end = len(body)
		}
		chunk := body[offset:end]
		if _, err := service.AppendProfileContent(context.Background(), lease, uint64(offset), chunk, canonicalProfileContentBytesSHA256(chunk), now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.FinalizeProfileContent(context.Background(), lease, now); err != nil {
		t.Fatal(err)
	}
	return lease
}

func lifecycleForTest(t *testing.T, service *Service, id string) *model.ProfileLifecycle {
	t.Helper()
	value, err := service.GetProfileLifecycle(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func currentBackupForTest(t *testing.T, service *Service, id string) []byte {
	t.Helper()
	owner := lifecycleForTest(t, service, id).ConfigurationRevision
	var body []byte
	for {
		chunk, err := service.GetProfileRevision(context.Background(), model.GetProfileRevisionRequest{ProfileID: id, ExpectedConfigurationRevision: owner, OffsetBytes: uint64(len(body)), MaxChunkBytes: 4096})
		if err != nil {
			t.Fatal(err)
		}
		body = append(body, chunk.Chunk...)
		if chunk.Complete {
			if profileContentDescriptor(string(body)) != chunk.BackupDescriptor {
				t.Fatal("backup read digest differs")
			}
			return body
		}
	}
}

func newLifecycleProfile(t *testing.T, service *Service, content string) *model.Profile {
	t.Helper()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "home.yaml", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	return profile
}

func TestProfileLifecycleBackupRestoresYAMLPolicyRulesAndAppScope(t *testing.T) {
	service := New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	profile := newLifecycleProfile(t, service, "proxies: []\n# original\n")
	store := service.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		policy := store.state.RuntimePolicy[profile.ID]
		policy.Strategy = "sticky"
		store.state.RuntimePolicy[profile.ID] = policy
		setLegacyRoutingPolicyProjection(&store.state, profile, policy)
		store.state.RuleOverlays[profile.ID] = []model.RuleOverlay{runtimeRuleOverlay(*validRuleOverlayMutationCommand("example.test"), profile.ID, "rule_original", now)}
		store.state.AppVpnScopes[profile.ID] = model.AppVpnScope{Mode: model.AppVpnScopeExclude, PackageNames: []string{"example.browser"}}
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	body := currentBackupForTest(t, service, profile.ID)
	backup, err := decodePortableProfileBackup(body)
	if err != nil {
		t.Fatal(err)
	}
	if backup.Content != "proxies: []\n# original\n" || backup.RoutingPolicy.RuntimePolicy.Strategy != "sticky" || len(backup.RuleOverlays) != 1 || backup.AppScope == nil {
		t.Fatal("backup omitted desired configuration")
	}
	lease := stageLifecycleBody(t, service, body, now, "restore-new")
	command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}
	before := store.version
	preview, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now)
	if err != nil {
		t.Fatal(err)
	}
	if store.version != before || preview.PreservesUserConfiguration || preview.RestoredRuleCount != 1 {
		t.Fatal("backup preview mutated state or misstated restore")
	}
	request := mutationRequestForTest(t, now, 91001, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	outcome := executeMutationForTest(t, service, request, now)
	if outcome.State != MutationStateCommitted {
		t.Fatalf("restore: %s %s", outcome.State, outcome.Error)
	}
	newID := mutationResultProfileIDForTest(t, outcome)
	if newID == profile.ID {
		t.Fatal("backup create reused existing identity")
	}
	restored := store.state.Profiles[newID]
	if restored.Content != backup.Content || store.state.RuntimePolicy[newID].Strategy != "sticky" || len(store.state.RuleOverlays[newID]) != 1 || store.state.RuleOverlays[newID][0].ProfileID != newID || !reflect.DeepEqual(store.state.AppVpnScopes[newID], *backup.AppScope) {
		t.Fatal("restore lost or misbound desired configuration")
	}
	request.ProfileContentLease = nil
	replay := executeMutationForTest(t, service, request, now.Add(time.Second))
	if !replay.Replayed || mutationResultProfileIDForTest(t, replay) != newID {
		t.Fatal("restore replay created another profile")
	}
}

func TestProfileLifecycleBackupPreviewDisclosesEnhancementInputsWithoutGrantingAuthority(t *testing.T) {
	service, originalID, _ := enhancementFixtureService(t, false)
	record := seedEnhancementStorageFixture(t, service, originalID)
	now := time.Now().UTC().Truncate(time.Millisecond).Add(time.Second)
	body := currentBackupForTest(t, service, originalID)
	lease := stageLifecycleBody(t, service, body, now, "enhancement-backup-preview")
	command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}
	store := service.stateStore()
	before, version := cloneStateFile(store.state), store.version
	preview, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now)
	if err != nil {
		t.Fatal(err)
	}
	if preview.RestoredRepairInputCount != 0 || !reflect.DeepEqual(preview.Warnings, []string{"restored_enhancement_inputs_require_review"}) {
		t.Fatalf("enhancement input disclosure must not become a repair count: %+v", preview)
	}
	if store.version != version || !reflect.DeepEqual(store.state, before) {
		t.Fatal("preview changed stored permission or configuration")
	}
	request := mutationRequestForTest(t, now, 91004, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	outcome := executeMutationForTest(t, service, request, now)
	if outcome.State != MutationStateCommitted {
		t.Fatalf("restore: %s %s", outcome.State, outcome.Error)
	}
	newID := mutationResultProfileIDForTest(t, outcome)
	if newID == originalID {
		t.Fatal("backup restore reused the original profile identity")
	}
	read, err := service.ReadEnhancementGrants(context.Background(), newID)
	if err != nil || len(read.Slots) != 1 {
		t.Fatalf("restored permission inputs: %+v %v", read, err)
	}
	slot := read.Slots[0]
	if slot.State != model.EnhancementGrantImportedPendingReview || slot.Reason != "portable_provenance_requires_rebind_review" ||
		slot.Record == nil || !reflect.DeepEqual(*slot.Record, record) || slot.Record.Source.ProfileID != originalID {
		t.Fatal("restore activated an input or changed its original provenance")
	}
}

func TestProfileLifecycleHistorySurvivesRestartAndRestoresPreviousVersion(t *testing.T) {
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	service := newServiceWithStore(store)
	profile := newLifecycleProfile(t, service, "proxies: []\n# version-0\n")
	for i := 1; i <= 7; i++ {
		hash := store.state.Profiles[profile.ID].ContentRef.ContentSHA256
		_, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{ProfileID: &profile.ID, ExpectedProfileContentSHA256: &hash, SourceName: "home.yaml", Content: fmt.Sprintf("proxies: []\n# version-%d\n", i)})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(store.state.Profiles[profile.ID].History) != 5 {
		t.Fatal("history retention count differs")
	}
	reloaded, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	service = newServiceWithStore(reloaded)
	lifecycle := lifecycleForTest(t, service, profile.ID)
	if len(lifecycle.Revisions) != 5 {
		t.Fatal("history was not durable")
	}
	command := model.ProfileUpdateCommand{ProfileID: &profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision, Kind: model.ProfileUpdateRevision, RevisionID: lifecycle.Revisions[0].RevisionID}
	preview, err := service.PreviewProfileUpdate(context.Background(), command, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if preview.Profile.ContentSHA256 != profileContentDescriptor("proxies: []\n# version-6\n").ContentSHA256 {
		t.Fatal("previous revision preview differs")
	}
	request := mutationRequestForTest(t, time.Now(), 91002, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	outcome := executeMutationForTest(t, service, request, time.Now())
	if outcome.State != MutationStateCommitted {
		t.Fatalf("restore previous: %s %s", outcome.State, outcome.Error)
	}
	if reloaded.state.Profiles[profile.ID].Content != "proxies: []\n# version-6\n" {
		t.Fatal("previous YAML was not restored")
	}
	if len(reloaded.state.Profiles[profile.ID].History) != 5 {
		t.Fatal("restore unbounded history")
	}
	if _, err := service.GetProfileRevision(context.Background(), model.GetProfileRevisionRequest{ProfileID: profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision, MaxChunkBytes: 4096}); !errors.Is(err, ErrProfileConfigurationChanged) {
		t.Fatalf("stale backup owner accepted: %v", err)
	}
}

func TestProfileLifecycleSubscriptionSafetyAndStalePreview(t *testing.T) {
	for _, raw := range []string{"http://example.com/feed", "https://user:private@example.com/feed", "https://example.com/feed#secret", "https://localhost/feed", "https://127.0.0.1/feed", "https://10.1.2.3/feed", "https://example.com:444/feed"} {
		if _, err := profileSubscriptionMetadata(raw, false); err == nil || strings.Contains(err.Error(), raw) || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe subscription accepted or URL exposed")
		}
	}
	service := New()
	now := time.Now()
	profile := newLifecycleProfile(t, service, "proxies: []\n")
	owner := lifecycleForTest(t, service, profile.ID).ConfigurationRevision
	remote := "https://example.com/private/feed?token=sample-only-secret"
	request := mutationRequestForTest(t, now, 91003, CoreMutationUpdateProfileSubscription, model.UpdateProfileSubscriptionRequest{ProfileID: profile.ID, ExpectedConfigurationRevision: owner, URL: &remote})
	result := executeMutationForTest(t, service, request, now)
	if result.State != MutationStateCommitted {
		t.Fatalf("set subscription: %s", result.Error)
	}
	lifecycle := lifecycleForTest(t, service, profile.ID)
	if lifecycle.ConfigurationRevision == owner || strings.Contains(lifecycle.Subscription.DisplayURL, "private") || strings.Contains(lifecycle.Subscription.DisplayURL, "token") {
		t.Fatal("subscription owner or display is unsafe")
	}
	if bytes.Contains(currentBackupForTest(t, service, profile.ID), []byte("sample-only-secret")) {
		t.Fatal("portable backup included subscription credentials")
	}
	sameLease := stageLifecycleBody(t, service, []byte("proxies: []\n"), now, "subscription-unchanged")
	unchanged := model.ProfileUpdateCommand{ProfileID: &profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision,
		Kind: model.ProfileUpdateYAML, ContentDescriptor: &sameLease.Descriptor, SubscriptionURLSHA256: lifecycle.Subscription.URLSHA256}
	if preview, err := service.PreviewProfileUpdate(context.Background(), unchanged, &sameLease, now); err != nil ||
		!reflect.DeepEqual(preview.Warnings, []string{"subscription_content_unchanged"}) {
		t.Fatalf("expected confirmed unchanged content, got %+v, %v", preview, err)
	}
	if after := lifecycleForTest(t, service, profile.ID); !reflect.DeepEqual(after, lifecycle) {
		t.Fatal("read-only check changed the saved configuration or subscription")
	}
	body := []byte("proxies: []\n# downloaded\n")
	lease := stageLifecycleBody(t, service, body, now, "subscription-yaml")
	command := model.ProfileUpdateCommand{ProfileID: &profile.ID, ExpectedConfigurationRevision: owner, Kind: model.ProfileUpdateYAML, ContentDescriptor: &lease.Descriptor, SubscriptionURLSHA256: lifecycle.Subscription.URLSHA256}
	if _, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now); !errors.Is(err, ErrProfileConfigurationChanged) {
		t.Fatal("old subscription preview owner was accepted")
	}
	command.ExpectedConfigurationRevision = lifecycle.ConfigurationRevision
	if preview, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now); err != nil ||
		len(preview.Warnings) != 0 {
		t.Fatalf("changed content still requires review, got %+v, %v", preview, err)
	}
	apply := mutationRequestForTest(t, now, 91004, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	apply.ProfileContentLease = &lease
	result = executeMutationForTest(t, service, apply, now)
	if result.State != MutationStateCommitted {
		t.Fatalf("apply downloaded: %s", result.Error)
	}
	if lifecycleForTest(t, service, profile.ID).Subscription.LastContentSHA256 != lease.Descriptor.ContentSHA256 {
		t.Fatal("subscription application metadata omitted")
	}
	editSource := func(id int, url string) *model.ProfileSubscriptionMetadata {
		t.Helper()
		current := lifecycleForTest(t, service, profile.ID)
		request := mutationRequestForTest(t, now, id, CoreMutationUpdateProfileSubscription,
			model.UpdateProfileSubscriptionRequest{ProfileID: profile.ID, ExpectedConfigurationRevision: current.ConfigurationRevision, URL: &url})
		if commit := executeMutationForTest(t, service, request, now); commit.State != MutationStateCommitted {
			t.Fatalf("edit subscription source: %s", commit.Error)
		}
		return lifecycleForTest(t, service, profile.ID).Subscription
	}
	original := lifecycle.Subscription.SourceID
	if !validConfigurationRevision(original) || editSource(91009, remote).SourceID != original {
		t.Fatal("the source identity changed after a content update or an identical URL save")
	}
	editSource(91010, "https://example.com/different-feed")
	if returned := editSource(91011, remote); returned.SourceID == original || returned.URLSHA256 != lifecycle.Subscription.URLSHA256 {
		t.Fatal("re-adding a URL must require a new background-check opt-in")
	}
}

func TestProfileLifecycleTerminalFailureKeepsConfigurationAndRecoversPinnedBackup(t *testing.T) {
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	service := newServiceWithStore(store)
	profile := newLifecycleProfile(t, service, "proxies: []\n# original\n")
	backup := currentBackupForTest(t, service, profile.ID)
	now := time.Now()
	lease := stageLifecycleBody(t, service, backup, now, "backup-private-attachment")
	command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}
	request := mutationRequestForTest(t, now, 91005, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	_, err = store.coreState.history.db.Exec(`CREATE TRIGGER fail_lifecycle_terminal BEFORE UPDATE OF payload ON core_business_state BEGIN SELECT RAISE(ABORT, 'injected failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	result := executeMutationForTest(t, service, request, now)
	if result.State != MutationStateReserved || len(store.state.Profiles) != 1 || store.state.Profiles[profile.ID].Content != "proxies: []\n# original\n" {
		t.Fatal("failed commit changed current configuration")
	}
	var journal []byte
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_mutation_journal WHERE logical_id = ?", request.LogicalID).Scan(&journal); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(journal, backup) || bytes.Contains(journal, []byte(lease.OpaqueToken)) {
		t.Fatal("journal retained backup body or lease")
	}
	if _, err := store.coreState.history.db.Exec("DROP TRIGGER fail_lifecycle_terminal"); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := newServiceWithStore(reopened).resumeCoreMutationAt(context.Background(), CoreMutationResumeRequest{LogicalID: request.LogicalID}, now.Add(time.Second))
	if err != nil || recovered.State != MutationStateCommitted || len(reopened.state.Profiles) != 2 {
		t.Fatalf("pinned restore recovery failed: %v %#v", err, recovered)
	}
}

func TestProfileLifecycleBackupTransferBoundsAndInvalidDataDoNotMutate(t *testing.T) {
	service := New()
	profile := newLifecycleProfile(t, service, "proxies: []\n#"+strings.Repeat("\\", (MaxProfileContentBytes/2)+100))
	body := currentBackupForTest(t, service, profile.ID)
	if len(body) <= MaxProfileContentBytes || len(body) > MaxProfileTransferBytes {
		t.Fatal("fixture does not exercise distinct transfer bound")
	}
	lease := stageLifecycleBody(t, service, body, time.Now(), "larger-than-yaml")
	if _, err := service.ImportProfile(context.Background(), model.ImportProfileRequest{SourceName: "bad.yaml", Content: string(body)}); !errors.Is(err, ErrProfileContentTooLarge) {
		t.Fatal("backup transfer raised YAML import bound")
	}
	if _, err := service.PreviewProfileUpdate(context.Background(), model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}, &lease, time.Now()); err != nil {
		t.Fatal(err)
	}
	var invalid map[string]any
	if err := json.Unmarshal(body, &invalid); err != nil {
		t.Fatal(err)
	}
	invalid["version"] = 5 // version4 adds inert scoped repair recipes
	malformed, _ := json.Marshal(invalid)
	before := service.stateStore().version
	if _, err := decodePortableProfileBackup(malformed); err == nil {
		t.Fatal("future backup version accepted")
	}
	if service.stateStore().version != before {
		t.Fatal("backup validation changed state")
	}
	state := emptyState()
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("profile-%02d", i)
		state.Profiles[id] = storedProfile{History: []storedProfileRevision{{Summary: model.ProfileRevisionSummary{RevisionID: id, SavedUnixSeconds: int64(i + 1)}, BackupRef: model.ProfileContentDescriptor{ContentSizeBytes: 1 << 20}}}}
	}
	pruneProfileRevisionBudget(&state)
	var retained uint64
	for _, stored := range state.Profiles {
		for _, revision := range stored.History {
			retained += revision.BackupRef.ContentSizeBytes
		}
	}
	if retained != maxProfileHistoryBytes || len(state.Profiles["profile-00"].History) != 0 || len(state.Profiles["profile-39"].History) != 1 {
		t.Fatal("global history byte eviction is not bounded/newest-first")
	}
}

func TestProfileLifecycleAdoptedBackupAndYAMLUpdateKeepAuthoritativePolicy(t *testing.T) {
	service, id := adoptedRoutingPolicyServiceForTest(t)
	now := time.Now()
	body := currentBackupForTest(t, service, id)
	lease := stageLifecycleBody(t, service, body, now, "adopted-backup")
	command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}
	if _, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now); err != nil {
		t.Fatal(err)
	}
	request := mutationRequestForTest(t, now, 91006, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	result := executeMutationForTest(t, service, request, now)
	if result.State != MutationStateCommitted {
		t.Fatalf("adopted backup restore: %s", result.Error)
	}
	created := mutationResultProfileIDForTest(t, result)
	store := service.stateStore()
	originalPolicy := store.state.RoutingPolicy[id]
	if store.state.RoutingPolicy[created].MigrationState != model.RoutingPolicyMigrationAdopted || store.state.RoutingPolicy[created].RuntimePolicy.Strategy != originalPolicy.RuntimePolicy.Strategy {
		t.Fatal("backup restore lost adopted policy authority")
	}
	updated := []byte(store.state.Profiles[id].Content + "\n# subscription addition\n")
	yamlLease := stageLifecycleBody(t, service, updated, now, "adopted-update")
	command = model.ProfileUpdateCommand{ProfileID: &id, ExpectedConfigurationRevision: lifecycleForTest(t, service, id).ConfigurationRevision, Kind: model.ProfileUpdateYAML, ContentDescriptor: &yamlLease.Descriptor}
	request = mutationRequestForTest(t, now, 91007, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &yamlLease
	result = executeMutationForTest(t, service, request, now)
	if result.State != MutationStateCommitted {
		t.Fatalf("adopted YAML update: %s", result.Error)
	}
	if !equalRuntimePolicyExact(store.state.RoutingPolicy[id].RuntimePolicy, originalPolicy.RuntimePolicy) {
		t.Fatal("YAML update discarded user routing configuration")
	}
}
