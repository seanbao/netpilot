package routing

import "fmt"

type pathIdentity struct {
	name     string
	pathType PathType
}

func PrepareRankContext(graph PathGraph, policy CanonicalPolicySpec) (PreparedRankContext, error) {
	if err := validatePathGraph(graph); err != nil {
		return PreparedRankContext{}, err
	}
	if err := ValidateCanonicalPolicySpec(graph, policy); err != nil {
		return PreparedRankContext{}, err
	}
	graphSHA256, err := PathGraphSHA256(graph)
	if err != nil {
		return PreparedRankContext{}, err
	}
	policySHA256, err := CanonicalPolicySHA256(policy)
	if err != nil {
		return PreparedRankContext{}, err
	}
	graph = clonePreparedPathGraph(graph)
	policy = clonePreparedPolicy(policy)
	graphPaths := make(map[pathIdentity]struct{}, len(graph.Roots)+MaxPolicyPaths)
	for _, root := range graph.Roots {
		graphPaths[pathIdentityOf(root.Path)] = struct{}{}
		for _, member := range root.Members {
			graphPaths[pathIdentityOf(member)] = struct{}{}
		}
	}
	allowed := append([]BoundPathRef(nil), policy.AllowedPaths...)
	forbidden := make(map[pathIdentity]struct{}, len(policy.ForbiddenPaths))
	for _, path := range policy.ForbiddenPaths {
		forbidden[pathIdentityOf(path)] = struct{}{}
	}
	preference := make(map[pathIdentity]int, len(policy.PreferenceOrder))
	for index, path := range policy.PreferenceOrder {
		preference[pathIdentityOf(path)] = index
	}
	prepared := PreparedRankContext{
		allowed:      allowed,
		forbidden:    forbidden,
		graph:        graph,
		graphPaths:   graphPaths,
		graphSHA256:  graphSHA256,
		policy:       policy,
		policySHA256: policySHA256,
		preference:   preference,
		ready:        true,
	}
	if err := validatePreparedRankContext(prepared); err != nil {
		return PreparedRankContext{}, err
	}
	return prepared, nil
}

func validatePreparedRankContext(value PreparedRankContext) error {
	if !value.ready || value.graph.SchemaVersion != PathGraphSchemaVersion ||
		value.policy.SchemaVersion != CanonicalPolicySchemaVersion ||
		!validSHA256(value.graphSHA256) || !validSHA256(value.policySHA256) ||
		len(value.allowed) == 0 || len(value.allowed) > MaxPolicyPaths ||
		len(value.graphPaths) == 0 || len(value.preference) != len(value.allowed) {
		return fmt.Errorf("%w: prepared canonical context is invalid", ErrInvalidRankInput)
	}
	return nil
}

func clonePreparedPathGraph(value PathGraph) PathGraph {
	value.Roots = cloneSlicePreservingNil(value.Roots)
	for index := range value.Roots {
		value.Roots[index].Members = cloneSlicePreservingNil(value.Roots[index].Members)
	}
	return value
}

func clonePreparedPolicy(value CanonicalPolicySpec) CanonicalPolicySpec {
	value.AllowedPaths = cloneSlicePreservingNil(value.AllowedPaths)
	value.ForbiddenPaths = cloneSlicePreservingNil(value.ForbiddenPaths)
	value.PreferenceOrder = cloneSlicePreservingNil(value.PreferenceOrder)
	return value
}

func cloneSlicePreservingNil[T any](value []T) []T {
	if value == nil {
		return nil
	}
	result := make([]T, len(value))
	copy(result, value)
	return result
}

func pathIdentityOf(path BoundPathRef) pathIdentity {
	return pathIdentity{name: path.Name, pathType: path.Type}
}

func compareBoundPath(left BoundPathRef, right BoundPathRef) int {
	if left.Type < right.Type {
		return -1
	}
	if left.Type > right.Type {
		return 1
	}
	if left.Name < right.Name {
		return -1
	}
	if left.Name > right.Name {
		return 1
	}
	return 0
}
