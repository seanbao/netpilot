package appservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

const routingPolicyAuthorityVersion uint32 = 1

// coreBusinessStateFileV13 is the first persisted business projection whose
// desired routing policy has exactly one writer. RuntimePolicy is retained
// only as an in-memory compatibility projection while Phase B consumers move;
// it is never encoded.
type coreBusinessStateFileV13 struct {
	EnhancementGrants            *model.EnhancementGrantCollection    `json:"enhancement_grants,omitempty"`
	RuntimeScopedTargetCache     *runtimeEnhancementTargetCacheState  `json:"runtime_scoped_target_cache,omitempty"`
	RuntimePersistentRepairs     *runtimePersistentRepairState        `json:"runtime_persistent_repairs,omitempty"`
	RuntimeTemporaryTargetRoutes *runtimeTemporaryTargetRouteState    `json:"runtime_temporary_target_routes,omitempty"`
	RuntimeDNSEvidence           *runtimeDNSEvidenceState             `json:"runtime_dns_evidence,omitempty"`
	RuntimeTargetLearning        *runtimeTargetLearningState          `json:"runtime_target_learning,omitempty"`
	LastProfileID                string                               `json:"last_profile_id,omitempty"`
	Profiles                     map[string]storedProfile             `json:"profiles,omitempty"`
	RoutingPolicy                map[string]model.RoutingPolicyBundle `json:"routing_policy"`
	RoutingPolicyAuthority       model.RoutingPolicyAuthority         `json:"routing_policy_authority"`
	RuleOverlays                 map[string][]model.RuleOverlay       `json:"rule_overlays,omitempty"`
	AppVpnScopes                 map[string]model.AppVpnScope         `json:"app_vpn_scopes,omitempty"`
	DecisionCache                map[string][]model.DecisionCache     `json:"decision_cache,omitempty"`
	RuntimePolicy                map[string]model.RuntimePolicy       `json:"-"`
}

func migrateCoreBusinessState12To13(
	legacy coreBusinessStateFile,
) (coreBusinessStateFileV13, error) {
	state := stateFromCoreBusinessState(legacy, coreStateDatabaseMetadata{})
	state = cloneStateFile(state)
	profileIDs := make([]string, 0, len(state.Profiles))
	for profileID := range state.Profiles {
		profileIDs = append(profileIDs, profileID)
	}
	sort.Strings(profileIDs)
	routing := make(map[string]model.RoutingPolicyBundle, len(profileIDs))
	for _, profileID := range profileIDs {
		stored := state.Profiles[profileID]
		if stored.Profile == nil || stored.Profile.ID != profileID ||
			!validCanonicalProfileContentSHA256(stored.Profile.ContentSHA256) ||
			stored.Profile.ContentSHA256 != stored.ContentRef.ContentSHA256 {
			return coreBusinessStateFileV13{}, fmt.Errorf(
				"core state: migrate routing policy: profile %q is inconsistent",
				profileID,
			)
		}
		policy, exists := state.RuntimePolicy[profileID]
		if !exists {
			policy = defaultRuntimePolicy(profileID, availablePaths(stored.Profile))
		} else {
			policy = normalizeLegacyRuntimePolicy(
				cloneRuntimePolicy(policy),
				profileID,
				availablePaths(stored.Profile),
			)
		}
		if policy.ProfileID != profileID {
			return coreBusinessStateFileV13{}, fmt.Errorf(
				"core state: migrate routing policy: policy owner %q is inconsistent",
				profileID,
			)
		}
		routing[profileID] = model.RoutingPolicyBundle{
			ProfileID:                    profileID,
			Mode:                         model.RoutingPolicyModeCustom,
			RuntimePolicy:                policy,
			ResolvedProfileContentSHA256: stored.Profile.ContentSHA256,
			Compatibility:                model.RoutingPolicyCompatibilityMigrationRequired,
			MigrationState:               model.RoutingPolicyMigrationLegacyHostPreferenceNeeded,
		}
	}
	for profileID := range state.RuntimePolicy {
		if _, exists := state.Profiles[profileID]; !exists {
			return coreBusinessStateFileV13{}, fmt.Errorf(
				"core state: migrate routing policy: orphan policy %q",
				profileID,
			)
		}
	}
	return coreBusinessStateFileV13{
		LastProfileID: state.LastProfileID,
		Profiles:      state.Profiles,
		RoutingPolicy: routing,
		RoutingPolicyAuthority: model.RoutingPolicyAuthority{
			Version:        routingPolicyAuthorityVersion,
			MigrationState: model.RoutingPolicyMigrationLegacyHostPreferenceNeeded,
		},
		RuleOverlays:  state.RuleOverlays,
		DecisionCache: state.DecisionCache,
	}, nil
}

