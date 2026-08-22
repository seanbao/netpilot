package routing

import (
	"errors"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestCanonicalPolicyValidatorRejectsNonCanonicalOrContradictoryShapes(t *testing.T) {
	graph, spec := validRoutingSpec(t)
	tests := []struct {
		name   string
		mutate func(*CanonicalPolicySpec)
		want   error
	}{
		{name: "schema", mutate: func(value *CanonicalPolicySpec) { value.SchemaVersion++ }, want: ErrInvalidPolicy},
		{name: "empty allowed", mutate: func(value *CanonicalPolicySpec) { value.AllowedPaths = nil }, want: ErrPolicyCapacity},
		{name: "unsorted allowed", mutate: func(value *CanonicalPolicySpec) {
			value.AllowedPaths[0], value.AllowedPaths[1] = value.AllowedPaths[1], value.AllowedPaths[0]
		}, want: ErrInvalidPolicy},
		{name: "forbidden overlap", mutate: func(value *CanonicalPolicySpec) {
			value.ForbiddenPaths = []BoundPathRef{value.AllowedPaths[0]}
		}, want: ErrInvalidPolicy},
		{name: "duplicate preference", mutate: func(value *CanonicalPolicySpec) {
			value.PreferenceOrder[1] = value.PreferenceOrder[0]
		}, want: ErrInvalidPolicy},
		{name: "weight total", mutate: func(value *CanonicalPolicySpec) { value.Weights.Throughput++ }, want: ErrInvalidPolicy},
		{name: "zero attempts", mutate: func(value *CanonicalPolicySpec) { value.MaxParallelAttempts = 0 }, want: ErrInvalidPolicy},
		{name: "hedge contradiction", mutate: func(value *CanonicalPolicySpec) { value.FallbackPermissions.AllowHedge = false }, want: ErrInvalidPolicy},
		{name: "zero ttl", mutate: func(value *CanonicalPolicySpec) { value.PlanTTLSeconds = 0 }, want: ErrInvalidPolicy},
		{name: "zero failure threshold", mutate: func(value *CanonicalPolicySpec) { value.ProbeBudget.FailureThreshold = 0 }, want: ErrInvalidPolicy},
		{name: "empty expectation", mutate: func(value *CanonicalPolicySpec) { value.ProbeBudget.ExpectedOutcome = "" }, want: ErrInvalidPolicy},
		{name: "direct permission contradiction", mutate: func(value *CanonicalPolicySpec) { value.FallbackPermissions.AllowDirect = false }, want: ErrInvalidPolicy},
		{name: "unknown scope", mutate: func(value *CanonicalPolicySpec) { value.AdaptiveScope = "all_paths_without_constraints" }, want: ErrInvalidPolicy},
		{name: "unknown enforcement", mutate: func(value *CanonicalPolicySpec) { value.EnforcementMode = "automatic" }, want: ErrInvalidPolicy},
		{name: "unknown graph path", mutate: func(value *CanonicalPolicySpec) {
			for index := range value.AllowedPaths {
				if value.AllowedPaths[index].Type == PathTypeNode {
					value.AllowedPaths[index].Name = "unknown"
				}
			}
			for index := range value.PreferenceOrder {
				if value.PreferenceOrder[index].Type == PathTypeNode {
					value.PreferenceOrder[index].Name = "unknown"
				}
			}
		}, want: ErrGraphFence},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := cloneCanonicalPolicy(spec)
			test.mutate(&candidate)
			err := ValidateCanonicalPolicySpec(graph, candidate)
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestPathGraphValidatorRejectsTamperedCanonicalGraph(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 51)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		mutate func(*PathGraph)
		want   error
	}{
		{name: "schema", mutate: func(value *PathGraph) { value.SchemaVersion++ }, want: ErrInvalidPathGraph},
		{name: "empty roots", mutate: func(value *PathGraph) { value.Roots = nil }, want: ErrGraphCapacity},
		{name: "direct not first", mutate: func(value *PathGraph) {
			value.Roots[0], value.Roots[1] = value.Roots[1], value.Roots[0]
		}, want: ErrInvalidPathGraph},
		{name: "nil members", mutate: func(value *PathGraph) { value.Roots[0].Members = nil }, want: ErrInvalidPathGraph},
		{name: "member on node", mutate: func(value *PathGraph) {
			value.Roots[2].Members = []BoundPathRef{value.Roots[1].Members[0]}
		}, want: ErrInvalidPathGraph},
		{name: "unsorted members", mutate: func(value *PathGraph) {
			value.Roots[1].Members[0], value.Roots[1].Members[1] =
				value.Roots[1].Members[1], value.Roots[1].Members[0]
		}, want: ErrInvalidPathGraph},
		{name: "path fence", mutate: func(value *PathGraph) { value.Roots[0].Path.GraphGeneration++ }, want: ErrGraphFence},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := clonePathGraph(graph)
			test.mutate(&candidate)
			_, err := CanonicalPathGraphBytes(candidate)
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestCompileCanonicalPolicyRejectsMalformedLegacyInputs(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 52)
	if err != nil {
		t.Fatal(err)
	}
	base := routingTestRuntimePolicy(profile.ID)
	tests := []struct {
		name    string
		policy  func(*model.RuntimePolicy)
		overlay *model.RuleOverlay
		want    error
	}{
		{name: "wrong policy owner", policy: func(value *model.RuntimePolicy) { value.ProfileID = "other" }, want: ErrGraphFence},
		{name: "unsupported strategy", policy: func(value *model.RuntimePolicy) { value.Strategy = "another-engine" }, want: ErrInvalidPolicy},
		{name: "duplicate candidate", policy: func(value *model.RuntimePolicy) {
			value.CandidatePaths = append(value.CandidatePaths, value.CandidatePaths[0])
		}, want: ErrInvalidPolicy},
		{name: "unknown candidate", policy: func(value *model.RuntimePolicy) {
			value.CandidatePaths = []model.PathRef{{Type: "node", Name: "missing"}}
		}, want: ErrGraphFence},
		{name: "ttl overflow", policy: func(value *model.RuntimePolicy) { value.CacheTTLSeconds = MaxPolicyTTLSeconds + 1 }, want: ErrInvalidPolicy},
		{name: "timeout overflow", policy: func(value *model.RuntimePolicy) { value.ProbeTimeoutMS = MaxPolicyProbeTimeoutMS + 1 }, want: ErrInvalidPolicy},
		{name: "failure overflow", policy: func(value *model.RuntimePolicy) { value.SuspectThreshold = MaxPolicyFailureThreshold + 1 }, want: ErrInvalidPolicy},
		{name: "expectation overflow", policy: func(value *model.RuntimePolicy) { value.ProbeExpected = strings.Repeat("x", 129) }, want: ErrInvalidPolicy},
		{name: "throughput overflow", policy: func(value *model.RuntimePolicy) { value.BandwidthBytes = MaxThroughputSampleBytes + 1 }, want: ErrInvalidPolicy},
		{name: "wrong overlay owner", overlay: &model.RuleOverlay{Enabled: true, ProfileID: "other", FixedPath: &model.PathRef{Type: "direct"}}, want: ErrGraphFence},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			policy := base
			policy.CandidatePaths = append([]model.PathRef(nil), base.CandidatePaths...)
			if test.policy != nil {
				test.policy(&policy)
			}
			_, err := CompileCanonicalPolicy(PolicyCompileInput{Graph: graph, RuntimePolicy: policy, Overlay: test.overlay})
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestCompileCanonicalPolicyUsesBoundedDefaultsAndGraphRoots(t *testing.T) {
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 53)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{
		Graph: graph,
		RuntimePolicy: model.RuntimePolicy{
			ProfileID: profile.ID,
			Enabled:   false,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.AllowedPaths) != len(graph.Roots) || spec.PlanTTLSeconds != 604800 ||
		spec.ProbeBudget.TimeoutMS != 5000 || spec.ProbeBudget.FailureThreshold != 2 ||
		spec.ProbeBudget.MinimumThroughputBytes != 524288 || spec.MaxParallelAttempts != 1 ||
		spec.FallbackPermissions.AllowHedge || spec.OptimizationEnabled {
		t.Fatalf("bounded defaults = %#v", spec)
	}
	if err := ValidateCanonicalPolicySpec(graph, spec); err != nil {
		t.Fatal(err)
	}
}

func FuzzCompileCanonicalPolicyIsDeterministic(f *testing.F) {
	f.Add("balanced", true, int64(60), 5000, 2, uint8(0))
	f.Add("manual_order", false, int64(0), 0, 0, uint8(1))
	f.Add("unknown", true, int64(-1), -1, -1, uint8(2))
	f.Fuzz(func(t *testing.T, strategy string, enabled bool, ttl int64, timeout int, failures int, selector uint8) {
		if len(strategy) > 128 {
			t.Skip()
		}
		profile := routingTestProfile()
		graph, err := BuildPathGraph(profile, 60)
		if err != nil {
			t.Fatal(err)
		}
		paths := []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}
		if selector%3 == 1 {
			paths = paths[:1]
		} else if selector%3 == 2 {
			paths = []model.PathRef{{Type: "node", Name: "node-a"}}
		}
		spec, err := CompileCanonicalPolicy(PolicyCompileInput{
			Graph: graph,
			RuntimePolicy: model.RuntimePolicy{
				ProfileID:        profile.ID,
				Enabled:          enabled,
				CandidatePaths:   paths,
				Strategy:         strategy,
				CacheTTLSeconds:  ttl,
				SuspectThreshold: failures,
				ProbeTimeoutMS:   timeout,
				ProbeExpected:    "auto",
				BandwidthBytes:   1,
			},
		})
		if err != nil {
			return
		}
		first, err := CanonicalPolicyBytes(spec)
		if err != nil {
			t.Fatal(err)
		}
		second, err := CanonicalPolicyBytes(spec)
		if err != nil {
			t.Fatal(err)
		}
		if string(first) != string(second) {
			t.Fatal("canonical encoding is nondeterministic")
		}
		if err := ValidateCanonicalPolicySpec(graph, spec); err != nil {
			t.Fatal(err)
		}
	})
}

func validRoutingSpec(t *testing.T) (PathGraph, CanonicalPolicySpec) {
	t.Helper()
	profile := routingTestProfile()
	graph, err := BuildPathGraph(profile, 50)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := CompileCanonicalPolicy(PolicyCompileInput{Graph: graph, RuntimePolicy: routingTestRuntimePolicy(profile.ID)})
	if err != nil {
		t.Fatal(err)
	}
	return graph, spec
}

func cloneCanonicalPolicy(value CanonicalPolicySpec) CanonicalPolicySpec {
	value.AllowedPaths = append([]BoundPathRef(nil), value.AllowedPaths...)
	value.ForbiddenPaths = append([]BoundPathRef(nil), value.ForbiddenPaths...)
	value.PreferenceOrder = append([]BoundPathRef(nil), value.PreferenceOrder...)
	return value
}

func clonePathGraph(value PathGraph) PathGraph {
	value.Roots = append([]PathGraphRoot(nil), value.Roots...)
	for index := range value.Roots {
		value.Roots[index].Members = append([]BoundPathRef(nil), value.Roots[index].Members...)
	}
	return value
}
