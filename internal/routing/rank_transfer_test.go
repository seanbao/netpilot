package routing

import (
	"reflect"
	"testing"
)

func unimprovedTransferRankInput(t *testing.T, strategy string) RankInput {
	t.Helper()
	input := transferRankFixtureStrategy(t, strategy)
	var baseline, candidate BoundPathRef
	for _, path := range input.Prepared.allowed {
		if path.Type == PathTypeProxyGroup && path.Name == "AUTO" {
			baseline = path
		}
		if path.Type == PathTypeDirect {
			candidate = path
		}
	}
	if baseline.Type == "" || candidate.Type == "" {
		t.Fatal("actual prepared graph lacks comparison paths")
	}
	input.Flow.AllowedPaths = []BoundPathRef{baseline, candidate}
	input.PreviousRoutePlan, input.TransferTrialPreference, input.TransferCollectionPreference = nil, nil, nil
	input.TransferComparison = &TargetTransferComparison{MatchKey: input.Flow.MatchKey, Baseline: baseline, Candidate: candidate, RetentionBaseline: baseline,
		RequestedDestinationRelation: TransferSameRequestedDestination, BaselineUpperBPS: 264655, CandidateLowerBPS: 264659,
		BaselineSamples: 3, CandidateSamples: 3, ObservedAtUnixMS: input.NowUnixMS - 1, ValidUntilUnixMS: input.NowUnixMS + 1000}
	for n := range input.Health.Paths {
		h := &input.Health.Paths[n]
		if h.Path == baseline {
			h.ConnectLatencyP50MS, h.ConnectLatencyP95MS = 2, 2
		}
		if h.Path == candidate {
			h.ConnectLatencyP50MS, h.ConnectLatencyP95MS = 1, 1
		}
	}
	return input
}

func TestRankRetainedComparisonCannotMaskLossOrHardConstraints(t *testing.T) {
	for _, kind := range []string{"failed", "open", "quarantined", "low_availability", "availability_loss", "forbidden", "degraded"} {
		t.Run(kind, func(t *testing.T) {
			input := unimprovedTransferRankInput(t, "balanced")
			baseline := input.TransferComparison.Baseline
			for n := range input.Health.Paths {
				h := &input.Health.Paths[n]
				if h.Path != baseline {
					continue
				}
				switch kind {
				case "failed":
					h.ConsecutiveFailures = 1
				case "open":
					h.CircuitOpenUntilUnixMS = input.NowUnixMS + 1000
				case "quarantined":
					h.State = PathHealthQuarantined
				case "low_availability":
					h.AvailabilityConfidenceBPS = 0
				case "availability_loss":
					h.AvailabilityConfidenceBPS = 8000
				case "forbidden":
					input.Flow.ForbiddenPaths = []BoundPathRef{baseline}
				case "degraded":
					h.State = PathHealthDegraded
				}
			}
			plan, err := Rank(input)
			if err == nil && (plan.ReasonCode == RoutePlanReasonTransferBaselineRetained || plan.Primary == baseline) {
				t.Fatal("comparison retention masked actual baseline loss/constraint", kind, plan)
			}
		})
	}
}

func TestRankRetainedComparisonPreservesThirdPathManualAndExpiry(t *testing.T) {
	t.Run("third_path", func(t *testing.T) {
		input := unimprovedTransferRankInput(t, "balanced")
		var third BoundPathRef
		for _, path := range input.Prepared.allowed {
			if path != input.TransferComparison.Baseline && path != input.TransferComparison.Candidate {
				third = path
				break
			}
		}
		if third.Type == "" {
			t.Fatal("actual graph has no third control path")
		}
		input.Flow.AllowedPaths = append(input.Flow.AllowedPaths, third)
		for n := range input.Health.Paths {
			h := &input.Health.Paths[n]
			if h.Path == third {
				h.ConnectLatencyP50MS, h.ConnectLatencyP95MS, h.ThroughputEWMABPS = 1, 1, 1_000_000
			}
			if h.Path == input.TransferComparison.Candidate {
				h.ConnectLatencyP50MS, h.ConnectLatencyP95MS = 20, 20
			}
			if h.Path == input.TransferComparison.Baseline {
				h.ConnectLatencyP50MS, h.ConnectLatencyP95MS = 30, 30
			}
		}
		comparison := input.TransferComparison
		input.TransferComparison = nil
		ordinary, err := Rank(input)
		if err != nil || ordinary.Primary != third {
			t.Fatal("third control is not the actual score winner", ordinary, err)
		}
		input.TransferComparison = comparison
		plan, err := Rank(input)
		if err != nil || plan.Primary != third || plan.ReasonCode == RoutePlanReasonTransferBaselineRetained {
			t.Fatal("comparison displaced independent third preference", plan, err)
		}
	})
	t.Run("manual_policy", func(t *testing.T) {
		input := unimprovedTransferRankInput(t, "manual_order")
		comparison := input.TransferComparison
		input.TransferComparison = nil
		ordinary, err := Rank(input)
		if err != nil {
			t.Fatal(err)
		}
		input.TransferComparison = comparison
		plan, err := Rank(input)
		if err != nil || plan.Primary != ordinary.Primary || plan.ReasonCode == RoutePlanReasonTransferBaselineRetained || plan.ReasonCode == RoutePlanReasonTargetTransfer {
			t.Fatal("comparison overrode manual non-throughput policy", plan, err)
		}
	})
	t.Run("expired_comparison", func(t *testing.T) {
		input := unimprovedTransferRankInput(t, "balanced")
		input.TransferComparison.ValidUntilUnixMS = input.NowUnixMS
		if _, err := Rank(input); err == nil {
			t.Fatal("expired comparison provided retention authority")
		}
	})
}

