package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestAuthoritativeRoutingPolicyMutationSwitchesBuiltinAndCustomWithCAS(t *testing.T) {
	service, profileID := adoptedRoutingPolicyServiceForTest(t)
	store := service.stateStore()
	store.mu.Lock()
	profile := cloneProfile(store.state.Profiles[profileID].Profile)
	initial := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()

	builtInPayload := upsertRuntimePolicyMutationPayload{
		BuiltIn: &selectBuiltInPolicyMutationCommand{
			ExpectedCurrentPolicySHA256:  initial.PolicySHA256,
			ExpectedProfileContentSHA256: profile.ContentSHA256,
			Ref:                          builtInPolicyMutationRef{ID: "low-latency-v1", Version: 1},
		},
		ProfileID: profileID,
	}
	builtInRequest := mutationRequestForTest(t, mutationTestNow, 111001, CoreMutationUpsertRuntimePolicy, builtInPayload)
	builtInOutcome := executeMutationForTest(t, service, builtInRequest, mutationTestNow)
	if builtInOutcome.State != MutationStateCommitted {
		t.Fatalf("built-in selection outcome = %#v", builtInOutcome)
	}
	store.mu.Lock()
	builtIn := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()
	if builtIn.Mode != model.RoutingPolicyModeBuiltIn || builtIn.BuiltIn == nil ||
		builtIn.BuiltIn.ID != "low-latency-v1" || builtIn.PolicySHA256 == initial.PolicySHA256 ||
		builtIn.RuntimePolicy.Strategy != "latency_first" ||
		!reflect.DeepEqual(builtIn.RuntimePolicy, storeRuntimePolicyForTest(service, profileID)) {
		t.Fatalf("built-in bundle = %#v", builtIn)
	}

	dynamicRules := false
	customPayload := upsertRuntimePolicyMutationPayload{
		Custom: &upsertCustomRoutingPolicyMutationCommand{
			DynamicRulesEnabled:          &dynamicRules,
			ExpectedCurrentPolicySHA256:  builtIn.PolicySHA256,
			ExpectedProfileContentSHA256: profile.ContentSHA256,
			RuntimePolicy: runtimePolicyMutationCommand{
				BandwidthBytes:   262144,
				CacheTTLSeconds:  3600,
				CandidatePaths:   []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
				Enabled:          boolPointerForRoutingPolicyTest(true),
				LogLevel:         "RUNTIME_LOG_LEVEL_DEBUG",
				ProbeExpected:    "204",
				ProbeTimeoutMS:   2500,
				Strategy:         "RUNTIME_STRATEGY_MANUAL_ORDER",
				SuspectThreshold: 4,
			},
		},
		ProfileID: profileID,
	}
	customRequest := mutationRequestForTest(t, mutationTestNow.Add(time.Second), 111002, CoreMutationUpsertRuntimePolicy, customPayload)
	customOutcome := executeMutationForTest(t, service, customRequest, mutationTestNow.Add(time.Second))
	if customOutcome.State != MutationStateCommitted {
		t.Fatalf("custom selection outcome = %#v", customOutcome)
	}
	store.mu.Lock()
	custom := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()
	if custom.Mode != model.RoutingPolicyModeCustom || custom.BuiltIn != nil ||
		custom.DynamicRulesEnabled == nil || *custom.DynamicRulesEnabled ||
		custom.PolicySHA256 == builtIn.PolicySHA256 || custom.RuntimePolicy.ProbeTimeoutMS != 2500 ||
		custom.RuntimePolicy.Strategy != "manual_order" {
		t.Fatalf("custom bundle = %#v", custom)
	}

	stalePayload := builtInPayload
	stalePayload.BuiltIn = &selectBuiltInPolicyMutationCommand{
		ExpectedCurrentPolicySHA256:  builtIn.PolicySHA256,
		ExpectedProfileContentSHA256: profile.ContentSHA256,
		Ref:                          builtInPolicyMutationRef{ID: "stable-v1", Version: 1},
	}
	stale := mutationRequestForTest(t, mutationTestNow.Add(2*time.Second), 111003, CoreMutationUpsertRuntimePolicy, stalePayload)
	staleOutcome := executeMutationForTest(t, service, stale, mutationTestNow.Add(2*time.Second))
	if staleOutcome.State != MutationStateRejectedTerminal || staleOutcome.ErrorCode != "conflict" {
		t.Fatalf("stale selection outcome = %#v", staleOutcome)
	}
	store.mu.Lock()
	afterStale := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profileID])
	store.mu.Unlock()
	if !reflect.DeepEqual(afterStale, custom) {
		t.Fatal("stale routing-policy mutation changed authoritative bundle")
	}
}

