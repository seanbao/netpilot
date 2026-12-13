package routing

import (
	"fmt"
	"slices"
	"sort"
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
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].effectiveScore != candidates[j].effectiveScore {
			return candidates[i].effectiveScore > candidates[j].effectiveScore
		}
		if candidates[i].preference != candidates[j].preference {
			return candidates[i].preference < candidates[j].preference
		}
		return compareBoundPath(candidates[i].path, candidates[j].path) < 0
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

func validateFlowPathConstraints(prepared PreparedRankContext, flow FlowContext) error {
	seen := make(map[string]struct{}, len(flow.AllowedPaths)+len(flow.ForbiddenPaths))
	for _, path := range flow.AllowedPaths {
		if err := validateBoundPath(prepared.graph, path); err != nil {
			return fmt.Errorf("%w: FlowContext allowed path differs from graph", ErrRankFence)
		}
		identity := pathIdentityOf(path)
		if _, exists := prepared.graphPaths[identity]; !exists {
			return fmt.Errorf("%w: FlowContext allowed path differs from graph", ErrRankFence)
		}
		key := boundPathKey(path)
		if _, duplicate := seen["allow:"+key]; duplicate {
			return fmt.Errorf("%w: duplicate FlowContext allowed path", ErrInvalidRankInput)
		}
		seen["allow:"+key] = struct{}{}
	}
	for _, path := range flow.ForbiddenPaths {
		if err := validateBoundPath(prepared.graph, path); err != nil {
			return fmt.Errorf("%w: FlowContext forbidden path differs from graph", ErrRankFence)
		}
		if _, exists := prepared.graphPaths[pathIdentityOf(path)]; !exists {
			return fmt.Errorf("%w: FlowContext forbidden path differs from graph", ErrRankFence)
		}
		key := boundPathKey(path)
		if _, duplicate := seen["deny:"+key]; duplicate {
			return fmt.Errorf("%w: duplicate FlowContext forbidden path", ErrInvalidRankInput)
		}
		seen["deny:"+key] = struct{}{}
	}
	return nil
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

func validatePathHealth(prepared PreparedRankContext, contextID string, nowUnixMS int64, health PathHealth) error {
	if health.ContextID != contextID || health.LastObservedUnixMS < 0 || health.LastObservedUnixMS > nowUnixMS ||
		health.CircuitOpenUntilUnixMS < 0 || health.AvailabilityConfidenceBPS > PolicyWeightScale ||
		health.LossRateBPS > PolicyWeightScale || health.MeteredCostBPS > PolicyWeightScale ||
		health.ThroughputEWMABPS > MaxHealthThroughputBPS ||
		health.ProxySetupLatencyP50MS > 120_000 || health.ProxySetupSampleCount > 16 ||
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

func pathSet(paths []BoundPathRef) map[pathIdentity]struct{} {
	result := make(map[pathIdentity]struct{}, len(paths))
	for _, path := range paths {
		result[pathIdentityOf(path)] = struct{}{}
	}
	return result
}
