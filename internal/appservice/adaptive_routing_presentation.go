package appservice

import (
	"fmt"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
	"github.com/seanbao/netpilot/internal/routing"
)

type adaptiveRoutingPresentation struct {
	graph     routing.PathGraph
	policy    model.AdaptiveRoutingPolicySummary
	migration *model.AdaptiveRoutingMigrationPreview
}

// populateAdaptiveRoutingPresentation fills the cached Core projection with a
// PathGraph, a canonical policy summary, and the migration preview. It uses the
// same PathGraph and CanonicalPolicySpec compiler as OP123/OP133.
func populateAdaptiveRoutingPresentation(
	profileID string,
	profile *model.Profile,
	policy model.RuntimePolicy,
	bundle *model.RoutingPolicyBundle,
) (adaptiveRoutingPresentation, error) {
	var presentation adaptiveRoutingPresentation
	if profile == nil || profile.ID != profileID {
		return presentation, fmt.Errorf("adaptive routing presentation: Profile identity is invalid")
	}
	graph, err := routing.BuildPathGraph(profile, runtimeProfileGraphGeneration(profile.ContentSHA256))
	if err != nil {
		return presentation, fmt.Errorf("adaptive routing presentation: build PathGraph: %w", err)
	}
	current, err := adaptiveRoutingPolicySummary(profile, graph, policy)
	if err != nil {
		return presentation, err
	}
	preview, err := adaptiveRoutingMigrationPreview(profile, bundle, graph, current)
	if err != nil {
		return presentation, err
	}
	return adaptiveRoutingPresentation{graph: graph, policy: current, migration: preview}, nil
}

func adaptiveRoutingPolicySummary(
	profile *model.Profile,
	graph routing.PathGraph,
	policy model.RuntimePolicy,
) (model.AdaptiveRoutingPolicySummary, error) {
	spec, err := runtimeCanonicalPolicy(profile, graph, policy, nil)
	if err != nil {
		return model.AdaptiveRoutingPolicySummary{}, fmt.Errorf(
			"adaptive routing presentation: compile CanonicalPolicySpec: %w",
			err,
		)
	}
	hash, err := routing.CanonicalPolicySHA256(spec)
	if err != nil {
		return model.AdaptiveRoutingPolicySummary{}, fmt.Errorf(
			"adaptive routing presentation: hash CanonicalPolicySpec: %w",
			err,
		)
	}
	return model.AdaptiveRoutingPolicySummary{
		SchemaVersion:             spec.SchemaVersion,
		CanonicalPolicySHA256:     hash,
		AdaptiveScope:             string(spec.AdaptiveScope),
		EnforcementMode:           string(spec.EnforcementMode),
		OptimizationEnabled:       spec.OptimizationEnabled,
		AllowedPathCount:          len(spec.AllowedPaths),
		DirectAllowed:             spec.FallbackPermissions.AllowDirect,
		ProxyAllowed:              spec.FallbackPermissions.AllowProxy,
		ConnectionFallbackEnabled: spec.FallbackPermissions.AllowHedge,
		MaxParallelAttempts:       int(spec.MaxParallelAttempts),
	}, nil
}

func adaptiveRoutingMigrationPreview(
	profile *model.Profile,
	bundle *model.RoutingPolicyBundle,
	graph routing.PathGraph,
	current model.AdaptiveRoutingPolicySummary,
) (*model.AdaptiveRoutingMigrationPreview, error) {
	if bundle == nil || bundle.Mode != model.RoutingPolicyModeBuiltIn || bundle.BuiltIn == nil {
		return &model.AdaptiveRoutingMigrationPreview{
			State:                        model.AdaptiveRoutingMigrationNotRequired,
			SourceModelVersion:           policycatalog.CurrentBuiltInPolicyModelVersion,
			TargetModelVersion:           policycatalog.CurrentBuiltInPolicyModelVersion,
			CurrentCanonicalPolicySHA256: current.CanonicalPolicySHA256,
			TargetCanonicalPolicySHA256:  current.CanonicalPolicySHA256,
			BehaviorEquivalent:           true,
		}, nil
	}
	if bundle.Compatibility != model.RoutingPolicyCompatibilityApplicable {
		return &model.AdaptiveRoutingMigrationPreview{
			State:                        model.AdaptiveRoutingMigrationNotRequired,
			SourceModelVersion:           bundle.BuiltIn.Version,
			TargetModelVersion:           bundle.BuiltIn.Version,
			CurrentCanonicalPolicySHA256: current.CanonicalPolicySHA256,
			TargetCanonicalPolicySHA256:  current.CanonicalPolicySHA256,
			BehaviorEquivalent:           true,
		}, nil
	}
	if bundle.BuiltIn.Version >= policycatalog.CurrentBuiltInPolicyModelVersion {
		return &model.AdaptiveRoutingMigrationPreview{
			State:                        model.AdaptiveRoutingMigrationApplied,
			SourceModelVersion:           bundle.BuiltIn.Version,
			TargetModelVersion:           bundle.BuiltIn.Version,
			CurrentCanonicalPolicySHA256: current.CanonicalPolicySHA256,
			TargetCanonicalPolicySHA256:  current.CanonicalPolicySHA256,
			BehaviorEquivalent:           true,
		}, nil
	}
	resolution, available, err := policycatalog.ResolveMigrationTarget(
		profile,
		*bundle,
	)
	if err != nil {
		return nil, fmt.Errorf("adaptive routing presentation: resolve migration target: %w", err)
	}
	if !available || resolution.Bundle == nil ||
		resolution.Compatibility != model.RoutingPolicyCompatibilityApplicable {
		return nil, fmt.Errorf("adaptive routing presentation: built-in migration target is unavailable")
	}
	target, err := adaptiveRoutingPolicySummary(
		profile,
		graph,
		resolution.Bundle.RuntimePolicy,
	)
	if err != nil {
		return nil, err
	}
	targetRef := resolution.Bundle.BuiltIn
	if targetRef == nil {
		return nil, fmt.Errorf("adaptive routing presentation: migration target has no built-in ref")
	}
	ref := *targetRef
	return &model.AdaptiveRoutingMigrationPreview{
		State:                        model.AdaptiveRoutingMigrationPreviewRequired,
		SourceModelVersion:           bundle.BuiltIn.Version,
		TargetModelVersion:           ref.Version,
		TargetBuiltIn:                &ref,
		CurrentCanonicalPolicySHA256: current.CanonicalPolicySHA256,
		TargetCanonicalPolicySHA256:  target.CanonicalPolicySHA256,
		BehaviorEquivalent: current.CanonicalPolicySHA256 ==
			target.CanonicalPolicySHA256,
		SelectedProxyPath: resolution.SelectedProxyPath,
	}, nil
}
