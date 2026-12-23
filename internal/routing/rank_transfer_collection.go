package routing

import "fmt"

// TransferCollectionPreference retains a path with qualified, current transfer
// samples while Core collects the baseline or an expired trial lacks a complete
// comparison. It is not a trial grant, a speed
// comparison, or a statement that an expired DNS/dial observation is current.
type TransferCollectionPreference struct {
	MatchKey         RouteMatchKey
	Baseline         BoundPathRef
	ValidUntilUnixMS int64
	TrialEnded       bool
}

func validateTransferCollectionPreference(input RankInput, prepared PreparedRankContext) error {
	v := input.TransferCollectionPreference
	if v == nil {
		return nil
	}
	if input.TransferComparison != nil || input.TransferTrialPreference != nil || input.ColdOriginalPath != nil ||
		v.MatchKey != input.Flow.MatchKey || v.MatchKey.Kind == "MATCH" || v.MatchKey.Kind == RouteMatchKindColdOriginal ||
		v.ValidUntilUnixMS <= input.NowUnixMS || v.ValidUntilUnixMS-input.NowUnixMS > 300_000 {
		return fmt.Errorf("%w: transfer collection preference is invalid or stale", ErrInvalidRankInput)
	}
	if err := validateBoundPath(prepared.graph, v.Baseline); err != nil {
		return err
	}
	if _, ok := prepared.graphPaths[pathIdentityOf(v.Baseline)]; !ok {
		return fmt.Errorf("%w: collection preference is outside graph", ErrRankFence)
	}
	return nil
}

func preferTransferCollectionBaseline(input RankInput, validated rankValidation, candidates []rankCandidate) bool {
	v := input.TransferCollectionPreference
	if v == nil || validated.prepared.policy.Weights.Throughput == 0 || len(candidates) < 2 {
		return false
	}
	if _, ok := findRankCandidate(candidates, v.Baseline); !ok {
		return false
	}
	baseline := validated.healthByPath.get(pathIdentityOf(v.Baseline))
	winner := validated.healthByPath.get(pathIdentityOf(candidates[0].path))
	if !transferPathHasNoAvailabilityLoss(baseline, validated, input.NowUnixMS) ||
		transferAvailabilityLower(baseline, winner) {
		return false
	}
	moveRankCandidateFirst(candidates, v.Baseline)
	return true
}

// Transfer evidence has its own bounded lifetime and actual path identity.
// Absence of a current dial sample is not an observed availability decline.
// Preserve unknown confidence instead of synthesizing healthy DNS/dial facts;
// explicit failures, low availability, cooling and quarantine still win.
func transferPathHasNoAvailabilityLoss(h PathHealth, validated rankValidation, now int64) bool {
	return transferHealthEligible(h, validated.prepared.policy.MinimumHealthBPS, now)
}

// A successor may measure a path independently of ordinary latency ordering,
// but cannot override inferior or failed availability on any involved path.
func TransferSuccessorAvailabilityAllows(fallback, baseline, candidate PathHealth, minimumBPS uint16, now int64) bool {
	return transferHealthEligible(fallback, minimumBPS, now) && transferHealthEligible(baseline, minimumBPS, now) && transferHealthEligible(candidate, minimumBPS, now) &&
		!transferAvailabilityLower(baseline, fallback) && !transferAvailabilityLower(candidate, fallback) && !transferAvailabilityLower(candidate, baseline)
}

func transferHealthEligible(h PathHealth, minimumBPS uint16, now int64) bool {
	if h.ConsecutiveFailures != 0 || h.CircuitOpenUntilUnixMS > now {
		return false
	}
	if h.EvidenceCount == 0 && h.AvailabilityConfidenceBPS == 0 && (h.State == PathHealthUnknown || h.State == "") {
		return true
	}
	return h.State == PathHealthHealthy && h.AvailabilityConfidenceBPS >= minimumBPS
}

func transferAvailabilityLower(a, b PathHealth) bool {
	return a.EvidenceCount > 0 && b.EvidenceCount > 0 &&
		uint32(a.AvailabilityConfidenceBPS)+500 < uint32(b.AvailabilityConfidenceBPS)
}
