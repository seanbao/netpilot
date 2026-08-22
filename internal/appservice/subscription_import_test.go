package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

func TestTrustedLANSubscriptionPersistsExactSourceOwner(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := newServiceWithStore(store)
	now := time.Now()
	create, lease := subscriptionImportCommand(t, service, "proxies: []\n", now)
	create.NewSubscriptionURL = "https://feed.example.com/private?token=lan-fixture"
	create.SubscriptionURLSHA256 = "sha256:" + sha256Hex([]byte(create.NewSubscriptionURL))
	create.NewSubscriptionTrustedLANHTTPS = true
	if _, err := service.PreviewProfileUpdate(t.Context(), create, &lease, now); err != nil {
		t.Fatal(err)
	}
	request := mutationRequestForTest(t, now, 91104, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: create})
	request.ProfileContentLease = &lease
	created := executeMutationForTest(t, service, request, now)
	if created.State != MutationStateCommitted {
		t.Fatalf("create: %s", created.Error)
	}
	id := mutationResultProfileIDForTest(t, created)
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	service = newServiceWithStore(reopened)
	before := lifecycleForTest(t, service, id)
	if before.Subscription == nil || !before.Subscription.TrustedLANHTTPS || !validConfigurationRevision(before.Subscription.SourceID) {
		t.Fatal("saved LAN source lost its opt-in or identity after reopening")
	}
	if strings.Contains(string(currentBackupForTest(t, service, id)), "lan-fixture") || strings.Contains(before.Subscription.DisplayURL, "lan-fixture") {
		t.Fatal("subscription URL leaked outside private metadata")
	}
	update := stageLifecycleBody(t, service, []byte("proxies: []\n# refresh\n"), now, "lan-refresh")
	command := model.ProfileUpdateCommand{Kind: model.ProfileUpdateYAML, ProfileID: &id,
		ExpectedConfigurationRevision: before.ConfigurationRevision, ContentDescriptor: &update.Descriptor,
		SubscriptionURLSHA256: before.Subscription.URLSHA256}
	if _, err := service.PreviewProfileUpdate(t.Context(), command, &update, now); !errors.Is(err, ErrProfileConfigurationChanged) {
		t.Fatalf("LAN update without an exact source owner = %v", err)
	}
	command.ExpectedSubscriptionSourceID = before.Subscription.SourceID
	if _, err := service.PreviewProfileUpdate(t.Context(), command, &update, now); err != nil {
		t.Fatal(err)
	}
	edit := func(sequence int, trusted bool) *model.ProfileLifecycle {
		current := lifecycleForTest(t, service, id)
		request := mutationRequestForTest(t, now, sequence, CoreMutationUpdateProfileSubscription,
			model.UpdateProfileSubscriptionRequest{ProfileID: id, ExpectedConfigurationRevision: current.ConfigurationRevision,
				URL: &create.NewSubscriptionURL, TrustedLANHTTPS: trusted})
		if committed := executeMutationForTest(t, service, request, now); committed.State != MutationStateCommitted {
			t.Fatalf("edit: %s", committed.Error)
		}
		return lifecycleForTest(t, service, id)
	}
	if current := edit(91105, true); current.Subscription.SourceID != before.Subscription.SourceID {
		t.Fatal("saving the same URL and trust scope changed its owner")
	}
	if current := edit(91106, false); current.ConfigurationRevision == before.ConfigurationRevision || current.Subscription.TrustedLANHTTPS {
		t.Fatal("changing trust scope didn't update the revision and subscription")
	}
	current := edit(91107, true)
	if current.Subscription.SourceID == before.Subscription.SourceID || current.Subscription.URLSHA256 != before.Subscription.URLSHA256 {
		t.Fatal("a restored LAN opt-in reused its old owner or changed the URL digest")
	}
	command.ExpectedConfigurationRevision = current.ConfigurationRevision
	if _, err := service.PreviewProfileUpdate(t.Context(), command, &update, now); !errors.Is(err, ErrProfileConfigurationChanged) {
		t.Fatalf("LAN update for old consent was accepted, got %v", err)
	}
}

