package routing

import "fmt"

// Core supplies this only during a durably issued, incomplete transfer trial.
// It stabilizes healthy baseline flows while the native finite allowance routes
// trial connections. It grants no candidate, extends no trial and cannot mask
// availability loss, hard filtering or a third path's independent preference.
type TransferTrialPreference struct {
	MatchKey            RouteMatchKey
	Baseline, Candidate BoundPathRef
	ValidUntilUnixMS    int64
}

func validateTransferTrialPreference(input RankInput, prepared PreparedRankContext) error {
	v := input.TransferTrialPreference
	if v == nil {
		return nil
	}
	if input.TransferComparison != nil || input.ColdOriginalPath != nil || v.MatchKey != input.Flow.MatchKey ||
		v.MatchKey.Kind == "MATCH" || v.MatchKey.Kind == RouteMatchKindColdOriginal || v.Baseline == v.Candidate ||
		v.ValidUntilUnixMS <= input.NowUnixMS || v.ValidUntilUnixMS-input.NowUnixMS > 60_000 {
		return fmt.Errorf("%w: transfer trial preference is invalid or stale", ErrInvalidRankInput)
	}
	for _, path := range []BoundPathRef{v.Baseline, v.Candidate} {
		if err := validateBoundPath(prepared.graph, path); err != nil {
			return err
		}
		if _, ok := prepared.graphPaths[pathIdentityOf(path)]; !ok {
			return fmt.Errorf("%w: trial preference is outside graph", ErrRankFence)
		}
	}
	return nil
}

func preferTransferTrialBaseline(input RankInput, validated rankValidation, candidates []rankCandidate) bool {
	v := input.TransferTrialPreference
	if v == nil || len(candidates) < 2 || !transferPairCompetitive(validated, candidates, v.Baseline, v.Candidate) {
		return false
	}
	for _, path := range []BoundPathRef{v.Baseline, v.Candidate} {
		if _, ok := findRankCandidate(candidates, path); !ok {
			return false
		}
	}
	b := validated.healthByPath.get(pathIdentityOf(v.Baseline))
	c := validated.healthByPath.get(pathIdentityOf(v.Candidate))
	if !transferPathHasNoAvailabilityLoss(b, validated, input.NowUnixMS) || transferAvailabilityLower(b, c) ||
		transferAvailabilityLower(b, validated.healthByPath.get(pathIdentityOf(candidates[0].path))) {
		return false
	}
	moveRankCandidateFirst(candidates, v.Baseline)
	return true
}
