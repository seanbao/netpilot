package routing

import (
	"fmt"
	"math/bits"
)

// TargetTransferComparison is a qualified, target-local transport observation.
// Core supplies it only after joining actual trial and baseline streams. It is
// not an application completion claim or permission to add a candidate.
type TargetTransferComparison struct {
	RequestedDestinationRelation RequestedDestinationRelation
	MatchKey                     RouteMatchKey
	Baseline, Candidate          BoundPathRef
	// Explicit source-derived established path, distinct from the comparison's
	// numeric direction labels. Zero means no retention basis, never permission.
	RetentionBaseline                   BoundPathRef
	BaselineUpperBPS, CandidateLowerBPS uint64
	// Full bounds from the private reducer distinguish a genuinely faster
	// established path from a baseline retained for lack of improvement.
	BaselineLowerBPS, CandidateUpperBPS uint64 `json:"-"`
	// Only a live, multi-candidate scoped TCP round supplies typical rates.
	// The min/max comparison and its public identity remain unchanged.
	BaselineMedianBPS, CandidateMedianBPS uint64 `json:"-"`
	TypicalRatesUntilUnixMS               int64  `json:"-"`
	BaselineSamples, CandidateSamples     uint32
	ObservedAtUnixMS, ValidUntilUnixMS    int64
	// Same-scope, completed TCP rounds only. These bounded observations do
	// not grant an attempt or change the public pair's comparison identity.
	ArchivedBounds [MaxRoutePlanCandidates - 2]TransferArchivedBound `json:"-"`
}

type TransferArchivedBound struct {
	// Nonzero only when the exact winning three streams of this old pair
	// are the current baseline. This cannot favor an unrelated challenger.
	PriorBaselineMedianBPS       uint64
	PriorPairUntilUnixMS         int64
	PriorPairRelation            RequestedDestinationRelation
	Path                         BoundPathRef
	UpperBPS                     uint64
	ValidUntilUnixMS             int64
	RequestedDestinationRelation RequestedDestinationRelation
}

type RequestedDestinationRelation string

const (
	TransferSameRequestedDestination    RequestedDestinationRelation = "same_requested_destination"
	TransferChangedRequestedDestination RequestedDestinationRelation = "changed_requested_destination"
	TransferOriginUnobserved            RequestedDestinationRelation = "origin_unobserved"
)

func validateTargetTransferComparison(input RankInput, prepared PreparedRankContext) error {
	c := input.TransferComparison
	if c == nil {
		return nil
	}
	if c.RequestedDestinationRelation != TransferSameRequestedDestination && c.RequestedDestinationRelation != TransferChangedRequestedDestination && c.RequestedDestinationRelation != TransferOriginUnobserved {
		return fmt.Errorf("%w: transfer destination relation is unknown", ErrInvalidRankInput)
	}
	if c.RequestedDestinationRelation != TransferSameRequestedDestination && c.MatchKey.Kind != "DOMAIN" {
		return fmt.Errorf("%w: changed or unobserved origin requires an exact domain target", ErrInvalidRankInput)
	}
	if input.ColdOriginalPath != nil || c.MatchKey != input.Flow.MatchKey || c.MatchKey.Kind == "MATCH" ||
		c.MatchKey.Kind == RouteMatchKindColdOriginal || c.Baseline == c.Candidate ||
		c.BaselineSamples < 3 || c.CandidateSamples < 3 || c.BaselineSamples > 8 || c.CandidateSamples > 8 ||
		c.BaselineUpperBPS == 0 || c.CandidateLowerBPS == 0 || c.BaselineUpperBPS > MaxHealthThroughputBPS || c.CandidateLowerBPS > MaxHealthThroughputBPS ||
		c.ObservedAtUnixMS <= 0 || c.ObservedAtUnixMS > input.NowUnixMS || c.ValidUntilUnixMS <= input.NowUnixMS ||
		c.ValidUntilUnixMS-c.ObservedAtUnixMS > 300_000 {
		return fmt.Errorf("%w: target transfer comparison is invalid or stale", ErrInvalidRankInput)
	}
	for _, path := range []BoundPathRef{c.Baseline, c.Candidate} {
		if err := validateBoundPath(prepared.graph, path); err != nil {
			return err
		}
		if _, ok := prepared.graphPaths[pathIdentityOf(path)]; !ok {
			return fmt.Errorf("%w: comparison path is outside graph", ErrRankFence)
		}
	}
	if c.RetentionBaseline != (BoundPathRef{}) {
		if c.RetentionBaseline != c.Baseline && c.RetentionBaseline != c.Candidate {
			return fmt.Errorf("%w: retention baseline is outside comparison pair", ErrInvalidRankInput)
		}
		if err := validateBoundPath(prepared.graph, c.RetentionBaseline); err != nil {
			return err
		}
		if _, ok := prepared.graphPaths[pathIdentityOf(c.RetentionBaseline)]; !ok {
			return fmt.Errorf("%w: retention baseline is outside graph", ErrRankFence)
		}
	}
	return nil
}

