package routing

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestResolveRuleConstraintDerivesSourceFromDataPlaneAndCoreMetadata(t *testing.T) {
	graph, fallbackPolicy, direct, proxy := ruleConstraintFixture(t)
	selectedPolicy := ruleConstraintPolicy(t, graph, AdaptiveScopeSelectedRules, RouteEnforcementObserve)
	fingerprint := "sha256:" + strings.Repeat("1", 64)

	imported, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: selectedPolicy,
		Evidence: RuleResolutionEvidence{
			Kind: RuleResolutionConcreteRule, OriginalPath: direct, MatchedRuleFingerprint: fingerprint,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	importedScope, err := BuildCandidateScope(graph, selectedPolicy, imported)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Class != RuleConstraintFixed || imported.Source != RuleConstraintSourceImportedRule ||
		!reflect.DeepEqual(importedScope.Candidates, []BoundPathRef{direct}) {
		t.Fatalf("concrete rule escaped fixed scope: constraint=%#v scope=%#v", imported, importedScope)
	}

	fallback, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: fallbackPolicy,
		Evidence: RuleResolutionEvidence{
			Kind: RuleResolutionProfileFallback, OriginalPath: proxy,
			MatchedRuleFingerprint: "sha256:" + strings.Repeat("2", 64),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallbackScope, err := BuildCandidateScope(graph, fallbackPolicy, fallback)
	if err != nil {
		t.Fatal(err)
	}
	if fallback.Class != RuleConstraintFallback || fallback.Source != RuleConstraintSourceProfileFallback ||
		!reflect.DeepEqual(fallbackScope.Candidates, fallbackPolicy.PreferenceOrder) {
		t.Fatalf("profile fallback did not use policy boundary: constraint=%#v scope=%#v", fallback, fallbackScope)
	}

	selectedEvidence := RuleResolutionEvidence{
		Kind: RuleResolutionConcreteRule, OriginalPath: proxy,
		MatchedRuleFingerprint: "sha256:" + strings.Repeat("3", 64),
	}
	selection := &SelectedRuleConstraint{
		MatchedRuleFingerprint: selectedEvidence.MatchedRuleFingerprint,
		CandidatePaths:         []BoundPathRef{proxy, direct},
	}
	selectedWhileFallbackOnly, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: fallbackPolicy, Evidence: selectedEvidence, SelectedRule: selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	fixedScope, err := BuildCandidateScope(graph, fallbackPolicy, selectedWhileFallbackOnly)
	if err != nil {
		t.Fatal(err)
	}
	if selectedWhileFallbackOnly.Class != RuleConstraintFixed ||
		!reflect.DeepEqual(fixedScope.Candidates, []BoundPathRef{proxy}) {
		t.Fatalf("fallback-only unexpectedly adapted a selected rule: %#v %#v", selectedWhileFallbackOnly, fixedScope)
	}

	selected, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: selectedPolicy, Evidence: selectedEvidence, SelectedRule: selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	selectedScope, err := BuildCandidateScope(graph, selectedPolicy, selected)
	if err != nil {
		t.Fatal(err)
	}
	wantSelected := filterPreferenceOrder(selectedPolicy.PreferenceOrder, map[string]struct{}{
		boundPathKey(proxy): {}, boundPathKey(direct): {},
	})
	if selected.Class != RuleConstraintAdaptive || selected.Source != RuleConstraintSourceSelectedRule ||
		!reflect.DeepEqual(selectedScope.Candidates, wantSelected) {
		t.Fatalf("selected rule scope = %#v %#v, want %#v", selected, selectedScope, wantSelected)
	}

	fixedPath := direct
	fixed, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: selectedPolicy,
		Evidence: RuleResolutionEvidence{
			Kind: RuleResolutionConcreteRule, OriginalPath: direct,
			MatchedRuleFingerprint: "sha256:" + strings.Repeat("4", 64),
		},
		SelectedRule: &SelectedRuleConstraint{
			MatchedRuleFingerprint: "sha256:" + strings.Repeat("4", 64), FixedPath: &fixedPath,
		},
	})
	if err != nil || fixed.Class != RuleConstraintFixed || fixed.Source != RuleConstraintSourceFixedOverlay {
		t.Fatalf("fixed selected rule = %#v err=%v", fixed, err)
	}
}

