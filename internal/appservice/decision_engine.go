package appservice

import (
	"math/bits"
	"net/netip"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
)

func policyForSamples(base model.RuntimePolicy, overlays []model.RuleOverlay, kind string, value string) model.RuntimePolicy {
	policy := base
	for _, overlay := range overlays {
		if !overlay.Enabled || !overlayMatchesSample(overlay, kind, value) {
			continue
		}
		if len(overlay.CandidatePaths) > 0 {
			policy.CandidatePaths = overlay.CandidatePaths
		}
		if overlay.Strategy != "" {
			policy.Strategy = overlay.Strategy
		}
		if overlay.CacheTTLSeconds > 0 {
			policy.CacheTTLSeconds = overlay.CacheTTLSeconds
		}
		return policy
	}
	return policy
}

func overlayMatchesSample(overlay model.RuleOverlay, kind string, value string) bool {
	overlayKind := strings.ToUpper(strings.TrimSpace(overlay.Kind))
	sampleKind := strings.ToUpper(strings.TrimSpace(kind))
	overlayValue := strings.TrimSpace(overlay.Value)
	sampleValue := strings.TrimSpace(value)
	if overlayKind == "MATCH" {
		return true
	}
	if overlayKind == sampleKind && overlayValue == sampleValue {
		return true
	}
	switch overlayKind {
	case "DOMAIN-SUFFIX":
		return domainHasSuffix(sampleValue, overlayValue)
	case "DOMAIN-KEYWORD":
		return overlayValue != "" && strings.Contains(sampleValue, overlayValue)
	case "IP-CIDR", "IP-CIDR6":
		return cidrContainsValue(overlayValue, sampleValue)
	default:
		return false
	}
}

func domainHasSuffix(domain string, suffix string) bool {
	domain = strings.Trim(strings.ToLower(strings.TrimSpace(domain)), ".")
	suffix = strings.Trim(strings.ToLower(strings.TrimSpace(suffix)), ".")
	if domain == "" || suffix == "" {
		return false
	}
	return domain == suffix || strings.HasSuffix(domain, "."+suffix)
}

func cidrContainsValue(cidr string, value string) bool {
	cidr = strings.TrimSpace(cidr)
	value = strings.Trim(strings.TrimSpace(value), "[]")
	if cidr == "" || value == "" {
		return false
	}
	prefix, err := netip.ParsePrefix(cidr)
	if err != nil {
		return false
	}
	if strings.Contains(value, "/") {
		valuePrefix, err := netip.ParsePrefix(value)
		return err == nil && prefix.Contains(valuePrefix.Addr())
	}
	addr, err := netip.ParseAddr(value)
	return err == nil && prefix.Contains(addr)
}

func chooseCacheFromSamplesAt(
	profile *model.Profile,
	profileID string,
	policy model.RuntimePolicy,
	samples []model.MetricSample,
	existing map[string]model.DecisionCache,
	nowUnixSeconds int64,
) (model.DecisionCache, bool) {
	if len(samples) == 0 {
		return model.DecisionCache{}, false
	}
	kind := samples[0].MatchKind
	value := samples[0].MatchValue
	id := cacheID(profileID, kind, value)
	stats := aggregatePathStats(samples, policy.BandwidthBytes)
	var previous *model.DecisionCache
	if cache, ok := existing[id]; ok && (cache.ExpiresAt == 0 || cache.ExpiresAt > nowUnixSeconds) {
		copyOf := cache
		previous = &copyOf
	}
	selected, reason, ok := rankLegacyDecisionPath(
		profile,
		profileID,
		policy,
		stats,
		previous,
		kind,
		value,
		nowUnixSeconds,
	)
	if !ok {
		return model.DecisionCache{}, false
	}
	stat := stats[pathKey(selected)]
	cache := model.DecisionCache{
		ID:            id,
		ProfileID:     profileID,
		MatchKind:     kind,
		MatchValue:    value,
		SelectedPath:  selected,
		Strategy:      policy.Strategy,
		Reason:        reason,
		Confidence:    stat.successRate(),
		LatencyMS:     stat.avgLatency(),
		ThroughputBPS: stat.avgThroughput(),
		SuccessRate:   stat.successRate(),
		Source:        "runtime",
		SampleCount:   len(samples),
		LastSampleAt:  latestSampleAt(samples),
	}
	cache = normalizeCacheAt(cache, profileID, policy.CacheTTLSeconds, nowUnixSeconds)
	if existingCache, ok := existing[id]; ok && sameCacheDecision(existingCache, cache) {
		cache.CreatedAt = existingCache.CreatedAt
		cache.UpdatedAt = existingCache.UpdatedAt
		cache.ExpiresAt = existingCache.ExpiresAt
	}
	return cache, true
}

