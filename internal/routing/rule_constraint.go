package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
)

const (
	RuleConstraintSchemaVersion     uint32 = 1
	MaxCanonicalRuleConstraintBytes        = 512 * 1024
)

var (
	ErrInvalidRuleConstraint = errors.New("adaptive routing: rule constraint is invalid")
	ErrRuleConstraintFence   = errors.New("adaptive routing: rule constraint fence mismatch")
	ErrNoCandidateScope      = errors.New("adaptive routing: rule constraint has no candidate scope")
)

type AdaptiveScope string

const (
	AdaptiveScopeFallbackOnly  AdaptiveScope = "fallback_only"
	AdaptiveScopeSelectedRules AdaptiveScope = "selected_rules"
	// AllRules treats ordinary imported rules as the baseline preference.
	// The Core must still bind the actual match and path graph; it is not a
	// wildcard grant for a data-plane selector to invent candidates.
	AdaptiveScopeAllRules AdaptiveScope = "all_rules"
)

type RouteEnforcementMode string

const (
	RouteEnforcementObserve RouteEnforcementMode = "observe"
	RouteEnforcementEnforce RouteEnforcementMode = "enforce"
)

type RuleConstraintClass string

const (
	RuleConstraintFixed    RuleConstraintClass = "fixed"
	RuleConstraintAdaptive RuleConstraintClass = "adaptive"
	RuleConstraintFallback RuleConstraintClass = "fallback"
)

type RuleConstraintSource string

const (
	RuleConstraintSourceFixedOverlay      RuleConstraintSource = "fixed_overlay"
	RuleConstraintSourceSelectedRule      RuleConstraintSource = "selected_rule"
	RuleConstraintSourceImportedRule      RuleConstraintSource = "imported_rule"
	RuleConstraintSourceProfileFallback   RuleConstraintSource = "profile_fallback"
	RuleConstraintSourceEngineMode        RuleConstraintSource = "engine_mode"
	RuleConstraintSourceResolutionMissing RuleConstraintSource = "resolution_missing"
)

type RuleResolutionKind string

const (
	RuleResolutionConcreteRule    RuleResolutionKind = "concrete_rule"
	RuleResolutionProfileFallback RuleResolutionKind = "profile_fallback"
	RuleResolutionUnmatched       RuleResolutionKind = "unmatched"
	RuleResolutionEngineMode      RuleResolutionKind = "engine_mode"
	RuleResolutionSpecialProxy    RuleResolutionKind = "special_proxy"
	RuleResolutionMissing         RuleResolutionKind = "resolution_missing"
)

// RuleResolutionEvidence is the typed input at the real rule-match boundary.
// It carries no hostname-only inference: OriginalPath and the rule fingerprint
// must come from the data-plane match, a NetPilot rule owner, or an explicit
// fail-closed resolution-missing projection.
type RuleResolutionEvidence struct {
	MatchedRuleFingerprint string             `json:"matched_rule_fingerprint"`
	Kind                   RuleResolutionKind `json:"kind"`
	OriginalPath           BoundPathRef       `json:"original_path"`
}

// SelectedRuleConstraint is Core-owned metadata joined to data-plane evidence
// by the exact rule fingerprint. The data plane never supplies these paths.
type SelectedRuleConstraint struct {
	CandidatePaths         []BoundPathRef `json:"candidate_paths"`
	FixedPath              *BoundPathRef  `json:"fixed_path,omitempty"`
	ForbiddenPaths         []BoundPathRef `json:"forbidden_paths"`
	MatchedRuleFingerprint string         `json:"matched_rule_fingerprint"`
}

type RuleConstraintResolutionInput struct {
	Evidence     RuleResolutionEvidence
	Graph        PathGraph
	Policy       CanonicalPolicySpec
	SelectedRule *SelectedRuleConstraint
}

