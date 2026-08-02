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
		AdaptiveScope:   routing.AdaptiveScopeFallbackOnly,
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
	entries, err := runtimeSnapshotOverlayEntries(
		config,
		graph,
		network,
		req.NowUnixMS,
	)
	if err != nil {
		return RuntimeRoutePlanSnapshotResult{}, err
	}
	snapshot, err := routing.BuildRoutePlanSnapshot(routing.RoutePlanSnapshotBuildInput{
		Graph:      graph,
		Policy:     spec,
		Network:    network,
		Generation: config.StateVersion.Generation,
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

func runtimeSnapshotOverlayEntries(
	config *model.RuntimeConfig,
	graph routing.PathGraph,
	baseNetwork routing.NetworkContext,
	nowUnixMS int64,
) ([]routing.RoutePlanSnapshotEntry, error) {
	entries := make([]routing.RoutePlanSnapshotEntry, 0, len(config.RuleOverlays))
	seenFingerprints := make(map[string]struct{}, len(config.RuleOverlays))
	for index := range config.RuleOverlays {
		overlay := &config.RuleOverlays[index]
		if !overlay.Enabled {
			continue
		}
		var original model.PathRef
		switch {
		case overlay.FixedPath != nil:
			original = *overlay.FixedPath
		case len(overlay.CandidatePaths) > 0:
			original = overlay.CandidatePaths[0]
		default:
			return nil, fmt.Errorf("runtime snapshot planner: overlay %q has no executable path", overlay.ID)
		}
		fingerprint, err := mihomocompiler.RuntimeRuleFingerprint(
			overlay.Kind,
			overlay.Value,
			original,
		)
		if err != nil {
			return nil, fmt.Errorf("runtime snapshot planner: fingerprint overlay %q: %w", overlay.ID, err)
		}
		// Mihomo resolves identical rules by first match. Keep the first Core
		// overlay for the same executable fingerprint so the snapshot mirrors
		// that precedence and remains representable as a single lookup table.
		if _, duplicate := seenFingerprints[fingerprint]; duplicate {
			continue
		}
		seenFingerprints[fingerprint] = struct{}{}
		adaptiveScope := routing.AdaptiveScopeFallbackOnly
		if overlay.FixedPath == nil {
			adaptiveScope = routing.AdaptiveScopeSelectedRules
		}
		entryPolicy, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{
			AdaptiveScope:   adaptiveScope,
			EnforcementMode: routing.RouteEnforcementEnforce,
			Graph:           graph,
			Overlay:         overlay,
			RuntimePolicy:   config.RuntimePolicy,
		})
		if err != nil {
			return nil, fmt.Errorf("runtime snapshot planner: compile overlay %q policy: %w", overlay.ID, err)
		}
		originalPath, err := runtimeSnapshotBoundPath(graph, original)
		if err != nil {
			return nil, fmt.Errorf("runtime snapshot planner: overlay %q original path: %w", overlay.ID, err)
		}
		selection := &routing.SelectedRuleConstraint{MatchedRuleFingerprint: fingerprint}
		if overlay.FixedPath != nil {
			fixed := originalPath
			selection.FixedPath = &fixed
		} else {
			selection.CandidatePaths = append(
				[]routing.BoundPathRef(nil),
				entryPolicy.PreferenceOrder...,
			)
		}
		resolutionKind := routing.RuleResolutionConcreteRule
		if strings.EqualFold(strings.TrimSpace(overlay.Kind), "MATCH") {
			resolutionKind = routing.RuleResolutionProfileFallback
		}
		constraint, err := routing.ResolveRuleConstraint(routing.RuleConstraintResolutionInput{
			Graph:  graph,
			Policy: entryPolicy,
			Evidence: routing.RuleResolutionEvidence{
				Kind:                   resolutionKind,
				OriginalPath:           originalPath,
				MatchedRuleFingerprint: fingerprint,
			},
			SelectedRule: selection,
		})
		if err != nil {
			return nil, fmt.Errorf("runtime snapshot planner: resolve overlay %q constraint: %w", overlay.ID, err)
		}
		scope, err := routing.BuildCandidateScope(graph, entryPolicy, constraint)
		if err != nil {
			return nil, fmt.Errorf("runtime snapshot planner: build overlay %q scope: %w", overlay.ID, err)
		}
		entryPolicySHA, err := routing.CanonicalPolicySHA256(entryPolicy)
		if err != nil {
			return nil, err
		}
		entryNetwork := baseNetwork
		entryNetwork.PolicySHA256 = entryPolicySHA
		health, err := runtimePathHealthSnapshot(
			entryPolicy,
			entryNetwork,
			config.MetricSamples,
			nowUnixMS,
		)
		if err != nil {
			return nil, fmt.Errorf("runtime snapshot planner: reduce overlay %q health: %w", overlay.ID, err)
		}
		prepared, err := routing.PrepareRankContext(graph, entryPolicy)
		if err != nil {
			return nil, err
		}
		plan, err := routing.Rank(routing.RankInput{
			Flow: routing.FlowContext{MatchKey: routing.RouteMatchKey{
				Kind:  strings.ToUpper(strings.TrimSpace(overlay.Kind)),
				Value: strings.TrimSpace(overlay.Value),
			}},
			Health:         health,
			Network:        entryNetwork,
			NowUnixMS:      nowUnixMS,
			PlanGeneration: config.StateVersion.Generation,
			Prepared:       prepared,
		})
		if err != nil {
			return nil, fmt.Errorf("runtime snapshot planner: Rank overlay %q: %w", overlay.ID, err)
		}
		policyCopy := entryPolicy
		entries = append(entries, routing.RoutePlanSnapshotEntry{
			BuildPolicy: &policyCopy,
			Constraint:  constraint,
			Scope:       scope,
			Plan:        plan,
		})
	}
	return entries, nil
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
			target = strings.TrimSpace(rule.Policy)
			kind = routing.RuleResolutionProfileFallback
			break
		}
	}
	for _, root := range graph.Roots {
		if root.Path.Type == routing.PathTypeDirect && strings.EqualFold(target, "DIRECT") {
			return root.Path, kind, nil
		}
		if root.Path.Name == target {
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
	payload := strings.Join([]string{
		"runtime-snapshot-default-v1",
		profile.ID,
		profile.ContentSHA256,
		string(kind),
		string(path.Type),
		path.Name,
	}, "\x00")
	digest := sha256.Sum256([]byte(payload))
	return "sha256:" + hex.EncodeToString(digest[:])
}