// Qualified improvement is a workload preference within the same hard-filtered
// candidates and availability constraints. Existing weighted preference for a
// third path is preserved. An equal score resolved only by catalog order is
// not independent evidence against a measured scoped candidate.
// A shorter DNS/dial lease must not erase a qualified
// transfer comparison; missing dial facts stay unknown, and observed loss wins.
func transferChallengerEligible(input RankInput, validated rankValidation, candidates []rankCandidate) bool {
	c := input.TransferComparison
	if c == nil || validated.prepared.policy.Weights.Throughput == 0 || len(candidates) < 2 {
		return false
	}
	if ok, _ := transferComparisonCompetitive(input, validated, candidates, c.Candidate, c.CandidateLowerBPS); !ok {
		return false
	}
	if _, ok := findRankCandidate(candidates, c.Baseline); !ok {
		return false
	}
	if _, ok := findRankCandidate(candidates, c.Candidate); !ok {
		return false
	}
	baseline := validated.healthByPath.get(pathIdentityOf(c.Baseline))
	candidate := validated.healthByPath.get(pathIdentityOf(c.Candidate))
	for _, health := range []PathHealth{baseline, candidate} {
		if !transferPathHasNoAvailabilityLoss(health, validated, input.NowUnixMS) {
			return false
		}
	}
	if transferAvailabilityLower(candidate, baseline) || transferAvailabilityLower(candidate, validated.healthByPath.get(pathIdentityOf(candidates[0].path))) {
		return false
	}
	return true
}

// Require strict separation for an unqualified transfer win. When one peak
// obscures the result, a scoped TCP group may still favor consistent rates:
// even the slowest challenger must beat two baseline samples by the switch
// margin, and the two medians must pass the full destination-specific test.
// This is not a speed prior or proof of dominance over the baseline peak.
func transferPreference(input RankInput, validated rankValidation, candidates []rankCandidate) RoutePlanReasonCode {
	if !transferChallengerEligible(input, validated, candidates) {
		return ""
	}
	c, policy := input.TransferComparison, validated.prepared.policy
	if TransferRateDecisive(c.CandidateLowerBPS, c.BaselineUpperBPS, policy, c.RequestedDestinationRelation) {
		return RoutePlanReasonTargetTransfer
	}
	if !validated.prepared.scopedNative || c.RetentionBaseline != c.Baseline ||
		c.TypicalRatesUntilUnixMS <= input.NowUnixMS || c.TypicalRatesUntilUnixMS > c.ValidUntilUnixMS ||
		c.BaselineSamples != 3 || c.CandidateSamples != 3 ||
		c.BaselineLowerBPS == 0 || c.BaselineLowerBPS > c.BaselineMedianBPS || c.BaselineMedianBPS > c.BaselineUpperBPS ||
		c.CandidateLowerBPS > c.CandidateMedianBPS || c.CandidateMedianBPS > c.CandidateUpperBPS || c.CandidateUpperBPS > MaxHealthThroughputBPS ||
		!typicalRateAdvantage(c.CandidateLowerBPS, c.CandidateMedianBPS, c.BaselineMedianBPS, policy, c.RequestedDestinationRelation) {
		return ""
	}
	return RoutePlanReasonTransferConsistency
}

func typicalRateAdvantage(lower, median, previousMedian uint64, policy CanonicalPolicySpec, relation RequestedDestinationRelation) bool {
	return lower > 0 && lower <= median && TransferRateDecisive(median, previousMedian, policy, relation) &&
		rateExceedsMargin(lower, previousMedian, uint64(policy.HysteresisBPS)+uint64(policy.SwitchPenaltyBPS))
}

