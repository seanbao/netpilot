package routing

import (
	"slices"
	"sort"
)

// Keep the scoring scale independent of the configured hedge delay.
const minimumResponseScaleMS = 50

func (h *PathHealth) hasResponseStartTiming() bool {
	return h.State == PathHealthHealthy && h.EvidenceCount >= 3 && h.ResponseStartSampleCount >= 3
}

func (h *PathHealth) hasShortExchangeTiming() bool {
	return h.State == PathHealthHealthy && h.EvidenceCount >= 3 && h.ShortExchangeSampleCount >= 3
}

// Waiting for a fixed amount of downstream data can distinguish a quick
// server handshake from a quick response. This is a latency observation.
// It never fills in throughput, proves a completed exchange or creates health.
func (h *PathHealth) hasInitialDataTiming() bool {
	return h.hasResponseStartTiming() && h.Initial64KiBSampleCount >= 3 &&
		2*h.Initial64KiBSampleCount >= h.ResponseStartSampleCount
}

func (h *PathHealth) hasPayloadTiming() bool {
	return h.hasInitialDataTiming() && h.Initial512KiBSampleCount >= 3 &&
		2*h.Initial512KiBSampleCount >= h.ResponseStartSampleCount
}

// Choose a common clock from measured activity, not from a hostname or port.
// A short control message and a body chunk can share the same endpoint.
type responseCoverage struct {
	starts, exchanges, blocks, payloads int
	bodyDominant                        int
}

func (c *responseCoverage) observe(h PathHealth) {
	if h.hasResponseStartTiming() {
		c.starts++
	}
	if h.hasShortExchangeTiming() {
		c.exchanges++
	}
	if h.hasInitialDataTiming() {
		c.blocks++
		if h.hasPayloadTiming() {
			c.payloads++
		}
		if h.hasShortExchangeTiming() && h.Initial64KiBSampleCount > h.ShortExchangeSampleCount {
			c.bodyDominant++
		}
	}
}

type deliveryPhase uint8

const (
	shortExchange deliveryPhase = iota
	initialBlock
	initialPayload
)

// Favor the phase shared by more routes. On a tie use the complete exchange
// unless the same routes all delivered more blocks than short exchanges.
func (c responseCoverage) phase() (deliveryPhase, int) {
	if c.blocks > c.exchanges || c.blocks == c.exchanges && c.blocks == c.bodyDominant && c.blocks > 0 {
		if c.payloads == c.blocks {
			return initialPayload, c.blocks
		}
		return initialBlock, c.blocks
	}
	return shortExchange, c.exchanges
}

func (phase deliveryPhase) wait(h PathHealth) uint32 {
	switch phase {
	case initialPayload:
		if h.hasPayloadTiming() {
			return h.Initial512KiBWaitingP50MS
		}
	case initialBlock:
		if h.hasInitialDataTiming() {
			return h.Initial64KiBWaitingP50MS
		}
	case shortExchange:
		if h.hasShortExchangeTiming() {
			return h.ShortExchangeWaitingP50MS
		}
	}
	return 0
}

// A third route without a comparable payload must not allow a faster TLS
// handshake or an unrelated historical speed to undo this pair's lead.
func measuredDeliveryLead(a, b PathHealth) bool {
	var c responseCoverage
	c.observe(a)
	c.observe(b)
	phase, count := c.phase()
	if count < 2 {
		return false
	}
	first, second := phase.wait(a), phase.wait(b)
	return first > 0 && second > first && second-first >= minimumHedgeDelayMS
}

