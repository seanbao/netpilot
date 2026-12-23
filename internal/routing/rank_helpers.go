package routing

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Preserve the positions of evidenced paths and unrelated proxy roots. Only
// exchange tied, untried members with the untried DIRECT outside their group.
func preferColdGroupBackups(candidates []rankCandidate, members []BoundPathRef, original *BoundPathRef) {
	if len(members) == 0 {
		return
	}
	direct := slices.IndexFunc(candidates, func(c rankCandidate) bool { return c.path.Type == PathTypeDirect })
	if direct < 0 || !candidates[direct].untried || slices.Contains(members, candidates[direct].path) {
		return
	}
	for i := direct + 1; i < len(candidates) && candidates[i].effectiveScore == candidates[direct].effectiveScore; i++ {
		c := candidates[i]
		if c.untried && c.rawScore == candidates[direct].rawScore && (original == nil || c.path != *original) && slices.Contains(members, c.path) {
			candidates[direct], candidates[i] = candidates[i], candidates[direct]
			direct = i
		}
	}
}

// An unscored timing must not make the graph's canonical direction order
// sticky. UDP keeps its original. For TCP only a proved pair qualifies,
// and both endpoints must already share the best score and availability.
func (v rankValidation) preferMeasuredTie(candidates []rankCandidate, tie *scopedShortPath, now int64) bool {
	first := candidates[0]
	if !first.evidence || v.prepared.policy.Weights == (PolicyWeights{Availability: PolicyWeightScale}) {
		return false
	}
	other := tie.path
	if tie.against != nil {
		if first.path == tie.path {
			other = *tie.against
		} else if first.path != *tie.against {
			return false
		}
	}
	c, ok := findRankCandidate(candidates[1:], other)
	if ok && c.evidence && c.availability == first.availability && c.rawScore == first.rawScore && c.effectiveScore == first.effectiveScore &&
		transferPathHasNoAvailabilityLoss(v.healthByPath.get(pathIdentityOf(other)), v, now) &&
		transferPathHasNoAvailabilityLoss(v.healthByPath.get(pathIdentityOf(first.path)), v, now) {
		moveRankCandidateFirst(candidates, tie.path)
		return true
	}
	return false
}

// Keep the primary and the relative order of proxy fallbacks. Only an eligible
// DIRECT with no target evidence can take the reserved fallback position.
func includeUntriedDirect(candidates []rankCandidate, slot int) bool {
	if len(candidates) <= slot || candidates[0].path.Type == PathTypeDirect {
		return false
	}
	for i := slot; i < len(candidates); i++ {
		if candidate := candidates[i]; candidate.path.Type == PathTypeDirect && candidate.untried {
			copy(candidates[slot+1:i+1], candidates[slot:i])
			candidates[slot] = candidate
			return true
		}
	}
	return false
}

// DIRECT as original already has an opposing proxy in the second
// slot. For a proxy original, break only the corresponding backup tie.
// Rotate the slice, preserving the incumbent sibling as next fallback.
func preferUntriedQUICDirection(candidates []rankCandidate) bool {
	if len(candidates) < 3 || candidates[0].path.Type == PathTypeDirect ||
		!candidates[0].untried || !candidates[1].untried {
		return false
	}
	first := candidates[1]
	for i := 1; i < len(candidates); i++ {
		c := candidates[i]
		if !c.untried || c.rawScore != first.rawScore || c.effectiveScore != first.effectiveScore {
			return false
		}
		if c.path.Type == PathTypeDirect {
			moveRankCandidateFirst(candidates[1:i+1], c.path)
			return true
		}
	}
	return false
}

// Break only an untried backup tie on an authorized MATCH. Swapping instead
// of shifting keeps the third attempt available to an untried DIRECT.
func preferColdSpeedRecheck(candidates []rankCandidate, opts scopedRankOptions, canHedge bool, path BoundPathRef) bool {
	if len(candidates) < 3 || opts.protocol != TargetTCP && opts.protocol != TargetUDP {
		return false
	}
	slot := 1
	if candidates[0].path.Type == PathTypeDirect {
		switch {
		case opts.protocol == TargetTCP && canHedge:
			// Native may have already tested or excluded this challenger.
			if !slices.Contains(opts.challengers, path) {
				return false
			}
		case opts.protocol == TargetUDP && len(opts.challengers) != 0:
			slot = 2 // Preserve the selected backup group member.
		}
	} else if candidates[1].path.Type == PathTypeDirect {
		slot = 2 // Preserve the opposing direction in the first pair.
	}
	i := slices.IndexFunc(candidates, func(c rankCandidate) bool { return c.path == path })
	if i <= slot {
		return false
	}
	a, b := candidates[slot], candidates[i]
	if !a.untried || !b.untried || a.rawScore != b.rawScore || a.effectiveScore != b.effectiveScore {
		return false
	}
	candidates[slot], candidates[i] = b, a
	return true
}

