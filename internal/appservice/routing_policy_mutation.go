package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

type RoutingPolicyAdoptionResult struct {
	AdoptionWitnessSHA256 string `json:"adoption_witness_sha256"`
}

type canonicalCoreStateVersion struct {
	Generation uint64 `json:"generation"`
	Lineage    string `json:"lineage"`
}

type canonicalHostStateVersion struct {
	Generation uint64 `json:"generation"`
	Lineage    string `json:"lineage"`
}

type canonicalRoutingPolicyAdoptionRequest struct {
	ExpectedCatalogStateVersion canonicalCoreStateVersion `json:"expected_catalog_state_version"`
	LegacyHostStateVersion      canonicalHostStateVersion `json:"legacy_host_state_version"`
	LegacyPreferencesGeneration uint64                    `json:"legacy_preferences_generation"`
	LegacySmartRouting          *bool                     `json:"legacy_smart_routing,omitempty"`
}

type routingPolicyAdoptionWitness struct {
	CatalogStateVersion         canonicalCoreStateVersion `json:"catalog_state_version"`
	LegacyHostStateVersion      canonicalHostStateVersion `json:"legacy_host_state_version"`
	LegacyPreferencesGeneration uint64                    `json:"legacy_preferences_generation"`
	LegacySmartRouting          bool                      `json:"legacy_smart_routing"`
	PolicyHashes                []string                  `json:"policy_hashes"`
}

func canonicalRoutingPolicyMutationPayload(
	operation CoreMutationOperation,
	raw json.RawMessage,
) (json.RawMessage, any, bool, error) {
	if operation != CoreMutationAdoptLegacyRoutingPolicyAuthority {
		return nil, nil, false, nil
	}
	var payload model.AdoptLegacyRoutingPolicyAuthorityRequest
	if err := decodeStrictJSON(raw, &payload); err != nil {
		return nil, nil, true, fmt.Errorf("mutation request: decode %s payload: %w", operation, err)
	}
	if err := payload.ExpectedCatalogStateVersion.ValidateCommitted(); err != nil {
		return nil, nil, true, errors.New("mutation request: adoption expected_catalog_state_version is invalid")
	}
	if err := payload.LegacyHostStateVersion.Validate(); err != nil {
		return nil, nil, true, errors.New("mutation request: adoption legacy_host_state_version is invalid")
	}
	if payload.LegacyPreferencesGeneration == 0 ||
		payload.LegacyPreferencesGeneration > maxSQLiteIntegerGeneration ||
		payload.LegacyHostStateVersion.Generation > maxSQLiteIntegerGeneration {
		return nil, nil, true, errors.New("mutation request: adoption generation is outside SQLite bounds")
	}
	canonical := canonicalRoutingPolicyAdoptionRequest{
		ExpectedCatalogStateVersion: canonicalCoreStateVersion{
			Generation: payload.ExpectedCatalogStateVersion.Generation,
			Lineage:    payload.ExpectedCatalogStateVersion.Lineage,
		},
		LegacyHostStateVersion: canonicalHostStateVersion{
			Generation: payload.LegacyHostStateVersion.Generation,
			Lineage:    payload.LegacyHostStateVersion.Lineage,
		},
		LegacyPreferencesGeneration: payload.LegacyPreferencesGeneration,
		LegacySmartRouting:          payload.LegacySmartRouting,
	}
	encoded, err := json.Marshal(canonical)
	if err != nil {
		return nil, nil, true, fmt.Errorf("mutation request: encode %s payload: %w", operation, err)
	}
	return encoded, payload, true, nil
}

