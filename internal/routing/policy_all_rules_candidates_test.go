package routing

import (
	"errors"
	"fmt"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestAllRulesKeepsExplicitGroupAndItsExplicitMemberNode(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 61)
	if err != nil {
		t.Fatal(err)
	}
	policy := routingTestRuntimePolicy(profile.ID)
	policy.CandidatePaths = []model.PathRef{{Type: "proxy_group", Name: "AUTO"}, {Type: "node", Name: "node-a"}}
	input := PolicyCompileInput{Graph: graph, RuntimePolicy: policy, AdaptiveScope: AdaptiveScopeAllRules, EnforcementMode: RouteEnforcementEnforce}
	spec, err := CompileCanonicalPolicy(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.AllowedPaths) != 2 || len(spec.PreferenceOrder) != 2 || spec.PreferenceOrder[0].Type != PathTypeProxyGroup || spec.PreferenceOrder[1].Name != "node-a" {
		t.Fatal("explicit member was silently removed", spec.AllowedPaths)
	}
	input.RuntimePolicy.CandidatePaths = append(input.RuntimePolicy.CandidatePaths, model.PathRef{Type: "node", Name: "node-a"})
	if _, err := CompileCanonicalPolicy(input); !errors.Is(err, ErrInvalidPolicy) {
		t.Fatalf("actual duplicate path accepted: %v", err)
	}
}

func TestAllRulesDefaultIncludesOnlyExplicitOriginalNodeReferences(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 62)
	if err != nil {
		t.Fatal(err)
	}
	policy := routingTestRuntimePolicy(profile.ID)
	policy.CandidatePaths = nil
	input := PolicyCompileInput{Graph: graph, RuntimePolicy: policy, AdaptiveScope: AdaptiveScopeAllRules,
		OriginalRulePaths: []model.PathRef{{Type: "node", Name: "node-a"}, {Type: "node", Name: "node-a"}}}
	spec, err := CompileCanonicalPolicy(input)
	if err != nil {
		t.Fatal(err)
	}
	if !containsBoundPath(spec.AllowedPaths, PathTypeNode, "node-a") || containsBoundPath(spec.AllowedPaths, PathTypeNode, "node-b") || !containsBoundPath(spec.AllowedPaths, PathTypeProxyGroup, "AUTO") {
		t.Fatal("default lost original or flattened all group members", spec.AllowedPaths)
	}
	input.RuntimePolicy.CandidatePaths = []model.PathRef{{Type: "proxy_group", Name: "AUTO"}}
	spec, err = CompileCanonicalPolicy(input)
	if err != nil || len(spec.AllowedPaths) != 1 || spec.AllowedPaths[0].Type != PathTypeProxyGroup {
		t.Fatalf("original reference enlarged explicit user scope: %+v %v", spec, err)
	}
	input.RuntimePolicy.CandidatePaths = nil
	input.OriginalRulePaths = []model.PathRef{{Type: "node", Name: "provider-node-not-in-graph"}}
	if _, err := CompileCanonicalPolicy(input); !errors.Is(err, ErrGraphFence) {
		t.Fatalf("unknown provider outlet invented graph permission: %v", err)
	}
}

func TestAllRulesDefaultOriginalNodeCapacityFailsWithoutTruncation(t *testing.T) {
	profile := routingTestProfile()
	profile.Nodes = nil
	profile.ProxyGroups = []model.ProxyGroup{{Name: "AUTO", Type: "select"}}
	references := make([]model.PathRef, 0, MaxPolicyPaths)
	for i := 0; i < MaxPolicyPaths; i++ {
		name := fmt.Sprintf("member-%03d", i)
		profile.Nodes = append(profile.Nodes, model.Node{DisplayName: name})
		profile.ProxyGroups[0].Proxies = append(profile.ProxyGroups[0].Proxies, name)
		references = append(references, model.PathRef{Type: "node", Name: name})
	}
	graph, err := BuildPathGraph(profile, 63)
	if err != nil {
		t.Fatal(err)
	}
	policy := routingTestRuntimePolicy(profile.ID)
	policy.CandidatePaths = nil
	if _, err := CompileCanonicalPolicy(PolicyCompileInput{Graph: graph, RuntimePolicy: policy, AdaptiveScope: AdaptiveScopeAllRules, OriginalRulePaths: references}); !errors.Is(err, ErrPolicyCapacity) {
		t.Fatalf("default silently truncated referenced nodes: %v", err)
	}
}