func weightedFeatureScore(weights PolicyWeights, features normalizedFeatures) uint16 {
	total := uint64(weights.Availability)*uint64(features.availability) +
		uint64(weights.ConnectLatency)*uint64(features.connectLatency) +
		uint64(weights.JitterLoss)*uint64(features.jitterLoss) +
		uint64(weights.MeteredCost)*uint64(features.meteredCost) +
		uint64(weights.Stability)*uint64(features.stability) +
		uint64(weights.Throughput)*uint64(features.throughput)
	return uint16(total / PolicyWeightScale)
}

func sortRankCandidates(candidates []rankCandidate) {
	// Canonical preferences are unique. The path comparison breaks any
	// remaining tie, so moving equal keys stably adds no information.
	slices.SortFunc(candidates, func(a, b rankCandidate) int {
		if a.effectiveScore != b.effectiveScore {
			return cmp.Compare(b.effectiveScore, a.effectiveScore)
		}
		if a.preference != b.preference {
			return cmp.Compare(a.preference, b.preference)
		}
		return compareBoundPath(a.path, b.path)
	})
}

func bestRankCandidate(candidates []rankCandidate, effective bool) rankCandidate {
	best := candidates[0]
	bestScore := best.rawScore
	if effective {
		bestScore = best.effectiveScore
	}
	for _, candidate := range candidates[1:] {
		score := candidate.rawScore
		if effective {
			score = candidate.effectiveScore
		}
		if score > bestScore || score == bestScore &&
			(candidate.preference < best.preference ||
				candidate.preference == best.preference && compareBoundPath(candidate.path, best.path) < 0) {
			best = candidate
			bestScore = score
		}
	}
	return best
}

func findRankCandidate(candidates []rankCandidate, path BoundPathRef) (rankCandidate, bool) {
	for _, candidate := range candidates {
		if candidate.path == path {
			return candidate, true
		}
	}
	return rankCandidate{}, false
}

func moveRankCandidateFirst(candidates []rankCandidate, path BoundPathRef) {
	for index := range candidates {
		if candidates[index].path != path {
			continue
		}
		candidate := candidates[index]
		copy(candidates[1:index+1], candidates[0:index])
		candidates[0] = candidate
		return
	}
}

func subtractBPS(value uint16, penalty uint16) uint16 {
	if penalty >= value {
		return 0
	}
	return value - penalty
}

func addBPS(left uint16, right uint16) uint16 {
	total := uint32(left) + uint32(right)
	if total > PolicyWeightScale {
		return PolicyWeightScale
	}
	return uint16(total)
}

const minimumHedgeDelayMS = 50

// OpeningHedgeDelayMS applies to the first comparison of two eligible directions. The ordinary
// calibration floor and the threshold for a measured delivery lead stay 50 ms.
const OpeningHedgeDelayMS = 10

func calibratedHedgeDelay(configured uint32, primaryP95 uint32) uint32 {
	result := configured
	if calibrated := primaryP95 / 2; calibrated > result {
		result = calibrated
	}
	if result < minimumHedgeDelayMS {
		return minimumHedgeDelayMS
	}
	if result > 2_000 {
		return 2_000
	}
	return result
}

func previousPlanApplies(input RankInput, prepared PreparedRankContext, plan RoutePlan) bool {
	return validateRoutePlanShape(plan) == nil && plan.GraphGeneration == prepared.graph.Generation &&
		plan.GraphSHA256 == prepared.graphSHA256 && plan.PolicySHA256 == prepared.policySHA256 &&
		plan.NetworkContextID == input.Network.OpaqueID && plan.MatchKey == input.Flow.MatchKey &&
		plan.ValidUntilUnixMS > input.NowUnixMS
}

// Validate each constraint once. Keep the per-flow sets separate so that a
// denial always wins when a path is present in both.
func validateFlowPaths(prepared *PreparedRankContext, paths []BoundPathRef, kind string) (map[pathIdentity]struct{}, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	seen := make(map[pathIdentity]struct{}, len(paths))
	for _, path := range paths {
		key := pathIdentityOf(path)
		if _, exists := prepared.graphPaths[key]; !exists || validateBoundPath(prepared.graph, path) != nil {
			return nil, fmt.Errorf("%w: FlowContext %s path differs from graph", ErrRankFence, kind)
		}
		if _, duplicate := seen[key]; duplicate {
			return nil, fmt.Errorf("%w: duplicate FlowContext %s path", ErrInvalidRankInput, kind)
		}
		seen[key] = struct{}{}
	}
	return seen, nil
}