func TestTrustedLANSubscriptionURLPolicy(t *testing.T) {
	for _, raw := range []string{"https://nas.local/feed", "https://192.168.1.20/feed", "https://[fd00:1234::15]/feed"} {
		data, err := profileSubscriptionMetadata(raw, true)
		if err != nil || !data.TrustedLANHTTPS {
			t.Errorf("LAN HTTPS URL %q was rejected: %v", raw, err)
		}
		if _, err = profileSubscriptionMetadata(raw, false); err == nil {
			t.Errorf("LAN HTTPS URL %q accepted without opt-in", raw)
		}
	}
	for _, raw := range []string{
		"http://nas.local/feed", "https://nas.local:8443/feed", "https://user:token@nas.local/feed", "https://nas.local/feed#",
		"https://8.8.8.8/feed", "https://127.0.0.1/feed", "https://169.254.169.254/feed", "https://100.100.100.200/feed",
		"https://[::ffff:192.168.1.20]/feed", "https://[fe80::1%25wlan0]/feed", "https://[fd00:ec2::254]/feed", "https://[fd20:ce::254]/feed",
		"https://metadata.google.internal/feed", "https://localhost./feed", "https://192.168.001.20/feed",
	} {
		if _, err := profileSubscriptionMetadata(raw, true); err == nil || strings.Contains(err.Error(), raw) {
			t.Errorf("LAN accepted an unsafe URL or disclosed it in its error: %q", raw)
		}
	}
}

func subscriptionImportCommand(t *testing.T, service *Service, body string, now time.Time) (model.ProfileUpdateCommand, model.ProfileContentLease) {
	t.Helper()
	lease := stageLifecycleBody(t, service, []byte(body), now, "new-subscription-body-"+sha256Hex([]byte(body))[:12])
	url := "https://example.com/feed?token=private-fixture"
	metadata, err := profileSubscriptionMetadata(url, false)
	if err != nil {
		t.Fatal(err)
	}
	return model.ProfileUpdateCommand{Kind: model.ProfileUpdateYAML, SourceName: "Travel", ContentDescriptor: &lease.Descriptor, NewSubscriptionURL: url, SubscriptionURLSHA256: metadata.URLSHA256}, lease
}

func TestSubscriptionImportPreviewAndAtomicCreatePreserveExistingProfile(t *testing.T) {
	service, oldID := adoptedRoutingPolicyServiceForTest(t)
	store := service.stateStore()
	original := cloneStateFile(store.state)
	now := mutationTestNow.Add(time.Second)
	command, lease := subscriptionImportCommand(t, service, original.Profiles[oldID].Content+"\n# subscription\n", now)
	version := store.version
	preview, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now)
	if err != nil {
		t.Fatal(err)
	}
	if preview.PreservesUserConfiguration || preview.RestoredRuleCount != 0 || len(store.state.Profiles) != len(original.Profiles) || store.version != version {
		t.Fatal("preview created a profile or claimed inherited custom settings")
	}
	request := mutationRequestForTest(t, now, 91101, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	result := executeMutationForTest(t, service, request, now)
	if result.State != MutationStateCommitted {
		t.Fatalf("create: %s %s", result.State, result.Error)
	}
	id := mutationResultProfileIDForTest(t, result)
	if id == oldID || len(store.state.Profiles) != len(original.Profiles)+1 {
		t.Fatal("create did not produce one independent profile")
	}
	saved := store.state.Profiles[id]
	if saved.Subscription == nil || saved.Subscription.URL != command.NewSubscriptionURL || saved.Subscription.URLSHA256 != command.SubscriptionURLSHA256 || saved.Subscription.LastContentSHA256 != saved.ContentRef.ContentSHA256 || saved.Subscription.LastAppliedUnixSeconds != now.Unix() {
		t.Fatal("atomic commit omitted reviewed source metadata")
	}
	bundle := store.state.RoutingPolicy[id]
	if bundle.BuiltIn == nil || bundle.BuiltIn.ID != "smart-balanced-v1" || bundle.BuiltIn.Version != policycatalog.CurrentBuiltInPolicyModelVersion || bundle.ProfileID != id || bundle.ResolvedProfileContentSHA256 != saved.Profile.ContentSHA256 || len(store.state.RuleOverlays[id]) != 0 || len(saved.History) != 0 {
		t.Fatal("new subscription lost the default policy or inherited an existing profile")
	}
	if !reflect.DeepEqual(original.Profiles[oldID], store.state.Profiles[oldID]) || !reflect.DeepEqual(original.RoutingPolicy[oldID], store.state.RoutingPolicy[oldID]) {
		t.Fatal("import changed the previous profile")
	}
	if strings.Contains(string(currentBackupForTest(t, service, id)), "private-fixture") || strings.Contains(saved.Subscription.DisplayURL, "private-fixture") {
		t.Fatal("subscription credential leaked into backup or display")
	}
	request.ProfileContentLease = nil
	replay := executeMutationForTest(t, service, request, now.Add(time.Second))
	if !replay.Replayed || mutationResultProfileIDForTest(t, replay) != id || len(store.state.Profiles) != len(original.Profiles)+1 {
		t.Fatal("same outcome query created a duplicate")
	}
}

