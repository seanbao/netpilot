package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

func CanonicalPolicyBytes(spec CanonicalPolicySpec) ([]byte, error) {
	if err := validateCanonicalPolicyShape(spec); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("%w: canonical encode: %v", ErrInvalidPolicy, err)
	}
	if len(encoded) == 0 || len(encoded) > MaxCanonicalPolicyBytes {
		return nil, fmt.Errorf("%w: canonical payload exceeds %d bytes", ErrPolicyCapacity, MaxCanonicalPolicyBytes)
	}
	return encoded, nil
}

func CanonicalPolicySHA256(spec CanonicalPolicySpec) (string, error) {
	encoded, err := CanonicalPolicyBytes(spec)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func ValidateCanonicalPolicySpec(graph PathGraph, spec CanonicalPolicySpec) error {
	if err := validatePathGraph(graph); err != nil {
		return err
	}
	if spec.GraphGeneration != graph.Generation || spec.ProfileIdentity != graph.ProfileIdentity {
		return fmt.Errorf("%w: policy identity differs from graph", ErrGraphFence)
	}
	if err := validateCanonicalPolicyShape(spec); err != nil {
		return err
	}
	for _, collection := range [][]BoundPathRef{spec.AllowedPaths, spec.ForbiddenPaths, spec.PreferenceOrder} {
		for _, path := range collection {
			if err := validateBoundPath(graph, path); err != nil {
				return err
			}
			if !graphContainsPath(graph, path) {
				return fmt.Errorf("%w: policy path %s is outside graph", ErrGraphFence, boundPathKey(path))
			}
		}
	}
	return nil
}

func validateCanonicalPolicyShape(spec CanonicalPolicySpec) error {
	if spec.SchemaVersion != CanonicalPolicySchemaVersion || spec.GraphGeneration == 0 ||
		!validProfileIdentity(spec.ProfileIdentity.ID, spec.ProfileIdentity.ContentSHA256) ||
		!validAdaptiveScope(spec.AdaptiveScope) || !validRouteEnforcementMode(spec.EnforcementMode) {
		return fmt.Errorf("%w: schema, graph generation, or Profile identity is invalid", ErrInvalidPolicy)
	}
	if len(spec.AllowedPaths) == 0 || len(spec.AllowedPaths) > MaxPolicyPaths ||
		len(spec.ForbiddenPaths) > MaxPolicyPaths || len(spec.PreferenceOrder) != len(spec.AllowedPaths) {
		return fmt.Errorf("%w: path collection size is outside bounds", ErrPolicyCapacity)
	}
	allowed := make(map[string]BoundPathRef, len(spec.AllowedPaths))
	previous := ""
	allowDirect := false
	allowProxy := false
	for index, path := range spec.AllowedPaths {
		if !boundPathMatchesPolicy(spec, path) || !validPathTypeAndName(path.Type, path.Name) {
			return fmt.Errorf("%w: allowed path fence or shape is invalid", ErrGraphFence)
		}
		key := boundPathKey(path)
		if index > 0 && key <= previous {
			return fmt.Errorf("%w: allowed paths are not uniquely canonical", ErrInvalidPolicy)
		}
		previous = key
		allowed[key] = path
		if path.Type == PathTypeDirect {
			allowDirect = true
		} else {
			allowProxy = true
		}
	}
	previous = ""
	for index, path := range spec.ForbiddenPaths {
		if !boundPathMatchesPolicy(spec, path) || !validPathTypeAndName(path.Type, path.Name) {
			return fmt.Errorf("%w: forbidden path fence or shape is invalid", ErrGraphFence)
		}
		key := boundPathKey(path)
		if index > 0 && key <= previous {
			return fmt.Errorf("%w: forbidden paths are not uniquely canonical", ErrInvalidPolicy)
		}
		previous = key
		if _, overlap := allowed[key]; overlap {
			return fmt.Errorf("%w: path is both allowed and forbidden", ErrInvalidPolicy)
		}
	}
	preferenceSeen := make(map[string]struct{}, len(spec.PreferenceOrder))
	for _, path := range spec.PreferenceOrder {
		if !boundPathMatchesPolicy(spec, path) {
			return fmt.Errorf("%w: preference path fence is invalid", ErrGraphFence)
		}
		key := boundPathKey(path)
		if _, exists := allowed[key]; !exists {
			return fmt.Errorf("%w: preference path is not allowed", ErrInvalidPolicy)
		}
		if _, duplicate := preferenceSeen[key]; duplicate {
			return fmt.Errorf("%w: duplicate preference path", ErrInvalidPolicy)
		}
		preferenceSeen[key] = struct{}{}
	}
	if len(preferenceSeen) != len(allowed) {
		return fmt.Errorf("%w: preference order is incomplete", ErrInvalidPolicy)
	}
	if weightTotal(spec.Weights) != PolicyWeightScale || spec.Weights.Availability == 0 ||
		spec.MinimumHealthBPS > PolicyWeightScale || spec.SwitchPenaltyBPS > PolicyWeightScale ||
		spec.HysteresisBPS > PolicyWeightScale {
		return fmt.Errorf("%w: weights or thresholds are invalid", ErrInvalidPolicy)
	}
	if spec.HedgeDelayMS > 30_000 || spec.MaxParallelAttempts == 0 || spec.MaxParallelAttempts > 2 ||
		int(spec.MaxParallelAttempts) > len(spec.AllowedPaths) ||
		(spec.MaxParallelAttempts == 1) != !spec.FallbackPermissions.AllowHedge {
		return fmt.Errorf("%w: fallback attempt budget is invalid", ErrInvalidPolicy)
	}
	if spec.PlanTTLSeconds == 0 || spec.PlanTTLSeconds > MaxPolicyTTLSeconds {
		return fmt.Errorf("%w: plan TTL is invalid", ErrInvalidPolicy)
	}
	budget := spec.ProbeBudget
	if budget.FailureThreshold == 0 || budget.FailureThreshold > MaxPolicyFailureThreshold ||
		budget.MaxConcurrent == 0 || budget.MaxConcurrent > 4 || budget.MaxPerMinute == 0 ||
		budget.MaxPerMinute > 120 || budget.TimeoutMS == 0 || budget.TimeoutMS > MaxPolicyProbeTimeoutMS ||
		budget.MinimumThroughputBytes == 0 || budget.MinimumThroughputBytes > MaxThroughputSampleBytes ||
		budget.ExpectedOutcome == "" || len(budget.ExpectedOutcome) > 128 ||
		!utf8.ValidString(budget.ExpectedOutcome) {
		return fmt.Errorf("%w: probe budget is invalid", ErrInvalidPolicy)
	}
	if spec.FallbackPermissions.AllowDirect != allowDirect ||
		spec.FallbackPermissions.AllowProxy != allowProxy ||
		spec.FallbackPermissions.AllowReactiveProbe && len(spec.AllowedPaths) < 2 ||
		!spec.OptimizationEnabled && spec.MaxParallelAttempts != 1 {
		return fmt.Errorf("%w: fallback permissions contradict candidates", ErrInvalidPolicy)
	}
	return nil
}

func boundPathMatchesPolicy(spec CanonicalPolicySpec, path BoundPathRef) bool {
	return path.ProfileID == spec.ProfileIdentity.ID &&
		path.ProfileContentSHA256 == spec.ProfileIdentity.ContentSHA256 &&
		path.GraphGeneration == spec.GraphGeneration
}

func weightTotal(weights PolicyWeights) int {
	return int(weights.Availability) + int(weights.ConnectLatency) + int(weights.JitterLoss) +
		int(weights.MeteredCost) + int(weights.Stability) + int(weights.Throughput)
}