func validRouteMatchKey(value RouteMatchKey) bool {
	if value.Kind != strings.TrimSpace(value.Kind) || value.Value != strings.TrimSpace(value.Value) ||
		len(value.Kind) > 64 || len(value.Value) > MaxRouteMatchTextBytes ||
		!utf8.ValidString(value.Kind) || !utf8.ValidString(value.Value) {
		return false
	}
	switch value.Kind {
	case "MATCH", RouteMatchKindColdOriginal:
		return value.Value == ""
	case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR", "IP-CIDR6":
		return value.Value != ""
	default:
		return false
	}
}

func validNetworkContext(value NetworkContext) bool {
	if value.StableUnderlaySHA256 != "" && !validSHA256(value.StableUnderlaySHA256) {
		return false
	}
	if value.Generation == 0 || value.OpaqueID == "" || value.OpaqueID != strings.TrimSpace(value.OpaqueID) ||
		len(value.OpaqueID) > 256 || !utf8.ValidString(value.OpaqueID) ||
		!validSHA256(value.ProfileContentSHA256) || !validSHA256(value.PolicySHA256) {
		return false
	}
	for _, character := range value.OpaqueID {
		if character < 0x21 || character > 0x7e {
			return false
		}
	}
	switch value.Transport {
	case NetworkTransportWiFi, NetworkTransportEthernet, NetworkTransportCellular, NetworkTransportOther:
		return true
	default:
		return false
	}
}

func validatePathHealth(prepared *PreparedRankContext, contextID string, nowUnixMS int64, health *PathHealth) error {
	if health.ContextID != contextID || health.LastObservedUnixMS < 0 || health.LastObservedUnixMS > nowUnixMS ||
		health.CircuitOpenUntilUnixMS < 0 || health.AvailabilityConfidenceBPS > PolicyWeightScale ||
		health.LossRateBPS > PolicyWeightScale || health.MeteredCostBPS > PolicyWeightScale ||
		health.ThroughputEWMABPS > MaxHealthThroughputBPS ||
		health.ProxySetupLatencyP50MS > 120_000 || health.ProxySetupSampleCount > 16 ||
		health.Initial64KiBWaitingP50MS > 30_000 || health.Initial64KiBSampleCount > health.ResponseStartSampleCount ||
		(health.Initial64KiBSampleCount == 0) != (health.Initial64KiBWaitingP50MS == 0) ||
		health.Initial512KiBWaitingP50MS > 30_000 || health.Initial512KiBSampleCount > health.Initial64KiBSampleCount ||
		(health.Initial512KiBSampleCount == 0) != (health.Initial512KiBWaitingP50MS == 0) ||
		health.ShortExchangeWaitingP50MS > 30_000 || health.ShortExchangeSampleCount > health.ResponseStartSampleCount ||
		(health.ShortExchangeSampleCount == 0) != (health.ShortExchangeWaitingP50MS == 0) ||
		health.ResponseStartWaitingP50MS > 120_000 || health.ResponseStartSampleCount > 16 ||
		(health.ResponseStartSampleCount == 0) != (health.ResponseStartWaitingP50MS == 0) ||
		(health.ProxySetupSampleCount == 0) != (health.ProxySetupLatencyP50MS == 0) ||
		health.ConnectLatencyP95MS > 0 && health.ConnectLatencyP50MS > health.ConnectLatencyP95MS {
		return fmt.Errorf("%w: PathHealth numeric or context fields are invalid", ErrInvalidRankInput)
	}
	switch health.State {
	case PathHealthUnknown, PathHealthWarming, PathHealthHealthy, PathHealthDegraded,
		PathHealthUnhealthy, PathHealthQuarantined:
	default:
		return fmt.Errorf("%w: PathHealth state is invalid", ErrInvalidRankInput)
	}
	if err := validateBoundPath(prepared.graph, health.Path); err != nil {
		return fmt.Errorf("%w: PathHealth path differs from graph", ErrRankFence)
	}
	if _, exists := prepared.graphPaths[pathIdentityOf(health.Path)]; !exists {
		return fmt.Errorf("%w: PathHealth path differs from graph", ErrRankFence)
	}
	return nil
}
