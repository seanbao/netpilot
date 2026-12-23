package routing

import (
	"fmt"
	"math"
	"reflect"
	"slices"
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

// Index the already validated snapshot for the duration of this Rank
// call. One large PathHealth copy per map entry would be individually
// heap-allocated. No pointer is retained by the plan or prepared policy.
type rankHealthIndex map[pathIdentity]*PathHealth

func (h rankHealthIndex) lookup(key pathIdentity) (PathHealth, bool) {
	if p := h[key]; p != nil {
		return *p, true
	}
	return PathHealth{}, false
}

func (h rankHealthIndex) get(key pathIdentity) PathHealth {
	v, _ := h.lookup(key)
	return v
}

// The two flow filters and current health rows belong to one decision only.
// Prepared policy state may be shared by concurrent connections.
type rankValidation struct {
	flowAllowed, flowForbidden map[pathIdentity]struct{}
	healthByPath               rankHealthIndex
	prepared                   *PreparedRankContext
}

// Rank is the only production adaptive-routing decision function. Every
// preset, custom policy, fixed path, and candidate overlay reaches this exact
// hard-filter -> health -> normalize -> score -> stable order -> hysteresis ->
// fallback pipeline through CanonicalPolicySpec.
func Rank(input RankInput) (RoutePlan, error) {
	validated, err := validateRankInput(&input)
	if err != nil {
		return RoutePlan{}, err
	}
	return validated.plan(input)
}

// Both ordinary ranking and plan verification use the same cold group membership.
func (validated rankValidation) plan(input RankInput) (RoutePlan, error) {
	var members []BoundPathRef
	if original := input.ColdOriginalPath; original != nil && original.Type == PathTypeProxyGroup {
		for _, root := range input.Prepared.graph.Roots {
			if root.Path == *original {
				members = root.Members
				break
			}
		}
	}
	return validated.decide(input, nil, scopedRankOptions{originalGroup: members})
}

func rank(input RankInput, receipt *speedPriorDecision, opts scopedRankOptions) (RoutePlan, error) {
	validated, err := validateRankInput(&input)
	if err != nil {
		return RoutePlan{}, err
	}
	return validated.decide(input, receipt, opts)
}

// Without measurements or speed priors only metered cost can vary.
// If the filters removed nothing, start with the validated preference
// order. Skip sorting only if those actual scores still agree with it.
// Previous-plan penalties and all later decisions use the complete set.
func (validated rankValidation) scoreCandidates(input *RankInput, eligible []BoundPathRef, candidates []rankCandidate, opts scopedRankOptions) (speedPriorDecision, bool) {
	prepared := validated.prepared
	policy := &prepared.policy
	if len(validated.healthByPath) == 0 && len(input.SpeedPriors) == 0 && len(eligible) == len(policy.PreferenceOrder) {
		base := unobservedRankFeatures()
		ordered := true
		for i, path := range policy.PreferenceOrder {
			base.meteredCost = meteredCostFeature(path, PathHealth{}, false, input.Network.Metered)
			raw := weightedFeatureScore(policy.Weights, base)
			if i > 0 && candidates[i-1].rawScore < raw {
				ordered = false
			}
			candidates[i] = rankCandidate{path: path, preference: i, rawScore: raw, effectiveScore: raw, untried: true}
		}
		return speedPriorDecision{}, ordered
	}
	features := normalizeWithArrival(eligible, validated.healthByPath, input.Network.Metered, opts)
	tie := opts.tie
	if tie != nil && tie.against != nil {
		validated.neutralizeUnpairedSetup(eligible, features, tie)
	}
	speed := applySpeedPriorFeatures(*input, validated, eligible, features)

	weights := policy.Weights
	if opts.protocol == TargetTCP && opts.assessment != nil && input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil && input.TransferComparison == nil && len(input.SpeedPriors) == 0 {
		weights = opts.assessment.weights(weights)
	}
	var health PathHealth
	for index, path := range eligible {
		identity := pathIdentityOf(path)
		if len(validated.healthByPath) != 0 {
			health = validated.healthByPath.get(identity)
		}
		raw := weightedFeatureScore(weights, features[index])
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

	return speed, false
}

func (validated rankValidation) decide(input RankInput, receipt *speedPriorDecision, opts scopedRankOptions) (RoutePlan, error) {
	prepared := validated.prepared
	policy := prepared.policy
	eligible, err := validated.eligibleRankPaths(&input)
	if err != nil {
		return RoutePlan{}, err
	}
	// Keep a recently failed scoped target as a serial fallback. Rank the
	// remaining paths normally, including hysteresis and transfer preferences.
	var fallbackOnly []BoundPathRef
	if prepared.scopedNative && len(validated.healthByPath) != 0 {
		preferred := eligible[:0]
		for _, path := range eligible {
			h := validated.healthByPath.get(pathIdentityOf(path))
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
	// A native window has at most eight members. Keep its scratch space
	// local to the call. Larger policy decisions still score every path.
	var window [MaxRoutePlanCandidates]rankCandidate
	var candidates []rankCandidate
	if len(eligible) <= len(window) {
		candidates = window[:len(eligible)]
	} else {
		candidates = make([]rankCandidate, len(eligible))
	}
	speed, orderedByPreference := validated.scoreCandidates(&input, eligible, candidates, opts)
	previousIndex := -1
	if input.PreviousRoutePlan != nil && previousPlanApplies(input, *prepared, *input.PreviousRoutePlan) {
		for index := range candidates {
			if candidates[index].path == input.PreviousRoutePlan.Primary {
				previousIndex = index
				break
			}
		}
	}
	var rawBest rankCandidate
	if previousIndex >= 0 {
		rawBest = bestRankCandidate(candidates, false)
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
	if !orderedByPreference || previousIndex >= 0 {
		sortRankCandidates(candidates)
	}
	preferColdGroupBackups(candidates, opts.originalGroup, input.ColdOriginalPath)
	reason := RoutePlanReasonWeightedScore
	if len(candidates) == 1 {
		if len(policy.AllowedPaths) == 1 {
			reason = RoutePlanReasonFixedPath
		} else {
			reason = RoutePlanReasonOnlyEligible
		}
	} else if candidates[0].rawScore == candidates[1].rawScore {
		reason = RoutePlanReasonPreferenceTieBreak
		if opts.tie != nil && previousIndex < 0 && speed.tier == "" &&
			input.TransferComparison == nil && input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil {
			if !validated.preferMeasuredTie(candidates, opts.tie, input.NowUnixMS) && opts.tie.against != nil {
				// Decline the optional rerank. Keep the original plan rather
				// than crediting a different pair's tie to this trial.
				return RoutePlan{}, ErrRankFence
			}
		}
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
	// Reopening a database can also recover passive availability, without
	// the original I/O timings. Preserve it and any independently ranked third
	// winner. History orders only this admitted pair, never supplies health.
	if pair := opts.interaction; pair != nil && (candidates[0].path == *pair.against || candidates[0].path == pair.path) {
		_, a := findRankCandidate(candidates, *pair.against)
		_, b := findRankCandidate(candidates, pair.path)
		original := validated.healthByPath.get(pathIdentityOf(*pair.against))
		winner := validated.healthByPath.get(pathIdentityOf(pair.path))
		if a && b && transferPathHasNoAvailabilityLoss(winner, validated, input.NowUnixMS) &&
			transferPathHasNoAvailabilityLoss(original, validated, input.NowUnixMS) &&
			!transferAvailabilityLower(winner, original) && !measuredDeliveryLead(original, winner) {
			moveRankCandidateFirst(candidates, *pair.against)
			moveRankCandidateFirst(candidates, pair.path)
			reason = RoutePlanReasonInteractionHistory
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
	// Related sites and old transfers influence ordinary scores but cannot
	// forbid the target's own measurement. Use the same protection horizon
	// for an exact, decisive comparison in the serial and TLS lanes.
	if short := opts.short; short != nil && input.ColdOriginalPath == nil && speed.raceStrongExactUntil <= input.NowUnixMS && input.TransferComparison == nil &&
		input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil {
		// The last slow socket of a burst can publish another offer
		// after a peer earned its third reply. Once ordinary scoring
		// chooses a different measured path, let that path establish
		// its own demand. A tie or historical hint alone cannot veto a trial.
		inPair := true
		if from := short.source; from != nil && *from != candidates[0].path {
			winner := validated.healthByPath.get(pathIdentityOf(candidates[0].path))
			inPair = !winner.hasResponseStartTiming()
		}
		// A previous paid comparison can retain a prompt reply only in
		// its original pair. Both paths must still be eligible.
		if against := short.against; against != nil {
			_, ok := findRankCandidate(candidates, *against)
			inPair = ok && (candidates[0].path == *against || candidates[0].path == short.path)
		}
		if short.timeoutAt > 0 {
			// An isolated timeout remains a fallback, even for scoring.
			// Only a paid serial review can bring that exact path forward,
			// retaining the healthy serving path as the first fallback.
			// A filtered, quarantined or repeatedly failing path is absent.
			leader := validated.healthByPath.get(pathIdentityOf(candidates[0].path))
			other := validated.healthByPath.get(pathIdentityOf(short.path))
			if i := slices.Index(fallbackOnly, short.path); i >= 0 && short.source != nil && candidates[0].path == *short.source &&
				leader.hasResponseStartTiming() && transferPathHasNoAvailabilityLoss(leader, validated, input.NowUnixMS) &&
				other.AllowsTimeoutReview(short.timeoutAt, input.NowUnixMS) {
				fallbackOnly = slices.Delete(fallbackOnly, i, i+1)
				candidates = append(candidates, rankCandidate{path: short.path})
				moveRankCandidateFirst(candidates, short.path)
				reason = RoutePlanReasonShortExploration
			}
		} else if _, eligible := findRankCandidate(candidates, short.path); inPair && eligible &&
			transferPathHasNoAvailabilityLoss(validated.healthByPath.get(pathIdentityOf(short.path)), validated, input.NowUnixMS) &&
			transferPathHasNoAvailabilityLoss(validated.healthByPath.get(pathIdentityOf(candidates[0].path)), validated, input.NowUnixMS) {
			moveRankCandidateFirst(candidates, short.path)
			reason = RoutePlanReasonShortExploration
			if short.against != nil {
				reason = RoutePlanReasonPostHelloReply
			}
		}
	}
	// A parallel handshake measures latency and can undo the chosen bulk
	// route. Preserve ordered pre-business fallback without racing the choice.
	canHedge := reason != RoutePlanReasonShortExploration && reason != RoutePlanReasonPostHelloReply && reason != RoutePlanReasonTransferConsistency &&
		policy.MaxParallelAttempts > 1 && policy.FallbackPermissions.AllowHedge
	exploreDirection := false
	fallbackProtocol, challengers := opts.protocol, opts.challengers
	if fallbackProtocol != "" && input.TransferComparison == nil && input.TransferTrialPreference == nil &&
		speed.raceStrongExactUntil <= input.NowUnixMS {
		switch {
		case reason == RoutePlanReasonInteractionHistory:
			// Verify the exact pair on a safe handshake. Even a consistent
			// history must allow a recovered original to respond.
			exploreDirection = canHedge
		case fallbackProtocol == TargetTCP && canHedge:
			if len(challengers) > 0 && input.TransferCollectionPreference == nil {
				// Keep an unmeasured DIRECT in the three-attempt prefix when
				// a sibling is invited to the second handshake. A measured
				// DIRECT or a new primary uses the ordinary order.
				if slices.Contains(opts.originalGroup, challengers[0]) {
					exploreDirection = opts.crossGroup && candidates[0].path.Type == PathTypeDirect || includeUntriedDirect(candidates, 1)
					if !exploreDirection {
						break
					}
				}
				// Challenge the normal winner one at a time, never promote a
				// standby to primary or displace a failed path into the race.
				for _, path := range challengers {
					if path != candidates[0].path && transferPathHasNoAvailabilityLoss(validated.healthByPath.get(pathIdentityOf(path)), validated, input.NowUnixMS) {
						if _, ok := findRankCandidate(candidates, path); ok {
							moveRankCandidateFirst(candidates[1:], path)
							exploreDirection = true
							break
						}
					}
				}
			} else if input.ColdOriginalPath != nil && input.ColdOriginalPath.Type == PathTypeDirect && candidates[0].path == *input.ColdOriginalPath {
				// Compare the original DIRECT with its backup at cold start.
				// A learned DIRECT winner on a proxy rule must not cause
				// every unmeasured proxy to get the shorter stagger.
				exploreDirection = len(candidates) > 1 && candidates[1].untried
			} else {
				exploreDirection = includeUntriedDirect(candidates, 1)
			}
		case fallbackProtocol == TargetUDP && input.ColdOriginalPath != nil &&
			input.ColdOriginalPath.Type == PathTypeDirect && candidates[0].path == *input.ColdOriginalPath:
			// The serial budget may exclude the group's default merely because
			// its opaque path hash sorts last. Break only an unmeasured tie,
			// preserving DIRECT, learned order and the remaining fallback slot.
			if len(challengers) == 1 && len(candidates) > 2 && speed.tier == "" &&
				input.TransferCollectionPreference == nil && candidates[1].untried {
				if c, ok := findRankCandidate(candidates[1:], challengers[0]); ok && c.untried &&
					c.rawScore == candidates[1].rawScore && c.effectiveScore == candidates[1].effectiveScore {
					moveRankCandidateFirst(candidates[1:], c.path)
				}
			}
		case reason == RoutePlanReasonShortExploration && opts.short != nil && len(opts.short.quiet) > 0:
			// Keep the paid comparison first. On pre-business failure, try
			// an eligible sibling before the sockets that already waited.
			// Preserve the order inside both sets and the ordinary attempt
			// limit. A failed or quarantined path cannot move into this set.
			next := 1
			for i := 1; i < len(candidates); i++ {
				if !slices.Contains(opts.short.quiet, candidates[i].path) {
					moveRankCandidateFirst(candidates[next:i+1], candidates[i].path)
					next++
				}
			}
		case fallbackProtocol == TargetTCP || fallbackProtocol == TargetUDP:
			// With a known Initial, a silent first relay already costs a
			// full timeout. On an unmeasured tie prefer direction diversity
			// for the next serial attempt. Ordinary UDP, measured backups
			// and explicit rules retain their established order.
			if opts.quicOpening && input.ColdOriginalPath != nil && candidates[0].path == *input.ColdOriginalPath &&
				input.TransferCollectionPreference == nil && speed.tier == "" && preferUntriedQUICDirection(candidates) {
				break
			}
			includeUntriedDirect(candidates, 2)
		}
	}
	// Retain the proof and its lifetime only when it changed the actual
	// order. No hint may change the chosen primary or the hedge budget.
	if speed.recheckOnly && !preferColdSpeedRecheck(candidates, opts, canHedge, speed.winner) {
		speed = speedPriorDecision{}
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
		if exploreDirection {
			// Let the unmeasured path start before the primary returns.
			// Once measured it gets the normal calibrated delay.
			hedgeDelay = minimumHedgeDelayMS
			if opts.fastOpening && fallbackProtocol == TargetTCP && input.ColdOriginalPath != nil &&
				reason == RoutePlanReasonOriginalPreferred && speed.tier == "" && !speed.recheckOnly &&
				input.TransferCollectionPreference == nil && (primary.Type == PathTypeDirect) != (value.Type == PathTypeDirect) {
				hedgeDelay = OpeningHedgeDelayMS
			}
		}
	}
	deltaMS := int64(policy.PlanTTLSeconds) * 1_000
	if input.NowUnixMS > math.MaxInt64-deltaMS {
		return RoutePlan{}, fmt.Errorf("%w: valid-until overflows", ErrInvalidRankInput)
	}
	validUntil := input.NowUnixMS + deltaMS
	if speed.tier != "" || speed.recheckOnly {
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
	validated, err := validateRankInput(&input)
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
	// Recompute from the original input and its call-local validated
	// constraints. No paths or scores are taken from the supplied plan.
	expected, err := validated.plan(input)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expected, plan) {
		return fmt.Errorf("%w: RoutePlan differs from deterministic Rank output", ErrInvalidRoutePlan)
	}
	return nil
}

func validateRankInput(input *RankInput) (rankValidation, error) {
	if input.NowUnixMS <= 0 || input.PlanGeneration == 0 {
		return rankValidation{}, fmt.Errorf("%w: time or generation is invalid", ErrInvalidRankInput)
	}
	if err := validatePreparedRankContext(input.Prepared); err != nil {
		return rankValidation{}, err
	}
	prepared := &input.Prepared
	if err := validateTargetTransferComparison(*input, *prepared); err != nil {
		return rankValidation{}, err
	}
	if err := validateTransferTrialPreference(*input, *prepared); err != nil {
		return rankValidation{}, err
	}
	if err := validateTransferCollectionPreference(*input, *prepared); err != nil {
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
	allowed, err := validateFlowPaths(prepared, input.Flow.AllowedPaths, "allowed")
	if err != nil {
		return rankValidation{}, err
	}
	forbidden, err := validateFlowPaths(prepared, input.Flow.ForbiddenPaths, "forbidden")
	if err != nil {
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
	var healthByPath rankHealthIndex
	if len(input.Health.Paths) != 0 {
		healthByPath = make(rankHealthIndex, len(input.Health.Paths))
	}
	for i := range input.Health.Paths {
		health := &input.Health.Paths[i]
		if err := validatePathHealth(prepared, input.Network.OpaqueID, input.NowUnixMS, health); err != nil {
			return rankValidation{}, err
		}
		key := pathIdentityOf(health.Path)
		if _, duplicate := healthByPath[key]; duplicate {
			return rankValidation{}, fmt.Errorf("%w: duplicate PathHealth", ErrInvalidRankInput)
		}
		// Retained diagnostic history is not indefinitely current evidence.
		if health.EvidenceCount > 0 && input.NowUnixMS-health.LastObservedUnixMS >= int64(prepared.policy.PlanTTLSeconds)*1_000 {
			health = &PathHealth{Path: health.Path, ContextID: health.ContextID, State: PathHealthUnknown}
		}
		healthByPath[key] = health
	}
	return rankValidation{flowAllowed: allowed, flowForbidden: forbidden, healthByPath: healthByPath, prepared: prepared}, nil
}

func (v rankValidation) eligibleRankPaths(input *RankInput) ([]BoundPathRef, error) {
	network, flow := &input.Network, &input.Flow
	if !network.IPv4Available && !network.IPv6Available {
		return nil, ErrNoEligiblePath
	}
	prepared := v.prepared
	blockDirect := flow.RequireIPv4 && !network.IPv4Available ||
		flow.RequireIPv6 && !network.IPv6Available
	// With no flow filters or health rows the validated policy already
	// contains the exact eligible set. Borrow its read-only slice. Only
	// calls with health rows can partition out degraded fallback paths.
	if !blockDirect && len(v.healthByPath) == 0 && len(prepared.forbidden) == 0 &&
		len(v.flowAllowed) == 0 && len(v.flowForbidden) == 0 {
		return prepared.allowed, nil
	}
	eligible := make([]BoundPathRef, 0, len(prepared.allowed))
	for _, path := range prepared.allowed {
		// Destination address family and proxy transport address family can
		// differ. Only DIRECT requires that family on the physical underlay.
		// A proxy remains an unverified candidate until its normal bounded
		// attempt; this does not assert support at its remote endpoint.
		if path.Type == PathTypeDirect && blockDirect {
			continue
		}
		key := pathIdentityOf(path)
		if len(v.flowAllowed) > 0 {
			if _, allowed := v.flowAllowed[key]; !allowed {
				continue
			}
		}
		if _, denied := prepared.forbidden[key]; denied {
			continue
		}
		if _, denied := v.flowForbidden[key]; denied {
			continue
		}
		health, observed := v.healthByPath.lookup(key)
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
