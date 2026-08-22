package routing

import (
	"fmt"
	"math"
	"reflect"
)

type rankCandidate struct {
	availability   uint16
	effectiveScore uint16
	evidence       bool
	path           BoundPathRef
	preference     int
	primaryP95MS   uint32
	rawScore       uint16
}

type normalizedFeatures struct {
	availability   uint16
	connectLatency uint16
	jitterLoss     uint16
	meteredCost    uint16
	stability      uint16
	throughput     uint16
}

type rankValidation struct {
	healthByPath map[pathIdentity]PathHealth
	prepared     *PreparedRankContext
}

// Rank is the only production adaptive-routing decision function. Every
// preset, custom policy, fixed path, and candidate overlay reaches this exact
// hard-filter -> health -> normalize -> score -> stable order -> hysteresis ->
// fallback pipeline through CanonicalPolicySpec.
func Rank(input RankInput) (RoutePlan, error) {
	validated, err := validateRankInput(input)
	if err != nil {
		return RoutePlan{}, err
	}
	prepared := validated.prepared
	policy := prepared.policy
	eligible, err := eligibleRankPaths(input, *prepared, validated.healthByPath)
	if err != nil {
		return RoutePlan{}, err
	}
	features := normalizeRankFeaturesWithHealth(eligible, validated.healthByPath, input.Network.Metered)
	candidates := make([]rankCandidate, len(eligible))
	for index, path := range eligible {
		identity := pathIdentityOf(path)
		health := validated.healthByPath[identity]
		raw := weightedFeatureScore(policy.Weights, features[index])
		candidates[index] = rankCandidate{
			availability:   health.AvailabilityConfidenceBPS,
			effectiveScore: raw,
			evidence:       health.EvidenceCount > 0,
			path:           path,
			preference:     prepared.preference[identity],
			primaryP95MS:   health.ConnectLatencyP95MS,
			rawScore:       raw,
		}
	}

	previousIndex := -1
	if input.PreviousRoutePlan != nil && previousPlanApplies(input, *prepared, *input.PreviousRoutePlan) {
		for index := range candidates {
			if candidates[index].path == input.PreviousRoutePlan.Primary {
				previousIndex = index
				break
			}
		}
	}
	rawBest := bestRankCandidate(candidates, false)
	if previousIndex >= 0 {
		for index := range candidates {
			if index == previousIndex {
				continue
			}
			candidates[index].effectiveScore = subtractBPS(
				candidates[index].effectiveScore,
				policy.SwitchPenaltyBPS,
			)
		}
	}
	sortRankCandidates(candidates)
	reason := RoutePlanReasonWeightedScore
	if len(candidates) == 1 {
		if len(policy.AllowedPaths) == 1 {
			reason = RoutePlanReasonFixedPath
		} else {
			reason = RoutePlanReasonOnlyEligible
		}
	} else if candidates[0].rawScore == candidates[1].rawScore {
		reason = RoutePlanReasonPreferenceTieBreak
	}
	if previousIndex >= 0 {
		previous := input.PreviousRoutePlan.Primary
		previousCandidate, previousFound := findRankCandidate(candidates, previous)
		if previousFound && rawBest.path != previous {
			threshold := addBPS(policy.HysteresisBPS, policy.SwitchPenaltyBPS)
			if rawBest.rawScore <= addBPS(previousCandidate.rawScore, threshold) {
				moveRankCandidateFirst(candidates, previous)
				reason = RoutePlanReasonPreviousHysteresis
			} else if candidates[0].path == previous {
				reason = RoutePlanReasonPreviousHysteresis
			}
		} else if previousFound && candidates[0].path == previous && rawBest.path != previous {
			reason = RoutePlanReasonPreviousHysteresis
		}
	}

	orderedCount := min(len(candidates), MaxRoutePlanCandidates)
	ordered := make([]BoundPathRef, orderedCount)
	for index := 0; index < orderedCount; index++ {
		ordered[index] = candidates[index].path
	}
	primary := ordered[0]
	var secondary *BoundPathRef
	hedgeDelay := uint32(0)
	if policy.MaxParallelAttempts > 1 && policy.FallbackPermissions.AllowHedge && len(ordered) > 1 {
		value := ordered[1]
		secondary = &value
		hedgeDelay = calibratedHedgeDelay(policy.HedgeDelayMS, candidates[0].primaryP95MS)
	}
	deltaMS := int64(policy.PlanTTLSeconds) * 1_000
	if input.NowUnixMS > math.MaxInt64-deltaMS {
		return RoutePlan{}, fmt.Errorf("%w: valid-until overflows", ErrInvalidRankInput)
	}
	validUntil := input.NowUnixMS + deltaMS
	if input.Health.ValidUntilUnixMS > 0 {
		validUntil = min(validUntil, input.Health.ValidUntilUnixMS)
	}
	// Refresh when evidence or an open circuit that changed the candidate set
	// expires; the next ranking still applies every authorization constraint.
	for _, health := range validated.healthByPath {
		if health.EvidenceCount > 0 {
			validUntil = min(validUntil, saturatedAddInt64(health.LastObservedUnixMS, deltaMS))
		}
		if health.CircuitOpenUntilUnixMS > input.NowUnixMS {
			validUntil = min(validUntil, health.CircuitOpenUntilUnixMS)
		}
	}
	confidence := uint16(0)
	if candidates[0].evidence {
		confidence = candidates[0].availability
	}
	plan := RoutePlan{
		ConfidenceBPS:          confidence,
		EligibleCandidateCount: uint16(len(candidates)),
		Generation:             input.PlanGeneration,
		GraphGeneration:        prepared.graph.Generation,
		GraphSHA256:            prepared.graphSHA256,
		HedgeDelayMS:           hedgeDelay,
		MatchKey:               input.Flow.MatchKey,
		NetworkContextID:       input.Network.OpaqueID,
		OrderedCandidates:      ordered,
		PolicySHA256:           prepared.policySHA256,
		Primary:                primary,
		ReasonCode:             reason,
		SchemaVersion:          RoutePlanSchemaVersion,
		Secondary:              secondary,
		ValidUntilUnixMS:       validUntil,
	}
	if err := validateRoutePlanShape(plan); err != nil {
		return RoutePlan{}, err
	}
	return plan, nil
}

