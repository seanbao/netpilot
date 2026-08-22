package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	mihomocompiler "github.com/seanbao/netpilot/internal/compiler/mihomo"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

type RuntimeRoutePlanSnapshotResult struct {
	CanonicalPayload   []byte
	ProfileID          string
	Snapshot           routing.RoutePlanSnapshot
	SourceStateVersion model.StateVersion
}

// BuildRuntimeRoutePlanSnapshot produces the canonical, enforceable snapshot
// from the same Profile, PolicySpec, NetworkContext, PathHealth and Rank
// authority used by OP123. Imported rule matching stays in Mihomo; Core binds
// only the fallback and explicitly selected overlay rules to executable plans.
func BuildRuntimeRoutePlanSnapshot(
	req model.RuntimePathPlanRequest,
) (RuntimeRoutePlanSnapshotResult, error) {
	return buildRuntimeRoutePlanSnapshot(req, nil)
}

// BuildTargetAwareRuntimeRoutePlanSnapshot keeps the existing Rank authority and
// supplies only scoped target facts to its per-target input.
func BuildTargetAwareRuntimeRoutePlanSnapshot(req model.RuntimePathPlanRequest, evidence routing.TargetEvidenceSnapshot) (RuntimeRoutePlanSnapshotResult, error) {
	return buildRuntimeRoutePlanSnapshot(req, &evidence)
}

func buildRuntimeRoutePlanSnapshot(req model.RuntimePathPlanRequest, evidence *routing.TargetEvidenceSnapshot) (RuntimeRoutePlanSnapshotResult, error) {
	return buildRuntimeRoutePlanSnapshotForScope(req, evidence, routing.AdaptiveScopeFallbackOnly, true)
}

func buildRuntimeRoutePlanSnapshotForScope(req model.RuntimePathPlanRequest, evidence *routing.TargetEvidenceSnapshot, adaptiveScope routing.AdaptiveScope, includeLegacyTargetEntries bool) (RuntimeRoutePlanSnapshotResult, error) {
	config := req.RuntimeConfig
	if config == nil || config.Profile == nil || config.Profile.ID != config.ProfileID ||
		config.RuntimePolicy.ProfileID != config.ProfileID ||
		config.StateVersion.ValidateCommitted() != nil || req.NowUnixMS <= 0 {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: authoritative Profile, policy, version, or clock is invalid")
	}
	graph, err := routing.BuildPathGraph(
		config.Profile,
		runtimeProfileGraphGeneration(config.Profile.ContentSHA256),
	)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: build PathGraph: %w", err)
	}
	spec, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{
		AdaptiveScope:   adaptiveScope,
		EnforcementMode: routing.RouteEnforcementEnforce,
		Graph:           graph,
		RuntimePolicy:   config.RuntimePolicy,
	})
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: compile CanonicalPolicySpec: %w", err)
	}
	prepared, err := routing.PrepareRankContext(graph, spec)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: prepare Rank input: %w", err)
	}
	policySHA256, err := routing.CanonicalPolicySHA256(spec)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: hash CanonicalPolicySpec: %w", err)
	}
	network, err := runtimeRankNetworkContext(config, policySHA256, req.NetworkContext)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, err
	}
	health, err := runtimePathHealthSnapshot(spec, network, config.MetricSamples, req.NowUnixMS)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: reduce PathHealth: %w", err)
	}
	original, resolutionKind, err := runtimeSnapshotDefaultPath(graph, config.Profile)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, err
	}
	constraint, err := routing.ResolveRuleConstraint(routing.RuleConstraintResolutionInput{
		Graph:  graph,
		Policy: spec,
		Evidence: routing.RuleResolutionEvidence{
			Kind:                   resolutionKind,
			OriginalPath:           original,
			MatchedRuleFingerprint: runtimeSnapshotDefaultFingerprint(config.Profile, original, resolutionKind),
		},
	})
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: resolve fallback constraint: %w", err)
	}
	scope, err := routing.BuildCandidateScope(graph, spec, constraint)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: build fallback scope: %w", err)
	}
	plan, err := routing.Rank(routing.RankInput{
		Flow:           routing.FlowContext{MatchKey: routing.RouteMatchKey{Kind: "MATCH"}},
		Health:         health,
		Network:        network,
		NowUnixMS:      req.NowUnixMS,
		PlanGeneration: config.StateVersion.Generation,
		Prepared:       prepared,
	})
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: Rank fallback: %w", err)
	}
	// The legacy snapshot cannot prove a fixed predicate's original native
	// resolution. Only the catalog-bound post-match collection may execute it;
	// preserve all desired records, not synthetic first-candidate/fixed rules.
	entries := []routing.RoutePlanSnapshotEntry{}
	var learningScope *routing.RoutePlanLearningScope
	if evidence != nil {
		learningScope, err = routing.NewRoutePlanLearningScope(evidence.Scope, evidence.ScopeEpoch)
		if err != nil {
			return RuntimeRoutePlanSnapshotResult{}, err
		}
		if includeLegacyTargetEntries {
			targetEntries, targetErr := runtimeTargetSnapshotEntries(req, graph, spec, network, health, routing.RoutePlanSnapshotEntry{Constraint: constraint, Scope: scope, Plan: plan}, entries, *evidence)
			if targetErr != nil {
				return RuntimeRoutePlanSnapshotResult{}, targetErr
			}
			entries = append(entries, targetEntries...)
		}
	}
	snapshot, err := routing.BuildRoutePlanSnapshot(routing.RoutePlanSnapshotBuildInput{
		LearningScope: learningScope,
		Graph:         graph,
		Policy:        spec,
		Network:       network,
		Generation:    config.StateVersion.Generation,
		DefaultEntry: routing.RoutePlanSnapshotEntry{
			Constraint: constraint,
			Scope:      scope,
			Plan:       plan,
		},
		Entries: entries,
	})
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: build snapshot: %w", err)
	}
	payload, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, fmt.Errorf("runtime snapshot planner: encode snapshot: %w", err)
	}
	return RuntimeRoutePlanSnapshotResult{
		CanonicalPayload:   append([]byte(nil), payload...),
		ProfileID:          config.ProfileID,
		Snapshot:           snapshot,
		SourceStateVersion: config.StateVersion,
	}, nil
}

