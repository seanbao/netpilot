package appservice

import (
	"strings"

	"github.com/seanbao/netpilot/internal/model"
)

func filterMetricSamples(samples []model.MetricSample, kind string, value string) []model.MetricSample {
	if len(samples) == 0 {
		return nil
	}
	kind = strings.ToUpper(strings.TrimSpace(kind))
	value = strings.TrimSpace(value)
	filtered := samples[:0]
	for _, sample := range samples {
		sampleKind := strings.ToUpper(strings.TrimSpace(sample.MatchKind))
		sampleValue := strings.TrimSpace(sample.MatchValue)
		if sampleKind == kind && sampleValue == value {
			continue
		}
		filtered = append(filtered, sample)
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

// filterMetricSamplesForDecisionCaches removes the learning evidence owned by
// a set of cache decisions in one pass. Expiry can retire many cache entries at
// the same instant; building the normalized match set first avoids rescanning
// the complete sample slice once per expired cache. A diagnostic point probe or
// local control failure sharing the match was never cache-owned evidence and
// must remain queryable after automatic expiry. Explicit Clear uses the separate
// filterMetricSamples function and still clears all receipts for its target.
func filterMetricSamplesForDecisionCaches(
	samples []model.MetricSample,
	caches []model.DecisionCache,
) []model.MetricSample {
	if len(samples) == 0 {
		return nil
	}
	if len(caches) == 0 {
		return samples
	}
	type matchKey struct {
		kind  string
		value string
	}
	expiredMatches := make(map[matchKey]struct{}, len(caches))
	for _, cache := range caches {
		expiredMatches[matchKey{
			kind:  strings.ToUpper(strings.TrimSpace(cache.MatchKind)),
			value: strings.TrimSpace(cache.MatchValue),
		}] = struct{}{}
	}
	filtered := samples[:0]
	for _, sample := range samples {
		key := matchKey{
			kind:  strings.ToUpper(strings.TrimSpace(sample.MatchKind)),
			value: strings.TrimSpace(sample.MatchValue),
		}
		if _, expired := expiredMatches[key]; expired && runtimeMetricSampleEligibleForPathLearning(sample) {
			continue
		}
		filtered = append(filtered, sample)
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func clearLearningForOverlay(store *stateStore, profileID string, overlay model.RuleOverlay) {
	store.state.DecisionCache[profileID] = filterDecisionCachesForOverlay(store.state.DecisionCache[profileID], overlay)
	store.state.MetricSamples[profileID] = filterMetricSamplesForOverlay(store.state.MetricSamples[profileID], overlay)
}

func filterDecisionCachesForOverlay(caches []model.DecisionCache, overlay model.RuleOverlay) []model.DecisionCache {
	if len(caches) == 0 {
		return nil
	}
	filtered := caches[:0]
	for _, cache := range caches {
		if learningEntryOverlapsOverlay(overlay, cache.MatchKind, cache.MatchValue) {
			continue
		}
		filtered = append(filtered, cache)
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func filterMetricSamplesForOverlay(samples []model.MetricSample, overlay model.RuleOverlay) []model.MetricSample {
	if len(samples) == 0 {
		return nil
	}
	filtered := samples[:0]
	for _, sample := range samples {
		if learningEntryOverlapsOverlay(overlay, sample.MatchKind, sample.MatchValue) {
			continue
		}
		filtered = append(filtered, sample)
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}
