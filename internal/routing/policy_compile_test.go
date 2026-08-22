package routing

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

func TestBuiltInAndEquivalentCustomPoliciesShareCanonicalGolden(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 23)
	if err != nil {
		t.Fatal(err)
	}
	selected := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	tests := []struct {
		id       string
		strategy string
		ttl      int64
		failures int
		timeout  int
		bytes    int64
		paths    []model.PathRef
		golden   string
	}{
		{id: "smart-balanced-v1", strategy: "balanced", ttl: 604800, failures: 2, timeout: 5000, bytes: 524288, paths: policycatalog.AvailablePaths(profile), golden: "sha256:25230b7509dbd6206134e5ae0c64d9b88dd0a23832dd37efd53e5902391e1de3"},
		{id: "low-latency-v1", strategy: "latency_first", ttl: 86400, failures: 2, timeout: 3000, bytes: 131072, paths: policycatalog.AvailablePaths(profile), golden: "sha256:e7ad9cd1a3d20359d54ff4aff4bd10a60d24230c6440a2986f1473fd0b7cc558"},
		{id: "stable-v1", strategy: "sticky", ttl: 604800, failures: 3, timeout: 10000, bytes: 524288, paths: policycatalog.AvailablePaths(profile), golden: "sha256:bd0da8b3dac1eb9bd66a047b37cf89860d5b9cc199cb78290d0f88fb1428457e"},
		{id: "large-transfer-v1", strategy: "bandwidth_first", ttl: 86400, failures: 2, timeout: 10000, bytes: 2097152, paths: policycatalog.AvailablePaths(profile), golden: "sha256:2f9d5a6f6b9e309a33605b0f99d8fa6d270b13eb3a48120c6fc32c85d652857a"},
		{id: "direct-first-v1", strategy: "manual_order", ttl: 86400, failures: 2, timeout: 5000, bytes: 524288, paths: []model.PathRef{{Type: "direct"}, selected}, golden: "sha256:b62d59441e8d09f85f1c90c88cf564face99128cfcd62bd3b3d1a22cf776ff4a"},
		{id: "proxy-first-v1", strategy: "manual_order", ttl: 86400, failures: 2, timeout: 5000, bytes: 524288, paths: []model.PathRef{selected, {Type: "direct"}}, golden: "sha256:30d5e4ce2c5116560170182fd4361080ceef771c87931aec5b5b8eb517ac08a7"},
	}
	seen := make(map[string]string, len(tests))
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			options := policycatalog.ResolveOptions{}
			if strings.Contains(test.id, "-first-") {
				options.SelectedProxyPath = &selected
			}
			resolution, err := policycatalog.Resolve(
				profile,
				model.BuiltInPolicyRef{ID: test.id, Version: 1},
				options,
			)
			if err != nil || resolution.Bundle == nil {
				t.Fatalf("resolve built-in: bundle=%#v err=%v", resolution.Bundle, err)
			}
			builtIn, err := CompileCanonicalPolicy(PolicyCompileInput{
				Graph:         graph,
				RuntimePolicy: resolution.Bundle.RuntimePolicy,
			})
			if err != nil {
				t.Fatal(err)
			}
			custom, err := CompileCanonicalPolicy(PolicyCompileInput{
				Graph: graph,
				RuntimePolicy: model.RuntimePolicy{
					ProfileID:        profile.ID,
					Enabled:          true,
					CandidatePaths:   test.paths,
					Strategy:         test.strategy,
					LogLevel:         "error",
					CacheTTLSeconds:  test.ttl,
					SuspectThreshold: test.failures,
					ProbeTimeoutMS:   test.timeout,
					ProbeExpected:    "auto",
					BandwidthBytes:   test.bytes,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			builtInBytes, err := CanonicalPolicyBytes(builtIn)
			if err != nil {
				t.Fatal(err)
			}
			customBytes, err := CanonicalPolicyBytes(custom)
			if err != nil {
				t.Fatal(err)
			}
			if string(builtInBytes) != string(customBytes) {
				t.Fatalf("built-in and custom canonical bytes differ:\n%s\n%s", builtInBytes, customBytes)
			}
			if strings.Contains(string(builtInBytes), test.id) || strings.Contains(string(builtInBytes), "built_in") {
				t.Fatalf("built-in identity leaked into canonical runtime model: %s", builtInBytes)
			}
			hash, err := CanonicalPolicySHA256(builtIn)
			if err != nil {
				t.Fatal(err)
			}
			if hash != test.golden {
				t.Fatalf("canonical hash = %q, want golden %q", hash, test.golden)
			}
			if previous, duplicate := seen[hash]; duplicate {
				t.Fatalf("%s and %s unexpectedly compile to the same parameters", previous, test.id)
			}
			seen[hash] = test.id
		})
	}
}