func runtimeSnapshotDefaultPath(
	graph routing.PathGraph,
	profile *model.Profile,
) (routing.BoundPathRef, routing.RuleResolutionKind, error) {
	target := "DIRECT"
	kind := routing.RuleResolutionUnmatched
	for _, rule := range profile.Rules {
		ruleKind := strings.ToUpper(strings.TrimSpace(rule.Kind))
		if ruleKind == "MATCH" || ruleKind == "FINAL" {
			var err error
			target, err = runtimeSnapshotFallbackPolicy(rule)
			if err != nil {
				return routing.BoundPathRef{}, "", err
			}
			kind = routing.RuleResolutionProfileFallback
			break
		}
	}
	for _, root := range graph.Roots {
		if root.Path.Type == routing.PathTypeDirect && strings.EqualFold(target, "DIRECT") {
			return root.Path, kind, nil
		}
		if root.Path.Type != routing.PathTypeDirect && root.Path.Name == target {
			return root.Path, kind, nil
		}
		for _, member := range root.Members {
			if member.Name == target {
				return member, kind, nil
			}
		}
	}
	return routing.BoundPathRef{}, "", fmt.Errorf("runtime snapshot planner: YAML fallback target %q is not a routable PathGraph path", target)
}

// Older imported Profiles put MATCH's second field in Target and left Policy
// empty. Read that projection without rewriting the profile or its raw YAML.
// Conflicting or missing metadata must never match DIRECT's empty Name.
func runtimeSnapshotFallbackPolicy(rule model.RouteRule) (string, error) {
	policy := strings.TrimSpace(rule.Policy)
	legacyTarget := strings.TrimSpace(rule.Target)
	if raw := strings.TrimSpace(rule.Raw); raw != "" {
		parts := strings.Split(raw, ",")
		if len(parts) < 2 || !strings.EqualFold(strings.TrimSpace(parts[0]), strings.TrimSpace(rule.Kind)) {
			return "", fmt.Errorf("runtime snapshot planner: fallback raw rule differs from metadata")
		}
		original := strings.TrimSpace(parts[1])
		if original == "" || policy != "" && policy != original || legacyTarget != "" && legacyTarget != original {
			return "", fmt.Errorf("runtime snapshot planner: fallback original path is missing or contradictory")
		}
		return original, nil
	}
	if policy != "" && legacyTarget != "" && policy != legacyTarget {
		return "", fmt.Errorf("runtime snapshot planner: fallback target and policy disagree")
	}
	if policy == "" {
		policy = legacyTarget
	}
	if policy == "" {
		return "", fmt.Errorf("runtime snapshot planner: fallback original path is empty")
	}
	return policy, nil
}

func runtimeSnapshotBoundPath(
	graph routing.PathGraph,
	path model.PathRef,
) (routing.BoundPathRef, error) {
	wantType := routing.PathType(path.Type)
	if path.Type == "group" {
		wantType = routing.PathTypeProxyGroup
	}
	for _, root := range graph.Roots {
		if root.Path.Type == wantType && root.Path.Name == path.Name {
			return root.Path, nil
		}
		for _, member := range root.Members {
			if member.Type == wantType && member.Name == path.Name {
				return member, nil
			}
		}
	}
	return routing.BoundPathRef{}, fmt.Errorf("path %s:%s is outside PathGraph", path.Type, path.Name)
}

func runtimeSnapshotDefaultFingerprint(
	profile *model.Profile,
	path routing.BoundPathRef,
	kind routing.RuleResolutionKind,
) string {
	if kind == routing.RuleResolutionProfileFallback {
		value, err := mihomocompiler.RuntimeRuleFingerprint("MATCH", "", model.PathRef{Type: string(path.Type), Name: path.Name})
		if err == nil {
			return value
		}
	}
	original := path.Name
	if path.Type == routing.PathTypeDirect {
		original = "DIRECT"
	}
	digest := sha256.New()
	for _, part := range []string{string(kind), "rule", "", "", "", original, ""} {
		_, _ = digest.Write([]byte(part))
		_, _ = digest.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil))
}
