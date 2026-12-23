package routing

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
)

type PolicyCompileInput struct {
	// OriginalRulePaths are Core-owned parsed rule outlets, not candidates
	// supplied by a data-plane match. Only an empty all_rules candidate policy
	// uses them when deriving defaults; explicit candidate permissions never grow.
	OriginalRulePaths []model.PathRef
	AdaptiveScope     AdaptiveScope
	EnforcementMode   RouteEnforcementMode
	Graph             PathGraph
	Overlay           *model.RuleOverlay
	RuntimePolicy     model.RuntimePolicy
}

type policyTuning struct {
	hedgeDelayMS     uint32
	hysteresisBPS    uint16
	minimumHealthBPS uint16
	probeConcurrent  uint8
	probePerMinute   uint16
	switchPenaltyBPS uint16
	weights          PolicyWeights
}

func CompileCanonicalPolicy(input PolicyCompileInput) (CanonicalPolicySpec, error) {
	if err := validatePathGraph(input.Graph); err != nil {
		return CanonicalPolicySpec{}, err
	}
	policy := input.RuntimePolicy
	if policy.ProfileID != input.Graph.ProfileIdentity.ID {
		return CanonicalPolicySpec{}, fmt.Errorf("%w: RuntimePolicy owner differs from graph", ErrGraphFence)
	}
	if len(policy.CandidatePaths) > MaxPolicyPaths {
		return CanonicalPolicySpec{}, fmt.Errorf("%w: RuntimePolicy candidates exceed %d", ErrPolicyCapacity, MaxPolicyPaths)
	}
	adaptiveScope := input.AdaptiveScope
	if adaptiveScope == "" {
		adaptiveScope = AdaptiveScopeFallbackOnly
	}
	enforcementMode := input.EnforcementMode
	if enforcementMode == "" {
		enforcementMode = RouteEnforcementObserve
	}
	if !validAdaptiveScope(adaptiveScope) || !validRouteEnforcementMode(enforcementMode) {
		return CanonicalPolicySpec{}, fmt.Errorf("%w: adaptive scope or enforcement mode is unsupported", ErrInvalidPolicy)
	}

	candidates := append([]model.PathRef(nil), policy.CandidatePaths...)
	strategy := normalizeLegacyStrategy(policy.Strategy)
	ttl := policy.CacheTTLSeconds
	fixed := false
	if input.Overlay != nil && input.Overlay.Enabled {
		if input.Overlay.ProfileID != "" && input.Overlay.ProfileID != input.Graph.ProfileIdentity.ID {
			return CanonicalPolicySpec{}, fmt.Errorf("%w: RuleOverlay owner differs from graph", ErrGraphFence)
		}
		if len(input.Overlay.CandidatePaths) > MaxPolicyPaths {
			return CanonicalPolicySpec{}, fmt.Errorf("%w: overlay candidates exceed %d", ErrPolicyCapacity, MaxPolicyPaths)
		}
		if input.Overlay.FixedPath != nil {
			candidates = []model.PathRef{*input.Overlay.FixedPath}
			fixed = true
		} else if len(input.Overlay.CandidatePaths) > 0 {
			candidates = append([]model.PathRef(nil), input.Overlay.CandidatePaths...)
		}
		if input.Overlay.Strategy != "" {
			strategy = normalizeLegacyStrategy(input.Overlay.Strategy)
		}
		if input.Overlay.CacheTTLSeconds > 0 {
			ttl = input.Overlay.CacheTTLSeconds
		}
	}
	if strategy == "" {
		return CanonicalPolicySpec{}, fmt.Errorf("%w: legacy strategy is unsupported", ErrInvalidPolicy)
	}
	if len(candidates) == 0 {
		rankable := rankableGraphPaths(input.Graph)
		if adaptiveScope == AdaptiveScopeAllRules {
			if len(input.OriginalRulePaths) > MaxPathGraphRoots {
				return CanonicalPolicySpec{}, ErrPolicyCapacity
			}
			seenDefaults := make(map[string]bool, len(rankable))
			for _, path := range rankable {
				seenDefaults[boundPathKey(path)] = true
			}
			for _, original := range input.OriginalRulePaths {
				path, err := resolveLegacyPath(input.Graph, original)
				if err != nil {
					return CanonicalPolicySpec{}, err
				}
				if !seenDefaults[boundPathKey(path)] {
					rankable = append(rankable, path)
					seenDefaults[boundPathKey(path)] = true
				}
			}
		}
		if len(rankable) > MaxPolicyPaths {
			return CanonicalPolicySpec{}, fmt.Errorf("%w: rankable graph roots exceed %d", ErrPolicyCapacity, MaxPolicyPaths)
		}
		candidates = make([]model.PathRef, len(rankable))
		for index, path := range rankable {
			candidates[index] = model.PathRef{Type: string(path.Type), Name: path.Name}
		}
	}

	resolved := make([]BoundPathRef, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		path, err := resolveLegacyPath(input.Graph, candidate)
		if err != nil {
			return CanonicalPolicySpec{}, err
		}
		key := boundPathKey(path)
		if _, duplicate := seen[key]; duplicate {
			return CanonicalPolicySpec{}, fmt.Errorf("%w: duplicate candidate %s", ErrInvalidPolicy, key)
		}
		seen[key] = struct{}{}
		resolved = append(resolved, path)
	}

	selectedGroups := make(map[string]struct{})
	for _, path := range resolved {
		if path.Type == PathTypeProxyGroup {
			selectedGroups[boundPathKey(path)] = struct{}{}
		}
	}
	owners := memberOwnerGroups(input.Graph)
	preference := make([]BoundPathRef, 0, len(resolved))
	for _, path := range resolved {
		if adaptiveScope != AdaptiveScopeAllRules && path.Type == PathTypeNode && ownedBySelectedGroup(owners[boundPathKey(path)], selectedGroups) {
			continue
		}
		preference = append(preference, path)
	}
	if len(preference) == 0 || len(preference) > MaxPolicyPaths {
		return CanonicalPolicySpec{}, fmt.Errorf("%w: effective candidates are outside bounds", ErrPolicyCapacity)
	}
	allowed := append([]BoundPathRef(nil), preference...)
	sort.Slice(allowed, func(i, j int) bool { return boundPathKey(allowed[i]) < boundPathKey(allowed[j]) })

	tuning := tuningForStrategy(strategy)
	ttl = normalizedTTL(ttl)
	probeTimeout := normalizedProbeTimeout(policy.ProbeTimeoutMS)
	failureThreshold := normalizedFailureThreshold(policy.SuspectThreshold)
	if probeTimeout > MaxPolicyProbeTimeoutMS || failureThreshold > MaxPolicyFailureThreshold {
		return CanonicalPolicySpec{}, fmt.Errorf("%w: probe limits are outside bounds", ErrInvalidPolicy)
	}
	expected := strings.TrimSpace(policy.ProbeExpected)
	if expected == "" {
		expected = "auto"
	}
	if !utf8.ValidString(expected) || expected != policyExpectedCanonical(expected) || len(expected) > 128 {
		return CanonicalPolicySpec{}, fmt.Errorf("%w: probe expectation is invalid", ErrInvalidPolicy)
	}
	minimumThroughputBytes := policy.BandwidthBytes
	if minimumThroughputBytes <= 0 {
		minimumThroughputBytes = 512 * 1024
	}
	if minimumThroughputBytes > MaxThroughputSampleBytes {
		return CanonicalPolicySpec{}, fmt.Errorf("%w: throughput sample threshold is outside bounds", ErrInvalidPolicy)
	}

	allowDirect := false
	allowProxy := false
	for _, path := range allowed {
		if path.Type == PathTypeDirect {
			allowDirect = true
		} else {
			allowProxy = true
		}
	}
	parallel := uint8(2)
	allowHedge := true
	if fixed || len(allowed) == 1 || !policy.Enabled {
		parallel = 1
		allowHedge = false
	}
	spec := CanonicalPolicySpec{
		AdaptiveScope:   adaptiveScope,
		AllowedPaths:    allowed,
		EnforcementMode: enforcementMode,
		FallbackPermissions: FallbackPermissions{
			AllowDirect:        allowDirect,
			AllowHedge:         allowHedge,
			AllowProxy:         allowProxy,
			AllowReactiveProbe: policy.Enabled && len(allowed) > 1,
		},
		ForbiddenPaths:      []BoundPathRef{},
		GraphGeneration:     input.Graph.Generation,
		HedgeDelayMS:        tuning.hedgeDelayMS,
		HysteresisBPS:       tuning.hysteresisBPS,
		MaxParallelAttempts: parallel,
		MinimumHealthBPS:    tuning.minimumHealthBPS,
		OptimizationEnabled: policy.Enabled,
		PlanTTLSeconds:      uint32(ttl),
		PreferenceOrder:     append([]BoundPathRef(nil), preference...),
		ProbeBudget: ProbeBudget{
			ExpectedOutcome:        expected,
			FailureThreshold:       uint16(failureThreshold),
			MaxConcurrent:          tuning.probeConcurrent,
			MaxPerMinute:           tuning.probePerMinute,
			MinimumThroughputBytes: uint64(minimumThroughputBytes),
			TimeoutMS:              uint32(probeTimeout),
		},
		ProfileIdentity:  input.Graph.ProfileIdentity,
		SchemaVersion:    CanonicalPolicySchemaVersion,
		SwitchPenaltyBPS: tuning.switchPenaltyBPS,
		Weights:          tuning.weights,
	}
	if _, err := CanonicalPolicyBytes(spec); err != nil {
		return CanonicalPolicySpec{}, err
	}
	return spec, nil
}

