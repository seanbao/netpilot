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

// Work only on paths left by Rank's hard filters. A pair with an omitted or
// unhealthy opponent cannot warm a lone path. A conflict in a comparable tier
// is a cold result, even when a less specific tier has an apparent winner.
func applySpeedPriorFeatures(input RankInput, v rankValidation, paths []BoundPathRef, features []normalizedFeatures) speedPriorDecision {
	dedicated := input.TransferComparison != nil || input.TransferTrialPreference != nil || input.TransferCollectionPreference != nil
	if len(input.SpeedPriors) == 0 || v.prepared.policy.Weights.Throughput == 0 || len(paths) < 2 ||
		dedicated && (v.prepared.policy.MaxParallelAttempts != 2 || !v.prepared.policy.FallbackPermissions.AllowHedge) {
		return speedPriorDecision{}
	}
	indices := make(map[BoundPathRef]int, len(paths))
	for i, p := range paths {
		if transferPathHasNoAvailabilityLoss(v.healthByPath[pathIdentityOf(p)], v, input.NowUnixMS) {
			indices[p] = i
		}
	}
	const hour = int64(3_600_000)
	for _, tier := range [...]SpeedPriorTier{SpeedPriorTarget, SpeedPriorCNAME, SpeedPriorRegistrable, SpeedPriorPrefix, SpeedPriorExit} {
		if dedicated && tier != SpeedPriorTarget {
			break
		}
		bounds := map[BoundPathRef]SpeedPriorSide{}
		lost := map[BoundPathRef]bool{}
		decision := speedPriorDecision{tier: tier}
		for i, p := range input.SpeedPriors {
			_, a := indices[p.Winner.Path]
			_, b := indices[p.Other.Path]
			if p.Tier != tier || !a || !b || p.Winner.Path == p.Other.Path || p.ObservedMS <= 0 || p.ObservedMS > input.NowUnixMS ||
				p.ExpiresMS <= input.NowUnixMS || p.ExpiresMS-p.ObservedMS > 24*hour {
				continue
			}
			if p.Winner.Lower == 0 || p.Other.Lower == 0 || p.Winner.Upper < p.Winner.Lower || p.Other.Upper < p.Other.Lower ||
				p.Winner.Upper > MaxHealthThroughputBPS || p.Other.Upper > MaxHealthThroughputBPS {
				continue
			}
			if len(decision.pairs) == 0 {
				decision.observed, decision.until = p.ObservedMS, p.ExpiresMS
			}
			decision.observed = min(decision.observed, p.ObservedMS)
			decision.until = min(decision.until, p.ExpiresMS)
			decision.pairs = append(decision.pairs, i)
			lost[p.Other.Path] = true
			for _, side := range [...]SpeedPriorSide{p.Winner, p.Other} {
				if old, ok := bounds[side.Path]; ok {
					side.Lower = min(old.Lower, side.Lower)
					side.Upper = max(old.Upper, side.Upper)
				}
				bounds[side.Path] = side
			}
		}
		if len(bounds) < 2 {
			continue
		}
		// Every recorded winner must still beat its own opponent across the
		// full same-tier envelope, including pairs below the fastest path.
		for _, index := range decision.pairs {
			pair := input.SpeedPriors[index]
			if !TransferRateDecisive(bounds[pair.Winner.Path].Lower, bounds[pair.Other.Path].Upper, v.prepared.policy, TransferSameRequestedDestination) {
				return speedPriorDecision{}
			}
		}
		if input.ColdOriginalPath != nil {
			if _, compared := bounds[*input.ColdOriginalPath]; !compared {
				return speedPriorDecision{}
			}
		}
		var best SpeedPriorSide
		for _, p := range bounds {
			if p.Lower > best.Lower {
				best = p
			}
		}
		if lost[best.Path] {
			return speedPriorDecision{}
		}
		low := best.Lower
		for _, other := range bounds {
			if other.Path == best.Path {
				continue
			}
			if !TransferRateDecisive(best.Lower, other.Upper, v.prepared.policy, TransferSameRequestedDestination) ||
				transferAvailabilityLower(v.healthByPath[pathIdentityOf(best.Path)], v.healthByPath[pathIdentityOf(other.Path)]) {
				return speedPriorDecision{}
			}
			low = min(low, other.Lower)
		}
		// An exact prior can veto a cold hello race even while a dedicated
		// transfer lane owns the order. It must pass the same eligibility,
		// availability, bounds and conflict checks as an applied prior.
		if tier == SpeedPriorTarget {
			decision.raceStrongExactUntil = min(decision.until, decision.observed+6*hour)
		}
		if dedicated {
			return speedPriorDecision{raceStrongExactUntil: decision.raceStrongExactUntil}
		}
		age := input.NowUnixMS - decision.observed
		divisor := 1
		switch {
		case age <= 6*hour:
			decision.until = min(decision.until, decision.observed+6*hour+1)
		case age <= 12*hour:
			divisor = 2
			decision.until = min(decision.until, decision.observed+12*hour+1)
		default:
			divisor = 4
		}
		for _, side := range bounds {
			i := indices[side.Path]
			score := normalizedFeature(side.Lower, low, best.Lower, true)
			base := int(features[i].throughput)
			features[i].throughput = uint16(base + (int(score)-base)/divisor)
		}
		decision.winner = best.Path
		return decision
	}
	return speedPriorDecision{}
}
