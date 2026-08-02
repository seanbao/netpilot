package appservice

import (
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

func applyRoutingPolicyForSavedProfile(
	state *stateFile,
	profile *model.Profile,
	payload model.SaveProfileMutationRequest,
) *mutationRejection {
	if state == nil || profile == nil {
		return &mutationRejection{code: "internal", message: "saved Profile routing-policy owner is missing"}
	}
	adopted := state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted
	creating := payload.ProfileID == nil
	if !adopted {
		if len(payload.InitialRoutingPolicy) != 0 || len(payload.RoutingPolicyReconcile) != 0 {
			return &mutationRejection{code: "failed_precondition", message: "routing-policy authority migration is incomplete"}
		}
		setLegacyRoutingPolicyProjection(state, profile, state.RuntimePolicy[profile.ID])
		return nil
	}
	if creating {
		if len(payload.InitialRoutingPolicy) == 0 {
			return &mutationRejection{code: "failed_precondition", message: "new Profile requires an initial routing-policy selection"}
		}
		_, selection, err := canonicalInitialRoutingPolicySelection(payload.InitialRoutingPolicy)
		if err != nil {
			return &mutationRejection{code: "invalid_payload", message: err.Error()}
		}
		bundle, rejection := initialRoutingPolicyBundle(profile, *selection)
		if rejection != nil {
			return rejection
		}
		state.RoutingPolicy[profile.ID] = bundle
		state.RuntimePolicy[profile.ID] = cloneRuntimePolicy(bundle.RuntimePolicy)
		return nil
	}

	current, exists := state.RoutingPolicy[profile.ID]
	if !exists || !validPayloadFingerprint(current.PolicySHA256) {
		return &mutationRejection{code: "failed_precondition", message: "current routing-policy bundle is unavailable"}
	}
	next, impact, err := routingPolicyOutcomeForDraft(current, profile)
	if err != nil {
		return &mutationRejection{code: "failed_precondition", message: err.Error()}
	}
	var reconcile *routingPolicyReconcileMutation
	if len(payload.RoutingPolicyReconcile) != 0 {
		_, parsed, parseErr := canonicalRoutingPolicyReconcile(payload.RoutingPolicyReconcile)
		if parseErr != nil {
			return &mutationRejection{code: "invalid_payload", message: parseErr.Error()}
		}
		reconcile = parsed
		if reconcile.ExpectedCurrentPolicySHA256 != current.PolicySHA256 {
			return &mutationRejection{code: "conflict", message: "routing-policy reconcile current-policy fence changed"}
		}
	}
	if impact.RequiresUserDecision {
		switch current.Mode {
		case model.RoutingPolicyModeBuiltIn:
			if reconcile == nil || reconcile.AcceptBuiltinResolution == nil {
				return &mutationRejection{code: "conflict", message: "Profile change requires explicit built-in policy re-resolution"}
			}
			command := *reconcile.AcceptBuiltinResolution
			if current.BuiltIn == nil || command.Ref.ID != current.BuiltIn.ID ||
				command.Ref.Version != current.BuiltIn.Version ||
				command.ExpectedProfileContentSHA256 != profile.ContentSHA256 {
				return &mutationRejection{code: "conflict", message: "built-in policy reconcile does not match the Profile preview"}
			}
			resolved, rejection := builtInRoutingPolicyBundle(profile, command)
			if rejection != nil {
				return rejection
			}
			next = &resolved
		case model.RoutingPolicyModeCustom:
			if reconcile == nil || reconcile.AcknowledgeCustomNeedsAttention == nil ||
				!*reconcile.AcknowledgeCustomNeedsAttention || next == nil {
				return &mutationRejection{code: "conflict", message: "Profile change requires custom policy needs-attention acknowledgement"}
			}
		default:
			return &mutationRejection{code: "failed_precondition", message: "current routing-policy mode is invalid"}
		}
	} else if reconcile != nil {
		return &mutationRejection{code: "conflict", message: "routing-policy reconcile is stale because no decision is required"}
	}
	if next == nil {
		return &mutationRejection{code: "failed_precondition", message: "Profile routing-policy outcome is unavailable"}
	}
	state.RoutingPolicy[profile.ID] = model.CloneRoutingPolicyBundle(*next)
	state.RuntimePolicy[profile.ID] = cloneRuntimePolicy(next.RuntimePolicy)
	return nil
}

func initialRoutingPolicyBundle(
	profile *model.Profile,
	selection initialRoutingPolicySelectionMutation,
) (model.RoutingPolicyBundle, *mutationRejection) {
	if selection.BuiltIn != nil {
		return builtInRoutingPolicyBundle(profile, *selection.BuiltIn)
	}
	command := *selection.Custom
	if command.ExpectedProfileContentSHA256 != profile.ContentSHA256 {
		return model.RoutingPolicyBundle{}, &mutationRejection{code: "conflict", message: "initial custom policy Profile content fence changed"}
	}
	paths, err := runtimeMutationPaths(command.RuntimePolicy.CandidatePaths)
	if err != nil {
		return model.RoutingPolicyBundle{}, &mutationRejection{code: "invalid_payload", message: err.Error()}
	}
	known := knownPathMap(availablePaths(profile))
	for _, path := range paths {
		if _, exists := known[pathKey(path)]; !exists {
			return model.RoutingPolicyBundle{}, &mutationRejection{code: "failed_precondition", message: "initial custom policy path is unavailable"}
		}
	}
	policy := runtimePolicyFromMutationCommand(command.RuntimePolicy, profile.ID, availablePaths(profile))
	dynamicRulesEnabled := *command.DynamicRulesEnabled
	bundle := model.RoutingPolicyBundle{
		ProfileID:                    profile.ID,
		Mode:                         model.RoutingPolicyModeCustom,
		RuntimePolicy:                policy,
		DynamicRulesEnabled:          &dynamicRulesEnabled,
		ResolvedProfileContentSHA256: profile.ContentSHA256,
		Compatibility:                model.RoutingPolicyCompatibilityApplicable,
		MigrationState:               model.RoutingPolicyMigrationAdopted,
	}
	hash, err := policycatalog.CanonicalPolicySHA256(bundle)
	if err != nil {
		return model.RoutingPolicyBundle{}, &mutationRejection{code: "invalid_payload", message: "initial custom policy cannot be canonicalized"}
	}
	bundle.PolicySHA256 = hash
	return bundle, nil
}

func builtInRoutingPolicyBundle(
	profile *model.Profile,
	command selectBuiltInPolicyMutationCommand,
) (model.RoutingPolicyBundle, *mutationRejection) {
	if command.ExpectedProfileContentSHA256 != profile.ContentSHA256 {
		return model.RoutingPolicyBundle{}, &mutationRejection{code: "conflict", message: "built-in policy Profile content fence changed"}
	}
	var selected *model.PathRef
	if command.SelectedProxyPath != nil {
		path, err := modelPathFromRuntimeMutation(*command.SelectedProxyPath)
		if err != nil {
			return model.RoutingPolicyBundle{}, &mutationRejection{code: "invalid_payload", message: err.Error()}
		}
		selected = &path
	}
	resolution, err := policycatalog.Resolve(
		profile,
		model.BuiltInPolicyRef{ID: command.Ref.ID, Version: command.Ref.Version},
		policycatalog.ResolveOptions{SelectedProxyPath: selected},
	)
	if err != nil {
		return model.RoutingPolicyBundle{}, &mutationRejection{code: "invalid_payload", message: err.Error()}
	}
	if resolution.Bundle == nil || resolution.Compatibility != model.RoutingPolicyCompatibilityApplicable {
		return model.RoutingPolicyBundle{}, &mutationRejection{code: "failed_precondition", message: "built-in policy is not applicable to the exact Profile snapshot"}
	}
	bundle := model.CloneRoutingPolicyBundle(*resolution.Bundle)
	bundle.MigrationState = model.RoutingPolicyMigrationAdopted
	return bundle, nil
}
