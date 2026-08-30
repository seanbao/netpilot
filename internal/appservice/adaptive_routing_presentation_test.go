package appservice

import (
	"context"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestBuiltInV1AdaptiveRoutingMigrationIsExplicitEquivalentAndAtomic(t *testing.T) {
	service, profileID := adoptedRoutingPolicyServiceForTest(t)
	store := service.stateStore()
	store.mu.Lock()
	profile := cloneProfile(store.state.Profiles[profileID].Profile)
	initial := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()

	selectV1 := upsertRuntimePolicyMutationPayload{
		ProfileID: profileID,
		BuiltIn: &selectBuiltInPolicyMutationCommand{
			ExpectedCurrentPolicySHA256:  initial.PolicySHA256,
			ExpectedProfileContentSHA256: profile.ContentSHA256,
			Ref: builtInPolicyMutationRef{
				ID:      "smart-balanced-v1",
				Version: policycatalog.LegacyBuiltInPolicyModelVersion,
			},
		},
	}
	selected := executeMutationForTest(
		t,
		service,
		mutationRequestForTest(t, mutationTestNow, 171001, CoreMutationUpsertRuntimePolicy, selectV1),
		mutationTestNow,
	)
	if selected.State != MutationStateCommitted {
		t.Fatalf("select v1 outcome = %#v", selected)
	}

	legacy, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: profileID},
	)
	if err != nil {
		t.Fatalf("read v1 adaptive routing presentation: %v", err)
	}
	preview := legacy.AdaptiveRoutingMigration
	if legacy.AdaptiveRoutingPolicy == nil || preview == nil ||
		preview.State != model.AdaptiveRoutingMigrationPreviewRequired ||
		preview.SourceModelVersion != policycatalog.LegacyBuiltInPolicyModelVersion ||
		preview.TargetModelVersion != policycatalog.CurrentBuiltInPolicyModelVersion ||
		preview.TargetBuiltIn == nil ||
		preview.TargetBuiltIn.ID != "smart-balanced-v1" ||
		preview.TargetBuiltIn.Version != policycatalog.CurrentBuiltInPolicyModelVersion ||
		!preview.BehaviorEquivalent ||
		preview.CurrentCanonicalPolicySHA256 != legacy.AdaptiveRoutingPolicy.CanonicalPolicySHA256 ||
		preview.TargetCanonicalPolicySHA256 != legacy.AdaptiveRoutingPolicy.CanonicalPolicySHA256 {
		t.Fatalf("v1 migration preview = %#v; policy = %#v", preview, legacy.AdaptiveRoutingPolicy)
	}

	staleUpgrade := selectV1
	staleUpgrade.BuiltIn = &selectBuiltInPolicyMutationCommand{
		ExpectedCurrentPolicySHA256:  initial.PolicySHA256,
		ExpectedProfileContentSHA256: profile.ContentSHA256,
		Ref: builtInPolicyMutationRef{
			ID:      preview.TargetBuiltIn.ID,
			Version: preview.TargetBuiltIn.Version,
		},
	}
	staleOutcome := executeMutationForTest(
		t,
		service,
		mutationRequestForTest(t, mutationTestNow.Add(time.Second), 171002, CoreMutationUpsertRuntimePolicy, staleUpgrade),
		mutationTestNow.Add(time.Second),
	)
	if staleOutcome.State != MutationStateRejectedTerminal || staleOutcome.ErrorCode != "conflict" {
		t.Fatalf("stale migration outcome = %#v", staleOutcome)
	}
	store.mu.Lock()
	afterFailure := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()
	if afterFailure.BuiltIn == nil ||
		afterFailure.BuiltIn.Version != policycatalog.LegacyBuiltInPolicyModelVersion ||
		afterFailure.PolicySHA256 != legacy.RoutingPolicy.PolicySHA256 {
		t.Fatalf("failed migration did not roll back to exact v1 bundle: %#v", afterFailure)
	}

	upgrade := staleUpgrade
	upgrade.BuiltIn = &selectBuiltInPolicyMutationCommand{
		ExpectedCurrentPolicySHA256:  legacy.RoutingPolicy.PolicySHA256,
		ExpectedProfileContentSHA256: profile.ContentSHA256,
		Ref:                          staleUpgrade.BuiltIn.Ref,
	}
	upgraded := executeMutationForTest(
		t,
		service,
		mutationRequestForTest(t, mutationTestNow.Add(2*time.Second), 171003, CoreMutationUpsertRuntimePolicy, upgrade),
		mutationTestNow.Add(2*time.Second),
	)
	if upgraded.State != MutationStateCommitted {
		t.Fatalf("apply migration outcome = %#v", upgraded)
	}
	applied, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: profileID},
	)
	if err != nil {
		t.Fatalf("read applied adaptive routing presentation: %v", err)
	}
	if applied.RoutingPolicy.BuiltIn == nil ||
		applied.RoutingPolicy.BuiltIn.Version != policycatalog.CurrentBuiltInPolicyModelVersion ||
		applied.AdaptiveRoutingMigration == nil ||
		applied.AdaptiveRoutingMigration.State != model.AdaptiveRoutingMigrationApplied ||
		applied.AdaptiveRoutingPolicy == nil ||
		applied.AdaptiveRoutingPolicy.CanonicalPolicySHA256 !=
			legacy.AdaptiveRoutingPolicy.CanonicalPolicySHA256 {
		t.Fatalf("applied migration = %#v", applied)
	}
}

