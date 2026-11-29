package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestProfileLifecycleHistoricalReadRejectsInvalidRangesAndOwners(t *testing.T) {
	service := New()
	profile := newLifecycleProfile(t, service, "proxies: []\n# previous\n")
	previous := currentBackupForTest(t, service, profile.ID)
	hash := profile.ContentSHA256
	if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		ProfileID: &profile.ID, ExpectedProfileContentSHA256: &hash,
		SourceName: "home.yaml", Content: "proxies: []\n# current\n",
	}); err != nil {
		t.Fatal(err)
	}
	lifecycle := lifecycleForTest(t, service, profile.ID)
	request := model.GetProfileRevisionRequest{ProfileID: profile.ID,
		ExpectedConfigurationRevision: lifecycle.ConfigurationRevision,
		RevisionID:                    lifecycle.Revisions[0].RevisionID, MaxChunkBytes: 17}
	chunk, err := service.GetProfileRevision(context.Background(), request)
	if err != nil || chunk.Complete || string(chunk.Chunk) != string(previous[:17]) || chunk.BackupDescriptor != profileContentDescriptor(string(previous)) {
		t.Fatalf("historical chunk does not bind the retained body: %v", err)
	}
	store := service.stateStore()
	before, version := cloneStateFile(store.state), store.version
	for name, change := range map[string]func(*model.GetProfileRevisionRequest){
		"invalid owner":    func(r *model.GetProfileRevisionRequest) { r.ExpectedConfigurationRevision = "invalid" },
		"zero chunk":       func(r *model.GetProfileRevisionRequest) { r.MaxChunkBytes = 0 },
		"oversized chunk":  func(r *model.GetProfileRevisionRequest) { r.MaxChunkBytes = MaxProfileContentChunkBytes + 1 },
		"past last byte":   func(r *model.GetProfileRevisionRequest) { r.OffsetBytes = uint64(len(previous)) },
		"missing revision": func(r *model.GetProfileRevisionRequest) { r.RevisionID = "sha256:" + strings.Repeat("a", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := request
			change(&invalid)
			if result, err := service.GetProfileRevision(context.Background(), invalid); err == nil || result != nil {
				t.Fatal("invalid historical read returned a body")
			}
		})
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.GetProfileRevision(cancelled, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled revision read: %v", err)
	}
	if _, err := service.GetProfileLifecycle(cancelled, profile.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled lifecycle read: %v", err)
	}
	if _, err := service.GetProfileLifecycle(context.Background(), "missing-profile"); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("missing lifecycle: %v", err)
	}
	if !reflect.DeepEqual(before, store.state) || version != store.version {
		t.Fatal("failed or cancelled reads changed desired configuration/history")
	}
}

func TestProfileLifecycleMalformedBackupPreviewPreservesCurrentConfiguration(t *testing.T) {
	service := New()
	profile := newLifecycleProfile(t, service, "proxies: []\n# credential-placeholder\n")
	now := time.Now().UTC().Truncate(time.Millisecond)
	store := service.stateStore()
	base, err := backupForProfile(store.state, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	base.RuleOverlays = []model.RuleOverlay{runtimeRuleOverlay(*validRuleOverlayMutationCommand("example.test"), profile.ID, "rule-fixture", now)}
	for name, change := range map[string]func(*portableProfileBackup){
		"content digest mismatch":   func(b *portableProfileBackup) { b.Content += "# modified" },
		"invalid source name":       func(b *portableProfileBackup) { b.SourceName = " bad.yaml" },
		"negative policy threshold": func(b *portableProfileBackup) { b.RoutingPolicy.RuntimePolicy.SuspectThreshold = -1 },
		"uncanonical app selection": func(b *portableProfileBackup) {
			b.AppScope = &model.AppVpnScope{Mode: model.AppVpnScopeExclude, PackageNames: []string{"example.z", "example.a"}}
		},
		"duplicate rule identity":    func(b *portableProfileBackup) { b.RuleOverlays = append(b.RuleOverlays, b.RuleOverlays[0]) },
		"invalid rule match":         func(b *portableProfileBackup) { b.RuleOverlays[0].Kind = "unsupported" },
		"invalid rule configuration": func(b *portableProfileBackup) { b.RuleOverlays[0].Strategy = "unsupported" },
		"negative rule ttl":          func(b *portableProfileBackup) { b.RuleOverlays[0].CacheTTLSeconds = -1 },
	} {
		t.Run(name, func(t *testing.T) {
			backup := base
			backup.RuleOverlays = cloneStateRuleOverlays(base.RuleOverlays)
			backup.RoutingPolicy = model.CloneRoutingPolicyBundle(base.RoutingPolicy)
			change(&backup)
			body, err := json.Marshal(backup)
			if err != nil {
				t.Fatal(err)
			}
			lease := stageLifecycleBody(t, service, body, now, name)
			before, version := cloneStateFile(store.state), store.version
			command := model.ProfileUpdateCommand{ProfileID: &profile.ID,
				ExpectedConfigurationRevision: lifecycleForTest(t, service, profile.ID).ConfigurationRevision,
				Kind:                          model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}
			if result, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now); err == nil || result != nil || strings.Contains(err.Error(), "credential-placeholder") {
				t.Fatal("invalid backup preview succeeded or leaked input")
			}
			if !reflect.DeepEqual(before, store.state) || version != store.version {
				t.Fatal("rejected backup preview damaged current configuration")
			}
		})
	}
	for _, body := range [][]byte{nil, {0xff}, []byte(`{"format":"netpilot-profile-backup","credential-placeholder":true}`)} {
		if _, err := decodePortableProfileBackup(body); err == nil || strings.Contains(err.Error(), "credential-placeholder") {
			t.Fatal("invalid portable document accepted or parser input leaked")
		}
	}
}

