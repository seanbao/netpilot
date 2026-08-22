package routing

import "testing"

func collectionRankFixture(t *testing.T) RankInput {
	i := transferTrialRankFixture(t)
	v := i.TransferTrialPreference
	i.TransferTrialPreference = nil
	i.TransferCollectionPreference = &TransferCollectionPreference{MatchKey: v.MatchKey, Baseline: v.Baseline, ValidUntilUnixMS: i.NowUnixMS + 20_000}
	return i
}

func TestTransferCollectionKeepsSampledBaselineWithoutInventingDialHealth(t *testing.T) {
	for _, unknown := range []bool{false, true} {
		i := collectionRankFixture(t)
		baseline := i.TransferCollectionPreference.Baseline
		if unknown {
			for n := range i.Health.Paths {
				h := &i.Health.Paths[n]
				*h = PathHealth{Path: h.Path, ContextID: h.ContextID, State: PathHealthUnknown}
			}
		}
		plan, err := Rank(i)
		if err != nil || plan.Primary != baseline || plan.ReasonCode != RoutePlanReasonTransferCollection || plan.ValidUntilUnixMS > i.TransferCollectionPreference.ValidUntilUnixMS {
			t.Fatal("baseline not retained", plan, err)
		}
		if unknown && plan.ConfidenceBPS != 0 {
			t.Fatal("collection became an availability claim")
		}
		if err := ValidateRoutePlan(i, plan); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEndedTransferTrialRetainsBaselineWithoutClaimingAnActiveTrial(t *testing.T) {
	i := collectionRankFixture(t)
	i.TransferCollectionPreference.TrialEnded = true
	baseline := i.TransferCollectionPreference.Baseline
	p, err := Rank(i)
	if err != nil || p.Primary != baseline || p.ReasonCode != RoutePlanReasonTransferTrialEnded {
		t.Fatal("expired incomplete trial lost its baseline or claimed active collection", p, err)
	}
	if err := ValidateRoutePlan(i, p); err != nil {
		t.Fatal(err)
	}
	// The same retention must yield to observed availability loss after expiry.
	for n := range i.Health.Paths {
		if i.Health.Paths[n].Path == baseline {
			i.Health.Paths[n].ConsecutiveFailures = 1
		}
	}
	p, err = Rank(i)
	if err == nil && p.ReasonCode == RoutePlanReasonTransferTrialEnded {
		t.Fatal("ended trial retention hid baseline failure", p)
	}
}

func TestTransferCollectionCannotOverrideLossOrPermissions(t *testing.T) {
	for _, kind := range []string{"failed", "open", "degraded", "quarantined", "availability", "forbidden"} {
		t.Run(kind, func(t *testing.T) {
			i := collectionRankFixture(t)
			for n := range i.Health.Paths {
				h := &i.Health.Paths[n]
				if h.Path != i.TransferCollectionPreference.Baseline {
					continue
				}
				switch kind {
				case "failed":
					h.ConsecutiveFailures = 1
				case "open":
					h.CircuitOpenUntilUnixMS = i.NowUnixMS + 1000
				case "degraded":
					h.State = PathHealthDegraded
				case "quarantined":
					h.State = PathHealthQuarantined
				case "availability":
					h.AvailabilityConfidenceBPS = 8000
				case "forbidden":
					i.Flow.ForbiddenPaths = []BoundPathRef{h.Path}
				}
			}
			p, err := Rank(i)
			if err == nil && p.ReasonCode == RoutePlanReasonTransferCollection {
				t.Fatal("collection hid a boundary", kind, p)
			}
		})
	}
}

func TestTransferCollectionRejectsStaleOrConflictingPreference(t *testing.T) {
	for _, kind := range []string{"expired", "too_long", "wrong_target", "comparison", "trial", "cold"} {
		t.Run(kind, func(t *testing.T) {
			i := collectionRankFixture(t)
			switch kind {
			case "expired":
				i.TransferCollectionPreference.ValidUntilUnixMS = i.NowUnixMS
			case "too_long":
				i.TransferCollectionPreference.ValidUntilUnixMS = i.NowUnixMS + 300_001
			case "wrong_target":
				i.TransferCollectionPreference.MatchKey.Value = "other.example"
			case "comparison":
				i.TransferComparison = transferRankFixture(t).TransferComparison
			case "trial":
				i.TransferTrialPreference = transferTrialRankFixture(t).TransferTrialPreference
			case "cold":
				i.ColdOriginalPath = &i.TransferCollectionPreference.Baseline
			}
			if _, err := Rank(i); err == nil {
				t.Fatal("invalid collection accepted", kind)
			}
		})
	}
}

func TestTransferCollectionRespectsPolicyWithoutThroughput(t *testing.T) {
	i := transferRankFixtureStrategy(t, "manual_order")
	v := i.TransferComparison
	i.TransferComparison = nil
	i.TransferCollectionPreference = &TransferCollectionPreference{MatchKey: v.MatchKey, Baseline: v.Baseline, ValidUntilUnixMS: i.NowUnixMS + 1000}
	p, err := Rank(i)
	if err != nil || p.ReasonCode == RoutePlanReasonTransferCollection {
		t.Fatal("collection overrode non-throughput policy", p, err)
	}
}

func TestTransferComparisonUsesOwnLifetimeButNeverMasksObservedFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		i := transferRankFixture(t)
		for n := range i.Health.Paths {
			h := &i.Health.Paths[n]
			*h = PathHealth{Path: h.Path, ContextID: h.ContextID, State: PathHealthUnknown}
			if fail && h.Path == i.TransferComparison.Candidate {
				h.ConsecutiveFailures = 1
			}
		}
		p, err := Rank(i)
		if err != nil {
			t.Fatal(err)
		}
		if !fail && (p.Primary != i.TransferComparison.Candidate || p.ReasonCode != RoutePlanReasonTargetTransfer || p.ConfidenceBPS != 0) {
			t.Fatal("independent transfer lifetime lost or availability invented", p)
		}
		if fail && p.ReasonCode == RoutePlanReasonTargetTransfer {
			t.Fatal("transfer evidence masked an actual failure", p)
		}
	}
}