// RuleConstraint is the only canonical flow-level routing boundary. Its class
// may shrink candidates but never selects a different ranker or executor.
type RuleConstraint struct {
	AllowedPaths           []BoundPathRef       `json:"allowed_paths"`
	Class                  RuleConstraintClass  `json:"class"`
	EnforcementMode        RouteEnforcementMode `json:"enforcement_mode"`
	ForbiddenPaths         []BoundPathRef       `json:"forbidden_paths"`
	GraphGeneration        uint64               `json:"graph_generation"`
	MatchedRuleFingerprint string               `json:"matched_rule_fingerprint"`
	OriginalPath           BoundPathRef         `json:"original_path"`
	ProfileIdentity        ProfileIdentity      `json:"profile_identity"`
	SchemaVersion          uint32               `json:"schema_version"`
	Source                 RuleConstraintSource `json:"source"`
}

// CandidateScope is a deterministic boundary projection consumed by Rank. It
// does not score, probe, or choose a primary candidate.
type CandidateScope struct {
	Candidates             []BoundPathRef       `json:"candidates"`
	Class                  RuleConstraintClass  `json:"class"`
	EnforcementMode        RouteEnforcementMode `json:"enforcement_mode"`
	MatchedRuleFingerprint string               `json:"matched_rule_fingerprint"`
	OriginalPath           BoundPathRef         `json:"original_path"`
	Source                 RuleConstraintSource `json:"source"`
}

func ResolveRuleConstraint(input RuleConstraintResolutionInput) (RuleConstraint, error) {
	if err := validatePathGraph(input.Graph); err != nil {
		return RuleConstraint{}, err
	}
	if err := ValidateCanonicalPolicySpec(input.Graph, input.Policy); err != nil {
		return RuleConstraint{}, err
	}
	if !validRuleResolutionKind(input.Evidence.Kind) {
		return RuleConstraint{}, fmt.Errorf("%w: data-plane resolution kind is unsupported", ErrInvalidRuleConstraint)
	}
	if err := validateRuleEvidencePath(input.Graph, input.Evidence.OriginalPath); err != nil {
		return RuleConstraint{}, err
	}
	fingerprint := input.Evidence.MatchedRuleFingerprint
	if input.Evidence.Kind == RuleResolutionMissing {
		if fingerprint != "" || input.SelectedRule != nil {
			return RuleConstraint{}, fmt.Errorf("%w: missing resolution cannot claim rule metadata", ErrInvalidRuleConstraint)
		}
		fingerprint = missingResolutionFingerprint(input.Graph, input.Evidence.OriginalPath)
	} else if !validSHA256(fingerprint) {
		return RuleConstraint{}, fmt.Errorf("%w: matched rule fingerprint is invalid", ErrInvalidRuleConstraint)
	}

	class, source, candidates, forbidden, err := resolveRuleConstraintMetadata(input, fingerprint)
	if err != nil {
		return RuleConstraint{}, err
	}
	allowed := []BoundPathRef{input.Evidence.OriginalPath}
	switch class {
	case RuleConstraintAdaptive:
		if len(candidates) == 0 {
			return RuleConstraint{}, fmt.Errorf("%w: selected rule has no candidate boundary", ErrNoCandidateScope)
		}
		allowed = candidates
	case RuleConstraintFallback:
		allowed = append([]BoundPathRef(nil), input.Policy.AllowedPaths...)
	case RuleConstraintFixed:
	default:
		return RuleConstraint{}, fmt.Errorf("%w: resolved class is unsupported", ErrInvalidRuleConstraint)
	}

	constraint := RuleConstraint{
		AllowedPaths:           append([]BoundPathRef(nil), allowed...),
		Class:                  class,
		EnforcementMode:        input.Policy.EnforcementMode,
		ForbiddenPaths:         append([]BoundPathRef(nil), forbidden...),
		GraphGeneration:        input.Graph.Generation,
		MatchedRuleFingerprint: fingerprint,
		OriginalPath:           input.Evidence.OriginalPath,
		ProfileIdentity:        input.Graph.ProfileIdentity,
		SchemaVersion:          RuleConstraintSchemaVersion,
		Source:                 source,
	}
	if _, err := CanonicalRuleConstraintBytes(constraint); err != nil {
		return RuleConstraint{}, err
	}
	if err := ValidateRuleConstraint(input.Graph, input.Policy, constraint); err != nil {
		return RuleConstraint{}, err
	}
	return constraint, nil
}