func applyRoutingPolicyMutationToState(
	_ context.Context,
	state *stateFile,
	validated validatedCoreMutation,
	currentVersion model.StateVersion,
	reservationVersion model.StateVersion,
) (json.RawMessage, *mutationRejection, bool) {
	payload, ok := validated.typedPayload.(model.AdoptLegacyRoutingPolicyAuthorityRequest)
	if !ok {
		return nil, nil, false
	}
	reject := func(code, message string) (json.RawMessage, *mutationRejection, bool) {
		return nil, &mutationRejection{code: code, message: message}, true
	}
	if currentVersion != reservationVersion ||
		!reservationVersion.SameLineage(payload.ExpectedCatalogStateVersion) ||
		payload.ExpectedCatalogStateVersion.Generation == ^uint64(0) ||
		payload.ExpectedCatalogStateVersion.Generation+1 != reservationVersion.Generation {
		return reject("conflict", "routing-policy catalog changed before authority adoption")
	}
	if err := materializeRoutingPolicyState(state); err != nil {
		return reject("failed_precondition", err.Error())
	}
	if state.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationLegacyHostPreferenceNeeded {
		return reject("failed_precondition", "routing-policy authority is not awaiting legacy adoption")
	}
	legacySmartRouting := true
	if payload.LegacySmartRouting != nil {
		legacySmartRouting = *payload.LegacySmartRouting
	}
	profileIDs := make([]string, 0, len(state.Profiles))
	for profileID := range state.Profiles {
		profileIDs = append(profileIDs, profileID)
	}
	sort.Strings(profileIDs)
	policyHashes := make([]string, 0, len(profileIDs))
	for _, profileID := range profileIDs {
		stored := state.Profiles[profileID]
		bundle, exists := state.RoutingPolicy[profileID]
		if !exists || stored.Profile == nil ||
			bundle.MigrationState != model.RoutingPolicyMigrationLegacyHostPreferenceNeeded ||
			bundle.Compatibility != model.RoutingPolicyCompatibilityMigrationRequired ||
			bundle.DynamicRulesEnabled != nil || bundle.PolicySHA256 != "" {
			return reject("failed_precondition", "routing-policy migration bundle is inconsistent")
		}
		dynamicRulesEnabled := legacySmartRouting
		bundle.Mode = model.RoutingPolicyModeCustom
		bundle.BuiltIn = nil
		bundle.DynamicRulesEnabled = &dynamicRulesEnabled
		bundle.ResolvedProfileContentSHA256 = stored.Profile.ContentSHA256
		bundle.Compatibility = model.RoutingPolicyCompatibilityApplicable
		bundle.Issues = nil
		known := knownPathMap(availablePaths(stored.Profile))
		for _, path := range bundle.RuntimePolicy.CandidatePaths {
			if _, exists := known[pathKey(path)]; exists {
				continue
			}
			missing := path
			bundle.Issues = append(bundle.Issues, model.RoutingPolicyIssue{
				Code:       "routing_policy.path_unavailable",
				MessageKey: "policy.issue.path_unavailable",
				Field:      "runtime_policy.candidate_paths",
				Path:       &missing,
			})
			if len(bundle.Issues) == maxRoutingPolicyIssues {
				break
			}
		}
		if len(bundle.Issues) != 0 {
			bundle.Compatibility = model.RoutingPolicyCompatibilityProfileChanged
		}
		bundle.MigrationState = model.RoutingPolicyMigrationAdopted
		hash, err := policycatalog.CanonicalPolicySHA256(bundle)
		if err != nil {
			return reject("failed_precondition", "routing-policy bundle could not be canonicalized")
		}
		bundle.PolicySHA256 = hash
		state.RoutingPolicy[profileID] = bundle
		state.RuntimePolicy[profileID] = cloneRuntimePolicy(bundle.RuntimePolicy)
		policyHashes = append(policyHashes, hash)
	}
	sort.Strings(policyHashes)
	witnessPayload := routingPolicyAdoptionWitness{
		CatalogStateVersion: canonicalCoreStateVersion{
			Generation: payload.ExpectedCatalogStateVersion.Generation,
			Lineage:    payload.ExpectedCatalogStateVersion.Lineage,
		},
		LegacyHostStateVersion: canonicalHostStateVersion{
			Generation: payload.LegacyHostStateVersion.Generation,
			Lineage:    payload.LegacyHostStateVersion.Lineage,
		},
		LegacyPreferencesGeneration: payload.LegacyPreferencesGeneration,
		LegacySmartRouting:          legacySmartRouting,
		PolicyHashes:                policyHashes,
	}
	canonicalWitness, err := json.Marshal(witnessPayload)
	if err != nil {
		return reject("internal", "routing-policy adoption witness could not be encoded")
	}
	digest := sha256.Sum256(canonicalWitness)
	witness := "sha256:" + hex.EncodeToString(digest[:])
	if currentVersion.Generation == ^uint64(0) {
		return reject("failed_precondition", "routing-policy adoption StateVersion is exhausted")
	}
	adoptedVersion := currentVersion
	adoptedVersion.Generation++
	state.RoutingPolicyAuthority = model.RoutingPolicyAuthority{
		Version:                 routingPolicyAuthorityVersion,
		MigrationState:          model.RoutingPolicyMigrationAdopted,
		AdoptionWitnessSHA256:   witness,
		AdoptedCoreStateVersion: &adoptedVersion,
	}
	result, err := json.Marshal(RoutingPolicyAdoptionResult{AdoptionWitnessSHA256: witness})
	if err != nil {
		return reject("internal", "routing-policy adoption result could not be encoded")
	}
	return result, nil, true
}

func DecodeRoutingPolicyAdoptionResult(raw json.RawMessage) (RoutingPolicyAdoptionResult, error) {
	if len(raw) == 0 || len(raw) > maxMutationResultBytes {
		return RoutingPolicyAdoptionResult{}, errors.New("routing-policy adoption result size is invalid")
	}
	var result RoutingPolicyAdoptionResult
	if err := decodeStrictJSON(raw, &result); err != nil {
		return RoutingPolicyAdoptionResult{}, err
	}
	if !validPayloadFingerprint(result.AdoptionWitnessSHA256) {
		return RoutingPolicyAdoptionResult{}, errors.New("routing-policy adoption witness is invalid")
	}
	canonical, err := json.Marshal(result)
	if err != nil || string(canonical) != string(raw) {
		return RoutingPolicyAdoptionResult{}, errors.New("routing-policy adoption result is not canonical")
	}
	return result, nil
}