func sameCacheDecision(left model.DecisionCache, right model.DecisionCache) bool {
	return left.MatchKind == right.MatchKind &&
		left.MatchValue == right.MatchValue &&
		left.SelectedPath == right.SelectedPath &&
		left.Strategy == right.Strategy &&
		left.Source == right.Source
}

func latestSampleAt(samples []model.MetricSample) int64 {
	var latest int64
	for _, sample := range samples {
		if sample.RecordedAt > latest {
			latest = sample.RecordedAt
		}
	}
	return latest
}

type pathStats struct {
	path             model.PathRef
	total            int64
	success          int64
	latency          nonNegativeInt64Average
	throughput       nonNegativeInt64Average
	failures         int64
	latestSuccess    bool
	latestRecordedAt int64
	latestIndex      int
	recentFailures   int64
}

func (s pathStats) successRate() float64 {
	if s.total == 0 {
		return 0
	}
	return float64(s.success) / float64(s.total)
}

func (s pathStats) avgLatency() int64 {
	return s.latency.value()
}

func (s pathStats) avgThroughput() int64 {
	return s.throughput.value()
}

// nonNegativeInt64Average keeps an exact 128-bit sum. Metric values are signed on the wire but
// normalized to non-negative values before aggregation; a Go slice cannot contain enough int64
// values to overflow this accumulator. Keeping the full sum avoids a malicious or corrupt metric
// wrapping a latency/throughput average negative and reversing a routing decision.
type nonNegativeInt64Average struct {
	sumHigh uint64
	sumLow  uint64
	count   uint64
}

func (a *nonNegativeInt64Average) add(value int64) {
	if value <= 0 {
		return
	}
	low, carry := bits.Add64(a.sumLow, uint64(value), 0)
	high, overflow := bits.Add64(a.sumHigh, 0, carry)
	if overflow != 0 || a.count == ^uint64(0) {
		panic("non-negative int64 metric accumulator overflow")
	}
	a.sumHigh = high
	a.sumLow = low
	a.count++
}

func (a nonNegativeInt64Average) value() int64 {
	if a.count == 0 {
		return 0
	}
	if a.sumHigh >= a.count {
		panic("non-negative int64 metric average invariant violated")
	}
	quotient, _ := bits.Div64(a.sumHigh, a.sumLow, a.count)
	if quotient > uint64(^uint64(0)>>1) {
		panic("non-negative int64 metric average exceeds int64")
	}
	return int64(quotient)
}

func aggregatePathStats(samples []model.MetricSample, minTransferBytes int64) map[string]pathStats {
	stats := make(map[string]pathStats)
	for index, sample := range samples {
		key := pathKey(sample.Path)
		stat := stats[key]
		stat.path = sample.Path
		stat.total++
		if sample.Success {
			stat.success++
			stat.recentFailures = 0
		} else {
			stat.failures++
			stat.recentFailures++
		}
		if sample.LatencyMS > 0 {
			stat.latency.add(sample.LatencyMS)
		}
		if sample.ThroughputBPS > 0 && (sample.TransferBytes == 0 || sample.TransferBytes >= minTransferBytes) {
			stat.throughput.add(sample.ThroughputBPS)
		}
		if stat.total == 1 || sample.RecordedAt > stat.latestRecordedAt || (sample.RecordedAt == stat.latestRecordedAt && index >= stat.latestIndex) {
			stat.latestSuccess = sample.Success
			stat.latestRecordedAt = sample.RecordedAt
			stat.latestIndex = index
		}
		stats[key] = stat
	}
	return stats
}

func selectPath(policy model.RuntimePolicy, stats map[string]pathStats) (model.PathRef, string, bool) {
	return rankLegacyDecisionPath(nil, "legacy-runtime", policy, stats, nil, "MATCH", "", 1)
}

func (s pathStats) isHealthy(failureThreshold int) bool {
	if s.success == 0 {
		return false
	}
	if s.latestSuccess {
		return true
	}
	if failureThreshold <= 0 {
		failureThreshold = 1
	}
	return s.recentFailures < int64(failureThreshold)
}
