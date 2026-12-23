package appservice

import (
	"fmt"
	"maps"
	"reflect"
	"sync"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

type runtimeConfigProjectionKey struct {
	profileID, contentSHA256, lineage string
	configProjectionVersion           uint64
}

// runtimeConfigStaticProjection owns only committed configuration. Runtime
// histories, selector overrides and process observations are read separately.
type runtimeConfigStaticProjection struct {
	key                   runtimeConfigProjectionKey
	configurationRevision string
	profile               *model.Profile
	paths                 []model.PathRef
	knownPaths            map[string]model.PathRef
	policy                model.RuntimePolicy
	routingPolicy         *model.RoutingPolicyBundle
	overlays              []model.RuleOverlay
	compiled              func() (*runtimeCompiledRouting, error)
	adaptiveRouting       func() (adaptiveRoutingPresentation, error)
}

func (store *stateStore) runtimeConfigProjectionLocked(
	state stateFile, profileID string, stored storedProfile,
) (*runtimeConfigStaticProjection, error) {
	key := runtimeConfigProjectionKey{profileID: profileID, lineage: store.version.Lineage,
		configProjectionVersion: store.configProjectionVersion}
	if stored.Profile != nil {
		key.contentSHA256 = stored.Profile.ContentSHA256
		if cached := store.runtimeConfigProjection; cached != nil && cached.key == key {
			return cached, nil
		}
	}
	revision, err := profileConfigurationRevision(state, profileID, key.lineage)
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
	// Compile a single immutable graph and canonical default policy. The UI
	// preview depends on these results, never the other way around. Network
	// identity, health, grant membership and expiry are not cached here.
	compiled := sync.OnceValues(func() (*runtimeCompiledRouting, error) {
		return compileRuntimeRouting(profileID, profile, policy)
	})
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
		compiled:              compiled,
		adaptiveRouting: sync.OnceValues(func() (adaptiveRoutingPresentation, error) {
			base, err := compiled()
			if err != nil {
				return adaptiveRoutingPresentation{}, err
			}
			return populateAdaptiveRoutingPresentation(profile, base, bundle)
		}),
	}
	store.runtimeConfigProjection = projection
	return projection, nil
}

func sameRuntimeConfigInputs(before, after stateFile) bool {
	return before.LastProfileID == after.LastProfileID &&
		maps.EqualFunc(before.Profiles, after.Profiles, func(a, b storedProfile) bool {
			return reflect.DeepEqual(a.Profile, b.Profile) &&
				sameProfileSubscriptionConfig(a.Subscription, b.Subscription)
		}) && reflect.DeepEqual(before.RuntimePolicy, after.RuntimePolicy) &&
		reflect.DeepEqual(before.RoutingPolicy, after.RoutingPolicy) &&
		reflect.DeepEqual(before.RoutingPolicyAuthority, after.RoutingPolicyAuthority) &&
		reflect.DeepEqual(before.RuleOverlays, after.RuleOverlays) &&
		reflect.DeepEqual(before.AppVpnScopes, after.AppVpnScopes)
}

func sameProfileSubscriptionConfig(a, b *model.ProfileSubscriptionMetadata) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.URL == b.URL && a.TrustedLANHTTPS == b.TrustedLANHTTPS
}

type runtimeCompiledRouting struct {
	graph    routing.PathGraph
	policy   routing.CanonicalPolicySpec
	policyID string
	graphID  string
}

func compileRuntimeRouting(profileID string, profile *model.Profile, policy model.RuntimePolicy) (*runtimeCompiledRouting, error) {
	if profile == nil || profile.ID != profileID {
		return nil, fmt.Errorf("runtime routing: invalid profile identity")
	}
	graph, err := routing.BuildPathGraph(profile, runtimeProfileGraphGeneration(profile.ContentSHA256))
	if err != nil {
		return nil, err
	}
	spec, err := runtimeCanonicalPolicy(profile, graph, policy, nil)
	if err != nil {
		return nil, err
	}
	hash, err := routing.CanonicalPolicySHA256(spec)
	if err != nil {
		return nil, err
	}
	graphID, err := routing.PathGraphSHA256(graph)
	if err != nil {
		return nil, err
	}
	return &runtimeCompiledRouting{graph: graph, policy: spec, policyID: hash, graphID: graphID}, nil
}

// Authority checks need only the committed identities, enabled bit and
// version. Do not project traffic histories or return the cached model.
func runtimeBindingConfigLocked(store *stateStore, profileID string, now int64) (*model.RuntimeConfig, error) {
	config, _, err := runtimeBindingInputsLocked(store, profileID, now)
	return config, err
}

func runtimeBindingInputsLocked(store *stateStore, profileID string, now int64) (*model.RuntimeConfig, *runtimeConfigStaticProjection, error) {
	if now <= 0 {
		return nil, nil, routing.ErrTargetEvidenceClock
	}
	_, p, err := committedConfigBaseLocked(store, profileID)
	if err != nil {
		return nil, nil, err
	}
	if p.profile == nil {
		return nil, nil, ErrProfileNotFound
	}
	return &model.RuntimeConfig{ProfileID: p.key.profileID, StateVersion: store.versionLocked(), ConfigurationRevision: p.configurationRevision,
		Profile:       &model.Profile{ID: p.profile.ID, ContentSHA256: p.profile.ContentSHA256},
		RuntimePolicy: model.RuntimePolicy{ProfileID: p.policy.ProfileID, Enabled: p.policy.Enabled}}, p, nil
}

// Read dynamic path health at the last committed version. A hit on an
// already-issued plan never has to detach a second copy of these samples.
func runtimeCatalogPlanEvidenceLocked(store *stateStore, config *model.RuntimeConfig) error {
	state, p, err := committedConfigBaseLocked(store, config.ProfileID)
	if err != nil {
		return err
	}
	if config.StateVersion != store.versionLocked() || config.ConfigurationRevision != p.configurationRevision || config.Profile.ContentSHA256 != p.profile.ContentSHA256 {
		return ErrRuntimeCatalogFence
	}
	config.RuleOverlays = cloneStateRuleOverlays(p.overlays)
	config.MetricSamples, config.MetricSampleTotal = captureRuntimeMetricWindow(state.MetricSamples[p.key.profileID], p, model.ListRuntimeConfigRequest{ProfileID: p.key.profileID, IncludeHealthEvidence: true})
	return nil
}