func ValidateRoutePlan(input RankInput, plan RoutePlan) error {
	validated, err := validateRankInput(input)
	if err != nil {
		return err
	}
	if err := validateRoutePlanShape(plan); err != nil {
		return err
	}
	prepared := validated.prepared
	if plan.Generation != input.PlanGeneration || plan.GraphGeneration != prepared.graph.Generation ||
		plan.GraphSHA256 != prepared.graphSHA256 || plan.PolicySHA256 != prepared.policySHA256 ||
		plan.NetworkContextID != input.Network.OpaqueID || plan.MatchKey != input.Flow.MatchKey {
		return fmt.Errorf("%w: RoutePlan identity differs from Rank input", ErrRankFence)
	}
	for _, path := range plan.OrderedCandidates {
		if err := validateBoundPath(prepared.graph, path); err != nil {
			return err
		}
		if _, exists := prepared.graphPaths[pathIdentityOf(path)]; !exists {
			return fmt.Errorf("%w: RoutePlan path is outside graph", ErrRankFence)
		}
	}
	if plan.ValidUntilUnixMS <= input.NowUnixMS {
		return fmt.Errorf("%w: RoutePlan is expired", ErrInvalidRoutePlan)
	}
	expected, err := Rank(input)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expected, plan) {
		return fmt.Errorf("%w: RoutePlan differs from deterministic Rank output", ErrInvalidRoutePlan)
	}
	return nil
}

