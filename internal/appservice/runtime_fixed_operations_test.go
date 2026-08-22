package appservice

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestRuntimeFixedOperationsPublishOriginalCatalogAndPreservedDesiredControls(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixtureWithPolicy(t, nil, func(svc *Service, profile *model.Profile) {
		upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true,
			CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}, Strategy: "balanced"})
		createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{Enabled: true, Kind: "DOMAIN", Value: "a.example", FixedPath: &model.PathRef{Type: "direct"}})
		createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{Enabled: true, Kind: "MATCH", FixedPath: &model.PathRef{Type: "proxy_group", Name: "AUTO"}})
		createRuleOverlayForTest(t, svc, profile.ID, model.RuleOverlay{Enabled: true, Kind: "DOMAIN", Value: "pending.example", CandidatePaths: []model.PathRef{{Type: "direct"}}})
	})
	before := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	plans := runtimeCatalogTestBuild(t, svc, req)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	execution := plans.BaselineSnapshot.CatalogExecution
	if execution == nil || execution.FixedRouteOperations == nil || execution.AutomaticRoutingState.GrantsAutomaticRouting() ||
		len(plans.ExcludedBindings) != 0 || len(plans.Catalog.Rules) != 4 || len(plans.BaselineSnapshot.Entries) != 0 ||
		plans.Catalog.Rules[3].Disposition != routing.RouteCatalogReject || !reflect.DeepEqual(before.RuleOverlays, config.RuleOverlays) {
		t.Fatal("fixed operations rewrote original catalog, invented an automatic grant or mutated desired records")
	}
	c := execution.FixedRouteOperations
	if len(c.Entries) != 2 || c.Source != plans.Catalog.Source || c.CatalogIdentitySHA256 != plans.CatalogIdentitySHA256 || c.ValidUntilUnixMS != execution.ValidUntilUnixMS {
		t.Fatal("independent fixed collection lost current source/deadline")
	}
	index := 0
	for _, desired := range config.RuleOverlays {
		if !desired.Enabled || desired.FixedPath == nil {
			continue
		}
		entry := c.Entries[index]
		if entry.RecordID != desired.ID || entry.MatchKey != (routing.RouteMatchKey{Kind: desired.Kind, Value: desired.Value}) || entry.Path.Type != routing.PathType(desired.FixedPath.Type) || entry.Path.Name != desired.FixedPath.Name {
			t.Fatalf("fixed record order/identity changed: %#v %#v", desired, entry)
		}
		index++
	}
	if got, err := routing.CanonicalFixedRouteOperationCollectionBytes(*c); err != nil || len(got) == 0 {
		t.Fatalf("actual Core publication is not canonical: %v", err)
	}
	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		t.Fatal(err)
	}
	policy, err := runtimeCanonicalPolicy(config.Profile, graph, config.RuntimePolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	network, err := runtimeRankNetworkContext(config, plans.BaselineSnapshot.PolicySHA256, req.NetworkContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := routing.ValidateRoutePlanSnapshot(graph, policy, network, plans.BaselineSnapshot); err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"source-profile", "source-revision", "overlay-profile"} {
		foreign := *config
		foreign.RuleOverlays = append([]model.RuleOverlay{}, config.RuleOverlays...)
		switch mutation {
		case "source-profile":
			foreign.ProfileID = "foreign"
		case "source-revision":
			foreign.ConfigurationRevision = "sha256:" + string(make([]byte, 64))
		case "overlay-profile":
			for i := range foreign.RuleOverlays {
				if foreign.RuleOverlays[i].FixedPath != nil {
					foreign.RuleOverlays[i].ProfileID = "foreign"
					break
				}
			}
		}
		if _, err := buildRuntimeFixedRouteOperations(&foreign, graph, plans.Catalog, network, execution.ValidUntilUnixMS); err == nil {
			t.Fatalf("%s borrowed fixed instruction", mutation)
		}
	}
}