func encodeCoreBusinessStateV13(state coreBusinessStateFileV13) ([]byte, error) {
	if err := validateCoreBusinessStateV13(state); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("core state: encode schema-13 business projection: %w", err)
	}
	if len(payload) == 0 || len(payload) > maxCoreBusinessStatePayloadBytes {
		return nil, errors.New("core state: schema-13 business projection size is invalid")
	}
	return payload, nil
}

func decodeCoreBusinessStateV13(payload []byte) (coreBusinessStateFileV13, error) {
	if len(payload) == 0 || len(payload) > maxCoreBusinessStatePayloadBytes {
		return coreBusinessStateFileV13{}, errors.New(
			"core state: schema-13 business projection size is invalid",
		)
	}
	var state coreBusinessStateFileV13
	if err := validateProfileBackupJSON(payload); err != nil {
		return coreBusinessStateFileV13{}, errors.New("core state: ambiguous business projection JSON")
	}
	if err := decodeStrictJSON(payload, &state); err != nil {
		return coreBusinessStateFileV13{}, fmt.Errorf(
			"core state: decode schema-13 business projection: %w",
			err,
		)
	}
	if err := validateCoreBusinessStateV13(state); err != nil {
		return coreBusinessStateFileV13{}, err
	}
	return state, nil
}

func validateCoreBusinessStateV13(state coreBusinessStateFileV13) error {
	// Nil is permitted only for the explicit pre28 projection decoder. Current
	// production loads/candidates separately require a complete collection.
	if state.EnhancementGrants != nil {
		if err := validateEnhancementGrantState(&stateFile{EnhancementGrants: state.EnhancementGrants, Profiles: state.Profiles}); err != nil {
			return err
		}
	}
	if err := validateProfileRepairInputs(&stateFile{Profiles: state.Profiles, RuntimePersistentRepairs: state.RuntimePersistentRepairs}); err != nil {
		return err
	}
	if err := validateRuntimePersistentRepairs(&stateFile{RuntimePersistentRepairs: state.RuntimePersistentRepairs, Profiles: state.Profiles}); err != nil {
		return err
	}
	if err := validateRuntimeTemporaryTargetRoutes(&stateFile{RuntimeTemporaryTargetRoutes: state.RuntimeTemporaryTargetRoutes, Profiles: state.Profiles}); err != nil {
		return err
	}
	if state.RuntimePolicy != nil {
		return errors.New("core state: schema-13 projection contains a legacy runtime-policy writer")
	}
	if state.RoutingPolicy == nil ||
		state.RoutingPolicyAuthority.Version != routingPolicyAuthorityVersion {
		return errors.New("core state: schema-13 routing-policy authority is incomplete")
	}
	adopted := state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted
	if !adopted && state.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationLegacyHostPreferenceNeeded {
		return errors.New("core state: schema-13 routing-policy migration state is inconsistent")
	}
	for profileID, stored := range state.Profiles {
		if stored.SelectorOverrides != nil {
			if err := stored.SelectorOverrides.validate(); err != nil {
				return err
			}
		}
		bundle, exists := state.RoutingPolicy[profileID]
		if !exists || stored.Profile == nil || stored.Profile.ID != profileID ||
			bundle.ProfileID != profileID || bundle.RuntimePolicy.ProfileID != profileID ||
			bundle.ResolvedProfileContentSHA256 != stored.Profile.ContentSHA256 {
			return fmt.Errorf("core state: schema-13 routing policy %q is inconsistent", profileID)
		}
		if !adopted {
			if bundle.Mode != model.RoutingPolicyModeCustom || bundle.BuiltIn != nil ||
				bundle.DynamicRulesEnabled != nil || bundle.PolicySHA256 != "" ||
				bundle.Compatibility != model.RoutingPolicyCompatibilityMigrationRequired ||
				bundle.MigrationState != model.RoutingPolicyMigrationLegacyHostPreferenceNeeded {
				return fmt.Errorf("core state: schema-13 legacy bundle %q is inconsistent", profileID)
			}
		} else {
			switch bundle.Mode {
			case model.RoutingPolicyModeBuiltIn:
				if bundle.BuiltIn == nil ||
					!builtInPolicyMutationIDPattern.MatchString(bundle.BuiltIn.ID) ||
					bundle.BuiltIn.Version == 0 || bundle.BuiltIn.Version > 1<<31-1 {
					return fmt.Errorf("core state: schema-13 built-in bundle %q is inconsistent", profileID)
				}
			case model.RoutingPolicyModeCustom:
				if bundle.BuiltIn != nil {
					return fmt.Errorf("core state: schema-13 custom bundle %q has a built-in ref", profileID)
				}
			default:
				return fmt.Errorf("core state: schema-13 bundle %q has an invalid mode", profileID)
			}
			if bundle.DynamicRulesEnabled == nil || !validPayloadFingerprint(bundle.PolicySHA256) ||
				bundle.Compatibility == model.RoutingPolicyCompatibilityMigrationRequired ||
				bundle.MigrationState != model.RoutingPolicyMigrationAdopted {
				return fmt.Errorf("core state: schema-13 adopted bundle %q is inconsistent", profileID)
			}
			if (bundle.Compatibility == model.RoutingPolicyCompatibilityApplicable) !=
				(len(bundle.Issues) == 0) {
				return fmt.Errorf("core state: schema-13 adopted bundle %q issue compatibility is inconsistent", profileID)
			}
			hash, err := policycatalog.CanonicalPolicySHA256(bundle)
			if err != nil || hash != bundle.PolicySHA256 {
				return fmt.Errorf("core state: schema-13 adopted bundle %q hash is invalid", profileID)
			}
		}
	}
	for profileID := range state.RoutingPolicy {
		if _, exists := state.Profiles[profileID]; !exists {
			return fmt.Errorf("core state: schema-13 orphan routing policy %q", profileID)
		}
	}
	if adopted {
		if !validPayloadFingerprint(state.RoutingPolicyAuthority.AdoptionWitnessSHA256) ||
			state.RoutingPolicyAuthority.AdoptedCoreStateVersion == nil ||
			state.RoutingPolicyAuthority.AdoptedCoreStateVersion.ValidateCommitted() != nil {
			return errors.New("core state: schema-13 adopted authority witness is invalid")
		}
	} else if state.RoutingPolicyAuthority.AdoptionWitnessSHA256 != "" ||
		state.RoutingPolicyAuthority.AdoptedCoreStateVersion != nil {
		return errors.New("core state: schema-13 legacy authority carries an adoption witness")
	}
	return nil
}