func TestCompileCanonicalPolicyUsesOnePathForFixedOverlay(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 31)
	if err != nil {
		t.Fatal(err)
	}
	fixed := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{
		Graph:         graph,
		RuntimePolicy: routingTestRuntimePolicy(profile.ID),
		Overlay: &model.RuleOverlay{
			Enabled:        true,
			CandidatePaths: []model.PathRef{{Type: "direct"}, fixed},
			Strategy:       "latency_first",
			FixedPath:      &fixed,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.AllowedPaths) != 1 || len(spec.PreferenceOrder) != 1 ||
		spec.AllowedPaths[0].Type != PathTypeProxyGroup || spec.AllowedPaths[0].Name != "AUTO" {
		t.Fatalf("fixed policy did not collapse to one candidate: %#v", spec)
	}
	if spec.MaxParallelAttempts != 1 || spec.FallbackPermissions.AllowHedge {
		t.Fatalf("fixed policy retained parallel fallback: %#v", spec)
	}
	if err := ValidateCanonicalPolicySpec(graph, spec); err != nil {
		t.Fatal(err)
	}
}

func TestCanonicalPolicyDefaultsToFallbackOnlyObservationAndUsesOneTypedOverride(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 302)
	if err != nil {
		t.Fatal(err)
	}
	defaultPolicy, err := CompileCanonicalPolicy(PolicyCompileInput{
		Graph:         graph,
		RuntimePolicy: routingTestRuntimePolicy(profile.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	if defaultPolicy.AdaptiveScope != AdaptiveScopeFallbackOnly ||
		defaultPolicy.EnforcementMode != RouteEnforcementObserve {
		t.Fatalf("unsafe canonical defaults: %#v", defaultPolicy)
	}

	selectedEnforce, err := CompileCanonicalPolicy(PolicyCompileInput{
		AdaptiveScope:   AdaptiveScopeSelectedRules,
		EnforcementMode: RouteEnforcementEnforce,
		Graph:           graph,
		RuntimePolicy:   routingTestRuntimePolicy(profile.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	if selectedEnforce.AdaptiveScope != AdaptiveScopeSelectedRules ||
		selectedEnforce.EnforcementMode != RouteEnforcementEnforce {
		t.Fatalf("typed canonical override was lost: %#v", selectedEnforce)
	}
	if reflect.DeepEqual(defaultPolicy, selectedEnforce) {
		t.Fatal("adaptive scope and enforcement are absent from canonical policy identity")
	}
	allRules, err := CompileCanonicalPolicy(PolicyCompileInput{
		AdaptiveScope: AdaptiveScopeAllRules, EnforcementMode: RouteEnforcementEnforce,
		Graph: graph, RuntimePolicy: routingTestRuntimePolicy(profile.ID),
	})
	if err != nil || allRules.AdaptiveScope != AdaptiveScopeAllRules {
		t.Fatalf("all-rules scope did not compile: %#v %v", allRules, err)
	}
	allHash, err := CanonicalPolicySHA256(allRules)
	if err != nil {
		t.Fatal(err)
	}
	selectedHash, err := CanonicalPolicySHA256(selectedEnforce)
	if err != nil || allHash == selectedHash {
		t.Fatalf("all-rules authority shares selected-rules identity: %s %s %v", allHash, selectedHash, err)
	}

	for _, input := range []PolicyCompileInput{
		{AdaptiveScope: "all_paths_without_constraints", Graph: graph, RuntimePolicy: routingTestRuntimePolicy(profile.ID)},
		{EnforcementMode: "automatic", Graph: graph, RuntimePolicy: routingTestRuntimePolicy(profile.ID)},
	} {
		if _, err := CompileCanonicalPolicy(input); !errors.Is(err, ErrInvalidPolicy) {
			t.Fatalf("invalid scope/enforcement error = %v", err)
		}
	}
}

func TestCompileCanonicalPolicyCandidateOverlayUsesSameCompilerAndOrdering(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 32)
	if err != nil {
		t.Fatal(err)
	}
	direct := model.PathRef{Type: "direct"}
	proxy := model.PathRef{Type: "proxy_group", Name: "AUTO"}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{
		Graph:         graph,
		RuntimePolicy: routingTestRuntimePolicy(profile.ID),
		Overlay: &model.RuleOverlay{
			Enabled:         true,
			CandidatePaths:  []model.PathRef{proxy, direct},
			Strategy:        "latency_first",
			CacheTTLSeconds: 90,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := pathNames(spec.PreferenceOrder); !reflect.DeepEqual(got, []string{"AUTO", ""}) {
		t.Fatalf("preference order = %#v", got)
	}
	if spec.Weights.ConnectLatency <= spec.Weights.Availability || spec.PlanTTLSeconds != 90 {
		t.Fatalf("candidate overlay parameters = %#v", spec)
	}
}

func TestCompileCanonicalPolicyDoesNotRankGroupAndOwnedMemberTwice(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 33)
	if err != nil {
		t.Fatal(err)
	}
	base, err := CompileCanonicalPolicy(PolicyCompileInput{
		Graph:         graph,
		RuntimePolicy: routingTestRuntimePolicy(profile.ID),
	})
	if err != nil {
		t.Fatal(err)
	}
	if containsBoundPath(base.AllowedPaths, PathTypeNode, "node-a") {
		t.Fatalf("group member competed with its owner: %#v", base.AllowedPaths)
	}
	if !containsBoundPath(base.AllowedPaths, PathTypeProxyGroup, "AUTO") ||
		!containsBoundPath(base.AllowedPaths, PathTypeStandaloneNode, "standalone") {
		t.Fatalf("rankable roots were lost: %#v", base.AllowedPaths)
	}

	explicit, err := CompileCanonicalPolicy(PolicyCompileInput{
		Graph: graph,
		RuntimePolicy: model.RuntimePolicy{
			ProfileID:        profile.ID,
			Enabled:          true,
			CandidatePaths:   []model.PathRef{{Type: "node", Name: "node-a"}},
			Strategy:         "manual_order",
			CacheTTLSeconds:  60,
			SuspectThreshold: 2,
			ProbeTimeoutMS:   5000,
			ProbeExpected:    "auto",
			BandwidthBytes:   1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(explicit.AllowedPaths) != 1 || explicit.AllowedPaths[0].Type != PathTypeNode {
		t.Fatalf("explicit member-level selection was not retained: %#v", explicit.AllowedPaths)
	}
}

func TestCompileCanonicalPolicyKeepsProxyGroupRootsButCollapsesOwnedNodes(t *testing.T) {
	profile := routingTestProfile()
	profile.ProxyGroups = append(profile.ProxyGroups, model.ProxyGroup{
		Name:    "SELECT",
		Type:    "select",
		Proxies: []string{"AUTO"},
	})
	graph, err := BuildPathGraph(profile, 35)
	if err != nil {
		t.Fatal(err)
	}
	policy := routingTestRuntimePolicy(profile.ID)
	policy.CandidatePaths = []model.PathRef{
		{Type: "direct"},
		{Type: "proxy_group", Name: "SELECT"},
		{Type: "proxy_group", Name: "AUTO"},
		{Type: "node", Name: "node-a"},
	}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{Graph: graph, RuntimePolicy: policy})
	if err != nil {
		t.Fatal(err)
	}
	if !containsBoundPath(spec.AllowedPaths, PathTypeProxyGroup, "AUTO") ||
		containsBoundPath(spec.AllowedPaths, PathTypeNode, "node-a") ||
		!containsBoundPath(spec.AllowedPaths, PathTypeProxyGroup, "SELECT") {
		t.Fatalf("proxy-group roots or node ownership are inconsistent: %#v", spec.AllowedPaths)
	}
}

func TestCompileCanonicalPolicyEnforcesCapacityAndCanonicalValidation(t *testing.T) {
	profile := routingTestProfile()
	for index := 0; index < MaxPolicyPaths; index++ {
		profile.Nodes = append(profile.Nodes, model.Node{DisplayName: "extra-" + fixedWidthIndex(index)})
	}
	graph, err := BuildPathGraph(profile, 34)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]model.PathRef, MaxPolicyPaths+1)
	for index := range paths {
		paths[index] = model.PathRef{Type: "node", Name: "extra-" + fixedWidthIndex(index)}
	}
	_, err = CompileCanonicalPolicy(PolicyCompileInput{
		Graph: graph,
		RuntimePolicy: model.RuntimePolicy{
			ProfileID:        profile.ID,
			Enabled:          true,
			CandidatePaths:   paths,
			Strategy:         "balanced",
			CacheTTLSeconds:  60,
			SuspectThreshold: 2,
			ProbeTimeoutMS:   5000,
			ProbeExpected:    "auto",
			BandwidthBytes:   1,
		},
	})
	if !errors.Is(err, ErrPolicyCapacity) {
		t.Fatalf("capacity error = %v, want ErrPolicyCapacity", err)
	}
}

func containsBoundPath(paths []BoundPathRef, pathType PathType, name string) bool {
	for _, path := range paths {
		if path.Type == pathType && path.Name == name {
			return true
		}
	}
	return false
}

func fixedWidthIndex(index int) string {
	const digits = "0123456789"
	return string([]byte{digits[index/100%10], digits[index/10%10], digits[index%10]})
}