// Separate proxy command waiting can supply a latency prior ONLY after real
// target availability and three independent ACKs. It is never copied into the
// target TCP fields or used to create health; normal DIRECT timing stays exact.
func observedConnectionWaitingMS(h PathHealth) uint32 {
	// When both paths have the same independently observed full waiting phase,
	// compare that phase instead of mixing relay/target connect measurements.
	if h.hasResponseStartTiming() {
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

// After an exceptionally fast completed trial, a lone dial sample
// cannot establish which of two healthy paths delivers the response
// sooner. With no response medians, a sole observed dial otherwise
// receives the maximum score while the other path stays neutral.
// Compare this pair on the same footing for this rerank only. Keep
// the actual health, hedge timing, third paths and all other features.
func (v rankValidation) neutralizeUnpairedSetup(paths []BoundPathRef, features []normalizedFeatures, pair *scopedShortPath) {
	a, b := slices.Index(paths, pair.path), slices.Index(paths, *pair.against)
	if a < 0 || b < 0 {
		return
	}
	left, right := v.healthByPath.get(pathIdentityOf(paths[a])), v.healthByPath.get(pathIdentityOf(paths[b]))
	if left.State != PathHealthHealthy || right.State != PathHealthHealthy || left.AvailabilityConfidenceBPS != right.AvailabilityConfidenceBPS ||
		left.hasResponseStartTiming() || right.hasResponseStartTiming() || left.hasShortExchangeTiming() || right.hasShortExchangeTiming() ||
		(observedConnectionWaitingMS(left) == 0) == (observedConnectionWaitingMS(right) == 0) {
		return
	}
	neutral := inverseNormalizedFeature(0, 0, 0, false)
	features[a].connectLatency, features[b].connectLatency = neutral, neutral
}

func unobservedRankFeatures() normalizedFeatures {
	var unknown PathHealth
	return normalizedFeatures{
		availability:   availabilityFeature(unknown, false),
		connectLatency: inverseNormalizedFeature(0, 0, 0, false),
		jitterLoss:     jitterLossFeature(unknown, false),
		stability:      stabilityFeature(unknown, false),
		throughput:     normalizedFeature(0, 0, 0, false),
	}
}

// normalizeRankFeatures gives every strategy the same
// feature vocabulary and normalization bounds.
func normalizeRankFeatures(
	paths []BoundPathRef,
	healthByPath rankHealthIndex,
	metered bool,
) []normalizedFeatures {
	return normalizeWithArrival(paths, healthByPath, metered, scopedRankOptions{})
}
func normalizeWithArrival(paths []BoundPathRef, healthByPath rankHealthIndex, metered bool, opts scopedRankOptions) []normalizedFeatures {
	arrival := opts.arrival
	result := make([]normalizedFeatures, len(paths))
	if len(healthByPath) == 0 {
		// All missing samples are neutral. Metered cost still depends on
		// the path type and speed priors may change this per-call result.
		var unknown PathHealth
		base := unobservedRankFeatures()
		for i := range paths {
			base.meteredCost = meteredCostFeature(paths[i], unknown, false, metered)
			result[i] = base
		}
		return result
	}
	var coverage responseCoverage
	for _, path := range paths {
		coverage.observe(healthByPath.get(pathIdentityOf(path)))
	}
	phase, later := coverage.phase()
	completePhase := later >= 2 && later == coverage.starts
	// Compare only like phases. Never mix a handshake, a response burst
	// and an unmeasured carrier on the same numeric scale.
	matched := 0
	if later < 2 && len(arrival) >= 2 {
		for _, p := range paths {
			h := healthByPath.get(pathIdentityOf(p))
			if h.hasResponseStartTiming() && arrival[p] > 0 {
				matched++
			}
		}
	}
	completeBurst := matched >= 2 && matched == coverage.starts
	partialBurst := matched >= 2 && matched < coverage.starts
	if opts.assessment != nil {
		*opts.assessment = deliveryAssessment{burst: completeBurst, partialBurst: partialBurst, measured: completePhase, phase: phase}
	}
	waiting := func(path BoundPathRef, h PathHealth) uint32 {
		if completeBurst {
			if h.hasResponseStartTiming() {
				return arrival[path]
			}
			return 0
		}
		// The later phase is comparable only after independent measurements
		// on at least two eligible paths. Do not mix phases or assign a zero
		// delay to unsampled paths.
		if completePhase {
			return phase.wait(h)
		}
		if coverage.starts > 0 {
			if h.hasResponseStartTiming() {
				return h.ResponseStartWaitingP50MS
			}
			return 0 // Other phases are not a comparable full response-start time.
		}
		return observedConnectionWaitingMS(h)
	}
	var latency, throughput rankFeatureRange
	for _, path := range paths {
		health := healthByPath.get(pathIdentityOf(path))
		if health.EvidenceCount == 0 {
			continue
		}
		latency.observe(uint64(waiting(path, health)))
		throughput.observe(health.ThroughputEWMABPS)
	}
	latencyFeature := inverseNormalizedFeature
	if coverage.starts >= 2 {
		latencyFeature = normalizedResponseSpeed
	}
	for index, path := range paths {
		identity := pathIdentityOf(path)
		health, observed := healthByPath.lookup(identity)
		wait := uint64(waiting(path, health))
		result[index] = normalizedFeatures{
			availability:   availabilityFeature(health, observed),
			connectLatency: latencyFeature(wait, latency.low, latency.high, health.EvidenceCount > 0),
			jitterLoss:     jitterLossFeature(health, observed),
			meteredCost:    meteredCostFeature(path, health, observed, metered),
			stability:      stabilityFeature(health, observed),
			throughput:     normalizedFeature(health.ThroughputEWMABPS, throughput.low, throughput.high, health.EvidenceCount > 0),
		}
	}
	if partialBurst {
		// Incomplete coverage cannot change the global feature weights or
		// compare an opaque arrival against a first-read duration. Only the
		// paths with the same independently confirmed clock can trade slots.
		reorderLatencySubset(paths, healthByPath, result, matched, func(p BoundPathRef, h PathHealth) uint32 {
			if h.hasResponseStartTiming() {
				return arrival[p]
			}
			return 0
		})
	} else if later >= 2 && !completePhase {
		reorderCompletedLatencyFeatures(paths, healthByPath, result, phase, later)
	}
	// Refine only the paths measured at 512 KiB. Paths with first-byte
	// or 64 KiB evidence keep their own scores and position boundaries.
	if phase == initialBlock && coverage.payloads >= 2 {
		reorderCompletedLatencyFeatures(paths, healthByPath, result, initialPayload, coverage.payloads)
	}
	return result
}

// Each mature path keeps one of the positions its subset earned on first
// downstream I/O. Only that subset can use the later exchange to change its
// ordering. Missing terminal evidence therefore changes no other path's score.
func reorderCompletedLatencyFeatures(paths []BoundPathRef, healthByPath rankHealthIndex, features []normalizedFeatures, phase deliveryPhase, count int) {
	reorderLatencySubset(paths, healthByPath, features, count, func(_ BoundPathRef, h PathHealth) uint32 {
		return phase.wait(h)
	})
}

func reorderLatencySubset(paths []BoundPathRef, healthByPath rankHealthIndex, features []normalizedFeatures, count int, waiting func(BoundPathRef, PathHealth) uint32) {
	type measured struct {
		index   int
		waiting uint32
	}
	mature := make([]measured, 0, count)
	scores := make([]uint16, 0, count)
	firstOnly := make([]uint16, 0, len(paths)-count)
	for i, path := range paths {
		h := healthByPath.get(pathIdentityOf(path))
		if wait := waiting(path, h); wait > 0 {
			mature = append(mature, measured{i, wait})
			scores = append(scores, features[i].connectLatency)
		} else if h.hasResponseStartTiming() {
			firstOnly = append(firstOnly, features[i].connectLatency)
		}
	}
	sort.Slice(scores, func(i, j int) bool { return scores[i] > scores[j] })
	sort.Slice(mature, func(i, j int) bool {
		a, b := mature[i], mature[j]
		if a.waiting == b.waiting {
			return features[a.index].connectLatency > features[b.index].connectLatency
		}
		return a.waiting < b.waiting
	})
	// Equal first-byte times can hide a large exchange gap. Cap each
	// slower score by the relative exchange rate without crossing or
	// breaking a tie with a path that only has first-byte measurements.
	slices.Sort(firstOnly)
	best := mature[0].waiting
	base := uint64(max(best, minimumResponseScaleMS))
	for i, path := range mature {
		score := scores[i]
		ceiling := uint16(uint64(scores[0]) * base / (base + uint64(path.waiting-best)))
		if ceiling < score {
			if j, tied := slices.BinarySearch(firstOnly, score); !tied {
				score = ceiling
				if j > 0 {
					score = max(score, firstOnly[j-1]+1)
				}
			}
		}
		features[path.index].connectLatency = score
	}
}

// Score response cost against the fastest comparable path, independently
// of the slowest backup. The curve is flat near a tie. A quarter of the
// best wait (at least 12.5 ms) costs half the latency feature. The strategy
// still applies its own weights, switch penalty and hysteresis exactly once.
// All durations are bounded to 120,000 ms before this calculation.
func normalizedResponseSpeed(wait, best, _ uint64, observed bool) uint16 {
	if !observed || wait == 0 {
		return PolicyWeightScale / 2
	}
	base := max(best, minimumResponseScaleMS)
	excess := 4 * (wait - best)
	return uint16(PolicyWeightScale * base * base / (base*base + excess*excess))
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

// Zero denotes a missing observation. Normalization only needs the
// nonzero endpoints, not sorted copies of both measurement series.
type rankFeatureRange struct{ low, high uint64 }

func (r *rankFeatureRange) observe(v uint64) {
	if v == 0 {
		return
	}
	if r.low == 0 || v < r.low {
		r.low = v
	}
	r.high = max(v, r.high)
}

// Work only on paths left by Rank's hard filters. A pair with an omitted or
// unhealthy opponent cannot warm a lone path. A conflict in a comparable tier
// never falls through to scores from a less specific tier.
func applySpeedPriorFeatures(input RankInput, v rankValidation, paths []BoundPathRef, features []normalizedFeatures) speedPriorDecision {
	dedicated := input.TransferComparison != nil || input.TransferTrialPreference != nil || input.TransferCollectionPreference != nil
	if len(input.SpeedPriors) == 0 || v.prepared.policy.Weights.Throughput == 0 || len(paths) < 2 ||
		dedicated && (v.prepared.policy.MaxParallelAttempts != 2 || !v.prepared.policy.FallbackPermissions.AllowHedge) {
		return speedPriorDecision{}
	}
	indices := make(map[BoundPathRef]int, len(paths))
	for i, p := range paths {
		if transferPathHasNoAvailabilityLoss(v.healthByPath.get(pathIdentityOf(p)), v, input.NowUnixMS) {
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
				return coldSpeedRecheck(input, v, decision)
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
			if transferAvailabilityLower(v.healthByPath.get(pathIdentityOf(best.Path)), v.healthByPath.get(pathIdentityOf(other.Path))) {
				return speedPriorDecision{}
			}
			if !TransferRateDecisive(best.Lower, other.Upper, v.prepared.policy, TransferSameRequestedDestination) {
				return coldSpeedRecheck(input, v, decision)
			}
			low = min(low, other.Lower)
		}
		// A sibling download is a useful cold hint. Once this target
		// has an opposing measured delivery lead, preserving the borrowed
		// speed bonus on top of switch hysteresis can lock in the slow path.
		if tier != SpeedPriorTarget && !dedicated {
			winner := v.healthByPath.get(pathIdentityOf(best.Path))
			for path := range bounds {
				if path != best.Path && measuredDeliveryLead(v.healthByPath.get(pathIdentityOf(path)), winner) {
					return speedPriorDecision{}
				}
			}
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

// Two downloads can favor the same path even if the slow download's winner
// could not beat the fast download's loser. Keep the comparison within each
// sealed pair. Require independent observation times and the same opponent.
// Do not pool speeds, change a score, or establish a strong exact prior.
func coldSpeedRecheck(input RankInput, v rankValidation, d speedPriorDecision) speedPriorDecision {
	if !v.prepared.scopedNative || input.ColdOriginalPath == nil || input.PreviousRoutePlan != nil ||
		input.TransferComparison != nil || input.TransferTrialPreference != nil || input.TransferCollectionPreference != nil {
		return speedPriorDecision{}
	}
	policy := v.prepared.policy
	until := min(d.until, saturatedAddInt64(d.observed, 6*3_600_000))
	// A weak hint must not shorten the ordinary plan enough to invalidate
	// the caller's setup window. Scoped Rank passes the admitted lease as
	// the health deadline even when it has no measurements.
	planUntil := min(input.Health.ValidUntilUnixMS, saturatedAddInt64(input.NowUnixMS, int64(policy.PlanTTLSeconds)*1_000))
	if len(d.pairs) < 2 || planUntil <= input.NowUnixMS || until < planUntil {
		return speedPriorDecision{}
	}
	// Compare the ratios to the shared original within each observation.
	// At MaxHealthThroughputBPS (2^50), scaling by 10,000 and rounding
	// the upper bound outward still fits in uint64.
	type relativeSpeed struct {
		low, high   uint64
		first, last int64
	}
	ranges := make(map[BoundPathRef]relativeSpeed)
	for _, i := range d.pairs {
		p := input.SpeedPriors[i]
		if p.Other.Path != *input.ColdOriginalPath ||
			!TransferRateDecisive(p.Winner.Lower, p.Other.Upper, policy, TransferSameRequestedDestination) {
			return speedPriorDecision{}
		}
		low := p.Winner.Lower * 10000 / p.Other.Upper
		high := (p.Winner.Upper*10000 + p.Other.Lower - 1) / p.Other.Lower
		r, ok := ranges[p.Winner.Path]
		if !ok {
			r.first, r.low = p.ObservedMS, low
		}
		r.low, r.high = min(r.low, low), max(r.high, high)
		r.first, r.last = min(r.first, p.ObservedMS), max(r.last, p.ObservedMS)
		ranges[p.Winner.Path] = r
	}
	// A shared address block or a stable exit does not establish a service
	// relationship across different challengers.
	if len(ranges) > 1 && d.tier != SpeedPriorTarget && d.tier != SpeedPriorCNAME && d.tier != SpeedPriorRegistrable {
		return speedPriorDecision{}
	}
	var winner BoundPathRef
	var best uint64
	for path, r := range ranges {
		if r.first == r.last {
			return speedPriorDecision{}
		}
		if r.low > best {
			winner, best = path, r.low
		}
	}
	for path, r := range ranges {
		if path != winner && best <= r.high {
			return speedPriorDecision{}
		}
	}
	return speedPriorDecision{recheckOnly: true, winner: winner, pairs: d.pairs, until: until}
}
