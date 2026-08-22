package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// Actual Core plan and consent APIs with the existing trusted-reader fixture;
// these do not stand in for the Native current-owner check in the controller.
func scopedRenewalPlanFixture(t *testing.T) (*Service, RuntimeEnhancementExecutionCollectionBinding, RuntimeEnhancementExecutionCollectionRequest, *enhancementCollectionValidationReader, time.Time) {
	t.Helper()
	svc, q, base, now := enhancementCollectionTwoScopes(t)
	reader := &enhancementCollectionValidationReader{enhancementExecutionTestReader: base}
	svc.stateStore().runtimeCatalogAccepted.Reader = reader
	now = now.Add(5 * time.Millisecond)
	prior := enhancementCollectionRequest(t, svc, q.ProfileID)
	core, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), prior, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	return svc, core.Binding(), prior, reader, now
}

func TestScopedExecutionRenewalPlansReadRealRetainedPlansWithoutAdmitOrConsent(t *testing.T) {
	svc, binding, prior, reader, now := scopedRenewalPlanFixture(t)
	store := svc.stateStore()
	accepted, grants, refreshes := store.runtimeCatalogAccepted, store.state.EnhancementGrants, reader.refreshes
	got, err := svc.readRuntimeScopedEnhancementRenewalPlans(t.Context(), binding, prior, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if got.ProfileID != binding.ProfileID || got.ExpectedConfigurationRevision != binding.ConfigurationRevision ||
		got.CatalogIdentitySHA256 != binding.CatalogIdentitySHA256 || got.ExpectedStateVersion != store.versionLocked() ||
		got.ExpectedStateVersion.Lineage != prior.ExpectedStateVersion.Lineage || got.ExpectedStateVersion.Generation < prior.ExpectedStateVersion.Generation ||
		got.NetworkContext == prior.NetworkContext || !reflect.DeepEqual(got.NetworkContext, prior.NetworkContext) ||
		store.runtimeCatalogAccepted != accepted || reader.refreshes != refreshes || !reflect.DeepEqual(store.state.EnhancementGrants, grants) {
		t.Fatal("retained planning fabricated a result, retained caller network, admitted, refreshed metadata or changed grants", err)
	}
	old := got.NetworkContext.DNSEpoch
	prior.NetworkContext.DNSEpoch++
	if got.NetworkContext.DNSEpoch != old {
		t.Fatal("caller mutation altered trusted planning input")
	}
}

func TestScopedExecutionRenewalPlansRejectWrongOwnerSourceRequestAndExpiredDeadline(t *testing.T) {
	for _, scenario := range []string{"profile", "content", "configuration", "catalog", "catalog-capture", "publication", "prior-config", "prior-catalog", "prior-lineage", "prior-future", "network-missing", "parent-source", "accepted-missing", "reader-nil", "expired", "rollback", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			svc, binding, prior, reader, now := scopedRenewalPlanFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch scenario {
			case "profile":
				binding.ProfileID = "foreign"
			case "content":
				binding.ProfileContentSHA256 = "foreign"
			case "configuration":
				binding.ConfigurationRevision = "foreign"
			case "catalog":
				binding.CatalogIdentitySHA256 = "foreign"
			case "catalog-capture":
				binding.CatalogCaptureID = "foreign"
			case "publication":
				binding.Publication.NativeEpoch++
			case "prior-config":
				prior.ExpectedConfigurationRevision = "foreign"
			case "prior-catalog":
				prior.CatalogIdentitySHA256 = "foreign"
			case "prior-lineage":
				prior.ExpectedStateVersion.Lineage = "foreign"
			case "prior-future":
				prior.ExpectedStateVersion.Generation = binding.SourceStateVersion.Generation + 1
			case "network-missing":
				prior.NetworkContext = nil
			case "parent-source":
				reader.valid = false
			case "accepted-missing":
				svc.stateStore().runtimeCatalogAccepted = nil
			case "reader-nil":
				svc.stateStore().runtimeCatalogAccepted.Reader = (*enhancementCollectionValidationReader)(nil)
			case "expired":
				now = time.UnixMilli(binding.ValidUntilUnixMS)
			case "rollback":
				now = time.UnixMilli(binding.IssuedAtUnixMS - 1)
			case "cancelled":
				cancel()
			}
			got, err := svc.readRuntimeScopedEnhancementRenewalPlans(ctx, binding, prior, func() time.Time { return now })
			if err == nil || got.ProfileID != "" {
				t.Fatal("unknown/stale source returned a renewal plan", scenario, got)
			}
		})
	}
}

func TestScopedExecutionRenewalPlansRejectConcurrentAcceptedReplacementCancellationAndClockRollback(t *testing.T) {
	for _, scenario := range []string{"accepted-replaced", "publication-changed", "cancelled", "clock-rollback"} {
		t.Run(scenario, func(t *testing.T) {
			svc, binding, prior, reader, now := scopedRenewalPlanFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			applied := false
			reader.validation = func(context.Context) error {
				if !applied {
					applied = true
					switch scenario {
					case "accepted-replaced":
						copied := *svc.stateStore().runtimeCatalogAccepted
						svc.stateStore().runtimeCatalogAccepted = &copied
					case "publication-changed":
						svc.stateStore().runtimeCatalogAccepted.Publication.NativeEpoch++
					case "cancelled":
						cancel()
					case "clock-rollback":
						now = now.Add(-time.Second)
					}
				}
				return nil
			}
			got, err := svc.readRuntimeScopedEnhancementRenewalPlans(ctx, binding, prior, func() time.Time { return now })
			if err == nil || got.ProfileID != "" || !applied {
				t.Fatal("changed custody/context/clock returned a renewal plan", scenario, got, err)
			}
		})
	}
}
