package appservice

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

var ErrProfileNotFound = errors.New("profile not found")

type runtimeConfigSnapshot struct {
	profileID string
	state     stateFile
	// liveObservations is telemetry captured at query linearization. The
	// StateVersion below names durable Core configuration/evidence only; it does
	// not claim content-addressed identity for this process-local realtime view.
	liveObservations      []model.RuntimeObservation
	stateVersion          model.StateVersion
	configurationRevision string
	// The snapshot still freezes all currently retained records when saturated;
	// this flag prevents callers from mislabeling that window as full history.
	observationRetentionSaturated bool
}

func (s *Service) RuntimeConfig(ctx context.Context, req model.ListRuntimeConfigRequest) (*model.RuntimeConfig, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store := s.stateStore()
	store.mu.Lock()
	snapshot, err := captureRuntimeConfigSnapshotLocked(store, req)
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	config := projectRuntimeConfigSnapshot(snapshot, req)
	if err := populateAdaptiveRoutingPresentation(config); err != nil {
		return nil, err
	}
	return config, nil
}

// captureRuntimeConfigSnapshotLocked linearizes a RuntimeConfig read at the
// caller's already-held store lock. A pending runtime batch is deliberately
// represented by its committed baseline and the version that names it.
func captureRuntimeConfigSnapshotLocked(
	store *stateStore,
	req model.ListRuntimeConfigRequest,
) (runtimeConfigSnapshot, error) {
	return captureRuntimeConfigSnapshotAtLocked(store, req, time.Now())
}

func captureRuntimeConfigSnapshotAtLocked(
	store *stateStore,
	req model.ListRuntimeConfigRequest,
	now time.Time,
) (runtimeConfigSnapshot, error) {
	if now.IsZero() {
		now = time.Now()
	}
	sourceState := store.state
	if store.runtimeSavePending {
		if store.runtimeSaveBaseline == nil {
			return runtimeConfigSnapshot{}, errors.New("runtime config: pending runtime baseline is missing")
		}
		sourceState = *store.runtimeSaveBaseline
	}
	profileID := strings.TrimSpace(req.ProfileID)
	if profileID == "" {
		profileID = strings.TrimSpace(sourceState.LastProfileID)
	}
	stored, ok := sourceState.Profiles[profileID]
	if !ok {
		return runtimeConfigSnapshot{}, fmt.Errorf("%w: profile %q", ErrProfileNotFound, profileID)
	}
	configurationRevision, err := profileConfigurationRevision(sourceState, profileID, store.version.Lineage)
	if err != nil {
		return runtimeConfigSnapshot{}, err
	}
	return runtimeConfigSnapshot{
		profileID: profileID,
		state:     runtimeConfigStateSnapshotLocked(sourceState, profileID, stored),
		liveObservations: cloneLiveRuntimeObservations(
			store.liveObservations[profileID],
			now.Unix(),
		),
		stateVersion:          store.versionLocked(),
		configurationRevision: configurationRevision,
		observationRetentionSaturated: len(sourceState.Observations[profileID]) >= maxObservations ||
			len(store.liveObservations[profileID]) >= maxLiveRuntimeObservations,
	}, nil
}

