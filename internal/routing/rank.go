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
	untried        bool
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
	var members []BoundPathRef
	if original := input.ColdOriginalPath; original != nil && original.Type == PathTypeProxyGroup {
		for _, root := range input.Prepared.graph.Roots {
			if root.Path == *original {
				members = root.Members
				break
			}
		}
	}
	return rank(input, nil, members, "", nil)
}

func rank(input RankInput, receipt *speedPriorDecision, originalGroup []BoundPathRef, fallbackProtocol TargetProtocol, short *BoundPathRef) (RoutePlan, error) {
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
	// Keep a recently failed scoped target as a serial fallback. Rank the
	// remaining paths normally, including hysteresis and transfer preferences.
	var fallbackOnly []BoundPathRef
	if prepared.scopedNative {
		preferred := eligible[:0]
		for _, path := range eligible {
			h := validated.healthByPath[pathIdentityOf(path)]
			if h.State == PathHealthDegraded && h.ConsecutiveFailures > 0 {
				fallbackOnly = append(fallbackOnly, path)
			} else {
				preferred = append(preferred, path)
			}
		}
		if len(preferred) > 0 {
			eligible = preferred
		} else {
			eligible, fallbackOnly = fallbackOnly, nil
		}
	}
	features := normalizeRankFeaturesWithHealth(eligible, validated.healthByPath, input.Network.Metered)
	speed := applySpeedPriorFeatures(input, validated, eligible, features)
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
			untried:        health.EvidenceCount == 0 && health.ConsecutiveFailures == 0 && (health.State == "" || health.State == PathHealthUnknown),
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
	preferColdGroupBackups(candidates, originalGroup, input.ColdOriginalPath)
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
	// The original rule is a cold preference within the filtered candidates.
	// Apply it before deriving primary, secondary, delay and confidence so the
	// entire decision remains one deterministic Rank result.
	if input.ColdOriginalPath != nil && (speed.tier == "" || candidates[0].path != speed.winner) {
		if _, eligible := findRankCandidate(candidates, *input.ColdOriginalPath); eligible {
			moveRankCandidateFirst(candidates, *input.ColdOriginalPath)
			reason = RoutePlanReasonOriginalPreferred
		}
	}

	collectionPreferred := preferTransferCollectionBaseline(input, validated, candidates)
	if collectionPreferred {
		reason = RoutePlanReasonTransferCollection
		if input.TransferCollectionPreference.TrialEnded {
			reason = RoutePlanReasonTransferTrialEnded
		}
	}
	trialPreferred := preferTransferTrialBaseline(input, validated, candidates)
	if trialPreferred {
		reason = RoutePlanReasonTransferTrial
	}
	transferReason := transferPreference(input, validated, candidates)
	transferBaselineRetained := false
	var retainedByConsistencyUntil int64
	if transferReason != "" {
		moveRankCandidateFirst(candidates, input.TransferComparison.Candidate)
		reason = transferReason
	} else {
		transferBaselineRetained, retainedByConsistencyUntil = retainUnimprovedTransferBaseline(input, validated, candidates)
		if retainedByConsistencyUntil > 0 {
			reason = RoutePlanReasonTransferConsistency
		} else if transferBaselineRetained {
			reason = RoutePlanReasonTransferBaselineRetained
			c := input.TransferComparison
			if receipt != nil && c.RetentionBaseline == c.Baseline && c.BaselineLowerBPS <= c.BaselineUpperBPS &&
				c.CandidateUpperBPS >= c.CandidateLowerBPS && TransferRateDecisive(c.BaselineLowerBPS, c.CandidateUpperBPS, policy, c.RequestedDestinationRelation) {
				reverse := *c
				reverse.Baseline, reverse.Candidate = c.Candidate, c.Baseline
				reverse.BaselineUpperBPS, reverse.CandidateLowerBPS = c.CandidateUpperBPS, c.BaselineLowerBPS
				reverseInput := input
				reverseInput.TransferComparison = &reverse
				speed.decisiveLiveBaseline = transferChallengerEligible(reverseInput, validated, candidates)
			}
		}
	}
	// A spent one-shot offer may change only the first hop of a natural
	// connection, after normal hard filters. Availability loss and established
	// transfer evidence always take precedence over measuring a new branch.
	if short != nil && input.ColdOriginalPath == nil && speed.tier == "" && speed.raceStrongExactUntil <= input.NowUnixMS && input.TransferComparison == nil &&
		input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil {
		if _, eligible := findRankCandidate(candidates, *short); eligible &&
			transferPathHasNoAvailabilityLoss(validated.healthByPath[pathIdentityOf(*short)], validated, input.NowUnixMS) &&
			transferPathHasNoAvailabilityLoss(validated.healthByPath[pathIdentityOf(candidates[0].path)], validated, input.NowUnixMS) {
			moveRankCandidateFirst(candidates, *short)
			reason = RoutePlanReasonShortExploration
		}
	}
	// A parallel handshake measures latency and can undo the chosen bulk
	// route. Preserve ordered pre-business fallback without racing the choice.
	canHedge := reason != RoutePlanReasonShortExploration && reason != RoutePlanReasonTransferConsistency &&
		policy.MaxParallelAttempts > 1 && policy.FallbackPermissions.AllowHedge
	exploreDirect := false
	if fallbackProtocol != "" && input.TransferComparison == nil && input.TransferTrialPreference == nil &&
		speed.raceStrongExactUntil <= input.NowUnixMS {
		switch {
		case fallbackProtocol == TargetTCP && canHedge:
			exploreDirect = includeUntriedDirect(candidates, 1)
		case fallbackProtocol == TargetTCP || fallbackProtocol == TargetUDP:
			// Serial TCP and UDP have three attempts. Keep the first backup
			// and give the untried authorized direction the final slot.
			includeUntriedDirect(candidates, 2)
		}
	}
	limit := min(len(candidates)+len(fallbackOnly), MaxRoutePlanCandidates)
	ordered := make([]BoundPathRef, 0, limit)
	for i := range min(limit, len(candidates)) {
		ordered = append(ordered, candidates[i].path)
	}
	ordered = append(ordered, fallbackOnly[:limit-len(ordered)]...)
	primary := ordered[0]
	var secondary *BoundPathRef
	hedgeDelay := uint32(0)
	if canHedge && len(candidates) > 1 {
		value := ordered[1]
		secondary = &value
		hedgeDelay = calibratedHedgeDelay(policy.HedgeDelayMS, candidates[0].primaryP95MS)
		if exploreDirect {
			// A comparison of an unknown direction needs a chance to start before
			// a healthy proxy returns. Normal hedging resumes once DIRECT is known.
			hedgeDelay = minimumHedgeDelayMS
		}
	}
	deltaMS := int64(policy.PlanTTLSeconds) * 1_000
	if input.NowUnixMS > math.MaxInt64-deltaMS {
		return RoutePlan{}, fmt.Errorf("%w: valid-until overflows", ErrInvalidRankInput)
	}
	validUntil := input.NowUnixMS + deltaMS
	if speed.tier != "" {
		validUntil = min(validUntil, speed.until)
	}
	if collectionPreferred {
		validUntil = min(validUntil, input.TransferCollectionPreference.ValidUntilUnixMS)
	}
	if trialPreferred {
		validUntil = min(validUntil, input.TransferTrialPreference.ValidUntilUnixMS)
	}
	if retainedByConsistencyUntil > 0 {
		validUntil = min(validUntil, retainedByConsistencyUntil)
	} else if transferReason == RoutePlanReasonTransferConsistency {
		validUntil = min(validUntil, input.TransferComparison.TypicalRatesUntilUnixMS)
	}
	if transferReason != "" || transferBaselineRetained {
		validUntil = min(validUntil, input.TransferComparison.ValidUntilUnixMS)
		if validated.prepared.scopedNative {
			for _, previous := range input.TransferComparison.ArchivedBounds {
				if previous.ValidUntilUnixMS > input.NowUnixMS {
					validUntil = min(validUntil, previous.ValidUntilUnixMS)
				}
			}
		}
	}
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
		EligibleCandidateCount: uint16(len(candidates) + len(fallbackOnly)),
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
	if receipt != nil {
		*receipt = speed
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
	if err := validateTargetTransferComparison(input, *prepared); err != nil {
		return rankValidation{}, err
	}
	if err := validateTransferTrialPreference(input, *prepared); err != nil {
		return rankValidation{}, err
	}
	if err := validateTransferCollectionPreference(input, *prepared); err != nil {
		return rankValidation{}, err
	}
	if input.ColdOriginalPath != nil {
		if prepared.policy.AdaptiveScope != AdaptiveScopeAllRules || input.PreviousRoutePlan != nil ||
			input.Flow.MatchKey != (RouteMatchKey{Kind: RouteMatchKindColdOriginal}) {
			return rankValidation{}, fmt.Errorf("%w: original preference requires all-rules cold context", ErrInvalidRankInput)
		}
		if err := validateBoundPath(prepared.graph, *input.ColdOriginalPath); err != nil {
			return rankValidation{}, err
		}
		if _, exists := prepared.graphPaths[pathIdentityOf(*input.ColdOriginalPath)]; !exists {
			return rankValidation{}, fmt.Errorf("%w: original path is outside graph", ErrRankFence)
		}
	} else if input.Flow.MatchKey.Kind == RouteMatchKindColdOriginal {
		return rankValidation{}, fmt.Errorf("%w: cold key requires an original path", ErrInvalidRankInput)
	}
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
	if !input.Network.IPv4Available && !input.Network.IPv6Available {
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
		// Destination address family and proxy transport address family can
		// differ. Only DIRECT requires that family on the physical underlay.
		// A proxy remains an unverified candidate until its normal bounded
		// attempt; this does not assert support at its remote endpoint.
		if path.Type == PathTypeDirect && (input.Flow.RequireIPv4 && !input.Network.IPv4Available ||
			input.Flow.RequireIPv6 && !input.Network.IPv6Available) {
			continue
		}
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
