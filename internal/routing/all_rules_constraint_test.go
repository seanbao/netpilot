package routing

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestAllRulesImportedBaselineCanUsePolicyCandidates(t *testing.T) {
	graph, _, direct, proxy := ruleConstraintFixture(t)
	policy := ruleConstraintPolicy(t, graph, AdaptiveScopeAllRules, RouteEnforcementEnforce)
	for _, original := range []BoundPathRef{direct, proxy} {
		t.Run(string(original.Type), func(t *testing.T) {
			constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{
				Graph: graph, Policy: policy,
				Evidence: RuleResolutionEvidence{Kind: RuleResolutionConcreteRule, OriginalPath: original,
					MatchedRuleFingerprint: "sha256:" + strings.Repeat("a", 64)},
			})
			if err != nil {
				t.Fatal(err)
			}
			scope, err := BuildCandidateScope(graph, policy, constraint)
			if err != nil || constraint.Class != RuleConstraintAdaptive || constraint.Source != RuleConstraintSourceImportedRule ||
				constraint.OriginalPath != original || !reflect.DeepEqual(scope.Candidates, policy.PreferenceOrder) {
				t.Fatalf("ordinary rule is not an adaptive baseline: %#v %#v %v", constraint, scope, err)
			}
			// Canonical policy identity must not let an older, narrower scope
			// acquire the new authority by copying an imported constraint.
			for _, legacyScope := range []AdaptiveScope{AdaptiveScopeFallbackOnly, AdaptiveScopeSelectedRules} {
				legacy := ruleConstraintPolicy(t, graph, legacyScope, RouteEnforcementEnforce)
				if err := ValidateRuleConstraint(graph, legacy, constraint); !errors.Is(err, ErrRuleConstraintFence) {
					t.Fatalf("all-rules authority accepted under %s: %v", legacyScope, err)
				}
			}
		})
	}
}

func TestAllRulesKeepsExplicitLockAndSpecialResolution(t *testing.T) {
	graph, _, direct, proxy := ruleConstraintFixture(t)
	policy := ruleConstraintPolicy(t, graph, AdaptiveScopeAllRules, RouteEnforcementEnforce)
	fingerprint := "sha256:" + strings.Repeat("b", 64)
	for _, kind := range []RuleResolutionKind{RuleResolutionConcreteRule, RuleResolutionEngineMode, RuleResolutionSpecialProxy, RuleResolutionMissing} {
		t.Run(string(kind), func(t *testing.T) {
			input := RuleConstraintResolutionInput{Graph: graph, Policy: policy,
				Evidence: RuleResolutionEvidence{Kind: kind, OriginalPath: direct, MatchedRuleFingerprint: fingerprint}}
			if kind == RuleResolutionConcreteRule {
				input.SelectedRule = &SelectedRuleConstraint{MatchedRuleFingerprint: fingerprint, FixedPath: &direct}
			}
			if kind == RuleResolutionMissing {
				input.Evidence.MatchedRuleFingerprint = ""
			}
			constraint, err := ResolveRuleConstraint(input)
			if err != nil {
				t.Fatal(err)
			}
			scope, err := BuildCandidateScope(graph, policy, constraint)
			if err != nil || constraint.Class != RuleConstraintFixed || !reflect.DeepEqual(scope.Candidates, []BoundPathRef{direct}) {
				t.Fatalf("hard resolution escaped: %#v %#v %v", constraint, scope, err)
			}
		})
	}
	// Explicit candidate subsets remain authoritative under the broad mode.
	constraint, err := ResolveRuleConstraint(RuleConstraintResolutionInput{Graph: graph, Policy: policy,
		Evidence:     RuleResolutionEvidence{Kind: RuleResolutionConcreteRule, OriginalPath: proxy, MatchedRuleFingerprint: fingerprint},
		SelectedRule: &SelectedRuleConstraint{MatchedRuleFingerprint: fingerprint, CandidatePaths: []BoundPathRef{proxy}},
	})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := BuildCandidateScope(graph, policy, constraint)
	if err != nil || !reflect.DeepEqual(scope.Candidates, []BoundPathRef{proxy}) {
		t.Fatalf("explicit candidate subset expanded: %#v %v", scope, err)
	}
}

func TestAllRulesDoesNotInventRuleOrPathAuthority(t *testing.T) {
	graph, _, _, proxy := ruleConstraintFixture(t)
	policy := ruleConstraintPolicy(t, graph, AdaptiveScopeAllRules, RouteEnforcementEnforce)
	input := RuleConstraintResolutionInput{Graph: graph, Policy: policy,
		Evidence: RuleResolutionEvidence{Kind: RuleResolutionConcreteRule, OriginalPath: proxy,
			MatchedRuleFingerprint: "sha256:" + strings.Repeat("c", 64)}}
	constraint, err := ResolveRuleConstraint(input)
	if err != nil {
		t.Fatal(err)
	}
	tampered := constraint
	tampered.AllowedPaths = tampered.AllowedPaths[:1]
	if err := ValidateRuleConstraint(graph, policy, tampered); !errors.Is(err, ErrRuleConstraintFence) {
		t.Fatalf("unowned per-rule candidate grant accepted: %v", err)
	}
	for _, name := range []string{"REJECT", "unknown-proxy"} {
		invalid := input
		invalid.Evidence.OriginalPath.Name = name
		if _, err := ResolveRuleConstraint(invalid); !errors.Is(err, ErrRuleConstraintFence) {
			t.Fatalf("non-routable original %s acquired adaptive grant: %v", name, err)
		}
	}
	input.Evidence.MatchedRuleFingerprint = ""
	if _, err := ResolveRuleConstraint(input); !errors.Is(err, ErrInvalidRuleConstraint) {
		t.Fatalf("missing match identity accepted: %v", err)
	}
}