func normalizeLegacyStrategy(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "balanced":
		return "balanced"
	case "latency_first":
		return "latency_first"
	case "sticky":
		return "sticky"
	case "bandwidth_first":
		return "bandwidth_first"
	case "manual_order":
		return "manual_order"
	case "":
		return "balanced"
	default:
		return ""
	}
}

// PrefersInteraction limits short-request defaults to the two presets that
// favor response time. Preserve explicit stability, bandwidth and manual order.
func (p CanonicalPolicySpec) PrefersInteraction() bool {
	return p.Weights == tuningForStrategy("balanced").weights || p.Weights == tuningForStrategy("latency_first").weights
}

func tuningForStrategy(strategy string) policyTuning {
	switch strategy {
	case "latency_first":
		return policyTuning{
			hedgeDelayMS: 150, hysteresisBPS: 250, minimumHealthBPS: 5_500,
			probeConcurrent: 2, probePerMinute: 20, switchPenaltyBPS: 500,
			weights: PolicyWeights{Availability: 2_500, ConnectLatency: 4_000, Stability: 1_200, JitterLoss: 1_200, Throughput: 600, MeteredCost: 500},
		}
	case "sticky":
		return policyTuning{
			hedgeDelayMS: 750, hysteresisBPS: 1_500, minimumHealthBPS: 7_000,
			probeConcurrent: 1, probePerMinute: 8, switchPenaltyBPS: 2_500,
			weights: PolicyWeights{Availability: 3_500, ConnectLatency: 1_200, Stability: 3_000, JitterLoss: 1_000, Throughput: 500, MeteredCost: 800},
		}
	case "bandwidth_first":
		return policyTuning{
			hedgeDelayMS: 500, hysteresisBPS: 700, minimumHealthBPS: 6_500,
			probeConcurrent: 1, probePerMinute: 8, switchPenaltyBPS: 1_200,
			weights: PolicyWeights{Availability: 2_500, ConnectLatency: 1_000, Stability: 1_500, JitterLoss: 500, Throughput: 4_000, MeteredCost: 500},
		}
	case "manual_order":
		return policyTuning{
			hedgeDelayMS: 400, hysteresisBPS: 5_000, minimumHealthBPS: 5_000,
			probeConcurrent: 1, probePerMinute: 10, switchPenaltyBPS: 5_000,
			weights: PolicyWeights{Availability: 10_000},
		}
	default:
		return policyTuning{
			hedgeDelayMS: 350, hysteresisBPS: 500, minimumHealthBPS: 6_000,
			probeConcurrent: 2, probePerMinute: 12, switchPenaltyBPS: 1_000,
			weights: PolicyWeights{Availability: 3_000, ConnectLatency: 2_400, Stability: 1_700, JitterLoss: 900, Throughput: 1_200, MeteredCost: 800},
		}
	}
}

func normalizedTTL(value int64) int64 {
	if value <= 0 {
		return 7 * 24 * 60 * 60
	}
	if value > MaxPolicyTTLSeconds {
		return MaxPolicyTTLSeconds + 1
	}
	return value
}

func normalizedProbeTimeout(value int) int {
	if value <= 0 {
		return 5_000
	}
	return value
}

func normalizedFailureThreshold(value int) int {
	if value <= 0 {
		return 2
	}
	return value
}

func policyExpectedCanonical(value string) string {
	return strings.TrimSpace(value)
}

func ownedBySelectedGroup(owners map[string]struct{}, selected map[string]struct{}) bool {
	for owner := range owners {
		if _, ok := selected[owner]; ok {
			return true
		}
	}
	return false
}
