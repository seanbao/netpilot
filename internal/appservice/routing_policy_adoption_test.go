package appservice

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRoutingPolicyAuthorityAdoptionCommitsEveryBundleAndReplaysExactlyOnce(t *testing.T) {
	service := New()
	for index := 0; index < 2; index++ {
		if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
			SourceName: "adopt.yaml",
			Content:    mutationProfileContent(t) + strings.Repeat("\n", index),
		}); err != nil {
			t.Fatalf("save profile %d: %v", index, err)
		}
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list adoption baseline: %v", err)
	}
	legacy := false
	payload := model.AdoptLegacyRoutingPolicyAuthorityRequest{
		ExpectedCatalogStateVersion: baseline.StateVersion,
		LegacySmartRouting:          &legacy,
		LegacyPreferencesGeneration: 7,
		LegacyHostStateVersion: model.HostStateVersion{
			Lineage:    "h1:11111111111111111111111111111111",
			Generation: 9,
		},
	}
	request := mutationRequestForTest(
		t,
		mutationTestNow,
		132001,
		CoreMutationAdoptLegacyRoutingPolicyAuthority,
		payload,
	)
	first := executeMutationForTest(t, service, request, mutationTestNow)
	if first.State != MutationStateCommitted || !first.Terminal {
		t.Fatalf("first adoption = %#v", first)
	}
	result, err := DecodeRoutingPolicyAdoptionResult(first.Result)
	if err != nil || !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(result.AdoptionWitnessSHA256) {
		t.Fatalf("adoption result = %#v error %v", result, err)
	}
	store := service.stateStore()
	store.mu.Lock()
	after := cloneStateFile(store.state)
	afterVersion := store.version
	store.mu.Unlock()
	if after.RoutingPolicyAuthority.Version != 1 ||
		after.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationAdopted ||
		after.RoutingPolicyAuthority.AdoptionWitnessSHA256 != result.AdoptionWitnessSHA256 ||
		after.RoutingPolicyAuthority.AdoptedCoreStateVersion == nil ||
		*after.RoutingPolicyAuthority.AdoptedCoreStateVersion != first.StateVersion {
		t.Fatalf("adopted authority = %#v", after.RoutingPolicyAuthority)
	}
	if len(after.RoutingPolicy) != 2 {
		t.Fatalf("adopted bundle count = %d", len(after.RoutingPolicy))
	}
	for profileID, bundle := range after.RoutingPolicy {
		if bundle.Mode != model.RoutingPolicyModeCustom || bundle.BuiltIn != nil ||
			bundle.DynamicRulesEnabled == nil || *bundle.DynamicRulesEnabled ||
			bundle.Compatibility != model.RoutingPolicyCompatibilityApplicable ||
			bundle.MigrationState != model.RoutingPolicyMigrationAdopted ||
			!regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(bundle.PolicySHA256) ||
			!reflect.DeepEqual(bundle.RuntimePolicy, after.RuntimePolicy[profileID]) {
			t.Fatalf("adopted bundle %q = %#v", profileID, bundle)
		}
	}
	replayed := executeMutationForTest(t, service, request, mutationTestNow.Add(time.Second))
	if !replayed.Replayed || replayed.State != MutationStateCommitted ||
		!reflect.DeepEqual(replayed.Result, first.Result) || replayed.StateVersion != first.StateVersion {
		t.Fatalf("replayed adoption = %#v, want %#v", replayed, first)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.version != afterVersion || !reflect.DeepEqual(store.state.RoutingPolicy, after.RoutingPolicy) {
		t.Fatal("adoption replay changed authoritative state")
	}
}

func TestRoutingPolicyAuthorityAdoptionStaleCatalogRejectsWithoutBusinessChange(t *testing.T) {
	service := New()
	if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "adopt-conflict.yaml",
		Content:    mutationProfileContent(t),
	}); err != nil {
		t.Fatalf("save profile: %v", err)
	}
	store := service.stateStore()
	store.mu.Lock()
	before := cloneStateFile(store.state)
	store.mu.Unlock()
	legacy := true
	request := mutationRequestForTest(t, mutationTestNow, 132002, CoreMutationAdoptLegacyRoutingPolicyAuthority, model.AdoptLegacyRoutingPolicyAuthorityRequest{
		ExpectedCatalogStateVersion: model.StateVersion{Lineage: "s1:" + strings.Repeat("f", 32), Generation: 1},
		LegacySmartRouting:          &legacy,
		LegacyPreferencesGeneration: 1,
		LegacyHostStateVersion:      model.HostStateVersion{Lineage: "h1:" + strings.Repeat("e", 32), Generation: 1},
	})
	outcome := executeMutationForTest(t, service, request, mutationTestNow)
	if outcome.State != MutationStateRejectedTerminal || outcome.ErrorCode != "conflict" {
		t.Fatalf("stale adoption outcome = %#v", outcome)
	}
	store.mu.Lock()
	after := cloneStateFile(store.state)
	store.mu.Unlock()
	if after.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationLegacyHostPreferenceNeeded ||
		!reflect.DeepEqual(after.RoutingPolicy, before.RoutingPolicy) {
		t.Fatalf("stale adoption changed business state: %#v", after.RoutingPolicyAuthority)
	}
}