func TestProfileLifecyclePreviewAttachmentAndSelectorFailuresPreserveState(t *testing.T) {
	service := New()
	profile := newLifecycleProfile(t, service, "proxies: []\n")
	now := time.Now()
	lease := stageLifecycleBody(t, service, []byte("proxies: []\n# update\n"), now, "preview-boundaries")
	owner := lifecycleForTest(t, service, profile.ID).ConfigurationRevision
	base := model.ProfileUpdateCommand{ProfileID: &profile.ID, ExpectedConfigurationRevision: owner, Kind: model.ProfileUpdateYAML, ContentDescriptor: &lease.Descriptor}
	store := service.stateStore()
	before, version := cloneStateFile(store.state), store.version
	for name, change := range map[string]func(*model.ProfileUpdateCommand, **model.ProfileContentLease){
		"missing attachment": func(_ *model.ProfileUpdateCommand, l **model.ProfileContentLease) { *l = nil },
		"mismatched attachment": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) {
			descriptor := *c.ContentDescriptor
			descriptor.ContentSizeBytes++
			c.ContentDescriptor = &descriptor
		},
		"missing profile": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) {
			id := "missing-profile"
			c.ProfileID = &id
		},
		"unknown subscription owner": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) { c.SubscriptionURLSHA256 = owner },
		"missing retained revision": func(c *model.ProfileUpdateCommand, l **model.ProfileContentLease) {
			c.Kind = model.ProfileUpdateRevision
			c.ContentDescriptor = nil
			c.RevisionID = owner
			*l = nil
		},
		"revision with attachment": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) {
			c.Kind = model.ProfileUpdateRevision
			c.ContentDescriptor = nil
			c.RevisionID = owner
		},
		"invalid profile owner": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) {
			id := " profile"
			c.ProfileID = &id
		},
		"new yaml without owner": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) {
			c.ProfileID = nil
			c.ExpectedConfigurationRevision = ""
		},
		"invalid revision selector": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) {
			c.Kind = model.ProfileUpdateRevision
			c.ContentDescriptor = nil
			c.RevisionID = "invalid"
		},
		"missing descriptor":      func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) { c.ContentDescriptor = nil },
		"unsupported update kind": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) { c.Kind = "UNSUPPORTED" },
		"invalid source name":     func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) { c.SourceName = "bad\nname.yaml" },
		"invalid source url fence": func(c *model.ProfileUpdateCommand, _ **model.ProfileContentLease) {
			c.SubscriptionURLSHA256 = "invalid"
		},
	} {
		t.Run(name, func(t *testing.T) {
			command, attachment := base, &lease
			change(&command, &attachment)
			if value, err := service.PreviewProfileUpdate(context.Background(), command, attachment, now); err == nil || value != nil {
				t.Fatal("invalid preview owner, selector or attachment was accepted")
			}
		})
	}
	if _, err := service.ReleaseProfileContent(context.Background(), lease, now); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PreviewProfileUpdate(context.Background(), base, &lease, now); err == nil {
		t.Fatal("released download remained usable for preview")
	}
	if !reflect.DeepEqual(before, store.state) || version != store.version {
		t.Fatal("invalid previews changed configuration or history")
	}
}