func resolveRuleConstraintMetadata(
	input RuleConstraintResolutionInput,
	fingerprint string,
) (RuleConstraintClass, RuleConstraintSource, []BoundPathRef, []BoundPathRef, error) {
	if input.SelectedRule != nil {
		selection := input.SelectedRule
		if selection.MatchedRuleFingerprint != fingerprint ||
			(input.Evidence.Kind != RuleResolutionConcreteRule &&
				input.Evidence.Kind != RuleResolutionProfileFallback) {
			return "", "", nil, nil, fmt.Errorf("%w: selected rule does not match data-plane evidence", ErrRuleConstraintFence)
		}
		if len(selection.CandidatePaths) > MaxPolicyPaths || len(selection.ForbiddenPaths) > MaxPolicyPaths {
			return "", "", nil, nil, fmt.Errorf("%w: selected rule path collection exceeds %d", ErrInvalidRuleConstraint, MaxPolicyPaths)
		}
		candidates, err := canonicalRulePaths(input.Graph, selection.CandidatePaths)
		if err != nil {
			return "", "", nil, nil, err
		}
		forbidden, err := canonicalRulePaths(input.Graph, selection.ForbiddenPaths)
		if err != nil {
			return "", "", nil, nil, err
		}
		if selection.FixedPath != nil {
			if len(candidates) != 0 || len(forbidden) != 0 || *selection.FixedPath != input.Evidence.OriginalPath {
				return "", "", nil, nil, fmt.Errorf("%w: fixed selected rule differs from actual original path", ErrRuleConstraintFence)
			}
			if err := validateRuleEvidencePath(input.Graph, *selection.FixedPath); err != nil {
				return "", "", nil, nil, err
			}
			return RuleConstraintFixed, RuleConstraintSourceFixedOverlay, nil, nil, nil
		}
		if len(candidates) == 0 {
			return "", "", nil, nil, fmt.Errorf("%w: selected rule has no fixed or candidate path", ErrNoCandidateScope)
		}
		if input.Policy.AdaptiveScope == AdaptiveScopeSelectedRules || input.Policy.AdaptiveScope == AdaptiveScopeAllRules {
			return RuleConstraintAdaptive, RuleConstraintSourceSelectedRule, candidates, forbidden, nil
		}
		return RuleConstraintFixed, RuleConstraintSourceSelectedRule, nil, nil, nil
	}

	switch input.Evidence.Kind {
	case RuleResolutionProfileFallback, RuleResolutionUnmatched:
		return RuleConstraintFallback, RuleConstraintSourceProfileFallback, nil, nil, nil
	case RuleResolutionConcreteRule:
		if input.Policy.AdaptiveScope == AdaptiveScopeAllRules {
			return RuleConstraintAdaptive, RuleConstraintSourceImportedRule,
				append([]BoundPathRef(nil), input.Policy.AllowedPaths...), nil, nil
		}
		return RuleConstraintFixed, RuleConstraintSourceImportedRule, nil, nil, nil
	case RuleResolutionEngineMode, RuleResolutionSpecialProxy:
		return RuleConstraintFixed, RuleConstraintSourceEngineMode, nil, nil, nil
	case RuleResolutionMissing:
		return RuleConstraintFixed, RuleConstraintSourceResolutionMissing, nil, nil, nil
	default:
		return "", "", nil, nil, fmt.Errorf("%w: resolution kind is unsupported", ErrInvalidRuleConstraint)
	}
}