func TestAdaptiveRoutingPresentationCoversCustomAndIncompatibleStates(t *testing.T) {
	service, profileID := adoptedRoutingPolicyServiceForTest(t)
	custom, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: profileID},
	)
	if err != nil {
		t.Fatalf("read custom adaptive routing presentation: %v", err)
	}
	if custom.AdaptiveRoutingPolicy == nil || custom.AdaptiveRoutingMigration == nil ||
		custom.AdaptiveRoutingMigration.State != model.AdaptiveRoutingMigrationNotRequired ||
		custom.AdaptiveRoutingMigration.SourceModelVersion !=
			policycatalog.CurrentBuiltInPolicyModelVersion {
		t.Fatalf("custom adaptive routing presentation = %#v", custom)
	}

	if _, err := populateAdaptiveRoutingPresentation(profileID, nil, custom.RuntimePolicy, nil); err == nil {
		t.Fatal("nil adaptive routing presentation unexpectedly succeeded")
	}
	if _, err := populateAdaptiveRoutingPresentation(profileID, &model.Profile{ID: profileID}, custom.RuntimePolicy, nil); err == nil {
		t.Fatal("invalid Profile adaptive routing summary unexpectedly succeeded")
	}

	graph, err := routing.BuildPathGraph(custom.Profile, runtimeProfileGraphGeneration(custom.Profile.ContentSHA256))
	if err != nil {
		t.Fatal(err)
	}
	current := *custom.AdaptiveRoutingPolicy
	incompatible := model.CloneRoutingPolicyBundle(*custom.RoutingPolicy)
	incompatible.Mode = model.RoutingPolicyModeBuiltIn
	incompatible.BuiltIn = &model.BuiltInPolicyRef{
		ID:      "smart-balanced-v1",
		Version: policycatalog.LegacyBuiltInPolicyModelVersion,
	}
	incompatible.Compatibility = model.RoutingPolicyCompatibilityProfileChanged
	custom.RoutingPolicy = &incompatible
	preview, err := adaptiveRoutingMigrationPreview(custom.Profile, custom.RoutingPolicy, graph, current)
	if err != nil || preview.State != model.AdaptiveRoutingMigrationNotRequired ||
		preview.SourceModelVersion != policycatalog.LegacyBuiltInPolicyModelVersion {
		t.Fatalf("incompatible built-in migration = %#v err=%v", preview, err)
	}

	unknown := model.CloneRoutingPolicyBundle(incompatible)
	unknown.Compatibility = model.RoutingPolicyCompatibilityApplicable
	unknown.BuiltIn = &model.BuiltInPolicyRef{ID: "unknown-v1", Version: 1}
	custom.RoutingPolicy = &unknown
	if _, err := adaptiveRoutingMigrationPreview(custom.Profile, custom.RoutingPolicy, graph, current); err == nil {
		t.Fatal("unknown legacy built-in migration target unexpectedly succeeded")
	}

	var selected model.PathRef
	for _, path := range custom.AvailablePaths {
		if path.Type != "direct" {
			selected = path
			break
		}
	}
	if selected.Type == "" {
		t.Fatal("test Profile has no proxy path")
	}
	legacyPreference, err := policycatalog.Resolve(
		custom.Profile,
		model.BuiltInPolicyRef{
			ID:      "direct-first-v1",
			Version: policycatalog.LegacyBuiltInPolicyModelVersion,
		},
		policycatalog.ResolveOptions{SelectedProxyPath: &selected},
	)
	if err != nil || legacyPreference.Bundle == nil {
		t.Fatalf("resolve legacy preference: %#v err=%v", legacyPreference, err)
	}
	preferenceSummary, err := adaptiveRoutingPolicySummary(
		custom.Profile,
		graph,
		legacyPreference.Bundle.RuntimePolicy,
	)
	if err != nil {
		t.Fatalf("summarize legacy preference: %v", err)
	}
	custom.RuntimePolicy = legacyPreference.Bundle.RuntimePolicy
	custom.RoutingPolicy = legacyPreference.Bundle
	preferencePreview, err := adaptiveRoutingMigrationPreview(custom.Profile, custom.RoutingPolicy, graph, preferenceSummary)
	if err != nil || preferencePreview.SelectedProxyPath == nil ||
		*preferencePreview.SelectedProxyPath != selected ||
		!preferencePreview.BehaviorEquivalent {
		t.Fatalf("preference migration preview = %#v err=%v", preferencePreview, err)
	}
}
