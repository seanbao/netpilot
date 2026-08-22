package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func selectSettingsPreviewBuiltInForTest(t *testing.T, service *Service, profileID, policyID string, now time.Time, nonce int) {
	t.Helper()
	store := service.stateStore()
	store.mu.Lock()
	bundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	profile := cloneProfile(store.state.Profiles[profileID].Profile)
	store.mu.Unlock()
	request := mutationRequestForTest(t, now, nonce, CoreMutationUpsertRuntimePolicy, upsertRuntimePolicyMutationPayload{
		ProfileID: profileID,
		BuiltIn: &selectBuiltInPolicyMutationCommand{
			ExpectedCurrentPolicySHA256:  bundle.PolicySHA256,
			ExpectedProfileContentSHA256: profile.ContentSHA256,
			Ref:                          builtInPolicyMutationRef{ID: policyID, Version: 2},
		},
	})
	if outcome := executeMutationForTest(t, service, request, now); outcome.State != MutationStateCommitted {
		t.Fatalf("select preview fixture policy: %s %s", outcome.State, outcome.Error)
	}
}

func assertSettingsPreviewDidNotMutate(t *testing.T, service *Service, before stateFile, version model.StateVersion) {
	t.Helper()
	store := service.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.version != version || !reflect.DeepEqual(before, store.state) {
		t.Fatal("settings preview changed committed configuration or history")
	}
}

func assertSettingsSummaryOmitsForTest(t *testing.T, preview *model.ProfileUpdatePreview, secrets ...string) {
	t.Helper()
	body, err := json.Marshal([]*model.ProfileUpdateSettingsSummary{preview.CurrentSettings, preview.CandidateSettings})
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secrets {
		if bytes.Contains(body, []byte(secret)) {
			t.Fatal("settings summary disclosed a YAML, overlay match, or package fixture")
		}
	}
}

