package routing

import (
	"bytes"
	"reflect"
	"testing"
)

func routeTemplateBindingFixture(t testing.TB) (RouteColdTemplateContext, RouteColdTemplate, RuleConstraint, RouteTemplateBinding) {
	t.Helper()
	input, template := routeColdFixture(t)
	rule := input.Context.Catalog.Rules[0]
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{Graph: input.Context.Graph, Policy: input.Context.Policy,
		Evidence: RuleResolutionEvidence{Kind: rule.ResolutionKind, MatchedRuleFingerprint: rule.RuleFingerprint, OriginalPath: *rule.OriginalPath}})
	if err != nil {
		t.Fatal(err)
	}
	index := rule.RuleIndex
	binding := RouteTemplateBinding{TemplateIdentitySHA256: template.IdentitySHA256, CatalogIdentitySHA256: template.CatalogIdentitySHA256,
		RuleSpace: rule.RuleSpace, RuleIndex: &index, RuleFingerprint: rule.RuleFingerprint, OriginalPath: *rule.OriginalPath}
	return input.Context, template, constraint, binding
}

func TestRouteTemplateBindingRequiresActualRuleAndCoreConstraint(t *testing.T) {
	ctx, template, constraint, binding := routeTemplateBindingFixture(t)
	if err := ValidateRouteTemplateBinding(ctx, template, constraint, binding); err != nil {
		t.Fatal(err)
	}
	// The native fingerprint can repeat for identical rules. A consumer lacking
	// an index still needs the exact space, fingerprint and original path facts.
	binding.RuleIndex = nil
	if err := ValidateRouteTemplateBinding(ctx, template, constraint, binding); err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(*RuleConstraint, *RouteTemplateBinding){
		"wrong-template": func(_ *RuleConstraint, b *RouteTemplateBinding) { b.TemplateIdentitySHA256 = routeCatalogTestHash("a") },
		"wrong-catalog":  func(_ *RuleConstraint, b *RouteTemplateBinding) { b.CatalogIdentitySHA256 = routeCatalogTestHash("a") },
		"wrong-space":    func(_ *RuleConstraint, b *RouteTemplateBinding) { b.RuleSpace = "sub:下载" },
		"wrong-index":    func(_ *RuleConstraint, b *RouteTemplateBinding) { n := uint32(1); b.RuleIndex = &n },
		"invented-fingerprint": func(c *RuleConstraint, b *RouteTemplateBinding) {
			b.RuleFingerprint = routeCatalogTestHash("9")
			c.MatchedRuleFingerprint = b.RuleFingerprint
		},
		"borrow-match": func(c *RuleConstraint, b *RouteTemplateBinding) {
			b.RuleFingerprint = routeCatalogTestHash("2")
			c.MatchedRuleFingerprint = b.RuleFingerprint
		},
		"borrow-reject": func(c *RuleConstraint, b *RouteTemplateBinding) {
			b.RuleFingerprint = routeCatalogTestHash("6")
			c.MatchedRuleFingerprint = b.RuleFingerprint
		},
		"different-original":   func(_ *RuleConstraint, b *RouteTemplateBinding) { b.OriginalPath = ctx.Policy.AllowedPaths[0] },
		"different-constraint": func(c *RuleConstraint, _ *RouteTemplateBinding) { c.MatchedRuleFingerprint = routeCatalogTestHash("9") },
		"user-lock": func(c *RuleConstraint, _ *RouteTemplateBinding) {
			c.Class, c.Source = RuleConstraintFixed, RuleConstraintSourceFixedOverlay
			c.AllowedPaths = []BoundPathRef{c.OriginalPath}
		},
		"selected-subset": func(c *RuleConstraint, _ *RouteTemplateBinding) {
			c.Source = RuleConstraintSourceSelectedRule
			c.AllowedPaths = []BoundPathRef{c.OriginalPath}
		},
		"selected-forbid": func(c *RuleConstraint, _ *RouteTemplateBinding) {
			c.Source = RuleConstraintSourceSelectedRule
			c.ForbiddenPaths = []BoundPathRef{ctx.Policy.AllowedPaths[0]}
		},
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, template, constraint, binding := routeTemplateBindingFixture(t)
			change(&constraint, &binding)
			if err := ValidateRouteTemplateBinding(ctx, template, constraint, binding); err == nil {
				t.Fatal("accepted unauthorized actual binding")
			}
		})
	}
}