func projectRuntimeConfigSnapshot(
	snapshot runtimeConfigSnapshot,
	req model.ListRuntimeConfigRequest,
) *model.RuntimeConfig {
	// RuntimeConfig is a query. Normalize legacy or malformed values only in a
	// detached snapshot so a read cannot advance the generation, write a file,
	// or expose mutable aliases into the live state.
	profileID := snapshot.profileID
	stateVersion := snapshot.stateVersion
	snapshotStore := &stateStore{state: snapshot.state, version: stateVersion}
	stored := snapshotStore.state.Profiles[profileID]
	stored.Profile = projectProfileReadModel(stored.Profile, stored.Content)
	snapshotStore.state.Profiles[profileID] = stored
	paths := availablePaths(stored.Profile)
	policy := runtimePolicyForProfile(snapshotStore, profileID, paths)
	routingPolicy := routingPolicyForProfile(snapshotStore, profileID, stored.Profile, policy)
	snapshotStore.state.MetricSamples[profileID] = compactMetricSamples(
		snapshotStore.state.MetricSamples[profileID],
		profileID,
		knownPathMap(paths),
	)
	overlays := ruleOverlaysForProfileAt(snapshotStore, profileID, paths, 0)
	caches := normalizeRequestDecisionCaches(
		profileID,
		paths,
		cloneDecisionCaches(snapshotStore.state.DecisionCache[profileID]),
	)
	sortCaches(caches)
	filteredObservations := filterRuntimeObservationsForLogLevel(snapshotStore.state.Observations[profileID], policy.LogLevel)
	filteredObservations = mergeLiveRuntimeObservations(filteredObservations, snapshot.liveObservations)
	filteredSamples := filterMetricSamplesForLogLevel(snapshotStore.state.MetricSamples[profileID], policy.LogLevel)
	if req.IncludeHealthEvidence {
		filteredSamples = append([]model.MetricSample{}, snapshotStore.state.MetricSamples[profileID]...)
	}
	observations := limitRuntimeObservations(filteredObservations, req.MaxObservations)
	samples := limitMetricSamples(filteredSamples, req.MaxMetricSamples)
	return &model.RuntimeConfig{
		ProfileID:             profileID,
		StateVersion:          stateVersion,
		ConfigurationRevision: snapshot.configurationRevision,
		Profile:               stored.Profile,
		RuntimePolicy:         cloneRuntimePolicy(policy),
		RoutingPolicy:         routingPolicy,
		RuleOverlays:          overlays,
		DecisionCache:         caches,
		Observations:          observations,
		ObservationTotal:      len(filteredObservations),
		MetricSamples:         samples,
		MetricSampleTotal:     len(filteredSamples),
		ChangeHistory:         runtimeChangesForProfile(snapshotStore, profileID, req.MaxChangeHistory),
		ChangeHistoryTotal:    len(snapshotStore.state.RuntimeChanges[profileID]),
		AvailablePaths:        append([]model.PathRef(nil), paths...),
	}
}

func cloneLiveRuntimeObservations(
	live map[string]processRuntimeObservation,
	nowUnixSeconds int64,
) []model.RuntimeObservation {
	if len(live) == 0 {
		return nil
	}
	cloned := make([]model.RuntimeObservation, 0, len(live))
	for _, entry := range live {
		if runtimeObservationIsExpired(entry, nowUnixSeconds) {
			continue
		}
		observation := entry.observation
		observation.Chain = append([]string(nil), observation.Chain...)
		observation.Provenance = cloneRuntimeEvidenceProvenance(observation.Provenance)
		observation.Transfer = model.CloneRuntimeTransferObservation(observation.Transfer)
		cloned = append(cloned, observation)
	}
	sortRuntimeObservations(cloned)
	return cloned
}

func runtimeObservationIsExpired(observation processRuntimeObservation, nowUnixSeconds int64) bool {
	return observation.seenAt > 0 &&
		nowUnixSeconds-observation.seenAt > liveRuntimeObservationTTLSeconds
}

func mergeLiveRuntimeObservations(
	history []model.RuntimeObservation,
	live []model.RuntimeObservation,
) []model.RuntimeObservation {
	merged := cloneRuntimeObservations(history)
	for _, observation := range live {
		merged = upsertRuntimeObservation(merged, observation)
	}
	return merged
}

func sortRuntimeObservations(observations []model.RuntimeObservation) {
	sort.SliceStable(observations, func(left, right int) bool {
		if observations[left].ObservedAt != observations[right].ObservedAt {
			return observations[left].ObservedAt < observations[right].ObservedAt
		}
		if observations[left].CreatedAt != observations[right].CreatedAt {
			return observations[left].CreatedAt < observations[right].CreatedAt
		}
		return observations[left].ID < observations[right].ID
	})
}

func runtimeConfigStateSnapshotLocked(state stateFile, profileID string, stored storedProfile) stateFile {
	snapshot := emptyState()
	snapshot.LastProfileID = profileID
	snapshot.Profiles[profileID] = cloneStoredProfile(stored)
	if policy, ok := state.RuntimePolicy[profileID]; ok {
		snapshot.RuntimePolicy[profileID] = cloneRuntimePolicy(policy)
	}
	if bundle, ok := state.RoutingPolicy[profileID]; ok {
		snapshot.RoutingPolicy[profileID] = model.CloneRoutingPolicyBundle(bundle)
	}
	snapshot.RoutingPolicyAuthority = state.RoutingPolicyAuthority
	snapshot.RuleOverlays[profileID] = cloneStateRuleOverlays(state.RuleOverlays[profileID])
	if scope, exists := state.AppVpnScopes[profileID]; exists {
		snapshot.AppVpnScopes[profileID] = scope.Clone()
	}
	snapshot.DecisionCache[profileID] = cloneStateSlice(state.DecisionCache[profileID])
	snapshot.Observations[profileID] = cloneRuntimeObservations(state.Observations[profileID])
	snapshot.MetricSamples[profileID] = cloneMetricSamples(state.MetricSamples[profileID])
	snapshot.RuntimeChanges[profileID] = cloneRuntimeChanges(state.RuntimeChanges[profileID])
	return snapshot
}

