package appservice

import (
	"fmt"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

// Use the same unmodified built-in version as the physical default-policy run,
// including its resolved candidates, through the real Core mutation boundary.
func runtimeCatalogDefaultTransferFixture(t *testing.T) (*Service, RuntimeCatalogPlanRequest, *runtimeCatalogTestReader, RuntimeCatalogAdmissionRequest) {
	t.Helper()
	return runtimeCatalogTestFixtureWithPolicy(t, nil, func(svc *Service, profile *model.Profile) {
		legacy := true
		adopt := mutationRequestForTest(t, mutationTestNow, 160101, CoreMutationAdoptLegacyRoutingPolicyAuthority, model.AdoptLegacyRoutingPolicyAuthorityRequest{
			ExpectedCatalogStateVersion: svc.stateStore().versionLocked(), LegacySmartRouting: &legacy, LegacyPreferencesGeneration: 1,
			LegacyHostStateVersion: model.HostStateVersion{Lineage: "h1:12121212121212121212121212121212", Generation: 1},
		})
		if got := executeMutationForTest(t, svc, adopt, mutationTestNow); got.State != MutationStateCommitted {
			t.Fatal("adoption failed", got)
		}
		initial := svc.stateStore().state.RoutingPolicy[profile.ID]
		selectDefault := mutationRequestForTest(t, mutationTestNow, 160102, CoreMutationUpsertRuntimePolicy, upsertRuntimePolicyMutationPayload{
			ProfileID: profile.ID, BuiltIn: &selectBuiltInPolicyMutationCommand{ExpectedCurrentPolicySHA256: initial.PolicySHA256,
				ExpectedProfileContentSHA256: profile.ContentSHA256, Ref: builtInPolicyMutationRef{ID: "smart-balanced-v1", Version: 2}},
		})
		if got := executeMutationForTest(t, svc, selectDefault, mutationTestNow); got.State != MutationStateCommitted {
			t.Fatal("default selection failed", got)
		}
		bundle := svc.stateStore().state.RoutingPolicy[profile.ID]
		if bundle.Mode != model.RoutingPolicyModeBuiltIn || bundle.BuiltIn == nil || *bundle.BuiltIn != (model.BuiltInPolicyRef{ID: "smart-balanced-v1", Version: 2}) {
			t.Fatal("fixture is not the unchanged built-in default")
		}
	})
}

// Reproduce the physical 4042 counterexample at the production Core seam:
// a real-shaped transfer qualifies inside a ten-second hosts lease, then the
// next plan is requested after that lease expires. No health is fabricated.
func TestTransferCollectionSurvivesShortDNSLeaseWithoutEarlyPromotion(t *testing.T) {
	currentScopedShortDNSCollectionThresholds(t)
}

func TestTransferShortDNSLeaseStillAllowsCompletedComparison(t *testing.T) {
	currentScopedShortDNSCompleteComparison(t)
}

func shortLeaseTransferEvent(t *testing.T, plans RuntimeCatalogPlanResult, row uint32, host, path, prefix string, n int, now int64) RuntimeTargetEvent {
	t.Helper()
	event := runtimeCatalogTestEvent(t, plans, row, host, path, strings.Repeat(prefix, 32)+fmt.Sprintf(":%d", n+1), "returned_connection", now)
	event.HostSource, event.HostConfidence, event.DNSValidUntilUnixMS = "hosts", "corroborated", now+10_000
	event.OriginalIP, event.DestinationIP = "198.51.100.1", "198.51.100.1"
	event.AdapterChain = []string{"DIRECT"}
	if path == "AUTO" {
		event.ActualAdapter, event.AdapterChain = "node-a", []string{"node-a", "AUTO"}
	}
	return event
}

// Android4043 admitted one trial stream whose download exceeded the trial's
// lifetime. With no comparison, the next ordinary plan promoted DIRECT anyway.
// Expiry must end the allowance without bypassing the incomplete comparison.
func TestExpiredIncompleteTransferTrialKeepsBaselineWithoutNewAllowance(t *testing.T) {
	currentScopedShortDNSExpiredIncomplete(t)
}