// Called only after the existing significant-improvement preference declines.
// A qualified current comparison still owns its validated baseline: a tiny
// dial-score difference cannot spend a completed trial's unproved candidate.
// This is neither new permission nor a claim of speed improvement, and never
// overrides hard filtering, observed availability loss or a winning third path.
func retainUnimprovedTransferBaseline(input RankInput, validated rankValidation, candidates []rankCandidate) (bool, int64) {
	c := input.TransferComparison
	if c == nil || c.RetentionBaseline == (BoundPathRef{}) || validated.prepared.policy.Weights.Throughput == 0 || len(candidates) < 2 {
		return false, 0
	}
	lower := c.BaselineLowerBPS
	if c.RetentionBaseline == c.Candidate {
		lower = c.CandidateLowerBPS
	}
	ok, until := transferComparisonCompetitive(input, validated, candidates, c.RetentionBaseline, lower)
	if !ok {
		return false, 0
	}
	if _, eligible := findRankCandidate(candidates, c.RetentionBaseline); !eligible {
		return false, 0
	}
	baseline := validated.healthByPath.get(pathIdentityOf(c.RetentionBaseline))
	winner := validated.healthByPath.get(pathIdentityOf(candidates[0].path))
	if !transferPathHasNoAvailabilityLoss(baseline, validated, input.NowUnixMS) || transferAvailabilityLower(baseline, winner) {
		return false, 0
	}
	moveRankCandidateFirst(candidates, c.RetentionBaseline)
	return true, until
}

// A higher dial score still prevails unless every intervening path is a
// proven slower member of this exact live comparison and availability holds.
func transferComparisonCompetitive(input RankInput, validated rankValidation, candidates []rankCandidate, preferred BoundPathRef, lower uint64) (bool, int64) {
	c := input.TransferComparison
	var until int64
	for i, contender := range candidates {
		if transferPairCompetitive(validated, candidates[i:], c.Baseline, c.Candidate) {
			return true, until
		}
		if !validated.prepared.scopedNative || transferAvailabilityLower(validated.healthByPath.get(pathIdentityOf(preferred)), validated.healthByPath.get(pathIdentityOf(contender.path))) {
			return false, 0
		}
		dominated := false
		for _, old := range c.ArchivedBounds {
			if old.Path != contender.path || old.ValidUntilUnixMS <= input.NowUnixMS || old.ValidUntilUnixMS > c.ValidUntilUnixMS {
				continue
			}
			relation := old.RequestedDestinationRelation
			if relation != TransferSameRequestedDestination && (c.MatchKey.Kind != "DOMAIN" || relation != TransferChangedRequestedDestination && relation != TransferOriginUnobserved) {
				continue
			}
			dominated = TransferRateDecisive(lower, old.UpperBPS, validated.prepared.policy, relation)
			if !dominated && preferred == c.Baseline && c.RetentionBaseline == preferred && c.BaselineSamples == 3 &&
				c.BaselineMedianBPS <= c.BaselineUpperBPS && old.PriorBaselineMedianBPS <= old.UpperBPS &&
				old.PriorPairUntilUnixMS > input.NowUnixMS && old.PriorPairUntilUnixMS <= old.ValidUntilUnixMS &&
				(old.PriorPairRelation == TransferSameRequestedDestination || c.MatchKey.Kind == "DOMAIN" &&
					(old.PriorPairRelation == TransferChangedRequestedDestination || old.PriorPairRelation == TransferOriginUnobserved)) &&
				typicalRateAdvantage(lower, c.BaselineMedianBPS, old.PriorBaselineMedianBPS, validated.prepared.policy, old.PriorPairRelation) {
				dominated = true
				if until == 0 || old.PriorPairUntilUnixMS < until {
					until = old.PriorPairUntilUnixMS
				}
			}
			break
		}
		if !dominated {
			return false, 0
		}
	}
	return false, 0
}

func transferPairCompetitive(validated rankValidation, candidates []rankCandidate, baseline, challenger BoundPathRef) bool {
	first := candidates[0]
	if first.path == baseline || first.path == challenger {
		return true
	}
	if validated.prepared.scopedNative {
		for _, candidate := range candidates {
			if (candidate.path == baseline || candidate.path == challenger) && candidate.effectiveScore == first.effectiveScore &&
				candidate.rawScore == first.rawScore && candidate.availability == first.availability {
				return true
			}
		}
	}
	return false
}

// TransferRateDecisive is the shared strict separation test for an authenticated
// live comparison and the conservative bounds of a revalidated speed prior.
func TransferRateDecisive(lower, upper uint64, policy CanonicalPolicySpec, relation RequestedDestinationRelation) bool {
	if lower == 0 || upper == 0 || lower > MaxHealthThroughputBPS || upper > MaxHealthThroughputBPS {
		return false
	}
	margin := uint64(3000) + uint64(policy.HysteresisBPS) + uint64(policy.SwitchPenaltyBPS)
	if relation != TransferSameRequestedDestination {
		margin += 3000
	}
	return rateExceedsMargin(lower, upper, margin)
}

func rateExceedsMargin(lower, upper, margin uint64) bool {
	leftHi, leftLo := bits.Mul64(lower, 10000)
	rightHi, rightLo := bits.Mul64(upper, 10000+margin)
	return leftHi > rightHi || leftHi == rightHi && leftLo > rightLo
}
