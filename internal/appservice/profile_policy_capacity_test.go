package appservice

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

func capacityProfileYAML(nodes int, rule string) string {
	var content strings.Builder
	content.WriteString("proxies:\n")
	for i := 0; i < nodes; i++ {
		fmt.Fprintf(&content, "  - {name: node-%03d, type: socks5, server: 192.0.2.1, port: 1080}\n", i)
	}
	if rule != "" {
		fmt.Fprintf(&content, "rules:\n  - %s\n", rule)
	}
	return content.String()
}

func TestLargeProfileDefaultPolicyRoundTrips(t *testing.T) {
	for _, tc := range []struct {
		nodes     int
		rule      string
		available int
	}{
		{127, "", 255},
		{128, "", 257},
		{256, "MATCH,DIRECT", 257},
		{300, "MATCH,node-299", 301},
	} {
		t.Run(fmt.Sprint(tc.nodes), func(t *testing.T) {
			service, _ := adoptedRoutingPolicyServiceForTest(t)
			now := time.Now()
			yaml := capacityProfileYAML(tc.nodes, tc.rule)
			cmd, lease := subscriptionImportCommand(t, service, yaml, now)
			id := lifecycleEncodingApplyForTest(t, service, cmd, &lease, 91120)
			config, err := service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: id})
			if err != nil {
				t.Fatal(err)
			}
			if len(config.AvailablePaths) != tc.available || config.RoutingPolicy.BuiltIn == nil ||
				!slices.Equal(config.RuntimePolicy.CandidatePaths, config.AvailablePaths[:min(tc.available, 256)]) ||
				!equalRuntimePolicyExact(config.RuntimePolicy, config.RoutingPolicy.RuntimePolicy) {
				t.Fatal("incorrect catalogue, generated candidate order or desired policy")
			}
			// A two-path preset can still use an explicitly selected outlet
			// from the end of a catalogue larger than the ranking budget.
			tail := config.AvailablePaths[len(config.AvailablePaths)-1]
			result, err := policycatalog.Resolve(config.Profile, model.BuiltInPolicyRef{ID: "direct-first-v1", Version: policycatalog.CurrentBuiltInPolicyModelVersion}, policycatalog.ResolveOptions{SelectedProxyPath: &tail})
			if err != nil || result.Bundle == nil || !slices.Equal(result.Bundle.RuntimePolicy.CandidatePaths, []model.PathRef{{Type: "direct"}, tail}) {
				t.Fatalf("explicit tail selection failed: %v", err)
			}
			if tc.rule == "MATCH,node-299" {
				snapshot, err := BuildRuntimeRoutePlanSnapshot(model.RuntimePathPlanRequest{RuntimeConfig: config, NowUnixMS: now.UnixMilli()})
				if err != nil || snapshot.Snapshot.DefaultEntry.Constraint.OriginalPath.Name != "node-299" {
					t.Fatalf("fallback lost its original outlet outside the candidate window: %v", err)
				}
			}
			config.RuntimePolicy.Enabled = false
			if _, err := PlanRuntimePath(model.RuntimePathPlanRequest{RuntimeConfig: config, Host: "example.test", NowUnixMS: now.UnixMilli()}); err != nil {
				t.Fatal(err)
			}
			body := currentBackupForTest(t, service, id)
			restore := stageLifecycleBody(t, service, body, now, "restore-large")
			restored := lifecycleEncodingApplyForTest(t, service, model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ContentDescriptor: &restore.Descriptor}, &restore, 91121)
			again, err := service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: restored})
			if err != nil || !slices.Equal(again.RuntimePolicy.CandidatePaths, config.RuntimePolicy.CandidatePaths) || service.stateStore().state.Profiles[restored].Content != yaml {
				t.Fatalf("restored catalogue or original YAML changed: %v", err)
			}
		})
	}
}

func TestPreviousLargeDefaultPolicyMigratesAcrossReopenAndBackup(t *testing.T) {
	for _, adopted := range []bool{false, true} {
		t.Run(fmt.Sprintf("adopted=%t", adopted), func(t *testing.T) {
			verifyPreviousLargeDefaultPolicy(t, adopted)
		})
	}
}