func validateRankInput(input RankInput) (rankValidation, error) {
	if input.NowUnixMS <= 0 || input.PlanGeneration == 0 {
		return rankValidation{}, fmt.Errorf("%w: time or generation is invalid", ErrInvalidRankInput)
	}
	if err := validatePreparedRankContext(input.Prepared); err != nil {
		return rankValidation{}, err
	}
	prepared := &input.Prepared
	if !validRouteMatchKey(input.Flow.MatchKey) || len(input.Flow.AllowedPaths) > MaxPolicyPaths ||
		len(input.Flow.ForbiddenPaths) > MaxPolicyPaths {
		return rankValidation{}, fmt.Errorf("%w: FlowContext is invalid", ErrInvalidRankInput)
	}
	if err := validateFlowPathConstraints(*prepared, input.Flow); err != nil {
		return rankValidation{}, err
	}
	if !validNetworkContext(input.Network) {
		return rankValidation{}, fmt.Errorf("%w: NetworkContext is invalid", ErrInvalidRankInput)
	}
	if input.Network.ProfileContentSHA256 != prepared.graph.ProfileIdentity.ContentSHA256 ||
		input.Network.PolicySHA256 != prepared.policySHA256 {
		return rankValidation{}, fmt.Errorf("%w: NetworkContext differs from Profile or policy", ErrRankFence)
	}
	if input.Health.ContextID != input.Network.OpaqueID || input.Health.ObservedAtUnixMS < 0 ||
		input.Health.ObservedAtUnixMS > input.NowUnixMS || len(input.Health.Paths) > MaxPolicyPaths ||
		input.Health.ValidUntilUnixMS < 0 || input.Health.ValidUntilUnixMS > 0 && input.Health.ValidUntilUnixMS <= input.NowUnixMS {
		return rankValidation{}, fmt.Errorf("%w: PathHealthSnapshot context is invalid", ErrRankFence)
	}
	healthByPath := make(map[pathIdentity]PathHealth, len(input.Health.Paths))
	for _, health := range input.Health.Paths {
		if err := validatePathHealth(*prepared, input.Network.OpaqueID, input.NowUnixMS, health); err != nil {
			return rankValidation{}, err
		}
		key := pathIdentityOf(health.Path)
		if _, duplicate := healthByPath[key]; duplicate {
			return rankValidation{}, fmt.Errorf("%w: duplicate PathHealth", ErrInvalidRankInput)
		}
		// Retained diagnostic history is not indefinitely current evidence.
		if health.EvidenceCount > 0 && input.NowUnixMS-health.LastObservedUnixMS >= int64(prepared.policy.PlanTTLSeconds)*1_000 {
			health = PathHealth{Path: health.Path, ContextID: health.ContextID, State: PathHealthUnknown}
		}
		healthByPath[key] = health
	}
	return rankValidation{healthByPath: healthByPath, prepared: prepared}, nil
}

func eligibleRankPaths(
	input RankInput,
	prepared PreparedRankContext,
	healthByPath map[pathIdentity]PathHealth,
) ([]BoundPathRef, error) {
	if input.Flow.RequireIPv4 && !input.Network.IPv4Available ||
		input.Flow.RequireIPv6 && !input.Network.IPv6Available ||
		!input.Network.IPv4Available && !input.Network.IPv6Available {
		return nil, ErrNoEligiblePath
	}
	flowAllowed := pathSet(input.Flow.AllowedPaths)
	forbidden := make(map[pathIdentity]struct{}, len(prepared.forbidden)+len(input.Flow.ForbiddenPaths))
	for key := range prepared.forbidden {
		forbidden[key] = struct{}{}
	}
	for key := range pathSet(input.Flow.ForbiddenPaths) {
		forbidden[key] = struct{}{}
	}
	eligible := make([]BoundPathRef, 0, len(prepared.allowed))
	for _, path := range prepared.allowed {
		key := pathIdentityOf(path)
		if len(flowAllowed) > 0 {
			if _, allowed := flowAllowed[key]; !allowed {
				continue
			}
		}
		if _, denied := forbidden[key]; denied {
			continue
		}
		health, observed := healthByPath[key]
		if observed {
			if health.State == PathHealthUnhealthy || health.State == PathHealthQuarantined ||
				health.CircuitOpenUntilUnixMS > input.NowUnixMS ||
				health.EvidenceCount > 0 && health.AvailabilityConfidenceBPS < prepared.policy.MinimumHealthBPS {
				continue
			}
		}
		eligible = append(eligible, path)
	}
	if len(eligible) == 0 {
		return nil, ErrNoEligiblePath
	}
	return eligible, nil
}
