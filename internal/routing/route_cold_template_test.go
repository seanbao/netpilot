package routing

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func routeColdContext(t testing.TB, graph PathGraph, policy CanonicalPolicySpec, catalog RouteCatalog) RouteColdTemplateContext {
	t.Helper()
	network := rankNetwork(t, graph, policy)
	network.DNSEpoch = 3
	network.AndroidNetworkGeneration = 4
	graphHash, err := PathGraphSHA256(graph)
	if err != nil {
		t.Fatal(err)
	}
	learning, err := NewRoutePlanLearningScope(TargetEvidenceScope{Profile: graph.ProfileIdentity,
		ConfigurationRevision: catalog.Source.ConfigurationRevision, PolicySHA256: network.PolicySHA256,
		PathGraphSHA256: graphHash, NetworkContextID: network.OpaqueID, DNSContextID: RoutePlanDNSContextID(network.OpaqueID, network.DNSEpoch)}, 5)
	if err != nil {
		t.Fatal(err)
	}
	return RouteColdTemplateContext{Graph: graph, Policy: policy, Catalog: catalog, Network: network, LearningScope: *learning, NowUnixMS: 1_000_000}
}

func routeColdFixture(t testing.TB) (RouteColdTemplateBuildInput, RouteColdTemplate) {
	t.Helper()
	graph, policy, catalog := routeCatalogFixture(t)
	policy.FallbackPermissions.AllowHedge = true
	policy.MaxParallelAttempts = 2
	policy.HedgeDelayMS = 80
	ctx := routeColdContext(t, graph, policy, catalog)
	original := *catalog.Rules[0].OriginalPath
	ordered := []BoundPathRef{original}
	for _, path := range policy.AllowedPaths {
		if path != original {
			ordered = append(ordered, path)
		}
	}
	input := RouteColdTemplateBuildInput{Context: ctx, OriginalPath: original, OriginalEligible: true,
		OrderedCandidates: ordered, Generation: 6, ValidUntilUnixMS: ctx.NowUnixMS + 10_000, ReasonCode: RouteColdOriginalPreferred}
	template, err := BuildRouteColdTemplate(input)
	if err != nil {
		t.Fatal(err)
	}
	return input, template
}

func TestRouteColdTemplateRequiresConsistentOriginalPreferenceAndHedge(t *testing.T) {
	input, template := routeColdFixture(t)
	if template.OrderedCandidates[0] != input.OriginalPath || template.IdentitySHA256 == template.CatalogIdentitySHA256 {
		t.Fatal("lost original preference or independent identity")
	}
	encoded, err := CanonicalRouteColdTemplateBytes(template)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte("rule_fingerprint")) || bytes.Contains(encoded, []byte("MATCH")) || bytes.Contains(encoded, []byte("plan_identity")) {
		t.Fatal("cold template claimed an actual rule or existing plan identity")
	}
	parsed, err := ParseCanonicalRouteColdTemplate(encoded)
	if err != nil || !reflect.DeepEqual(template, parsed) {
		t.Fatalf("round trip: %v", err)
	}
	secondary := input.OrderedCandidates[1]
	input.Secondary, input.HedgeDelayMS = &secondary, input.Context.Policy.HedgeDelayMS
	hedged, err := BuildRouteColdTemplate(input)
	if err != nil || *hedged.Secondary != hedged.OrderedCandidates[1] {
		t.Fatalf("consistent hedge: %v", err)
	}
	secondary.Name = "changed-after-build"
	input.OrderedCandidates[0].Name = "changed-after-build"
	if err := ValidateRouteColdTemplate(input.Context, hedged); err != nil {
		t.Fatalf("caller mutation changed template: %v", err)
	}
}

func TestRouteColdTemplateAcceptsRankCalibratedHedgeDelay(t *testing.T) {
	input, _ := routeColdFixture(t)
	prepared, err := PrepareRankContext(input.Context.Graph, input.Context.Policy)
	if err != nil {
		t.Fatal(err)
	}
	health := rankHealth(input.Context.Network.OpaqueID, input.Context.Policy.AllowedPaths, map[string]PathHealth{
		"proxy_group:AUTO": healthyPath(10_000, 170, 190, 1_000_000),
		"direct:":          healthyPath(10_000, 20, 30, 1_000_000),
		"node:standalone":  healthyPath(10_000, 30, 40, 1_000_000),
	})
	plan, err := Rank(RankInput{Prepared: prepared, Network: input.Context.Network, Health: health,
		ColdOriginalPath: &input.OriginalPath, Flow: FlowContext{MatchKey: RouteMatchKey{Kind: RouteMatchKindColdOriginal}},
		PlanGeneration: input.Generation, NowUnixMS: input.Context.NowUnixMS})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Secondary == nil || plan.HedgeDelayMS == input.Context.Policy.HedgeDelayMS {
		t.Fatalf("fixture did not exercise Rank's calibrated delay: %#v", plan)
	}
	input.OrderedCandidates, input.Secondary, input.HedgeDelayMS = plan.OrderedCandidates, plan.Secondary, plan.HedgeDelayMS
	input.ValidUntilUnixMS = plan.ValidUntilUnixMS
	if _, err := BuildRouteColdTemplate(input); err != nil {
		t.Fatalf("rejected exact unified Rank output: %v", err)
	}
}

