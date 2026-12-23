package appservice

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const runtimeTargetStateSchema = 1
const runtimeTargetRecentLimit = 256
const runtimeTargetIssuedLimit = 8

type runtimeTargetColdFloor struct {
	Target            routing.TargetIdentity `json:"target"`
	MinimumGeneration uint64                 `json:"minimum_generation"`
}

type runtimeTargetLearningState struct {
	ObservationOnly       bool                                `json:"observation_only,omitempty"`
	OrdinaryClearBarriers []runtimeOrdinaryTargetClearBarrier `json:"ordinary_clear_barriers,omitempty"`
	TransferDecisions     []runtimeTransferDecision           `json:"transfer_decisions,omitempty"`
	CatalogIdentitySHA256 string                              `json:"catalog_identity_sha256,omitempty"`
	ObservedBindings      []routing.RouteObservedBinding      `json:"observed_bindings,omitempty"`
	SchemaVersion         uint32                              `json:"schema_version"`
	ScopeEpoch            uint64                              `json:"scope_epoch"`
	Snapshot              *routing.TargetEvidenceSnapshot     `json:"snapshot,omitempty"`
	ColdPlanFloor         uint64                              `json:"cold_plan_floor"`
	TargetColdFloors      []runtimeTargetColdFloor            `json:"target_cold_floors,omitempty"`
	RecentEvents          []RuntimeTargetEvent                `json:"recent_events,omitempty"`
}

// Issued snapshots are process-local capabilities. They are never restored
// from history, synthesized from a receipt, or counted as a business mutation.
type runtimeTargetIssuedSnapshot struct {
	Result           RuntimeRoutePlanSnapshotResult
	ArtifactSHA256   string
	IssuedAtUnixMS   int64
	ValidUntilUnixMS int64
}

// These are the only mutable leaves of a recent event. An empty chain
// is omitted on disk. Keep the same shape as the canonical JSON projection.
func cloneRecentEvent(event RuntimeTargetEvent) RuntimeTargetEvent {
	if len(event.AdapterChain) == 0 {
		event.AdapterChain = nil
	} else {
		event.AdapterChain = slices.Clone(event.AdapterChain)
	}
	if event.OrdinaryObservation != nil {
		meta := *event.OrdinaryObservation
		if meta.UID != nil {
			id := *meta.UID
			meta.UID = &id
		}
		event.OrdinaryObservation = &meta
	}
	return event
}

func cloneRuntimeTargetLearning(value *runtimeTargetLearningState) *runtimeTargetLearningState {
	if value == nil {
		return nil
	}
	// Keep the full deep-copy contract, but don't re-encode or parse up
	// to 256 unrelated events every time a reader needs a detached snapshot.
	header := *value
	header.RecentEvents = nil
	payload, err := json.Marshal(&header)
	if err != nil {
		panic(err)
	}
	var clone runtimeTargetLearningState
	if err := json.Unmarshal(payload, &clone); err != nil {
		panic(err)
	}
	if len(value.RecentEvents) != 0 {
		clone.RecentEvents = make([]RuntimeTargetEvent, len(value.RecentEvents))
		for i := range value.RecentEvents {
			clone.RecentEvents[i] = cloneRecentEvent(value.RecentEvents[i])
		}
	}
	return &clone
}