func TestRankRetainedComparisonKeepsUnknownDialUnknownAndBoundsHealthLifetime(t *testing.T) {
	input := unimprovedTransferRankInput(t, "balanced")
	for n := range input.Health.Paths {
		h := &input.Health.Paths[n]
		*h = PathHealth{Path: h.Path, ContextID: h.ContextID, State: PathHealthUnknown}
	}
	before := input.Health
	before.Paths = append([]PathHealth(nil), input.Health.Paths...)
	input.Health.ValidUntilUnixMS = input.NowUnixMS + 500
	before.ValidUntilUnixMS = input.Health.ValidUntilUnixMS
	plan, err := Rank(input)
	if err != nil || plan.Primary != input.TransferComparison.Baseline || plan.ReasonCode != RoutePlanReasonTransferBaselineRetained || plan.ConfidenceBPS != 0 || plan.ValidUntilUnixMS > input.Health.ValidUntilUnixMS || plan.ValidUntilUnixMS > input.TransferComparison.ValidUntilUnixMS {
		t.Fatal("retention synthesized dial health or extended original evidence", plan, err)
	}
	if !reflect.DeepEqual(before, input.Health) {
		t.Fatal("pure retention mutated input health")
	}
}

func TestRankSignificantComparisonStillImprovesBothDirections(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		input := unimprovedTransferRankInput(t, "balanced")
		if reverse {
			input.TransferComparison.Baseline, input.TransferComparison.Candidate = input.TransferComparison.Candidate, input.TransferComparison.Baseline
		}
		input.TransferComparison.CandidateLowerBPS = 4 * input.TransferComparison.BaselineUpperBPS
		plan, err := Rank(input)
		if err != nil || plan.Primary != input.TransferComparison.Candidate || plan.ReasonCode != RoutePlanReasonTargetTransfer || plan.ValidUntilUnixMS > input.TransferComparison.ValidUntilUnixMS {
			t.Fatal("baseline retention blocked significant authorized improvement", reverse, plan, err)
		}
	}
}

func TestRankRetentionUsesEstablishedBasisNotInverseDirectionLabel(t *testing.T) {
	input := unimprovedTransferRankInput(t, "balanced")
	original := input.TransferComparison.RetentionBaseline
	input.TransferComparison.Baseline, input.TransferComparison.Candidate = input.TransferComparison.Candidate, input.TransferComparison.Baseline
	plan, err := Rank(input)
	if err != nil || plan.Primary != original || plan.ReasonCode != RoutePlanReasonTransferBaselineRetained {
		t.Fatal("inverse equal comparison revived its retired numeric baseline", plan, err)
	}
	input.TransferComparison.RetentionBaseline = BoundPathRef{}
	plan, err = Rank(input)
	if err != nil || plan.Primary != input.TransferComparison.Baseline || plan.ReasonCode == RoutePlanReasonTransferBaselineRetained {
		t.Fatal("missing explicit retention basis inferred a path/grant", plan, err)
	}
	input.TransferComparison.RetentionBaseline = original
	input.TransferComparison.CandidateLowerBPS = 4 * input.TransferComparison.BaselineUpperBPS
	plan, err = Rank(input)
	if err != nil || plan.Primary != input.TransferComparison.Candidate || plan.ReasonCode != RoutePlanReasonTargetTransfer {
		t.Fatal("explicit retention blocked significant inverse comparison", plan, err)
	}
}

func TestRankRetentionBasisRejectsForeignOrNonPairPaths(t *testing.T) {
	for _, foreign := range []bool{false, true} {
		input := unimprovedTransferRankInput(t, "balanced")
		if foreign {
			input.TransferComparison.RetentionBaseline.GraphGeneration++
		} else {
			for _, path := range input.Prepared.allowed {
				if path != input.TransferComparison.Baseline && path != input.TransferComparison.Candidate {
					input.TransferComparison.RetentionBaseline = path
					break
				}
			}
		}
		if _, err := Rank(input); err == nil {
			t.Fatal("foreign/non-pair retention basis entered Rank", foreign)
		}
	}
}