func TestSubscriptionImportRejectsInvalidSourceAndRetainsNoPartialProfile(t *testing.T) {
	service := New()
	now := time.Now()
	store := service.stateStore()
	command, lease := subscriptionImportCommand(t, service, "proxies: []\n", now)
	for name, change := range map[string]func(*model.ProfileUpdateCommand){
		"missing source":    func(c *model.ProfileUpdateCommand) { c.NewSubscriptionURL = "" },
		"wrong source hash": func(c *model.ProfileUpdateCommand) { c.SubscriptionURLSHA256 = "sha256:" + strings.Repeat("0", 64) },
		"owner present":     func(c *model.ProfileUpdateCommand) { id := "old-profile"; c.ProfileID = &id },
		"old revision": func(c *model.ProfileUpdateCommand) {
			c.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("a", 64)
		},
		"not yaml":     func(c *model.ProfileUpdateCommand) { c.Kind = model.ProfileUpdateBackup },
		"missing name": func(c *model.ProfileUpdateCommand) { c.SourceName = "" },
		"private URL":  func(c *model.ProfileUpdateCommand) { c.NewSubscriptionURL = "https://127.0.0.1/feed" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := command
			change(&bad)
			if _, err := service.PreviewProfileUpdate(context.Background(), bad, &lease, now); err == nil {
				t.Fatal("invalid command accepted")
			}
			if len(store.state.Profiles) != 0 {
				t.Fatal("rejected preview left partial profile")
			}
		})
	}
	badBody, badLease := subscriptionImportCommand(t, service, "proxies: [invalid", now.Add(time.Second))
	request := mutationRequestForTest(t, now, 91102, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: badBody})
	request.ProfileContentLease = &badLease
	outcome := executeMutationForTest(t, service, request, now.Add(time.Second))
	if outcome.State != MutationStateRejectedTerminal || len(store.state.Profiles) != 0 {
		t.Fatal("parse rejection left a profile or subscription")
	}
}