func validateRoutingPolicyState(state *stateFile, version model.StateVersion) error {
	business := coreBusinessStateV13View(*state)
	// Configuration candidates are reconciled centrally before persistence.
	// This validator concerns only routing-policy ownership, not grant state.
	business.EnhancementGrants = nil
	if err := validateCoreBusinessStateV13(business); err != nil {
		return err
	}
	if state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted {
		adopted := state.RoutingPolicyAuthority.AdoptedCoreStateVersion
		if adopted == nil || !version.Covers(*adopted) {
			return errors.New("core state: routing-policy adoption version is outside current lineage")
		}
	}
	for profileID, bundle := range state.RoutingPolicy {
		if bundle.MigrationState == model.RoutingPolicyMigrationLegacyHostPreferenceNeeded {
			continue
		}
		if bundle.Compatibility == model.RoutingPolicyCompatibilityProfileChanged {
			continue
		}
		stored := state.Profiles[profileID]
		paths := availablePaths(stored.Profile)
		if !equalRuntimePolicyExact(
			bundle.RuntimePolicy,
			normalizeRuntimePolicy(bundle.RuntimePolicy, profileID, paths),
		) {
			return fmt.Errorf("core state: routing-policy bundle %q runtime policy is not canonical", profileID)
		}
		known := knownPathMap(paths)
		for _, path := range bundle.RuntimePolicy.CandidatePaths {
			if _, exists := known[pathKey(path)]; !exists {
				return fmt.Errorf("core state: routing-policy bundle %q contains an unknown path", profileID)
			}
		}
	}
	return nil
}

func equalRuntimePolicyExact(left, right model.RuntimePolicy) bool {
	if left.ProfileID != right.ProfileID || left.Enabled != right.Enabled ||
		left.Strategy != right.Strategy || left.LogLevel != right.LogLevel ||
		left.CacheTTLSeconds != right.CacheTTLSeconds ||
		left.SuspectThreshold != right.SuspectThreshold ||
		left.ProbeTimeoutMS != right.ProbeTimeoutMS ||
		left.ProbeExpected != right.ProbeExpected ||
		left.BandwidthBytes != right.BandwidthBytes ||
		len(left.CandidatePaths) != len(right.CandidatePaths) {
		return false
	}
	for index := range left.CandidatePaths {
		if left.CandidatePaths[index] != right.CandidatePaths[index] {
			return false
		}
	}
	return true
}

