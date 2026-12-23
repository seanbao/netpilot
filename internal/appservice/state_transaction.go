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
	return s.mutateAndSaveErrLocked(func() error {
		mutate()
		return nil
	})
}

func (s *stateStore) mutateAndSaveErrLocked(mutate func() error) error {
	defer publishRuntimeEnhancementAuthorityLocked(s)
	if err := s.ensureWritableLocked(); err != nil {
		return err
	}
	var nextVersion model.StateVersion
	if s.backend == nil {
		var err error
		nextVersion, err = s.nextVersionLocked()
		if err != nil {
			return err
		}
	} else if err := s.takeRuntimeSaveErrorLocked(); err != nil {
		return err
	}
	return s.withBusinessBaselineLocked(func(before stateFile) error {
		if err := mutate(); err != nil {
			s.state = before
			return err
		}
		if err := prepareStateSave(before, &s.state, s.version.Lineage, time.Now()); err != nil {
			s.state = before
			return err
		}
		if s.backend == nil {
			authorityMutation := beginRuntimeEnhancementAuthorityCandidateMutationLocked(s)
			defer endRuntimeEnhancementAuthorityMutationLocked(s, authorityMutation)
			s.advanceCommittedVersionLocked(nextVersion, &before)
			return nil
		}
		return s.commitMutationLocked(before)
	})
}

// Detach the pending batch before an edit. A no-op or rollback leaves the
// batch pending and lets it share the live business fields again.
func (s *stateStore) withBusinessBaselineLocked(apply func(stateFile) error) error {
	before := cloneStateFile(s.state)
	if !s.runtimeSaveBaselineSharedBusiness {
		return apply(before)
	}
	s.setPendingBaselineBusinessLocked(before, false)
	err := apply(before)
	s.setPendingBaselineBusinessLocked(s.state, true)
	return err
}

func (s *stateStore) setPendingBaselineBusinessLocked(source stateFile, shared bool) {
	baseline := s.runtimeSaveBaseline
	if !s.runtimeSavePending || baseline == nil {
		return
	}
	baseline.Profiles = source.Profiles
	baseline.MutationJournal = source.MutationJournal
	baseline.EnhancementGrants = source.EnhancementGrants
	baseline.RoutingPolicy = source.RoutingPolicy
	baseline.RoutingPolicyAuthority = source.RoutingPolicyAuthority
	baseline.RuntimePolicy = source.RuntimePolicy
	baseline.RuleOverlays = source.RuleOverlays
	baseline.AppVpnScopes = source.AppVpnScopes
	s.runtimeSaveBaselineSharedBusiness = shared
}

func prepareStateSave(before stateFile, candidate *stateFile, lineage string, now time.Time) error {
	if err := reconcileEnhancementGrantLifecycle(before, candidate, lineage); err != nil {
		return err
	}
	invalidateRuntimeTargetConfiguration(candidate, lineage)
	invalidateRuntimeDNSDeletedProfiles(candidate)
	invalidateRuntimeEnhancementTargetDeletedProfiles(candidate)
	if err := invalidateRuntimeTargetDirectives(candidate, lineage); err != nil {
		return err
	}
	return recordProfileRevisionTransitions(before, candidate, now)
}

// mutateAndSaveIfChangedLocked is for normalization paths where a read may be
// a no-op. The callback must return true whenever it makes a semantic state
// change that belongs in the durable snapshot.
func (s *stateStore) mutateAndSaveIfChangedLocked(mutate func() bool) error {
	defer publishRuntimeEnhancementAuthorityLocked(s)
	if err := s.ensureWritableLocked(); err != nil {
		return err
	}
	if s.backend != nil {
		if err := s.takeRuntimeSaveErrorLocked(); err != nil {
			return err
		}
	}
	return s.withBusinessBaselineLocked(func(before stateFile) error {
		if !mutate() {
			return nil
		}
		if err := reconcileEnhancementGrantLifecycle(before, &s.state, s.version.Lineage); err != nil {
			s.state = before
			return err
		}
		invalidateRuntimeTargetConfiguration(&s.state, s.version.Lineage)
		invalidateRuntimeDNSDeletedProfiles(&s.state)
		invalidateRuntimeEnhancementTargetDeletedProfiles(&s.state)
		if err := invalidateRuntimeTargetDirectives(&s.state, s.version.Lineage); err != nil {
			s.state = before
			return err
		}
		if s.backend == nil {
			nextVersion, err := s.nextVersionLocked()
			if err != nil {
				s.state = before
				return err
			}
			authorityMutation := beginRuntimeEnhancementAuthorityCandidateMutationLocked(s)
			defer endRuntimeEnhancementAuthorityMutationLocked(s, authorityMutation)
			s.advanceCommittedVersionLocked(nextVersion, &before)
			return nil
		}
		return s.commitMutationLocked(before)
	})
}