func verifyPreviousLargeDefaultPolicy(t *testing.T, adopted bool) {
	t.Helper()
	service, reopen := lifecycleEncodingServiceForTest(t, true)
	profile := newLifecycleProfile(t, service, capacityProfileYAML(128, ""))
	paths := availablePaths(profile)
	store := service.stateStore()
	if adopted {
		enabled := true
		now := time.Now()
		cmd := mutationRequestForTest(t, now, 91123, CoreMutationAdoptLegacyRoutingPolicyAuthority, model.AdoptLegacyRoutingPolicyAuthorityRequest{
			ExpectedCatalogStateVersion: store.version,
			LegacySmartRouting:          &enabled, LegacyPreferencesGeneration: 1,
			LegacyHostStateVersion: model.HostStateVersion{Lineage: "h1:12121212121212121212121212121212", Generation: 1},
		})
		if outcome := executeMutationForTest(t, service, cmd, now); outcome.State != MutationStateCommitted {
			t.Fatalf("adopt: %v", outcome.Error)
		}
	}
	bundle := store.state.RoutingPolicy[profile.ID]
	if adopted {
		resolved, err := policycatalog.Resolve(profile, model.BuiltInPolicyRef{ID: "smart-balanced-v1", Version: policycatalog.CurrentBuiltInPolicyModelVersion}, policycatalog.ResolveOptions{})
		if err != nil || resolved.Bundle == nil {
			t.Fatalf("resolve built-in: %v", err)
		}
		bundle = *resolved.Bundle
		bundle.MigrationState = model.RoutingPolicyMigrationAdopted
	}
	bundle.RuntimePolicy.CandidatePaths = paths
	if adopted {
		var err error
		bundle.PolicySHA256, err = policycatalog.CanonicalPolicySHA256(bundle)
		if err != nil {
			t.Fatal(err)
		}
	}
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		store.state.RuntimePolicy[profile.ID] = cloneRuntimePolicy(bundle.RuntimePolicy)
		store.state.RoutingPolicy[profile.ID] = bundle
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	before := store.version
	oldBackup := currentBackupForTest(t, service, profile.ID)
	service = reopen()
	config, err := service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil || config.StateVersion.Generation != before.Generation+1 || !slices.Equal(config.RuntimePolicy.CandidatePaths, paths[:256]) {
		t.Fatalf("existing default was not upgraded: %v", err)
	}
	if adopted && (config.RoutingPolicy.BuiltIn == nil || config.RoutingPolicy.PolicySHA256 == bundle.PolicySHA256) {
		t.Fatal("upgraded built-in lost provenance or retained its predecessor hash")
	}
	if second := reopen().stateStore().version; second != config.StateVersion {
		t.Fatal("reopening repeated the candidate migration")
	}
	// Restore the bytes exported by the previous behavior, not a fresh post-upgrade backup.
	service, _ = adoptedRoutingPolicyServiceForTest(t)
	lease := stageLifecycleBody(t, service, oldBackup, time.Now(), "old-large-backup")
	id := lifecycleEncodingApplyForTest(t, service, model.ProfileUpdateCommand{Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}, &lease, 91122)
	config, err = service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: id})
	if err != nil || !slices.Equal(config.RuntimePolicy.CandidatePaths, paths[:256]) {
		t.Fatalf("old backup recovery failed: %v", err)
	}

	var altered portableProfileBackup
	if err := json.Unmarshal(oldBackup, &altered); err != nil {
		t.Fatal(err)
	}
	altered.RoutingPolicy.RuntimePolicy.CandidatePaths[256] = model.PathRef{Type: "node", Name: "not-an-original-candidate"}
	bad, err := encodePortableProfileBackup(altered)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodePortableProfileBackup(bad); err == nil {
		t.Fatal("oversized non-default backup accepted")
	}
}

func TestPreviousNodeOnlyBackupPredatingSyntheticGroups(t *testing.T) {
	service := New()
	profile := newLifecycleProfile(t, service, capacityProfileYAML(256, ""))
	backup, err := backupForProfile(service.stateStore().state, profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	profile.ProxyGroups = nil
	old := availablePaths(profile)
	backup.RoutingPolicy.RuntimePolicy.CandidatePaths = old
	body, err := encodePortableProfileBackup(backup)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := decodePortableProfileBackup(body)
	if err != nil || !slices.Equal(restored.RoutingPolicy.RuntimePolicy.CandidatePaths, old[:256]) {
		t.Fatalf("original node-only candidates lost: %v", err)
	}
}