func TestResolveRuleConstraintMissingResolutionFailsClosedToOriginalPath(t *testing.T) {
	graph, _, _, proxy := ruleConstraintFixture(t)
	policy := ruleConstraintPolicy(t, graph, AdaptiveScopeSelectedRules, RouteEnforcementEnforce)
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: policy,
		Evidence: RuleResolutionEvidence{Kind: RuleResolutionMissing, OriginalPath: proxy},
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := BuildCandidateScope(graph, policy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	if constraint.Class != RuleConstraintFixed || constraint.Source != RuleConstraintSourceResolutionMissing ||
		constraint.EnforcementMode != RouteEnforcementEnforce ||
		!validSHA256(constraint.MatchedRuleFingerprint) ||
		!reflect.DeepEqual(scope.Candidates, []BoundPathRef{proxy}) {
		t.Fatalf("missing resolution did not fail closed: constraint=%#v scope=%#v", constraint, scope)
	}
}

func TestRuleConstraintObserveAndEnforceShareOneCandidateScope(t *testing.T) {
	graph, _, direct, proxy := ruleConstraintFixture(t)
	observedPolicy := ruleConstraintPolicy(t, graph, AdaptiveScopeSelectedRules, RouteEnforcementObserve)
	enforcedPolicy := ruleConstraintPolicy(t, graph, AdaptiveScopeSelectedRules, RouteEnforcementEnforce)
	fingerprint := "sha256:" + strings.Repeat("5", 64)
	input := RuleConstraintResolutionInput{
		Graph: graph,
		Evidence: RuleResolutionEvidence{
			Kind: RuleResolutionConcreteRule, OriginalPath: proxy, MatchedRuleFingerprint: fingerprint,
		},
		SelectedRule: &SelectedRuleConstraint{
			MatchedRuleFingerprint: fingerprint, CandidatePaths: []BoundPathRef{direct, proxy},
		},
	}
	input.Policy = observedPolicy
	observed, err := ResolveRuleConstraint(input)
	if err != nil {
		t.Fatal(err)
	}
	input.Policy = enforcedPolicy
	enforced, err := ResolveRuleConstraint(input)
	if err != nil {
		t.Fatal(err)
	}
	observedScope, err := BuildCandidateScope(graph, observedPolicy, observed)
	if err != nil {
		t.Fatal(err)
	}
	enforcedScope, err := BuildCandidateScope(graph, enforcedPolicy, enforced)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(observedScope.Candidates, enforcedScope.Candidates) ||
		observed.Class != enforced.Class || observed.Source != enforced.Source ||
		observed.MatchedRuleFingerprint != enforced.MatchedRuleFingerprint {
		t.Fatalf("observe/enforce forked candidate semantics: observe=%#v enforce=%#v", observedScope, enforcedScope)
	}
	observedBytes, err := CanonicalRuleConstraintBytes(observed)
	if err != nil {
		t.Fatal(err)
	}
	enforcedBytes, err := CanonicalRuleConstraintBytes(enforced)
	if err != nil {
		t.Fatal(err)
	}
	if string(observedBytes) == string(enforcedBytes) {
		t.Fatal("enforcement mode is absent from canonical RuleConstraint identity")
	}
}

func TestRuleConstraintNeverExpandsPolicyOrAcceptsForgedSelection(t *testing.T) {
	graph, _, direct, proxy := ruleConstraintFixture(t)
	policy := ruleConstraintPolicy(t, graph, AdaptiveScopeSelectedRules, RouteEnforcementObserve)
	standalone := findBoundPath(t, policy.AllowedPaths, PathTypeNode, "standalone")
	fingerprint := "sha256:" + strings.Repeat("6", 64)
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: policy,
		Evidence: RuleResolutionEvidence{
			Kind: RuleResolutionConcreteRule, OriginalPath: proxy, MatchedRuleFingerprint: fingerprint,
		},
		SelectedRule: &SelectedRuleConstraint{
			MatchedRuleFingerprint: fingerprint,
			CandidatePaths:         []BoundPathRef{direct, proxy, standalone},
			ForbiddenPaths:         []BoundPathRef{standalone},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := BuildCandidateScope(graph, policy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range scope.Candidates {
		if candidate == standalone {
			t.Fatalf("forbidden candidate escaped CandidateScope: %#v", scope)
		}
	}

	outside := proxy
	outside.GraphGeneration++
	invalidCases := []RuleConstraintResolutionInput{
		{Graph: graph, Policy: policy, Evidence: RuleResolutionEvidence{
			Kind: RuleResolutionConcreteRule, OriginalPath: outside, MatchedRuleFingerprint: fingerprint,
		}},
		{Graph: graph, Policy: policy, Evidence: RuleResolutionEvidence{
			Kind: RuleResolutionConcreteRule, OriginalPath: direct, MatchedRuleFingerprint: "raw-rule",
		}},
		{Graph: graph, Policy: policy, Evidence: RuleResolutionEvidence{
			Kind: "host_guess", OriginalPath: direct, MatchedRuleFingerprint: fingerprint,
		}},
		{
			Graph: graph, Policy: policy,
			Evidence: RuleResolutionEvidence{
				Kind: RuleResolutionConcreteRule, OriginalPath: proxy, MatchedRuleFingerprint: fingerprint,
			},
			SelectedRule: &SelectedRuleConstraint{
				MatchedRuleFingerprint: "sha256:" + strings.Repeat("7", 64),
				CandidatePaths:         []BoundPathRef{direct, proxy},
			},
		},
		{
			Graph: graph, Policy: policy,
			Evidence: RuleResolutionEvidence{
				Kind: RuleResolutionConcreteRule, OriginalPath: proxy, MatchedRuleFingerprint: fingerprint,
			},
			SelectedRule: &SelectedRuleConstraint{MatchedRuleFingerprint: fingerprint, FixedPath: &direct},
		},
	}
	for index, input := range invalidCases {
		if _, err := ResolveRuleConstraint(input); !errors.Is(err, ErrInvalidRuleConstraint) &&
			!errors.Is(err, ErrRuleConstraintFence) {
			t.Fatalf("invalid evidence %d error = %v", index, err)
		}
	}
}

func TestRuleConstraintCanonicalValidatorRejectsTamperingAndClonesInputs(t *testing.T) {
	graph, _, direct, proxy := ruleConstraintFixture(t)
	policy := ruleConstraintPolicy(t, graph, AdaptiveScopeSelectedRules, RouteEnforcementObserve)
	candidatePaths := []BoundPathRef{proxy, direct}
	fingerprint := "sha256:" + strings.Repeat("8", 64)
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
		Graph: graph, Policy: policy,
		Evidence: RuleResolutionEvidence{
			Kind: RuleResolutionConcreteRule, OriginalPath: proxy, MatchedRuleFingerprint: fingerprint,
		},
		SelectedRule: &SelectedRuleConstraint{
			MatchedRuleFingerprint: fingerprint, CandidatePaths: candidatePaths,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	candidatePaths[0].Name = "caller-mutated"
	if constraint.AllowedPaths[0].Name == "caller-mutated" || constraint.AllowedPaths[1].Name == "caller-mutated" {
		t.Fatalf("constraint retained caller path alias: %#v", constraint)
	}
	scope, err := BuildCandidateScope(graph, policy, constraint)
	if err != nil {
		t.Fatal(err)
	}
	scope.Candidates[0].Name = "scope-mutated"
	for _, path := range constraint.AllowedPaths {
		if path.Name == "scope-mutated" {
			t.Fatalf("CandidateScope retained constraint alias: %#v", constraint)
		}
	}

	tests := []struct {
		name   string
		mutate func(*RuleConstraint)
	}{
		{name: "schema", mutate: func(value *RuleConstraint) { value.SchemaVersion++ }},
		{name: "source class conflict", mutate: func(value *RuleConstraint) { value.Source = RuleConstraintSourceImportedRule }},
		{name: "enforcement", mutate: func(value *RuleConstraint) { value.EnforcementMode = "automatic" }},
		{name: "fingerprint", mutate: func(value *RuleConstraint) { value.MatchedRuleFingerprint = "raw" }},
		{name: "duplicate candidate", mutate: func(value *RuleConstraint) { value.AllowedPaths[1] = value.AllowedPaths[0] }},
		{name: "path fence", mutate: func(value *RuleConstraint) { value.AllowedPaths[0].GraphGeneration++ }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := constraint
			candidate.AllowedPaths = append([]BoundPathRef(nil), constraint.AllowedPaths...)
			candidate.ForbiddenPaths = append([]BoundPathRef(nil), constraint.ForbiddenPaths...)
			test.mutate(&candidate)
			if _, err := CanonicalRuleConstraintBytes(candidate); !errors.Is(err, ErrInvalidRuleConstraint) &&
				!errors.Is(err, ErrRuleConstraintFence) {
				t.Fatalf("tamper error = %v", err)
			}
		})
	}
}

func ruleConstraintFixture(t *testing.T) (PathGraph, CanonicalPolicySpec, BoundPathRef, BoundPathRef) {
	t.Helper()
	graph, policy := rankFixture(t, "balanced", 301)
	direct := findBoundPath(t, policy.AllowedPaths, PathTypeDirect, "")
	proxy := findBoundPath(t, policy.AllowedPaths, PathTypeProxyGroup, "AUTO")
	return graph, policy, direct, proxy
}

func ruleConstraintPolicy(
	t *testing.T,
	graph PathGraph,
	scope AdaptiveScope,
	enforcement RouteEnforcementMode,
) CanonicalPolicySpec {
	t.Helper()
	policy, err := CompileCanonicalPolicy(PolicyCompileInput{
		AdaptiveScope: scope, EnforcementMode: enforcement, Graph: graph,
		RuntimePolicy: routingTestRuntimePolicy(graph.ProfileIdentity.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

func filterPreferenceOrder(order []BoundPathRef, allowed map[string]struct{}) []BoundPathRef {
	result := make([]BoundPathRef, 0, len(allowed))
	for _, path := range order {
		if _, ok := allowed[boundPathKey(path)]; ok {
			result = append(result, path)
		}
	}
	return result
}