// mutateAndSaveRuntimeLocked applies the same transaction semantics to
// high-frequency runtime updates. Deferred updates share the baseline captured
// before the first update in the batch, so an asynchronous commit failure can
// restore memory to the last state accepted by the persistence backend.
func (s *stateStore) mutateAndSaveRuntimeLocked(mutate func()) error {
	defer publishRuntimeEnhancementAuthorityLocked(s)
	evidenceMutation := beginRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(s)
	defer endRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(s, evidenceMutation)
	if err := s.ensureWritableLocked(); err != nil {
		return err
	}
	if s.backend == nil {
		nextVersion, err := s.nextVersionLocked()
		if err != nil {
			return err
		}
		mutate()
		invalidateRuntimeTargetConfiguration(&s.state, s.version.Lineage)
		invalidateRuntimeDNSDeletedProfiles(&s.state)
		invalidateRuntimeEnhancementTargetDeletedProfiles(&s.state)
		authorityMutation := beginRuntimeEnhancementAuthorityCandidateMutationLocked(s)
		defer endRuntimeEnhancementAuthorityMutationLocked(s, authorityMutation)
		s.setVersionLocked(nextVersion)
		publishRuntimeEnhancementAuthorityLocked(s)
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
		before = cloneStateFileForRuntimeMutation(s.state)
	}
	mutate()
	invalidateRuntimeTargetConfiguration(&s.state, s.version.Lineage)
	invalidateRuntimeDNSDeletedProfiles(&s.state)
	invalidateRuntimeEnhancementTargetDeletedProfiles(&s.state)
	if immediate {
		return s.commitMutationLocked(before)
	}
	if !s.runtimeSavePending {
		s.runtimeSaveBaseline = &before
		s.runtimeSaveBaselineSharedBusiness = true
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

// commitRuntimeEvidenceLocked publishes a detached observation partition.
// Callers hold the state writer and the runtime-evidence guard. No profile,
// authorization, policy or membership can change in this transaction.
// The detached candidate shares all unchanged fields with the predecessor.
// Unlike periodic telemetry, a native receipt always waits for this commit.
func (s *stateStore) commitRuntimeEvidenceLocked(before stateFile, updates ...interactionRow) error {
	if s.backend != nil {
		if err := s.takeRuntimeSaveErrorLocked(); err != nil {
			s.state = before
			return err
		}
		// Only the outer evidence guard can own publication. Keep the actual
		// authority comparison before I/O even for these typed writers: a
		// pending telemetry delta or clock change can invalidate an old head.
		if a := s.runtimeAuthority; s.coreState != nil && a != nil && a.runtimeEvidenceDepth == 1 &&
			a.depth == 0 && !s.durabilityUncertain && !a.exhausted.Load() &&
			runtimeEnhancementAuthorityFactsEqual(a.head.Load(), buildRuntimeEnhancementAuthorityHeadForStateLocked(s, s.state)) {
			err := s.installFromLocked(&before, s.writeCoreStateLockedFrom, updates)
			if err != nil {
				if persistenceWasInstalled(err) {
					// Close admission immediately, before the caller rebuilds its
					// inert view. The final guard still publishes the settled state.
					publishRuntimeEnhancementAuthorityLocked(s)
				} else {
					s.state = before
				}
			}
			return err
		}
		return s.commitMutationLocked(before, updates...)
	}
	version, err := s.nextVersionLocked()
	if err != nil {
		s.state = before
		return err
	}
	s.setVersionLocked(version)
	return nil
}

func (s *stateStore) commitMutationLocked(before stateFile, updates ...interactionRow) error {
	// Candidate construction/validation is not publication. Close an old
	// allocating head only for an actual compact authority delta before I/O;
	// telemetry/cache-only writes leave the committed permission head usable.
	authorityMutation := beginRuntimeEnhancementAuthorityCandidateMutationLocked(s)
	defer endRuntimeEnhancementAuthorityMutationLocked(s, authorityMutation)
	err := s.saveLockedFrom(&before, updates...)
	if err != nil && !persistenceWasInstalled(err) {
		s.state = before
	}
	publishRuntimeEnhancementAuthorityLocked(s)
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
	clone := cloneStateFileForRuntimeMutation(state)
	clone.RuntimeScopedTargetCache = cloneRuntimeEnhancementTargetCacheState(state.RuntimeScopedTargetCache)
	for id, rows := range clone.Observations {
		clone.Observations[id] = cloneRuntimeObservations(rows)
	}
	clone.EnhancementGrants = cloneEnhancementGrants(state.EnhancementGrants)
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
	if state.AppVpnScopes != nil {
		clone.AppVpnScopes = make(map[string]model.AppVpnScope, len(state.AppVpnScopes))
		for id, scope := range state.AppVpnScopes {
			clone.AppVpnScopes[id] = scope.Clone()
		}
	}
	if state.MutationJournal != nil {
		clone.MutationJournal = make(map[string]storedMutationRecord, len(state.MutationJournal))
		for id, record := range state.MutationJournal {
			clone.MutationJournal[id] = cloneStoredMutationRecord(record)
		}
	}
	return clone
}

// Runtime reporters replace whole observation slices and only read business
// and journal state. Scoped evidence is replaced as a complete immutable
// container, including on profile removal. Preserve its exact pointer so a
// telemetry batch neither clones nor compares all targets on every report.
func cloneStateFileForRuntimeMutation(state stateFile) stateFile {
	clone := state
	clone.Observations = cloneStateMap(state.Observations)
	clone.RuntimePersistentRepairs = cloneRuntimePersistentRepairs(state.RuntimePersistentRepairs)
	clone.RuntimeTemporaryTargetRoutes = cloneRuntimeTemporaryTargetRoutes(state.RuntimeTemporaryTargetRoutes)
	clone.RuntimeTargetLearning = cloneRuntimeTargetLearning(state.RuntimeTargetLearning)
	clone.RuntimeDNSEvidence = cloneRuntimeDNSEvidence(state.RuntimeDNSEvidence)
	if state.DecisionCache != nil {
		clone.DecisionCache = make(map[string][]model.DecisionCache, len(state.DecisionCache))
		for id, caches := range state.DecisionCache {
			clone.DecisionCache[id] = cloneStateSlice(caches)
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
	return clone
}

func cloneStoredProfile(stored storedProfile) storedProfile {
	clone := stored
	clone.TransferControls = cloneTargetTransferControls(stored.TransferControls)
	clone.SelectorOverrides = cloneSelectorOverrides(stored.SelectorOverrides)
	clone.RepairInputs = cloneProfileRepairInputs(stored.RepairInputs)
	clone.Profile = cloneProfile(stored.Profile)
	clone.History = append([]storedProfileRevision(nil), stored.History...)
	if stored.Subscription != nil {
		value := *stored.Subscription
		clone.Subscription = &value
	}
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
	detachRuntimeObservationFields(clone)
	return clone
}

// The caller owns the outer slice, but its nested fields may still belong
// to the committed history or to the live table.
func detachRuntimeObservationFields(observations []model.RuntimeObservation) {
	for i := range observations {
		o := &observations[i]
		o.Chain = cloneStateSlice(o.Chain)
		o.Provenance = cloneRuntimeEvidenceProvenance(o.Provenance)
		o.Transfer = model.CloneRuntimeTransferObservation(o.Transfer)
	}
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
