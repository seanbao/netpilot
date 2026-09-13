package appservice

import (
	"encoding/json"
	"errors"
	"math"
	"slices"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const maxPausedTransferTargetsPerProfile = 256

// Explicit user policy belongs to the profile, not to a network/learning lease.
// Keep a revision tombstone after resume so a stale pause cannot pass an ABA CAS.
type storedTargetTransferControls struct {
	Revision uint64                   `json:"revision"`
	Paused   []routing.TargetIdentity `json:"paused,omitempty"`
}

type RuntimeTargetTransferControl struct {
	Revision uint64
	Paused   bool
}

type setRuntimeTargetTransferPausedPayload struct {
	ExpectedConfigurationRevision string                        `json:"expected_configuration_revision"`
	ExpectedControlRevision       *uint64                       `json:"expected_control_revision"`
	Paused                        *bool                         `json:"paused"`
	ProfileID                     string                        `json:"profile_id"`
	Target                        runtimeTargetMutationIdentity `json:"target"`
}

type RuntimeTargetTransferControlMutationResult struct {
	ConfigurationRevision                    string
	PreviousControlRevision, ControlRevision uint64
	Target                                   routing.TargetIdentity
	Paused, AppliesToNewConnections          bool
}

func cloneTargetTransferControls(v *storedTargetTransferControls) *storedTargetTransferControls {
	if v == nil {
		return nil
	}
	return &storedTargetTransferControls{Revision: v.Revision, Paused: append([]routing.TargetIdentity(nil), v.Paused...)}
}

func runtimeTargetTransferControl(state stateFile, profile string, target routing.TargetIdentity) RuntimeTargetTransferControl {
	value := state.Profiles[profile].TransferControls
	if value == nil {
		return RuntimeTargetTransferControl{}
	}
	return RuntimeTargetTransferControl{Revision: value.Revision, Paused: slices.Contains(value.Paused, target)}
}

func validateTargetTransferControls(state *stateFile) error {
	for _, profile := range state.Profiles {
		v := profile.TransferControls
		if v == nil {
			continue
		}
		if v.Revision == 0 || len(v.Paused) > maxPausedTransferTargetsPerProfile {
			return errors.New("transfer controls: invalid revision or capacity")
		}
		seen := map[routing.TargetIdentity]bool{}
		for _, target := range v.Paused {
			if routing.ValidateTargetIdentity(target) != nil || seen[target] {
				return errors.New("transfer controls: invalid or duplicate target")
			}
			seen[target] = true
		}
	}
	return nil
}

func validateSetRuntimeTargetTransferPaused(payload setRuntimeTargetTransferPausedPayload) error {
	if err := validateRuntimeProfileID(payload.ProfileID, CoreMutationSetRuntimeTargetTransferPaused); err != nil {
		return err
	}
	if !validConfigurationRevision(payload.ExpectedConfigurationRevision) || payload.ExpectedControlRevision == nil || payload.Paused == nil {
		return errors.New("transfer control requires configuration and explicit revision/paused values")
	}
	if protocol := payload.Target.identity().Protocol; protocol != routing.TargetTCP && protocol != routing.TargetUDP {
		return errors.New("transfer control requires a TCP or UDP target")
	}
	return routing.ValidateTargetIdentity(payload.Target.identity())
}

func applySetRuntimeTargetTransferPaused(state *stateFile, payload setRuntimeTargetTransferPausedPayload, version model.StateVersion) (json.RawMessage, *mutationRejection) {
	reject := func(code, message string) (json.RawMessage, *mutationRejection) {
		return nil, &mutationRejection{code: code, message: message}
	}
	profile, ok := state.Profiles[payload.ProfileID]
	if !ok {
		return reject("not_found", "transfer control profile no longer exists")
	}
	revision, err := profileConfigurationRevision(*state, payload.ProfileID, version.Lineage)
	target := payload.Target.identity()
	current := runtimeTargetTransferControl(*state, payload.ProfileID, target)
	if err != nil || revision != payload.ExpectedConfigurationRevision || current.Revision != *payload.ExpectedControlRevision {
		return reject("conflict", "transfer control changed; refresh before submitting")
	}
	if current.Revision == math.MaxUint64 {
		return reject("failed_precondition", "transfer control revision exhausted")
	}
	control := cloneTargetTransferControls(profile.TransferControls)
	if control == nil {
		control = &storedTargetTransferControls{}
	}
	if *payload.Paused && !current.Paused {
		if len(control.Paused) >= maxPausedTransferTargetsPerProfile {
			return reject("resource_exhausted", "paused transfer target capacity reached")
		}
		control.Paused = append(control.Paused, target)
	} else if !*payload.Paused {
		control.Paused = slices.DeleteFunc(control.Paused, func(t routing.TargetIdentity) bool { return t == target })
	}
	control.Revision++
	profile.TransferControls = control
	state.Profiles[payload.ProfileID] = profile
	// Do not clear samples or change a trial identity: pause/resume never grants
	// fresh allowance. Core StateVersion makes the next native publication fresh.
	result, err := json.Marshal(coreMutationResult{ProfileID: payload.ProfileID, TargetTransferControlRevision: &control.Revision})
	if err != nil {
		return reject("internal", "transfer control receipt could not be encoded")
	}
	return result, nil
}

func runtimeTargetTransferControlOutcome(record storedMutationRecord) *RuntimeTargetTransferControlMutationResult {
	if record.Operation != CoreMutationSetRuntimeTargetTransferPaused || record.State != MutationStateCommitted {
		return nil
	}
	var payload setRuntimeTargetTransferPausedPayload
	if decodeStrictJSON(record.Payload, &payload) != nil || validateSetRuntimeTargetTransferPaused(payload) != nil {
		return nil
	}
	r, err := decodeCoreMutationResult(record.Result)
	if err != nil || r.ProfileID != payload.ProfileID || r.TargetTransferControlRevision == nil || *payload.ExpectedControlRevision == math.MaxUint64 || *r.TargetTransferControlRevision != *payload.ExpectedControlRevision+1 {
		return nil
	}
	return &RuntimeTargetTransferControlMutationResult{ConfigurationRevision: payload.ExpectedConfigurationRevision, PreviousControlRevision: *payload.ExpectedControlRevision,
		ControlRevision: *r.TargetTransferControlRevision, Target: payload.Target.identity(), Paused: *payload.Paused, AppliesToNewConnections: true}
}

func runtimeCommittedTransferControl(store *stateStore, profile string, target routing.TargetIdentity) RuntimeTargetTransferControl {
	state := store.state
	if store.runtimeSavePending && store.runtimeSaveBaseline != nil {
		state = *store.runtimeSaveBaseline
	}
	return runtimeTargetTransferControl(state, profile, target)
}

// Transfer-dependent read and preallocation fences must observe the same
// committed, exact-target user policy as trial issuance. An unavailable/pending
// authority head grants no preference or new trial connection; unrelated Core
// read or telemetry-write locks do not suppress committed policy.
func scopedTransferControlEnabled(store *stateStore, profile string, target routing.TargetIdentity) bool {
	head, available := readRuntimeEnhancementAuthority(store)
	if !available || !head.shapeValid || head.lifecycle != stateLifecycleOpen || head.durabilityUncertain {
		return false
	}
	value, ok := head.profiles[profile]
	return ok && value.profilePresent && !slices.Contains(value.paused, target)
}
