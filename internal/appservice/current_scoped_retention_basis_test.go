package appservice

import (
	"fmt"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Real public scoped consent and opaque Core window/withdrawal reducers, with
// a detached planner dial-score control. Not native socket/Android evidence.
func TestScopedWithdrawnComparisonRetainsEstablishedTrialBaseline(t *testing.T) {
	c := newCurrentScopedReviewFixture(t, nil, 1)
	for i := 0; i < 3; i++ {
		c.stream(t, fmt.Sprintf("equal-retirement-%d", i), 1, nil, currentScopedReviewOriginalRate, false, false)
	}
	decision := c.decision(t)
	h := c.f.health(t)
	if decision.RetiredAtUnixMS == 0 || h.TransferComparison == nil || h.Trial != nil || h.TransferComparison.Baseline != c.original.Trial.Candidate ||
		h.TransferComparison.Candidate != *c.original.Baseline || h.TransferComparison.RetentionBaseline != *c.original.Baseline ||
		h.TransferComparison.ValidUntilUnixMS > c.original.ValidUntilUnixMS {
		t.Fatal("durable retirement lost its direction/established basis/expiry", h)
	}
	h.Health = append([]routing.ScopedNativeRankHealth(nil), h.Health...)
	for i := range h.Health {
		path := &h.Health[i]
		path.Health.State, path.Health.AvailabilityConfidenceBPS, path.Health.EvidenceCount = routing.PathHealthHealthy, 9000, 3
		path.Health.LastObservedUnixMS = c.f.clock.Load()
		if path.Identity == c.f.query.Candidates[1].Identity {
			path.Health.ConnectLatencyP50MS, path.Health.ConnectLatencyP95MS = 1, 1
		}
		if path.Identity == c.f.query.Candidates[0].Identity {
			path.Health.ConnectLatencyP50MS, path.Health.ConnectLatencyP95MS = 2, 2
		}
	}
	comparison := h.TransferComparison
	h.TransferComparison = nil
	ordinary := c.f.rank(t, h)
	if ordinary.OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity {
		t.Fatal("control did not genuinely favor retired candidate by dial score", ordinary)
	}
	h.TransferComparison = comparison
	retained := c.f.rank(t, h)
	if retained.OrderedCandidateIdentities[0] != c.f.query.Candidates[0].Identity || retained.Plan.ReasonCode != routing.RoutePlanReasonTransferBaselineRetained ||
		retained.Plan.ValidUntilUnixMS > comparison.ValidUntilUnixMS {
		t.Fatal("inverse equal review restored withdrawn candidate instead of established baseline", retained)
	}
}

func TestRuntimeCatalogPreviousComparisonPreferenceCannotSurviveWithdrawal(t *testing.T) {
	for _, reason := range []routing.RoutePlanReasonCode{routing.RoutePlanReasonTargetTransfer, routing.RoutePlanReasonTransferBaselineRetained} {
		previous := &routing.RoutePlan{ReasonCode: reason}
		if runtimeCatalogPreviousPlanForComparison(nil, previous) != nil {
			t.Fatal("expired/paused comparison retained hysteresis", reason)
		}
		comparison := &routing.TargetTransferComparison{}
		if runtimeCatalogPreviousPlanForComparison(comparison, previous) != previous {
			t.Fatal("live comparison lost its original prior pointer", reason)
		}
	}
	ordinary := &routing.RoutePlan{ReasonCode: routing.RoutePlanReasonWeightedScore}
	if runtimeCatalogPreviousPlanForComparison(nil, ordinary) != ordinary || runtimeCatalogPreviousPlanForComparison(nil, nil) != nil {
		t.Fatal("comparison invalidation changed unrelated previous plans")
	}
}