func limitRuntimeObservations(observations []model.RuntimeObservation, limit int) []model.RuntimeObservation {
	if limit > 0 && len(observations) > limit {
		observations = observations[len(observations)-limit:]
	}
	return append([]model.RuntimeObservation{}, observations...)
}

func filterRuntimeObservationsForLogLevel(observations []model.RuntimeObservation, level string) []model.RuntimeObservation {
	switch normalizeRuntimeLogLevel(level) {
	case "debug":
		return append([]model.RuntimeObservation{}, observations...)
	case "info":
		filtered := make([]model.RuntimeObservation, 0, len(observations))
		for _, observation := range observations {
			if observation.Suspect ||
				strings.TrimSpace(observation.Reason) != "" ||
				strings.EqualFold(strings.TrimSpace(observation.State), "closed") {
				filtered = append(filtered, observation)
			}
		}
		return filtered
	default:
		filtered := make([]model.RuntimeObservation, 0, len(observations))
		for _, observation := range observations {
			if observation.Suspect || strings.TrimSpace(observation.Reason) != "" {
				filtered = append(filtered, observation)
			}
		}
		return filtered
	}
}

func limitMetricSamples(samples []model.MetricSample, limit int) []model.MetricSample {
	if limit > 0 && len(samples) > limit {
		samples = samples[len(samples)-limit:]
	}
	return append([]model.MetricSample{}, samples...)
}

func filterMetricSamplesForLogLevel(samples []model.MetricSample, level string) []model.MetricSample {
	switch normalizeRuntimeLogLevel(level) {
	case "debug", "info":
		return append([]model.MetricSample{}, samples...)
	default:
		filtered := make([]model.MetricSample, 0, len(samples))
		for _, sample := range samples {
			if !sample.Success || strings.TrimSpace(sample.FailureReason) != "" {
				filtered = append(filtered, sample)
			}
		}
		return filtered
	}
}

func runtimeChangesForProfile(store *stateStore, profileID string, limit int) []model.RuntimeChange {
	changes := store.state.RuntimeChanges[profileID]
	if len(changes) == 0 {
		return nil
	}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	start := len(changes) - limit
	if start < 0 {
		start = 0
	}
	result := make([]model.RuntimeChange, 0, len(changes)-start)
	for index := len(changes) - 1; index >= start; index-- {
		result = append(result, changes[index])
	}
	return result
}

func activeCachesAt(caches []model.DecisionCache, nowUnixSeconds int64) []model.DecisionCache {
	active := make([]model.DecisionCache, 0, len(caches))
	for _, cache := range caches {
		if cache.ExpiresAt > 0 && cache.ExpiresAt <= nowUnixSeconds {
			continue
		}
		active = append(active, cache)
	}
	return active
}

func nextDecisionExpiryAt(caches []model.DecisionCache, nowUnixSeconds int64) int64 {
	var next int64
	for _, cache := range caches {
		if cache.ExpiresAt <= nowUnixSeconds {
			continue
		}
		if next == 0 || cache.ExpiresAt < next {
			next = cache.ExpiresAt
		}
	}
	return next
}

func cloneRuleOverlays(overlays []model.RuleOverlay) []model.RuleOverlay {
	if len(overlays) == 0 {
		return nil
	}
	return append([]model.RuleOverlay(nil), overlays...)
}

func cloneMetricSamples(samples []model.MetricSample) []model.MetricSample {
	if len(samples) == 0 {
		return nil
	}
	cloned := append([]model.MetricSample(nil), samples...)
	for index := range cloned {
		cloned[index].Provenance = cloneRuntimeEvidenceProvenance(cloned[index].Provenance)
	}
	return cloned
}

func cloneDecisionCaches(caches []model.DecisionCache) []model.DecisionCache {
	if len(caches) == 0 {
		return nil
	}
	return append([]model.DecisionCache(nil), caches...)
}