func BuildCandidateScope(
	graph PathGraph,
	policy CanonicalPolicySpec,
	constraint RuleConstraint,
) (CandidateScope, error) {
	if err := ValidateRuleConstraint(graph, policy, constraint); err != nil {
		return CandidateScope{}, err
	}
	var candidates []BoundPathRef
	if constraint.Class == RuleConstraintFixed {
		candidates = []BoundPathRef{constraint.OriginalPath}
	} else {
		allowed := make(map[string]struct{}, len(constraint.AllowedPaths))
		for _, path := range constraint.AllowedPaths {
			allowed[boundPathKey(path)] = struct{}{}
		}
		forbidden := make(map[string]struct{}, len(policy.ForbiddenPaths)+len(constraint.ForbiddenPaths))
		for _, path := range policy.ForbiddenPaths {
			forbidden[boundPathKey(path)] = struct{}{}
		}
		for _, path := range constraint.ForbiddenPaths {
			forbidden[boundPathKey(path)] = struct{}{}
		}
		candidates = make([]BoundPathRef, 0, len(allowed))
		for _, path := range policy.PreferenceOrder {
			key := boundPathKey(path)
			if _, ok := allowed[key]; !ok {
				continue
			}
			if _, blocked := forbidden[key]; blocked {
				continue
			}
			candidates = append(candidates, path)
		}
	}
	if len(candidates) == 0 || len(candidates) > MaxPolicyPaths {
		return CandidateScope{}, ErrNoCandidateScope
	}
	return CandidateScope{
		Candidates:             append([]BoundPathRef(nil), candidates...),
		Class:                  constraint.Class,
		EnforcementMode:        constraint.EnforcementMode,
		MatchedRuleFingerprint: constraint.MatchedRuleFingerprint,
		OriginalPath:           constraint.OriginalPath,
		Source:                 constraint.Source,
	}, nil
}

func CanonicalRuleConstraintBytes(constraint RuleConstraint) ([]byte, error) {
	if err := validateRuleConstraintShape(constraint); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(constraint)
	if err != nil {
		return nil, fmt.Errorf("%w: canonical encode: %v", ErrInvalidRuleConstraint, err)
	}
	if len(encoded) == 0 || len(encoded) > MaxCanonicalRuleConstraintBytes {
		return nil, fmt.Errorf("%w: canonical payload exceeds %d bytes", ErrInvalidRuleConstraint, MaxCanonicalRuleConstraintBytes)
	}
	return encoded, nil
}

func ValidateRuleConstraint(graph PathGraph, policy CanonicalPolicySpec, constraint RuleConstraint) error {
	if err := validatePathGraph(graph); err != nil {
		return err
	}
	if err := ValidateCanonicalPolicySpec(graph, policy); err != nil {
		return err
	}
	if constraint.GraphGeneration != graph.Generation || constraint.ProfileIdentity != graph.ProfileIdentity {
		return fmt.Errorf("%w: constraint identity differs from graph", ErrRuleConstraintFence)
	}
	if constraint.EnforcementMode != policy.EnforcementMode ||
		(constraint.Class == RuleConstraintAdaptive && policy.AdaptiveScope != AdaptiveScopeSelectedRules && policy.AdaptiveScope != AdaptiveScopeAllRules) ||
		(constraint.Class == RuleConstraintAdaptive && constraint.Source == RuleConstraintSourceImportedRule && policy.AdaptiveScope != AdaptiveScopeAllRules) {
		return fmt.Errorf("%w: constraint differs from policy scope or enforcement", ErrRuleConstraintFence)
	}
	if err := validateRuleConstraintShape(constraint); err != nil {
		return err
	}
	for _, collection := range [][]BoundPathRef{
		{constraint.OriginalPath},
		constraint.AllowedPaths,
		constraint.ForbiddenPaths,
	} {
		for _, path := range collection {
			if err := validateRuleEvidencePath(graph, path); err != nil {
				return err
			}
		}
	}
	if constraint.Class == RuleConstraintFixed {
		for _, path := range policy.ForbiddenPaths {
			if path == constraint.OriginalPath {
				return fmt.Errorf("%w: fixed original path is forbidden by policy", ErrRuleConstraintFence)
			}
		}
		return nil
	}
	policyAllowed := make(map[string]struct{}, len(policy.AllowedPaths))
	for _, path := range policy.AllowedPaths {
		policyAllowed[boundPathKey(path)] = struct{}{}
	}
	for _, path := range constraint.AllowedPaths {
		if _, ok := policyAllowed[boundPathKey(path)]; !ok {
			return fmt.Errorf("%w: adaptive candidate is outside policy", ErrRuleConstraintFence)
		}
	}
	for _, path := range constraint.ForbiddenPaths {
		if _, ok := policyAllowed[boundPathKey(path)]; !ok {
			return fmt.Errorf("%w: forbidden candidate is outside policy", ErrRuleConstraintFence)
		}
	}
	if constraint.Class == RuleConstraintFallback &&
		!sameBoundPathCollection(constraint.AllowedPaths, policy.AllowedPaths) {
		return fmt.Errorf("%w: fallback candidates differ from policy", ErrRuleConstraintFence)
	}
	if constraint.Class == RuleConstraintAdaptive && constraint.Source == RuleConstraintSourceImportedRule &&
		(!sameBoundPathCollection(constraint.AllowedPaths, policy.AllowedPaths) || len(constraint.ForbiddenPaths) != 0) {
		return fmt.Errorf("%w: imported rule candidates differ from all-rules policy", ErrRuleConstraintFence)
	}
	return nil
}

