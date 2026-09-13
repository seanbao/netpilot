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
	BaselineSamples, CandidateSamples   uint32
	ObservedAtUnixMS, ValidUntilUnixMS  int64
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
// third path is preserved. A shorter DNS/dial lease must not erase a qualified
// transfer comparison; missing dial facts stay unknown, and observed loss wins.
func preferTargetTransfer(input RankInput, validated rankValidation, candidates []rankCandidate) bool {
	c := input.TransferComparison
	if c == nil || validated.prepared.policy.Weights.Throughput == 0 || len(candidates) < 2 ||
		(candidates[0].path != c.Baseline && candidates[0].path != c.Candidate) {
		return false
	}
	if _, ok := findRankCandidate(candidates, c.Baseline); !ok {
		return false
	}
	if _, ok := findRankCandidate(candidates, c.Candidate); !ok {
		return false
	}
	baseline := validated.healthByPath[pathIdentityOf(c.Baseline)]
	candidate := validated.healthByPath[pathIdentityOf(c.Candidate)]
	for _, health := range []PathHealth{baseline, candidate} {
		if !transferPathHasNoAvailabilityLoss(health, validated, input.NowUnixMS) {
			return false
		}
	}
	if transferAvailabilityLower(candidate, baseline) {
		return false
	}
	// Initial 30% separation plus the configured switch/hysteresis margin. All
	// candidate samples must beat all baseline samples; G1 must calibrate this
	// using completed-resource experiments before release acceptance.
	if !TransferRateDecisive(c.CandidateLowerBPS, c.BaselineUpperBPS, validated.prepared.policy, c.RequestedDestinationRelation) {
		return false
	}
	moveRankCandidateFirst(candidates, c.Candidate)
	return true
}

// Called only after the existing significant-improvement preference declines.
// A qualified current comparison still owns its validated baseline: a tiny
// dial-score difference cannot spend a completed trial's unproved candidate.
// This is neither new permission nor a claim of speed improvement, and never
// overrides hard filtering, observed availability loss or a winning third path.
func retainUnimprovedTransferBaseline(input RankInput, validated rankValidation, candidates []rankCandidate) bool {
	c := input.TransferComparison
	if c == nil || c.RetentionBaseline == (BoundPathRef{}) || validated.prepared.policy.Weights.Throughput == 0 || len(candidates) < 2 ||
		(candidates[0].path != c.Baseline && candidates[0].path != c.Candidate) {
		return false
	}
	if _, eligible := findRankCandidate(candidates, c.RetentionBaseline); !eligible {
		return false
	}
	baseline := validated.healthByPath[pathIdentityOf(c.RetentionBaseline)]
	winner := validated.healthByPath[pathIdentityOf(candidates[0].path)]
	if !transferPathHasNoAvailabilityLoss(baseline, validated, input.NowUnixMS) || transferAvailabilityLower(baseline, winner) {
		return false
	}
	moveRankCandidateFirst(candidates, c.RetentionBaseline)
	return true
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
	leftHi, leftLo := bits.Mul64(lower, 10000)
	rightHi, rightLo := bits.Mul64(upper, 10000+margin)
	return leftHi > rightHi || leftHi == rightHi && leftLo > rightLo
}