// A complete comparison is not permission to fall back to dial-score switching
// when the candidate has not proved a significant transfer improvement. Keep
// this independent of PreviousRoutePlan and pending trial/collection retention.
func TestRankQualifiedUnimprovedComparisonKeepsBaselineDespiteDialScore(t *testing.T) {
	for _, test := range []struct {
		name                        string
		candidateBPS                uint64
		baselineDiffersFromOriginal bool
	}{
		{name: "equal", candidateBPS: 264655},
		{name: "tiny_difference_actual_negative", candidateBPS: 264659},
		{name: "candidate_slower", candidateBPS: 200000},
		{name: "retained_baseline_not_original", candidateBPS: 264659, baselineDiffersFromOriginal: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := transferTrialRankFixture(t)
			var baseline, candidate BoundPathRef
			for _, path := range input.Prepared.allowed {
				if path.Type == PathTypeProxyGroup && path.Name == "AUTO" {
					baseline = path
				}
				if path.Type == PathTypeDirect {
					candidate = path
				}
			}
			if baseline.Type == "" || candidate.Type == "" {
				t.Fatal("actual graph/policy lacks AUTO or DIRECT", input.Prepared.allowed)
			}
			original := baseline
			input.Flow.AllowedPaths = []BoundPathRef{baseline, candidate}
			if test.baselineDiffersFromOriginal {
				baseline, candidate = candidate, baseline
			}
			for n := range input.Health.Paths {
				h := &input.Health.Paths[n]
				if h.Path == baseline {
					h.ConnectLatencyP50MS, h.ConnectLatencyP95MS = 2, 2
				}
				if h.Path == candidate {
					h.ConnectLatencyP50MS, h.ConnectLatencyP95MS = 1, 1
				}
			}
			input.TransferTrialPreference, input.TransferCollectionPreference, input.PreviousRoutePlan = nil, nil, nil
			ordinary, err := Rank(input)
			if err != nil || ordinary.Primary != candidate {
				t.Fatal("ordinary score did not genuinely prefer candidate before comparison", ordinary, err)
			}
			input.TransferComparison = &TargetTransferComparison{MatchKey: input.Flow.MatchKey,
				Baseline: baseline, Candidate: candidate, RetentionBaseline: baseline, RequestedDestinationRelation: TransferSameRequestedDestination,
				BaselineUpperBPS: 264655, CandidateLowerBPS: test.candidateBPS, BaselineSamples: 3, CandidateSamples: 3,
				ObservedAtUnixMS: input.NowUnixMS - 1, ValidUntilUnixMS: input.NowUnixMS + 1000}
			plan, err := Rank(input)
			if err != nil || plan.Primary != baseline {
				t.Fatal("qualified unimproved comparison lost its actual baseline to dial score", plan, err)
			}
			// Keep the exact wire spelling independent of the production constant.
			// This also allowed the old-tree RED to be a semantic failure.
			if plan.ReasonCode != RoutePlanReasonCode("transfer_baseline_retained") || plan.ReasonCode == RoutePlanReasonOriginalPreferred || plan.ReasonCode == RoutePlanReasonTargetTransfer {
				t.Fatal("retained comparison baseline has an untruthful reason", plan.ReasonCode)
			}
			if plan.ValidUntilUnixMS > input.TransferComparison.ValidUntilUnixMS {
				t.Fatal("baseline retention renewed the original comparison", plan.ValidUntilUnixMS)
			}
			if test.baselineDiffersFromOriginal && plan.Primary == original {
				t.Fatal("comparison baseline was replaced with the original rule path")
			}
			if err := ValidateRoutePlan(input, plan); err != nil {
				t.Fatal("retention is not one complete Rank result", err)
			}
			if _, err := CanonicalRoutePlanBytes(plan); err != nil {
				t.Fatal("retention reason is not a valid wire result", err)
			}
		})
	}
}

func transferRankFixture(t *testing.T) RankInput {
	return transferRankFixtureStrategy(t, "balanced")
}

func transferRankFixtureStrategy(t *testing.T, strategy string) RankInput {
	t.Helper()
	graph, policy := rankFixture(t, strategy, 70)
	network := rankNetwork(t, graph, policy)
	health := rankHealth(network.OpaqueID, policy.AllowedPaths, map[string]PathHealth{
		"direct:": healthyPath(9000, 100, 100, 0), "proxy_group:AUTO": healthyPath(9000, 100, 100, 0), "node:standalone": healthyPath(9000, 100, 100, 0),
	})
	input := rankInput(graph, policy, network, health)
	input.Flow.MatchKey = RouteMatchKey{Kind: "DOMAIN", Value: "download.example"}
	input.Flow.AllowedPaths = policy.AllowedPaths[:2]
	base, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	input.PreviousRoutePlan = &base
	input.TransferComparison = &TargetTransferComparison{MatchKey: input.Flow.MatchKey, Baseline: base.Primary, Candidate: base.OrderedCandidates[1],
		RequestedDestinationRelation: TransferSameRequestedDestination,
		BaselineUpperBPS:             1_000_000, CandidateLowerBPS: 4_000_000, BaselineSamples: 3, CandidateSamples: 3, ObservedAtUnixMS: input.NowUnixMS - 1, ValidUntilUnixMS: input.NowUnixMS + 1000}
	return input
}

