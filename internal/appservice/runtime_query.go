package appservice

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

var ErrProfileNotFound = errors.New("profile not found")

type runtimeConfigSnapshot struct {
	static              *runtimeConfigStaticProjection
	profileIdentityOnly bool
	stateVersion        model.StateVersion
	selectorOverrides   *model.SelectorGroupOverridesSnapshot
	// Evidence is captured at query linearization. StateVersion covers the
	// durable state; live observations may advance at that same version.
	observations      []model.RuntimeObservation
	observationTotal  int
	metricSamples     []model.MetricSample
	metricSampleTotal int
	changes           []model.RuntimeChange
	changeTotal       int
	decisionCache     []model.DecisionCache
	// A complete retained window can still represent truncated history.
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
	presentation, err := snapshot.static.adaptiveRouting()
	if err != nil {
		return nil, err
	}
	config := projectRuntimeConfigSnapshot(snapshot)
	config.AdaptiveRoutingPolicy = &presentation.policy
	config.AdaptiveRoutingMigration = model.CloneAdaptiveRoutingMigrationPreview(presentation.migration)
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

// All projections, including internal authority checks, use the same committed
// baseline. Pending telemetry never becomes part of a configuration proof.
func committedConfigBaseLocked(store *stateStore, requested string) (stateFile, *runtimeConfigStaticProjection, error) {
	sourceState := store.state
	if store.runtimeSavePending {
		if store.runtimeSaveBaseline == nil {
			return stateFile{}, nil, errors.New("runtime config: pending runtime baseline is missing")
		}
		sourceState = *store.runtimeSaveBaseline
	}
	profileID := strings.TrimSpace(requested)
	if profileID == "" {
		profileID = strings.TrimSpace(sourceState.LastProfileID)
	}
	stored, ok := sourceState.Profiles[profileID]
	if !ok {
		return stateFile{}, nil, fmt.Errorf("%w: profile %q", ErrProfileNotFound, profileID)
	}
	static, err := store.runtimeConfigProjectionLocked(sourceState, profileID, stored)
	if err != nil {
		return stateFile{}, nil, err
	}
	return sourceState, static, nil
}

func captureRuntimeConfigSnapshotAtLocked(
	store *stateStore,
	req model.ListRuntimeConfigRequest,
	now time.Time,
) (runtimeConfigSnapshot, error) {
	if now.IsZero() {
		now = time.Now()
	}
	sourceState, static, err := committedConfigBaseLocked(store, req.ProfileID)
	if err != nil {
		return runtimeConfigSnapshot{}, err
	}
	profileID := static.key.profileID
	stored := sourceState.Profiles[profileID]
	history := sourceState.Observations[profileID]
	live := store.liveObservations[profileID]
	observations, observationTotal := captureRuntimeObservationWindow(
		history, live, static.policy.LogLevel, req.MaxObservations, now.Unix(),
	)
	samples, sampleTotal := captureRuntimeMetricWindow(sourceState.MetricSamples[profileID], static, req)
	changes := sourceState.RuntimeChanges[profileID]
	return runtimeConfigSnapshot{
		static:                        static,
		profileIdentityOnly:           req.ProfileIdentityOnly,
		stateVersion:                  store.versionLocked(),
		selectorOverrides:             stored.SelectorOverrides.snapshot(),
		observations:                  observations,
		observationTotal:              observationTotal,
		metricSamples:                 samples,
		metricSampleTotal:             sampleTotal,
		changes:                       captureRuntimeChangeWindow(changes, req.MaxChangeHistory),
		changeTotal:                   len(changes),
		decisionCache:                 cloneDecisionCaches(sourceState.DecisionCache[profileID]),
		observationRetentionSaturated: len(history) >= maxObservations || len(live) >= maxLiveRuntimeObservations,
	}, nil
}

func projectRuntimeConfigSnapshot(snapshot runtimeConfigSnapshot) *model.RuntimeConfig {
	static := snapshot.static
	profileID := static.key.profileID
	caches := normalizeRequestDecisionCaches(profileID, static.paths, snapshot.decisionCache)
	sortCaches(caches)
	bundle := model.CloneRoutingPolicyBundle(*static.routingPolicy)
	var profile *model.Profile
	if snapshot.profileIdentityOnly && static.profile != nil {
		profile = &model.Profile{ID: static.profile.ID, ContentSHA256: static.profile.ContentSHA256}
	} else {
		profile = cloneProfile(static.profile)
	}
	return &model.RuntimeConfig{
		ProfileID:             profileID,
		StateVersion:          snapshot.stateVersion,
		ConfigurationRevision: static.configurationRevision,
		SelectorOverrides:     snapshot.selectorOverrides,
		Profile:               profile,
		RuntimePolicy:         cloneRuntimePolicy(static.policy),
		RoutingPolicy:         &bundle,
		RuleOverlays:          cloneStateRuleOverlays(static.overlays),
		DecisionCache:         caches,
		Observations:          snapshot.observations,
		ObservationTotal:      snapshot.observationTotal,
		MetricSamples:         snapshot.metricSamples,
		MetricSampleTotal:     snapshot.metricSampleTotal,
		ChangeHistory:         snapshot.changes,
		ChangeHistoryTotal:    snapshot.changeTotal,
		AvailablePaths:        append([]model.PathRef(nil), static.paths...),
	}
}

// captureRuntimeObservationWindow keeps the committed order with live updates
// at the tail. A live update supersedes the last matching visible history row
// and inherits fields from it. Only rows in the returned window are detached.
func captureRuntimeObservationWindow(
	history []model.RuntimeObservation,
	live map[string]processRuntimeObservation,
	logLevel string,
	limit int,
	nowUnixSeconds int64,
) ([]model.RuntimeObservation, int) {
	// Sort just the live index. Full observations, transfer windows and
	// provenance are copied only for the rows that survive the page limit.
	type liveRef struct {
		key, id                           string
		observed, created, sessionUpdated int64
		predecessor                       *model.RuntimeObservation
	}
	active := make([]liveRef, 0, len(live))
	var identities observationIdentities
	var matches map[observationKey]int
	if len(history) > 0 && len(live) > 0 {
		matches = make(map[observationKey]int, len(live))
	}
	for key, entry := range live {
		if runtimeObservationIsExpired(entry, nowUnixSeconds) {
			continue
		}
		o := &entry.observation
		ref := liveRef{key: key, id: o.ID, observed: o.ObservedAt, created: o.CreatedAt}
		if o.Provenance != nil {
			ref.sessionUpdated = o.Provenance.TunnelSession.UpdatedUnixMS
		}
		if matches != nil && o.ID != "" {
			matches[identities.key(o)] = len(active)
		}
		active = append(active, ref)
	}
	size := len(history) + len(active)
	if limit <= 0 || limit > size {
		limit = size
	}
	if len(active) == 0 && logLevel == "debug" && limit != 0 {
		return cloneRuntimeObservations(history[len(history)-limit:]), len(history)
	}
	keep := max(0, limit-len(active))
	indices := make([]int, 0, keep)
	total := len(active)
	for i := len(history) - 1; i >= 0; i-- {
		row := &history[i]
		if !runtimeObservationVisibleAtLogLevel(*row, logLevel) {
			continue
		}
		if len(matches) > 0 {
			key := identities.key(row)
			if index, ok := matches[key]; ok {
				active[index].predecessor = row
				delete(matches, key)
				continue
			}
		}
		total++
		if len(indices) < keep {
			indices = append(indices, i)
		}
	}
	// Equal second-resolution clocks and connection IDs are possible
	// across sessions. Use the session update time, then the complete
	// existing owner key so repeated reads cannot shuffle the boundary.
	slices.SortFunc(active, func(a, b liveRef) int {
		if a.observed != b.observed {
			return cmp.Compare(a.observed, b.observed)
		}
		if a.created != b.created {
			return cmp.Compare(a.created, b.created)
		}
		if a.id != b.id {
			return cmp.Compare(a.id, b.id)
		}
		if a.sessionUpdated != b.sessionUpdated {
			return cmp.Compare(a.sessionUpdated, b.sessionUpdated)
		}
		return cmp.Compare(a.key, b.key)
	})
	window := make([]model.RuntimeObservation, 0, min(limit, total))
	for i := len(indices) - 1; i >= 0; i-- {
		window = append(window, history[indices[i]])
	}
	for _, ref := range active[max(0, len(active)-limit):] {
		row := live[ref.key].observation
		if len(row.Chain) == 0 {
			row.Chain = nil
		}
		if ref.predecessor != nil {
			row = mergeRuntimeObservation(*ref.predecessor, row)
		}
		window = append(window, row)
	}
	detachRuntimeObservationFields(window)
	return window, total
}

func runtimeObservationIsExpired(observation processRuntimeObservation, nowUnixSeconds int64) bool {
	return observation.seenAt > 0 &&
		nowUnixSeconds-observation.seenAt > liveRuntimeObservationTTLSeconds
}

func runtimeObservationVisibleAtLogLevel(observation model.RuntimeObservation, level string) bool {
	return level == "debug" || observation.Suspect || strings.TrimSpace(observation.Reason) != "" ||
		level == "info" && strings.EqualFold(strings.TrimSpace(observation.State), "closed")
}

func captureRuntimeMetricWindow(
	samples []model.MetricSample,
	static *runtimeConfigStaticProjection,
	req model.ListRuntimeConfigRequest,
) ([]model.MetricSample, int) {
	limit := req.MaxMetricSamples
	if limit <= 0 || limit > len(samples) {
		limit = len(samples)
	}
	logLevel := static.policy.LogLevel
	includeSuccessful := req.IncludeHealthEvidence || logLevel == "debug" || logLevel == "info"
	window := make([]model.MetricSample, 0, limit)
	total := 0
	for i := len(samples) - 1; i >= 0; i-- {
		sample := samples[i]
		normalized, ok := normalizeMetricSampleFields(sample, static.key.profileID, static.knownPaths, sample.RecordedAt)
		if !ok || !includeSuccessful && normalized.Success && strings.TrimSpace(normalized.FailureReason) == "" {
			continue
		}
		total++
		if len(window) < limit {
			normalized.Provenance = cloneRuntimeEvidenceProvenance(normalized.Provenance)
			window = append(window, normalized)
		}
	}
	slices.Reverse(window)
	return window, total
}

func captureRuntimeChangeWindow(changes []model.RuntimeChange, limit int) []model.RuntimeChange {
	if len(changes) == 0 {
		return nil
	}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	result := cloneRuntimeChanges(changes[max(0, len(changes)-limit):])
	slices.Reverse(result)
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