func TestRouteTemplateBindingIncludesSubRuleAndFallbackWithoutRewritingFingerprint(t *testing.T) {
	for _, position := range []int{1, 3} { // actual MATCH and direct sub-table row
		input, _ := routeColdFixture(t)
		rule := input.Context.Catalog.Rules[position]
		input.OriginalPath = *rule.OriginalPath
		input.OrderedCandidates = []BoundPathRef{input.OriginalPath}
		template, err := BuildRouteColdTemplate(input)
		if err != nil {
			t.Fatal(err)
		}
		constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{Graph: input.Context.Graph, Policy: input.Context.Policy,
			Evidence: RuleResolutionEvidence{Kind: rule.ResolutionKind, OriginalPath: *rule.OriginalPath, MatchedRuleFingerprint: rule.RuleFingerprint}})
		if err != nil {
			t.Fatal(err)
		}
		binding := RouteTemplateBinding{TemplateIdentitySHA256: template.IdentitySHA256, CatalogIdentitySHA256: template.CatalogIdentitySHA256,
			RuleSpace: rule.RuleSpace, RuleIndex: &rule.RuleIndex, RuleFingerprint: rule.RuleFingerprint, OriginalPath: *rule.OriginalPath}
		if err := ValidateRouteTemplateBinding(input.Context, template, constraint, binding); err != nil {
			t.Fatalf("actual %s binding rejected: %v", rule.RuleSpace, err)
		}
		if constraint.MatchedRuleFingerprint != rule.RuleFingerprint {
			t.Fatal("rewrote actual fingerprint")
		}
	}
}

func TestRouteTemplateBindingRepeatedDisabledRuleRequiresActualIndex(t *testing.T) {
	input, _ := routeColdFixture(t)
	catalog := input.Context.Catalog
	repeated := catalog.Rules[0]
	repeated.RuleIndex, repeated.Disabled = 7, true
	catalog.Rules = append(catalog.Rules, repeated)
	catalog.RuleObjectCount++
	updated, err := BuildRouteCatalog(RouteCatalogBuildInput{Graph: input.Context.Graph, Source: catalog.Source, RuleObjectCount: catalog.RuleObjectCount, Rules: catalog.Rules, Complete: true})
	if err != nil {
		t.Fatalf("real repeated rule state cannot invalidate entire catalog: %v", err)
	}
	input.Context.Catalog = updated
	template, err := BuildRouteColdTemplate(input)
	if err != nil {
		t.Fatal(err)
	}
	_, _, constraint, binding := routeTemplateBindingFixture(t)
	binding.CatalogIdentitySHA256, binding.TemplateIdentitySHA256 = updated.IdentitySHA256, template.IdentitySHA256
	if err := ValidateRouteTemplateBinding(input.Context, template, constraint, binding); err != nil {
		t.Fatalf("enabled actual row rejected: %v", err)
	}
	binding.RuleIndex = &repeated.RuleIndex
	if err := ValidateRouteTemplateBinding(input.Context, template, constraint, binding); err == nil {
		t.Fatal("disabled actual row borrowed enabled repeat")
	}
	binding.RuleIndex = nil
	if err := ValidateRouteTemplateBinding(input.Context, template, constraint, binding); err == nil {
		t.Fatal("ambiguous repeat without actual position was accepted")
	}
}

func routeObservedBindingFixture(t testing.TB) RouteObservedBindingValidationInput {
	t.Helper()
	ctx, template, constraint, binding := routeTemplateBindingFixture(t)
	target := TargetIdentity{Kind: TargetDomain, Value: "download.example.com", Port: 443, Protocol: TargetTCP, Family: TargetFamilyAny}
	return RouteObservedBindingValidationInput{Context: ctx, Template: template, Constraint: constraint,
		TargetLease: RoutePlanTargetBinding{Identity: target, Epoch: 8}, Binding: RouteObservedBinding{
			CatalogIdentitySHA256: binding.CatalogIdentitySHA256, RuleSpace: binding.RuleSpace, RuleIndex: binding.RuleIndex,
			RuleFingerprint: binding.RuleFingerprint, OriginalPath: binding.OriginalPath, ScopeIdentitySHA256: ctx.LearningScope.IdentitySHA256,
			ScopeEpoch: ctx.LearningScope.Epoch, TargetIdentity: target, TargetEpoch: 8,
		}}
}

