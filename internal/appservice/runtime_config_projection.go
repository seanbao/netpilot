package appservice

import (
	"sync"

	"github.com/seanbao/netpilot/internal/model"
)

type runtimeConfigProjectionKey struct {
	profileID, contentSHA256 string
	stateVersion             model.StateVersion
}

// runtimeConfigStaticProjection owns only committed configuration. The full
// committed version covers policy, overlays and app scope as well as the raw
// profile. Runtime histories and process observations are read separately.
type runtimeConfigStaticProjection struct {
	key                   runtimeConfigProjectionKey
	configurationRevision string
	profile               *model.Profile
	paths                 []model.PathRef
	knownPaths            map[string]model.PathRef
	policy                model.RuntimePolicy
	routingPolicy         *model.RoutingPolicyBundle
	overlays              []model.RuleOverlay
	adaptiveRouting       func() (adaptiveRoutingPresentation, error)
}

func (store *stateStore) runtimeConfigProjectionLocked(
	state stateFile, profileID string, stored storedProfile,
) (*runtimeConfigStaticProjection, error) {
	key := runtimeConfigProjectionKey{profileID: profileID, stateVersion: store.versionLocked()}
	if stored.Profile != nil {
		key.contentSHA256 = stored.Profile.ContentSHA256
		if cached := store.runtimeConfigProjection; cached != nil && cached.key == key {
			return cached, nil
		}
	}
	revision, err := profileConfigurationRevision(state, profileID, key.stateVersion.Lineage)
	if err != nil {
		return nil, err
	}
	profile := projectProfileReadModel(stored.Profile, stored.Content)
	paths := availablePaths(profile)
	policy, exists := state.RuntimePolicy[profileID]
	if exists {
		policy = normalizeRuntimePolicy(policy, profileID, paths)
	} else {
		policy = defaultRuntimePolicy(profileID, paths)
	}
	// Build the graph and canonical policy only when a caller needs the
	// presentation. Concurrent OP110 reads share that work outside store.mu.
	bundle := routingPolicyForProfile(state, profileID, profile, policy)
	projection := &runtimeConfigStaticProjection{
		key:                   key,
		configurationRevision: revision,
		profile:               profile,
		paths:                 paths,
		knownPaths:            knownPathMap(paths),
		policy:                policy,
		routingPolicy:         bundle,
		overlays:              normalizeRequestRuleOverlaysAt(profileID, paths, state.RuleOverlays[profileID], 0),
		adaptiveRouting: sync.OnceValues(func() (adaptiveRoutingPresentation, error) {
			return populateAdaptiveRoutingPresentation(profileID, profile, policy, bundle)
		}),
	}
	store.runtimeConfigProjection = projection
	return projection, nil
}