// Older defaults copied the entire catalogue into CandidatePaths. Only repair
// that exact, deterministic list. An explicit selection can use any outlet.
func boundPreviousDefaultPolicy(bundle *model.RoutingPolicyBundle, profile *model.Profile) (bool, error) {
	paths := bundle.RuntimePolicy.CandidatePaths
	if len(paths) <= model.MaxRuntimePolicyPaths || !slices.Equal(paths, availablePaths(profile)) {
		return false, nil
	}
	bundle.RuntimePolicy.CandidatePaths = model.DefaultPolicyPaths(paths)
	if bundle.PolicySHA256 != "" {
		hash, err := policycatalog.CanonicalPolicySHA256(*bundle)
		if err != nil {
			return false, err
		}
		bundle.PolicySHA256 = hash
	}
	return true, nil
}

func (s *stateStore) migrateOversizedDefaultPoliciesLocked() error {
	changed := make(map[string]model.RoutingPolicyBundle)
	for id, bundle := range s.state.RoutingPolicy {
		bounded, err := boundPreviousDefaultPolicy(&bundle, s.state.Profiles[id].Profile)
		if err != nil {
			return err
		}
		if bounded {
			changed[id] = bundle
		}
	}
	if len(changed) == 0 {
		return nil
	}
	// Advance the normal state revision and reconcile grants bound to the old
	// policy, just as for a user-confirmed change.
	return s.mutateAndSaveIfChangedLocked(func() bool {
		for id, bundle := range changed {
			s.state.RoutingPolicy[id] = bundle
			s.state.RuntimePolicy[id] = cloneRuntimePolicy(bundle.RuntimePolicy)
		}
		return true
	})
}

func materializeRoutingPolicyState(state *stateFile) error {
	if state == nil {
		return errors.New("core state: routing-policy state is nil")
	}
	ensureStateMaps(state)
	if state.RoutingPolicyAuthority.Version == 0 {
		legacy := coreBusinessStateFile{
			LastProfileID: state.LastProfileID,
			Profiles:      state.Profiles,
			RuntimePolicy: state.RuntimePolicy,
			RuleOverlays:  state.RuleOverlays,
			DecisionCache: state.DecisionCache,
		}
		migrated, err := migrateCoreBusinessState12To13(legacy)
		if err != nil {
			return err
		}
		state.RoutingPolicy = migrated.RoutingPolicy
		state.RoutingPolicyAuthority = migrated.RoutingPolicyAuthority
	}
	if state.RoutingPolicyAuthority.Version != routingPolicyAuthorityVersion {
		return errors.New("core state: unsupported routing-policy authority version")
	}
	switch state.RoutingPolicyAuthority.MigrationState {
	case model.RoutingPolicyMigrationLegacyHostPreferenceNeeded:
		for profileID, stored := range state.Profiles {
			policy, exists := state.RuntimePolicy[profileID]
			if !exists {
				if bundle, bundleExists := state.RoutingPolicy[profileID]; bundleExists {
					policy = cloneRuntimePolicy(bundle.RuntimePolicy)
				} else {
					policy = defaultRuntimePolicy(profileID, availablePaths(stored.Profile))
				}
			}
			policy = normalizeLegacyRuntimePolicy(
				policy,
				profileID,
				availablePaths(stored.Profile),
			)
			state.RuntimePolicy[profileID] = cloneRuntimePolicy(policy)
			state.RoutingPolicy[profileID] = legacyRoutingPolicyBundle(stored.Profile, policy)
		}
		state.RoutingPolicyAuthority.AdoptionWitnessSHA256 = ""
		state.RoutingPolicyAuthority.AdoptedCoreStateVersion = nil
	case model.RoutingPolicyMigrationAdopted:
		for profileID, bundle := range state.RoutingPolicy {
			state.RuntimePolicy[profileID] = cloneRuntimePolicy(bundle.RuntimePolicy)
		}
	default:
		return errors.New("core state: routing-policy authority migration state is invalid")
	}
	for profileID := range state.RuntimePolicy {
		if _, exists := state.Profiles[profileID]; !exists {
			delete(state.RuntimePolicy, profileID)
		}
	}
	return nil
}

