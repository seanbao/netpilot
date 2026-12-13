package appservice

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedFasterBaselineIsReconsideredOnSustainedReversal(t *testing.T) {
	for _, tc := range []struct {
		name        string
		path        int
		rate, reset int64
	}{
		{"established_path_slows_down", 0, 1, 8},
		{"alternative_recovers", 1, 32, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &currentScopedReviewFixture{f: newDefaultScopedTransfer(t, nil, 1, false)}
			for i := range 3 {
				c.stream(t, fmt.Sprintf("fast-baseline-%d", i), 0, nil, currentScopedReviewOriginalRate*8, false, false)
			}
			c.trial = c.f.health(t).Trial
			if c.trial == nil {
				t.Fatal("missing bounded trial")
			}
			for i := range 3 {
				c.stream(t, fmt.Sprintf("slower-trial-%d", i), 1, c.trial, currentScopedReviewOriginalRate*2, false, false)
			}
			original := c.decision(t)
			if c.f.rank(t, c.f.health(t)).Plan.ReasonCode != routing.RoutePlanReasonTransferBaselineRetained {
				t.Fatal("slower trial replaced the established path")
			}
			// A partial streak on the opposite path must never be published
			// as another completed reason for the withdrawal.
			oppositeRate := int64(32)
			if tc.path == 1 {
				oppositeRate = 1
			}
			c.stream(t, "other-partial", 1-tc.path, nil, currentScopedReviewOriginalRate*oppositeRate, false, false)
			for i, rate := range []int64{tc.rate, tc.rate, tc.reset, tc.rate, tc.rate, tc.rate} {
				c.stream(t, fmt.Sprintf("later-stream-%d", i), tc.path, nil, currentScopedReviewOriginalRate*rate, false, false)
				if err := validateScopedTransferState(defaultScopedTransferStoredEntry(t, c.f)); err != nil {
					t.Fatal(err)
				}
				if i < 5 && (c.decision(t).RetiredAtUnixMS != 0 || c.f.rank(t, c.f.health(t)).OrderedCandidateIdentities[0] != c.f.query.Candidates[0].Identity) {
					t.Fatal("interrupted reversal changed the established preference", i)
				}
			}
			d, h := c.decision(t), c.f.health(t)
			if d.RetiredAtUnixMS == 0 || h.TransferComparison == nil || c.f.rank(t, h).OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity {
				t.Fatal("three later independent streams did not reverse the old baseline preference")
			}
			read := scopedTransferReadForTest(t, c.f.svc, c.f.lease, c.f.clock.Load()).Transfer
			if read == nil || read.State != "preference_retired" || len(read.ReviewPaths) != 1 ||
				read.ReviewPaths[0].CandidateIdentity != c.f.query.Candidates[tc.path].Identity || read.ReviewPaths[0].SampleCount != 3 {
				t.Fatal("read must project only the complete reversal")
			}
			if !reflect.DeepEqual(d.Samples, original.Samples) || !reflect.DeepEqual(d.Trial, original.Trial) ||
				d.ValidUntilUnixMS != original.ValidUntilUnixMS || h.TransferComparison.ValidUntilUnixMS > d.ValidUntilUnixMS ||
				h.Trial != nil || c.trial.Current() || h.TransferComparison.RetentionBaseline != *original.Baseline {
				t.Fatal("review changed authority, budget, original measurements or expiry")
			}
			c.replayAll(t)
		})
	}
}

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
