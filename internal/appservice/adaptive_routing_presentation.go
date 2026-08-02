package appservice

import (
	"fmt"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
	"github.com/seanbao/netpilot/internal/routing"
)

// populateAdaptiveRoutingPresentation projects the desired policy through the
// same PathGraph and CanonicalPolicySpec compiler used by OP123/OP133. The UI
// receives a typed summary and never reimplements strategy translation.
func populateAdaptiveRoutingPresentation(config *model.RuntimeConfig) error {
	if config == nil || config.Profile == nil || config.Profile.ID != config.ProfileID {
		return fmt.Errorf("adaptive routing presentation: Profile identity is invalid")
	}
	current, err := adaptiveRoutingPolicySummary(config.Profile, config.RuntimePolicy)
	if err != nil {
		return err
	}
	config.AdaptiveRoutingPolicy = &current
	preview, err := adaptiveRoutingMigrationPreview(config, current)
	if err != nil {
		return err
	}
	config.AdaptiveRoutingMigration = preview
	return nil
}

func adaptiveRoutingPolicySummary(
	profile *model.Profile,
	policy model.RuntimePolicy,
) (model.AdaptiveRoutingPolicySummary, error) {
	graph, err := routing.BuildPathGraph(
		profile,
		runtimeProfileGraphGeneration(profile.ContentSHA256),
	)
	if err != nil {
		return model.AdaptiveRoutingPolicySummary{}, fmt.Errorf(
			"adaptive routing presentation: build PathGraph: %w",
			err,
		)
	}
	spec, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{
		AdaptiveScope:   routing.AdaptiveScopeFallbackOnly,
		EnforcementMode: routing.RouteEnforcementEnforce,
		Graph:           graph,
		RuntimePolicy:   policy,
	})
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
	config *model.RuntimeConfig,
	current model.AdaptiveRoutingPolicySummary,
) (*model.AdaptiveRoutingMigrationPreview, error) {
	bundle := config.RoutingPolicy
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
		config.Profile,
		*config.RoutingPolicy,
	)
	if err != nil {
		return nil, fmt.Errorf("adaptive routing presentation: resolve migration target: %w", err)
	}
	if !available || resolution.Bundle == nil ||
		resolution.Compatibility != model.RoutingPolicyCompatibilityApplicable {
		return nil, fmt.Errorf("adaptive routing presentation: built-in migration target is unavailable")
	}
	target, err := adaptiveRoutingPolicySummary(
		config.Profile,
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