func TestFileBackedRoutingPolicySwitchesBuiltinAndCustomAcrossReopen(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("create file-backed routing-policy store: %v", err)
	}
	service := newServiceWithStore(store)
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "file-backed-routing-policy.yaml",
		Content:    mutationProfileContent(t),
	})
	if err != nil {
		t.Fatalf("save file-backed profile: %v", err)
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list file-backed adoption baseline: %v", err)
	}
	legacy := true
	adoption := mutationRequestForTest(
		t,
		mutationTestNow,
		132201,
		CoreMutationAdoptLegacyRoutingPolicyAuthority,
		model.AdoptLegacyRoutingPolicyAuthorityRequest{
			ExpectedCatalogStateVersion: baseline.StateVersion,
			LegacySmartRouting:          &legacy,
			LegacyPreferencesGeneration: 1,
			LegacyHostStateVersion: model.HostStateVersion{
				Lineage:    "h1:34343434343434343434343434343434",
				Generation: 1,
			},
		},
	)
	if outcome := executeMutationForTest(t, service, adoption, mutationTestNow); outcome.State != MutationStateCommitted {
		t.Fatalf("adopt file-backed routing-policy authority: %#v", outcome)
	}
	store.mu.Lock()
	current := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profile.ID])
	store.mu.Unlock()
	builtIn := mutationRequestForTest(
		t,
		mutationTestNow.Add(time.Second),
		111201,
		CoreMutationUpsertRuntimePolicy,
		upsertRuntimePolicyMutationPayload{
			ProfileID: profile.ID,
			BuiltIn: &selectBuiltInPolicyMutationCommand{
				ExpectedCurrentPolicySHA256:  current.PolicySHA256,
				ExpectedProfileContentSHA256: profile.ContentSHA256,
				Ref: builtInPolicyMutationRef{
					ID:      "smart-balanced-v1",
					Version: 1,
				},
			},
		},
	)
	outcome := executeMutationForTest(
		t,
		service,
		builtIn,
		mutationTestNow.Add(time.Second),
	)
	if outcome.State != MutationStateCommitted {
		t.Fatalf("persist built-in routing-policy selection: %#v", outcome)
	}
	if err := service.Close(); err != nil {
		t.Fatalf("close built-in routing-policy store: %v", err)
	}
	reopened, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reopen built-in routing-policy store: %v", err)
	}
	reopenedService := newServiceWithStore(reopened)
	reopenedBundle := reopened.state.RoutingPolicy[profile.ID]
	if reopenedBundle.Mode != model.RoutingPolicyModeBuiltIn ||
		reopenedBundle.BuiltIn == nil ||
		reopenedBundle.BuiltIn.ID != "smart-balanced-v1" ||
		reopenedBundle.PolicySHA256 == current.PolicySHA256 {
		t.Fatalf("reopened built-in routing-policy bundle = %#v", reopenedBundle)
	}
	dynamicRules := false
	custom := mutationRequestForTest(
		t,
		mutationTestNow.Add(2*time.Second),
		111202,
		CoreMutationUpsertRuntimePolicy,
		upsertRuntimePolicyMutationPayload{
			ProfileID: profile.ID,
			Custom: &upsertCustomRoutingPolicyMutationCommand{
				DynamicRulesEnabled:          &dynamicRules,
				ExpectedCurrentPolicySHA256:  reopenedBundle.PolicySHA256,
				ExpectedProfileContentSHA256: profile.ContentSHA256,
				RuntimePolicy: runtimePolicyMutationCommand{
					BandwidthBytes:   262144,
					CacheTTLSeconds:  3600,
					CandidatePaths:   []runtimeMutationPath{{Type: "PATH_TYPE_DIRECT"}},
					Enabled:          boolPointerForRoutingPolicyTest(true),
					LogLevel:         "RUNTIME_LOG_LEVEL_DEBUG",
					ProbeExpected:    "204",
					ProbeTimeoutMS:   2500,
					Strategy:         "RUNTIME_STRATEGY_MANUAL_ORDER",
					SuspectThreshold: 4,
				},
			},
		},
	)
	customOutcome := executeMutationForTest(
		t,
		reopenedService,
		custom,
		mutationTestNow.Add(2*time.Second),
	)
	if customOutcome.State != MutationStateCommitted {
		t.Fatalf("persist custom routing-policy selection: %#v", customOutcome)
	}
	if err := reopenedService.Close(); err != nil {
		t.Fatalf("close custom routing-policy store: %v", err)
	}
	finalStore, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reopen custom routing-policy store: %v", err)
	}
	defer newServiceWithStore(finalStore).Close()
	customBundle := finalStore.state.RoutingPolicy[profile.ID]
	if customBundle.Mode != model.RoutingPolicyModeCustom ||
		customBundle.BuiltIn != nil ||
		customBundle.PolicySHA256 == reopenedBundle.PolicySHA256 ||
		customBundle.DynamicRulesEnabled == nil ||
		*customBundle.DynamicRulesEnabled {
		t.Fatalf("reopened custom routing-policy bundle = %#v", customBundle)
	}
}

func adoptedRoutingPolicyServiceForTest(t *testing.T) (*Service, string) {
	t.Helper()
	service := New()
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "routing-policy.yaml",
		Content:    mutationProfileContent(t),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list adoption baseline: %v", err)
	}
	legacy := true
	adoption := mutationRequestForTest(t, mutationTestNow, 132101, CoreMutationAdoptLegacyRoutingPolicyAuthority, model.AdoptLegacyRoutingPolicyAuthorityRequest{
		ExpectedCatalogStateVersion: baseline.StateVersion,
		LegacySmartRouting:          &legacy,
		LegacyPreferencesGeneration: 1,
		LegacyHostStateVersion:      model.HostStateVersion{Lineage: "h1:12121212121212121212121212121212", Generation: 1},
	})
	if outcome := executeMutationForTest(t, service, adoption, mutationTestNow); outcome.State != MutationStateCommitted {
		t.Fatalf("adopt routing-policy authority: %#v", outcome)
	}
	return service, profile.ID
}

func storeRuntimePolicyForTest(service *Service, profileID string) model.RuntimePolicy {
	store := service.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return cloneRuntimePolicy(store.state.RuntimePolicy[profileID])
}

func boolPointerForRoutingPolicyTest(value bool) *bool { return &value }