func TestRouteColdTemplateOriginalUnavailableDoesNotExpandPolicy(t *testing.T) {
	input, _ := routeColdFixture(t)
	// The original group is outside an explicit user candidate collection.
	// Retaining its provenance must not silently add it back to the permission.
	policy := compileRankPolicy(t, input.Context.Graph, "balanced", []model.PathRef{{Type: "direct"}, {Type: "node", Name: "standalone"}})
	policy.AdaptiveScope = AdaptiveScopeAllRules
	input.Context = routeColdContext(t, input.Context.Graph, policy, input.Context.Catalog)
	input.OriginalEligible = false
	input.ReasonCode = RouteColdOriginalUnavailable
	input.OrderedCandidates = append([]BoundPathRef(nil), policy.PreferenceOrder...)
	template, err := BuildRouteColdTemplate(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range template.Candidates {
		if candidate == input.OriginalPath {
			t.Fatal("original preference expanded explicit policy authority")
		}
	}
	input.OriginalEligible, input.ReasonCode = true, RouteColdOriginalPreferred
	input.OrderedCandidates = append([]BoundPathRef{input.OriginalPath}, input.OrderedCandidates...)
	if _, err := BuildRouteColdTemplate(input); err == nil {
		t.Fatal("attempted excluded original")
	}
}

func TestRouteColdTemplateRejectsContradictoryRankOutputs(t *testing.T) {
	tests := map[string]func(*RouteColdTemplateBuildInput){
		"eligible-original-not-first": func(i *RouteColdTemplateBuildInput) {
			i.OrderedCandidates[0], i.OrderedCandidates[1] = i.OrderedCandidates[1], i.OrderedCandidates[0]
		},
		"ineligible-original-attempted": func(i *RouteColdTemplateBuildInput) {
			i.OriginalEligible = false
			i.ReasonCode = RouteColdOriginalUnavailable
		},
		"misleading-reason":   func(i *RouteColdTemplateBuildInput) { i.ReasonCode = RouteColdOriginalUnavailable },
		"invented-hot-reason": func(i *RouteColdTemplateBuildInput) { i.ReasonCode = "target_recovered" },
		"duplicate-attempt": func(i *RouteColdTemplateBuildInput) {
			i.OrderedCandidates = append(i.OrderedCandidates, i.OrderedCandidates[0])
		},
		"group-member-grant": func(i *RouteColdTemplateBuildInput) {
			for _, root := range i.Context.Graph.Roots {
				if root.Path.Type == PathTypeProxyGroup && len(root.Members) > 0 {
					i.OrderedCandidates = append(i.OrderedCandidates, root.Members[0])
					return
				}
			}
			t.Fatal("fixture has no group member")
		},
		"empty-attempts": func(i *RouteColdTemplateBuildInput) { i.OrderedCandidates = nil },
		"attempt-capacity": func(i *RouteColdTemplateBuildInput) {
			i.OrderedCandidates = make([]BoundPathRef, MaxRoutePlanCandidates+1)
		},
		"wrong-secondary": func(i *RouteColdTemplateBuildInput) {
			p := i.OrderedCandidates[2]
			i.Secondary = &p
			i.HedgeDelayMS = i.Context.Policy.HedgeDelayMS
		},
		"delay-without-secondary": func(i *RouteColdTemplateBuildInput) { i.HedgeDelayMS = 80 },
		"out-of-range-hedge-delay": func(i *RouteColdTemplateBuildInput) {
			p := i.OrderedCandidates[1]
			i.Secondary = &p
			i.HedgeDelayMS = MaxPolicyProbeTimeoutMS + 1
		},
		"expired": func(i *RouteColdTemplateBuildInput) { i.ValidUntilUnixMS = i.Context.NowUnixMS },
		"beyond-policy-ttl": func(i *RouteColdTemplateBuildInput) {
			i.ValidUntilUnixMS = i.Context.NowUnixMS + int64(i.Context.Policy.PlanTTLSeconds)*1000 + 1
		},
		"zero-generation": func(i *RouteColdTemplateBuildInput) { i.Generation = 0 },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			input, _ := routeColdFixture(t)
			change(&input)
			if _, err := BuildRouteColdTemplate(input); err == nil {
				t.Fatal("accepted inconsistent cold output")
			}
		})
	}
}

