package appservice

import (
	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"sort"
	"strings"
)

// Preserve the existing desired-policy identity and exact-user authority while
// scope grants are introduced. The legacy all_rules/enforce parameters describe
// planning only; runtimeAutomaticRoutingState independently forbids automatic
// execution, probes and trials. Changing this hash here would invalidate saved
// temporary/persistent user instructions and discard retained learning facts.
func runtimeCanonicalPolicy(profile *model.Profile, graph routing.PathGraph, policy model.RuntimePolicy, overlay *model.RuleOverlay) (routing.CanonicalPolicySpec, error) {
	scope := routing.AdaptiveScopeAllRules
	if overlay != nil {
		scope = routing.AdaptiveScopeSelectedRules
		if overlay.FixedPath != nil {
			scope = routing.AdaptiveScopeFallbackOnly
		}
	}
	return routing.CompileCanonicalPolicy(routing.PolicyCompileInput{Graph: graph, RuntimePolicy: policy,
		OriginalRulePaths: runtimeOriginalRuleNodePaths(profile), Overlay: overlay, AdaptiveScope: scope, EnforcementMode: routing.RouteEnforcementEnforce})
}

func runtimeAutomaticRoutingState() routing.AutomaticRoutingState {
	return routing.AutomaticRoutingMigrationRequired
}

func runtimeOriginalRuleNodePaths(profile *model.Profile) []model.PathRef {
	if profile == nil {
		return nil
	}
	nodes := make(map[string]bool, len(profile.Nodes))
	for _, node := range profile.Nodes {
		nodes[node.DisplayName] = true
	}
	referenced := make(map[string]bool)
	for _, rule := range profile.Rules {
		projected, known := clash.ReprojectLegacyRule(rule)
		if rule.Raw != "" && (!known || projected != rule) {
			// Legacy metadata must first cross the source-checked detached read
			// projection; this collector cannot authenticate Raw against YAML.
			continue
		}
		rule = projected
		// SUB-RULE's target names another rule set, not an outbound. A proxy
		// may share that name; it must not become a default node candidate.
		if strings.EqualFold(strings.TrimSpace(rule.Kind), "SUB-RULE") {
			continue
		}
		name := strings.TrimSpace(rule.Policy)
		if strings.EqualFold(strings.TrimSpace(rule.Kind), "MATCH") {
			if policy, err := runtimeSnapshotFallbackPolicy(rule); err == nil {
				name = policy
			}
		}
		if nodes[name] {
			referenced[name] = true
		}
	}
	names := make([]string, 0, len(referenced))
	for name := range referenced {
		names = append(names, name)
	}
	sort.Strings(names)
	paths := make([]model.PathRef, 0, len(names))
	for _, name := range names {
		paths = append(paths, model.PathRef{Type: "node", Name: name})
	}
	return paths
}
