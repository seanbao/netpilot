package routing

import "sort"

// Separate proxy command waiting can supply a latency prior ONLY after real
// target availability and three independent ACKs. It is never copied into the
// target TCP fields or used to create health; normal DIRECT timing stays exact.
func observedConnectionWaitingMS(h PathHealth) uint32 {
	// When both paths have the same independently observed full waiting phase,
	// compare that phase instead of mixing relay/target connect measurements.
	if h.State == PathHealthHealthy && h.EvidenceCount >= 3 && h.ResponseStartSampleCount >= 3 {
		return h.ResponseStartWaitingP50MS
	}
	if h.ConnectLatencyP50MS > 0 {
		return h.ConnectLatencyP50MS
	}
	if h.State == PathHealthHealthy && h.EvidenceCount >= 3 && h.ProxySetupSampleCount >= 3 {
		return h.ProxySetupLatencyP50MS
	}
	return 0
}

// normalizeRankFeatures is split from Rank so every strategy shares the same
// feature vocabulary and normalization bounds.
func normalizeRankFeaturesWithHealth(
	paths []BoundPathRef,
	healthByPath map[pathIdentity]PathHealth,
	metered bool,
) []normalizedFeatures {
	responsePhase := false
	for _, path := range paths {
		h := healthByPath[pathIdentityOf(path)]
		responsePhase = responsePhase || h.State == PathHealthHealthy && h.EvidenceCount >= 3 && h.ResponseStartSampleCount >= 3
	}
	waiting := func(h PathHealth) uint32 {
		if responsePhase {
			if h.State == PathHealthHealthy && h.EvidenceCount >= 3 && h.ResponseStartSampleCount >= 3 {
				return h.ResponseStartWaitingP50MS
			}
			return 0 // Other phases are not a comparable full response-start time.
		}
		return observedConnectionWaitingMS(h)
	}
	latencies := make([]uint64, 0, len(paths))
	throughputs := make([]uint64, 0, len(paths))
	for _, path := range paths {
		health := healthByPath[pathIdentityOf(path)]
		if health.EvidenceCount > 0 && waiting(health) > 0 {
			latencies = append(latencies, uint64(waiting(health)))
		}
		if health.EvidenceCount > 0 && health.ThroughputEWMABPS > 0 {
			throughputs = append(throughputs, health.ThroughputEWMABPS)
		}
	}
	latencyMin, latencyMax := minMax(latencies)
	throughputMin, throughputMax := minMax(throughputs)
	result := make([]normalizedFeatures, len(paths))
	for index, path := range paths {
		identity := pathIdentityOf(path)
		health, observed := healthByPath[identity]
		result[index] = normalizedFeatures{
			availability:   availabilityFeature(health, observed),
			connectLatency: inverseNormalizedFeature(uint64(waiting(health)), latencyMin, latencyMax, health.EvidenceCount > 0 && waiting(health) > 0),
			jitterLoss:     jitterLossFeature(health, observed),
			meteredCost:    meteredCostFeature(path, health, observed, metered),
			stability:      stabilityFeature(health, observed),
			throughput:     normalizedFeature(health.ThroughputEWMABPS, throughputMin, throughputMax, health.EvidenceCount > 0),
		}
	}
	return result
}

func availabilityFeature(health PathHealth, observed bool) uint16 {
	if !observed || health.EvidenceCount == 0 {
		return 5_000
	}
	return health.AvailabilityConfidenceBPS
}

func stabilityFeature(health PathHealth, observed bool) uint16 {
	if !observed || health.EvidenceCount == 0 {
		return 5_000
	}
	base := uint16(5_000)
	switch health.State {
	case PathHealthHealthy:
		base = 10_000
	case PathHealthWarming:
		base = 6_000
	case PathHealthDegraded:
		base = 3_000
	case PathHealthUnhealthy, PathHealthQuarantined:
		base = 0
	}
	penalty := uint32(health.ConsecutiveFailures) * 500
	if penalty >= uint32(base) {
		return 0
	}
	return base - uint16(penalty)
}

func jitterLossFeature(health PathHealth, observed bool) uint16 {
	if !observed || health.EvidenceCount == 0 {
		return 5_000
	}
	jitterPenalty := min(uint64(health.JitterMS)*10, uint64(PolicyWeightScale))
	penalty := min((jitterPenalty+uint64(health.LossRateBPS))/2, uint64(PolicyWeightScale))
	return uint16(PolicyWeightScale - penalty)
}

func meteredCostFeature(path BoundPathRef, health PathHealth, observed bool, metered bool) uint16 {
	if !metered {
		return PolicyWeightScale
	}
	cost := uint16(0)
	if observed && health.MeteredCostBPS > 0 {
		cost = health.MeteredCostBPS
	} else if path.Type != PathTypeDirect {
		cost = 5_000
	}
	return PolicyWeightScale - cost
}

func normalizedFeature(value uint64, minimum uint64, maximum uint64, observed bool) uint16 {
	if !observed || value == 0 {
		return 5_000
	}
	if maximum <= minimum {
		return PolicyWeightScale
	}
	return uint16((value - minimum) * PolicyWeightScale / (maximum - minimum))
}

func inverseNormalizedFeature(value uint64, minimum uint64, maximum uint64, observed bool) uint16 {
	if !observed || value == 0 {
		return 5_000
	}
	// Equal known latencies tie for best among the observed candidates. Do not
	// invert the forward feature's zero-span maximum into the worst score.
	if maximum <= minimum {
		return PolicyWeightScale
	}
	return PolicyWeightScale - normalizedFeature(value, minimum, maximum, true)
}

func minMax(values []uint64) (uint64, uint64) {
	if len(values) == 0 {
		return 0, 0
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	return values[0], values[len(values)-1]
}
