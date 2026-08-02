package appservice

import "github.com/seanbao/netpilot/internal/model"

func legacyRoutingPolicyBundle(
	profile *model.Profile,
	policy model.RuntimePolicy,
) model.RoutingPolicyBundle {
	profileID := policy.ProfileID
	profileHash := ""
	if profile != nil {
		profileID = profile.ID
		profileHash = profile.ContentSHA256
	}
	policy = cloneRuntimePolicy(policy)
	policy.ProfileID = profileID
	return model.RoutingPolicyBundle{
		ProfileID:                    profileID,
		Mode:                         model.RoutingPolicyModeCustom,
		RuntimePolicy:                policy,
		ResolvedProfileContentSHA256: profileHash,
		Compatibility:                model.RoutingPolicyCompatibilityMigrationRequired,
		MigrationState:               model.RoutingPolicyMigrationLegacyHostPreferenceNeeded,
	}
}

func routingPolicyForProfile(
	store *stateStore,
	profileID string,
	profile *model.Profile,
	policy model.RuntimePolicy,
) *model.RoutingPolicyBundle {
	if bundle, exists := store.state.RoutingPolicy[profileID]; exists {
		cloned := model.CloneRoutingPolicyBundle(bundle)
		return &cloned
	}
	bundle := legacyRoutingPolicyBundle(profile, policy)
	return &bundle
}

func setLegacyRoutingPolicyProjection(
	state *stateFile,
	profile *model.Profile,
	policy model.RuntimePolicy,
) {
	if state.RoutingPolicy == nil {
		state.RoutingPolicy = make(map[string]model.RoutingPolicyBundle)
	}
	bundle := legacyRoutingPolicyBundle(profile, policy)
	state.RoutingPolicy[bundle.ProfileID] = bundle
	state.RoutingPolicyAuthority = model.RoutingPolicyAuthority{
		Version:        routingPolicyAuthorityVersion,
		MigrationState: model.RoutingPolicyMigrationLegacyHostPreferenceNeeded,
	}
}
