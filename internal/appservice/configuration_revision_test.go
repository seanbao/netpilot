package appservice

import (
	"context"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func configurationRevisionProfile(t *testing.T, svc *Service) *model.Profile {
	t.Helper()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "revision.yaml", Content: mutationProfileContent(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	return profile
}

func TestConfigurationRevisionSurvivesTelemetryAndUnrelatedProfile(t *testing.T) {
	svc := New()
	profile := configurationRevisionProfile(t, svc)
	before := runtimeConfigForMutationTest(t, svc, profile.ID)
	if !validConfigurationRevision(before.ConfigurationRevision) {
		t.Fatalf("invalid revision %q", before.ConfigurationRevision)
	}
	store := svc.stateStore()
	store.mu.Lock()
	err := store.mutateAndSaveRuntimeLocked(func() {
		store.state.Observations[profile.ID] = append(store.state.Observations[profile.ID], model.RuntimeObservation{
			ID: "runtime-only", ProfileID: profile.ID, Host: "example.com",
		})
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "other.yaml", Content: mutationProfileContent(t) + "\n# another configuration\n",
	}); err != nil {
		t.Fatal(err)
	}
	after := runtimeConfigForMutationTest(t, svc, profile.ID)
	if after.StateVersion == before.StateVersion || after.ConfigurationRevision != before.ConfigurationRevision {
		t.Fatalf("runtime changed editing baseline: before=%+v after=%+v", before.StateVersion, after.StateVersion)
	}
	committed := executeRuntimeMutationCommandForTest(t, svc, CoreMutationUpsertRuleOverlay,
		upsertRuleOverlayMutationPayload{
			ProfileID: profile.ID, ExpectedConfigurationRevision: before.ConfigurationRevision,
			Create: validRuleOverlayMutationCommand("reviewed.example"),
		})
	if committed.State != MutationStateCommitted {
		t.Fatalf("reviewed rule was invalidated by telemetry: %+v", committed)
	}
	if current := runtimeConfigForMutationTest(t, svc, profile.ID); current.ConfigurationRevision == before.ConfigurationRevision {
		t.Fatal("rule change failed to advance content revision")
	}
}

func TestConfigurationRevisionRejectsRuleChangedAfterReview(t *testing.T) {
	svc := New()
	profile := configurationRevisionProfile(t, svc)
	before := runtimeConfigForMutationTest(t, svc, profile.ID)
	created := executeRuntimeMutationCommandForTest(t, svc, CoreMutationUpsertRuleOverlay,
		upsertRuleOverlayMutationPayload{ProfileID: profile.ID, Create: validRuleOverlayMutationCommand("newer.example")})
	if created.State != MutationStateCommitted {
		t.Fatal(created)
	}
	after := runtimeConfigForMutationTest(t, svc, profile.ID)
	for _, operation := range []CoreMutationOperation{CoreMutationUpsertRuleOverlay, CoreMutationDeleteRuleOverlay} {
		var payload any = upsertRuleOverlayMutationPayload{
			ProfileID: profile.ID, ExpectedConfigurationRevision: before.ConfigurationRevision,
			Create: validRuleOverlayMutationCommand("stale.example"),
		}
		if operation == CoreMutationDeleteRuleOverlay {
			payload = deleteRuleOverlayMutationPayload{
				ProfileID: profile.ID, RuleID: after.RuleOverlays[0].ID,
				ExpectedConfigurationRevision: before.ConfigurationRevision,
			}
		}
		outcome := executeRuntimeMutationCommandForTest(t, svc, operation, payload)
		if outcome.State != MutationStateRejectedTerminal || outcome.ErrorCode != "conflict" {
			t.Fatalf("stale %s was not rejected: %+v", operation, outcome)
		}
	}
	current := runtimeConfigForMutationTest(t, svc, profile.ID)
	if current.ConfigurationRevision != after.ConfigurationRevision || len(current.RuleOverlays) != 1 {
		t.Fatal("stale rule operation changed current configuration")
	}
}

func TestConfigurationRevisionIncludesLineageAndPolicy(t *testing.T) {
	svc := New()
	profile := configurationRevisionProfile(t, svc)
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	before, err := profileConfigurationRevision(store.state, profile.ID, store.version.Lineage)
	if err != nil {
		t.Fatal(err)
	}
	other, err := profileConfigurationRevision(store.state, profile.ID, "new-lineage")
	if err != nil || other == before {
		t.Fatal("different lineage reused draft authority")
	}
	policy := store.state.RuntimePolicy[profile.ID]
	policy.Enabled = !policy.Enabled
	store.state.RuntimePolicy[profile.ID] = policy
	changed, err := profileConfigurationRevision(store.state, profile.ID, store.version.Lineage)
	if err != nil || changed == before {
		t.Fatal("policy change reused draft authority")
	}
}
