package appservice

import (
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// mutateAndSaveLocked makes an in-memory state change and its durable snapshot
// one logical transaction. A failed commit restores the complete pre-mutation
// state. Once a persistence boundary reports that the new logical state may be
// installed, the new state must remain installed even when durability is
// uncertain.
func (s *stateStore) mutateAndSaveLocked(mutate func()) error {
	if err := s.ensureWritableLocked(); err != nil {
		return err
	}
	if s.backend == nil {
		nextVersion, err := s.nextVersionLocked()
		if err != nil {
			return err
		}
		mutate()
		s.version = nextVersion
		return nil
	}
	if err := s.takeRuntimeSaveErrorLocked(); err != nil {
		return err
	}
	before := cloneStateFile(s.state)
	mutate()
	return s.commitMutationLocked(before)
}

// mutateAndSaveIfChangedLocked is for normalization paths where a read may be
// a no-op. The callback must return true whenever it makes a semantic state
// change that belongs in the durable snapshot.
func (s *stateStore) mutateAndSaveIfChangedLocked(mutate func() bool) error {
	if err := s.ensureWritableLocked(); err != nil {
		return err
	}
	if s.backend == nil {
		before := cloneStateFile(s.state)
		if !mutate() {
			return nil
		}
		nextVersion, err := s.nextVersionLocked()
		if err != nil {
			s.state = before
			return err
		}
		s.version = nextVersion
		return nil
	}
	if err := s.takeRuntimeSaveErrorLocked(); err != nil {
		return err
	}
	before := cloneStateFile(s.state)
	if !mutate() {
		return nil
	}
	return s.commitMutationLocked(before)
}

// mutateAndSaveRuntimeLocked applies the same transaction semantics to
// high-frequency runtime updates. Deferred updates share the baseline captured
// before the first update in the batch, so an asynchronous commit failure can
// restore memory to the last state accepted by the persistence backend.
func (s *stateStore) mutateAndSaveRuntimeLocked(mutate func()) error {
	if err := s.ensureWritableLocked(); err != nil {
		return err
	}
	if s.backend == nil {
		nextVersion, err := s.nextVersionLocked()
		if err != nil {
			return err
		}
		mutate()
		s.version = nextVersion
		return nil
	}
	if err := s.takeRuntimeSaveErrorLocked(); err != nil {
		return err
	}
	now := time.Now()
	immediate := s.lastRuntimeSaveAt.IsZero() ||
		now.Sub(s.lastRuntimeSaveAt) >= runtimeSaveMinInterval
	// The first deferred mutation owns the rollback baseline for the whole
	// batch. Later reports mutate the same bounded runtime partition and must not
	// clone the potentially large business snapshot and journal again.
	var before stateFile
	if immediate || !s.runtimeSavePending {
		before = cloneStateFile(s.state)
	}
	mutate()
	if immediate {
		return s.commitMutationLocked(before)
	}
	if !s.runtimeSavePending {
		s.runtimeSaveBaseline = &before
	}
	s.runtimeSavePending = true
	if s.runtimeSaveTimer == nil {
		delay := runtimeSaveMinInterval - now.Sub(s.lastRuntimeSaveAt)
		s.runtimeSaveTimer = time.AfterFunc(delay, s.flushRuntimeSave)
	}
	return nil
}

func (s *stateStore) ensureGenerationAvailableLocked() error {
	_, err := s.nextVersionLocked()
	return err
}

func (s *stateStore) commitMutationLocked(before stateFile) error {
	err := s.saveLockedFrom(&before)
	if err != nil && !persistenceWasInstalled(err) {
		s.state = before
	}
	return err
}

func (s *stateStore) takeRuntimeSaveErrorLocked() error {
	// A deferred failure is delivered exactly once, before any later mutation.
	// This prevents a stale error from poisoning a future successful commit and
	// prevents the receiving call from changing state while reporting old work.
	err := s.runtimeSaveErr
	s.runtimeSaveErr = nil
	return err
}

func cloneStateFile(state stateFile) stateFile {
	clone := stateFile{
		RuntimeHistoryRef:         state.RuntimeHistoryRef,
		LastProfileID:             state.LastProfileID,
		MutationJournalGeneration: state.MutationJournalGeneration,
		MutationDedupeFloorUnixMS: state.MutationDedupeFloorUnixMS,
	}
	if state.Profiles != nil {
		clone.Profiles = make(map[string]storedProfile, len(state.Profiles))
		for id, stored := range state.Profiles {
			clone.Profiles[id] = cloneStoredProfile(stored)
		}
	}
	if state.RuntimePolicy != nil {
		clone.RuntimePolicy = make(map[string]model.RuntimePolicy, len(state.RuntimePolicy))
		for id, policy := range state.RuntimePolicy {
			clone.RuntimePolicy[id] = cloneRuntimePolicy(policy)
		}
	}
	if state.RoutingPolicy != nil {
		clone.RoutingPolicy = make(map[string]model.RoutingPolicyBundle, len(state.RoutingPolicy))
		for id, bundle := range state.RoutingPolicy {
			clone.RoutingPolicy[id] = model.CloneRoutingPolicyBundle(bundle)
		}
	}
	clone.RoutingPolicyAuthority = state.RoutingPolicyAuthority
	if state.RoutingPolicyAuthority.AdoptedCoreStateVersion != nil {
		version := *state.RoutingPolicyAuthority.AdoptedCoreStateVersion
		clone.RoutingPolicyAuthority.AdoptedCoreStateVersion = &version
	}
	if state.RuleOverlays != nil {
		clone.RuleOverlays = make(map[string][]model.RuleOverlay, len(state.RuleOverlays))
		for id, overlays := range state.RuleOverlays {
			clone.RuleOverlays[id] = cloneStateRuleOverlays(overlays)
		}
	}
	if state.DecisionCache != nil {
		clone.DecisionCache = make(map[string][]model.DecisionCache, len(state.DecisionCache))
		for id, caches := range state.DecisionCache {
			clone.DecisionCache[id] = cloneStateSlice(caches)
		}
	}
	if state.Observations != nil {
		clone.Observations = make(map[string][]model.RuntimeObservation, len(state.Observations))
		for id, observations := range state.Observations {
			clone.Observations[id] = cloneRuntimeObservations(observations)
		}
	}
	if state.MetricSamples != nil {
		clone.MetricSamples = make(map[string][]model.MetricSample, len(state.MetricSamples))
		for id, samples := range state.MetricSamples {
			clone.MetricSamples[id] = cloneMetricSamples(samples)
		}
	}
	if state.MetricSampleRetentionSaturated != nil {
		clone.MetricSampleRetentionSaturated = cloneStateMap(
			state.MetricSampleRetentionSaturated,
		)
	}
	if state.RuntimeChanges != nil {
		clone.RuntimeChanges = make(map[string][]model.RuntimeChange, len(state.RuntimeChanges))
		for id, changes := range state.RuntimeChanges {
			clone.RuntimeChanges[id] = cloneRuntimeChanges(changes)
		}
	}
	if state.RuntimeChangeRetentionSaturated != nil {
		clone.RuntimeChangeRetentionSaturated = cloneStateMap(
			state.RuntimeChangeRetentionSaturated,
		)
	}
	if state.RuntimeChangeSequence != nil {
		clone.RuntimeChangeSequence = cloneStateMap(state.RuntimeChangeSequence)
	}
	if state.MutationJournal != nil {
		clone.MutationJournal = make(map[string]storedMutationRecord, len(state.MutationJournal))
		for id, record := range state.MutationJournal {
			clone.MutationJournal[id] = cloneStoredMutationRecord(record)
		}
	}
	return clone
}

func cloneStoredProfile(stored storedProfile) storedProfile {
	clone := stored
	clone.Profile = cloneProfile(stored.Profile)
	return clone
}

func cloneProfile(profile *model.Profile) *model.Profile {
	if profile == nil {
		return nil
	}
	clone := *profile
	clone.Nodes = cloneStateSlice(profile.Nodes)
	for index := range clone.Nodes {
		clone.Nodes[index].Tags = cloneStateSlice(profile.Nodes[index].Tags)
		if profile.Nodes[index].Attributes != nil {
			clone.Nodes[index].Attributes = make(map[string]string, len(profile.Nodes[index].Attributes))
			for key, value := range profile.Nodes[index].Attributes {
				clone.Nodes[index].Attributes[key] = value
			}
		}
	}
	clone.ProxyGroups = cloneStateSlice(profile.ProxyGroups)
	for index := range clone.ProxyGroups {
		clone.ProxyGroups[index].Proxies = cloneStateSlice(profile.ProxyGroups[index].Proxies)
	}
	clone.Rules = cloneStateSlice(profile.Rules)
	clone.Warnings = cloneStateSlice(profile.Warnings)
	return &clone
}

func cloneRuntimePolicy(policy model.RuntimePolicy) model.RuntimePolicy {
	policy.CandidatePaths = cloneStateSlice(policy.CandidatePaths)
	return policy
}

func cloneStateRuleOverlays(overlays []model.RuleOverlay) []model.RuleOverlay {
	if overlays == nil {
		return nil
	}
	clone := cloneStateSlice(overlays)
	for index := range clone {
		clone[index].CandidatePaths = cloneStateSlice(overlays[index].CandidatePaths)
		if overlays[index].FixedPath != nil {
			path := *overlays[index].FixedPath
			clone[index].FixedPath = &path
		}
	}
	return clone
}

func cloneRuntimeObservations(observations []model.RuntimeObservation) []model.RuntimeObservation {
	if observations == nil {
		return nil
	}
	clone := cloneStateSlice(observations)
	for index := range clone {
		clone[index].Chain = cloneStateSlice(observations[index].Chain)
		clone[index].Provenance = cloneRuntimeEvidenceProvenance(observations[index].Provenance)
	}
	return clone
}

func cloneRuntimeChanges(changes []model.RuntimeChange) []model.RuntimeChange {
	if changes == nil {
		return nil
	}
	clone := cloneStateSlice(changes)
	for index := range clone {
		change := &clone[index]
		if changes[index].PreviousRuntimePolicy != nil {
			policy := cloneRuntimePolicy(*changes[index].PreviousRuntimePolicy)
			change.PreviousRuntimePolicy = &policy
		}
		if changes[index].PreviousRuleOverlay != nil {
			rule := cloneStateRuleOverlays([]model.RuleOverlay{*changes[index].PreviousRuleOverlay})[0]
			change.PreviousRuleOverlay = &rule
		}
		if changes[index].PreviousDecisionCache != nil {
			cache := *changes[index].PreviousDecisionCache
			change.PreviousDecisionCache = &cache
		}
		change.PreviousMetricSamples = cloneMetricSamples(changes[index].PreviousMetricSamples)
	}
	return clone
}

func cloneStateSlice[T any](values []T) []T {
	if values == nil {
		return nil
	}
	clone := make([]T, len(values))
	copy(clone, values)
	return clone
}

func cloneStateMap[K comparable, V any](values map[K]V) map[K]V {
	if values == nil {
		return nil
	}
	clone := make(map[K]V, len(values))
	for key, value := range values {
		clone[key] = value
	}
	return clone
}