func validateRuleConstraintShape(constraint RuleConstraint) error {
	if constraint.SchemaVersion != RuleConstraintSchemaVersion || constraint.GraphGeneration == 0 ||
		!validProfileIdentity(constraint.ProfileIdentity.ID, constraint.ProfileIdentity.ContentSHA256) ||
		!validRuleConstraintClass(constraint.Class) || !validRuleConstraintSource(constraint.Source) ||
		!validRouteEnforcementMode(constraint.EnforcementMode) || !validSHA256(constraint.MatchedRuleFingerprint) {
		return fmt.Errorf("%w: schema, identity, class, source, enforcement, or fingerprint is invalid", ErrInvalidRuleConstraint)
	}
	if !boundPathMatchesConstraint(constraint, constraint.OriginalPath) || len(constraint.AllowedPaths) == 0 ||
		len(constraint.AllowedPaths) > MaxPolicyPaths || len(constraint.ForbiddenPaths) > MaxPolicyPaths {
		return fmt.Errorf("%w: original path or collection size is invalid", ErrInvalidRuleConstraint)
	}
	if err := validateCanonicalConstraintPaths(constraint, constraint.AllowedPaths); err != nil {
		return err
	}
	if err := validateCanonicalConstraintPaths(constraint, constraint.ForbiddenPaths); err != nil {
		return err
	}
	switch constraint.Class {
	case RuleConstraintFixed:
		if len(constraint.AllowedPaths) != 1 || constraint.AllowedPaths[0] != constraint.OriginalPath ||
			len(constraint.ForbiddenPaths) != 0 || constraint.Source == RuleConstraintSourceProfileFallback {
			return fmt.Errorf("%w: fixed constraint contradicts its source or original path", ErrInvalidRuleConstraint)
		}
	case RuleConstraintAdaptive:
		if constraint.Source != RuleConstraintSourceSelectedRule && constraint.Source != RuleConstraintSourceImportedRule {
			return fmt.Errorf("%w: only selected or imported rules may be adaptive", ErrInvalidRuleConstraint)
		}
	case RuleConstraintFallback:
		if constraint.Source != RuleConstraintSourceProfileFallback {
			return fmt.Errorf("%w: only profile fallback may use fallback class", ErrInvalidRuleConstraint)
		}
	default:
		return fmt.Errorf("%w: class is unsupported", ErrInvalidRuleConstraint)
	}
	return nil
}