func TestSubscriptionImportFailedPersistenceRecoversOneAtomicResultAfterRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := newServiceWithStore(store)
	now := time.Now()
	command, lease := subscriptionImportCommand(t, service, "proxies: []\n", now)
	request := mutationRequestForTest(t, now, 91103, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	if _, err = store.coreState.history.db.Exec(`CREATE TRIGGER fail_subscription_terminal BEFORE UPDATE OF payload ON core_business_state BEGIN SELECT RAISE(ABORT, 'injected failure'); END`); err != nil {
		t.Fatal(err)
	}
	result := executeMutationForTest(t, service, request, now)
	if result.State != MutationStateReserved || len(store.state.Profiles) != 0 {
		t.Fatal("failed commit leaked a half-created profile")
	}
	if _, err = store.coreState.history.db.Exec("DROP TRIGGER fail_subscription_terminal"); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	recoveredService := newServiceWithStore(reopened)
	recovered, err := recoveredService.resumeCoreMutationAt(context.Background(), CoreMutationResumeRequest{LogicalID: request.LogicalID}, now.Add(time.Second))
	if err != nil || recovered.State != MutationStateCommitted || len(reopened.state.Profiles) != 1 {
		t.Fatalf("restart recovery failed: %v %#v", err, recovered)
	}
	id := mutationResultProfileIDForTest(t, recovered)
	metadata := reopened.state.Profiles[id].Subscription
	if metadata == nil || metadata.URL != command.NewSubscriptionURL || metadata.LastContentSHA256 != lease.Descriptor.ContentSHA256 {
		t.Fatal("recovered profile and subscription do not match reviewed command")
	}
	replay, err := recoveredService.resumeCoreMutationAt(context.Background(), CoreMutationResumeRequest{LogicalID: request.LogicalID}, now.Add(2*time.Second))
	if err != nil || mutationResultProfileIDForTest(t, replay) != id || len(reopened.state.Profiles) != 1 {
		t.Fatal("repeated recovery duplicated subscription")
	}
}

func TestSubscriptionRefreshRejectsForeignDocumentsAndKeepsSavedProfile(t *testing.T) {
	service, _ := adoptedRoutingPolicyServiceForTest(t)
	now := time.Now()
	body := "rules: ['MATCH,REJECT']\n"
	create, lease := subscriptionImportCommand(t, service, body, now)
	request := mutationRequestForTest(t, now, 99100, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: create})
	request.ProfileContentLease = &lease
	created := executeMutationForTest(t, service, request, now)
	if created.State != MutationStateCommitted {
		t.Fatalf("create subscription: %s", created.Error)
	}
	id := mutationResultProfileIDForTest(t, created)
	before := lifecycleForTest(t, service, id)
	for i, foreign := range []string{
		`{"code":401,"message":"private-expiration-detail","data":null}`,
		string(currentBackupForTest(t, service, id)),
	} {
		staged := stageLifecycleBody(t, service, []byte(foreign), now, "wrong-source-"+sha256Hex([]byte(foreign))[:12])
		command := model.ProfileUpdateCommand{
			ProfileID: &id, ExpectedConfigurationRevision: before.ConfigurationRevision,
			Kind: model.ProfileUpdateYAML, ContentDescriptor: &staged.Descriptor,
			SubscriptionURLSHA256: before.Subscription.URLSHA256,
		}
		preview, err := service.PreviewProfileUpdate(t.Context(), command, &staged, now)
		apply := mutationRequestForTest(t, now, 99101+i, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
		apply.ProfileContentLease = &staged
		outcome := executeMutationForTest(t, service, apply, now)
		if preview != nil || err == nil || outcome.State != MutationStateRejectedTerminal {
			t.Fatalf("foreign document %d: preview accepted=%t, apply=%s", i, preview != nil, outcome.State)
		}
		if strings.Contains(err.Error(), "private-expiration-detail") || strings.Contains(outcome.Error, "private-expiration-detail") {
			t.Fatal("subscription error included remote response details")
		}
		apply.ProfileContentLease = nil
		replayed := executeMutationForTest(t, service, apply, now.Add(time.Second))
		if !replayed.Replayed || replayed.State != outcome.State {
			t.Fatal("retry did not replay the original rejection")
		}
	}
	state := service.stateStore().state
	if !reflect.DeepEqual(before, lifecycleForTest(t, service, id)) || state.Profiles[id].Content != body || state.LastProfileID != id {
		t.Fatal("rejected refresh changed saved content, active profile, history or subscription")
	}
}
