package appservice

import (
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Lexical field order is part of the existing cross-language mutation hash.
type runtimeTargetMutationIdentity struct {
	Family   string `json:"family"`
	Kind     string `json:"kind"`
	Port     uint16 `json:"port"`
	Protocol string `json:"protocol"`
	Value    string `json:"value"`
}

func (value runtimeTargetMutationIdentity) identity() routing.TargetIdentity {
	return routing.TargetIdentity{Kind: routing.TargetKind(value.Kind), Value: value.Value, Port: value.Port, Protocol: routing.TargetProtocol(value.Protocol), Family: routing.TargetAddressFamily(value.Family)}
}

type clearRuntimeTargetMutationPayload struct {
	ExpectedConfigurationRevision   string                             `json:"expected_configuration_revision"`
	ExpectedObservationSourceSHA256 string                             `json:"expected_observation_source_sha256,omitempty"`
	ExpectedScopeEpoch              uint64                             `json:"expected_scope_epoch,omitempty"`
	ExpectedScopeIdentitySHA256     string                             `json:"expected_scope_identity_sha256,omitempty"`
	ExpectedStateVersion            *runtimeTargetMutationStateVersion `json:"expected_state_version,omitempty"`
	ExpectedTargetEpoch             uint64                             `json:"expected_target_epoch,omitempty"`
	ObservationOnly                 bool                               `json:"observation_only,omitempty"`
	ProfileID                       string                             `json:"profile_id"`
	Target                          runtimeTargetMutationIdentity      `json:"target"`
}
type runtimeTargetMutationStateVersion struct {
	Generation uint64 `json:"generation"`
	Lineage    string `json:"lineage"`
}

func (v runtimeTargetMutationStateVersion) version() model.StateVersion {
	return model.StateVersion{Lineage: v.Lineage, Generation: v.Generation}
}

type RuntimeTargetClearMutationResult struct {
	ObservationOnly                  bool
	ObservationSourceSHA256          string
	ConfigurationRevision            string
	ScopeIdentitySHA256              string
	ScopeEpoch                       uint64
	Target                           routing.TargetIdentity
	PreviousTargetEpoch, TargetEpoch uint64
	AppliesToNewConnections          bool
}

func validateClearRuntimeTargetMutation(payload clearRuntimeTargetMutationPayload) error {
	if err := validateRuntimeProfileID(payload.ProfileID, CoreMutationClearRuntimeTargetEvidence); err != nil {
		return err
	}
	if payload.ObservationOnly {
		if !validConfigurationRevision(payload.ExpectedConfigurationRevision) || !validConfigurationRevision(payload.ExpectedObservationSourceSHA256) ||
			payload.ExpectedStateVersion == nil || payload.ExpectedStateVersion.version().ValidateCommitted() != nil || payload.ExpectedScopeIdentitySHA256 != "" ||
			payload.ExpectedScopeEpoch != 0 || payload.ExpectedTargetEpoch != 0 {
			return errors.New("ordinary clear requires exact source/state CAS without execution epochs")
		}
		return routing.ValidateTargetIdentity(payload.Target.identity())
	}
	if payload.ExpectedObservationSourceSHA256 != "" || payload.ExpectedStateVersion != nil {
		return errors.New("legacy clear cannot use ordinary source fields")
	}
	if !validConfigurationRevision(payload.ExpectedConfigurationRevision) || !validConfigurationRevision(payload.ExpectedScopeIdentitySHA256) || payload.ExpectedScopeEpoch == 0 || payload.ExpectedTargetEpoch == 0 {
		return errors.New("target clear requires exact configuration, scope and target epoch")
	}
	return routing.ValidateTargetIdentity(payload.Target.identity())
}

func applyClearRuntimeTargetMutation(state *stateFile, payload clearRuntimeTargetMutationPayload, now time.Time, version model.StateVersion) (json.RawMessage, *mutationRejection) {
	reject := func(code, message string) (json.RawMessage, *mutationRejection) {
		return nil, &mutationRejection{code: code, message: message}
	}
	if _, exists := state.Profiles[payload.ProfileID]; !exists {
		return reject("not_found", "target clear profile no longer exists")
	}
	if payload.ObservationOnly {
		return applyOrdinaryTargetClearMutation(state, payload, now, version)
	}
	revision, err := profileConfigurationRevision(*state, payload.ProfileID, version.Lineage)
	value := state.RuntimeTargetLearning
	if err != nil || revision != payload.ExpectedConfigurationRevision || value == nil || value.Snapshot == nil {
		return reject("conflict", "target learning scope changed; refresh before clearing")
	}
	scopeID, err := routing.TargetEvidenceScopeSHA256(value.Snapshot.Scope)
	target := payload.Target.identity()
	if err != nil || value.Snapshot.Scope.Profile.ID != payload.ProfileID || value.Snapshot.Scope.ConfigurationRevision != revision ||
		scopeID != payload.ExpectedScopeIdentitySHA256 || value.ScopeEpoch != payload.ExpectedScopeEpoch || runtimeTargetLeaseEpoch(*value.Snapshot, target) != payload.ExpectedTargetEpoch {
		return reject("conflict", "target evidence changed; refresh before clearing")
	}
	if version.Generation == math.MaxUint64 {
		return reject("failed_precondition", "target clear generation is exhausted")
	}
	cleared, lease, err := routing.ClearTargetEvidence(*value.Snapshot, target, now.UnixMilli())
	if err != nil {
		return reject("conflict", "target clear clock or epoch is stale")
	}
	value.Snapshot = &cleared
	runtimeCatalogForgetTarget(value, target)
	floor := version.Generation + 1
	found := false
	for i := range value.TargetColdFloors {
		if value.TargetColdFloors[i].Target == target {
			value.TargetColdFloors[i].MinimumGeneration = floor
			found = true
		}
	}
	if !found {
		value.TargetColdFloors = append(value.TargetColdFloors, runtimeTargetColdFloor{Target: target, MinimumGeneration: floor})
	}
	kept := value.RecentEvents[:0]
	for _, event := range value.RecentEvents {
		if event.OrdinaryObservation != nil {
			kept = append(kept, event)
			continue
		}
		descriptor, err := runtimeTargetDescriptor(event)
		if err != nil || descriptor.Identity != target {
			kept = append(kept, event)
		}
	}
	value.RecentEvents = kept
	// The immutable command already contains scope and identity. Store only the
	// resulting epoch with profile ID, preserving the journal's 512-byte bound.
	result, err := json.Marshal(coreMutationResult{ProfileID: payload.ProfileID, TargetClearEpoch: &lease.Epoch})
	if err != nil {
		return reject("internal", "target clear receipt cannot be encoded")
	}
	return result, nil
}

func runtimeTargetClearOutcome(record storedMutationRecord) *RuntimeTargetClearMutationResult {
	if record.Operation != CoreMutationClearRuntimeTargetEvidence || record.State != MutationStateCommitted {
		return nil
	}
	var payload clearRuntimeTargetMutationPayload
	if decodeStrictJSON(record.Payload, &payload) != nil || validateClearRuntimeTargetMutation(payload) != nil {
		return nil
	}
	result, err := decodeCoreMutationResult(record.Result)
	if payload.ObservationOnly {
		if err != nil || !result.ObservationOnly || result.TargetClearEpoch != nil || result.ProfileID != payload.ProfileID || !validConfigurationRevision(result.ObservationSourceSHA256) {
			return nil
		}
		return &RuntimeTargetClearMutationResult{ObservationOnly: true, ObservationSourceSHA256: result.ObservationSourceSHA256,
			ConfigurationRevision: payload.ExpectedConfigurationRevision, Target: payload.Target.identity(), AppliesToNewConnections: false}
	}
	if err != nil || result.TargetClearEpoch == nil || *result.TargetClearEpoch <= payload.ExpectedTargetEpoch || result.ProfileID != payload.ProfileID {
		return nil
	}
	return &RuntimeTargetClearMutationResult{ConfigurationRevision: payload.ExpectedConfigurationRevision, ScopeIdentitySHA256: payload.ExpectedScopeIdentitySHA256,
		ScopeEpoch: payload.ExpectedScopeEpoch, Target: payload.Target.identity(), PreviousTargetEpoch: payload.ExpectedTargetEpoch, TargetEpoch: *result.TargetClearEpoch, AppliesToNewConnections: true}
}

func applyOrdinaryTargetClearMutation(state *stateFile, payload clearRuntimeTargetMutationPayload, now time.Time, version model.StateVersion) (json.RawMessage, *mutationRejection) {
	reject := func(message string) (json.RawMessage, *mutationRejection) {
		return nil, &mutationRejection{code: "conflict", message: message}
	}
	target := payload.Target.identity()
	revision, err := profileConfigurationRevision(*state, payload.ProfileID, version.Lineage)
	value := state.RuntimeTargetLearning
	if err != nil || revision != payload.ExpectedConfigurationRevision || payload.ExpectedStateVersion == nil || payload.ExpectedStateVersion.version() != version || value == nil ||
		now.UnixMilli() <= 0 || now.UnixMilli() > math.MaxInt64/1000000 || ordinaryObservationSubject(value, payload.ProfileID, &target) != payload.ExpectedObservationSourceSHA256 {
		return reject("ordinary diagnostic source/state changed")
	}
	if err := clearOrdinaryTargetRows(value, payload.ProfileID, target, now.UnixNano()); err != nil {
		return reject(err.Error())
	}
	if err := validateRuntimeTargetLearningState(state); err != nil {
		return reject(err.Error())
	}
	result, err := json.Marshal(coreMutationResult{ObservationOnly: true, ObservationSourceSHA256: ordinaryObservationSubject(value, payload.ProfileID, &target), ProfileID: payload.ProfileID})
	if err != nil {
		return reject(err.Error())
	}
	return result, nil
}