func TestProfileLifecyclePersistedHistoryRejectsCorruptionAndEnforcesExactBudget(t *testing.T) {
	service := New()
	profile := newLifecycleProfile(t, service, "proxies: []\n")
	base := cloneStateFile(service.stateStore().state)
	body := string(currentBackupForTest(t, service, profile.ID))
	descriptor := profileContentDescriptor(body)
	revision := storedProfileRevision{BackupRef: descriptor, BackupContent: body,
		Summary: model.ProfileRevisionSummary{RevisionID: descriptor.ContentSHA256, ContentSHA256: profile.ContentSHA256, SavedUnixSeconds: 1}}
	stored := base.Profiles[profile.ID]
	stored.History = []storedProfileRevision{revision}
	base.Profiles[profile.ID] = stored
	if err := validateProfileLifecycleState(&base, true); err != nil {
		t.Fatal(err)
	}
	for name, corrupt := range map[string]func(*storedProfile){
		"too many revisions": func(p *storedProfile) { p.History = make([]storedProfileRevision, maxProfileRevisions+1) },
		"subscription metadata mismatch": func(p *storedProfile) {
			p.Subscription = &model.ProfileSubscriptionMetadata{URL: "https://example.com/feed", URLSHA256: descriptor.ContentSHA256}
		},
		"invalid descriptor": func(p *storedProfile) { p.History[0].BackupRef.ContentSizeBytes = 0 },
		"duplicate revision": func(p *storedProfile) { p.History = append(p.History, p.History[0]) },
		"invalid identity":   func(p *storedProfile) { p.History[0].Summary.RevisionID = "invalid" },
		"corrupt body":       func(p *storedProfile) { p.History[0].BackupContent += "x" },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := cloneStateFile(base)
			profile := candidate.Profiles[profile.ID]
			corrupt(&profile)
			candidate.Profiles[profile.Profile.ID] = profile
			if err := validateProfileLifecycleState(&candidate, true); err == nil {
				t.Fatal("corrupt persisted configuration history was accepted")
			}
		})
	}
	// Metadata-only loading must reject an over-budget graph before allocating bodies.
	budget := emptyState()
	for _, id := range []string{"i", "h", "g", "f", "e", "d", "c", "b", "a"} {
		entry := revision
		entry.BackupRef.ContentSizeBytes = MaxProfileTransferBytes
		budget.Profiles[id] = storedProfile{History: []storedProfileRevision{entry}}
	}
	if err := validateProfileLifecycleState(&budget, false); err == nil {
		t.Fatal("oversized persisted history graph was accepted")
	}
	pruneProfileRevisionBudget(&budget)
	if len(budget.Profiles["a"].History) != 0 || len(budget.Profiles["b"].History) != 1 {
		t.Fatal("equal-time eviction did not use stable profile identity order")
	}
	if err := validateProfileLifecycleState(&budget, false); err != nil {
		t.Fatalf("exact 32 MiB metadata budget was rejected: %v", err)
	}
	before, err := json.Marshal(budget)
	if err != nil {
		t.Fatal(err)
	}
	pruneProfileRevisionBudget(&budget)
	after, err := json.Marshal(budget)
	if err != nil || string(before) != string(after) {
		t.Fatal("history at the exact byte budget was unnecessarily evicted")
	}
}

func TestBackupExportSingleEncodingAndRevisionInvalidation(t *testing.T) {
	service := New()
	profile := newLifecycleProfile(t, service, "proxies: []\n# "+strings.Repeat("export", 20000))
	store := service.stateStore()
	req := model.GetProfileRevisionRequest{ProfileID: profile.ID, ExpectedConfigurationRevision: lifecycleForTest(t, service, profile.ID).ConfigurationRevision, MaxChunkBytes: 4096}
	var encodes atomic.Int32
	encode := func(b portableProfileBackup) ([]byte, error) {
		encodes.Add(1)
		return encodePortableProfileBackup(b)
	}
	// Concurrent first readers share the same immutable export.
	errCh := make(chan error, 8)
	for i := 0; i < cap(errCh); i++ {
		go func() {
			chunk, err := store.getProfileRevision(t.Context(), req, encode)
			if err == nil {
				chunk.Chunk[0] = '!'
			}
			errCh <- err
		}()
	}
	for i := 0; i < cap(errCh); i++ {
		if err := <-errCh; err != nil {
			t.Fatal(err)
		}
	}
	var body []byte
	for {
		req.OffsetBytes = uint64(len(body))
		chunk, err := store.getProfileRevision(t.Context(), req, encode)
		if err != nil {
			t.Fatal(err)
		}
		body = append(body, chunk.Chunk...)
		if chunk.Complete {
			if chunk.BackupDescriptor != profileContentDescriptor(string(body)) {
				t.Fatal("chunk digest changed")
			}
			break
		}
	}
	if encodes.Load() != 1 {
		t.Fatalf("encoded %d times", encodes.Load())
	}
	// An unrelated commit leaves the configuration fence equal but changes the export epoch.
	newLifecycleProfile(t, service, "proxies: []\n# other")
	if store.profileExport != nil {
		t.Fatal("committed version retained the old export")
	}
	req.OffsetBytes = 0
	if _, err := store.getProfileRevision(t.Context(), req, encode); err != nil || encodes.Load() != 2 {
		t.Fatal(encodes.Load(), err)
	}
}

func TestBackupExportCommitDuringEncodingRejectsPublication(t *testing.T) {
	service := New()
	profile := newLifecycleProfile(t, service, "proxies: []\n")
	store := service.stateStore()
	req := model.GetProfileRevisionRequest{ProfileID: profile.ID, ExpectedConfigurationRevision: lifecycleForTest(t, service, profile.ID).ConfigurationRevision, MaxChunkBytes: 32}
	entered, release := make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	go func() {
		_, err := store.getProfileRevision(t.Context(), req, func(b portableProfileBackup) ([]byte, error) {
			close(entered)
			<-release
			return encodePortableProfileBackup(b)
		})
		result <- err
	}()
	<-entered
	if !store.mu.TryLock() {
		close(release)
		t.Fatal("store locked during export encoding")
	}
	store.mu.Unlock()
	newLifecycleProfile(t, service, "proxies: []\n# different")
	close(release)
	if err := <-result; !errors.Is(err, ErrProfileConfigurationChanged) || store.profileExport != nil {
		t.Fatal(err)
	}
}