func TestRankQualifiedTransferPreferenceUsesExistingFencesAndExpiry(t *testing.T) {
	input := transferRankFixture(t)
	plan, err := Rank(input)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Primary != input.TransferComparison.Candidate || plan.ReasonCode != RoutePlanReasonTargetTransfer || plan.ValidUntilUnixMS != input.TransferComparison.ValidUntilUnixMS {
		t.Fatalf("comparison not applied: %+v", plan)
	}
	if err := ValidateRoutePlan(input, plan); err != nil {
		t.Fatal(err)
	}
	if _, err := CanonicalRoutePlanBytes(plan); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*RankInput){
		"insignificant": func(i *RankInput) { i.TransferComparison.CandidateLowerBPS = 1_440_000 },
		"reversed":      func(i *RankInput) { i.TransferComparison.CandidateLowerBPS = 500_000 },
		"unknown origin requires larger gap": func(i *RankInput) {
			i.TransferComparison.CandidateLowerBPS = 1_600_000
			i.TransferComparison.RequestedDestinationRelation = TransferOriginUnobserved
		},
		"forbidden": func(i *RankInput) { i.Flow.ForbiddenPaths = []BoundPathRef{i.TransferComparison.Candidate} },
		"quarantined": func(i *RankInput) {
			for n := range i.Health.Paths {
				if i.Health.Paths[n].Path == i.TransferComparison.Candidate {
					i.Health.Paths[n].State = PathHealthQuarantined
				}
			}
		},
		"availability loss": func(i *RankInput) {
			for n := range i.Health.Paths {
				if i.Health.Paths[n].Path == i.TransferComparison.Candidate {
					i.Health.Paths[n].AvailabilityConfidenceBPS = 8000
				}
			}
		},
		"unstable": func(i *RankInput) {
			for n := range i.Health.Paths {
				if i.Health.Paths[n].Path == i.TransferComparison.Candidate {
					i.Health.Paths[n].ConsecutiveFailures = 1
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			i := transferRankFixture(t)
			change(&i)
			p, e := Rank(i)
			if e != nil {
				t.Fatal(e)
			}
			if p.Primary != i.TransferComparison.Baseline || p.ReasonCode == RoutePlanReasonTargetTransfer {
				t.Fatalf("invalid promotion: %+v", p)
			}
		})
	}
	for name, change := range map[string]func(*RankInput){
		"other target":       func(i *RankInput) { i.TransferComparison.MatchKey.Value = "other.example" },
		"expired":            func(i *RankInput) { i.TransferComparison.ValidUntilUnixMS = i.NowUnixMS },
		"short sample count": func(i *RankInput) { i.TransferComparison.CandidateSamples = 1 },
		"future":             func(i *RankInput) { i.TransferComparison.ObservedAtUnixMS = i.NowUnixMS + 1 },
		"invalid relation":   func(i *RankInput) { i.TransferComparison.RequestedDestinationRelation = "guessed" },
	} {
		t.Run(name, func(t *testing.T) {
			i := transferRankFixture(t)
			change(&i)
			if _, err := Rank(i); err == nil {
				t.Fatal("invalid comparison accepted")
			}
		})
	}
	for _, relation := range []RequestedDestinationRelation{TransferSameRequestedDestination, TransferChangedRequestedDestination, TransferOriginUnobserved} {
		i := transferRankFixture(t)
		i.TransferComparison.RequestedDestinationRelation = relation
		i.TransferComparison.BaselineUpperBPS = MaxHealthThroughputBPS / 3
		i.TransferComparison.CandidateLowerBPS = MaxHealthThroughputBPS
		p, err := Rank(i)
		if err != nil || p.Primary != i.TransferComparison.Candidate {
			t.Fatalf("qualified domain path relation %s: %+v %v", relation, p, err)
		}
	}
}

func TestRankTransferDoesNotOverrideManualOrderPolicy(t *testing.T) {
	input := transferRankFixtureStrategy(t, "manual_order")
	plan, err := Rank(input)
	if err != nil || plan.Primary != input.TransferComparison.Baseline || plan.ReasonCode == RoutePlanReasonTargetTransfer {
		t.Fatalf("manual order overridden: %+v %v", plan, err)
	}
}
