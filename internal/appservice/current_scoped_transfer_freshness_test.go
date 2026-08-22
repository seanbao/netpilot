package appservice

import (
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Real public confirm + opaque Core flow construction over a trusted Native
// test port. This never fabricates a legacy TargetPlans DTO or Global consent;
// native actors, sockets and physical downloads remain independent gates.
type currentPromotedScopedTransfer struct {
	svc           *Service
	learner       *RuntimeEnhancementTargetLearner
	lease         *RuntimeEnhancementExecutionLease
	query         RuntimeEnhancementTargetQuery
	clock         *atomic.Int64
	trial         *RuntimeEnhancementTransferTrial
	originalTrial RuntimeEnhancementTransferTrialMetadata
}

func currentPromotedScopedTransferFixture(t *testing.T, store *stateStore) currentPromotedScopedTransfer {
	t.Helper()
	svc, learner, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	scopedTransferThree(t, learner, lease, q, clock, "current-freshness-baseline", q.Candidates[0].Identity, nil, 64<<10)
	health, ok := learner.Read(lease, q, clock.Load())
	if !ok || health.Trial == nil {
		t.Fatal("public baseline failed to issue finite trial", health)
	}
	trial, original := health.Trial, health.Trial.Metadata()
	scopedTransferThree(t, learner, lease, q, clock, "current-freshness-candidate", q.Candidates[1].Identity, trial, 512<<10)
	health, ok = learner.Read(lease, q, clock.Load())
	if !ok || health.TransferComparison == nil || health.TransferComparison.BaselineSamples != 3 || health.TransferComparison.CandidateSamples != 3 {
		t.Fatal("real six-stream scoped comparison absent", health)
	}
	current := currentPromotedScopedTransfer{svc: svc, learner: learner, lease: lease, query: q, clock: clock, trial: trial, originalTrial: original}
	current.assertCandidateRank(t, health)
	return current
}

func (c currentPromotedScopedTransfer) assertCandidateRank(t *testing.T, health RuntimeEnhancementTargetHealth) {
	t.Helper()
	ranker, err := routing.PrepareScopedNativeRank(c.learner.private.profile, c.learner.private.generation, c.learner.private.collection.Planning().Behavior, c.query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	ranked, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: c.clock.Load(), ValidUntilUnixMS: c.lease.Binding().ValidUntilUnixMS,
		Network: c.learner.private.network, MatchKey: health.TransferComparison.MatchKey, Health: health.Health,
		HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS, TransferComparison: health.TransferComparison})
	if err != nil || len(ranked.OrderedCandidateIdentities) == 0 || ranked.OrderedCandidateIdentities[0] != c.query.Candidates[1].Identity {
		t.Fatal("actual same Core Rank lost the authorized candidate", ranked, err)
	}
}