func TestRouteColdTemplateRejectsChangedAcceptedContext(t *testing.T) {
	tests := map[string]func(*RouteColdTemplateContext){
		"network-generation": func(c *RouteColdTemplateContext) { c.Network.Generation++ },
		"dns-epoch":          func(c *RouteColdTemplateContext) { c.Network.DNSEpoch++ },
		"network-identity":   func(c *RouteColdTemplateContext) { c.Network.OpaqueID = "new-context" },
		"scope-clear":        func(c *RouteColdTemplateContext) { c.LearningScope.Epoch++ },
		"configuration": func(c *RouteColdTemplateContext) {
			c.LearningScope.Scope.ConfigurationRevision = routeCatalogTestHash("f")
		},
		"graph-generation": func(c *RouteColdTemplateContext) { c.Graph.Generation++ },
		"expired":          func(c *RouteColdTemplateContext) { c.NowUnixMS += 10_000 },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			input, template := routeColdFixture(t)
			change(&input.Context)
			if err := ValidateRouteColdTemplate(input.Context, template); err == nil {
				t.Fatal("accepted old template under changed context")
			}
		})
	}
	for _, change := range []func(*RouteCatalogSource){
		func(s *RouteCatalogSource) { s.NativeEpoch++ },
		func(s *RouteCatalogSource) { s.RuleRevision = routeCatalogTestHash("f") },
		func(s *RouteCatalogSource) { s.ProxyRevision = routeCatalogTestHash("f") },
		func(s *RouteCatalogSource) { s.ArtifactSHA256 = routeCatalogTestHash("f") },
		func(s *RouteCatalogSource) { s.OwnerEpoch = "rm1:" + strings.Repeat("f", 32) + ":1" },
	} {
		input, template := routeColdFixture(t)
		catalog := input.Context.Catalog
		change(&catalog.Source)
		updated, err := BuildRouteCatalog(RouteCatalogBuildInput{Graph: input.Context.Graph, Source: catalog.Source, RuleObjectCount: catalog.RuleObjectCount, Rules: catalog.Rules, Complete: true})
		if err != nil {
			t.Fatal(err)
		}
		input.Context.Catalog = updated
		if err := ValidateRouteColdTemplate(input.Context, template); err == nil {
			t.Fatal("accepted template from a different publication/owner/artifact")
		}
	}
}

func TestRouteColdTemplateLegacyScopeAndUnavailableOriginalCannotGrant(t *testing.T) {
	for _, scope := range []AdaptiveScope{AdaptiveScopeFallbackOnly, AdaptiveScopeSelectedRules} {
		input, _ := routeColdFixture(t)
		policy := input.Context.Policy
		policy.AdaptiveScope = scope
		input.Context = routeColdContext(t, input.Context.Graph, policy, input.Context.Catalog)
		if _, err := BuildRouteColdTemplate(input); err == nil {
			t.Fatalf("legacy scope %q granted ordinary templates", scope)
		}
	}
	for _, reason := range []string{"disabled", "unknown-dependency", "reject", "managed", "unavailable"} {
		t.Run(reason, func(t *testing.T) {
			input, _ := routeColdFixture(t)
			catalog := input.Context.Catalog
			switch reason {
			case "disabled":
				catalog.Rules[0].Disabled = true
			case "unknown-dependency":
				catalog.Rules[0].Dependencies[0].Available = false
				catalog.Rules[0].Dependencies[0].Revision = ""
			default:
				catalog.Rules[0].Disposition = RouteCatalogDisposition(reason)
				catalog.Rules[0].OriginalPath = nil
			}
			updated, err := BuildRouteCatalog(RouteCatalogBuildInput{Graph: input.Context.Graph, Source: catalog.Source, RuleObjectCount: catalog.RuleObjectCount, Rules: catalog.Rules, Complete: true})
			if err != nil {
				t.Fatal(err)
			}
			input.Context.Catalog = updated
			if _, err := BuildRouteColdTemplate(input); err == nil {
				t.Fatal("unavailable original granted a cold template")
			}
		})
	}
}

func TestRouteColdTemplateParserRejectsRehashedContradictions(t *testing.T) {
	input, template := routeColdFixture(t)
	encoded, _ := CanonicalRouteColdTemplateBytes(template)
	changed := template
	changed.OrderedCandidates = append([]BoundPathRef(nil), template.OrderedCandidates...)
	changed.OrderedCandidates[0], changed.OrderedCandidates[1] = changed.OrderedCandidates[1], changed.OrderedCandidates[0]
	changed.IdentitySHA256, _ = routeColdTemplateContentSHA256(changed)
	rehashed, _ := json.Marshal(changed)
	for i, invalid := range [][]byte{rehashed, append([]byte(`{"unknown":1,`), encoded[1:]...),
		append([]byte(`{"schema_version":1,`), encoded[1:]...), append(bytes.Clone(encoded), []byte(`{}`)...), append([]byte("\n"), encoded...)} {
		if _, err := ParseCanonicalRouteColdTemplate(invalid); err == nil {
			t.Fatalf("accepted invalid template JSON %d", i)
		}
	}
	// Rehashing an apparently well-formed foreign candidate set still cannot
	// satisfy the context's exact policy authority.
	changed = template
	changed.Candidates = append([]BoundPathRef(nil), template.Candidates[1:]...)
	changed.OrderedCandidates = []BoundPathRef{template.OriginalPath}
	changed.IdentitySHA256, _ = routeColdTemplateContentSHA256(changed)
	if err := ValidateRouteColdTemplate(input.Context, changed); err == nil {
		t.Fatal("accepted changed policy candidates with a fresh content hash")
	}
}