func TestRouteObservedBindingRequiresCurrentAdmittedLease(t *testing.T) {
	input := routeObservedBindingFixture(t)
	if err := ValidateRouteObservedBinding(input); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*RouteObservedBindingValidationInput){
		"cold-zero-is-not-admitted": func(i *RouteObservedBindingValidationInput) { i.Binding.TargetEpoch = 0 },
		"old-lease":                 func(i *RouteObservedBindingValidationInput) { i.TargetLease.Epoch++ },
		"cleared-scope":             func(i *RouteObservedBindingValidationInput) { i.Context.LearningScope.Epoch++ },
		"different-scope": func(i *RouteObservedBindingValidationInput) {
			i.Binding.ScopeIdentitySHA256 = routeCatalogTestHash("f")
		},
		"different-port":     func(i *RouteObservedBindingValidationInput) { i.Binding.TargetIdentity.Port = 8443 },
		"different-protocol": func(i *RouteObservedBindingValidationInput) { i.Binding.TargetIdentity.Protocol = TargetUDP },
		"different-family":   func(i *RouteObservedBindingValidationInput) { i.Binding.TargetIdentity.Family = TargetFamilyIPv4 },
		"different-rule":     func(i *RouteObservedBindingValidationInput) { i.Binding.RuleFingerprint = routeCatalogTestHash("9") },
		"different-catalog": func(i *RouteObservedBindingValidationInput) {
			i.Binding.CatalogIdentitySHA256 = routeCatalogTestHash("f")
		},
	} {
		t.Run(name, func(t *testing.T) {
			input := routeObservedBindingFixture(t)
			change(&input)
			if err := ValidateRouteObservedBinding(input); err == nil {
				t.Fatal("accepted stale or different admitted pair")
			}
		})
	}
}

func TestRouteObservedBindingSparseKeySeparatesActualAuthorityAndTarget(t *testing.T) {
	input := routeObservedBindingFixture(t)
	baseHash, err := RouteObservedBindingSHA256(input.Binding)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*RouteObservedBinding){
		"catalog":      func(b *RouteObservedBinding) { b.CatalogIdentitySHA256 = routeCatalogTestHash("f") },
		"space":        func(b *RouteObservedBinding) { b.RuleSpace = "sub:下载" },
		"rule":         func(b *RouteObservedBinding) { b.RuleFingerprint = routeCatalogTestHash("9") },
		"scope":        func(b *RouteObservedBinding) { b.ScopeIdentitySHA256 = routeCatalogTestHash("f") },
		"scope-epoch":  func(b *RouteObservedBinding) { b.ScopeEpoch++ },
		"target-epoch": func(b *RouteObservedBinding) { b.TargetEpoch++ },
		"port":         func(b *RouteObservedBinding) { b.TargetIdentity.Port = 8443 },
		"protocol":     func(b *RouteObservedBinding) { b.TargetIdentity.Protocol = TargetUDP },
		"family":       func(b *RouteObservedBinding) { b.TargetIdentity.Family = TargetFamilyIPv6 },
		"hostname":     func(b *RouteObservedBinding) { b.TargetIdentity.Value = "other.example.com" },
	} {
		t.Run(name, func(t *testing.T) {
			binding := input.Binding
			change(&binding)
			hash, err := RouteObservedBindingSHA256(binding)
			if err != nil || hash == baseHash {
				t.Fatalf("distinct observed pair shared a key: %v", err)
			}
		})
	}
	encoded, err := CanonicalRouteObservedBindingBytes(input.Binding)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCanonicalRouteObservedBinding(encoded)
	if err != nil || !reflect.DeepEqual(parsed, input.Binding) {
		t.Fatalf("round trip: %v", err)
	}
	for _, invalid := range [][]byte{append([]byte(`{"unknown":0,`), encoded[1:]...),
		append([]byte(`{"target_epoch":8,`), encoded[1:]...), append(bytes.Clone(encoded), []byte(`{}`)...),
		bytes.Replace(encoded, []byte(`"port":443`), []byte(`"port":0`), 1)} {
		if _, err := ParseCanonicalRouteObservedBinding(invalid); err == nil {
			t.Fatal("accepted invalid observed binding JSON")
		}
	}
}
