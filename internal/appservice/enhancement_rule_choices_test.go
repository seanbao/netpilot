package appservice

import (
	"context"
	"reflect"
	"testing"
)

// Trusted-port tests; real native descriptor provenance has its own integration.
func TestEnhancementRuleChoicesCurrentBoundedReadDoesNotCreateConsent(t *testing.T) {
	svc, req, reader, _ := runtimeCatalogTestFixture(t)
	store := svc.stateStore()
	for i := range store.runtimeCatalogAccepted.NativeRules {
		r := &store.runtimeCatalogAccepted.NativeRules[i]
		r.BindingOrdinal, r.RuleKind, r.RuleValue, r.RuleDescriptorKnown = uint32(i), "Domain", "fixture.example", true
	}
	before, version := cloneStateFile(store.state), store.versionLocked()
	read := EnhancementRuleChoicesRequest{ProfileID: req.ProfileID, ExpectedStateVersion: version,
		ExpectedConfigurationRevision: store.runtimeCatalogAccepted.Catalog.Source.ConfigurationRevision,
		CatalogIdentitySHA256:         req.CatalogIdentitySHA256, Offset: 1, Limit: 2}
	page, err := svc.ReadEnhancementRuleChoices(context.Background(), read)
	if err != nil || len(page.Choices) != 2 || page.TotalBindings != 4 || page.NextOffset != 3 || page.Choices[0].BindingOrdinal != 1 ||
		page.Choices[0].OriginalAdapter != "DIRECT" || page.Choices[1].BindingOrdinal != 2 || page.Choices[1].Kind != "Domain" {
		t.Fatalf("actual ordinal/reference page lost: %+v %v", page, err)
	}
	page.Choices[0].Value = "caller mutation"
	again, err := svc.ReadEnhancementRuleChoices(context.Background(), read)
	if err != nil || again.Choices[0].Value != "fixture.example" || !reflect.DeepEqual(before, store.state) || version != store.versionLocked() || len(store.enhancementGrantPreviews) != 0 {
		t.Fatal("read changed native reference/desired consent or created a review capability")
	}
	read.Offset = 4
	empty, err := svc.ReadEnhancementRuleChoices(context.Background(), read)
	if err != nil || len(empty.Choices) != 0 || empty.NextOffset != 4 {
		t.Fatal("terminal page not bounded")
	}
	reader.valid = false
	if _, err := svc.ReadEnhancementRuleChoices(context.Background(), read); err == nil {
		t.Fatal("retired native source read as a current choice")
	}
}

func TestEnhancementRuleChoicesRejectInvalidFenceAndPage(t *testing.T) {
	for _, name := range []string{"zero_limit", "over_limit", "offset", "state", "config", "catalog", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			svc, req, _, _ := runtimeCatalogTestFixture(t)
			store := svc.stateStore()
			read := EnhancementRuleChoicesRequest{ProfileID: req.ProfileID, ExpectedStateVersion: store.versionLocked(),
				ExpectedConfigurationRevision: store.runtimeCatalogAccepted.Catalog.Source.ConfigurationRevision,
				CatalogIdentitySHA256:         req.CatalogIdentitySHA256, Limit: 1}
			ctx := context.Background()
			switch name {
			case "zero_limit":
				read.Limit = 0
			case "over_limit":
				read.Limit = 129
			case "offset":
				read.Offset = 5
			case "state":
				read.ExpectedStateVersion.Generation++
			case "config":
				read.ExpectedConfigurationRevision = "invalid"
			case "catalog":
				read.CatalogIdentitySHA256 = "invalid"
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if _, err := svc.ReadEnhancementRuleChoices(ctx, read); err == nil {
				t.Fatal("invalid fence/page accepted")
			}
		})
	}
}
