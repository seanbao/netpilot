package appservice

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func learningEntryOverlapsOverlay(overlay model.RuleOverlay, kind string, value string) bool {
	if overlayMatchesSample(overlay, kind, value) {
		return true
	}
	entryRule := model.RuleOverlay{
		Enabled: true,
		Kind:    kind,
		Value:   value,
	}
	return overlayMatchesSample(entryRule, overlay.Kind, overlay.Value)
}

func compactMetricSamples(samples []model.MetricSample, profileID string, knownPaths map[string]model.PathRef) []model.MetricSample {
	if len(samples) == 0 {
		return nil
	}
	compacted := samples[:0]
	for _, sample := range samples {
		normalized, ok := normalizeMetricSample(sample, profileID, knownPaths, sample.RecordedAt)
		if ok {
			compacted = append(compacted, normalized)
		}
	}
	if len(compacted) == 0 {
		return nil
	}
	return compacted
}

func normalizeMetricSample(sample model.MetricSample, profileID string, knownPaths map[string]model.PathRef, now int64) (model.MetricSample, bool) {
	normalized, ok := normalizeMetricSampleFields(sample, profileID, knownPaths, now)
	normalized.Provenance = cloneRuntimeEvidenceProvenance(normalized.Provenance)
	return normalized, ok
}

// normalizeMetricSampleFields leaves the provenance attached to the source so
// bounded queries can detach only the normalized rows that they return.
func normalizeMetricSampleFields(sample model.MetricSample, profileID string, knownPaths map[string]model.PathRef, now int64) (model.MetricSample, bool) {
	if sample.ProfileID != "" && sample.ProfileID != profileID {
		return model.MetricSample{}, false
	}
	if sample.LatencyMS < 0 || sample.ThroughputBPS < 0 || sample.TransferBytes < 0 || sample.RecordedAt < 0 ||
		strings.TrimSpace(sample.FailureReason) != sample.FailureReason || len(sample.FailureReason) > 2048 ||
		strings.TrimSpace(sample.NetworkContextID) != sample.NetworkContextID || len(sample.NetworkContextID) > 256 ||
		(sample.NetworkContextID == "") != (sample.RoutePlanGeneration == 0) {
		return model.MetricSample{}, false
	}
	sample.AttemptSource = strings.ToLower(strings.TrimSpace(sample.AttemptSource))
	switch sample.AttemptSource {
	case "", "passive", "warm_probe", "reactive_probe", "half_open":
	default:
		return model.MetricSample{}, false
	}
	if sample.RecordedAt == 0 && now > 0 {
		sample.RecordedAt = now
	}
	if sample.ProfileID == "" {
		sample.ProfileID = profileID
	}
	sample.MatchKind = strings.ToUpper(strings.TrimSpace(sample.MatchKind))
	sample.MatchValue = strings.TrimSpace(sample.MatchValue)
	if sample.MatchKind == "" {
		sample.MatchKind = "DOMAIN"
	}
	switch sample.MatchKind {
	case "MATCH", "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR", "IP-CIDR6":
	default:
		return model.MetricSample{}, false
	}
	if len(sample.MatchValue) > 2048 {
		return model.MetricSample{}, false
	}
	if sample.MatchKind != "MATCH" && sample.MatchValue == "" {
		return model.MetricSample{}, false
	}
	path, ok := normalizeKnownPath(sample.Path, knownPaths)
	if !ok {
		return model.MetricSample{}, false
	}
	sample.Path = path
	if !shouldKeepMetricSample(sample) {
		return model.MetricSample{}, false
	}
	return sample, true
}

func knownPathMap(paths []model.PathRef) map[string]model.PathRef {
	known := make(map[string]model.PathRef, len(paths))
	for _, path := range paths {
		normalized, ok := normalizePathRef(path)
		if ok {
			known[pathKey(normalized)] = normalized
		}
	}
	return known
}