func validateRuntimeTargetLearningState(state *stateFile) error {
	return validateTargetLearningWithMatches(state, nil)
}
func validateTargetLearningWithMatches(state *stateFile, matched *matchedTargetEvidence) error {
	value := state.RuntimeTargetLearning
	if value == nil {
		return nil
	}
	if value.SchemaVersion != runtimeTargetStateSchema || value.ScopeEpoch == 0 ||
		len(value.RecentEvents) > runtimeTargetRecentLimit || len(value.TargetColdFloors) > routing.MaxTargetEvidenceEntries ||
		len(value.ObservedBindings) > routing.MaxRouteObservedBindings ||
		value.CatalogIdentitySHA256 != "" && !validConfigurationRevision(value.CatalogIdentitySHA256) {
		return fmt.Errorf("runtime target learning: invalid schema, epoch or capacity")
	}
	if value.Snapshot == nil {
		if value.ObservationOnly {
			if len(value.TargetColdFloors) != 0 || len(value.ObservedBindings) != 0 || len(value.TransferDecisions) != 0 || value.CatalogIdentitySHA256 != "" || value.ColdPlanFloor != 0 {
				return routing.ErrTargetEvidenceFence
			}
			return validateOrdinaryHistory(state, value, matched)
		}
		if len(value.TargetColdFloors) != 0 || len(value.RecentEvents) != 0 || len(value.ObservedBindings) != 0 || len(value.TransferDecisions) != 0 {
			return fmt.Errorf("runtime target learning: inactive scope has retained facts")
		}
		return nil
	}
	if value.ObservationOnly {
		return routing.ErrTargetEvidenceFence
	}
	if err := validateOrdinaryHistory(state, value, matched); err != nil {
		return err
	}
	snapshot := value.Snapshot
	if snapshot.ScopeEpoch != value.ScopeEpoch {
		return routing.ErrTargetEvidenceFence
	}
	if _, ok := state.Profiles[snapshot.Scope.Profile.ID]; !ok {
		return routing.ErrTargetEvidenceFence
	}
	if err := routing.ValidateTargetEvidenceSnapshot(*snapshot, snapshot.Scope, value.ScopeEpoch, snapshot.ObservedAtUnixMS); err != nil {
		return err
	}
	seen := map[routing.TargetIdentity]bool{}
	for _, floor := range value.TargetColdFloors {
		if floor.MinimumGeneration == 0 || seen[floor.Target] || runtimeTargetLeaseEpoch(*snapshot, floor.Target) == 0 {
			return routing.ErrTargetEvidenceFence
		}
		seen[floor.Target] = true
	}
	for _, event := range value.RecentEvents {
		if event.OrdinaryObservation != nil {
			continue // Validated as inert raw history, never a reducer event.
		}
		if err := validateRuntimeTargetRawEvent(event); err != nil {
			return err
		}
	}
	if err := validateRuntimeCatalogObservedState(value); err != nil {
		return err
	}
	if err := validateRuntimeTransferDecisions(value); err != nil {
		return err
	}
	return nil
}

// Content revisions may repeat after undo. Advancing a separate scope epoch on
// every intervening edit/disable prevents a receipt from that earlier revision
// from becoming valid again after the configuration is restored.
func invalidateRuntimeTargetConfiguration(state *stateFile, lineage string) {
	value := state.RuntimeTargetLearning
	if value == nil {
		return
	}
	pruneRuntimeOrdinaryDeletedProfiles(state, value)
	if value.Snapshot == nil {
		return
	}
	scope := value.Snapshot.Scope
	revision, err := profileConfigurationRevision(*state, scope.Profile.ID, lineage)
	enabled := state.RuntimePolicy[scope.Profile.ID].Enabled
	if bundle, ok := state.RoutingPolicy[scope.Profile.ID]; ok {
		enabled = bundle.RuntimePolicy.Enabled
	}
	if err == nil && revision == scope.ConfigurationRevision && enabled {
		return
	}
	if value.ScopeEpoch < math.MaxUint64 {
		value.ScopeEpoch++
	}
	value.Snapshot = nil
	value.CatalogIdentitySHA256 = ""
	value.ObservedBindings = nil
	value.TransferDecisions = nil
	value.TargetColdFloors = nil
	value.RecentEvents = runtimeOrdinaryEvents(value.RecentEvents)
	value.ObservationOnly = len(value.RecentEvents) != 0 || len(value.OrdinaryClearBarriers) != 0
	value.ColdPlanFloor = 0
}

func runtimeTargetLeaseEpoch(snapshot routing.TargetEvidenceSnapshot, target routing.TargetIdentity) uint64 {
	for _, lease := range snapshot.Leases {
		if lease.Target == target {
			return lease.Epoch
		}
	}
	return 0
}

func runtimeTargetCommittedLearning(store *stateStore) *runtimeTargetLearningState {
	if store.runtimeSavePending && store.runtimeSaveBaseline != nil {
		return (*store.runtimeSaveBaseline).RuntimeTargetLearning
	}
	return store.state.RuntimeTargetLearning
}

func runtimeTargetVersionMatches(expected, actual model.StateVersion) bool {
	return expected == (model.StateVersion{}) || expected == actual
}