func TestProfileUpdateSettingsPreviewHistoryShowsSameYAMLLatencyToBalanced(t *testing.T) {
	service, id := adoptedRoutingPolicyServiceForTest(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	selectSettingsPreviewBuiltInForTest(t, service, id, "smart-balanced-v1", now, 147001)
	selectSettingsPreviewBuiltInForTest(t, service, id, "low-latency-v1", now.Add(time.Second), 147002)
	lifecycle := lifecycleForTest(t, service, id)
	if len(lifecycle.Revisions) == 0 {
		t.Fatal("policy-only change did not retain the prior revision")
	}
	store := service.stateStore()
	before, version := cloneStateFile(store.state), store.version
	preview, err := service.PreviewProfileUpdate(context.Background(), model.ProfileUpdateCommand{
		ProfileID: &id, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision,
		Kind: model.ProfileUpdateRevision, RevisionID: lifecycle.Revisions[0].RevisionID,
	}, nil, now.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if preview.Profile.ContentSHA256 != before.Profiles[id].Profile.ContentSHA256 || preview.CurrentSettings == nil || preview.CandidateSettings == nil {
		t.Fatal("same-YAML history preview omitted a settings side")
	}
	current, candidate := preview.CurrentSettings.RoutingPolicy, preview.CandidateSettings.RoutingPolicy
	if current.Mode != model.RoutingPolicyModeBuiltIn || current.BuiltIn == nil || current.BuiltIn.ID != "low-latency-v1" || current.BuiltIn.Version != 2 ||
		candidate.Mode != model.RoutingPolicyModeBuiltIn || candidate.BuiltIn == nil || candidate.BuiltIn.ID != "smart-balanced-v1" || candidate.BuiltIn.Version != 2 ||
		current.RuntimePolicy.Strategy != "latency_first" || reflect.DeepEqual(current.RuntimePolicy, candidate.RuntimePolicy) {
		t.Fatal("policy-only history preview did not disclose actual before/after policy settings")
	}
	if current.ProfileID != id || candidate.ProfileID != id || current.DynamicRulesEnabled == nil || candidate.DynamicRulesEnabled == nil ||
		preview.OverlayRulesChanged || preview.AppScopeSelectionChanged || preview.RestoredRuleCount != preview.CandidateSettings.OverlayRuleCount {
		t.Fatal("preview changed unrelated settings or lost policy ownership/presence")
	}
	assertSettingsPreviewDidNotMutate(t, service, before, version)
}

func TestProfileUpdateSettingsPreviewDetectsSameCountChangesWithoutDisclosingTargets(t *testing.T) {
	service := New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	profile := newLifecycleProfile(t, service, "proxies: []\n# yaml-private-preview-fixture\n")
	id, store := profile.ID, service.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveLocked(func() {
		store.state.RuleOverlays[id] = []model.RuleOverlay{runtimeRuleOverlay(*validRuleOverlayMutationCommand("prior.private-preview.invalid"), id, "rule_preview", now)}
		store.state.AppVpnScopes[id] = model.AppVpnScope{Mode: model.AppVpnScopeExclude, PackageNames: []string{"org.preview.privateprior"}}
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	body := currentBackupForTest(t, service, id)
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		rules := store.state.RuleOverlays[id]
		rules[0].Value = "current.private-preview.invalid"
		rules[0].UpdatedAt = now.Add(time.Second).Unix()
		store.state.RuleOverlays[id] = rules
		store.state.AppVpnScopes[id] = model.AppVpnScope{Mode: model.AppVpnScopeExclude, PackageNames: []string{"org.preview.privatecurrent"}}
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	lease := stageLifecycleBody(t, service, body, now, "settings-private-diff")
	command := model.ProfileUpdateCommand{ProfileID: &id, ExpectedConfigurationRevision: lifecycleForTest(t, service, id).ConfigurationRevision,
		Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}
	before, version := cloneStateFile(store.state), store.version
	preview, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now)
	if err != nil {
		t.Fatal(err)
	}
	if preview.CurrentSettings == nil || preview.CandidateSettings == nil || !preview.OverlayRulesChanged || !preview.AppScopeSelectionChanged {
		t.Fatal("same-count match/package changes were hidden")
	}
	for _, summary := range []*model.ProfileUpdateSettingsSummary{preview.CurrentSettings, preview.CandidateSettings} {
		if summary.OverlayRuleCount != 1 || summary.AppScopeMode != model.AppVpnScopeExclude || summary.AppScopePackageCount != 1 {
			t.Fatal("bounded settings counts or effective app mode differ")
		}
	}
	assertSettingsSummaryOmitsForTest(t, preview, "yaml-private-preview-fixture", "prior.private-preview.invalid", "current.private-preview.invalid", "org.preview.privateprior", "org.preview.privatecurrent")
	assertSettingsPreviewDidNotMutate(t, service, before, version)

	// Restoring the exact current backup has present false markers, including
	// when JSON round-trip changes the representation of empty slices.
	currentBody := currentBackupForTest(t, service, id)
	currentLease := stageLifecycleBody(t, service, currentBody, now, "settings-identical")
	command.ContentDescriptor = &currentLease.Descriptor
	unchanged, err := service.PreviewProfileUpdate(context.Background(), command, &currentLease, now)
	if err != nil || unchanged == nil || unchanged.OverlayRulesChanged || unchanged.AppScopeSelectionChanged {
		t.Fatal("unchanged settings were reported as changed")
	}

	// Restore-as-new has no old side and must not compare a newly generated
	// owner/hash with the original owner, nor imply applied runtime state.
	created, err := service.PreviewProfileUpdate(context.Background(), model.ProfileUpdateCommand{
		Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor,
	}, &lease, now)
	if err != nil || created == nil || created.CurrentSettings != nil || created.CandidateSettings == nil || created.Profile.ID == id ||
		created.CandidateSettings.RoutingPolicy.ProfileID != created.Profile.ID || created.CandidateSettings.RoutingPolicy.RuntimePolicy.ProfileID != created.Profile.ID ||
		created.OverlayRulesChanged || created.AppScopeSelectionChanged || created.CandidateSettings.OverlayRuleCount != 1 {
		t.Fatal("restore-as-new settings review lost the candidate owner or invented a prior side")
	}
	assertSettingsSummaryOmitsForTest(t, created, "prior.private-preview.invalid", "org.preview.privateprior", "yaml-private-preview-fixture")
	assertSettingsPreviewDidNotMutate(t, service, before, version)
}

func TestProfileUpdateSettingsPreviewUsesImportedYAMLScopeWithoutOverride(t *testing.T) {
	service := New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	profile := newLifecycleProfile(t, service, "proxies: []\ntun:\n  exclude-package: [org.preview.importedprivate]\n")
	id, store := profile.ID, service.stateStore()
	body := currentBackupForTest(t, service, id)
	backup, err := decodePortableProfileBackup(body)
	if err != nil || backup.AppScope != nil {
		t.Fatal("fixture must retain imported scope without an explicit override")
	}
	lease := stageLifecycleBody(t, service, body, now, "settings-imported-scope")
	command := model.ProfileUpdateCommand{ProfileID: &id, Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor,
		ExpectedConfigurationRevision: lifecycleForTest(t, service, id).ConfigurationRevision}
	preview, err := service.PreviewProfileUpdate(context.Background(), command, &lease, now)
	if err != nil || preview == nil || preview.CurrentSettings.AppScopeMode != model.AppVpnScopeExclude ||
		preview.CandidateSettings.AppScopeMode != model.AppVpnScopeExclude || preview.CandidateSettings.AppScopePackageCount != 1 || preview.AppScopeSelectionChanged {
		t.Fatal("missing override broadened an imported app selection to all applications")
	}
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		store.state.AppVpnScopes[id] = model.AppVpnScope{Mode: model.AppVpnScopeExclude, PackageNames: []string{"org.preview.overrideprivate"}}
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	command.ExpectedConfigurationRevision = lifecycleForTest(t, service, id).ConfigurationRevision
	preview, err = service.PreviewProfileUpdate(context.Background(), command, &lease, now)
	if err != nil || preview == nil || !preview.AppScopeSelectionChanged || preview.CurrentSettings.AppScopePackageCount != 1 || preview.CandidateSettings.AppScopePackageCount != 1 {
		t.Fatal("restoring imported selection from a same-count override was not disclosed")
	}
	assertSettingsSummaryOmitsForTest(t, preview, "org.preview.importedprivate", "org.preview.overrideprivate")
}

func TestProfileUpdateSettingsOverlayComparisonIgnoresOwnerAndTimeButRetainsOrder(t *testing.T) {
	left := []model.RuleOverlay{{ID: "first", ProfileID: "prior", Kind: "domain", Value: "first.invalid", CreatedAt: 1, UpdatedAt: 2},
		{ID: "second", ProfileID: "prior", Kind: "domain", Value: "second.invalid"}}
	right := cloneStateRuleOverlays(left)
	for i := range right {
		right[i].ProfileID = "restored"
		right[i].CreatedAt, right[i].UpdatedAt = 100, 200
		right[i].CandidatePaths = []model.PathRef{}
	}
	if !profileUpdateOverlayDesiredEqual(left, right) || !profileUpdateOverlayDesiredEqual(nil, []model.RuleOverlay{}) {
		t.Fatal("owner/time or empty representation was mistaken for a desired rule change")
	}
	right[0], right[1] = right[1], right[0]
	if profileUpdateOverlayDesiredEqual(left, right) {
		t.Fatal("same-count rule reordering was ignored")
	}
}

func TestProfileUpdateSettingsPreviewPreservesCustomDisabledDesiredPolicy(t *testing.T) {
	service, id := adoptedRoutingPolicyServiceForTest(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	store := service.stateStore()
	bundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[id])
	profile := cloneProfile(store.state.Profiles[id].Profile)
	dynamicRules, enabled := false, false
	request := mutationRequestForTest(t, now, 147003, CoreMutationUpsertRuntimePolicy, upsertRuntimePolicyMutationPayload{
		ProfileID: id,
		Custom: &upsertCustomRoutingPolicyMutationCommand{
			DynamicRulesEnabled:          &dynamicRules,
			ExpectedCurrentPolicySHA256:  bundle.PolicySHA256,
			ExpectedProfileContentSHA256: profile.ContentSHA256,
			RuntimePolicy: runtimePolicyMutationCommand{
				Enabled: &enabled, CandidatePaths: []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
				Strategy: "RUNTIME_STRATEGY_MANUAL_ORDER", LogLevel: "RUNTIME_LOG_LEVEL_DEBUG",
				CacheTTLSeconds: 3600, SuspectThreshold: 4, ProbeTimeoutMS: 2500,
				ProbeExpected: "204", BandwidthBytes: 262144,
			},
		},
	})
	if outcome := executeMutationForTest(t, service, request, now); outcome.State != MutationStateCommitted {
		t.Fatalf("custom fixture: %s %s", outcome.State, outcome.Error)
	}
	lease := stageLifecycleBody(t, service, []byte(store.state.Profiles[id].Content), now, "settings-custom-disabled")
	before, version := cloneStateFile(store.state), store.version
	preview, err := service.PreviewProfileUpdate(context.Background(), model.ProfileUpdateCommand{
		ProfileID: &id, Kind: model.ProfileUpdateYAML, ContentDescriptor: &lease.Descriptor,
		ExpectedConfigurationRevision: lifecycleForTest(t, service, id).ConfigurationRevision,
	}, &lease, now)
	if err != nil || preview == nil || preview.CurrentSettings == nil || preview.CandidateSettings == nil {
		t.Fatal("inactive custom policy preview is unavailable")
	}
	for _, summary := range []*model.ProfileUpdateSettingsSummary{preview.CurrentSettings, preview.CandidateSettings} {
		policy := summary.RoutingPolicy
		if policy.Mode != model.RoutingPolicyModeCustom || policy.BuiltIn != nil || policy.DynamicRulesEnabled == nil || *policy.DynamicRulesEnabled ||
			policy.RuntimePolicy.Enabled || policy.RuntimePolicy.Strategy != "manual_order" || policy.RuntimePolicy.CacheTTLSeconds != 3600 ||
			policy.RuntimePolicy.ProbeTimeoutMS != 2500 || policy.RuntimePolicy.SuspectThreshold != 4 || policy.RuntimePolicy.ProbeExpected != "204" ||
			policy.RuntimePolicy.BandwidthBytes != 262144 || summary.AppScopeMode != model.AppVpnScopeAll || summary.AppScopePackageCount != 0 {
			t.Fatal("disabled/custom desired settings were defaulted, activated, or omitted")
		}
	}
	if preview.OverlayRulesChanged || preview.AppScopeSelectionChanged {
		t.Fatal("unchanged desired rules/scope marked changed")
	}
	assertSettingsPreviewDidNotMutate(t, service, before, version)
}