// Borrow the immutable transaction input for synchronous validation and
// encoding. Never retain, modify or return any of its referenced fields.
func coreBusinessStateV13View(state stateFile) coreBusinessStateFileV13 {
	return coreBusinessStateFileV13{
		EnhancementGrants:            state.EnhancementGrants,
		RuntimeScopedTargetCache:     state.RuntimeScopedTargetCache,
		RuntimePersistentRepairs:     state.RuntimePersistentRepairs,
		RuntimeTargetLearning:        state.RuntimeTargetLearning,
		RuntimeTemporaryTargetRoutes: state.RuntimeTemporaryTargetRoutes,
		RuntimeDNSEvidence:           state.RuntimeDNSEvidence,
		LastProfileID:                state.LastProfileID,
		Profiles:                     state.Profiles,
		RoutingPolicy:                state.RoutingPolicy,
		RoutingPolicyAuthority:       state.RoutingPolicyAuthority,
		AppVpnScopes:                 state.AppVpnScopes,
		RuleOverlays:                 state.RuleOverlays,
		DecisionCache:                state.DecisionCache,
	}
}

func coreBusinessStateV13FromState(state stateFile) coreBusinessStateFileV13 {
	routing := make(map[string]model.RoutingPolicyBundle, len(state.RoutingPolicy))
	for profileID, bundle := range state.RoutingPolicy {
		routing[profileID] = model.CloneRoutingPolicyBundle(bundle)
	}
	authority := state.RoutingPolicyAuthority
	if authority.AdoptedCoreStateVersion != nil {
		version := *authority.AdoptedCoreStateVersion
		authority.AdoptedCoreStateVersion = &version
	}
	business := coreBusinessStateV13View(state)
	business.RoutingPolicy, business.RoutingPolicyAuthority = routing, authority
	business.EnhancementGrants = cloneEnhancementGrants(state.EnhancementGrants)
	business.RuntimeScopedTargetCache = cloneRuntimeEnhancementTargetCacheState(state.RuntimeScopedTargetCache)
	business.RuntimePersistentRepairs = cloneRuntimePersistentRepairs(state.RuntimePersistentRepairs)
	business.RuntimeTargetLearning = cloneRuntimeTargetLearning(state.RuntimeTargetLearning)
	business.RuntimeTemporaryTargetRoutes = cloneRuntimeTemporaryTargetRoutes(state.RuntimeTemporaryTargetRoutes)
	business.RuntimeDNSEvidence = cloneRuntimeDNSEvidence(state.RuntimeDNSEvidence)
	return business
}

func normalizeLegacyRuntimePolicy(
	policy model.RuntimePolicy,
	profileID string,
	available []model.PathRef,
) model.RuntimePolicy {
	// Schema 12 allowed a path that disappeared from the current Profile. Keep
	// that exact candidate identity for migration/repair UX while still filling
	// scalar defaults and rejecting malformed path kinds.
	validationPaths := append([]model.PathRef(nil), available...)
	validationPaths = append(validationPaths, policy.CandidatePaths...)
	return normalizeRuntimePolicy(policy, profileID, validationPaths)
}

func stateFromCoreBusinessStateV13(
	business coreBusinessStateFileV13,
	metadata coreStateDatabaseMetadata,
) stateFile {
	state := emptyState()
	state.EnhancementGrants = cloneEnhancementGrants(business.EnhancementGrants)
	state.RuntimeScopedTargetCache = cloneRuntimeEnhancementTargetCacheState(business.RuntimeScopedTargetCache)
	state.RuntimePersistentRepairs = cloneRuntimePersistentRepairs(business.RuntimePersistentRepairs)
	state.RuntimeTargetLearning = cloneRuntimeTargetLearning(business.RuntimeTargetLearning)
	state.RuntimeTemporaryTargetRoutes = cloneRuntimeTemporaryTargetRoutes(business.RuntimeTemporaryTargetRoutes)
	state.RuntimeDNSEvidence = cloneRuntimeDNSEvidence(business.RuntimeDNSEvidence)
	state.RuntimeHistoryRef = metadata.reference
	state.LastProfileID = business.LastProfileID
	state.Profiles = business.Profiles
	state.RoutingPolicy = business.RoutingPolicy
	state.RoutingPolicyAuthority = business.RoutingPolicyAuthority
	state.RuleOverlays = business.RuleOverlays
	state.AppVpnScopes = business.AppVpnScopes
	state.DecisionCache = business.DecisionCache
	state.MutationJournalGeneration = metadata.mutationJournalGeneration
	state.MutationDedupeFloorUnixMS = metadata.mutationDedupeFloorUnixMS
	state.RuntimePolicy = make(map[string]model.RuntimePolicy, len(business.RoutingPolicy))
	for profileID, bundle := range business.RoutingPolicy {
		state.RuntimePolicy[profileID] = cloneRuntimePolicy(bundle.RuntimePolicy)
	}
	return state
}