func TestRoutingPolicyAuthorityAdoptionSurvivesSQLiteRestart(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("create file store: %v", err)
	}
	service := newServiceWithStore(store)
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "adoption-restart.yaml",
		Content:    mutationProfileContent(t),
	})
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list baseline: %v", err)
	}
	legacy := true
	request := mutationRequestForTest(t, mutationTestNow, 132003, CoreMutationAdoptLegacyRoutingPolicyAuthority, model.AdoptLegacyRoutingPolicyAuthorityRequest{
		ExpectedCatalogStateVersion: baseline.StateVersion,
		LegacySmartRouting:          &legacy,
		LegacyPreferencesGeneration: 3,
		LegacyHostStateVersion:      model.HostStateVersion{Lineage: "h1:" + strings.Repeat("d", 32), Generation: 4},
	})
	outcome := executeMutationForTest(t, service, request, mutationTestNow)
	if outcome.State != MutationStateCommitted {
		t.Fatalf("adoption outcome = %#v", outcome)
	}
	store.mu.Lock()
	wantAuthority := store.state.RoutingPolicyAuthority
	wantBundle := model.CloneRoutingPolicyBundle(store.state.RoutingPolicy[profile.ID])
	wantVersion := store.version
	store.mu.Unlock()
	if err := service.Close(); err != nil {
		t.Fatalf("close adopted store: %v", err)
	}

	reopened, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reopen adopted store: %v", err)
	}
	defer newServiceWithStore(reopened).Close()
	if reopened.version != wantVersion ||
		!reflect.DeepEqual(reopened.state.RoutingPolicyAuthority, wantAuthority) ||
		!reflect.DeepEqual(reopened.state.RoutingPolicy[profile.ID], wantBundle) ||
		!reflect.DeepEqual(reopened.state.RuntimePolicy[profile.ID], wantBundle.RuntimePolicy) {
		t.Fatalf("reopened adopted state = version %#v authority %#v bundle %#v", reopened.version, reopened.state.RoutingPolicyAuthority, reopened.state.RoutingPolicy[profile.ID])
	}
}

func TestRoutingPolicyAuthorityAdoptionResumesPersistedReservationAfterRestart(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("create file store: %v", err)
	}
	service := newServiceWithStore(store)
	if _, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "adoption-resume.yaml",
		Content:    mutationProfileContent(t),
	}); err != nil {
		t.Fatalf("save profile: %v", err)
	}
	baseline, err := service.ListProfiles(context.Background())
	if err != nil {
		t.Fatalf("list baseline: %v", err)
	}
	legacy := true
	request := mutationRequestForTest(t, mutationTestNow, 132004, CoreMutationAdoptLegacyRoutingPolicyAuthority, model.AdoptLegacyRoutingPolicyAuthorityRequest{
		ExpectedCatalogStateVersion: baseline.StateVersion,
		LegacySmartRouting:          &legacy,
		LegacyPreferencesGeneration: 8,
		LegacyHostStateVersion:      model.HostStateVersion{Lineage: "h1:" + strings.Repeat("c", 32), Generation: 9},
	})
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	pending, err := service.executeCoreMutationAt(canceled, request, mutationTestNow)
	if err != nil || pending.State != MutationStateReserved || pending.Terminal {
		t.Fatalf("cancelled adoption reservation = %#v error %v", pending, err)
	}
	if err := service.Close(); err != nil {
		t.Fatalf("close reserved store: %v", err)
	}

	reopened, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reopen reserved store: %v", err)
	}
	reopenedService := newServiceWithStore(reopened)
	defer reopenedService.Close()
	resumed, err := reopenedService.resumeCoreMutationAt(
		context.Background(),
		CoreMutationResumeRequest{LogicalID: request.LogicalID},
		mutationTestNow.Add(time.Second),
	)
	if err != nil || resumed.State != MutationStateCommitted || !resumed.Terminal {
		t.Fatalf("resumed adoption = %#v error %v", resumed, err)
	}
	if reopened.state.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationAdopted {
		t.Fatalf("resumed authority = %#v", reopened.state.RoutingPolicyAuthority)
	}
}
