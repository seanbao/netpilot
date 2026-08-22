package routing

import "testing"

func transferTrialRankFixture(t *testing.T) RankInput {
	i := transferRankFixture(t)
	v := i.TransferComparison
	i.TransferComparison = nil
	i.PreviousRoutePlan = nil
	i.TransferTrialPreference = &TransferTrialPreference{MatchKey: i.Flow.MatchKey, Baseline: v.Baseline, Candidate: v.Candidate, ValidUntilUnixMS: i.NowUnixMS + 30_000}
	// A tiny raw dial difference normalizes to a large weighted score difference.
	for n := range i.Health.Paths {
		if i.Health.Paths[n].Path == v.Candidate {
			i.Health.Paths[n].ConnectLatencyP50MS = 1
			i.Health.Paths[n].ConnectLatencyP95MS = 1
		}
		if i.Health.Paths[n].Path == v.Baseline {
			i.Health.Paths[n].ConnectLatencyP50MS = 2
			i.Health.Paths[n].ConnectLatencyP95MS = 2
		}
	}
	return i
}

func TestTransferTrialKeepsHealthyBaselineUntilFiniteComparison(t *testing.T) {
	i := transferTrialRankFixture(t)
	plan, err := Rank(i)
	if err != nil || plan.Primary != i.TransferTrialPreference.Baseline || plan.ReasonCode != RoutePlanReasonTransferTrial || plan.ValidUntilUnixMS > i.TransferTrialPreference.ValidUntilUnixMS {
		t.Fatal("healthy trial baseline was not stabilized", plan, err)
	}
	if err := ValidateRoutePlan(i, plan); err != nil {
		t.Fatal(err)
	}
	i.TransferTrialPreference = nil
	after, err := Rank(i)
	if err != nil || after.Primary == plan.Primary {
		t.Fatal("fixture did not expose early dial-score promotion", after, err)
	}
}

func TestTransferTrialPreferenceCannotMaskAvailabilityOrAuthorization(t *testing.T) {
	for _, kind := range []string{"failed", "open", "unknown", "availability", "forbidden"} {
		t.Run(kind, func(t *testing.T) {
			i := transferTrialRankFixture(t)
			baseline := i.TransferTrialPreference.Baseline
			for n := range i.Health.Paths {
				h := &i.Health.Paths[n]
				if h.Path != baseline {
					continue
				}
				switch kind {
				case "failed":
					h.ConsecutiveFailures = 1
				case "open":
					h.CircuitOpenUntilUnixMS = i.NowUnixMS + 1000
				case "unknown":
					h.State = PathHealthUnknown
				case "availability":
					h.AvailabilityConfidenceBPS = 8000
				case "forbidden":
					i.Flow.ForbiddenPaths = []BoundPathRef{baseline}
				}
			}
			p, err := Rank(i)
			if err == nil && p.ReasonCode == RoutePlanReasonTransferTrial {
				t.Fatal("trial masked safety boundary", kind, p)
			}
		})
	}
	for _, kind := range []string{"expired", "excess_lifetime", "cold", "comparison", "wrong_target"} {
		t.Run(kind, func(t *testing.T) {
			i := transferTrialRankFixture(t)
			switch kind {
			case "expired":
				i.TransferTrialPreference.ValidUntilUnixMS = i.NowUnixMS
			case "excess_lifetime":
				i.TransferTrialPreference.ValidUntilUnixMS = i.NowUnixMS + 60_001
			case "cold":
				i.ColdOriginalPath = &i.TransferTrialPreference.Baseline
			case "comparison":
				i.TransferComparison = transferRankFixture(t).TransferComparison
			case "wrong_target":
				i.TransferTrialPreference.MatchKey.Value = "another.example"
			}
			if _, err := Rank(i); err == nil {
				t.Fatal("invalid trial preference accepted", kind)
			}
		})
	}
}