func normalizedAvailablePaths(paths []model.PathRef) []model.PathRef {
	normalized := normalizePathRefs(paths, nil)
	if len(normalized) == 0 {
		return []model.PathRef{{Type: "direct"}}
	}
	return normalized
}

func normalizePathRefs(paths []model.PathRef, knownPaths map[string]model.PathRef) []model.PathRef {
	if len(paths) == 0 {
		return nil
	}
	normalized := make([]model.PathRef, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, path := range paths {
		next, ok := normalizeKnownPath(path, knownPaths)
		if !ok {
			continue
		}
		key := pathKey(next)
		if seen[key] {
			continue
		}
		normalized = append(normalized, next)
		seen[key] = true
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func normalizeKnownPath(path model.PathRef, knownPaths map[string]model.PathRef) (model.PathRef, bool) {
	normalized, ok := normalizePathRef(path)
	if !ok {
		return model.PathRef{}, false
	}
	if len(knownPaths) == 0 {
		return normalized, true
	}
	known, ok := knownPaths[pathKey(normalized)]
	if !ok {
		return model.PathRef{}, false
	}
	return known, true
}

func normalizePathRef(path model.PathRef) (model.PathRef, bool) {
	pathType := strings.ToLower(strings.TrimSpace(path.Type))
	name := strings.TrimSpace(path.Name)
	switch pathType {
	case "direct":
		return model.PathRef{Type: "direct"}, true
	case "proxy_group", "group":
		if name == "" {
			return model.PathRef{}, false
		}
		return model.PathRef{Type: "proxy_group", Name: name}, true
	case "node", "proxy":
		if name == "" {
			return model.PathRef{}, false
		}
		return model.PathRef{Type: "node", Name: name}, true
	default:
		return model.PathRef{}, false
	}
}

func shouldKeepMetricSample(sample model.MetricSample) bool {
	if sample.Success {
		return true
	}
	if sample.LatencyMS > 0 || sample.ThroughputBPS > 0 || sample.TransferBytes > 0 {
		return true
	}
	reason := strings.TrimSpace(strings.ToLower(sample.FailureReason))
	return reason != "closed without downstream traffic"
}

func (s *Service) rebuildDecisionCachesLockedAt(store *stateStore, profileID string, nowUnixSeconds int64) {
	paths := pathsForStoredProfile(store, profileID)
	knownPaths := knownPathMap(paths)
	policy := runtimePolicyForProfile(store, profileID, paths)
	if !policy.Enabled {
		store.state.DecisionCache[profileID] = nil
		return
	}
	if policy.Strategy == "" {
		policy.Strategy = defaultStrategy
	}
	if policy.CacheTTLSeconds <= 0 {
		policy.CacheTTLSeconds = defaultCacheTTLSeconds
	}
	grouped := make(map[string][]model.MetricSample)
	for _, sample := range store.state.MetricSamples[profileID] {
		normalized, ok := normalizeMetricSample(sample, profileID, knownPaths, sample.RecordedAt)
		if !ok || !runtimeMetricSampleEligibleForPathLearning(normalized) {
			continue
		}
		key := strings.ToUpper(normalized.MatchKind) + "\x00" + normalized.MatchValue
		grouped[key] = append(grouped[key], normalized)
	}
	overlays := ruleOverlaysForProfileAt(store, profileID, paths, nowUnixSeconds)
	existingCaches := activeCachesAt(store.state.DecisionCache[profileID], nowUnixSeconds)
	existingByID := make(map[string]model.DecisionCache, len(existingCaches))
	for _, cache := range existingCaches {
		existingByID[cache.ID] = cache
	}
	nextByID := make(map[string]model.DecisionCache, len(grouped))
	for _, cache := range existingCaches {
		if cache.Source == "restored" {
			nextByID[cache.ID] = cache
		}
	}
	for _, samples := range grouped {
		samplePolicy := policyForSamples(policy, overlays, samples[0].MatchKind, samples[0].MatchValue)
		stored := store.state.Profiles[profileID]
		cache, ok := chooseCacheFromSamplesAt(
			stored.Profile,
			profileID,
			samplePolicy,
			samples,
			existingByID,
			nowUnixSeconds,
		)
		if ok {
			nextByID[cache.ID] = cache
		}
	}
	if len(nextByID) == 0 {
		store.state.DecisionCache[profileID] = nil
		return
	}
	next := make([]model.DecisionCache, 0, len(nextByID))
	for _, cache := range nextByID {
		next = append(next, cache)
	}
	sortCaches(next)
	store.state.DecisionCache[profileID] = next
}

func decisionCacheRuntimeChanges(previous []model.DecisionCache, next []model.DecisionCache) []model.RuntimeChange {
	previousByID := make(map[string]model.DecisionCache, len(previous))
	for _, cache := range previous {
		previousByID[cache.ID] = cache
	}
	nextByID := make(map[string]model.DecisionCache, len(next))
	for _, cache := range next {
		nextByID[cache.ID] = cache
	}
	changes := make([]model.RuntimeChange, 0)
	for _, cache := range next {
		previousCache, existed := previousByID[cache.ID]
		if existed && sameCacheRoute(previousCache, cache) {
			continue
		}
		action := "learn"
		if existed {
			action = "update"
		}
		selectedPath := runtimeChangePathLabel(cache.SelectedPath)
		changes = append(changes, model.RuntimeChange{
			Kind:           "decision_cache",
			Action:         action,
			TargetID:       cache.ID,
			MatchKind:      cache.MatchKind,
			MatchValue:     cache.MatchValue,
			SelectedPath:   selectedPath,
			Summary:        fmt.Sprintf("selected_path=%s strategy=%s samples=%d", selectedPath, cache.Strategy, cache.SampleCount),
			RollbackAction: "clear_cache",
		})
	}
	for _, cache := range previous {
		if _, exists := nextByID[cache.ID]; exists {
			continue
		}
		changes = append(changes, model.RuntimeChange{
			Kind:           "decision_cache",
			Action:         "remove",
			TargetID:       cache.ID,
			MatchKind:      cache.MatchKind,
			MatchValue:     cache.MatchValue,
			SelectedPath:   runtimeChangePathLabel(cache.SelectedPath),
			Summary:        fmt.Sprintf("removed_path=%s", runtimeChangePathLabel(cache.SelectedPath)),
			RollbackAction: "learn_again",
		})
	}
	sort.SliceStable(changes, func(i, j int) bool {
		if changes[i].MatchKind != changes[j].MatchKind {
			return changes[i].MatchKind < changes[j].MatchKind
		}
		if changes[i].MatchValue != changes[j].MatchValue {
			return changes[i].MatchValue < changes[j].MatchValue
		}
		return changes[i].Action < changes[j].Action
	})
	if len(changes) > 20 {
		changes = changes[:20]
	}
	return changes
}

func sameCacheRoute(left model.DecisionCache, right model.DecisionCache) bool {
	return left.ID == right.ID &&
		left.MatchKind == right.MatchKind &&
		left.MatchValue == right.MatchValue &&
		left.SelectedPath == right.SelectedPath &&
		left.Strategy == right.Strategy
}

func runtimePolicyForProfile(store *stateStore, profileID string, paths []model.PathRef) model.RuntimePolicy {
	policy, exists := store.state.RuntimePolicy[profileID]
	if !exists {
		policy = defaultRuntimePolicy(profileID, paths)
		store.state.RuntimePolicy[profileID] = policy
		return policy
	}
	policy = normalizeRuntimePolicy(policy, profileID, paths)
	store.state.RuntimePolicy[profileID] = policy
	return policy
}

func ruleOverlaysForProfileAt(
	store *stateStore,
	profileID string,
	paths []model.PathRef,
	nowUnixSeconds int64,
) []model.RuleOverlay {
	overlays := store.state.RuleOverlays[profileID]
	if len(overlays) == 0 {
		return nil
	}
	normalized := make([]model.RuleOverlay, 0, len(overlays))
	changed := false
	for _, overlay := range overlays {
		next := normalizeRuleFieldsAt(overlay, profileID, paths, false, nowUnixSeconds)
		if !reflect.DeepEqual(next, overlay) {
			changed = true
		}
		normalized = append(normalized, next)
	}
	if changed {
		store.state.RuleOverlays[profileID] = normalized
	}
	return append([]model.RuleOverlay{}, normalized...)
}

func normalizeRequestRuleOverlaysAt(
	profileID string,
	paths []model.PathRef,
	overlays []model.RuleOverlay,
	nowUnixSeconds int64,
) []model.RuleOverlay {
	if len(overlays) == 0 {
		return nil
	}
	normalized := make([]model.RuleOverlay, 0, len(overlays))
	for _, overlay := range overlays {
		normalized = append(normalized, normalizeRuleFieldsAt(overlay, profileID, paths, false, nowUnixSeconds))
	}
	return normalized
}

func normalizeRequestDecisionCaches(profileID string, paths []model.PathRef, caches []model.DecisionCache) []model.DecisionCache {
	if len(caches) == 0 {
		return nil
	}
	knownPaths := knownPathMap(normalizedAvailablePaths(paths))
	normalized := make([]model.DecisionCache, 0, len(caches))
	for _, cache := range caches {
		if profileID != "" {
			cache.ProfileID = profileID
		}
		cache.MatchKind = strings.ToUpper(strings.TrimSpace(cache.MatchKind))
		cache.MatchValue = strings.TrimSpace(cache.MatchValue)
		if cache.MatchKind == "" || cache.MatchKind != "MATCH" && cache.MatchValue == "" {
			continue
		}
		path, ok := normalizeKnownPath(cache.SelectedPath, knownPaths)
		if !ok {
			continue
		}
		cache.SelectedPath = path
		if cache.ID == "" {
			cache.ID = cacheID(cache.ProfileID, cache.MatchKind, cache.MatchValue)
		}
		if cache.Source == "" {
			cache.Source = "runtime"
		}
		normalized = append(normalized, cache)
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func normalizeRestoredDecisionCacheAt(
	cache model.DecisionCache,
	profileID string,
	policy model.RuntimePolicy,
	paths []model.PathRef,
	now time.Time,
) (model.DecisionCache, bool) {
	if profileID != "" {
		cache.ProfileID = profileID
	}
	cache.MatchKind = strings.ToUpper(strings.TrimSpace(cache.MatchKind))
	cache.MatchValue = strings.TrimSpace(cache.MatchValue)
	if cache.MatchKind == "" || cache.MatchKind != "MATCH" && cache.MatchValue == "" {
		return model.DecisionCache{}, false
	}
	path, ok := normalizeKnownPath(cache.SelectedPath, knownPathMap(normalizedAvailablePaths(paths)))
	if !ok {
		return model.DecisionCache{}, false
	}
	cache.SelectedPath = path
	if cache.ID == "" {
		cache.ID = cacheID(cache.ProfileID, cache.MatchKind, cache.MatchValue)
	}
	cache.Source = "restored"
	if cache.Strategy == "" {
		cache.Strategy = firstNonEmpty(policy.Strategy, defaultStrategy)
	}
	ttl := policy.CacheTTLSeconds
	if ttl <= 0 {
		ttl = defaultCacheTTLSeconds
	}
	nowUnix := now.Unix()
	if cache.CreatedAt == 0 {
		cache.CreatedAt = nowUnix
	}
	cache.UpdatedAt = nowUnix
	cache.ExpiresAt = nowUnix + ttl
	return cache, true
}

func pathsForStoredProfile(store *stateStore, profileID string) []model.PathRef {
	if stored, ok := store.state.Profiles[profileID]; ok {
		return availablePaths(stored.Profile)
	}
	return []model.PathRef{{Type: "direct"}}
}