func validateCanonicalConstraintPaths(constraint RuleConstraint, paths []BoundPathRef) error {
	previous := ""
	for index, path := range paths {
		if !boundPathMatchesConstraint(constraint, path) || !validPathTypeAndName(path.Type, path.Name) {
			return fmt.Errorf("%w: path fence or shape is invalid", ErrRuleConstraintFence)
		}
		key := boundPathKey(path)
		if index > 0 && key <= previous {
			return fmt.Errorf("%w: paths are not uniquely canonical", ErrInvalidRuleConstraint)
		}
		previous = key
	}
	return nil
}

func canonicalRulePaths(graph PathGraph, paths []BoundPathRef) ([]BoundPathRef, error) {
	result := append([]BoundPathRef(nil), paths...)
	for _, path := range result {
		if err := validateRuleEvidencePath(graph, path); err != nil {
			return nil, err
		}
	}
	sort.Slice(result, func(i, j int) bool { return boundPathKey(result[i]) < boundPathKey(result[j]) })
	for index := 1; index < len(result); index++ {
		if boundPathKey(result[index-1]) == boundPathKey(result[index]) {
			return nil, fmt.Errorf("%w: duplicate evidence path", ErrInvalidRuleConstraint)
		}
	}
	return result, nil
}

func validateRuleEvidencePath(graph PathGraph, path BoundPathRef) error {
	if err := validateBoundPath(graph, path); err != nil {
		return fmt.Errorf("%w: %v", ErrRuleConstraintFence, err)
	}
	if !graphContainsPath(graph, path) {
		return fmt.Errorf("%w: path %s is outside graph", ErrRuleConstraintFence, boundPathKey(path))
	}
	return nil
}

func validAdaptiveScope(value AdaptiveScope) bool {
	return value == AdaptiveScopeFallbackOnly || value == AdaptiveScopeSelectedRules || value == AdaptiveScopeAllRules
}

func validRuleResolutionKind(value RuleResolutionKind) bool {
	switch value {
	case RuleResolutionConcreteRule,
		RuleResolutionProfileFallback,
		RuleResolutionUnmatched,
		RuleResolutionEngineMode,
		RuleResolutionSpecialProxy,
		RuleResolutionMissing:
		return true
	default:
		return false
	}
}

func validRouteEnforcementMode(value RouteEnforcementMode) bool {
	return value == RouteEnforcementObserve || value == RouteEnforcementEnforce
}

func validRuleConstraintClass(value RuleConstraintClass) bool {
	return value == RuleConstraintFixed || value == RuleConstraintAdaptive || value == RuleConstraintFallback
}

func validRuleConstraintSource(value RuleConstraintSource) bool {
	switch value {
	case RuleConstraintSourceFixedOverlay,
		RuleConstraintSourceSelectedRule,
		RuleConstraintSourceImportedRule,
		RuleConstraintSourceProfileFallback,
		RuleConstraintSourceEngineMode,
		RuleConstraintSourceResolutionMissing:
		return true
	default:
		return false
	}
}

func boundPathMatchesConstraint(constraint RuleConstraint, path BoundPathRef) bool {
	return path.ProfileID == constraint.ProfileIdentity.ID &&
		path.ProfileContentSHA256 == constraint.ProfileIdentity.ContentSHA256 &&
		path.GraphGeneration == constraint.GraphGeneration
}

func missingResolutionFingerprint(graph PathGraph, original BoundPathRef) string {
	payload := "rule-resolution-missing-v1\x00" + graph.ProfileIdentity.ID + "\x00" +
		graph.ProfileIdentity.ContentSHA256 + "\x00" + strconv.FormatUint(graph.Generation, 10) + "\x00" +
		boundPathKey(original)
	digest := sha256.Sum256([]byte(payload))
	return "sha256:" + hex.EncodeToString(digest[:])
}

func sameBoundPathCollection(left []BoundPathRef, right []BoundPathRef) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
